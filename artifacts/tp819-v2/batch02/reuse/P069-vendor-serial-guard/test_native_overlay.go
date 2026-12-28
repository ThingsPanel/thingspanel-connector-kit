// Loaded by verify.sh via Go overlay, never modifies backend.
package thingmodel

import (
	"bytes"
	"encoding/json"
	"encore.app/thingmodel/core"
	"os"
	"path/filepath"
	"testing"
)

func TestTP819NativeDrafts(t *testing.T) {
	paths, e := filepath.Glob(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "T*.json"))
	if e != nil || len(paths) == 0 {
		t.Fatalf("paths %v: %v", paths, e)
	}
	for _, p := range paths {
		var x struct {
			ID       string `json:"task_id"`
			Profiles []struct {
				Name  string          `json:"profile"`
				Draft json.RawMessage `json:"model_draft"`
			} `json:"profiles"`
		}
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(b, &x); e != nil {
			t.Fatal(e)
		}
		t.Run(x.ID, func(t *testing.T) {
			count := 0
			for _, pf := range x.Profiles {
				d := json.NewDecoder(bytes.NewReader(pf.Draft))
				d.DisallowUnknownFields()
				var draft ModelDraft
				if e := d.Decode(&draft); e != nil {
					t.Fatal(pf.Name, e)
				}
				m, e := draft.coreModel()
				if e != nil {
					t.Fatal(pf.Name, e)
				}
				// validation-only local IDs; no output model/tenant identity is fabricated.
				m.ID = core.ModelID("validation-only")
				m.TenantID = core.TenantID("validation-only")
				if issues := core.ValidateModel(m); len(issues) > 0 {
					t.Fatalf("%s: %+v", pf.Name, issues)
				}
				for _, f := range m.Fields {
					if f.Access.Write || f.Kind != core.FieldTelemetry {
						t.Fatal("write field")
					}
					count++
				}
			}
			t.Logf("%d profiles, %d native fields validated", len(x.Profiles), count)
		})
	}
}
