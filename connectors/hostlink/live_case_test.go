package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveCaseAgainstHostLinkSimulator(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable, live simulator check is local-only")
	}
	cmd := exec.Command("python3", "live/sim.py", "--host", "127.0.0.1", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	ready := make(chan string, 1)
	go func() { line, _ := bufio.NewReader(stdout).ReadString('\n'); ready <- strings.TrimSpace(line) }()
	var line string
	select {
	case line = <-ready:
		if !strings.HasPrefix(line, "READY ") {
			t.Fatalf("simulator failed to start: %q", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("simulator did not start within 2 seconds")
	}
	port, err := strconv.Atoi(strings.TrimPrefix(line, "READY "))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var testcase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(raw, &testcase); err != nil {
		t.Fatal(err)
	}
	testcase.Config["host"] = "127.0.0.1"
	testcase.Config["port"] = port
	for attempt := 0; attempt < 3; attempt++ {
		devices, err := Discover(context.Background(), testcase.Config)
		if err != nil {
			t.Fatalf("Discover attempt %d: %v", attempt, err)
		}
		found := false
		for _, d := range devices {
			if d.ID == testcase.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("remote_id %q missing from Discover", testcase.RemoteID)
		}
		readings, err := Collect(context.Background(), testcase.Config)
		if err != nil {
			t.Fatalf("Collect attempt %d: %v", attempt, err)
		}
		for key, want := range testcase.Expected {
			got, exists := readings[testcase.RemoteID][key]
			if !exists || got != uint16(want.(float64)) {
				t.Fatalf("attempt %d: %s got %#v, want %v", attempt, key, got, want)
			}
		}
	}
}
