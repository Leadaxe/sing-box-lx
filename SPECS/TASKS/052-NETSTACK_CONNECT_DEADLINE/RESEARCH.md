# RESEARCH — the nature of the "silent hang" (netstack dials, urltest stickiness, a process freeze)

> 🌐 Русская версия: **[RESEARCH.ru.md](RESEARCH.ru.md)**.

Research of 2026-08-06: 7 agents with line-by-line citations (5 fact gatherers +
2 adversarial critics) + stand measurements. The trigger is a field goroutine
dump (CPH2411): 16 dials parked in `DialTCPWithBind` on one WARP endpoint with
the complaint "on Wi-Fi everything hangs, on LTE it works". The complaint itself
was resolved by a vendor setting ("suspend cached apps", the process was frozen
by the system), but the dump revealed a class of behavior worth understanding
in full.

## Three mechanisms (all upstream design, not lx regressions)

### 1. A netstack dial without a fuse: a silent ~127 seconds

The full anatomy of dial timeouts (verified end-to-end):

| Path | Effective connect timeout |
|---|---|
| direct / the system leaf of any proxy chain | 5s (`C.TCPConnectTimeout` in `net.Dialer`) |
| a proxy chain (vless→detour→…) | 5s only on the leaf; the hops themselves — nothing |
| **TCP through WG/AWG netstack (an IP destination)** | **nowhere → ~127s of gVisor SYN backoff** |
| **the same, a domain** | **DialSerial over addresses → up to N×127s** |
| **TCP through the netstack of openvpn / openconnect / tailscale** | **the same class — the submodule `gonet.DialTCPWithBind`, no deadline** (found by an adversarial check of the diff, closed by the same seam) |
| tuic / hysteria2 | ~5s (quic-go's own default, not a merit of sing-box) |
| urltest health probe | 15s (`C.TCPTimeout`) |

127s = 1+2+4+8+16+32+64 (InitialRTO=1s, doubling up to MaxRTO=120s,
DefaultSynRetries=6). `TCPSynRetriesOption` in our gVisor pin is a dead knob:
it is stored/validated but is not read anywhere ⇒ the only lever is a ctx
deadline. The file `device_stack_gonet.go` matches upstream byte for byte;
upstream knows about the class (2023: keepalive for established on this path),
and left connect unlimited. Caveats: 127s is for a SILENT hole (RST/ICMP break
it earlier); applications more often see their own timeout earlier (sing-tun
does not SYN-ACK the inbound until the outgoing dial succeeds — gLazyConn),
after which they retry into the same node; abandoned dials are cancelled by
nobody, each one holds a forwarder slot (cap 1024).

### 2. urltest stickiness is a deliberate upstream design

There is no reaction to a dial error in upstream either: only
`DeleteURLTestHistory` in least_test (zero routing effect), and in round_robin
— deliberately nothing. The comment in the code says it directly: "the cause of
the error is unknown — a dead node vs a dead destination vs the local network".
Reselection happens exclusively in the tail of a probe run (a 3 min timer /
InterfaceUpdated / a manual RPC); `Touch()` on every dial only starts the
ticker. passive_check ([SPEC 019](../019-URLTEST/SPEC.md)) is age-based: the node died → the signal goes
stale within ≤interval → probes resume; but in the window before that every
user dial hangs by mechanism No. 1. The scenario "dials stop SUCCEEDING" from
[SPEC 019](../019-URLTEST/SPEC.md) implies errors that mechanism No. 1 does not deliver.

### 3. A process freeze: the core does not know about it

The whole pause/wake machinery is cooperative (Pause/Wake is called by the
application; the vendor freezer calls nothing). There is no detection of a time
gap anywhere (core, wireguard-go, sing-tun, gVisor). Recovery after thawing is
emergent, demand-driven, and it WORKS (measurement E3 below): a WG re-handshake
on the first packet, gVisor retransmits at once, [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) finishes it off in
15–90s, `RebindStaleEndpoints` — on USER_PRESENT. ⚠️ An unverified assumption:
the calculation is correct for the freezer class (the monotonic clock runs);
with SoC suspend (doze) `CLOCK_MONOTONIC` on Android STOPS — "timers will fire
on thawing" is not proven, and the SIGSTOP stand does not imitate it
(needs-device). A finding on the side: a split-clock desync in [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) —
`sessionProvablyDead` measures with wall time (`time.Unix` strips monotonic),
the send path with monotonic (`time.Since(keypair.created)`); after doze the
predicates diverge, the consequences are not analyzed (desk work, open).

## The register of naive-fix traps (S1–S6, each with a code-verified cause)

- **S1 (the worst):** a ctx deadline that outlives connect kills live
  connections — XHTTP binds the stream-one request to the dial ctx
  (`request.WithContext`), route wraps UDP sessions into ctx loops. The [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)
  class, we have stepped on it already. There is exactly one safe seam: the leaf
  select `DialTCPWithBind` + `defer cancel()`.
- **S2:** reselection on an unclassified error: an RST from a dead SITE through
  a live node is indistinguishable from a dead node → ping-pong between nodes +
  `interruptGroup.Interrupt` of all connections on every move.
- **S3:** a fixed 5s < legitimate cold dials: a lost first WG initiation is
  retried after RekeyTimeout=5s (success at ~6s), an L3 rebuild of 0.5–1s + peer
  DNS + handshake, radio RRC ramp-up of 0.5–2s, double tunnels (two handshakes)
  — legitimately 8–10s+.
- **S4:** the queue on `resumeMu` burns budgets: parallel dials of a burst are
  serialized behind one rebuild, their clocks tick in the queue.
- **S5:** the asymmetry probe(15s)/dial(<15s): a node with a connect of 6–8s
  passes the probes and keeps its history, while 100% of user dials fail — a
  permanent outage.
- **S6:** reacting to an error by probing = a wake storm: a forced run wakes all
  sleeping endpoints (probe → resumeOnDial → Up/rebuild), breaking the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)
  savings.

