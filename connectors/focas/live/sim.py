#!/usr/bin/env python3
"""Independent lab gateway. No platform access. Production gateway is bridge/server.py."""
import argparse
import hmac
import json
import os
from pathlib import Path
import struct
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def reply(self, code, value):
        body = json.dumps(value).encode()
        self.send_response(code)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        if self.path != '/v1/read':
            return self.reply(404, {'error': 'route'})
        token = os.environ.get('FOCAS_SIM_TOKEN', '')
        if token and not hmac.compare_digest(self.headers.get('Authorization', '').encode(), ('Bearer '+token).encode()):
            return self.reply(401, {'error': 'unauthorized'})
        self.connection.settimeout(5)
        try:
            size = int(self.headers.get('Content-Length', '0'))
            if not 1 <= size <= 2048:
                raise ValueError('size')
            request = json.loads(self.rfile.read(size))
            if (not isinstance(request, dict) or set(request) != {'operation', 'path'} or
                    request['operation'] not in ('discover', 'collect') or
                    type(request['path']) is not int or request['path'] != 1):
                raise ValueError('request')
            data = (Path(__file__).parent/'machine.odb').read_bytes()
            if len(data) != 52:
                raise ValueError('capture')
            system = struct.unpack_from('<hh2s2s4s4s2s', data)
            status = struct.unpack_from('<9h', data, 18)
            result = {'protocol': 'focas-read/1', 'path': 1,
                      'system': dict(zip(('cnc_type','mt_type','series','version','axes'),
                                         (v.decode('ascii').strip(' \0') for v in system[2:])))}
            if request['operation'] == 'collect':
                result['status'] = dict(zip(('mode','run','motion','mstb','emergency','alarm','edit'),status[2:]))
                result['spindle_speed_raw'] = struct.unpack_from('<i', data, 40)[0]
                result['feedrate_raw'] = struct.unpack_from('<i', data, 48)[0]
        except (ValueError, OSError):
            return self.reply(400, {'error': 'invalid read'})
        self.reply(200, result)

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--port', type=int, default=8080)
    args = parser.parse_args()
    server = ThreadingHTTPServer(('0.0.0.0', args.port), Handler)
    print(json.dumps({'port': server.server_port}), flush=True)
    server.serve_forever()
