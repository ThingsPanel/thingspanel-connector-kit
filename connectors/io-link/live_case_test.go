package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/io-link/internal/ifmreplay"
)

func TestLiveCaseRepeatReconnect(t *testing.T) {
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if spec.Config["source_id"] != "lab-io-link" || spec.Config["base_url"] != "http://sim-io-link:8080/" {
		t.Fatal("case must use fleet source and network alias")
	}
	f, err := os.Open("live/master.json")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ifmreplay.Load(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	// Force every response to close its TCP connection, exercising repeat reconnects.
	protocol := ifmreplay.Handler(snapshot, "", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		protocol.ServeHTTP(w, r)
	}))
	defer server.Close()
	cfg := clone(spec.Config)
	cfg["base_url"] = server.URL
	for cycle := 0; cycle < 5; cycle++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		started := time.Now()
		devices, err := Discover(ctx, cfg)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if time.Since(started) >= 4*time.Second || len(devices) != 1 || devices[0].ID != spec.RemoteID {
			cancel()
			t.Fatalf("invalid discovery: %+v", devices)
		}
		readings, err := Collect(ctx, cfg)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		// Compare JSON-shaped values exactly, as the platform reader will do.
		b, err := json.Marshal(readings[spec.RemoteID])
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err = json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		for field, want := range spec.Expected {
			if got[field] != want {
				t.Fatalf("cycle %d %s=%v want %v", cycle, field, got[field], want)
			}
		}
	}
}
