package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	native "github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/bluez"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/gateway"
)

func TestIndependentPythonBridge(t *testing.T) {
	cmd := exec.Command("python3", "live/sim.py")
	cmd.Env = append(os.Environ(), "BLE_SIM_PORT=0", "BLE_BRIDGE_TOKEN=integration-only")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	port := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			port <- scanner.Text()
		}
	}()
	var p string
	select {
	case p = <-port:
	case <-time.After(3 * time.Second):
		t.Fatal("simulator startup timeout")
	}
	body, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	fixture.Config["bridge_url"] = "http://127.0.0.1:" + p
	fixture.Config["bridge_token"] = "integration-only"
	for i := 0; i < 3; i++ {
		start := time.Now()
		devices, err := Discover(context.Background(), fixture.Config)
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(start) > 4*time.Second {
			t.Fatal("discovery exceeded 4 seconds")
		}
		if len(devices) != 1 || devices[0].ID != fixture.RemoteID {
			t.Fatalf("unexpected devices %#v", devices)
		}
		values, err := Collect(context.Background(), fixture.Config)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(values[fixture.RemoteID], fixture.Expected) {
			t.Fatalf("got %#v want %#v", values, fixture.Expected)
		}
	}
	fixture.Config["bridge_token"] = "wrong"
	if _, err = Discover(context.Background(), fixture.Config); err == nil {
		t.Fatal("unauthorized discovery succeeded")
	}
	fixture.Config["bridge_token"] = "integration-only"
	fixture.Config["characteristics"].([]any)[0].(map[string]any)["uuid"] = "00002a6f-0000-1000-8000-00805f9b34fb"
	if _, err = Collect(context.Background(), fixture.Config); err == nil {
		t.Fatal("missing characteristic succeeded")
	}
}

type gatewayBackend struct{}

func (gatewayBackend) Discover(context.Context, string, time.Duration) ([]native.Device, error) {
	return []native.Device{{ID: "C0:FF:EE:00:00:01"}}, nil
}
func (gatewayBackend) Read(context.Context, string, []string) (map[string][]byte, error) {
	return map[string][]byte{"00002a6e-0000-1000-8000-00805f9b34fb": {0x2e, 0x09}}, nil
}
func TestRealGatewayHandler(t *testing.T) {
	srv := httptest.NewServer(gateway.Handler(gatewayBackend{}, "unit-only"))
	defer srv.Close()
	cfg := map[string]any{"bridge_url": srv.URL, "bridge_token": "unit-only", "scan_seconds": 1, "characteristics": []any{map[string]any{"uuid": "00002a6e-0000-1000-8000-00805f9b34fb", "name": "temperature_c", "type": "int16", "scale": 0.01}}}
	values, err := Collect(context.Background(), cfg)
	if err != nil || values["C0:FF:EE:00:00:01"]["temperature_c"] != 23.5 {
		t.Fatalf("%#v %v", values, err)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/v1/read", strings.NewReader(`{"address":"invalid","uuids":[]}`))
	req.Header.Set("Authorization", "Bearer unit-only")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatal(res.Status)
	}
	cfg["bridge_token"] = "wrong"
	if _, err = Collect(context.Background(), cfg); err == nil {
		t.Fatal("unauthorized read succeeded")
	}
}
func TestBridgeTimeoutAndMissingRaw(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Write([]byte(`{"devices":[]}`))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), map[string]any{"bridge_url": srv.URL, "bridge_timeout_ms": 100}); err == nil {
		t.Fatal("expected timeout")
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"raw":{}}`)) }))
	defer srv2.Close()
	c, _ := clientFor(map[string]any{"bridge_url": srv2.URL})
	if _, err := c.read(context.Background(), "C0:FF:EE:00:00:01", []characteristic{{UUID: "x"}}); err == nil {
		t.Fatal("expected missing raw error")
	}
}
