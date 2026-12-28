#!/usr/bin/env python3
"""Offline source checks; manufacturer source bytes retained separately, no source PDF contents republished."""
import hashlib,json,pathlib,re,sys,yaml
H=pathlib.Path(__file__).resolve().parent;S=pathlib.Path(sys.argv[1])
E="https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/"
M="https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/"
D="https://tpenergy.com.vn/wp-content/uploads/2025/10/Single-Phase-Inverter-Modbus-RTU-Protocol.pdf"
CO="https://cozify.github.io/docs/files/han-1.0.yaml"
DS="https://mrwheel-docs.gitbook.io/dsmrloggerapi/beschrijving-restapis/slimme-meter-gerelateerde-restapis"
R={}
def txt(n):return (S/n).read_text()
def src(n,u):
 b=(S/n).read_bytes();assert b
 if not n.endswith(".pdf"):assert not re.search(r"(?im)^\s*(?://\s*)?(?:sponsor|sponsorship):\s*true|^\s*//.*NOT covered by the MIT License",b.decode()),n
 return {"url":u,"sha256":hashlib.sha256(b).hexdigest()}
co=yaml.safe_load(txt("cozify-openapi.yaml")); assert co["info"]["license"]["name"]=="Apache 2.0" and co["security"]==[{}]
assert co["paths"]["/meter"]["get"]["responses"]["200"]["content"]["application/json"]["schema"]["$ref"]=="#/components/schemas/HanMeterMessage"
assert "/meter/data" not in co["paths"]
com=co["components"]["schemas"]["HanMeterMessage"]["properties"]
ds=txt("dsmr-api-doc.md");v0=re.search(r"/api/v0/sm/actual.*?\n```\n(\{.*?\})\n```",ds,re.S); assert v0
dsv=json.loads(v0[1]); dsrev=txt("dsmrlogger-commit").strip(); assert dsrev=="52f374df4e54bb4685e3c91e36e20e9a23474bfc"
DM=f"https://github.com/mrWheel/DSMRloggerAPI/blob/{dsrev}/"
dr=txt("dsmr-rest.cpp");dj=txt("dsmr-json.cpp")
assert "words[2] == \"v0\"" in dr and "words[4] == \"actual\"" in dr and "sendJsonV0Fields()" in dr and "if (i.present())" in dr and "sendNestedJsonV0Obj(Name.c_str(), typecastValue(i.val()))" in dr
assert "sendNestedJsonV0Obj(const char* cName, float fValue)" in dj and "%.3f" in dj
for fp in sorted(H.glob("T*.json")):
 d=json.loads(fp.read_text());tid=d["task_id"];name=d["task_key"].split("/")[-1];y=name+".yaml";s=txt(y)
 e={"sources":[src(y,d["source_items"][0]["link"]),src("LICENSE",E+"LICENSE"),src("exclusions.md",E+"LICENSES/exclusions.md")],"read_fields":[]}
 if tid=="T053":
  e["sources"]+=[src("cozify-openapi.yaml",CO)];e["scope_notes"]=["Current manufacturer /meter supersedes unlisted upstream /meter/data; stock P001 raw directions; no net or freshness guarantee."]
  assert "/meter/data" in s and ".pi[0] - .pe[0]" in s
 elif tid=="T058":
  e["sources"]+=[src("dsmr-api-doc.md",DS+".md"),src("dsmr-rest.cpp",DM+"src/restAPI.cpp"),src("dsmr-json.cpp",DM+"src/jsonStuff.cpp"),src("dsmr-LICENSE",DM+"LICENSE")];e["scope_notes"]=["Documented stable named v0 map; pinned v1 array requires dynamic selector unsupported by approved P001. No fixed indices or inferred missing zero; raw direction only."]
  assert "/api/v1/sm/actual" in s and "select(.name ==" in s
 elif tid=="T054":
  files={"go.mod":E+"go.mod","evcc-mbmd.go":E+"meter/mbmd.go","ddm18sd.go":M+"meters/rs485/ddm18sd.go","mbmd-transform.go":M+"meters/rs485/transform.go","mbmd-number.go":M+"encoding/number.go","mbmd-measurements.go":M+"meters/measurements.go","mbmd-LICENSE":M+"LICENSE","ddm-manual.pdf":"https://www.re-innovation.co.uk/uploads/DDM18SD-Power-Meter-Manual.pdf"}
  e["sources"]+=[src(n,u) for n,u in files.items()]
  assert "model: ddm" in s and "power: Power" in s and "energy: Sum" in s and "af19f17edbe0" in txt("go.mod")
  m=txt("ddm18sd.go"); assert "ReadInputReg" in m and "RTUIeee754ToFloat64" in m
  e["scope_notes"]=["Manually inspected manufacturer manual scan PDF page 9 (printed p8): FC04 IEEE754 addresses 0x0012, 0x0100; instantaneous unit in table ambiguous kWh so raw only, total energy kWh."]
 else:
  e["sources"] += [src("register.go",E+"util/modbus/register.go"),src("deye-single-phase.pdf",D)]
  t=txt("deye-single-phase.txt")
  assert "0x03" in t and "Single-Phase Inverter Modbus RTU Protocol" in t
  e["scope_notes"]=["Pinned MIT point facts; corroborating vendor-authored single-phase protocol mirror, exact brand/model/firmware entitlement and hardware unverified."]
  if tid=="T055":e["reuse_approved_plugin"]="https://github.com/ThingsPanel/thingspanel-connector-solarman-v5-local/blob/b5ce1e994d757c8abf195a0efc80384bff3e02fa/README.md"
  if tid=="T056": assert "address: 78" in s and "address: 80" in s and "scale: 6553.6" in s;e["scope_notes"].append("Noncontiguous split import counter 78/80 and asynchronous PV sum omitted.")
 for pf in d["profiles"]:
  for f in pf["fields"]:
   k=f["key"]
   if tid=="T053":
    cfg=pf["poll_config"];assert cfg["endpoint"].endswith("/meter") and cfg["auth"]["type"]=="none" and cfg["timestamp_path"]=="/ts" and cfg["timestamp_mode"]=="unix_ms" and cfg["success_value"]=="HAN_METER_MESSAGE" and pf["plugin_dependency_source"]=="cb80cab0f874824e4af2f2d309614c023914072f"
    path=f["path"];base=path.split("/")[1]; prop=com[base]
    if prop["type"]=="array":assert prop["items"]["type"]=="number" and int(path.split("/")[2])<(4 if base in ("pi","pe") else 3)
    else:assert prop["type"]=="number"
    unit={"pi":"W","pe":"W","ic":"kWh","ec":"kWh","i":"A","u":"V"}[base];assert f["scale"]==1 and f["unit"]==unit
    row={"schema":"HanMeterMessage","path":path,"unit":unit,"scale":1}
   elif tid=="T058":
    cfg=pf["poll_config"];assert cfg["endpoint"].endswith("/api/v0/sm/actual") and cfg["auth"]["type"]=="none" and "timestamp_path" not in cfg
    path=f["path"]; key=path[1:];assert key in dsv and type(dsv[key]) in (int,float)
    unit="W" if key.startswith("power_") else "A" if key.startswith("current_") else "V"
    assert f["unit"]==unit and f["scale"]==(1000 if unit=="W" else 1)
    assert re.search(r"\"name\": \""+key+r"\".*?\"unit\": \""+("kW" if unit=="W" else unit)+r"\"",ds)
    row={"path":path,"unit":unit,"scale":f["scale"],"source_doc_lines":[i+1 for i,l in enumerate(ds.splitlines()) if "\""+key+"\"" in l]}
   elif tid=="T054":
    a=f["register"]; mn="Power" if k=="active_power_raw" else "Sum";hit=re.search(r"\b"+mn+r":\s*(0x[0-9a-fA-F]+),",m); assert hit and int(hit[1],16)==a
    assert f["function_code"]==4 and f["data_type"]=="float32" and f["quantity"]==2 and f["word_order"]=="BIG" and f["scale"]==1 and f["unit"]==("" if mn=="Power" else "kWh")
    row={"address":a,"mbmd_line":m[:hit.start()].count("\n")+1,"data_type":"float32","manual_pdf_page":9,"unit":f["unit"]}
   else:
    a=f["register"]; enc=f["source_encoding"]; sc=f["scale"];sl=s.splitlines()
    hits=[i+1 for i,l in enumerate(sl) if re.search(r"address:\s*"+str(a)+r"\b",l) and "type: holding" in "\n".join(sl[i:i+4]) and "decode: "+enc in "\n".join(sl[i:i+4])]
    assert hits and f["function_code"]==3 and f["quantity"]==(2 if enc=="uint32s" else 1) and f["word_order"]==("CDAB" if enc=="uint32s" else "BIG")
    if sc!=1:assert any("scale: "+str(sc) in "\n".join(sl[i-1:i+6]) for i in hits)
    # Locate vendor table address rows; manual semantic/units reviewed separately as exact markers.
    vlines=t.splitlines();vhits=[i+1 for i,l in enumerate(vlines) if re.match(r"\s*"+f"{a:03d}"+r"\b",l)]
    assert vhits,(tid,a)
    row={"address":a,"pinned_yaml_lines":hits,"vendor_pdf_text_rows":vhits,"data_type":f["data_type"],"word_order":f["word_order"],"scale":sc}
   e["read_fields"].append(dict(row,profile=pf["profile"],key=k))
 R[tid]=e
(H/"source-evidence.json").write_text(json.dumps(R,ensure_ascii=False,indent=2)+"\n")
print(len(R),"templates",sum(len(v["read_fields"]) for v in R.values()),"read-only field mappings")
