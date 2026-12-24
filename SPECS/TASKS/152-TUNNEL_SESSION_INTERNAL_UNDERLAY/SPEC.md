# SPEC: 152 — TUNNEL_SESSION_INTERNAL_UNDERLAY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (an upstream asymmetry with mux, we keep the patch); touches [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) and [TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.md).

| Field | Value |
|------|----------|
| Type | B (bug) — a tunnel with a `detour` to a selector stays on the old node after the selection changes, while its session is alive |
| Status | D (done) — released in `v1.14.4-lx.31`; 2026-11-03: the helper, four seams, units; not run on a stand or a device; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | — (`common/dialer`, `common/lxdatagram`, `protocol/masque` are always built; the hysteria2/tuic seam is a [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) line under the upstream `with_quic`; trusttunnel under `with_trusttunnel`) |
| Source | The owner's analysis of an LxBox complaint 2026-11-03: "after changing the node in Direction the tunnel has to be restarted by hand" |
| Related | [146](../146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md), [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) (the same `lxdatagram.Dialer` seam at hysteria2/tuic), [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) (the selector's interrupt group), [133](../133-TRUSTTUNNEL_OUTBOUND/SPEC.md) (the TrustTunnel session), [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) (the MASQUE session) |

## Contents

- [0. TL;DR](#0-tldr)
- [1. Mechanism](#1-mechanism)
- [2. Decision](#2-decision)
- [3. Verification](#3-verification)
- [4. Research — open items of the task](#4-research--open-items-of-the-task)
- [5. Removal condition](#5-removal-condition)

## 0. TL;DR

After a node change in a selector, a tunnel whose `detour` points at that
selector kept working through the old node until its session died by itself.

The cause: when the node changes, the selector closes the sockets opened
through it, but the external ones — those that came from the user through the
router — only with `interrupt_exist_connections: true` (`common/interrupt/group.go`,
`protocol/group/selector.go`). The tunnel outbounds `masque`, `trusttunnel`,
`hysteria2`, `tuic` bring up one session in the context of the first user
connection that needed it, and serve all the following ones through it. The
router marks this context as external (`route/route.go`), so the session
underlay was registered in the selector group as external and without
`interrupt_exist_connections` survived the node change.

Upstream closed the same bug for its multiplexing clients (mux, anytls, ssh,
snell, gRPC/HTTP transports) through `adapter.ContextForMultiplexSession`:
the session underlay is dialed in an internal context. On hysteria2 and tuic
this was not carried over, and our masque and trusttunnel repeated the
upstream pattern. WireGuard/AWG did not have this problem: the link dials its
socket from the endpoint's own context, there is no external-connection flag there, the
socket is always cut.

The fix: the same mark for the session underlay of all four protocols.
On a node change the selector cuts the underlay regardless of `interrupt_exist_connections`,
the session dies, the next dial brings it up through the new node.
Connections inside the old session are cut — as with mux, otherwise they
cannot be moved.

## 1. Mechanism

| Protocol | Where the underlay is dialed | Context before the fix |
|---|---|---|
| `masque` | `ensureSession(ctx)` → `connectH3WithBudget`/`connectH2` → `o.dialer.DialContext(ctx, …)` | the user's, external |
| `trusttunnel` | `getSession(ctx)` → `connectQUIC`/`connectHTTP2` → `c.dialer.DialContext(ctx, …)` | the user's, external |
| `hysteria2` | sing-quic `offerNew(ctx)` → `c.dialer.ListenPacket(ctx, …)` | the user's, external |
| `tuic` | sing-quic `offerNew(ctx)` → `c.dialer.ListenPacket(ctx, …)` | the user's, external |
| `wireguard`/AWG endpoint | `detourDialer` of the link (`transport/wireguard/link_detour_lx.go`) from the endpoint's context | internal — no problem |

`Selector.DialContext`/`ListenPacket` register the conn with the flag
`interrupt.IsExternalConnectionFromContext(ctx)`;
`Interrupt(interruptExternalConnections)` closes the external ones only
with `interrupt_exist_connections: true`, the internal ones always.

## 2. Decision

One helper `dialer.NewSessionDialerLx(N.Dialer)`
(`common/dialer/session_lx.go`): it wraps `DialContext` and `ListenPacket`,
applying `adapter.ContextForMultiplexSession` — the same as upstream does
for mux (the external-connection flag is cleared, the DNS transport tag is
reset, `InboundContext` is new with a single `Outbound`). Four seams:

| File | Seam |
|---|---|
| `common/lxdatagram/truncate.go` | `Dialer(...)` wraps the input dialer with the helper — hysteria2 and tuic get the fix through their [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) line, there are no new edits in the upstream `outbound.go` |
| `protocol/masque/outbound.go` | `dialer: dialer.NewSessionDialerLx(outboundDialer)` in the constructor (the 1.14 line; on 1.15 the file is gone and `masque-client` gets the fix through `lxdatagram.Dialer`, the first row) |
| `protocol/trusttunnel/outbound.go` | `Dialer: dialer.NewSessionDialerLx(outboundDialer)` in the client options |

The other dials of these outbounds (the DNS resolution of the destination
through `dnsRouter`, the streams inside the session) keep the user's context
— only the underlay dialer is wrapped.

## 3. Verification

- `common/dialer`: `TestSessionDialerMarksUnderlayInternal` — after wrapping
  the flag is cleared on both methods, the metadata is fresh, `Upstream()`
  returns the original dialer.
- `common/lxdatagram`: `TestDialerMarksSessionUnderlayInternal` — the
  hysteria2/tuic seam.
- The packages `protocol/masque`, `protocol/trusttunnel`,
  `transport/trusttunnel` under `-race` are green; the build under
  `with_quic,with_trusttunnel`.
- Not run: a live stand "masque/trusttunnel behind a selector of two nodes
  without `interrupt_exist_connections`, a node change → in the log the session is closed and
  brought up through the new one". The expected masque log: `masque: tunnel
  died: … closed` right after the switch, then `establishing … tunnel`.

## 4. Research — open items of the task

Three leftovers of the 2026-11-03 analysis. The §2 fix does not close them.
The owner's decision 2026-11-03: we do none of the three — no code and no
separate tasks; the items stay here as a record of what was established and
as the conditions under which the decision is reconsidered.

### 4.1. The race "selection before the dial, registration after" in the selector

**Established from the code.** `Selector.DialContext`/`ListenPacket`
(upstream, `protocol/group/selector.go`) read `s.selected` before the dial,
and register the conn in the interrupt group after it. A `SelectOutbound`
that arrives in the dial window calls `Interrupt` before the registration —
nobody closes this conn, the tunnel comes up through the old node. The window
= the dial duration: for WG/AWG up to `C.TCPTimeout`
(`detourDialTimeout`), for masque/trusttunnel — the underlay dial plus
the handshake. The window is real exactly when switching happens: the old
node answers intermittently, the dial through it is long. The same in `urltest.go` and
`chain.go` (the same registration pattern).

**What to check.** Whether it reproduces in the field: a node change during
the tunnel coming up through such a node, then a check of `RealTag`/the
[SPEC 139](../139-CONNECTION_TEST/SPEC.md) trace for which node the session lives through.

**Options if it reproduces.** (a) After the dial compare `s.selected.Load()`
with the one selected before the dial and close the conn on a mismatch — one
check in two methods, an upstream file, an `// lx:` block; the same block in
`urltest.go` and `chain.go`. (b) Registration before the dial — breaks the
contract of the interrupt group (closing a nil conn), not an option. (c) Do
not touch: after §2 such a tunnel will die when the old node fails and come
up again through the new one. **Decision: (c), we do not do it.**
Reconsideration — only on a reproducible field case with a [SPEC 139](../139-CONNECTION_TEST/SPEC.md) trace
where the session after a node change lives through the old one.

### 4.2. Tailscale: the direct path bypassing `detour`

**Established from the code.** On the 1.15 line `detour` of the endpoint
carries the connection to the control server, the requests for certificates
and DERP. Upstream would dial DERP directly without its own field, `derp_dialer`;
our seam keeps it on the dial options of the endpoint
([`derp_detour_lx.go`](../../../protocol/tailscale/derp_detour_lx.go)), and
`derp_dialer`, when set, wins. The direct UDP goes past `detour` unless
`wireguard_dialer` says otherwise. The 1.14 line is the same: DERP through
`detour`, the direct UDP path past it, magicsock listens through `net.ListenConfig` (the hook `netns.SetListenPacketFunc`). DERP
and control reconnect by themselves on both lines, they need no manual restart.

**What to check.** What exactly the user expects from `detour` on Tailscale:
if "all node traffic through Direction", `detour` alone does not give it, and
this must be stated in the endpoint documentation (the FEATURE boundaries),
not fixed; on 1.15 it takes `detour` in `wireguard_dialer` as well. If only control/DERP — after
a node change they will move by themselves, check on a live tailnet from the log.

**Decision: we do not do it.** The direct path bypassing `detour` is a
property of Tailscale, there is nothing to fix; a check on a tailnet is not
planned until there is a complaint specifically about control/DERP after a
node change.

### 4.3. Behavior of QUIC tunnels and AWG on an underlay break

**Established from the code and the libraries.** The interrupt wrapper
closes the underlying conn; quic-go `Transport.listen` gets a read error,
closes the transport and all its connections — there is no need to wait for
the idle timeout (masque h3, trusttunnel h3, hysteria2, tuic). WG/AWG: a
change of the source address after the socket is raised again is normal
roaming of the WireGuard kernel, the peer's endpoint is updated by any valid
authenticated packet, a new handshake is not required, the AWG magic headers
do not affect this.

**What to check.** The §3 stand (two nodes, a change without `interrupt_exist_connections`)
with a measurement of the time from the switch to the first response through
the new node: for QUIC tunnels the expectation is seconds, not
`idle_timeout`; for AWG — that a strict server (AWG 1.5+/3.x with
`I1`–`I5`) accepts a packet from the new address without a repeated `I1`.

**Decision: we do not do it.** We do not set up a stand; the behavior follows
from the quic-go code and the WireGuard kernel. Reconsideration — on a field
report where after a node change a QUIC tunnel is silent until `idle_timeout`
or AWG does not come up without a manual restart.

## 5. Removal condition

Upstream applies `ContextForMultiplexSession` (or an equivalent) to the
underlay of hysteria2 and tuic — then the seam in `lxdatagram.Dialer` becomes
a double mark (harmless) and is removed; masque and trusttunnel are our code,
their seam stays. On merge check `protocol/hysteria2/outbound.go`,
`protocol/tuic/outbound.go` and `adapter.ContextForMultiplexSession` itself:
if its semantics change (for example, it stops clearing the
external-connection flag), the helper must clear the flag itself.
