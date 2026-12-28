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
def guarded(f, invalid, condition):
    f["invalid_raw_values"]=invalid
    key=f["key"]
    f["command"]["EquationListStr"]=f"({condition}) ? ({key} * ({f['scale']:g})) : 'invalid'"
    return f
def unit0(u,fs,n,b=()):
    p=profile(u,fs,"tcpip",n,b);p["default_slave"]=0;p["device_config"]["protocol_config"]["SlaveID"]=0
    return p
DTU="https://github.com/ohAnd/dtuGateway/blob/bdb67dbf19318b12c103fa15904f48f096a5af50/src/base/webserver.cpp"
n="Only ESP32 dtuGateway exact Apache firmware API GET /api/data.json; distinct from OpenDTU/Ahoy. The firmware emits string '--' for true numeric zero, so reject rather than fabricate measurement. Firmware numeric uptime flag and local clock are NOT supported by P001 string gate; no production usage until stale gate reviewed."
fs=[httpfield("pv_power_w","/grid/p","W"),httpfield("pv_total_energy_kwh","/grid/tE","kWh")]
output("T095","hoymiles-dtugateway","Hoymiles HMS","(dtuGateway ESP32)",[http("pv",fs,"/api/data.json",n)],n,["Stale numeric data indistinguishable from fresh via stock P001; numeric zero is serialized '--' and withheld. Validate exact firmware units; no installer power-limit or control. Offline only."],[vendor("Exact open firmware serializer",DTU)])
n="Reuse approved existing Hoymiles DTU connector, exact 3c383a998f1d9b42c9717bca51d3f929dff9ffd4. Config kind=opendtu, unique source_id and operator origin, optional operator authorized basic credentials; per-inverter identity and data_age<=120s and unit check. No station aggregate, missing values absent."
keys=[("power_w","W"),("voltage_v","V"),("current_a","A"),("yield_day_wh","Wh"),("yield_total_kwh","kWh"),("temperature_c","°C")]
fs=[{"key":k,"unit":u,"note":"Existing approved reader telemetry; source identity is per inverter.","direction":"read"} for k,u in keys]
p={"profile":"pv-per-inverter","source_usage":"pv","transport":"existing_connector","notes":n,"fields":fs,"plugin_dependency":"thingspanel-connector-hoymiles-dtu","plugin_dependency_source":"3c383a998f1d9b42c9717bca51d3f929dff9ffd4","voucher_example":{"kind":"opendtu","source_id":"replace-with-site-approved-unique-id","base_url":"http://192.0.2.10"}}
output("T096","hoymiles-opendtu","Hoymiles HM/HMS","(OpenDTU)",[p],n,["Station total/aggregate skipped, source template's all-inverters freshness predicate and max power rating not supported by this per-inverter model. No controls or firmware distribution."],[vendor("Existing approved exact reader","https://github.com/ThingsPanel/thingspanel-connector-hoymiles-dtu/blob/3c383a998f1d9b42c9717bca51d3f929dff9ffd4/client.go"),vendor("OpenDTU public web API","https://www.opendtu.solar/firmware/web_api/")])
n="Huawei EMMA installer-enabled Modbus TCP only unit 0, single client; no proxy configuration, cloud, write/control, or forwarded inverter unit discovery. Pinned source exact register facts; exact hardware firmware register table not independently verified."
g=[md("grid_power",31657,"int32","W")]+group("phase_current",[31651,31653,31655],"int32","A",.1)+group("phase_voltage",[31639,31641,31643],"uint32","V",.01)+group("phase_power",[31665,31667,31669],"int32","W")
bp=guarded(md("battery_power",30360,"int32","W",-1),[-2147483648,2147483647],"battery_power > -2147483648 && battery_power < 2147483647")
be=guarded(md("battery_discharge_energy",30312,"uint32","kWh",.01),[4294967295],"battery_discharge_energy < 4294967295")
soc=guarded(md("battery_soc_pct",30368,"uint16","%",.01),[10001,65535],"battery_soc_pct >= 0 && battery_soc_pct <= 10000")
output("T097","huawei-emma","Huawei SmartAssistant","EMMA",[unit0("grid",g,n),unit0("pv",[md("pv_power",30354,"int32","W")],n),unit0("battery",[bp,be,soc],n)],n,["64-bit grid import/export and PV energy excluded to avoid precision/width assumptions. All limit-control and source curtailer excluded. Exact firmware and actual connection acceptance unresolved."],excluded=[{"source":"curtailer/huawei-emma","reason":"read-only scope"}])
n="Huawei SmartLogger unit 0 TCP only per pinned source; exact model/firmware register table must be confirmed. Configured installer-owned isolated network, no cloud or curtailers. Stock timing and address must be verified."
g=[md("grid_power",32278,"int32","W")]+group("phase_current",[32272,32274,32276],"int32","A",.1)
output("T098","huawei-smartlogger","Huawei","SmartLogger",[unit0("grid",g,n),unit0("pv",[md("pv_input_power",40521,"int32","W",note="Input power, not assumed AC export.")],n)],n,["All 64-bit totals excluded. No removed storage usage. No limit control or configuration changes. Pinned connect delay 1s not encoded by field config; verify actual hardware and read scheduler."],[vendor("Huawei SmartLogger3000 manual","https://info.support.huawei.com/Energy/info/en_US/solar/docView/EDOC1100108365")],excluded=[{"source":"curtailer/huawei-smartlogger","reason":"read-only scope"}])
n="Official IAMMETER NEM mode required (owner confirms enabled, never change configuration), GET /api/monitorjson. Four Datas rows; fourth NEM power and energy only, first three phase measurements. Approved isolated endpoint, no device clock; actual firmware gate required."
ps=[]
for u in ("grid","pv","charge"):
    rev=u=="pv";s=-1 if rev else 1
    fs=[httpfield("active_power_w","/Datas/3/2","W",s),httpfield("forward_energy_kwh","/Datas/3/"+("4" if rev else "3"),"kWh"),httpfield("reverse_energy_kwh","/Datas/3/"+("3" if rev else "4"),"kWh")]
    for i in range(3):
        for k,j,unit,sc in (("voltage",0,"V",1),("current",1,"A",1),("power",2,"W",s)):
            fs.append(httpfield(f"phase_{k}_{i+1}",f"/Datas/{i}/{j}",unit,sc))
    ps.append(http(u,fs,"/api/monitorjson",n))
