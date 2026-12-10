# SPEC: 052 — NETSTACK_CONNECT_DEADLINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug-class) — upstream fragility (netstack dials without a fuse), fixed on our side |
| Status | C (complete) — the fix is in the tree, the unit test + stand verification passed (the stand on the 1.14 line); on `lx-1.15` OpenVPN and OpenConnect are not covered, see Design |
| Branch | `lx` |
| Base | `afedb23aa` (v1.14.0-lx.20) |
| Related | The field dump of 2026-08-06 (CPH2411): 16 dials parked in `DialTCPWithBind` on one WARP endpoint; research of the nature — [RESEARCH.md](RESEARCH.md) |

**Touches:** the HOTFIXES register (a new row). The promises of other features are not touched; for SPEC 020/041/050 the compatibility is analyzed below.

## Why

**TCP dials through an endpoint's own network stack are the only class of dial
paths in the core without a timeout.** On the 1.15 line every such stack is the
sing-tun `tun.Go` stack (upstream removed gVisor). The paths: the WG/AWG endpoint
(`transport/wireguard/device_stack.go`), the shared stack device of
`transport/device/stack.go` (openvpn, openconnect, and our `masque` outbound
through `protocol/masque/device_lx.go`) and tailscale
(`protocol/tailscale/endpoint.go`); all of them end in `DialTCP` of the stack.
`C.TCPConnectTimeout` (5s) lives in exactly one place — in the system
`net.Dialer`; the stack paths bypass it structurally, and no layer above
(route, groups, detour, the tun inbound) sets a deadline on the ctx of the user
dial. The only boundary is the stack's own SYN schedule. In sing-tun it is the
first retransmit after 1s, doubling, 6 attempts
(`goSynRetransmit`/`goSynAttempts` in `submodules/sing-tun/stack_go_dial.go`):
1+2+4+8+16+32 = **~63 seconds** by the constants, not measured on a stand. On the
1.14 line the gVisor backoff gave **~127 seconds** (stand: `2m7.065s`); the
history is in [HISTORY.md](HISTORY.md).

The outcome for the user: any silent black hole (Wi-Fi cut UDP to WARP, a dead
node, a sleeping radio) turns into "everything silently hangs" — every dial
costs a minute or more without an error, the group has nothing to react to,
applications retry into the same dead node on their own timeouts. Domains are
worse: `DialSerial` over addresses — up to N times that. This is an inherited upstream design
(the file is byte for byte), not an lx regression; QUIC outbounds are saved by
accident (quic-go has its own 5s default).

## Design

One one-shot connect deadline **C.TCPTimeout (15s)** at the leaf seam — the TCP
branch of `stackDevice.DialContext` in
[transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go),
right before `w.stack.DialTCP`:

```go
connectCtx, cancel := connectContextLx(ctx) // lx: SPEC 052 — bound the connect phase
defer cancel()
```

The logic and rationale are in the lx file
[transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go)
(`connectContextLx`); in the upstream file it is an insertion of 2 lines (a loud
conflict on a merge instead of a silent gluing, the lesson of SPEC 051).

Two more paths carry the same one-shot seam inline
(`context.WithTimeout(ctx, C.TCPTimeout)` + `defer cancel()`, TCP only): the
`masque` outbound — `tunnelDevice.DialContext` in
[protocol/masque/device_lx.go](../../../protocol/masque/device_lx.go), a wrapper
over the shared `transport/device` stack device; tailscale — the TCP branch
before `t.stack.DialTCP` in
[protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go)
(marker `// lx: SPEC 052`). At each site the ctx is used only by the dial call
itself (the sing-tun `GoConn` does not hold it: `DialTCP` uses it only in
`awaitHandshake`), the S1 safety is identical to the main seam.

**Not covered on the 1.15 line: openvpn and openconnect.** On 1.14 they had the
seam inline in their own stack files; upstream 1.15 deleted those files, and
in the default stack mode (`system` off) both endpoints now dial through
`stackDevice.DialContext` of
[transport/device/stack.go](../../../transport/device/stack.go), which passes
the caller's ctx to `d.stack.DialTCP` without a deadline. The
`context.WithTimeout(ctx, C.TCPTimeout)` in their `waitReady` bounds only the
wait for the endpoint to become ready, it does not reach the dial. A TCP dial
through them is bounded only by the stack's SYN schedule (~63s). The migration
plan ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md) §3) required the meaning
to be carried over to the new stack; for these two it was not. The same
unbounded path is taken by stack paths that are new in 1.15 and never had the
seam: the upstream MASQUE endpoints (`protocol/masque/client.go`,
`protocol/masque/server.go`, raw `device.New`) and the tailcat outbound
(`protocol/tailscale/tailcat_outbound.go`, bare ctx into `DialTCP`).

