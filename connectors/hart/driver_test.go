package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type golden struct {
	Q0, R0, Q1, R1 []byte
	ID             string
}

func fixture(t *testing.T) golden {
	t.Helper()
	b, e := os.ReadFile("testdata/hart5.json")
	if e != nil {
		t.Fatal(e)
	}
	var raw map[string]any
	if e = json.Unmarshal(b, &raw); e != nil {
		t.Fatal(e)
	}
	decode := func(k string) []byte {
		b, e := hex.DecodeString(raw[k].(string))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	return golden{decode("command0_request"), decode("command0_response"), decode("command1_request"), decode("command1_response"), raw["device_id"].(string)}
}

type step struct {
	q, r   []byte
	silent bool
}

// A real loopback TCP upstream validates literal on-wire requests, then sends
// independently authored fixture responses split across TCP writes.
func upstream(t *testing.T, sessions ...[]step) string {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
	go func() {
		defer wg.Done()
		for _, steps := range sessions {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				for _, s := range steps {
					q := make([]byte, len(s.q))
					if _, e = io.ReadFull(c, q); e != nil {
						t.Errorf("upstream request: %v", e)
						return
					}
					if !bytes.Equal(q, s.q) {
						t.Errorf("wire request got %x want %x", q, s.q)
						return
					}
					if s.silent {
						var b [1]byte
						_, _ = c.Read(b[:])
						return
					}
					split := len(s.r) / 2
					if _, e = c.Write(s.r[:split]); e != nil {
						return
					}
					_, _ = c.Write(s.r[split:])
				}
			}()
		}
	}()
	return ln.Addr().String()
}
func access(addr string) map[string]any {
	return map[string]any{"transport": "tcp", "tcp_address": addr, "preambles": 5, "timeout_ms": 500}
}
func TestDiscoverCollectAndSDKList(t *testing.T) {
	g := fixture(t)
	addr := upstream(t, []step{{q: g.Q0, r: append(append([]byte{}, g.Q0...), g.R0...)}}, []step{{q: g.Q0, r: g.R0}, {q: g.Q1, r: g.R1}}, []step{{q: g.Q0, r: g.R0}})
	cfg := access(addr)
	cfg["source_id"] = "loop-A"
	d, e := Discover(context.Background(), cfg)
	if e != nil || len(d) != 1 || d[0].ID != g.ID {
		t.Fatalf("discover %v: %v", d, e)
	}
	v, e := Collect(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if len(v) != 1 || v[g.ID]["primary_variable"] != 25.5 || v[g.ID]["unit_code"] != 32 || v[g.ID]["device_status"] != 64 {
		t.Fatalf("telemetry %#v", v)
	}
	h := newHandler(sdk.ConnectorInfo{})
	res, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if e != nil || res.Total != 1 || res.List[0].ProtocolConfig != `{"remote_id":"hart-1234001122"}` {
		t.Fatalf("SDK discover %#v %v", res, e)
	}
	if res.List[0].DeviceNumber != deviceNumber("loop-A", g.ID) {
		t.Fatal("source-scoped number mismatch")
	}
	if _, ok := cfg["remote_id"]; ok {
		t.Fatal("driver mutated input")
	}
}

// The checksum adjustment is deliberately independent from production encoder.
func replaceByte(b []byte, index int, value byte) []byte {
	c := append([]byte{}, b...)
	old := c[index]
	c[index] = value
	c[len(c)-1] ^= old ^ value
	return c
}
func corruptChecksum(b []byte) []byte { c := append([]byte{}, b...); c[len(c)-1] ^= 1; return c }
func TestCollectRejectsBadUpstream(t *testing.T) {
	g := fixture(t)
	cases := []struct {
		name   string
		r0, r1 []byte
		want   string
	}{
		{"checksum", g.R0, corruptChecksum(g.R1), "checksum"},
		{"response_error", g.R0, replaceByte(g.R1, 13, 16), "response code"},
		{"communication_error", g.R0, replaceByte(g.R1, 13, 0x90), "response code"},
		{"malfunction", g.R0, replaceByte(g.R1, 14, 0x80), "malfunction"},
		{"truncated", g.R0, g.R1[:len(g.R1)-3], "EOF"},
		{"identity_short", g.R0[:len(g.R0)-4], nil, "EOF"},
		{"identity_marker", replaceByte(g.R0, 11, 0), nil, "marker"},
		{"revision", replaceByte(g.R0, 15, 4), nil, "revision"},
		{"NaN", g.R0, replaceByte(replaceByte(g.R1, 16, 0x7f), 17, 0xc0), "non-finite"},
		{"infinity", g.R0, replaceByte(replaceByte(g.R1, 16, 0x7f), 17, 0x80), "non-finite"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := []step{{q: g.Q0, r: tc.r0}}
			if tc.r1 != nil {
				steps = append(steps, step{q: g.Q1, r: tc.r1})
			}
			v, e := Collect(context.Background(), access(upstream(t, steps)))
			if e == nil || !strings.Contains(e.Error(), tc.want) || v != nil {
				t.Fatalf("got %#v, %v; want %s", v, e, tc.want)
			}
		})
	}
}
func TestTimeoutCancellationAndWrongAddress(t *testing.T) {
	g := fixture(t)
	t.Run("no_reply", func(t *testing.T) {
		cfg := access(upstream(t, []step{{q: g.Q0, silent: true}}))
		cfg["timeout_ms"] = 100
		v, e := Discover(context.Background(), cfg)
		if e == nil || v != nil || !strings.Contains(e.Error(), "no HART devices") {
			t.Fatalf("%v %v", v, e)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		cfg := access(upstream(t, []step{{q: g.Q0, silent: true}}))
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, e := Discover(ctx, cfg)
		if !errors.Is(e, context.DeadlineExceeded) || time.Since(start) > time.Second {
			t.Fatalf("cancellation %v", e)
		}
	})
	t.Run("wrong_then_right", func(t *testing.T) {
		wrong := replaceByte(g.R1, 10, 0x23)
		cfg := access(upstream(t, []step{{q: g.Q0, r: g.R0}, {q: g.Q1, r: append(wrong, g.R1...)}}))
		v, e := Collect(context.Background(), cfg)
		if e != nil || v[g.ID]["primary_variable"] != 25.5 {
			t.Fatalf("%v %v", v, e)
		}
	})
	t.Run("wrong_only", func(t *testing.T) {
		cfg := access(upstream(t, []step{{q: g.Q0, r: g.R0}, {q: g.Q1, r: replaceByte(g.R1, 10, 0x23)}}))
		v, e := Collect(context.Background(), cfg)
		if e == nil || v != nil {
			t.Fatalf("accepted unrelated frame: %v", v)
		}
	})
}
func TestSparseScanAndStableIdentity(t *testing.T) {
	g := fixture(t)
	q := replaceByte(g.Q0, 6, 0x81)
	addr := upstream(t, []step{{q: g.Q0, r: g.R0}}, []step{{q: q, silent: true}})
	cfg := access(addr)
	cfg["timeout_ms"] = 100
	cfg["poll_addresses"] = []int{1, 0}
	d, e := Discover(context.Background(), cfg)
	if e != nil || len(d) != 1 || d[0].ID != g.ID {
		t.Fatalf("sparse %v %v", d, e)
	}
	raw := append([]byte{}, g.R0[11:len(g.R0)-1]...)
	raw[4] = 7
	raw[1] |= 0xc0
	id, e := decodeIdentity(raw, 3)
	if e != nil || id.id != g.ID {
		t.Fatalf("identity flags/revision %v %v", id, e)
	}
}
func TestConfigValidationAndSchema(t *testing.T) {
	if _, ok := Schema()["properties"].(map[string]any); !ok {
		t.Fatal("schema property type")
	}
	if _, ok := Schema()["properties"].(map[string]any)["source_id"]; ok {
		t.Fatal("runtime owns source_id")
	}
	for _, raw := range []map[string]any{
		{}, {"transport": "json"}, {"transport": "tcp", "tcp_address": "localhost"},
		{"transport": "serial", "serial_port": 1},
		{"transport": "tcp", "tcp_address": "localhost:12", "rts_mode": "high_tx"},
		{"transport": "tcp", "tcp_address": "localhost:12", "dtr": "false"},
		{"transport": "tcp", "tcp_address": "localhost:12", "timeout_ms": 1},
		{"transport": "tcp", "tcp_address": "localhost:12", "preambles": 21},
		{"transport": "tcp", "tcp_address": "localhost:12", "poll_addresses": []int{1, 1}},
		{"transport": "tcp", "tcp_address": "localhost:12", "poll_addresses": []int{16}},
		{"transport": "tcp", "tcp_address": "localhost:12", "poll_addresses": []float64{1.5}},
	} {
		if _, e := configFor(raw); e == nil {
			t.Errorf("accepted %v", raw)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Discover(ctx, access("127.0.0.1:1")); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	cfg := hartConfig{transport: "tcp", endpoint: "test-lock"}
	unlock, e := lockLoop(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer unlock()
	if _, e = lockLoop(ctx, cfg); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e = wholeNumber(math.NaN()); e == nil {
		t.Fatal("NaN config")
	}
}
func TestFrameRejectsMalformedAndEncoderGolden(t *testing.T) {
	g := fixture(t)
	if !bytes.Equal(request([]byte{0x80}, 0, 5), g.Q0) || !bytes.Equal(request([]byte{0x92, 0x34, 0, 0x11, 0x22}, 1, 5), g.Q1) {
		t.Fatal("request encoding mismatch with independent samples")
	}
	for _, b := range [][]byte{{255, 255, 0x81}, bytes.Repeat([]byte{255}, 21), {255, 255, 6, 128, 0, 0, 134}} {
		if _, e := readFrame(bytes.NewReader(b)); e == nil {
			t.Errorf("accepted malformed %x", b)
		}
	}
	for n := 0; n < len(g.R1); n++ {
		if _, e := readFrame(bytes.NewReader(g.R1[:n])); e == nil {
			t.Fatal(fmt.Sprintf("accepted truncation %d", n))
		}
	}
}

func TestCommand1SilenceFailsAndLowPreambleRequirement(t *testing.T) {
	g := fixture(t)
	cfg := access(upstream(t, []step{{q: g.Q0, r: replaceByte(g.R0, 14, 3)}, {q: g.Q1, silent: true}}))
	cfg["timeout_ms"] = 100
	v, err := Collect(context.Background(), cfg)
	if err == nil || v != nil || !strings.Contains(err.Error(), "command 1: no response") {
		t.Fatalf("got %v %v", v, err)
	}
}
func TestDuplicateIdentitiesRejected(t *testing.T) {
	g := fixture(t)
	q1 := replaceByte(g.Q0, 6, 0x81)
	r1 := replaceByte(g.R0, 6, 0x81)
	cfg := access(upstream(t, []step{{q: g.Q0, r: g.R0}}, []step{{q: q1, r: r1}}))
	cfg["poll_addresses"] = []int{0, 1}
	v, err := Discover(context.Background(), cfg)
	if err == nil || v != nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("got %v %v", v, err)
	}
}

func TestEchoWithoutDeviceIsNotDiscovery(t *testing.T) {
	g := fixture(t)
	cfg := access(upstream(t, []step{{q: g.Q0, r: g.Q0}, {q: []byte{}, silent: true}}))
	cfg["timeout_ms"] = 100
	v, err := Discover(context.Background(), cfg)
	if err == nil || v != nil || !strings.Contains(err.Error(), "no HART devices") {
		t.Fatalf("got %v %v", v, err)
	}
}
