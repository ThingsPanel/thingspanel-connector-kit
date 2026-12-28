"""Read-only synthetic fixture gate. All mutations target the fresh isolated lab tenant."""
from lab_api import *
import socket, struct, threading, subprocess, ipaddress, math, sys, re

IMAGE='sha256:ed1c187c532c038d4e21dba6d388f7628fca1bc2c0346cbb6e9d03c7f4e4fb52'
MATRIX=[('T002','lv-any-bank1-rs485'),('T003','standard-grid-bank1-tcpip'),('T005','battery-rs485'),('T008','pv-tcpip')]
# Strict subset of the immutable first-batch profiles, no template source
# modification. Manufacturer references and excluded fields documented separately.
VALUES={
 'T002':{'pv_input_power_1':(0,420),'pv_input_power_2':(1100,1210),'battery_soc':(45,48)},
 'T003':{'grid_power':(-1234,2345),'grid_phase_power_1':(0,-555),'grid_voltage_1':(2300,2310),'grid_current_1':(0,25),'pv_input_power_1':(0,1250),'pv_input_power_2':(1100,1200)},
 'T005':{'battery_power':(-800,900),'battery_soc':(450,470)},
 'T008':{'pv_dc_power':(0,1234),'pv_energy':(72345,72355),'rated_power':(50,50)}
}
def subset(profile,task):
    import copy
    p=copy.deepcopy(profile)
    keys=set(VALUES[task])
    p['fields']=[f for f in p['fields'] if f['key'] in keys]
    assert {f['key'] for f in p['fields']}==keys
    pc=p['device_config']['protocol_config']
    pc['CommandRawList']=[c for c in pc['CommandRawList'] if c['DataIdentifierListStr'] in keys]
    assert len(pc['CommandRawList'])==len(keys)
    assert all(c['FunctionCode'] in (3,4) for c in pc['CommandRawList'])
    legacy=p['legacy_thing_model']
    legacy['telemetry']=[f for f in legacy['telemetry'] if f['data_identifier'] in keys]
    assert len(legacy['telemetry'])==len(keys) and not legacy['commands'] and not legacy['attributes']
    p['task']=task
    return p
def wait(label, fn, timeout=180):
    end=time.monotonic()+timeout
    while time.monotonic()<end:
        try:
            if fn(): print('PASS '+label,flush=True); return
        except (RuntimeError,TimeoutError,urllib.error.URLError):pass
        time.sleep(3)
    print('FAIL_GATE '+label,flush=True);raise RuntimeError('gate timeout '+label)

def installation(admin):
    catalog=api('GET','/api/v1/plugin/catalog',admin)
    entry=next(x for x in catalog if x['id']=='modbus')
    print('GATE_MODBUS catalog present',flush=True)
    existing=entry.get('installation')
    if not existing:
        existing=api('POST','/api/v1/plugin/installs',admin,{'plugin_id':'modbus','config':{}},headers={'Idempotency-Key':'tp819-template-modbus-only'})
    print('GATE_MODBUS accepted yes',flush=True)
    previous=[]
    def enabled():
        x=api('GET','/api/v1/plugin/installs/'+existing['id'],admin)
        st=x.get('state');st=st if st in ('enabled','installing','failed','disabled','error') else 'other'
        if not previous or previous[-1]!=st:
            print('GATE_MODBUS state '+st,flush=True);previous.append(st)
        if x.get('state')=='enabled':return True
        assert x.get('state') not in ('failed','disabled','error')
        return False
    wait('official modbus enabled',enabled,300)
    ledger=json.loads(subprocess.check_output(['docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation']))
    cid=ledger['instances']['modbus']['container_id']
    x=json.loads(subprocess.check_output(['docker','inspect',cid]))[0]
    assert x['Id']==cid and x['Image']==IMAGE and x['State']['Running']
    print('GATE_MODBUS activated exact-image',flush=True)
    print('PASS actual official Agent container image pin')
    return x['NetworkSettings']['Networks'][os.environ['TP819_PROJECT']+'_thingspanel_network']['IPAddress']

