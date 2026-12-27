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
    "notes":notes,"blockers":blockers or [],"profiles":ps,"status":{"source_mapping":"verified_against_versioned_upstream_markers","offline":"pass_p001_local_http_mock_and_native_draft" if tid in ("T001","T007") else "pass_existing_modbus_parser_and_native_draft","platform":"not_performed","hardware":"not_performed","release":"not_performed","control":"disabled"},"quality":{"clock":"collector UTC (no device timestamp claimed)","good_zero":"retain","failure":"no measurement / stale; never convert missing to zero","offline_timeout":"operator configure 3 polling intervals or according to tenant; actual history and online state unverified","write_supported":False}}
    (HERE/f"{tid}-{t['key'].split('/')[-1]}.json").write_text(json.dumps(meta,ensure_ascii=False,indent=2)+"\n")
# APsystems local API power & energy (sum only when both channels present).
output(1,"APsystems","EZ1",[httpconfig("pv","http://192.0.2.10:8050/getOutputData",[
    httpfield("pv1_power","/data/p1","W"),httpfield("pv2_power","/data/p2","W"),
    httpfield("pv_power","","W",sums=["/data/p1","/data/p2"]),
    httpfield("pv1_energy","/data/te1","kWh"),httpfield("pv2_energy","/data/te2","kWh"),
    httpfield("pv_energy","","kWh",sums=["/data/te1","/data/te2"])],"Local EZ1 API shown in upstream; configure real local IP, enable local HTTP, verify API/firmware/auth and application-level error behavior. Documentation-example address is not a real device.")],
    "Total generation power is positive, total energy kWh. Separate /getDeviceInfo maxPower requires separate request; not exposed as telemetry.",["Optional manufacturer maximum rating endpoint is not combined.","No real response or firmware tested."])
# Deye selective firmware variants; different scales explicitly chosen, with grid/battery and PV channel powers.
dps=[]
for battery,fw in [("lv","any"),("hv","pre1098"),("hv","1098plus")]:
    en=.1 if battery=="lv" or fw=="pre1098" else 1
    pw=10 if battery=="hv" else 1
    fields=[md("grid_power",625,"int16","W",note="Grid side total active power; sign as upstream."),md("grid_import_energy",522,"uint32s","kWh",en),md("grid_export_energy",524,"uint32s","kWh",en)]
    fields+=group("grid_current",[613,614,615],"int16","A",.01,"Out-of-grid phase current per upstream; not a separate meter CT claim.")
    fields+=group("grid_voltage",[598,599,600],"uint16","V",.1)
    fields+=group("pv_input_power",[672,673,674,675],"uint16","W",pw)+[md("pv_energy",534,"uint32s","kWh",en),md("rated_power",20,"uint32s","W",.1)]
    for j,(p,soc) in enumerate([(590,588),(595,589)],1):
        # configuration choice avoids polling nonexistent second storage unit
        subset=fields+[md("battery_power",p,"int16","W",pw),md("battery_soc",soc,"uint16","%"),md("battery_discharge_energy",518,"uint32s","kWh",en,note="Aggregate discharge, not per bank."),md("battery_charge_energy",516,"uint32s","kWh",en,note="Aggregate charge, not per bank.")]
        dps+=profiles(f"{battery}-{fw}-bank{j}",subset,["rs485","tcpip"],1,f"Select documented {battery} and firmware {fw}; storage bank {j}; check installed PV channel count before enabling.",
            derived=[{"key":"pv_power","formula":"sum(pv_input_power_1..4)","unit":"W","reason":"Raw component channels only; platform aggregate not verified."}],blocked=["GEN-port 32-bit word is noncontiguous and excluded; write/curtailment disabled."])
output(2,"Deye / Sunsynk","3-phase hybrid inverter",dps,"PV channels and storage / firmware variants share one template. Local Modbus existing gateway; no new driver.",["Limit power control and generator port omitted pending authorization and model-specific readback."])
# GoodWe default manual register mapping (SunSpec already exists, use it whenever documented model supports it).
gps=[]
base=[md("grid_power",36025,"int32","W",-1,note="Import-positive normalized; upstream negates Pmeter."),md("grid_import_energy",36017,"float32","kWh",.001)]
base+=group("grid_phase_power",[36019,36021,36023],"int32","W",-1)+group("grid_voltage",[36052,36053,36054],"uint16nan","V",.1)+group("grid_current",[36055,36056,36057],"uint16nan","A",.1)
base+=group("pv_input_power",[35105,35109,35113,35117],"uint32nan","W")+[md("pv_energy",35191,"uint32nan","kWh",.1),md("rated_power",35001,"uint16","W")]
for j,(p,soc) in enumerate([(35182,37007),(35264,39005)],1):
    fs=base+[md("battery_power",p,"int32","W"),md("battery_soc",soc,"uint16nan","%")]
    if j==1: fs+=[md("battery_discharge_energy",35209,"uint32nan","kWh",.1)]
    gps+=profiles(f"standard-grid-bank{j}",fs,["rs485","tcpip"],247,"Upstream manual non-SunSpec registers. Verify model, bank and firmware; not UDP. Newer meter energy profile not supported by current decoder.",
        derived=[{"key":"pv_power","formula":"sum(pv_input_power_1..4)","unit":"W","reason":"Raw component channels only."}],blocked=["36120/36104 uint64nan extended energy (ETA-G20) not supported by installed gateway decoder; don't use standard counter if firmware reports fixed zero."])
