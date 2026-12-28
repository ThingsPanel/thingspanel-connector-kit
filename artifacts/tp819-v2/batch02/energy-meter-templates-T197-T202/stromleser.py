"""Scope-only normalization reference. No network, broker, credentials or deployment adapter."""
import re, math
NUM=re.compile(r'[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)\Z')
RULES={'16.7.0':('grid_net_power',{'W':1,'kW':1000,'mW':.001},False),'1.8.0':('total_import_energy',{'Wh':.001,'kWh':1,'MWh':1000},True),'2.8.0':('total_export_energy',{'Wh':.001,'kWh':1,'MWh':1000},True)}
def normalize(body, expected_id, now, max_age=120):
 if not isinstance(body,dict) or not isinstance(expected_id,str) or not expected_id or body.get('device_id') != expected_id:raise ValueError('identity')
 if not math.isfinite(now) or not 1<=max_age<=600:raise ValueError('age policy')
 ts=body.get('timestamp')
 if not isinstance(ts,str) or not re.fullmatch('[0-9]{1,11}',ts) or not 0<=now-int(ts)<=max_age:raise ValueError('timestamp stale or invalid')
 result={}
 for obis,(field,units,counter) in RULES.items():
  raw=body.get(obis)
  if not isinstance(raw,str) or len(raw)>96:continue
  bits=raw.split()
  if len(bits)!=2 or not NUM.fullmatch(bits[0]) or bits[1] not in units:continue
  v=float(bits[0])*units[bits[1]]
  if math.isfinite(v) and (not counter or v>=0):result[field]=v
 return result
