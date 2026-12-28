package main
import("encoding/json";"os";"path/filepath";"testing";"context";"sync/atomic")
func TestTP819IndevoltNativeMapping(t *testing.T) {
 b,e:=os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T101-indevolt-hybrid.json"));if e!=nil{t.Fatal(e)}
 var doc struct{Profiles []struct{Name string `json:"profile"`;Fields []struct{Key,Unit string}}}
 if e=json.Unmarshal(b,&doc);e!=nil||len(doc.Profiles)!=2{t.Fatal(e)}
 for _,p:=range doc.Profiles{t.Run(p.Name,func(t *testing.T){
  mode:="none"; want:=map[string]float64{"battery_power_raw_w":0,"soc_percent":65,"battery_discharge_energy_kwh":123.5}
  if p.Name=="grid"{mode="digest";want=map[string]float64{"grid_power_w":-225,"ac_input_power_w":125,"ac_output_power_w":350,"ac_input_energy_kwh":78.5}}
  var fail atomic.Bool; host,port,close:=gateway(t,p.Name,mode,&fail);defer close()
  cfg,e:=parseConfig(credentials(host,port,p.Name,mode));if e!=nil{t.Fatal(e)}
  check:=func(){s,e:=collect(context.Background(),cfg,allowLoop(t));if e!=nil||len(s.values)!=len(p.Fields)||len(s.values)!=len(want){t.Fatal(s,e)};for _,f:=range p.Fields{v,ok:=s.values[f.Key].(float64);if !ok||v!=want[f.Key]{t.Fatal(f.Key,v)}}}
  check();fail.Store(true);if _,e:=collect(context.Background(),cfg,allowLoop(t));e==nil{t.Fatal("outage accepted")};fail.Store(false);check()
 })}
}