def exact(sock,n):
    acc=b''
    while len(acc)<n:
        data=sock.recv(n-len(acc))
        if not data:raise EOFError()
        acc+=data
    return acc

def crc16(buf):
    crc=65535
    for b in buf:
        crc^=b
        for _ in range(8):crc=(crc>>1)^0xa001 if crc&1 else crc>>1
    return struct.pack('<H',crc)

def fixture(profile,recovery=False):
    # Deliberately distinct manufacturer-plausible synthetic raw values:
    # signed negatives, good zeros, scaled U16s, switched 32-bit energy words.
    maps={}; expected={}
    for f in profile['fields']:
        n=f['quantity'];kind=f['data_type']
        raw=VALUES[profile['task']][f['key']][1 if recovery else 0]
        assert raw not in f.get('invalid_raw_values',[])
        if kind=='float32':
            assert n==2
            data=struct.pack('>f',raw)
        else:
            data=raw.to_bytes(2*n,'big',signed=kind in ('int16','int32'))
        if f['word_order']=='CDAB':
            assert n==2;data=data[2:]+data[:2]
        else:assert f['word_order']=='BIG'
        assert f['data_type'] in ('int16','uint16','int32','uint32','float32') and f['function_code'] in (3,4)
        key=(f['function_code'],f['register'],n)
        assert key not in maps
        maps[key]=data
        expected[f['key']]=raw*f['scale']
    return maps,expected

class Gateway:
    def __init__(self, ip, voucher, profile,recovery=False):
        self.ip=ip;assert ipaddress.ip_address(ip) in ipaddress.ip_network('172.31.219.0/24')
        self.voucher=voucher;self.profile=profile
        self.maps,self.expected=fixture(profile,recovery);self.seen=set();self.stop=threading.Event();self.errors=[]
    def run(self):
        try:
            with socket.create_connection((self.ip,1502),timeout=10) as s:
                s.sendall(self.voucher.encode());s.settimeout(3)
                while not self.stop.is_set():
                    try:
                        if self.profile['transport']=='rs485':
                            req=exact(s,8)
                            assert crc16(req[:6])==req[6:]
                            unit,fc,addr,n=struct.unpack('>BBHH',req[:6]);head=b''
                        else:
                            req=exact(s,12)
                            tid,proto,length,unit,fc,addr,n=struct.unpack('>HHHBBHH',req)
                            assert proto==0 and length==6
                            head=struct.pack('>HHH',tid,0,3+2*n)
                    except socket.timeout:continue
                    assert unit==self.profile['default_slave'] and fc in (3,4)
                    key=(fc,addr,n);data=self.maps[key];response=bytes([unit,fc,len(data)])+data
                    if self.profile['transport']=='rs485':response+=crc16(response)
                    s.sendall(head+response);self.seen.add(key)
        except EOFError:
            if not self.stop.is_set():self.errors.append('premature EOF')
        except Exception as e:
            if not self.stop.is_set():self.errors.append(type(e).__name__)

def lab_name(label):
    # Stock backend devices table device_number varchar(36), despite API validation
    # allowing a longer name. One matrix profile per task gives unique short IDs.
    name='TP819-LAB-'+label.split('-',1)[0]
    assert len(name+'-gateway')<=36 and len(name+'-child')<=36
    return name

def create(kind, token, name, payload, querypath):
    obj=api('POST',kind,token,payload)
    if isinstance(obj,dict) and obj.get('id'):return obj['id']
    data=api('GET',querypath,token,query={'name':name,'page':1,'page_size':20})
    rows=data['list'];hits=[r for r in rows if r['name']==name];assert len(hits)==1
    return hits[0]['id']

