#!/usr/bin/env python3
"""Continuously send valid JT/T 1078 video packets to the connector listener."""
import argparse
import socket
import time


def make_packet(sequence: int) -> bytes:
    payload = bytes((0x65, 0x88, 0x84, 0x00))
    header = bytearray(30)
    header[0:4] = b"01cd"
    header[4] = 0x81  # V=2, P=0, X=0, CC=1
    header[5] = 0xE0  # marker + dynamic RTP payload type 96
    header[6:8] = sequence.to_bytes(2, "big")
    header[8:14] = bytes.fromhex("123456789012")
    header[14] = 1  # logical channel
    header[15] = 0x00  # video I frame, atomic packet
    header[16:24] = int(time.monotonic() * 1000).to_bytes(8, "big")
    header[24:26] = (0).to_bytes(2, "big")
    header[26:28] = (200).to_bytes(2, "big")
    header[28:30] = len(payload).to_bytes(2, "big")
    return bytes(header) + payload


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="jt1078", help="connector service alias")
    parser.add_argument("--port", type=int, default=1078)
    parser.add_argument("--interval", type=float, default=0.5)
    args = parser.parse_args()
    sequence = 0
    while True:
        try:
            with socket.create_connection((args.host, args.port), timeout=5) as conn:
                while True:
                    conn.sendall(make_packet(sequence))
                    sequence = (sequence + 1) & 0xFFFF
                    time.sleep(args.interval)
        except OSError as exc:
            print(f"media sender reconnecting after {exc}", flush=True)
            time.sleep(1)


if __name__ == "__main__":
    main()
