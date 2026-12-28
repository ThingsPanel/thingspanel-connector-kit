// Copied into a temporary test overlay by verify.sh; no installed plugin code changed.
package tpconfig

import (
 "encoding/binary"
 "encoding/json"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "testing"
 "github.com/ThingsPanel/modbus-protocol-plugin/modbus"
)
type templateField struct {
 Key string `json:"key"`
 Register uint16 `json:"register"`
 DataType string `json:"data_type"`
 WordOrder string `json:"word_order"`
 Quantity uint16 `json:"quantity"`
 FunctionCode byte `json:"function_code"`
 Scale float64 `json:"scale"`
 Invalid []float64 `json:"invalid_raw_values"`
 Min *float64 `json:"min_raw"`
 Max *float64 `json:"max_raw"`
}
type profileData struct {
 Name string `json:"profile"`
 Slave int `json:"default_slave"`
 Transport string `json:"transport"`
 Config struct { ProtocolConfig map[string]interface{} `json:"protocol_config"` } `json:"device_config"`
 Fields []templateField `json:"fields"`
}
type templateData struct { ID string `json:"task_id"`; Profiles []profileData `json:"profiles"` }
func makeResponse(slave,fc byte, f templateField, raw float64) []byte {
 var b []byte
 if f.Quantity==1 {b=make([]byte,2);binary.BigEndian.PutUint16(b,uint16(int64(raw)))} else {
  b=make([]byte,4)
  var bits uint32
  if f.DataType=="float32" {bits=math.Float32bits(float32(raw))} else {bits=uint32(int64(raw))}
  binary.BigEndian.PutUint32(b,bits)
  if f.WordOrder=="CDAB" {b=[]byte{b[2],b[3],b[0],b[1]}}
 }
 return append([]byte{slave,fc,byte(len(b))},b...)
}
func TestTP819ReadOnlyTemplates(t *testing.T) {
 files,err:=filepath.Glob(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T*.json"));if err!=nil || len(files)!=6 {t.Fatalf("files=%v err=%v",files,err)}
 for _,fp:=range files {
  b,err:=os.ReadFile(fp);if err!=nil{t.Fatal(err)}
  var d templateData; if err=json.Unmarshal(b,&d);err!=nil{t.Fatal(err)}
  
  t.Run(d.ID,func(t *testing.T) {
   pointCount:=0
   for _,p:=range d.Profiles {
    cfg,err:=NewSubDeviceFormConfig(p.Config.ProtocolConfig,fmt.Sprintf("%d",p.Slave));if err!=nil{t.Fatal(p.Name,err)}
    if len(cfg.CommandRawList)!=len(p.Fields)||cfg.SlaveID!=uint8(p.Slave){t.Fatalf("%s config list/slave mismatch",p.Name)}
    for j,c:=range cfg.CommandRawList {
     f:=p.Fields[j];pointCount++
     if c.FunctionCode!=f.FunctionCode || c.StartingAddress!=f.Register || c.Quantity!=f.Quantity || c.Endianess!=f.WordOrder || c.DataType!=f.DataType || c.DataIdetifierListStr!=f.Key || c.Interval!=15{t.Fatalf("%s/%s config mismatch %+v",p.Name,f.Key,c)}
     if c.FunctionCode!=3 && c.FunctionCode!=4{t.Fatal("write function")}
     // Verify request encoder (PDU is zero-based) with actual installed connector constructors.
     var typ modbus.EndianessType=modbus.BigEndian
     if f.WordOrder=="CDAB" {typ=modbus.WordByteSwap}
     if p.Transport=="rs485" {
      req:=modbus.NewRTUCommand(cfg.SlaveID,c.FunctionCode,c.StartingAddress,c.Quantity,typ); x,e:=req.Serialize()
      if e!=nil || len(x)!=8 || x[0]!=cfg.SlaveID || x[1]!=f.FunctionCode || binary.BigEndian.Uint16(x[2:4])!=f.Register || binary.BigEndian.Uint16(x[4:6])!=f.Quantity{t.Fatal(p.Name,f.Key,x,e)}
     } else {
      req:=modbus.NewTCPCommand(cfg.SlaveID,c.FunctionCode,c.StartingAddress,c.Quantity,typ); x,e:=req.Serialize()
      if e!=nil || len(x)!=12 || x[6]!=cfg.SlaveID || x[7]!=f.FunctionCode || binary.BigEndian.Uint16(x[8:10])!=f.Register || binary.BigEndian.Uint16(x[10:12])!=f.Quantity{t.Fatal(p.Name,f.Key,x,e)}
     }
     vals:=[]float64{0,1234}
     if f.DataType=="int32"{vals=append(vals,-123456,12345678)} else if f.DataType=="int16"{vals=append(vals,-1234)} else if f.DataType=="uint32"{vals=append(vals,87654321)} else if f.DataType=="float32"{vals=append(vals,-12.5,12.25)}
     if f.Key=="battery_soc_pct"{vals=[]float64{0,50/f.Scale,100/f.Scale}}
     if f.Key=="battery_direction_code"{vals=[]float64{0,1}}
     if f.Min!=nil||f.Max!=nil{for _,raw:=range vals{if (f.Min!=nil&&raw<*f.Min)||(f.Max!=nil&&raw>*f.Max){out,e:=c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw));if e==nil||out!=nil{t.Fatal("invalid range accepted",f.Key,raw,out,e)}}};}; for _,raw:=range vals {
      if (f.Min!=nil&&raw<*f.Min)||(f.Max!=nil&&raw>*f.Max){continue}
      out,e:=c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw))
      if e!=nil{t.Fatalf("%s %s raw %v: %v",p.Name,f.Key,raw,e)}
      v,ok:=out[f.Key].(float64); if !ok || math.Abs(v-raw*f.Scale)>1e-7*math.Max(1,math.Abs(raw*f.Scale)){t.Fatalf("%s/%s raw %v got %v expected %v",p.Name,f.Key,raw,out,raw*f.Scale)}
     }
     if f.DataType=="float32" { if f.Max!=nil{raw:=*f.Max+1;out,e:=c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw));if e==nil||out!=nil{t.Fatal("upper bound accepted",f.Key,raw)}}; for _,raw:=range []float64{math.NaN(),math.Inf(1),math.Inf(-1)} {out,e:=c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw));if e==nil||out!=nil{t.Fatalf("%s/%s nonfinite raw accepted %v %+v %v",p.Name,f.Key,raw,out,e)}} }
     for _,raw:=range f.Invalid {
      out,e:=c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw))
      if e==nil || out!=nil{t.Fatalf("%s/%s accepted invalid sentinel %v (%+v %v)",p.Name,f.Key,raw,out,e)}
     }
     if out,e:=c.Serialize([]byte{cfg.SlaveID,c.FunctionCode|0x80,2,0}); e==nil||out!=nil{t.Fatalf("%s/%s accepted exception",p.Name,f.Key)}
    }
   }
   t.Logf("%d profiles, %d field configurations: parser, request, positive/signed/zero, sentinel and exception checks passed",len(d.Profiles),pointCount)
  })
 }
}
