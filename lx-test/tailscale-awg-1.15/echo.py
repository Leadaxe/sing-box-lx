import hashlib
import http.server
import socket
import threading

SIZE = 16 * 1024 * 1024
CHUNK = bytes(1024 * 1024)

class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != '/blob':
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header('Content-Length', str(SIZE))
        self.end_headers()
        for _ in range(SIZE // len(CHUNK)):
            self.wfile.write(CHUNK)

    def do_POST(self):
        if self.path != '/upload' or int(self.headers.get('Content-Length', 0)) != SIZE:
            self.send_error(400)
            return
        digest = hashlib.sha256()
        remaining = SIZE
        while remaining:
            data = self.rfile.read(min(remaining, len(CHUNK)))
            if not data:
                return
            digest.update(data)
            remaining -= len(data)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(digest.hexdigest().encode())

def serve_udp(family, address):
    with socket.socket(family, socket.SOCK_DGRAM) as sock:
        if family == socket.AF_INET6:
            sock.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
        sock.bind((address, 8081))
        while True:
            data, remote = sock.recvfrom(65535)
            sock.sendto(data, remote)

class Server6(http.server.ThreadingHTTPServer):
    address_family = socket.AF_INET6
    def server_bind(self):
        self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
        super().server_bind()

threading.Thread(target=serve_udp, args=(socket.AF_INET, '0.0.0.0'), daemon=True).start()
threading.Thread(target=serve_udp, args=(socket.AF_INET6, '::'), daemon=True).start()
threading.Thread(target=Server6(('::', 8080), Handler).serve_forever, daemon=True).start()
http.server.ThreadingHTTPServer(('0.0.0.0', 8080), Handler).serve_forever()