output("T099","iammeter-3p","IAMMETER","WEM3080T/WEM3046T/WEM3050T",ps,n,["No NEM setting writes, SN collection, cloud API or 1p T007 duplicate. Unknown mode or missing fourth row rejects; existing parser no device timestamp/freshness. PV signs/energy directions follow CT orientation; verify at commissioning."],[vendor("Official NEM mode","https://www.iammeter.com/newsshow/net-energy-metering"),vendor("Official JSON semantics","https://www.iammeter.com/newsshow/energy-meter-json-value")])
n="IBC Solar HomeOne Hybrid only. Pinned source exact zero-based PDU addresses and word order, FC04 TCP Ethernet RJ45-7; unit 3. No RS485 in candidate until physical serial framing confirmed; no total grid calculation across asynchronous samples."
g=group("grid_phase_power",[60038,60040,60042],"int32s","W",fc=4)
pv=[md("pv_power",1600,"uint32","W",fc=4),md("pv_total_energy",1604,"uint32","kWh",.1,4)]
soc=guarded(md("battery_soc_pct",1621,"uint16","%",fc=4),[101,65535],"battery_soc_pct >= 0 && battery_soc_pct <= 100")
bat=[md("battery_power",1618,"int32","W",fc=4,note="Positive discharge according to source."),soc]
ps=[profile(u,f,"tcpip",n) for u,f in [("grid",g),("pv",pv),("battery",bat)]]
for p in ps:p["default_slave"]=3
output("T100","ibc-homeone","IBC Solar","HomeOne Hybrid Inverter",ps,n,["Manufacturer register PDF unavailable; source facts only. External meter required for grid. FC04 direct stock transport unsupported; isolated validated read-only gateway required. RS485 excluded until exact interface and serial framing verified. No write/control."],[vendor("Manufacturer user manual (mirror), Ethernet port","https://www.photovoltaikshop.eu/mediafiles/Sonstiges/IBC%20Solar/3608000018%20IBC%20Inverter%205%20AS-H21%20Benutzerhandbuch%20DE.pdf")])
# Synthetic fixtures independent expected values.
def save(t,p,c): (HERE/"fixtures"/f"{t}-{p}.json").write_text(json.dumps(c,indent=2)+"\n")
save("T095","pv",{"normal":{"payload":{"grid":{"p":1250,"tE":45.25}},"expected":{"pv_power_w":1250,"pv_total_energy_kwh":45.25}},"zero_energy":{"payload":{"grid":{"p":19,"tE":0}},"expected":{"pv_power_w":19,"pv_total_energy_kwh":0}},"zero_string":{"payload":{"grid":{"p":"--","tE":45}},"reject":True},"missing":{"payload":{"grid":{"p":1}},"reject":True}})
for u in ("grid","pv","charge"):
    s=-1 if u=="pv" else 1
    rows=[[230,1,100,1,2],[231,2,-200,3,4],[232,3,300,5,6],[0,0,200,9,12]]
    exp={"active_power_w":200*s,"forward_energy_kwh":12 if s==-1 else 9,"reverse_energy_kwh":9 if s==-1 else 12}
    for i,r in enumerate(rows[:3],1):
        exp.update({f"phase_voltage_{i}":r[0],f"phase_current_{i}":r[1],f"phase_power_{i}":r[2]*s})
    save("T099",u,{"normal":{"payload":{"Datas":rows},"expected":exp},"zero":{"payload":{"Datas":[[0,0,0,0,0]]*4},"expected":{k:0 for k in exp}},"missing_nem":{"payload":{"Datas":rows[:3]},"reject":True},"bad_type":{"payload":{"Datas":[*rows[:3],[0,0,"unknown",0,0]]},"reject":True}})
