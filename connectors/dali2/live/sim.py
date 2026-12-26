#!/usr/bin/env python3
"""Small daliserver v2 protocol simulator for the DALI-2 connector lab."""
import socket
import threading

HOST = "0.0.0.0"
PORT = 55825
PROTOCOL = 2
QUERY_STATUS = 0x90
QUERY_ACTUAL_LEVEL = 0xA0


def handle(conn):
    with conn:
        while True:
            request = bytearray()
            while len(request) < 4:
                chunk = conn.recv(4 - len(request))
                if not chunk:
                    return
                request.extend(chunk)
            version, kind, address, command = request
            short_address = (address & 0x7F) >> 1
            if version != PROTOCOL or kind != 0 or address & 1 == 0:
                response = bytes((PROTOCOL, 255, 0, 0))
            elif short_address != 0:
                # Valid DALI transfer, with no backward response from absent gear.
                response = bytes((PROTOCOL, 0, 0, 0))
            elif command == QUERY_STATUS:
                # Lamp on, no failure flags.
                response = bytes((PROTOCOL, 1, 0x20, 0))
            elif command == QUERY_ACTUAL_LEVEL:
                response = bytes((PROTOCOL, 1, 127, 0))
            else:
                response = bytes((PROTOCOL, 0, 0, 0))
            conn.sendall(response)


def main():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as server:
        server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        server.bind((HOST, PORT))
        server.listen(64)
        print(f"daliserver-v2 simulator listening on {HOST}:{PORT}", flush=True)
        while True:
            conn, _ = server.accept()
            threading.Thread(target=handle, args=(conn,), daemon=True).start()


if __name__ == "__main__":
    main()
