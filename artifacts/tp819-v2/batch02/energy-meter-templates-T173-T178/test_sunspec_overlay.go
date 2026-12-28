package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTP819SolarEdgeInverterReadOnly(t *testing.T) {
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "T177-solaredge-inverter.json"))
	if e != nil {
		t.Fatal(e)
	}
	var doc struct {
		Profiles []struct {
			Model  int `json:"model_id"`
			Fields []struct {
				Key   string `json:"key"`
				Point string `json:"source_point"`
			} `json:"fields"`
		} `json:"profiles"`
	}
	if e = json.Unmarshal(b, &doc); e != nil || len(doc.Profiles) != 2 {
		t.Fatal(e)
	}
	for _, p := range doc.Profiles {
		t.Run(fmt.Sprint(p.Model), func(t *testing.T) {
			def := definitions[p.Model]
			raw := map[string]int64{"W": -345, "WH": 25001, "AphA": 0, "AphB": 234, "AphC": 321, "A_SF": -2, "W_SF": 0, "WH_SF": 1}
			want := map[string]float64{"W": -345, "WH": 250010, "AphA": 0, "AphB": 2.34, "AphC": 3.21}
			for _, missing := range []bool{false, true} {
				f := fixture(t)
				common := append([]uint16{}, f.Registers[:70]...)
				regs := make([]uint16, def.length())
				at := 0
				for _, v := range def.Group.Points[2:] {
					if x, ok := raw[v.Name]; ok {
						if missing && v.Name == "W" {
							x = -32768
						}
						if missing && v.Name == "WH" {
							x = 0
						}
						if v.Size == 2 {
							regs[at], regs[at+1] = uint16(uint32(x)>>16), uint16(x)
						} else {
							regs[at] = uint16(int16(x))
						}
					}
					at += v.Size
				}
				f.Registers = append(common, uint16(p.Model), uint16(len(regs)))
				f.Registers = append(f.Registers, regs...)
				f.Registers = append(f.Registers, 65535, 0)
				cfg := startFixture(t, f)
				cfg["base_address"] = 40000
				ds, e := Discover(context.Background(), cfg)
				if e != nil || len(ds) != 1 || ds[0].ID != "unit-1" {
					t.Fatal(ds, e)
				}
				rows, e := Collect(context.Background(), cfg)
				if e != nil {
					t.Fatal(e)
				}
				got := rows[ds[0].ID]
				for _, x := range p.Fields {
					if missing && (x.Point == "W" || x.Point == "WH") {
						if _, ok := got[x.Key]; ok {
							t.Fatal("missing fabricated", x.Key)
						}
						continue
					}
					w, ok := want[x.Point]
					if !ok {
						t.Fatal(x.Point)
					}
					v, ok := got[x.Key].(float64)
					if !ok || math.Abs(v-w) > 1e-8 {
						t.Fatal(x.Key, v, w)
					}
				}
			}
			t.Log("real offline FC03 TCP existing reader, model-only fields/sign/zero, scale and sentinel guard")
		})
	}
}
