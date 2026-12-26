//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestFleetlabCaseDiscoversAndCollectsExpectedValues(t *testing.T) {
	started := time.Now()
	data, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var testCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(data, &testCase); err != nil {
		t.Fatal(err)
	}
	if testCase.Config["source_id"] != "lab-ble-adv" {
		t.Fatalf("invalid source id: %#v", testCase.Config["source_id"])
	}
	ctx := context.Background()
	devices, err := Discover(ctx, testCase.Config)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, device := range devices {
		if device.ID == testCase.RemoteID {
			found = true
		}
	}
	if !found {
		t.Fatalf("case remote_id %q absent from Discover result %#v", testCase.RemoteID, devices)
	}
	readings, err := Collect(ctx, testCase.Config)
	if err != nil {
		t.Fatal(err)
	}
	actual := readings[testCase.RemoteID]
	for key, expected := range testCase.Expected {
		if fmt.Sprint(actual[key]) != fmt.Sprint(expected) {
			t.Errorf("%s = %#v, want %#v", key, actual[key], expected)
		}
	}
	if elapsed := time.Since(started); elapsed >= 4*time.Second {
		t.Fatalf("first discovery and collection took %s, want under 4 seconds", elapsed)
	}
	for i := 0; i < 3; i++ {
		devices, err = Discover(ctx, testCase.Config)
		if err != nil || len(devices) != 1 || devices[0].ID != testCase.RemoteID {
			t.Fatalf("repeat discovery %d failed: %#v, %v", i, devices, err)
		}
		readings, err = Collect(ctx, testCase.Config)
		if err != nil || readings[testCase.RemoteID]["ibeacon_major"] != 42 {
			t.Fatalf("repeat collection %d failed: %#v, %v", i, readings, err)
		}
	}
}
