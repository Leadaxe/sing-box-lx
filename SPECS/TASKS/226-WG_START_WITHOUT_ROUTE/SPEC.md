# SPEC: 226 — WG_START_WITHOUT_ROUTE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: a WireGuard or AmneziaWG node started without a default route stays down, although its peers are in the local network |
| Status | I (implemented) — in releases since `v1.14.13-lx.66` and `v1.15.0-lx.1-rc.19`. The bug is in `v1.15.0-lx.1-rc.18`; on 1.14 it came with the sync to v1.14.13 and was in no release. Checked on Linux, not on a router ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `wireguard` endpoint |
| Related | [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) and [210](../210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md) (the background start of the 1.14 line), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (the sleep), [227](../227-WG_ROUTE_LOST_KEEPS_LAN/SPEC.md) (the route lost at run time) |

## Problem

A router or a server without the internet has no default route. It may still run a WireGuard server for its local network or reach a WireGuard server there.

Without a default route the network manager writes `missing default interface` and pauses the network. Upstream brings a WireGuard node up only when the network is not paused, so such a node did not open its socket: a server took no connections, and a client did not connect. It came up once a default route appeared.

Until v1.14.13 the pause at the start did not matter: the node came up whatever the network was.

## Rule

1. A pause that was there before the start of the node does not hold the node down. It holds for a server with `listen_port`, for a client and for a node with a `detour`.
2. The exception does not end with the next event of the network: a node works without a default route later as well ([227](../227-WG_ROUTE_LOST_KEEPS_LAN/SPEC.md)).
3. An error of the socket in such a start is a line in the log, and the core starts. The return of the network opens the socket again.
4. A node that goes to sleep during this pause comes up when it is woken, and a node torn down in its sleep is rebuilt up.
5. A reset of the network reopens the socket of such a node, and a dead session is healed at once on the wake nudge, as on a network that is not paused.
6. In the applications of a phone nothing changes. There the system reports the default interface, and without one there is no network at all: the node waits for it.

## Limits

- With `auto_detect_interface` the socket needs a default route: the log has `no route to internet`, and a node started without one waits for it. So it was in `v1.14.12-lx.65` too.
- A node with `system: true` comes up as well. In `v1.14.12-lx.65` it did not: it started ahead of the pause, and the pause put it down.

## Code

- 1.14: `transport/wireguard/endpoint_no_route_lx.go`; the condition in `mayBeUpLocked` (`endpoint_up_lx.go`), the condition in `BindUpdate` of `endpoint.go`. The mark of the start has given way to the rule of [227](../227-WG_ROUTE_LOST_KEEPS_LAN/SPEC.md). Guards: `TestBringUp_noDefaultRoute`, `TestBindUpdate_noDefaultRoute`, the phone in `TestBringUp_pausedAndQuiesced`.
- 1.15: `protocol/wireguard/endpoint_no_route_lx.go`; the condition and the first opening of the link in `start` of `endpoint.go`, the condition in `Resume`, `RebindIfSessionStale` and `linkOverdueLx` (`tunnel_lx.go`). Guards: `TestStartWithoutDefaultRoute`, `TestStartWithoutNetworkOnPhone`, `TestStartWithoutDefaultRoute_socketRefused`, `TestRebindWithoutDefaultRoute`.

It is to be removed when upstream itself brings a node up without a default route: together with [227](../227-WG_ROUTE_LOST_KEEPS_LAN/SPEC.md).
