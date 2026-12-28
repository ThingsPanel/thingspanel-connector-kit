// Synthetic local tests against the exact existing ESPHome driver. No actual device keys, sockets or credentials.
package main

import (
 "encoding/json"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "testing"

 esphome "github.com/richard87/esphome-apiclient"
 "github.com/richard87/esphome-apiclient/pb"
)
func TestTP819SlimmeLezerRawMapping(t *testing.T) {
 files, err := filepath.Glob(filepath.Join(os.Getenv("TP819_ESP_MAPPING"),"T*.json"))
 if err != nil || len(files)!=3 {t.Fatalf("expected 3 mapping files, got %v %v",files,err)}
 for _,f := range files {
  var x struct {Task string `json:"task_id"`; Fields []struct {Key string `json:"key"`; Names []string `json:"candidate_names"`; Units []string `json:"accepted_units"`} `json:"fields"`}
  b,e:=os.ReadFile(f);if e!=nil {t.Fatal(e)};if e=json.Unmarshal(b,&x);e!=nil {t.Fatal(e)}
  t.Run(x.Task,func(t *testing.T){
   fields:=0
   for i,s:= range x.Fields {
    if s.Key=="" || len(s.Names)==0 || len(s.Units)==0 {t.Fatal(s)}
    for _,name:=range s.Names {for _,unit:=range s.Units {
     reg:=esphome.NewEntityRegistry()
     key:=uint32(9900+i)
     id:=fmt.Sprintf("sensor:%d",key)
     reg.HandleListEntityMessage(&pb.ListEntitiesSensorResponse{Key:key,ObjectId:"synthetic_"+s.Key,Name:name,UnitOfMeasurement:unit})
     for _,state:=range []float32{0,12.375,-1.25} {
      reg.HandleStateMessage(&pb.SensorStateResponse{Key:key,State:state})
      o:=snapshot(reg)
      if len(o)!=1 || o[id]["value"]!=float64(state)||o[id]["unit"]!=unit {t.Fatalf("%s %s %+v",s.Key,name,o)}
     }
     for _,state:=range []float32{float32(math.NaN()),float32(math.Inf(1)),float32(math.Inf(-1))} {
      reg.HandleStateMessage(&pb.SensorStateResponse{Key:key,State:state})
      if _,ok:=snapshot(reg)[id];ok {t.Fatal("nonfinite emitted",s.Key)}
     }
     reg.HandleStateMessage(&pb.SensorStateResponse{Key:key,State:0,MissingState:true})
     if _,ok:=snapshot(reg)[id];ok {t.Fatal("missing state emitted",s.Key)}
     fields++
    }}
   }
   t.Logf("%d candidate entity/unit combinations, raw value/zero/signed/NaN/missing mapping through existing snapshot",fields)
  })
 }
}
