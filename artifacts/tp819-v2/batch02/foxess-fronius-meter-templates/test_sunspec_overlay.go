package main
import("context";"encoding/json";"math";"os";"path/filepath";"testing")
func TestTP819FroniusTemplateMappings(t *testing.T){
 files,err:=filepath.Glob(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T*.json"));if err!=nil||len(files)!=3{t.Fatal(files,err)}
 for _,file:=range files{
  raw,err:=os.ReadFile(file);if err!=nil{t.Fatal(err)}
  var doc struct{ID string `json:"task_id"`;Profiles []struct{Name string `json:"profile"`;Fields []struct{Key string `json:"key"`;Point string `json:"point"`;Model int `json:"sunspec_model_id"`;Unit string `json:"unit"`}`json:"fields"`}`json:"profiles"`}
  if err:=json.Unmarshal(raw,&doc);err!=nil{t.Fatal(err)}
  count:=0
  for _,pf:=range doc.Profiles{t.Run(doc.ID+"/"+pf.Name,func(t *testing.T){
   if len(pf.Fields)==0{t.Fatal("empty fields")};mid:=pf.Fields[0].Model
   def,ok:=definitions[mid];if !ok{t.Fatal("unsupported stock model",mid)}
   regs:=make([]uint16,def.length());offset:=map[string]int{};points:=map[string]pointDef{};at:=0
   for _,p:=range def.Group.Points[2:]{offset[p.Name]=at;points[p.Name]=p;at+=p.Size}
   put:=func(k string,bits uint64){p,ok:=points[k];if !ok{t.Fatal("missing exact point",k)};for i:=0;i<p.Size;i++{regs[offset[k]+i]=uint16(bits>>uint(16*(p.Size-i-1)))}}
   want:=map[string]float64{}
   for _,f:=range pf.Fields{
    count++;p,ok:=points[f.Point];if !ok||f.Model!=mid{t.Fatal("model-point mismatch",f)};if f.Key==""{t.Fatal("key missing")}
    switch p.Type{
    case "int16":n:=int16(1234);if f.Point=="W"||len(f.Point)>=3&&f.Point[:3]=="Wph"{n=-1234};put(f.Point,uint64(uint16(n)));want[f.Key]=float64(n)
    case "uint16":put(f.Point,1234);want[f.Key]=1234
    case "acc32":put(f.Point,0x12345678);want[f.Key]=0x12345678
    case "float32":n:=float32(123.5);if f.Point=="W"||len(f.Point)>=3&&f.Point[:3]=="Wph"{n=-123.5};put(f.Point,uint64(math.Float32bits(n)));want[f.Key]=float64(n)
    default:t.Fatal("unsupported type",p.Type)
    }
    if p.SF!=""{put(p.SF,0xffff);want[f.Key]*=.1}
   }
   f:=fixture(t);f.Registers=append(append([]uint16{},f.Registers[:70]...),uint16(mid),uint16(len(regs)));f.Registers=append(f.Registers,regs...);f.Registers=append(f.Registers,65535,0)
   cfg:=startFixture(t,f);cfg["max_registers"]=7
   ds,e:=Discover(context.Background(),cfg);if e!=nil||len(ds)!=1{t.Fatal(ds,e)}
   out,e:=Collect(context.Background(),cfg);if e!=nil{t.Fatal(e)}
   for k,v:=range want{got,ok:=out[ds[0].ID][k].(float64);if !ok||math.Abs(got-v)>1e-7{t.Fatal(k,got,v)}}
   // Synthetic absent points use exact official per-type sentinel; no fake normal zero.
   for _,field:=range pf.Fields{
    p:=points[field.Point]
    switch p.Type{case "int16":put(field.Point,0x8000);case "uint16":put(field.Point,0xffff);case "acc32":put(field.Point,0);case "float32":put(field.Point,0x7fc00000)}
   }
   f.Registers=append(append([]uint16{},f.Registers[:70]...),uint16(mid),uint16(len(regs)));f.Registers=append(f.Registers,regs...);f.Registers=append(f.Registers,65535,0)
   out,e=Collect(context.Background(),startFixture(t,f));if e!=nil{t.Fatal(e)}
   for k:=range want{if _,ok:=out["unit-1"][k];ok{t.Fatal("missing sentinel emitted",k)}}
  })}
  t.Logf("%s actual stock TCP %d profiles %d mapped fields incl sentinel omission",doc.ID,len(doc.Profiles),count)
 }
}
