#!/usr/bin/env python3
"""Independent wsbrd property bridge simulator. No platform/MQTT access."""
import base64
import hmac
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

def field(signature, value):
    return {"signature": signature, "value": value}

def byte_array(hex_value):
    return field("ay", base64.b64encode(bytes.fromhex(hex_value)).decode())

def snapshot():
    nodes = [
        {"eui64": byte_array("0011223344556600")["value"], "properties": {"node_role": field("y", 0)}},
        {"eui64": byte_array("0011223344556601")["value"], "properties": {
            "node_role": field("y", 1), "is_authenticated": field("b", True),
            "is_neighbor": field("b", True), "rssi": field("y", 128),
            "rsl": field("i", -41), "rsl_adv": field("i", -37),
            "lqi": field("y", 210), "pom": byte_array("5455")}},
    ]
    return {"version": 1, "properties": {
        "HwAddress": byte_array("0011223344556600"),
        "Nodes": field("a(aya{sv})", nodes),
        "WisunNetworkName": field("s", "ThingsPanel Wi-SUN Lab"),
        "WisunPanId": field("q", 4660), "WisunSize": field("s", "small"),
        "WisunDomain": field("s", "JP"), "WisunMode": field("u", 0),
        "WisunClass": field("u", 0), "WisunPhyModeId": field("u", 84),
        "WisunChanPlanId": field("u", 21), "WisunFanVersion": field("y", 2)}}

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/v1/wsbr/snapshot":
            self.send_error(404)
            return
        if not hmac.compare_digest(self.headers.get("Authorization", ""), "Bearer " + self.server.token):
            self.send_error(401)
            return
        data = json.dumps(snapshot()).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *_):
        pass

if __name__ == "__main__":
    token = os.environ.get("WSBR_BRIDGE_TOKEN")
    if not token:
        token = json.loads(Path(__file__).with_name("case.json").read_text())["config"]["gateway_token"]
    if not token:
        raise SystemExit("bridge token required")
    server = ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("PORT", "8080"))), Handler)
    server.token = token
    print("wsbrd bridge simulator ready", flush=True)
    server.serve_forever()
