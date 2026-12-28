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
 return {'task_id':tid,'task_key':t['key'],'version':'1.0.0-offline','name':name,'brand':brand,'model':t['items'][0]['model'],'policy':'免费','source_items':t['items'],'manufacturer_references':refs,'source_license':'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSE','license_exclusions':'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSES/exclusions.md','notes':note,'blockers':['Physical hardware/firmware and formal publication not verified.']+(['Stock Modbus gateway parser can accept short self-consistent PDU and panic; read commands can derive writes; require transport enforcement and validated response proxy before deployment. No native direct mode equivalence claim.'] if tid in ('T065','T066','T067','T068') else ['Only fixed documented read-only HTTP path without query; operator approved network/path allowlist; no live device or control requests.']),'profiles':profiles,'status':{'source_mapping':'pinned source factual read-only mapping','offline':'pending','publication_scope':scope,'platform':'not_performed','hardware':'not_performed','release':'not_performed','control':'disabled'}}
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
VG='https://raw.githubusercontent.com/johanmeijer/grott/master/documentatie/Growatt-Inverter-Modbus-RTU-Protocol-II-V1-24-English-new.pdf'
VM='https://de.growatt.com/upload/file/MIN_2500-4600TL-X_Handbuch_DE_202306.pdf'
# Manufacturer V1.24 MIN family alternate bank; pinned old 35/55 incompatible with V1.24 advertised range.
fields=[f('pv_ac_power_raw',3023,'uint32','W',.1,4,note='Manufacturer V1.24 table high/low word pair. Unsigned raw magnitude only; no reverse-flow interpretation.'),f('generation_total',3051,'uint32','kWh',.1,4),f('ac_frequency',3025,'uint16','Hz',.01,4),f('ac_voltage',3026,'uint16','V',.1,4),f('ac_current',3027,'uint16','A',.1,4)]
p=profile('Growatt MIN TL-X family V1.24','pv-v124-min-rs485','rs485',1,fields,'Vendor V1.24 MIN family section FC04 3000–3124 only; alternative not pinned 35/55. Operator firmware/model/register bank confirmation required before deployment; no automatic fallback or TCP transport inference.',[VG,VM]);output('T089','growatt-min-tlxe','Growatt MIN TL-X family V1.24 alternate draft','Growatt',[p],[VG,VM],'Manufacturer-authored V1.24 protocol pp3/71/72 via public mirror, independent official TL-XE manual for interface. Pinned evcc old 35/55 FC04 conflicts with documented MIN bank; candidate tests vendor alternate only.',['Exact 3000TL-XE firmware not verified, no claim full T089; manufacturer original V1.24 published link unavailable, mirror used for factual addresses only; obtain supported firmware-specific map from vendor. No native TCP claim.'])
VH='https://assets.mikrowechselrichter.eu/hoymiles-dtu-pro-s/en/modbus-documentation-hoymiles-dtu-pro-s-v_1_3.pdf';VP='https://www.hoymiles.com/products/pro-s.html'
# V1.3 read-only 16-bit fields only; 64-bit energy/2-word contradiction held.
ps=[]
for slot,b in [(1,0x38E0),(2,0x3940)]:
 fields=[f('pv_ac_power',b+7,'uint16','W',.1,4),f('grid_frequency',b+0x13,'uint16','Hz',.01,4),f('pv1_voltage',b+0x15,'uint16','V',.1,4),f('pv1_current',b+0x16,'uint16','A',.01,4),f('pv1_power',b+0x17,'uint16','W',.1,4)]
 ps.append(profile('Hoymiles DTU-Pro-S firmware V00.00.22+','inverter-slot-'+str(slot)+'-tcp', 'tcpip',1,fields,'V1.3 exact FC04 single-word map for one configured inverter slot. Must verify stable serial binding out of band for this slot, no scanning, no sum across slots. On-grid PV1 only if installed and reported. Firmware and slot assignment gate.',[VH,VP]))
output('T094','hoymiles-dtu-mb','Hoymiles HMT/HMS DTU-Pro-S V1.3 partial','Hoymiles',ps,[VH,VP],'Manufacturer V1.3 May 2026 public distributor mirror, PDF pp11–13, official product interface Modbus TCP. Two explicit slot profiles, no exact total DTU aggregation.',['No legacy 0x1000 or different DTU variants; V1.3 rows energy list uint64 but 2 regs, width contradiction, omit. Slot identity not validated by stock mapping: exact stable serial verification and freshness/data validity guard required. No formal vendor-hosted register PDF found; manufacturer doc factual map only.'])
# Existing Hoymiles HTTP plugin, not P001, dedup prevents parallel connector.
fields=[{'key':k,'unit':u,'direction':'read','note':'Existing Ahoy 0.8 field-name mapped source; optional if supplied, never fill zero for absence.'} for k,u in [('power_w','W'),('yield_total_kwh','kWh'),('voltage_v','V'),('current_a','A'),('yield_day_wh','Wh'),('temperature_c','°C')]]
p={'profile':'ahoy-v08-inverter-readonly','plugin_dependency':'thingspanel-connector-hoymiles-dtu','existing_source':'3c383a998f1d9b42c9717bca51d3f929dff9ffd4','transport':'local-http','access_point_example':{'source_id':'operator-stable-site-id','base_url':'http://dtu.example.invalid','kind':'ahoy'},'identity':'Discovered serial scoped to stable source_id; never bind index alone','fields':fields,**native('Hoymiles HM/HMS via AhoyDTU 0.8','per-inverter',fields)}
x=document('T093','Hoymiles via AhoyDTU','Hoymiles',[p],['https://ahoydtu.de/doku/en/restapi.html','https://github.com/ThingsPanel/thingspanel-connector-hoymiles-dtu/tree/3c383a998f1d9b42c9717bca51d3f929dff9ffd4'],'Existing approved Hoymiles DTU runtime uses Ahoy 0.8 inventory, index validity/freshness, live field labels, slot detail and repeat inventory check. Reuse directly instead of P001 positional map; original read-only API interoperability only. No source/firmware redistribution; Ahoy firmware CC BY-NC-SA.')
x['blockers']+=['Current official Ahoy branch 43a9d45b returns named objects (Ac.Power) not prior positional ch; existing reader supports version 0.8 only. Firmware confirmation required; no modern schema fallback. Ahoy firmware NC license, independently implemented API interface is not a license grant for redistributing firmware or commercial usage; confirm vendor rights before commercial offering. No hardware/stock platform acceptance.']
(out/'reuse-hoymiles/T093-hoymiles-ahoydtu.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
print('T093 1 profile /6 fields')
