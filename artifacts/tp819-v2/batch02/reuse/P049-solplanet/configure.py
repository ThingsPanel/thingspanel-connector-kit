#!/usr/bin/env python3
"""Offline render P049 P001 voucher. Never contacts equipment."""
import argparse,hashlib,ipaddress,json,pathlib,re,urllib.parse,os
def render(profile,host,isn):
    d=json.loads(pathlib.Path(__file__).with_name('profiles.json').read_text())
    p=next(x for x in d['profiles'] if x['profile']==profile)
    host=host.strip('[]')
    try:
        ip=ipaddress.ip_address(host)
    except ValueError:
        if ':' in host or not re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?',host) or re.fullmatch(r'[0-9.]+',host):raise ValueError('plain authorized host/IP required') from None
    else:
        if ip.is_unspecified or ip.is_link_local or ip.is_multicast:raise ValueError('invalid address scope')
        host='['+str(ip)+']' if ip.version==6 else str(ip)
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._-]{0,95}',isn) or isn.upper().startswith('REPLACE'):
        raise ValueError('operator verified inverter isn required')
    c=p['poll_config']
    c['endpoint']='http://'+host+':8484/getdevdata.cgi?'+urllib.parse.urlencode({'device':p['source_device'],'sn':isn})
    c['static_device_id']='solplanet-'+profile+'-'+hashlib.sha256(isn.encode()).hexdigest()[:24]
    return {'poll_config':c}
if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('profile',choices=['grid','pv','battery','pv-battery']);p.add_argument('--host',required=True);p.add_argument('--isn',required=True);p.add_argument('--out',type=pathlib.Path,required=True)
    a=p.parse_args();c=render(a.profile,a.host,a.isn);fd=os.open(a.out,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
    with os.fdopen(fd,'w') as f:json.dump(c,f,indent=2);f.write('\n')
    print('Created private local voucher, no network call.')
