package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverCollectOpenADRHTTPPull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != defaultEventPath {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/xml; charset=utf-8" {
			t.Errorf("content type = %q", r.Header.Get("Content-Type"))
		}
		requestBytes := make([]byte, 4096)
		n, _ := r.Body.Read(requestBytes)
		requestBody := string(requestBytes[:n])
		if !strings.Contains(requestBody, "VEN-demo") || !strings.Contains(requestBody, "oadrRequestEvent") {
			t.Errorf("unexpected request %s", requestBody)
		}
		w.Header().Set("Content-Type", "application/xml")
		sample, err := os.ReadFile(filepath.Join("samples", "oadr-distribute-event.xml"))
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = w.Write(sample)
	}))
	defer server.Close()
	cfg := map[string]any{"endpoint": server.URL, "ven_id": "VEN-demo"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "event-42" {
		t.Fatalf("devices = %#v", devices)
	}
	again, err := Discover(context.Background(), cfg)
	if err != nil || again[0].ID != devices[0].ID {
		t.Fatalf("unstable Discover: %#v, %v", again, err)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]
	if got == nil || got["event_status"] != "active" || got["active_duration"] != "PT1H" {
		t.Fatalf("reading = %#v", got)
	}
	signals, ok := got["signals"].([]map[string]any)
	if !ok || len(signals) != 1 || signals[0]["signal_id"] != "sig-1" {
		t.Fatalf("signals = %#v", got["signals"])
	}
	intervals := signals[0]["intervals"].([]map[string]any)
	if intervals[0]["value"] != "2.5" || intervals[0]["interval_id"] != 0 {
		t.Fatalf("interval = %#v", intervals[0])
	}
}

func TestLiveSimulatorDiscoverCollect(t *testing.T) {
	endpoint := os.Getenv("OPENADR_LAB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set OPENADR_LAB_ENDPOINT to run against live/sim.py")
	}
	cfg := map[string]any{"endpoint": endpoint, "ven_id": "VEN-lab-openadr", "source_id": "lab-openadr"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "event-lab-1" {
		t.Fatalf("unexpected discovered devices %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings["event-lab-1"]
	if got["event_status"] != "active" || got["modification_number"] != uint32(2) {
		t.Fatalf("unexpected lab reading %#v", got)
	}
}

func TestOpenADRErrorsAreReturned(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"http error": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		},
		"malformed xml": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<not-closed") },
		"VTN application error": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `<oadrPayload><oadrSignedObject><oadrResponse><eiResponse><responseCode>452</responseCode><responseDescription>unknown VEN</responseDescription></eiResponse></oadrResponse></oadrSignedObject></oadrPayload>`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			_, err := Discover(context.Background(), map[string]any{"endpoint": server.URL, "ven_id": "VEN-demo"})
			if err == nil {
				t.Fatal("expected VTN error")
			}
		})
	}
}

func TestInvalidConfigAndSchema(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"endpoint": "", "ven_id": "v"}); err == nil {
		t.Fatal("expected invalid endpoint")
	}
	if _, err := Discover(context.Background(), map[string]any{"endpoint": "https://vtn.example/EiEvent"}); err == nil {
		t.Fatal("expected missing VEN ID")
	}
	s := Schema()
	props, ok := s["properties"].(map[string]any)
	if !ok || props["endpoint"] == nil || props["ven_id"] == nil {
		t.Fatalf("schema properties = %#v", s["properties"])
	}
}