## Stand measurements (2026-08-06, a desktop binary + a local WG peer, RTT≈0)

Method: two sing-box instances on a Mac (the client is a mixed inbound → a WG
endpoint; the server is a WG endpoint in listen mode → direct), python
http.server as the destination; blackhole = a peer on TEST-NET-1.

| Experiment | Result |
|---|---|
| E1: a dial into the blackhole | `real 2m7.065s` — the predicted 127s to the second; the error at the end IS there (`operation timed out`, an ERROR log); the [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) self-heal rebinds (trigger=early), but is powerless against a hole |
| E2: dial durations | warm 0.19–0.55s; cold L2 (suspend→Resume) 0.35–1.95s; **cold L3 (teardown→rebuild) 2.48–4.82s at RTT≈0** |
| E3: SIGSTOP 200s (>RejectAfterTime) → CONT | recovery **2.4s** on the first dial — there is no permanent hang; thawing artifacts (cosmetic): the idle tick sees a delta of 3m24s and suspends under an incoming dial (a flap suspend→wake, +1 handshake); a burst of buffered initiations → a series of ERROR "handshake initiation must be consumed first" |
| E1 repeat with the SPEC 052 fix | ~15s to the error (see SPEC.md §Verification) |

## Open questions

- [needs-device] Behavior under doze+SoC suspend (the monotonic clock stands) —
  the SIGSTOP stand does not cover it; a real device with a 10-minute freeze
  with the screen off is needed.
- [desk] The split-clock desync of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (wall vs monotonic predicates) —
  trace it through the timeline of a 10-minute suspend.
- [needs-device] Field tails of E2 (real RTT/radio) — control of the 15s budget.
- [a separate spec] The group's reaction to errors: deltas on the demand path
  (the owner's directive), error classification (DeadlineExceeded ≠ Canceled ≠
  RST), hysteresis against S2, a non-probing reaction against S6, boundaries
  with LxBox §308. ⚠️ Do NOT take the number 034 for it (taken and freed in the
  DNS context).
