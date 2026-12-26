package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	pb "github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/tahu"
	paho "github.com/eclipse/paho.mqtt.golang"
	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"google.golang.org/protobuf/proto"
)

const nodeID = "spBv1.0/Demo/edge-1"
const motorID = nodeID + "/motor-1"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".pb")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func encoded(t *testing.T, p *pb.Payload) []byte {
	t.Helper()
	b, err := proto.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func payload(t *testing.T, name string) *pb.Payload {
	t.Helper()
	var p pb.Payload
	if err := proto.Unmarshal(fixture(t, name), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

func localMQTT(t *testing.T) (*broker.Server, string) {
	t.Helper()
	s := broker.New(&broker.Options{InlineClient: true, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := s.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	l := listeners.NewTCP(listeners.Config{ID: "local", Address: "127.0.0.1:0"})
	if err := s.AddListener(l); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		upstreams.Lock()
		var closing []*upstreamSession
		for k, v := range upstreams.sessions {
			if strings.Contains(k, l.Address()) {
				v.idle.Stop()
				closing = append(closing, v)
				delete(upstreams.sessions, k)
			}
		}
		upstreams.Unlock()
		for _, v := range closing {
			v.client.Disconnect(0)
		}
		_ = s.Close()
	})
	return s, "tcp://" + l.Address()
}
func mqttClient(t *testing.T, address, id string, will []byte) paho.Client {
	t.Helper()
	opts := paho.NewClientOptions().AddBroker(address).SetClientID(id).SetAutoReconnect(false).SetConnectTimeout(time.Second)
	if will != nil {
		opts.SetBinaryWill("spBv1.0/Demo/NDEATH/edge-1", will, 1, false)
	}
	c := paho.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := waitMQTT(ctx, c.Connect()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Disconnect(0) })
	return c
}
func publish(t *testing.T, c paho.Client, kind, name string) {
	t.Helper()
	topic := "spBv1.0/Demo/" + kind + "/edge-1"
	if strings.HasPrefix(kind, "D") {
		topic += "/motor-1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := waitMQTT(ctx, c.Publish(topic, 1, false, fixture(t, name))); err != nil {
		t.Fatal(err)
	}
}
func eventually(t *testing.T, cfg map[string]any, check func(map[string]map[string]any) bool) map[string]map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		data, err := Collect(ctx, cfg)
		if err == nil && check(data) {
			return data
		}
		select {
		case <-ctx.Done():
			t.Fatalf("condition not met; data=%v error=%v", data, err)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// The actual driver subscribes to a TCP MQTT broker. These are binary Protobuf,
// independently encoded by protoc from the committed .textproto fixtures.
func TestDiscoverCollectMQTTLifecycle(t *testing.T) {
	server, address := localMQTT(t)
	cfg := map[string]any{"broker": address, "group_id": "Demo", "discovery_wait_ms": 0}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if ds, err := Discover(ctx, cfg); err != nil || len(ds) != 0 {
		t.Fatalf("initial discover: %v %v", ds, err)
	}
	c := mqttClient(t, address, "test-edge", fixture(t, "ndeath"))
	publish(t, c, "NBIRTH", "nbirth")
	publish(t, c, "DBIRTH", "dbirth")
	publish(t, c, "DDATA", "ddata")
	data := eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["temperature"] == float64(25.5) })
	if data[motorID]["count"] != "18446744073709551615" || data[nodeID]["load"] != int16(-4) {
		t.Fatalf("incorrect metric conversion %v", data)
	}
	ds, err := Discover(ctx, cfg)
	if err != nil || len(ds) != 2 {
		t.Fatalf("discover %v %v", ds, err)
	}
	if ds[0].ID != nodeID || ds[1].ID != motorID {
		t.Fatalf("unstable ids %v", ds)
	}
	for _, d := range ds {
		if _, exists := data[d.ID]; !exists {
			t.Fatalf("Collect missing discovered id %s", d.ID)
		}
	}
	publish(t, c, "NDATA", "ndata")
	eventually(t, cfg, func(d map[string]map[string]any) bool { return d[nodeID]["load"] == int16(10) })
	publish(t, c, "NDEATH", "stale-ndeath")
	// A later in-order DDEATH proves stale NDEATH did not invalidate the node.
	publish(t, c, "DDEATH", "ddeath")
	eventually(t, cfg, func(d map[string]map[string]any) bool {
		return d[motorID]["_sparkplug_state"] == "ddeath" && d[nodeID]["_sparkplug_online"] == true
	})
	// Force an unexpected publisher socket close, so the broker emits its real LWT.
	edge, ok := server.Clients.Get("test-edge")
	if !ok {
		t.Fatal("missing MQTT edge client")
	}
	if err := edge.Net.Conn.Close(); err != nil {
		t.Fatal(err)
	}
	data = eventually(t, cfg, func(d map[string]map[string]any) bool {
		return d[nodeID]["_sparkplug_state"] == "ndeath" && d[motorID]["_sparkplug_online"] == false
	})
	if _, ok := data[motorID]["temperature"]; ok {
		t.Fatal("offline returned stale measurements")
	}
	// Runtime must publish platform status 0 for Sparkplug offline telemetry.
	observer := mqttClient(t, address, "observer", nil)
	statuses := make(chan string, 2)
	if err := waitMQTT(ctx, observer.Subscribe("devices/status/platform-motor", 1, func(_ paho.Client, m paho.Message) { statuses <- string(m.Payload()) })); err != nil {
		t.Fatal(err)
	}
	h := newHandler(sdk.ConnectorInfo{MQTTBroker: address})
	bound := clone(cfg)
	bound["remote_id"] = motorID
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "platform-motor", AccessToken: "local-token", DeviceConfig: bound}); err != nil {
		t.Fatal(err)
	}
	defer h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "platform-motor"})
	h.publishTelemetry(ctx)
	select {
	case status := <-statuses:
		if status != "0" {
			t.Fatalf("offline status=%s", status)
		}
	case <-ctx.Done():
		t.Fatal("no platform status")
	}
}

