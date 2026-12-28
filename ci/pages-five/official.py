"""Read-only stock Pages onboarding against exact approved pins. No lab catalog/signing/preload."""
import hashlib,json,os,pathlib,subprocess,sys,urllib.request
ROOT=pathlib.Path.cwd()
sys.path.insert(0,str(ROOT/'config/native'));sys.path.insert(0,str(ROOT/'tools'))
import update
task,action,*args=sys.argv[1:]
plan=json.loads((pathlib.Path(__file__).parent/'plan.json').read_text())[task]
TAG='plugin-connectors-v1.0.4'; VERSION='1.6.0'
ROOT_SHA='2e6b4e5f748a6145ebadf228471da257c578cff498fb0a6ea7b899eed1aeb7f3'
AGENT='baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
IMAGE=plan['image'];BASE='https://github.com/ThingsPanel/thingspanel-installer/releases/download/'+TAG+'/'
def sha(p):
 h=hashlib.sha256()
 with p.open('rb') as f:
  for b in iter(lambda:f.read(1<<20),b''):h.update(b)
 return h.hexdigest()
def clean():
 info=json.loads(subprocess.check_output(['docker','info','--format','{{json .DriverStatus}}']))
 assert ['driver-type','io.containerd.snapshotter.v1'] not in (info or [])
 assert subprocess.run(['docker','image','inspect',IMAGE],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode!=0
def check(c):
 assert c['release_tag']==TAG and c['version']==VERSION and c['target_platform']=='linux/amd64' and c.get('image_store','classic')=='classic' and c['agent_sha256']==AGENT
 assert len(c['plugins'])==95 and len({x['id'] for x in c['plugins']})==95
 rows={x['id']:x for x in c['plugins']};assert rows['http-adapter']['version']=='1.2.1' and rows['http-poll']['version']=='1.0.1'
 e=rows[plan['id']]
 assert e['version']=='1.0.1' and e['source_commit']==plan['source'] and e['image_id']==IMAGE and e['image_archive_sha256']==plan['archive'] and e['image_archive_size']==plan['archive_size'] and e['delivery']=='on-demand'
def activate(private):
 trust=private/'official-root.pem';trust.write_bytes(update.PLUGIN_TRUST_PEM);assert sha(trust)==ROOT_SHA
 clean()
 managed=update.prepare_optional_plugin(ROOT,allow_download=True,source='https://install.thingspanel.io')
 assert managed is not None
 bundle,approved_trust,c,pending=managed
 assert pending and sha(pathlib.Path(approved_trust))==ROOT_SHA
 check(c);assert sha(bundle/'bin/tp-agent')==AGENT
 update.preload_plugin_images(bundle,c);clean()
 assert update.activate_plugin_agent(ROOT,None,managed,False)
 assert update.active_plugin_directory(ROOT)==bundle
 clean()
def catalog(ci):
 sys.path.insert(0,str(ci))
 from lab_api import init,api
 admin,_=init(); rows=api('GET','/api/v1/plugin/catalog',admin)
 assert isinstance(rows,list) and len({r['id'] for r in rows})==len(rows)
 ids={r['id']:r for r in rows};assert ids['http-adapter']['version']=='1.2.1' and ids['http-poll']['version']=='1.0.1' and ids[plan['id']]['version']=='1.0.1'
def archive():
 h=hashlib.sha256();n=0
 with urllib.request.urlopen(BASE+plan['archive_name'],timeout=90) as r:
  assert r.status==200 and r.url.startswith('https://')
  for b in iter(lambda:r.read(1<<20),b''):
   n+=len(b);assert n<=plan['archive_size'];h.update(b)
 assert n==plan['archive_size'] and h.hexdigest()==plan['archive']
def health():
 ledger=json.loads(subprocess.check_output(['docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation']))
 cid=ledger['instances'][plan['id']]['container_id']
 assert subprocess.check_output(['docker','inspect','--format','{{.Image}}',cid],text=True).strip()==IMAGE
 h=json.loads(subprocess.check_output(['docker','exec',cid,'wget','-qO-','http://127.0.0.1:9001/health']))
 assert h.get('status')=='ok' and h.get('serviceIdentifier')==plan['id']
if action=='clean':clean()
elif action=='activate':activate(pathlib.Path(args[0]))
elif action=='catalog':catalog(pathlib.Path(args[0]))
elif action=='archive':archive()
elif action=='health':health()
else:raise ValueError(action)
