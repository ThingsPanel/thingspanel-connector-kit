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
V73='https://ferroamp.com/wp-content/uploads/2023/04/Ferroamp-Modbus-TCP-Specification-RevD-2.pdf'
VF='https://cdn.findernet.com/app/uploads/Modbus-7M24-7M38_v2_30062021.pdf'
VS='https://www.solakon.de/cdn/shop/files/Solakon_ONE_Modbus_Protokoll_02_26.pdf?v=14366844449161415323'
def profile(name,pname,tr,slave,fields,notes,refs):
 return {'profile':pname,'manufacturer_model':name,'manufacturer_references':refs,'transport':tr,'default_slave':slave,'notes':notes,'fields':fields,'device_config':{'name':pname,'device_type':'3','protocol_type':'MODBUS_RTU' if tr=='rs485' else 'MODBUS_TCP','device_conn_type':'A','auto_register':0,'protocol_config':{'CommandRawList':[v['command'] for v in fields]}},**native(name,pname,fields)}
def output(tid,slug,name,brand,ps,refs,notes,blockers):
 x=document(tid,name,brand,ps,refs,notes);x['blockers']+=['Stock Modbus read/write and malformed-response guard limitations: no deployment before read-only transport enforcement and validated response proxy; structured candidate only.']+blockers
 (out/'public-modbus'/f'{tid}-{slug}.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n'); print(tid,len(ps),sum(len(p['fields']) for p in ps))
def ferro(k,a,u,s=1,n=''):
 x=ff(k,a,u,s,n);x['word_order']='CDAB';x['command']['Endianess']='CDAB';return x
ps=[]
fields=[ferro('grid_active_power',3100,'W',1000,'Grid CT measured signed raw kW times 1000; verify CT orientation.'),ferro('grid_import_energy',3068,'kWh'),ferro('grid_export_energy',3064,'kWh')]
for i,a in enumerate([3112,3116,3120],1):fields.append(ferro(f'grid_active_current_l{i}',a,'A',n='Signed active current, not RMS magnitude.'))
for i,a in enumerate([2032,2036,2040],1):fields.append(ferro(f'grid_voltage_l{i}',a,'V',n='RevD table exact wire offset; introductory example differs by one; verify actual firmware.'))
ps.append(profile('Ferroamp EnergyHub','grid-ct-tcp','tcpip',1,fields,'Ethernet-only Modbus enabled by authorized installer. RevD FC04 low-word first, no write commands.',[V73]))
ps.append(profile('Ferroamp EnergyHub','pv-raw-tcp','tcpip',1,[ferro('solar_output_power',5100,'W',1000),ferro('solar_energy',5064,'kWh')],'RevD solar section read-only, actual solar string installation required.',[V73]))
x=ferro('battery_soc',6016,'%');x['command']['EquationListStr']="(battery_soc >= 0 && battery_soc <= 100) ? battery_soc : 'invalid'";x['invalid_raw_values']=[101,-1]
ps.append(profile('Ferroamp EnergyHub','battery-soc-capacity-only-tcp','tcpip',1,[x,ferro('battery_rated_capacity',6008,'kWh')],'RevD aggregate battery SOC+capacity only; no guessed battery energy direction or output power.',[V73]))
output('T073','ferroamp-energyhub','Ferroamp EnergyHub','Ferroamp',ps,[V73],'RevD sections 3, 6.2, 6.5, 6.7 source; FC04 low-word IEEE754, address from table.',['Battery power unit in RevD kWh inconsistent with power label and upstream kW; direction of cumulative 6064/6068 disagrees with pins; omit both until vendor/real hardware confirms. Voltage section example vs table offset discrepancy hardware gate.'])
for tid,slug,model,phase in [('T074','finder-7m24','Finder 7M.24.8.230.0210',False),('T075','finder-7m38','Finder 7M.38.8.400.0212',True)]:
 ps=[]
 for usage in ['grid','pv','charge']:
  sign=-1 if usage=='pv' else 1
  fields=[ff('active_power',2536,'W',sign,'Finder IEEE754 FC04 table, invert for PV profile only.'),ff('energy',2756 if usage=='pv' else 2752,'kWh',.001,'Wh to kWh; role according to selected usage (n1 import/n3 export from pinned mbmd).'),ff('return_energy',2752 if usage=='pv' else 2756,'kWh',.001)]
  if phase:
   for i in range(3): fields += [ff(f'voltage_l{i+1}',2500+2*i,'V'),ff(f'current_l{i+1}',2516+2*i,'A',n='Raw current magnitude; not sign-inverted on PV because no source direction evidence.'),ff(f'power_l{i+1}',2530+2*i,'W',sign)]
  ps.append(profile(model,usage+'-rs485','rs485',33,fields,'RS485; exact RTU variants only. 33 manufacturer factory slave; pinned template uses 1 as example, operator must set actual existing address. Verify actual baud/parity/stop bits; 7M24 manufacturer RTU default 19200 8N2. No configuration writes. Vendor 30000-base wire offset.',[VF]))
 output(tid,slug,model,'Finder',ps,[VF,'https://cdn.findernet.com/app/uploads/IB7M24EN.pdf' if tid=='T074' else 'https://cdn.findernet.com/en/worldwide/cases/energy-monitoring-with-opta-and-smart-energy-meters-in-industry-5-0/'],'Finder public 2021-06-30 communication protocol IEEE754 rows + pinned evcc mbmd af19f17edbe0. No source code copied.',['Actual RTU-capable stock gateway and meter wiring/serial/variant/word-order confirmation required.'])
