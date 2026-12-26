package main

import (
	"encoding/hex"
	"math"
	"reflect"
	"testing"
)

func decodeHex(t *testing.T, l Layout, raw string) map[string]any {
	t.Helper()
	b, err := hex.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, err := l.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func baseLayout(bits int, fields ...Field) Layout {
	return Layout{VendorID: 65535, DeviceID: 1001, BitLength: bits, Fields: fields}
}
func TestCodecBitOrderAndSigned(t *testing.T) {
	// IO-Link Interface Specification F.21: record 0x32F1, 14-bit value plus two flags.
	l := baseLayout(16, Field{Name: "level", Type: "UIntegerT", BitOffset: 2, BitLength: 14}, Field{Name: "min", Type: "BooleanT", BitOffset: 1, BitLength: 1}, Field{Name: "max", Type: "BooleanT", BitLength: 1})
	got := decodeHex(t, l, "32F1")
	want := map[string]any{"level": uint64(3260), "min": false, "max": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v want %v", got, want)
	}
	l.Fields[0].Type = "IntegerT"
	got = decodeHex(t, l, "FF59")
	if got["level"] != int64(-42) || got["max"] != true {
		t.Fatal(got)
	}
	// Unaligned field crosses a byte boundary.
	l = baseLayout(16, Field{Name: "cross", Type: "UIntegerT", BitOffset: 6, BitLength: 6})
	if got = decodeHex(t, l, "0FC0"); got["cross"] != uint64(63) {
		t.Fatal(got)
	}
	l = baseLayout(1, Field{Name: "flag", Type: "BooleanT", BitLength: 1})
	if got = decodeHex(t, l, "01"); got["flag"] != true {
		t.Fatal(got)
	}
}
func TestCodecFloatAndWideInteger(t *testing.T) {
	l := baseLayout(32, Field{Name: "value", Type: "Float32T", BitLength: 32})
	if got := decodeHex(t, l, "41C00000"); got["value"] != float64(24) {
		t.Fatal(got)
	}
	for _, raw := range []string{"7FC00000", "7F800000", "FF800000"} {
		b, _ := hex.DecodeString(raw)
		if _, err := l.Decode(b); err == nil {
			t.Fatal("nonfinite", raw)
		}
	}
	for _, tc := range []struct {
		kind, raw string
		want      any
	}{
		{"UIntegerT", "FFFFFFFFFFFFFFFF", "18446744073709551615"},
		{"IntegerT", "8000000000000000", "-9223372036854775808"},
		{"IntegerT", "FFFFFFFFFFFFFFFF", int64(-1)},
		{"UIntegerT", "001FFFFFFFFFFFFF", uint64(9007199254740991)},
		{"UIntegerT", "0020000000000000", "9007199254740992"},
	} {
		l = baseLayout(64, Field{Name: "value", Type: tc.kind, BitLength: 64})
		got := decodeHex(t, l, tc.raw)
		if got["value"] != tc.want {
			t.Fatalf("%s %s: %v want %v", tc.kind, tc.raw, got, tc.want)
		}
	}
	scale := 0.0
	l = baseLayout(8, Field{Name: "value", Type: "UIntegerT", BitLength: 8, Scale: &scale, Offset: 7})
	if got := decodeHex(t, l, "FF"); got["value"] != float64(7) {
		t.Fatal(got)
	}
	scale = 0.1
	l = baseLayout(16, Field{Name: "value", Type: "IntegerT", BitLength: 14, BitOffset: 2, Scale: &scale})
	if got := decodeHex(t, l, "FF58"); math.Abs(got["value"].(float64)+4.2) > 1e-10 {
		t.Fatal(got)
	}
}
func TestCodecRejectsInvalidLayouts(t *testing.T) {
	valid := Field{Name: "value", Type: "UIntegerT", BitLength: 8}
	one := 1.0
	bad := []Layout{
		baseLayout(0, valid), baseLayout(257, valid), baseLayout(8),
		baseLayout(8, Field{Name: "iol_status", Type: "UIntegerT", BitLength: 8}),
		baseLayout(8, Field{Name: "bad-name", Type: "UIntegerT", BitLength: 8}),
		baseLayout(8, Field{Name: "value", Type: "ArrayT", BitLength: 8}),
		baseLayout(8, Field{Name: "value", Type: "BooleanT", BitLength: 8}),
		baseLayout(8, Field{Name: "value", Type: "BooleanT", BitLength: 1, Scale: &one}),
		baseLayout(16, Field{Name: "value", Type: "Float32T", BitLength: 16}),
		baseLayout(8, Field{Name: "value", Type: "UIntegerT", BitLength: 9}),
		baseLayout(8, Field{Name: "value", Type: "UIntegerT", BitLength: 8, BitOffset: -1}),
		baseLayout(16, valid, valid),
		baseLayout(16, valid, Field{Name: "other", Type: "IntegerT", BitLength: 8, BitOffset: 7}),
	}
	for i, l := range bad {
		if err := l.validate(); err == nil {
			t.Fatalf("accepted layout %d: %+v", i, l)
		}
	}
	l := baseLayout(8, valid)
	l.VendorID = 0
	if err := l.validate(); err == nil {
		t.Fatal("no identity guard")
	}
	l = baseLayout(8, valid)
	if _, err := l.Decode([]byte{1, 2}); err == nil {
		t.Fatal("length mismatch")
	}
	l = baseLayout(64, Field{Name: "wide", Type: "UIntegerT", BitLength: 64, Scale: &one})
	if _, err := l.Decode([]byte{255, 255, 255, 255, 255, 255, 255, 255}); err == nil {
		t.Fatal("scaled wide int loses precision")
	}
}
