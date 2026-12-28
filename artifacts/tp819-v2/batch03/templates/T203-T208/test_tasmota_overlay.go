package main

import "testing"

func TestTP819TasmotaMeterReuse(t *testing.T) {
	config := frame{"authorized/discovery/AABB/config", []byte(`{"t":"sensor","ft":"authorized/%prefix%/%topic%/"}`), true}
	arrays := frame{"authorized/tele/sensor/SENSOR", []byte(`{"ENERGY":{"Power":[12,-20,8],"Total":4.2}}`), false}
	d := parseFrames("authorized", []frame{config, arrays})
	if len(d) != 1 || d[0].Data[fieldName("ENERGY/Total")] != 4.2 {
		t.Fatalf("%+v", d)
	}
	if _, ok := d[0].Data[fieldName("ENERGY/Power")]; ok {
		t.Fatal("expected native array omission")
	}
	t.Log("T203 existing MQTT connector drops arrays, no silent per-phase mapping claim")
	sml := frame{"authorized/tele/sensor/SENSOR", []byte(`{"SML":{"Power_curr":-70,"Total_in":0,"Total_out":12.5}}`), false}
	d = parseFrames("authorized", []frame{config, sml})
	for k, w := range map[string]float64{"SML/Power_curr": -70, "SML/Total_in": 0, "SML/Total_out": 12.5} {
		if len(d) != 1 || d[0].Data[fieldName(k)] != w {
			t.Fatal(k, d)
		}
	}
	sml.retained = true
	d = parseFrames("authorized", []frame{config, sml})
	if len(d) != 1 || len(d[0].Data) != 0 {
		t.Fatal("retained values reused", d)
	}
	t.Log("T204 exact scalar paths supported on separate MQTT read-only connector; retained rejected")
}
