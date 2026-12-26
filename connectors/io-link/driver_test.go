package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/io-link/internal/ifmreplay"
)

func fixture(t *testing.T) ifmreplay.Snapshot {
	t.Helper()
	f, err := os.Open("testdata/master.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := ifmreplay.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func setPoint(s *ifmreplay.Snapshot, path string, v any) {
	b, _ := json.Marshal(v)
	s.Data[strings.TrimPrefix(path, "/")] = ifmreplay.Point{Code: 200, Data: b}
}
func manualConfig(t *testing.T, url string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/access-manual.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["base_url"] = url
	return cfg
}
func ioddConfig(t *testing.T, url string) map[string]any {
	t.Helper()
	p, err := filepath.Abs("testdata/demo-IODD1.1.xml")
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"base_url": url, "ports": []int{2}, "decoders": []any{map[string]any{"port": 2, "iodd_file": p}}}
}
func TestDiscoverCollectManual(t *testing.T) {
	srv := httptest.NewServer(ifmreplay.Handler(fixture(t), "", ""))
	defer srv.Close()
	cfg := manualConfig(t, srv.URL)
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("devices=%+v", devices)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 2 {
		t.Fatal(data)
	}
	for _, d := range devices {
		if data[d.ID] == nil {
			t.Fatalf("Discover ID not in Collect: %s", d.ID)
		}
	}
	temp := data[devices[1].ID]
	if math.Abs(temp["temperature_c"].(float64)-24.2) > 1e-9 || temp["output_1"] != true || temp["output_2"] != false || temp["iol_pdin_hex"] != "03C9" {
		t.Fatal(temp)
	}
	if data[devices[0].ID]["counter"] != uint64(16909060) {
		t.Fatal(data)
	}
	// URL changes and UI-only source_id cannot alter physical remote IDs.
	second := httptest.NewServer(ifmreplay.Handler(fixture(t), "", ""))
	defer second.Close()
	cfg["base_url"] = second.URL
	cfg["source_id"] = "different-access-point"
	cfg["ports"] = []int{4, 2, 1, 3}
	again, err := Discover(context.Background(), cfg)
	if err != nil || !reflect.DeepEqual(again, devices) {
		t.Fatalf("unstable: %v, %v", again, err)
	}
}
func TestDiscoverCollectIODD(t *testing.T) {
	srv := httptest.NewServer(ifmreplay.Handler(fixture(t), "", ""))
	defer srv.Close()
	cfg := ioddConfig(t, srv.URL)
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("%v %v", devices, err)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	pd := data[devices[0].ID]
	if pd["pd_1"] != int64(242) || pd["pd_2"] != false || pd["pd_3"] != true {
		t.Fatal(pd)
	}
}
func TestRawAndDisconnectedPorts(t *testing.T) {
	snapshot := fixture(t)
	setPoint(&snapshot, portPath(1, "status"), 3)
	srv := httptest.NewServer(ifmreplay.Handler(snapshot, "", ""))
	defer srv.Close()
	cfg := map[string]any{"base_url": srv.URL}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("%v %v", devices, err)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if data[devices[0].ID]["iol_pdin_hex"] != "03C9" || len(data[devices[0].ID]) != 7 {
		t.Fatal(data)
	}
	for _, p := range []int{1, 2} {
		setPoint(&snapshot, portPath(p, "status"), 0)
	}
	empty := httptest.NewServer(ifmreplay.Handler(snapshot, "", ""))
	defer empty.Close()
	cfg["base_url"] = empty.URL
	devices, err = Discover(context.Background(), cfg)
	if err != nil || len(devices) != 0 {
		t.Fatalf("%v %v", devices, err)
	}
	data, err = Collect(context.Background(), cfg)
	if err != nil || len(data) != 0 {
		t.Fatalf("%v %v", data, err)
	}
}
func TestIdentityReplacement(t *testing.T) {
	first := fixture(t)
	second := fixture(t)
	setPoint(&second, portPath(2, "serial"), "REPLACEMENT")
	a := httptest.NewServer(ifmreplay.Handler(first, "", ""))
	defer a.Close()
	b := httptest.NewServer(ifmreplay.Handler(second, "", ""))
	defer b.Close()
	before, err := Discover(context.Background(), map[string]any{"base_url": a.URL})
	if err != nil {
		t.Fatal(err)
	}
	after, err := Discover(context.Background(), map[string]any{"base_url": b.URL})
	if err != nil {
		t.Fatal(err)
	}
	if before[0].ID != after[0].ID || before[1].ID == after[1].ID {
		t.Fatalf("%v -> %v", before, after)
	}
	setPoint(&second, portPath(2, "serial"), "")
	c := httptest.NewServer(ifmreplay.Handler(second, "", ""))
	defer c.Close()
	noSerial, err := Discover(context.Background(), map[string]any{"base_url": c.URL})
	if err != nil || !strings.Contains(noSerial[1].Description, "no serial") {
		t.Fatalf("%v %v", noSerial, err)
	}
}
func TestRejectIdentityFailures(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ifmreplay.Snapshot)
	}{
		{"master empty", func(s *ifmreplay.Snapshot) { setPoint(s, "/deviceinfo/serialnumber", "") }},
		{"missing status", func(s *ifmreplay.Snapshot) { delete(s.Data, strings.TrimPrefix(portPath(3, "status"), "/")) }},
		{"invalid status", func(s *ifmreplay.Snapshot) { setPoint(s, portPath(2, "status"), 9) }},
		{"vendor range", func(s *ifmreplay.Snapshot) { setPoint(s, portPath(2, "vendorid"), 65536) }},
		{"device range", func(s *ifmreplay.Snapshot) { setPoint(s, portPath(2, "deviceid"), 0) }},
		{"device fraction", func(s *ifmreplay.Snapshot) { setPoint(s, portPath(2, "deviceid"), 1.5) }},
		{"serial missing", func(s *ifmreplay.Snapshot) { delete(s.Data, strings.TrimPrefix(portPath(2, "serial"), "/")) }},
		{"point error", func(s *ifmreplay.Snapshot) {
			s.Data[strings.TrimPrefix(portPath(2, "status"), "/")] = ifmreplay.Point{Code: 503}
		}},
		{"decoder mismatch", func(s *ifmreplay.Snapshot) { setPoint(s, portPath(2, "deviceid"), 1003) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			tc.mutate(&s)
			srv := httptest.NewServer(ifmreplay.Handler(s, "", ""))
			defer srv.Close()
			cfg := manualConfig(t, srv.URL)
			if devices, err := Discover(context.Background(), cfg); err == nil || devices != nil {
				t.Fatalf("accepted %v", devices)
			}
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("accepted %v", data)
			}
		})
	}
}
func TestRejectInvalidProcessData(t *testing.T) {
	for _, bad := range []any{"", "0", "GG00", "0300FF", strings.Repeat("01", 33), 123, nil} {
		t.Run(fmt.Sprint(bad), func(t *testing.T) {
			s := fixture(t)
			setPoint(&s, portPath(2, "pdin"), bad)
			srv := httptest.NewServer(ifmreplay.Handler(s, "", ""))
			defer srv.Close()
			cfg := manualConfig(t, srv.URL)
			if _, err := Discover(context.Background(), cfg); err != nil {
				t.Fatal("discovery must not need pdin", err)
			}
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("accepted invalid pdin %v: %v", bad, data)
			}
		})
	}
	s := fixture(t)
	s.Data[strings.TrimPrefix(portPath(2, "pdin"), "/")] = ifmreplay.Point{Code: 503}
	srv := httptest.NewServer(ifmreplay.Handler(s, "", ""))
	defer srv.Close()
	if _, err := Collect(context.Background(), manualConfig(t, srv.URL)); err == nil {
		t.Fatal("accepted PD point error")
	}
}
func TestHotSwapDuringCollect(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		t.Run(fmt.Sprint(disconnect), func(t *testing.T) {
			first := fixture(t)
			second := fixture(t)
			if disconnect {
				setPoint(&second, portPath(2, "status"), 0)
			} else {
				setPoint(&second, portPath(2, "serial"), "SWAPPED")
			}
			count := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				s := first
				if count > 1 {
					s = second
				}
				ifmreplay.Handler(s, "", "").ServeHTTP(w, r)
			}))
			defer srv.Close()
			if data, err := Collect(context.Background(), manualConfig(t, srv.URL)); err == nil || data != nil {
				t.Fatalf("accepted hot swap %v", data)
			}
		})
	}
}
func TestTransportFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"HTTP auth", "", 401}, {"outer diagnostic", `{"cid":4711,"code":403}`, 200},
		{"bad JSON", `broken`, 200}, {"missing cid", `{"code":200,"data":{}}`, 200},
		{"wrong cid", `{"cid":9,"code":200,"data":{}}`, 200}, {"nil data", `{"cid":4711,"code":200}`, 200},
		{"oversize", strings.Repeat(" ", maxResponseBytes+1), 200},
		{"duplicate normalized path", `{"cid":4711,"code":200,"data":{"x":{"code":200,"data":1},"/x":{"code":200,"data":2}}}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			if _, err := Discover(context.Background(), map[string]any{"base_url": srv.URL}); err == nil {
				t.Fatal("accepted malformed/error response")
			}
		})
	}
	called := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer redirect.Close()
	if _, err := Discover(context.Background(), map[string]any{"base_url": redirect.URL}); err == nil || called {
		t.Fatal("followed redirect")
	}
}
func TestCancellationAndTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, map[string]any{"base_url": srv.URL}); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	started := time.Now()
	if _, err := Discover(context.Background(), map[string]any{"base_url": srv.URL, "timeout_ms": 100}); err == nil {
		t.Fatal("accepted timeout")
	}
	if time.Since(started) > time.Second {
		t.Fatal("timeout not bounded")
	}
}
func TestAuthenticatedTLS(t *testing.T) {
	srv := httptest.NewTLSServer(ifmreplay.Handler(fixture(t), "administrator", "sensitive-value"))
	defer srv.Close()
	// This is test-only trust injection. Production always uses Go/system CA validation.
	original := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = original }()
	cfg := manualConfig(t, srv.URL)
	cfg["username"] = "administrator"
	cfg["password"] = "sensitive-value"
	if _, err := Discover(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := Collect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	cfg["password"] = "wrong-secret"
	if _, err := Discover(context.Background(), cfg); err == nil || strings.Contains(err.Error(), "wrong-secret") {
		t.Fatalf("%v", err)
	}
}
func TestWrappedAndSlashPrefixedPoints(t *testing.T) {
	s := fixture(t)
	converted := map[string]ifmreplay.Point{}
	for path, point := range s.Data {
		var raw any
		_ = json.Unmarshal(point.Data, &raw)
		b, _ := json.Marshal(map[string]any{"value": raw})
		converted["/"+path] = ifmreplay.Point{Code: point.Code, Data: b}
	}
	s.Data = converted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"cid": 4711, "code": 200, "data": s.Data})
	}))
	defer srv.Close()
	if _, err := Collect(context.Background(), manualConfig(t, srv.URL)); err != nil {
		t.Fatal(err)
	}
}
func TestConfigurationValidation(t *testing.T) {
	if _, ok := Schema()["properties"].(map[string]any); !ok {
		t.Fatal("runtime properties type")
	}
	if _, exists := Schema()["properties"].(map[string]any)["source_id"]; exists {
		t.Fatal("runtime owns source_id")
	}
	for _, bad := range []map[string]any{
		{}, {"base_url": "ftp://host/"}, {"base_url": "http://user:secret@host/"}, {"base_url": "http://host/?token=x"},
		{"base_url": "http://host/", "ports": []int{}}, {"base_url": "http://host/", "ports": []int{1, 1}},
		{"base_url": "http://host/", "ports": []int{0}}, {"base_url": "http://host/", "ports": []int{9}},
		{"base_url": "http://host/", "timeout_ms": 0}, {"base_url": "http://host/", "timeout_ms": 99},
		{"base_url": "http://host/", "password": "secret"}, {"base_url": "http://host/", "username": "admin"},
		{"base_url": "http://host/", "decoders": []any{map[string]any{"port": 5}}},
		{"base_url": "http://host/", "decoders": []any{map[string]any{"port": 1, "iodd_file": "relative.xml"}}},
	} {
		if _, err := parseAccessConfig(bad); err == nil {
			t.Fatalf("accepted invalid cfg %v", bad)
		}
	}
	cfg := manualConfig(t, "http://host/")
	decoders := cfg["decoders"].([]any)
	cfg["decoders"] = append(decoders, decoders[0])
	if _, err := parseAccessConfig(cfg); err == nil {
		t.Fatal("duplicate decoder port")
	}
	cfg = ioddConfig(t, "http://host/")
	cfg["decoders"].([]any)[0].(map[string]any)["vendor_id"] = 65535
	if _, err := parseAccessConfig(cfg); err == nil {
		t.Fatal("ambiguous IODD/manual layout")
	}
}
