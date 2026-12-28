import pathlib,socket,subprocess,tempfile,time,unittest
from decoder import Decoder
class Tests(unittest.TestCase):
 def test_logic(self):
  d=Decoder('box1',10); a,b=d.topics()
  self.assertEqual(d.receive(a,'-12.5',1),{'grid_power_raw':-12.5})
  self.assertEqual(d.receive(b,'0',2),{'pv_power_raw':0})
  self.assertEqual(d.snapshot(10),{'grid_power_raw':-12.5,'pv_power_raw':0})
  self.assertEqual(d.snapshot(11.5),{'pv_power_raw':0})
  self.assertIsNone(d.receive(a,'123',12,True));self.assertEqual(d.snapshot(13),{})
  for v in ['NaN','Inf','garbage','', '1e999']:
   d.receive(a,'1',14);self.assertIsNone(d.receive(a,v,14));self.assertEqual(d.snapshot(14),{})
  self.assertIsNone(d.receive('solaranzeige/box2/pv_leistung','0',14))
  d.receive(b,'3',15);d.reset();self.assertEqual(d.snapshot(15),{})
  with self.assertRaises(ValueError):Decoder('#')
 def test_wire(self):
  d=Decoder('box1')
  with tempfile.TemporaryDirectory() as path:
   with socket.socket() as s:s.bind(('127.0.0.1',0));port=s.getsockname()[1]
   conf=pathlib.Path(path)/'mosquitto.conf';conf.write_text(f'listener {port} 127.0.0.1\nallow_anonymous true\npersistence false\n')
   broker=subprocess.Popen(['mosquitto','-c',str(conf)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL);sub=None
   try:
    for _ in range(100):
     try:
      with socket.create_connection(('127.0.0.1',port),timeout=.1):break
     except OSError:time.sleep(.03)
    else:self.fail('broker unavailable')
    base=['-h','127.0.0.1','-p',str(port)]
    def pub(topic,value,ret=False):subprocess.run(['mosquitto_pub',*base,'-q','1','-t',topic,'-m',value,*(['-r'] if ret else [])],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    a,b=d.topics();pub(a,'999',True)
    sub=subprocess.Popen(['mosquitto_sub',*base,'-q','1','-C','4','-W','10','-F','%r %t %p',*[x for t in d.topics() for x in ('-t',t)]],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True);time.sleep(.5)
    pub('solaranzeige/box2/pv_leistung','777');pub(a,'-20');pub(b,'0');pub(b,'bad')
    out,err=sub.communicate(timeout=12);self.assertEqual(sub.returncode,0,err)
    result=[]
    for line in out.splitlines():
     r,t,v=line.split(' ',2);result.append(d.receive(t,v,time.monotonic(),r=='1'))
    self.assertEqual(result,[None,{'grid_power_raw':-20},{'pv_power_raw':0},None]);self.assertEqual(d.snapshot(time.monotonic()),{'grid_power_raw':-20})
   finally:
    if sub and sub.poll() is None:sub.terminate();sub.wait(timeout=5)
    broker.terminate();broker.wait(timeout=5)
