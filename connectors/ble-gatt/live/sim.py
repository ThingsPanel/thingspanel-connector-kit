#!/usr/bin/env python3
"""Local read-only BLE gateway protocol fixture. Python 3 standard library only."""
import json
import base64
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ADDRESS = "C0:FF:EE:00:00:01"
UUID = "00002a6e-0000-1000-8000-00805f9b34fb"

class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        try:
            token = os.environ.get("BLE_BRIDGE_TOKEN", "")
            if token and self.headers.get("Authorization") != "Bearer " + token:
                self.send_error(401); return
            data = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
            if self.path == "/v1/discover":
                value = {"devices": [{"ID": ADDRESS, "Name": "BLE GATT temperature simulator", "Description": "simulated GATT peripheral"}]}
            elif self.path == "/v1/read":
                if data.get("address", "").upper() != ADDRESS:
                    self.send_error(404, "unknown BLE address"); return
                for uuid in data.get("uuids", []):
                    if uuid.lower() != UUID:
                        self.send_error(404, "unknown GATT characteristic"); return
                value = {"raw": {uuid: base64.b64encode(bytes.fromhex("2e09")).decode() for uuid in data["uuids"]}}
            else:
                self.send_error(404); return
            body = json.dumps(value).encode()
            self.send_response(200); self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
        except Exception:
            self.send_error(400, "invalid request")
    def log_message(self, *_): pass

server = ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("BLE_SIM_PORT", "8080"))), Handler)
print(server.server_address[1], flush=True)
server.serve_forever()
