import glob, json, os, re, shutil, signal, socket, subprocess, sys, time
S = "/share"; OUT = open(S + "/result.txt", "a", buffering=1); N = [0]; HAVE_JS = "0.105" not in os.popen("pkaction --version").read()
def sh(c, t=20):
    try:
        r = subprocess.run(c, shell=True, capture_output=True, text=True, timeout=t); return (r.stdout + r.stderr).strip()
    except subprocess.TimeoutExpired: return "TIMEOUT"
def say(*a):
    s = " ".join(map(str, a)); OUT.write(s + "\n"); print(s, flush=True)
ACTS = ["set-dns-servers", "set-domains", "set-default-route", "set-dns-over-tls", "revert", "flush-caches"]
RECIPE = [x for x in ACTS if x != "set-dns-over-tls"]
def rule(on, acts=ACTS):
    if HAVE_JS:
        p = "/etc/polkit-1/rules.d/10-stand.rules"; os.makedirs(os.path.dirname(p), exist_ok=True)
        if on: open(p, "w").write('polkit.addRule(function(a,s){if(s.user=="joe"&&%s.indexOf(a.id)>=0)return polkit.Result.YES;});' % json.dumps(["org.freedesktop.resolve1." + x for x in acts]))
        elif os.path.exists(p): os.unlink(p)
        os.path.exists(p) and os.chmod(p, 0o644)
    else:
        p = "/etc/polkit-1/localauthority/50-local.d/stand.pkla"; os.makedirs(os.path.dirname(p), exist_ok=True)
        if on: open(p, "w").write("[s]\nIdentity=unix-user:joe\nAction=%s\nResultAny=yes\nResultInactive=yes\nResultActive=yes\n" % ";".join("org.freedesktop.resolve1." + x for x in acts))
        elif os.path.exists(p): os.unlink(p)
    time.sleep(1)
NET = {"lan4": "192.168.50.1", "isp4": "203.0.113.53", "lan6": "fd00:50::1", "isp6": "2001:db8::53", "ll6": "fe80::1%ext0", "isp4+ll6": "203.0.113.53 fe80::1%ext0", "ll6+isp4": "fe80::1%ext0 203.0.113.53"}
def net(dns="lan4", dot="no", mdns=False):
    open("/etc/systemd/resolved.conf.d/stand.conf", "w").write("[Resolve]\nDNS=\nFallbackDNS=\nDNSOverTLS=%s\nDNSSEC=no\nLLMNR=yes\nMulticastDNS=yes\n" % dot)
    sh("ip addr flush dev ext0; ip link set ext0 up; ip addr add 192.168.50.2/24 dev ext0; ip -6 addr add fd00:50::2/64 dev ext0 nodad; ip -6 addr add 2001:db8:1::2/64 dev ext0 nodad; ip route replace default via 192.168.50.1; ip -6 route replace default via fd00:50::1")
    sh("ip link set corp0 up; ip addr replace 10.50.0.2/24 dev corp0")
    sh("systemctl reset-failed systemd-resolved; systemctl restart systemd-resolved")
    sh("resolvectl revert ext0; resolvectl revert corp0; resolvectl dns ext0 %s; resolvectl domain ext0 lan.test; resolvectl default-route ext0 yes; resolvectl mdns ext0 yes; resolvectl llmnr ext0 yes" % NET[dns].replace("%ext0", ""))
    sh("resolvectl dns corp0 10.50.0.53; resolvectl domain corp0 '~corp.test'; resolvectl default-route corp0 no; resolvectl flush-caches")
def conf(v4only, strict, extra):
    a = ["172.19.0.1/30"] + ([] if v4only else ["fdfe:dcba:9876::1/126"])
    c = {"log": {"level": "debug", "timestamp": True},
      "dns": {"servers": [{"type": "udp", "tag": "remote", "server": "9.9.9.9"}, {"type": "fakeip", "tag": "fake", "inet4_range": "198.18.0.0/15"}],
              "rules": [{"domain_suffix": ["fake.test"], "query_type": ["A"], "server": "fake"}], "final": "remote"},
      "inbounds": [{"type": "tun", "tag": "tun", "interface_name": "singtun0", "address": a, "auto_route": True, "auto_redirect": True, "strict_route": strict, **extra}],
      "outbounds": [{"type": "socks", "tag": "proxy", "server": "9.9.9.8", "server_port": 1080}],
      "route": {"auto_detect_interface": True, "default_domain_resolver": "remote", "rules": [{"action": "sniff"}, {"protocol": "dns", "action": "hijack-dns"}]}}
    json.dump(c, open("/run/stand/c.json", "w")); os.chmod("/run/stand/c.json", 0o644)
