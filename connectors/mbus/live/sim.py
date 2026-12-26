#!/usr/bin/env python3
"""Minimal wired M-Bus TCP bridge simulator for the mbus connector lab."""
import socketserver
import sys

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 9002
ADDRESS = 1


def response(address):
    # RSP_UD, CI=72, fixed header, volume DIF=04/VIF=13 => 12345 x 10^-3 m3.
    body = bytes((0x08, address, 0x72, 0x78, 0x56, 0x34, 0x12,
                  0x2D, 0x01, 0x01, 0x07, 0, 0, 0, 0,
                  0x04, 0x13, 0x39, 0x30, 0, 0))
    checksum = sum(body) & 0xFF
    return bytes((0x68, len(body), len(body), 0x68)) + body + bytes((checksum, 0x16))


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(2.0)
        data = bytearray()
        while len(data) < 5:
            chunk = self.request.recv(5 - len(data))
            if not chunk:
                return
            data.extend(chunk)
        if (data[0] != 0x10 or data[1] != 0x4B or data[3] != (data[1] + data[2]) & 0xFF
                or data[4] != 0x16 or data[2] != ADDRESS):
            return
        self.request.sendall(response(data[2]))


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


with Server(("0.0.0.0", PORT), Handler) as server:
    print(f"wired M-Bus TCP bridge simulator listening on 0.0.0.0:{PORT}", flush=True)
    server.serve_forever()
