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
E='https://github.com/user-attachments/files/16822163/sofarhyd-es-me3000sp-modbus-protocol.pdf'
EG='https://www.photovoltaikforum.com/core/attachment/452254-sofar-modbus-user-guide-2023-07-23-pdf/'
G='https://devicelib.my-gekko.com/download_docu.php?ext=pdf&fname=Sofar+Solar+HYD%2FBTS-5K+10-10.24+Registerlist&id_pk=75'
GM='https://downloads.sofarsolar.eu/wp-content/uploads/sofar/Manuals/EN/_Achive/HYD%205-20KTL-3PH_User%20Manual_2023-11-03_V10.0_en-EU.pdf'
def soc(a):
 x=f('battery_soc',a,'uint16','%',1,3,note='Measured pack SOC, 0..100%; not total SOC.',invalid=[101,65535]);x['command']['EquationListStr']="(battery_soc >= 0 && battery_soc <= 100) ? battery_soc : 'invalid'";return x
ps=[]
for role,fields in [('grid',[f('grid_power_raw_export_positive',0x0212,'int16','W',10,3,note='Vendor exact 16-bit 0.01kW, export positive; upstream int32 and scale differ; not evcc-equivalent.'),f('grid_current_l1',0x0207,'int16','A',.01,3),f('grid_import_energy',0x0220,'uint32','kWh',1,3,note='Document high/low words, exact 1kWh.')]),('pv',[f('pv_generation_power_raw',0x0215,'int16','W',10,3,note='Vendor exact int16, 0.01kW; upstream disagrees on dtype and W conversion.'),f('generation_total',0x021c,'uint32','kWh',1,3)]),('battery',[f('battery_power_raw_charge_positive',0x020d,'int16','W',10,3,note='Vendor source charging positive, discharging negative; raw sign.'),soc(0x0210)])]:
 ps.append(profile('SOFAR HYD 3000–6000-ES old hybrid protocol V1.04 only',role+'-rs485','rs485',1,fields,'Vendor 2019 V1.04 physical layer RTU, guide old HYD ES family mapping. No other SOFAR/ZCS alias claim, actual firmware required, source sign retained. No remote mode.',[E,EG]))
output('T173','sofar-old-hybrid','SOFAR old HYD ES read-only subset','SOFAR',ps,[E,EG],'Vendor-authored 2019 V1.04 public attachment fact re-modeling; explicit conflicts with evcc grid and PV encoding/scale. Grid L2/L3 are reserved per v1.04, omitted. Vendor permission and exact deployed firmware pending; no original doc redistribution.',['Generic generation and ZCS variants not proven; no TCP/logger/other model mapping. No additional phase currents or control.'])
ps=[]
gf=[f('pcc_active_power_raw_export_positive',0x0488,'int16','W',10,3,note='Export positive from vendor, no reversal.'),f('grid_purchase_energy',0x068e,'uint32','kWh',.1,3)]
for phase,cur,powr in [('r',0x0492,0x0493),('s',0x049d,0x049e),('t',0x04a8,0x04a9)]:gf.extend([f('pcc_current_'+phase,cur,'uint16','A',.01,3),f('pcc_power_'+phase,powr,'int16','W',10,3,note='Raw signed phase power; confirm physical phase/sign.')])
pf=[f('pv'+str(i)+'_power',a,'uint16','W',10,3,note='Independent string measurement, no sum; unconnected strings may be unavailable.') for i,a in enumerate([0x0586,0x0589,0x058c],1)]+[f('generation_total',0x0686,'uint32','kWh',.1,3)]
bf=[f('pack1_power_raw_charge_positive',0x0606,'int16','W',10,3,note='Vendor pack1 measured charge positive, discharge negative.'),soc(0x0608)]
for role,fs in [('grid',gf),('pv',pf),('battery',bf)]:ps.append(profile('SOFAR HYD 5–20K-3PH / HYD3–6K-EP',role+'-rs485','rs485',1,fs,'Vendor-authored external mirror 2020-11-23 / 2021-01-05 FC03 RTU high-word first. Actual firmware, channel presence, exact battery tower and read-only interface require confirmation.',[G,GM,EG]))
output('T174','sofar-g3','SOFAR HYD 5–20K-3PH / HYD3–6K-EP only','SOFAR',ps,[G,GM,EG],'Vendor-authored public distributor-hosted table explicitly identifies these model families. PV4 discrepancy: upstream 0x058E is vendor current, power documented at 0x058F; both omitted, no sum. No extrapolation to 80–136KTL or 5–24KTL-G3. Only pack1.',['Vendor-hosted distribution grant not verified; no TCP logger (8899 not established as plain TCP by vendor), no higher packs, no mask inference, no unsupported variants or controls.'])
S='https://knowledge-center.solaredge.com/sites/kc/files/sunspec-implementation-technical-note.pdf'
ps=[]
for model in [101,103]:
 fields=[{'key':f'm{model}_1_'+k,'source_model':model,'source_point':k,'unit':u,'direction':'read','note':'Raw inverter AC output or phase current, not battery-adjusted PV; exact source unit, no Wh conversion.'} for k,u in [('W','W'),('WH','Wh')]+[(f'Aph{x}','A') for x in ('A' if model==101 else 'ABC')]]
 n=f'SolarEdge non-hybrid inverter model {model}'
 p={'profile':f'inverter-model{model}-tcp','transport':'sunspec-modbus-tcp','manufacturer_model':n,'model_id':model,'default_slave':1,'access_point_example':{'source_id':'operator-approved-single-inverter','host':'inverter.example.invalid','port':1502,'unit_id':1,'base_address':40000},'plugin_dependency':'thingspanel-plugin-sunspec','exact_reader_source':'08d84a9f4c3f82cf52ec57494909651aba4037f1','fields':fields,**native(n,f'inverter-model{model}',fields)}
 ps.append(p)
