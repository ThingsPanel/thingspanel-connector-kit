#!/usr/bin/env python3
"""Native APIs only on disposable stock runner; actual synthetic tenant models, no market."""
from lab_api import api,init
import pathlib,sys,json,uuid,re
def stage(label, fn):
 print('NATIVE START '+label,flush=True)
 try: x=fn()
 except Exception as exc:
  code=re.search(r'HTTP (\d{3}), code ([0-9]+|None)$',str(exc))
  print('NATIVE FAIL '+label+' '+('HTTP '+code[1]+' code '+code[2] if code else type(exc).__name__),flush=True);raise
 print('NATIVE PASS '+label,flush=True);return x
def uuid_ok(s):return isinstance(s,str) and bool(uuid.UUID(s))
def hex_ok(s):return isinstance(s,str) and bool(re.fullmatch(r'(?:sha256:)?[0-9a-fA-F]{64}',s))
def pick_provider(providers,protocol,params):
 # Exact documented native child provider identities, not a different direct provider.
 expected={'MODBUS_RTU':'3843b3ff-6288-4f96-861a-3e7c29aa1bf8','MODBUS_TCP':'d992483c-0bdd-5425-ba0e-c33014c4d3c7'}[protocol]
 matching=[p for p in providers if p.get('id')==expected]
 if not matching: raise LookupError('official child provider absent')
 hits=[]
 for p in matching:
  if not re.fullmatch(r'1\.0\.2(?:[-+].+)?',p.get('version','')):continue
  schema=p['configurationSchema']
  if ('subdevice' not in p['deviceKinds'] or protocol not in p['protocols'] or schema.get('x-access-mode')!='protocol_connector' or schema.get('x-connection-direction') not in ('device_to_platform','platform_to_device')):continue
  props=schema.get('properties',{});required=set(schema.get('required',[]))
  if props.get('CommandRawList',{}).get('type')!='array' or not required.issubset(params) or not set(params).issubset(props):continue
  if not all(x['FunctionCode'] in (3,4) for x in params['CommandRawList']):raise ValueError('read only')
  hits.append(p)
 # Never guess a provider when ambiguous. No synthetic provider registrations.
 assert len(hits)==1
 return hits[0]
def main():
 _,tenant=init()
 root=pathlib.Path(sys.argv[1])/'artifacts/tp819-v2/batch01/templates'
 def providers():
  result=api('GET','/api/v2/connection-providers',tenant,query={'page':1,'pageSize':100})
  assert isinstance(result['items'],list) and result['total']==len(result['items'])
  return result['items']
 ps=stage('provider-catalog',providers)
 blocked=[]
 # Four representative profiles; native package validation distinct from prior 12-profile wire tests.
 for task,name in [('T004','grid-rs485'),('T006','pv-rs485'),('T009','pv-tcpip'),('T010','grid-rs485')]:
  doc=json.loads(next(root.glob(task+'-*.json')).read_text());profile=next(x for x in doc['profiles'] if x['profile']==name)
  label=task+'-'+name; model=profile['model_draft']; params=profile['device_config']['protocol_config'];proto=profile['device_config']['protocol_type']
  def create_model():
   x=api('POST','/api/v2/thing-model-commands/create',tenant,{'model':model},headers={'Idempotency-Key':'tp819-four-model-'+label})
   assert uuid_ok(x['modelID']) and x['draftRevision']>=1
   return x
  made=stage(label+'-model-create',create_model)
  def publish():
   body={'modelID':made['modelID'],'expectedDraftRevision':made['draftRevision'],'changelog':'Synthetic stock acceptance only; read-only'}
   if made.get('resourcesRevision') is not None:body['expectedResourcesRevision']=made['resourcesRevision']
   x=api('POST','/api/v2/thing-model-commands/publish',tenant,body,headers={'Idempotency-Key':'tp819-four-publish-'+label})
   assert x['modelID']==made['modelID'] and x['publishedRevision']>=1
   return x
  pub=stage(label+'-model-publish',publish);mid=made['modelID'];rev=pub['publishedRevision']
  def snapshot():
   x=api('GET',f'/api/v2/thing-models/{mid}/versions/{rev}',tenant)
   assert x['modelID']==mid and x['publishedRevision']==rev and uuid_ok(x['snapshotID']) and hex_ok(x['checksum'])
   want={f['identifier']:(f['unit'],f['access']) for f in model['fields']}
   assert {f['identifier']:(f['unit'],f['access']) for f in x['model']['fields']}==want
   return x
  snap=stage(label+'-snapshot',snapshot)
  # Continue independent model snapshots when the stock UI's own provider is absent.
  # Do not register providers, alter backend, invent parameters, or try alternate IDs.
  try: provider=stage(label+'-provider',lambda:pick_provider(ps,proto,params))
  except (LookupError,AssertionError):
   blocked.append(label);continue
  ref={'modelId':mid,'publishedRevision':rev}
  cfg={'deviceKind':'subdevice','model':ref,'access':{'mode':'protocol_connector','protocol':proto,'providerId':provider['id'],'providerVersion':provider['version'],'schemaDigest':provider['schemaDigest'],'parameters':params,'credentialPolicy':{'kind':'none','autoRegister':False},'onlinePolicy':{'mode':'activity','timeoutSeconds':60},'connectionDirection':provider['configurationSchema']['x-connection-direction'],'serviceInstanceId':None},'topicMappings':[],'processingScripts':[],'customFieldDefinitions':[]}
  body={'name':'TP819 native lab '+label,'description':'Synthetic lab, no publication','brand':doc['brand'],'productName':doc['name'],'modelNumber':doc['model'],'configuration':cfg}
  def create_template():
   x=api('POST','/api/v2/device-access-templates',tenant,body,headers={'Idempotency-Key':'tp819-four-template-'+label})
   assert uuid_ok(x['id']);return x
  tpl=stage(label+'-template-create',create_template);tid=tpl['id']
  def readback():
   x=api('GET',f'/api/v2/device-access-templates/{tid}',tenant)
   assert x['id']==tid and x['configuration']['model']==ref
   a=x['configuration']['access'];assert a['mode']=='protocol_connector' and a['providerId']==provider['id'] and a['protocol']==proto and a['parameters']==params
   return x
  stage(label+'-template-readback',readback)
  def validation():
   x=api('POST',f'/api/v2/device-access-templates/{tid}/validations',tenant,cfg)
   assert x['valid'] is True
   return x
  stage(label+'-validation',validation)
  def export():
   x=api('GET',f'/api/v2/device-access-templates/{tid}/export',tenant)
   assert x['formatVersion']=='1' and hex_ok(x['contentDigest'])
   assert x['template']['configuration']['access']['parameters']==params
   m=x['modelPackage'];assert m['modelID']==mid and m['publishedRevision']==rev and m['snapshotID']==snap['snapshotID'] and m['checksum']==snap['checksum']
   return x
  stage(label+'-native-export',export)
 if blocked:raise RuntimeError('one or more exact stock provider gates held')
 print('NATIVE PASS four-representative-native-export-no-market',flush=True)
if __name__=='__main__':main()
