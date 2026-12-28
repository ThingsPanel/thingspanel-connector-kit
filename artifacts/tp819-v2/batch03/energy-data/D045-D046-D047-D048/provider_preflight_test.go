package main

import (
	"testing"
	"time"
)

func TestD047BarePriceArraySynthetic(t *testing.T) {
	c := energyConfig{Timezone: "UTC", MarketTimezone: "Europe/Prague", TimestampMode: "rfc3339", Metric: "price", SeriesType: "scheduled", InputUnit: "CZK/kWh", RecordsPath: "", StartPath: "/start", EndPath: "/end", ValuePath: "/value"}
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	a := map[string]any{"start": "2026-10-25T00:45:00Z", "end": "2026-10-25T01:00:00Z", "value": -0.72}
	b := map[string]any{"start": "2026-10-25T01:00:00Z", "end": "2026-10-25T01:15:00Z", "value": 0.0}
	z := map[string]any{"start": "2026-10-25T23:45:00Z", "end": "2026-10-26T00:00:00Z", "value": 1.23}
	doc := []any{z, a, b}
	d, e := normalize(c, doc, now)
	if e != nil || d.Unit != "CZK/kWh" || d.Gaps != 1 || d.Periods[0].Value != -0.72 || d.Periods[1].Value != 0 {
		t.Fatalf("unexpected bare array %+v %v", d, e)
	}
	n, _ := d.sample(c, now)
	if n.Values["current_value"] != -0.72 {
		t.Fatal("wrong current")
	}
	n, _ = d.sample(c, now.Add(2*time.Hour))
	if n.Values["has_current"] != false {
		t.Fatal("gap filled")
	}
	n, _ = d.sample(c, now.Add(48*time.Hour))
	if n.Values["has_current"] != false {
		t.Fatal("expired promoted")
	}
	if _, e = normalize(c, append(doc, a), now); e == nil {
		t.Fatal("overlap accepted")
	}
	a["value"] = nil
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("null accepted")
	}
	t.Log("bare array normalized with configured currency; response carries no independent currency guard")
}
func TestD048RadarSyntheticMixedRejected(t *testing.T) {
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	a := map[string]any{"start": "2026-10-25T00:45:00Z", "end": "2026-10-25T01:00:00Z", "source": "official", "spot": -0.2, "final": 1.4}
	b := map[string]any{"start": "2026-10-25T01:00:00Z", "end": "2026-10-25T01:15:00Z", "source": "forecast", "spot": 0.3, "final": 1.9}
	doc := map[string]any{"format": "spotovyradar-forecast/1", "zone": "CZ", "currency": "CZK", "unit": "CZK/kWh", "has_final": true, "points": []any{a, b}}
	c := energyConfig{Timezone: "UTC", MarketTimezone: "Europe/Prague", TimestampMode: "rfc3339", Metric: "price", SeriesType: "scheduled", InputUnit: "CZK/kWh", RecordsPath: "/points", StartPath: "/start", EndPath: "/end", ValuePath: "/final", RootGuards: []responseGuard{{Path: "/format", Equals: []byte(`"spotovyradar-forecast/1"`)}, {Path: "/zone", Equals: []byte(`"CZ"`)}, {Path: "/currency", Equals: []byte(`"CZK"`)}, {Path: "/unit", Equals: []byte(`"CZK/kWh"`)}, {Path: "/has_final", Equals: []byte("true")}}, RecordGuards: []responseGuard{{Path: "/source", Equals: []byte(`"official"`)}}}
	// Existing record guards reject the entire mixed list instead of partitioning.
	if _, e := normalize(c, doc, now); e == nil {
		t.Fatal("mixed model and official wrongly accepted as scheduled")
	}
	doc["points"] = []any{a}
	d, e := normalize(c, doc, now)
	if e != nil || d.Periods[0].Value != 1.4 {
		t.Fatalf("explicit final failed %+v %v", d, e)
	}
	delete(a, "final")
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("spot fallback incorrectly supplied final")
	}
	a["final"] = 1.4
	doc["currency"] = "EUR"
	if _, e = normalize(c, doc, now); e == nil {
		t.Fatal("wrong currency")
	}
	t.Log("mixed source needs separate safe provenance handling; final missing never substituted with spot")
}
func TestD046PeriodEndCannotReinterpretAsStart(t *testing.T) {
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	c := energyConfig{Timezone: "UTC", TimestampMode: "rfc3339", Metric: "power", SeriesType: "forecast", InputUnit: "kW", RecordsPath: "/forecasts", StartPath: "/period_end", DurationSeconds: 1800, ValuePath: "/pv_estimate"}
	doc := map[string]any{"forecasts": []any{map[string]any{"period_end": "2026-10-25T01:00:00Z", "period": "PT30M", "pv_estimate": 0.9}}}
	d, e := normalize(c, doc, now)
	if e != nil || d.Periods[0].Value != 900 {
		t.Fatalf("unexpected normalization %+v %v", d, e)
	}
	if d.Periods[0].Start.Format(time.RFC3339) != "2026-10-25T01:00:00Z" || d.Periods[0].End.Format(time.RFC3339) != "2026-10-25T01:30:00Z" {
		t.Fatal("baseline changed; review time anchor")
	}
	t.Log("BLOCKED: using period_end as start shifts forecast 30m later; need backward explicit period anchor")
}
