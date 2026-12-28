#!/usr/bin/env python3
"""Offline read-only template generator. No live network or platform mutations."""
import json,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
REV="458a0261dd771587cf944ce4dc2971eade9f9942"
BASE=f"https://github.com/evcc-io/evcc/blob/{REV}"
DEC={"uint16":("uint16","BIG",1),"int16":("int16","BIG",1),"int32":("int32","BIG",2),"uint32":("uint32","BIG",2),"int32s":("int32","CDAB",2)}
def md(key,addr,enc,unit,scale=1,fc=3,note="Pinned source; verify exact firmware and installation."):
    dt,order,qty=DEC[enc]
    return {"key":key,"register":addr,"source_encoding":enc,"data_type":dt,"word_order":order,"quantity":qty,"function_code":fc,"unit":unit,"scale":scale,"invalid_raw_values":[],"direction":"read","note":note,"command":{"FunctionCode":fc,"StartingAddress":addr,"Quantity":qty,"Endianess":order,"Interval":15,"DataType":dt,"DataIdentifierListStr":key,"EquationListStr":f"{key} * ({scale:g})" if scale!=1 else "","DecimalPlacesListStr":""}}
def group(key,addresses,enc,unit,scale=1,fc=3):
    return [md(f"{key}_{i+1}",a,enc,unit,scale,fc) for i,a in enumerate(addresses)]
def profile(usage,fields,mode,note,blocked=()):
    n=usage+"-"+mode
    return {"profile":n,"source_usage":usage,"transport":mode,"default_slave":1,"notes":note,"fields":fields,"derived_not_enabled":[],"blocked_fields":list(blocked),"plugin_dependency":"modbus-protocol-plugin","device_config":{"name":n,"device_type":"3","protocol_type":"MODBUS_RTU" if mode=="rs485" else "MODBUS_TCP","device_conn_type":"A","auto_register":0,"protocol_config":{"CommandRawList":[f["command"] for f in fields]}}}
def output(tid,key,brand,model,profiles,note,blocked,refs=(),excluded=()):
    name=f"{brand} {model}"
    source={"source":f"meter/{key}","link":f"{BASE}/templates/definition/meter/{key}.yaml","policy":"免费","license_review":"Pinned evcc MIT source; free meter mapping only; no sponsor-required or write implementations included."}
    for p in profiles:
        p["model_draft"]={"name":f"{name} ({p['profile']})","descriptionI18n":{"default":"TP-819-v2 read-only offline draft; hardware/site validation required."},"fields":[{"kind":"TELEMETRY","identifier":f["key"],"nameI18n":{"default":f["key"]},"descriptionI18n":{"default":f["note"]},"valueType":{"kind":"NUMBER"},"access":{"read":True,"write":False,"observe":True},"unit":f["unit"],"sortOrder":i} for i,f in enumerate(p["fields"])]}
        p["legacy_thing_model"]={"telemetry":[{"data_identifier":f["key"],"data_name":f["key"],"unit":f["unit"],"data_type":"Number","read_write_flag":"R","description":f["note"]} for f in p["fields"]],"attributes":[],"commands":[],"events":[]}
    d={"task_id":tid,"task_key":f"meter/{key}","version":"1.0.0-offline","name":name,"brand":brand,"model":model,"policy":"免费","source_items":[source],"excluded_source_items":list(excluded),"manufacturer_references":list(refs),"source_license":f"{BASE}/LICENSE","license_exclusions":f"{BASE}/LICENSES/exclusions.md","register_semantics":f"{BASE}/util/modbus/register.go","notes":note,"blockers":list(blocked),"profiles":profiles,"status":{"source_mapping":"pinned_source_read_only","offline":"candidate","platform":"not_performed","hardware":"not_performed","release":"not_performed","control":"disabled"},"quality":{"clock":"collector UTC; no device timestamp","good_zero":"retain","failure":"no measurement/stale; never convert missing to zero","write_supported":False}}
    if tid=="T044":
        d["third_party_mapping"]={"source":"https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/meters/rs485/mpm3pm.go","transform":"https://github.com/volkszaehler/mbmd/blob/af19f17edbe0/meters/rs485/transform.go","license":"LICENSE.mbmd-BSD-3-Clause","dependency":"Pinned by evcc go.mod v0.0.0-20261012103919-af19f17edbe0; facts only, no runtime dependency."}
    (HERE/f"{tid}-{key}.json").write_text(json.dumps(d,ensure_ascii=False,indent=2)+"\n")
