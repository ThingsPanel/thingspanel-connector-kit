package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
)

func fakeELM(t *testing.T, replies map[string]string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer l.Close()
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, e := r.ReadString('\r')
					if e != nil {
						return
					}
					cmd := strings.TrimSpace(line)
					resp, ok := replies[strings.ToUpper(cmd)]
					if !ok {
						resp = "NO DATA"
					}
					_, _ = fmt.Fprintf(c, "%s\r>", resp)
				}
			}(c)
		}
	}()
	host, portText, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.Atoi(portText)
	t.Cleanup(func() { _ = l.Close() })
	return fmt.Sprintf("%s:%d", host, port)
}

// Run against the checked-in wire-protocol simulator with
// OBD2_LIVE_HOST and OBD2_LIVE_PORT set. This exercises the same driver path
// used by the connector without replacing Discover or Collect.
func TestLiveSimulatorEndToEnd(t *testing.T) {
	host := os.Getenv("OBD2_LIVE_HOST")
	if host == "" {
		t.Skip("set OBD2_LIVE_HOST to run the live simulator integration test")
	}
	port := configInt(map[string]any{"port": os.Getenv("OBD2_LIVE_PORT")}, "port", 35000)
	cfg := map[string]any{"host": host, "port": port, "timeout_ms": 1000, "source_id": "lab-obd2"}
	for attempt := 0; attempt < 2; attempt++ {
		devices, err := Discover(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if len(devices) != 1 || devices[0].ID != fmt.Sprintf("elm327-tcp:%s:%d", host, port) {
			t.Fatalf("unexpected discovery: %#v", devices)
		}
		readings, err := Collect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		v := readings[devices[0].ID]
		if v["engine_rpm"] != float64(1726) || v["vehicle_speed_kmh"] != 60 {
			t.Fatalf("unexpected replay readings: %#v", v)
		}
	}
}
func fixtureReplies() map[string]string {
	var bitmap uint32
	for _, pid := range []byte{0x04, 0x05, 0x0c, 0x0d, 0x0f, 0x11} {
		bitmap |= uint32(1) << uint(32-pid)
	}
	return map[string]string{
		"ATZ": "ELM327 v1.5", "ATE0": "OK", "ATL0": "OK", "ATS0": "OK", "ATH0": "OK", "ATSP0": "OK",
		"0100": fmt.Sprintf("4100%08X", bitmap), "0120": "NO DATA",
		"0104": "410480", "0105": "41057B", "010C": "410C1AF8", "010D": "410D3C", "010F": "410F50", "0111": "411180",
	}
}
func TestDiscoverStableIDAndCollectConversions(t *testing.T) {
	addr := fakeELM(t, fixtureReplies())
	host, portText, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portText)
	cfg := map[string]any{"host": host, "port": port, "timeout_ms": 500}
	first, e := Discover(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	second, e := Discover(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if len(first) != 1 || first[0].ID != second[0].ID || first[0].ID != fmt.Sprintf("elm327-tcp:%s:%d", host, port) {
		t.Fatalf("unstable identity: %#v %#v", first, second)
	}
	got, e := Collect(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	v := got[first[0].ID]
	if v["engine_rpm"] != float64(1726) || v["vehicle_speed_kmh"] != 60 || v["coolant_temp_c"] != 83 {
		t.Fatalf("bad conversions: %#v", v)
	}
	if v["engine_load_pct"] != float64(128)*100/255 {
		t.Fatalf("bad load scaling: %#v", v["engine_load_pct"])
	}
}
func TestDiscoverRejectsMissingHostAndBadELMResponse(t *testing.T) {
	if _, e := Discover(context.Background(), map[string]any{}); e == nil || !strings.Contains(e.Error(), "host is required") {
		t.Fatalf("expected host validation, got %v", e)
	}
	addr := fakeELM(t, map[string]string{"ATZ": "banner", "ATE0": "OK", "ATL0": "OK", "ATS0": "OK", "ATH0": "OK", "ATSP0": "OK", "0100": "NO DATA"})
	h, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	if _, e := Discover(context.Background(), map[string]any{"host": h, "port": port, "timeout_ms": 500}); e == nil || !strings.Contains(e.Error(), "no 41 00 response") {
		t.Fatalf("expected missing response error, got %v", e)
	}
}
func TestDecodePIDKnownFormulas(t *testing.T) {
	checks := []struct {
		pid  byte
		data []byte
		want any
	}{{0x0c, []byte{0x1a, 0xf8}, float64(1726)}, {0x05, []byte{0x7b}, 83}, {0x42, []byte{0x13, 0x88}, float64(5)}}
	for _, c := range checks {
		if got := decodePID(c.pid, c.data); got != c.want {
			t.Errorf("pid %02X got %#v want %#v", c.pid, got, c.want)
		}
	}
}
