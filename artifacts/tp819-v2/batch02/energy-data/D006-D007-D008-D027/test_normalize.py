import copy,datetime as dt,json,pathlib,unittest
from normalize import brightsky,tempo,stamp,request_brightsky
root=pathlib.Path(__file__).parent
NOW=stamp('2026-10-25T00:30:00Z')
BRIGHT={'sources':[{'id':10,'observation_type':'forecast'},{'id':20,'observation_type':'historical'}],'weather':[{'timestamp':'2026-10-25T00:00:00+00:00','source_id':10,'temperature':0},{'timestamp':'2026-10-25T01:00:00+00:00','source_id':10,'temperature':None},{'timestamp':'2026-10-25T02:00:00+00:00','source_id':10,'temperature':-3.2},{'timestamp':'2026-10-25T03:00:00+00:00','source_id':20,'temperature':77}]}
COLORS={'status':'ok','history':[{'date':'2026-10-24','couleur_reelle':'BLEU'},{'date':'2026-10-25','couleur_reelle':'ROUGE'},{'date':'2026-10-26','couleur_reelle':None}]}
# deliberately fictional values, not actual EDF prices
PRICES={'BLEU':{'hp':0.25,'hc':0.1},'BLANC':{'hp':0.4,'hc':0.2},'ROUGE':{'hp':0.9,'hc':0.3}}
def tempo_fixture(p=COLORS):
    return tempo(p,PRICES,'2026-10-01T00:00:00Z','2026-11-01T00:00:00Z',NOW)
class Tests(unittest.TestCase):
 def test_d006(self):
    d=brightsky(BRIGHT,NOW);r=d['records'];self.assertEqual(len(r),2);self.assertEqual(r[0]['value'],0);self.assertEqual(r[1]['value'],-3.2)
    self.assertEqual(r[0]['end'],'2026-10-25T01:00:00Z');self.assertEqual(r[1]['start'],'2026-10-25T02:00:00Z')
    self.assertIn('date=2026-10-25&last_date=2026-10-30',request_brightsky(52.52,13.405,NOW))
    bad=copy.deepcopy(BRIGHT);bad['weather'][0]['source_id']=99
    with self.assertRaises(ValueError):brightsky(bad,NOW)
    bad=copy.deepcopy(BRIGHT);bad['weather'].append(copy.deepcopy(bad['weather'][0]))
    with self.assertRaises(ValueError):brightsky(bad,NOW)
 def test_d008(self):
    r=tempo_fixture()['records'];self.assertEqual(len(r),3)
    self.assertEqual((r[0]['start'],r[0]['end'],r[0]['value']),('2026-10-24T20:00:00Z','2026-10-25T05:00:00Z',0.1))
    self.assertEqual((stamp(r[0]['end'])-stamp(r[0]['start'])).total_seconds(),9*3600)
    self.assertEqual(r[1]['start'],'2026-10-25T05:00:00Z')
    # Spring-forward overnight is 7h, not fabricated 8h.
    spring=tempo({'status':'ok','history':[{'date':'2026-03-28','couleur_reelle':'BLEU'}]},PRICES,'2026-03-01T00:00:00Z','2026-04-01T00:00:00Z',stamp('2026-03-29T00:00:00Z'))
    x=spring['records'][0];self.assertEqual((stamp(x['end'])-stamp(x['start'])).total_seconds(),7*3600)
    bad=copy.deepcopy(COLORS);bad['history'][1]['couleur_reelle']='PREDICTED'
    with self.assertRaises(ValueError):tempo_fixture(bad)
    with self.assertRaises(ValueError):tempo(COLORS,PRICES,'2026-10-25T00:00:00Z','2026-11-01T00:00:00Z',NOW)
    with self.assertRaises(ValueError):tempo_fixture({'status':'unavailable','history':[]})
if __name__=='__main__':unittest.main(verbosity=2)
