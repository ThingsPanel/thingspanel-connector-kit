package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverCollectCandumpSample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.log")
	if err := os.WriteFile(path, []byte(candumpSample), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"source_type": "candump_file", "file_path": path, "source_id": "truck-17"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "sa-00" || devices[0].Name != "J1939 ECU 00" {
		t.Fatalf("unexpected stable discovery result: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{"sa-00": {
		"engine_speed_rpm":              1000.0,
		"engine_coolant_temperature_c":  85.0,
		"engine_oil_pressure_kpa":       400.0,
		"wheel_based_vehicle_speed_kph": 50.0,
	}}
	if !reflect.DeepEqual(readings, want) {
		t.Fatalf("readings = %#v, want %#v", readings, want)
	}
}

func TestDiscoverCollectRejectsInvalidOrUnsupportedFrames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "negative.log")
	data := "(1700000000.000000) can0 18F00400#FFFFFFFFFFFFFFFF\n" + // unavailable SPNs
		"(1700000000.000001) can0 18FEEE00#FFFFFFFFFFFFFFFF\n" +
		"(1700000000.000002) can0 18FEFF01#FFFFFFFFFFFFFFFF\n" + // unsupported PGN
		"(1700000000.000003) can0 00000123#FFFFFFFF\n" + // 11-bit CAN ID
		"not a candump record\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"source_type": "candump_file", "file_path": path}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "sa-00" {
		t.Fatalf("unavailable but supported frames should still identify ECU, got %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(readings) != 0 {
		t.Fatalf("unavailable, unsupported, and malformed frames must not become telemetry: %#v", readings)
	}
}

func TestCandumpParserRejectsMalformedPayload(t *testing.T) {
	for _, line := range []string{
		"(1.0) can0 18F00400#0",
		"(1.0) can0 18F00400#001122334455667788",
		"(1.0) can0 18F00400#GG",
	} {
		if _, _, err := parseCandumpLine(line); err == nil {
			t.Errorf("expected malformed line error for %q", line)
		}
	}
}

func TestDiscoverCollectCandumpTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		fmt.Fprint(conn, "(1700000000.000000) can0 18FEEE2A#64FFFFFFFFFFFFFF\n")
	}()
	cfg := map[string]any{"source_type": "candump_tcp", "tcp_address": listener.Addr().String(), "read_window_ms": 500}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "sa-2a" {
		t.Fatalf("unexpected TCP discovery result: %#v", devices)
	}
}

func TestLiveCandumpSimulator(t *testing.T) {
	if os.Getenv("J1939_LIVE_SIM") != "1" {
		t.Skip("set J1939_LIVE_SIM=1 and start live/sim.py")
	}
	var fixture struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	bytes, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bytes, &fixture); err != nil {
		t.Fatal(err)
	}
	// The deployed case uses the orchestrator's sim-j1939 alias. A local process
	// test maps that same simulator to its loopback listener.
	fixture.Config["tcp_address"] = "127.0.0.1:29539"
	devices, err := Discover(context.Background(), fixture.Config)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range devices {
		if d.ID == fixture.RemoteID {
			found = true
		}
	}
	if !found {
		t.Fatalf("remote ID %q not discovered, got %#v", fixture.RemoteID, devices)
	}
	readings, err := Collect(context.Background(), fixture.Config)
	if err != nil {
		t.Fatal(err)
	}
	actual := readings[fixture.RemoteID]
	for key, want := range fixture.Expected {
		if got, ok := actual[key]; !ok || got != want {
			t.Errorf("%s = %#v, want %#v; all readings: %#v", key, got, want, readings)
		}
	}
}

const candumpSample = `(1700000000.000000) can0 18F00400#000000401F000000
(1700000000.100000) can0 18FEEE00#7DFFFFFFFFFFFFFF
(1700000000.200000) can0 18FEEF00#00000064FFFFFFFF
(1700000000.300000) can0 18FEF100#000032FFFFFFFFFF
`
