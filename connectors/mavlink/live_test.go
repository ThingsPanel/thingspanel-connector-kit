package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// This test runs the exact Python simulator shipped to the shared live queue.
// No platform/MQTT/database is mocked or modified by this test.
func TestLiveSimulatorCase(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed for the live simulator integration test")
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var testCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(raw, &testCase); err != nil {
		t.Fatal(err)
	}
	if testCase.Config["source_id"] != "lab-mavlink" || testCase.Config["address"] != "sim-mavlink:5760" {
		t.Fatal("live service configuration changed unexpectedly")
	}
	if len(testCase.Expected) < 1 || len(testCase.Expected) > 3 {
		t.Fatal("expected must have 1-3 fields")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-u", "live/sim.py", "--host", "127.0.0.1", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatalf("simulator failed to announce its port: %v", scanner.Err())
	}
	var ready struct {
		Port int `json:"port"`
	}
	if err := json.Unmarshal(scanner.Bytes(), &ready); err != nil || ready.Port == 0 {
		t.Fatalf("simulator startup: %s %v", scanner.Bytes(), err)
	}
	// Only the Docker service DNS address is replaced with the independent test port.
	testCase.Config["address"] = fmt.Sprintf("127.0.0.1:%d", ready.Port)
	for cycle := 0; cycle < 3; cycle++ {
		started := time.Now()
		devices, err := Discover(ctx, testCase.Config)
		discoveryTime := time.Since(started)
		if err != nil {
			t.Fatalf("discovery cycle %d: %v", cycle, err)
		}
		if discoveryTime >= 4*time.Second {
			t.Fatalf("discovery exceeded 4 seconds: %v", discoveryTime)
		}
		found := false
		for _, device := range devices {
			if device.ID == testCase.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("remote_id %s not discovered: %+v", testCase.RemoteID, devices)
		}
		data, err := Collect(ctx, testCase.Config)
		if err != nil {
			t.Fatalf("collection cycle %d: %v", cycle, err)
		}
		// Marshal/unmarshal normalizes Go ints/floats to the values used by platform JSON.
		normalized, err := json.Marshal(data[testCase.RemoteID])
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(normalized, &got); err != nil {
			t.Fatal(err)
		}
		for key, expected := range testCase.Expected {
			if got[key] != expected {
				t.Fatalf("cycle %d %s got %v, expected %v", cycle, key, got[key], expected)
			}
		}
		t.Logf("cycle %d: discovery %s < 4s, reconnect and expected fields passed", cycle+1, discoveryTime)
	}
}