func TestOfflineFixturesAndRejectInvalid(t *testing.T) {
	topic := "spBv1.0/Demo/"
	seed := func(t *testing.T) *sparkState {
		t.Helper()
		s := newSparkState()
		if err := s.apply(topic+"NBIRTH/edge-1", fixture(t, "nbirth"), false); err != nil {
			t.Fatal(err)
		}
		if err := s.apply(topic+"DBIRTH/edge-1/motor-1", fixture(t, "dbirth"), false); err != nil {
			t.Fatal(err)
		}
		return s
	}
	tests := []struct {
		name     string
		mutate   func(*pb.Payload)
		wire     []byte
		retained bool
	}{
		{name: "unknown_alias", mutate: func(p *pb.Payload) { p.Metrics[0].Alias = proto.Uint64(999) }},
		{name: "sequence_gap", mutate: func(p *pb.Payload) { p.Seq = proto.Uint64(3) }},
		{name: "missing_seq", mutate: func(p *pb.Payload) { p.Seq = nil }},
		{name: "wrong_datatype", mutate: func(p *pb.Payload) { p.Metrics[0].Datatype = proto.Uint32(11) }},
		{name: "wrong_value", mutate: func(p *pb.Payload) { p.Metrics[0].Value = &pb.Payload_Metric_BooleanValue{BooleanValue: true} }},
		{name: "unknown_name", mutate: func(p *pb.Payload) { p.Metrics[0].Alias = nil; p.Metrics[0].Name = proto.String("missing") }},
		{name: "duplicate_metric", mutate: func(p *pb.Payload) { p.Metrics = append(p.Metrics, p.Metrics[0]) }},
		{name: "malformed_protobuf", wire: []byte{0x12, 0xff}},
		{name: "generic_json_is_not_sparkplug", wire: []byte(`{"temperature":25.5}`)},
		{name: "retained_data", retained: true},
		{name: "oversize", wire: make([]byte, 1024*1024+1)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := seed(t)
			p := payload(t, "ddata")
			if tc.mutate != nil {
				tc.mutate(p)
			}
			b := tc.wire
			if b == nil {
				b = encoded(t, p)
			}
			if err := s.apply(topic+"DDATA/edge-1/motor-1", b, tc.retained); err == nil {
				t.Fatal("accepted invalid data")
			}
			d := s.snapshot()
			if d[motorID]["_sparkplug_online"] != false {
				t.Fatal("invalid message left device online")
			}
			if _, ok := d[motorID]["temperature"]; ok {
				t.Fatal("stale measurement exposed")
			}
		})
	}
	t.Run("missing_birth", func(t *testing.T) {
		s := newSparkState()
		if err := s.apply(topic+"DDATA/edge-1/motor-1", fixture(t, "ddata"), false); err == nil || len(s.entities) != 0 {
			t.Fatal("data created device without birth")
		}
	})
	t.Run("null_historical_transient", func(t *testing.T) {
		s := seed(t)
		p := payload(t, "ddata")
		p.Metrics[0].IsNull = proto.Bool(true)
		p.Metrics[0].Value = nil
		if err := s.apply(topic+"DDATA/edge-1/motor-1", encoded(t, p), false); err != nil {
			t.Fatal(err)
		}
		if v, ok := s.snapshot()[motorID]["temperature"]; !ok || v != nil {
			t.Fatal("null lost")
		}
		p.Seq = proto.Uint64(3)
		p.Metrics[0].IsNull = nil
		p.Metrics[0].Value = &pb.Payload_Metric_DoubleValue{DoubleValue: 99}
		p.Metrics[0].IsHistorical = proto.Bool(true)
		if err := s.apply(topic+"DDATA/edge-1/motor-1", encoded(t, p), false); err != nil {
			t.Fatal(err)
		}
		if s.snapshot()[motorID]["temperature"] != nil {
			t.Fatal("historical data changed realtime value")
		}
		p.Seq = proto.Uint64(4)
		p.Metrics[0].IsHistorical = nil
		p.Metrics[0].IsTransient = proto.Bool(true)
		if err := s.apply(topic+"DDATA/edge-1/motor-1", encoded(t, p), false); err != nil {
			t.Fatal(err)
		}
		if s.snapshot()[motorID]["temperature"] != nil {
			t.Fatal("transient data cached")
		}
	})
	t.Run("birth_resets_aliases_and_children", func(t *testing.T) {
		s := seed(t)
		p := payload(t, "nbirth")
		p.Metrics[1].Alias = proto.Uint64(9)
		if err := s.apply(topic+"NBIRTH/edge-1", encoded(t, p), false); err != nil {
			t.Fatal(err)
		}
		if s.entities[motorID].online || s.entities[nodeID].aliases[1] != "" || s.entities[nodeID].aliases[9] != "load" {
			t.Fatal("rebirth failed to reset")
		}
	})
	t.Run("sequence_wrap", func(t *testing.T) {
		s := seed(t)
		s.nodes[nodeID].seq = 255
		p := payload(t, "ddata")
		p.Seq = proto.Uint64(0)
		if err := s.apply(topic+"DDATA/edge-1/motor-1", encoded(t, p), false); err != nil {
			t.Fatal(err)
		}
	})
	for _, kind := range []string{"duplicate_alias", "missing_bdseq", "unsupported_dataset"} {
		t.Run(kind, func(t *testing.T) {
			s := newSparkState()
			p := payload(t, "nbirth")
			switch kind {
			case "duplicate_alias":
				p.Metrics[0].Alias = p.Metrics[1].Alias
			case "missing_bdseq":
				p.Metrics = p.Metrics[1:]
			case "unsupported_dataset":
				p.Metrics[1].Datatype = proto.Uint32(16)
			}
			if err := s.apply(topic+"NBIRTH/edge-1", encoded(t, p), false); err == nil || len(s.entities) != 0 {
				t.Fatal("invalid birth accepted")
			}
		})
	}
}

