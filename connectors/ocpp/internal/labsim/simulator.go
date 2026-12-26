// Package labsim connects three simulated charge points to the production
// bridge over real WebSocket connections. It never calls ThingsPanel or MQTT.
package labsim

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ocpp/internal/ocppwire"
	"github.com/gorilla/websocket"
)

const Token = "fleetlab-ocpp-readonly"
const password = "fleetlab-ocpp-station-password"

type station struct{ id, protocol string }

var stations = []station{{"LAB-CP16", "ocpp1.6"}, {"LAB-CP201", "ocpp2.0.1"}, {"LAB-CP21", "ocpp2.1"}}

type Simulator struct {
	URL         string
	bridge      *ocppwire.Bridge
	server      *http.Server
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	mu          sync.Mutex
	connections map[string]*websocket.Conn
}

// Start only returns after all three real sessions have sent accepted Boot,
// Heartbeat, Status and MeterValues. listen may use :0 for isolated tests.
func Start(parent context.Context, listen string) (*Simulator, error) {
	creds := map[string]ocppwire.StationCredential{}
	for _, st := range stations {
		creds[st.id] = ocppwire.StationCredential{Password: password, Protocols: []string{st.protocol}}
	}
	b, err := ocppwire.NewBridge(Token, creds, 30)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		b.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	// Only internal simulated charge points use this listener's loopback URL.
	// The plugin's configured URL is the Docker DNS name sim-ocpp.
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	localURL := "http://" + net.JoinHostPort("127.0.0.1", port)
	s := &Simulator{URL: localURL, bridge: b, cancel: cancel, connections: map[string]*websocket.Conn{}}
	ready := make(chan struct{})
	s.server = &http.Server{ReadHeaderTimeout: 3 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == ocppwire.SnapshotPath {
			select {
			case <-ready:
			case <-ctx.Done():
				http.Error(w, "stopping", 503)
				return
			case <-r.Context().Done():
				return
			}
		}
		b.ServeHTTP(w, r)
	})}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); _ = s.server.Serve(ln) }()
	first := make(chan string, len(stations))
	for _, st := range stations {
		s.wg.Add(1)
		go func(st station) { defer s.wg.Done(); s.runStation(ctx, st, first) }(st)
	}
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for count := 0; count < len(stations); count++ {
		select {
		case <-first:
		case <-timeout.C:
			s.Close()
			return nil, fmt.Errorf("OCPP lab boot did not complete in three seconds")
		case <-ctx.Done():
			s.Close()
			return nil, ctx.Err()
		}
	}
	close(ready)
	return s, nil
}

func (s *Simulator) Close() { s.cancel(); s.bridge.Close(); _ = s.server.Close(); s.wg.Wait() }

// Reconnect is used by local acceptance tests to exercise real re-registration.
func (s *Simulator) Reconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.connections {
		_ = c.Close()
	}
}

func (s *Simulator) runStation(ctx context.Context, st station, first chan<- string) {
	announced := false
	for ctx.Err() == nil {
		err := s.session(ctx, st, func() {
			if !announced {
				first <- st.id
				announced = true
			}
		})
		_ = err // A lost bridge session must reconnect, never replace telemetry.
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Simulator) session(ctx context.Context, st station, started func()) error {
	d := websocket.Dialer{Subprotocols: []string{st.protocol}, HandshakeTimeout: time.Second}
	h := http.Header{"Authorization": []string{"Basic " + base64.StdEncoding.EncodeToString([]byte(st.id+":"+password))}}
	c, _, err := d.DialContext(ctx, strings.Replace(s.URL, "http://", "ws://", 1)+"/ocpp/"+st.id, h)
	if err != nil {
		return err
	}
	defer c.Close()
	if c.Subprotocol() != st.protocol {
		return fmt.Errorf("incorrect negotiated protocol")
	}
	s.mu.Lock()
	s.connections[st.id] = c
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.connections, st.id); s.mu.Unlock() }()
	seq := 0
	call := func(action string, payload map[string]any) error {
		seq++
		id := strconv.Itoa(seq)
		_ = c.SetWriteDeadline(time.Now().Add(time.Second))
		if err := c.WriteJSON([]any{2, id, action, payload}); err != nil {
			return err
		}
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		var reply []json.RawMessage
		if err := c.ReadJSON(&reply); err != nil {
			return err
		}
		if len(reply) != 3 {
			return fmt.Errorf("%s was rejected", action)
		}
		var kind int
		var replyID string
		if json.Unmarshal(reply[0], &kind) != nil || kind != 3 || json.Unmarshal(reply[1], &replyID) != nil || replyID != id {
			return fmt.Errorf("invalid OCPP response")
		}
		if action == "BootNotification" {
			var result map[string]any
			if json.Unmarshal(reply[2], &result) != nil || result["status"] != "Accepted" {
				return fmt.Errorf("boot was not accepted")
			}
		}
		return nil
	}
	boot := map[string]any{"chargingStation": map[string]any{"vendorName": "ThingsPanel Lab", "model": "LAB-DC", "serialNumber": st.id}, "reason": "PowerUp"}
	if st.protocol == "ocpp1.6" {
		boot = map[string]any{"chargePointVendor": "ThingsPanel Lab", "chargePointModel": "LAB-AC", "chargePointSerialNumber": st.id}
	}
	if err = call("BootNotification", boot); err != nil {
		return err
	}
	for {
		now := time.Now().UTC().Format(time.RFC3339Nano)
		status := map[string]any{"timestamp": now, "evseId": 1, "connectorId": 1, "connectorStatus": "Occupied"}
		var samples []any
		var meter map[string]any
		if st.protocol == "ocpp1.6" {
			status = map[string]any{"timestamp": now, "connectorId": 1, "status": "Charging", "errorCode": "NoError"}
			samples = []any{map[string]any{"value": "1.25", "unit": "kWh"}, map[string]any{"value": "7.2", "measurand": "Power.Active.Import", "unit": "kW"}}
			meter = map[string]any{"connectorId": 1}
		} else {
			samples = []any{map[string]any{"value": 1.25, "unitOfMeasure": map[string]any{"unit": "Wh", "multiplier": 3}}, map[string]any{"value": 7.2, "measurand": "Power.Active.Import", "unitOfMeasure": map[string]any{"unit": "kW"}}}
			meter = map[string]any{"evseId": 1}
		}
		meter["meterValue"] = []any{map[string]any{"timestamp": now, "sampledValue": samples}}
		if err = call("Heartbeat", map[string]any{}); err != nil {
			return err
		}
		if err = call("StatusNotification", status); err != nil {
			return err
		}
		if err = call("MeterValues", meter); err != nil {
			return err
		}
		started()
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
