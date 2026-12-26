package main

import (
	"context"
	"encoding/binary"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNextFrameParsesVideoAndTCPCoalescing(t *testing.T) {
	packet := fixturePacket(0x0, 7, []byte{0x65, 0xaa})
	first, used, err := nextFrame(append([]byte{0x99, 0x98}, packet...))
	if err != nil {
		if used != 2 {
			t.Fatalf("bad resync consumption %d", used)
		}
		first, used, err = nextFrame(packet)
	}
	if err != nil {
		t.Fatal(err)
	}
	if used != len(packet) || first.sim != "123456789012" || first.channel != 3 || first.dataType != 0 || first.packet != 7 || first.stamp != 123456 || first.payload != 2 || !first.keyFrame || !first.completed {
		t.Fatalf("unexpected parsed frame: %#v used=%d", first, used)
	}
	second, used, err := nextFrame(packet)
	if err != nil || used != len(packet) || second.sim != first.sim {
		t.Fatalf("second frame parse: %#v %d %v", second, used, err)
	}
}

func TestPythonSimulatorDiscoverCollect(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	addr := "127.0.0.1:" + strconv.Itoa(port)
	cfg := map[string]any{"listen_addr": addr, "discover_wait_ms": 1500, "stale_after_seconds": 10}
	if _, err = ensureHub(cfg); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "live/sim.py", "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--interval", "0.05")
	if err = cmd.Start(); err != nil {
		t.Skipf("python3 unavailable for simulator integration test: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "jt1078-123456789012-ch-1" {
		t.Fatalf("simulator discovery mismatch: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]
	if got["logical_channel"] != 1 || got["last_data_type"] != 0 || got["online"] != true {
		t.Fatalf("simulator telemetry mismatch: %#v", got)
	}
	// Re-discovery and polling keep the same protocol identity.
	again, err := Discover(context.Background(), cfg)
	if err != nil || len(again) != 1 || again[0].ID != devices[0].ID {
		t.Fatalf("repeat discovery changed channel identity: %#v, %v", again, err)
	}
	if _, err = Collect(context.Background(), cfg); err != nil {
		t.Fatalf("repeat poll failed: %v", err)
	}
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	cmd = exec.Command("python3", "live/sim.py", "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--interval", "0.05")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reconnected, err := Discover(context.Background(), cfg)
	if err != nil || len(reconnected) != 1 || reconnected[0].ID != devices[0].ID {
		t.Fatalf("reconnect changed channel identity: %#v, %v", reconnected, err)
	}
	if _, err = Collect(context.Background(), cfg); err != nil {
		t.Fatalf("poll after reconnect failed: %v", err)
	}
	if !strings.HasPrefix(devices[0].ID, "jt1078-") {
		t.Fatalf("not a stable protocol-derived id: %s", devices[0].ID)
	}
}

func TestNextFrameRejectsInvalidAndWaitsForPartial(t *testing.T) {
	if _, _, err := nextFrame([]byte{0x30, 0x31, 0x63}); err != errNeedMore {
		t.Fatalf("want partial marker, got %v", err)
	}
	if _, _, err := nextFrame([]byte("bad input")); err == nil {
		t.Fatal("expected sync marker error")
	}
	packet := fixturePacket(0x1, 8, []byte{1})
	if _, _, err := nextFrame(packet[:len(packet)-1]); err != errNeedMore {
		t.Fatalf("want partial frame, got %v", err)
	}
	bad := append([]byte(nil), packet...)
	bad[8] = 0xfa
	if _, _, err := nextFrame(bad); err == nil {
		t.Fatal("expected invalid BCD SIM rejection")
	}
	bad = append([]byte(nil), packet...)
	bad[4] = 0
	if _, _, err := nextFrame(bad); err == nil {
		t.Fatal("expected RTP header flags rejection")
	}
}

func TestDiscoverAndCollectObserveRealTCPFrames(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	cfg := map[string]any{"listen_addr": addr, "discover_wait_ms": 1200, "stale_after_seconds": 5}
	// Discovery itself starts the receiver. Dial as a terminal/upstream gateway
	// and send one standards-shaped packet over TCP in two writes.
	result := make(chan []Device, 1)
	go func() { ds, _ := Discover(context.Background(), cfg); result <- ds }()
	time.Sleep(100 * time.Millisecond)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	packet := fixturePacket(0x1, 42, []byte{0x41, 0x42, 0x43})
	if _, err := conn.Write(packet[:13]); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := conn.Write(packet[13:]); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	select {
	case ds := <-result:
		if len(ds) != 1 || ds[0].ID != "jt1078-123456789012-ch-3" {
			t.Fatalf("unexpected discovery result: %#v", ds)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Discover did not return")
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	reading := readings["jt1078-123456789012-ch-3"]
	if reading == nil || reading["online"] != true || reading["last_data_type"] != 1 || reading["last_packet_sequence"] != 42 || reading["observed_packets"] != uint64(1) {
		t.Fatalf("unexpected telemetry: %#v", readings)
	}
}

func fixturePacket(dataType byte, sequence uint16, payload []byte) []byte {
	if dataType > 2 {
		panic("fixture helper only emits video packet layouts")
	}
	b := make([]byte, 30+len(payload))
	copy(b, []byte{0x30, 0x31, 0x63, 0x64})
	b[4] = 0x81 // V=2, P/X=0, CC=1
	b[5] = 0x80 | 96
	binary.BigEndian.PutUint16(b[6:8], sequence)
	copy(b[8:14], []byte{0x12, 0x34, 0x56, 0x78, 0x90, 0x12})
	b[14] = 3
	b[15] = dataType << 4
	binary.BigEndian.PutUint64(b[16:24], 123456)
	binary.BigEndian.PutUint16(b[28:30], uint16(len(payload)))
	copy(b[30:], payload)
	return b
}