LIVE = []
class Core:
    def __init__(s, core, mode, fw="nft", v4only=False, strict=False, root=False, extra={}):
        N[0] += 1; s.log = "%s/core-%03d.log" % (S, N[0]); open(s.log, "w").close(); os.chmod(s.log, 0o666); s.mode = mode
        conf(v4only, strict, extra); rule(mode in ("rule", "Arule", "recipe"), RECIPE if mode == "recipe" else ACTS)
        path = {"A": "/opt/A:", "Arule": "/opt/A:"}.get(mode, "") + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
        if mode == "B": path = "/opt/B"
        env = {"PATH": path, "ENABLE_DEPRECATED_LEGACY_DNS_SERVERS": "true"}
        if fw == "ipt": env["DISABLE_NFTABLES"] = "1"
        cmd = ["/opt/cores/" + core, "run", "-c", "/run/stand/c.json", "-D", "/tmp"]
        s.t = time.time(); LIVE[:] = [s]
        if root: s.pid = subprocess.Popen(cmd, env={**os.environ, **env}, stdin=subprocess.DEVNULL, stdout=open(s.log, "ab"), stderr=subprocess.STDOUT).pid
        else:
            k = socket.socket(socket.AF_UNIX); k.connect("/run/stand/s"); k.sendall(json.dumps({"cmd": cmd, "env": env, "log": s.log}).encode() + b"\n"); s.pid = int(k.makefile().readline())
        for _ in range(40):
            time.sleep(.25); t = open(s.log).read()
            if "sing-box started" in t or "FATAL" in t: break
        time.sleep(2.5); s.up = "sing-box started" in open(s.log).read()
        if not s.up: say("   CORE DID NOT START:", "|".join(re.findall(r".*(?:FATAL|ERROR|WARN).*", open(s.log).read()))[-400:])
    def stop(s, sig=signal.SIGTERM):
        t = time.time()
        try: os.kill(s.pid, sig)
        except OSError: pass
        for _ in range(60):
            if not os.path.exists("/proc/%d" % s.pid) or "State:\tZ" in open("/proc/%d/status" % s.pid).read(): break
            time.sleep(.25)
        try: os.waitpid(s.pid, os.WNOHANG)
        except OSError: pass
        time.sleep(1); return time.time() - t
def prompts(t):
    r = [l.split()[2].split(".")[-1] for l in open(S + "/agent.log") if " PROMPT " in l and float(l.split()[0]) >= t]; return "%d%s" % (len(r), (" (" + ",".join(r) + ")") if r else "")
def wire(q, off):
    time.sleep(.15); d = {}; f = open(S + "/tcpdump.log", errors="replace"); f.seek(off)
    for l in f:
        if " lo " in l: continue
        if q.lower() in l.lower():
            m = re.search(r" > (\S+?)\.(\d+|domain|mdns|hostmon|llmnr): ", l)
            if m and m.group(1) not in ("9.9.9.9", "9.9.9.8") and m.group(2) in ("53", "853", "5353", "5355"): k = m.group(1) + ":" + m.group(2); d[k] = d.get(k, 0) + 1
    return d
def mark(ans):
    m = re.findall(r"\b\d+\.\d+\.\d+\.\d+\b", ans)
    if not m: return "NONE(" + ans.replace("\n", "|")[-70:] + ")"
    ip = m[-1]; return "core" if ip == "10.77.77.77" else "fakeip" if ip.startswith("198.18.") else "OUTSIDE-" + ip if ip.startswith("10.99.") else ip
def q(core, label, cmd, name):
    time.sleep(.1); off = os.path.getsize(S + "/tcpdump.log"); t = time.time(); a = sh(cmd.replace("%s", name), 25); dt = time.time() - t; w = wire(name, off); seen = core and name.lower() in open(core.log, errors="replace").read().lower()
    say("   %-34s answer=%-26s core_saw=%-5s leak=%s %.1fs" % (label, mark(a), bool(seen), w or "-", dt)); return a
