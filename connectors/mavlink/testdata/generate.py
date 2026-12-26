#!/usr/bin/env python3
"""Deterministic MAVLink wire fixtures, using only Python stdlib.
Definitions: https://mavlink.io/en/messages/common.html
X.25 + CRC_EXTRA: https://mavlink.io/en/guide/serialization.html
Synthetic values; not a flight recording. Re-run from connector directory.
"""
import pathlib
import struct


def crc_x25(data):
    crc = 0xffff
    for byte in data:
        tmp = byte ^ (crc & 0xff)
        tmp ^= (tmp << 4) & 0xff
        crc = ((crc >> 8) ^ (tmp << 8) ^ (tmp << 3) ^ (tmp >> 4)) & 0xffff
    return crc


def packet(version, system, msgid, extra, payload, seq):
    if version == 1:
        header = bytes([len(payload), seq, system, 1, msgid])
        magic = b'\xfe'
    else:
        payload = payload.rstrip(b'\0') or b'\0'
        header = bytes([len(payload), 0, 0, seq, system, 1]) + msgid.to_bytes(3, 'little')
        magic = b'\xfd'
    return magic + header + payload + struct.pack('<H', crc_x25(header + payload + bytes([extra])))


out = []
for version, sysid in [(1, 42), (2, 43)]:
    messages = [
        (0, 50, struct.pack('<IBBBBB', 7, 2, 3, 128, 4, 3)),
        (1, 124, struct.pack('<IIIHHhHHHHHHb', 0, 0, 0, 150, 12000, 350, 0, 0, 0, 0, 0, 0, 75)),
        (24, 24, struct.pack('<QiiiHHHHBB', 123456000, 399000000, 1164000000, 123450, 80, 120, 250, 9000, 3, 14)),
        (33, 104, struct.pack('<IiiiihhhH', 123456, 399000000, 1164000000, 123450, 12340, 125, -250, 50, 9000)),
        (147, 154, struct.pack('<iih10HhBBBb', 500, 3600, 2534, 4000, 4000, 4000, *([65535] * 7), 350, 0, 1, 3, 75)),
    ]
    for seq, (msgid, extra, payload) in enumerate(messages):
        out.append(packet(version, sysid, msgid, extra, payload, seq))
path = pathlib.Path(__file__).with_name('telemetry.hex')
path.write_text(''.join(p.hex() + '\n' for p in out))
print(path)