func TestConfigContextAndStableIDs(t *testing.T) {
	for _, cfg := range []map[string]any{{}, {"broker": "http://localhost:1883"}, {"broker": "tcp://u:p@localhost:1883"}, {"broker": "tcp://localhost:1883", "group_id": "+"}, {"broker": "tcp://localhost:1883", "discovery_wait_ms": 0.1}, {"broker": "tcp://localhost:1883", "password": 123}, {"broker": "tcp://localhost:1883", "cert_file": "client.pem"}} {
		if _, _, err := parseUpstream(cfg); err == nil {
			t.Fatalf("accepted config %v", cfg)
		}
	}
	if _, err := newUpstream(upstreamConfig{Broker: "ssl://localhost:8883", CA: "missing-ca.pem"}); err == nil {
		t.Fatal("missing CA accepted")
	}
	_, address := localMQTT(t)
	cfg := map[string]any{"broker": address, "discovery_wait_ms": 0}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, cfg); err == nil {
		t.Fatal("canceled context ignored")
	}
	if stableSparkID("a%2Fb", "c", "") == stableSparkID("a", "b%2Fc", "") {
		t.Fatal("ID collision")
	}
	props, ok := Schema()["properties"].(map[string]any)
	if !ok || props["source_id"] != nil {
		t.Fatal("Schema must use map[string]any and leave source_id to runtime")
	}
}

