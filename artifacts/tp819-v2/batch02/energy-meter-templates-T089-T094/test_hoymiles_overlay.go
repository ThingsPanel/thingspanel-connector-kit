package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTP819AhoyReadOnlyTemplate(t *testing.T) {
	mode := "normal"
	reads := 0
	c := setup(t, "ahoy", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" {
			t.Error("non-read request")
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/inverter/list":
			reads++
			ser := "SYNTH123"
			if mode == "shift" && reads%2 == 0 {
				ser = "SYNTH999"
			}
			fmt.Fprintf(w, `{"inverter":[{"id":7,"serial":%q,"name":"fixture","enabled":true}]}`, ser)
		case "/api/index":
			ts := time.Now().Unix()
			if mode == "stale" {
				ts -= 300
			}
			fmt.Fprintf(w, `{"inverter":[{"id":7,"is_avail":true,"ts_last_success":%d}]}`, ts)
		case "/api/live":
			fmt.Fprint(w, `{"ch0_fld_names":["YieldTotal","Temp","P_AC","I_AC","YieldDay","U_AC"]}`)
		case "/api/inverter/id/7":
			switch mode {
			case "missing":
				fmt.Fprint(w, `{"ch":[[12.5,null,0,1.2,400,231]]}`)
			case "zero":
				fmt.Fprint(w, `{"ch":[[0,0,0,0,0,0]]}`)
			case "modern":
				fmt.Fprint(w, `{"id":7,"Ac":{"Power":100}}`)
			case "outage":
				w.WriteHeader(503)
			default:
				fmt.Fprint(w, `{"ch":[[12.5,23.5,-17.25,1.2,400,231]]}`)
			}
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	})
	check := func(m string, expect map[string]any) {
		t.Helper()
		mode = m
		reads = 0
		x, e := c.devices(context.Background())
		if e != nil || len(x) != 1 || x[0].ID != "SYNTH123" || len(x[0].Metrics) != len(expect) {
			t.Fatal(m, x, e)
		}
		for k, v := range expect {
			if x[0].Metrics[k] != v {
				t.Fatal(k, x[0].Metrics[k], v)
			}
		}
	}
	all := map[string]any{"power_w": -17.25, "yield_total_kwh": 12.5, "temperature_c": 23.5, "current_a": 1.2, "yield_day_wh": float64(400), "voltage_v": float64(231)}
	check("normal", all)
	check("zero", map[string]any{"power_w": float64(0), "yield_total_kwh": float64(0), "temperature_c": float64(0), "current_a": float64(0), "yield_day_wh": float64(0), "voltage_v": float64(0)})
	check("missing", map[string]any{"power_w": float64(0), "yield_total_kwh": 12.5, "current_a": 1.2, "yield_day_wh": float64(400), "voltage_v": float64(231)})
	check("stale", map[string]any{})
	for _, m := range []string{"modern", "shift", "outage"} {
		mode = m
		reads = 0
		_, e := c.devices(context.Background())
		if e == nil {
			t.Fatal(m, "accepted")
		}
		if m == "modern" && !strings.Contains(e.Error(), "field count") {
			t.Fatal(e)
		}
	}
	check("normal", all)
	t.Log("six existing Ahoy 0.8 label-mapped fields, zero/negative/missing/stale/slot movement/outage/recovery; named modern schema safely rejected")
}
