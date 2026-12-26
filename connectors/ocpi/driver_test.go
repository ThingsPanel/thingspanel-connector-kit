package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func testConfig(url string) map[string]any {
	return map[string]any{"locations_url": url, "token": "offline-secret", "page_limit": 1}
}

func TestDiscoverAndCollectPaginatedOfflineSample(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Token offline-secret" {
			t.Errorf("unexpected authorization %q", r.Header.Get("Authorization"))
		}
		if r.URL.Query().Get("limit") != "1" {
			t.Errorf("limit missing: %s", r.URL.RawQuery)
		}
		switch r.URL.Query().Get("offset") {
		case "0":
			w.Header().Set("Link", "<"+strings.TrimRight("http://"+r.Host, "/")+"/locations?offset=1&limit=1>; rel=\"next\"")
			_, _ = w.Write([]byte(fixture(t, "locations-page-1.json")))
		case "1":
			_, _ = w.Write([]byte(fixture(t, "locations-page-2.json")))
		default:
			http.Error(w, "unexpected offset", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL + "/locations")
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "loc-01/EVSE-001" || devices[1].ID != "loc-02/EVSE-009" {
		t.Fatalf("unexpected discovered devices: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("expected two pages for each call, got %d calls", calls)
	}
	got := readings[devices[0].ID]
	if got["status"] != "AVAILABLE" || got["connector_count"] != 1 || got["max_electric_power_w"] != 22000 || got["latitude"] != 39.98 {
		t.Fatalf("unexpected telemetry: %#v", got)
	}
	if readings[devices[1].ID]["status"] != "CHARGING" {
		t.Fatalf("second EVSE missing: %#v", readings)
	}
}

func TestDiscoverRejectsMissingTokenAndInvalidOCPIStatus(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"locations_url": "https://example.test/locations"}); err == nil {
		t.Fatal("expected missing token error")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status_code":2001,"status_message":"Unauthorized","data":null}`))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), testConfig(srv.URL)); err == nil || !strings.Contains(err.Error(), "2001") {
		t.Fatalf("expected OCPI status error, got %v", err)
	}
}

func TestDiscoverRejectsDuplicateEVSEAndPaginationLoop(t *testing.T) {
	body := `{"status_code":1000,"data":[{"id":"L","evses":[{"uid":"E","status":"AVAILABLE"},{"uid":"E","status":"CHARGING"}]}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "loop") {
			w.Header().Set("Link", "<"+r.URL.String()+">; rel=\"next\"")
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), testConfig(srv.URL+"/locations")); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate rejection, got %v", err)
	}
	if _, err := Discover(context.Background(), testConfig(srv.URL+"/loop")); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Fatalf("expected pagination loop rejection, got %v", err)
	}
}
