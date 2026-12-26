package main

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/sunspec/internal/modbussim"
)

// TestLiveCase validates the queue artifact against the actual simulator's FC03
// transport and production entry points. The only override is the local socket.
func TestLiveCase(t *testing.T) {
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
	if c.Config["source_id"] != "lab-sunspec" || c.Config["host"] != "sim-sunspec" || c.RemoteID == "" || len(c.Expected) < 1 || len(c.Expected) > 3 {
		t.Fatal("invalid shared acceptance artifact")
	}
	for key, v := range c.Expected {
		n, ok := v.(float64)
		if !ok || n == 0 {
			t.Fatalf("expected must contain nonzero numeric business values: %s=%v", key, v)
		}
	}
	file, err := os.Open("live/sunspec-registers.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := modbussim.Load(file)
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	local := startFixture(t, f)
	cfg := clone(c.Config)
	cfg["host"], cfg["port"] = local["host"], local["port"]
	for poll := 0; poll < 5; poll++ {
		// Each pair opens two fresh TCP connections; deadline applies to discovery.
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		start := time.Now()
		devices, err := Discover(ctx, cfg)
		elapsed := time.Since(start)
		cancel()
		if err != nil {
			t.Fatalf("poll %d discover: %v", poll, err)
		}
		if elapsed >= 4*time.Second {
			t.Fatalf("discovery took %s", elapsed)
		}
		if len(devices) != 1 || devices[0].ID != c.RemoteID {
			t.Fatalf("poll %d wrong discovery: %+v", poll, devices)
		}
		if poll == 0 {
			t.Logf("first discovery: %s", elapsed)
		}
		ctx, cancel = context.WithTimeout(context.Background(), 4*time.Second)
		got, err := Collect(ctx, cfg)
		cancel()
		if err != nil {
			t.Fatalf("poll %d collect: %v", poll, err)
		}
		for field, want := range c.Expected {
			if !reflect.DeepEqual(got[c.RemoteID][field], want) {
				t.Fatalf("poll %d field %s: got %v want %v", poll, field, got[c.RemoteID][field], want)
			}
		}
	}
}
