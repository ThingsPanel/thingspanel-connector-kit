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
    d={"task_id":tid,"task_key":f"meter/{key}","version":"1.0.0-offline","name":name,"brand":brand,"model":model,"policy":"免费","source_items":[source],"excluded_source_items":list(excluded),"manufacturer_references":list(refs),"source_license":f"{BASE}/LICENSE","license_exclusions":f"{BASE}/LICENSES/exclusions.md","register_semantics":f"{BASE}/util/modbus/register.go","notes":note,"blockers":list(blocked),"profiles":profiles,"status":{"source_mapping":"pinned_source_read_only","offline":"candidate","platform":"not_performed","hardware":"not_performed","release":"not_performed","control":"disabled"},"quality":{"clock":"collector UTC; no device timestamp","good_zero":"retain","failure":"no measurement/stale; never convert missing to zero","write_supported":False}}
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
cf=[httpfield("grid_import_power","/pi/0","W"),httpfield("grid_export_power","/pe/0","W"),httpfield("import_energy","/ic","kWh"),httpfield("export_energy","/ec","kWh")]
cf += [httpfield("phase_voltage_"+str(i+1),"/u/"+str(i),"V",required=False) for i in range(3)]
cf += [httpfield("phase_current_"+str(i+1),"/i/"+str(i),"A",required=False) for i in range(3)]
note="Current Cozify HAN manufacturer OpenAPI GET /meter, not unlisted legacy /meter/data. Documented no-auth read on explicitly authorized isolated LAN; require HAN_METER_MESSAGE discriminator and UNIX-ms receipt timestamp. No OTA/token/settings or other endpoints."
output("T053","cozify","Cozify HAN","Cozify HAN",[http("grid",cf,"/meter",note,{"timestamp_path":"/ts","timestamp_mode":"unix_ms","success_path":"/type","success_value":"HAN_METER_MESSAGE"})],note,["Raw import/export powers separate, net requires unreleased P001 weighted-term candidate or a reviewed model calculation, omitted here. Unknown legacy firmware /meter/data not used. P001 does not enforce sample age; validate stale policy before production. Approved parser uses floating timestamp conversion (known sub-microsecond rounding); platform history second granularity, no exact ms guarantee. Plain HTTP only approved LAN with fixed GET path/query allowlist."],[vendor("Official Cozify product OpenAPI link","https://www.cozify.fi/products/cozify-han"),vendor("Official Cozify HAN 1.0 OpenAPI Apache-2.0",CO)])
note="DDM18SD RS485 unit 1; source mbmd DDM FC04 float32 BIG. Manual confirms exact registers and float but labels instantaneous power ambiguously as kWh; no W/kW scaling assumption."
fs=[finite_guard(md("active_power_raw",0x12,"float32","",fc=4,note="Raw instantaneous value; power unit/scale unresolved, do not use for automation or billing.")),finite_guard(md("total_energy",0x100,"float32","kWh",fc=4,note="Total active consumption counter; not direction-specific."))]
output("T054","ddm-18sd","DDM","DDM18SD",[profile(u,fs,"rs485",note) for u in ("pv","charge")],note,["Power unit unresolved; raw only. No reverse energy or per-phase readings, no parameter/relay writes. Verify actual unit/serial settings/revision."],[vendor("Device manual scan, communication section p8",DD)],mbmd_file="ddm18sd")
pvf=[md("pv_ac_power_w",86,"uint32s","W",.1),md("pv_total_energy_kwh",63,"uint32s","kWh",.1),md("rated_power_w",16,"uint32s","W",.1,note="Nameplate value; not instantaneous production.")]
for tid,key,brand,model,extra in [
 ("T055","deye-mi","Deye / Bosswerk / Anker / Sunsynk","Micro inverter","For V5 logger TCP8899 use already-approved P048 solarman-v5-local source b5ce1e994d757c8abf195a0efc80384bff3e02fa; same 86/63/16 field names and scaling, no duplicate protocol plugin."),
 ("T057","deye-string","Deye / Sunsynk","String inverter","Reuse identical standard FC03 factual three-point mapping; do not use on storage or unrelated three-phase variants.")]:
    note="Standard Modbus RTU 9600/unit 1 or authorized actual Modbus TCP endpoint only; this is a single-phase compatible protocol family draft, not claim of all brand models. "+extra
    output(tid,key,brand,model,[profile("pv",pvf,m,note) for m in ("rs485","tcpip")],note,["Exact firmware and native transport must be confirmed by installer. No Solarman proprietary framing/cloud on this template, no scan or export limit control."],[vendor("Single-phase inverter protocol table (vendor-authored mirror)",D),vendor("Deye communication product confirms transparent Modbus support only on compatible terminal","https://www.deyeinverter.com/product/accessory-monitoring-1/Wireless-energy-management-system-2960.html")])
