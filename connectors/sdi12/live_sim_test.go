//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestFleetLabSDI12SimulatorRepeatDiscoveryCollection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	script := filepath.Join("live", "sim.py")
	cmd := exec.Command("python3", script, "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })

	endpoint := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.Now().Add(4 * time.Second)
	for {
		conn, dialErr := net.DialTimeout("tcp", endpoint, 50*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("simulator did not listen within 4 seconds: %v", dialErr)
		}
		time.Sleep(20 * time.Millisecond)
	}

	caseBytes, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &sample); err != nil {
		t.Fatal(err)
	}
	sample.Config["bridge_host"] = "127.0.0.1"
	sample.Config["bridge_port"] = port

	for round := 0; round < 3; round++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		devices, err := Discover(ctx, sample.Config)
		if err != nil {
			cancel()
			t.Fatalf("round %d Discover: %v", round, err)
		}
		if len(devices) != 1 || devices[0].ID != sample.RemoteID {
			cancel()
			t.Fatalf("round %d unexpected discovery: %#v", round, devices)
		}
		readings, err := Collect(ctx, sample.Config)
		cancel()
		if err != nil {
			t.Fatalf("round %d Collect: %v", round, err)
		}
		got := readings[sample.RemoteID]
		if len(got) != len(sample.Expected) {
			t.Fatalf("round %d readings %#v, expected %#v", round, got, sample.Expected)
		}
		for key, want := range sample.Expected {
			if fmt.Sprint(got[key]) != fmt.Sprint(want) {
				t.Fatalf("round %d %s = %v, want %v", round, key, got[key], want)
			}
		}
	}
}
