import traceback
def go(scenario, cores, say):
    def s(*a, **k):
        try: scenario(*a, **k)
        except Exception: say("   STAND ERROR", traceback.format_exc())
    for core in cores:
        for mode in ("rule", "refuse", "A", "Arule", "B"): s(core, mode, "full")
        for mode in ("rule", "refuse", "A", "B"):
            for dns in ("isp4", "lan6", "isp6"): s(core, mode, "dns", dns=dns)
            for d in ("dotyes", "dotopp"): s(core, mode, d, dns="isp4")
            for strict in (False, True): s(core, mode, "v4only-tun", dns="isp6", v4only=True, strict=strict)
            s(core, mode, "kill")
        for mode in ("rule", "B"): s(core, mode, "iptables", fw="ipt"); s(core, mode, "iptables-root", fw="ipt", root=True)
