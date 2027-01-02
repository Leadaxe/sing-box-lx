import traceback
def go(scenario, cores, say, cleanup):
    def s(*a, **k):
        try: scenario(*a, **k)
        except Exception: say("   STAND ERROR", traceback.format_exc())
        finally: cleanup()
    for core in cores:
        fix = core.startswith("fix")
        for mode in ("rule", "refuse", "recipe") if fix else ("rule", "refuse", "B"): s(core, mode, "full")
        for mode in ("refuse", "rule"):
            for dns in ("isp4", "lan6", "isp6", "ll6", "isp4+ll6", "ll6+isp4"): s(core, mode, "dns", dns=dns)
            for d in ("dotyes", "dotopp"): s(core, mode, d, dns="isp4")
            for dns in ("isp4", "isp6"): s(core, mode, "v4only-tun", dns=dns, v4only=True)
            s(core, mode, "v4only-tun", dns="isp6", v4only=True, strict=True)
            s(core, mode, "kill")
        if fix: s(core, "recipe", "dotyes", dns="isp4")
        s(core, "refuse", "iptables", fw="ipt"); s(core, "refuse", "iptables-root", fw="ipt", root=True)
        s(core, "refuse", "root", root=True)