x1note="TCP 502 unit 1; installer/user must enable Modbus via official app. Pinned mapping tested upstream only on 1.0.16.1. No other firmware claim."
x1grid=[md("active_power",10644,"int32s","W",fc=4,note="Positive grid import; negative export.")] + group("phase_power",[10638,10640,10642],"int32s","W",fc=4)+group("phase_current",[10635,10636,10637],"uint16","A",.01,4)+group("phase_voltage",[10632,10633,10634],"uint16","V",.1,4)
output("T041","anker-solix-x1","Anker","SOLIX X1 Hybrid Inverter",[profile("grid",x1grid,"tcpip",x1note),profile("pv",[md("active_power",10183,"int32s","W",fc=4)],"tcpip",x1note),profile("battery",[md("active_power",10008,"int32s","W",fc=4,note="Positive discharge, negative charge."),md("soc",10014,"uint16","%",fc=4)],"tcpip",x1note)],x1note,["Energy scale varies with firmware; omitted. No battery mode, setpoint, watchdog or control."],[{"name":"Manufacturer published X1 Modbus protocol","url":"https://support.ankersolix.com/s/download-preview?urlname=Anker-SOLIX-X1-Series-Modbus-Protocol"}])
output("T042","askoheat","Askoma","ASKOHEAT+",[profile("aux",[md("heating_power",317,"uint16","W",fc=4,note="Upstream meter power only; verify selected firmware, no calculation of safety/thermostat state.")],"tcpip","Unit 1; firmware >=3.1.1 per manufacturer; operator confirm port and exact ASKOHEAT+ generation.")],"Free meter-only subset. Original ASKOHEAT+ discontinued for sale, not assumed interchangeable with 2.0.",["charger/askoheat is pending rights and explicitly excluded; no heater control or other registers."],[{"name":"Manufacturer ASKOHEAT+ product/API links","url":"https://www.askoma.com/en/products/products-for-the-pv-market/askoheat.html"},{"name":"Manufacturer Modbus specification","url":"https://www.download.askoma.com/askofamily_plus/modbus/askoheat-modbus.html"}], [{"source":"charger/askoheat","policy":"待核权","reason":"No implementation or control included."}])
anote="MG100 only. Installer enables TCP Modbus, firmware >=01.01.00.18.10 per pinned source. Unit 1, TCP 502. Verify measured signs against installation."
ag=[md("active_power",60073,"int32","W")]+group("phase_current",[60090,60092,60094],"int16","A",.01)+group("phase_voltage",[60089,60091,60093],"uint16","V",.1)
ap=[md("active_power",60069,"uint32","W"),md("rated_pv_power",60027,"uint32","W",note="Nameplate rating, not actual production.")]
ab=[md("active_power",60071,"int32","W"),md("soc",60095,"uint16","%"),md("rated_capacity",60031,"uint32","kWh",.001,note="Nameplate rating, not stored energy.")]
output("T043","atmoce","Atmoce","MG100 M-gateway",[profile("grid",ag,"tcpip",anote,["64-bit cumulative energy unavailable in existing decoder"]),profile("pv",ap,"tcpip",anote,["64-bit cumulative generation omitted"]),profile("battery",ab,"tcpip",anote,["64-bit cumulative charge/discharge omitted"])],anote,["curtailer/atmoce and battery controls omitted; per-model firmware/control rights separate. No register writes. No 64-bit energy truncation or zero substitution."],[{"name":"Manufacturer MG100 product","url":"https://www.atmoce.com/en/accessories"}],[{"source":"curtailer/atmoce","policy":"免费","reason":"Control-only task item not performed; outside authorized read-only scope."}])
p=[]
for usage in ["grid","pv","charge"]:
    pv=usage=="pv"; sign=-1 if pv else 1
    m=[md("active_power",0x26,"int32","W",.01*sign),md("energy",0x04 if pv else 0x02,"uint32","kWh",.01),md("return_energy",0x02 if pv else 0x04,"uint32","kWh",.01)]
    m+=group("phase_current",[0x0e,0x10,0x12],"uint32","A",.01*sign)+group("phase_power",[0x14,0x16,0x18],"int32","W",.01*sign)+group("phase_voltage",[0x08,0x0a,0x0c],"uint32","V",.1)
    p.append(profile(usage,m,"rs485","Unit 1, RTU per source. Pinned mbmd MPM opcodes, scale divisor and signedness, PV sign inversion from evcc. Verify serial settings/nameplate."))
output("T044","be-mpm3pm","Bernecker Engineering","MPM3PM",p,"Pinned mbmd BSD-3-Clause factual register map; not a new plugin.",["Manufacturer legacy PDF not independently retrieved; verify model, timing and raw physical measurements before deployment."])
for tid,key,model,ds in [("T045","bgetech-ds100","DS100",True),("T046","bgetech-ws100","WS100",False)]:
    p=[]
    for usage in ["grid","pv","charge"]:
        pv=usage=="pv"; sign=-1 if pv else 1
        m=[md("active_power",0x420 if ds else 0x104,"int32","W",sign),md("energy",0x118 if pv else 0x10e,"int32","kWh",.01)]
        if ds:
            m+=group("phase_current",[0x410,0x412,0x414],"int32","A",.001)+group("phase_voltage",[0x400,0x402,0x404],"int32","V",.001)+group("phase_power",[0x41a,0x41c,0x41e],"int32","W",sign)
        p.append(profile(usage,m,"rs485","RTU 1200 baud, unit 1 per pinned source. Verify bus parity, model and actual direction."))
    output(tid,key,"B+GE-TECH",model,p,"Pinned meter-only RTU map; separate exact model profile; grid/charge import and PV export semantics per upstream.",["Manufacturer exact model mapping not independently recovered; field/firmware/hardware scope remains unverified."])
