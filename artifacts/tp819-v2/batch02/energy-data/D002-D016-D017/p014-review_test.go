package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestD002D016D017GenericSyntheticOnly(t *testing.T) {
	// These are invented, provider-neutral intervals, not real prices or a provider adapter.
	now, _ := time.Parse(time.RFC3339, "2026-10-25T00:55:00Z")
	for _, tc := range []struct {
		id, metric, unit, market string
		a, b                     float64
	}{
		{"D002", "price", "AUD/kWh", "Australia/Brisbane", -0.12, 0.27},
		{"D016", "price", "EUR/kWh", "Europe/Berlin", -0.08, 0.14},
		{"D017", "carbon_intensity", "gCO2e/kWh", "Europe/Berlin", 120, 240},
	} {
		t.Run(tc.id, func(t *testing.T) {
			resetProcessRates()
			hits := 0
			body := map[string]any{"unit": tc.unit, "records": []map[string]any{
				{"start": "2026-10-25T02:45:00+02:00", "end": "2026-10-25T02:00:00+01:00", "value": tc.a},
				{"start": "2026-10-25T02:30:00+01:00", "end": "2026-10-25T03:30:00+01:00", "value": tc.b},
			}}
			if tc.id == "D002" {
				body["records"] = []map[string]any{
					{"start": "2026-10-25T10:45:00+10:00", "end": "2026-10-25T11:00:00+10:00", "value": tc.a},
					{"start": "2026-10-25T11:30:00+10:00", "end": "2026-10-25T12:30:00+10:00", "value": tc.b},
				}
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				if r.Method != "GET" || r.Header.Get("Authorization") != "" {
					w.WriteHeader(400)
					return
				}
				if hits > 1 {
					w.Header().Set("Retry-After", "120")
					w.WriteHeader(429)
					return
				}
				json.NewEncoder(w).Encode(body)
			}))
			defer srv.Close()
			raw := map[string]any{"energy_config": map[string]any{
				"source_id": "synthetic-" + tc.id, "provider_id": "synthetic-review", "endpoint": srv.URL,
				"auth": map[string]any{"type": "none"}, "lock_auth": true, "interval_seconds": 60, "timeout_seconds": 5,
				"timezone": "UTC", "market_timezone": tc.market, "timestamp_mode": "rfc3339", "metric": tc.metric,
				"series_type": "forecast", "input_unit": tc.unit, "records_path": "/records", "start_path": "/start",
				"end_path": "/end", "value_path": "/value", "rate_group": "synthetic-" + tc.id, "min_request_gap_seconds": 60,
				"root_guards": []map[string]any{{"path": "/unit", "equals": tc.unit}},
			}}
			c, e := parseConfig(raw)
			if e != nil {
				t.Fatal(e)
			}
			b, _ := json.Marshal(raw)
			if len(b) > 999 {
				t.Fatal("voucher >999")
			}
			ds, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
			if e != nil || hits != 1 {
				t.Fatal(e, hits)
			}
			s, _ := ds.sample(c, now)
			if ds.Unit != tc.unit || ds.Gaps != 1 || s.Values["current_value"] != tc.a || s.Values["next_value"] != tc.b {
				t.Fatal(s.Values)
			}
			if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), now.Add(time.Second)); e == nil || hits != 1 {
				t.Fatal("rate gate", e, hits)
			}
			stale, _ := ds.sample(c, now.Add(5*time.Hour))
			if stale.Values["has_current"] != false || stale.Values["has_next"] != false || stale.Values["current_value"] != nil {
				t.Fatal("stale value")
			}
			body["unit"] = "wrong"
			bb, _ := json.Marshal(body)
			var doc any
			json.Unmarshal(bb, &doc)
			if _, e = normalize(c, doc, now); e == nil {
				t.Fatal("wrong unit accepted")
			}
			if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), now.Add(2*time.Minute)); e == nil || hits != 2 {
				t.Fatal("429 expected", e, hits)
			}
			if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), time.Now().Add(time.Second)); e == nil || hits != 2 {
				t.Fatal("429 backoff expected", e, hits)
			}
		})
	}
	if _, _, _, e := unitConversion("price", "cAUD/kWh"); e == nil {
		t.Fatal("unexpected native cents support")
	}
}
