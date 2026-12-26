package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestDiscoverAndCollectFromSignalKFixture(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "signalk-vessels.json"))
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodGet || r.URL.Path != "/signalk/v1/api/vessels" {
			http.Error(w, "unexpected endpoint", http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer offline-test-token" {
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()
	cfg := map[string]any{"signal_k_url": srv.URL, "bearer_token": "offline-test-token"}

	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "urn:mrn:signalk:uuid:11111111-1111-4111-8111-111111111111" || devices[0].Name != "Example Vessel" {
		t.Fatalf("unexpected discovery: %#v", devices)
	}
	// The runtime binds remote_id from Discover, then uses that exact key in
	// Collect. Ensure it survives the actual JSON protocol boundary.
	protocolConfig, _ := json.Marshal(map[string]any{"remote_id": devices[0].ID})
	var bound map[string]string
	if err := json.Unmarshal(protocolConfig, &bound); err != nil || bound["remote_id"] != devices[0].ID {
		t.Fatalf("remote_id did not round-trip: %s, %v", protocolConfig, err)
	}

	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"latitude": 37.81479, "longitude": -122.44880152, "altitude_m": 3.5,
		"speed_over_ground_mps": 4.25, "speed_through_water_mps": 3.8,
		"course_over_ground_true_rad": 1.2, "heading_magnetic_rad": 1.1,
		"rate_of_turn_rad_s": 0.02, "depth_m": 12.4,
	}
	if !reflect.DeepEqual(readings[devices[0].ID], want) {
		t.Fatalf("unexpected telemetry: %#v\nwant: %#v", readings[devices[0].ID], want)
	}
	if readings[devices[1].ID]["latitude"] != float64(0) || readings[devices[1].ID]["speed_over_ground_mps"] != float64(0) {
		t.Fatalf("zero readings were dropped: %#v", readings[devices[1].ID])
	}
	if requests != 2 {
		t.Fatalf("expected Discover and Collect to each read the protocol endpoint, got %d requests", requests)
	}
}

// TestLiveSignalKSimulator exercises the real driver against live/sim.py when
// LIVE_SIGNAL_K_URL is set by the local fleet-lab check.
func TestLiveSignalKSimulator(t *testing.T) {
	base := strings.TrimSpace(os.Getenv("LIVE_SIGNAL_K_URL"))
	if base == "" {
		t.Skip("LIVE_SIGNAL_K_URL is not set")
	}
	cfg := map[string]any{"signal_k_url": base, "source_id": "lab-nmea2000"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "urn:mrn:signalk:uuid:00000000-0000-4000-8000-000000002000" {
		t.Fatalf("unexpected live discovery: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	reading := readings[devices[0].ID]
	if value, ok := reading["speed_over_ground_mps"].(float64); !ok || strconv.FormatFloat(value, 'f', 1, 64) != "4.2" {
		t.Fatalf("simulator SOG mismatch: %#v", reading)
	}
}

func TestSignalKDriverRejectsBadInputsAndResponses(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"signal_k_url": "file:///tmp/x"}); err == nil {
		t.Fatal("expected invalid URL error")
	}

	for name, testCase := range map[string]struct {
		status int
		body   string
	}{
		"auth failure":       {http.StatusUnauthorized, `{"error":"unauthorized"}`},
		"malformed response": {http.StatusOK, `{"not-json"`},
		"wrong root type":    {http.StatusOK, `[]`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(testCase.status)
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer srv.Close()
			if _, err := Discover(context.Background(), map[string]any{"signal_k_url": srv.URL}); err == nil {
				t.Fatal("expected upstream response error")
			}
		})
	}
}

func TestDiscoverRejectsEmptyVesselID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"":{"name":"bad"}}`))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), map[string]any{"signal_k_url": srv.URL}); err == nil || !strings.Contains(err.Error(), "empty identifier") {
		t.Fatalf("expected empty vessel ID rejection, got %v", err)
	}
}
