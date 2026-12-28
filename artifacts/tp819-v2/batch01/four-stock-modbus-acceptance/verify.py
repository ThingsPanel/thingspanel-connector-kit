#!/usr/bin/env python3
"""Evidence-only static checks. No network, device or tenant access."""
import pathlib,json,hashlib,re,gzip
root=pathlib.Path(__file__).resolve().parent
scope=json.loads((root/'scope.json').read_text())
assert {r['task'] for r in scope['records']}=={'T004','T006','T009','T010'}
count=0;fields=0
for row in scope['records']:
 p=root.parent/'templates'/row['file'];raw=p.read_bytes()
 assert hashlib.sha256(raw).hexdigest()==row['sha256']
 doc=json.loads(raw);assert doc['policy']=='免费' and doc['task_id']==row['task']
 evidence=root/f'acceptance-{row["ci"]}.txt.gz'
 proof=gzip.decompress(evidence.read_bytes())
 assert hashlib.sha256(proof).hexdigest()==row['acceptance_sha256']
 assert len(doc['profiles'])==len(row['profiles'])
 for profile in doc['profiles']:
  name=profile['profile'];label=row['task']+'-'+name;log=proof.decode()
  for gate in ['template-and-binding','wire-requests','current','history','online','gateway-online','gateway-offline-transition','reconnect-current','reconnect-history','cleanup']:assert 'PASS '+label+' '+gate in log
  mapping=profile['fields']; commands=profile['device_config']['protocol_config']['CommandRawList']; model=profile['model_draft']['fields']
  keys={f['key'] for f in mapping}; assert len(keys)==len(mapping)==len(commands)==len(model)
  assert {x['identifier'] for x in model}==keys=={x['DataIdentifierListStr'] for x in commands}
  assert all(x['FunctionCode'] in (3,4) for x in commands)
  assert all(x['kind']=='TELEMETRY' and x['access']['read'] is True and x['access']['write'] is False for x in model)
  assert profile['device_config']['device_type']=='3'
  count+=1;fields+=len(mapping)
assert (count,fields)==(12,88)
print('PASS 4 exact original task files, 12 profiles/88 read-only model+command fields, historical actual acceptance evidence byte matching')

# Separate positive native snapshot evidence from exact provider absence.
p=root/'native-pilot-52219262654-snapshots-provider-held.txt.gz'
native=gzip.decompress(p.read_bytes())
assert hashlib.sha256(native).hexdigest()==scope['native_pilot']['final_attempt']['sha256']
log=native.decode()
for label in scope['native_pilot']['final_attempt']['native_model_snapshots_pass']:
 for gate in ['model-create','model-publish','snapshot']:assert 'NATIVE PASS '+label+'-'+gate in log
 assert 'NATIVE FAIL '+label+'-provider LookupError' in log
 assert 'NATIVE PASS '+label+'-template-create' not in log and 'NATIVE PASS '+label+'-native-export' not in log
print('PASS actual four representative published native model snapshots; provider/template/package gates HELD (not a native acceptance pass)')
