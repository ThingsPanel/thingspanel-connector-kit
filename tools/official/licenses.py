from build import *
import json,shutil
for k in keys:
 dst=out/'licenses'/k
 d=root/'connectors'/k
 modules=sp.check_output(['go','list','-mod=readonly','-m','-f','{{if .Dir}}{{.Path}}@{{.Version}} {{.Dir}}{{end}}','all'],cwd=d,text=True)
 for l in modules.splitlines():
  if not l.strip():continue
  name,p=l.split(' ',1)
  if name.endswith('@'):continue
  for f in Path(p).iterdir():
   if f.is_file() and f.name.upper().startswith(('LICENSE','NOTICE','COPYING','PATENTS','EDL','EPL')):
    x=dst/name/f.name;x.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(f,x)
 print(k,flush=True)
