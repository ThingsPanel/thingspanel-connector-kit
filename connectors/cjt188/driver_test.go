package main

import (
	"context"
	"encoding/hex"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func fixtureTCP(t *testing.T, mutate func([]byte) []byte) string {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	go func() {
		defer ln.Close()
		for i := 0; i < 4; i++ {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			_ = c.SetDeadline(time.Now().Add(time.Second))
			req := make([]byte, 19)
			if _, e = io.ReadFull(c, req); e != nil {
				return
			}
			want, _ := hex.DecodeString("fefefe6810000008050000010103901f003916")
			if string(req) != string(want) {
				t.Logf("request mismatch got %x want %x", req, want)
				return
			}
			f, _ := buildResponseFrame("00000805000001", []byte{0x45, 0x23, 0x01, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x2c})
			if mutate != nil {
				f = mutate(f)
			}
			_, _ = c.Write(f)
			_ = c.Close()
		}
	}()
	return ln.Addr().String()
}
func TestDiscoverAndCollectThroughTCP(t *testing.T) {
	cfg := map[string]any{"tcp_address": fixtureTCP(t, nil), "timeout_ms": 500, "meters": []any{map[string]any{"address": "00000805000001", "name": "样本水表"}}}
	devices, e := Discover(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if len(devices) != 1 || devices[0].ID != "00000805000001" {
		t.Fatalf("unexpected discover result %#v", devices)
	}
	readings, e := Collect(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	v, ok := readings[devices[0].ID]["total_volume"].(float64)
	if !ok || v != 123.45 {
		t.Fatalf("unexpected current volume %#v", readings)
	}
}
func TestRejectsInvalidChecksum(t *testing.T) {
	cfg := map[string]any{"tcp_address": fixtureTCP(t, func(f []byte) []byte { f[len(f)-2]++; return f }), "timeout_ms": 500, "meters": []any{map[string]any{"address": "00000805000001"}}}
	if _, e := Discover(context.Background(), cfg); e == nil {
		t.Fatal("expected bad checksum to be rejected")
	}
	if _, e := Collect(context.Background(), cfg); e == nil {
		t.Fatal("expected collection failure")
	}
}
func TestDecodeBCDRejectsInvalidDigit(t *testing.T) {
	if _, e := decodeBCD([]byte{0x1a}); e == nil {
		t.Fatal("expected invalid BCD rejection")
	}
}

func TestParsesFiveByteBCDLayout(t *testing.T) {
	f, err := buildResponseFrame("00000805000001", []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x2c, 0x45, 0x23, 0x01, 0x00, 0x00, 0x2c})
	if err != nil {
		t.Fatal(err)
	}
	r, err := parseReading(f, "00000805000001")
	if err != nil {
		t.Fatal(err)
	}
	if r.current != 123.45 || r.unit != "m³" {
		t.Fatalf("unexpected reading %#v", r)
	}
}

func TestLiveSimulator(t *testing.T) {
	addr := os.Getenv("CJT188_LIVE_ADDR")
	if addr == "" {
		t.Skip("set CJT188_LIVE_ADDR to the running live/sim.py address")
	}
	cfg := map[string]any{"source_id": "lab-cjt188", "tcp_address": addr, "timeout_ms": 1500,
		"meters": []any{map[string]any{"address": "00000805000001", "name": "实验室总水表"}}}
	started := time.Now()
	for attempt := 0; attempt < 3; attempt++ {
		devices, err := Discover(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(started) > 4*time.Second {
			t.Fatalf("first/repeated discovery exceeded 4s: %s", time.Since(started))
		}
		if len(devices) != 1 || devices[0].ID != "00000805000001" {
			t.Fatalf("unexpected devices %#v", devices)
		}
		values, err := Collect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		got := values[devices[0].ID]
		if got["total_volume"] != 123.45 || got["unit"] != "m³" {
			t.Fatalf("live simulator case mismatch: %#v", got)
		}
	}
}