# Solakon documented subset only; exact physical family alias and aggregate SOC held.
ps=[]
fields=[f('grid_active_power',39168,'int32','W',-1,3,note='Vendor raw positive export, negative import; profile invert to positive import.'),f('grid_import_energy',39617,'uint32','kWh',.01,3)]
for i,a in enumerate([39123,39124,39125],1):fields.append(f(f'grid_voltage_l{i}',a,'int16','V',.1,3))
for i,a in enumerate([39126,39128,39130],1):fields.append(f(f'grid_current_l{i}',a,'int32','A',.001,3,note='Raw source signed value; verify phase and direction.'))
ps.append(profile('Solakon ONE','grid-tcp','tcpip',1,fields,'Official Solakon ONE gateway documented TCP only, literal wire addresses from pinned template. Exact firmware and word order must be validated.',[VS]))
ps.append(profile('Solakon ONE','pv-tcp','tcpip',1,[f('pv_input_power',39118,'int32','W',1,3,note='kW value divided by 1000 documented; raw integer directly W.'),f('pv_generation_energy',39149,'uint32','kWh',.01,3)],'Vendor documented read-only PV input, no AC output inference.',[VS]))
ps.append(profile('Solakon ONE','battery-raw-tcp','tcpip',1,[f('battery_combined_power_raw',39237,'int32','W',1,3,note='Vendor no sign direction documented for combined power; preserve raw sign, no charge/discharge interpretation.'),f('battery_discharge_energy',39609,'uint32','kWh',.01,3)],'Raw combined power and discharge total only; aggregate SOC missing official row.',[VS]))
output('T076','fox-ess-avocado','Solakon ONE (partial of four-model task)','Solakon',ps,[VS,'https://serviceportal.solakon.de/help/kategorie/speicher/modbus-tcp-beim-solakon-one-einrichten-und-nutzen'],'Public vendor v02/26 table2-4 confirms RO subset; pinned evcc provides FC03 and high-word decoding, no write map.',['FoxESS Avocado, MQ2200 and Tepto Avocado Pro same firmware/map not independently verified; excluded. No RTU mode claim. SOC 39424 absent in vendor document; no guessed replacement. Word-order hardware verification required.'])
VE='https://esphome.io/components/sensor/dlms_meter/'
VA='https://esphome.io/components/api/'
ps=[]
for i,(obj,name,unit,obis) in enumerate([('active_power_taken_from_grid','Active power taken from grid','W','1.0.1.7.0.255'),('active_power_put_into_grid','Active power put into grid','W','1.0.2.7.0.255'),('active_energy_taken_from_grid','Active energy taken from grid','Wh','1.0.1.8.0.255')]+[(f'current_l{i}',f'Current L{i}','A',None) for i in range(1,4)]+[(f'voltage_l{i}',f'Voltage L{i}','V',None) for i in range(1,4)]):
 fields=[{'key':'value','unit':unit,'direction':'read','note':'Actual discovered Native API sensor, value in source unit; unit mismatch requires operator correction, no silent scaling.'}];ps.append({'profile':obj,'transport':'esphome-native-api','plugin_dependency':'thingspanel-plugin-esphome','entity_selector':{'object_id_hint':obj,'entity_name_hint':name,'unit_required':unit,'obis_reference':obis,'binding_id':'select discovered sensor:<key>; never hardcode fixture key'},'fields':fields,**native('ESPHome DLMS Meter Austria',obj,fields)})
