#!/usr/bin/env python3
"""TCP gateway emitting Linux classic SocketCAN struct can_frame records."""
import argparse
import socket
import struct
import time


def frame(can_id: int, payload: bytes) -> bytes:
    if len(payload) > 8:
        raise ValueError("classic CAN payload exceeds 8 bytes")
    return struct.pack("<IB3x8s", can_id, len(payload), payload.ljust(8, b"\0"))


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--listen", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=9100)
    args = parser.parse_args()
    frames = [frame(0x123, bytes.fromhex("0200004000000000")), frame(0x321, bytes.fromhex("2a00"))]
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as server:
        server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        server.bind((args.listen, args.port))
        server.listen(16)
        print(f"SocketCAN frame gateway listening on {args.listen}:{args.port}", flush=True)
        while True:
            conn, _ = server.accept()
            with conn:
                for _ in range(5):
                    for record in frames:
                        try:
                            conn.sendall(record)
                        except (BrokenPipeError, ConnectionResetError):
                            break
                        time.sleep(0.02)


if __name__ == "__main__":
    main()
