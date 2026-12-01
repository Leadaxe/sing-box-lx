# HISTORY — SPEC 139: connection test

> 🌐 Русская версия: **[HISTORY.ru.md](HISTORY.ru.md)**

How [SPEC 139](SPEC.md) changed and what was rejected. The current state is
in SPEC.md.

## 2026-12-01 — the STUN test goes through the router

**Before.** §7 left the NAT type to upstream `StartSTUNTest` as it was. With
an empty `outboundTag` that call opens its UDP socket on the default
outbound (`route.final`) and never calls the router: no sniffing, no rules
by domain or address. The code is upstream's (5aba37bd3, 3a5d65446); the
fork had not touched it.

**Why it changed.** In one core the empty tag meant two things: "as real
traffic goes" in `StartConnectionTest` and "`route.final` past the rules"
in `StartSTUNTest`. The launcher offers the empty tag as the default path
of its STUN test, and the user reads the result as the path of real
traffic. Field case, the owner's router, 2026-12-01: a request to
`stun.rtc.yandex.net` went to `proxy-out` → Tailscale, while the rules
send that domain direct.

**Decision (owner, 2026-12-01).** The empty tag of `StartSTUNTest` goes
through the router and streams the stages of the connection test; an
explicit tag works as before (§3.5).

**Rejected.**
- A separate request flag "by rules" with the empty tag left as upstream:
  the same insertion into the upstream function, one more field, and an
  already released launcher keeps the bug until its own release.
- A STUN mode of `StartConnectionTest` with upstream `StartSTUNTest`
  untouched: clients would have to move to another call, and the empty
  tag would still mean two things.
