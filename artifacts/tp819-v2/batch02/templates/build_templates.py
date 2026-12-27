#!/usr/bin/env python3
"""TP-819-v2 offline template generator. No network access or tenant mutations."""
import json, pathlib, copy
from decimal import Decimal
HERE=pathlib.Path(__file__).resolve().parent
TASKFILE=HERE.parents[3]/"docs/Traccar-evcc-接入评审/02-开发分工/任务清单.json"
TASKS={x["id"]:x for x in json.loads(TASKFILE.read_text())["tasks"]}
REV="458a0261dd771587cf944ce4dc2971eade9f9942"
BASE=f"https://github.com/evcc-io/evcc/blob/{REV}"
DECODERS={"int16":("int16","BIG",1,[]),"int16nan":("int16","BIG",1,[-32768,32767]),"uint16":("uint16","BIG",1,[]),"uint16nan":("uint16","BIG",1,[65535]),"int32":("int32","BIG",2,[]),"int32nan":("int32","BIG",2,[-2147483648,2147483647]),"uint32":("uint32","BIG",2,[]),"uint32nan":("uint32","BIG",2,[4294967295]),"int32s":("int32","CDAB",2,[]),"uint32s":("uint32","CDAB",2,[]),"float32":("float32","BIG",2,[])}
def md(key, addr, decode, unit, scale=1, note="", fc=3):
    dtype,order,count,invalid=DECODERS[decode]
    # Actual connector returns error rather than a real measurement if a conditional expression yields a string.
    eq=f"{key} * ({scale:g})"
    if invalid:
        condition=" || ".join(f"{key} == {v}" for v in invalid)
        eq=f"({condition}) ? 'invalid' : ({eq})"
    return {"key":key,"register":addr,"source_encoding":decode,"data_type":dtype,"word_order":order,"quantity":count,"function_code":fc,"unit":unit,"scale":scale,"invalid_raw_values":invalid,"direction":"read","note":note or "Source register; verify exact model/firmware.","command":{"FunctionCode":fc,"StartingAddress":addr,"Quantity":count,"Endianess":order,"Interval":15,"DataType":dtype,"DataIdentifierListStr":key,"EquationListStr":eq if scale!=1 or invalid else "","DecimalPlacesListStr":""}}
def group(prefix, addresses, dec, unit, scale=1, note="", fc=3):
    return [md(f"{prefix}_{i+1}",a,dec,unit,scale,note,fc) for i,a in enumerate(addresses)]
def config(name,fields,transport,slave,note,derived=None,blocked=None):
    return {"profile":name,"source_usage":name,"transport":transport,"default_slave":slave,"notes":note,"fields":fields,"derived_not_enabled":derived or [],"blocked_fields":blocked or [],"plugin_dependency":"modbus-protocol-plugin","device_config":{"name":name,"device_type":"3","protocol_type": "MODBUS_RTU" if transport=="rs485" else "MODBUS_TCP","device_conn_type":"A","auto_register":0,"protocol_config":{"CommandRawList":[f["command"] for f in fields]}}}
def profiles(name,fields,transports,slave,note,**kw):
    return [config(f"{name}-{tr}",fields,tr,slave,note,**kw) for tr in transports]
def httpfield(key,path,unit,scale=1,note="",sums=None):
    f={"key":key,"scale":scale,"offset":0,"unit":unit,"required":True}
    if sums:f["sum_paths"]=sums
    else:f["path"]=path
    return dict(f,direction="read",note=note)
def httpconfig(name,path,fields,note):
    fields_plugin=[{k:v for k,v in f.items() if k not in ("direction","note")} for f in fields]
    return {"profile":name,"transport":"http","fields":fields,"notes":note,"plugin_dependency":"thingspanel-connector-http-poll","poll_config":{"endpoint":path,"auth":{"type":"none"},"interval_seconds":15,"records_path":"","static_device_id":"replace-with-stable-device-id","fields":fields_plugin}}
def native_fields(fields):
    return [{"kind":"TELEMETRY","identifier":f["key"],"nameI18n":{"default":f["key"]},"descriptionI18n":{"default":f.get("note") or "Read-only; validate on actual equipment."},"valueType":{"kind":"NUMBER"},"access":{"read":True,"write":False,"observe":True},"unit":f["unit"],"sortOrder":i} for i,f in enumerate(fields)]
