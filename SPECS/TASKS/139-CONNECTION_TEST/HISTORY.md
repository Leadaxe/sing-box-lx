# HISTORY — SPEC 139: connection test

> 🌐 Русская версия: **[HISTORY.ru.md](HISTORY.ru.md)**.

How [SPEC 139](SPEC.md) changed and what was rejected. The current state is
in SPEC.md.

## 2026-12-26 — the root cause and the failed HTTPS query

**Before.** The root was the failure that finished first, so a rejected HTTPS
query, or NXDOMAIN on it, was named the cause although A gave an address and it
was the server that refused the connection.

**Now.** With an address from any query the failures of the other `app_dns`
queries are not the cause (§5.2). With `connectIP` none of them is.

## 2026-12-26 — MatchRoute: which rule applies

**Before.** The rule for a site was shown only by a connection test with
`DEPTH_ROUTE`: a stream of stages, without the rule set that matched.

**Now (the owner, 2026-12-26).** A unary call `MatchRoute` (§3.7) answers with
the rule, the set in it, the other sets that hold the site, and the node. Every
value the rules take from the connection can be given. The CLI command was
rejected by the owner the same day: the call is for the clients of the daemon
and for Android.

**Rejected.** Going through `RouteConnectionEx`, as the connection test does:
`hijack-dns` would read the test bytes as a DNS query and wait. The call stops
at the rule instead.

## 2026-12-24 — the 1.15 line: WireGuard is `sing-wireguard`

**Before.** The outer UDP of a WG/AWG endpoint was dialed by `wireguard-go`, and
the domains of the peers were resolved at start.

**Now.** The link of `sing-wireguard` dials it, and a domain is resolved at the
start of a handshake. Both run on the endpoint's own context, so the stages of
the trace are the same (§7). The keys survive the idle sleep now, so after
`wake` the `wg_handshake` stage can be `existing`.

## 2026-12-01 — a manual group on the `outboundTag` path is unfolded to the node

**Before.** A connection test with the tag of a manual group wrote the
`dial` stage with the tag of the group itself and the type `selector`,
with no `group` stage: the client could not see which node the test went
through. The path through the router unfolded the selection. The defect
was found by the clients (L×Box 779, launcher SPEC 200).

**Now (owner, 2026-12-01).** Both paths write the same: a `group` for each
manual group of the chain, `dial` with the final node and `via_group` (§4,
criterion 22). The connection is still opened through the group itself.

## 2026-12-01 — the network quality test goes through the router

**Before.** §3.5 left `StartNetworkQualityTest` with the upstream meaning
of the empty tag and recorded it as an open question: every connection of
the test opened on `route.final`, the router was not called. The code is
upstream, the fork did not touch it.

**Why it changed.** The same argument as for STUN: an empty tag must not
mean two things in one core. The owner asked for an interface for this
test in L×Box and the launcher, and its "routing rules" item has to show
the path of real traffic.

**Decision (owner, 2026-12-01).** An empty tag goes through the router
(§3.6). The test has no stages; one quality test through the router runs
at a time (owner, 2026-12-01).

**Accepted limitation (owner, 2026-12-01).** RPM through the router is
21–38 % lower than with a tag (§3.6, Accuracy) and stays that way: an
application behind the TUN gets its TCP connection at once as well, and
the node setup lands in its TLS time. The two RPM values are not compared
with each other.

**Rejected.**
- Stages in this test (of the first connection to each destination, or
  of all): there are dozens of connections, their path is almost always
  the same, and stages would cost new protocol fields, a second libbox
  method and a repeat of the upstream test call in the lx file. The path
  to the test host is shown by `StartConnectionTest`.
- Taking the test out of the slot limit: the test is real load on a node,
  several quality tests at once would distort each other.
- HTTP/3 through the packet pipe of §3.5 as it is: the pipe drops packets
  when full, the speed would be understated. Until the pipe is reworked,
  `http3` with an empty tag returns an error.
- A silent fallback of `http3` with an empty tag to `route.final`: it
  would bring back the same bypass of the rules.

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

