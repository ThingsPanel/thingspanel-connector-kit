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

func TestTP819KEM203Templates(t *testing.T) {
	for _, task := range []struct {
		File string
		Unit byte
	}{{"T109-keba-kecontact.json", 1}, {"T110-kostal-ksem.json", 71}} {
		t.Run(task.File, func(t *testing.T) {
			b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), task.File))
			if e != nil {
				t.Fatal(e)
			}
			var d struct {
				Profiles []struct {
					Model   int `json:"model_id"`
					Default int `json:"default_slave"`
					Fields  []struct {
						Key   string `json:"key"`
						Point string `json:"source_point"`
					} `json:"fields"`
				} `json:"profiles"`
			}
			if e = json.Unmarshal(b, &d); e != nil || len(d.Profiles) != 1 {
				t.Fatal(e)
			}
			p := d.Profiles[0]
			if p.Model != 203 || p.Default != int(task.Unit) || len(p.Fields) != 12 {
				t.Fatal(p)
			}
			raw := map[string]int64{"W": -345, "WphA": 0, "WphB": -123, "WphC": -222, "AphA": 0, "AphB": 234, "AphC": 321, "PhVphA": 2301, "PhVphB": 2312, "PhVphC": 2323, "TotWhImp": 25001, "TotWhExp": 5501, "A_SF": -2, "V_SF": -1, "W_SF": 0, "TotWh_SF": 1}
			want := map[string]float64{"W": -345, "WphA": 0, "WphB": -123, "WphC": -222, "AphA": 0, "AphB": 2.34, "AphC": 3.21, "PhVphA": 230.1, "PhVphB": 231.2, "PhVphC": 232.3, "TotWhImp": 250010, "TotWhExp": 55010}
			for _, missing := range []bool{false, true} {
				f := fixture(t)
				f.UnitID = task.Unit
				common := append([]uint16{}, f.Registers[:70]...)
				def := definitions[203]
				regs := make([]uint16, def.length())
				at := 0
				for _, v := range def.Group.Points[2:] {
					if x, ok := raw[v.Name]; ok {
						if missing && v.Name == "TotWhImp" {
							x = 0
						}
						if missing && v.Name == "WphB" {
							x = -32768
						}
						if v.Size == 2 {
							regs[at], regs[at+1] = uint16(uint32(x)>>16), uint16(x)
						} else {
							regs[at] = uint16(int16(x))
						}
					}
					at += v.Size
				}
				f.Registers = append(common, 203, uint16(len(regs)))
				f.Registers = append(f.Registers, regs...)
				f.Registers = append(f.Registers, 65535, 0)
				cfg := startFixture(t, f)
				cfg["base_address"] = 40000
				cfg["max_registers"] = 23
				ds, e := Discover(context.Background(), cfg)
				if e != nil || len(ds) != 1 || ds[0].ID != fmt.Sprintf("unit-%d", task.Unit) {
					t.Fatal(ds, e)
				}
				rows, e := Collect(context.Background(), cfg)
				if e != nil {
					t.Fatal(e)
				}
				got := rows[ds[0].ID]
				for _, x := range p.Fields {
					if missing && (x.Point == "TotWhImp" || x.Point == "WphB") {
						if _, ok := got[x.Key]; ok {
							t.Fatal("missing fabricated", x.Key)
						}
						continue
					}
					w, ok := want[x.Point]
					if !ok {
						t.Fatal("unknown point", x.Point)
					}
					v, ok := got[x.Key].(float64)
					if !ok || math.Abs(v-w) > 1e-8 {
						t.Fatal(x.Key, v, w)
					}
				}
			}
			t.Log("actual FC03 TCP Common+203 chain, stable unit ID, 12 fields, dynamic scale, signed and zero, sentinel and zero accumulator omission")
		})
	}
}
