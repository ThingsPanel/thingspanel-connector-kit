#!/usr/bin/env python3
"""Deterministic BLE gateway simulator for the independent connector container."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit
import json
import argparse
import sys

RECORDS = [{
    "address": "c0:ff:ee:00:00:01",
    "name": "Lab iBeacon",
    "rssi": -57,
    "manufacturer_data": {"76": "0215e2c56db5dffb48d2b060d0f5a71096e0002a0007c5"},
    "service_data": {},
}]


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        parsed = urlsplit(self.path)
        if parsed.path != "/scan":
            self.send_error(404)
            return
        query = parse_qs(parsed.query)
        try:
            timeout = int(query.get("timeout", ["5"])[0])
        except ValueError:
            self.send_error(400, "timeout must be an integer")
            return
        if timeout < 1 or timeout > 60:
            self.send_error(400, "timeout must be 1..60")
            return
        body = json.dumps(RECORDS, separators=(",", ":")).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("sim-ble-adv: " + (fmt % args), file=sys.stderr)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    server = ThreadingHTTPServer(("0.0.0.0", args.port), Handler)
    print(json.dumps({"port": server.server_port}), flush=True)
    server.serve_forever()
