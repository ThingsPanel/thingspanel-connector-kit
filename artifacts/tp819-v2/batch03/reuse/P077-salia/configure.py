#!/usr/bin/env python3
"""Offline P077 Salia read-only profile generator; no network or device interaction."""
import argparse, json, re, urllib.parse
MODELS = ("cPH2", "cPμ2 Pro")
QUERY = "path=secc%2Fport0%2Fmetering&reset="
FIELDS = [
    {"key":"active_power","path":"/power/active_total/actual","scale":0.1,"unit":"W"},
    {"key":"meter_energy","path":"/energy/active_total/actual","scale":0.001,"unit":"kWh"},
    {"key":"current_l1","path":"/current/ac/l1/actual","scale":0.001,"unit":"A"},
]
def configure(model, firmware, gateway_origin, local_id):
    # The installer must positively identify both model and Salia controller.
    if model not in MODELS: raise ValueError("Only cPH2 Salia or cPμ2 Pro Salia")
    if not re.fullmatch(r"2\.\d+\.\d+", firmware) or not ( (2,5,1) <= tuple(map(int,firmware.split("."))) < (2,90,0) ):
        raise ValueError("Only verified stable 2.x firmware >=2.5.1 and <2.90.0; exclude legacy Eichrecht line")
    if not re.fullmatch(r"[A-Za-z0-9_-]{4,40}",local_id):
        raise ValueError("Assign a stable local, nonprivate site-pole ID")
    u=urllib.parse.urlsplit(gateway_origin)
    if u.scheme not in ('http','https') or not u.hostname or u.username or u.password or u.path not in ('','/') or u.query or u.fragment or any(c.isspace() for c in gateway_origin):
        raise ValueError("Use origin only, a dedicated approved LAN allowlist proxy")
    return {"endpoint":u.scheme+"://"+u.netloc+"/api/?"+QUERY, "auth":{"type":"none"},
        "interval_seconds":15,"timeout_seconds":5,"records_path":"","static_device_id":local_id,
        "success_path":"/meter/available","success_value":"1","timestamp_path":"/timestamp","timestamp_mode":"rfc3339",
        "fields":[dict(x) for x in FIELDS]}
if __name__=="__main__":
    p=argparse.ArgumentParser();p.add_argument("--model",required=True);p.add_argument("--firmware",required=True);p.add_argument("--gateway-origin",required=True);p.add_argument("--local-id",required=True)
    a=p.parse_args();print(json.dumps({"poll_config":configure(a.model,a.firmware,a.gateway_origin,a.local_id)},ensure_ascii=False,separators=(",",":")))
