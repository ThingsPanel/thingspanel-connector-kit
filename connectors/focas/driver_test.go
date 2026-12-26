package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func nativeBridge(t *testing.T) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler missing: native bridge tests require cc")
	}
	target := filepath.Join(t.TempDir(), "focas-read")
	args := []string{"-std=c99", "-Wall", "-Wextra", "-Werror", "-DFOCAS_HEADER=\"fwlib_test.h\"", "-Itestdata/native", "bridge/focas_read.c", "testdata/native/mock_focas.c", "-o", target}
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("compile actual bridge against offline vendor-call double: %v\n%s", err, out)
	}
	return target
}
func accessConfig() map[string]any {
	return map[string]any{"host": " CNC.Example. ", "source_id": "factory-a"}
}
func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNativeBridgeDiscoverCollect(t *testing.T) {
	t.Setenv("FOCAS_BRIDGE_PATH", nativeBridge(t))
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("FOCAS_TEST_TRACE", trace)
	cfg := accessConfig()
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("devices=%v err=%v", devices, err)
	}
	if got := fileText(t, trace); got != "cnc_allclibhndl3\ncnc_setpath\ncnc_sysinfo\ncnc_freelibhndl\n" {
		t.Fatal(got)
	}
	if err := os.WriteFile(trace, nil, 0600); err != nil {
		t.Fatal(err)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := readings[devices[0].ID]
	if !ok || data["spindle_speed_raw"] != int64(2500) || data["feedrate_raw"] != int64(1250) || data["run_code"] != 3 || data["alarm_code"] != 0 {
		t.Fatalf("%v", readings)
	}
	if got := fileText(t, trace); got != "cnc_allclibhndl3\ncnc_setpath\ncnc_sysinfo\ncnc_statinfo\ncnc_acts\ncnc_actf\ncnc_freelibhndl\n" {
		t.Fatal(got)
	}
	fixture := fileText(t, "testdata/collect.json")
	c, _ := parseFOCASConfig(cfg)
	snap, err := readFOCAS(context.Background(), c, "collect")
	if err != nil {
		t.Fatal(err)
	}
	var expected focasSnapshot
	if err := json.Unmarshal([]byte(fixture), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snap, expected) {
		t.Fatalf("snapshot=%+v expected=%+v", snap, expected)
	}
	// Exercise the supplied SDK handler's voucher -> Discover -> binding identity.
	h := newHandler(sdk.ConnectorInfo{})
	list, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil || len(list.List) != 1 {
		t.Fatalf("SDK discovery: %v %v", list, err)
	}
	var protocolConfig map[string]any
	if err := json.Unmarshal([]byte(list.List[0].ProtocolConfig), &protocolConfig); err != nil || protocolConfig["remote_id"] != devices[0].ID {
		t.Fatalf("SDK remote ID: %v %v", protocolConfig, err)
	}
	firstDeviceNumber := list.List[0].DeviceNumber
	// Same access-point configuration without remote_id drives both operations.
	cfg["timeout_seconds"] = float64(1)
	cfg["source_id"] = "factory-b"
	again, err := Discover(context.Background(), cfg)
	if err != nil || again[0].ID != devices[0].ID {
		t.Fatalf("ID changed: %v %v", again, err)
	}
	list, err = h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil || len(list.List) != 1 || list.List[0].DeviceNumber == firstDeviceNumber {
		t.Fatalf("SDK source isolation: %v %v", list, err)
	}
	cfg["path"] = float64(2)
	second, err := Discover(context.Background(), cfg)
	if err != nil || second[0].ID == devices[0].ID {
		t.Fatalf("path collision: %v %v", second, err)
	}
	cfg["host"] = "2001:0db8:0:0:0:0:0:1"
	v6, err := Discover(context.Background(), cfg)
	if err != nil || len(v6) != 1 {
		t.Fatalf("IPv6 %v %v", v6, err)
	}
}
func TestNativeBridgeVendorFailures(t *testing.T) {
	t.Setenv("FOCAS_BRIDGE_PATH", nativeBridge(t))
	for _, name := range []string{"cnc_allclibhndl3", "cnc_setpath", "cnc_sysinfo", "cnc_statinfo", "cnc_acts", "cnc_actf", "cnc_freelibhndl"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("FOCAS_TEST_SCENARIO", name)
			trace := filepath.Join(t.TempDir(), "trace")
			t.Setenv("FOCAS_TEST_TRACE", trace)
			got, err := Collect(context.Background(), accessConfig())
			if err == nil || got != nil || !strings.Contains(err.Error(), name+" returned -16") {
				t.Fatalf("%v %v", got, err)
			}
			log := fileText(t, trace)
			if name == "cnc_allclibhndl3" {
				if strings.Contains(log, "cnc_freelibhndl") {
					t.Fatal("closed unallocated handle")
				}
			} else if !strings.HasSuffix(log, "cnc_freelibhndl\n") {
				t.Fatal("handle leak", log)
			}
		})
	}
	t.Run("discovery error", func(t *testing.T) {
		t.Setenv("FOCAS_TEST_SCENARIO", "cnc_sysinfo")
		got, err := Discover(context.Background(), accessConfig())
		if err == nil || got != nil {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("JSON escaping", func(t *testing.T) {
		t.Setenv("FOCAS_TEST_SCENARIO", "escape")
		got, err := Collect(context.Background(), accessConfig())
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range got {
			if v["series"] != "B\"\\\n" {
				t.Fatal(v)
			}
		}
	})
	t.Run("deadline", func(t *testing.T) {
		t.Setenv("FOCAS_TEST_SCENARIO", "slow")
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := Collect(ctx, accessConfig())
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
			t.Fatalf("%v", err)
		}
	})
}
func fixtureBridge(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture-bridge")
	// Literal fixture output; shell quoting prevents interpreting fixture contents.
	content := "#!/bin/sh\nprintf '%s\\n' '" + strings.ReplaceAll(body, "'", "'\"'\"'") + "'\n"
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FOCAS_BRIDGE_PATH", path)
}
func TestRejectInvalidUpstream(t *testing.T) {
	valid := strings.TrimSpace(fileText(t, "testdata/collect.json"))
	cases := map[string]string{"malformed": "{", "trailing": valid + " {}", "wrong protocol": strings.Replace(valid, "focas-read/1", "focas-read/2", 1), "wrong path": strings.Replace(valid, `"path":1`, `"path":2`, 1), "missing numeric": strings.Replace(valid, `,"feedrate_raw":1250`, "", 1), "null status": strings.Replace(valid, `"status":{"mode":1,"run":3,"motion":1,"mstb":0,"emergency":0,"alarm":0,"edit":0}`, `"status":null`, 1), "missing system": `{"protocol":"focas-read/1","path":1}`, "oversize": strings.Repeat(" ", 70000) + valid}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			fixtureBridge(t, body)
			got, err := Collect(context.Background(), accessConfig())
			if err == nil || got != nil {
				t.Fatalf("accepted invalid snapshot: %v %v", got, err)
			}
		})
	}
	t.Run("valid zero", func(t *testing.T) {
		fixtureBridge(t, strings.ReplaceAll(strings.ReplaceAll(valid, "2500", "0"), "1250", "0"))
		got, err := Collect(context.Background(), accessConfig())
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range got {
			if d["spindle_speed_raw"] != int64(0) {
				t.Fatal(d)
			}
		}
	})
	t.Run("missing executable", func(t *testing.T) {
		t.Setenv("FOCAS_BRIDGE_PATH", filepath.Join(t.TempDir(), "absent"))
		_, err := Discover(context.Background(), accessConfig())
		if err == nil {
			t.Fatal("expected installation error")
		}
	})
}
func TestConfigAndIdentity(t *testing.T) {
	for _, cfg := range []map[string]any{nil, {"host": "x;touch"}, {"host": "-x"}, {"host": "a..b"}, {"host": "https://example.com"}, {"host": "x", "port": 0}, {"host": "x", "port": 1.5}, {"host": "x", "path": 11}, {"host": "x", "timeout_seconds": "1"}, {"host": "x", "port": math.NaN()}, {"host": "x", "path": nil}} {
		if _, err := parseFOCASConfig(cfg); err == nil {
			t.Fatalf("accepted %v", cfg)
		}
	}
	a, err := parseFOCASConfig(accessConfig())
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseFOCASConfig(map[string]any{"host": "cnc.example", "port": json.Number("8193"), "path": 1, "timeout_seconds": 2})
	if err != nil || a.id() != b.id() {
		t.Fatalf("%v %v %v", a, b, err)
	}
	for _, cfg := range []map[string]any{{"host": "other.example"}, {"host": "cnc.example", "port": 8194}, {"host": "cnc.example", "path": 2}} {
		c, err := parseFOCASConfig(cfg)
		if err != nil || a.id() == c.id() {
			t.Fatalf("collision %v %v", cfg, err)
		}
	}
	schema := Schema()
	props := schema["properties"].(map[string]any)
	if _, ok := props["source_id"]; ok {
		t.Fatal("source_id belongs to runtime")
	}
	h := newHandler(sdk.ConnectorInfo{})
	form, err := h.FormConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := form.Schema["properties"].(map[string]any)["source_id"]; !ok {
		t.Fatal("runtime source_id missing")
	}
}
