import json,unittest,tempfile,subprocess,sys,os,threading,datetime
from configure import predictor
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from urllib.parse import urlsplit,urlunsplit,parse_qs
class Test(unittest.TestCase):
 def test_regions(self):
  for k in ['DE','AT','BE','NL','SE1','SE2','SE3','SE4','DK1','DK2']:
   c=predictor(k)['energy_config'];self.assertEqual(c['region'],k);self.assertEqual(c['series_type'],'forecast');self.assertLess(len(json.dumps({'energy_config':c},separators=(',',':'))),1000)
  with self.assertRaises(ValueError):predictor('DE/token')
def replay(binary):
 now=datetime.datetime.now(datetime.timezone.utc);start=now.replace(second=0,microsecond=0,minute=(now.minute//15)*15)
 def iso(t):return t.strftime('%Y-%m-%dT%H:%M:%SZ')
 class Fixture(BaseHTTPRequestHandler):
  def log_message(self,*a):pass
  def do_GET(self):
   u=urlsplit(self.path);q=parse_qs(u.query)
   if u.path!='/prices' or q!= {'region':['DE'],'unit':['EUR_PER_KWH'],'timezone':['UTC'],'hours':['48']} or self.headers.get('Authorization'):self.send_error(403);return
   body=json.dumps({'knownUntil':iso(start),'prices':[{'startsAt':iso(start),'total':0},{'startsAt':iso(start+datetime.timedelta(minutes=15)),'total':-.05},{'startsAt':iso(start+datetime.timedelta(minutes=45)),'total':.1}]}).encode()
   self.send_response(200);self.end_headers();self.wfile.write(body)
 s=ThreadingHTTPServer(('127.0.0.1',0),Fixture);threading.Thread(target=s.serve_forever,daemon=True).start()
 try:
  v=predictor('DE');c=v['energy_config'];u=urlsplit(c['endpoint']);c['endpoint']=urlunsplit(('http',f'127.0.0.1:{s.server_port}',u.path,u.query,''))
  with tempfile.NamedTemporaryFile('w',suffix='.json') as f:
   json.dump(v,f);f.flush();out=json.loads(subprocess.check_output([binary,'-probe-config',f.name],env={'PATH':os.environ['PATH'],'ENERGY_DATA_ALLOWED_CIDRS':'127.0.0.1/32'},text=True))
  z=out['values'];assert z['current_value']==0 and z['next_value']==-.05 and z['gap_count']==1 and z['unit']=='EUR/kWh' and z['series_type']=='forecast';print('PASS exact D020 provider voucher / unit / gap / zero / negative / provenance')
 finally:s.shutdown();s.server_close()
if __name__=='__main__':
 r=unittest.TextTestRunner().run(unittest.defaultTestLoader.loadTestsFromTestCase(Test));assert r.wasSuccessful();replay(sys.argv[1])
