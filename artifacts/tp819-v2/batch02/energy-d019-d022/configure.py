#!/usr/bin/env python3
import json,sys
def predictor(region):
    regions={'DE':'Europe/Berlin','AT':'Europe/Vienna','BE':'Europe/Brussels','NL':'Europe/Amsterdam','SE1':'Europe/Stockholm','SE2':'Europe/Stockholm','SE3':'Europe/Stockholm','SE4':'Europe/Stockholm','DK1':'Europe/Copenhagen','DK2':'Europe/Copenhagen'}
    if region not in regions:raise ValueError('not in assigned task regions')
    c={'provider_id':'epex-predictor','source_id':'epex-predictor-'+region,'region':region,'endpoint':'https://epexpredictor.batzill.com/prices?region='+region+'&unit=EUR_PER_KWH&timezone=UTC&hours=48','auth':{'type':'none'},'lock_auth':True,'interval_seconds':1800,'timezone':'UTC','market_timezone':regions[region],'timestamp_mode':'rfc3339','metric':'price','series_type':'forecast','input_unit':'EUR/kWh','records_path':'/prices','start_path':'/startsAt','value_path':'/total','duration_seconds':900,'attribution':'EPEX Predictor; Energy-Charts.info; ENTSO-E; weather Open-Meteo','data_license':'Free fair use, upstream price CC BY 4.0; no resale','data_source_url':'https://epexpredictor.batzill.com/docs','rate_group':'epex-predictor','min_request_gap_seconds':60}
    x={'energy_config':c};assert len(json.dumps(x,separators=(',',':')))<1000;return x
if __name__=='__main__':print(json.dumps(predictor(sys.argv[1]),indent=2))
