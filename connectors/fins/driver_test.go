package main

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func configFor(addr string, proto string) map[string]any {
	return map[string]any{"host": addr, "protocol": proto, "port": 0, "timeout_ms": 500, "local_node": 1, "remote_node": 2, "points": []any{
		map[string]any{"area": "DM", "address": 100, "words": 2, "name": "level"},
		map[string]any{"area": "CIO", "address": 3, "words": 1},
	}}
}

func TestDiscoverCollectUDPOffline(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() {
		buf := make([]byte, 256)
		for {
			n, peer, e := conn.ReadFrom(buf)
			if e != nil {
				return
			}
			req := append([]byte(nil), buf[:n]...)
			resp := append([]byte(nil), req[:12]...)
			resp[0] = 0xc0
			resp = append(resp, 0, 0)
			count := int(binary.BigEndian.Uint16(req[16:18]))
			if count == 0 {
				count = 1
			}
			for i := 0; i < count; i++ {
				v := uint16(100 + i)
				if req[12] == 0x80 {
					v = uint16(7 + i)
				}
				resp = append(resp, byte(v>>8), byte(v))
			}
			_, _ = conn.WriteTo(resp, peer)
		}
	}()
	cfg := configFor("127.0.0.1", "udp")
	cfg["port"] = conn.LocalAddr().(*net.UDPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "dm-100" || got[1].ID != "cio-3" {
		t.Fatalf("unexpected stable discovered IDs: %#v", got)
	}
	values, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if values["dm-100"]["words"].([]uint16)[1] != uint16(101) || values["cio-3"]["value"] != uint16(7) {
		t.Fatalf("unexpected readings: %#v", values)
	}
}

func TestDiscoverPropagatesPLCError(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() {
		buf := make([]byte, 256)
		n, peer, e := conn.ReadFrom(buf)
		if e != nil {
			return
		}
		resp := append([]byte(nil), buf[:12]...)
		resp[0] = 0xc0
		resp = append(resp, 0, 0, 0, 1)
		_, _ = conn.WriteTo(resp, peer)
		_ = n
	}()
	cfg := configFor("127.0.0.1", "udp")
	cfg["port"] = conn.LocalAddr().(*net.UDPAddr).Port
	if _, err := Discover(context.Background(), cfg); err == nil {
		t.Fatal("expected PLC end code error")
	}
}

func TestParsePointsRejectsUnsupportedAndDuplicates(t *testing.T) {
	for _, points := range [][]any{
		{map[string]any{"area": "WR", "address": 0}},
		{map[string]any{"area": "DM", "address": 2}, map[string]any{"area": "DM", "address": 2}},
	} {
		if _, err := parsePoints(map[string]any{"points": points}); err == nil {
			t.Fatalf("accepted invalid points %#v", points)
		}
	}
}

func TestLiveSimulatorDiscoverCollect(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	const port = 19600
	cmd := exec.Command("python3", "live/sim.py")
	cmd.Env = append(os.Environ(), "FINS_SIM_PORT="+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	cfg := map[string]any{"host": "127.0.0.1", "protocol": "udp", "port": port, "timeout_ms": 250, "local_node": 1, "remote_node": 2, "source_id": "lab-fins", "points": []any{map[string]any{"area": "DM", "address": 100, "words": 1}}}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	started := time.Now()
	var devices []Device
	var err error
	for time.Now().Before(started.Add(3 * time.Second)) {
		devices, err = Discover(ctx, cfg)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("simulator Discover failed: %v", err)
	}
	if time.Since(started) >= 4*time.Second || len(devices) != 1 || devices[0].ID != "dm-100" {
		t.Fatalf("unexpected simulator discovery after %s: %#v", time.Since(started), devices)
	}
	for i := 0; i < 3; i++ {
		if i > 0 {
			devices, err = Discover(ctx, cfg)
			if err != nil || len(devices) != 1 || devices[0].ID != "dm-100" {
				t.Fatalf("repeat discovery %d failed: %#v %v", i, devices, err)
			}
		}
		readings, collectErr := Collect(ctx, cfg)
		if collectErr != nil {
			t.Fatal(collectErr)
		}
		if readings["dm-100"]["value"] != uint16(42) {
			t.Fatalf("repeat collection %d returned %#v", i, readings)
		}
	}
}
