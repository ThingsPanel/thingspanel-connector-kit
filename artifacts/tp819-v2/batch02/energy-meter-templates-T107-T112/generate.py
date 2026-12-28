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
VB='https://www.janitza.com/files/download/manuals/current/B-Series/janitza-bhb-b2x-en.pdf';VU='https://assets.janitza.com/ce18jq9ih0x6/3cebf6c6c77c84c522119a/f47898f06dfabb379ddeee9ecde26d51/janitza-mal-umg96-s2-en.pdf'
ps=[]
for slug,model,ref,phases in [('b21','Janitza B21',VB,1),('b23','Janitza B23',VB,3),('b24','Janitza B24',VB,3),('umg96-s2','Janitza UMG 96-S2',VU,3)]:
 for role in ['grid','pv','charge']:
  inv=-1 if role=='pv' else 1
  fields=[ff('active_power',19026,'W',inv,'Source sum active power; PV reverses power orientation only.'),ff('energy',19076 if role=='pv' else 19068,'kWh',.001,'Wh→kWh; cumulative consumed/delivered counter per role, no reset/write.'),ff('return_energy',19068 if role=='pv' else 19076,'kWh',.001)]
  for i in range(phases):fields += [ff(f'voltage_l{i+1}',19000+2*i,'V'),ff(f'current_l{i+1}',19012+2*i,'A',n='Raw source phase current; do not fabricate direction.'),ff(f'power_l{i+1}',19020+2*i,'W',inv)]
  for f0 in fields:f0['function_code']=3;f0['command']['FunctionCode']=3
  ps.append(profile(model,slug+'-'+role+'-rs485','rs485',1,fields,'Vendor exact FC03 IEEE754 high-word first documented 190xx map. Actual RTU physical variant/slave/serial/CT and field availability required. No writes, B21 only L1 and totals. UMG96-S2 endian alternate +32768 not used.',[ref]))
output('T107','janitza','Janitza B21/B23/B24 + UMG 96-S2','Janitza',ps,[VB,VU],'Manufacturer B2x communication map p68–69 and UMG96-S2 frequent measurements list p12, FC03 big-endian direct. Native profiles raw current, signed power, Wh scaled to kWh.',['B2x other output variants/no Modbus or absent quantities held; UMG other model families not established. RTU actual device/gateway need verified. B21 no unsupported L2/L3.'])
VK='https://www.kostal-solar-electric.com/download/schnittstellenprotokolle/ba_kostal-interface-description-modbus-tcp_sunspec_hybrid.pdf?hash=6BEE952BED4A8A48ECE11BC37B369F06&rev=-1';VKO='https://documents.kostal.com/Interconnection-and-setup-of-several-KOSTAL-inverters/BA/en-GB/368191371.html'
x=f('grid_active_power',252,'float32','W',1,3,'CDAB','Official PIKO IQ/PLENTICORE total powermeter active power, sensor position 2 positive import; not home consumption position 1.')
x['command']['EquationListStr']="(grid_active_power >= -340282346638528859811704183484516925440 && grid_active_power <= 340282346638528859811704183484516925440) ? grid_active_power : 'invalid'";x['reject_nonfinite']=True
ps=[profile('KOSTAL PIKO IQ/PLENTICORE with KSEM','grid-position2-cdab-tcp','tcpip',71,[x],'Official port 1502, CDAB default. Confirm configured inverter byte order and actual sensor position 2; no scanning or automatic fallback. Only exact grid power.',[VK,VKO])];ps[0]['tcp_port']=1502
output('T111','kostal-ksem-inverter','KOSTAL KSEM via PIKO IQ/PLENTICORE','KOSTAL',ps,[VK,VKO,'https://documents.kostal.com/PLENTICORE-G3/BA/en-GB/473015051.html'],'Official interface description p19 rendered vendor source register 252 Float FC03 and official Modbus activation CDAB. No SunSpec substitute for this distinct measurement.',['Direct source PDF download failed but vendor indexed passage precise; confirm exact software version/physical sensor position/byte order before use. No unsupported sensor/other firmware defaults.'])
VE='https://www.keba.com/download/x/052f09a75c/e10_modbus_register_list_v100.xlsx';VS='https://www.kostal-solar-electric.com/fileadmin/downloadcenter/kse/BA_KOSTAL_Interface_KSEM_EN.pdf';
points=[('W','W'),('TotWhImp','Wh'),('TotWhExp','Wh')]+[(f'Aph{x}','A') for x in 'ABC']+[(f'PhVph{x}','V') for x in 'ABC']+[(f'Wph{x}','W') for x in 'ABC']
for tid,slug,n,ref,uid in [('T109','keba-kecontact','KEBA KeContact E10',VE,1),('T110','kostal-ksem','KOSTAL Smart Energy Meter G1/G2',VS,71)]:
 fields=[{'key':'m203_1_'+k,'source_model':203,'source_point':k,'unit':u,'direction':'read','note':'Existing SunSpec reader raw official units; energy Wh (not silently converted to kWh); missing/sentinel omit.'} for k,u in points]
 p={'profile':'grid-model203-tcp','transport':'sunspec-modbus-tcp','manufacturer_model':n,'default_slave':uid,'access_point_example':{'source_id':'operator-unique-site-meter','host':'meter.example.invalid','port':502,'unit_id':uid,'base_address':40000},'plugin_dependency':'thingspanel-plugin-sunspec','exact_reader_source':'08d84a9f4c3f82cf52ec57494909651aba4037f1','model_id':203,'fields':fields,**native(n,'grid-model203',fields)}
 x=document(tid,n,'KEBA' if tid=='T109' else 'KOSTAL',[p],[ref],'Public manufacturer exact FC03 SunSpec Common + 203 meter ID and raw point units. Reader dynamically scans model headers and scales; no absolute field addresses copied into runtime. Only 203 vendor-confirmed; upstream 213 fallback omitted. No new connector or writes.')
 x['blockers']+=['Actual meter firmware/serial and Modbus TCP unit configuration; existing reader ordinary TCP only (KSEM port802 TLS unsupported, no disabling security). Explicit authorized read-only endpoint, no network scanning. Reader output raw Wh; zero acc32 omitted per reader sentinel; converting to kWh or interpreting startup zero requires separately supported semantics. 213 not manufacturer verified; held. Real platform/hardware untested.']
 (out/'reuse-sunspec'/f'{tid}-{slug}.json').write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n');print(tid,1,len(fields))
