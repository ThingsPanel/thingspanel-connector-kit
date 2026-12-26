//go:build fleetlab

package main

import (
	"context"
	"reflect"
	"testing"
)

func TestFleetlabDiscoverAndCollectMatchCase(t *testing.T) {
	cfg := map[string]any{"adapter": "hci0", "scan_seconds": 1, "source_id": "lab-bthome"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "C0:FF:EE:00:00:02" {
		t.Fatalf("Discover() = %#v, %v", devices, err)
	}
	got, err := Collect(context.Background(), cfg)
	want := map[string]any{"temperature": int64(25), "humidity": 50.55}
	if err != nil || !reflect.DeepEqual(got[devices[0].ID], want) {
		t.Fatalf("Collect() = %#v, %v, want %#v", got, err, want)
	}
}
