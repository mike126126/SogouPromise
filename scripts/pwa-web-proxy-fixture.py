#!/usr/bin/env python3
"""Isolated loopback HTTPS reverse proxy for browser installation CI."""
import http.client
import http.server
import ssl
import sys

upstream, port = map(int, sys.argv[1:3])
cert, key = sys.argv[3:5]

class Proxy(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def forward(self):
        size = int(self.headers.get("Content-Length", "0"))
        assert 0 <= size <= 1048576
        body = self.rfile.read(size) if size else None
        headers = {k: v for k, v in self.headers.items()
                   if k.lower() not in ("connection", "transfer-encoding", "x-scheme", "x-forwarded-proto")}
        headers["X-Scheme"] = "https"
        upstream_conn = http.client.HTTPConnection("127.0.0.1", upstream, timeout=90)
        try:
            upstream_conn.request(self.command, self.path, body=body, headers=headers)
            response = upstream_conn.getresponse()
            payload = response.read()
            self.send_response(response.status)
            for k, v in response.getheaders():
                if k.lower() not in ("connection", "transfer-encoding", "content-length", "server", "date"):
                    self.send_header(k, v)
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            if self.command != "HEAD":
                self.wfile.write(payload)
        finally:
            upstream_conn.close()

    do_GET = do_POST = do_HEAD = forward

server = http.server.ThreadingHTTPServer(("127.0.0.1", port), Proxy)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain(cert, key)
server.socket = ctx.wrap_socket(server.socket, server_side=True)
server.serve_forever()
