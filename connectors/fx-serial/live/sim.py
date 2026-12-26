#!/usr/bin/env python3
"""Small, deterministic Mitsubishi FX Computer Link format-1 simulator."""
import socketserver
import os


STATION = b"05"
VALUES = {100: 1234, 101: 42}


def checksum(payload):
    return f"{sum(payload) & 0xff:02X}".encode("ascii")


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        # The supported WR request is fixed width with optional two-byte checksum.
        request = bytearray()
        while len(request) < 17:
            chunk = self.request.recv(17 - len(request))
            if not chunk:
                return
            request.extend(chunk)
        if request[0] != 0x05 or request[1:3] != STATION or request[3:5] != b"FF":
            self.request.sendall(b"\x1505FF02")
            return
        if request[5:7] != b"WR" or len(request) < 15:
            self.request.sendall(b"\x1505FF02")
            return
        try:
            wait = request[7:8].decode("ascii")
            address_field = request[8:13].decode("ascii")
            count = int(request[13:15].decode("ascii"), 16)
            address = int(address_field[1:])
            int(wait, 16)
        except (ValueError, UnicodeDecodeError):
            self.request.sendall(b"\x1505FF02")
            return
        if not address_field.startswith("D") or not 1 <= count <= 64:
            self.request.sendall(b"\x1505FF02")
            return
        if len(request) != 17 or checksum(request[1:15]) != bytes(request[15:17]):
            self.request.sendall(b"\x1505FF02")
            return

        self.request.sendall(b"\x0605FF")
        words = b"".join(f"{VALUES.get(address + i, 0):04X}".encode("ascii") for i in range(count))
        response = b"05FF" + words + b"\x03"
        self.request.sendall(b"\x02" + response + checksum(response))


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    port = int(os.environ.get("FX_SIM_PORT", "4001"))
    with Server(("0.0.0.0", port), Handler) as server:
        print(f"FX Computer Link simulator listening on 0.0.0.0:{port}", flush=True)
        server.serve_forever()
