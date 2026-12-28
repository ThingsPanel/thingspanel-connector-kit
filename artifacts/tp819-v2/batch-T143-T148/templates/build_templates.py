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
def range_guard(f,lo=None,hi=None):
    if lo is not None:f["min_raw"]=lo
    if hi is not None:f["max_raw"]=hi
    key=f["key"]
    c=[]
    c.append(f"{key} >= {lo if lo is not None else -340282346638528859811704183484516925440}")
    c.append(f"{key} <= {hi if hi is not None else 340282346638528859811704183484516925440}")
    f["command"]["EquationListStr"]=f"({' && '.join(c)}) ? ({key} * ({f['scale']:g})) : 'invalid'"
    return f
A="https://sbc-support.com/uploads/tx_srcproducts/431951130_MI-UG_ALE3_Modbus-UniBiDi.pdf"
W="https://sbc-support.com/uploads/tx_srcproducts/26-528_ENG_DS_EnergyMeter-AWD3-with-Modbus_01.pdf"
n="SBC vendor ALE3D5FD10 unidirectional, ALE3B5FD00 bidirectional, AWD3D5WD00 documented distinct. RS485 9600 8E1 example, site-confirm unit1–247, no broadcast. FC03 zero-based R-1, <=20 regs, poll interval15s (vendor >=10s). Do not use same scale/counter meaning for all SKU."
ps=[]
def sbc_v():return group("phase_voltage",[35,40,45],"uint16","V")
def sbc_p(sc):return [md("total_power_magnitude",50,"uint16","W",sc,note="Unidirectional measurement only; no inferred signed flow.")]+group("phase_power_magnitude",[37,42,47],"uint16","W",sc)
def sbc_i(sc):return group("phase_current_magnitude",[36,41,46],"uint16","A",sc)
ale=sbc_v()+sbc_p(10)+sbc_i(.1)+[md("tariff1_energy",27,"uint32","kWh",.01),md("tariff2_energy",31,"uint32","kWh",.01)]
p=profile("ALE3D-unidirectional",ale,"rs485",n+" Exact ALE3D5FD10, separate tariff 1/2 not export.");p["meter_role_options"]=["grid","charge"];ps.append(p)
bi=sbc_v()+[md("import_energy",27,"uint32","kWh",.01),md("export_energy",31,"uint32","kWh",.01)]
p=profile("ALE3B-bidirectional-counters",bi,"rs485",n+" Exact ALE3B5FD00; vendor arrows in table confirm energy direction. Power/current wire sign encoding not explicit; omitted.")
p["meter_role_options"]=["grid","pv","charge"];ps.append(p)
for ct,label in [(1,"not-5-5"),(.1,"5-5")]:
 f=sbc_v()+sbc_p(100)+sbc_i(ct)+[md("tariff1_energy",27,"uint32","kWh",.1)]
 p=profile("AWD3-"+label,f,"rs485",n+" Exact AWD3D5WD00 and site-confirm configured CT ratio; 32/33 unused, no export. Only this CT current scale.")
 p["meter_role_options"]=["grid","charge"];ps.append(p)
output("T143","sbc-axx3","Saia-Burgess Controls","ALE3D/ALE3B/AWD3D",ps,n,["No generic mbmd import/export on all models; AWD3 power/energy factor 10× ALE3; register 32/33 unused on AWD3. Bidir power/current omitted until sign confirmed; no PV inversion/derived totals or reset/control."],[vendor("Official ALE3 uni/bidir November 2025",A),vendor("Official AWD3 datasheet ENG06 May 2017",W)],mbmd_file="sbc")
I="https://productinfo.se.com/iem3100_iem3200_iem3300/iem3100_iem3200_iem3300-series_user-manual/iEM3100_iEM3200_iEM3300%20series_User%20Manual/English/BM_iEM3100_iEM3200_iEM3300SeriesUserManual_0000351220.xml"
n="Schneider official DOCA0005EN-16 iEM3150/3250/3350, iEM3155/3255/3355 only, FC03 RTU actual unit1–247, configured baud/parity. PDU hex addresses verified, float32 BIG kW to W. RMS current magnitude retained, no sign flip. 32-bit floating energy alternative from official table is not 64-bit billing precision; exact firmware must confirm."
ps=[]
for models,bidir in [("3150-3250-3350",False),("3155-3255-3355",True)]:
 for u in ("grid","pv","charge") if bidir else ("grid","charge"):
  sign=-1 if u=="pv" else 1
  f=[md("active_power",0x0bf3,"float32","W",1000*sign)]+group("phase_power",[0x0bed,0x0bef,0x0bf1],"float32","W",1000*sign)+group("phase_current",[0x0bb7,0x0bb9,0x0bbb],"float32","A")+group("phase_voltage_ln",[0x0bd3,0x0bd5,0x0bd7],"float32","V")
  f.append(md("energy_forward",0xb02d if sign==-1 else 0xb02b,"float32","kWh",note="Documented float32 counter; not billing precision."))
  if bidir:f.append(md("energy_reverse",0xb02b if sign==-1 else 0xb02d,"float32","kWh",note="Only explicitly verified bidirectional models."))
  p=profile(u+"-"+models,[range_guard(x,0) if "current" in x["key"] or "voltage" in x["key"] or "energy" in x["key"] else finite_guard(x) for x in f],"rs485",n);p["source_usage"]=u;ps.append(p)
