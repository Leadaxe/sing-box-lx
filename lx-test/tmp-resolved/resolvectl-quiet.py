#!/usr/bin/python3
# Variant A by hand: the same resolve1 calls, interactive authorization off.
import socket, subprocess, sys
a = sys.argv[1:]; M = ["org.freedesktop.resolve1", "/org/freedesktop/resolve1", "org.freedesktop.resolve1.Manager"]
ix = str(socket.if_nametoindex(a[1])) if len(a) > 1 else ""
def addr(x):
    f = socket.AF_INET6 if ":" in x else socket.AF_INET; b = socket.inet_pton(f, x); return [str(int(f)), str(len(b))] + [str(i) for i in b]
c = {"dnsovertls": lambda: ["SetLinkDNSOverTLS", "is", ix, a[2]], "domain": lambda: ["SetLinkDomains", "ia(sb)", ix, "1", ".", "true"],
     "default-route": lambda: ["SetLinkDefaultRoute", "ib", ix, "true"], "revert": lambda: ["RevertLink", "i", ix], "flush-caches": lambda: ["FlushCaches"],
     "dns": lambda: ["SetLinkDNS", "ia(iay)", ix, str(len(a) - 2)] + sum(map(addr, a[2:]), [])}[a[0]]()
r = subprocess.run(["busctl", "call", "--allow-interactive-authorization=no"] + M + c, capture_output=True, text=True)
open("/share/quiet.log", "a").write("%s -> %d %s\n" % (a, r.returncode, (r.stdout + r.stderr).strip()))
sys.exit(r.returncode)
