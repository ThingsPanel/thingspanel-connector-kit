package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSwissTariffPreflightBlockedCompatibility(t *testing.T) {
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	for _, p := range []struct {
		task, file, component, provider string
		reject                          bool
		value                           float64
	}{
		{"D004", "D004-bkw.synthetic.json", "feed_in", "bkw", false, -0.031},
		{"D005", "D005-ckw.synthetic.json", "grid_usage", "ckw", true, 0},
		{"D009", "D009-ekz.synthetic.json", "integrated", "ekz", false, 0.201},
	} {
		t.Run(p.task, func(t *testing.T) {
			b, e := os.ReadFile(filepath.Join("swiss-preflight", p.file))
			if e != nil {
				t.Fatal(e)
			}
			var wrap struct {
				Synthetic bool
				Response  map[string]any
			}
			if json.Unmarshal(b, &wrap) != nil || !wrap.Synthetic {
				t.Fatal("invalid synthetic document")
			}
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/fixture" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
					t.Error("nonfixture read")
					http.Error(w, "denied", 403)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(wrap.Response)
			}))
			defer s.Close()
			v := map[string]any{"energy_config": map[string]any{"source_id": "synthetic-" + p.task, "provider_id": p.provider, "endpoint": s.URL + "/fixture", "auth": map[string]any{"type": "none"}, "lock_auth": true, "timezone": "Europe/Zurich", "market_timezone": "Europe/Zurich", "region": "CH-" + p.provider, "timestamp_mode": "rfc3339", "metric": "price", "series_type": "scheduled", "input_unit": "CHF/kWh", "records_path": "/prices", "start_path": "/start_timestamp", "end_path": "/end_timestamp", "value_path": "/" + p.component + "/0/value", "unit_path": "/" + p.component + "/0/unit", "unit_value": "CHF_kWh", "attribution": p.provider + "; SYNTHETIC PRE-FLIGHT ONLY", "data_license": "blocked - do not use real data"}}
			c, e := parseConfig(v)
			if e != nil {
				t.Fatal(e)
			}
			d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
			if p.reject {
				if e == nil {
					t.Fatal("documented minute ISO unexpectedly accepted: revisit blocker")
				}
				t.Log("BLOCKED: documented minute-only ISO offset timestamp not accepted", e)
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if d.Unit != "CHF/kWh" || d.Gaps != 1 || len(d.Periods) != 3 || d.Periods[0].Value != p.value || d.Periods[0].Start.Format(time.RFC3339) != "2026-10-25T00:45:00Z" || d.Periods[0].End.Format(time.RFC3339) != "2026-10-25T01:00:00Z" {
				t.Fatalf("unexpected normalized periods %+v", d)
			}
			cur, _ := d.sample(c, now)
			if cur.Values["has_current"] != true || cur.Values["current_value"] != p.value {
				t.Fatal("current value misnormalized")
			}
			for _, when := range []time.Time{now.Add(35 * time.Minute), now.Add(2 * time.Hour)} {
				expired, _ := d.sample(c, when)
				if expired.Values["has_current"] != false {
					t.Fatal("gap or expired interval treated as current")
				}
				if _, ok := expired.Values["current_value"]; ok {
					t.Fatal("stale current value retained")
				}
			}
			// Wrong selected unit correctly rejects. A second energy component, however,
			// is ignored by current JSON-pointer decoder: this proves a live-config blocker.
			prices := wrap.Response["prices"].([]any)
			item := prices[0].(map[string]any)
			components := item[p.component].([]any)
			first := components[0].(map[string]any)
			first["unit"] = "CHF_m"
			if _, e := normalize(c, wrap.Response, now); e == nil {
				t.Fatal("wrong unit accepted")
			}
			first["unit"] = "CHF_kWh"
			item[p.component] = append(components, map[string]any{"unit": "CHF_kWh", "value": 0.999})
			if _, e := normalize(c, wrap.Response, now); e == nil {
				t.Log("BLOCKED: existing positional decoder does not enforce unique CHF_kWh entry")
			} else {
				t.Log("runtime now rejects ambiguous component; re-evaluate blocker")
			}
			// Also no check of publication timestamp age, even when intervals claim to be current.
			item[p.component] = components
			wrap.Response["publication_timestamp"] = "2025-01-01T00:00:00+01:00"
			if _, e := normalize(c, wrap.Response, now); e == nil {
				t.Log("BLOCKED: old publication timestamp not assessed by current runtime")
			}
			// The required named RFC3339 local-day query is not supported by exact source.
			cfg := v["energy_config"].(map[string]any)
			cfg["query_window"] = map[string]any{"mode": "rfc3339", "start_offset_days": 0, "end_offset_days": 2}
			if _, e := parseConfig(v); e == nil {
				t.Fatal("query mode unexpectedly accepted: revisit exact-source blocker")
			}
			t.Log("BLOCKED: named RFC3339 date-time window unsupported")
			t.Logf("LIMITED synthetic single-component normalization passed, no provider activation (%s)", fmt.Sprint(strings.Join([]string{p.provider, c.Region}, "/")))
		})
	}
}
