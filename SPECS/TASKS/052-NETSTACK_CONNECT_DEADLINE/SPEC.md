# SPEC: 052 — NETSTACK_CONNECT_DEADLINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug-class) — upstream fragility (netstack dials without a fuse), fixed on our side |
| Status | C (complete) — the fix is in the tree, the unit test + stand verification passed |
| Branch | `lx` |
| Base | `afedb23aa` (v1.14.0-lx.20) |
| Related | The field dump of 2026-08-06 (CPH2411): 16 dials parked in `DialTCPWithBind` on one WARP endpoint; research — [RESEARCH.md](RESEARCH.md) |

**Touches:** the HOTFIXES register (a new row). The promises of other features are not touched; for [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)/[050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) the compatibility is analyzed below.

## Why

Before this task TCP dials through the gVisor netstack were the only class of dial paths in the
core without a timeout. There are four: the WG/AWG endpoint (its stackDevice is
shared with the per-conn dials of MASQUE), openvpn, openconnect and tailscale —
the first through the local `DialTCPWithBind`, the other three through the
submodule `gonet.DialTCPWithBind`, the class is identical.
`C.TCPConnectTimeout` (5s) lives in one place — in the system
`net.Dialer`; the netstack paths do not go through it, and no layer above
(route, groups, detour, the tun inbound) sets a deadline on the ctx of the user
dial. The only boundary is the gVisor SYN backoff: 6 retransmits,
1+2+4+8+16+32+64 = **~127 seconds** until `ErrTimeout` (stand: `2m7.065s` to the
second; the knob `TCPSynRetriesOption` in our gVisor pin is dead — stored, not
read).

To the user a node that silently drops packets (Wi-Fi cuts UDP to WARP, the node
is dead, the radio is asleep) looks like a hang: every dial lasts ~127s without an
error, the group has nothing to react to, applications
retry into the same dead node on their own timeouts. For a domain with N addresses `DialSerial` waits up to N×127s. This is
how upstream works (the file is identical byte for byte), not an lx regression.
QUIC outbounds are not affected: quic-go has its own 5s default.

## Design

One one-shot connect deadline **C.TCPTimeout (15s)** at the leaf seam —
`DialTCPWithBind` ([transport/wireguard/device_stack_gonet.go](../../../transport/wireguard/device_stack_gonet.go)):

```go
ctx, cancel := connectContextLx(ctx)   // lx: SPEC 052
defer cancel()
```

The logic and rationale are in the lx file
[transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go);
in the upstream file it is an insertion of 2 lines (on a merge it gives an explicit conflict
instead of a silent auto-merge, the lesson of [SPEC 051](../051-UPSTREAM_MERGES/SPEC.md)).

Three related netstack paths (openvpn, openconnect, tailscale) call the
submodule `gonet.DialTCPWithBind` — they get the same one-shot seam inline
(`connectCtx, cancel := context.WithTimeout(ctx, C.TCPTimeout)` +
`defer cancel()`, marker `// lx: SPEC 052`): at each site the ctx is used only by
the dial call itself, `gonet.TCPConn` does not hold the ctx (checked against the
gVisor pin: fields `{deadlineTimer, wq, ep, readMu, read}`, no context) — the
S1 safety is identical to the main seam.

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

- **Unit test** ([connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go)):
  the budget ≈ `C.TCPTimeout` and the impossibility of extending an earlier
  parent; a blackhole connect on a gVisor channel endpoint (SYN into nowhere) is
  cut by ctx in ~0.3s with `context.DeadlineExceeded` — it does not wait for the
  127s backoff.
- **Stand** (a desktop binary + a local WG peer, the method in RESEARCH.md):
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

- [transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go) — logic + rationale (lx-owned)
- [transport/wireguard/device_stack_gonet.go](../../../transport/wireguard/device_stack_gonet.go) — the 2-line seam (an upstream file)
- [transport/wireguard/connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go) — regression tests
- [transport/openvpn/device_stack.go](../../../transport/openvpn/device_stack.go), [transport/openconnect/device_stack.go](../../../transport/openconnect/device_stack.go), [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go) — the same seam inline (upstream files, marker `// lx: SPEC 052`)
