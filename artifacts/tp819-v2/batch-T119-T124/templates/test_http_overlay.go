package main
import("context";"encoding/json";"os";"path/filepath";"testing";"time";"net/http";"net/http/httptest";"net/url";"sync/atomic";"strings";"math")
type templateHTTPCase struct{Payload json.RawMessage `json:"payload"`;Expected map[string]float64 `json:"expected"`;Reject bool `json:"reject"`}
func TestTP819HTTPTemplateCases(t *testing.T){
 dir:=os.Getenv("TP819_TEMPLATE_DIR");if dir==""{t.Fatal("set TP819_TEMPLATE_DIR")}
 paths,err:=filepath.Glob(filepath.Join(dir,"T*.json"));if err!=nil||len(paths)==0{t.Fatal(paths,err)}
 for _,path:=range paths{
  b,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
  var doc struct{ID string `json:"task_id"`; Profiles []struct{Name string `json:"profile"`; Config map[string]any `json:"poll_config"`} `json:"profiles"`}
  if err:=json.Unmarshal(b,&doc);err!=nil{t.Fatal(err)};if doc.ID!="T124"{continue}
  
  for _,p:=range doc.Profiles{t.Run(doc.ID+"/"+p.Name,func(t *testing.T){
   fixture,err:=os.ReadFile(filepath.Join(dir,"fixtures",doc.ID+"-"+p.Name+".json"));if err!=nil{t.Fatal(err)}; var cases map[string]templateHTTPCase;if err:=json.Unmarshal(fixture,&cases);err!=nil{t.Fatal(err)}
   original,_:=url.Parse(p.Config["endpoint"].(string));if original.RawQuery!=""{t.Fatal("query not allowed")}
   var body atomic.Value; var fail,protected atomic.Bool
   srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.Method!="GET"||r.URL.Path!=original.Path||r.URL.RawQuery!=""{http.Error(w,"blocked",http.StatusForbidden);return}
    if strings.Contains(p.Name,"token"){if r.Header.Get("Token")!="fixture-token"{http.Error(w,"auth required",401);return}};if protected.Load()&&r.Header.Get("Accept-Encoding")!=""&&r.Header.Get("Origin")==""&&r.Header.Get("Referer")==""{http.Error(w,"vendor CORS protection",403);return};if fail.Load(){http.Error(w,"fixture offline",http.StatusServiceUnavailable);return}
    w.Header().Set("Content-Type","application/json");w.Write(body.Load().([]byte))
   }));defer srv.Close()
   cfg:=p.Config;cfg["endpoint"]=srv.URL+original.Path
   if strings.Contains(p.Name,"token"){cfg["auth"]=map[string]any{"type":"header","header_name":"Token","token":"fixture-token"}};c,err:=parseConfig(map[string]any{"poll_config":cfg});if err!=nil{t.Fatal(err)}
   check:=func(name string,x templateHTTPCase){
    t.Helper();body.Store([]byte(x.Payload))
    out,err:=poll(context.Background(),c,makeHTTPClient(c),time.Now())
    if x.Reject{
     if err==nil&&(len(out)==1&&out[0].Err==nil){t.Fatalf("%s accepted invalid sample",name)};return
    }
    if err!=nil||len(out)!=1||out[0].Err!=nil{t.Fatalf("%s failed: %v",name,err)}
    if len(out[0].Values)!=len(x.Expected){t.Fatalf("%s field mismatch",name)}
    for k,v:=range x.Expected{goVal,ok:=out[0].Values[k].(float64);if !ok||math.Abs(goVal-v)>1e-8{t.Fatalf("%s/%s %v!=%v",name,k,out[0].Values[k],v)}}
    if strings.TrimSpace(out[0].ID)==""{t.Fatal("identity missing")};if doc.ID=="T053"{var raw struct{TS int64 `json:"ts"`};if json.Unmarshal(x.Payload,&raw)!=nil||math.Abs(float64(out[0].Observed.Sub(time.UnixMilli(raw.TS))))>1000{t.Fatal("device timestamp not preserved",out[0].Observed,raw.TS)}}
   }
   for name,x:=range cases {check(name,x)}
   check("before outtage",cases["normal"]);fail.Store(true)
   if _,err:=poll(context.Background(),c,makeHTTPClient(c),time.Now());err==nil{t.Fatal("failed connection accepted")}
   fail.Store(false);check("recovery",cases["normal"]);protected.Store(true);if _,err:=poll(context.Background(),c,makeHTTPClient(c),time.Now());err==nil{t.Fatal("modern protected fixture unexpectedly accepted")}; t.Log("modern protected HTTP 403 expected (no CORS bypass)"); protected.Store(false);check("legacy recovery",cases["normal"])
  })}
 }
}
