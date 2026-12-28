#!/usr/bin/env python3
"""Offline voucher generator, never contacts real devices or uploads identities."""
import argparse,ipaddress,json,os,pathlib,re
p=argparse.ArgumentParser()
p.add_argument('--host',required=True,help='Explicit operator-approved private LAN IP only')
p.add_argument('--serial',required=True,help='Owner-confirmed serial; not fetched by this tool')
p.add_argument('--alias',required=True)
p.add_argument('--model',required=True,choices=['SolarFlow 2400 AC','SolarFlow 2400 Pro'])
p.add_argument('--out',required=True,type=pathlib.Path)
a=p.parse_args()
try: ip=ipaddress.ip_address(a.host)
except ValueError: p.error('literal RFC1918 or ULA address required')
ranges=[ipaddress.ip_network(n) for n in ('10.0.0.0/8','172.16.0.0/12','192.168.0.0/16','fc00::/7')]
if not any(ip.version==n.version and ip in n for n in ranges): p.error('only private LAN addresses permitted; no real request sent')
if not re.fullmatch(r'[A-Za-z0-9_-]{6,64}',a.serial) or not re.fullmatch(r'[A-Za-z0-9_-]{1,48}',a.alias) or a.serial=='REPLACE-WITH-OWNER-SERIAL':
 p.error('operator alias and serial must be explicitly valid')
cfg=json.loads(pathlib.Path(__file__).with_name('voucher.example.json').read_text())
c=cfg['poll_config']
c['endpoint']='http://'+(f'[{ip}]' if ip.version==6 else str(ip))+'/properties/report'
c['success_value']=a.serial
c['static_device_id']=a.alias
data=json.dumps(cfg,separators=(',',':'),ensure_ascii=False).encode()
if len(data)>999:p.error('compact voucher exceeds backend field budget')
fd=os.open(a.out,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
with os.fdopen(fd,'wb') as f:f.write(data)
print('Offline voucher written. No network request. Use only approved endpoint CIDR; do not share private serial.')