def output(i,brand,model,ps,notes="",blockers=None):
    tid=f"T{i:03}"; t=TASKS[tid]; name=f"{brand} {model}"
    for p in ps:
        if tid=="T001":
            p["poll_config"].pop("static_device_id",None)
            p["poll_config"].update({"device_id_path":"/deviceId","success_path":"/message","success_value":"SUCCESS"})
        p["model_draft"]={"name":f"{name} ({p['profile']})","descriptionI18n":{"default":"TP-819-v2 read-only offline draft; no live verification."},"fields":native_fields(p["fields"])}
        p["legacy_thing_model"]={"telemetry":[{"data_identifier":f["key"],"data_name":f["key"],"unit":f["unit"],"data_type":"Number","read_write_flag":"R","description":f.get("note","")} for f in p["fields"]],"attributes":[],"commands":[],"events":[]}
        # The native market wrapper requires a real ID/revision/checksum from tenant publish. None are fabricated.
    meta={"task_id":tid,"task_key":t["key"],"version":"1.0.0-offline","name":name,"brand":brand,"model":model,"policy":"免费",
    "source_items":[{"source":x["source"],"link":x["link"],"policy":x["policy"],"license_review":"Pinned evcc MIT project; no sponsor requirement in reviewed template. Upstream write paths not used."} for x in t["items"]],
    "manufacturer_references": ({
        "T001":[{"name":"APsystems EZ1 Local API User Manual §3.2, page 7–8","url":"https://cdn-reichelt.de/documents/datenblatt/D400/APSYSTEM_API.pdf#page=7"}],
        "T007":[{"name":"IAMMETER manufacturer JSON field definition","url":"https://www.iammeter.com/newsshow/energy-meter-json-value"},{"name":"IAMMETER manufacturer interface guide (simulator example, not live)","url":"https://simulator.iammeter.com/WEM3080/interfaces"}]
        }.get(tid,[])),"source_license":f"{BASE}/LICENSE","license_exclusions":f"{BASE}/LICENSES/exclusions.md","register_semantics":f"{BASE}/util/modbus/register.go",
    "notes":notes,"blockers":blockers or [],"profiles":ps,"status":{"source_mapping":"verified_against_versioned_upstream_markers","offline":"pass_existing_modbus_parser_and_native_draft","platform":"not_performed","hardware":"not_performed","release":"not_performed","control":"disabled"},"quality":{"clock":"collector UTC (no device timestamp claimed)","good_zero":"retain","failure":"no measurement / stale; never convert missing to zero","offline_timeout":"operator configure 3 polling intervals or according to tenant; actual history and online state unverified","write_supported":False}}
    (HERE/f"{tid}-{t['key'].split('/')[-1]}.json").write_text(json.dumps(meta,ensure_ascii=False,indent=2)+"\n")
# Source constants match pinned evcc implementations. Read-only raw status is intentionally
# not interpreted as a safety/control command; RFID omitted, coil reads omitted in this batch.
output(11,"Stark in Strom / EVSE","Easy / EVSE DIN",profiles("status",[
 md("cp_status_raw",1002,"uint16","",note="1 disconnected; 2 connected idle; 3/4 charging; other codes unknown."),
 md("configured_current_raw",1000,"uint16","",note="Configuration register readback, not measured current. Nonzero upstream enabled."),
 md("firmware_raw",1005,"uint16","",note="Firmware register raw word, no version decoding.")
 ],["rs485"],1,"Upstream RS485 9600 8N1, 200 ms connection delay; verify gateway supports device timing."),
 "Use only FC03; upstream initialization can write configuration but this template must never copy that path.",["No charging enable/limit/firmware configuration writes; no power/energy claims."])
output(14,"Schrack / Smartfox","i-CHARGE CION / Pro Charger",profiles("status",[
 md("cp_status_raw",139,"uint16","",note="Raw CP status, codes not specified by source."),
 md("operating_state_raw",100,"uint16","",note="Raw state, not actual charging power.")
 ],["rs485"],1,"RTU slave 1 per source; verify baud/parity and model."),
 "Raw status only.",["RFID register 129 length 10 ASCII not collected; no device user identity or charging enable/limit write."])
