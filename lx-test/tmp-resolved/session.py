# Runs in the login session of the ordinary user: an authentication agent that
# counts the password prompts and a launcher of the core.
import json, os, socket, subprocess, sys, threading, time
from gi.repository import Gio, GLib
LOG = "/share/agent.log"
XML = """<node><interface name="org.freedesktop.PolicyKit1.AuthenticationAgent">
<method name="BeginAuthentication"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="a{ss}" direction="in"/><arg type="s" direction="in"/><arg type="a(sa{sv})" direction="in"/></method>
<method name="CancelAuthentication"><arg type="s" direction="in"/></method></interface></node>"""
bus = Gio.bus_get_sync(Gio.BusType.SYSTEM)
def call(conn, sender, path, iface, method, params, inv):
    if method == "BeginAuthentication":
        with open(LOG, "a") as f: f.write("%f PROMPT %s\n" % (time.time(), params.unpack()[0]))
        inv.return_dbus_error("org.freedesktop.PolicyKit1.Error.Cancelled", "dismissed")
    else: inv.return_value(None)
bus.register_object("/stand/agent", Gio.DBusNodeInfo.new_for_xml(XML).interfaces[0], call, None, None)
sid = os.environ.get("XDG_SESSION_ID", "")
subj = ("unix-session", {"session-id": GLib.Variant("s", sid)})
bus.call_sync("org.freedesktop.PolicyKit1", "/org/freedesktop/PolicyKit1/Authority", "org.freedesktop.PolicyKit1.Authority",
    "RegisterAuthenticationAgent", GLib.Variant("((sa{sv})ss)", (subj, "C", "/stand/agent")), None, 0, -1, None)
def serve():
    try: os.unlink("/run/stand/s")
    except OSError: pass
    s = socket.socket(socket.AF_UNIX); s.bind("/run/stand/s"); s.listen(8)
    while True:
        c, _ = s.accept(); r = json.loads(c.makefile().readline())
        p = subprocess.Popen(r["cmd"], env={**os.environ, **r["env"]}, stdin=subprocess.DEVNULL, stdout=open(r["log"], "ab"), stderr=subprocess.STDOUT)
        threading.Thread(target=p.wait, daemon=True).start()
        c.sendall(b"%d\n" % p.pid); c.close()
threading.Thread(target=serve, daemon=True).start()
open("/share/agent.log", "a").write("%f session %s registered\n" % (time.time(), sid))
GLib.MainLoop().run()
