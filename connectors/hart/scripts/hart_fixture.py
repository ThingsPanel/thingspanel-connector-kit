#!/usr/bin/env python3
"""Offline raw-HART TCP slave. This is a test instrument, not a hardware gateway."""
import argparse
import json
from pathlib import Path
import socket
import threading
from functools import reduce

SAMPLE = json.loads((Path(__file__).resolve().parents[1] / "testdata/hart5.json").read_text())

def read_exact(conn, length):
    buf = b""
    while len(buf) < length:
        chunk = conn.recv(length - len(buf))
        if not chunk:
            raise EOFError()
        buf += chunk
    return buf

def serve(conn, mode):
    with conn:
        conn.settimeout(30)
        try:
            while True:
                count = 0
                b = read_exact(conn, 1)
                while b == b"\xff":
                    count += 1
                    b = read_exact(conn, 1)
                if not 5 <= count <= 20 or b not in (b"\x02", b"\x82"):
                    raise ValueError("invalid request preamble/delimiter")
                size = 1 if b == b"\x02" else 5
                header = read_exact(conn, size + 2)
                frame = b + header + read_exact(conn, header[-1] + 1)
                cmd = header[size]
                if cmd not in (0, 1):
                    raise ValueError("only read commands 0 and 1 supported")
                expected = bytes.fromhex(SAMPLE[f"command{cmd}_request"]).lstrip(b"\xff")
                if frame != expected:
                    raise ValueError(f"unexpected raw HART request {frame.hex()}")
                if mode == "silent":
                    continue
                response = bytearray.fromhex(SAMPLE[f"command{cmd}_response"])
                if mode == "device-error" and cmd == 1:
                    response[13] = 16
                    response[-1] = reduce(int.__xor__, response[5:-1], 0)
                if mode == "bad-checksum" and cmd == 1:
                    response[-1] ^= 1
                # Split a frame across writes to exercise stream framing.
                conn.sendall(response[:8])
                conn.sendall(response[8:])
        except (EOFError, ConnectionError, TimeoutError):
            pass
        except ValueError as error:
            print(error, flush=True)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=15094)
    parser.add_argument("--mode", choices=["ok", "bad-checksum", "device-error", "silent"], default="ok")
    args = parser.parse_args()
    with socket.socket() as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("127.0.0.1", args.port))
        listener.listen()
        print(f"Offline HART fixture on 127.0.0.1:{listener.getsockname()[1]} ({args.mode}); not a hardware capture", flush=True)
        while True:
            conn, _ = listener.accept()
            threading.Thread(target=serve, args=(conn, args.mode), daemon=True).start()

if __name__ == "__main__":
    main()
