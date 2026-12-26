#!/usr/bin/env python3
"""Stream valid EnOcean ESP3 RADIO_ERP1 frames over TCP for fleet acceptance."""
import argparse
import socket
import time


def crc8(data: bytes) -> int:
    crc = 0
    for value in data:
        crc ^= value
        for _ in range(8):
            crc = ((crc << 1) ^ 0x07) & 0xFF if crc & 0x80 else (crc << 1) & 0xFF
    return crc


def make_frame() -> bytes:
    # A5-04-01, DB2 humidity=125 (50%), DB1 temperature=125 (20 C).
    data = bytes((0xA5, 0x00, 125, 125, 0x0A, 0xA1, 0xB2, 0xC3, 0xD4, 0x00))
    # SubTelNum, destination ID, dBm magnitude, security level.
    optional = bytes((1, 0, 0, 0, 0, 55, 0))
    header = bytes((len(data) >> 8, len(data) & 0xFF, len(optional), 0x01))
    return b"\x55" + header + bytes((crc8(header),)) + data + optional + bytes((crc8(data + optional),))


def serve(host: str, port: int) -> None:
    frame = make_frame()
    with socket.create_server((host, port), reuse_port=False) as server:
        print(f"ESP3 simulator listening on {host}:{port}", flush=True)
        while True:
            client, peer = server.accept()
            print(f"client {peer}", flush=True)
            with client:
                try:
                    while True:
                        client.sendall(frame)
                        time.sleep(0.2)
                except (BrokenPipeError, ConnectionResetError, OSError):
                    pass


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=4001)
    args = parser.parse_args()
    serve(args.host, args.port)
