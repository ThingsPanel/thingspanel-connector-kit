"""Provider-neutral scalar mapping of documented external MQTT topics, fixture-only.
No network, credentials, pairing, proprietary protocol, or source publishing.
"""
import math,re
NUM=re.compile(r'[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)\Z')
RULES={'phev/battery/level':'drive_battery_level_raw','phev/charge/plug':'plugged_raw','phev/charge/charging':'charging_raw'}
class Decoder:
 def __init__(self,max_age=600):
  if not isinstance(max_age,(int,float)) or not 1<=max_age<=600:raise ValueError("freshness bound")
  self.max_age=max_age;self.reset()
 def topics(self):return list(RULES)
 def reset(self):self.cache={}
 def recv(self,topic,payload,now,retained=False):
  if topic not in RULES or retained or not isinstance(payload,str) or len(payload)>64 or not math.isfinite(now):return None
  key=RULES[topic];v=None
  if topic=='phev/battery/level':
   if NUM.fullmatch(payload):
    val=float(payload)
    if math.isfinite(val) and 0<=val<=100:v=val
  elif topic=='phev/charge/plug':v={'connected':1,'unplugged':0}.get(payload)
  elif topic=='phev/charge/charging':v={'on':1,'off':0}.get(payload)
  if v is None:self.cache.pop(key,None);return None
  self.cache[key]=(v,now);return {key:v}
 def snapshot(self,now):
  if not math.isfinite(now):return {}
  return {k:v for k,(v,t) in self.cache.items() if 0<=now-t<=self.max_age}
