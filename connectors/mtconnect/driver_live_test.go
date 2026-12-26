package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestLiveSimulatorDiscoverCollect(t *testing.T) {
	if os.Getenv("MTCONNECT_LIVE_TEST") != "1" {
		t.Skip("set MTCONNECT_LIVE_TEST=1 to run the local protocol simulator")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "live/sim.py")
	cmd.Env = append(os.Environ(), "MTCONNECT_SIM_PORT="+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	cfg := map[string]any{"endpoint": "http://127.0.0.1:" + strconv.Itoa(port), "source_id": "lab-mtconnect"}
	deadline := time.Now().Add(4 * time.Second)
	var devices []Device
	for time.Now().Before(deadline) {
		devices, err = Discover(context.Background(), cfg)
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("simulator did not answer Discover within four seconds: %v", err)
	}
	found := false
	for _, d := range devices {
		if d.ID == "xpos" {
			found = true
		}
	}
	if !found {
		t.Fatalf("xpos was not discovered: %#v", devices)
	}
	for i := 0; i < 3; i++ {
		readings, err := Collect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if readings["xpos"]["value"] != 12.5 {
			t.Fatalf("poll %d returned %#v", i, readings)
		}
	}
}
