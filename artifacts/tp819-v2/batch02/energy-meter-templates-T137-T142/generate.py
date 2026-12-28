import json,pathlib,hashlib
out=pathlib.Path(__file__).resolve().parent;tasks={t['id']:t for t in json.loads((out/'task-source.json').read_text())['tasks']}
def native(name,pname,fields):
 n=[];l=[]
 for i,f in enumerate(fields):
  desc=f.get('note') or 'Read-only source value; verify exact model before deployment.'
  n.append({'kind':'TELEMETRY','identifier':f['key'],'nameI18n':{'default':f['key']},'descriptionI18n':{'default':desc},'valueType':{'kind':'NUMBER'},'access':{'read':True,'write':False,'observe':True},'unit':f['unit'],'sortOrder':i})
  l.append({'data_identifier':f['key'],'data_name':f['key'],'unit':f['unit'],'data_type':'Number','read_write_flag':'R','description':desc})
 return {'model_draft':{'name':name+' ('+pname+')','descriptionI18n':{'default':'TP819 read-only synthetic fixture draft'},'fields':n},'legacy_thing_model':{'telemetry':l,'attributes':[],'commands':[],'events':[]}}
def modfield(key,address,dt,unit,scale,invalid,desc,fc):
 q=2 if dt.endswith('32') else 1
 eq=f'{key} * ({scale})' if scale!=1 else ''
 if invalid:eq='('+' || '.join(f'{key} == {x}' for x in invalid)+f") ? 'invalid' : ({key} * ({scale}))"
 cmd={'FunctionCode':fc,'StartingAddress':address,'Quantity':q,'Endianess':'BIG','Interval':15,'DataType':dt,'DataIdentifierListStr':key,'EquationListStr':eq,'DecimalPlacesListStr':''}
 return {'key':key,'register':address,'source_encoding':dt,'data_type':dt,'word_order':'BIG','quantity':q,'function_code':fc,'unit':unit,'scale':scale,'invalid_raw_values':invalid,'direction':'read','note':desc,'command':cmd}
def document(tid,name,brand,profiles,refs,note,scope='public'):
 t=tasks[tid]
 return {'task_id':tid,'task_key':t['key'],'version':'1.0.0-offline','name':name,'brand':brand,'model':t['items'][0]['model'],'policy':'免费','source_items':t['items'],'manufacturer_references':refs,'source_license':'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSE','license_exclusions':'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSES/exclusions.md','notes':note,'blockers':['Physical hardware/firmware and formal publication not verified.']+(['Stock Modbus gateway parser can accept short self-consistent PDU and panic; read commands can derive writes; require transport enforcement and validated response proxy before deployment. No native direct mode equivalence claim.'] if tid in ('T065','T066','T067','T068') else ['Explicit operator-approved endpoint and read-only source only; no live device or control requests.']),'profiles':profiles,'status':{'source_mapping':'pinned source factual read-only mapping','offline':'pending','publication_scope':scope,'platform':'not_performed','hardware':'not_performed','release':'not_performed','control':'disabled'}}
MAX='340282346638528859811704183484516925440'
def ff(k,a,u,sign=1,n=''):
 f=modfield(k,a,'float32',u,sign,[],n,4)
 f['command']['EquationListStr']=f"({k} >= -{MAX} && {k} <= {MAX}) ? ({k} * ({sign})) : 'invalid'"
 f['reject_nonfinite']=True
 return f
def u32(k,a,u,s=1,n=''):return modfield(k,a,'uint32',u,s,[],n,3)
def floatfields(usage,three=False,phase=False,reverse=True):
 sign=-1 if usage=='pv' else 1
 fields=[ff('active_power',52 if three else 12,'W',sign,'PV profile reverses source signed power; verify physical direction.'),ff('energy',74 if usage=='pv' else 72,'kWh',n='Device counter; direction according to selected usage.')]
 if reverse:fields.append(ff('return_energy',72 if usage=='pv' else 74,'kWh',n='Opposite direction counter.'))
 if phase:
  for i in range(3):fields.extend([ff(f'voltage_l{i+1}',2*i,'V'),ff(f'current_l{i+1}',6+2*i,'A',n='Raw current magnitude, not fabricated direction.'),ff(f'power_l{i+1}',12+2*i,'W',sign)])
 return fields
def f(k,a,t,u,scale=1,fc=3,endian='BIG',note='',invalid=[]):
 x=modfield(k,a,t,u,scale,invalid,note,fc);x['word_order']=endian;x['command']['Endianess']=endian;return x
def ecoff(k,a,u,scale=1,note=''):
 x=ff(k,a,u,scale,note);x['function_code']=3;x['command']['FunctionCode']=3;return x
def profile(name,pname,tr,slave,fields,notes,refs):
 return {'profile':pname,'manufacturer_model':name,'manufacturer_references':refs,'transport':tr,'default_slave':slave,'notes':notes,'fields':fields,'device_config':{'name':pname,'device_type':'3','protocol_type':'MODBUS_RTU' if tr=='rs485' else 'MODBUS_TCP','device_conn_type':'A','auto_register':0,'protocol_config':{'CommandRawList':[v['command'] for v in fields]}},**native(name,pname,fields)}
def output(tid,slug,name,brand,ps,refs,notes,blockers):
 x=document(tid,name,brand,ps,refs,notes);x['blockers']+=['Stock Modbus read/write and malformed-response guard limitations: no deployment before read-only transport enforcement and validated response proxy; structured candidate only.']+blockers
 (out/'public-modbus'/f'{tid}-{slug}.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n'); print(tid,len(ps),sum(len(p['fields']) for p in ps))
