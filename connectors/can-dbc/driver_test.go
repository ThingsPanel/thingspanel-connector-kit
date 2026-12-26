package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func sampleConfig(t *testing.T) map[string]any {
	t.Helper()
	dbc, e := os.ReadFile("testdata/sample.dbc")
	if e != nil {
		t.Fatal(e)
	}
	return map[string]any{"source_type": "candump", "candump_path": filepath.Join("testdata", "sample.log"), "dbc": string(dbc)}
}
func TestDiscoverCollectCandumpAndDBC(t *testing.T) {
	cfg := sampleConfig(t)
	devices, e := Discover(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if len(devices) != 2 || devices[0].ID != "0x123" || devices[1].ID != "0x321" {
		t.Fatalf("discover got %#v", devices)
	}
	again, e := Discover(context.Background(), cfg)
	if e != nil || devices[0].ID != again[0].ID {
		t.Fatalf("IDs unstable: %#v %#v %v", devices, again, e)
	}
	got, e := Collect(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if got["0x123"]["Mode"] != int64(2) || got["0x123"]["Temperature"] != int64(-38) || got["0x321"]["Count"] != int64(42) {
		t.Fatalf("unexpected decoded values %#v", got)
	}
	if _, ok := got["0x123"]["Speed"]; ok {
		t.Fatal("inactive multiplexed speed should be omitted")
	}
}
func TestDriverRejectsInvalidInputs(t *testing.T) {
	if _, e := parseDBC(""); e == nil {
		t.Fatal("expected empty DBC error")
	}
	if _, _, e := parseCandumpLine("can0 123 [2] FF"); e == nil {
		t.Fatal("expected short candump payload error")
	}
	if _, e := Discover(context.Background(), map[string]any{"source_type": "candump", "dbc": "BO_ 1 X: 1 ECU"}); e == nil {
		t.Fatal("expected missing path error")
	}
}
func TestSignalEndiannessAndSigned(t *testing.T) {
	little := canSignal{name: "u", start: 0, size: 12, little: true}
	v, e := extract([]byte{0x34, 0x02}, little)
	if e != nil || v != 0x234 {
		t.Fatalf("little got %x %v", v, e)
	}
	big := canSignal{name: "b", start: 7, size: 8}
	v, e = extract([]byte{0xA5}, big)
	if e != nil || v != 0xA5 {
		t.Fatalf("big got %x %v", v, e)
	}
	signed := canSignal{size: 8, signed: true, factor: 1, offset: 0}
	if physical(signed, 0xFE) != int64(-2) {
		t.Fatal("signed conversion failed")
	}
}
