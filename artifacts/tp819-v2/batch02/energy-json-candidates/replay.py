#!/usr/bin/env python3
"""Replay exact generated vouchers with origin only replaced by loopback test address."""
import json,tempfile,subprocess,sys,threading,os,re
from datetime import datetime,timezone,timedelta
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from urllib.parse import urlsplit,parse_qs,urlunsplit
from configure import solar,neso,octopus
now=datetime.now(timezone.utc)
minute=now.replace(second=0,microsecond=0)
half=minute.replace(minute=(minute.minute//30)*30)
hour=minute.replace(minute=0)
def iso(t):return t.isoformat(timespec='seconds').replace('+00:00','Z')
def miniso(t):return t.strftime('%Y-%m-%dT%H:%MZ')
class Fixture(BaseHTTPRequestHandler):
 def log_message(self,*_):pass
 def do_GET(self):
  u=urlsplit(self.path);q=parse_qs(u.query)
  if self.headers.get('Authorization'):self.send_error(403);return
  if u.path.startswith('/estimate/') and q=={'time':['utc'],'full':['1'],'resolution':['60']}:
   data={'message':{'code':0},'result':{'watts':{iso(hour):0,iso(hour+timedelta(hours=1)):900}}}
  elif re.fullmatch(r'/regional/intensity/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}Z/fw48h/(regionid/13|postcode/RG41)',u.path) and not q:
   data={'data':{'regionid':13 if '/regionid/' in u.path else 12,'postcode':'RG41','data':[{'from':miniso(half),'to':miniso(half+timedelta(minutes=30)),'intensity':{'forecast':0}},{'from':miniso(half+timedelta(minutes=30)),'to':miniso(half+timedelta(hours=1)),'intensity':{'forecast':80}}]}}
  elif u.path.endswith('/standard-unit-rates/') and set(q)=={'page_size','period_from','period_to'} and q['page_size']==['200']:
   data={'next':None,'results':[{'valid_from':iso(half),'valid_to':iso(half+timedelta(minutes=30)),'value_inc_vat':0,'payment_method':None},{'valid_from':iso(half+timedelta(minutes=30)),'valid_to':iso(half+timedelta(hours=1)),'value_inc_vat':-5,'payment_method':None}]}
  else:self.send_error(400);return
  b=json.dumps(data).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(b)));self.end_headers();self.wfile.write(b)
 def do_POST(self):self.send_error(405)
def main(binary):
 s=ThreadingHTTPServer(('127.0.0.1',0),Fixture);threading.Thread(target=s.serve_forever,daemon=True).start()
 try:
  for name,v,unit,next_ in [('D025',solar(51.5,-.1,30,0,2),'W',900),('D033-region',neso(region=13),'gCO2/kWh',80),('D033-postcode',neso(postcode='RG41'),'gCO2/kWh',80),('D035-product',octopus('AGILE-FLEX-22-11-25','C'),'GBP/kWh',-.05)]:
   c=v['energy_config'];u=urlsplit(c['endpoint']);c['endpoint']=urlunsplit(('http',f'127.0.0.1:{s.server_port}',u.path,u.query,''))
   with tempfile.NamedTemporaryFile('w',suffix='.json') as f:
    json.dump(v,f);f.flush();out=json.loads(subprocess.check_output([binary,'-probe-config',f.name],env={'PATH':os.environ['PATH'],'ENERGY_DATA_ALLOWED_CIDRS':'127.0.0.1/32'},text=True,timeout=20))
   got=out['values'];assert got['unit']==unit and got['current_value']==0 and got['next_value']==next_ and got['gap_count']==0 and got['attribution']==c['attribution'];print('PASS exact generated voucher synthetic replay',name)
 finally:s.shutdown();s.server_close()
if __name__=='__main__':main(sys.argv[1])
