package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/sunspec/internal/modbussim"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fixture(t *testing.T) modbussim.Fixture {
	t.Helper()
	f, err := os.Open("testdata/sunspec-registers.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := modbussim.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func startFixture(t *testing.T, f modbussim.Fixture) map[string]any {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- modbussim.Serve(ctx, ln, f) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	n, _ := strconv.Atoi(port)
	return map[string]any{"host": host, "port": n, "unit_id": int(f.UnitID), "timeout_ms": 500}
}
func TestOfflineDiscoverCollect(t *testing.T) {
	cfg := startFixture(t, fixture(t))
	cfg["max_registers"] = 16
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "unit-1" || devices[0].Name != "Offline Fixture Co Hybrid-Test" || !strings.Contains(devices[0].Description, "skipped=[65001]") {
		t.Fatalf("bad devices: %+v", devices)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/expected-telemetry.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{}
	if err = json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s\nwant %s", marshal(got), marshal(want))
	}
	if got[devices[0].ID] == nil {
		t.Fatal("discovery and collection IDs differ")
	}
	for i := 0; i < 2; i++ {
		again, err := Discover(context.Background(), cfg)
		if err != nil || !reflect.DeepEqual(devices, again) {
			t.Fatalf("unstable discovery: %v %v", again, err)
		}
	}
}
func TestSDKDeviceListUsesRealDiscovery(t *testing.T) {
	cfg := startFixture(t, fixture(t))
	cfg["source_id"] = "offline-a"
	h := newHandler(sdk.ConnectorInfo{})
	out, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 1 || len(out.List) != 1 || out.List[0].ProtocolConfig != `{"remote_id":"unit-1"}` || out.List[0].DeviceNumber != deviceNumber("offline-a", "unit-1") {
		t.Fatalf("bad SDK discovery: %+v", out)
	}
	form, err := h.FormConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := form.Schema["properties"].(map[string]any)["source_id"]; !ok {
		t.Fatal("runtime source_id missing")
	}
	if _, ok := Schema()["properties"].(map[string]any)["source_id"]; ok {
		t.Fatal("driver must not own source_id")
	}
}
func TestBaseProbingAndSingleRegisterChunks(t *testing.T) {
	for _, base := range []int{0, 40000, 50000} {
		t.Run(strconv.Itoa(base), func(t *testing.T) {
			f := fixture(t)
			f.Base = base
			f.UnitID = 126
			cfg := startFixture(t, f)
			cfg["max_registers"] = 1
			d, err := Discover(context.Background(), cfg)
			if err != nil || len(d) != 1 || d[0].ID != "unit-126" {
				t.Fatalf("%v %v", d, err)
			}
			cfg["base_address"] = base
			data, err := Collect(context.Background(), cfg)
			if err != nil || data["unit-126"]["m101_1_W"] != -234.5 {
				t.Fatalf("%v %v", data, err)
			}
		})
	}
}
func TestLegacyCommonLength65(t *testing.T) {
	f := fixture(t)
	f.Registers = append(f.Registers[:69], f.Registers[70:]...)
	f.Registers[3] = 65
	cfg := startFixture(t, f)
	if _, err := Collect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}
