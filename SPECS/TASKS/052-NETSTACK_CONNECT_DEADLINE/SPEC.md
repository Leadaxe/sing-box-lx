# SPEC: 052 — NETSTACK_CONNECT_DEADLINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug-class) — upstream fragility (netstack dials without a fuse), fixed on our side |
| Status | C (complete) — the fix is in the tree, the unit tests (budget, blackhole dial through the shared stack device) + stand verification passed (the stand on the 1.14 line) |
| Branch | `lx` |
| Base | `afedb23aa` (v1.14.0-lx.20) |
| Related | The field dump of 2026-08-06 (CPH2411): 16 dials parked in `DialTCPWithBind` on one WARP endpoint; research — [RESEARCH.md](RESEARCH.md) |

**Touches:** the HOTFIXES register (a new row). The promises of other features are not touched; for [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)/[050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) the compatibility is analyzed below.

## Why

Before this task TCP dials through an endpoint's own network stack were the only class of dial
paths in the core without a timeout. On the 1.15 line every such stack is the
sing-tun `tun.Go` stack (upstream removed gVisor). The paths: the WG/AWG endpoint
(`transport/wireguard/device_stack.go`), the shared stack device of
`transport/device/stack.go` (openvpn, openconnect, the MASQUE endpoints),
tailscale (`protocol/tailscale/endpoint.go`) and the tailcat outbound
(`protocol/tailscale/tailcat_outbound.go`); all of them end in `DialTCP` of the
stack.
`C.TCPConnectTimeout` (5s) lives in one place — in the system
`net.Dialer`; the stack paths do not go through it, and no layer above
(route, groups, detour, the tun inbound) sets a deadline on the ctx of the user
dial. The only boundary is the stack's own SYN schedule. In sing-tun it is the
first retransmit after 1s, doubling, 6 attempts
(`goSynRetransmit`/`goSynAttempts` in `submodules/sing-tun/stack_go_dial.go`):
1+2+4+8+16+32 = **~63 seconds** by the constants, not measured on a stand. On the
1.14 line the gVisor backoff gave **~127 seconds** (stand: `2m7.065s`); the
history is in [HISTORY.md](HISTORY.md).

To the user a node that silently drops packets (Wi-Fi cuts UDP to WARP, the node
is dead, the radio is asleep) looks like a hang: every dial lasts a minute or more without an
error, the group has nothing to react to, applications
retry into the same dead node on their own timeouts. For a domain with N addresses `DialSerial` waits up to N times that. This is
how upstream works (the file is identical byte for byte), not an lx regression.
QUIC outbounds are not affected: quic-go has its own 5s default.

## Design

One one-shot connect deadline **C.TCPTimeout (15s)** at the leaf seam — right
before the stack's `DialTCP`, in the TCP branch only:

```go
ctx, cancel := ConnectContextLx(ctx) // lx: SPEC 052 — bound the connect phase
defer cancel()
```

The budget and the rationale live in one place — the lx file
[transport/device/connect_deadline_lx.go](../../../transport/device/connect_deadline_lx.go)
(`ConnectContextLx`). In upstream files the seam is an insertion of 2 lines (on a merge it gives an
explicit conflict instead of a silent auto-merge, the lesson of [SPEC 051](../051-UPSTREAM_MERGES/SPEC.md)).
The seams:

- **The shared stack device** — the TCP branch of `stackDevice.DialContext` in
  [transport/device/stack.go](../../../transport/device/stack.go). Every user
  of `device.New` in the default stack mode is covered by it: openvpn,
  openconnect and the upstream MASQUE endpoints (`protocol/masque/client.go`,
  `protocol/masque/server.go`). With `system` on, TCP goes through the
  system dialer, which carries `C.TCPConnectTimeout` itself.
- **WireGuard/AWG** — the TCP branch of `stackDevice.DialContext` in
  [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go),
  through the forwarder `connectContextLx`
  ([transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go)).
- **Tailscale** — the TCP branch before `t.stack.DialTCP` in
  [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go) and
  the TCP branch of `tailcatDialer.DialContext` in
  [protocol/tailscale/tailcat_outbound.go](../../../protocol/tailscale/tailcat_outbound.go)
  (after `acquire`: bringing the tunnel up is not part of the budget), through
  the forwarder `connectContextLx`
  ([protocol/tailscale/connect_deadline_lx.go](../../../protocol/tailscale/connect_deadline_lx.go)).

All seams carry the marker `// lx: SPEC 052`. At each site the ctx is used only
by the dial call itself (the sing-tun `GoConn` does not hold it: `DialTCP` uses
it only in `awaitHandshake`), so the deadline cannot outlive the connect.

