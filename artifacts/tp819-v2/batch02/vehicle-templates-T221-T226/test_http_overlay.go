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
				if original.RawQuery != "endpoints=charge_state" || len(original.Query()) != 1 || strings.Contains(original.Path, "command") {
					t.Fatal("only fixed read charge_state query allowed")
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
					if c.TimestampPath != "" && out[0].Observed.Unix() != 1798416000 {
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
func TestTP819T221QueryCredentialAndT223ScalarGap(t *testing.T) {
	cfg := map[string]any{"endpoint": "https://fixture.invalid/soc?akey=fixture&token=fake-fixture", "auth": map[string]any{"type": "none"}, "interval_seconds": 120, "records_path": "", "static_device_id": "fixture", "fields": []map[string]any{{"key": "soc", "path": "/soc", "unit": "%"}}}
	if _, e := parseConfig(map[string]any{"poll_config": cfg}); e == nil {
		t.Fatal("query credential unexpectedly accepted")
	}
	plain := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/state" || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		if plain {
			w.Write([]byte("55"))
		} else {
			w.Write([]byte(`{"val":55,"ts":1798416000000}`))
		}
	}))
	defer srv.Close()
	cfg["endpoint"] = srv.URL + "/state"
	cfg["fields"] = []map[string]any{{"key": "soc", "path": "", "unit": "%"}}
	c, e := parseConfig(map[string]any{"poll_config": cfg})
	if e != nil {
		t.Fatal(e)
	}
	rows, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e == nil && len(rows) == 1 && rows[0].Err == nil {
		t.Fatal("root scalar accepted")
	}
	plain = false
	cfg["fields"] = []map[string]any{{"key": "soc", "path": "/val", "unit": "%"}}
	cfg["timestamp_path"] = "/ts"
	cfg["timestamp_mode"] = "unix_ms"
	c, e = parseConfig(map[string]any{"poll_config": cfg})
	if e != nil {
		t.Fatal(e)
	}
	rows, e = poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || len(rows) != 1 || rows[0].Err != nil || rows[0].Values["soc"] != float64(55) {
		t.Fatal(rows, e)
	}
	t.Log("generic local JSON state can map; plain scalar and query credentials blocked, no provider acceptance")
}
