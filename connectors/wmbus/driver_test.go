package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverAndCollectWMBusmetersJSONL(t *testing.T) {
	cfg := map[string]any{"source_id": "boiler-room", "readings_file": filepath.Join("testdata", "wmbusmeters.jsonl")}
	got, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "12345678" || got[0].Name != "Meter-A" || got[1].ID != "87654321" {
		t.Fatalf("unexpected discovered meters: %#v", got)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if readings["12345678"]["total_m3"] != json.Number("6.388") || readings["87654321"]["rssi_dbm"] != json.Number("-61") {
		t.Fatalf("unexpected telemetry: %#v", readings)
	}
}

func TestCollectLatestReadingAndIgnoresInvalidRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readings.jsonl")
	contents := "not-json\n{\"id\":\"00123400\",\"total_m3\":1}\n{\"id\":\"00123400\",\"total_m3\":2}\n{\"total_m3\":9}\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Collect(context.Background(), map[string]any{"source_id": "test", "readings_file": path})
	if err != nil {
		t.Fatal(err)
	}
	if got["00123400"]["total_m3"] != json.Number("2") {
		t.Fatalf("expected latest row keyed by exact stable ID, got %#v", got)
	}
}

func TestDiscoverRejectsInvalidConfiguration(t *testing.T) {
	for _, cfg := range []map[string]any{
		{"readings_file": "missing"},
		{"source_id": "test"},
		{"source_id": "test", "readings_file": filepath.Join(t.TempDir(), "absent.jsonl")},
	} {
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatalf("expected configuration/file error for %#v", cfg)
		}
	}
}

func TestSchemaUsesMapPropertiesAndRequiresSourceAndFile(t *testing.T) {
	s := Schema()
	props, ok := s["properties"].(map[string]any)
	if !ok || props["source_id"] == nil || props["readings_file"] == nil {
		t.Fatalf("invalid schema properties: %#v", s)
	}
}

func TestDiscoverCollectFromWMBusmetersHTTPStream(t *testing.T) {
	row := `{"media":"cold water","meter":"multical21","name":"Meter-A","id":"12345678","total_m3":6.388,"rssi_dbm":-40}` + "\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readings.jsonl" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(row))
	}))
	defer srv.Close()
	cfg := map[string]any{"source_id": "lab-wmbus", "endpoint": srv.URL + "/readings.jsonl"}
	for i := 0; i < 3; i++ {
		devices, err := Discover(context.Background(), cfg)
		if err != nil || len(devices) != 1 || devices[0].ID != "12345678" {
			t.Fatalf("discover pass %d: devices=%#v err=%v", i, devices, err)
		}
		data, err := Collect(context.Background(), cfg)
		if err != nil || data["12345678"]["total_m3"] != json.Number("6.388") {
			t.Fatalf("collect pass %d: data=%#v err=%v", i, data, err)
		}
	}
}
