#!/usr/bin/env python3
"""Small network simulator serving IEEE 2030.5 SEP XML DER resources."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import argparse

NS = "urn:ieee:std:2030.5:ns"
DER_LIST_PATH = "/sep2/edev/1/der"
DER_PATH = "/sep2/edev/1/der/1"
STATUS_PATH = DER_PATH + "/ders"

DER_LIST = f'''<?xml version="1.0" encoding="UTF-8"?>
<DERList xmlns="{NS}" href="{DER_LIST_PATH}" all="1" results="1">
  <DER href="{DER_PATH}">
    <mRID>lab-der-001</mRID>
    <description>实验室光伏逆变器</description>
    <DERStatusLink href="{STATUS_PATH}" />
  </DER>
</DERList>'''.encode()
DER = f'''<?xml version="1.0" encoding="UTF-8"?>
<DER xmlns="{NS}" href="{DER_PATH}">
  <mRID>lab-der-001</mRID>
  <DERStatusLink href="{STATUS_PATH}" />
</DER>'''.encode()
STATUS = f'''<?xml version="1.0" encoding="UTF-8"?>
<DERStatus xmlns="{NS}">
  <readingTime>1735200000</readingTime>
  <genConnectStatus><dateTime>1735200000</dateTime><value>1</value></genConnectStatus>
  <inverterStatus><dateTime>1735200000</dateTime><value>4</value></inverterStatus>
  <alarmStatus><dateTime>1735200000</dateTime><value>0</value></alarmStatus>
</DERStatus>'''.encode()

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        resources = {DER_LIST_PATH: DER_LIST, DER_PATH: DER, STATUS_PATH: STATUS}
        payload = resources.get(self.path)
        if payload is None:
            self.send_error(404, "SEP resource not found")
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/sep+xml; charset=utf-8")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, fmt, *args):
        print("%s - %s" % (self.address_string(), fmt % args), flush=True)

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8000)
    args = parser.parse_args()
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    print(f"IEEE 2030.5 SEP simulator listening on {args.host}:{args.port}", flush=True)
    server.serve_forever()