func TestMQTTRejectsUnknownAliasAndRecoversAfterBirth(t *testing.T) {
	_, address := localMQTT(t)
	cfg := map[string]any{"broker": address, "group_id": "Demo", "discovery_wait_ms": 0}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := Discover(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	c := mqttClient(t, address, "bad-alias-edge", nil)
	publish(t, c, "NBIRTH", "nbirth")
	publish(t, c, "DBIRTH", "dbirth")
	eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["_sparkplug_online"] == true })
	p := payload(t, "ddata")
	p.Metrics[0].Alias = proto.Uint64(999)
	if err := waitMQTT(ctx, c.Publish("spBv1.0/Demo/DDATA/edge-1/motor-1", 1, false, encoded(t, p))); err != nil {
		t.Fatal(err)
	}
	d := eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["_sparkplug_online"] == false })
	if d[motorID]["_sparkplug_rejected_messages"] != uint64(1) || d[motorID]["_sparkplug_last_error"] == nil {
		t.Fatalf("missing error diagnostics %v", d)
	}
	ds, err := Discover(ctx, cfg)
	if err != nil || len(ds) != 2 || ds[1].ID != motorID {
		t.Fatalf("identity changed after reject %v %v", ds, err)
	}
	publish(t, c, "NBIRTH", "nbirth")
	publish(t, c, "DBIRTH", "dbirth")
	publish(t, c, "DDATA", "ddata")
	eventually(t, cfg, func(d map[string]map[string]any) bool {
		return d[motorID]["temperature"] == float64(25.5) && d[motorID]["_sparkplug_online"] == true
	})
}

func TestMQTTTransportDisconnectInvalidatesUntilNewBirth(t *testing.T) {
	server, address := localMQTT(t)
	cfg := map[string]any{"broker": address, "group_id": "Demo", "discovery_wait_ms": 0}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if _, err := Discover(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	c := mqttClient(t, address, "reconnect-edge", nil)
	publish(t, c, "NBIRTH", "nbirth")
	publish(t, c, "DBIRTH", "dbirth")
	eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["_sparkplug_online"] == true })
	for id, client := range server.Clients.GetAll() {
		if strings.HasPrefix(id, "tp-spb-") {
			if err := client.Net.Conn.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["_sparkplug_online"] == false })
	// Wait for the reconnect's SUBACK; the old cache must remain offline.
	var session *upstreamSession
	for {
		var err error
		session, _, err = sessionFor(ctx, cfg)
		if err == nil {
			session.mu.RLock()
			connected := session.connected
			session.mu.RUnlock()
			if connected {
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("no reconnect")
		case <-time.After(5 * time.Millisecond):
		}
	}
	publish(t, c, "DDATA", "ddata")
	eventually(t, cfg, func(d map[string]map[string]any) bool {
		v, _ := d[motorID]["_sparkplug_rejected_messages"].(uint64)
		return v > 0 && d[motorID]["_sparkplug_online"] == false
	})
	publish(t, c, "NBIRTH", "nbirth")
	publish(t, c, "DBIRTH", "dbirth")
	publish(t, c, "DDATA", "ddata")
	eventually(t, cfg, func(d map[string]map[string]any) bool { return d[motorID]["temperature"] == float64(25.5) })
}

func TestMQTTConnectionFailure(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_ = l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := Collect(ctx, map[string]any{"broker": "tcp://" + address}); err == nil {
		t.Fatal("connection refusal accepted")
	}
	upstreams.Lock()
	for k, s := range upstreams.sessions {
		if strings.Contains(k, address) {
			s.idle.Stop()
			delete(upstreams.sessions, k)
		}
	}
	upstreams.Unlock()
}
