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
def vendor(name,url):return {"name":name,"url":url}
M="https://forum.iobroker.net/assets/uploads/files/1681811699113-20221125_mtec-energybutler_modbus_rtu_protkoll.pdf"
O="https://www.memodo.pl/mwdownloads/a6ead640b8f4504e91ccf405b99ab50e"
G="https://oss.soliscloud.com/templet/RS485_MODBUS%C2%A0Solis%20PV%C2%A0Grid-Connected%C2%A0Inverter.pdf"
H="https://oss.soliscloud.com/file/RS485_MODBUS%28ESINV-33000ID%29%20Hybrid%20Inverter.pdf"
S="https://community.symcon.de/uploads/short-url/nBzXgT1VBL0IrdAUAwnJHFfm5wX.pdf"
def port(u,fs,n,slave=1,mode="rs485"):
    p=profile(u,fs,mode,n);p["default_slave"]=slave;p["device_config"]["protocol_config"]["SlaveID"]=slave
    p["connection_examples"]={"unit_id":slave,**({"baudrate":9600,"data_bits":8,"parity":"none","stop_bits":1} if mode=="rs485" else {"host":"192.0.2.10","port":502})}
    return p
def soc(addr,scale,fc):
    f=md("battery_soc_pct",addr,"uint16","%",scale,fc,"Manufacturer percent scale and validated 0–100; missing/invalid is not zero.")
    mx=int(100/scale);f["invalid_raw_values"]=[mx+1,65535]
    f["command"]["EquationListStr"]=f"(battery_soc_pct >= 0 && battery_soc_pct <= {mx}) ? (battery_soc_pct * {scale:g}) : 'invalid'"
    return f
def mtec_profiles(gen,n):
    return [port("grid",[md("grid_power_raw_w",11000,"int32","W")],n,247),port("pv",[md("pv_total_power_w",11028,"uint32","W")],n,247),port("battery",[md("battery_power_raw_w",40258 if gen==2 else 30258,"int32","W"),soc(43000 if gen==2 else 33000,.01,3)],n,247)]
n="M-TEC Energy Butler GEN2 firmware >=25.98, vendor protocol V1.0 §2–4, RTU 9600 8N1 unit247, minimum inter-request delay 100ms; raw signed grid/battery power, verify sign and site. Exact rebrand compatibility not established."
output("T191","solinteg-gen2","M-TEC","Energy Butler GEN2 subset",mtec_profiles(2,n),n,["Solinteg Integ ONE/Wattsonic not independently proven. Phase registers and energy 411xx not corroborated by manufacturer table, no charge/discharge or control."],[vendor("M-TEC GEN2/GEN3 RTU official authored public mirror",M)])
n="M-TEC Energy Butler GEN3 firmware >=3.04.01, same vendor RTU 247. Separate OEM Solinteg Hybrid Inverter RTU table for documented supported MHT/MHS models, explicit installed unit 1–247 (example 1). Never use source default 255 for RTU."
g=[md("grid_power_raw_w",11000,"int32","W")]+group("phase_grid_power_raw_w",[10994,10996,10998],"int32","W")+[md("grid_export_energy_kwh",31102,"uint32","kWh",.1),md("grid_import_energy_kwh",31104,"uint32","kWh",.1)]
p=[md("pv_total_power_w",11028,"uint32","W"),md("pv_generation_energy_kwh",31112,"uint32","kWh",.1)]
b=[md("battery_power_raw_w",30258,"int32","W"),soc(33000,.01,3),md("battery_charge_energy_kwh",31108,"uint32","kWh",.1),md("battery_discharge_energy_kwh",31110,"uint32","kWh",.1)]
profiles=mtec_profiles(3,n)+[port("solinteg-oem-"+u,fs,n) for u,fs in [("grid",g),("pv",p),("battery",b)]]
output("T192","solinteg-gen3","Solinteg/M-TEC","OEM RTU and M-TEC GEN3 scoped",profiles,n,["Other source rebrands, actual firmware matching, meter placement and TCP gateway/unit255 behavior unverified; no active control. Do not aggregate asynchronous phases, energies not billing."],[vendor("M-TEC GEN2/GEN3 RTU official authored public mirror",M),vendor("Solinteg Hybrid Inverter RTU vendor table public mirror",O)])
n="Ginlong Solis grid-connected PV inverter manufacturer V3.7 §5.1 input FC04, RS485 example unit1 9600, actual model and firmware approval required. Only documented signed AC active power at PDU 3004. Existing stock direct FC03 cannot substitute for FC04."
output("T193","solis","Ginlong Solis","PV grid-connected inverter restricted", [port("pv",[md("ac_active_power_raw_w",3004,"int32","W",1,4,"Manufacturer S32; source U32 intentionally corrected.")],n)],n,["Source grid 3262/3282 not verified by vendor V3.7; omitted. No coarse energy or history integration. No cloud duplicate."],[vendor("Official Solis grid V3.7",G)])
n="Solis manufacturer hybrid V3.5 input FC04, RS485 9600 example unit1, request separation >300ms. Exact older RHI firmware must be proven. Meter placed at grid side and three-phase topology required for phase fields. Signed source raw power with explicit vendor flow semantics; retain battery power raw only."
g=[md("grid_import_positive_power_w",33263,"int32","W",-1,4),md("grid_import_energy_kwh",33283,"uint32","kWh",.01,4)]+group("phase_current_a",[33252,33254,33256],"uint16","A",.01,4)+group("phase_grid_import_positive_power_w",[33257,33259,33261],"int32","W",-1,4)
for f in g:
    if f["data_type"]=="int32":
        k=f["key"];f["invalid_raw_values"]=[-2147483648,2147483647]
        f["command"]["EquationListStr"]=f"({k} > -2147483648 && {k} < 2147483647) ? ({k} * ({f['scale']:g})) : 'invalid'"
        f["note"]="Reject int32nan source sentinel extremes; vendor grid-side CT orientation required."
