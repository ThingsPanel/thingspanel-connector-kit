//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestFleetlabCaseRepeatedDiscoverAndCollect(t *testing.T) {
	data, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	testCase := envelope
	config, ok := testCase["config"].(map[string]any)
	if !ok {
		t.Fatal("case config missing")
	}
	remoteID, _ := testCase["remote_id"].(string)
	expected, _ := testCase["expected"].(map[string]any)
	for attempt := 0; attempt < 4; attempt++ {
		devices, err := Discover(context.Background(), config)
		if err != nil {
			t.Fatalf("discover attempt %d: %v", attempt, err)
		}
		if len(devices) != 1 || devices[0].ID != remoteID {
			t.Fatalf("unexpected discovery: %#v", devices)
		}
		readings, err := Collect(context.Background(), config)
		if err != nil {
			t.Fatalf("collect attempt %d: %v", attempt, err)
		}
		actual := readings[remoteID]
		for key, want := range expected {
			if got, ok := actual[key].(float64); ok {
				if wanted, numeric := want.(float64); numeric && got == wanted {
					continue
				}
			}
			if actual[key] != want {
				t.Fatalf("%s = %#v, want %#v", key, actual[key], want)
			}
		}
	}
}
