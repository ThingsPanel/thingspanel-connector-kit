"""Offline read-only normalization for two permitted source schemas.
No HTTP client, provider auth, credentials, schedules or network writes.
Input fixtures are synthetic; normalized P014 endpoint is NOT a deployed service.
"""
import datetime as dt
import math
from zoneinfo import ZoneInfo
from urllib.parse import urlencode
UTC=dt.timezone.utc
PARIS=ZoneInfo('Europe/Paris')
def stamp(x):
    if not isinstance(x,str):raise ValueError('timestamp string')
    t=dt.datetime.fromisoformat(x.replace('Z','+00:00'))
    if t.tzinfo is None:raise ValueError('timestamp must carry offset')
    return t.astimezone(UTC)
def iso(t):return t.astimezone(UTC).isoformat().replace('+00:00','Z')
def number(x):
    if isinstance(x,bool) or not isinstance(x,(int,float)) or not math.isfinite(x):
        raise ValueError('finite number required')
    return float(x)
def validated_rows(rows):
    rows.sort(key=lambda x:x['start'])
    if not rows or len(rows)>512:raise ValueError('empty or too many records')
    for i,r in enumerate(rows):
        if r['end']<=r['start'] or (i and rows[i-1]['end']>r['start']):raise ValueError('invalid overlap or duplicate interval')
    return rows
def request_brightsky(lat,lon,now):
    # Public DWD coverage in Germany only as reviewed; caller confirms actual
    # station/geographic scope. Coordinates here illustrative broad box check.
    lat,lon=number(lat),number(lon)
    if not (47<=lat<=56 and 5<=lon<=16):raise ValueError('only reviewed Germany vicinity; confirm actual location')
    if now.tzinfo is None:raise ValueError('aware UTC time required')
    d=now.astimezone(UTC).date()
    return 'https://api.brightsky.dev/weather?'+urlencode({'lat':lat,'lon':lon,'date':d.isoformat(),'last_date':(d+dt.timedelta(days=5)).isoformat(),'tz':'UTC','units':'dwd'})
def brightsky(payload,now):
    if now.tzinfo is None:raise ValueError('aware time')
    if not isinstance(payload.get('weather'),list) or not isinstance(payload.get('sources'),list):raise ValueError('shape')
    sources={}
    for s in payload['sources']:
        id=s.get('id')
        if type(id) is not int or id in sources:raise ValueError('source identity')
        sources[id]=s.get('observation_type')
    rows=[];seen=set()
    for r in payload['weather']:
        sid=r.get('source_id')
        if type(sid) is not int or sid not in sources:raise ValueError('unverified source identity')
        if sources[sid]!='forecast':continue
        t=stamp(r.get('timestamp'));end=t+dt.timedelta(hours=1)
        if t.minute or t.second or t.microsecond:raise ValueError('expected hourly timestamp')
        if t in seen:raise ValueError('duplicate forecast timestamp')
        seen.add(t)
        if end<=now.astimezone(UTC):continue
        if r.get('temperature') is None:continue
        value=number(r['temperature'])
        rows.append({'start':iso(t),'end':iso(end),'value':value})
    return {'provider':'dwd-brightsky','unit':'C','semantics':'forecast-hourly-no-interpolation','records':validated_rows(rows)}
def tempo(payload,prices,valid_from,valid_until,now):
    # Only explicit user-confirmed prices and UTC effective interval. No current
    # supplier default, external price scraping, prediction or inferred unknown day.
    if payload.get('status')!='ok' or not isinstance(payload.get('history'),list):raise ValueError('calendar unavailable')
    vf,vt=stamp(valid_from),stamp(valid_until)
    if vf>=vt or now.tzinfo is None:raise ValueError('invalid tariff validity')
    colors={'BLEU','BLANC','ROUGE'}
    if set(prices)!=colors:raise ValueError('all three color rates required')
    checked={}
    for c,r in prices.items():
        if set(r)!={'hp','hc'}:raise ValueError('both periods required')
        checked[c]={k:number(v) for k,v in r.items()}
    seen=set();rows=[]
    today=now.astimezone(PARIS).date()
    for r in payload['history']:
        d=dt.date.fromisoformat(r['date'])
        if d in seen:raise ValueError('duplicate color date')
        seen.add(d)
        if d>today+dt.timedelta(days=1):raise ValueError('future color beyond next day not accepted')
        color=r.get('couleur_reelle')
        if color is None:continue
        if color not in colors:raise ValueError('unknown official color')
        local=lambda day,h:dt.datetime.combine(day,dt.time(h),tzinfo=PARIS).astimezone(UTC)
        boundaries=[local(d,6),local(d,22),local(d+dt.timedelta(days=1),6)]
        for a,b,key in zip(boundaries,boundaries[1:],('hp','hc')):
            if b<=now.astimezone(UTC):continue
            if not (vf<=a<b<=vt):raise ValueError('interval crosses unverified tariff validity')
            rows.append({'start':iso(a),'end':iso(b),'value':checked[color][key]})
    return {'provider':'calendrier-tempo','unit':'EUR/kWh','semantics':'official-colors-user-rates-scheduled','records':validated_rows(rows)}
