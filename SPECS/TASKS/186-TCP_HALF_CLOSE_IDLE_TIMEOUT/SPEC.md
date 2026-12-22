# SPEC: 186 — TCP_HALF_CLOSE_IDLE_TIMEOUT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: after one direction of a TCP connection ends, the core waits for the other one without a limit |
| Status | I (implemented) — rule tests under `-race`; NanoPi stand on both lines passed on 2026-12-13 (acceptance item 6). Not checked: on an Android device, with real WARP, the cost through a tunnel. Released in `v1.14.9-lx.56` |
| Source | a user report 2026-12-13: core memory 351 MB against a 200 MB limit, 4665 goroutines in `route.(*ConnectionManager).connectionCopy`. The NanoPi stand of 2026-12-13 (200 connections per run) reproduced it on `direct`, WireGuard and MASQUE of the 1.15 line and on WireGuard of the 1.14 line. The limit — the owner's decision 2026-12-13 |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Problem

The core relays a TCP connection with two copies, one per direction. When one
direction ends cleanly (its source sent FIN), the core half-closes the other
side (`CloseWrite`) and waits for the second direction to end too. Upstream
waits without any limit.

If the other side is alive and never closes its half — the application closed
its sending side and keeps the socket, or the server finished its answer and
keeps the connection — the copy goroutine, its buffers and both sockets stay
until the core stops. On the stand, five minutes after the application side was
closed, 200 of 200 connections were still held, on every outbound tried. In the
field this ended with thousands of goroutines and the memory limit exceeded.

## Behaviour

| Before | Now |
|---|---|
| One side finished, the core waits for the other without a limit | One side finished cleanly (no error); if then no byte passes in either direction for 2 minutes, the core closes the whole connection. While data flows the timer restarts and the connection lives without a limit |

- Both directions alike: the application finished first or the remote side did.
- TCP only (`NewConnection`); UDP is not touched.
- No config option: one number in the code, `lxHalfCloseIdleTimeout`.
- A connection with both directions open is never closed by this.
- A destination that cannot half-close is closed at once, as before.
- The close writes one debug line:
  `connection upload finished, download idle for <limit>: closing` (or the mirror one).

What a user notices: a client that sent its request, closed its sending side
and waits for an answer longer than the limit without a single byte (a batch
request through `nc`, a slow HTTP/1.0 backend), and an application that
half-closed and does not read for that long, are now cut when the limit runs out.

## Design

The rules, states, races and traces are in [ALGORITHM.md](ALGORITHM.md). In short:

- every TCP connection gets a watcher on its outbound side: a counter wrapper
  (`N.ReadCounter` + `N.WriteCounter`) that the copy removes first, so splice,
  the read waiter and the traffic counters stay as they are;
- until one direction ends, the watcher costs one atomic load per copied chunk;
- after a clean half-close a runtime timer (`time.AfterFunc`, no goroutine) is
  armed; it keeps the time of the last byte and re-arms for the remainder, so the
  close comes exactly the limit after the last byte;
- on expiry both sides are closed; the remaining copy wakes up and calls
  `onClose` once, as before; any close of the connection stops the timer.

Code: `route/conn_halfclose_idle_lx.go` and two one-line `// lx: SPEC 186`
insertions in `route/conn.go` — the wrap in `NewConnection` and the arming at the
end of the clean branch of `finishConnectionCopy`. No build tag, as with the
other hotfixes of upstream behaviour ([161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md), [177](../177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md)).

## The splice path of the 1.15 line

On the 1.15 line a tun inbound with the `go` stack and an outbound that ends in a
kernel socket (`direct`, trojan and v2ray-http without TLS) is relayed by
`tun.GoConn.Splice` inside sing-tun, bypassing `finishConnectionCopy`. Part 2 of
this task covers it there: the same 2-minute limit, in the sing-tun fork (branch
`lx-1.15`, `stack_go_splice_idle.go` and four `// lx:` lines in
`stack_go_splice.go`). Rules — [ALGORITHM.md §11 on `lx-1.15`](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/ALGORITHM.md#11-the-splice-path-of-the-115-line).
The 1.14 line has no such path: its sing-tun has no `go` stack, and the core has
no `spliceConnection`.

## Acceptance

1. The application half-closes, the server is alive and silent → the connection
   is closed when the limit runs out, not earlier; `onClose` once.
2. The same with the roles swapped.
3. Data after the half-close keeps the connection alive for any time.
4. A normal close does not change; `onClose` once; no goroutine or timer left.
5. Fast paths kept: the wrapper unwraps to the connection below.
6. The NanoPi stand shows no held copies after the limit — met on 2026-12-13,
   200 connections per run on both lines: WireGuard hold, WireGuard with the remote
   side gone after FIN, `direct` hold, and on 1.15 MASQUE hold — 200 held at
   +90 s, 0 at +150 s and +5 min, one debug line per connection. A half-closed
   connection with 100 bytes every 60 s lived the whole 7 minutes with all data
   (50 of 50 through WireGuard and `direct`); against a silent target the client
   gets a clean EOF after 120.0–120.1 s. Cost on `direct` through `mixed`: a 2 GB
   stream within noise; 2000 short connections +4 % CPU on 1.14, +5 % on 1.15
   (≈0.16 ms CPU per connection), −1.4 % connections per second on 1.15.

## Removal condition

Upstream introduces its own limit for a half-closed connection in
`route/conn.go` or in the `sing` copy. Then `route/conn_halfclose_idle_lx.go`
and both insertions are removed. On every merge of `upstream/stable` check
`finishConnectionCopy` and the start of the copies in `NewConnection`.

## Related

- [012](../012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) — "zombie" connections
  with no download, a different symptom, closed.
- [SPEC 138](../019-URLTEST/HISTORY.md#task-138) — the round_robin watch with its
  own line at the same place of `finishConnectionCopy` (`conn_halfclose_lx.go`).
