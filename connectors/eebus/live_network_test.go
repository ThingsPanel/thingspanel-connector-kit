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

func freeLabPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}
func TestDefaultBuildLiveNetwork(t *testing.T) {
	binary := os.Getenv("EEBUS_LIVE_SIM_BINARY")
	if binary == "" {
		t.Skip("set EEBUS_LIVE_SIM_BINARY to a locally built cmd/labsim binary")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Config   map[string]any     `json:"config"`
		RemoteID string             `json:"remote_id"`
		Expected map[string]float64 `json:"expected"`
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if value(spec.Config, "certificate_pem") == "" || value(spec.Config, "private_key_pem") == "" {
		t.Fatal("case must use tenant PEM credentials")
	}
	delete(spec.Config, "certificate_file")
	delete(spec.Config, "key_file")
	simPort := freeLabPort(t)
	spec.Config["ship_port"] = freeLabPort(t)
	address := fmt.Sprintf("127.0.0.1:%d", simPort)
	spec.Config["peer_address"] = address
	t.Setenv("EEBUS_LAB_PEER", address)
	logFile, err := os.Create(filepath.Join(t.TempDir(), "simulator.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	var process *exec.Cmd
	startSimulator := func() {
		process = exec.Command(binary, "-port", fmt.Sprint(simPort), "-cert", filepath.Join(cwd, "live/simulator-identity/cert.pem"), "-key", filepath.Join(cwd, "live/simulator-identity/key.pem"))
		process.Env = append(os.Environ(), "GOMAXPROCS=2")
		process.Stdout = logFile
		process.Stderr = logFile
		if err = process.Start(); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			conn, dialErr := net.DialTimeout("tcp", address, 100*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("simulator did not listen")
	}
	stopSimulator := func() {
		if process != nil {
			_ = process.Process.Kill()
			_ = process.Wait()
			process = nil
		}
	}
	defer stopSimulator()
	defer closeNativeEndpoints()
	startSimulator()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := time.Now()
	devices, err := Discover(ctx, spec.Config)
	if err != nil {
		logs, _ := os.ReadFile(logFile.Name())
		t.Fatalf("first discovery: %v\nsimulator: %s", err, logs)
	}
	elapsed := time.Since(started)
	if elapsed >= 4*time.Second {
		t.Fatalf("first discovery took %s", elapsed)
	}
	if len(devices) != 1 || devices[0].ID != spec.RemoteID {
		t.Fatalf("case ID mismatch: %+v", devices)
	}
	t.Logf("first real TLS/SHIP/SPINE Discover completed in %s, ID=%s", elapsed, spec.RemoteID)
	check := func() {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			readings, collectErr := Collect(ctx, spec.Config)
			if collectErr == nil {
				matched := true
				for key, want := range spec.Expected {
					if readings[spec.RemoteID][key] != want {
						matched = false
					}
				}
				if matched {
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		logs, _ := os.ReadFile(logFile.Name())
		t.Fatalf("Collect did not match case: %s", logs)
	}
	for i := 0; i < 3; i++ {
		check()
		again, discoveryErr := Discover(ctx, spec.Config)
		if discoveryErr != nil || len(again) != 1 || again[0].ID != spec.RemoteID {
			t.Fatalf("repeat discovery: %+v %v", again, discoveryErr)
		}
		time.Sleep(1100 * time.Millisecond)
	}
	t.Log("three independent polls and repeat discoveries matched power_w=1234 energy_consumed_wh=12500 frequency_hz=50")
	stopSimulator()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		nativeEndpoints.mu.Lock()
		ep := nativeEndpoints.endpoint
		nativeEndpoints.mu.Unlock()
		if len(ep.devices()) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	nativeEndpoints.mu.Lock()
	ep := nativeEndpoints.endpoint
	nativeEndpoints.mu.Unlock()
	if len(ep.devices()) != 0 {
		t.Fatal("disconnect did not clear discovery")
	}
	startSimulator()
	until = time.Now().Add(15 * time.Second)
	var connected bool
	for time.Now().Before(until) {
		again, discoveryErr := Discover(ctx, spec.Config)
		if discoveryErr == nil && len(again) == 1 && again[0].ID == spec.RemoteID {
			connected = true
			break
		}
	}
	if !connected {
		logs, _ := os.ReadFile(logFile.Name())
		t.Fatalf("reconnection failed: %s", logs)
	}
	check()
	t.Log("simulator restart reconnected; stable ID and all case values matched")
}
