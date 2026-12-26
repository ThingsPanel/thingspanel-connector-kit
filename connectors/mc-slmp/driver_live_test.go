package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Run against the independent Python simulator with MC_SLMP_LIVE_ADDR=host:port.
func TestLiveSimulatorDiscoverAndCollect(t *testing.T) {
	addr := strings.TrimSpace(os.Getenv("MC_SLMP_LIVE_ADDR"))
	if addr == "" {
		t.Skip("set MC_SLMP_LIVE_ADDR to exercise live/sim.py")
	}
	host, portText, ok := strings.Cut(addr, ":")
	if !ok {
		t.Fatalf("MC_SLMP_LIVE_ADDR must be host:port")
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"host": host, "port": port, "timeout_ms": 2000, "groups": []any{
		map[string]any{"name": "metrics", "device": "D", "address": 100, "count": 2},
		map[string]any{"name": "flags", "device": "M", "address": 0, "count": 6},
	}}
	start := time.Now()
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 2 || time.Since(start) >= 4*time.Second {
		t.Fatalf("Discover devices=%#v err=%v duration=%s", devices, err, time.Since(start))
	}
	for n := 0; n < 3; n++ {
		readings, err := Collect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		got := readings["d_metrics_100_2"]
		if got["D100"] != uint16(1234) || got["D101"] != uint16(42) {
			t.Fatalf("sample mismatch on poll %d: %#v", n, got)
		}
		if readings["m_flags_0_6"]["M3"] != true {
			t.Fatalf("M batch read mismatch on poll %d: %#v", n, readings["m_flags_0_6"])
		}
	}
}
