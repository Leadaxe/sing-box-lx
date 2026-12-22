# SPEC: 022 — LX_DEEP_AUDIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AUDITS](../../FEATURES/010-AUDITS/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (question/research) |
| Status | C (complete) — all actionable findings fixed; branch `lx-spec022-audit-fixes` |

**Remediation (2026-07-02, branch `lx-spec022-audit-fixes`).** Fixed and
verified (build with and without tags, `go vet -unsafeptr=false`, tests of the affected
packages, race tests for #2/#7): P0 #1 · P1 #2 · P2 #3, #4, #5, #6,
#7, #8, #22 · P3 #9, #10, #11, #13, #14, #15, #16, #20, #21, #23, #24, #25,
#26, #27. **#19** — the [SPEC 013](../013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) test is kept as the only coverage (upstream
ships none of its own), [SPEC 013](../013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) updated. Deliberately not touched (by the
fork's rules, see the recommendation below): #12 and #17 (sanctioned
trade-offs), #18 (tag gating would bloat the rebase of an upstream-derived
file). Result: 24 of 27 findings fixed, 3 skipped deliberately.

**Summary.** A full audit of all LX code of the fork (the delta over the upstream base
`b3c1634d` = `v1.14.0-alpha.35`) along ten axes: logic errors,
optimization points, dead code, outdated decisions, unextracted repetition,
layer violations, inaccuracies, redundant/wrong comments, documentation gaps,
impact on power consumption/stability.

**Method.** A multi-agent audit: the LX corpus (~70 files, ~14.5k added
lines) was split into 11 domains; each domain went through a deep audit (high-effort),
then each finding went through adversarial verification (a skeptic reads the real
code, tries to refute it, reconsiders severity). The top findings (high/medium)
were rechecked by hand against the primary source. The assessment was made through the principles
of `CONSTITUTION.md`: "thin diff > nice abstraction", build-tag isolation,
client-only — so proposals to "move into a common layer" were deliberately not counted
as defects if they widen the rebase conflict zone with upstream.

**Result.** 32 findings → verification → 27 confirmed (24 CONFIRMED, 3
PLAUSIBLE), 5 refuted. Of the 27: 1 high, 1 medium, 6 low,
19 nit. No findings of the critical level. `lx:` markers are balanced, gofmt
is clean, build-tag isolation is respected, the nodes that power consumption depends on
(idle-suspend loop, sticky balancer, dnstrack observable) are correct.

Below is the full register. `Verdict`: CONFIRMED (reproducible) / PLAUSIBLE
(factually correct, but a narrow/non-adversarial trigger). Severity is
after verification.

## Contents

