#!/usr/bin/env python3
"""Deployable read-only gateway for the real licensed C FOCAS bridge. No simulator."""
import argparse
import hmac
import json
import os
from pathlib import Path
import ssl
import subprocess
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def handler_for(bridge, host, port, timeout, path, token):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass  # Never log Authorization or request data.

        def send_json(self, status, value):
            data = json.dumps(value, separators=(',', ':')).encode()
            self.send_response(status)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_POST(self):
            if self.path != '/v1/read':
                return self.send_json(404, {'error': 'unknown route'})
            if not hmac.compare_digest(self.headers.get('Authorization', '').encode(), ('Bearer ' + token).encode()):
                return self.send_json(401, {'error': 'unauthorized'})
            self.connection.settimeout(5)
            try:
                length = int(self.headers.get('Content-Length', '0'))
                if not 1 <= length <= 2048:
                    raise ValueError('length')
                request = json.loads(self.rfile.read(length))
                if (not isinstance(request, dict) or set(request) != {'operation', 'path'}
                        or request['operation'] not in ('discover', 'collect')
                        or type(request['path']) is not int or request['path'] != path):
                    raise ValueError('request')
            except (ValueError, OSError):
                return self.send_json(400, {'error': 'invalid read request'})
            try:
                # Fixed administrator executable and CNC, no shell or request-controlled host/command.
                result = subprocess.run([bridge, request['operation'], host, str(port), str(timeout), str(path)],
                                        capture_output=True, timeout=14, check=True)
                if len(result.stdout) > 65536:
                    raise ValueError('oversize')
                snapshot = json.loads(result.stdout)
                if not isinstance(snapshot, dict) or snapshot.get('protocol') != 'focas-read/1' or snapshot.get('path') != path:
                    raise ValueError('bridge protocol')
            except (OSError, ValueError, subprocess.SubprocessError):
                return self.send_json(502, {'error': 'FOCAS read failed'})
            self.send_json(200, snapshot)
    return Handler


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--listen', default='127.0.0.1')
    parser.add_argument('--port', type=int, default=8080)
    parser.add_argument('--cert')
    parser.add_argument('--key')
    args = parser.parse_args()
    token = os.environ.get('FOCAS_GATEWAY_TOKEN', '')
    bridge = os.environ.get('FOCAS_BRIDGE_PATH', '')
    host = os.environ.get('FOCAS_CNC_HOST', '')
    port = int(os.environ.get('FOCAS_CNC_PORT', '8193'))
    timeout = int(os.environ.get('FOCAS_CNC_TIMEOUT', '1'))
    path = int(os.environ.get('FOCAS_CNC_PATH', '1'))
    if (not token or '\r' in token or '\n' in token or not host or
            not Path(bridge).is_absolute() or not os.access(bridge, os.X_OK) or
            not 1 <= port <= 65535 or not 1 <= timeout <= 10 or not 1 <= path <= 10):
        parser.error('set gateway token, absolute executable bridge, CNC host and valid port/timeout/path')
    server = ThreadingHTTPServer((args.listen, args.port), handler_for(bridge, host, port, timeout, path, token))
    if args.cert or args.key:
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(args.cert, args.key)
        server.socket = context.wrap_socket(server.socket, server_side=True)
    print(json.dumps({"port": server.server_port}), flush=True)
    server.serve_forever()

if __name__ == '__main__':
    main()
