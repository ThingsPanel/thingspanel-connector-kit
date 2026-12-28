import json,unittest,pathlib
from stromleser import normalize
class Tests(unittest.TestCase):
 def test_conversion(self):
  raw={'device_id':'fixture-only','timestamp':'1798416000','16.7.0':'-0.125 kW','1.8.0':'125000 Wh','2.8.0':'0 kWh'}
  want={'grid_net_power':-125,'total_import_energy':125,'total_export_energy':0}
  self.assertEqual(normalize(raw,'fixture-only',1798416001),want)
  self.assertEqual(normalize({**raw,'16.7.0':'0 mW','1.8.0':'0.125 MWh'},'fixture-only',1798416001),{**want,'grid_net_power':0})
  for wrong in ('1 VA','NaN W','1','0 foo','0 W W',123,None):
   v=normalize({**raw,'16.7.0':wrong},'fixture-only',1798416001)
   self.assertNotIn('grid_net_power',v)
  self.assertNotIn('total_import_energy',normalize({**raw,'1.8.0':'-1 kWh'},'fixture-only',1798416001))
  self.assertEqual(normalize({'device_id':'fixture-only','timestamp':'1798416000'},'fixture-only',1798416001),{})
  for t in ('1798415000','1798416002','x',1798416000):
   with self.assertRaises(ValueError):normalize({**raw,'timestamp':t},'fixture-only',1798416001)
  with self.assertRaises(ValueError):normalize(raw,'other',1798416001)
  # Hand-off is an invented fixture only, not a deployed adapter.
  p=pathlib.Path(__file__).parent/'reference-normalizer'/'fixtures.json'
  f=json.loads(p.read_text());self.assertEqual(f['raw'],raw);self.assertEqual(f['normalized'],want)
