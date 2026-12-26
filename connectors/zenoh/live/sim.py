#!/usr/bin/env python3
"""Zenoh 1.7.2 REST wire simulator; no ThingsPanel or MQTT client.

Run from /sim: python3 sim.py
Exposes the official GET sample array and PUT-named SSE sample events.
This simulates the REST-plugin boundary, not Zenoh's native transport.
"""
import argparse
import json
import queue
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

KEY = "thingspanel/lab/environment"
SAMPLE = {
    "key": KEY,
    "value": {"temperature": 25, "humidity": 60},
    "encoding": "application/json",
    "timestamp": None,
}
EXPRESSIONS = {KEY, "thingspanel/lab/**", "thingspanel/lab/*", "**"}


class LabServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def __init__(self, address):
        super().__init__(address, Handler)
        self.subscribers = set()
        self.lock = threading.Lock()
        self.stopping = threading.Event()
        threading.Thread(target=self.publish, daemon=True).start()

    def publish(self):
        # Simulated sensor periodically publishes the same deterministic business
        # values. The retained query state and SSE use the same official sample.
        while not self.stopping.wait(0.2):
            with self.lock:
                for target in self.subscribers:
                    try:
                        target.put_nowait(SAMPLE)
                    except queue.Full:
                        pass

    def server_close(self):
        self.stopping.set()
        super().server_close()


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_GET(self):
        # Deliberately do not unquote: pinned official REST code interprets the
        # raw URL path. Encoded wildcard stars are not the same expression.
        expression = self.path[1:]
        if "%" in expression or "?" in expression or not expression:
            self.send_error(400, "unsupported raw key expression")
            return
        matches = expression in EXPRESSIONS
        accept = self.headers.get("Accept", "application/json").split(";")[0]
        if accept == "application/json":
            body = json.dumps([SAMPLE] if matches else [], separators=(",", ":")).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if accept != "text/event-stream":
            self.send_error(406, "use application/json or text/event-stream")
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.flush()
        target = queue.Queue(maxsize=32)
        if matches:
            with self.server.lock:
                self.server.subscribers.add(target)
        try:
            while not self.server.stopping.is_set():
                try:
                    sample = target.get(timeout=0.5)
                    data = json.dumps(sample, separators=(",", ":"))
                    frame = "event: PUT\ndata: " + data + "\n\n"
                except queue.Empty:
                    frame = ": keepalive\n\n"
                self.wfile.write(frame.encode())
                self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError):
            pass
        finally:
            with self.server.lock:
                self.server.subscribers.discard(target)
            self.close_connection = True

    def log_message(self, format, *args):
        pass


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bind", default="0.0.0.0")
    parser.add_argument("--port", default=8000, type=int)
    args = parser.parse_args()
    with LabServer((args.bind, args.port)) as server:
        print("LISTEN %s:%s" % server.server_address, flush=True)
        server.serve_forever(poll_interval=0.1)


if __name__ == "__main__":
    main()
