#!/usr/bin/env python3
"""Small deterministic OpenADR 2.0b Simple HTTP VTN event-pull simulator."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os

RESPONSE = b'''<?xml version="1.0" encoding="UTF-8"?>
<oadrPayload xmlns="http://openadr.org/oadr-2.0b/2012/07" xmlns:ei="http://docs.oasis-open.org/ns/energyinterop/201110" xmlns:pyld="http://docs.oasis-open.org/ns/energyinterop/201110/payloads" xmlns:xcal="urn:ietf:params:xml:ns:icalendar-2.0">
 <oadrSignedObject><oadrDistributeEvent><ei:eiResponse><ei:responseCode>200</ei:responseCode></ei:eiResponse><pyld:requestID>lab-response-1</pyld:requestID>
  <oadrEvent><ei:eiEvent><ei:eventDescriptor><ei:eventID>event-lab-1</ei:eventID><ei:modificationNumber>2</ei:modificationNumber><ei:eventStatus>active</ei:eventStatus><ei:createdDateTime>2026-12-26T10:00:00Z</ei:createdDateTime><ei:vtnComment>lab OpenADR event</ei:vtnComment></ei:eventDescriptor>
   <ei:eiActivePeriod><xcal:properties><xcal:dtstart><xcal:date-time>2026-12-26T10:30:00Z</xcal:date-time></xcal:dtstart><xcal:duration><xcal:duration>PT1H</xcal:duration></xcal:duration></xcal:properties></ei:eiActivePeriod>
   <ei:eiEventSignals><ei:eiEventSignal><ei:signalName>Load reduction</ei:signalName><ei:signalType>level</ei:signalType><ei:signalID>signal-lab-1</ei:signalID><xcal:intervals><xcal:interval><xcal:uid><xcal:text>1</xcal:text></xcal:uid><xcal:duration><xcal:duration>PT15M</xcal:duration></xcal:duration><ei:signalPayload><ei:payloadFloat><ei:value>2.5</ei:value></ei:payloadFloat></ei:signalPayload></xcal:interval></xcal:intervals></ei:eiEventSignal></ei:eiEventSignals>
  </ei:eiEvent></oadrEvent>
 </oadrDistributeEvent></oadrSignedObject></oadrPayload>'''

class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/OpenADR2/Simple/2.0b/EiEvent":
            self.send_error(404)
            return
        request = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        if b"oadrRequestEvent" not in request or b"VEN-lab-openadr" not in request:
            self.send_error(400, "expected OpenADR event request and lab VEN ID")
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/xml; charset=utf-8")
        self.send_header("Content-Length", str(len(RESPONSE)))
        self.end_headers()
        self.wfile.write(RESPONSE)

    def log_message(self, fmt, *args):
        print("openadr-sim: " + fmt % args, flush=True)

if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8000"))
    print(f"OpenADR lab VTN listening on 0.0.0.0:{port}", flush=True)
    ThreadingHTTPServer(("0.0.0.0", port), Handler).serve_forever()