x=document('T177','SolarEdge non-hybrid inverter only','SolarEdge',ps,[S],'Official v3.3 October 2026 inverter monitoring models 101/103, open SunSpec read-only FC03; native exact reader. Single inverter without downstream meter Common chain only; no cloud/Solar API or power limitation. Vendor PDF fetch 403 but official indexed table precise.')
x['blockers']+=['Existing reader rejects duplicate common model; official downstream meter map includes extra Common blocks, so grid meter subdevice not supported in this draft. No multi-session, no separate concurrent poller, no 102 model alias. Stock zero accumulator omitted. Curtailment and feed-in limitation source items entirely excluded.']
(out/'reuse-sunspec'/'T177-solaredge-inverter.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n');print('T177',len(ps),sum(len(p['fields']) for p in ps))
M='https://solaranzeige.de/phpBB3/download/MQTT%20Informationen%20zur%20Solaranzeige.pdf'; MF='https://www.solaranzeige.de/viewtopic.php?t=2624'
fields=[{'key':'grid_power_raw','unit':'W','direction':'read','source_topic':'einspeisung_bezug','note':'Raw signed scalar; pinned upstream sign inversion not adopted until exact configured regulator sign confirmed.'},{'key':'pv_power_raw','unit':'W','direction':'read','source_topic':'pv_leistung','note':'Raw scalar PV power; exact configured regulator must expose W, no inferred additional fields.'}]
p={'profile':'solaranzeige-exact-scalar-topics','manufacturer_model':'Solaranzeige local MQTT','transport':'mqtt-external-read-only','fields':fields,**native('Solaranzeige','mqtt',fields)}
x=document('T175','Solaranzeige local MQTT scalar topic candidate','Solaranzeige',[p],[M,MF],'Publisher official MQTT document V1.3 namespace/variable selection; project support example independently corroborates the two exact scalar topics; pinned MIT evcc mapping. No vendor documentation redistribution.')
x['blockers']+=['Unit/sign of actual regulator and cadence must be confirmed; no externally subscribing native MQTT relay proven. Existing inbound topic remap cannot shape raw scalars. Pure mapper not connector. No retained messages, require exact configured prefix.']
(out/'reuse-mqtt'/'T175-solaranzeige-mqtt.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n');print('T175',1,2)