def u(p, d="ex.test"): N[0] += 1; return "%s%d-%d.%s" % (p, os.getpid(), N[0], d)
LLM = "resolvectl query -4 --protocol=llmnr %s"
GAI = "timeout 20 getent ahostsv4 %s | head -1"
def basic(c, tag="", server=None):
    q(c, tag + "app getaddrinfo", GAI, u("gai"))
    q(c, tag + "127.0.0.53 udp", "dig +time=5 +tries=1 +short @127.0.0.53 %s", u("stub"))
    if server:
        b = "-b fd00:50::2" if False else ""
        q(c, tag + "dig @link server udp", "dig +time=3 +tries=1 +short @" + server + " %s", u("dir"))
def site(c, tag=""): say("   %-34s %s" % (tag + "site by address", sh("curl -s -m 6 http://10.77.77.77/") or "FAIL"))
def full(c):
    site(c)
    basic(c, "", "192.168.50.1")
    q(c, "127.0.0.53 tcp", "dig +tcp +time=5 +tries=1 +short @127.0.0.53 %s", u("stubt"))
    q(c, "8.8.8.8 udp", "dig +time=3 +tries=1 +short @8.8.8.8 %s", u("gu"))
    q(c, "8.8.8.8 tcp", "dig +tcp +time=3 +tries=1 +short @8.8.8.8 %s", u("gt"))
    n = u("site", "fake.test"); q(c, "FakeIP name getaddrinfo", GAI, n); say("   %-34s %s" % ("FakeIP name curl", sh("curl -s -m 8 http://%s/" % n)))
    q(c, "corp name (other link)", GAI, u("srv", "corp.test"))
    q(c, "LLMNR one-label", LLM, u("llm", "x")[:-2]); q(c, "mDNS .local", "resolvectl query -4 %s", u("mdns", "local"))
def cleanup():
    for c in LIVE: c.stop()
    LIVE[:] = []
def links(): return sh("resolvectl status singtun0 2>&1 | sed -n '2,9p' | tr -s ' \\n' ' '")
def scenario(core, mode, kind, **kw):
    dot = {"dotyes": "yes", "dotopp": "opportunistic"}.get(kind, "no"); dns = kw.pop("dns", "lan4")
    say("== core=%s mode=%s %s dns=%s %s" % (core, mode, kind, dns, kw or "")); net(dns, dot)
    pre = u("cached"); prefake = u("cf", "fake.test")
    if kind == "full": q(None, "BEFORE START getaddrinfo", GAI, pre); q(None, "BEFORE START fake name", GAI, prefake)
    c = Core(core, mode, **kw); say("   prompts at start:", prompts(c.t)); say("   tun link:", links())
    if not c.up: c.stop(); return
    if kind == "full":
        q(c, "AFTER START name cached before", GAI, pre); full(c); say("   nss:", sh("grep ^hosts /etc/nsswitch.conf"))
        t = time.time(); stale = u("st"); q(c, "before net change", GAI, stale)
        sh("ip link set ext0 down"); time.sleep(1)
        sh("ip addr flush dev ext0; ip link set ext0 up; ip addr add 192.168.60.2/24 dev ext0; ip -6 addr add fd00:50::2/64 dev ext0 nodad; ip route replace default via 192.168.60.1; ip -6 route replace default via fd00:50::1; resolvectl dns ext0 192.168.60.1")
        time.sleep(5); say("   prompts at network change:", prompts(t)); basic(c, "after net change: ", "192.168.60.1"); q(c, "after net change: 8.8.8.8", "dig +time=3 +tries=1 +short @8.8.8.8 %s", u("gn"))
        k = u("keep"); kf = u("kf", "fake.test"); q(c, "before stop", GAI, k); q(c, "before stop fake", GAI, kf)
        t = time.time(); d = c.stop(); say("   prompts at stop: %s, stop took %.1fs" % (prompts(t), d))
        say("   left: nft=%r rules=%r" % (sh("nft list tables"), sh("ip rule | grep -vc 'lookup \\(local\\|main\\|default\\)'")))
        q(None, "AFTER STOP new name", GAI, u("as")); q(None, "AFTER STOP name cached by core", GAI, k); q(None, "AFTER STOP FakeIP name", GAI, kf); say("   AFTER STOP curl FakeIP name:", sh("curl -s -m 6 -o /dev/null -w '%%{http_code}' http://%s/" % kf))
    elif kind == "kill":
        kf = u("kk", "fake.test"); q(c, "before kill fake", GAI, kf); basic(c); c.stop(signal.SIGKILL)
        say("   left after SIGKILL: nft=%r rules=%r link=%s" % (sh("nft list tables"), sh("ip rule | grep -v 'lookup \\(local\\|main\\|default\\)' | tr '\\n' ';'"), sh("ip -br link show singtun0")))
        basic(None, "after SIGKILL: ", "192.168.50.1"); q(None, "after SIGKILL: FakeIP name", GAI, kf); site(None, "after SIGKILL: ")
        c = Core(core, mode, **kw); basic(c, "core started again: ", "192.168.50.1"); c.stop(); basic(None, "and stopped: ")
    else:
        site(c); basic(c, "", NET[dns].split()[0]); q(c, "8.8.8.8 udp", "dig +time=3 +tries=1 +short @8.8.8.8 %s", u("gu"))
        if dot != "no": t0 = time.time(); time.sleep(.5); q(c, "getaddrinfo again", GAI, u("g2")); say("   853 on the wire outside the tunnel:", sh("grep 'srv0.*\\.853: Flags .S.' %s/tcpdump.log | wc -l" % S), "| via core:", sh("grep -c ':853' %s" % c.log), "| resolved journal:", sh("journalctl -u systemd-resolved -n 3 --no-pager -o cat | tr '\\n' '|'"))
        t = time.time(); c.stop(); say("   prompts at stop:", prompts(t))
    for l in re.findall(r".*(?:WARN|ERROR|systemd-resolved).*", re.sub(r"\x1b\[[0-9;]*m", "", open(c.log).read()).replace("NOERROR", "NOERR"))[:6]: say("   log:", l[:220])
