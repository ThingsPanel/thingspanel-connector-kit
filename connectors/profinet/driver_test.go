package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/profinet/internal/s7fixture"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func sampleConfig(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile("testdata/access-point.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func sampleImage(t *testing.T) s7fixture.Sample {
	t.Helper()
	f, err := os.Open("testdata/process-image.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := s7fixture.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func startPeer(t *testing.T, sample s7fixture.Sample, opts s7fixture.Options) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var peers []net.Conn
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			peers = append(peers, c)
			mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = s7fixture.Serve(c, sample, opts)
			}()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		for _, c := range peers {
			c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return host, p
}

func configurePeer(t *testing.T, cfg map[string]any, image s7fixture.Sample, opts s7fixture.Options) {
	t.Helper()
	host, port := startPeer(t, image, opts)
	cfg["host"], cfg["port"] = host, port
}

func TestDiscoverCollectRealS7Wire(t *testing.T) {
	cfg := sampleConfig(t)
	var mu sync.Mutex
	var requests [][]byte
	var changed atomic.Bool
	configurePeer(t, cfg, sampleImage(t), s7fixture.Options{
		Fragment: true,
		Observe: func(b []byte) {
			mu.Lock()
			requests = append(requests, b)
			mu.Unlock()
		},
		Transform: func(stage string, req, reply []byte) []byte {
			if changed.Load() && stage == "read" && req[27] == 0x81 && req[30] == 16 {
				reply[25], reply[26] = 0xff, 0x88 // -120 -> -12.0 C
			}
			return reply
		},
	})
	before := marshal(cfg)
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "drive-01" || devices[1].ID != "et200sp-01" {
		t.Fatalf("unexpected stable IDs: %+v", devices)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/expected-telemetry.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(marshal(data)), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("telemetry=%s want=%s", marshal(got), marshal(want))
	}
	for _, d := range devices {
		if data[d.ID] == nil {
			t.Fatalf("Collect missing Discover ID %q", d.ID)
		}
	}
	changed.Store(true)
	updated, err := Collect(context.Background(), cfg)
	if err != nil || updated["et200sp-01"]["temperature"] != float64(-12) {
		t.Fatalf("new poll reused old process image: %v %v", updated, err)
	}
	if marshal(cfg) != before {
		t.Fatal("driver mutated access-point config")
	}
	mu.Lock()
	defer mu.Unlock()
	var cotp, setup, reads int
	areas := map[byte]bool{}
	for _, req := range requests {
		if req[5] == 0xe0 {
			cotp++
			if req[20] != 2 || req[21] != 1 { // OP connection, rack 0 slot 1
				t.Fatalf("wrong remote TSAP: %x", req[20:22])
			}
			continue
		}
		switch req[17] {
		case 0xf0:
			setup++
		case 4:
			reads++
			areas[req[27]] = true
		default:
			t.Fatalf("unexpected write/control function %x", req)
		}
	}
	if cotp != 3 || setup != 3 || reads != 18 || len(areas) != 4 {
		t.Fatalf("wire path incomplete: COTP=%d setup=%d reads=%d areas=%v", cotp, setup, reads, areas)
	}
}

func TestAllNumericTypesAndReadDeduplication(t *testing.T) {
	cfg := sampleConfig(t)
	const data = "ff80ffff8000ffffffff800000004148000080"
	var reads atomic.Int32
	configurePeer(t, cfg, s7fixture.Sample{Segments: []s7fixture.Segment{{Area: "DB", DB: 7, Hex: data}}}, s7fixture.Options{Observe: func(req []byte) {
		if len(req) == 31 && req[17] == 4 {
			reads.Add(1)
		}
	}})
	types := []string{"uint8", "int8", "uint16", "int16", "uint32", "int32", "float32", "bool"}
	offsets := []int{0, 1, 2, 4, 6, 10, 14, 18}
	points := []any{}
	for i, typ := range types {
		p := map[string]any{"key": typ, "type": typ, "area": "DB", "db": 7, "byte": offsets[i]}
		if typ == "bool" {
			p["bit"] = 7
		}
		points = append(points, p)
	}
	points = append(points, map[string]any{"key": "scaled", "type": "uint16", "area": "DB", "db": 7, "byte": 2, "multiplier": 0, "addend": -2})
	points = append(points, map[string]any{"key": "clear_bit", "type": "bool", "area": "DB", "db": 7, "byte": 18, "bit": 0})
	cfg["devices"] = []any{map[string]any{"id": "io-1", "points": points}}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"uint8": uint8(255), "int8": int8(-128), "uint16": uint16(65535), "int16": int16(-32768), "uint32": uint32(4294967295), "int32": int32(-2147483648), "float32": float64(12.5), "bool": true, "clear_bit": false, "scaled": float64(-2)}
	if !reflect.DeepEqual(got["io-1"], want) || reads.Load() != 8 {
		t.Fatalf("types or cache wrong: %+v; read count=%d", got, reads.Load())
	}
}

