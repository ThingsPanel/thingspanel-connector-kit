package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTP819HTTPReferences(t *testing.T) {
	cases := []struct {
		id       string
		bodies   []string
		expected []map[string]float64
	}{
		{"T203", []string{`{"StatusSNS":{"ENERGY":{"Power":[12,-20,8],"Current":[1,2,0],"Voltage":[230,231,229]}}}`}, []map[string]float64{{"power_l1": 12, "power_l2": -20, "power_l3": 8, "active_power": 0}}},
		{"T204", []string{`{"StatusSNS":{"SML":{"Power_curr":-70,"Total_in":0,"Total_out":12.5}}}`}, []map[string]float64{{"grid_power": -70, "import_energy": 0, "export_energy": 12.5}}},
		{"T205", []string{`{"site":{"instant_power":-120},"solar":{"instant_power":500},"battery":{"instant_power":0}}`, `{"percentage":52.5}`}, []map[string]float64{{"grid_power": -120, "pv_power": 500, "battery_power": 0}, {"battery_soc": 52.5}}},
		{"T206", []string{`{"device":"ACTHOR","unixtime":1700000000,"power_act":0,"power_ac9":null}`, `{"device":"ACTHOR","unixtime":1700000000,"power_act":null,"power_ac9":123.5}`}, []map[string]float64{{"aux_power": 0}, {"aux_power": 123.5}}},
	}
	for _, v := range cases {
		t.Run(v.id, func(t *testing.T) {
			var d struct {
				Profiles []struct {
					Poll map[string]any `json:"poll_config"`
				} `json:"profiles"`
			}
			b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_HTTP_MAPPING"), v.id+".json"))
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, &d); e != nil {
				t.Fatal(e)
			}
			if len(d.Profiles) != len(v.bodies) {
				t.Fatal("profile mismatch")
			}
			for i, p := range d.Profiles {
				s := serveJSON(v.bodies[i])
				p.Poll["endpoint"] = s.URL
				c, e := parseConfig(map[string]any{"poll_config": p.Poll})
				if e != nil {
					t.Fatal(e)
				}
				out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
				s.Close()
				if e != nil || len(out) != 1 || out[0].Err != nil {
					t.Fatal(out, e)
				}
				for k, w := range v.expected[i] {
					if out[0].Values[k] != w {
						t.Fatal(k, out[0].Values)
					}
				}
				// Missing required values must never become zero.
				s = serveJSON(`{"device":"ACTHOR","unixtime":1700000000}`)
				c.Endpoint = s.URL
				out, e = poll(context.Background(), c, makeHTTPClient(c), time.Now())
				s.Close()
				if e == nil && len(out) > 0 && out[0].Err == nil {
					t.Fatal("missing field accepted", out)
				}
			}
		})
	}
}
func TestTP819HTTPKnownLimits(t *testing.T) {
	c := base("https://example.invalid/cm?user=synthetic&password=synthetic&cmnd=Status%2010")
	if c.validate() == nil {
		t.Fatal("URL credential accepted")
	}
	t.Log("T203/T204 native query password rejected by P001 design")
	s := serveJSON(`{"percentage":140}`)
	defer s.Close()
	c = base(s.URL)
	c.Fields = []fieldConfig{{Key: "battery_soc", Path: "/percentage", Unit: "%"}}
	c = validated(t, c)
	out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || out[0].Values["battery_soc"] != float64(140) {
		t.Fatal("expected existing range gate limitation", out, e)
	}
	t.Log("T205 existing raw adapter accepts out-of-range SOC, require external range/freshness/source gate")
	s2 := serveJSON(`{"device":"ACTHOR","unixtime":1,"power_act":0}`)
	defer s2.Close()
	c = base(s2.URL)
	c.Fields = []fieldConfig{{Key: "aux_power", Path: "/power_act", Unit: "W"}}
	c.SuccessPath = "/device"
	c.SuccessValue = "ACTHOR"
	c.TimestampPath = "/unixtime"
	c.TimestampMode = "unix"
	c = validated(t, c)
	out, e = poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || out[0].Err != nil || out[0].Observed.Unix() != 1 {
		t.Fatal("expected old timestamp retained", out, e)
	}
	t.Log("T206 old device timestamp accepted, external freshness gate mandatory")
}
