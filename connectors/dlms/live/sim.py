# SPDX-License-Identifier: GPL-2.0-only
"""Deterministic DLMS/COSEM LN WRAPPER laboratory meter, standard library only.

This process is the meter, never a ThingsPanel client. It accepts DLMS AARQ,
GET and RLRQ on TCP, maintains association state, and encodes A-XDR values.
"""
import argparse
import socketserver
import struct

SERIAL = b"TP-DLMS-0001"
AARQ = bytes.fromhex("601da109060760857405080101be10040e01000000065f1f0400001010ffff")
AARE = bytes.fromhex("6129a109060760857405080101a203020100a305a103020100be10040e0800065f1f0400001010ffff0007")
REJECTED = bytes.fromhex("6129a109060760857405080101a203020101a305a10302010dbe10040e0800065f1f0400001010ffff0007")

# (class ID, six-byte logical name, attribute) -> A-XDR encoded value.
OBJECTS = {
    (1, bytes([0, 0, 96, 1, 0, 255]), 2): bytes([9, len(SERIAL)]) + SERIAL,
    # Register scaler -1 and unit 30=Wh. Value 12345 yields exactly 1234.5 Wh.
    (3, bytes([1, 0, 1, 8, 0, 255]), 3): bytes([2, 2, 15, 255, 22, 30]),
    (3, bytes([1, 0, 1, 8, 0, 255]), 2): bytes([6]) + struct.pack("!I", 12345),
    # Voltage scaler -1 and unit 35=V. Value 2305 yields exactly 230.5 V.
    (3, bytes([1, 0, 32, 7, 0, 255]), 3): bytes([2, 2, 15, 255, 22, 35]),
    (3, bytes([1, 0, 32, 7, 0, 255]), 2): bytes([6]) + struct.pack("!I", 2305),
}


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
        associated = False
        try:
            while True:
                version, client, server, length = struct.unpack("!HHHH", self.exact(8))
                if version != 1 or client != 16 or server != 1 or not 0 < length <= 4096:
                    return
                pdu = self.exact(length)
                close = False
                if pdu[0] == 0x60:
                    associated = pdu == AARQ
                    response = AARE if associated else REJECTED
                elif pdu == bytes.fromhex("6203800100"):
                    associated = False
                    response = bytes.fromhex("6303800100")
                    close = True
                elif associated and len(pdu) == 13 and pdu[:2] == b"\xc0\x01":
                    class_id = struct.unpack("!H", pdu[3:5])[0]
                    encoded = OBJECTS.get((class_id, pdu[5:11], pdu[11]))
                    if encoded is None or pdu[12] != 0:
                        response = bytes([0xc4, 1, pdu[2], 1, 3])
                    else:
                        response = bytes([0xc4, 1, pdu[2], 0]) + encoded
                else:
                    # No SET/ACTION, reads without association, or JSON APIs.
                    return
                header = struct.pack("!HHHH", 1, server, client, len(response))
                self.request.sendall(header + response)
                if close:
                    return
        except (EOFError, OSError):
            return


class MeterServer(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=4059)
    args = parser.parse_args()
    with MeterServer((args.host, args.port), Meter) as server:
        print("DLMS WRAPPER lab meter %s:%d" % server.server_address, flush=True)
        server.serve_forever()
