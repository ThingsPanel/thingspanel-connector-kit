package main

import (
	"context"
	"reflect"
	"testing"
)

func TestDiscoverAndCollectFromOfflineBTHomePacket(t *testing.T) {
	previous := scanAdvertisements
	scanAdvertisements = func(context.Context, map[string]any) (map[string]advertisement, error) {
		// BTHome spec example: UUID D2FC followed by unencrypted v2 data 40 02 C409 03 BF13.
		return map[string]advertisement{"AA:BB:CC:DD:EE:FF": {name: "DIY-sensor", data: []byte{0x40, 0x02, 0xc4, 0x09, 0x03, 0xbf, 0x13}}}, nil
	}
	defer func() { scanAdvertisements = previous }()
	devices, err := Discover(context.Background(), map[string]any{"adapter": "hci0", "scan_seconds": 5})
	if err != nil || len(devices) != 1 || devices[0].ID != "AA:BB:CC:DD:EE:FF" || devices[0].Name != "DIY-sensor" {
		t.Fatalf("Discover = %#v, %v", devices, err)
	}
	readings, err := Collect(context.Background(), map[string]any{"adapter": "hci0", "scan_seconds": 5})
	want := map[string]any{"temperature": int64(25), "humidity": 50.55}
	if err != nil || !reflect.DeepEqual(readings[devices[0].ID], want) {
		t.Fatalf("Collect = %#v, %v, want %#v", readings, err, want)
	}
}

func TestDecodeRejectsEncryptedWrongVersionUnknownAndTruncated(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil}, {"encrypted", []byte{0x41, 0x01, 50}}, {"wrong version", []byte{0x20, 0x01, 50}},
		{"unknown object", []byte{0x40, 0xee}}, {"truncated", []byte{0x40, 0x02, 0xc4}}, {"bad boolean", []byte{0x40, 0x15, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeBTHomeV2(tc.data); err == nil {
				t.Fatal("expected malformed or unsupported input to fail")
			}
		})
	}
}

func TestDecodeSignedAndRepeatedObjects(t *testing.T) {
	got, err := decodeBTHomeV2([]byte{0x40, 0x02, 0x9c, 0xff, 0x02, 0x64, 0x00})
	want := map[string]any{"temperature": int64(-1), "temperature_2": int64(1)}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("decode = %#v, %v", got, err)
	}
}
