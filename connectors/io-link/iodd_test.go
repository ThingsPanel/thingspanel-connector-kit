package main

import (
	"os"
	"strings"
	"testing"
)

func ioddFixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/demo-IODD1.1.xml")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func TestIODDSimpleTypes(t *testing.T) {
	for _, tc := range []struct {
		kind, length, raw string
		want              any
	}{
		{"BooleanT", "1", "01", true}, {"Float32T", "32", "41480000", float64(12.5)},
		{"IntegerT", "16", "FFF6", int64(-10)}, {"UIntegerT", "16", "1234", uint64(4660)},
	} {
		raw := `<IODevice xmlns="http://www.io-link.com/IODD/2010/10" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><ProfileBody><DeviceIdentity vendorId="65535" deviceId="1001"/><DeviceFunction><ProcessDataCollection><ProcessData id="P"><ProcessDataIn bitLength="` + tc.length + `"><Datatype xsi:type="` + tc.kind + `" bitLength="` + tc.length + `"/></ProcessDataIn></ProcessData></ProcessDataCollection></DeviceFunction></ProfileBody></IODevice>`
		layout, err := parseIODD([]byte(raw), "")
		if err != nil {
			t.Fatal(err)
		}
		if got := decodeHex(t, *layout, tc.raw); got["pd_value"] != tc.want {
			t.Fatal(got)
		}
	}
}
func TestIODDRejectsUnsupportedOrWrongLayouts(t *testing.T) {
	good := ioddFixture(t)
	tests := []struct{ name, raw, id string }{
		{"malformed", `<IODevice>`, ""},
		{"wrong namespace", strings.ReplaceAll(good, "http://www.io-link.com/IODD/2010/10", "urn:other"), ""},
		{"DTD", `<!DOCTYPE IODevice []>` + good, ""},
		{"multiple roots", good + good, ""},
		{"missing identity", strings.ReplaceAll(good, "DeviceIdentity", "WrongIdentity"), ""},
		{"missing PD", strings.ReplaceAll(good, "ProcessDataIn", "ProcessDataOut"), ""},
		{"unknown layout", good, "not-present"},
		{"unsupported type", strings.ReplaceAll(good, `xsi:type="IntegerT"`, `xsi:type="StringT"`), ""},
		{"unresolved reference", strings.ReplaceAll(good, `datatypeId="DT_Temp"`, `datatypeId="missing"`), ""},
		{"overlap", strings.ReplaceAll(good, `bitOffset="1"`, `bitOffset="2"`), ""},
		{"out of bounds", strings.ReplaceAll(good, `bitOffset="2"`, `bitOffset="4"`), ""},
		{"duplicate subindex", strings.ReplaceAll(good, `subindex="2"`, `subindex="1"`), ""},
		{"record size", strings.Replace(good, `xsi:type="RecordT" bitLength="16"`, `xsi:type="RecordT" bitLength="32"`, 1), ""},
		{"vendor zero", strings.ReplaceAll(good, `vendorId="65535"`, `vendorId="0"`), ""},
		{"conditional default", strings.ReplaceAll(good, `<ProcessData id="P_Temperature">`, `<ProcessData id="P_Temperature"><Condition variableId="V_Mode" value="1"/>`), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if layout, err := parseIODD([]byte(tc.raw), tc.id); err == nil {
				t.Fatalf("accepted %+v", layout)
			}
		})
	}
	conditional := strings.ReplaceAll(good, `<ProcessData id="P_Temperature">`, `<ProcessData id="P_Temperature"><Condition variableId="V_Mode" value="1"/>`)
	if _, err := parseIODD([]byte(conditional), "P_Temperature"); err != nil {
		t.Fatal("explicit selection", err)
	}
	// Two real layouts require an explicit ID, even if their datatypes happen to match.
	start := strings.Index(good, `<ProcessData id="P_Temperature">`)
	end := strings.Index(good, `</ProcessData>`) + len(`</ProcessData>`)
	variant := strings.ReplaceAll(good[start:end], `id="P_Temperature"`, `id="P_Other"`)
	multi := strings.ReplaceAll(good, `</ProcessDataCollection>`, variant+`</ProcessDataCollection>`)
	if _, err := parseIODD([]byte(multi), ""); err == nil {
		t.Fatal("ambiguous layouts")
	}
	if _, err := parseIODD([]byte(multi), "P_Other"); err != nil {
		t.Fatal(err)
	}
}
