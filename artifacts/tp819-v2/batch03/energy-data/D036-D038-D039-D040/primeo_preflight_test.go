package main

import (
	"testing"
	"time"
)

func TestD039PrimeoVersionBoundarySynthetic(t *testing.T) {
	// Numbers and dates independently invented; fixture schema from operator docs.
	// V2 example covers grid only, not integrated. Never use grid as total.
	now := time.Date(2026, 10, 25, 0, 50, 0, 0, time.UTC)
	a := map[string]any{"start_timestamp": "2026-10-25T02:45:00+02:00", "end_timestamp": "2026-10-25T02:00:00+01:00", "grid": []any{map[string]any{"unit": "CHF_kWh", "value": 0.123}}}
	b := map[string]any{"start_timestamp": "2026-10-25T02:00:00+01:00", "end_timestamp": "2026-10-25T02:15:00+01:00", "grid": []any{map[string]any{"unit": "CHF_kWh", "value": 0.0}}}
	d1 := map[string]any{"tariff_name": "NetzDynamisch", "publication_timestamp": "2026-10-24T17:00:00+02:00", "prices": []any{a, b}}
	c := energyConfig{SourceID: "synthetic-primeo", ProviderID: "synthetic-primeo", Timezone: "Europe/Zurich", MarketTimezone: "Europe/Zurich", TimestampMode: "rfc3339", Metric: "price", SeriesType: "scheduled", InputUnit: "CHF/kWh", RecordsPath: "/prices", StartPath: "/start_timestamp", EndPath: "/end_timestamp", ValuePath: "/grid/0/value", UnitPath: "/grid/0/unit", UnitValue: "CHF_kWh", Region: "CH", RootGuards: []responseGuard{{Path: "/tariff_name", Equals: []byte(`"NetzDynamisch"`)}}}
	d, e := normalize(c, d1, now)
	if e != nil || d.Unit != "CHF/kWh" || len(d.Periods) != 2 || d.Periods[0].Value != 0.123 || d.Periods[1].Value != 0 || d.Periods[0].End.Sub(d.Periods[0].Start) != 15*time.Minute {
		t.Fatalf("v1 synthetic grid failed %+v %v", d, e)
	}
	a["grid"] = map[string]any{"tariff_name": "NetzDynamisch", "standard_basegroup": false, "base": map[string]any{"unit": "CHF/m", "value": 99.0}, "energy": map[string]any{"unit": "CHF/kWh", "value": 0.271}}
	b["grid"] = map[string]any{"tariff_name": "NetzDynamisch", "standard_basegroup": false, "base": map[string]any{"unit": "CHF/m", "value": 99.0}, "energy": map[string]any{"unit": "CHF/kWh", "value": 0.0}}
	delete(d1, "tariff_name")
	if _, e = normalize(c, d1, now); e == nil {
		t.Fatal("v2 grid v1 silently accepted")
	}
	c.RootGuards = nil
	c.RecordGuards = []responseGuard{{Path: "/grid/tariff_name", Equals: []byte(`"NetzDynamisch"`)}}
	c.ValuePath = "/grid/energy/value"
	c.UnitPath = "/grid/energy/unit"
	c.UnitValue = "CHF/kWh"
	d, e = normalize(c, d1, now)
	if e != nil || d.Periods[0].Value != 0.271 || d.Periods[1].Value != 0 {
		t.Fatalf("v2 synthetic energy field failed %+v %v", d, e)
	}
	cur, _ := d.sample(c, now)
	if cur.Values["current_value"] != 0.271 {
		t.Fatal("wrong value or base component ingested")
	}
	// Missing integrated is not to be substituted with grid, base fee or zero.
	c.ValuePath = "/integrated/energy/value"
	c.UnitPath = "/integrated/energy/unit"
	if _, e = normalize(c, d1, now); e == nil {
		t.Fatal("missing integrated accepted")
	}
	t.Log("v1/v2 grid shape is incompatible; v2 integrated schema and 2027 resolution need official clarification")
}
