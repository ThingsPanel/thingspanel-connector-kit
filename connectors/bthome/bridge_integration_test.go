//go:build !fleetlab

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

// This test starts the independent Python service and exercises the default
// production transport through Discover and Collect without replacing globals.
func TestBridgeIndependentSimulator(t *testing.T) {
	var scenario struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &scenario); err != nil {
		t.Fatal(err)
	}
	if scenario.Config["bridge_address"] != "sim-bthome:8765" {
		t.Fatal("case must target the independent Docker service")
	}
	cmd := exec.Command("python3", "-u", "live/sim.py")
	cmd.Env = append(os.Environ(), "BTHOME_BRIDGE_PORT=0")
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
		if scanner.Scan() {
			ready <- scanner.Text()
		} else {
			ready <- ""
		}
	}()
	var line string
	select {
	case line = <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("simulator startup timeout")
	}
	_, port, err := net.SplitHostPort(strings.TrimPrefix(line, "BTHome fixture listening on "))
	if err != nil {
		t.Fatalf("simulator startup %q: %v", line, err)
	}
	// Only the local test address changes. Production uses sim-bthome DNS.
	scenario.Config["bridge_address"] = net.JoinHostPort("127.0.0.1", port)
	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		start := time.Now()
		devices, err := Discover(ctx, scenario.Config)
		if err != nil || len(devices) != 1 || devices[0].ID != scenario.RemoteID {
			cancel()
			t.Fatalf("round %d Discover %#v %v", i, devices, err)
		}
		if time.Since(start) >= 3*time.Second {
			t.Fatal("discovery exceeded bound")
		}
		readings, err := Collect(ctx, scenario.Config)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(readings[scenario.RemoteID])
		var actual map[string]any
		_ = json.Unmarshal(b, &actual)
		for k, want := range scenario.Expected {
			if actual[k] != want {
				t.Fatalf("round %d %s=%v want %v", i, k, actual[k], want)
			}
		}
	}
	t.Log("5 default-build Discover/Collect rounds passed via independent Python TCP service")
}

func TestBridgeRejectsInvalidRecords(t *testing.T) {
	for _, data := range []string{`{}`, `{"address":"C0:FF:EE:00:00:02","service_data_hex":"zz"}`, `{"address":"bad","service_data_hex":"400161"}`, `{"address":"C0:FF:EE:00:00:02","service_data_hex":"410161"}`} {
		t.Run(data, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			go func() {
				c, e := listener.Accept()
				if e == nil {
					defer c.Close()
					_, _ = c.Write([]byte(data + "\n"))
				}
			}()
			if _, err := scanBridge(context.Background(), listener.Addr().String()); err == nil {
				t.Fatal("accepted malformed bridge record")
			}
		})
	}
}
