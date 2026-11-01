#!/usr/bin/env python3
"""Local CORS receiver for heropedia captures.

Run: python3 -I scripts/heropedia_recv.py OUT_DIR
Listens on 127.0.0.1:8799. Each POST body is saved as OUT_DIR/<last path segment>.
"""
import http.server
import os
import sys

OUT = sys.argv[1]


class H(http.server.BaseHTTPRequestHandler):
    def _cors(self):
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Headers", "*")
        self.send_header("Access-Control-Allow-Methods", "*")
        self.send_header("Access-Control-Allow-Private-Network", "true")

    def do_OPTIONS(self):
        self.send_response(204)
        self._cors()
        self.end_headers()

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("content-length", 0)))
        name = os.path.basename(self.path.split("?")[0]) or "x"
        with open(os.path.join(OUT, name), "wb") as f:
            f.write(body)
        self.send_response(200)
        self._cors()
        self.end_headers()
        self.wfile.write(str(len(body)).encode())


http.server.HTTPServer(("127.0.0.1", 8799), H).serve_forever()
