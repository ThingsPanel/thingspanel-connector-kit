package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// This exercises the exact simulator shipped under /sim in the lab image,
// using production Discover/Collect with no fleetlab transport replacement.
func TestLiveSimulatorCase(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("live simulator requires Python 3")
	}
	var testCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &testCase); err != nil {
		t.Fatal(err)
	}
	if testCase.Config["source_id"] != "lab-hart" {
		t.Fatal("wrong source_id")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, python, "live/sim.py", "--host", "127.0.0.1", "--port", "0")
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		if stderr.Len() != 0 {
			t.Log(stderr.String())
		}
	})
	var ready struct {
		Ready bool `json:"ready"`
		Port  int  `json:"port"`
	}
	if err = json.NewDecoder(stdout).Decode(&ready); err != nil || !ready.Ready || ready.Port == 0 {
		t.Fatalf("simulator readiness: %v %+v", err, ready)
	}
	testCase.Config["tcp_address"] = fmt.Sprintf("127.0.0.1:%d", ready.Port)
	for i := 0; i < 3; i++ {
		call, stop := context.WithTimeout(ctx, 4*time.Second)
		start := time.Now()
		devices, err := Discover(call, testCase.Config)
		stop()
		if err != nil || len(devices) != 1 || devices[0].ID != testCase.RemoteID {
			t.Fatalf("discovery %d: %v %v", i, devices, err)
		}
		if time.Since(start) >= 4*time.Second {
			t.Fatal("discovery exceeded 4 seconds")
		}
		telemetry, err := Collect(ctx, testCase.Config)
		if err != nil {
			t.Fatalf("collect %d: %v", i, err)
		}
		for key, want := range testCase.Expected {
			// JSON normalize integers vs float64, matching platform numeric comparison.
			gotJSON, _ := json.Marshal(telemetry[testCase.RemoteID][key])
			wantJSON, _ := json.Marshal(want)
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Fatalf("round %d %s: got %s want %s", i, key, gotJSON, wantJSON)
			}
		}
		t.Logf("round %d: discover + reconnect + collect matched case", i+1)
	}
}