func pointOffset(t *testing.T, regs []uint16, model int, name string) int {
	t.Helper()
	for pos := 2; pos+1 < len(regs) && regs[pos] != 65535; pos += 2 + int(regs[pos+1]) {
		if int(regs[pos]) == model {
			at := pos + 2
			for _, p := range definitions[model].Group.Points[2:] {
				if p.Name == name {
					return at
				}
				at += p.Size
			}
		}
	}
	t.Fatalf("point %d.%s missing", model, name)
	return 0
}
func TestInvalidScaleAndValueOmission(t *testing.T) {
	for _, sf := range []uint16{0x8000, 11, 0xfff5} {
		t.Run(strconv.Itoa(int(sf)), func(t *testing.T) {
			f := fixture(t)
			f.Registers[pointOffset(t, f.Registers, 101, "W_SF")] = sf
			cfg := startFixture(t, f)
			got, err := Collect(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got["unit-1"]["m101_1_W"]; ok {
				t.Fatal("invalid scale applied")
			}
			if got["unit-1"]["m101_1_Evt1"] != float64(0) {
				t.Fatal("valid zero bitfield lost")
			}
		})
	}
	for _, bits := range []uint32{0x7fc00000, 0x7f800000, 0xff800000} {
		t.Run(strconv.FormatUint(uint64(bits), 16), func(t *testing.T) {
			f := fixture(t)
			at := pointOffset(t, f.Registers, 111, "W")
			f.Registers[at], f.Registers[at+1] = uint16(bits>>16), uint16(bits)
			got, err := Collect(context.Background(), startFixture(t, f))
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got["unit-1"]["m111_1_W"]; ok {
				t.Fatal("non-finite float included")
			}
		})
	}
}
func TestEverySupportedModelOverTCP(t *testing.T) {
	for _, id := range []int{101, 102, 103, 111, 112, 113, 201, 202, 203, 211, 212, 213} {
		t.Run(strconv.Itoa(id), func(t *testing.T) {
			f := fixture(t)
			common := append([]uint16{}, f.Registers[:70]...)
			def := definitions[id]
			regs := make([]uint16, def.length())
			at := 0
			for _, p := range def.Group.Points[2:] {
				if p.Name == "W" {
					if p.Type == "float32" {
						bits := math.Float32bits(123.5)
						regs[at], regs[at+1] = uint16(bits>>16), uint16(bits)
					} else {
						regs[at] = 123
					}
				}
				at += p.Size
			}
			f.Registers = append(common, uint16(id), uint16(len(regs)))
			f.Registers = append(f.Registers, regs...)
			f.Registers = append(f.Registers, 65535, 0)
			cfg := startFixture(t, f)
			cfg["max_registers"] = 23
			ds, err := Discover(context.Background(), cfg)
			if err != nil || len(ds) != 1 {
				t.Fatalf("%v %v", ds, err)
			}
			out, err := Collect(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			want := float64(123)
			if id >= 111 && id <= 113 || id >= 211 {
				want = 123.5
			}
			if out[ds[0].ID]["m"+strconv.Itoa(id)+"_1_W"] != want {
				t.Fatalf("wrong watts %v", out)
			}
		})
	}
}
func TestMalformedModelChains(t *testing.T) {
	cases := map[string]func(*modbussim.Fixture){
		"bad signature":     func(f *modbussim.Fixture) { f.Registers[0] = 0 },
		"first not common":  func(f *modbussim.Fixture) { f.Registers[2] = 101 },
		"zero model length": func(f *modbussim.Fixture) { f.Registers[3] = 0 },
		"short common":      func(f *modbussim.Fixture) { f.Registers[3] = 64 },
		"short inverter":    func(f *modbussim.Fixture) { f.Registers[76] = 49 },
		"duplicate common": func(f *modbussim.Fixture) {
			f.Registers = append(f.Registers[:70], append([]uint16{1, 66}, append(make([]uint16, 66), 65535, 0)...)...)
		},
		"nonzero end length":     func(f *modbussim.Fixture) { f.Registers[len(f.Registers)-1] = 1 },
		"missing end":            func(f *modbussim.Fixture) { f.Registers = f.Registers[:len(f.Registers)-2] },
		"no supported telemetry": func(f *modbussim.Fixture) { f.Registers = append(f.Registers[:75], 65535, 0) },
		"address overflow":       func(f *modbussim.Fixture) { f.Registers[3] = 65535 },
		"too many models": func(f *modbussim.Fixture) {
			r := append([]uint16{}, f.Registers[:70]...)
			for i := 0; i < 128; i++ {
				r = append(r, 65000, 1, 0)
			}
			f.Registers = append(r, 65535, 0)
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			f := fixture(t)
			edit(&f)
			cfg := startFixture(t, f)
			cfg["base_address"] = 40000
			if ds, err := Discover(context.Background(), cfg); err == nil || ds != nil {
				t.Fatalf("expected discovery error, got %v %v", ds, err)
			}
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("expected atomic collect failure, got %v %v", data, err)
			}
		})
	}
}
func TestInvalidConfiguration(t *testing.T) {
	for _, cfg := range []map[string]any{nil, {}, {"host": ""}, {"host": "http://localhost"}, {"host": "localhost:502"}, {"host": "local host"}, {"host": "127.0.0.1", "port": 0}, {"host": "localhost", "unit_id": 0}, {"host": "localhost", "unit_id": 256}, {"host": "localhost", "port": 502.5}, {"host": "localhost", "port": "502"}, {"host": "localhost", "max_registers": 126}, {"host": "localhost", "base_address": -2}, {"host": "localhost", "timeout_ms": 0}, {"host": "localhost", "port": math.NaN()}, {"host": "localhost", "port": json.Number("bad")}} {
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatalf("invalid config accepted: %v", cfg)
		}
	}
}

