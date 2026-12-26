# SPDX-License-Identifier: GPL-2.0-only
"""Local synthetic DLMS WRAPPER peer using checked-in A-XDR APDUs.

This is an offline sample, not a complete meter emulator or a field capture.
It binds loopback only and never contacts an external device.
"""
import argparse
import json
import pathlib
import socketserver
import struct

FIXTURE = json.loads((pathlib.Path(__file__).resolve().parent.parent /
                      "testdata/obis_session.json").read_text())


def from_hex(key):
    return bytes.fromhex(FIXTURE[key])


class Meter(socketserver.BaseRequestHandler):
    def exact(self, length):
        result = bytearray()
        while len(result) < length:
            chunk = self.request.recv(length - len(result))
            if not chunk:
                raise EOFError()
            result.extend(chunk)
        return bytes(result)

    def handle(self):
        self.request.settimeout(15)
        try:
            while True:
                version, client, server, length = struct.unpack("!HHHH", self.exact(8))
                if version != 1 or client != 16 or server != 1 or not length:
                    return
                pdu = self.exact(length)
                if pdu == from_hex("aarq_none"):
                    response = from_hex("aare_accepted")
                elif pdu == from_hex("release_request"):
                    response = from_hex("release_response")
                elif len(pdu) == 13 and pdu[:2] == b"\xc0\x01":
                    response = None
                    for request, reply in [("get_serial", "serial_response"),
                                           ("get_scaler", "scaler_response"),
                                           ("get_energy", "energy_response")]:
                        if pdu[3:] == from_hex(request)[3:]:
                            response = bytearray(from_hex(reply))
                            response[2] = pdu[2]
                            break
                    if response is None:
                        response = bytearray(from_hex("access_denied"))
                        response[2] = pdu[2]
                else:
                    return
                self.request.sendall(struct.pack("!HHHH", 1, server, client, len(response)) + response)
                if pdu[0] == 0x62:
                    return
        except (EOFError, OSError):
            return


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=14059)
    args = parser.parse_args()
    with socketserver.ThreadingTCPServer(("127.0.0.1", args.port), Meter) as server:
        server.daemon_threads = True
        print("Synthetic DLMS WRAPPER meter on 127.0.0.1:%d" % server.server_address[1], flush=True)
        server.serve_forever()