The decisions, each an answer to a verified trap (the register S1–S6 in
[RESEARCH.md](RESEARCH.md)):

- **15s = the probe budget, not 5s** (S5, S3). The group health check dials with
  `C.TCPTimeout`; if the user deadline is below the probe one, a
  slow but alive node passes the probes while all user dials through it fail: a
  node that worked slowly does not work at all. A shared constant keeps
  the budgets tied. The measured legitimate ceiling is cold L3
  (teardown→rebuild+handshake+SYN) **4.8s at RTT≈0**, in the field with one lost
  initiation (+5s retry) — 8–10s; double tunnels (vless-over-WARP) are in the
  same range. 5s would cut our own wake-ups, 15s covers them with a margin.
- **The leaf select is the only safe seam** (S1). The deadline is bound to the
  connect phase through `defer cancel()` and cannot outlive it in the returned conn. A ctx deadline at any layer above outlives the setup and kills
  long-lived streams — the [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) class (XHTTP binds the stream-one request to
  the dial ctx).
- **A per-address budget.** The deadline is set on every connect, so in a
  `DialSerial` chain each address gets its own budget; a dead first AAAA does not use up the budget of the live A fallback.
- **We do not touch UDP.** A netstack UDP "dial" is local (it does not wait for
  the network) — there is nothing to hang on; a dead path is visible only to
  the protocol above (QUIC/DNS carry their own timers); with no connect phase any
  deadline would become the session deadline and cut healthy long-lived streams.
- **An earlier parent deadline wins** (`context.WithTimeout` does not extend).
  Expiry yields `context.DeadlineExceeded` — distinguishable by the caller from
  the `context.Canceled` of a cancellation, groundwork for error classification.

### What this task does not do

The group's reaction to errors (reselection away from a dead node) is separate
work: it has the traps S2 (an unclassified error → ping-pong + Interrupt of all
connections) and S6 (reacting by probing → a wake storm of sleeping endpoints,
breaks [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)), plus an overlap with the LxBox §308 auto-rescue. The owner's
directive for it: temporary deltas on the demand path, no ticking timers. This
SPEC gives that reaction its input: the error appears within 15s.

## Verification

- **Unit tests** ([connect_deadline_lx_test.go](../../../transport/device/connect_deadline_lx_test.go)):
  `TestConnectContextLx_budget` pins the budget ≈ `C.TCPTimeout` and the
  impossibility of extending an earlier parent. `TestStackDeviceDialBlackhole`
  dials through the shared stack device whose outgoing packets are dropped: the
  dial ends with `context.DeadlineExceeded` after ~15s; without the seam it is
  still pending at 20s. The WireGuard and tailscale seams have no blackhole test
  of their own: they call the same function on the same `tun.Go` stack.
- **Stand** (on the 1.14 line, gVisor stack; a desktop binary + a local WG peer, the method in RESEARCH.md):
  a blackhole dial (peer → TEST-NET-1) — it was `2m7.065s`, now **`15.050s`**;
  a control after the fix without regressions: warm dials 0.007–0.05s, wake from
  idle-suspend works (`lx idle: wake by=dial`, dial 0.017s). The pre-fix baseline
  durations (warm 0.19–0.55s, cold L2/L3) are in RESEARCH.md §E2.
- **A budget clarification** (adversarial check): the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) cold wake
  (rebuild/Resume in `resumeOnDial`) runs BEFORE the leaf dial and is NOT part of
  the 15s budget — the budget covers only handshake+SYN, so the margin is larger
  than stated. urltest probes: the outer probe deadline (the
  same `C.TCPTimeout`, but armed earlier) always fires first or at the same time
  — there is no double cancellation, the probe behavior is unchanged.

## Files

- [transport/device/connect_deadline_lx.go](../../../transport/device/connect_deadline_lx.go) — the budget + rationale (lx-owned)
- [transport/device/connect_deadline_lx_test.go](../../../transport/device/connect_deadline_lx_test.go) — the budget test and the blackhole test
- [transport/device/stack.go](../../../transport/device/stack.go), [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go), [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go), [protocol/tailscale/tailcat_outbound.go](../../../protocol/tailscale/tailcat_outbound.go) — the 2-line seams (upstream files)
- [transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go), [protocol/tailscale/connect_deadline_lx.go](../../../protocol/tailscale/connect_deadline_lx.go) — forwarders to `ConnectContextLx` (lx-owned)
- [transport/wireguard/client_bind.go](../../../transport/wireguard/client_bind.go) — not a call site: the [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) detour-dial timeout takes the same `C.TCPTimeout` budget and refers here
