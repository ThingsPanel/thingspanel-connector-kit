#!/usr/bin/env python3
"""EtherCAT fleetlab HTTP bridge. Production counterpart uses the same restricted contract."""
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer

TOKEN = "fleetlab-only"

class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/ethercat/read" or self.headers.get("Authorization") != "Bearer " + TOKEN:
            self.send_error(401)
            return
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 8192:
                raise ValueError("size")
            req = json.loads(self.rfile.read(size))
            if not isinstance(req, dict) or req.get("master") != 0:
                raise ValueError("master")
        except (ValueError, TypeError):
            self.send_error(400)
            return
        if req.get("command") == "slaves":
            output = "1  5555:0  OP  +  EL3162  Analog Input Simulator\n"
        elif req.get("command") == "upload" and req.get("position") == 1 and req.get("index") == "0x2000" and req.get("subindex") == "0x01" and req.get("type") == "uint16":
            output = "125\n"
        else:
            self.send_error(400)
            return
        body = json.dumps({"output": output}).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)

HTTPServer(("0.0.0.0", int(os.environ.get("PORT", "8098"))), Handler).serve_forever()
