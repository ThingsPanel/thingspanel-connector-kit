package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestD029GsiSyntheticReadOnly(t *testing.T) {
	now := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	base := now.Truncate(time.Hour)
	row := func(start time.Time, val float64) map[string]any {
		return map[string]any{"timeframe": map[string]any{"start": float64(start.UnixMilli()), "end": float64(start.Add(time.Hour).UnixMilli())}, "zip": "00000", "iat": float64(now.Add(-time.Hour).UnixMilli()), "co2_g_standard": val, "co2_g_oekostrom": 4.0}
	}
	rows := []any{row(base, 120), row(base.Add(time.Hour), 0), row(base.Add(3*time.Hour), 250), row(base.Add(23*time.Hour), 321), row(base.Add(24*time.Hour), 330)}
	doc := map[string]any{"forecast": rows, "location": map[string]any{"zip": "00000"}, "provisioning": map[string]any{"license": "SYNTHETIC-NONCOMMERCIAL"}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/fixture" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("fixture contract")
			http.Error(w, "denied", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(doc)
	}))
	defer s.Close()
	c, e := parseConfig(map[string]any{"auth_token": "test-only", "energy_config": map[string]any{
		"source_id": "d029-synthetic", "provider_id": "gsi-synthetic", "endpoint": s.URL + "/fixture", "auth": map[string]any{"type": "bearer"}, "lock_auth": true,
		"timezone": "Europe/Berlin", "market_timezone": "Europe/Berlin", "region": "DE-00000",
		"metric": "carbon_intensity", "series_type": "forecast", "timestamp_mode": "unix_ms", "input_unit": "gCO2/kWh",
		"records_path": "/forecast", "start_path": "/timeframe/start", "end_path": "/timeframe/end", "value_path": "/co2_g_standard",
		"interval_seconds": 3600, "root_guards": []any{map[string]any{"path": "/location/zip", "equals": "00000"}, map[string]any{"path": "/provisioning/license", "equals": "SYNTHETIC-NONCOMMERCIAL"}},
		"record_guards": []any{map[string]any{"path": "/zip", "equals": "00000"}}, "attribution": "STROMDAO documentation -- invented synthetic records only",
		"data_license": "No real data / blocked",
	}})
	if e != nil {
		t.Fatal(e)
	}
	d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
	if e != nil {
		t.Fatal(e)
	}
	if d.Unit != "gCO2/kWh" || d.Gaps != 2 || len(d.Periods) != 5 || d.Periods[0].Value != 120 || d.Periods[1].Value != 0 {
		t.Fatalf("wrong synthetic normalization %+v", d)
	}
	s0, _ := d.sample(c, now)
	if s0.Values["current_value"] != 120.0 || s0.Values["next_value"] != 0.0 {
		t.Fatal("wrong current or next")
	}
	s0, _ = d.sample(c, base.Add(2*time.Hour))
	if s0.Values["has_current"] != false {
		t.Fatal("gap promoted to current")
	}
	s0, _ = d.sample(c, base.Add(26*time.Hour))
	if s0.Values["has_current"] != false {
		t.Fatal("expired interval promoted")
	}
	// Explicit wrong ZIP, license, missing/null & negative emissions must fail.
	r0 := rows[0].(map[string]any)
	r0["zip"] = "99999"
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("wrong record ZIP")
	}
	r0["zip"] = "00000"
	doc["provisioning"].(map[string]any)["license"] = "OTHER"
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("wrong rights label")
	}
	doc["provisioning"].(map[string]any)["license"] = "SYNTHETIC-NONCOMMERCIAL"
	r0["co2_g_standard"] = -1.0
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("negative CO2")
	}
	r0["co2_g_standard"] = nil
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("missing CO2")
	}
	r0["co2_g_standard"] = 120.0
	// Existing runtime does not enforce publication timestamp freshness; evidence for explicit blocker.
	r0["iat"] = float64(now.Add(-30 * 24 * time.Hour).UnixMilli())
	if _, e = normalize(c, doc, now); e != nil {
		t.Fatal("baseline behavior changed: update evidence")
	}
	t.Log("BLOCKED for real use: forecast publication age not checked; iat units conflict in vendor spec/example")
}

func TestD023D028RuntimeGaps(t *testing.T) {
	if _, _, _, e := unitConversion("price", "EURct/kWh"); e == nil {
		t.Fatal("runtime changed; review cents support")
	}
	c := energyConfig{
		Endpoint: "https://example.invalid/fixture", Timezone: "UTC", MarketTimezone: "Europe/Zurich",
		QueryWindow: &queryWindow{Mode: "local_date", StartOffsetDays: -1, EndOffsetDays: 2},
	}
	u, e := endpointFor(c, time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC))
	if e != nil || u.Query().Get("start_timestamp") != "" || u.Query().Get("end_timestamp") != "" {
		t.Fatal("baseline dynamic query behavior changed")
	}
	t.Log("D023 EUR cents conversion unsupported; D028 timestamp parameter names and formats unsupported by baseline")
}