x=document('T071','ESPHome DLMS Meter Austria','ESPHome',ps,[VE,VA,'https://esphome.io/web-api/index.html'],'Exact pinned evcc source identifies nine sensors. Existing authenticated org repo thingspanel-plugin-esphome d9ffacc150159e1448fce87bfc48a924e0540755 maps each Native API entity to separate logical device with value/unit. No new DLMS runtime, no HTTP fallback, no key acquisition. The object/name labels are hints; operator must select matching actual discovered stable key and verify unit.')
x['blockers']+=['Native API must be enabled with authorized credentials where required; no scanning or direct smart meter DLMS requests. Existing integration emits per-entity raw value; no atomic net power subtraction and no automatic Wh->kWh conversion. Native profile is raw Wh only; task-level aggregated grid record remains held. Firmware-specific web path split irrelevant to native API. Hardware and stock platform deployment untested.']
(out/'public-esphome/T071-esphome-dlms-austria.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
V72='https://support.everhome.cloud/en-US/kb/article/36/ecotracker-local-api'
def hf(key,path,unit,scale=1,note=''):return {'key':key,'path':path,'unit':unit,'scale':scale,'required':True,'direction':'read','note':note}
specs=[('grid-core',[hf('grid_power','/power','W',1,'Positive import, negative feed-in per vendor.')],{'power':-345}),('grid-meter-counters-optional',[hf('grid_power','/power','W'),hf('import_energy','/energyCounterIn','kWh',.001),hf('export_energy','/energyCounterOut','kWh',.001)],{'power':-345,'energyCounterIn':82000,'energyCounterOut':12000}),('grid-three-phase-optional',[hf('grid_power','/power','W')]+[hf(f'power_l{i}',f'/powerPhase{i}','W') for i in range(1,4)],{'power':-33,'powerPhase1':-12,'powerPhase2':45,'powerPhase3':-66})]
ps=[];cases={}
for name,fields,payload in specs:
 cfg={'endpoint':'http://ecotracker.example.invalid/v1/json','auth':{'type':'none'},'interval_seconds':15,'records_path':'','static_device_id':'operator-configured-ecotracker-id','fields':[{**{'key':x['key'],'path':x['path'],'unit':x['unit']},**({'scale':x['scale']} if x['scale']!=1 else {})} for x in fields]}
 assert len(json.dumps({'poll_config':cfg},separators=(',',':')))<999
 ps.append({'profile':name,'transport':'http','fields':fields,'poll_config':cfg,'plugin_dependency':'thingspanel-connector-http-poll','notes':'Local HTTP server enabled; vendor no auth on endpoint. Operator approved target CIDR and no public exposure. Optional modes only if every configured field is explicitly present; no fabrication.',**native('Everhome EcoTracker',name,fields)})
 vals=lambda p:{x['key']:p[x['path'][1:]]*x['scale'] for x in fields};zero={k:0 for k in payload};missing=payload.copy();missing.pop(fields[0]['path'][1:]);null={**payload,fields[-1]['path'][1:]:None}; cases[name]={'normal':{'payload':payload,'expected':vals(payload)},'zero':{'payload':zero,'expected':vals(zero)},'missing':{'payload':missing,'reject':True},'null':{'payload':null,'reject':True}}
x=document('T072','Everhome EcoTracker','Everhome',ps,[V72],'Official vendor local HTTP GET /v1/json. Task baseline power and optional meter supported counters/phase values separate; source agePower unit not documented, no false freshness assertion.')
x['blockers']+=['AgePower freshness unit unavailable; require explicit external freshness/availability policy before deployment; no fabricated meter fields, no auth or TLS invented, local network only.']
(out/'public-http/T072-everhome-ecotracker.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n');(out/'public-http/fixtures/T072.json').write_text(json.dumps(cases,indent=2)+'\n')
print('T071',9,'T072',len(ps),sum(len(p['fields']) for p in ps))
