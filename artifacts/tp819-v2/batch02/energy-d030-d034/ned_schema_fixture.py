"""Synthetic schema test only, cannot call NED. Real account/terms/window/pagination remain blocked."""
import os,json,subprocess,sys,tempfile,threading
from datetime import datetime,timezone,timedelta
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from urllib.parse import urlsplit,parse_qs,urlencode
now=datetime.now(timezone.utc);anchor=now.replace(second=0,microsecond=0,minute=(now.minute//15)*15)
def iso(t):return t.isoformat()
params={'point':'0','type':'27','granularity':'4','granularitytimezone':'0','classification':'1','activity':'1','validfrom[after]':anchor.strftime('%Y-%m-%d'),'validfrom[strictly_before]':(anchor+timedelta(days=2)).strftime('%Y-%m-%d')}
def make(value,idx):
 a=anchor+timedelta(minutes=15*idx)
 return {'type':'/v1/types/27','point':'/v1/points/0','classification':'/v1/classifications/1','activity':'/v1/activities/1','granularity':'/v1/granularities/4','granularitytimezone':'/v1/granularity_time_zones/0','validfrom':iso(a),'validto':iso(a+timedelta(minutes=15)),'emissionfactor':value}
class Fixture(BaseHTTPRequestHandler):
 variant='good'
 def log_message(self,*_):pass
 def do_GET(self):
  q=urlsplit(self.path)
  if q.path!='/v1/utilizations' or parse_qs(q.query)!={k:[v] for k,v in params.items()} or self.headers.get('X-AUTH-TOKEN')!='SYNTHETIC-ONLY':self.send_error(403);return
  rows=[make(0,0),make(.2,1),make(.31,3)]
  if self.variant=='bad-region':rows[0]['point']='/v1/points/1'
  if self.variant=='null':rows[0]['emissionfactor']=None
  if self.variant=='duplicate':rows.append(make(.2,1))
  body=json.dumps({'hydra:member':rows}).encode();self.send_response(200);self.end_headers();self.wfile.write(body)
def main(binary):
 s=ThreadingHTTPServer(('127.0.0.1',0),Fixture);threading.Thread(target=s.serve_forever,daemon=True).start()
 try:
  c={'provider_id':'ned-schema-fixture','source_id':'ned-nl-forecast-synthetic','region':'NL','endpoint':f'http://127.0.0.1:{s.server_port}/v1/utilizations?'+urlencode(params),'auth':{'type':'header','header_name':'X-AUTH-TOKEN'},'lock_auth':True,'interval_seconds':3600,'timezone':'UTC','market_timezone':'UTC','timestamp_mode':'rfc3339','metric':'carbon_intensity','series_type':'forecast','input_unit':'kgCO2/kWh','records_path':'/hydra:member','start_path':'/validfrom','end_path':'/validto','value_path':'/emissionfactor','record_guards':[{'path':'/point','equals':'/v1/points/0'},{'path':'/type','equals':'/v1/types/27'},{'path':'/classification','equals':'/v1/classifications/1'}],'attribution':'NED synthetic schema only','data_license':'No live data; use terms required'}
  def run(token='SYNTHETIC-ONLY'):
   v={'energy_config':c};v['auth_token']=token
   with tempfile.NamedTemporaryFile('w',suffix='.json') as f:
    json.dump(v,f);f.flush();return subprocess.run([binary,'-probe-config',f.name],env={'PATH':os.environ['PATH'],'ENERGY_DATA_ALLOWED_CIDRS':'127.0.0.1/32'},text=True,capture_output=True)
  r=run();assert r.returncode==0,r.stderr;z=json.loads(r.stdout)['values'];assert z['current_value']==0 and z['next_value']==200 and z['unit']=='gCO2/kWh' and z['gap_count']==1
  assert run('').returncode!=0 and run('INCORRECT-SYNTHETIC').returncode!=0
  for v in ('bad-region','null','duplicate'):
   Fixture.variant=v;assert run().returncode!=0
  print('PASS NED documented synthetic JSON schema, kgCO2/kWh -> gCO2/kWh, zero, gap, wrong/missing token, region/null/duplicate rejection; no external calls')
 finally:s.shutdown();s.server_close()
if __name__=='__main__':main(sys.argv[1])
