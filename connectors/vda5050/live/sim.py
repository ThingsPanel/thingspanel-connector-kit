#!/usr/bin/env python3
"""Isolated VDA5050 robot source + minimal MQTT 3.1.1 subscriber broker.

No platform connection, external broker, pip packages, or host files required.
This is a lab transport subset, not a general-purpose production MQTT broker.
"""
import datetime
import json
import os
from pathlib import Path
import socket
import socketserver
import struct
import threading


def frame(header, body=b""):
    size = len(body)
    remaining = bytearray()
    while True:
        digit = size % 128
        size //= 128
        remaining.append(digit | (128 if size else 0))
        if not size:
            return bytes([header]) + remaining + body


def mqtt_string(value):
    data = value.encode("utf-8")
    return struct.pack("!H", len(data)) + data


def string_at(data, offset):
    if offset + 2 > len(data):
        raise ValueError("truncated string length")
    length = struct.unpack_from("!H", data, offset)[0]
    end = offset + 2 + length
    if end > len(data):
        raise ValueError("truncated string")
    return data[offset + 2:end].decode("utf-8"), end


def matches(pattern, topic):
    wanted, actual = pattern.split("/"), topic.split("/")
    for i, level in enumerate(wanted):
        if level == "#":
            return i == len(wanted) - 1
        if i >= len(actual) or (level != "+" and level != actual[i]):
            return False
    return len(wanted) == len(actual)


class RobotBroker(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True

    def __init__(self, address):
        self.clients = set()
        self.lock = threading.Lock()
        self.sequence = 0
        self.fixtures = [json.loads(p.read_text()) for p in sorted(Path(__file__).parent.glob("state-*.json"))]
        if len(self.fixtures) != 3:
            raise ValueError("three VDA5050 state samples required")
        super().__init__(address, Subscriber)

    def messages(self):
        with self.lock:
            self.sequence += 1
            seq = self.sequence
        stamp = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="microseconds").replace("+00:00", "Z")
        result = []
        for sample in self.fixtures:
            message = dict(sample, timestamp=stamp, headerId=seq)
            topic = f"vda5050/v{message['version'][0]}/{message['manufacturer']}/{message['serialNumber']}/state"
            result.append((topic, json.dumps(message, separators=(",", ":")).encode()))
        return result

    def tick(self):
        while True:
            threading.Event().wait(0.25)
            messages = self.messages()
            with self.lock:
                clients = list(self.clients)
            for client in clients:
                client.publish(messages)


class Subscriber(socketserver.BaseRequestHandler):
    def exact(self, length):
        data = bytearray()
        while len(data) < length:
            chunk = self.request.recv(length - len(data))
            if not chunk:
                raise EOFError()
            data.extend(chunk)
        return bytes(data)

    def packet(self):
        header = self.exact(1)[0]
        size, multiplier = 0, 1
        for _ in range(4):
            digit = self.exact(1)[0]
            size += (digit & 127) * multiplier
            if size > 65536:
                raise ValueError("packet too large")
            if not digit & 128:
                return header, self.exact(size)
            multiplier *= 128
        raise ValueError("malformed remaining length")

    def publish(self, messages):
        try:
            with self.send_lock:
                if self.closed:
                    return
                for topic, payload in messages:
                    if any(matches(pattern, topic) for pattern in self.filters):
                        # QoS 0, retain=false: driver must receive the live stream.
                        self.request.sendall(frame(0x30, mqtt_string(topic) + payload))
        except OSError:
            self.request.close()

    def handle(self):
        self.send_lock = threading.Lock()
        self.filters = set()
        self.closed = False
        self.request.settimeout(60)
        try:
            header, body = self.packet()
            protocol, offset = string_at(body, 0)
            if header != 0x10 or protocol != "MQTT" or len(body) < offset + 4 or body[offset] != 4:
                return
            self.request.sendall(frame(0x20, b"\x00\x00"))
            with self.server.lock:
                self.server.clients.add(self)
            while True:
                header, body = self.packet()
                if header == 0x82:
                    if len(body) < 5 or body[:2] == b"\x00\x00":
                        return
                    offset, new_filters, results = 2, [], bytearray()
                    while offset < len(body):
                        topic, offset = string_at(body, offset)
                        if offset >= len(body) or body[offset] > 2 or not topic:
                            return
                        new_filters.append(topic)
                        results.append(0)  # Grant QoS 0, regardless of requested maximum.
                        offset += 1
                    with self.send_lock:
                        self.request.sendall(frame(0x90, body[:2] + results))
                        self.filters.update(new_filters)
                    self.publish(self.server.messages())
                elif header == 0xC0 and not body:
                    with self.send_lock:
                        self.request.sendall(frame(0xD0))
                elif header == 0xE0 and not body:
                    return
                else:
                    return  # No upstream client publishing or control commands in this lab.
        except (OSError, EOFError, ValueError):
            pass
        finally:
            with self.send_lock:
                self.closed = True
            with self.server.lock:
                self.server.clients.discard(self)


if __name__ == "__main__":
    port = int(os.environ.get("VDA5050_SIM_PORT", "1883"))
    with RobotBroker(("0.0.0.0", port)) as server:
        threading.Thread(target=server.tick, daemon=True).start()
        print(f"VDA5050 MQTT simulation listening on 0.0.0.0:{port}", flush=True)
        server.serve_forever(poll_interval=0.1)
