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
def hf(key,path,unit,scale=1,note=''):return {'key':key,'path':path,'unit':unit,'scale':scale,'required':True,'direction':'read','note':note}
def profileHTTP(name,role,uri,fields,notes,mode='http'):
 cfg={'endpoint':uri,'auth':{'type':'none'},'interval_seconds':15,'records_path':'','static_device_id':'operator-assigned-device','fields':[{**{'key':x['key'],'path':x['path'],'unit':x['unit']},**({'scale':x['scale']} if x['scale']!=1 else {})} for x in fields]}
 assert len(json.dumps({'poll_config':cfg},separators=(',',':')))<999
 return {'profile':role,'transport':mode,'fields':fields,'poll_config':cfg,'plugin_dependency':'thingspanel-connector-http-poll','notes':notes,**native(name,role,fields)}
def writeHTTP(tid,slug,name,brand,refs,notes,blocks,profiles,cases):
 x=document(tid,name,brand,profiles,refs,notes);x['blockers']+=blocks
 (out/'public-http'/f'{tid}-{slug}.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
 (out/'public-http'/'fixtures'/f'{tid}.json').write_text(json.dumps(cases,ensure_ascii=False,indent=2)+'\n')
V='https://github.com/SunEnergyXT/SunEnergyXT-500-Series/blob/950d9d6981c3493bc652ee056eccb54c84924ffc/API.en.md'
ps=[];cases={}
for role,fs,src in [('grid-port',[hf('grid_port_power_import_positive','/state/reported/GP','W',-1,'Document GP export-positive; only site-grid if actual external meter topology verified.')],{'GP':-345}),('pv',[hf('pv_input_power','/state/reported/PV','W',1,'DC PV input power, not AC generation.')],{'PV':735}),('battery',[hf('battery_power_discharge_positive','/state/reported/BP','W',-1,'Vendor charge-positive raw reversed to discharge-positive.'),hf('system_soc','/state/reported/SC','%',1,'Vendor total SOC; runtime does not enforce valid 0..100; deploy gate held.')],{'BP':-123,'SC':54})]:
 p=profileHTTP('SunEnergyXT 500 / 500 PRO',role,'http://sunenergyxt.example.invalid/read',fs,'Existing configured local read service only; never enable local mode or change zero feed-in. Operator confirms exact model, port, authorized endpoint CIDR and current firmware.')
 ps.append(p)
 payload=lambda x:{'state':{'reported':x}}
 expected=lambda x:{f['key']:x[f['path'].split('/')[-1]]*f['scale'] for f in fs}
 cases[role]={'normal':{'payload':payload(src),'expected':expected(src)},'zero':{'payload':payload({k:0 for k in src}),'expected':expected({k:0 for k in src})},'missing':{'payload':payload({}), 'reject':True},'null':{'payload':payload({k:None for k in src}),'reject':True},'desired_only':{'payload':{'state':{'desired':src}},'reject':True}}
writeHTTP('T200','sunenergyxt-500','SunEnergyXT 500 / 500 PRO','SunEnergyXT',[V],'Public manufacturer MIT repository documented local GET /read, stable business fields under state.reported. No write/control/capacity/setpoint; one actual head unit only. Source auth not specified in stable docs, no credentials guessed.',['Never turn on local mode merely for monitoring because this changes cloud control availability. Only authorized existing endpoint. GP is raw grid-port power, site grid meter/external topology not inferred. SOC range guard/physical freshness and actual auth/model/firmware remain deployment blockers.'],ps,cases)
V1='https://tasmota.github.io/docs/devices/Sonoff-Pow-R2/';V2='https://tasmota.github.io/docs/Commands/';V3='https://tasmota.github.io/docs/MQTT/'
fs=[hf('power_raw','/StatusSNS/ENERGY/Power','W',note='Raw single phase signed measured meter power, no grid/PV identity inferred.'),hf('energy_total','/StatusSNS/ENERGY/Total','kWh'),hf('voltage','/StatusSNS/ENERGY/Voltage','V'),hf('current','/StatusSNS/ENERGY/Current','A')]
p=profileHTTP('Tasmota single-phase ENERGY schema','status8-read-only','http://tasmota.example.invalid/cm?cmnd=Status%208',fs,'Fixture only; documented Status 8 telemetry query, never other commands. Protected devices expect query credentials, unacceptable to P001; no real deployment without existing operator-secured fixed read adapter.')
src={'Power':-8,'Total':24.75,'Voltage':230.2,'Current':.12}
payload=lambda x:{'StatusSNS':{'ENERGY':x}}
expected=lambda x:{f['key']:x[f['path'].split('/')[-1]] for f in fs}
cases={'status8-read-only':{'normal':{'payload':payload(src),'expected':expected(src)},'zero':{'payload':payload({k:0 for k in src}), 'expected':expected({k:0 for k in src})},'missing':{'payload':payload({}),'reject':True},'null':{'payload':payload({k:None for k in src}),'reject':True},'other_schema':{'payload':{'StatusSNS':{'SML':src}},'reject':True}}}
writeHTTP('T202','tasmota-status8','Tasmota single-phase ENERGY schema only','Tasmota',[V1,V2,V3],'Original HTTP task; official Status 8 single-phase source facts. Existing Tasmota MQTT runtime preferred for actual authorized read telemetry, alternate profile separately in reuse-mqtt.',['No user/password-in-query, no turning off WebPassword. Source official HTTP protected device requires plaintext query password unsupported by P001. No arbitrary GET command, no charger relay, no SML arbitrary descriptor/channel inference. No actual endpoint contact.'],[p],cases)
mfields=[{'key':'p_'+('ENERGY/'+v).encode().hex(),'unit':u,'source_path':'ENERGY/'+v,'direction':'read','note':'Actual MQTT flattened raw numeric ENERGY shape; no signed grid/PV or charger role inference.'} for v,u in [('Power','W'),('Total','kWh'),('Voltage','V'),('Current','A')]]
mp={'profile':'mqtt-native-energy-read-only','transport':'mqtt-existing','fields':mfields,'plugin_dependency':'thingspanel-connector-tasmota','exact_source':'9b44f1cca42547a15423f720eef3774561514fa5',**native('Tasmota single-phase ENERGY','mqtt-native-energy',mfields)}
x=document('T202','Tasmota existing MQTT alternative','Tasmota',[mp],[V1,V2,V3],'Existing Tasmota MQTT reader supports authorized discovery + live SENSOR frame, not original HTTP interface, partial reuse option only.');x['blockers']+=['Source must publish live SENSOR in bounded sample window with authorized discovery/ACL/prefix. Not an HTTP substitution, no SML fields or switch command.']
(out/'reuse-mqtt'/'T202-tasmota-mqtt.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
S='https://docs.stromleser.de/en/docs/stromleser-one/integrations/stromleser-one-local-api'
sfields=[{'key':'grid_net_power','unit':'W','source_obis':'16.7.0','direction':'read','note':'Official import positive, export negative; no sign ambiguity fallback.'},{'key':'total_import_energy','unit':'kWh','source_obis':'1.8.0','direction':'read','note':'Explicit Wh/kWh/MWh conversion only, never fill missing 0.'},{'key':'total_export_energy','unit':'kWh','source_obis':'2.8.0','direction':'read','note':'Export counter, not PV generation identity.'}]
sp={'profile':'normalized-fixture-reference-only','transport':'reference normalization only, P001 adapter integration pending','fields':sfields,**native('stromleser.one IR Reader','reference-normalized-grid',sfields)}
x=document('T199','stromleser.one reference-only','stromleser.one',[sp],[S],'Official GET /v1/data local no auth; each OBIS value string with variable explicit unit. P001 numeric parser rejects these strings; pure standalone transform plus actual P001 normalized loopback proof only.');x['blockers']+=['No installed adapter, no source configuration unintegrated; actual meter available OBIS/timestamp/authorization first. No raw export-as-PV inference, 1.7/2.7 fallback held due signed-vs-magnitude semantic ambiguity. Respect min 15 sec poll and 429 >=10 sec backoff.']
(out/'reference-normalizer'/'T199-stromleser.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
