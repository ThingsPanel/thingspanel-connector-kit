#!/usr/bin/env python3
"""HART binary instrument behind a raw serial TCP gateway; no platform access."""
import argparse
import json
from pathlib import Path
import socket
import socketserver

SAMPLE = json.loads(Path(__file__).with_name("hart5.json").read_text())
REQUESTS = {cmd: bytes.fromhex(SAMPLE[f"command{cmd}_request"])[5:] for cmd in (0, 1)}
RESPONSES = {cmd: bytes.fromhex(SAMPLE[f"command{cmd}_response"]) for cmd in (0, 1)}


def read_exact(conn, size):
    data = bytearray()
    while len(data) < size:
        block = conn.recv(size - len(data))
        if not block:
            raise EOFError()
        data.extend(block)
    return bytes(data)


class Instrument(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(30)
        try:
            while True:
                preambles = 0
                first = read_exact(self.request, 1)
                while first == b"\xff":
                    preambles += 1
                    if preambles > 20:
                        raise ValueError("too many request preambles")
                    first = read_exact(self.request, 1)
                if preambles < 5 or first not in (b"\x02", b"\x82"):
                    raise ValueError("invalid HART preambles/delimiter")
                address_length = 1 if first == b"\x02" else 5
                header = read_exact(self.request, address_length + 2)
                body = first + header + read_exact(self.request, header[-1] + 1)
                cmd = header[address_length]
                # Literal independently authored vectors include address, count
                # and XOR. Other addresses/commands get no instrument response.
                if cmd not in REQUESTS or body != REQUESTS[cmd]:
                    continue
                reply = RESPONSES[cmd]
                self.request.sendall(reply[:8])
                self.request.sendall(reply[8:])
        except (EOFError, OSError, ValueError):
            return


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=15094)
    args = parser.parse_args()
    with Server((args.host, args.port), Instrument) as server:
        print(json.dumps({"ready": True, "port": server.server_address[1]}), flush=True)
        server.serve_forever()


if __name__ == "__main__":
    main()
