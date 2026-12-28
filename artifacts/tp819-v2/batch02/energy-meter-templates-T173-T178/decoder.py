"""Reference scalar-only transform; never connects or publishes to any broker."""
import math,re
NUM=re.compile(r'[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]{1,3})?\Z')
RULES={'einspeisung_bezug':'grid_power_raw','pv_leistung':'pv_power_raw'}
class Decoder:
 def __init__(self, box, max_age=120):
  if not isinstance(box,str) or not re.fullmatch(r'[A-Za-z0-9_-]{1,64}',box):raise ValueError('explicit exact box segment')
  if not isinstance(max_age,(int,float)) or not 1<=max_age<=600:raise ValueError('operator freshness bound 1..600 s')
  self.prefix='solaranzeige/'+box+'/'
  self.age=max_age;self.reset()
 def topics(self):return [self.prefix+x for x in RULES]
 def reset(self):self.cache={}
 def receive(self,topic,payload,now,retained=False):
  if topic not in self.topics() or retained or not isinstance(payload,str) or len(payload)>128 or not math.isfinite(now):return None
  key=RULES[topic[len(self.prefix):]];s=payload.strip()
  if not NUM.fullmatch(s):self.cache.pop(key,None);return None
  n=float(s)
  if not math.isfinite(n):self.cache.pop(key,None);return None
  self.cache[key]=(n,now)
  return {key:n}
 def snapshot(self,now):
  if not math.isfinite(now):return {}
  return {k:v for k,(v,t) in self.cache.items() if 0<=now-t<=self.age}
