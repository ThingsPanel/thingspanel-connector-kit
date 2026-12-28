package main
import("context";"net/http";"net/http/httptest";"testing";"time")
// Intentionally proves stock P001 rejects unsupported wire format; not a template pass.
func TestTP819KostalWireFormatBlockers(t *testing.T){
 for name,body:=range map[string]string{"T113-html":"<html><td>aktuell</td><td>42</td></html>","T114-xml":"<root><Device><Measurements><Measurement Type=\"AC_Power\" Value=\"42\"/></Measurements></Device></root>"}{t.Run(name,func(t *testing.T){
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!="GET"{http.Error(w,"blocked",405);return};w.Write([]byte(body))}));defer s.Close()
 c,e:=parseConfig(map[string]any{"poll_config":map[string]any{"endpoint":s.URL,"interval_seconds":15,"records_path":"","static_device_id":"synthetic-only","fields":[]any{map[string]any{"key":"power","path":"/power","unit":"W"}}}});if e!=nil{t.Fatal(e)}
 if v,e:=poll(context.Background(),c,makeHTTPClient(c),time.Now());e==nil{t.Fatalf("unsupported format unexpectedly accepted: %v",v)}
 })}
}
