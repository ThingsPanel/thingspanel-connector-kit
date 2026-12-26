#!/usr/bin/env python3
"""Serve a captured, valid Wireless M-Bus telegram for the wmbusmeters decoder."""
import socket

# Sample telegram and its decoded values are published in the wmbusmeters README.
# It is the Lansen pulse meter frame whose ID is 00010206 and a_counter is 4711.
TELEGRAM = b"234433300602010014007a8e0000002f2f0efd3a1147000000008e40fd3a341200000000\n"

server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
server.bind(("0.0.0.0", 8000))
server.listen(32)
print("OMS telegram simulator listening on 0.0.0.0:8000", flush=True)
while True:
    conn, _ = server.accept()
    with conn:
        conn.sendall(TELEGRAM)
