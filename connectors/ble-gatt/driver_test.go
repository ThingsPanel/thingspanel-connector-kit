package main

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

type fakeBLE struct {
	devices []bleDevice
	values  map[string]map[string]any
	readErr error
	wait    time.Duration
}

func (f fakeBLE) discover(ctx context.Context, _ string, d time.Duration) ([]bleDevice, error) {
	if f.wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(f.wait):
		}
	}
	return f.devices, nil
}
func (f fakeBLE) read(_ context.Context, id string, cs []characteristic) (map[string]any, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	v, ok := f.values[id]
	if !ok {
		return nil, errors.New("missing")
	}
	return v, nil
}

func TestDiscoverStableIDsAndFilter(t *testing.T) {
	old := makeBLEClient
	defer func() { makeBLEClient = old }()
	makeBLEClient = func() bleClient {
		return fakeBLE{devices: []bleDevice{{ID: "aa:bb", Name: "sensor"}, {ID: "AA:BB", Name: "dupe"}, {ID: "cc:dd"}}}
	}
	got, err := Discover(context.Background(), map[string]any{"adapter": "hci0", "scan_seconds": 1, "address": "aa:bb"})
	if err != nil || len(got) != 1 || got[0].ID != "AA:BB" || got[0].Name != "sensor" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestCollectReadsTelemetryAndRejectsBadConfig(t *testing.T) {
	old := makeBLEClient
	defer func() { makeBLEClient = old }()
	makeBLEClient = func() bleClient {
		return fakeBLE{devices: []bleDevice{{ID: "AA:BB"}, {ID: "CC:DD"}}, values: map[string]map[string]any{"AA:BB": {"temp": 21.5}, "CC:DD": {"temp": 19.0}}}
	}
	cfg := map[string]any{"scan_seconds": 1, "characteristics": []any{map[string]any{"uuid": "1234", "name": "temp", "type": "uint16", "scale": 0.1}}}
	got, err := Collect(context.Background(), cfg)
	if err != nil || !reflect.DeepEqual(got, map[string]map[string]any{"AA:BB": {"temp": 21.5}, "CC:DD": {"temp": 19.0}}) {
		t.Fatalf("got %#v, err %v", got, err)
	}
	cfg["characteristics"] = []any{map[string]any{"uuid": "1234", "name": "temp", "type": "wat"}}
	if _, err = Collect(context.Background(), cfg); err == nil {
		t.Fatal("unsupported type should fail")
	}
}

func TestDecodeGATTValues(t *testing.T) {
	cases := []struct {
		raw  []byte
		c    characteristic
		want any
	}{{[]byte{0x2c, 0x01}, characteristic{Type: "uint16", Endian: "little", Scale: .1}, 30.0}, {[]byte{0xff, 0xff}, characteristic{Type: "int16", Endian: "little", Scale: 1}, -1.0}, {[]byte{0, 0, 0x80, 0x3f}, characteristic{Type: "float32", Endian: "little", Scale: 2}, 2.0}, {[]byte{0x41, 0}, characteristic{Type: "string", ByteOffset: 0}, "A"}, {[]byte{0, 2}, characteristic{Type: "bool"}, false}}
	for _, tc := range cases {
		got, err := decodeValue(tc.raw, tc.c)
		if err != nil {
			t.Fatal(err)
		}
		if g, ok := got.(float64); ok {
			if w := tc.want.(float64); math.Abs(g-w) > 1e-9 {
				t.Fatalf("got %v want %v", g, w)
			}
		} else if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("got %#v want %#v", got, tc.want)
		}
	}
	if _, err := decodeValue([]byte{1}, characteristic{Type: "uint16"}); err == nil {
		t.Fatal("short characteristic must fail")
	}
}