output(15,"EcoHarmony / OBO Bettermann / Viridian EV","EVSE EPC 2.0 Plus / Ion",profiles("status",[
 md("cp_status_raw",11,"uint16","",note="0 A, 1 B, 2 C; other codes unknown."),
 md("enable_state_raw",5,"uint16","",note="Upstream >0 means enabled; raw readback, not actual charging."),
 md("timeout_config_raw",28,"uint16","",note="Read-only timeout configuration raw; unit not established by source.")
 ],["rs485","tcpip"],101,"RTU 19200 8E1 or TCP; slave 101; confirm device variant."),
 "Status and config readback only.",["Do not implement writes or initializer."])
p=[]
for connector in (1,2):
 off=(connector-1)*100
 fs=[md("active_power",10100+off,"int32","W",fc=4),md("import_energy",10102+off,"uint32","kWh",.001,fc=4),
 md("plugged_raw",10114+off,"uint16","",note="1 plugged; raw source word.",fc=4),md("charging_raw",10115+off,"uint16","",note="1 charging; raw source word.",fc=4)]
 fs+=group("phase_voltage",[10104+off+i for i in range(3)],"int16","V",.01,fc=4)
 fs+=group("phase_current",[10107+off+i for i in range(3)],"int16","A",.01,fc=4)
 p+=profiles(f"connector-{connector}",fs,["tcpip"],1,"TCP port 1502; openWB software 2.x and existing Modbus secondary mode required. Confirm connector index and enablement with installer; do not change settings automatically.")
output(17,"openWB","Software 2.x",p,"Connector-specific 100-register offset; first two explicit profiles only.",["No phase switch, heartbeat, max-current write, RFID, or enable command. Additional connector offsets require exact model evidence."])
p=[]
for n in (1,2):
 off=n*1000
 base=[md("controller_count",114,"uint16",""),md("cp_status_word",299+off,"uint16","",note="High byte IEC 61851 ASCII; full raw 16-bit word, not interpreted."),
 md("configured_max_current",301+off,"uint16","A",note="Readback of configured current, not measured current."),md("charge_duration",287+off,"uint32","s"),md("connection_duration",285+off,"uint32","s")]
 p+=profiles(f"connector-{n}-status",base,["tcpip"],255,"Unit ID 255 from upstream; check gateway accepts it and controller count covers connector index.")
 fs=[md("meter_type_raw",112+off,"uint16",""),md("active_power",244+off,"int32","W",.001)]
 fs+=group("phase_voltage",[232+off,234+off,236+off],"int32","V",.001)+group("phase_current",[238+off,240+off,242+off],"int32","A",.001)
 p+=profiles(f"connector-{n}-meter",fs,["tcpip"],255,"Optional metering path; select only with confirmed installed meter, actual controller index and ID 255 support.")
output(19,"Phoenix Contact / LadeFoxx / Veton","CHARX / EvLoad / Mikro 2.0 / One Two Wall",p,"Connector offset is n*1000; read only, separate optional meter profiles.",["64-bit energy counter unsupported by existing decoder; no RFID, controls, max-current write, or derived status."])
base=[md("cp_status_word",100,"uint16","",note="Low byte IEC status ASCII; raw full word.",fc=4),
 md("charge_duration",102,"uint32s","s",fc=4),md("configured_max_current",300,"uint16","A")]
mp=[md("active_power",120,"int32s","W",10,fc=4),md("energy",128,"uint32s","kWh",.01,fc=4)]
mp+=group("phase_voltage",[108,110,112],"int32s","V",.01,fc=4)+group("phase_current",[114,116,118],"int32s","A",.001,fc=4)
output(20,"Phoenix Contact","EM-CP-PP-ETH",profiles("status",base,["tcpip"],180,"TCP unit 180")+profiles("optional-meter",mp,["tcpip"],180,"Only after confirming meter present; upstream checks nonzero voltage and uses LSW first."),
 "Separate optional metering. Source active power kW displayed as W.",["Coil 400 enable read not implemented; no any writes."])
output(21,"Phoenix Contact","EV-SER / EV-CC-AC1-M",profiles("status",[
 md("cp_status_word",24000,"uint16","",note="High byte IEC 61851 ASCII; raw whole word.",fc=4)
 ],["rs485"],1,"RTU slave 1; verify actual bus settings."),
 "Status only.",["Coil 20000 read omitted, no limit/enable writes; no inferred power or current."])
