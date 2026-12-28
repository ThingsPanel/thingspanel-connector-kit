package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Pure synthetic shape from task registry's documented integration reference,
// NOT a verified vendor response contract or production configuration.
func TestD011SlotsSyntheticPreflight(t *testing.T) {
	rows := []any{
		map[string]any{"start": "2026-10-25T02:45:00+02:00", "end": "2026-10-25T02:00:00+01:00", "price": -0.4},
		map[string]any{"start": "2026-10-25T02:00:00+01:00", "end": "2026-10-25T02:15:00+01:00", "price": 0.0},
		map[string]any{"start": "2026-10-25T02:30:00+01:00", "end": "2026-10-25T02:45:00+01:00", "price": 0.8},
		map[string]any{"start": "2026-10-25T23:45:00+01:00", "end": "2026-10-26T00:00:00+01:00", "price": 0.2},
		map[string]any{"start": "2026-10-26T00:00:00+01:00", "end": "2026-10-26T00:15:00+01:00", "price": 0.3},
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/fixture" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected fixture request")
			http.Error(w, "denied", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"slots": rows})
	}))
	defer s.Close()
	c, e := parseConfig(map[string]any{"energy_config": map[string]any{
		"source_id": "synthetic-d011", "provider_id": "elpriser-test", "endpoint": s.URL + "/fixture",
		"auth": map[string]any{"type": "none"}, "lock_auth": true, "timezone": "Europe/Copenhagen", "market_timezone": "Europe/Copenhagen",
		"metric": "price", "series_type": "scheduled", "timestamp_mode": "rfc3339", "input_unit": "DKK/kWh",
		"records_path": "/slots", "start_path": "/start", "end_path": "/end", "value_path": "/price",
		"interval_seconds": 1800,
		"attribution":      "Synthetic only - no vendor data", "data_license": "BLOCKED",
	}})
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
	if e != nil {
		t.Fatal(e)
	}
	if d.Unit != "DKK/kWh" || d.Gaps != 2 || len(d.Periods) != 5 || d.Periods[0].Value != -0.4 || d.Periods[0].End.Sub(d.Periods[0].Start) != 15*time.Minute {
		t.Fatalf("unexpected synthetic normalization %+v", d)
	}
	sample, _ := d.sample(c, now)
	if sample.Values["has_current"] != true || sample.Values["current_value"] != -0.4 {
		t.Fatal("wrong folded interval")
	}
	sample, _ = d.sample(c, time.Date(2026, 10, 25, 1, 20, 0, 0, time.UTC))
	if sample.Values["has_current"] != false {
		t.Fatal("gap promoted to current")
	}
	sample, _ = d.sample(c, time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC))
	if sample.Values["has_current"] != false {
		t.Fatal("expired data promoted to current")
	}
	doc := map[string]any{"slots": append(rows, rows[0])}
	if _, e := normalize(c, doc, now); e == nil {
		t.Fatal("duplicate record accepted")
	}
	// Current release has no proven response currency/region/source/actual-vs-model contract
	// for this vendor shape: do not claim real compatibility.
	t.Log("Synthetic explicit-offset slots normalize; real contract and price rights remain blocked")
}
