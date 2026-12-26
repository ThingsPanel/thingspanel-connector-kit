package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestLiveCaseWithUpstreamDecoder(t *testing.T) {
	endpoint := os.Getenv("OMS_LIVE_ENDPOINT")
	if endpoint == "" {
		t.Skip("set OMS_LIVE_ENDPOINT to the running OMS telegram simulator")
	}
	caseFile, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var tc struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(caseFile, &tc); err != nil {
		t.Fatal(err)
	}
	tc.Config["device"] = endpoint
	for pass := 0; pass < 2; pass++ {
		devices, e := Discover(context.Background(), tc.Config)
		if e != nil {
			t.Fatalf("discover pass %d: %v", pass+1, e)
		}
		found := false
		for _, d := range devices {
			if d.ID == tc.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("remote ID %q not rediscovered", tc.RemoteID)
		}
		rows, e := Collect(context.Background(), tc.Config)
		if e != nil {
			t.Fatalf("collect pass %d: %v", pass+1, e)
		}
		for key, want := range tc.Expected {
			got, ok := rows[tc.RemoteID][key]
			if !ok || got != want {
				t.Fatalf("collect pass %d field %s: got %#v want %#v", pass+1, key, got, want)
			}
		}
	}
}
