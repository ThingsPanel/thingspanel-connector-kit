import json,os,pathlib,socket,subprocess,tempfile,time,unittest
from decoder import Decoder
class TestDecoder(unittest.TestCase):
 def test_logic(self):
    d=Decoder(1);p=d.prefix
    self.assertIsNone(d.receive(p+'W','0',0))
    d.receive(p+'boolChargePointConfigured','true',0,retained=True)
    d.receive('openWB/system/Timestamp','old',0,retained=True)
    self.assertIsNone(d.receive(p+'W','0',0))
    d.receive('openWB/system/Timestamp','fixture',1)
    for leaf,raw,expected in [('W','-12.5',{'charge_power_w':-12.5}),('W','0',{'charge_power_w':0}),('kWhCounter','1.25',{'charge_energy_kwh':1.25}),('APhase1','0',{'current_l1_a':0}),('boolPlugStat','false',{'plugged':0}),('boolChargeStat','true',{'charging':1})]:
      self.assertEqual(d.receive(p+leaf,raw,1),expected)
    for topic,raw in [(p+'W','NaN'),(p+'W','inf'),(p+'W',''),(p+'kWhCounter','-1'),(p+'boolPlugStat','2'),('openWB/lp/2/W','5'),('openWB/set/isss/Current','6'),(p+'Unknown','1')]:self.assertIsNone(d.receive(topic,raw,1))
    self.assertIsNone(d.receive(p+'W','-10',1,retained=True))
    self.assertIsNone(d.receive(p+'W','-10',17))
    d.reset();self.assertIsNone(d.receive(p+'W','10',18));self.assertTrue(all('/set/' not in t and '#' not in t and '+' not in t for t in d.topics()))
 def test_wire(self):
    d=Decoder(2)
    # Dedicated ephemeral loopback broker. Only synthetic publisher writes its
    # source fixture topics; reference decoder has no publish connection.
    with tempfile.TemporaryDirectory() as path:
      with socket.socket() as s:s.bind(('127.0.0.1',0));port=s.getsockname()[1]
      conf=pathlib.Path(path)/'mosquitto.conf';conf.write_text(f'listener {port} 127.0.0.1\nallow_anonymous true\npersistence false\n')
      broker=subprocess.Popen(['mosquitto','-c',str(conf)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
      sub=None
      try:
        for _ in range(100):
          try:
            with socket.create_connection(('127.0.0.1',port),timeout=.1):break
          except OSError:time.sleep(.03)
        else:self.fail('broker unavailable')
        fixtures=[('openWB/system/Timestamp','fixture'),(d.prefix+'boolChargePointConfigured','true'),(d.prefix+'W','-30'),(d.prefix+'kWhCounter','0'),(d.prefix+'APhase2','7.5'),(d.prefix+'boolPlugStat','0'),(d.prefix+'boolChargeStat','1')]
        base=['-h','127.0.0.1','-p',str(port)]
        sub=subprocess.Popen(['mosquitto_sub',*base,'-q','1','-C',str(len(fixtures)),'-W','10','-F','%t %p',*[x for t in d.topics() for x in ('-t',t)]],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
        time.sleep(.5)
        for topic,val in fixtures:subprocess.run(['mosquitto_pub',*base,'-q','1','-t',topic,'-m',val],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        out,err=sub.communicate(timeout=12);self.assertEqual(sub.returncode,0,err)
        result={}
        for row in out.splitlines():
          topic,val=row.split(' ',1);v=d.receive(topic,val,time.monotonic());result.update(v or {})
        self.assertEqual(result,{'charge_power_w':-30,'charge_energy_kwh':0,'current_l2_a':7.5,'plugged':0,'charging':1})
      finally:
        if sub and sub.poll() is None:sub.terminate();sub.wait(timeout=5)
        broker.terminate();broker.wait(timeout=5)
if __name__=='__main__':unittest.main(verbosity=2)
