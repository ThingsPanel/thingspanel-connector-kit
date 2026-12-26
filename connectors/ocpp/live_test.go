package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ocpp/internal/labsim"
)

func TestLiveCaseSimulatorDiscoverCollectAndReconnect(t *testing.T) {
	var fixture struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Config["source_id"] != "lab-ocpp" || fixture.Config["bridge_url"] != "http://sim-ocpp:9220" {
		t.Fatal("case must use the shared Docker DNS address and source ID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	start := time.Now()
	s, err := labsim.Start(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg := clone(fixture.Config)
	cfg["bridge_url"] = s.URL
	if time.Since(start) > 4*time.Second {
		t.Fatal("simulator startup exceeded discovery budget")
	}
	t.Logf("three protocol sessions booted with first meter values in %s", time.Since(start))
	// Keep the documented wire API path stable while sharing transport code.
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/api/v1/ocpp/snapshot", nil)
	req.Header.Set("Authorization", "Bearer "+labsim.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("snapshot API contract changed", resp.StatusCode)
	}
	check := func() map[string]map[string]any {
		t.Helper()
		call, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		start := time.Now()
		devices, err := Discover(call, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(start) > 4*time.Second {
			t.Fatal("first discovery exceeded four seconds")
		}
		t.Logf("Discover returned %d stable station IDs in %s", len(devices), time.Since(start))
		if len(devices) != 3 {
			t.Fatalf("expected three booted protocol sessions, got %#v", devices)
		}
		found := false
		for _, d := range devices {
			if d.ID == fixture.RemoteID {
				found = true
			}
		}
		if !found {
			t.Fatal("case remote_id was not discovered", fixture.RemoteID)
		}
		readings, err := Collect(call, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for key, want := range fixture.Expected {
			if got := readings[fixture.RemoteID][key]; got != want {
				t.Fatalf("case expected %s=%v, got %v", key, want, got)
			}
		}
		for id, protocol := range map[string]string{"LAB-CP16": "ocpp1.6", "LAB-CP201": "ocpp2.0.1", "LAB-CP21": "ocpp2.1"} {
			data := readings[id]
			if data["ocpp_version"] != protocol || data["connected"] != true {
				t.Fatalf("inactive protocol session %s: %#v", id, data)
			}
			root := "evse/1"
			if id == "LAB-CP16" {
				root = "connector/1"
			}
			if data[root+"/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/value"] != float64(1250) {
				t.Fatal("2.x scaling missing", id)
			}
		}
		return readings
	}
	first := check()
	// Confirm ongoing real upstream traffic rather than only a startup cache.
	time.Sleep(1100 * time.Millisecond)
	second := check()
	if first[fixture.RemoteID]["last_seen"] == second[fixture.RemoteID]["last_seen"] {
		t.Fatal("simulator is not continuously sending OCPP")
	}
	for cycle := 0; cycle < 2; cycle++ {
		before, err := Collect(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		s.Reconnect()
		deadline := time.Now().Add(3 * time.Second)
		for {
			after, err := Collect(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			ready := len(after) == 3
			for id, old := range before {
				if after[id]["connected"] != true || after[id]["last_seen"] == old["last_seen"] {
					ready = false
				}
				root := "evse/1"
				if id == "LAB-CP16" {
					root = "connector/1"
				}
				if after[id][root+"/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/value"] != float64(1250) {
					ready = false
				}
			}
			if ready {
				check()
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("reconnected sessions failed to recover within three seconds")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	bad := clone(cfg)
	bad["api_token"] = "incorrect-token"
	if _, err = Collect(ctx, bad); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatal("live bridge accepted incorrect token", err)
	}
}
