#!/usr/bin/env python3
"""Small plaintext ESPHome Native API sensor simulator for fleet acceptance."""
import socket
import struct
import threading

HOST = "0.0.0.0"
PORT = 6053


def varint(value):
    out = bytearray()
    while value > 0x7f:
        out.append((value & 0x7f) | 0x80)
        value >>= 7
    out.append(value)
    return bytes(out)


def field_bytes(number, value):
    raw = value.encode("utf-8")
    return varint((number << 3) | 2) + varint(len(raw)) + raw


def field_varint(number, value):
    return varint(number << 3) + varint(value)


def field_fixed32(number, value):
    return varint((number << 3) | 5) + struct.pack("<I", value)


def send_frame(conn, message_id, payload=b""):
    conn.sendall(b"\0" + varint(len(payload)) + varint(message_id) + payload)


def read_varint(conn):
    value = shift = 0
    while shift < 64:
        byte = conn.recv(1)
        if not byte:
            raise EOFError
        b = byte[0]
        value |= (b & 0x7f) << shift
        if b < 0x80:
            return value
        shift += 7
    raise ValueError("oversized varint")


def read_exact(conn, n):
    buf = bytearray()
    while len(buf) < n:
        part = conn.recv(n - len(buf))
        if not part:
            raise EOFError
        buf.extend(part)
    return bytes(buf)


def read_frame(conn):
    if read_exact(conn, 1) != b"\0":
        raise ValueError("expected ESPHome frame preamble")
    payload_len = read_varint(conn)
    message_id = read_varint(conn)
    return message_id, read_exact(conn, payload_len)


def handle(conn):
    try:
        while True:
            message_id, _ = read_frame(conn)
            if message_id == 1:  # HelloRequest
                send_frame(conn, 2, field_varint(1, 1) + field_varint(2, 10) + field_bytes(3, "ESPHome fleet simulator") + field_bytes(4, "lab-node"))
            elif message_id == 9:  # DeviceInfoRequest
                send_frame(conn, 10, field_bytes(2, "lab-node") + field_bytes(4, "2026.12.0") + field_bytes(13, "ESPHome lab node"))
            elif message_id == 11:  # ListEntitiesRequest
                entity = field_bytes(1, "temperature") + field_fixed32(2, 41) + field_bytes(3, "Lab temperature") + field_bytes(6, "°C") + field_bytes(9, "temperature")
                send_frame(conn, 16, entity)
                send_frame(conn, 19)
            elif message_id == 20:  # SubscribeStatesRequest
                send_frame(conn, 25, field_fixed32(1, 41) + field_fixed32(2, struct.unpack("<I", struct.pack("<f", 22.5))[0]))
            elif message_id in (7, 5):
                send_frame(conn, {7: 8, 5: 6}[message_id])
    except (EOFError, ConnectionError, OSError, ValueError):
        pass
    finally:
        conn.close()


def main():
    server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    server.bind((HOST, PORT))
    server.listen(32)
    print(f"ESPHome Native API simulator listening on {HOST}:{PORT}", flush=True)
    while True:
        conn, _ = server.accept()
        threading.Thread(target=handle, args=(conn,), daemon=True).start()


if __name__ == "__main__":
    main()
