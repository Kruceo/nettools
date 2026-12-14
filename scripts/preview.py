# Preview harness: serve frontend/dist on :8777 and inject a fake Wails runtime
# into the page, so the UI can be inspected in a normal browser:
#   python3 scripts/preview.py
import http.server
import pathlib
import socketserver

ROOT = pathlib.Path(__file__).resolve().parent.parent / "frontend" / "dist"
MOCK = pathlib.Path(__file__).resolve().parent / "preview-mock.js"


class Handler(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(ROOT), **kwargs)

    def do_GET(self):
        path = self.path.split("?")[0]
        if path in ("/", "/index.html"):
            html = (ROOT / "index.html").read_text()
            # Serve the mock as its own script: an inline <script> is easy for a
            # browser cache to reuse stale (or drop) on soft reloads.
            html = html.replace(
                '<script src="/main.js"></script>',
                '<script src="/preview-mock.js"></script><script src="/main.js"></script>',
            )
            data = html.encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data)
            return
        if path == "/preview-mock.js":
            data = MOCK.read_bytes()
            self.send_response(200)
            self.send_header("Content-Type", "text/javascript; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data)
            return
        super().do_GET()

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    socketserver.TCPServer.allow_reuse_address = True
    with socketserver.TCPServer(("127.0.0.1", 8777), Handler) as httpd:
        print("preview em http://127.0.0.1:8777")
        httpd.serve_forever()