#!/usr/bin/env python3
"""Small deterministic DL/T 698.45-2017 transparent-TCP meter simulator."""

import os
import socket
import threading

HOST = "0.0.0.0"
PORT = int(os.environ.get("PORT", "4059"))
SERVER_ADDRESS = bytes.fromhex("000000000001")
RAW_ACTIVE_POWER = 1234


def crc16(data):
    crc = 0xFFFF
    for byte in data:
        crc ^= byte
        for _ in range(8):
            crc = (crc >> 1) ^ 0x8408 if crc & 1 else crc >> 1
    return crc ^ 0xFFFF


def frame(body):
    return b"\x68" + len(body).to_bytes(2, "little") + body + b"\x16"


def read_request(conn):
    while True:
        first = conn.recv(1)
        if not first:
            raise EOFError("connection closed before frame")
        if first == b"\x68":
            break
    length = int.from_bytes(conn.recv(2), "little")
    rest = bytearray()
    while len(rest) < length + 1:
        chunk = conn.recv(length + 1 - len(rest))
        if not chunk:
            raise EOFError("short DL/T 698 frame")
        rest.extend(chunk)
    raw = b"\x68" + length.to_bytes(2, "little") + bytes(rest)
    if raw[-1] != 0x16 or length != len(raw) - 4:
        raise ValueError("invalid frame envelope")
    body = raw[3:-1]
    address_len = (body[1] & 0x0F) + 1
    hcs_at = 2 + address_len + 1
    got_hcs = int.from_bytes(body[hcs_at:hcs_at + 2], "little")
    if got_hcs != crc16(body[:hcs_at]):
        raise ValueError("bad HCS")
    got_fcs = int.from_bytes(body[-2:], "little")
    if got_fcs != crc16(body[:-2]):
        raise ValueError("bad FCS")
    apdu = body[hcs_at + 2:-2]
    if len(apdu) != 8 or apdu[:2] != b"\x05\x01":
        raise ValueError("expected one GET-Request-Normal")
    if apdu[-1] != 0:
        raise ValueError("expected absent time tag")
    return apdu[2], apdu[3:7]


def response(piid, oad):
    body = bytearray((0xC3, 0x05))
    body.extend(SERVER_ADDRESS)
    body.append(0)  # client address
    body.extend(crc16(body).to_bytes(2, "little"))
    body.extend((0x85, 0x01, piid))
    body.extend(oad)
    body.extend((0x01, 0x06))  # A-ResultNormal success, double-long-unsigned
    body.extend(RAW_ACTIVE_POWER.to_bytes(4, "big"))
    body.append(0)  # no follow report
    body.extend(crc16(body).to_bytes(2, "little"))
    return frame(body)


def serve_client(conn, peer):
    with conn:
        try:
            piid, oad = read_request(conn)
            conn.sendall(response(piid, oad))
        except (EOFError, OSError, ValueError) as exc:
            print(f"rejected {peer}: {exc}", flush=True)


def main():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as server:
        server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        server.bind((HOST, PORT))
        server.listen(64)
        print(f"DL/T 698.45 simulator listening on {HOST}:{PORT}", flush=True)
        while True:
            conn, peer = server.accept()
            threading.Thread(target=serve_client, args=(conn, peer), daemon=True).start()


if __name__ == "__main__":
    main()
