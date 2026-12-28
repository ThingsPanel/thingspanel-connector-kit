#!/usr/bin/env python3
"""Local synthetic tuple compatibility ONLY—not provider API or deployable profile."""
import json
import os
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

class Fixture(BaseHTTPRequestHandler):
    rows = []
    requests = 0
    def log_message(self, *_):
        pass
    def do_GET(self):
        Fixture.requests += 1
        if self.path != "/fixture-vrm-tuple":
            self.send_error(404)
            return
        if self.headers.get("X-Authorization") != "Token SYNTHETIC-NOT-A-CREDENTIAL":
            self.send_error(401)
            return
        body = json.dumps({"records": {"solar_yield_forecast": self.rows}}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

def main():
    server = ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    endpoint = f"http://127.0.0.1:{server.server_port}/fixture-vrm-tuple"
    config = {
      "energy_config": {
        "source_id": "synthetic-vrm-tuple", "provider_id": "fixture-only",
        "endpoint": endpoint, "auth": {"type": "header", "header_name": "X-Authorization"},
        "lock_auth": True, "interval_seconds": 3600, "timeout_seconds": 5,
        "timezone": "UTC", "timestamp_mode": "unix_ms",
        "metric": "energy", "series_type": "forecast", "input_unit": "kWh",
        "records_path": "/records/solar_yield_forecast", "start_path": "/0",
        "duration_seconds": 3600, "value_path": "/1",
      },
      "auth_token": "Token SYNTHETIC-NOT-A-CREDENTIAL"
    }
    env = os.environ.copy()
    for key in list(env):
        if key.startswith("CONNECTOR_"): del env[key]
    env["ENERGY_DATA_ALLOWED_CIDRS"] = "127.0.0.1/32"
    # UTC times explicitly declared for fixture only; no claim of provider unit.
    a = 1798333200000
    with tempfile.TemporaryDirectory() as d:
        file = Path(d) / "probe.json"
        def probe(rows, expected=True, cfg=None):
            Fixture.rows = rows
            file.write_text(json.dumps(cfg or config))
            result = subprocess.run([sys.argv[1], "-probe-config", str(file)], capture_output=True,
                                    text=True, env=env, timeout=15)
            assert (result.returncode == 0) == expected, (result.returncode, result.stderr)
            assert "SYNTHETIC-NOT-A-CREDENTIAL" not in result.stdout + result.stderr
            return json.loads(result.stdout)["values"] if expected else None
        good = probe([[a,0],[a+3600000,1.5],[a+10800000,2.25]])
        series = json.loads(good["series_json"])
        assert [s["value"] for s in series] == [0,1.5,2.25]
        assert good["unit"] == "kWh" and good["series_type"] == "forecast"
        assert good["gap_count"] == 1 and good["interval_count"] == 3
        assert series[0]["end"] == series[1]["start"]
        print("PASS tuple pointers, explicit hypothetical kWh, Unix-ms UTC half-open, zero, gap")
        for rows in ([[a,None]],[[a,1],[a,2]],[[a,1],[a+1800000,2]], [[a]]):
            probe(rows, False)
        print("PASS null/duplicate/overlap/missing value reject")
        assert json.loads(probe([[a,-1]])["series_json"])[0]["value"] == -1
        print("LIMITATION signed energy accepted; source-specific solar nonnegative guard required")
        probe([[a,1]],False,{**config,"auth_token":"wrong"})
        print("PASS wrong synthetic token rejected and no token echo")
    server.shutdown()
    thread.join()
    server.server_close()
    print("PASS local fixture only; no vendor or platform acceptance")
if __name__ == "__main__":
    main()
