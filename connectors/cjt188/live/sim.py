#!/usr/bin/env python3
"""Minimal raw TCP CJ/T 188 water-meter simulator, no third-party packages."""
import socketserver

ADDRESS = bytes.fromhex("00000805000001")


def checksum(data):
    return sum(data) & 0xFF


def response(address, serial):
    # 4-byte BCD current cumulative volume 123.45 m³, followed by
    # unit code and a deterministic auxiliary value in the same common layout.
    body = bytes((0x90, 0x1F, serial, 0x45, 0x23, 0x01, 0x00, 0x2C,
                  0x00, 0x00, 0x00, 0x00, 0x2C))
    frame = bytes((0x68, 0x10)) + address + bytes((0x81, len(body))) + body
    return frame + bytes((checksum(frame), 0x16))


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(3)
        try:
            # The connector sends three optional wake-up bytes, then one frame.
            data = bytearray()
            while True:
                b = self.request.recv(1)
                if not b:
                    return
                data += b
                if b[0] == 0x68:
                    break
            head = self.request.recv(10)
            if len(head) != 10 or head[0] != 0x10:
                return
            length = head[9]
            tail = bytearray()
            while len(tail) < length + 2:
                part = self.request.recv(length + 2 - len(tail))
                if not part:
                    return
                tail += part
            frame = bytes((0x68,)) + head + bytes(tail)
            if (frame[9] != 0x01 or frame[11:13] != bytes((0x90, 0x1F))
                    or frame[2:9] != ADDRESS
                    or checksum(frame[:-2]) != frame[-2] or frame[-1] != 0x16):
                return
            self.request.sendall(response(frame[2:9], frame[13]))
        except (OSError, IndexError):
            return


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    with Server(("0.0.0.0", 4001), Handler) as server:
        print("CJ/T 188 simulator listening on 0.0.0.0:4001", flush=True)
        server.serve_forever()
