#!/usr/bin/env python3
"""Minimal real FINS/UDP memory-area-read (0101) simulator for lab acceptance."""
import socket
import struct
import os

HOST = "0.0.0.0"
PORT = int(os.environ.get("FINS_SIM_PORT", "9600"))


def handle(packet: bytes) -> bytes | None:
    if len(packet) < 18 or packet[10:12] != b"\x01\x01":
        return None
    area = packet[12]
    address = int.from_bytes(packet[13:15], "big")
    bit = packet[15]
    count = int.from_bytes(packet[16:18], "big")
    if area not in (0x80, 0x82) or bit != 0 or not 1 <= count <= 128:
        header = bytearray(packet[:10])
        header[0] = 0xC0
        header[3:6], header[6:9] = packet[6:9], packet[3:6]
        return bytes(header) + b"\x01\x01\x00\x01"
    data = bytearray()
    for offset in range(count):
        word = 42 if area == 0x82 and address + offset == 100 else 7 if area == 0x80 and address + offset == 0 else 0
        data.extend(struct.pack(">H", word))
    header = bytearray(packet[:10])
    header[0] = 0xC0
    header[3:6], header[6:9] = packet[6:9], packet[3:6]
    return bytes(header) + b"\x01\x01\x00\x00" + bytes(data)


def main() -> None:
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind((HOST, PORT))
        print(f"FINS/UDP simulator listening on {HOST}:{PORT}", flush=True)
        while True:
            payload, peer = sock.recvfrom(4096)
            response = handle(payload)
            if response is not None:
                sock.sendto(response, peer)


if __name__ == "__main__":
    main()
