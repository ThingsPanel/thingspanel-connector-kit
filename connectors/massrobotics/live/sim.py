#!/usr/bin/env python3
"""Minimal MassRobotics AMR WebSocket sender using only Python stdlib."""
import base64
import hashlib
import os
import socket
import struct
import time
from urllib.parse import urlparse

UUID = "4f5c9b2a-6d17-4e8c-9b31-0a2d7f6c8e45"
IDENTITY = ("{\"uuid\":\"" + UUID + "\",\"timestamp\":\"2026-12-26T10:00:00Z\","
            "\"manufacturerName\":\"Example Robotics\",\"robotModel\":\"MR-1\","
            "\"robotSerialNumber\":\"MR1-0007\",\"baseRobotEnvelope\":{\"x\":0.72,\"y\":0.54,\"z\":0.31}}")
STATUS = ("{\"uuid\":\"" + UUID + "\",\"timestamp\":\"2026-12-26T10:00:01Z\","
          "\"operationalState\":\"navigating\",\"location\":{\"x\":12.5,\"y\":8.25,\"z\":0,"
          "\"angle\":{\"x\":0,\"y\":0,\"z\":0.7071,\"w\":0.7071},"
          "\"planarDatum\":\"98c017e4-53bc-4b40-9fc0-58e454f88b62\"},"
          "\"velocity\":{\"linear\":0.6},\"batteryPercentage\":82.5,\"errorCodes\":[]}")


def recv_headers(sock):
    data = b""
    while b"\r\n\r\n" not in data:
        block = sock.recv(4096)
        if not block:
            raise ConnectionError("receiver closed during handshake")
        data += block
    return data.decode("ascii", "strict")


def connect(url):
    parsed = urlparse(url)
    if parsed.scheme != "ws" or not parsed.hostname:
        raise ValueError("target must be a ws:// URL")
    port = parsed.port or 80
    path = parsed.path or "/"
    sock = socket.create_connection((parsed.hostname, port), timeout=5)
    key = base64.b64encode(os.urandom(16)).decode("ascii")
    sock.sendall((f"GET {path} HTTP/1.1\r\nHost: {parsed.netloc}\r\nUpgrade: websocket\r\n"
                  f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n").encode())
    headers = recv_headers(sock)
    if " 101 " not in headers.split("\r\n", 1)[0]:
        raise ConnectionError("WebSocket upgrade rejected: " + headers.split("\r\n", 1)[0])
    expected = base64.b64encode(hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()).decode()
    if "Sec-WebSocket-Accept: " + expected not in headers:
        raise ConnectionError("invalid WebSocket accept header")
    return sock


def send_text(sock, text):
    payload = text.encode()
    mask = os.urandom(4)
    size = len(payload)
    head = bytearray([0x81])
    if size < 126:
        head.append(0x80 | size)
    elif size < 65536:
        head.append(0x80 | 126)
        head.extend(struct.pack("!H", size))
    else:
        head.append(0x80 | 127)
        head.extend(struct.pack("!Q", size))
    head.extend(mask)
    head.extend(byte ^ mask[i % 4] for i, byte in enumerate(payload))
    sock.sendall(head)


def main():
    target = os.environ.get("MASSROBOTICS_TARGET", "ws://127.0.0.1:9002/")
    while True:
        try:
            with connect(target) as sock:
                while True:
                    send_text(sock, IDENTITY)
                    send_text(sock, STATUS)
                    time.sleep(1)
        except (OSError, ConnectionError) as exc:
            print(f"sender reconnecting after {exc}", flush=True)
            time.sleep(1)


if __name__ == "__main__":
    main()
