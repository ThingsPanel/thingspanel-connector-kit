package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const testToken = "offline-snapshot-token"
const testPassword = "offline-station-password"

func testBridge(t *testing.T) (*ocppBridge, *httptest.Server, map[string]any) {
	t.Helper()
	creds := map[string]stationCredential{}
	for _, id := range []string{"CP16", "CP201", "CP21", "RDAM|123"} {
		creds[id] = stationCredential{Password: testPassword}
	}
	b, err := newBridge(testToken, creds, 60)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(b)
	t.Cleanup(func() { b.Close(); srv.Close() })
	return b, srv, map[string]any{"bridge_url": srv.URL, "api_token": testToken, "source_id": "local-test"}
}

func dialTest(t *testing.T, srv *httptest.Server, id, protocol string) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{Subprotocols: []string{protocol}, HandshakeTimeout: time.Second}
	h := http.Header{"Authorization": []string{"Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+testPassword))}}
	c, _, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ocpp/"+strings.ReplaceAll(id, "|", "%7C"), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if c.Subprotocol() != protocol {
		t.Fatal("wrong protocol", c.Subprotocol())
	}
	return c
}

func exchange(t *testing.T, c *websocket.Conn, request any) []any {
	t.Helper()
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	var err error
	if raw, ok := request.(string); ok {
		err = c.WriteMessage(websocket.TextMessage, []byte(raw))
	} else {
		err = c.WriteJSON(request)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var result []any
	if err = c.ReadJSON(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func fixtureLines(t *testing.T, path string) []string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var lines []string
	s := bufio.NewScanner(file)
	for s.Scan() {
		lines = append(lines, s.Text())
	}
	if err = s.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

func expectError(t *testing.T, response []any, code string) {
	t.Helper()
	if len(response) != 5 || response[0] != float64(4) || response[2] != code {
		t.Fatalf("expected CALLERROR %s, got %#v", code, response)
	}
}

func TestThreeProtocolsThroughWebSocketDiscoverCollect(t *testing.T) {
	_, srv, cfg := testBridge(t)
	ctx := context.Background()
	items, err := Discover(ctx, cfg)
	if err != nil || len(items) != 0 {
		t.Fatalf("unbooted discovery: %v %v", items, err)
	}
	for _, tc := range []struct{ id, protocol, file string }{
		{"CP16", "ocpp1.6", "testdata/ocpp16.jsonl"},
		{"CP201", "ocpp2.0.1", "testdata/ocpp201.jsonl"},
		{"CP21", "ocpp2.1", "testdata/ocpp21.jsonl"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			c := dialTest(t, srv, tc.id, tc.protocol)
			for _, line := range fixtureLines(t, tc.file) {
				request, err := parseCall([]byte(line))
				if err != nil {
					t.Fatal(err)
				}
				r := exchange(t, c, line)
				if len(r) != 3 || r[0] != float64(3) || r[1] != request.ID {
					t.Fatalf("invalid response: %#v", r)
				}
			}
			first, err := Discover(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, d := range first {
				if d.ID == tc.id {
					found = true
				}
			}
			if !found {
				t.Fatal("missing station", tc.id)
			}
			second, err := Discover(ctx, cfg)
			if err != nil || !reflect.DeepEqual(first, second) {
				t.Fatal("unstable discovery", err)
			}
			all, err := Collect(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			data := all[tc.id]
			if data["connected"] != true || data["ocpp_version"] != tc.protocol {
				t.Fatalf("bad session telemetry: %#v", data)
			}
			root := "evse/1"
			statusKey := "evse/1/connector/2/status"
			status := "Occupied"
			if tc.protocol == "ocpp1.6" {
				root = "connector/1"
				statusKey = "connector/1/status"
				status = "Charging"
			}
			if data[statusKey] != status {
				t.Fatal("status mapping", data[statusKey])
			}
			for key, want := range map[string]float64{
				"Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh": 1250,
				"Power.Active.Import/all/Outlet/Sample.Periodic/W":            7200,
				"Voltage/L1/Outlet/Sample.Periodic/V":                         230.1,
				"Voltage/L2/Outlet/Sample.Periodic/V":                         229.8,
			} {
				if got := data[root+"/meter/"+key+"/value"]; got != want {
					t.Fatalf("%s: got %v want %v", key, got, want)
				}
			}
			// A delayed CALL arriving after a newer CALL must not roll telemetry back.
			var oldFrame []any
			lines := fixtureLines(t, tc.file)
			if err = json.Unmarshal([]byte(lines[3]), &oldFrame); err != nil {
				t.Fatal(err)
			}
			oldFrame[1] = "delayed-meter"
			p := oldFrame[3].(map[string]any)
			p["meterValue"] = []any{p["meterValue"].([]any)[1]}
			if r := exchange(t, c, oldFrame); r[0] != float64(3) {
				t.Fatal(r)
			}
			all, err = Collect(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := all[tc.id][root+"/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/value"]; got != float64(1250) {
				t.Fatal("delayed CALL overwrote current meter reading", got)
			}
			_ = c.Close()
			deadline := time.Now().Add(time.Second)
			for {
				all, err = Collect(ctx, cfg)
				if err != nil {
					t.Fatal(err)
				}
				if all[tc.id]["connected"] == false {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("disconnect not reflected")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
	items, err = Discover(ctx, cfg)
	if err != nil || len(items) != 3 {
		t.Fatalf("retained station IDs: %#v %v", items, err)
	}
	// Reconnect and change protocol, but keep the same station remote ID.
	c := dialTest(t, srv, "CP16", "ocpp2.1")
	r := exchange(t, c, fixtureLines(t, "testdata/ocpp21.jsonl")[0])
	if r[0] != float64(3) {
		t.Fatal(r)
	}
	all, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all["CP16"]["ocpp_version"] != "ocpp2.1" {
		t.Fatal("reconnect changed identity")
	}
	if _, ok := all["CP16"]["connector/1/status"]; ok {
		t.Fatal("old session data leaked")
	}
}

func TestProtocolErrorsAreNotAcceptedAsTelemetry(t *testing.T) {
	for _, tc := range []struct{ protocol, file string }{
		{"ocpp1.6", "testdata/ocpp16.jsonl"}, {"ocpp2.0.1", "testdata/ocpp201.jsonl"}, {"ocpp2.1", "testdata/ocpp21.jsonl"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			_, srv, cfg := testBridge(t)
			c := dialTest(t, srv, "CP16", tc.protocol)
			expectError(t, exchange(t, c, []any{2, "no-boot", "Heartbeat", map[string]any{}}), "SecurityError")
			format := "FormatViolation"
			if tc.protocol == "ocpp1.6" {
				format = "FormationViolation"
			}
			expectError(t, exchange(t, c, []any{2, "bad-boot", "BootNotification", map[string]any{}}), format)
			items, err := Discover(context.Background(), cfg)
			if err != nil || len(items) != 0 {
				t.Fatal("invalid boot discovered", err)
			}
			boot := fixtureLines(t, tc.file)[0]
			accepted := exchange(t, c, boot)
			if accepted[0] != float64(3) {
				t.Fatal(accepted)
			}
			replayed := exchange(t, c, boot)
			if !reflect.DeepEqual(accepted, replayed) {
				t.Fatal("duplicate was not idempotent")
			}
			bootCall, _ := parseCall([]byte(boot))
			expectError(t, exchange(t, c, []any{2, bootCall.ID, "Heartbeat", map[string]any{}}), "ProtocolError")
			expectError(t, exchange(t, c, []any{2, "unknown", "ImaginaryAction", map[string]any{}}), "NotImplemented")
			var wrong map[string]any
			if tc.protocol == "ocpp1.6" {
				wrong = map[string]any{"chargingStation": map[string]any{"vendorName": "V", "model": "M"}, "reason": "PowerUp"}
			} else {
				wrong = map[string]any{"chargePointVendor": "V", "chargePointModel": "M"}
			}
			expectError(t, exchange(t, c, []any{2, "wrong-version", "BootNotification", wrong}), format)
			var bad map[string]any
			if tc.protocol == "ocpp1.6" {
				bad = map[string]any{"connectorId": 1, "meterValue": []any{map[string]any{"timestamp": "2026-12-26T01:00:00Z", "sampledValue": []any{map[string]any{"value": "NaN"}}}}}
			} else {
				bad = map[string]any{"evseId": 1, "meterValue": []any{map[string]any{"timestamp": "2026-12-26T01:00:00Z", "sampledValue": []any{map[string]any{"value": 1, "unitOfMeasure": map[string]any{"multiplier": 999}}}}}}
			}
			expectError(t, exchange(t, c, []any{2, "invalid-number", "MeterValues", bad}), "PropertyConstraintViolation")
			expectError(t, exchange(t, c, []any{2, "bad-heartbeat", "Heartbeat", map[string]any{"unrecognized": true}}), format)
			var statusFrame []any
			lines := fixtureLines(t, tc.file)
			if err = json.Unmarshal([]byte(lines[2]), &statusFrame); err != nil {
				t.Fatal(err)
			}
			statusFrame[1] = "invalid-date"
			statusFrame[3].(map[string]any)["timestamp"] = "yesterday"
			expectError(t, exchange(t, c, statusFrame), format)
			var meterFrame []any
			if err = json.Unmarshal([]byte(lines[3]), &meterFrame); err != nil {
				t.Fatal(err)
			}
			meterFrame[1] = "wrong-number-type"
			sv := meterFrame[3].(map[string]any)["meterValue"].([]any)[0].(map[string]any)["sampledValue"].([]any)[0].(map[string]any)
			if tc.protocol == "ocpp1.6" {
				sv["value"] = 1250
			} else {
				sv["value"] = "1250"
			}
			expectError(t, exchange(t, c, meterFrame), format)
			all, err := Collect(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			for key := range all["CP16"] {
				if strings.Contains(key, "/meter/") {
					t.Fatal("rejected meter values leaked")
				}
			}
		})
	}
}

func TestAuthenticationNegotiationAndConnectionOwnership(t *testing.T) {
	b, srv, cfg := testBridge(t)
	for _, tc := range []struct {
		name, path, auth, protocol string
		status                     int
	}{
		{"missing basic", "CP16", "", "ocpp1.6", 401},
		{"unknown station", "unknown", "", "ocpp1.6", 404},
		{"wrong password", "CP16", "CP16:wrong", "ocpp1.6", 401},
		{"identity mismatch", "CP16", "CP201:" + testPassword, "ocpp1.6", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := websocket.Dialer{Subprotocols: []string{tc.protocol}}
			h := http.Header{}
			if tc.auth != "" {
				h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(tc.auth)))
			}
			c, r, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ocpp/"+tc.path, h)
			if c != nil {
				c.Close()
			}
			if r != nil {
				defer r.Body.Close()
			}
			if err == nil || r == nil || r.StatusCode != tc.status {
				t.Fatalf("got %v %v", r, err)
			}
		})
	}
	// A supported station without an agreed protocol must get an upgrade then close.
	h := http.Header{"Authorization": []string{"Basic " + base64.StdEncoding.EncodeToString([]byte("CP16:"+testPassword))}}
	d := websocket.Dialer{Subprotocols: []string{"ocpp9"}}
	c, _, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ocpp/CP16", h)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Subprotocol() != "" {
		t.Fatal("negotiated unsupported version")
	}
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err = c.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseProtocolError) {
		t.Fatal("expected close after unnegotiated upgrade", err)
	}
	active := dialTest(t, srv, "CP16", "ocpp1.6")
	d.Subprotocols = []string{"ocpp1.6"}
	duplicate, r, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ocpp/CP16", h)
	if duplicate != nil {
		duplicate.Close()
	}
	if r != nil {
		defer r.Body.Close()
	}
	if err == nil || r == nil || r.StatusCode != 409 {
		t.Fatal("duplicate station session allowed")
	}
	if exchange(t, active, fixtureLines(t, "testdata/ocpp16.jsonl")[0])[0] != float64(3) {
		t.Fatal("original connection lost")
	}
	bad := clone(cfg)
	bad["api_token"] = "wrong"
	if _, err = Discover(context.Background(), bad); err == nil {
		t.Fatal("unauthenticated discovery accepted")
	}
	b.Close()
}

func TestMalformedWireFramesCloseConnection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    int
		payload string
		code    int
	}{
		{"invalid JSON", websocket.TextMessage, `[`, 1002},
		{"object instead of RPC", websocket.TextMessage, `{"action":"Heartbeat"}`, 1002},
		{"wrong frame size", websocket.TextMessage, `[2,"x","Heartbeat",{},0]`, 1002},
		{"null payload", websocket.TextMessage, `[2,"x","Heartbeat",null]`, 1002},
		{"binary", websocket.BinaryMessage, `[2,"x","Heartbeat",{}]`, 1003},
		{"2.1 SEND outside subset", websocket.TextMessage, `[6,"x","NotifyEventStream",{}]`, 1002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, srv, _ := testBridge(t)
			c := dialTest(t, srv, "CP21", "ocpp2.1")
			if err := c.WriteMessage(tc.kind, []byte(tc.payload)); err != nil {
				t.Fatal(err)
			}
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			_, _, err := c.ReadMessage()
			if !websocket.IsCloseError(err, tc.code) {
				t.Fatalf("got %v want close %d", err, tc.code)
			}
		})
	}
}

func TestDriverRejectsInvalidSourcesSnapshotsAndCancellation(t *testing.T) {
	for _, cfg := range []map[string]any{{}, {"bridge_url": "ws://localhost", "api_token": "x"}, {"bridge_url": "http://user:pass@localhost", "api_token": "x"}, {"bridge_url": "http://localhost/api", "api_token": "x"}, {"bridge_url": "http://localhost?token=x", "api_token": "x"}, {"bridge_url": "http://localhost"}} {
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatalf("accepted %#v", cfg)
		}
	}
	station := stationSnapshot{ID: "CP16", Protocol: "ocpp1.6", LastSeen: time.Now(), Telemetry: map[string]any{}}
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"not json", "oops", 200}, {"wrong envelope", `{"version":2}`, 200}, {"unauthorized", "", 401}, {"redirect", "", 302},
		{"duplicate", marshal(snapshot{Version: 1, GeneratedAt: time.Now(), Stations: []stationSnapshot{station, station}}), 200},
		{"stale bridge", marshal(snapshot{Version: 1, GeneratedAt: time.Now().Add(-time.Hour), Stations: []stationSnapshot{station}}), 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == 302 {
					w.Header().Set("Location", "http://127.0.0.1:1/")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			cfg := map[string]any{"bridge_url": srv.URL, "api_token": testToken}
			if _, err := Discover(context.Background(), cfg); err == nil {
				t.Fatal("bad snapshot accepted")
			}
			if _, err := Collect(context.Background(), cfg); err == nil {
				t.Fatal("bad snapshot collected")
			}
		})
	}
	_, srv, cfg := testBridge(t)
	_ = srv
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Collect(ctx, cfg); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestMeterSemanticRejectionsAndDefaultUnits(t *testing.T) {
	_, srv, cfg := testBridge(t)
	c := dialTest(t, srv, "RDAM|123", "ocpp1.6")
	exchange(t, c, fixtureLines(t, "testdata/ocpp16.jsonl")[0])
	for i, sample := range []map[string]any{{"value": "0x1p3"}, {"value": "Inf"}, {"value": "signed", "format": "SignedData"}, {"value": "1e309"}} {
		payload := map[string]any{"connectorId": 1, "meterValue": []any{map[string]any{"timestamp": "2026-12-26T01:00:00Z", "sampledValue": []any{sample}}}}
		expectError(t, exchange(t, c, []any{2, fmt.Sprint("bad", i), "MeterValues", payload}), "PropertyConstraintViolation")
	}
	payload := map[string]any{"connectorId": 0, "meterValue": []any{map[string]any{"timestamp": "2026-12-26T01:00:00Z", "sampledValue": []any{map[string]any{"value": "-2.5"}}}}}
	if r := exchange(t, c, []any{2, "default", "MeterValues", payload}); r[0] != float64(3) {
		t.Fatal(r)
	}
	all, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if all["RDAM|123"]["connector/0/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/value"] != float64(-2.5) {
		t.Fatal("default measurand/unit mapping")
	}
	payload["connectorId"] = -1
	expectError(t, exchange(t, c, []any{2, "negative-id", "MeterValues", payload}), "PropertyConstraintViolation")
}

