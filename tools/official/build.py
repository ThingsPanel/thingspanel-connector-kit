import os,sys,subprocess as sp,concurrent.futures as cf,hashlib
from pathlib import Path
root=Path(__file__).resolve().parents[2]
out=root/'dist/official'
keys=[l.split('\t')[1] for l in (root/'tools/fleet/plan.tsv').read_text().splitlines()]
for s in ('bin','images','logs'): (out/s).mkdir(exist_ok=True,parents=True)
def build(k):
 d=root/'connectors'/k
 env=dict(os.environ,GOWORK='off',GOMAXPROCS='2',CGO_ENABLED='0')
 with (out/'logs'/f'{k}.build').open('w') as log:
  def run(args,extra={}):sp.run(['go',*args],cwd=d,env={**env,**extra},check=True,stdout=log,stderr=sp.STDOUT,timeout=300)
  try:
   for arch in ('arm64','amd64'):
    for suffix,pkg in ([('','.'),('-bridge','./cmd/gb32960-bridge')] if k=='gb32960' else [('', '.')]):
     run(['build','-mod=readonly','-p','2','-buildvcs=false','-trimpath','-ldflags=-s -w','-o',str(out/'bin'/f'{k}{suffix}-{arch}'),pkg],dict(GOOS='linux',GOARCH=arch))
   run(['test','-p','1','-mod=readonly','-timeout','120s','./...'])
   print(k,'OK',flush=True)
  except Exception as e:print(k,'ERROR',e,flush=True);return False
 return True
if __name__=='__main__':
 with cf.ThreadPoolExecutor(3) as pool:
  if not all(list(pool.map(build,sys.argv[1:] or keys))):sys.exit(1)
