package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFleetLabLive(t *testing.T) {
	endpoint := strings.TrimSpace(os.Getenv("OCPI_LIVE_URL"))
	if endpoint == "" {
		t.Skip("set OCPI_LIVE_URL to run the fleet-lab simulator check")
	}
	caseBytes, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var liveCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &liveCase); err != nil {
		t.Fatal(err)
	}
	liveCase.Config["locations_url"] = endpoint
	for attempt := 0; attempt < 3; attempt++ {
		started := time.Now()
		devices, err := Discover(context.Background(), liveCase.Config)
		if err != nil {
			t.Fatalf("Discover attempt %d: %v", attempt+1, err)
		}
		if attempt == 0 && time.Since(started) >= 4*time.Second {
			t.Fatalf("first Discover exceeded 4 seconds: %s", time.Since(started))
		}
		found := false
		for _, d := range devices {
			if d.ID == liveCase.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("Discover did not return remote_id %q", liveCase.RemoteID)
		}
		readings, err := Collect(context.Background(), liveCase.Config)
		if err != nil {
			t.Fatalf("Collect attempt %d: %v", attempt+1, err)
		}
		for key, want := range liveCase.Expected {
			got, ok := readings[liveCase.RemoteID][key]
			if !ok || !sameLiveValue(got, want) {
				t.Fatalf("attempt %d telemetry %s = %#v, want %#v", attempt+1, key, got, want)
			}
		}
	}
}

func sameLiveValue(got, want any) bool {
	if a, ok := got.(int); ok {
		if b, ok := want.(float64); ok {
			return float64(a) == b
		}
	}
	return fmt.Sprint(got) == fmt.Sprint(want)
}
