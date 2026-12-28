import unittest,json
from configure import solar,neso,octopus
class ConfigTests(unittest.TestCase):
 def test_shapes_and_cap(self):
  for v in [solar(51.5,-.1,30,0,2),neso(region=13),neso(postcode='RG41'),octopus('AGILE-FLEX-22-11-25','C')]:
   c=v['energy_config'];self.assertEqual(c['auth'],{'type':'none'});self.assertTrue(c['lock_auth']);self.assertLess(len(json.dumps(v,separators=(',',':'))),1000)
   self.assertTrue(c['endpoint'].startswith('https://'))
 def test_invalid(self):
  for fn,args in [(solar,(91,0,0,0,1)),(solar,(float('nan'),0,0,0,1)),(neso,(99,)),(neso,(None,'RG41 1AA')),(octopus,('AGILE/secret','A')),(octopus,('AGILE-X','I'))]:
   with self.assertRaises(ValueError):fn(*args)
if __name__=='__main__':unittest.main()
