package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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

func TestDiscoverAndCollectMTConnectXML(t *testing.T) {
	probe, current := fixture(t, "probe.xml"), fixture(t, "current.xml")
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/factory/probe" {
			_, _ = w.Write([]byte(probe))
			return
		}
		if r.URL.Path == "/factory/current" {
			_, _ = w.Write([]byte(current))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cfg := map[string]any{"endpoint": srv.URL + "/factory", "source_id": "line-a"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 || devices[0].ID != "xpos" || devices[0].Name != "CNC-01 / X position" || !strings.Contains(devices[0].Description, "MILLIMETER") {
		t.Fatalf("unexpected discovery: %#v", devices)
	}
	again, err := Discover(context.Background(), cfg)
	if err != nil || !reflect.DeepEqual(devices, again) {
		t.Fatalf("discovery IDs/names are unstable: %#v, %v", again, err)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["xpos"]["value"] != 12.5 || got["exec"]["value"] != "ACTIVE" || got["alarm"]["value"] != "Door open" || got["alarm"]["native_code"] != "E42" {
		t.Fatalf("unexpected current observations: %#v", got)
	}
	if !reflect.DeepEqual(paths, []string{"/factory/probe", "/factory/probe", "/factory/current"}) {
		t.Fatalf("unexpected requests: %#v", paths)
	}
}

func TestDiscoverRejectsMissingDataItemIDs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<MTConnectDevices><Devices><Device name="empty"/></Devices></MTConnectDevices>`))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), map[string]any{"endpoint": srv.URL}); err == nil || !strings.Contains(err.Error(), "no DataItem IDs") {
		t.Fatalf("expected useful probe validation error, got %v", err)
	}
}

func TestDriverRejectsNonXMLAndHTTPFailure(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"http status":   func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "offline", 503) },
		"malformed xml": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<MTConnectDevices>`)) },
		"json response": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"devices":[]}`)) },
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			if _, err := Discover(context.Background(), map[string]any{"endpoint": srv.URL}); err == nil {
				t.Fatal("expected failure")
			}
		})
	}
}

func TestBasicAuthAndSchema(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "reader" || p != "secret" {
			http.Error(w, "unauthorized", 401)
			return
		}
		_, _ = w.Write([]byte(fixture(t, "probe.xml")))
	}))
	defer srv.Close()
	if _, err := Discover(context.Background(), map[string]any{"endpoint": srv.URL, "username": "reader", "password": "secret"}); err != nil {
		t.Fatal(err)
	}
	props, ok := Schema()["properties"].(map[string]any)
	if !ok || props["endpoint"] == nil || props["source_id"] == nil {
		t.Fatalf("bad schema: %#v", Schema())
	}
}
