package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

type fakeRunner struct {
	responses map[string][]byte
	calls     [][]string
	err       error
}

func (f *fakeRunner) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.err != nil {
		return nil, f.err
	}
	if strings.Contains(strings.Join(args, " "), " slaves") {
		return f.responses["slaves"], nil
	}
	return f.responses["upload"], nil
}

func TestDiscoverAndCollectWithIgHTextSamples(t *testing.T) {
	slaves, err := os.ReadFile("testdata/slaves.txt")
	if err != nil {
		t.Fatal(err)
	}
	upload, err := os.ReadFile("testdata/sdo-upload.txt")
	if err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{responses: map[string][]byte{"slaves": slaves, "upload": upload}}
	old := runCommand
	runCommand = runner
	defer func() { runCommand = old }()
	cfg := map[string]any{
		"ethercat_bin": "/usr/bin/ethercat", "master_index": 2,
		"objects": []any{map[string]any{"name": "temperature", "index": "0x2000", "subindex": "1", "type": "uint16", "scale": 0.1}},
	}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 || devices[1].ID != "position-1" || devices[1].Name != "EL3162  2-channel analog input 0-10V" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := readings["position-1"]["temperature"]; got != float64(10) {
		t.Fatalf("temperature = %#v", got)
	}
	if got := readings["position-2"]["state"]; got != "SAFEOP" {
		t.Fatalf("state = %#v", got)
	}
	wantRead := []string{"-m", "2", "upload", "--position", "0", "--type", "uint16", "0x2000", "0x01"}
	if !reflect.DeepEqual(runner.calls[2], wantRead) {
		t.Fatalf("SDO args = %#v", runner.calls[2])
	}
}

func TestDiscoverRejectsUnexpectedOutput(t *testing.T) {
	runner := &fakeRunner{responses: map[string][]byte{"slaves": []byte("this is not IgH output\n")}}
	old := runCommand
	runCommand = runner
	defer func() { runCommand = old }()
	if _, err := Discover(context.Background(), map[string]any{}); err == nil {
		t.Fatal("expected parser error")
	}
}

func TestCollectRejectsBadObjectAndCommandFailure(t *testing.T) {
	if _, err := configuredObjects(map[string]any{"objects": []any{map[string]any{"name": "bad", "index": "0x10000", "subindex": "0", "type": "uint16"}}}); err == nil {
		t.Fatal("expected index range error")
	}
	runner := &fakeRunner{err: errors.New("master is unavailable")}
	old := runCommand
	runCommand = runner
	defer func() { runCommand = old }()
	if _, err := Collect(context.Background(), map[string]any{"objects": []any{}}); err == nil {
		t.Fatal("expected command error")
	}
}

func TestParseSDOValueRejectsInvalidAndParsesSigned(t *testing.T) {
	if v, err := parseSDOValue("-12", "int16"); err != nil || v != int64(-12) {
		t.Fatalf("signed parse = %#v, %v", v, err)
	}
	if _, err := parseSDOValue("not-a-number", "uint16"); err == nil {
		t.Fatal("expected parse error")
	}
}
