"""Fake GitHub releases server for the installer tests.

Serves a directory tree that mirrors github.com/<owner>/<repo>/releases:
  latest/download/<asset>   and   download/v<version>/<asset>

Special case: archives under download/v0.5.0/ are cut short (Content-Length says
more than is sent, then the connection closes) to simulate a truncated download.
Prints the chosen port to the file given as argv[2]. Binds loopback only.
"""

import http.server
import os
import sys


class Handler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, fmt, *args):  # keep test output quiet
        with open(os.path.join(os.path.dirname(self.directory), "server.log"), "a") as f:
            f.write(fmt % args + "\n")

    def do_GET(self):
        if "/download/v0.5.0/" in self.path and self.path.endswith(".tar.gz"):
            path = self.translate_path(self.path)
            with open(path, "rb") as f:
                data = f.read()
            self.send_response(200)
            self.send_header("Content-Type", "application/gzip")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data[: len(data) // 2])
            self.wfile.flush()
            self.close_connection = True
            return
        super().do_GET()


def main():
    root, portfile = sys.argv[1], sys.argv[2]
    handler = lambda *a, **k: Handler(*a, directory=root, **k)  # noqa: E731
    # Loopback by default. On Linux Docker hosts containers reach the host through the bridge
    # gateway, not through loopback, so CI sets ZASLON_FAKE_BIND=0.0.0.0 for the short test run.
    bind = os.environ.get("ZASLON_FAKE_BIND", "127.0.0.1")
    srv = http.server.ThreadingHTTPServer((bind, 0), handler)
    with open(portfile, "w") as f:
        f.write(str(srv.server_address[1]))
    srv.serve_forever()


main()
