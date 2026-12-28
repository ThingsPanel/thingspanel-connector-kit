"""Private customer-use-only draft config; not a rights grant or release."""
import json,sys
def config():
 c={'source_id':'smartcontrol-at-import-reference','provider_id':'smartenergy','region':'AT','endpoint':'https://apis.smartenergy.at/market/v1/price','auth':{'type':'none'},'lock_auth':True,'interval_seconds':1800,'timezone':'Europe/Vienna','market_timezone':'Europe/Vienna','timestamp_mode':'rfc3339','metric':'price','series_type':'scheduled','input_unit':'EURc/kWh','records_path':'/data','start_path':'/date','duration_seconds':900,'value_path':'/value','root_guards':[{'path':'/tariff','equals':'EPEXSPOTAT'},{'path':'/unit','equals':'ct/kWh'},{'path':'/interval','equals':15}],'attribution':'smartENERGY customer smartCONTROL price reference','data_license':'Customer own use; no commercial resale/redistribution rights asserted','data_source_url':'https://www.smartenergy.at/api-schnittstellen','rate_group':'smartcontrol-at','min_request_gap_seconds':60}
 v={'energy_config':c};assert len(json.dumps(v,separators=(',',':')))<1000;return v
if __name__=='__main__':print(json.dumps(config(),indent=2))
