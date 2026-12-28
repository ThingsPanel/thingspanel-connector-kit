#!/usr/bin/env python3
"""Offline evidence validation against pinned source and manufacturer PDF text extracts; no source copies published."""
import json,pathlib,re,hashlib,sys
H=pathlib.Path(__file__).resolve().parent; S=pathlib.Path(sys.argv[1])
E="https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/"
M="https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/"
V={"cg24":"https://www.gavazziautomation.com/fileadmin/images/PIM/OTHERSTUFF/COMPRO/EM24_IS_CP.pdf","cg24e":"https://www.enika.eu/data/files/produkty/energy%20m/CP/em24%20ethernet%20cp.pdf","cg100":"https://www.gavazziautomation.com/fileadmin/images/PIM/OTHERSTUFF/COMPRO/EM111_EM112_ET112_CP.pdf","cg100old":"https://devicelib.my-gekko.com/download_docu.php?ext=pdf&fname=EM100+and+ET100+series+-+Modbus+serial+protocol+-+rev.2.6+-+141114.pdf&id_pk=307","cg300":"https://gavazzi.se/wp-content/uploads/2020/11/em330_em340_et330_et340_cp.pdf","cg500":"https://gavazzi.se/wp-content/uploads/em500_cpp.pdf","chint":"https://www.chintglobal.com/content/dam/chint/global/product-center/instruments-meters/electricity-meter/din-rail-meter/dtsu666/manual/DTSU666%20DSSU666%20User%20Manual.pdf"}
def text(n):return (S/n).read_text()
def src(n,url):
 b=(S/n).read_bytes();assert b
 if not n.endswith(".pdf"):assert not re.search(r"(?im)^\s*(?://\s*)?(?:sponsor|sponsorship):\s*true|^\s*//.*NOT covered by the MIT License",b.decode()),n
 return {"url":url,"sha256":hashlib.sha256(b).hexdigest()}
def vendor_rows(n,a,typ):
 s=text(n+".txt");hits=[i+1 for i,l in enumerate(s.splitlines()) if re.search(r"\b"+f"{a:04X}"+r"[hH]\b",l,re.I) and re.search(r"\b"+typ+r"\b",l,re.I)]
 assert hits,(n,a,typ)
 return hits
def assgn(k,pv):
 sign=-1 if pv else 1
 if k=="active_power":return "Power",.1*sign
 if k=="energy":return "Export" if pv else "Import",1
 if k=="return_energy":return "Import" if pv else "Export",1
 if k.startswith("phase_power"):return "PowerL"+k[-1],.1*sign
 if k.startswith("phase_current"):return "CurrentL"+k[-1],.001*sign
 if k.startswith("phase_voltage"):return "VoltageL"+k[-1],.1
 raise ValueError(k)