func TestBridgeConfigurationLimits(t *testing.T) {
	for _, tc := range []struct {
		token     string
		creds     map[string]stationCredential
		heartbeat int
	}{
		{"short", map[string]stationCredential{"CP16": {Password: testPassword}}, 60},
		{testToken, map[string]stationCredential{}, 60},
		{testToken, map[string]stationCredential{"bad:id": {Password: testPassword}}, 60},
		{testToken, map[string]stationCredential{"CP16": {Password: "short"}}, 60},
		{testToken, map[string]stationCredential{"CP16": {Password: testPassword, Protocols: []string{"ocpp9"}}}, 60},
		{testToken, map[string]stationCredential{"CP16": {Password: testPassword}}, 1},
	} {
		if _, err := newBridge(tc.token, tc.creds, tc.heartbeat); err == nil {
			t.Fatal("invalid bridge configuration accepted")
		}
	}
	if _, ok := Schema()["properties"].(map[string]any)["source_id"]; ok {
		t.Fatal("driver must leave source_id to runtime")
	}
}

// Verify fixture types independently, so accidentally converting 1.6 strings to
// 2.x numeric samples cannot silently turn a cross-version test into a tautology.
func TestFixtureMeterValueTypes(t *testing.T) {
	for _, file := range []string{"ocpp16", "ocpp201", "ocpp21"} {
		var frame []any
		lines := fixtureLines(t, "testdata/"+file+".jsonl")
		if err := json.Unmarshal([]byte(lines[3]), &frame); err != nil {
			t.Fatal(err)
		}
		p := frame[3].(map[string]any)
		v := p["meterValue"].([]any)[0].(map[string]any)["sampledValue"].([]any)[0].(map[string]any)["value"]
		if file == "ocpp16" {
			if _, ok := v.(string); !ok {
				t.Fatal("1.6 sample must be string")
			}
		} else {
			if _, ok := v.(float64); !ok {
				t.Fatal("2.x sample must be number")
			}
		}
	}
}
