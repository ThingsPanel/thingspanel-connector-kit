package main
import("context";"encoding/json";"os";"path/filepath";"testing";"time";"net/http";"net/http/httptest";"net/url";"sync/atomic";"math")
type templateHTTPCase struct{Payload json.RawMessage `json:"payload"`;Expected map[string]float64 `json:"expected"`;Reject bool `json:"reject"`}
func TestTP819HTTPTemplateCases(t *testing.T){
 dir:=os.Getenv("TP819_TEMPLATE_DIR");paths,err:=filepath.Glob(filepath.Join(dir,"T*.json"));if err!=nil||len(paths)!=3{t.Fatal(paths,err)}
 for _,path:=range paths{
  b,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
  var doc struct{ID string `json:"task_id"`;Profiles []struct{Name string `json:"profile"`;Config map[string]any `json:"poll_config"`} `json:"profiles"`}
  if err=json.Unmarshal(b,&doc);err!=nil{t.Fatal(err)}
  for _,p:=range doc.Profiles{t.Run(doc.ID+"/"+p.Name,func(t *testing.T){
   fixture,err:=os.ReadFile(filepath.Join(dir,"fixtures",doc.ID+"-"+p.Name+".json"));if err!=nil{t.Fatal(err)};var cases map[string]templateHTTPCase;if err=json.Unmarshal(fixture,&cases);err!=nil{t.Fatal(err)}
   original,_:=url.Parse(p.Config["endpoint"].(string))
   var body atomic.Value;var status atomic.Int32
   srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.Method!="GET"||r.URL.Path!=original.Path||r.URL.RawQuery!=""{t.Error("unexpected request",r.Method,r.URL);http.Error(w,"blocked",403);return}
    sc:=status.Load();if sc!=0{http.Error(w,"fixture unavailable",int(sc));return};w.Header().Set("Content-Type","application/json");w.Write(body.Load().([]byte))
   }));defer srv.Close()
   cfg:=p.Config;cfg["endpoint"]=srv.URL+original.Path
   c,err:=parseConfig(map[string]any{"poll_config":cfg});if err!=nil{t.Fatal(err)}
   check:=func(name string,x templateHTTPCase){
    t.Helper();body.Store([]byte(x.Payload));out,err:=poll(context.Background(),c,makeHTTPClient(c),time.Now())
    if x.Reject{if err==nil&&len(out)==1&&out[0].Err==nil{t.Fatal(name,"invalid accepted",out)};return}
    if err!=nil||len(out)!=1||out[0].Err!=nil{t.Fatalf("%s failed: %v %+v",name,err,out)}
    if len(out[0].Values)!=len(x.Expected)||out[0].ID!=cfg["static_device_id"]{t.Fatal("field/identity mismatch",out)}
    for k,v:=range x.Expected{n,ok:=out[0].Values[k].(float64);if !ok||math.Abs(n-v)>1e-8{t.Fatal(k,n,v)}}
    if doc.ID=="T216"&&!out[0].Observed.Equal(time.Unix(1798416000,0)){t.Fatal("source timestamp lost",out[0].Observed)}
   }
   for name,x:=range cases{check(name,x)}
   check("before outage",cases["normal"]);for _,sc:=range []int32{401,403,503}{status.Store(sc);if _,err:=poll(context.Background(),c,makeHTTPClient(c),time.Now());err==nil{t.Fatal("HTTP error accepted",sc)}};status.Store(0);check("recovery",cases["normal"])
  })}
 }
}
