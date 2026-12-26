package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func queryConfig(server *httptest.Server) map[string]any {
	return map[string]any{"rest_url": server.URL, "key_expr": "thingspanel/demo/**"}
}

func TestQueryDiscoverCollectAndRefresh(t *testing.T) {
	initial, updated := fixture(t, "query.json"), fixture(t, "query-updated.json")
	var changed atomic.Bool
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/thingspanel/demo/**" || r.URL.RawQuery != "" || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("wrong Zenoh REST request: %s %s accept=%s", r.Method, r.URL, r.Header.Get("Accept"))
			http.Error(w, "bad request", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if changed.Load() {
			_, _ = w.Write(updated)
		} else {
			_, _ = w.Write(initial)
		}
	}))
	defer server.Close()
	cfg := queryConfig(server)
	cfg["bearer_token"], cfg["source_id"] = "local-test", "source-a"
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 4 {
		t.Fatalf("Discover = %+v, %v", devices, err)
	}
	if devices[0].ID != "thingspanel/demo/blob" || devices[3].ID != "thingspanel/demo/temperature" {
		t.Fatalf("IDs must be sorted full keys: %+v", devices)
	}
	data, err := Collect(context.Background(), cfg) // Same access point; no remote_id.
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range devices {
		if _, ok := data[device.ID]; !ok {
			t.Fatalf("discovery ID has no telemetry: %s", device.ID)
		}
	}
	temp := data["thingspanel/demo/temperature"]
	if temp["temperature"] != json.Number("21.5") || temp["sequence"] != json.Number("9007199254740993") || temp["active"] != true {
		t.Fatalf("payload was corrupted: %#v", temp)
	}
	encoded, _ := json.Marshal(temp)
	if !strings.Contains(string(encoded), `"sequence":9007199254740993`) {
		t.Fatalf("integer precision lost: %s", encoded)
	}
	if data["thingspanel/demo/status"]["value"] != "ready" || data["thingspanel/demo/blob"]["value"] != "AAEC/w==" || data["thingspanel/demo/empty"]["value"] != nil {
		t.Fatalf("text/base64/null mapping failed: %#v", data)
	}
	meta := temp["_zenoh"].(map[string]any)
	if meta["timestamp"] != "1234567890/0123456789abcdef" || meta["encoding"] != "application/json" || meta["deleted"] != false {
		t.Fatalf("missing original metadata: %#v", meta)
	}
	changed.Store(true)
	again, err := Discover(context.Background(), cfg)
	if err != nil || !reflect.DeepEqual(again, devices) {
		t.Fatalf("IDs changed with payload: %+v %v", again, err)
	}
	data, err = Collect(context.Background(), cfg)
	if err != nil || data["thingspanel/demo/temperature"]["temperature"] != json.Number("24.75") {
		t.Fatalf("did not read changed resource: %#v, %v", data, err)
	}
	if requests.Load() != 4 {
		t.Fatal("each operation must query the upstream")
	}
}

func TestQueryNegativeResponses(t *testing.T) {
	valid := `{"key":"thingspanel/demo/x","value":1,"encoding":"application/json","timestamp":null}`
	cases := []struct {
		name, contentType, body, want string
		status                        int
	}{
		{"auth", "application/json", `secret response`, "HTTP 401", 401},
		{"unavailable", "application/json", `[]`, "HTTP 503", 503},
		{"redirect", "text/html", "", "HTTP 302", 302},
		{"html", "text/html", `[]`, "Content-Type", 200},
		{"bad-json", "application/json", `[`, "sample array", 200},
		{"object", "application/json", `{"devices":[]}`, "sample array", 200},
		{"null", "application/json", `null`, "sample array", 200},
		{"trailing", "application/json", `[] {}`, "sample array", 200},
		{"error-sample", "application/json", `[{"key":"ERROR","value":"upstream failure","encoding":"text/plain"}]`, "ERROR", 200},
		{"missing-value", "application/json", `[{"key":"thingspanel/demo/x","encoding":"text/plain"}]`, "requires encoding and value", 200},
		{"missing-encoding", "application/json", `[{"key":"thingspanel/demo/x","value":1}]`, "requires encoding and value", 200},
		{"wildcard-key", "application/json", `[{"key":"thingspanel/**","value":1,"encoding":"application/json"}]`, "concrete", 200},
		{"empty-key", "application/json", `[{"key":"","value":1,"encoding":"application/json"}]`, "concrete", 200},
		{"wrong-value-type", "application/json", `[{"key":2,"value":1,"encoding":"application/json"}]`, "malformed", 200},
		{"duplicate", "application/json", "[" + valid + "," + valid + "]", "duplicate", 200},
		{"too-large", "application/json", strings.Repeat(" ", maxZenohResponse+1), "4 MiB", 200},
		{"too-many", "application/json", "[" + strings.Repeat(valid+",", maxZenohSamples) + valid + "]", "10000", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.Header().Set("Location", "/login")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			cfg := queryConfig(server)
			if _, err := Discover(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Discover error = %v, want %s", err, tc.want)
			}
			if data, err := Collect(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), tc.want) || data != nil {
				t.Fatalf("Collect = %#v, %v, want %s", data, err, tc.want)
			}
		})
	}
}

func TestReservedPayloadField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"key":"a/b","value":{"_zenoh":9},"encoding":"application/json"}]`)
	}))
	defer server.Close()
	if data, err := Collect(context.Background(), queryConfig(server)); err == nil || data != nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("payload must not overwrite metadata: %v %v", data, err)
	}
}

func streamServer(t *testing.T, events []byte, keepOpen bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") != "text/event-stream" || r.URL.Path != "/thingspanel/demo/**" {
			t.Errorf("wrong subscribe request")
			http.Error(w, "wrong subscribe request", 400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		_, _ = w.Write(events)
		w.(http.Flusher).Flush()
		if keepOpen {
			<-r.Context().Done()
		}
	}))
}

func subscribeConfig(server *httptest.Server) map[string]any {
	cfg := queryConfig(server)
	cfg["mode"], cfg["window_ms"], cfg["timeout_ms"] = "subscribe", 100, 1000
	return cfg
}

func TestSSEDiscoverCollectPUTAndDELETE(t *testing.T) {
	server := streamServer(t, fixture(t, "events.sse"), true)
	defer server.Close()
	cfg := subscribeConfig(server)
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "thingspanel/demo/temperature" {
		t.Fatalf("deleted resources must not be discovered: %+v %v", devices, err)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil || len(data) != 2 {
		t.Fatalf("Collect = %#v, %v", data, err)
	}
	if data[devices[0].ID]["temperature"] != json.Number("24.75") {
		t.Fatal("last PUT must win within the window")
	}
	deleted := data["thingspanel/demo/status"]
	if deleted["_zenoh"].(map[string]any)["deleted"] != true || len(deleted) != 1 {
		t.Fatalf("DELETE must clear telemetry payload: %#v", deleted)
	}
}

func TestSSENegativeResponses(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"invalid-json", "event: PUT\ndata: {bad}\n\n", "malformed"},
		{"invalid-event", "event: UPDATE\ndata: {}\n\n", "PUT or DELETE"},
		{"invalid-sample", "event: PUT\ndata: {}\n\n", "concrete"},
		{"line-limit", "data: " + strings.Repeat("x", maxZenohLine+1), "token too long"},
		{"frame-limit", strings.Repeat("data: "+strings.Repeat("x", 1000)+"\n", 1100), "1 MiB"},
		{"body-limit", strings.Repeat(":"+strings.Repeat("x", 1000)+"\n", 4200), "4 MiB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := streamServer(t, []byte(tc.body), true)
			defer server.Close()
			cfg := subscribeConfig(server)
			cfg["window_ms"] = 800
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Collect = %v %v, want %s", data, err, tc.want)
			}
		})
	}
}

func TestSSEFramingAndDisconnect(t *testing.T) {
	body := "\ufeff: comment\r\nretry: 100\r\nid: 1\r\nevent: PUT\r\ndata: {\r\ndata: \"key\":\"a/b\",\"value\":42,\"encoding\":\"application/json\"}\r\n\r\n"
	samples, err := readZenohSSE(strings.NewReader(body))
	if err != nil || len(samples) != 1 || string(samples["a/b"].Value) != "42" {
		t.Fatalf("multiline/CRLF/BOM handling: %v %v", samples, err)
	}
	server := streamServer(t, fixture(t, "events.sse"), false)
	defer server.Close()
	if _, err := Discover(context.Background(), subscribeConfig(server)); err == nil || !strings.Contains(err.Error(), "disconnected") {
		t.Fatalf("early EOF must not masquerade as completed window: %v", err)
	}
	server2 := streamServer(t, []byte(": keepalive\n\n"), true)
	defer server2.Close()
	data, err := Collect(context.Background(), subscribeConfig(server2))
	if err != nil || len(data) != 0 {
		t.Fatalf("quiet window should be empty, not invent data: %v %v", data, err)
	}
}

func TestCancellationAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	cfg := queryConfig(server)
	cfg["timeout_ms"] = 100
	if _, err := Collect(context.Background(), cfg); err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("query must time out: %v", err)
	}
	stream := streamServer(t, []byte(": waiting\n\n"), true)
	defer stream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if data, err := Collect(ctx, subscribeConfig(stream)); !errors.Is(err, context.DeadlineExceeded) || data != nil {
		t.Fatalf("parent deadline cannot be treated as successful SSE window: %v %v", data, err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := Discover(ctx2, queryConfig(server)); !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation ignored: %v", err)
	}
}

func TestConfigurationValidation(t *testing.T) {
	cases := []map[string]any{
		{}, {"rest_url": "file:///tmp/x"}, {"rest_url": "http://user:password@localhost:8000"},
		{"rest_url": "http://localhost:8000/prefix"}, {"rest_url": "http://localhost:8000?x=1"},
		{"rest_url": "http://localhost:8000#fragment"}, {"rest_url": "http://localhost:8000?"},
		{"rest_url": 2}, {"key_expr": ""}, {"key_expr": "/a/**"}, {"key_expr": "a//b"},
		{"key_expr": "a/"}, {"key_expr": "a?x=1"}, {"key_expr": "a/%2F"}, {"key_expr": "a/中文"},
		{"key_expr": "a/../b"}, {"mode": "invalid"}, {"mode": 1}, {"bearer_token": "x\r\ny"},
		{"timeout_ms": "100"}, {"timeout_ms": 0}, {"timeout_ms": 12001}, {"timeout_ms": 100.5},
		{"timeout_ms": json.Number("9007199254740993")}, {"window_ms": -1},
		{"mode": "subscribe", "timeout_ms": 100, "window_ms": 100},
	}
	for i, override := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			cfg := map[string]any{"rest_url": "http://localhost:8000", "key_expr": "a/**"}
			for key, val := range override {
				cfg[key] = val
			}
			if i == 0 {
				cfg = nil
			}
			if _, err := Discover(context.Background(), cfg); err == nil {
				t.Fatalf("invalid config accepted: %#v", cfg)
			}
		})
	}
	if _, err := parseZenohConfig(map[string]any{"rest_url": "http://localhost:8000/", "key_expr": "a/**", "timeout_ms": json.Number("12000"), "window_ms": float64(1000)}); err != nil {
		t.Fatalf("valid JSON config rejected: %v", err)
	}
	schema := Schema()
	if _, exists := schema["properties"].(map[string]any)["source_id"]; exists {
		t.Fatal("source_id belongs to the runtime")
	}
	if _, exists := schema["properties"].(map[string]any)["remote_id"]; exists {
		t.Fatal("driver must operate on the access point")
	}
}

func TestRuntimeUsesStableResourceKey(t *testing.T) {
	response := fixture(t, "query.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(response)
	}))
	defer server.Close()
	cfg := queryConfig(server)
	cfg["source_id"] = "a"
	h := newHandler(sdk.ConnectorInfo{})
	request := sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10}
	first, err := h.ListDevices(context.Background(), request)
	if err != nil || first.Total != 4 || len(first.List) != 4 {
		t.Fatalf("runtime discovery: %+v %v", first, err)
	}
	for _, device := range first.List {
		config := parseMap(device.ProtocolConfig)
		id := value(config, "remote_id")
		if id == "" || device.DeviceNumber != deviceNumber("a", id) {
			t.Fatal("runtime binding lost stable resource ID")
		}
	}
	cfg["source_id"] = "b"
	request.Voucher = marshal(cfg)
	second, err := h.ListDevices(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range first.List {
		for _, b := range second.List {
			if a.DeviceNumber == b.DeviceNumber {
				t.Fatal("different access points must remain isolated")
			}
		}
	}
}

// Set ZENOH_LIVE_URL only for a router you are authorized to read. This test
// never publishes, creates storage or changes an upstream device.
func TestLiveZenohREST(t *testing.T) {
	endpoint := os.Getenv("ZENOH_LIVE_URL")
	if endpoint == "" {
		t.Skip("set ZENOH_LIVE_URL to opt into an actual router read")
	}
	key := os.Getenv("ZENOH_LIVE_KEY_EXPR")
	if key == "" {
		key = "thingspanel/demo/**"
	}
	cfg := map[string]any{"rest_url": endpoint, "key_expr": key}
	if token := os.Getenv("ZENOH_LIVE_BEARER_TOKEN"); token != "" {
		cfg["bearer_token"] = token
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	devices, err := Discover(ctx, cfg)
	if err != nil || len(devices) == 0 {
		t.Fatalf("live Discover must return stored/queryable resources: %v %v", devices, err)
	}
	data, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range devices {
		if _, exists := data[device.ID]; !exists {
			t.Fatalf("live resource disappeared between discovery and collection: %s", device.ID)
		}
	}
	t.Logf("read %d actual resources via Discover and Collect", len(devices))
}
