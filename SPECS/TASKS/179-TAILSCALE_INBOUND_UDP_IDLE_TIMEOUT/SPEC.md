# SPEC: 179 — TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — UDP sessions that come from the tailnet never close; `udp_timeout` of the `tailscale` endpoint is not applied |
| Status | I (implemented) — owner's decision 2026-12-10 (idle UDP sessions from the tailnet must not stay open); the stand tests are red before the fix and green after it, lx-ci runs them under `-race`; not run on a router. Released in `v1.14.8-lx.53` (2026-12-11). **Removed 2026-12-14** on `lx` ([`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98)) and 2026-12-19 on `lx-1.15` ([`3c376d02f`](https://github.com/Leadaxe/sing-box-lx/commit/3c376d02f77ef06a9ed3ffd95178241b5474cf03)): upstream applies `udp_timeout` to these flows itself, see §7 |
| Branch | `lx` |
| Build tag | `with_tailscale` (the package and the files, like `endpoint.go`; on the 1.14 line the files are also `with_gvisor`) |
| Source | The goroutine dump of a router with lxd, core `v1.14.6-lx.43`, 2026-12-10 (the same dump as [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)): the process had run for 4 days and held 1097 UDP sessions from the tailnet, from 7 hours to 3 days old |
| Related | [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md) (the close hang found in the same dump) |

> **This code is not on the 1.15 line since 2026-12-24.** The endpoint and the `tailcat` inbound give the timeout to the network stack (`UDPTimeout` of `transport/device`: `udp_timeout` of the endpoint, for `tailcat` 5 minutes), and the stack closes a silent flow itself ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). Below is the 1.14 line.

## Contents

