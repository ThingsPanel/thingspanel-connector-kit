#!/usr/bin/env python3
"""Small read-only OpenThread Border Router REST API simulator."""

import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


DEVICES = {
    "data": [
        {
            "id": "otbr-resource-1",
            "type": "threadBorderRouter",
            "attributes": {
                "extAddress": "0011223344556677",
                "rloc16": "0xf000",
                "state": "leader",
                "networkName": "fleetlab-thread",
                "channel": 15,
                "partitionId": 305419896,
                "routerCount": 1,
            },
        },
        {
            "id": "otbr-resource-2",
            "type": "threadDevice",
            "attributes": {
                "extAddress": "8899aabbccddeeff",
                "rloc16": "0x2401",
                "mode": "rn",
                "ipv6Addresses": ["fd00:db8:1::1"],
            },
        },
    ]
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/api/devices":
            payload = DEVICES
        elif self.path == "/api/node":
            payload = {"data": DEVICES["data"][0]}
        elif self.path == "/health":
            payload = {"status": "ok"}
        else:
            self.send_error(404)
            return
        body = json.dumps(payload, separators=(",", ":")).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/vnd.api+json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("otbr-rest-sim: " + fmt % args, flush=True)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8081), Handler).serve_forever()
