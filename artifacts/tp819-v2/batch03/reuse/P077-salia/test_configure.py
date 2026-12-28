import unittest, json, pathlib
from configure import configure, QUERY
class ConfigTest(unittest.TestCase):
    def test_valid(self):
        for model in ["cPH2","cPμ2 Pro"]:
            c=configure(model,"2.5.1","https://approved-gateway.example","site-pole-01")
            self.assertEqual(c["endpoint"],"https://approved-gateway.example/api/?"+QUERY)
            self.assertEqual(c["auth"],{"type":"none"})
            self.assertLess(len(json.dumps({"poll_config":c},separators=(",",":"))),1024)
    def test_invalid(self):
        for args in [
            ("cPH1","2.5.1","http://gw","pole"),("cPμ2","2.5.1","http://gw","pole"),
            ("cPH2","2.5.0","http://gw","pole"),("cPH2","2.90.6","http://gw","pole"),("cPH2","2.90.6-beta","http://gw","pole"),
            ("cPH2","2.5.1","http://u:p@gw","pole"),("cPH2","2.5.1","http://gw/api","pole"),
            ("cPH2","2.5.1","http://gw?password=x","pole"),("cPH2","2.5.1","http://gw#x","pole"),
        ]:
            with self.assertRaises(ValueError): configure(*args)
if __name__=="__main__":unittest.main()
