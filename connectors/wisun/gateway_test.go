package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/wisun/internal/bridge"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestDefaultBuildIndependentPythonSimulator(t *testing.T) {
	var c struct {
		Config   map[string]any `json:"config"`
		Remote   string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strings.Split(listener.Addr().String(), ":")[1]
	listener.Close()
	cmd := exec.Command("python3", "-u", "live/sim.py")
	cmd.Env = append(os.Environ(), "PORT="+port, "WSBR_BRIDGE_TOKEN="+c.Config["gateway_token"].(string))
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	c.Config["gateway_url"] = "http://127.0.0.1:" + port
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", "127.0.0.1:"+port, 50*time.Millisecond)
		if e == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("simulator failed to start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for round := 0; round < 5; round++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		devices, e := Discover(ctx, c.Config)
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		found := false
		for _, d := range devices {
			if d.ID == c.Remote {
				found = true
			}
		}
		if !found {
			cancel()
			t.Fatal("case remote device missing")
		}
		data, e := Collect(ctx, c.Config)
		cancel()
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(data[c.Remote])
		var got map[string]any
		json.Unmarshal(b, &got)
		for k, want := range c.Expected {
			if got[k] != want {
				t.Fatalf("round %d %s got %v want %v", round, k, got[k], want)
			}
		}
	}
	h := newHandler(sdk.ConnectorInfo{})
	listed, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(c.Config), Page: 1, PageSize: 10})
	if e != nil || listed.Total != 2 {
		t.Fatalf("SDK discover: %v %v", listed, e)
	}
	c.Config["gateway_token"] = "wrong"
	if _, e = Collect(context.Background(), c.Config); e == nil || !strings.Contains(e.Error(), "401") {
		t.Fatalf("auth failure not propagated: %v", e)
	}
}

func TestRealBridgeReadsDBusAndRejectsUnsafeRequests(t *testing.T) {
	upstream := sampleBus(t)
	cfg := upstream.start(t)
	server := httptest.NewServer(bridge.Handler(cfg["bus_socket"].(string), "test-runtime-token"))
	defer server.Close()
	remote := map[string]any{"gateway_url": server.URL, "gateway_token": "test-runtime-token", "gateway_allow_http": true}
	for i := 0; i < 3; i++ {
		data, err := Collect(context.Background(), remote)
		if err != nil {
			t.Fatal(err)
		}
		if data["eui64:0011223344556601"]["rssi_dbm"] != -46 {
			t.Fatal(data)
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		req, _ := http.NewRequest(method, server.URL+bridge.Path, nil)
		req.Header.Set("Authorization", "Bearer test-runtime-token")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 405 {
			t.Fatal(resp.StatusCode)
		}
	}
	// The bridge forwards only fixed read-only properties, never caller-selected names.
	req, _ := http.NewRequest("GET", server.URL+bridge.Path+"?property=Gtks", nil)
	req.Header.Set("Authorization", "Bearer test-runtime-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatal(resp.StatusCode)
	}
}

func TestRemoteInvalidSnapshotsAndRedirect(t *testing.T) {
	for _, body := range []string{`{}`, `{"version":2}`, `{"version":1,"properties":{"HwAddress":{"signature":"ay","value":"AA=="}}}`, strings.Repeat("x", (1<<20)+1)} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		_, err := Collect(context.Background(), map[string]any{"gateway_url": s.URL, "gateway_token": "t", "gateway_allow_http": true})
		s.Close()
		if err == nil {
			t.Fatal("bad snapshot accepted")
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "https://example.invalid", 302) }))
	defer s.Close()
	if _, err := Collect(context.Background(), map[string]any{"gateway_url": s.URL, "gateway_token": "t", "gateway_allow_http": true}); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatal(err)
	}
	for _, cfg := range []map[string]any{{"gateway_url": "http://sim-wisun:8080", "gateway_token": "x"}, {"gateway_url": "https://user:pass@host", "gateway_token": "x"}, {"gateway_url": "https://host"}} {
		if _, err := parseWSBRConfig(cfg); err == nil {
			t.Fatal("bad remote config accepted")
		}
	}
}

func TestRemoteTimeoutAndTLSVerification(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	_, err := Collect(ctx, map[string]any{"gateway_url": s.URL, "gateway_token": "t", "gateway_allow_http": true})
	cancel()
	s.Close()
	if err == nil {
		t.Fatal("timeout ignored")
	}
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer tlsServer.Close()
	if _, err = Collect(context.Background(), map[string]any{"gateway_url": tlsServer.URL, "gateway_token": "t"}); err == nil {
		t.Fatal("untrusted TLS certificate accepted")
	}
}
