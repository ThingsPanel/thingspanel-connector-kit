package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverAndCollectSEPXML(t *testing.T) {
	list := fixture(t, "der-list.xml")
	status := fixture(t, "der-status.xml")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "operator" || pass != "secret" {
			http.Error(w, "auth required", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/sep+xml")
		switch r.URL.Path {
		case "/sep2/edev/1/der":
			_, _ = w.Write(list)
		case "/sep2/edev/1/der/7/ders":
			_, _ = w.Write(status)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := map[string]any{"base_url": server.URL, "der_list_path": "/sep2/edev/1/der", "username": "operator", "password": "secret"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "inverter-7" || devices[0].Name != "屋顶光伏逆变器" {
		t.Fatalf("unexpected discovered devices: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]
	if got["readingTime"] != int64(1735200000) || got["genConnectStatus"] != int64(1) || got["inverterStatus"] != int64(4) || got["alarmStatus"] != int64(0) {
		t.Fatalf("unexpected status telemetry: %#v", got)
	}
}

func TestDiscoverRejectsUnexpectedResourceAndCollectHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wrong" {
			w.Write([]byte(`<Foo xmlns="urn:ieee:std:2030.5:ns"/>`))
			return
		}
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer server.Close()
	if _, err := Discover(context.Background(), map[string]any{"base_url": server.URL, "der_list_path": "/wrong"}); err == nil {
		t.Fatal("expected resource type validation error")
	}
	if _, err := Collect(context.Background(), map[string]any{"base_url": server.URL}); err == nil {
		t.Fatal("expected HTTP error")
	}
}

func TestInvalidConfiguration(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{}); err == nil {
		t.Fatal("expected missing base_url error")
	}
	if _, err := Collect(context.Background(), map[string]any{"base_url": "file:///tmp/sep"}); err == nil {
		t.Fatal("expected scheme validation error")
	}
	if _, _, err := endpoint(context.Background(), map[string]any{"base_url": "https://example.test", "ca_cert_pem": "not a certificate"}); err == nil {
		t.Fatal("expected malformed CA error")
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
