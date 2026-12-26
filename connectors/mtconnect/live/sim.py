#!/usr/bin/env python3
"""Small deterministic MTConnect HTTP Agent simulator for fleet acceptance."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os

PROBE = b'''<?xml version="1.0" encoding="UTF-8"?>
<MTConnectDevices xmlns="urn:mtconnect.org:MTConnectDevices:2.0">
  <Header creationTime="2026-12-26T00:00:00Z" sender="sim-mtconnect" instanceId="1" version="2.0.0.0"/>
  <Devices><Device id="machine-1" name="Lab CNC" uuid="lab-machine-1">
    <Components><Controller id="controller-1" name="controller"><DataItems>
      <DataItem id="xpos" name="X Position" type="POSITION" category="SAMPLE" subType="ACTUAL" units="MILLIMETER"/>
      <DataItem id="exec" name="Execution" type="EXECUTION" category="EVENT"/>
    </DataItems></Controller></Components>
  </Device></Devices>
</MTConnectDevices>'''

CURRENT = b'''<?xml version="1.0" encoding="UTF-8"?>
<MTConnectStreams xmlns="urn:mtconnect.org:MTConnectStreams:2.0">
  <Header creationTime="2026-12-26T00:00:00Z" sender="sim-mtconnect" instanceId="1" version="2.0.0.0" nextSequence="3"/>
  <Streams><DeviceStream name="Lab CNC" uuid="lab-machine-1"><ComponentStream component="Controller" name="controller" componentId="controller-1">
    <Samples><Position dataItemId="xpos" timestamp="2026-12-26T00:00:00Z" sequence="1">12.5</Position></Samples>
    <Events><Execution dataItemId="exec" timestamp="2026-12-26T00:00:00Z" sequence="2">ACTIVE</Execution></Events>
  </ComponentStream></DeviceStream></Streams>
</MTConnectStreams>'''

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/probe":
            payload = PROBE
        elif self.path == "/current":
            payload = CURRENT
        else:
            self.send_error(404, "MTConnect endpoint not found")
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/xml; charset=utf-8")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, fmt, *args):
        print("%s - %s" % (self.address_string(), fmt % args), flush=True)

if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("MTCONNECT_SIM_PORT", "8000"))), Handler).serve_forever()
