package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type templateHTTPCase struct {
	Payload  json.RawMessage    `json:"payload"`
	Expected map[string]float64 `json:"expected"`
	Reject   bool               `json:"reject"`
}

func TestTP819HTTPTemplateCases(t *testing.T) {
	dir := os.Getenv("TP819_TEMPLATE_DIR")
	if dir == "" {
		t.Fatal("set TP819_TEMPLATE_DIR")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "T*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatal(paths, err)
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			ID       string `json:"task_id"`
			Profiles []struct {
				Name   string         `json:"profile"`
				Config map[string]any `json:"poll_config"`
			} `json:"profiles"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		fixture, err := os.ReadFile(filepath.Join(dir, "fixtures", doc.ID+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var casesByProfile map[string]map[string]templateHTTPCase
		if err := json.Unmarshal(fixture, &casesByProfile); err != nil {
			t.Fatal(err)
		}
		for _, p := range doc.Profiles {
			t.Run(doc.ID+"/"+p.Name, func(t *testing.T) {
				cases := casesByProfile[p.Name]
				if len(cases) == 0 {
					t.Fatal("missing cases")
				}
				original, _ := url.Parse(p.Config["endpoint"].(string))
				if original.RawQuery != "" && (doc.ID != "T202" || original.Query().Get("cmnd") != "Status 8" || len(original.Query()) != 1) {
					t.Fatal("only fixed Status 8 query allowed")
				}
				var body atomic.Value
				var fail atomic.Bool
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "" || r.Method != "GET" || r.URL.Path != original.Path || r.URL.RawQuery != original.RawQuery {
						http.Error(w, "blocked", http.StatusForbidden)
						return
					}
					if fail.Load() {
						http.Error(w, "fixture offline", http.StatusServiceUnavailable)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.Write(body.Load().([]byte))
				}))
				defer srv.Close()
				cfg := p.Config
				cfg["endpoint"] = srv.URL + original.RequestURI()
				cfg["auth"] = map[string]any{"type": "none"}
				c, err := parseConfig(map[string]any{"poll_config": cfg})
				if err != nil {
					t.Fatal(err)
				}
				body.Store([]byte(cases["normal"].Payload))
				client := makeHTTPClient(c)
				check := func(name string, x templateHTTPCase) {
					t.Helper()
					body.Store([]byte(x.Payload))
					out, err := poll(context.Background(), c, client, time.Now())
					if x.Reject {
						if err == nil && (len(out) == 1 && out[0].Err == nil) {
							t.Fatalf("%s accepted invalid sample", name)
						}
						return
					}
					if err != nil || len(out) != 1 || out[0].Err != nil {
						t.Fatalf("%s failed: %v", name, err)
					}
					if len(out[0].Values) != len(x.Expected) {
						t.Fatalf("%s field mismatch", name)
					}
					for k, v := range x.Expected {
						goVal, ok := out[0].Values[k].(float64)
						if !ok || math.Abs(goVal-v) > 1e-8 {
							t.Fatalf("%s/%s %v!=%v", name, k, out[0].Values[k], v)
						}
					}
					if c.TimestampPath != "" && out[0].Observed.Unix() != 1760000123 {
						t.Fatal("source timestamp not preserved")
					}
					if strings.TrimSpace(out[0].ID) == "" {
						t.Fatal("identity missing")
					}
				}
				for name, x := range cases {
					check(name, x)
				}
				check("before outtage", cases["normal"])
				fail.Store(true)
				if _, err := poll(context.Background(), c, client, time.Now()); err == nil {
					t.Fatal("failed connection accepted")
				}
				fail.Store(false)
				check("recovery", cases["normal"])
			})
		}
	}
}

func TestTP819T199SourceStringGapAndNormalizedFixture(t *testing.T) {
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "..", "reference-normalizer", "fixtures.json"))
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Raw        json.RawMessage
		Normalized json.RawMessage
	}
	if e = json.Unmarshal(b, &f); e != nil {
		t.Fatal(e)
	}
	raw := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/fixture" || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		if raw {
			w.Write(f.Raw)
		} else {
			w.Write(f.Normalized)
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"endpoint": srv.URL + "/fixture", "auth": map[string]any{"type": "none"}, "interval_seconds": 15, "records_path": "", "static_device_id": "fixture", "fields": []map[string]any{{"key": "grid_net_power", "path": "/16.7.0", "unit": "W"}}}
	c, e := parseConfig(map[string]any{"poll_config": cfg})
	if e != nil {
		t.Fatal(e)
	}
	out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e == nil && len(out) == 1 && out[0].Err == nil {
		t.Fatal("source string unsupported must not silently accept")
	}
	raw = false
	cfg["fields"] = []map[string]any{{"key": "grid_net_power", "path": "/grid_net_power", "unit": "W"}, {"key": "total_import_energy", "path": "/total_import_energy", "unit": "kWh"}, {"key": "total_export_energy", "path": "/total_export_energy", "unit": "kWh"}}
	c, e = parseConfig(map[string]any{"poll_config": cfg})
	if e != nil {
		t.Fatal(e)
	}
	out, e = poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || len(out) != 1 || out[0].Err != nil || out[0].Values["grid_net_power"] != float64(-125) || out[0].Values["total_import_energy"] != float64(125) || out[0].Values["total_export_energy"] != float64(0) {
		t.Fatal(out, e)
	}
}
func TestTP819T202CredentialQueryBlocked(t *testing.T) {
	cfg := map[string]any{"endpoint": "http://example.invalid/cm?cmnd=Status%208&user=placeholder&password=not-a-secret-fixture", "auth": map[string]any{"type": "none"}, "interval_seconds": 15, "records_path": "", "static_device_id": "fixture", "fields": []map[string]any{{"key": "meter", "path": "/StatusSNS/ENERGY/Power", "unit": "W"}}}
	if _, e := parseConfig(map[string]any{"poll_config": cfg}); e == nil {
		t.Fatal("credential query unexpectedly accepted")
	}
}
