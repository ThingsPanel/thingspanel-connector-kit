import json,sys,os,tempfile,subprocess,threading
from datetime import datetime,timedelta,timezone
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from smartcontrol import config
now=datetime.now(timezone.utc);a=now.replace(second=0,microsecond=0,minute=now.minute//15*15)
class H(BaseHTTPRequestHandler):
 variant='good'
 def log_message(self,*_):pass
 def do_GET(self):
  if self.path!='/market/v1/price' or self.headers.get('Authorization'):self.send_error(403);return
  d={'tariff':'EPEXSPOTAT','unit':'ct/kWh','interval':15,'data':[{'date':a.isoformat(),'value':0},{'date':(a+timedelta(minutes=15)).isoformat(),'value':-5},{'date':(a+timedelta(minutes=45)).isoformat(),'value':12}]}
  if self.variant=='unit':d['unit']='EUR/kWh'
  if self.variant=='interval':d['interval']=60
  if self.variant=='tariff':d['tariff']='FAKE'
  if self.variant=='null':d['data'][1]['value']=None
  self.send_response(200);self.end_headers();self.wfile.write(json.dumps(d).encode())
def main(binary):
 v=config();s=ThreadingHTTPServer(('127.0.0.1',0),H);threading.Thread(target=s.serve_forever,daemon=True).start()
 try:
  c=v['energy_config'];c['endpoint']=f'http://127.0.0.1:{s.server_port}/market/v1/price'
  def run():
   with tempfile.NamedTemporaryFile('w',suffix='.json') as f:
    json.dump(v,f);f.flush();return subprocess.run([binary,'-probe-config',f.name],env={'PATH':os.environ['PATH'],'ENERGY_DATA_ALLOWED_CIDRS':'127.0.0.1/32'},capture_output=True,text=True)
  r=run();assert r.returncode==0,r.stderr;x=json.loads(r.stdout)['values'];assert x['unit']=='EUR/kWh' and x['current_value']==0 and x['next_value']==-.05 and x['gap_count']==1
  for variant in ('unit','interval','tariff','null'):
   H.variant=variant;assert run().returncode!=0
  print('PASS exact D044 private-use draft config, zero/negative conversion, gap and fail-closed tariff/unit/interval/null')
 finally:s.shutdown();s.server_close()
if __name__=='__main__':main(sys.argv[1])