def main():
    admin,tenant=init();ip=installation(admin)
    if sys.argv[1]=='install':return
    root=pathlib.Path(sys.argv[2])/'artifacts/tp819-v2'
    rows=[]
    for task,pname in MATRIX:
        f=next(root.glob('batch*/templates/'+task+'-*.json'))
        p=subset(next(p for p in json.loads(f.read_text())['profiles'] if p['profile']==pname),task)
        label=task+'-'+pname;name=lab_name(label)
        tid=create('/api/v1/device/template',tenant,name,{'name':name,'description':'Synthetic read-only fixture; not hardware'},'/api/v1/device/template')
        for field in p['legacy_thing_model']['telemetry']:api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':tid})
        typ=p['device_config']['protocol_type']
        gcn=name+'-gateway-cfg';gc=create('/api/v1/device_config',tenant,gcn,{'name':gcn,'device_type':'2','protocol_type':typ,'device_conn_type':'A','voucher_type':'REG_PKG'},'/api/v1/device_config')
        cn=name+'-child-cfg';cc=create('/api/v1/device_config',tenant,cn,{'name':cn,'device_type':'3','protocol_type':typ,'device_conn_type':'A','device_template_id':tid,'protocol_config':json.dumps(p['device_config']['protocol_config'])},'/api/v1/device_config')
        # Configure the supported telemetry-based child heartbeat, not a fabricated
        # status publish. Existing driver reports explicit status only for the gateway.
        # Representative fixtures all poll at 15s; the 120s timeout is comfortably
        # larger than a complete poll cycle and is only applied to this fresh child config.
        api('PUT','/api/v1/device_config',tenant,{'id':cc,'other_config':json.dumps({'heartbeat':120,'online_timeout':0})})
        actual_cfg=api('GET','/api/v1/device_config/'+cc,tenant)
        cfg=actual_cfg.get('other_config')
        if isinstance(cfg,str):cfg=json.loads(cfg)
        assert isinstance(cfg,dict) and cfg.get('heartbeat')==120 and cfg.get('online_timeout',0)==0
        print('PASS '+label+' heartbeat-config',flush=True)
        voucher='TP819-LAB-'+secrets.token_hex(12)
        gn=name+'-gateway';gid=create('/api/v1/device',tenant,gn,{'name':gn,'device_number':gn,'device_config_id':gc,'voucher':json.dumps({'reg_pkg':voucher},separators=(',',':'))},'/api/v1/device')
        print('PASS '+label+' gateway-device-created',flush=True)
        dn=name+'-child';did=create('/api/v1/device',tenant,dn,{'name':dn,'device_number':dn,'parent_id':gid,'device_config_id':cc,'sub_device_addr':str(p['default_slave'])},'/api/v1/device')
        print('PASS '+label+' template-and-binding',flush=True)
        g=Gateway(ip,voucher,p);rows.append((label,g,gid,did,cc,gc,tid,dn,gn))
    subprocess.run(['python3','tools/scope_sync.py','once','--stack-dir',os.getcwd()],check=True,stdout=subprocess.DEVNULL)
    threads=[]
    for _,g,*_ in rows:
        t=threading.Thread(target=g.run,daemon=True);t.start();threads.append(t)
    def eq(a,b):return isinstance(a,(int,float)) and not isinstance(a,bool) and math.isclose(a,b,abs_tol=1e-7,rel_tol=1e-10)
    def broker_evidence(label,phase,gid):
        try:
            ev=api('GET','/api/v1/device/status/evidence/'+gid,tenant)
            status=ev.get('status');status=status if status in ('online','offline','unknown') else 'other'
            fresh=ev.get('fresh');fresh=('true' if fresh else 'false') if isinstance(fresh,bool) else 'other'
            n=ev.get('connections');n='positive' if isinstance(n,int) and n>0 else 'zero' if n==0 else 'other'
            phase_route=ev.get('route_phase');phase_route=phase_route if phase_route in ('active','connecting','inactive','draining') else 'other'
            print(f'BROKER_DIAG {label} {phase} status={status} fresh={fresh} connections={n} route={phase_route}',flush=True)
            return ev
        except (RuntimeError,TimeoutError,urllib.error.URLError):
            print(f'BROKER_DIAG {label} {phase} unavailable',flush=True)
            return {}
    def strict_gateway_online(label,gid):
        r=api('GET','/api/v1/device/online/status/'+gid,tenant)
        ev=api('GET','/api/v1/device/status/evidence/'+gid,tenant)
        return r.get('is_online')==1 and r.get('device_status')==1 and ev.get('status')=='online' and ev.get('fresh') is True
    lifecycle_failures=[]
    try:
        for label,g,gid,did,*_ in rows:
            wait(label+' wire-requests',lambda:g.seen==set(g.maps) and not g.errors)
            def current():
                got=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
                values={r['key']:r['value'] for r in got if r.get('device_id')==did and r.get('ts') is not None}
                return all(eq(values.get(k),v) for k,v in g.expected.items())
            wait(label+' current',current)
            def history():
                now=int(time.time())
                for k,v in g.expected.items():
                    got=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':k,'start_time':now-600,'end_time':now+2})
                    if not any(r.get('device_id')==did and r.get('key')==k and r.get('ts') is not None and eq(r.get('value'),v) for r in got):return False
                return True
            wait(label+' history',history)
            previous_status=[]
            def online():
                gateway=api('GET','/api/v1/device/online/status/'+gid,tenant)
                r=api('GET','/api/v1/device/online/status/'+did,tenant)
                def safe_state(x):
                    return 'online' if x.get('is_online')==1 and x.get('device_status')==1 else 'offline' if x.get('is_online')==0 and x.get('device_status')==0 else 'other'
                observed=(safe_state(gateway),safe_state(r))
                if not previous_status or previous_status[-1]!=observed:
                    print('ONLINE_DIAG '+label+' gateway='+observed[0]+' child='+observed[1],flush=True)
                    previous_status.append(observed)
                return observed[1]=='online'
            wait(label+' online',online)
            broker_evidence(label,'before-reconnect',gid)
        # scope_sync restarts the broker, so one-shot real gateway registration status
        # can race MQTT reconnect. Closing synthetic connections and registering again
        # only AFTER actual child telemetry proved MQTT path is live is normal lifecycle.
        for _,g,*_ in rows:g.stop.set()
        for t in threads:t.join(5)
        time.sleep(18)
        for label,g,gid,did,*_ in rows:
            broker_evidence(label,'after-disconnect',gid)
            # A disconnected fixture cannot supply new measurements. Verify the
            # platform retains the last measured data, rather than synthesizing zeros.
            got=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
            vals={r['key']:r['value'] for r in got if r.get('device_id')==did and r.get('ts') is not None}
            if all(eq(vals.get(k),v) for k,v in g.expected.items()):
                print('PASS '+label+' disconnected-last-value',flush=True)
            else:
                print('FAIL_GATE '+label+' disconnected-last-value',flush=True);lifecycle_failures.append(label)
        refreshed=[]
        for label,g,gid,did,cc,gc,tid,dn,gn in rows:
            new=Gateway(ip,g.voucher,g.profile,recovery=True)
            refreshed.append((label,new,gid,did,cc,gc,tid,dn,gn))
        rows=refreshed
        threads=[]
        for _,g,*_ in rows:
            t=threading.Thread(target=g.run,daemon=True);t.start();threads.append(t)
        # All new sockets started together. Actual updated readings disambiguate old cache.
        for label,g,gid,did,*_ in rows:
            wait(label+' reconnect-wire',lambda:g.seen==set(g.maps) and not g.errors)
            def recovered():
                got=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
                values={r['key']:r['value'] for r in got if r.get('device_id')==did and r.get('ts') is not None}
                return all(eq(values.get(k),v) for k,v in g.expected.items())
            wait(label+' reconnect-current',recovered)
            def recovered_history():
                now=int(time.time())
                for k,v in g.expected.items():
                    got=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':k,'start_time':now-600,'end_time':now+2})
                    if not any(r.get('device_id')==did and r.get('key')==k and eq(r.get('value'),v) for r in got):return False
                return True
            wait(label+' reconnect-history',recovered_history)
            broker_evidence(label,'after-reconnect',gid)
            if strict_gateway_online(label,gid):
                print('PASS '+label+' gateway-online',flush=True)
            else:
                print('FAIL_GATE '+label+' gateway-online',flush=True);lifecycle_failures.append(label)
    finally:
        for _,g,*_ in rows:g.stop.set()
        for t in threads:t.join(5)
    time.sleep(18)
    for label,_,gid,*_ in rows:
        ev=broker_evidence(label,'final-disconnect',gid)
        state=api('GET','/api/v1/device/online/status/'+gid,tenant)
        # Offline is only a proven transition when a genuinely online observation preceded it.
        if label not in lifecycle_failures and ev.get('status')=='offline' and ev.get('fresh') is True and state.get('is_online')==0 and state.get('device_status')==0:
            print('PASS '+label+' gateway-offline-transition',flush=True)
        else:
            print('FAIL_GATE '+label+' gateway-offline-transition',flush=True)
            if label not in lifecycle_failures:lifecycle_failures.append(label)
    def checked_absence(list_endpoint,name,object_id):
        data=api('GET',list_endpoint,tenant,query={'name':name,'page':1,'page_size':20})
        assert isinstance(data,dict) and 'list' in data and isinstance(data.get('total'),int) and not isinstance(data['total'],bool)
        rows,total=data['list'],data['total']
        assert total>=0
        if rows is None:return total==0
        assert isinstance(rows,list) and all(isinstance(x,dict) and x.get('id') for x in rows)
        # Name filter may return similar rows; require complete enumeration.
        if total!=len(rows):return False
        return not any(x.get('id')==object_id for x in rows)
    def clean(label,phase,endpoint,object_id,list_endpoint,name):
        # Each target is an ID freshly created by this isolated test. Preserve
        # dependency order (child, gateway, configs, template), never retry a
        # possibly committed DELETE; verify each absence by tenant list read.
        print('CLEANUP_GATE START '+label+' '+phase,flush=True)
        try:
            api('DELETE',endpoint+object_id,tenant)
            wait(label+' '+phase+'-absent',lambda:checked_absence(list_endpoint,name,object_id),90)
        except Exception as exc:
            name=type(exc).__name__
            safe_name=name if name in ('RuntimeError','AssertionError','KeyError','ValueError','TimeoutError','URLError','TypeError') else 'OtherError'
            print('CLEANUP_GATE FAIL '+label+' '+phase+' '+safe_name,flush=True)
            if isinstance(exc,RuntimeError):
                code=re.search(r'(?:HTTP ([0-9]{3}), code |returned code )([0-9]{1,9})$',str(exc))
                if code:print('CLEANUP_GATE CODE '+label+' '+phase+' '+(code.group(1) or 'none')+' '+code.group(2),flush=True)
            raise
        print('CLEANUP_GATE PASS '+label+' '+phase,flush=True)
    for label,g,gid,did,cc,gc,tid,dn,gn in rows:
        name=lab_name(label)
        for phase,endpoint,oid,list_endpoint,nm in [('child-device','/api/v1/device/',did,'/api/v1/device',dn),('gateway-device','/api/v1/device/',gid,'/api/v1/device',gn),('child-config','/api/v1/device_config/',cc,'/api/v1/device_config',name+'-child-cfg'),('gateway-config','/api/v1/device_config/',gc,'/api/v1/device_config',name+'-gateway-cfg'),('template','/api/v1/device/template/',tid,'/api/v1/device/template',name)]:
            clean(label,phase,endpoint,oid,list_endpoint,nm)
        print('PASS '+label+' cleanup',flush=True)
    if lifecycle_failures:raise RuntimeError('strict gateway lifecycle unresolved')
if __name__=='__main__':main()
