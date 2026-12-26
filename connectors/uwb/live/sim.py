#!/usr/bin/env python3
"""Small deterministic omlox Hub v2 HTTP simulator for connector fleetlab."""

import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TRACKABLE = "6d83a4e0-8b12-4ff0-a6e1-10a6a1f15c01"
TOKEN = "uwb-lab-token"


class Handler(BaseHTTPRequestHandler):
    def respond(self, status, value):
        body = json.dumps(value, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.headers.get("Authorization") != "Bearer " + TOKEN:
            self.respond(401, {"error": "unauthorized"})
            return
        if self.path == "/api/v2/trackables":
            self.respond(200, [TRACKABLE])
        elif self.path == f"/api/v2/trackables/{TRACKABLE}/locations":
            self.respond(200, [{
                "position": {"type": "Point", "coordinates": [12.5, 7.25, 1.2]},
                "source": "uwb-lab-zone",
                "provider_type": "uwb",
                "provider_id": "uwb-lab-provider-01",
                "timestamp_generated": "2025-01-02T03:04:05Z",
                "crs": "local",
                "accuracy": 0.15,
                "floor": 1
            }])
        else:
            self.respond(404, {"error": "not found"})

    def log_message(self, fmt, *args):
        print("uwb-sim", fmt % args, flush=True)


if __name__ == "__main__":
    address = os.environ.get("SIM_LISTEN", "0.0.0.0:8000")
    host, port = address.rsplit(":", 1)
    server = ThreadingHTTPServer((host, int(port)), Handler)
    print(f"omlox Hub simulator listening on {address}", flush=True)
    server.serve_forever()