R={}
for fp in sorted(H.glob("T*.json")):
 d=json.loads(fp.read_text());tid=d["task_id"]; name=d["source_items"][0]["source"].split("/")[-1]; y=name+".yaml"; s=text(y)
 e={"sources":[src(y,d["source_items"][0]["link"]),src("register.go",E+"util/modbus/register.go"),src("LICENSE",E+"LICENSE"),src("exclusions.md",E+"LICENSES/exclusions.md")],"vendor_documents":[],"read_fields":[],"corrections":[]}
 mb={"T047":"carlogavazzi-em24","T048":"carlogavazzi-em24_e1","T050":"carlogavazzi-ex3x0","T051":"dtsu666"}.get(tid)
 docs={"T047":["cg24"],"T048":["cg24e"],"T049":["cg100","cg100old"],"T050":["cg300","cg500"],"T051":["chint"],"T052":[]}[tid]
 if mb:
  sources={"go.mod":E+"go.mod","evcc-mbmd.go":E+"meter/mbmd.go",mb+".go":M+"meters/rs485/"+mb+".go","mbmd-transform.go":M+"meters/rs485/transform.go","mbmd-number.go":M+"encoding/number.go","mbmd-measurements.go":M+"meters/measurements.go","mbmd-LICENSE":M+"LICENSE"}
  e["sources"] += [src(n,u) for n,u in sources.items()]
  m=text(mb+".go");assert "af19f17edbe0" in text("go.mod") and "unscaled / scaler" in text("mbmd-transform.go")
  assert "power: -Power" in s
  e["vendor_documents"]=[src(v+".pdf",V[v]) for v in docs]
  if tid=="T051":
    assert "ReadHoldingReg" in m and "RTUIeee754ToFloat64" in m
  else:
    assert "ReadInputReg" in m and "RTUInt32ToFloat64Swapped" in m
    assert all(re.search(r"word order is LSW\s*->\s*MSW",text(n+".txt")) for n in docs)
    assert "RTUInt32ToFloat64Swapped" in text("mbmd-transform.go") and "Int32LswFirst" in text("mbmd-number.go")
 elif tid=="T049":
  e["vendor_documents"]=[src(v+".pdf",V[v]) for v in docs]
  assert all(re.search(r"word order is LSW\s*->\s*MSW",text(n+".txt")) and "7FFFFFFFh" in text(n+".txt") for n in docs)
  assert "decode: int32" in s and "scale: {{ if eq .usage \"pv\" }}-{{ end }}0.1" in s
  e["corrections"].append("Manufacturer production series 100 INT32 low-word-first; pinned YAML int32 BIG overridden with CDAB; 0x7fffffff reject. Older engineering sample MSW-first excluded.")
 if tid=="T047":
  assert "Import:    0x42" in m and "# returnenergy: Export" in s and "# energy: Export" in s
  v=text("cg24.txt"); assert re.search(r"003Eh\s+2\s+kWh\(\+\) TOT",v,re.I) and re.search(r"0042h\s+2\s+kWh\(\+\) PAR",v,re.I)
  e["corrections"].append("Vendor 003E total import corrected from mbmd 0042 partial counter; upstream omitted export scope preserved.")
 if tid in ("T047","T048","T050"):
  assert all(re.search(r"overflow indication",text(n+".txt"),re.I) for n in docs)
 for p in d["profiles"]:
  use=p["source_usage"];pv=use=="pv"
  for f in p["fields"]:
   k=f["key"];a=f["register"];fc=f["function_code"];sc=f["scale"];r={"profile":p["profile"],"key":k,"address":a,"scale":sc,"function_code":fc,"data_type":f["data_type"],"word_order":f["word_order"]}
   if mb:
    mn,expected=assgn(k,pv)
    if tid=="T051":
      # Phase currents not inverted for PV in the pinned DTSU template.
      if k.startswith("phase_current"):expected=.001
      assert f["data_type"]=="float32" and fc==3 and f["word_order"]=="BIG" and "? (" in f["command"]["EquationListStr"]
    else:
      if k in ("energy","return_energy"):expected=.1
      assert f["data_type"]=="int32" and fc==4 and f["word_order"]=="CDAB" and f["invalid_raw_values"]
    assert sc==expected,(tid,r,expected); hit=re.search(r"\b"+mn+r":\s*(0x[0-9a-fA-F]+),",m);assert hit
    old=int(hit[1],16)
    assert old==a or (tid=="T047" and mn=="Import" and old==0x42 and a==0x3e)
    r["pinned_mbmd_opcode"]=old;r["mbmd_line"]=m[:hit.start()].count("\n")+1
    r["vendor_rows"]={n:vendor_rows(n,a,"float" if tid=="T051" else "INT32") for n in docs}
   elif tid=="T049":
    assert fc==4 and f["data_type"]=="int32" and f["word_order"]=="CDAB" and f["invalid_raw_values"]==[2147483647]
    assert a==(4 if k=="active_power" else (0x20 if pv else 0x10)) and sc==(-.1 if pv and k=="active_power" else .1)
    assert re.search(r"address:\s*0x"+format(a,"x")+r"\b",s)
    r["vendor_rows"]={n:vendor_rows(n,a,"INT32") for n in docs}
   else:
    sl=s.splitlines();hits=[i+1 for i,l in enumerate(sl) if re.search(r"address:\s*"+str(a)+r"\b",l) and "type: input" in "\n".join(sl[max(i-2,0):i+2]) and "decode: "+f["source_encoding"] in "\n".join(sl[i:i+4])]
    assert hits and fc==4 and f["word_order"]=="BIG"
    if sc!=1:assert any("scale: "+str(sc) in "\n".join(sl[i-1:i+6]) for i in hits)
    r["pinned_yaml_lines"]=hits
   assert f["quantity"]==(1 if f["data_type"] in ("int16","uint16") else 2) and fc in (3,4)
   e["read_fields"].append(r)
 R[tid]=e
(H/"source-evidence.json").write_text(json.dumps(R,ensure_ascii=False,indent=2)+"\n")
print(len(R),"templates",sum(len(v["read_fields"]) for v in R.values()),"read-only field mappings")
