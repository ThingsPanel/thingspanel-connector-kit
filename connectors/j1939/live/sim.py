#!/usr/bin/env python3
"""Small, repeatable TCP source of candump -L formatted J1939 frames."""

import socketserver
import threading
import time


FRAMES = (
    "(1700000000.000000) can0 18F00480#000000401F000000\n"
    "(1700000000.100000) can0 18FEEE80#7DFFFFFFFFFFFFFF\n"
    "(1700000000.200000) can0 18FEEF80#00000064FFFFFFFF\n"
    "(1700000000.300000) can0 18FEF180#000032FFFFFFFFFF\n"
)


class CandumpHandler(socketserver.BaseRequestHandler):
    def handle(self):
        payload = FRAMES.encode("ascii")
        try:
            while True:
                self.request.sendall(payload)
                time.sleep(0.1)
        except (BrokenPipeError, ConnectionResetError, OSError):
            pass


class ThreadedServer(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    with ThreadedServer(("0.0.0.0", 29539), CandumpHandler) as server:
        print("J1939 candump simulator listening on 0.0.0.0:29539", flush=True)
        server.serve_forever()
