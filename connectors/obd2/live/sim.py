#!/usr/bin/env python3
"""Tiny ELM327 TCP adapter emulator using real AT and SAE J1979 reply frames."""
import os
import socketserver

PORT = int(os.environ.get("PORT", "35000"))


def bitmap(pids):
    value = 0
    for pid in pids:
        value |= 1 << (32 - pid)
    return f"4100{value:08X}"


REPLIES = {
    "ATZ": "ELM327 v1.5",
    "ATE0": "OK",
    "ATL0": "OK",
    "ATS0": "OK",
    "ATH0": "OK",
    "ATSP0": "OK",
    "0100": bitmap([0x0C, 0x0D]),
    "0120": "NO DATA",
    "010C": "410C1AF8",  # (0x1A * 256 + 0xF8) / 4 = 1726 rpm
    "010D": "410D3C",  # 60 km/h
}


class Handler(socketserver.StreamRequestHandler):
    def handle(self):
        while True:
            raw = bytearray()
            while True:
                ch = self.rfile.read(1)
                if not ch:
                    return
                if ch == b"\r":
                    break
                raw.extend(ch)
            command = raw.decode("ascii", "ignore").strip().upper()
            response = REPLIES.get(command, "NO DATA")
            self.wfile.write((response + "\r>").encode("ascii"))
            self.wfile.flush()


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    with Server(("0.0.0.0", PORT), Handler) as server:
        print(f"ELM327 simulator listening on 0.0.0.0:{PORT}", flush=True)
        server.serve_forever()
