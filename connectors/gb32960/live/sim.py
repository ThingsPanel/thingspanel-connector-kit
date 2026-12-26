"""GB/T 32960.3-2016 raw upstream mirror simulator, standard library only.

Each TCP subscriber immediately receives a binary vehicle login and report.
The report is then refreshed each second. No HTTP/JSON telemetry or MQTT.
"""
import argparse
import datetime
import functools
import operator
import socketserver
import struct
import time

VIN = b"LTEST123456789012"


def stamp():
    now = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=8)))
    return bytes((now.year - 2000, now.month, now.day,
                  now.hour, now.minute, now.second))


def frame(command, payload):
    data = bytes((command, 0xFE)) + VIN + b"\x01"
    data += struct.pack(">H", len(payload)) + payload
    return b"##" + data + bytes((functools.reduce(operator.xor, data, 0),))


def login():
    return frame(1, stamp() + b"\x00\x01" + b"89860012345678901234" + b"\x00\x00")


def report():
    # Table B.4: speed 888 -> 88.8 km/h; voltage 3600 -> 360 V;
    # current 9877 -> -12.3 A; SOC 76%.
    vehicle = struct.pack(">BBBHIHHBBBHBB", 1, 3, 1, 888, 123456,
                          3600, 9877, 76, 1, 0x21, 500, 20, 0)
    position = b"\x00" + struct.pack(">II", 116397128, 39916527)
    extreme = bytes((1, 2)) + struct.pack(">H", 4200)
    extreme += bytes((1, 3)) + struct.pack(">H", 3100)
    extreme += bytes((1, 4, 85, 1, 5, 55))
    alarm = b"\x02" + struct.pack(">I", 4097)
    alarm += b"\x01" + struct.pack(">I", 0x12345678) + bytes(3)
    return frame(2, stamp() + b"\x01" + vehicle + b"\x05" + position
                 + b"\x06" + extreme + b"\x07" + alarm)


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(3)
        try:
            # Intentionally split the header, then coalesce remaining login
            # bytes and the first report: verify stream framing on every poll.
            packet = login()
            self.request.sendall(packet[:9])
            self.request.sendall(packet[9:] + report())
            while True:
                time.sleep(1)
                self.request.sendall(report())
        except (BrokenPipeError, ConnectionResetError, TimeoutError, OSError):
            pass


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=32960)
    args = parser.parse_args()
    with Server((args.host, args.port), Handler) as server:
        host, port = server.server_address
        print(f"READY {host}:{port}", flush=True)
        server.serve_forever(poll_interval=0.1)


if __name__ == "__main__":
    main()
