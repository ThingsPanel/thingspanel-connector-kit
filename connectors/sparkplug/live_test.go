package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/labsim"
)

// This exercises exactly the same simulator and case used by the fleet runner,
// through MQTT and the production Discover/Collect parser, without platform I/O.
func TestLiveCaseSimulatorRepeatAndReconnect(t *testing.T) {
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	wire, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(wire, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-sparkplug" || c.Config["broker"] != "tcp://sim-sparkplug:1883" {
		t.Fatal("incorrect fleet config")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sim, err := labsim.Start(ctx, "127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		upstreams.Lock()
		var closing []*upstreamSession
		for key, s := range upstreams.sessions {
			if strings.Contains(key, sim.Address) {
				s.idle.Stop()
				closing = append(closing, s)
				delete(upstreams.sessions, key)
			}
		}
		upstreams.Unlock()
		for _, s := range closing {
			s.client.Disconnect(0)
		}
		sim.Close()
	})
	c.Config["broker"] = sim.URL() // Only transport address changes for the local test.
	check := func(data map[string]map[string]any) bool {
		b, _ := json.Marshal(data[c.RemoteID])
		var actual map[string]any
		_ = json.Unmarshal(b, &actual)
		if actual["_sparkplug_online"] != true {
			return false
		}
		for k, want := range c.Expected {
			if actual[k] != want {
				return false
			}
		}
		return true
	}
	discover := func() {
		t.Helper()
		start := time.Now()
		call, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		ds, err := Discover(call, c.Config)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, d := range ds {
			if d.ID == c.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatalf("case remote_id missing: %v", ds)
		}
		if time.Since(start) >= 4*time.Second {
			t.Fatal("discovery exceeded four seconds")
		}
		t.Logf("Discover found %d devices in %s", len(ds), time.Since(start).Round(time.Millisecond))
		data, err := Collect(ctx, c.Config)
		if err != nil || !check(data) {
			t.Fatalf("case mismatch %v %v", data, err)
		}
	}
	discover()
	for i := 0; i < 12; i++ {
		data, err := Collect(ctx, c.Config)
		if err != nil || !check(data) {
			t.Fatalf("poll %d mismatch %v %v", i, data, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	discover()
	// A transport cut must invalidate the cache, then the periodic real birth
	// messages must recover it without any change to platform config/bindings.
	for id, client := range sim.Server.Clients.GetAll() {
		if strings.HasPrefix(id, "tp-spb-") {
			if err := client.Net.Conn.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	eventually(t, c.Config, func(d map[string]map[string]any) bool { return d[c.RemoteID]["_sparkplug_online"] == false })
	eventually(t, c.Config, check)
	discover()
	t.Log("case expected load=42, running=true matched across 12 polls, repeated discovery and MQTT reconnect")
}
