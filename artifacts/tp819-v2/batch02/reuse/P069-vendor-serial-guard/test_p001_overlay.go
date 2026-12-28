package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestTP819P069SerialGuardSupplement(t *testing.T) {
	var phase atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/properties/report" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" || r.ContentLength > 0 {
			t.Error("unexpected request path/verb/query/auth/body")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch phase.Load() {
		case 0:
			w.Write([]byte(`{"sn":"FAKE-OWNER001","properties":{"packInputPower":340,"outputPackPower":90,"electricLevel":57,"BatVolt":4975,"packNum":2}}`))
		case 1:
			w.Write([]byte(`{"sn":"FAKE-OTHER001","properties":{"packInputPower":0,"outputPackPower":0,"electricLevel":0,"BatVolt":4900,"packNum":1}}`))
		case 2:
			w.Write([]byte(`{"properties":{"packInputPower":0,"outputPackPower":0,"electricLevel":0}}`))
		case 3:
			w.Write([]byte(`{"sn":"FAKE-OWNER001","properties":{"packInputPower":0,"outputPackPower":240,"electricLevel":0}}`))
		case 4:
			w.Write([]byte(`{"sn":"FAKE-OWNER001","properties":{"packInputPower":0,"outputPackPower":240,"electricLevel":null}}`))
		case 5:
			w.Write([]byte(`{"sn":"FAKE-OWNER001","properties":{"packInputPower":0,"outputPackPower":240,"electricLevel":0,"BatVolt":"invalid","packNum":true}}`))
		case 6:
			w.WriteHeader(503)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TP819_P069_SUPPLEMENT_DIR"), "voucher.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	m := v["poll_config"].(map[string]any)
	m["endpoint"] = srv.URL + "/properties/report"
	m["success_value"] = "FAKE-OWNER001"
	c, err := parseConfig(v)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := parseAllowCIDRs("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	client := makeHTTPClient(c, allowed...)
	p := func() ([]sample, error) { return poll(context.Background(), c, client, time.Now().UTC()) }
	want := map[string]float64{"pack_input_power_w": 340, "output_pack_power_w": 90, "battery_soc_pct": 57, "battery_voltage_v": 49.75, "battery_pack_count": 2}
	rows, e := p()
	if e != nil || len(rows) != 1 || rows[0].Err != nil || len(rows[0].Values) != 5 {
		t.Fatalf("baseline %v %v", rows, e)
	}
	for k, x := range want {
		n, ok := rows[0].Values[k].(float64)
		if !ok || math.Abs(n-x) > 1e-8 {
			t.Fatalf("%s %v want %v", k, n, x)
		}
	}
	if rows[0].ID != "owner-asset-alias" {
		t.Fatal("serial leaked as remote ID")
	}
	for _, n := range []int32{1, 2} {
		phase.Store(n)
		if rows, e := p(); e == nil || len(rows) != 0 {
			t.Fatal("wrong/missing serial accepted")
		}
	}
	phase.Store(3)
	rows, e = p()
	if e != nil || len(rows) != 1 || rows[0].Err != nil || len(rows[0].Values) != 3 || rows[0].Values["battery_soc_pct"] != float64(0) || rows[0].Values["output_pack_power_w"] != float64(240) {
		t.Fatalf("zero and optional gap %v %v", rows, e)
	}
	phase.Store(4)
	rows, e = p()
	if e != nil || len(rows) != 1 || rows[0].Err == nil {
		t.Fatalf("missing required SOC didn't reject sample %v %v", rows, e)
	}
	phase.Store(5)
	rows, e = p()
	if e != nil || len(rows) != 1 || rows[0].Err != nil || len(rows[0].Values) != 3 {
		t.Fatalf("invalid optional numbers weren't omitted %v %v", rows, e)
	}
	phase.Store(6)
	if rows, e = p(); e == nil || len(rows) != 0 {
		t.Fatal("HTTP failure misrepresented as sample")
	}
	phase.Store(3)
	rows, e = p()
	if e != nil || len(rows) != 1 || rows[0].Err != nil {
		t.Fatal("recovery sample failed")
	}
}
