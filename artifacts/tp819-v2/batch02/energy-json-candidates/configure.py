#!/usr/bin/env python3
"""Generate config only. No network, credentials, writes to provider, or account lookup."""
import argparse,json,re,math
from urllib.parse import urlencode
def base(provider,source,endpoint,region,metric,kind,unit,interval,attribution,license_,source_url):
    return dict(provider_id=provider,source_id=source,endpoint=endpoint,region=region,auth={'type':'none'},lock_auth=True,interval_seconds=interval,timezone='UTC',market_timezone='Europe/London',metric=metric,series_type=kind,input_unit=unit,timestamp_mode='rfc3339',attribution=attribution,data_license=license_,data_source_url=source_url)
def finish(c):
    out={'energy_config':c}
    if len(json.dumps(out,separators=(',',':')))>=1000:raise ValueError('exceeds v1.4.10 voucher cap')
    return out
def solar(lat,lon,declination,azimuth,kwp):
    numbers=(lat,lon,declination,azimuth,kwp)
    if not all(math.isfinite(n) for n in numbers) or not (-90<=lat<=90 and -180<=lon<=180 and 0<=declination<=90 and -180<=azimuth<=180 and 0<kwp<=100000):raise ValueError('invalid site geometry')
    path='/'.join(format(n,'.6g') for n in numbers)
    c=base('forecast-solar','solar-'+path.replace('/','_'),'https://api.forecast.solar/estimate/'+path+'?time=utc&full=1&resolution=60','site','power','forecast','W',3600,'Forecast.Solar','Public plan; no redistribution rights asserted','https://forecast.solar/pricing')
    c['source_id']='solar-'+__import__('hashlib').sha256(path.encode()).hexdigest()[:20]
    c.update(market_timezone='UTC',record_mode='timestamp_map',records_path='/result/watts',start_path='/start',value_path='/value',duration_seconds=3600,root_guards=[{'path':'/message/code','equals':0}],rate_group='forecast-solar-public',min_request_gap_seconds=310)
    return finish(c)
def neso(region=None,postcode=None):
    if (region is None)==(postcode is None):raise ValueError('exactly one region ID or outward postcode required')
    if region is not None:
        if type(region)!=int or not 1<=region<=17:raise ValueError('region ID outside documented range')
        suffix='regionid/'+str(region);guard={'path':'/data/regionid','equals':region};identity='region-'+str(region)
    else:
        postcode=postcode.upper().strip()
        if not re.fullmatch(r'[A-Z]{1,2}[0-9][A-Z0-9]?',postcode):raise ValueError('outward postcode only (no household code)')
        suffix='postcode/'+postcode;guard={'path':'/data/postcode','equals':postcode};identity='postcode-'+postcode
    c=base('neso','neso-'+identity,'https://api.carbonintensity.org.uk/regional/intensity/__from_utc__/fw48h/'+suffix,'GB-'+identity,'carbon_intensity','forecast','gCO2/kWh',600,'National Energy System Operator Carbon Intensity API','CC BY 4.0 + API terms; no resale/endorsement','https://carbonintensity.org.uk/')
    c.update(timestamp_mode='iso_minute',records_path='/data/data',start_path='/from',end_path='/to',value_path='/intensity/forecast',root_guards=[guard],rolling_from_utc=True,rate_group='neso',min_request_gap_seconds=60)
    return finish(c)
def octopus(product,region):
    # Narrow manually verified Agile single-rate import, no account auth, no ambiguous payment variants.
    if not re.fullmatch(r'AGILE(?:-[A-Z0-9]+){1,7}',product) or len(product)>64:raise ValueError('explicit Agile product code required')
    if region not in 'A B C D E F G H J K L M N P'.split():raise ValueError('unknown DNO region')
    endpoint=f'https://api.oegb-kraken.energy/v1/products/{product}/electricity-tariffs/E-1R-{product}-{region}/standard-unit-rates/?page_size=200'
    c=base('octopus','octopus-'+__import__('hashlib').sha256((product+region).encode()).hexdigest()[:16],endpoint,'GB-'+region,'price','scheduled','GBp/kWh',1800,'Octopus Energy Agile (VAT incl)','Public API; no resale','https://octopus.energy/smart/agile/')
    c.update(records_path='/results',start_path='/valid_from',end_path='/valid_to',value_path='/value_inc_vat',root_guards=[{'path':'/next','equals':None}],record_guards=[{'path':'/payment_method','equals':None}],query_window={'mode':'rfc3339','start_offset_days':0,'end_offset_days':2,'start_param':'period_from','end_param':'period_to'},rate_group='octopus-public',min_request_gap_seconds=60)
    del c['timestamp_mode'] # exact default RFC3339; fit platform voucher limit
    return finish(c)
if __name__=='__main__':
    p=argparse.ArgumentParser();sub=p.add_subparsers(dest='kind',required=True);a=sub.add_parser('solar')
    for k in ('lat','lon','declination','azimuth','kwp'):a.add_argument(k,type=float)
    a=sub.add_parser('neso');g=a.add_mutually_exclusive_group(required=True);g.add_argument('--region',type=int);g.add_argument('--postcode')
    a=sub.add_parser('octopus');a.add_argument('product');a.add_argument('region')
    a=p.parse_args();d=vars(a);kind=d.pop('kind');print(json.dumps(globals()[kind](**d),ensure_ascii=False,indent=2))
