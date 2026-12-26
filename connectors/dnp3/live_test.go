package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Run with DNP3_LABSIM_BINARY set to a native build of ./cmd/labsim.
// The simulator is a separate process and the production driver uses TCP.
func TestLiveCaseSimulatorProcess(t *testing.T) {
	binary := os.Getenv("DNP3_LABSIM_BINARY")
	if binary == "" {
		t.Skip("set DNP3_LABSIM_BINARY to a native cmd/labsim build")
	}
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-dnp3" || c.Config["endpoint"] != "sim-dnp3:20000" || len(c.Expected) == 0 {
		t.Fatal("invalid platform case")
	}
	cmd := exec.Command(binary, "-listen", "127.0.0.1:0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "DNP3_READY endpoint=") {
				ready <- scanner.Text()
				return
			}
		}
		ready <- ""
	}()
	select {
	case line := <-ready:
		fields := strings.Fields(line)
		if len(fields) < 2 {
			t.Fatalf("simulator failed to start: %q", line)
		}
		c.Config["endpoint"] = strings.TrimPrefix(fields[1], "endpoint=")
	case <-time.After(4 * time.Second):
		t.Fatal("simulator readiness exceeded 4 seconds")
	}
	endpoint := c.Config["endpoint"].(string)
	if _, _, err = net.SplitHostPort(endpoint); err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 6; cycle++ {
		started := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		devices, err := Discover(ctx, c.Config)
		cancel()
		if err != nil {
			t.Fatalf("cycle %d Discover: %v", cycle, err)
		}
		discoveryElapsed := time.Since(started)
		if discoveryElapsed >= 4*time.Second {
			t.Fatal("discovery exceeded 4 seconds")
		}
		if len(devices) != 1 || devices[0].ID != c.RemoteID {
			t.Fatalf("unexpected discovery: %+v", devices)
		}
		for poll := 0; poll < 3; poll++ {
			got, err := Collect(context.Background(), c.Config)
			if err != nil {
				t.Fatalf("cycle %d poll %d: %v", cycle, poll, err)
			}
			data := got[c.RemoteID]
			for key, want := range c.Expected {
				if data[key] != want {
					t.Fatalf("cycle=%d poll=%d %s got=%v want=%v", cycle, poll, key, data[key], want)
				}
			}
		}
		t.Logf("cycle %d: discovery %s stable ID=%s; 3 reconnecting polls matched case", cycle+1, discoveryElapsed, c.RemoteID)
	}
}
