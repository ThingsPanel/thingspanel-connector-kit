package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testCfg(path string) map[string]any {
	return map[string]any{"source_id": "lab-rx-1", "decoder_path": path, "device": "fixture:hex", "listen_seconds": 2, "meters": []any{
		map[string]any{"id": "00010206", "name": "测试水表", "driver": "lansenpu", "key": "NOKEY"},
		map[string]any{"id": "12345678", "driver": "multical21:c1", "key": "00112233445566778899AABBCCDDEEFF"},
	}}
}

func fakeDecoder(t *testing.T, output string, exit int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "wmbusmeters")
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, line := range strings.Split(output, "\n") {
		b.WriteString("printf '%s\\n' '")
		b.WriteString(line)
		b.WriteString("'\n")
	}
	b.WriteString("exit " + itoa(exit) + "\n")
	if err := os.WriteFile(p, []byte(b.String()), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TP_OMS_DECODER", p)
	return p
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	if n == 1 {
		return "1"
	}
	return "2"
}

func TestDiscoverCollectOMSDecodedRecords(t *testing.T) {
	bin := fakeDecoder(t, `{"media":"other","meter":"lansenpu","name":"MeterA","id":"00010206","a_counter":4711,"timestamp":"2021-09-12T08:45:52Z"}
{"media":"cold water","meter":"multical21","name":"MeterB","id":"12345678","total_m3":6.388,"status":"OK"}`, 0)
	cfg := testCfg(bin)
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "00010206" || devices[1].ID != "12345678" {
		t.Fatalf("unexpected stable discoveries: %#v", devices)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["00010206"]["a_counter"] != float64(4711) || got["12345678"]["total_m3"] != float64(6.388) {
		t.Fatalf("decoded fields missing: %#v", got)
	}
}

func TestDiscoverRejectsEmptyAndCollectFiltersUnknown(t *testing.T) {
	bin := fakeDecoder(t, `{"id":"99999999","value":4}`, 0)
	if _, err := Discover(context.Background(), testCfg(bin)); err == nil {
		t.Fatal("expected no configured response error")
	}
	if _, err := Collect(context.Background(), testCfg(bin)); err == nil {
		t.Fatal("expected no configured response error")
	}
}

func TestParseOMSConfigRejectsBadKeyAndDuplicate(t *testing.T) {
	cfg := testCfg("/bin/true")
	cfg["meters"] = []any{map[string]any{"id": "1", "driver": "auto", "key": "bad"}}
	if _, err := parseOMSConfig(cfg); err == nil {
		t.Fatal("expected invalid key error")
	}
	cfg["meters"] = []any{map[string]any{"id": "1", "driver": "auto"}, map[string]any{"id": "1", "driver": "auto"}}
	if _, err := parseOMSConfig(cfg); err == nil {
		t.Fatal("expected duplicate id error")
	}
}
