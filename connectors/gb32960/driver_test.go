package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/gb32960/internal/gb2016"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testVIN = "LTEST123456789012"

func fixture(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/report.hex")
	if e != nil {
		t.Fatal(e)
	}
	r, e := hex.DecodeString(strings.TrimSpace(string(b)))
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func currentReport(t *testing.T, when time.Time, cmd byte) []byte {
	t.Helper()
	f, e := gb2016.Parse(fixture(t))
	if e != nil {
		t.Fatal(e)
	}
	d := append([]byte(nil), f.Data...)
	copy(d, gb2016.TimeBytes(when))
	r, e := gb2016.Encode(cmd, 254, f.VIN, d)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func login(t *testing.T, vin string) []byte {
	t.Helper()
	d := append(gb2016.TimeBytes(time.Now()), 0, 1)
	d = append(d, []byte("89860012345678901234")...)
	d = append(d, 0, 0)
	r, e := gb2016.Encode(1, 254, vin, d)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func readACK(t *testing.T, c net.Conn, cmd byte) {
	t.Helper()
	h := make([]byte, 24)
	if _, e := io.ReadFull(c, h); e != nil {
		t.Fatal(e)
	}
	n := int(h[22])<<8 | int(h[23])
	raw := append(h, make([]byte, n+1)...)
	if _, e := io.ReadFull(c, raw[24:]); e != nil {
		t.Fatal(e)
	}
	if raw[2] != cmd || raw[3] != 1 {
		t.Fatalf("bad ACK %x", raw)
	}
	var b byte
	for _, v := range raw[2 : len(raw)-1] {
		b ^= v
	}
	if b != raw[len(raw)-1] {
		t.Fatal("bad ACK BCC")
	}
	if _, e := gb2016.ParseTime(raw[24:]); e != nil {
		t.Fatal(e)
	}
}
func startBridge(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (&gb2016.Bridge{Dir: dir, Allowed: map[string]bool{testVIN: true}}).Serve(ctx, l) }()
	t.Cleanup(func() {
		cancel()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(3 * time.Second):
			t.Error("bridge did not stop")
		}
	})
	return l.Addr().String(), dir
}
func connect(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, e := net.DialTimeout("tcp", addr, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	t.Cleanup(func() { _ = c.Close() })
	return c
}
func barrier(t *testing.T, c net.Conn) {
	t.Helper()
	b, _ := gb2016.Encode(7, 254, testVIN, nil)
	if _, e := c.Write(b); e != nil {
		t.Fatal(e)
	}
	readACK(t, c, 7)
}
func TestRealWireDiscoverCollect(t *testing.T) {
	addr, dir := startBridge(t)
	c := connect(t, addr)
	for _, b := range login(t, testVIN) {
		if _, e := c.Write([]byte{b}); e != nil {
			t.Fatal(e)
		}
	}
	readACK(t, c, 1)
	report := currentReport(t, time.Now().Add(-2*time.Second), 2)
	heartbeat, _ := gb2016.Encode(7, 254, testVIN, nil)
	if _, e := c.Write(append(report, heartbeat...)); e != nil {
		t.Fatal(e)
	}
	readACK(t, c, 7)
	cfg := map[string]any{"spool_dir": dir, "source_id": "fleet-A"}
	ds, e := Discover(context.Background(), cfg)
	if e != nil || len(ds) != 1 || ds[0].ID != testVIN {
		t.Fatalf("discover %+v %v", ds, e)
	}
	readings, e := Collect(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	m := readings[testVIN]
	var expected map[string]any
	b, _ := os.ReadFile("testdata/expected.json")
	if e = json.Unmarshal(b, &expected); e != nil {
		t.Fatal(e)
	}
	for k, want := range expected {
		got := m[k]
		if n, ok := want.(float64); ok {
			actual, _ := json.Marshal(got)
			var f float64
			_ = json.Unmarshal(actual, &f)
			if math.Abs(n-f) > 1e-8 {
				t.Errorf("%s got %v want %v", k, got, want)
			}
		} else {
			a, _ := json.Marshal(got)
			z, _ := json.Marshal(want)
			if string(a) != string(z) {
				t.Errorf("%s got %v want %v", k, got, want)
			}
		}
	}
	if m["block_09_raw_hex"] == nil || m["block_03_raw_hex"] == nil {
		t.Fatal("variable sections not retained")
	}
	old := currentReport(t, time.Now().Add(-time.Hour), 3)
	_, _ = c.Write(old)
	barrier(t, c)
	stored, _ := os.ReadFile(filepath.Join(dir, testVIN+".bin"))
	if !reflect.DeepEqual(stored, report) {
		t.Fatal("late reissue overwrote live data")
	}
	info, _ := os.Stat(filepath.Join(dir, testVIN+".bin"))
	_, _ = c.Write(report)
	barrier(t, c)
	after, _ := os.Stat(filepath.Join(dir, testVIN+".bin"))
	if !info.ModTime().Equal(after.ModTime()) {
		t.Fatal("duplicate refreshed freshness")
	}
	d := append(gb2016.TimeBytes(time.Now()), 0, 1)
	logout, _ := gb2016.Encode(4, 254, testVIN, d)
	_, _ = c.Write(logout)
	readACK(t, c, 4)
	ds, e = Discover(context.Background(), cfg)
	if e != nil || len(ds) != 0 {
		t.Fatalf("logout %+v %v", ds, e)
	}
}
func TestWireRejectsBadUpstream(t *testing.T) {
	for _, kind := range []string{"no_login", "bad_bcc", "2025", "encrypted", "wrong_vin", "bad_login", "truncated_block", "unknown_block"} {
		t.Run(kind, func(t *testing.T) {
			addr, dir := startBridge(t)
			c := connect(t, addr)
			if kind != "no_login" && kind != "bad_login" {
				_, _ = c.Write(login(t, testVIN))
				readACK(t, c, 1)
			}
			raw := currentReport(t, time.Now(), 2)
			switch kind {
			case "bad_bcc":
				raw[len(raw)-1] ^= 1
			case "2025":
				raw[0] = 36
				raw[1] = 36
			case "encrypted":
				raw[21] = 3
				fixBCC(raw)
			case "wrong_vin":
				raw[4] = 'M'
				fixBCC(raw)
			case "bad_login":
				raw = login(t, testVIN)
				raw[len(raw)-2] = 51
				fixBCC(raw)
			case "truncated_block":
				f, _ := gb2016.Parse(raw)
				raw, _ = gb2016.Encode(2, 254, testVIN, f.Data[:8])
			case "unknown_block":
				f, _ := gb2016.Parse(raw)
				raw, _ = gb2016.Encode(2, 254, testVIN, append(f.Data[:6:6], 128))
			}
			_, _ = c.Write(raw)
			var b [1]byte
			_, e := c.Read(b[:])
			if e == nil {
				t.Fatal("invalid upstream received response")
			}
			if n, ok := e.(net.Error); ok && n.Timeout() {
				t.Fatal("bridge did not reject input")
			}
			r, e := Collect(context.Background(), map[string]any{"spool_dir": dir})
			if e != nil || len(r) != 0 {
				t.Fatalf("bad input became telemetry: %v %v", r, e)
			}
		})
	}
}
func fixBCC(b []byte) {
	var s byte
	for _, v := range b[2 : len(b)-1] {
		s ^= v
	}
	b[len(b)-1] = s
}
func TestDriverRejectsStaleCorruptAndCancelled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testVIN+".bin")
	cfg := map[string]any{"spool_dir": dir, "max_age_seconds": 30.0}
	cases := map[string][]byte{"old_sample": currentReport(t, time.Now().Add(-time.Hour), 3), "bad_checksum": fixture(t), "future": currentReport(t, time.Now().Add(time.Hour), 2)}
	cases["bad_checksum"][len(cases["bad_checksum"])-1] ^= 1
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			_ = os.WriteFile(path, b, 0600)
			m, e := Collect(context.Background(), cfg)
			if e != nil || len(m) != 0 {
				t.Fatalf("accepted %s %v %v", name, m, e)
			}
		})
	}
	_ = os.WriteFile(path, currentReport(t, time.Now(), 2), 0600)
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(path, old, old)
	m, e := Collect(context.Background(), cfg)
	if e != nil || len(m) != 0 {
		t.Fatal("stale reception accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = Collect(ctx, cfg); e != context.Canceled {
		t.Fatalf("cancel: %v", e)
	}
	for _, bad := range []map[string]any{{"spool_dir": "relative"}, {"spool_dir": dir, "max_age_seconds": 0}, {"spool_dir": dir, "max_age_seconds": 1.5}} {
		if _, e := Collect(context.Background(), bad); e == nil {
			t.Fatal("bad config accepted")
		}
	}
}
func TestAllReportTruncationsAndSentinels(t *testing.T) {
	raw := fixture(t)
	f, e := gb2016.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < len(raw); i++ {
		if _, e := gb2016.Parse(raw[:i]); e == nil {
			t.Fatalf("accepted truncation %d", i)
		}
	}
	for i := 0; i < len(f.Data); i++ {
		b, _ := gb2016.Encode(2, 254, testVIN, f.Data[:i])
		p, _ := gb2016.Parse(b)
		_, _, _ = p.Telemetry()
	}
	d := append([]byte(nil), f.Data[:27]...)
	d[10] = 255
	d[11] = 254
	d[20] = 255
	b, _ := gb2016.Encode(2, 254, testVIN, d)
	p, _ := gb2016.Parse(b)
	m, _, e := p.Telemetry()
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := m["speed_kmh"]; ok {
		t.Fatal("sentinel became speed")
	}
	if _, ok := m["soc_pct"]; ok {
		t.Fatal("sentinel became SOC")
	}
	if _, e = gb2016.ParseTime([]byte{26, 2, 30, 0, 0, 0}); e == nil {
		t.Fatal("invalid date accepted")
	}
}