output("T144","schneider-iem3000","Schneider Electric","iEM3150/55,3250/55,3350/55",ps,n,["Not other iEM3xxx model/communications, verify wiring and CT, phase-neutral validity, PV orientation. Int64 counters omitted, float32 cumulative resolution limited, do not use for billing. No unidirectional export or model guess."],[vendor("Official instantaneous data table",I+"/$/C_CurrentVoltagePowerPowerFactorAndFrequency_0000357813_MOTIF"),vendor("Official 32-bit energy table",I+"/$/C_EnergyEnergyByTariffAndInputMetering_0000357812_MOTIF")],mbmd_file="iem3000")
M="https://productinfo.se.com/pact_modbusguide/doca0384-pact-modbus-guide/English/DOCA0384_PacT_ModbusGuide_DD01055081.XML.xml/$/PacT_Modbus_StdComRegs_DD01300990.XML"
n="Schneider MicroLogic E/P/H/X official common standard dataset. Read-only monitoring, NOT breaker control. IFE/EIFE native TCP direct unit255 per pinned source; IFM RTU unit site-approved 1–247 (example1, 19200 8E1), never RTU255. Valid neutral configuration and system type 40/41 must be confirmed by qualified site owner before voltage and phase power. Total power raw sign as configured. No automatic reconfiguration or safety-related actuation."
ps=[]
for m in ("rs485","tcpip"):
 f=[md("active_power_w",32077,"float32","W",note="Read-only raw signed total, site-verified orientation.")]+group("phase_current",[32027,32029,32031],"float32","A")+group("phase_voltage_ln",[32061,32063,32065],"float32","V")+group("phase_power",[32071,32073,32075],"float32","W")
 p=profile("meter", [range_guard(x,0,1500) if "voltage" in x["key"] else range_guard(x,0) if "current" in x["key"] else range_guard(x,-16000000,16000000) for x in f],m,n)
 p["meter_role_options"]=["grid","pv","charge"]
 if m=="tcpip":p["default_slave"]=255;p["device_config"]["protocol_config"]["SlaveID"]=255
 ps.append(p)
output("T145","schneider-micrologic","Schneider Electric","ComPacT NSX MicroLogic E; NS P/H; MasterPacT NT/NW P/H; MTZ X",ps,n,["Energy uint64 omitted; 84-register shared block not configured in stock, independent field polls only, no derived aggregation. Neutral/system type, exact supported unit, signed direction, site-qualified read-only gateway and hardware test required. No device protection/change/trip/reset."],[vendor("Official common monitoring table",M),vendor("Official float32 data type/sentinel","https://productinfo.se.com/mtzmodbuscommguide/mtz-modbus-comm-guide/EN/BM_NOVA%20Masterpact%20MTZ%20Modbus%20Communication%20Guide_2c93c0c3_T001024606.xml/$/TPC_MasterpactMTZModbusRegisterTable_2c93c0c3_T001025028")])
n="Pinned evcc MIT source only Senergy SE 4/5/6KTL-S1/G2 and SolarMax SP, FC03 TCP 502 unit1; manufacturer exact public register table and scales not obtained. Preserve raw unsigned 32-bit values without interpreting W/kWh or applying sign. No protocol assumption across unrelated SolarMax series."
f=[md("pac_raw",4151,"uint32","",note="Raw source register; scale/unit/word order not independently vendor verified."),md("total_raw",4129,"uint32","",note="Raw source total; scale/unit/word order unverified, not billing.")]
output("T148","senergy","Senergy / SolarMax","SE 4/5/6KTL-S1/G2 / SP series", [profile("pv",f,"tcpip",n)],n,["Evidence insufficient to normalize power/energy. No real device use, verify manufacturer exact native TCP, registers and gains. T149 hybrid/T182 SMT/T183 storage separate."],[vendor("Manufacturer support/model listing","https://www.senergytec.com/support/"),vendor("Manufacturer installation manual","https://www.senergytec.com/wp-content/uploads/2022/08/SE-2-3-3.6-4-5-6KTL.pdf")])
