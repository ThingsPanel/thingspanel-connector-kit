#!/usr/bin/env python3
"""Small TCP fixture for the production BTHome bridge client."""
import json
import os
from socketserver import StreamRequestHandler, ThreadingTCPServer

RECORD = {"address": "C0:FF:EE:00:00:02", "name": "BTHome-Lab-TH", "service_data_hex": "4002c40903bf13"}

class Handler(StreamRequestHandler):
    def handle(self):
        self.wfile.write((json.dumps(RECORD) + "\n").encode())

class Server(ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True

if __name__ == "__main__":
    with Server(("0.0.0.0", int(os.getenv("BTHOME_BRIDGE_PORT", "8765"))), Handler) as server:
        print(f"BTHome fixture listening on 0.0.0.0:{server.server_address[1]}", flush=True)
        server.serve_forever()
