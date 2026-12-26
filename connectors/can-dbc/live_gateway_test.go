package main

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLiveGatewayDiscoverCollect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Python process/socket test not configured on Windows")
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	port := addr.Port
	_ = ln.Close()
	cmd := exec.Command(py, filepath.Join("live", "sim.py"), "--listen", "127.0.0.1", "--port", fmt.Sprint(port))
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	cfg := sampleConfig(t)
	cfg["source_type"] = "gateway"
	cfg["gateway_addr"] = fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(3 * time.Second)
	var devices []Device
	for time.Now().Before(deadline) {
		devices, err = Discover(context.Background(), cfg)
		if err == nil && len(devices) > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) < 1 || devices[0].ID != "0x123" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["0x123"]["Mode"] != int64(2) || got["0x123"]["Temperature"] != int64(-38) {
		t.Fatalf("unexpected gateway data: %#v", got)
	}
}