# Storage compatible single-phase register map only; T002 is distinct three-phase hybrid.
bn=md("battery_soc_pct",184,"uint16","%",note="Valid SOC 0–100%; unknown values rejected.")
bn["invalid_raw_values"]=[101,65535]
bn["command"]["EquationListStr"]="(battery_soc_pct >= 0 && battery_soc_pct <= 100) ? battery_soc_pct : 'invalid'"
g=[md("grid_power",169,"int16","W",note="Raw signed grid power; validate physical CT direction."),md("grid_export_energy",81,"uint32s","kWh",.1)]
pv=[md("pv_"+str(i+1)+"_power",186+i,"uint16","W",note="Individual PV input only if present on selected model; no inferred total.") for i in range(4)]+[md("pv_total_energy",96,"uint32s","kWh",.1),md("rated_power",16,"uint32s","W",.1)]
bat=[md("battery_power",190,"int16","W",note="Raw source signed polarity; verify charge/discharge direction."),md("battery_discharge_energy",74,"uint32s","kWh",.1),md("battery_charge_energy",72,"uint32s","kWh",.1),bn]
np="Only compatible single-phase hybrid legacy mapping per source and protocol. RTU 9600/unit 1 or authorized Modbus TCP endpoint. Not T002 3p hybrid, no arbitrary model compatibility."
ps=[]
for m in ("rs485","tcpip"):
    ps += [profile("grid",g,m,np,["Grid import counter split noncontiguously 78/80, no atomic cross-field join; omitted."]),profile("pv",pv,m,np,["PV1–PV4 only if actual model supports each input; no same-sample total calculation."]),profile("battery",bat,m,np)]
output("T056","deye-storage","Deye / Sunsynk","Storage (hybrid) inverter",ps,np,["No synthesized split-word import energy or total PV power; use only present PV inputs. No battery/limit controls. No T002 three-phase mapping."],[vendor("Single-phase inverter protocol table (vendor-authored mirror)",D)])
sf=[httpfield("grid_import_power","/power_delivered","W",1000),httpfield("grid_export_power","/power_returned","W",1000)]
for i in range(1,4):
    sf.extend([httpfield(f"phase_voltage_{i}",f"/voltage_l{i}","V",required=False),httpfield(f"phase_current_{i}",f"/current_l{i}","A",required=False),httpfield(f"phase_import_power_{i}",f"/power_delivered_l{i}","W",1000,False),httpfield(f"phase_export_power_{i}",f"/power_returned_l{i}","W",1000,False)])
note="Developer-documented backward-compatible v0 GET /api/v0/sm/actual, stable named numeric map confirmed current MIT firmware. v1 actual dynamic-record array incompatible with stock P001 JSON pointers; no array-index guesses. Restrict to device firmware with v0 endpoint and authorized isolated LAN. DSMR time format not supported by stock P001, collector UTC only."
output("T058","dsmrlogger-aandewiel","Aandewiel","DSMRloggerAPI",[http("grid",sf,"/api/v0/sm/actual",note)],note,["Deprecated but retained v0 endpoint only, verify installed version. Net power/phase net not computed; raw directions separate. Optional missing phase omitted, required total power must be present. Device timestamp freshness cannot be verified by stock P001. Fixed read GET only, do not use firmware/config/telegram or expose user meter identifiers."],[vendor("Developer DSMR logger REST API documentation",DS),vendor("Developer exact MIT firmware router","https://github.com/mrWheel/DSMRloggerAPI/blob/52f374df4e54bb4685e3c91e36e20e9a23474bfc/src/restAPI.cpp"),vendor("Developer exact named-map serializer","https://github.com/mrWheel/DSMRloggerAPI/blob/52f374df4e54bb4685e3c91e36e20e9a23474bfc/src/jsonStuff.cpp")])
