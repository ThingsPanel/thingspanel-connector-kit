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
G="https://files.sma.de/downloads/SMA-Modbus-TI-en-10.pdf"
OLD="https://devicelib.my-gekko.com/download_docu.php?ext=pdf&fname=SMA_Modbus-TI-en-14.pdf&id_pk=304"
STP="https://files.sma.de/downloads/PARAMETER-HTML_STPxx-3SE-40_30109R_V11.zip"
SBS="https://files.sma.de/downloads/MODBUS-HTML_SBS25-1VL-10_GG10_V11.zip"
SI="https://files.sma.de/downloads/SI-Modbus-BA-en-12.pdf"
WEB="https://files.sma.de/downloads/WEBBOX-MODBUS-TB-en-19.pdf"
def signed(k,addr,unit,scale=1,note="SMA signed 32-bit fixed-point, raw sign preserved."):
    f=md(k,addr,"int32",unit,scale,note=note)
    f["invalid_raw_values"]=[-2147483648,2147483647]
    f["command"]["EquationListStr"]=f"({k} > -2147483648 && {k} < 2147483647) ? ({k} * ({scale:g})) : 'invalid'"
    return f
def unsigned(k,addr,unit,scale=1,note="SMA unsigned 32-bit fixed-point with unavailable sentinel excluded."):
    f=md(k,addr,"uint32",unit,scale,note=note)
    f["invalid_raw_values"]=[4294967295]
    f["command"]["EquationListStr"]=f"({k} >= 0 && {k} < 4294967295) ? ({k} * ({scale:g})) : 'invalid'"
    return f
def soc():
    f=unsigned("battery_soc_pct",30845,"%")
    f["invalid_raw_values"]=[101,4294967295]
    f["command"]["EquationListStr"]="(battery_soc_pct >= 0 && battery_soc_pct <= 100) ? battery_soc_pct : 'invalid'"
    return f
def tcp(u,f,n,slave=3):
    p=profile(u,f,"tcpip",n);p["default_slave"]=slave;p["device_config"]["protocol_config"]["SlaveID"]=slave
    p["connection_examples"]={"port":502,"unit_id":slave,"host":"192.0.2.10","read_function":3}
    return p
