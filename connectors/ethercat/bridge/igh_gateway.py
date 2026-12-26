#!/usr/bin/env python3
"""Authenticated read-only IgH CLI bridge. Python 3.12+, standard library only."""
import argparse
import hmac
import json
import os
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TYPES = {'bool', 'int8', 'int16', 'int32', 'int64', 'uint8', 'uint16', 'uint32', 'uint64', 'float', 'double', 'string'}

def bounded(value, maximum):
    if type(value) is not int or not 0 <= value <= maximum:
        raise ValueError('integer out of range')
    return str(value)

def arguments(req):
    if not isinstance(req, dict) or set(req) - {'command', 'master', 'position', 'type', 'index', 'subindex'}:
        raise ValueError('unknown request field')
    master = bounded(req.get('master'), 255)
    if req.get('command') == 'slaves':
        if set(req) - {'command', 'master'}:
            raise ValueError('unexpected scan fields')
        return ['-m', master, 'slaves']
    if req.get('command') != 'upload' or req.get('type') not in TYPES:
        raise ValueError('only slaves and typed upload are allowed')
    index, sub = req.get('index'), req.get('subindex')
    if not isinstance(index, str) or not isinstance(sub, str):
        raise ValueError('index and subindex must be strings')
    idx, subidx = int(index, 0), int(sub, 0)
    if not 0 <= idx <= 65535 or not 0 <= subidx <= 255:
        raise ValueError('SDO address out of range')
    return ['-m', master, 'upload', '--position', bounded(req.get('position', 0), 65535), '--type', req['type'], hex(idx), hex(subidx)]

class Handler(BaseHTTPRequestHandler):
    def reply(self, status, **payload):
        body = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.connection.settimeout(10)
        if self.path != '/v1/ethercat/read':
            self.reply(404, error='unknown route'); return
        if not hmac.compare_digest(self.headers.get('Authorization', ''), 'Bearer ' + self.server.token):
            self.reply(401, error='unauthorized'); return
        try:
            length = int(self.headers.get('Content-Length', '0'))
            if not 0 < length <= 8192:
                raise ValueError('request size out of range')
            args = arguments(json.loads(self.rfile.read(length)))
        except (ValueError, TypeError):
            self.reply(400, error='invalid read request'); return
        # Serialize mailbox access to avoid competing SDO operations on the master.
        if not self.server.bus_lock.acquire(timeout=1):
            self.reply(503, error='master busy'); return
        try:
            result = subprocess.run([self.server.binary] + args, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                    timeout=self.server.command_timeout, check=False)
            if result.returncode:
                self.reply(502, error='IgH CLI read failed')
            elif len(result.stdout) > 1024 * 1024:
                self.reply(502, error='IgH response too large')
            else:
                self.reply(200, output=result.stdout.decode('utf-8', errors='strict'))
        except (OSError, UnicodeError, subprocess.TimeoutExpired):
            self.reply(502, error='IgH CLI unavailable or timed out')
        finally:
            self.server.bus_lock.release()

    def log_message(self, *_):
        pass

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--host', default='0.0.0.0')
    parser.add_argument('--port', type=int, default=8098)
    parser.add_argument('--ethercat-bin', default='/usr/bin/ethercat')
    parser.add_argument('--timeout', type=float, default=5)
    args = parser.parse_args()
    token = os.environ.get('ETHERCAT_GATEWAY_TOKEN', '')
    if not token:
        parser.error('ETHERCAT_GATEWAY_TOKEN is required')
    if not os.path.isabs(args.ethercat_bin) or args.timeout <= 0:
        parser.error('absolute ethercat binary and positive timeout are required')
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    server.token, server.binary = token, args.ethercat_bin
    server.command_timeout, server.bus_lock = args.timeout, threading.Lock()
    server.serve_forever()

if __name__ == '__main__':
    main()
