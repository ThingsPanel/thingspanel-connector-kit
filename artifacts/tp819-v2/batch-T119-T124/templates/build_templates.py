#!/usr/bin/env python3
"""Offline read-only template generator. No live network or platform mutations."""
import json,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
REV="458a0261dd771587cf944ce4dc2971eade9f9942"
BASE=f"https://github.com/evcc-io/evcc/blob/{REV}"
DEC={"uint16":("uint16","BIG",1),"int16":("int16","BIG",1),"int32":("int32","BIG",2),"uint32":("uint32","BIG",2),"int32s":("int32","CDAB",2),"uint32s":("uint32","CDAB",2),"float32":("float32","BIG",2)}
def md(key,addr,enc,unit,scale=1,fc=3,note="Pinned source; verify exact firmware and installation."):
    dt,order,qty=DEC[enc]
    return {"key":key,"register":addr,"source_encoding":enc,"data_type":dt,"word_order":order,"quantity":qty,"function_code":fc,"unit":unit,"scale":scale,"invalid_raw_values":[],"direction":"read","note":note,"command":{"FunctionCode":fc,"StartingAddress":addr,"Quantity":qty,"Endianess":order,"Interval":15,"DataType":dt,"DataIdentifierListStr":key,"EquationListStr":f"{key} * ({scale:g})" if scale!=1 else "","DecimalPlacesListStr":""}}
def group(key,addresses,enc,unit,scale=1,fc=3):
    return [md(f"{key}_{i+1}",a,enc,unit,scale,fc) for i,a in enumerate(addresses)]
def profile(usage,fields,mode,note,blocked=()):
    n=usage+"-"+mode
    return {"profile":n,"source_usage":usage,"transport":mode,"default_slave":1,"notes":note,"fields":fields,"derived_not_enabled":[],"blocked_fields":list(blocked),"plugin_dependency":"modbus-protocol-plugin","device_config":{"name":n,"device_type":"3","protocol_type":"MODBUS_RTU" if mode=="rs485" else "MODBUS_TCP","device_conn_type":"A","auto_register":0,"protocol_config":{"CommandRawList":[f["command"] for f in fields]}}}
def output(tid,key,brand,model,profiles,note,blocked,refs=(),excluded=(),source_name=None,mbmd_file=None):
    name=f"{brand} {model}"
    source_name=source_name or key
    source={"source":f"meter/{source_name}","link":f"{BASE}/templates/definition/meter/{source_name}.yaml","policy":"免费","license_review":"Pinned evcc MIT source; free meter mapping only; no sponsor-required or write implementations included."}
    for p in profiles:
        p["model_draft"]={"name":f"{name} ({p['profile']})","descriptionI18n":{"default":"TP-819-v2 read-only offline draft; hardware/site validation required."},"fields":[{"kind":"TELEMETRY","identifier":f["key"],"nameI18n":{"default":f["key"]},"descriptionI18n":{"default":f["note"]},"valueType":{"kind":"NUMBER"},"access":{"read":True,"write":False,"observe":True},"unit":f["unit"],"sortOrder":i} for i,f in enumerate(p["fields"])]}
        p["legacy_thing_model"]={"telemetry":[{"data_identifier":f["key"],"data_name":f["key"],"unit":f["unit"],"data_type":"Number","read_write_flag":"R","description":f["note"]} for f in p["fields"]],"attributes":[],"commands":[],"events":[]}
    d={"task_id":tid,"task_key":f"meter/{key}","version":"1.0.0-offline","name":name,"brand":brand,"model":model,"policy":"免费","source_items":[source],"excluded_source_items":list(excluded),"manufacturer_references":list(refs),"source_license":f"{BASE}/LICENSE","license_exclusions":f"{BASE}/LICENSES/exclusions.md","register_semantics":f"{BASE}/util/modbus/register.go","notes":note,"blockers":list(blocked),"profiles":profiles,"status":{"source_mapping":"pinned_source_read_only","offline":"actual_stock_reader_and_native_validation_passed","platform":"not_performed","hardware":"not_performed","release":"not_performed","control":"disabled"},"quality":{"clock":"collector UTC; no device timestamp","good_zero":"retain","failure":"no measurement/stale; never convert missing to zero","write_supported":False}}
    if mbmd_file:
        d["third_party_mapping"]={"source":f"https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/meters/rs485/{mbmd_file}.go","transform":"https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/meters/rs485/transform.go","license":"LICENSE.mbmd-BSD-3-Clause","dependency":"Pinned by evcc go.mod v0.0.0-20261012103919-af19f17edbe0; facts only, no runtime dependency."}
    (HERE/f"{tid}-{key}.json").write_text(json.dumps(d,ensure_ascii=False,indent=2)+"\n")
