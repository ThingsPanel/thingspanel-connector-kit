#!/usr/bin/env python3
"""Tiny Omron Host Link C-mode serial-over-TCP simulator."""
import argparse
import socket


def checksum(payload: bytes) -> int:
    value = 0
    for byte in payload:
        value ^= byte
    return value


def frame(text: bytes) -> bytes:
    return text + f"{checksum(text):02X}*\r".encode("ascii")


def respond(command: bytes) -> bytes:
    if len(command) < 13 or command[:1] != b"@" or command[-2:] != b"*\r":
        return b""
    text = command[:-4]
    try:
        sent_fcs = int(command[-4:-2], 16)
        unit = int(text[1:3])
        if checksum(text) != sent_fcs or text[3:5] != b"RD":
            return b""
        start = int(text[5:9])
        count = int(text[9:13])
    except (ValueError, IndexError):
        return b""
    if count < 1 or count > 30 or start < 0 or start + count > 10000:
        return frame(f"@{unit:02d}RD04".encode())
    values = []
    for address in range(start, start + count):
        values.append({100: 125, 101: 1}.get(address, 0))
    data = "".join(f"{value:04X}" for value in values)
    return frame(f"@{unit:02d}RD00{data}".encode("ascii"))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=9600)
    args = parser.parse_args()
    with socket.socket() as server:
        server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        server.bind((args.host, args.port))
        server.listen()
        print(f"READY {server.getsockname()[1]}", flush=True)
        while True:
            conn, _ = server.accept()
            with conn:
                buffer = bytearray()
                while True:
                    chunk = conn.recv(1024)
                    if not chunk:
                        break
                    buffer.extend(chunk)
                    while b"\r" in buffer:
                        end = buffer.index(b"\r") + 1
                        request = bytes(buffer[:end])
                        del buffer[:end]
                        reply = respond(request)
                        if reply:
                            conn.sendall(reply)


if __name__ == "__main__":
    main()