- [Summary by severity](#summary-by-severity)
- [P0 — fix (affects stability in production)](#p0--fix-affects-stability-in-production)
- [P1 — fix (state correctness/safety)](#p1--fix-state-correctnesssafety)
- [P2 — low (narrow/cosmetic bugs, observability, documentation)](#p2--low-narrowcosmetic-bugs-observability-documentation)
- [P3 — nit (hygiene: comments, dead code, micro-optimizations, markers)](#p3--nit-hygiene-comments-dead-code-micro-optimizations-markers)
- [Refuted by verification (5 — not defects)](#refuted-by-verification-5--not-defects)
- [What the audit confirmed as healthy (baseline)](#what-the-audit-confirmed-as-healthy-baseline)
- [Prioritization recommendation](#prioritization-recommendation)

---

## Summary by severity

| Severity | Count | Findings |
|----------|--------|---------|
| **high** | 1 | #1 (masque h2 CONNECT hangs forever) |
| **medium** | 1 | #2 (idle-suspend resurrects a guard-suspended AWG) |
| **low** | 6 | #3 #4 #5 #6 #7 #8 |
| **nit** | 19 | #9 … #27 |

### By axis

logic — 4 (#1 #2 #6 #7) · inaccuracy — 6 (#3 #5 #8 #14 #16 #22) · documentation — 1
(#4) · comment — 8 (#9 #10 #13 #15 #21 #24 #25 #26) · dead code — 2 (#23
#27) · optimization — 3 (#12 #18 #20) · power/stability — 1 (#17) · layers — 1
(#11) · outdated — 1 (#19)

---

## P0 — fix (affects stability in production)

### #1 · HIGH · logic · `transport/masque/client_h2.go:158` · SPEC 021 (MASQUE)

**The h2 CONNECT read loop ignores ctx — it can wedge the whole outbound forever.**

`ConnectTunnelH2(ctx, …)` receives the dial ctx but uses it only for
`url.Parse`. Then `sendConnect()` spins `for { c.framer.ReadFrame() }`
(lines 158–192) on a "raw" TLS conn with no read deadline and no ctx
wiring. `connectH2` (`protocol/masque/outbound.go:365`) wires ctx only into
`tlsConn.HandshakeContext`; after the handshake the read blocks indefinitely.

- **Failure scenario:** an `network=h2` node behind a middlebox that terminates
  TCP+TLS but never returns the `:status` HEADERS (or a WARP stall). A dial with
  a deadline (a urltest probe or any `DialContext` with a timeout) expires, but
  the goroutine stays parked in `ReadFrame`. Tunnel setup is
  serialized under `o.runMu`; `Close()` (`outbound.go:477`) hangs on the same
  `runMu` → a wedged masque outbound can be neither reused nor
  torn down cleanly. The failure is permanent, not transient. (The "zombie conn"
  class from [SPEC 012](../012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md).)
- **Fix (thin, inside an LX file):** before the read loop in `ConnectTunnelH2`
  set a deadline from ctx — `if d, ok := ctx.Deadline(); ok {
  tlsConn.SetReadDeadline(d) }` (and clear it after success), or a watcher goroutine
  that closes `tlsConn` on `<-ctx.Done()`. Upstream is not touched.

---

## P1 — fix (state correctness/safety)

### #2 · MEDIUM · logic · `protocol/wireguard/endpoint.go:307` · SPEC 020

**An idle-suspended AWG endpoint can be resurrected by a dial after a guard-suspend —
this bypasses the protection against the AmneziaWG-over-WireGuard hang.**

Two coexisting features share the `started`/`idleAsleep` state. Idle-suspend
([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)) sets `idleAsleep=true, started=false`. The AWG guard
(`SuspendAmneziaWG`, line 247) sets `started=false`, without touching
`idleAsleep`, and relies on "`started==false` keeps the endpoint off
forever" (the reason: AWG-over-WG hangs the Android kernel). But
`resumeOnDial` (line 307) tells idle- from guard-suspend only by `idleAsleep`.

- **Failure scenario (AAR, both tags):** AWG endpoint E is unreachable+idle →
  idle-suspend (`idleAsleep=true`). Then the selector in E's detour chain
  switches to a WireGuard member → the guard calls `E.SuspendAmneziaWG()` (a CAS on
  `started` — a no-op, `idleAsleep` untouched). A dial arrives over a surviving
  path → `resumeOnDial` sees `idleAsleep==true` → `Resume()`, brings E up,
  returns `true` → an AWG-over-WG hang risk for the Android kernel — exactly what the
  guard is meant to exclude. The trigger is narrow (needs the order idle→guard + a surviving
  dial path), but not adversarial. Cf. [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md).
- **Fix:** make `SuspendAmneziaWG` the authoritative "stay-down" — let it
  also reset `idleAsleep=false` (then `resumeOnDial` takes the
  fast path `!idleAsleep` → returns `w.started.Load()==false`, does not resurrect).
  The edit is inside the already marked `// lx:begin awg` block.

---

## P2 — low (narrow/cosmetic bugs, observability, documentation)

### #3 · LOW · inaccuracy · `dns/client.go:396` · SPEC 018
A fresh (not stale) cache hit in `questionCache` (lines 383–400) returns the addresses
on line 399 without calling `logCachedResponse`/`emitQueryEvent` — only the
optimistic branch emits (line 394). The path is `Client.Lookup → lookupToExchange →
questionCache` (internal resolution of domains from `route.go:811`). [SPEC 018](../018-DNS_QUERY_STREAM/SPEC.md) requires
"every successful resolve (exchanged/cached/optimistic/refreshed) emits a
`DnsQueryEvent`". The profiler will not see these resolves (unlike the Exchange path,
where cached is emitted on line 204). **Fix:** add
`logCachedResponse(c.logger, ctx, transport, response, ttl)` to the fresh branch
before line 396 — entirely inside LX logic.

### #4 · LOW · documentation · `docs-lx/lx-config.md:370` · SPEC 009
The docs (`lx-config.md:370-371`, `lx-config.ru.md:365-367`) describe `ip=sip` as an
INVITE "with an SDP offer + `m=audio`". The generator `masqueSIPInviteCPS`
(`sip_invite_awg.go:98-115`) sends an INVITE with `Content-Type: application/sdp` +
`Content-Length: 0` and no body. Cf. [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (i2=100
Trying). **Fix:** rewrite the ip=sip item: i1 = a body-less INVITE
(`Content-Length: 0`), i2 = `100 Trying` of the same dialog; remove "SDP
offer"/`m=audio`. Docs only.

### #5 · LOW · inaccuracy · `protocol/group/urltest.go:163` · SPEC 019
`Pool()` (the source of the `GetPool` RPC) reads history by the wrong key:
`LoadURLTestHistory(tag)`, where `tag = detour.Tag()` (from `poolTags()`), whereas
everywhere else in the balancer history is stored/read by `RealTag(detour)` (`testNodes`
line 523; `seedPool`/`rebuildPool`/`Select` lines 415/717/769). For a nested
group in `outbounds` (selector/urltest) the slot will show `Delay=0` (a live node
as dead) in the UI. Routing/liveness/sticky are not affected (they resolve by
`detour.Tag()`). **Fix:** read by `RealTag` in `Pool()` too. Inside
`urltest.go`.

### #6 · LOW · logic · `transport/masque/connectip/connectip.go:425` · SPEC 021
The IPv4 checksum recomputation after the TTL decrement counts only the first 20 bytes
(`b[:ipv4.HeaderLen]`), and `checksum.go` covers a fixed 20. With IP options
(IHL>5) the checksum must cover the whole header → a bad sum → the peer drops the
packet. Inherited from upstream connect-ip-go. Extremely rare (stacks do not
emit options). **Fix (optional):** compute over `b[:IHL*4]`, or leave it with a
comment about the limitation.

### #7 · LOW · logic · `transport/v2rayxhttp/conn.go:141` · SPEC 002/011
`streamConn.Read` reads `c.reader` (line 141) without synchronization, while the
`setupReader` goroutine writes it (line 135) before `close(c.created)`. The fast path `if
c.reader == nil` bypasses the happens-before barrier `<-c.created`. By the Go memory
model this is a data race; `go test -race` will flag it. A practical failure is unlikely (reader
is written once, the usual outcome is to read a stale nil and correctly go to
`<-c.created`). **Fix:** remove the fast path, always block on
`<-c.created` (the fast path gives no gain — reader is bound late). Inside an
LX file.

### #8 · LOW · inaccuracy · `transport/wireguard/endpoint.go:117` · SPEC 003/005/008
`awgJunk := max(s3, s4)` for the MTU/junk overhead calculation, but in the vendored
amneziawg-go `s3 → cookie padding`, `s4 → transport padding` (`uapi.go:374/385`)
— s3 does not apply to transport/data packets. The comment (lines 114-116)
wrongly claims "s3/s4 prepend junk to every transport message". With an
atypical `s3>s4` (e.g. `s3=200, s4=0`) and no explicit `mtu` the code silently drops the MTU
to 1280 and emits a false warning against a budget cut by 200 bytes.
Canonically s3==s4, so the harm is narrow and safe. **Fix:** compute the overhead
from `s4` only; reword the comment/warning; correct
`lx-config.md:407`. Inside `// lx:begin awg`.

---

## P3 — nit (hygiene: comments, dead code, micro-optimizations, markers)

| # | Axis | File:line | Point | Fix |
|---|-----|----------|------|------|
| **9** | comment | `daemon/started_service_command_lx.go:139` | The `GetGroups` comment lies: "unary read convention, like GetRules" — but `GetRules` (lines 101–104) returns `os.ErrInvalid`, not `status.Error`. Different error conventions. | Remove "like GetRules", refer to `GetOutbounds`/`GetPool`. |
| **10** | comment | `daemon/started_service_command_lx.go:186` | "Only urltest groups in round_robin mode implement it" — inaccurate: `Pool()` is declared on `*group.URLTest` unconditionally; the assertion passes for any urltest group (least_test → `Pool()` returns nil). | "Every urltest group implements this; least_test returns nil → empty pool". |
| **11** | layers | `dns/client.go:262` | 5 calls of `log*Response` got a new positional argument `transport` (lines 200/204/262/394/525) without `// lx:` markers, although the neighboring `emitFailedQuery` ones are marked `// lx: SPEC 018`. A bare edit of an upstream file (§4). Nothing drops silently (the parameter is mandatory → the compiler catches it), but a rebase conflict will not show the origin. | Mark the changed lines inline `// lx: SPEC 018`. |
| **12** | optimization | `dns/client_log.go:40` | `answersFromMessage(response)` is built for every event when a subscriber is active, even if `includeAnswers=false` (the filter is on the server side). String allocations on every resolve. A sanctioned SPEC trade-off (several subscribers with different flags). | Keep; if desired — an aggregated counter of `includeAnswers` subscriptions. |
| **13** | comment | `option/route.go:31` | The closing marker `// lx:end` without a feature name — asymmetric to `// lx:begin idle-suspend` (line 24) and all other blocks. | `// lx:end idle-suspend`. |
| **14** | inaccuracy | `option/route.go:31` | (the same line) — the only bare `// lx:end` in the repo (46 others are named). Breaks the repo-wide named-marker convention (§4). | The same: `// lx:end idle-suspend`. |
| **15** | comment | `option/route.go:25` | A leftover placeholder `(XX)` in the doc comment of `LXIdleSuspend` — "idle threshold (XX) for [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)". | Remove `(XX)` or replace with the unit/default/reference. |
| **16** | inaccuracy | `option/v2ray_xhttp.go:130` | The `sc_stream_up_server_secs` comment: "Ignored by the client (it discards those bytes)" — there is no such logic: `splitConn.Read` (`conn.go:197`) passes the body to VLESS without filtering. False confidence that the client cleans keepalive padding. | "client sets no server keepalive; does not strip injected padding — verify against target". |
| **17** | power/stability | `protocol/group/urltest_balance_lx.go:146` | `setSlots` unconditionally calls `onChange()` (invalidating the reachability cache) on every health check, even if the pool composition did not change. Inert without `with_lx_idle_suspend`; under the tag — an extra reachability recompute. PLAUSIBLE. | Compare the new tag list with `slots` under the lock, call `onChange` only on a real change. |
| **18** | optimization | `protocol/wireguard/endpoint.go:307` | `resumeOnDial` does an unconditional atomic store `stampActivity()` on every dial, even in builds without `with_lx_idle_suspend` (the tick is gated, the stamp is not). Trivial overhead + dead work. PLAUSIBLE. A sanctioned minimal diff. | Do not introduce a fix (tag-gating 5 call sites would bloat the rebase zone of an upstream-derived file). |
| **19** | outdated | `route/rule/rule_item_package_name_regex_test.go:11` | [SPEC 013](../013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) backported `package_name_regex` onto the 1.13.13 base; the current base `v1.14.0-alpha.35` already carries the feature natively (`rule_item_package_name_regex.go` — unchanged upstream; `option/rule.go:94` — native). The test became an outdated artifact. Not a violation (isolated in its own `_test.go`). | Mark [SPEC 013](../013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) "superseded-by-upstream" or delete the test. Not urgent. |
| **20** | optimization | `transport/masque/connectip/connectip.go:355` | `ipVersion(data)` is computed twice in the `ContainsFunc` closure over `localRoutes` (per-route, per-packet), although the version is already known from the `switch` (line 315, `v`). | Capture `v` from the switch, use it in the closure. |
| **21** | comment | `transport/masque/connectip/icmp.go:45` | The magic `1232` (= `minMTU 1280 − 40 − 8`, RFC 4443) for truncating the IPv6 ICMP payload — with no explanation; the neighboring IPv4 branch uses the meaningful `ipv4.HeaderLen+8`. PLAUSIBLE. | Add a one-line comment `1232 = 1280−40−8 (RFC 4443)`. |
| **22** | inaccuracy | `transport/masque/masque.go:50` | Login-fail detection by exact string equality `err.Error() == "CRYPTO_ERROR 0x131 (remote): tls: access denied"`. A quic-go bump that changes the string format → the friendly hint about the TLS key/cert silently drops off (functionality intact). | `strings.Contains(err.Error(), "access denied")` (+ optionally `"0x131"`). Inside an LX file. |
| **23** | dead code | `transport/v2rayxhttp/client.go:64` | The field `Client.noGRPCHeader` (line 64) is filled from the option (line 172) but never read — the client emits no gRPC headers at all (`meta.go:347` sets only `Content-Type: application/octet-stream`), there is nothing to omit. The field is marked forward-compat, but sits in the main docs table, not in the "Accepted but IGNORED" bucket. | Remove the field+assignment; move `no_grpc_header` to the IGNORED block of `lx-config.md:252`. |
| **24** | comment | `transport/v2rayxhttp/meta.go:152` | A broken join of revisions: "…would create a cycle is not a concern here, but…". The meaning is distorted (there would be no import cycle; the real reason is testability). | Rewrite as one sentence about testability of `normalizeMeta` without the `option` package. |
| **25** | comment | `transport/v2rayxhttp/meta.go:289` | The doc comment of `applyMeta` promises "returns the possibly-updated URL path", but the function returns nothing (the path is written to `request.URL.Path`, line 324). A leftover of the former API. | Remove the phrase about returning the path. |
| **26** | comment | `transport/wireguard/device_awg.go:19` | The format example in the doc block breaks off at `…s1=<n>\ns2=<n>…` — s3/s4 are missing, although the body emits them (lines 97-98). | Append `\ns3=<n>\ns4=<n>` after s2. |
| **27** | dead code | `transport/wireguard/stun_request_awg.go:77` | `ufrag := make([]byte, 9)` is filled with 9 crypto/rand bytes, but `stunICEUsername` reads only `seed[0..7]` — byte 8 is not read (a safe over-allocation, not an off-by-one). | `make([]byte, 8)`. |

---

## Refuted by verification (5 — not defects)

Recorded so they are not rediscovered:

| File:line | Claimed | Why REFUTED |
|----------|----------|----------------|
| `connectip.go:309` | the inbound allow-list differs between h3/h2 | `localRoutes` is written in exactly one place (`AdvertiseRoute`, line 145), called only from `advertiseDefaultRoute` — the divergence is unreachable. |
| `client_h2.go:356` | `receiveDatagram` reslice without reclaim → backing array grows ∝ throughput | Wrong Go semantics: `append` on a forward-sliced slice reallocates when cap is exhausted; there is no monotonic growth. |
| `conn.go:257` | concurrent `Write` delivers POSTs with seq out of order | Order is guaranteed by construction (seq is assigned under the same lock as the send). |
| `connectip.go:257` | a write error does not cancel the read → `readFromStream` sticks | The closing mechanism (CancelRead+Close in `Close()`) unblocks the read; the scenario does not reproduce. |
| `dnstrack/manager.go:139` | the subscriber counter is decremented unconditionally, the increment is under `err==nil` | The only caller uses the canonical pattern `if err != nil { return }` before `defer UnSubscribe` — a desync is unreachable. |

---

## What the audit confirmed as healthy (baseline)

An independent check (outside the agents) + verification confirmed:
`gofmt -l` is clean on all LX files · the `// lx:begin/end` markers are balanced
in all upstream files (the only asymmetry is #13/#14, cosmetic) · build-tag
isolation is respected (`with_xhttp`/`with_awg`/`with_lx_command`/`with_lx_idle_suspend`/`with_utls`) ·
the proto seam §3.6 is behind markers · LX `panic()` only in the AWG generators and defensible
(a `crypto/rand` failure/invariants, mirror stdlib/qtls) · the idle-suspend loop
is power-careful (gate behind the tag+`idleSuspend>0`, floor 5s, cache lookup) ·
sticky balancer: lock discipline is correct (`resolve`/`onChange` outside the lock) ·
dnstrack: the upstream observable pattern, an atomic subscriber gate, drop-oldest,
no goroutine/channel leaks.

---

## Prioritization recommendation

1. **#1** (P0) — the only finding with a production impact (a permanent hang of the
   masque outbound). Land before the next rc.
2. **#2** (P1) — a narrow trigger, but the consequence = an Android kernel hang; the fix is
   trivial (1 line in `SuspendAmneziaWG`).
3. **#3–#8** (P2) — when possible; #4 (sip docs) and #8 (docs+logic s3/s4) are the most
   visible to the user.
4. **#9–#27** (P3) — hygiene; collect into one "lx(audit): docs/comment/dead-code
   cleanup" commit. Exceptions: **#18** — do not touch (it would bloat the rebase);
   #12/#17 — keep (sanctioned trade-offs). **#13/#14** —
   mandatory (marker convention §4, cheap).
