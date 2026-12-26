//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestFleetLabNativeAPI(t *testing.T) {
	data, err := os.ReadFile("live/case.json")
	if err != nil { t.Fatal(err) }
	var tc struct {
		Config map[string]any `json:"config"`
		RemoteID string `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(data, &tc); err != nil { t.Fatal(err) }
	tc.Config["host"] = "127.0.0.1:6053"
	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		start := time.Now()
		devices, err := Discover(ctx, tc.Config)
		if err != nil { cancel(); t.Fatalf("discover attempt %d: %v", attempt+1, err) }
		if time.Since(start) >= 4*time.Second { cancel(); t.Fatalf("initial discovery exceeded 4s") }
		found := false
		for _, d := range devices { if d.ID == tc.RemoteID { found = true } }
		if !found { cancel(); t.Fatalf("remote_id %q missing from %#v", tc.RemoteID, devices) }
		readings, err := Collect(ctx, tc.Config)
		cancel()
		if err != nil { t.Fatalf("collect attempt %d: %v", attempt+1, err) }
		for key, want := range tc.Expected {
			got, ok := readings[tc.RemoteID][key]
			if !ok || got != want { t.Fatalf("attempt %d expected %s=%v, got %v", attempt+1, key, want, got) }
		}
	}
}
