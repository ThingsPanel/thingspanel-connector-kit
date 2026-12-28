package main
import("context";"encoding/json";"fmt";"net/http";"os";"path/filepath";"sync/atomic";"testing")
func TestTP819OpenDTUNativeMapping(t *testing.T) {
 b,e:=os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T096-hoymiles-opendtu.json"));if e!=nil{t.Fatal(e)}
 var doc struct{Profiles []struct{Fields []struct{Key,Unit string}}}
 if e=json.Unmarshal(b,&doc);e!=nil||len(doc.Profiles)!=1{t.Fatal(e)}
 data:=`{"inverters":[{"serial":"test123","reachable":true,"poll_enabled":true,"data_age":1,"AC":{"0":{"Power":{"v":0,"u":"W"},"Voltage":{"v":231,"u":"V"},"Current":{"v":2.5,"u":"A"}}},"INV":{"0":{"YieldDay":{"v":35,"u":"Wh"},"YieldTotal":{"v":100.2,"u":"kWh"},"Temperature":{"v":-4.5,"u":"°C"}}}}]}`
 var phase atomic.Int32
 c:=setup(t,"opendtu",func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET"||r.URL.Path!="/api/livedata/status"||(r.URL.RawQuery!=""&&r.URL.RawQuery!="inv=test123"){t.Error(r.URL.String());w.WriteHeader(403);return}
  switch phase.Load(){case 1:fmt.Fprint(w,`{"inverters":[{"serial":"test123","reachable":true,"poll_enabled":true,"data_age":121}]}`)
  case 2:w.WriteHeader(503)
  case 3:fmt.Fprint(w,`{"inverters":[{"serial":"test123","reachable":true,"poll_enabled":true,"data_age":1,"AC":{"0":{"Power":{"v":200,"u":"kW"}}}}]}`)
  default:fmt.Fprint(w,data)}
 })
 expect:=map[string]float64{"power_w":0,"voltage_v":231,"current_a":2.5,"yield_day_wh":35,"yield_total_kwh":100.2,"temperature_c":-4.5}
 check:=func(){d,e:=c.devices(context.Background());if e!=nil||len(d)!=1||d[0].ID!="test123"||len(d[0].Metrics)!=len(expect){t.Fatal(d,e)};for _,f:=range doc.Profiles[0].Fields{v,ok:=d[0].Metrics[f.Key].(float64);if !ok||v!=expect[f.Key]{t.Fatal(f.Key,v)}}}
 check()
 phase.Store(1);if d,e:=c.devices(context.Background());e!=nil||len(d)!=1||len(d[0].Metrics)!=0{t.Fatal("stale accepted",d,e)}
 phase.Store(2);if _,e:=c.devices(context.Background());e==nil{t.Fatal("outage accepted")}
 phase.Store(3);if d,e:=c.devices(context.Background());e!=nil||len(d)!=1||len(d[0].Metrics)!=0{t.Fatal("unit mismatch accepted",d,e)}
 phase.Store(0);check()
}