VH='https://github.com/user-attachments/files/16839114/H2-3.6K-S2.single.phase.communication.protocol.-2022.12.02-EN.pdf';VE='https://www.saj-electric.com/hubfs/Guides%20and%20Manuals/eManager/eManager_User_Manual_en.pdf'
# Vendor-authored H2 S2 document factual RO points only; no document redistribution, no sign inference.
ps=[]
for role,fields in [('grid',[f('system_grid_power_raw',0x40AD,'int16','W',1,3,note='Vendor system-grid active power, raw sign retained; positive import convention from pinned upstream requires physical confirmation.'),f('grid_import_energy_l1',0x40FD,'uint32','kWh',.01,3,note='Vendor total system electricity purchased for single-phase exact S2; not multi-phase sum.')]),('pv',[f('pv_total_power',0x40A5,'int16','W',1,3),f('pv_total_energy',0x40C5,'uint32','kWh',.01,3)]),('battery',[f('battery_total_power_raw',0x40A6,'int16','W',1,3,note='Vendor battery total power, raw sign retained.'),f('battery_discharge_energy',0x40D5,'uint32','kWh',.01,3),f('battery_soc',0xA00C,'uint16','%',.01,3,note='BMS battery 1 SOC, not synthesized overall SOC.')])]:
 for z in fields:
  if z['key']=='battery_soc':z['command']['EquationListStr']="(battery_soc >= 0 && battery_soc <= 10000) ? (battery_soc * 0.01) : 'invalid'";z['invalid_raw_values']=[10001,65535]
 ps.append(profile('SAJ H2 3–6K-S2 single-phase',role+'-s2-rs485','rs485',1,fields,'Vendor-authored 2022-12-02 exact H2 single-phase communication document public support attachment, official eManager confirms RS485. No native TCP or alias equivalence. Actual firmware/serial port role and high/low word verification mandatory. No read of write/config points.',[VH,VE]))
output('T140','saj-h2','SAJ H2 3–6K-S2 only','SAJ',ps,[VH,VE],'Exact vendor-authored S2 2022-12-02 read-only facts, not redistributing internal protocol file. Vendor-hosted revision / usage grant not established; draft offline only.',['Do not claim rights/compatibility for Ampere.StoragePro/HS2/other H2, no aggregate multi-phase or sign derivation. Manufacturer-supported external reader and firmware confirmation required. No control.'])
VR='https://api.library.loxone.com/downloader/file/100/SAJ%2520Modbus%25C2%25A0Protocol_EN_R5.pdf';VO='https://www.saj-electric.com/hubfs/crm-properties-file-values/R5-%283K-12K%29-T2-15_User_Manual_en_EU-1.pdf'
fields=[f('inverter_ac_active_power',0x0113,'uint16','W',1,3),f('generation_total_energy',0x0131,'uint32','kWh',.01,3)]
ps=[profile('SAJ R5 single/three phase on-grid','pv-rs485','rs485',1,fields,'Manufacturer R5 protocol rendered distributor public library p6–7, exact pinned evcc two RO fields. Actual model, serial and high-word order must be verified; 9600 8N1 source default, user supplies unit ID. No control or alternate variant map.',[VR,VO])]
output('T141','saj-r5','SAJ R5','SAJ',ps,[VR,VO],'Vendor-authored R5 register table public Loxone distributor library, direct source PDF download failed but indexed exact rows 0x0113/0x0131 match pinned source; primary vendor user manual establishes RTU.',['Manufacturer-hosted exact register file unavailable; confirm actual firmware and word order. No TCP or other inverter model equivalence.'])
VS='https://sax-power.net/wp-content/uploads/2026/11/Installationsanleitung_58kWh_EN.pdf';VF='https://www.tinkerunity.org/applications/core/interface/file/attachment.php?id=4467&key=750546176921f27a0dcf4038c293f4cb'
def bias(key,a):
 x=f(key,a,'uint16','W',1,3,note='Raw unsigned bias 16384 per pinned evcc and public SAX interface note; preserve signed result only, verify real orientation and firmware.');x['offset']=-16384;x['command']['EquationListStr']=f'{key} - 16384';return x
soc=f('battery_soc',46,'uint16','%',1,3,note='Vendor measured SOC in percent.');soc['command']['EquationListStr']="(battery_soc >= 0 && battery_soc <= 100) ? battery_soc : 'invalid'";soc['invalid_raw_values']=[101,65535]
ps=[profile('SAX Power Home (Plus)','grid-basic-read-only','tcpip',64,[bias('smart_meter_power_raw',48)],'Existing authorized Basic mode only, with connected smart meter. Never switch mode, issue setpoints, alter power limit or enable remote control. Basic mode expects external setpoints; do not activate it for monitoring.',[VS,VF]),profile('SAX Power Home (Plus)','battery-basic-read-only','tcpip',64,[bias('storage_power_raw',47),soc],'Existing authorized Basic mode only, monitor independently; no writes/heartbeat/setpoint. Sign orientation and zero-bias confirm with actual firmware.',[VS,VF])]
output('T142','sax','SAX Power Home (Plus)','SAX',ps,[VS,VF],'Official SAX installation manual 2026 sections12.2–12.3 confirms exact FC03 unit64 and register46–48; public SAX interface note and pinned evcc offset16384. Native structured bias expression validated. No control.',['Do not activate Basic mode merely for monitoring (mode waits for external setpoints). Only preconfigured safe operator-authorized installation; remote-control state must remain unchanged. The offset reference is a public mirror; latest official table confirms addresses/types not bias, firmware/offset/sign/hardware verification required. Extended SunSpec not claimed.'])
