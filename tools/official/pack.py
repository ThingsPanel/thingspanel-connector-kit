from build import *
import io,json,gzip,tarfile,struct
def raw(x):return json.dumps(x,separators=(',',':'),sort_keys=True).encode()
def sha(x):return 'sha256:'+hashlib.sha256(x).hexdigest()
def add(t,name,data,mode=0o644):
 i=tarfile.TarInfo(name);i.mode=mode;i.size=len(data);t.addfile(i,io.BytesIO(data))
def blob(t,data,kind):
 dg=sha(data);path='blobs/'+dg.replace(':','/')
 add(t,path,data)
 return {'digest':dg,'size':len(data),'mediaType':'application/vnd.oci.image.'+kind},path
def make(k,a):
 d=root/'connectors'/k
 tag='thingspanel/'+k+'-connector:1.0.0-'+a
 dest=out/'images'/f'{k}-image-linux-{a}.tar'
 name=dest.with_suffix('.partial')
 with tarfile.open(name,'w') as t:
  layers=[];paths=[];diffs=[]
  def layer(b):
   diffs.append(sha(b));info,p=blob(t,gzip.compress(b,compresslevel=3,mtime=0),'layer.v1.tar+gzip');layers.append(info);paths.append(p)
  if k in ('dlms','oms'):
   rt=out/f'{k}-{a}.tar'
   with tarfile.open(rt) as f:
    assert ('usr/bin/wmbusmeters' if k=='oms' else 'usr/local/bin/python3') in f.getnames()
    if k=='dlms': assert any(x.startswith('opt/dlms/upstream-source/gurux') for x in f.getnames())
   layer(rt.read_bytes())
  b=io.BytesIO()
  with tarfile.open(fileobj=b,mode='w') as l:
   app=(out/'bin'/f'{k}-{a}').read_bytes()
   assert app[:4]==b'\x7fELF' and struct.unpack_from('<H',app,18)[0]=={'arm64':183,'amd64':62}[a]
   assert b'-tags=fleetlab' not in app
   add(l,'app',app,0o755)
   if k=='gb32960':add(l,'gb32960-bridge',(out/'bin'/f'gb32960-bridge-{a}').read_bytes(),0o755)
   if k not in ('dlms','oms'):
    ca=(out/'ca.pem').read_bytes();assert ca.count(b'BEGIN CERTIFICATE')>90
    add(l,'etc/ssl/certs/ca-certificates.crt',ca)
   for p in [*(d/'licenses').rglob('*'),*d.glob('THIRD_PARTY*'),*d.glob('internal/tahu/LICENSE*'),*d.glob('internal/tahu/UPSTREAM')]:
    if p.is_file() and not p.is_symlink():add(l,'usr/share/doc/plugin/'+str(p.relative_to(d)),p.read_bytes())
   for p in (out/'licenses'/k).rglob('*'):
    if p.is_file():add(l,'usr/share/doc/modules/'+str(p.relative_to(out/'licenses'/k)),p.read_bytes())
  layer(b.getvalue())
  config={'architecture':a,'os':'linux','config':{'Entrypoint':['/app'],'WorkingDir':'/','User':'65534:65534','Env':['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin']},'rootfs':{'type':'layers','diff_ids':diffs},'history':[{'created_by':'ThingsPanel release'} for _ in diffs]}
  conf,c=blob(t,raw(config),'config.v1+json')
  manifest,_=blob(t,raw({'schemaVersion':2,'mediaType':'application/vnd.oci.image.manifest.v1+json','config':conf,'layers':layers}),'manifest.v1+json')
  manifest.update(platform={'os':'linux','architecture':a},annotations={'org.opencontainers.image.ref.name':tag,'io.containerd.image.name':'docker.io/'+tag})
  add(t,'index.json',raw({'schemaVersion':2,'manifests':[manifest]}))
  add(t,'oci-layout',raw({'imageLayoutVersion':'1.0.0'}))
  add(t,'manifest.json',raw([{'Config':c,'RepoTags':[tag],'Layers':paths}]))
 name.replace(dest)
 print(k,a,conf['digest'],flush=True)
if __name__=='__main__':
 for k in sys.argv[1:] or keys:
  for a in ('arm64','amd64'):make(k,a)
