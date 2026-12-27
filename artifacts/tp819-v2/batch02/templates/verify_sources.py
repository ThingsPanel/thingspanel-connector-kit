#!/usr/bin/env python3
"""Verify pinned source constants, read call and conversions; store source line/hash evidence."""
import hashlib,re,json,pathlib,sys
here=pathlib.Path(__file__).parent
src=pathlib.Path(sys.argv[1])
base="https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/"
# Field key prefixes: source constant, constant address, read FC/word width and exact decoder markers.
rules={
"T011":("evsedin",{"cp_status_raw":("evseRegStatus",1002,3,1,"binary.BigEndian.Uint16"),"configured_current_raw":("evseRegCurrent",1000,3,1,"binary.BigEndian.Uint16"),"firmware_raw":("evseRegFirmware",1005,3,1,"ReadHoldingRegisters")}),
"T015":("obo",{"cp_status_raw":("oboRegStatus",11,3,1,"binary.BigEndian.Uint16"),"enable_state_raw":("oboRegEnable",5,3,1,"binary.BigEndian.Uint16"),"timeout_config_raw":("oboRegTimeout",28,3,1,"ReadHoldingRegisters")}),
"T017":("openwb-2.0",{"active_power":("openwbRegPower",10100,4,2,"int32(binary.BigEndian.Uint32(b))"),"import_energy":("openwbRegImport",10102,4,2,"float64(binary.BigEndian.Uint32(b)) / 1e3"),"plugged_raw":("openwbRegPlugged",10114,4,1,"binary.BigEndian.Uint16(b) == 1"),"charging_raw":("openwbRegCharging",10115,4,1,"binary.BigEndian.Uint16(b) == 1"),"phase_voltage":("openwbRegVoltages",10104,4,1,"float64(int16(binary.BigEndian.Uint16(b[2*i:]))) / 100"),"phase_current":("openwbRegCurrents",10107,4,1,"float64(int16(binary.BigEndian.Uint16(b[2*i:]))) / 100")}),
"T019":("phoenix-charx",{"controller_count":("charxRegNumControllers",114,3,1,"encoding.Uint16(b)"),"cp_status_word":("charxRegStatus",299,3,1,"string(b[0])"),"configured_max_current":("charxRegMaxCurrent",301,3,1,"encoding.Uint16(b)"),"charge_duration":("charxRegChargeTime",287,3,2,"encoding.Uint32(b)"),"connection_duration":("charxRegConnectionTime",285,3,2,"encoding.Uint32(b)"),"meter_type_raw":("charxRegMeter",112,3,1,"encoding.Uint16(b)"),"active_power":("charxRegPower",244,3,2,"float64(encoding.Int32(b)) / 1e3"),"phase_voltage":("charxRegVoltages",232,3,2,"float64(encoding.Int32(b[4*i:])) / 1e3"),"phase_current":("charxRegCurrents",238,3,2,"float64(encoding.Int32(b[4*i:])) / 1e3")}),
"T020":("phoenix-em-eth",{"cp_status_word":("phxEMEthRegStatus",100,4,1,"string(b[1])"),"charge_duration":("phxEMEthRegChargeTime",102,4,2,"encoding.Uint32LswFirst(b)"),"configured_max_current":("phxEMEthRegMaxCurrent",300,3,1,"encoding.Uint16(b)"),"active_power":("phxEMEthRegPower",120,4,2,"float64(encoding.Int32LswFirst(b)*1e3) * phxEMEthSF"),"energy":("phxEMEthRegEnergy",128,4,2,"float64(encoding.Uint32LswFirst(b)) * phxEMEthSF"),"phase_voltage":("phxEMEthRegVoltages",108,4,2,"getPhaseValues(phxEMEthRegVoltages, phxEMEthSF)"),"phase_current":("phxEMEthRegCurrents",114,4,2,"getPhaseValues(phxEMEthRegCurrents, 0.001)")}),
"T021":("phoenix-ev-ser",{"cp_status_word":("phxEVSerRegStatus",24000,4,1,"string(b[0])")})}
out={}
def evidence(path,url):
 b=path.read_bytes();assert b;assert not re.search(r'(?im)^\s*(?://\s*)?(?:sponsor|sponsorship):\s*true|^\s*//.*NOT covered by the MIT License',b.decode());return {"url":url,"sha256":hashlib.sha256(b).hexdigest()}
for file in sorted(here.glob("T*.json")):
 d=json.loads(file.read_text());tid=d['task_id'];name=d['task_key'].split('/')[-1];yaml=src/(name+".yaml")
 ev={"sources":[evidence(yaml,d['source_items'][0]['link'])],"registers":[]}
 if tid=="T014":
  lines=yaml.read_text().splitlines()
  for p in d["profiles"]:
   for f in p["fields"]:
    hits=[n+1 for n,l in enumerate(lines) if re.search(r'address:\s*'+str(f["register"])+r'\b',l) and "type: holding" in "\n".join(lines[n:n+4]) and "decode: uint16" in "\n".join(lines[n:n+4])]
    assert hits and f["function_code"]==3;ev["registers"].append({"profile":p["profile"],"key":f["key"],"address":f["register"],"source_line":hits})
 else:
  driver,rs=rules[tid];go=src/("charger-"+driver+".go");ev["sources"].append(evidence(go,base+"charger/"+driver+".go"));s=go.read_text();lines=s.splitlines()
  if tid=="T017":assert "(connector - 1) * 100" in s
  if tid=="T019":assert "wb.connector*charxOffset + reg" in s and re.search(r'charxOffset\s*=\s*1000',s)
  for p in d["profiles"]:
   for f in p["fields"]:
    key=f["key"];ph=re.match(r"(phase_(?:current|voltage))_(\d)$",key)
    k=ph[1] if ph else key
    const,addr,fc,count,marker=rs[k]
    assert re.search(r'\b'+const+r'\s*=\s*'+str(addr)+r'\b',s) and marker in s
    off=0
    if tid=="T017":off=(int(p["profile"].split("-")[1])-1)*100
    if tid=="T019" and k!="controller_count":off=int(p["profile"].split("-")[1])*1000
    if ph:off+=(int(ph[2])-1)*count
    assert f["register"]==addr+off and f["quantity"]==count and f["function_code"]==fc
    read="ReadHoldingRegisters" if fc==3 else "ReadInputRegisters"
    assert read in s
    hits=[i+1 for i,l in enumerate(lines) if const in l or marker in l]
    ev["registers"].append({"profile":p["profile"],"key":key,"address":f["register"],"constant":const,"decoder_marker":marker,"source_lines":hits})
 out[tid]=ev
(here/"source-evidence.json").write_text(json.dumps(out,ensure_ascii=False,indent=2)+"\n")
print(len(out),"templates; fields",sum(len(v["registers"]) for v in out.values()))