The decisions, each an answer to a verified trap (the register S1–S6 in
[RESEARCH.md](RESEARCH.md)):

- **15s = the probe budget, not 5s** (S5, S3). The group health check dials with
  `C.TCPTimeout`; a user deadline below the probe one opens a fork: a
  slow-but-alive node passes the probes while all user dials through it fail — a
  permanent outage where today it is "slow, but works". A shared constant keeps
  the budgets tied. The measured legitimate ceiling is cold L3
  (teardown→rebuild+handshake+SYN) **4.8s at RTT≈0**, in the field with one lost
  initiation (+5s retry) — 8–10s; double tunnels (vless-over-WARP) are in the
  same range. 5s would cut our own wake-ups, 15s covers them with a margin.
- **The leaf select is the only safe seam** (S1). The deadline is bound to the
  connect phase through `defer cancel()` and physically cannot outlive it in the
  returned conn. A ctx deadline at any layer above outlives the setup and kills
  long-lived streams — the SPEC 050 class (XHTTP binds the stream-one request to
  the dial ctx).
- **A per-address budget — for free.** A deadline on every connect ⇒ in a
  `DialSerial` chain each address gets its own budget; a dead first AAAA does not
  eat the budget of the live A fallback.
- **We do not touch UDP.** A netstack UDP "dial" is local (it does not wait for
  the network) — there is nothing to hang on; the deadness is visible only to
  the protocol above (QUIC/DNS carry their own timers); with no connect phase any
  deadline would become the session deadline and cut healthy long-lived streams.
- **An earlier parent deadline wins** (`context.WithTimeout` does not extend).
  Expiry yields `context.DeadlineExceeded` — distinguishable by the caller from
  the `context.Canceled` of a cancellation, groundwork for error classification.

### What we deliberately do NOT do here

The group's reaction to errors (reselection away from a dead node) is **separate
work**: it has the traps S2 (an unclassified error → ping-pong + Interrupt of all
connections) and S6 (reacting by probing → a wake storm of sleeping endpoints,
breaks SPEC 020), plus an overlap with the LxBox §308 auto-rescue. The owner's
directive for it: temporary deltas on the demand path, no ticking timers. This
SPEC only guarantees that the error appears within 15s — the reactions have
something to work with.

## Verification

- **Unit test** ([connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go)):
  `TestConnectContextLx_budget` pins the budget ≈ `C.TCPTimeout` and the
  impossibility of extending an earlier parent. The blackhole test (SYN into
  nowhere, cut by ctx) ran on a gVisor channel endpoint and left with gVisor —
  see [HISTORY.md](HISTORY.md); on the 1.15 line there is no blackhole test, and
  the inline seams in masque and tailscale have no test of their own.
- **Stand** (on the 1.14 line, gVisor stack; a desktop binary + a local WG peer, the method in RESEARCH.md):
  a blackhole dial (peer → TEST-NET-1) — it was `2m7.065s`, now **`15.050s`**;
  a control after the fix without regressions: warm dials 0.007–0.05s, wake from
  idle-suspend works (`lx idle: wake by=dial`, dial 0.017s). The pre-fix baseline
  durations (warm 0.19–0.55s, cold L2/L3) are in RESEARCH.md §E2.
- **A budget clarification** (adversarial check): the SPEC 020 cold wake
  (rebuild/Resume in `resumeOnDial`) runs BEFORE the leaf dial and is NOT part of
  the 15s budget — the budget covers only handshake+SYN, so the margin is even
  more conservative than stated. urltest probes: the outer probe deadline (the
  same `C.TCPTimeout`, but armed earlier) always fires first or at the same time
  — there is no double cancellation, the probe behavior is unchanged.

## Files

- [transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go) — logic + rationale (lx-owned)
- [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go) — the 2-line seam (an upstream file)
- [transport/wireguard/connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go) — the budget test
- [protocol/masque/device_lx.go](../../../protocol/masque/device_lx.go) (lx file), [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go) (upstream file, marker `// lx: SPEC 052`) — the same seam inline
- [transport/wireguard/client_bind.go](../../../transport/wireguard/client_bind.go) — not a call site: the [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) detour-dial timeout takes the same `C.TCPTimeout` budget and refers here
