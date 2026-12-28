package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTP819T202ExistingMQTTEnergyShape(t *testing.T) {
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "reuse-mqtt", "T202-tasmota-mqtt.json"))
	if e != nil {
		t.Fatal(e)
	}
	var x struct {
		Profiles []struct {
			Fields []struct{ Key, SourcePath string } `json:"fields"`
		} `json:"profiles"`
	}
	if e = json.Unmarshal(b, &x); e != nil || len(x.Profiles) != 1 || len(x.Profiles[0].Fields) != 4 {
		t.Fatal(e)
	}
	f := []frame{{"authorized/discovery/AABB/config", []byte(`{"t":"meter","ft":"authorized/%prefix%/%topic%/"}`), true}, {"authorized/tele/meter/SENSOR", []byte(`{"ENERGY":{"Power":-20,"Total":0,"Voltage":230,"Current":0.1},"Time":"ignored"}`), false}}
	d := parseFrames("authorized", f)
	if len(d) != 1 {
		t.Fatal(d)
	}
	want := map[string]float64{fieldName("ENERGY/Power"): -20, fieldName("ENERGY/Total"): 0, fieldName("ENERGY/Voltage"): 230, fieldName("ENERGY/Current"): 0.1}
	for _, field := range x.Profiles[0].Fields {
		w, ok := want[field.Key]
		if !ok || d[0].Data[field.Key] != w {
			t.Fatal(field.Key, d)
		}
	}
	f[1].retained = true
	d = parseFrames("authorized", f)
	if len(d) != 1 || len(d[0].Data) != 0 {
		t.Fatal("retained meter used", d)
	}
}
