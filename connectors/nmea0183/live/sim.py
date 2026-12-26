#!/usr/bin/env python3
"""Small TCP NMEA 0183 receiver simulator for the fleet live acceptance lab."""

import argparse
import socketserver
import time

GGA = b"$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47\r\n"
RMC = b"$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A\r\n"


class NMEAHandler(socketserver.BaseRequestHandler):
    def handle(self):
        # A short immediate burst lets each independently opened TCP poll see
        # the same deterministic fix. Keep publishing for clients that remain.
        while True:
            try:
                self.request.sendall(GGA + RMC)
            except OSError:
                return
            time.sleep(1)


class ThreadedTCPServer(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--listen", default="0.0.0.0:10110")
    args = parser.parse_args()
    host, port = args.listen.rsplit(":", 1)
    with ThreadedTCPServer((host, int(port)), NMEAHandler) as server:
        print(f"NMEA 0183 fixture serving on {host}:{port}", flush=True)
        server.serve_forever()


if __name__ == "__main__":
    main()