n="SMA standard profile, exact STP5/6/8/10-3SE-40 firmware 3.01.09.R vendor table V11, TCP unit3 port502 read FC03 per SMA general manual supports FC03/04. Decimal PDU addresses unchanged, BIG 32-bit complete words. Owner-approved already-enabled local Modbus only."
g=[signed("grid_input_power_raw_w",30865,"W"),signed("grid_output_power_raw_w",30867,"W"),unsigned("grid_input_energy_kwh",30581,"kWh",.001,note="Vendor V11 U32 FIX0, Wh according to SMA common register spec; evcc type S32 not used.")]
g += [signed(f"grid_current_{i+1}",addr,"A",.001,note="Vendor S32 FIX3 raw signed register; do not infer flow direction.") for i,addr in enumerate([31435,31437,31439])]
g += [unsigned(f"phase_input_power_{i+1}",addr,"W") for i,addr in enumerate([31265,31267,31269])]
g += [unsigned(f"phase_output_power_{i+1}",addr,"W") for i,addr in enumerate([31259,31261,31263])]
pv=[signed("dc_input_1_power",30773,"W"),signed("dc_input_2_power",30961,"W")]
b=[signed("battery_current_raw",30843,"A",.001,note="Raw battery sign, installer confirms charge/discharge orientation."),unsigned("battery_voltage",30851,"V",.01),soc()]
output("T161","sma-hybrid","SMA Sunny Tripower Smart Energy","STP5.0/6.0/8.0/10.0-3SE-40 V11", [tcp("grid",g,n),tcp("pv",pv,n),tcp("battery",b,n)],n,["Vendor 30581 is U32 not source int32nan; 30967 third DC input absent in exact V11, omitted. No asynchronous import-minus-export, phases/MPP sum or battery V*I net calculations; no integrated energy or battery control. Other hybrid models including Sunny Boy Smart Energy not verified. Actual firmware/site/FC03 support and direction required; no cloud or Speedwire duplicate."],[vendor("Official exact STP V11 firmware register ZIP",STP),vendor("Official generic SMA Modbus",G),vendor("Manufacturer common measurement semantics",OLD)])
n="SMA general PV inverter standard SMA profile, TCP unit3 port502, FC03 standard manual read support. Generic manufacturer common dataset proves register semantics but does not establish availability on every inverter/firmware. Restricted documented Sunny Boy/Sunny Tripower compatible device profile only; actual model list/firmware confirmed by owner."
f=[signed("ac_active_power_w",30775,"W"),unsigned("total_yield_whole_kwh",30531,"kWh",note="Manufacturer common U32 whole-kWh alternative, actual model availability and counter behavior require validation; no billing.")]
output("T162","sma-inverter-modbus","SMA","Sunny Boy/Sunny Tripower compatible SMA profile", [tcp("pv",f,n)],n,["Original 64-bit 30513 withheld; 30531 whole kWh resolution; no guarantee every inverter model, no SunSpec register mixing, no cloud, no nameplate inference, actual model-specific table/FC03 route pending."],[vendor("Manufacturer common SMA Modbus register semantics (public mirror)",OLD),vendor("Official SMA general",G),vendor("Official Sunny Boy Modbus product description","https://www.sma.de/en/products/solarinverters/sunny-boy-30-36-40-50-60")])
n="SMA SBS2.5-1VL-10 ONLY, firmware 3.11.12.R vendor GG10 list V11. TCP owner approved SMA profile unit3 port502, FC03 per official general. Task title also names 1.5/2.0 Storage but no vendor model register list verified; excluded. Do not equate AC-side power to net battery terminal power."
f=[signed("ac_power_raw_w",30775,"W"),unsigned("total_yield_whole_kwh",30531,"kWh"),soc()]
output("T163","sma-sbs-15-25-modbus","SMA Sunny Boy Storage","SBS2.5-1VL-10 only", [tcp("battery",f,n)],n,["1.5/2.0 unverified (Sunny Boy PV models not assumed Storage). 30531 coarse yield from exact vendor list, not battery-specific discharge energy or billing. 64-bit 30513 omitted, raw signed AC power, no controls."],[vendor("Official SBS2.5-1VL-10 firmware3.11.12.R GG10 V11",SBS),vendor("Official SMA generic",G),vendor("Official model validity","https://manuals.sma.de/SBS251VL10/en-US/535580427.html")])
n="SMA Sunny Boy Storage 3.7/5.0/6.0, source exact MIT register facts and vendor model manuals verifying local interface, manufacturer exact firmware-specific register map not acquired. Generic SMA S32/U32 semantics and source keys only; do not reuse SBS2.5-specific rating or total counters. TCP unit3 owner approved FC03 per SMA generic; validate actual model."
output("T164","sma-sbs-modbus","SMA Sunny Boy Storage","SBS3.7/5.0/6.0-10", [tcp("battery",[signed("ac_power_raw_w",30775,"W"),soc()],n)],n,["No 64-bit yield, vendor exact firmware table unavailable, no inferred charge/discharge sign or 2.5-specific energy substitute. No production until exact model validation. No active controls."],[vendor("Official SBS3.7/5.0/6.0 model operating manual","https://manuals.sma.de/SBSxx-10/en-US/index.html"),vendor("Official SMA general",G),vendor("Manufacturer general register semantics (public mirror)",OLD)])
n="SMA Sunny Island models SI3.0M-12, 4.4M-12/13, 6.0H-12/13, 8.0H-12/13, 5.0H-13 in official SI-Modbus-BA-en-12 section 8.2. Owner authorized TCP unit3 port502 FC03, read-only signed power and SOC. No battery/backup/grid management."
output("T165","sma-si-modbus","SMA","Sunny Island documented 12/13 series", [tcp("battery",[signed("ac_power_raw_w",30775,"W"),soc()],n)],n,["64-bit energy omitted (source 30513 not verified in selected model table). Exact site firmware/multicluster meter attribution and raw sign pending; no controls or capacity configuration."],[vendor("Official SI Modbus BA-en-12 section 8.2",SI),vendor("Official SMA general",G)])
n="Legacy SMA Sunny WebBox Modbus profile native TCP unit2 plant aggregate (not Unit1 gateway or individual device unit3+), port502. Official WEBBOX-MODBUS-TB-EN-19 section5.3 exact read-only 30775 S32 W and 30531 U32 whole kWh; no SunSpec discovery or guessed model number. Existing ThingsPanel SunSpec connector exists, use only if actual site exposes separately verified SunSpec profile."
output("T166","sma-webbox","SMA","Sunny WebBox plant parameters unit2", [tcp("pv",[signed("plant_ac_active_power_w",30775,"W"),unsigned("plant_total_yield_whole_kwh",30531,"kWh")],n,2)],n,["64-bit 30513 omitted, whole kWh resolution not billing, verify aggregation scope and exact WebBox firmware. No device discovery, ID reassignment, writes, speedwire or cloud; native SMA profile explicitly selected rather than rebuild SunSpec."],[vendor("Official WebBox Modbus EN19 §5.3",WEB),vendor("Existing SunSpec source (distinct profile)","https://github.com/ThingsPanel/thingspanel-plugin-sunspec")])
