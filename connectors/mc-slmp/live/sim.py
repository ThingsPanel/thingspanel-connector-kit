#!/usr/bin/env python3
"""Small TCP simulator for the MC/SLMP 3E binary batch-read protocol."""
import socket
import os
import struct
import threading

HOST = "0.0.0.0"
PORT = int(os.environ.get("MC_SLMP_SIM_PORT", "5000"))


def recv_exact(sock, size):
    chunks = bytearray()
    while len(chunks) < size:
        data = sock.recv(size - len(chunks))
        if not data:
            return None
        chunks.extend(data)
    return bytes(chunks)


def value_d(address):
    return {100: 1234, 101: 42}.get(address, (address * 17 + 3) & 0xFFFF)


def value_m(address):
    return address % 3 == 0


def serve(conn):
    with conn:
        while True:
            header = recv_exact(conn, 9)
            if header is None:
                return
            if header[:2] != b"\x50\x00":
                return
            length = struct.unpack_from("<H", header, 7)[0]
            data = recv_exact(conn, length)
            if data is None or len(data) < 12:
                return
            command, subcommand = struct.unpack_from("<HH", data, 2)
            address = data[6] | data[7] << 8 | data[8] << 16
            code = data[9]
            count = struct.unpack_from("<H", data, 10)[0]
            end_code = 0
            response_data = b""
            if command != 0x0401 or code not in (0xA8, 0x90) or count < 1 or count > 960:
                end_code = 0xC051
            elif (code == 0xA8 and subcommand != 0) or (code == 0x90 and subcommand != 1):
                end_code = 0xC051
            elif code == 0xA8:
                response_data = b"".join(struct.pack("<H", value_d(address + n)) for n in range(count))
            else:
                packed = bytearray((count + 1) // 2)
                for n in range(count):
                    if value_m(address + n):
                        packed[n // 2] |= 1 << (4 * (n % 2))
                response_data = bytes(packed)
            body = struct.pack("<H", end_code) + response_data
            response = b"\xD0\x00" + header[2:7] + struct.pack("<H", len(body)) + body
            try:
                conn.sendall(response)
            except OSError:
                return


def main():
    with socket.create_server((HOST, PORT), reuse_port=False) as server:
        print(f"MC/SLMP 3E simulator listening on {HOST}:{PORT}", flush=True)
        while True:
            conn, _ = server.accept()
            threading.Thread(target=serve, args=(conn,), daemon=True).start()


if __name__ == "__main__":
    main()
