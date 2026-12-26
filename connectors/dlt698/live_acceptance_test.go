package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestLiveSimulatorDiscoverCollectRepeated(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	cmd := exec.Command("python3", "live/sim.py")
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Skipf("python3 simulator unavailable: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	readyBy := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(readyBy) {
			t.Fatalf("simulator did not start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	cfg := map[string]any{
		"host": "127.0.0.1", "port": port, "server_address": "000000000001",
		"logical_address": 0, "client_address": 0, "timeout_ms": 1000,
		"source_id": "lab-dlt698",
		"points":    []any{map[string]any{"name": "active_power", "oad": "00100200", "scale": 0.1}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(devices) != 1 || devices[0].ID != "dlt698-000000000001" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
	for i := 0; i < 3; i++ {
		readings, err := Collect(ctx, cfg)
		if err != nil {
			t.Fatalf("Collect pass %d: %v", i+1, err)
		}
		if got := readings[devices[0].ID]["active_power"]; got != float64(123.4) {
			t.Fatalf("Collect pass %d value=%#v, want 123.4", i+1, got)
		}
	}
}
