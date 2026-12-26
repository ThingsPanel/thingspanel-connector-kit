package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLiveSimulatorThroughDriver(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable, skipping live simulator test")
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	cmd := exec.Command(python, "live/sim.py")
	cmd.Env = append(os.Environ(), "SIM_LISTEN=127.0.0.1:"+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	cfg := map[string]any{"base_url": "http://127.0.0.1:" + strconv.Itoa(port) + "/api/v2", "bearer_token": "uwb-lab-token", "source_id": "lab-uwb"}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var devices []Device
	for {
		devices, err = Discover(ctx, cfg)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("simulator did not answer Discover within 4 seconds: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	const wantID = "6d83a4e0-8b12-4ff0-a6e1-10a6a1f15c01"
	if len(devices) != 1 || devices[0].ID != wantID {
		t.Fatalf("unexpected simulator devices: %#v", devices)
	}
	for i := 0; i < 3; i++ {
		readings, err := Collect(ctx, cfg)
		if err != nil {
			t.Fatalf("Collect iteration %d: %v", i, err)
		}
		got := readings[wantID]
		if got["x"] != 12.5 || got["y"] != 7.25 || got["z"] != 1.2 {
			t.Fatalf("unexpected deterministic reading: %#v", got)
		}
	}
}

func TestDiscoverAndCollectWithOmloxFixtures(t *testing.T) {
	tracks := fixture(t, "trackables.json")
	first := fixture(t, "location-tag-1.json")
	second := fixture(t, "location-tag-2-empty.json")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sample-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body []byte
		switch r.URL.Path {
		case "/api/v2/trackables":
			body = tracks
		case "/api/v2/trackables/4e2e4b8a-0000-4000-8000-000000000001/locations":
			body = first
		case "/api/v2/trackables/4e2e4b8a-0000-4000-8000-000000000002/locations":
			body = second
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer s.Close()
	cfg := map[string]any{"base_url": s.URL + "/api", "bearer_token": "sample-secret", "source_id": "lab-hub"}

	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 2 {
		t.Fatalf("Discover() = %v, %v", devices, err)
	}
	if devices[0].ID != "4e2e4b8a-0000-4000-8000-000000000001" {
		t.Fatalf("unexpected stable device ID: %q", devices[0].ID)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]
	if got["x"] != 3.5 || got["y"] != 4.75 || got["z"] != 0.6 || got["accuracy_m"] != 0.12 {
		t.Fatalf("wrong latest coordinate mapping: %#v", got)
	}
	if _, ok := readings[devices[1].ID]; ok {
		t.Fatalf("trackable without active position must be omitted: %#v", readings)
	}
}

func TestDriverRejectsMissingCredentialsAndBadHubResponses(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"base_url": "http://localhost"}); err == nil {
		t.Fatal("Discover accepted missing bearer token")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/trackables" {
			_, _ = w.Write([]byte(`["track-1"]`))
			return
		}
		_, _ = w.Write([]byte(`[ {"position":{"type":"Point","coordinates":[7]},"provider_id":"p","provider_type":"uwb"} ]`))
	}))
	defer s.Close()
	if _, err := Collect(context.Background(), map[string]any{"base_url": s.URL, "bearer_token": "x"}); err == nil || !strings.Contains(err.Error(), "coordinates") {
		t.Fatalf("Collect should reject incomplete coordinate response, got %v", err)
	}
}

func TestDiscoverRejectsMalformedTrackablePayload(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]string{"", "ok"})
	}))
	defer s.Close()
	if _, err := Discover(context.Background(), map[string]any{"base_url": s.URL, "bearer_token": "x"}); err == nil {
		t.Fatal("Discover accepted empty trackable ID")
	}
}