func TestProtocolEdgeCases(t *testing.T) {
	f, _ := gb2016.Parse(fixture(t))
	// Unknown position must not publish coordinates even if raw words look valid.
	position := append(gb2016.TimeBytes(time.Now()), 5, 1, 0, 0, 0, 1, 0, 0, 0, 1)
	b, _ := gb2016.Encode(2, 254, testVIN, position)
	p, _ := gb2016.Parse(b)
	m, _, e := p.Telemetry()
	if e != nil || m["position_valid"] != false || m["longitude_deg"] != nil {
		t.Fatalf("invalid fix leaked %v %v", m, e)
	}
	position[7] = 6
	b, _ = gb2016.Encode(2, 254, testVIN, position)
	p, _ = gb2016.Parse(b)
	m, _, e = p.Telemetry()
	if e != nil || m["longitude_deg"].(float64) >= 0 || m["latitude_deg"].(float64) >= 0 {
		t.Fatalf("hemisphere bits %v %v", m, e)
	}
	d := append([]byte(nil), f.Data[:27]...)
	d[26] = 101
	b, _ = gb2016.Encode(2, 254, testVIN, d)
	p, _ = gb2016.Parse(b)
	m, _, e = p.Telemetry()
	if e != nil || m["brake_active"] != true || m["brake_pct"] != nil {
		t.Fatalf("binary brake encoded as percent %v %v", m, e)
	}
	// Duplicate data blocks are rejected rather than silently overriding fields.
	b, _ = gb2016.Encode(2, 254, testVIN, append(d, d[6:]...))
	p, _ = gb2016.Parse(b)
	if _, _, e = p.Telemetry(); e == nil {
		t.Fatal("duplicate block accepted")
	}
}
func TestReplacementSessionAndTimeRequest(t *testing.T) {
	addr, dir := startBridge(t)
	first := connect(t, addr)
	_, _ = first.Write(login(t, testVIN))
	readACK(t, first, 1)
	second := connect(t, addr)
	_, _ = second.Write(login(t, testVIN))
	readACK(t, second, 1)
	var one [1]byte
	if _, e := first.Read(one[:]); e == nil {
		t.Fatal("old session remains open")
	} else if n, ok := e.(net.Error); ok && n.Timeout() {
		t.Fatal("old session was not closed")
	}
	req, _ := gb2016.Encode(8, 254, testVIN, nil)
	_, _ = second.Write(req)
	readACK(t, second, 8)
	_, _ = second.Write(currentReport(t, time.Now(), 2))
	barrier(t, second)
	ds, e := Discover(context.Background(), map[string]any{"spool_dir": dir})
	if e != nil || len(ds) != 1 {
		t.Fatalf("replacement report missing %v %v", ds, e)
	}
}
func TestMalformedSnapshotIsolation(t *testing.T) {
	dir := t.TempDir()
	good := currentReport(t, time.Now(), 2)
	if e := os.WriteFile(filepath.Join(dir, testVIN+".bin"), good, 0600); e != nil {
		t.Fatal(e)
	}
	_ = os.WriteFile(filepath.Join(dir, "MTEST123456789012.bin"), good, 0600)
	_ = os.Symlink(filepath.Join(dir, testVIN+".bin"), filepath.Join(dir, "NTEST123456789012.bin"))
	_ = os.WriteFile(filepath.Join(dir, "PTEST123456789012.bin"), make([]byte, gb2016.MaxFrame+1), 0600)
	cfg := map[string]any{"spool_dir": dir}
	m, e := Collect(context.Background(), cfg)
	if e != nil || len(m) != 1 || m[testVIN] == nil {
		t.Fatalf("malformed snapshot isolation %v %v", m, e)
	}
	if _, ok := Schema()["properties"].(map[string]any)["source_id"]; ok {
		t.Fatal("source_id must be added by runtime")
	}
}
