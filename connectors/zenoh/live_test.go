package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestLabSimulatorCase runs the shipped Python simulator as a separate process
// and exercises the production driver with the actual queue-submission case.
func TestLabSimulatorCase(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 required for live simulator integration test")
	}
	var lab struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	body, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &lab); err != nil {
		t.Fatal(err)
	}
	if lab.Config["source_id"] != "lab-zenoh" || lab.Config["rest_url"] != "http://sim-zenoh:8000" || len(lab.Expected) == 0 {
		t.Fatal("case must be ready for the shared Docker network")
	}
	cmd := exec.Command(python, "-B", "live/sim.py", "--bind", "127.0.0.1", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	started := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	lines := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			lines <- scanner.Text()
		} else {
			lines <- ""
		}
	}()
	var endpoint string
	select {
	case line := <-lines:
		if !strings.HasPrefix(line, "LISTEN 127.0.0.1:") {
			t.Fatalf("simulator did not announce listener: %q", line)
		}
		endpoint = "http://" + strings.TrimPrefix(line, "LISTEN ")
	case <-time.After(4 * time.Second):
		t.Fatal("simulator startup exceeded 4 seconds")
	}
	lab.Config["rest_url"] = endpoint // Only local test override; case keeps Docker DNS.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	assertReadings := func(data map[string]map[string]any) {
		t.Helper()
		for key, expected := range lab.Expected {
			actual := data[lab.RemoteID][key]
			if fmt.Sprint(actual) != fmt.Sprint(expected) {
				t.Fatalf("case mismatch: %s=%v, expected %v", key, actual, expected)
			}
		}
	}
	for i := 0; i < 3; i++ {
		devices, err := Discover(ctx, lab.Config)
		if err != nil || len(devices) != 1 || devices[0].ID != lab.RemoteID {
			t.Fatalf("discovery %d: %+v %v", i, devices, err)
		}
		if i == 0 && time.Since(started) >= 4*time.Second {
			t.Fatal("first discovery exceeded four seconds including simulator startup")
		}
		data, err := Collect(ctx, lab.Config)
		if err != nil {
			t.Fatal(err)
		}
		assertReadings(data)
		// Force a new TCP connection on the following discovery/poll.
		http.DefaultTransport.(*http.Transport).CloseIdleConnections()
	}
	lab.Config["mode"] = "subscribe"
	devices, err := Discover(ctx, lab.Config)
	if err != nil || len(devices) != 1 || devices[0].ID != lab.RemoteID {
		t.Fatalf("real HTTP SSE discovery: %+v %v", devices, err)
	}
	data, err := Collect(ctx, lab.Config)
	if err != nil {
		t.Fatal(err)
	}
	assertReadings(data)
	lab.Config["mode"] = "query"
	lab.Config["key_expr"] = "thingspanel/lab/missing"
	missing, err := Discover(ctx, lab.Config)
	if err != nil || len(missing) != 0 {
		t.Fatalf("unknown key invented a device: %+v %v", missing, err)
	}
	t.Logf("simulator process + first discovery + repeated polling/reconnect + SSE passed in %s", time.Since(started))
}
