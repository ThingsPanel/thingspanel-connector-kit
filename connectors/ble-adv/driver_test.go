//go:build !fleetlab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sampleGateway(t *testing.T, output string, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, output)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestDiscoverCollectFromOfflineAdvertisementSample(t *testing.T) {
	sample, err := os.ReadFile("samples/advertisements.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"bridge_url": sampleGateway(t, "["+strings.Join(strings.FieldsFunc(strings.TrimSpace(string(sample)), func(r rune) bool { return r == '\n' }), ",")+"]", http.StatusOK), "scan_timeout": 1}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "c0:ff:ee:00:00:01" || devices[1].ID != "c0:ff:ee:00:00:02" {
		t.Fatalf("unexpected stable discovery IDs: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	beacon := readings[devices[0].ID]
	if beacon["ibeacon_uuid"] != "e2c56db5-dffb-48d2-b060-d0f5a71096e0" || beacon["ibeacon_major"] != 42 || beacon["ibeacon_minor"] != 7 || beacon["ibeacon_tx_power_dbm"] != -59 {
		t.Fatalf("incorrect iBeacon decode: %#v", beacon)
	}
	other := readings[devices[1].ID]
	if other["rssi_dbm"] != -71 || other["advertised_name"] != "EnvTag" || other["service_data_hex"].(map[string]string)["0000180f-0000-1000-8000-00805f9b34fb"] != "64" {
		t.Fatalf("incorrect manufacturer/service telemetry: %#v", other)
	}
}

func TestDiscoverAndCollectRejectBadBridgeAndTimeout(t *testing.T) {
	cfg := map[string]any{"bridge_url": sampleGateway(t, "", http.StatusBadGateway), "scan_timeout": 1}
	if _, err := Discover(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "BLE gateway returned HTTP 502") {
		t.Fatalf("expected bridge failure, got %v", err)
	}
	if _, err := Collect(context.Background(), map[string]any{"scan_timeout": 61}); err == nil {
		t.Fatal("expected invalid timeout error")
	}
}

func TestParseIBeaconRejectsMalformedAndDecodesSignedPower(t *testing.T) {
	got, ok := parseIBeacon("0215e2c56db5dffb48d2b060d0f5a71096e0002a0007c5")
	if !ok || !reflect.DeepEqual(got, iBeaconFields{UUID: "e2c56db5-dffb-48d2-b060-d0f5a71096e0", Major: 42, Minor: 7, TxPower: -59}) {
		t.Fatalf("decode result %#v, %v", got, ok)
	}
	if _, ok = parseIBeacon("021501"); ok {
		t.Fatal("malformed payload must be rejected")
	}
}

func TestRemoteGatewayFeedsDefaultDiscoverAndCollect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timeout") != "1" || r.URL.Query().Get("adapter") != "hci0" {
			http.Error(w, "bad scan request", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `[{"address":"c0:ff:ee:00:00:01","name":"Lab iBeacon","rssi":-57,"manufacturer_data":{"76":"0215e2c56db5dffb48d2b060d0f5a71096e0002a0007c5"},"service_data":{}}]`)
	}))
	defer server.Close()
	cfg := map[string]any{"bridge_url": server.URL + "/scan", "adapter": "hci0", "scan_timeout": 1}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "c0:ff:ee:00:00:01" {
		t.Fatalf("remote Discover failed: %#v, %v", devices, err)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil || readings[devices[0].ID]["ibeacon_major"] != 42 || readings[devices[0].ID]["ibeacon_minor"] != 7 {
		t.Fatalf("remote Collect failed: %#v, %v", readings, err)
	}
}

func TestIndependentPythonSimulator(t *testing.T) {
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["bridge_url"] != "http://sim-ble-adv:8765/scan" {
		t.Fatal("unexpected deployment URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-u", "live/sim.py", "--port", "0")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	var ready struct {
		Port int `json:"port"`
	}
	if err := json.NewDecoder(out).Decode(&ready); err != nil {
		t.Fatal(err)
	}
	// Substitute only the Docker DNS address with the isolated local test port.
	c.Config["bridge_url"] = fmt.Sprintf("http://127.0.0.1:%d/scan", ready.Port)
	for i := 0; i < 4; i++ {
		started := time.Now()
		ds, err := Discover(ctx, c.Config)
		if err != nil || len(ds) != 1 || ds[0].ID != c.RemoteID {
			t.Fatalf("discovery %d: %v %v", i, ds, err)
		}
		if time.Since(started) >= 4*time.Second {
			t.Fatal("discovery exceeded 4 seconds")
		}
		readings, err := Collect(ctx, c.Config)
		if err != nil {
			t.Fatal(err)
		}
		for k, want := range c.Expected {
			if fmt.Sprint(readings[c.RemoteID][k]) != fmt.Sprint(want) {
				t.Fatalf("round %d: %s=%v want %v", i, k, readings[c.RemoteID][k], want)
			}
		}
	}
}

func TestRemoteGatewayErrors(t *testing.T) {
	for _, endpoint := range []string{"", "file:///scan", sampleGateway(t, "invalid", 200)} {
		if _, err := Discover(context.Background(), map[string]any{"bridge_url": endpoint}); err == nil {
			t.Fatalf("expected error for %q", endpoint)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Collect(ctx, map[string]any{"bridge_url": "http://127.0.0.1:1/scan"}); err == nil {
		t.Fatal("expected cancellation")
	}
}
