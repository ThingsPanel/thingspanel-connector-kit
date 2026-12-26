//go:build fleetlab

package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestLiveFleetlabCase(t *testing.T) {
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	c.Config = map[string]any{"source_id": "lab-wisun", "bus_socket": fleetlabSocket, "timeout_seconds": 3}
	if c.Config["source_id"] != "lab-wisun" {
		t.Fatal("wrong source_id")
	}
	for poll := 0; poll < 5; poll++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		started := time.Now()
		devices, err := Discover(ctx, c.Config)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if time.Since(started) >= 4*time.Second {
			cancel()
			t.Fatal("discovery exceeded budget")
		}
		t.Logf("poll=%d discover=%s devices=%d", poll, time.Since(started), len(devices))
		found := false
		for _, d := range devices {
			if d.ID == c.RemoteID {
				found = true
			}
		}
		if !found {
			cancel()
			t.Fatalf("case remote_id absent: %v", devices)
		}
		data, err := Collect(ctx, c.Config)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(data[c.RemoteID])
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err = json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}
		for key, want := range c.Expected {
			if got[key] != want {
				t.Fatalf("poll %d %s: got %v want %v", poll, key, got[key], want)
			}
		}
	}
	h := newHandler(sdk.ConnectorInfo{})
	resp, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(c.Config), Page: 1, PageSize: 10})
	if err != nil || resp.Total != 2 {
		t.Fatalf("SDK list: %v / %v", resp, err)
	}
	for _, d := range resp.List {
		id := value(parseMap(d.ProtocolConfig), "remote_id")
		if d.DeviceNumber != deviceNumber("lab-wisun", id) {
			t.Fatal("SDK binding identifier mismatch")
		}
	}
}