output(3,"GoodWe","ET/EH/BH/BT/ESA Hybrid Inverter",gps,"Prefer existing SunSpec driver for compatible standard inverter/meter models 101–103,111–113,201–203,211–213. Its battery mapping not implemented; these are vendor-specific non-SunSpec registers.",["No UDP; extended uint64 meter energy mapping omitted; battery and curtailment writes disabled."])
# Huawei meter profiles retain exact forward and reverse counters.
hps=[]
for usage in ["grid","pv","charge"]:
    sign=-1 if usage=="pv" else 1
    fs=[md("active_power",2126,"float32","W",sign),md("forward_energy",2166,"float32","kWh"),md("reverse_energy",2174,"float32","kWh")]
    fs+=group("phase_current",[2102,2104,2106],"float32","A")+group("phase_voltage",[2110,2112,2114],"float32","V")+group("phase_power",[2128,2130,2132],"float32","W",sign)
    hps+=profiles(usage,fs,["rs485"],11,"Standalone RS485 meter; not simultaneously at inverter meter port. Forward/reverse kept physical; PV uses reverse as generation.")
output(4,"Huawei / CHINT","DTSU666-H (Huawei firmware)",hps,"Huawei firmware only; do not use Sungrow DTSU666 map.")
# Huawei SUN2000 hybrid grid/PV/battery each as explicit profile.
hg=[md("grid_power",37113,"int32nan","W",-1),md("grid_import_energy",37121,"int32nan","kWh",.01),md("grid_export_energy",37119,"int32nan","kWh",.01)]
hg+=group("grid_current",[37107,37109,37111],"int32nan","A",-.01)+group("grid_voltage",[37101,37103,37105],"int32nan","V",.1)+group("grid_phase_power",[37132,37134,37136],"int32nan","W",-1)
hpv=[md("pv_dc_power",32064,"int32nan","W"),md("pv_dc_energy",32108,"uint32nan","kWh",.01),md("rated_power",30075,"uint32","W")]
hb=[md("battery_power",37765,"int32nan","W",-1),md("battery_discharge_energy",37782,"uint32nan","kWh",.01),md("battery_charge_energy",37780,"uint32nan","kWh",.01),md("battery_soc",37760,"uint16nan","%",.1)]
hps=[]
for usage,fs in [("grid",hg),("pv",hpv),("battery",hb)]:
    hps+=profiles(usage,fs,["rs485","tcpip"],1,"Confirm correct installed meter/storage and installer-enabled Modbus TCP when used. Configuration does not authorize control.")
output(5,"Huawei","SUN2000 Hybrid Inverter",hps,"Grid, PV DC and battery profiles are different source measurements.",["Smart Dongle limit power and battery commands disabled; manufacturer installer and firmware compatibility unverified."])
output(6,"Huawei","SUN2000 Inverter (without battery)",profiles("pv",[
    md("pv_ac_power",32080,"int32nan","W",note="AC active generation power, not hybrid PV DC input."),
    md("pv_ac_energy",32106,"uint32nan","kWh",.01),md("rated_power",30075,"uint32","W")],["rs485","tcpip"],1,"Use no-battery model only. TCP requires installer enablement; confirm connection delay and dongle firmware."),"DC/AC distinction preserved; never combine with hybrid battery template.")
# IAMMETER response shape differs; no fallback makes invalid samples drop cleanly.
ips=[]
for shape, channels in [("Data",[1]),("Datas",[1,2,3])]:
    for n in channels:
        basep="/Data" if shape=="Data" else f"/Datas/{n-1}"
        for usage in ["grid","pv","charge"]:
            sign=-1 if usage=="pv" else 1
            ips.append(httpconfig(f"{shape}-ch{n}-{usage}","http://192.0.2.10/api/monitorjson",[
                httpfield("active_power",basep+"/2","W",sign),
                httpfield("energy",basep+("/4" if usage=="pv" else "/3"),"kWh"),
                httpfield("return_energy",basep+("/3" if usage=="pv" else "/4"),"kWh")],
                f"Select exact documented {shape} shape, channel {n}; PV reverses active sign and uses reverse counter as generation. Confirm measurement orientation, no secret in template."))
