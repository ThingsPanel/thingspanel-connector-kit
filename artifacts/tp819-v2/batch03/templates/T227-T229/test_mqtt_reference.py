import json, pathlib, decimal, unittest
DATA=json.loads((pathlib.Path(__file__).parent/'T229.json').read_text())
FIELDS={f['topic_suffix']:f for f in DATA['fields']}
def decode_reference(topic,payload,retained,owner_ns,car_id,healthy,source_age):
    # Pure conformance checker for offline fixture only. Not an MQTT bridge.
    if not isinstance(car_id,int) or car_id<=0 or not healthy or retained or source_age is None or not 0<=source_age<=60:return None
    root='teslamate/'+(owner_ns+'/' if owner_ns else '')+'cars/'+str(car_id)+'/'
    if not topic.startswith(root):return None
    suffix=topic[len(root):]
    f=FIELDS.get(suffix)
    if f is None or not payload or len(payload)>64:return None
    try:s=payload.decode('ascii')
    except UnicodeError:return None
    if f['type']=='boolean':
        if s not in ('true','false'):return None
        v=s=='true'
    elif f['type']=='enum':
        if s not in f['enum']:return None
        v=s
    else:
        try:v=decimal.Decimal(s)
        except decimal.InvalidOperation:return None
        if not v.is_finite() or not decimal.Decimal(str(f['min']))<=v<=decimal.Decimal(str(f['max'])):return None
    return f['key'],v
class TestTopicReference(unittest.TestCase):
    root='teslamate/lab/cars/7/'
    def d(self,suffix,payload,retained=False,age=0,healthy=True):
        return decode_reference(self.root+suffix,payload,retained,'lab',7,healthy,age)
    def test_raw(self):
        for k,b,r in [('usable_battery_level',b'0',('battery_soc',decimal.Decimal(0))),
                      ('usable_battery_level',b'75.5',('battery_soc',decimal.Decimal('75.5'))),
                      ('plugged_in',b'false',('plugged_in',False)),
                      ('charging_state',b'Charging',('charging_state','Charging')),
                      ('charger_actual_current',b'0',('charger_current_a',decimal.Decimal(0))),
                      ('charge_energy_added',b'2.05',('session_energy_kwh',decimal.Decimal('2.05')))]:
            self.assertEqual(self.d(k,b),r)
    def test_reject_missing_or_invalid(self):
        for b in (b'',b'NaN',b'Infinity',b'-1',b'101',b'abc'):self.assertIsNone(self.d('usable_battery_level',b))
        self.assertIsNone(self.d('plugged_in',b'1'))
        self.assertIsNone(self.d('charging_state',b'unknown'))
        self.assertIsNone(self.d('usable_battery_level',b'20',retained=True))
        self.assertIsNone(self.d('usable_battery_level',b'20',age=None))
        self.assertIsNone(self.d('usable_battery_level',b'20',age=61))
        self.assertIsNone(self.d('usable_battery_level',b'20',healthy=False))
    def test_scope(self):
        for t in ('teslamate/lab/cars/8/usable_battery_level','teslamate/other/cars/7/usable_battery_level',
                  'teslamate/lab/cars/7/latitude','teslamate/lab/cars/7/command',
                  'teslamate/lab/cars/7/usable_battery_level/extra'):
            self.assertIsNone(decode_reference(t,b'20',False,'lab',7,True,0))
if __name__=='__main__':unittest.main(verbosity=2)
