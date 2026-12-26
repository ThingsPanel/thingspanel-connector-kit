#!/usr/bin/env python3
"""Minimal TCP transparent-command endpoint for one SDI-12 sensor on address 0."""
import argparse
import socketserver

RESPONSES = {
    "0!": "0",
    "0I!": "01ACME    WX100 010SN42",
    "0M!": "00002",
    "0D0!": "0+12.5-0.25",
}


class Handler(socketserver.StreamRequestHandler):
    def handle(self):
        while True:
            line = self.rfile.readline(4096)
            if not line:
                return
            command = line.decode("ascii", errors="strict").rstrip("\r\n")
            response = RESPONSES.get(command)
            if response is not None:
                self.wfile.write(response.encode("ascii") + b"\r\n")
                self.wfile.flush()


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=9002)
    args = parser.parse_args()
    with Server((args.host, args.port), Handler) as server:
        print(f"SDI-12 lab bridge listening on {args.host}:{args.port}", flush=True)
        server.serve_forever()


if __name__ == "__main__":
    main()
