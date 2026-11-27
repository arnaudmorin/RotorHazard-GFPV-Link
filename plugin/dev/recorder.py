"""Fake GFPV Link server: answers health, records every push to OUT/NNN-<kind>.json."""
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

OUT = Path(sys.argv[1])
count = 0


class H(BaseHTTPRequestHandler):
    def _send(self, code, body):
        data = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == "/api/v2/health":
            return self._send(200, {"protocol": 2, "server": "recorder"})
        self._send(404, {"error": "not_found"})

    def _push(self):
        global count
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        count += 1
        kind = "snapshot" if self.path.endswith("/snapshot") else "delta"
        (OUT / f"{count:03d}-{kind}.json").write_text(json.dumps({
            "method": self.command, "path": self.path,
            "auth": self.headers.get("Authorization"), "body": json.loads(body)}, indent=1))
        self._send(200, {"ok": True, "revision": count})

    do_PUT = _push
    do_POST = _push

    def log_message(self, *args):
        pass


ThreadingHTTPServer(("127.0.0.1", 8099), H).serve_forever()
