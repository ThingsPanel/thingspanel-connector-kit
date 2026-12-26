#!/usr/bin/env python3
"""Small Signal K full-model REST simulator for the NMEA 2000 connector."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os

VESSELS = {
    "urn:mrn:signalk:uuid:00000000-0000-4000-8000-000000002000": {
        "name": "NMEA 2000 Lab Vessel",
        "navigation": {
            "position": {"value": {"latitude": 47.6062, "longitude": -122.3321, "altitude": 8.0}},
            "speedOverGround": {"value": 4.2},
            "speedThroughWater": {"value": 3.7},
            "courseOverGroundTrue": {"value": 1.25},
            "headingTrue": {"value": 1.2},
            "depth": {"value": 9.4},
        },
    }
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/signalk/v1/api/vessels":
            self.send_error(404, "Signal K endpoint not found")
            return
        body = json.dumps(VESSELS, separators=(",", ":")).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("PORT", "8000"))), Handler).serve_forever()
