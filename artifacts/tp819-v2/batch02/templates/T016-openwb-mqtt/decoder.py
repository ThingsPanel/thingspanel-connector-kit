"""Pure read-only decoder for fixed legacy openWB MQTT source topics.
No network client, credentials, control or source publishing; caller must use
authorized exact subscriptions, receiver monotonic clock and retain flag.
"""
import math,re
from dataclasses import dataclass
RULES={'W':('charge_power_w','number'),'kWhCounter':('charge_energy_kwh','counter'),'APhase1':('current_l1_a','number'),'APhase2':('current_l2_a','number'),'APhase3':('current_l3_a','number'),'boolPlugStat':('plugged','bool'),'boolChargeStat':('charging','bool')}
BOOL={'0':0,'1':1,'false':0,'true':1}
NUM=re.compile(r'[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]{1,3})?\Z')
@dataclass
class Decoder:
    loadpoint:int
    configured:bool=False
    last_alive:float|None=None
    def __post_init__(self):
        if type(self.loadpoint) is not int or not 1<=self.loadpoint<=65535:raise ValueError('explicit positive loadpoint required')
        self.prefix=f'openWB/lp/{self.loadpoint}/'
    def topics(self):
        return ['openWB/system/Timestamp',self.prefix+'boolChargePointConfigured',*[self.prefix+x for x in RULES]]
    def reset(self):self.configured=False;self.last_alive=None
    def receive(self,topic,payload,now,retained=False):
        if not isinstance(payload,str) or len(payload)>128 or not math.isfinite(now):return None
        s=payload.strip()
        if topic=='openWB/system/Timestamp':
            # Pinned client uses this only as a message-arrival freshness signal;
            # no device clock unit inferred and retained old timestamp ignored.
            if retained or not s:return None
            self.last_alive=now;return None
        if topic==self.prefix+'boolChargePointConfigured':
            self.configured=bool(BOOL[s]) if s in BOOL else False
            return None
        if retained or not self.configured or self.last_alive is None or not 0<=now-self.last_alive<=15:return None
        if not topic.startswith(self.prefix):return None
        rule=RULES.get(topic[len(self.prefix):])
        if rule is None:return None
        key,kind=rule
        if kind=='bool':
            if s not in BOOL:return None
            return {key:BOOL[s]}
        if not NUM.fullmatch(s):return None
        n=float(s)
        if not math.isfinite(n) or (kind=='counter' and n<0):return None
        return {key:n}