output(7,"IAMMETER","WEM3080 / WEM2067 / WEM3080T WEM3046T WEM3050T (1p)",ips,"Response has Data for single phase or Datas for independent channel; profiles choose shape explicitly. Static device IDs must be distinct for different channel bindings; WEM2067 only two channels, WEM3080 only one, channel 3 only confirmed three-channel models.")
# Sungrow hybrid, use known stable grid and PV read points. Battery sign differs firmware: raw source components only.
sg=[md("grid_power",13009,"int32s","W",-1,fc=4),md("grid_import_energy",13036,"uint32s","kWh",.1,fc=4),md("grid_export_energy",13045,"uint32s","kWh",.1,fc=4)]+group("grid_phase_power",[5602,5604,5606],"int32s","W",fc=4)
sl=sg+group("grid_voltage",[5740,5741,5742],"int16nan","V",.1,fc=4)+group("grid_current",[5743,5744,5745],"uint16nan","A",.01,note="LAN variant only; upstream returns unsigned magnitude.",fc=4)
sp=[md("pv_dc_power",5016,"uint32s","W",fc=4),md("pv_energy",13002,"uint32s","kWh",.1,fc=4),md("rated_power",5000,"uint16","W",100,fc=4)]
sb=[md("battery_running_state",13000,"uint16","",fc=4),md("battery_current_raw",13020,"int16","",note="Raw sign used by vendor firmware correction; scale/unit unconfirmed, keep raw.",fc=4),md("battery_power_raw",13021,"int16","W",note="Do not label corrected signed power until firmware-dependent correction validated.",fc=4),md("battery_discharge_energy",13026,"uint32s","kWh",.1,fc=4),md("battery_charge_energy",13040,"uint32s","kWh",.1,fc=4),md("battery_soc",13022,"int16","%",.1,fc=4)]
sps=[]
for usage,fs in [("grid-standard",sg),("grid-lan",sl),("pv",sp),("battery",sb)]:
    sps+=profiles(usage,fs,["rs485","tcpip"],1,"Grid LAN variant optional fields only if confirmed. Battery sign depends on firmware; raw values kept.",
       derived=[{"key":"battery_power","formula":"Use state bit 0x2 or negative current to invert non-negative raw power; see pinned source.","unit":"W","reason":"Cross-command/firmware-specific aggregate not enabled."}] if usage=="battery" else [])
output(8,"Sungrow","SH Series Hybrid Inverter",sps,"FC04 read-only and CDAB 32-bit register encoding.",["Do not enable battery signed derived value or limit commands until model/firmware-specific readback."])
sps=[]
for usage,fs in [("grid",[md("grid_power",5082,"int32s","W",fc=4),md("grid_import_energy",5098,"uint32s","kWh",.1,fc=4)]),("pv",[md("pv_ac_power",5030,"uint32s","W",fc=4),md("pv_energy",5143,"uint32s","kWh",.1,fc=4),md("rated_power",5000,"uint16","W",100,fc=4)])]:
    sps+=profiles(usage,fs,["rs485","tcpip"],1,"SG series; separate grid and PV source register paths.")
output(9,"Sungrow","SG Series Inverter",sps,"FC04 read-only; do not substitute hybrid SH registers.",["Curtailment omitted pending device-specific readback."])
sps=[]
for usage in ["grid","pv","charge"]:
    sign=-1 if usage=="pv" else 1
    fs=[md("active_power",0x16a,"int32","W",sign),md("forward_energy",0x000a,"uint32","kWh",.01),md("reverse_energy",0x0014,"uint32","kWh",.01)]
    fs+=group("phase_current",[0x64,0x65,0x66],"uint16","A",.01)+group("phase_voltage",[0x61,0x62,0x63],"uint16","V",.1)+group("phase_power",[0x164,0x166,0x168],"int32","W",sign)
    sps+=profiles(usage,fs,["rs485"],254,"Default station 254 as upstream; gateway may restrict to <=247, verify and override with actual numeric child address. Not simultaneously connected to inverter meter port.")
output(10,"Sungrow / CHINT","DTSU666 (80 A, Sungrow firmware)",sps,"Firmware-specific map; do not use Huawei variant.",["Default station 254 may be unsupported by some RTU gateways; verify hardware."])
