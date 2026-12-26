//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestFleetLabSimulatorDiscoverCollect(t *testing.T) {
	caseBytes, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var testCase struct {
		Config   map[string]any             `json:"config"`
		RemoteID string                     `json:"remote_id"`
		Expected map[string]json.RawMessage `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &testCase); err != nil {
		t.Fatal(err)
	}

	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	resetReportCache()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = startAMRReceiver(ctx, "127.0.0.1:"+strconv.Itoa(port)) }()

	deadline := time.Now().Add(4 * time.Second)
	for {
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 50*time.Millisecond); err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("WebSocket receiver did not start within four seconds")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cmd := exec.Command("python3", "live/sim.py")
	cmd.Env = append(os.Environ(), "MASSROBOTICS_TARGET=ws://127.0.0.1:"+strconv.Itoa(port)+"/")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	for time.Now().Before(deadline) {
		devices, discoverErr := Discover(ctx, testCase.Config)
		if discoverErr == nil && hasDevice(devices, testCase.RemoteID) {
			readings, collectErr := Collect(ctx, testCase.Config)
			if collectErr == nil && matchesExpected(readings[testCase.RemoteID], testCase.Expected) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("simulated AMR reports did not produce the expected Discover and Collect values within four seconds")
}

func hasDevice(devices []Device, id string) bool {
	for _, device := range devices {
		if device.ID == id {
			return true
		}
	}
	return false
}

func matchesExpected(actual map[string]any, expected map[string]json.RawMessage) bool {
	if actual == nil {
		return false
	}
	for key, raw := range expected {
		var want any
		if json.Unmarshal(raw, &want) != nil || actual[key] != want {
			return false
		}
	}
	return true
}