## `proxy_header` lost when the exchange outruns the stage emitter (2026-12-03)

**Symptom.** `TestStartConnectionTest_ProxyHeaderDepthGate_LX` failed once in
`lx-ci` with "no proxy_header under dial 1 in [dial first_byte http]" and
passed on a rerun of the same commit; locally 1 failure in 300 runs.

**Cause.** `proxy_header` is synthesized by the stage emitter goroutine when
it handles the end of the dial. The handler called `Finish` as soon as the
exchange was over. When the response arrived before the emitter reached the
end of the dial — a fast target, or a client that reads the stream slowly —
the synthesis ran after `Finish`, and a stage begun after `Finish` is a
no-op. The result and the other stages were right; the client just did not
get the `proxy_header` stage.

**Fix.** `lxtrace.Trace.Flush` waits until the emitter has handled every
queued snapshot, the ones its handler queued included; the handler calls it
before `Finish`, bounded by 2 s for a client that stopped reading.

**Checked.** `TestStartConnectionTest_ProxyHeaderWithSlowStream_LX`: a stream
whose `Send` takes 30 ms keeps the emitter behind. Without the `Flush` call
it fails with the message above on every run, with it it passes.

## The target's certificate is verified as by the core (2026-12-22)

**Before.** The HTTP client of the test used the system roots (on Android a
default store made per call) and the system clock. A target with a root
from the `certificate` section, or any https target on a router with a
wrong clock and `ntp` configured, ended with a `FAILED` `target_tls` as the
root cause, although the traffic went through. The same defect was fixed in
`GetURLViaOutbound` on 2026-12-21
([#96](https://github.com/Leadaxe/sing-box-lx/issues/96)), in a copy of the
same code.

**Now.** One constructor, `newProbeTransport`, serves both and takes the
roots and the clock from the core context.

**Checked.** `TestLxURLTestOutboundCertificate`, `TestLxProbeClock`: fail on
the previous code.

## A client that stops reading no longer keeps a test slot (2026-12-22)

**Before.** `Send` of a gRPC stream blocks once the client stops reading
and the flow-control window is full, and it unblocks only when the stream
ends. The handler waited for the stage emitter with no limit, so a stuck
client held one of the 4 slots until the core restarted; four of them made
every later test `busy`.

**Now.** The test runs beside the handler (`runGuardedStream`). When one
`Send` stays blocked for 30 s, the handler returns, gRPC ends the stream,
the test unwinds and frees its slot. A slow client that keeps reading is
not cut. In the same change the emitter no longer reads the target of the
test while the handler writes it (a data race without an effect on the
result).

**Checked.** `TestStalledClientFreesTheSlot_LX` for both tests: fails on
the previous code. The data race is fixed from reading the code: the race
detector did not catch it.

**The same day: the network quality test through the router.** It holds two
slots, its own and a common one, and sent its progress on the bare stream:
`Send` blocked at the first message, before the time limit of the test
started. It now runs on the same guarded stream. The guard also lets one
`Send` through at a time: the parallel mode of the test reported both
directions at once, which gRPC does not allow. Checked by the `network
quality` case of the same test.

## The `route` stage names the rule of a refusal and its place (2026-12-22)

**Before.** The router returns a `reject` before the route decision is
traced, so the stage said only `FAILED` "rejected": which rule refused was
not shown. For the same reason the `quic_rejected` finding of a `udp` test
could never appear. On a successful route `rule` was the description
without `route[i]`, and the non-final actions were not written at all.

**Now.** The router reports every match of a test connection to the trace
at the point where the match counters of
[SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) skip it, so
`route/route.go` did not change. `rule` is `route[i]` with the description
on both outcomes, `applied` lists the non-final actions. The index equals
`Rule.Index` of `GetRules`. `ip_rules_not_evaluated` takes the place of the
rule from the stage instead of guessing it by the description, which was
wrong with two rules alike.

**Checked.** `TestStartConnectionTest_RouteRule_LX`,
`TestStartConnectionTest_ViaRouter_Reject_LX`,
`TestStartSTUNTest_RejectRule_LX`: fail on the previous code.
