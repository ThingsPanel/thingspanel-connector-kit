#!/usr/bin/env python3
"""Offline read-only template generator. No live network or platform mutations."""
import json,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
REV="458a0261dd771587cf944ce4dc2971eade9f9942"
BASE=f"https://github.com/evcc-io/evcc/blob/{REV}"
DEC={"uint16":("uint16","BIG",1),"int16":("int16","BIG",1),"int32":("int32","BIG",2),"uint32":("uint32","BIG",2),"int32s":("int32","CDAB",2),"float32":("float32","BIG",2)}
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
# Manufacturer protocol tables override conflicting community driver word-order / data types.
CG24="https://www.gavazziautomation.com/fileadmin/images/PIM/OTHERSTUFF/COMPRO/EM24_IS_CP.pdf"
CG24E="https://www.enika.eu/data/files/produkty/energy%20m/CP/em24%20ethernet%20cp.pdf"
CG100="https://www.gavazziautomation.com/fileadmin/images/PIM/OTHERSTUFF/COMPRO/EM111_EM112_ET112_CP.pdf"
CG100old="https://devicelib.my-gekko.com/download_docu.php?ext=pdf&fname=EM100+and+ET100+series+-+Modbus+serial+protocol+-+rev.2.6+-+141114.pdf&id_pk=307"
CG300="https://gavazzi.se/wp-content/uploads/2020/11/em330_em340_et330_et340_cp.pdf"
CG500="https://gavazzi.se/wp-content/uploads/em500_cpp.pdf"
VIC="https://www.victronenergy.com/upload/documents/Datasheet-Energy-Meters-Selection-Guide-EN.pdf"
CH="https://www.chintglobal.com/content/dam/chint/global/product-center/instruments-meters/electricity-meter/din-rail-meter/dtsu666/manual/DTSU666%20DSSU666%20User%20Manual.pdf"
ECH="https://pl.chintpower.com/upload/img/2025-07/6878b1298f067.pdf"
def vendor(n,u):return {"name":n,"url":u}
def guard(f):
    # Vendor-documented out-of-range marker; reject before scale, never report true zero as missing.
    f["invalid_raw_values"]=[2147483647]
    f["command"]["EquationListStr"]=f"({f['key']} == 2147483647) ? 'invalid' : ({f['key']} * ({f['scale']:g}))"
    return f
def highword_guard(f):
    f["invalid_raw_values"]=[2147418112,2147483647]
    f["command"]["EquationListStr"]=f"({f['key']} >= 2147418112 && {f['key']} <= 2147483647) ? 'invalid' : ({f['key']} * ({f['scale']:g}))"
    return f
def finite_guard(f):
    f["command"]["EquationListStr"]=f"({f['key']} <= 340282346638528859811704183484516925440 && {f['key']} >= -340282346638528859811704183484516925440) ? ({f['key']} * ({f['scale']:g})) : 'invalid'"
    return f
def cg_profiles(modes,imp,exp,rtu24=False,note="",guard_overflow=False):
    p=[]
    for mode in modes:
      for usage in ("grid","pv","charge"):
        pv=usage=="pv";s=-1 if pv else 1
        f=[md("active_power",0x28,"int32s","W",.1*s,4)]
        # EM24 RTU pinned evcc omits export. Preserve scope, use vendor-supported total import
        # 0x3e, not mbmd 0x42 partial register.
        if not rtu24 or not pv: f.append(md("energy",exp if pv else imp,"int32s","kWh",.1,4,note="Counter direction follows selected usage."))
        if not rtu24 or pv: f.append(md("return_energy",imp if pv else exp,"int32s","kWh",.1,4,note="Counter direction follows selected usage."))
        f+=group("phase_current",[0x0c,0x0e,0x10],"int32s","A",.001*s,4)+group("phase_power",[0x12,0x14,0x16],"int32s","W",.1*s,4)+group("phase_voltage",[0x00,0x02,0x04],"int32s","V",.1,4)
        if guard_overflow: f=[highword_guard(x) for x in f]
        p.append(profile(usage,f,mode,note))
    return p
