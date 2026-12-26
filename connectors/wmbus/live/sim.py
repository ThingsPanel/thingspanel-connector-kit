#!/usr/bin/env python3
"""Serve deterministic wmbusmeters --format=json JSONL readings for fleetlab."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os

ROW = b'{"media":"cold water","meter":"multical21","name":"Meter-A","id":"12345678","total_m3":6.388,"target_m3":6.377,"timestamp":"2018-02-08T09:07:22Z","device":"im871a[00102082]","rssi_dbm":-40}\n'

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/readings.jsonl":
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ndjson")
        self.send_header("Content-Length", str(len(ROW)))
        self.end_headers()
        self.wfile.write(ROW)

    def log_message(self, *_args):
        pass

ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("WMBUS_SIM_PORT", "8000"))), Handler).serve_forever()