func TestRejectsProtocolFailuresWithoutTelemetry(t *testing.T) {
	tests := []struct {
		name string
		edit func(string, []byte, []byte) []byte
	}{
		{"permission-denied", func(stage string, req, b []byte) []byte {
			if stage == "read" {
				b = b[:19]
				b[8], b[13], b[14], b[15], b[16], b[17], b[18] = 2, 0, 0, 0, 0, 0x81, 4
				binary.BigEndian.PutUint16(b[2:4], uint16(len(b)))
			}
			return b
		}},
		{"item-denied", func(stage string, req, b []byte) []byte {
			if stage == "read" {
				b[21] = 5
			}
			return b
		}},
		{"short-item", func(stage string, req, b []byte) []byte {
			if stage == "read" {
				b = b[:len(b)-1]
				binary.BigEndian.PutUint16(b[2:4], uint16(len(b)))
				binary.BigEndian.PutUint16(b[15:17], uint16(len(b)-21))
			}
			return b
		}},
		{"zero-pdu", func(stage string, req, b []byte) []byte {
			if stage == "setup" {
				b[25], b[26] = 0, 0
			}
			return b
		}},
		{"tiny-pdu", func(stage string, req, b []byte) []byte {
			if stage == "setup" {
				b[25], b[26] = 0, 18
			}
			return b
		}},
		{"bad-cotp", func(stage string, req, b []byte) []byte {
			if stage == "cotp" {
				b[5] = 0xe0
			}
			return b
		}},
		{"wrong-reference", func(stage string, req, b []byte) []byte {
			if stage == "read" {
				b[12] ^= 0xff
			}
			return b
		}},
		{"missing-read-reply", func(stage string, req, b []byte) []byte {
			if stage == "read" {
				return nil
			}
			return b
		}},
		{"missing-setup-reply", func(stage string, req, b []byte) []byte {
			if stage == "setup" {
				return nil
			}
			return b
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := sampleConfig(t)
			cfg["timeout_ms"] = 50
			configurePeer(t, cfg, sampleImage(t), s7fixture.Options{Transform: tc.edit})
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("failed poll emitted telemetry: %v err=%v", data, err)
			}
			if devices, err := Discover(context.Background(), cfg); err == nil || devices != nil {
				t.Fatalf("failed read discovered devices: %v err=%v", devices, err)
			}
		})
	}
}

func TestWrongReferenceIsDiscardedBeforeValidReply(t *testing.T) {
	cfg := sampleConfig(t)
	configurePeer(t, cfg, sampleImage(t), s7fixture.Options{Transform: func(stage string, req, b []byte) []byte {
		if stage == "read" {
			old := append([]byte(nil), b...)
			old[12] ^= 0xff
			return append(old, b...)
		}
		return b
	}})
	if _, err := Collect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestUnmappedAddressAndNonFiniteValues(t *testing.T) {
	for _, hex := range []string{"7fc00000", "7f800000", "ff800000", "3f800000"} {
		t.Run(hex, func(t *testing.T) {
			cfg := sampleConfig(t)
			p := map[string]any{"key": "value", "area": "DB", "db": 1, "byte": 0, "type": "float32"}
			if hex == "3f800000" {
				p["byte"] = 4 // outside the sample's only four bytes
			}
			cfg["devices"] = []any{map[string]any{"id": "one", "points": []any{p}}}
			configurePeer(t, cfg, s7fixture.Sample{Segments: []s7fixture.Segment{{Area: "DB", DB: 1, Hex: hex}}}, s7fixture.Options{})
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("invalid data accepted: %v, %v", data, err)
			}
		})
	}
}

func firstDevice(cfg map[string]any) map[string]any {
	return cfg["devices"].([]any)[0].(map[string]any)
}
func firstPoint(cfg map[string]any) map[string]any {
	return firstDevice(cfg)["points"].([]any)[0].(map[string]any)
}

