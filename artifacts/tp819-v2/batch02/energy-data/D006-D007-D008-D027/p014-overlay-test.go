package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestD006D008NormalizedProviderFixtures(t *testing.T) {
	root := os.Getenv("TP819_ENERGY_DRAFT_DIR")
	if root == "" {
		t.Fatal("fixture dir required")
	}
	for _, tc := range []struct {
		id, unit      string
		current, next float64
		gaps          int
	}{{"D006", "C", 0, -3.2, 1}, {"D008", "EUR/kWh", 0.1, 0.9, 0}} {
		t.Run(tc.id, func(t *testing.T) {
			var raw map[string]any
			b, e := os.ReadFile(filepath.Join(root, tc.id+"-fixture-config.json"))
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, &raw); e != nil {
				t.Fatal(e)
			}
			vb, _ := json.Marshal(map[string]any{"energy_config": raw["energy_config"]})
			if len(vb) > 999 {
				t.Fatal("fixture config violates v1.4.10 voucher bound")
			}
			c, e := parseConfig(raw)
			if e != nil {
				t.Fatal(e)
			}
			if c.Auth.Type != "none" || !c.LockAuth {
				t.Fatal("unexpected auth")
			}
			var fx providerFixture
			b, e = os.ReadFile(filepath.Join(root, tc.id+"-normalized-fixture.json"))
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, &fx); e != nil || !fx.Synthetic {
				t.Fatal("fixture invalid", e)
			}
			now, e := time.Parse(time.RFC3339, fx.Now)
			if e != nil {
				t.Fatal(e)
			}
			resetProcessRates()
			hits := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				if r.Method != "GET" || r.Header.Get("Authorization") != "" {
					w.WriteHeader(400)
					return
				}
				w.Write(fx.Response)
			}))
			defer srv.Close()
			c.Endpoint = srv.URL
			data, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
			if e != nil || hits != 1 {
				t.Fatal("fetch", e, hits)
			}
			s, _ := data.sample(c, now)
			if data.Unit != tc.unit || data.Gaps != tc.gaps || s.Values["current_value"] != tc.current || s.Values["next_value"] != tc.next || s.Values["attribution"] == nil || s.Values["data_license"] == nil {
				t.Fatal("wrong period/unit/provenance", s.Values)
			}
			// rate group suppresses the second request, no provider spam
			if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), now.Add(time.Second)); e == nil || hits != 1 {
				t.Fatal("shared rate gate failed")
			}
			stale, _ := data.sample(c, data.Periods[len(data.Periods)-1].End.Add(time.Second))
			if stale.Values["has_current"] != false || stale.Values["has_next"] != false || stale.Values["current_value"] != nil {
				t.Fatal("stale value fabricated")
			}
			var doc map[string]any
			if e = json.Unmarshal(fx.Response, &doc); e != nil {
				t.Fatal(e)
			}
			doc["provider"] = "wrong-provider"
			if _, e = normalize(c, doc, now); e == nil {
				t.Fatal("provider guard bypass")
			}
		})
	}
}