// faultUpstream responds on the wire to the first real FC03 request.
func faultUpstream(t *testing.T, respond func(net.Conn, []byte)) map[string]any {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		req := make([]byte, 12)
		if _, err = io.ReadFull(c, req); err == nil {
			respond(c, req)
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); <-done })
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	n, _ := strconv.Atoi(port)
	return map[string]any{"host": host, "port": n, "base_address": 40000, "timeout_ms": 100}
}
func TestMalformedModbusResponses(t *testing.T) {
	cases := map[string]func([]byte) []byte{
		"wrong transaction": func(b []byte) []byte { b[1]++; return b },
		"wrong protocol":    func(b []byte) []byte { b[3] = 1; return b },
		"wrong unit":        func(b []byte) []byte { b[6] = 2; return b },
		"wrong function":    func(b []byte) []byte { b[7] = 4; return b },
		"short response":    func(b []byte) []byte { return b[:9] },
		"oversized length":  func(b []byte) []byte { binary.BigEndian.PutUint16(b[4:6], 65535); return b },
		"empty length":      func(b []byte) []byte { binary.BigEndian.PutUint16(b[4:6], 0); return b },
		"count mismatch":    func(b []byte) []byte { b[8] = 2; return b },
		"short valid count": func(b []byte) []byte { b = b[:11]; b[8] = 2; binary.BigEndian.PutUint16(b[4:6], 5); return b },
		"exception": func(b []byte) []byte {
			b = b[:9]
			b[7] = 0x83
			b[8] = 4
			binary.BigEndian.PutUint16(b[4:6], 3)
			return b
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := faultUpstream(t, func(c net.Conn, req []byte) {
				b := append(append([]byte{}, req[:7]...), 3, 4, 0x53, 0x75, 0x6e, 0x53)
				binary.BigEndian.PutUint16(b[4:6], 7)
				_, _ = c.Write(edit(b))
			})
			if got, err := Collect(context.Background(), cfg); err == nil || got != nil {
				t.Fatalf("bad frame accepted: %v %v", got, err)
			}
		})
	}
}
func TestCancellationAndTimeout(t *testing.T) {
	t.Run("cancel before dial", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := Discover(ctx, map[string]any{"host": "127.0.0.1"})
		if err != context.Canceled {
			t.Fatal(err)
		}
	})
	t.Run("cancel blocked read", func(t *testing.T) {
		received := make(chan struct{})
		release := make(chan struct{})
		cfg := faultUpstream(t, func(c net.Conn, _ []byte) { close(received); <-release })
		defer close(release)
		cfg["timeout_ms"] = 30000
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { _, err := Collect(ctx, cfg); done <- err }()
		<-received
		cancel()
		select {
		case err := <-done:
			if err != context.Canceled {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("cancellation did not interrupt socket read")
		}
	})
	t.Run("operation timeout", func(t *testing.T) {
		release := make(chan struct{})
		cfg := faultUpstream(t, func(c net.Conn, _ []byte) { <-release })
		defer close(release)
		start := time.Now()
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatal("expected timeout")
		}
		if time.Since(start) > time.Second {
			t.Fatal("operation timeout ignored")
		}
	})
}
func TestProbeThroughTCP(t *testing.T) {
	cfg := startFixture(t, fixture(t))
	path := t.TempDir() + "/config.json"
	if err := os.WriteFile(path, []byte(marshal(cfg)), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := probe(path, &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Devices   []Device                  `json:"devices"`
		Telemetry map[string]map[string]any `json:"telemetry"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Devices) != 1 || result.Telemetry[result.Devices[0].ID]["m101_1_W"] != -234.5 {
		t.Fatal(out.String())
	}
}