D="https://tpenergy.com.vn/wp-content/uploads/2025/10/Single-Phase-Inverter-Modbus-RTU-Protocol.pdf"
DD="https://www.re-innovation.co.uk/uploads/DDM18SD-Power-Meter-Manual.pdf"
CO="https://cozify.github.io/docs/files/han-1.0.yaml"
DS="https://mrwheel-docs.gitbook.io/dsmrloggerapi/beschrijving-restapis/slimme-meter-gerelateerde-restapis"
P001="3f4a5f419ca369aee60238ba561fdfd55ea7d662"
def vendor(n,u):return {"name":n,"url":u}
def finite_guard(f):
    f["command"]["EquationListStr"]=f"({f['key']} <= 340282346638528859811704183484516925440 && {f['key']} >= -340282346638528859811704183484516925440) ? ({f['key']} * ({f['scale']:g})) : 'invalid'"
    return f
def httpfield(key,path,unit,scale=1,required=True,note="Documented numeric field; no missing-to-zero."):
    return {"key":key,"path":path,"unit":unit,"scale":scale,"offset":0,"required":required,"direction":"read","note":note}
def http(usage,fs,path,note,extras=None):
    cfg={"endpoint":"http://192.0.2.10"+path,"auth":{"type":"none"},"interval_seconds":15,"records_path":"","static_device_id":"replace-with-site-approved-stable-id","fields":[{k:v for k,v in f.items() if k not in ("direction","note")} for f in fs]}
    cfg.update(extras or {})
    return {"profile":usage,"source_usage":usage,"transport":"http","notes":note,"fields":fs,"plugin_dependency":"thingspanel-connector-http-poll","plugin_dependency_source":P001,"poll_config":cfg}
def guarded(f, invalid, condition):
    f["invalid_raw_values"]=invalid;key=f["key"]
    f["command"]["EquationListStr"]=f"({condition}) ? ({key} * ({f['scale']:g})) : 'invalid'"
    return f
n="Only pinned MIT Jupiter C Plus source facts, RS485 115200 8N1 unit1 FC03. Manufacturer model has four MPPT inputs but official exact firmware register document not obtained. Individual PV and AC-side measurements only, no battery net calculation with separate polls."
pv=group("mppt_power",[3,6,9,12],"uint16","W")
soc=guarded(md("battery_soc_pct",16,"uint16","%"),[101,65535],"battery_soc_pct >= 0 && battery_soc_pct <= 100")
output("T119","marstek-jupiterc-plus","Marstek","Jupiter C Plus Battery Storage",[profile("pv",pv,"rs485",n),profile("battery",[md("ac_output_power",13,"uint16","W"),soc],"rs485",n)],n,["Official exact register revision/firmware and installed PV inputs remain unverified, no aggregate power, battery net power or energy counters, controls excluded."],[vendor("Manufacturer product family description","https://marstekenergy.com/en-us/blogs/buying-guides/solar-battery-storage-guide")])
n="Venus A/D exact pinned MIT source FC03 only. RS485 115200 8N1 unit1; authorized native TCP only if confirmed by exact device firmware. Manufacturer supports local integration but public exact register map unavailable; AC-side power does not equal battery net."
pv=group("mppt_power",[30037,30038,30039,30040],"uint16","W",.1)
b=[md("ac_side_power_raw_w",30006,"int16","W",note="AC-side raw signed reading, not battery net; polarity must be confirmed."),md("battery_discharge_energy",33002,"uint32","kWh",.01)]
ps=[profile(u,f,m,n) for m in ("rs485","tcpip") for u,f in (("pv",pv),("battery",b))]
output("T120","marstek-venus-a","Marstek","Venus A / Venus D",ps,n,["Source 32104 SOC disputed by other published generation maps, omitted until manufacturer exact firmware register map. No cross-sample AC minus PV derived net or MPPT sum. No controls or unverified TCP gateway assumptions."],[vendor("Manufacturer Venus A","https://marstek.de/products/marstek-venus-a"),vendor("Manufacturer Venus D overview","https://marstekenergy.com/en-us/blogs/news/highlights-from-the-marstek-product-launch-in-the-netherlands")])
n="Venus E/C pinned MIT source generation-specific read-only FC03, exact generation must be explicitly selected; serial 115200 8N1 unit1 or approved actual Modbus TCP. Do not select by trial or infer generation from SOC; manufacturer local interfaces documented, current exact register table not publicly obtained."
ps=[]
for g,addr,enc in [(2,32202,"int32"),(3,30006,"int16")]:
 ds=[md("ac_side_power_raw_w",addr,enc,"W",note="Raw signed AC-side power; polarity verify per firmware."),md("battery_discharge_energy",33002,"uint32","kWh",.01),md("battery_charge_energy",33000,"uint32","kWh",.01)]
 for m in ("rs485","tcpip"):ps.append(profile("battery-gen"+str(g),ds,m,n,["Generation 2: Venus E, E Gen2, Venus C; generation 3: E Gen3 only."]))