func TestConfigurationValidation(t *testing.T) {
	tests := map[string]func(map[string]any){
		"no-host":        func(c map[string]any) { delete(c, "host") },
		"host-port":      func(c map[string]any) { c["host"] = "localhost:102" },
		"host-url":       func(c map[string]any) { c["host"] = "s7://localhost" },
		"bad-port":       func(c map[string]any) { c["port"] = 0 },
		"bad-rack":       func(c map[string]any) { c["rack"] = 8 },
		"bad-slot":       func(c map[string]any) { c["slot"] = 32 },
		"bad-connection": func(c map[string]any) { c["connection_type"] = 4 },
		"bad-timeout":    func(c map[string]any) { c["timeout_ms"] = 49 },
		"fractional-int": func(c map[string]any) { c["port"] = 1.5 },
		"empty-devices":  func(c map[string]any) { c["devices"] = []any{} },
		"empty-id":       func(c map[string]any) { firstDevice(c)["id"] = "" },
		"duplicate-id": func(c map[string]any) {
			c["devices"].([]any)[1].(map[string]any)["id"] = firstDevice(c)["id"]
		},
		"invalid-id":      func(c map[string]any) { firstDevice(c)["id"] = "spaces not allowed" },
		"empty-points":    func(c map[string]any) { firstDevice(c)["points"] = []any{} },
		"duplicate-key":   func(c map[string]any) { firstDevice(c)["points"].([]any)[1].(map[string]any)["key"] = "input_ready" },
		"missing-offset":  func(c map[string]any) { delete(firstPoint(c), "byte") },
		"negative-offset": func(c map[string]any) { firstPoint(c)["byte"] = -1 },
		"offset-overflow": func(c map[string]any) { firstPoint(c)["byte"] = 2097152 },
		"bad-area":        func(c map[string]any) { firstPoint(c)["area"] = "write" },
		"bad-type":        func(c map[string]any) { firstPoint(c)["type"] = "int64" },
		"db-on-input":     func(c map[string]any) { firstPoint(c)["db"] = 7 },
		"missing-db":      func(c map[string]any) { firstPoint(c)["area"] = "DB" },
		"missing-bit":     func(c map[string]any) { delete(firstPoint(c), "bit") },
		"bad-bit":         func(c map[string]any) { firstPoint(c)["bit"] = 8 },
		"bit-on-number":   func(c map[string]any) { firstPoint(c)["type"] = "uint8" },
		"bool-scaling":    func(c map[string]any) { firstPoint(c)["multiplier"] = 1 },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := sampleConfig(t)
			edit(cfg)
			if _, err := parseIOConfig(cfg); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
	cfg := sampleConfig(t)
	for _, key := range []string{"port", "rack", "slot", "connection_type", "timeout_ms"} {
		delete(cfg, key)
	}
	c, err := parseIOConfig(cfg)
	if err != nil || c.Port != 102 || c.Slot != 1 || c.Rack != 0 || c.ConnectionType != 2 || c.TimeoutMS != 1000 {
		t.Fatalf("defaults wrong: %+v, %v", c, err)
	}
}

func TestCancellationAndDeadline(t *testing.T) {
	cfg := sampleConfig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := Collect(ctx, cfg); err != context.Canceled || got != nil {
		t.Fatalf("pre-canceled call: %v %v", got, err)
	}
	configurePeer(t, cfg, sampleImage(t), s7fixture.Options{Transform: func(stage string, req, reply []byte) []byte {
		if stage == "read" {
			return nil
		}
		return reply
	}})
	ctx, cancel = context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	if data, err := Collect(ctx, cfg); err == nil || data != nil {
		t.Fatalf("deadline accepted: %v %v", data, err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("request exceeded context budget")
	}
}

func TestSDKDiscoveryAndProbe(t *testing.T) {
	cfg := sampleConfig(t)
	configurePeer(t, cfg, sampleImage(t), s7fixture.Options{})
	h := newHandler(sdk.ConnectorInfo{})
	form, err := h.FormConfig(context.Background())
	if err != nil || form.Schema["properties"].(map[string]any)["source_id"] == nil {
		t.Fatalf("runtime source_id integration broken: %v", err)
	}
	if Schema()["properties"].(map[string]any)["source_id"] != nil {
		t.Fatal("source_id should be added by runtime only")
	}
	page, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil || page.Total != 2 || len(page.List) != 2 {
		t.Fatalf("SDK list: %+v %v", page, err)
	}
	for _, d := range page.List {
		var pc map[string]any
		if err := json.Unmarshal([]byte(d.ProtocolConfig), &pc); err != nil {
			t.Fatal(err)
		}
		if d.DeviceNumber != deviceNumber("line1-s7-pn-master", pc["remote_id"].(string)) {
			t.Fatal("runtime stable ID mismatch")
		}
	}
	f, err := os.CreateTemp(t.TempDir(), "probe-*.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprint(f, marshal(cfg)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var out bytes.Buffer
	if err := runProbe([]string{"-probe-config", f.Name()}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"temperature": 23.5`) || !strings.Contains(out.String(), `"diagnostic_code": 4660`) {
		t.Fatalf("bad probe output: %s", out.String())
	}
}
