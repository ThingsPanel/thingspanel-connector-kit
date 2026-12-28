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
U="https://youless.nl/downloads.html?cid=526&file=files%2Fdownloads%2Fyouless-ls120-handleiding-1.52.pdf"
Z="https://github.com/Zendure/zenSDK/blob/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8"
def sumfield(key,paths):
 f=httpfield(key,"","kWh");f.pop("path");f["sum_paths"]=["/"+x for x in paths];return f
n="Youless LS120 firmware 1.6.0+, official manual 1.52 §Data interface. /e root array exactly one record. Grid requires active P1; PV requires physical S0 generation meter. Static site-approved IDs distinct and meter-specific. Preserve source tm/ts0 UTC Unix seconds; site must reject stale samples; no secrets, only already authorized isolated local read."
g=[httpfield("grid_net_power_raw_w","/pwr","W"),sumfield("grid_import_energy_kwh",["p1","p2"]),sumfield("grid_export_energy_kwh",["n1","n2"])]
p=[httpfield("pv_s0_power_w","/ps0","W"),httpfield("pv_s0_energy_kwh","/cs0","kWh")]
def ts_profile(u,fs,ts):
 return http(u,fs,"/e",n,{"timestamp_path":"/"+ts,"timestamp_mode":"unix","static_device_id":"replace-with-site-approved-"+u+"-id"})
output("T216","youless","Youless","LS120 V1.6+ P1/S0", [ts_profile("grid",g,"tm"),ts_profile("pv",p,"ts0")],n,["Source minimum 1.5.0 but official full interface only 1.6.0+. /f phase fields absent reliable source timestamp and may use zero when unsupported; withheld. P001 preserves timestamps but no freshness or range gate; downstream must require current timestamps and valid topology, reject stale data, do not assume zero means availability. No historical replay, writes or billing."],[vendor("Official LS120 manual 1.52 pp29–30",U)])
n="Zendure SmartMeter3CT official zenSDK lists model supported via GET /properties/report. Pinned MIT source gives flat total_power; vendor property table does not separately specify 3CT total_power unit/orientation. Raw signed numeric source only; unit W conditional on actual measurement confirmation. Never assume import/export sign or normalize across models."
output("T218","zendure-3ct","Zendure","SmartMeter3CT conditional local", [http("grid",[httpfield("grid_total_power_raw","/total_power","",note="Raw numeric, no confirmed unit/flow direction; require firmware evidence before use.")],"/properties/report",n)],n,["Reuse P069/P001, no new plugin. No mDNS scanning, no app/config steps, no control. EN18031 disables HTTP by default; use only already owner-authorized enabled local API, fail closed otherwise. Exact firmware/total_power units and direction must be verified. Collector receipt time only, device freshness unsupported."],[vendor("Official zenSDK supported models, API and default-disabled HTTP",Z+"/README.md")])
n="Zendure SolarFlow 800 Pro, official zenSDK documents latest supported product, GET /properties/report, RO solarInputPower measured W; source exact nested properties.solarInputPower. Local API must already be legitimately enabled by owner, with approved LAN isolation; no modifying HEMS policy."
output("T219","zendure-solarflow-pro","Zendure","SolarFlow 800 Pro PV only", [http("pv",[httpfield("pv_input_power_w","/properties/solarInputPower","W")],"/properties/report",n)],n,["Reuse P069/P001. No control, nameplate, BMS/SOC, cloud or MQTT setup. Exact firmware schema required; reject missing fields, no fallback. No timestamp in source, collection time only; stale/replay and nonnegative range require downstream validation."],[vendor("Official zenSDK supported models and GET API",Z+"/README.md"),vendor("Official RO property semantics",Z+"/docs/en_properties.md")])
# Preserve timestamp policy and numeric force via explicit scale=1 even if unit unknown.
p=HERE/"T216-youless.json";j=json.loads(p.read_text());j["quality"]["clock"]="device UTC seconds tm/ts0; collector freshness enforcement pending";p.write_text(json.dumps(j,ensure_ascii=False,indent=2)+"\n")
def fixture(t,u,cases):
 (HERE/"fixtures"/f"{t}-{u}.json").write_text(json.dumps(cases,indent=2)+"\n")
def c(p,e=None,r=False):return {"payload":p,"expected":e or {},"reject":r}
stamp=1798416000
fixture("T216","grid",{"normal":c([{"pwr":-420,"p1":1.25,"p2":2.75,"n1":.5,"n2":.5,"tm":stamp}],{"grid_net_power_raw_w":-420,"grid_import_energy_kwh":4,"grid_export_energy_kwh":1}),"zero":c([{"pwr":0,"p1":0,"p2":0,"n1":0,"n2":0,"tm":stamp}],{"grid_net_power_raw_w":0,"grid_import_energy_kwh":0,"grid_export_energy_kwh":0}),"positive":c([{"pwr":42,"p1":1,"p2":2,"n1":0,"n2":0,"tm":stamp}],{"grid_net_power_raw_w":42,"grid_import_energy_kwh":3,"grid_export_energy_kwh":0}),"missing":c([{"pwr":0,"p1":0,"n1":0,"n2":0,"tm":stamp}],r=True),"bad_type":c([{"pwr":{},"p1":1,"p2":2,"n1":0,"n2":0,"tm":stamp}],r=True),"missing_ts":c([{"pwr":0,"p1":0,"p2":0,"n1":0,"n2":0}],r=True),"bad_ts":c([{"pwr":0,"p1":0,"p2":0,"n1":0,"n2":0,"tm":-1}],r=True),"empty":c([],r=True),"multiple":c([{"pwr":0},{"pwr":0}],r=True)})
fixture("T216","pv",{"normal":c([{"ps0":125,"cs0":3.25,"ts0":stamp}],{"pv_s0_power_w":125,"pv_s0_energy_kwh":3.25}),"zero":c([{"ps0":0,"cs0":0,"ts0":stamp}],{"pv_s0_power_w":0,"pv_s0_energy_kwh":0}),"null":c([{"ps0":None,"cs0":0,"ts0":stamp}],r=True),"missing_ts":c([{"ps0":0,"cs0":0}],r=True)})
fixture("T218","grid",{"normal":c({"total_power":-420},{"grid_total_power_raw":-420}),"zero":c({"total_power":0},{"grid_total_power_raw":0}),"positive":c({"total_power":42},{"grid_total_power_raw":42}),"missing":c({"properties":{"total_power":0}},r=True),"null":c({"total_power":None},r=True),"wrong":c({"total_power":[]},r=True)})
fixture("T219","pv",{"normal":c({"properties":{"solarInputPower":420}},{"pv_input_power_w":420}),"zero":c({"properties":{"solarInputPower":0}},{"pv_input_power_w":0}),"missing":c({"solarInputPower":42},r=True),"null":c({"properties":{"solarInputPower":None}},r=True),"wrong":c({"properties":{"solarInputPower":{}}},r=True)})
