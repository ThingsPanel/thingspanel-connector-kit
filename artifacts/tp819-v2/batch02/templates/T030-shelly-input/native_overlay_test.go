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
	var x struct {
		Profiles []struct {
			Name  string          `json:"profile"`
			Draft json.RawMessage `json:"model_draft"`
		} `json:"profiles"`
	}
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "profiles.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &x); e != nil {
		t.Fatal(e)
	}
	if len(x.Profiles) == 0 {
		t.Fatal("profile count")
	}
	for _, p := range x.Profiles {
		t.Run(p.Name, func(t *testing.T) {
			d := json.NewDecoder(bytes.NewReader(p.Draft))
			d.DisallowUnknownFields()
			var draft ModelDraft
			if e := d.Decode(&draft); e != nil {
				t.Fatal(e)
			}
			m, e := draft.coreModel()
			if e != nil {
				t.Fatal(e)
			}
			m.ID = core.ModelID("validation-only")
			m.TenantID = core.TenantID("validation-only")
			if issues := core.ValidateModel(m); len(issues) > 0 {
				t.Fatal(issues)
			}
			for _, f := range m.Fields {
				if f.Access.Write || f.Kind != core.FieldTelemetry {
					t.Fatal("unsafe model field")
				}
			}
		})
	}
}
