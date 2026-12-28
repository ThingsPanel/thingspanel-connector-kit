package main
import("context";"net/http";"net/http/httptest";"testing";"time")
func TestTP819SmartfoxXMLBlocker(t *testing.T){
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!="GET"||r.URL.Path!="/values.xml"||r.URL.RawQuery!=""{t.Error("unexpected path");http.Error(w,"blocked",405);return};w.Header().Set("Content-Type","application/xml");w.Write([]byte(`<values><value id="detailsPowerValue">42 W</value></values>`))}));defer s.Close()
 c,e:=parseConfig(map[string]any{"poll_config":map[string]any{"endpoint":s.URL+"/values.xml","interval_seconds":15,"records_path":"","static_device_id":"synthetic-only","fields":[]any{map[string]any{"key":"power","path":"/power","unit":"W"}}}});if e!=nil{t.Fatal(e)}
 if v,e:=poll(context.Background(),c,makeHTTPClient(c),time.Now());e==nil{t.Fatalf("unsupported XML unexpectedly accepted: %v",v)}
}
