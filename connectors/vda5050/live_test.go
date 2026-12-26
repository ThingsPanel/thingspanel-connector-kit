package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func startLiveSimulator(t *testing.T, port int) func() {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("live simulator tests require Python3 standard library")
	}
	log, err := os.Create(filepath.Join(t.TempDir(), "sim.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "live/sim.py")
	cmd.Env = append(os.Environ(), fmt.Sprintf("VDA5050_SIM_PORT=%d", port), "PYTHONDONTWRITEBYTECODE=1")
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	stop := func() { once.Do(func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = log.Close() }) }
	t.Cleanup(stop)
	deadline := time.Now().Add(3 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return stop
		}
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(log.Name())
			t.Fatalf("sim did not start: %s", b)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLiveSimulatorCase(t *testing.T) {
	var scenario struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &scenario); err != nil {
		t.Fatal(err)
	}
	if scenario.Config["source_id"] != "lab-vda5050" || scenario.Config["broker"] != "tcp://sim-vda5050:1883" {
		t.Fatal("invalid queue configuration")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	stop := startLiveSimulator(t, port)
	t.Cleanup(closeTestSessions)
	// Only replace the service hostname/port for isolated host-side verification.
	cfg := clone(scenario.Config)
	cfg["broker"] = fmt.Sprintf("tcp://127.0.0.1:%d", port)
	verify := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		started := time.Now()
		devices, err := Discover(ctx, cfg)
		if err != nil || len(devices) != 3 {
			t.Fatalf("discover: %v %v", devices, err)
		}
		found := false
		for _, d := range devices {
			if d.ID == scenario.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatal("case remote_id absent from discovery")
		}
		t.Logf("discovery duration: %s", time.Since(started))
		readings, err := Collect(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for field, want := range scenario.Expected {
			got := readings[scenario.RemoteID][field]
			// JSON numbers and internal integer counters are equivalent business scalars.
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("%s got %v want %v", field, got, want)
			}
		}
		if readings["vda5050:vda5050/FleetBot/R30"]["error_level"] != "CRITICAL" {
			t.Fatal("3.0 stream not parsed")
		}
	}
	verify()
	verify()
	stop()
	restarted := time.Now()
	startLiveSimulator(t, port)
	verify()
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := time.Parse(time.RFC3339Nano, readings[scenario.RemoteID]["state_timestamp"].(string))
	if err != nil || !stamp.After(restarted) {
		t.Fatal("reconnect returned old cached state", stamp, err)
	}
	// Drop just the upstream client too; repeated discovery must recreate its subscription.
	c, err := parseUpstream(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s, err := acquireSession(c)
	if err != nil {
		t.Fatal(err)
	}
	s.connectMu.Lock()
	s.client.Disconnect(250)
	s.connectMu.Unlock()
	verify()
}