note="EM24 RS485, not E1. Modbus unit 1; confirm existing serial parameters and measurement direction. Vendor EM24 protocol §2.1/2.3 signed low-word-first. Upstream export omitted; total import 0x003e (0x0042 is partial)."
output("T047","cg-em24","Carlo Gavazzi / Victron","EM24 RS485",cg_profiles(["rs485"],0x3e,0x5c,True,note,guard_overflow=True),note,["No export energy added (pinned evcc #31143 removed it); PV profile exposes only return_energy from import counter. No E1 compatibility. No dual-function claim."],[vendor("Carlo Gavazzi EM24 RS485 communication protocol",CG24),vendor("Victron RS485 product/selection",VIC)],mbmd_file="carlogavazzi-em24")
note="Ethernet EM24_E1 only; >=1.8.3 firmware per pinned evcc, unit 1, TCP 502 on authorized network. Vendor §2.1/2.3 signed low-word-first; incompatible with EM24 RS485 register addresses."
output("T048","cg-em24-e1","Carlo Gavazzi / Victron","EM24_E1",cg_profiles(["tcpip"],0x34,0x4e,note=note,guard_overflow=True),note,["No use on RS485 EM24; no unsupported firmware or dual-function claim."],[vendor("Carlo Gavazzi authored EM24_E1 communication protocol",CG24E),vendor("Victron Ethernet manual","https://www.victronenergy.com/media/pg/Energy_Meter_EM24_Ethernet/en/installation-and-configuration.html")],source_name="cg-em24_e1",mbmd_file="carlogavazzi-em24_e1")
p=[]
for u in ("pv","charge"):
    pv=u=="pv"; sign=-1 if pv else 1
    fs=[guard(md("active_power",4,"int32s","W",.1*sign,4)),guard(md("energy",0x20 if pv else 0x10,"int32s","kWh",.1,4))]
    p.append(profile(u,fs,"rs485","Production EM/ET100 series with manufacturer documented low-word-first; RTU unit 1. PV direction requires bidirectional measurement; do not change device mode. Legacy engineering samples with reversed order excluded."))
output("T049","cg-emt1xx","Carlo Gavazzi","EM110/111/112 / ET112",p,"Only pv/charge per pinned task. Manufacturer §§2.1/2.4 specifies signed low-word-first and overflow sentinel; corrects pinned evcc int32 (BIG) to CDAB.",["Legacy engineering samples with MSW-first not covered. EM110 old firmware/label and energy counter availability must be verified; no grid profile beyond source."],[vendor("Carlo Gavazzi series 100 protocol rev 2.14",CG100),vendor("Carlo Gavazzi older series 100 protocol rev 2.6 (includes EM110)",CG100old)])
note="Per pinned upstream shared family map. Select correct physical transport only: RTU for serial variants, TCP only where actual approved Modbus TCP endpoint supports it; do not assume all listed meters have Ethernet. Manufacturer EM300/EM500 tables use signed low-word-first. Verify exact variant, CT/VT and energy counting semantics."
output("T050","cg-emt3xx","Carlo Gavazzi / Victron / Kostal","ET330/340 EM330/340 EM530/540 ET340 EM530/540 KEM-C",cg_profiles(["rs485","tcpip"],0x34,0x4e,note=note,guard_overflow=True),note,["Kostal KEM-C alias from pinned evcc only; vendor register/firmware equivalence unverified. Do not treat EM540 net phase accounting and ET340 separated phase accounting as interchangeable. Standard tenths-kWh counter only, no claim finer resolution."],[vendor("Carlo Gavazzi EM300/ET300 protocol",CG300),vendor("Carlo Gavazzi EM530/540 protocol",CG500),vendor("Victron model selection",VIC)],mbmd_file="carlogavazzi-ex3x0")
p=[]
for u in ("grid","pv","charge"):
    pv=u=="pv"; sign=-1 if pv else 1
    fs=[md("active_power",0x2012,"float32","W",.1*sign),md("energy",0x1028 if pv else 0x101e,"float32","kWh"),md("return_energy",0x101e if pv else 0x1028,"float32","kWh")]
    fs+=group("phase_power",[0x2014,0x2016,0x2018],"float32","W",.1*sign)+group("phase_current",[0x200c,0x200e,0x2010],"float32","A",.001)+group("phase_voltage",[0x2006,0x2008,0x200a],"float32","V",.1)
    fs=[finite_guard(f) for f in fs]
    p.append(profile(u,fs,"rs485","DTSU666 exact 3P4W; manufacturer 9600 8N1 default unit 1, IEEE754 source BIG. Phase readings invalid in 3P3W; do not use on DSSU666 or other family/CT variants without separate verification."))
output("T051","chint-dtsu666","CHINT","DTSU666",p,"Standard DTSU666 3P4W only. IEEE754 float32, scales verified from CHINT manual, PV power inversion as pinned evcc.",["No real device frame or alternate float order/variant claims; finite float guard protects mapped values; stock gateway undersized PDU/write-path issue still requires validation before production."],[vendor("CHINT official DTSU666/DSSU666 manual",CH)],mbmd_file="dtsu666")
note="ECH10K-TH-EU with CPS ECD500 through EMS-RS485 only; 9600, unit 1, per pinned source; no other model or BMS claims."
output("T052","chint-ech-hybrid","CHINT","ECH10K-TH-EU Hybrid Inverter",[profile("grid",[md("active_power",1792,"int32","W",fc=4)]+group("phase_current",[2095,2096,2097],"int16","A",.01,4),"rs485",note),profile("pv",[md("active_power",1801,"uint16","W",fc=4)],"rs485",note),profile("battery",[md("battery_voltage",1536,"uint16","V",.1,4),md("battery_current",1537,"int16","A",.1,4),md("soc",1539,"uint16","%",fc=4)],"rs485",note,["Cross-field voltage × current calculation not enabled: same-sample dependency not guaranteed."])],note,["No derived battery power value, no battery control or electrical interconnection; manufacturer brochure confirms family/interface but exact register values from pinned free source only."],[vendor("CHINT ECH series datasheet",ECH)])