- [1. What the user sees and what they should see](#1-what-the-user-sees-and-what-they-should-see)
- [2. Cause](#2-cause)
- [3. What is done](#3-what-is-done)
- [4. Verification](#4-verification)
- [5. What remains open](#5-what-remains-open)
- [6. Files](#6-files)
- [7. Closed upstream](#7-closed-upstream)

## 1. What the user sees and what they should see

**Before the fix.** A router that serves a tailnet — as an exit node, a subnet router or
a service on its own Tailscale address — accumulates UDP sessions. Every UDP
flow from a tailnet device keeps two goroutines and two sockets (one in the
Tailscale netstack, one outbound) until the core stops. On the router in the
field: 1097 sessions after 4 days, about 2290 goroutines and 254 MB. Memory
grows with the uptime, the connection list fills with dead entries.

**Should be.** A UDP session from the tailnet closes after `udp_timeout` of
silence in both directions (5 minutes by default), as the documentation of
the option says ("UDP NAT expiration time"). A flow that resumes after a
longer pause opens a new session. Known protocols keep their shorter
timeouts: DNS, NTP and STUN 10 s, QUIC 30 s.

## 2. Cause

1. The endpoint intercepts UDP flows of the Tailscale netstack
   (`netstack.GetUDPHandlerForFlow` in `postStart` of
   [`endpoint.go`](../../../protocol/tailscale/endpoint.go)) and hands each to
   the router through `NewPacketConnectionEx`. No timeout goes with it. This
   handler replaces the forwarder of Tailscale itself, which has an idle
   timeout of its own.
2. The connection manager
   ([`route/conn.go`](../../../route/conn.go), `NewPacketConnection`) sets an
   idle timer only if a route rule gave `udp_timeout`
   (`metadata.UDPTimeout`) or the protocol is known by port or by sniffing.
   Any other flow gets no timer: its copy goroutines end only when one side
   closes or fails, and neither side does.
3. The field `udpTimeout` of the endpoint (the option `udp_timeout`, default
   5 minutes) is filled in the constructor and used nowhere.

The same code is in `upstream/stable`; the defect is upstream's.

## 3. What is done

`protocol/tailscale/inbound_udp_timeout_lx.go` (new) and one line in
`endpoint.go`: the UDP handler calls `newInboundPacketConnectionLx` instead
of `NewPacketConnectionEx` (`// lx: SPEC 179`).

`newInboundPacketConnectionLx` wraps the connection from netstack with
`canceler.NewPacketConn` and `udp_timeout`, then calls
`NewPacketConnectionEx` as before. A packet in either direction restarts the
timer. With the timer out, the read from the tailnet side ends, the
connection manager closes both connections, and both copy goroutines return.

The timeout is set on the connection, not in `metadata.UDPTimeout`. A value
in the metadata would replace the protocol timeouts of the router: the branch
in `route/conn.go` skips the protocol table when `metadata.UDPTimeout > 0`,
and a DNS session would live 5 minutes instead of 10 s. On the connection
the two timers nest: `canceler.NewPacketConn` on the router side finds the
timer of the endpoint and keeps the shorter of the two. So:

- a DNS, NTP, STUN or QUIC flow closes by its protocol timeout, as before;
- a route rule with `udp_timeout` can shorten the timeout of a flow from the
  tailnet but not extend it past the `udp_timeout` of the endpoint.

## 4. Verification

`protocol/tailscale/inbound_udp_timeout_lx_test.go` raises a box with a
`tailscale` endpoint whose control server is a closed port on loopback:
tsnet starts and never logs in, no peers, no DERP, no logtail (it is off
under `go test`). A packet from the tailnet is injected where WireGuard hands
decrypted packets to netstack (`PostFilterPacketInboundFromWireGuard`); the
destination is a subnet address, and a route rule sends every flow of the
endpoint through a real `direct` outbound to a UDP listener on loopback. The
session goes through the real router and connection manager. "Open" means
the outbound socket counted by the connection manager plus the two
goroutines `packetConnectionCopy`.

| Test | `udp_timeout` | Before the fix | After the fix |
|---|---|---|---|
| idle: one packet, then silence | 1 s | still open after 4 s — fails | closes 1.01 s after the check; the netstack endpoint is released |
| packets from the tailnet every 300 ms for 2.5 s | 1 s | fails (the session of the previous case is still open) | one session all along, closes 1.0 s after the last packet |
| packets to the tailnet every 300 ms for 2.5 s | 1 s | fails (the earlier sessions are still open) | one session all along, closes 1.3 s after the last packet |
| a DNS query, sniffed as DNS | 1 h | not run | closes by the DNS timeout, 10.05 s, not after 1 h |

`TestTailscaleInboundUDPTimeoutNests_LX` checks the path of a flow to the
node's own address: under `NewNATPacketConn(NewNetPacketConn(conn))` the
timer of the router finds the timer of the endpoint and shortens it to 10 s
instead of stacking a second one, which would overwrite the read deadline.

The stand also gave the measurement left open in
[178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md): over a real
`tsnet.Server.Close` with the trace log on, 0 lines
`ReadContext-for-write` in 7 closes (a node without connections; the trace
log does carry the other `[v2]` lines of the close).

The tests take about 20 s, need no network and live in the package, which
lx-ci runs under `-race`.

Not checked: `-race` (only in CI) and a router with a real tailnet. Check: on a router used as an exit
node, the number of UDP connections from the tailnet in the connection list
stays bounded over a day, and goes down after the clients go quiet.

## 5. What remains open

- Removal: when upstream applies `udp_timeout` to the flows of this handler
  itself; check on every merge of `upstream/stable` (the UDP handler in
  `postStart`). **Met 2026-12-13** (§7).
- Flows that stay silent longer than `udp_timeout` and then resume go out in
  a new session with a new outbound port. Users who need longer silence set
  a larger `udp_timeout` on the endpoint.
- The 1.15 line (branch `lx-1.15`) had the same defect at another entry
  point; the rest of this item is its state before 2026-12-24. The netstack of its tailscale hands every UDP flow from the tailnet
  to `Endpoint.NewPacketConnectionEx` (the endpoint is the `NetstackHandler`
  of tsnet) with the timeout of the NAT entry turned off, and upstream
  removed the unused `udpTimeout` field. The fix there wraps the connection
  at the top of `NewPacketConnectionEx` by the same rule: the timeout is on
  the connection, not in `metadata.UDPTimeout`; with `udp_timeout` unset it
  is 5 minutes. The stand test is adapted to that tree: tag
  `with_tailscale`; the endpoint checks every new flow against the packet
  filter of the tailnet, which drops everything on a node that never logged
  in, so the stand sets an allow-all filter; the check of the netstack
  endpoint count is dropped, the stack of 1.15 has no such counter. Before
  the fix the idle case failed (one session still open after 4 s) and the
  two traffic cases failed on the sessions it left; the DNS case passed
  (10.04 s). After the fix: 1.02 s, 1.01 s and 1.31 s, DNS 10.03 s. Not
  checked on 1.15: UDP flows that a route rule sends to an outbound that is
  a port of the shared stack (the `ActionFlow` verdict of `JudgeFlow`) do not
  pass through `NewPacketConnectionEx`.
- The `tailcat` inbound of the 1.15 line (there is no tailcat on the 1.14
  line) had the same defect, also before 2026-12-24: its server node runs the same netstack with
  the inbound as its handler, and `TailcatInbound.NewPacketConnectionEx`
  routed the flow with neither a timeout on the connection nor
  `metadata.UDPTimeout`, so a flow of an unknown protocol stayed open until
  the box closed. The inbound has no `udp_timeout` option; its
  `NewPacketConnectionEx` now wraps the connection the same way with the
  default of the core, 5 minutes (`C.UDPTimeout`), before the NAT wrapper of
  a flow to the server's own address. Stand test
  `tailcat_inbound_udp_timeout_lx_test.go`: a box with a tailcat inbound
  whose DERP server is a closed port on loopback, a UDP packet from a client
  address injected into its netstack, the timeout shortened to 1 s through a
  test seam. Before the fix the idle case failed (one session still open
  after 4 s) and the traffic case failed on the session it left; after the
  fix the idle session closes 1.05 s after the check, the session with
  traffic to the client 1.31 s after the last packet.

## 6. Files

- `protocol/tailscale/inbound_udp_timeout_lx.go` — `newInboundPacketConnectionLx`; removed 2026-12-14
- `protocol/tailscale/endpoint.go` — the UDP handler in `postStart`, one line `// lx: SPEC 179`; removed 2026-12-14
- `protocol/tailscale/inbound_udp_timeout_lx_test.go` — stand tests (new)
- On the 1.15 line the endpoint part (`inbound_udp_timeout_lx.go`, three `// lx: SPEC 179`
  lines in `endpoint.go`) was removed 2026-12-19, see §7, the rest on 2026-12-24:
  `tailcat_inbound_udp_timeout_lx.go` — `withTailcatUDPTimeoutLx`;
  `tailcat_inbound.go` — one `// lx: SPEC 179` line in
  `NewPacketConnectionEx`; `tailcat_inbound_udp_timeout_lx_test.go` and the
  test seam `tailcat_export_lx_test.go`

## 7. Closed upstream

| What | Commit | Date |
|------|--------|------|
| Our fix | [`2631120a5`](https://github.com/Leadaxe/sing-box-lx/commit/2631120a54bfaf30148def01b18ae52ee007e174) | 2026-12-10, released in `v1.14.8-lx.53` |
| Upstream fix, first form | [`dcd228151`](https://github.com/SagerNet/sing-box/commit/dcd22815181454fdc9d68a64b931a70321782207) "Fix idle UDP session cleanup for Tailscale inbound traffic" | 2026-12-13 |
| Our fix removed on `lx` | [`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98) | 2026-12-14 |
| Upstream fix, second form | [`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) "Fix Tailscale inbound UDP idle timeout being applied by the router", with the sing bump to [`7151e5119`](https://github.com/SagerNet/sing/commit/7151e5119da691e588cb169dac6ecf4a45c4fc5f) "canceler: Respect earlier read deadlines on timeout packet connections" | 2026-12-15 |
| Our fix removed on `lx-1.15` | [`3c376d02f`](https://github.com/Leadaxe/sing-box-lx/commit/3c376d02f77ef06a9ed3ffd95178241b5474cf03) | 2026-12-19 |

Both upstream commits are on `upstream/stable` and `upstream/testing`. `lx`
has the first form since the sync of 2026-12-13 and gets the second with the
next sync of `upstream/stable`; `lx-1.15` already has the second.

**First form — done differently, with the same effect.** A new field
`InboundUDPTimeout` in the metadata, filled by the endpoint in
`NewPacketConnectionEx`; `route/conn.go` takes the shorter of it and the
rule or protocol timeout. As with ours, a DNS flow still closes after 10 s
and a route rule can shorten the timeout but not extend it past `udp_timeout`.

**Second form — the same step as ours, the source is not known.** It drops
the field and wraps the connection in the endpoint before routing:
`ctx, conn = canceler.NewPacketConn(ctx, conn, t.udpTimeout)`, the line our
`newInboundPacketConnectionLx` had, nearly word for word, and with the reason
our §3 gives (a timeout on the connection, not in the router). Ours wrapped
it around the call in the UDP handler, upstream puts it inside
`NewPacketConnectionEx`. Our commit was public five days earlier, but the
upstream commit has a one-line message, no `Co-authored-by`, no issue or pull
request; nothing confirms it was taken from us.

Differences: none in behavior. Ours skipped the wrap at `udp_timeout` 0,
upstream has no such check, but the endpoint sets the default (5 min) when
the option is 0, so the timeout is never 0. `inbound_udp_timeout_lx_test.go`
stays and checks upstream code.
