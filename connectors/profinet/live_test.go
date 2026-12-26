package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/profinet/internal/s7fixture"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestLiveCaseRepeatedDiscoverCollect(t *testing.T) {
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-profinet" || c.Config["host"] != "sim-profinet" || len(c.Expected) < 1 || len(c.Expected) > 3 {
		t.Fatal("invalid shared lab contract")
	}
	f, err := os.Open("live/process-image.json")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := s7fixture.Load(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	configurePeer(t, c.Config, sample, s7fixture.Options{Fragment: true})
	for poll := 0; poll < 5; poll++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		start := time.Now()
		devices, err := Discover(ctx, c.Config)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed >= 4*time.Second {
			t.Fatalf("discovery took %s", elapsed)
		}
		found := false
		for _, d := range devices {
			if d.ID == c.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("remote_id %s not discovered", c.RemoteID)
		}
		data, err := Collect(context.Background(), c.Config)
		if err != nil {
			t.Fatal(err)
		}
		var normalized map[string]map[string]any
		if err := json.Unmarshal([]byte(marshal(data)), &normalized); err != nil {
			t.Fatal(err)
		}
		for k, want := range c.Expected {
			if got := normalized[c.RemoteID][k]; got != want {
				t.Fatalf("poll=%d %s=%v want %v", poll, k, got, want)
			}
		}
		t.Logf("poll %d: repeated discovery and collection matched %s", poll+1, c.RemoteID)
	}
	// Platform form controls can encode arrays and numbers as text. Exercise the
	// existing runtime conversion at the actual ListDevices entry point.
	textConfig := clone(c.Config)
	textConfig["devices"] = marshal(c.Config["devices"])
	textConfig["port"] = marshal(c.Config["port"])
	h := newHandler(sdk.ConnectorInfo{})
	list, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(textConfig), Page: 1, PageSize: 10})
	if err != nil || list.Total != 2 {
		t.Fatalf("platform voucher path: %+v, %v", list, err)
	}
}
