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
P001="cb80cab0f874824e4af2f2d309614c023914072f"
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
from urllib.parse import urlencode
P021="a60e711f3d3e7735ab21adb0eef10bc37c0e4d4e"
def guarded(f, invalid, condition):
    f["invalid_raw_values"]=invalid;key=f["key"]
    f["command"]["EquationListStr"]=f"({condition}) ? ({key} * ({f['scale']:g})) : 'invalid'"
    return f
def mfield(k,u,n):return {"key":k,"unit":u,"note":n,"direction":"read"}
n="Reuse approved P021 1.0.1 exact licensed source. Fixed owner-authorized LAN port 8080, specific read-only RPC POST GetData, no scanning, default-free CIDR. Optional Digest only for authorized device credentials; raw battery polarity unresolved per source."
ps=[]
for u,ks in [("grid",[("grid_power_w","W"),("ac_input_power_w","W"),("ac_output_power_w","W"),("ac_input_energy_kwh","kWh")]),("battery",[("battery_power_raw_w","W"),("soc_percent","%"),("battery_discharge_energy_kwh","kWh")])]:
 ps.append({"profile":u,"source_usage":u,"transport":"existing_connector","notes":n,"fields":[mfield(k,un,"Existing P021 exact output; raw polarity unless explicitly verified.") for k,un in ks],"plugin_dependency":"thingspanel-connector-indevolt-local","plugin_dependency_source":P021,"voucher_example":{"host":"192.0.2.10","port":8080,"profile":u,"auth_mode":"none","interval_seconds":10,"timeout_seconds":10}})
output("T101","indevolt-hybrid","Indevolt","SolidFlex/PowerFlex 1200, 2000, 3000 Hybrid",ps,n,["PV 1501/1505 not supported by approved P021; omitted, not implemented. Exact firmware/model CT/grid points and polarity require site confirmation. No writes, controls or cloud."],[vendor("Official manufacturer HTTP API","https://docs.indevolt.com/docs/hardware/open-data/http-api/"),vendor("Approved existing P021 parser",f"https://github.com/ThingsPanel/thingspanel-connector-indevolt-local/blob/{P021}/frame.go")])
n="PRO380-MOD manual V2.18 appendix 3 and pinned mbmd BSD facts: RTU 9600 8E1, unit1, FC03 IEEE float ABCD. Manual labels active power register kW while mbmd applies 0.001; no normalized W claim until exact firmware compared. Preserve raw values with blank unit; not for automation/billing."
ps=[]
for u in ("grid","pv","charge"):
 s=-1 if u=="pv" else 1
 fs=[md("total_power_raw",0x5012,"float32","",s,note="Raw direction-adjusted reading, unit unresolved.")]
 fs += [md(f"phase_power_raw_{i+1}",0x5014+2*i,"float32","",s,note="Raw direction-adjusted reading, unit unresolved.") for i in range(3)]
 fs += [md("energy_forward",0x6018 if s==-1 else 0x600c,"float32","kWh"),md("energy_reverse",0x600c if s==-1 else 0x6018,"float32","kWh")]
 fs += group("phase_current",[0x500c,0x500e,0x5010],"float32","A",s)+group("phase_voltage",[0x5002,0x5004,0x5006],"float32","V")
 ps.append(profile(u,[finite_guard(f) for f in fs],"rs485",n))
output("T102","inepro","inepro","PRO380-MOD",ps,n,["No normalized active power until manual/runtime conflict resolved. No billing/controls, verify serial configuration and exact variant."],[vendor("Manufacturer manual V2.18 (authorized public mirror), pp26–28","https://www.tme.eu/Document/dfec6d5766a06b2c7152940922ab427b/PRO380-user-manual-V2.18-1.pdf")],mbmd_file="inepro")
n="Only manufacturer V05.04 INTILION scalebloc energy, FC04 TCP unit1. Official table 6010/6011/6012 active phase powers; pinned evcc 6010/6012/6014 would mislabel phase and apparent power. Follow vendor version, no other firmware assumption. Separate phase samples, no asynchronous sum."
g=group("grid_phase_power",[6010,6011,6012],"int16","W",100,4)+group("phase_current",[6006,6007,6008],"int16","A",.1,4)+group("phase_voltage",[6000,6001,6002],"uint16","V",.1,4)
soc=guarded(md("battery_soc_pct",5002,"uint16","%",.1,4),[1001,65535],"battery_soc_pct >= 0 && battery_soc_pct <= 1000")
b=[md("battery_power",5040,"int16","W",100,4,note="Vendor V05.04 negative charging."),soc]
output("T103","intilion-scalebloc","INTILION","scalebloc energy V05.04",[profile("grid",g,"tcpip",n),profile("battery",b,"tcpip",n)],n,["No aggregate total, no writes, no setpoints. Stock direct FC04 unavailable and only isolated validated read-only gateway. Confirm exact version."],[vendor("Official INTILION Modbus V05.04, system info and meter table (web PDF)","https://intilion.com/documents/general/downloads/Modbus_Interface_scalebloc.pdf")])
n="ioBroker REST-API adapter official JSON /v1/state/{stateId} (NOT /plain). Exact source GET can perform writes with value/toggle query parameters: use only fixed owner-approved encoded exact state ID, no query, account read-only ACL and route allowlist. HTTPS verified with authorized read-only account. Each numeric state separately mapped and semantic units checked at site; no aggregation, command or status-state translation."
ps=[]
for u,k,unit in [("grid-power","active_power_w","W"),("pv-power","active_power_w","W"),("charge-power","active_power_w","W"),("battery-power","battery_power_raw_w","W"),("battery-soc","soc_percent","%"),("meter-energy","energy_kwh","kWh")]:
 f=httpfield(k,"/val",unit,note="Owner-specified state ID; verify exact unit/polarity and ACL. No guessed device identity.")
 q=http(u,[f],"/v1/state/replace-with-approved-state-id",n,{"timestamp_path":"/ts","timestamp_mode":"unix_ms","auth":{"type":"basic","username":"replace-readonly-user","password":"replace-readonly-password"}})
 q["poll_config"]["endpoint"]="https://192.0.2.10/v1/state/replace-with-approved-state-id"
 ps.append(q)
