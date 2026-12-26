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
	"testing"
	"time"
)

func TestFleetlabSEPNetworkSimulator(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	cmd := exec.Command("python3", filepath.Join("live", "sim.py"), "--host", "127.0.0.1", "--port", fmt.Sprint(port))
	if err := cmd.Start(); err != nil {
		t.Fatalf("start SEP simulator: %v", err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()

	cfg := map[string]any{"base_url": fmt.Sprintf("http://127.0.0.1:%d", port), "der_list_path": "/sep2/edev/1/der", "timeout_seconds": 3}
	deadline := time.Now().Add(4 * time.Second)
	var devices []Device
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		devices, err = Discover(ctx, cfg)
		cancel()
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("Discover did not succeed within 4 seconds: %v", err)
	}
	if len(devices) != 1 || devices[0].ID != "lab-der-001" {
		t.Fatalf("unexpected devices: %#v", devices)
	}

	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		readings, collectErr := Collect(ctx, cfg)
		cancel()
		if collectErr != nil {
			t.Fatalf("Collect attempt %d: %v", i+1, collectErr)
		}
		actual := readings[devices[0].ID]
		if actual["genConnectStatus"] != int64(1) || actual["inverterStatus"] != int64(4) {
			t.Fatalf("Collect attempt %d returned unexpected readings: %#v", i+1, actual)
		}
	}

	// Also ensure the checked-in case remains a directly usable platform voucher.
	caseBytes, err := os.ReadFile(filepath.Join("live", "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	var testCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &testCase); err != nil {
		t.Fatal(err)
	}
	if testCase.RemoteID != devices[0].ID || testCase.Config["source_id"] != "lab-ieee2030-5" || testCase.Expected["genConnectStatus"] != float64(1) || testCase.Expected["inverterStatus"] != float64(4) {
		t.Fatalf("case.json does not align with the simulator: %#v", testCase)
	}
	for i := 0; i < 2; i++ {
		again, discoverErr := Discover(context.Background(), cfg)
		if discoverErr != nil || len(again) != 1 || again[0].ID != testCase.RemoteID {
			t.Fatalf("repeat Discover %d changed device identity: %#v, %v", i+1, again, discoverErr)
		}
	}
}
