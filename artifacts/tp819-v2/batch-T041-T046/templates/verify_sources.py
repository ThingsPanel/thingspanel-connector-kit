#!/usr/bin/env python3
"""Check exact upstream read paths; source bytes supplied separately by reviewer."""
import hashlib,json,pathlib,re,sys
H=pathlib.Path(__file__).resolve().parent; S=pathlib.Path(sys.argv[1]); BASE="https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/"
MB="https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/"
def ev(n,u):
 b=(S/n).read_bytes(); assert b and not re.search(r"(?im)^\s*(?://\s*)?(?:sponsor|sponsorship):\s*true|^\s*//.*NOT covered by the MIT License",b.decode()),n
 return {"url":u,"sha256":hashlib.sha256(b).hexdigest()}
def txt(n):return (S/n).read_text()
def lines(s,needle):return [i+1 for i,l in enumerate(s.splitlines()) if needle in l]
assert "case \"holding\":" in txt("register.go") and "case \"input\":" in txt("register.go") and "encoding.Int32LswFirst" in txt("register.go")
R={}
for fp in sorted(H.glob("T*.json")):
 d=json.loads(fp.read_text()); tid=d["task_id"]; name=d["task_key"].split("/")[-1]; y=name+".yaml"; s=txt(y)
 e={"sources":[ev(y,d["source_items"][0]["link"]),ev("register.go",BASE+"util/modbus/register.go"),ev("LICENSE",BASE+"LICENSE"),ev("exclusions.md",BASE+"LICENSES/exclusions.md")],"read_fields":[]}
 if tid=="T044":
  files={"go.mod":BASE+"go.mod","evcc-mbmd.go":BASE+"meter/mbmd.go","mpm3pm.go":MB+"meters/rs485/mpm3pm.go","mbmd-transform.go":MB+"meters/rs485/transform.go","mbmd-number.go":MB+"encoding/number.go","mbmd-LICENSE":MB+"LICENSE","mbmd-measurements.go":MB+"meters/measurements.go"}
  e["sources"] += [ev(n,u) for n,u in files.items()]
  assert "af19f17edbe0" in txt("go.mod") and "model: MPM" in s
  m=txt("mpm3pm.go"); tr=txt("mbmd-transform.go"); num=txt("mbmd-number.go")
  assert "{\"Total Import\", \"kWh\"}" in txt("mbmd-measurements.go") and "{\"Total Export\", \"kWh\"}" in txt("mbmd-measurements.go")
  assert "FuncCode:  ReadHoldingReg" in m and "RTUUint32ToFloat64" in m and "RTUInt32ToFloat64" in m and "unscaled / scaler" in tr and "binary.BigEndian.Uint32(b)" in num
  assert "power: -Power" in s and "-CurrentL1" in s and "-PowerL1" in s and "energy: Export" in s and "returnenergy: Import" in s
  for pf in d["profiles"]:
   pv=pf["source_usage"]=="pv"
   for f in pf["fields"]:
    k=f["key"]; dec="uint32"; divisor=100; sign=1
    if k=="active_power": mn="Power";dec="int32";sign=-1 if pv else 1
    elif k=="energy":mn="Export" if pv else "Import"
    elif k=="return_energy":mn="Import" if pv else "Export"
    elif k.startswith("phase_current"):mn="CurrentL"+k[-1];sign=-1 if pv else 1
    elif k.startswith("phase_power"):mn="PowerL"+k[-1];dec="int32";sign=-1 if pv else 1
    elif k.startswith("phase_voltage"):mn="VoltageL"+k[-1];divisor=10
    else:raise ValueError(k)
    hit=re.search(r"\b"+mn+r":\s*(0x[0-9A-Fa-f]+),",m); assert hit and int(hit[1],16)==f["register"]
    assert f["data_type"]==dec and f["word_order"]=="BIG" and f["quantity"]==2 and f["scale"]==sign/divisor and f["function_code"]==3
    e["read_fields"].append({"profile":pf["profile"],"key":k,"address":f["register"],"source_lines":lines(m,mn+":"),"decoder":dec,"source_scale_divisor":divisor,"sign":sign})
 else:
  sl=s.splitlines()
  for pf in d["profiles"]:
   use=pf["source_usage"]
   for f in pf["fields"]:
    addr=f["register"];enc=f["source_encoding"];fc=f["function_code"]
    hits=[]
    for i,l in enumerate(sl):
     h=re.search(r"address:\s*(0x[0-9a-fA-F]+|[0-9]+)\b",l)
     if not h or int(h[1],0)!=addr:continue
     # Account for DS/WS conditional energy address and explicit PV inversion.
     b="\n".join(sl[i:i+10]); mt=re.search(r"type:\s*(input|holding)\b",b); me=re.search(r"(?:decode|encoding):\s*(\w+)",b)
     if not mt or not me or me[1]!=enc or (4 if mt[1]=="input" else 3)!=fc:continue
     hits.append(i+1)
    assert hits,(tid,pf["profile"],f)
    if tid in ("T045","T046"):
     if f["key"]=="energy": assert addr==(0x118 if use=="pv" else 0x10e) and f["scale"]==.01 and "scale: 0.01" in s
     elif f["key"]=="active_power" or f["key"].startswith("phase_power"): assert f["scale"]==(-1 if use=="pv" else 1) and "scale: -1" in s
     else: assert f["scale"]==.001 and "scale: 0.001" in s
    elif f["scale"]!=1:
     assert any("scale: "+str(f["scale"]) in "\n".join(sl[i-1:i+12]) for i in hits),(tid,f)
    assert f["quantity"]==(1 if enc in ("uint16","int16") else 2)
    assert f["word_order"]==("CDAB" if enc.endswith("32s") else "BIG")
    e["read_fields"].append({"profile":pf["profile"],"key":f["key"],"address":addr,"source_lines":hits,"decoder":enc,"scale":f["scale"],"function_code":fc})
 assert all(f["function_code"] in (3,4) for pf in d["profiles"] for f in pf["fields"])
 R[tid]=e
(H/"source-evidence.json").write_text(json.dumps(R,ensure_ascii=False,indent=2)+"\n")
print(len(R),"templates",sum(len(e["read_fields"]) for e in R.values()),"read-only field mappings")
