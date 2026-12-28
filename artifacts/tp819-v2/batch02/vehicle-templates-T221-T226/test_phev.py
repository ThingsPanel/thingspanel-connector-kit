import pathlib,socket,subprocess,tempfile,time,unittest
from phev_decoder import Decoder
class Tests(unittest.TestCase):
 def test_logic(self):
  d=Decoder(10);a,b,c=d.topics()
  self.assertEqual(d.recv(a,'0',1),{'drive_battery_level_raw':0})
  self.assertEqual(d.recv(a,'94',2),{'drive_battery_level_raw':94})
  self.assertEqual(d.recv(b,'connected',3),{'plugged_raw':1});self.assertEqual(d.recv(c,'off',3),{'charging_raw':0})
  self.assertEqual(d.snapshot(12.5),{'plugged_raw':1,'charging_raw':0})
  for val in ['-1','100.01','NaN','Inf','unknown','']:
   d.recv(a,'1',14);self.assertIsNone(d.recv(a,val,14));self.assertNotIn('drive_battery_level_raw',d.snapshot(14))
  self.assertIsNone(d.recv(a,'55',14,True));self.assertIsNone(d.recv('phev2/battery/level','55',14))
  self.assertIsNone(d.recv(b,'unknown',14));self.assertIsNone(d.recv(c,'unknown',14))
  d.recv(a,'35',15);d.reset();self.assertEqual(d.snapshot(15),{})
 def test_wire(self):
  d=Decoder()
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
    a,b,c=d.topics();pub(a,'50',True)
    sub=subprocess.Popen(['mosquitto_sub',*base,'-q','1','-C','4','-W','10','-F','%r %t %p',*[x for t in d.topics() for x in ('-t',t)]],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True);time.sleep(.5)
    pub('synthetic/unrelated','777');pub(a,'0');pub(b,'unplugged');pub(c,'on')
    out,err=sub.communicate(timeout=12);self.assertEqual(sub.returncode,0,err)
    result=[]
    for line in out.splitlines():
     r,t,v=line.split(' ',2);result.append(d.recv(t,v,time.monotonic(),r=='1'))
    self.assertEqual(result,[None,{'drive_battery_level_raw':0},{'plugged_raw':0},{'charging_raw':1}])
   finally:
    if sub and sub.poll() is None:sub.terminate();sub.wait(timeout=5)
    broker.terminate();broker.wait(timeout=5)