output("T104","iobroker","ioBroker","REST-API numeric states",ps,n,["Web-extension prefix /rest-api only when explicitly verified; single-state standalone default. No /plain parser, no charger enable/start/current/writes/ABC status, no goal-driven automatic control. Owner state unit, auth, stale age, fixed read-only path need validation."],[vendor("Official adapter exact swagger source","https://github.com/ioBroker/ioBroker.rest-api/blob/c7c28577330eec0d1a62ddf9232a1df82fa77241/src/lib/api/swagger/swagger.yaml"),vendor("Official exact GET handler","https://github.com/ioBroker/ioBroker.rest-api/blob/c7c28577330eec0d1a62ddf9232a1df82fa77241/src/lib/api/controllers/state.ts")],excluded=[{"source":"charger/iobroker","reason":"only numeric meter telemetry, no control or charging-status writes"}])
n="IOmeter manufacturer documented flat JSON GET /v1/json (EcoTracker format), avoids dynamic OBIS array. Positive grid import/negative feed-in, Wh -> kWh; no phase keys because vendor fills absent phases with 0. Device agePower reported numeric but stock P001 does NOT enforce age; production blocked until stale gate."
fs=[httpfield("grid_power_w","/power","W"),httpfield("import_energy_kwh","/energyCounterIn","kWh",.001),httpfield("export_energy_kwh","/energyCounterOut","kWh",.001,False),httpfield("power_age_ms","/agePower","ms",note="Device age indicator only; not enforced by stock runtime.")]
output("T105","iometer","IOmeter","Local API", [http("grid",fs,"/v1/json",n)],n,["No raw OBIS array indexes, no phase zero substitution, no cloud/push/discovery; no actual sample age or phase verification."],[vendor("Official IOmeter LAN integration guide","https://iometer.de/pages/integration-guide-lan")])
n="Official IoTaWatt query format JSON with header=yes object wrapper. One operator-approved named series per model, bounded relative 10-second interval with group=all, fixed GET exact encoded query, no arbitrary expressions/controls. Returned mean power is interval average, not instantaneous; no 10-year rolling energy as cumulative counter."
ps=[]
for u in ("grid","pv","charge"):
 qs=urlencode({"select":"[replaceSeries.watts]","begin":"s-10s","end":"s","group":"all","format":"json","header":"yes","missing":"null","limit":"1"})
 p=http(u,[httpfield("average_power_w","/data/0/0","W",note="Bounded ten-second average; series selected by configured exact label.")],"/query?"+qs,n,{"success_path":"/labels/0","success_value":"replaceSeries"})
 ps.append(p)
output("T106","iotawatt","IoTaWatt","Energy Monitor",ps,n,["Single series per model; 3-phase total, energy, amps, volts skipped pending actual site name/units and same-window validation. P001 checks first returned label against configured exact series, not row count/age; require production gate. Null/nonfinite/empty data rejected, bounded queries only."],[vendor("Official Query API docs","https://docs.iotawatt.com/en/master/query.html")])
def save(t,p,c): (HERE/"fixtures"/f"{t}-{p}.json").write_text(json.dumps(c,indent=2)+"\n")
for p in json.loads((HERE/"T104-iobroker.json").read_text())["profiles"]:
 k=p["fields"][0]["key"]; stamp=1780000000000
 v=12.25 if k in ("energy_kwh","soc_percent") else -250
 pn=p["profile"]
 save("T104",pn,{"normal":{"payload":{"val":v,"ts":stamp,"ack":True},"expected":{k:v}},"zero":{"payload":{"val":0,"ts":stamp,"ack":True},"expected":{k:0}},"missing":{"payload":{"ts":stamp},"reject":True},"wrong":{"payload":{"val":"fault","ts":stamp},"reject":True}})
save("T105","grid",{"normal":{"payload":{"power":-123,"energyCounterIn":123456,"energyCounterOut":12000,"agePower":850},"expected":{"grid_power_w":-123,"import_energy_kwh":123.456,"export_energy_kwh":12,"power_age_ms":850}},"zero":{"payload":{"power":0,"energyCounterIn":0,"agePower":5},"expected":{"grid_power_w":0,"import_energy_kwh":0,"power_age_ms":5}},"missing":{"payload":{"power":0,"agePower":5},"reject":True}})
for u in ("grid","pv","charge"):
 save("T106",u,{"normal":{"payload":{"range":[100,110],"labels":["replaceSeries"],"data":[[-100.5]]},"expected":{"average_power_w":-100.5}},"zero":{"payload":{"range":[100,110],"labels":["replaceSeries"],"data":[[0]]},"expected":{"average_power_w":0}},"missing":{"payload":{"range":[100,110],"labels":["replaceSeries"],"data":[]},"reject":True},"null":{"payload":{"range":[100,110],"labels":["replaceSeries"],"data":[[None]]},"reject":True},"wrong_label":{"payload":{"range":[100,110],"labels":["otherSeries"],"data":[[5]]},"reject":True}})