p=[md("pv_total_power_w",33057,"uint32","W",1,4)]
b=[md("battery_power_raw_w",33149,"int32","W",1,4,"Raw signed register; V3.5 absolute value, direction separate; no sign interpretation."),soc(33139,1,4)]
output("T194","solis-hybrid","Ginlong Solis","RHI conditional subset", [port(u,fs,n) for u,fs in [("grid",g),("pv",p),("battery",b)]],n,["V3.5 documented mapping conditional on actual legacy RHI firmware. Unsupported registers may report zero; device validity/firmware/site must be checked before activation. No coarse PV energy, no inferred battery direction, no control."],[vendor("Official Solis hybrid V3.5",H)])
n="Solis Hybrid/Storage S V3.5 matching documented model only. Same FC04/RS485 and >300ms gap; grid-side CT and verified three-phase for phase fields. Separate battery raw power and direction enum, no asynchronous signed derivation."
direction=md("battery_direction_code",33135,"uint16","",1,4,"Vendor 0 charging, 1 discharging. No asynchronous combination with battery power.")
direction["invalid_raw_values"]=[2,65535];direction["command"]["EquationListStr"]="(battery_direction_code == 0 || battery_direction_code == 1) ? battery_direction_code : 'invalid'"
output("T195","solis-hybrid-s","Ginlong Solis","Hybrid/Storage S scoped", [port(u,fs,n) for u,fs in [("grid",g),("pv",p),("battery",b+[direction])]],n,["Axitec exact firmware unverified, excluded. Unsupported may report zero; confirm firmware/installation and valid measurements; no active battery policy or control."],[vendor("Official Solis hybrid V3.5",H)])
n="Solplanet ASW-TH dedicated native Modbus TCP, unit1 port502, source protocol V2.1.7 but public AISWEI manufacturer V2.1.5 corroborates only PV and first battery fields. FC04 required. Vendor one-based 3xxxx converted to PDU offsets, verify exact target V2.1.7 before using; no older AI-dongle."
output("T196","solplanet-modbus","Solplanet","ASW-TH native TCP conditional subset", [port("pv",[md("pv_total_power_w",1600,"uint32","W",1,4),md("pv_total_energy_kwh",1604,"uint32","kWh",.1,4)],n,1,"tcpip"),port("battery1",[md("battery_power_raw_w",1618,"int32","W",1,4),soc(1621,.01,4)],n,1,"tcpip")],n,["Grid 46434 RW in manufacturer table (excluded entirely), BMS2 absent in V2.1.5, target V2.1.7 unavailable and source SOC scale absent versus vendor .01; explicit firmware scale gate. No meter counters, nameplate or controls."],[vendor("AISWEI V2.1.5 manufacturer-authored publicly mirrored protocol",S)])
