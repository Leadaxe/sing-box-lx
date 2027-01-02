# The internet of the stand: every address is local here (AnyIP).
import socket, ssl, struct, sys, threading, time
LOG = open(sys.argv[1], "a", buffering=1); CERT = sys.argv[2]
V4 = {"9.9.9.9": "10.77.77.77", "8.8.8.8": "10.99.99.8", "192.168.50.1": "10.99.99.50", "192.168.60.1": "10.99.99.60",
      "203.0.113.53": "10.99.99.53", "10.50.0.53": "10.50.50.50", "172.19.0.2": "10.99.99.172"}
V6 = {"2001:db8::53": "10.99.99.66", "fd00:50::1": "10.99.99.65", "fdfe:dcba:9876::2": "10.99.99.173", "fe80::1%srv0": "10.99.99.80"}
lock = threading.Lock()
def addr(ip, p): return (ip.split("%")[0], p, 0, socket.if_nametoindex("srv0")) if "%" in ip else (ip, p)
def log(*a):
    with lock: LOG.write(" ".join(map(str, (time.time(),) + a)) + "\n")
def name(q):
    i = 12; out = []
    while q[i]: out.append(q[i+1:i+1+q[i]].decode("ascii", "replace")); i += q[i] + 1
    return ".".join(out), i + 1
def answer(q, ip, ttl=300, mdns=False):
    n, end = name(q); qt = struct.unpack("!H", q[end:end+2])[0]
    body = q[12:end+4]; an = b""
    if qt == 1: an = b"\xc0\x0c\x00\x01" + (b"\x80\x01" if mdns else b"\x00\x01") + struct.pack("!IH", ttl, 4) + socket.inet_aton(ip)
    if mdns: return q[:2] + b"\x84\x00" + b"\0\0" + struct.pack("!HHH", 1, 0, 0) + q[12:end] + an[2:]
    return q[:2] + b"\x81\x80" + b"\0\x01" + struct.pack("!HHH", 1 if an else 0, 0, 0) + body + an
def udp(fam, ip, mark):
    s = socket.socket(fam, socket.SOCK_DGRAM); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(addr(ip, 53))
    while True:
        try:
            d, a = s.recvfrom(4096); log("udp", ip, a[0], name(d)[0]); s.sendto(answer(d, mark), a)
        except Exception as e: log("err", ip, repr(e))
def rd(c, n):
    b = b""
    while len(b) < n:
        x = c.recv(n - len(b))
        if not x: raise EOFError
        b += x
    return b
def tcp(fam, ip, mark, port, ctx):
    s = socket.socket(fam, socket.SOCK_STREAM); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(addr(ip, port)); s.listen(64)
    def one(c, a):
        try:
            c.settimeout(20)
            if ctx: c = ctx.wrap_socket(c, server_side=True)
            while True:
                d = rd(c, struct.unpack("!H", rd(c, 2))[0]); log("dot" if ctx else "tcp", ip, a[0], name(d)[0])
                r = answer(d, mark); c.sendall(struct.pack("!H", len(r)) + r)
        except Exception as e:
            if ctx and not isinstance(e, EOFError): log("doterr", ip, repr(e))
        finally: c.close()
    while True:
        c, a = s.accept(); threading.Thread(target=one, args=(c, a), daemon=True).start()
def http():
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(("0.0.0.0", 80)); s.listen(64)
    while True:
        c, a = s.accept()
        try: c.settimeout(3); c.recv(4096); c.sendall(b"HTTP/1.0 200 OK\r\n\r\nSITE %s from %s\n" % (c.getsockname()[0].encode(), a[0].encode()))
        except Exception: pass
        c.close()
def pump(a, b):
    try:
        while True:
            d = a.recv(65536)
            if not d: break
            b.sendall(d)
    except Exception: pass
    for x in (a, b):
        try: x.shutdown(socket.SHUT_RDWR)
        except Exception: pass
def socks():
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(("9.9.9.8", 1080)); s.listen(64)
    def one(c):
        try:
            _, n = rd(c, 2); rd(c, n); c.sendall(b"\x05\x00"); _, cmd, _, t = rd(c, 4)
            h = socket.inet_ntop(socket.AF_INET, rd(c, 4)) if t == 1 else socket.inet_ntop(socket.AF_INET6, rd(c, 16)) if t == 4 else rd(c, rd(c, 1)[0]).decode()
            p = struct.unpack("!H", rd(c, 2))[0]; log("socks", cmd, h, p)
            if t == 3: h = "10.77.77.77"
            r = socket.create_connection((h, p), 5); c.sendall(b"\x05\0\0\x01\0\0\0\0\0\0"); threading.Thread(target=pump, args=(r, c), daemon=True).start(); pump(c, r)
        except Exception as e: log("sockserr", repr(e)); c.close()
    while True: threading.Thread(target=one, args=(s.accept()[0],), daemon=True).start()
def mcast(group, port, match, ip):
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind((group, port))
    s.setsockopt(socket.IPPROTO_IP, socket.IP_ADD_MEMBERSHIP, socket.inet_aton(group) + socket.inet_aton("192.168.50.1"))
    o = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); o.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); o.bind(("192.168.50.1", port))
    o.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_TTL, 255)
    while True:
        d, a = s.recvfrom(4096)
        try:
            if d[2] & 0x80: continue
            n = name(d)[0]; log("mcast", port, a[0], n)
            if not n.startswith(match): continue
            if port == 5353: o.sendto(answer(d, ip, 120, True), (group, 5353))
            else:
                r = bytearray(answer(d, ip, 30)); r[2:4] = b"\x80\x00"; o.sendto(bytes(r), a)
        except Exception as e: log("err", port, repr(e))
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(CERT + "/srv.pem", CERT + "/srv.key")
jobs = [(http, ()), (socks, ()), (mcast, ("224.0.0.252", 5355, "llm", "192.168.50.77")), (mcast, ("224.0.0.251", 5353, "mdns", "192.168.50.78"))]
for fam, m in ((socket.AF_INET, V4), (socket.AF_INET6, V6)):
    for ip, k in m.items(): jobs += [(udp, (fam, ip, k)), (tcp, (fam, ip, k, 53, None)), (tcp, (fam, ip, k, 853, ctx))]
for f, a in jobs: threading.Thread(target=f, args=a, daemon=True).start()
log("ready")
while True: time.sleep(60)
