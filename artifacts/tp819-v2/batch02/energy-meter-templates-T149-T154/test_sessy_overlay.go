package main
import("context";"encoding/json";"net/http";"net/http/httptest";"os";"path/filepath";"testing";"time")
func TestTP819SessyP1Template(t *testing.T){
 raw,e:=os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T151-sessy-p1.json"));if e!=nil{t.Fatal(e)};var doc struct{Profiles []struct{Config map[string]any `json:"voucher_example"`;Fields []struct{Key string `json:"key"`;Type string `json:"value_type"`} `json:"fields"`} `json:"profiles"`};if e=json.Unmarshal(raw,&doc);e!=nil{t.Fatal(e)};pf:=doc.Profiles[0]
 body:=p1Details;srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!="GET"||r.URL.Path!="/api/v2/p1/details"||r.URL.RawQuery!=""{t.Error("unexpected endpoint");http.Error(w,"blocked",405);return};w.Write([]byte(body))}));defer srv.Close();pf.Config["sessy_config"].(map[string]any)["base_url"]=srv.URL;c:=configured(t,pf.Config)
 rows,e:=poll(context.Background(),c,makeHTTPClient(c),time.Now());if e!=nil||len(rows)!=1{t.Fatal(rows,e)};v:=rows[0].Values;if len(v)!=len(pf.Fields){t.Fatal(v)}
 for _,f:=range pf.Fields{switch f.Type{case "BOOLEAN":if _,ok:=v[f.Key].(bool);!ok{t.Fatal(f.Key)};default:if _,ok:=v[f.Key].(float64);!ok{t.Fatal(f.Key)}}};if v["grid_power_w"]!=float64(-92)||v["import_energy_kwh"]!=float64(3)||v["export_energy_kwh"]!=5.5||v["net_energy_kwh"]!=-2.5||v["voltage_l2_zero_or_unavailable"]!=true||v["current_l2_zero_or_unavailable"]!=true{t.Fatal(v)}
 body=`{"status":"ok","state":"P1_ERROR"}`;if v,e:=poll(context.Background(),c,makeHTTPClient(c),time.Now());e==nil||len(v)!=0{t.Fatal("invalid accepted",v,e)}
 body=p1Details;if _,e:=poll(context.Background(),c,makeHTTPClient(c),time.Now());e!=nil{t.Fatal(e)}
}
