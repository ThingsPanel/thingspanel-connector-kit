#!/usr/bin/env python3
"""Small deterministic OCPI 2.2.1 Locations CPO Sender simulator."""
import argparse
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

TOKEN = "fleetlab-ocpi-token"
LOCATIONS = [
    {
        "id": "LAB-OCPI-LOC",
        "name": "Fleet Lab Charge Yard",
        "address": "1 Test Road",
        "city": "Beijing",
        "country": "CHN",
        "coordinates": {"latitude": 39.98, "longitude": 116.31},
        "evses": [{
            "uid": "EVSE-001",
            "status": "AVAILABLE",
            "physical_reference": "BAY-01",
            "connectors": [{
                "id": "1", "standard": "IEC_62196_T2", "format": "SOCKET",
                "power_type": "AC_3_PHASE", "max_voltage": 400,
                "max_amperage": 32, "max_electric_power": 22000
            }],
            "last_updated": "2026-12-26T10:00:00Z"
        }],
        "last_updated": "2026-12-26T10:00:00Z"
    },
    {
        "id": "LAB-OCPI-LOC-2",
        "name": "Fleet Lab Annex",
        "address": "2 Test Road",
        "city": "Beijing",
        "country": "CHN",
        "coordinates": {"latitude": 39.97, "longitude": 116.32},
        "evses": [{
            "uid": "EVSE-002", "status": "CHARGING",
            "connectors": [{"id": "1", "standard": "IEC_62196_T2", "format": "CABLE",
                            "power_type": "AC_1_PHASE", "max_electric_power": 7000}],
            "last_updated": "2026-12-26T10:00:00Z"
        }],
        "last_updated": "2026-12-26T10:00:00Z"
    }
]

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        parsed = urlparse(self.path)
        if parsed.path.rstrip("/") != "/ocpi/cpo/2.2.1/locations":
            self.reply(404, {"error": "unknown endpoint"})
            return
        if self.headers.get("Authorization") != "Token " + TOKEN:
            self.reply(200, {"data": None, "status_code": 2001, "status_message": "Unauthorized"})
            return
        query = parse_qs(parsed.query)
        try:
            offset = int(query.get("offset", ["0"])[0])
            limit = min(1000, max(1, int(query.get("limit", ["100"])[0])))
        except ValueError:
            self.reply(200, {"data": None, "status_code": 2001, "status_message": "Invalid pagination"})
            return
        page = LOCATIONS[offset:offset + limit]
        headers = {}
        if offset + limit < len(LOCATIONS):
            next_offset = offset + limit
            headers["Link"] = f'<http://{self.headers.get("Host")}{parsed.path}?offset={next_offset}&limit={limit}>; rel="next"'
        self.reply(200, {"data": page, "status_code": 1000, "status_message": "Success"}, headers)

    def reply(self, status, body, headers=None):
        data = json.dumps(body, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for key, value in (headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, fmt, *args):
        print("ocpi-sim", self.address_string(), fmt % args, flush=True)

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8000)
    args = parser.parse_args()
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    print(f"OCPI 2.2.1 simulator listening on {args.host}:{args.port}", flush=True)
    server.serve_forever()
