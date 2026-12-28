package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTP819T228CachedReference(t *testing.T) {
	var x struct {
		Poll map[string]any `json:"poll_config"`
	}
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "T228.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &x); e != nil {
		t.Fatal(e)
	}
	for _, f := range []struct {
		body  string
		valid bool
		soc   float64
	}{
		{`{"ts":"2026-12-28T01:00:00Z","battery_level":55.5,"plugged_in":true,"charging":false,"battery_range_km":200,"odometer":1234,"charge_limit_soc":80,"charge_current_request":0,"is_preconditioning":false,"battery_heater":true,"extra":"must not map"}`, true, 55.5},
		{`{"ts":"2000-01-01T00:00:00Z","battery_level":0,"plugged_in":false,"charging":false,"battery_range_km":0,"odometer":0,"charge_limit_soc":0}`, true, 0},
		{`{"ts":"2026-12-28T01:00:00Z","battery_level":140,"plugged_in":false,"charging":false,"battery_range_km":0,"odometer":0,"charge_limit_soc":0}`, true, 140},
		{`{"ts":"2026-12-28T01:00:00Z","battery_level":null}`, false, 0},
	} {
		s := serveJSON(f.body)
		x.Poll["endpoint"] = s.URL
		cfg, e := parseConfig(map[string]any{"poll_config": x.Poll})
		if e != nil {
			t.Fatal(e)
		}
		out, e := poll(context.Background(), cfg, makeHTTPClient(cfg), time.Now())
		s.Close()
		if e != nil || len(out) != 1 {
			t.Fatal(e, out)
		}
		if (out[0].Err == nil) != f.valid {
			t.Fatal(out[0].Err)
		}
		if f.valid && out[0].Values["battery_soc"] != f.soc {
			t.Fatal(out[0])
		}
		if _, ok := out[0].Values["extra"]; ok {
			t.Fatal("unmapped extraneous field")
		}
	}
	t.Log("Exact P001 synthetic raw mapping, missing rejected; stale ts, startup zero defaults and invalid SOC accepted: external freshness/range/source filter essential")
}
