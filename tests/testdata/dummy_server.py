#!/usr/bin/env python3
"""Counting dummy server for the Issue #142 request-guard E2E test.

Serves a small site whose pages and scripts deliberately try to make
the browser repeat requests, and counts how many requests actually
arrive per path. GET /__counts returns the counts as JSON.

Usage: dummy_server.py [port]   (port 0 = auto; prints "PORT <n>")
"""

import json
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

COUNTS = {}
LOCK = threading.Lock()

# 1x1 transparent PNG.
PNG = bytes.fromhex(
    "89504e470d0a1a0a0000000d4948445200000001000000010806000000"
    "1f15c4890000000a49444154789c6360000000020001e221bc330000"
    "000049454e44ae426082"
)

PAGE = b"""<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>probe</title>
<link rel="stylesheet" href="/style.css">
<script src="/app.js"></script>
</head><body>
<img src="/img.png"><img src="/img.png"><img src="/img.png">
<p id="out">pending</p>
</body></html>
"""

CSS = b"body { background-image: url(/img.png); }\n"

APP_JS = b"""
Promise.all([fetch("/api"), fetch("/api")]).then(function (rs) {
  return Promise.all(rs.map(function (r) { return r.text(); }));
}).then(function (ts) {
  document.getElementById("out").textContent = "both " + ts.join(",");
});
new EventSource("/sse");
"""


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _count(self, path):
        with LOCK:
            COUNTS[path] = COUNTS.get(path, 0) + 1

    def _send(self, code, body, ctype, extra=None):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if body:
            self.wfile.write(body)

    def do_GET(self):
        path = self.path.split("?")[0]
        if path == "/__counts":
            with LOCK:
                snapshot = dict(COUNTS)
            self._send(200, json.dumps(snapshot).encode(), "application/json")
            return
        self._count(path)
        if path == "/page.html":
            self._send(200, PAGE, "text/html; charset=utf-8")
        elif path == "/style.css":
            self._send(200, CSS, "text/css")
        elif path == "/img.png":
            self._send(200, PNG, "image/png")
        elif path == "/app.js":
            self._send(200, APP_JS, "text/javascript")
        elif path == "/api":
            time.sleep(0.3)  # hold so the two fetches overlap in flight
            self._send(200, b"hello", "text/plain",
                       {"Cache-Control": "no-store"})
        elif path == "/sse":
            self._send(429, b"", "text/plain", {"Retry-After": "30"})
        else:
            self._send(404, b"not found", "text/plain")


def main():
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 0
    server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    print("PORT %d" % server.server_address[1], flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