os.makedirs("/run/stand", exist_ok=True); shutil.chown("/run/stand", "joe"); os.makedirs("/etc/systemd/resolved.conf.d", exist_ok=True)
for f in ("agent.log", "quiet.log"): open(S + "/" + f, "a").close(); os.chmod(S + "/" + f, 0o666)
os.chmod(S, 0o777); shutil.copytree(S + "/cores", "/opt/cores")
for f in glob.glob("/opt/cores/*"): os.chmod(f, 0o755); say(f, sh("setcap cap_net_admin,cap_net_bind_service=+ep " + f), sh(f + " version | head -1"))
os.makedirs("/opt/A"); shutil.copy(S + "/resolvectl-quiet.py", "/opt/A/resolvectl"); os.chmod("/opt/A/resolvectl", 0o755)
os.makedirs("/opt/B"); [os.symlink(shutil.which(x), "/opt/B/" + x) for x in ("ip", "iptables", "ip6tables", "nft") if shutil.which(x)]
net(); sh("systemctl start stand-session"); time.sleep(3); say(sh("cat /etc/os-release | head -1"), sh("resolvectl --version | head -1"), sh("uname -r"), sh("pkaction --version"), "js rules:", HAVE_JS)
say("session:", sh("cat %s/agent.log" % S), sh("systemctl is-active stand-session"), sh("journalctl -u stand-session --no-pager -n 5 -o cat"))
say("resolvectl help no-ask-password:", sh("resolvectl --help | grep -i -c ask-password"), "| flag accepted:", sh("resolvectl --no-ask-password status ext0 | head -1"), "| busctl:", sh("busctl --help | grep -c allow-interactive"))
say("actions:", sh("pkaction | grep resolve1 | tr '\\n' ' '"))
q(None, "NO CORE getaddrinfo", GAI, u("nc")); q(None, "NO CORE llmnr", LLM, u("llm", "x")[:-2]); q(None, "NO CORE mdns", "resolvectl query -4 %s", u("mdns", "local")); q(None, "NO CORE corp", GAI, u("s", "corp.test"))
for d in NET: net(d); q(None, "NO CORE dns=" + d, GAI, u("nc"))
for d in ("yes", "opportunistic"):
    net("isp4", d); [q(None, "NO CORE DoT=%s getaddrinfo %d" % (d, i), GAI, u("nd")) for i in (1, 2, 3)]
import plan
plan.go(scenario, sorted(os.path.basename(x) for x in glob.glob("/opt/cores/*")), say, cleanup)
say("quiet log:", sh("sort %s/quiet.log | uniq -c | sort -rn | head -40" % S)); say("DONE")