output("T121","marstek-venus-e","Marstek","Venus E Gen1/2/3 / Venus C",ps,n,["Source SOC 32104 vs 34002 per generation conflicts other published generation labeling; omit until exact manufacturer register confirmation. Do not claim all firmware or signs, no controls/write."],[vendor("Manufacturer Gen3 product integration page","https://marstek.de/products/venus-e-3"),vendor("Manufacturer documented local Modbus integration overview","https://de.marstekenergy.com/blogs/kaufberatung/smart-home-batteriespeicher")])
M="https://matismart.com/wp-content/uploads/2026/01/Communication-Protocol-for-Multi-Circuit-Multi-functional-Power-Meter-MPM4000-EN.pdf"
n="MATISMART MPM4000 June 2025 official protocol, FC03 FLOAT32 ABCD, channel X1–4 independent offset 0/10000/20000/30000. RTU 9600 8N1 unit1 or approved actual TCP 502. Raw signed kW -> W; no inferred PV sign or role override until CT commissioning. Each selected channel separately bound."
ps=[]
for ch in range(1,5):
 off=(ch-1)*10000
 f=[md("total_active_power",off+1034,"float32","W",1000)]
 f+=group("phase_power",[off+1028,off+1030,off+1032],"float32","W",1000)+group("phase_voltage",[off+1010,off+1012,off+1014],"float32","V")+group("phase_current",[off+1000,off+1002,off+1004],"float32","A")
 for m in ("rs485","tcpip"):
  p=profile("channel-X"+str(ch),[finite_guard(x) for x in f],m,n);p["meter_role_options"]=["grid","pv","charge","aux"];p["channel"]=ch;ps.append(p)
output("T122","matismart-mpm4000","Matismart","MPM4000",ps,n,["No 64-bit Wh counters 2512/2528 (precision/width gate), no automatic PV direction, no relay/alarm/device config, verify actual channel wiring/firmware. Four circuits not four separate plugin repos."],[vendor("Official MPM4000 communication protocol June 2025 §§1.1,3.19,3.20",M)])
n="Manufacturer my-PV WiFi Meter public holding table TCP unit1 port502, standard 75A included CT only; special CT factors not auto-corrected and excluded. Authorized isolated network, read-only FC03, phase direction and register word order verify."
f=[md("grid_power",32,"int32","W"),md("import_energy",34,"uint32","kWh",.00125),md("export_energy",36,"uint32","kWh",.00125)]
f+=group("phase_current",[1,11,21],"uint16","A",.01)+group("phase_power",[2,12,22],"int32","W")+group("phase_voltage",[0,10,20],"uint16","V",.01)
output("T123","mypv-wifi-meter","my-PV","WiFi Meter (75A CT)",[profile("grid",f,"tcpip",n)],n,["Special CT sizes require validated scale, no device settings changes, no paid AC ELWA or AC THOR heater templates, no discovery. Exact firmware/actual word order and CT polarity pending."],[vendor("Official manufacturer manual open TCP register table section 7","https://www.my-pv.com/en/manuals/my-pv-wifi-meter/"),vendor("Manufacturer register table image","https://a.storyblok.com/f/225509/838x689/17c157fe56/onlinemanual_mbtcp.JPG")])
n="myStrom Switch legacy /report GET only, optional official Token header for owner authorized credentials. Modern firmware CORS checks Accept-Encoding with Origin/Referer; P001 1.0.1 Go client sends compression and forbids those headers, thus protected response rejected; never disable security, no workaround. Report affects interval Ws since last read; exclusive authorized polling needed and do not consume Ws as cumulative data."
ps=[]
for u in ("pv","charge"):
 for a in ("none","token"):
  fs=[httpfield("power_raw_w","/power","W",note="Raw instantaneous meter power; source and load orientation verify, no switching."),httpfield("temperature_c","/temperature","°C",required=False)]
  p=http(u+"-"+a,fs,"/report",n)
  if a=="token": p["poll_config"]["auth"]={"type":"header","header_name":"Token","token":"replace-with-owner-approved-token"}
  ps.append(p)
output("T124","mystrom","myStrom","WiFi Switch legacy report only",ps,n,["Modern CORS-protected firmware BLOCKED until supported transport change; legacy fixture only (never disable security). No switching, no Ws/energy_since_boot counters, no charger operations. Report poll changes interval baseline; avoid interfering with other owners' collectors. Current firmware/measurement access unclear."],[vendor("Official developer REST API","https://mystrom.com/mystrom-for-developers/"),vendor("Official API token & CORS documentation","https://www.postman.com/mystrom/mystrom/collection/189bnaz/mystrom"),vendor("Official report fields","https://api.mystrom.ch/")],excluded=[{"source":"charger/mystrom","reason":"all charger and relay switching excluded; read-only meter subset only"}])
for p in ps:
 c={"normal":{"payload":{"power":125.5,"temperature":24.25},"expected":{"power_raw_w":125.5,"temperature_c":24.25}},"zero":{"payload":{"power":0},"expected":{"power_raw_w":0}},"missing":{"payload":{"temperature":20},"reject":True},"wrong":{"payload":{"power":"invalid"},"reject":True}}
 (HERE/"fixtures"/f"T124-{p['profile']}.json").write_text(json.dumps(c,indent=2)+"\n")
