# SPEC: 227 — WG_ROUTE_LOST_KEEPS_LAN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: a WireGuard or AmneziaWG node loses its local network when the internet is gone |
| Status | I (implemented) — both lines, not released. Checked on Linux, not on a router ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `wireguard` endpoint |
| Related | [226](../226-WG_START_WITHOUT_ROUTE/SPEC.md) (the same at the start), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the self-heal of a dead path), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (the sleep) |

## Problem

A router holds WireGuard for its local network. The internet goes, and with it the default route. The network manager writes `missing default interface` and pauses the network, and upstream takes every WireGuard node down until the route is back. The peers of the local network are reachable all the same, and they lose the tunnel for as long as the internet is gone.

On 1.14 the timers of `wireguard-go` waited for the end of that pause as well. A node started without a default route ([226](../226-WG_START_WITHOUT_ROUTE/SPEC.md)) did not repeat a lost handshake, and its `persistent_keepalive_interval` sent nothing.

## Rule

1. The default route does not decide whether a node is up. Without one the node keeps its socket and its sessions, and the peers a route leads to work on. It holds for a server, for a client, for `system: true` and for a node with a `detour`, at the start as well as later.
2. Without a default route the node repeats a handshake and sends keepalives as usual. On 1.14 the timers wait for the end of a device pause only.
3. When the route is back, the sessions in the local network go on. A handshake that ran meanwhile starts anew at once. A session of a peer beyond the route is renewed by a handshake with the first data: the server may not know it at the new address of the node.
   - 1.14: every session this side has started is renewed so, and the packet waits for the handshake. A session the other side has started goes on.
   - 1.15: the session goes on, and the handshake goes along with the data, as after any change of the interface.
4. A node that sleeps (`idle_suspend`, `on_demand`, switched off) stays asleep. After the wake it starts a handshake, as before.
5. Without a default route an error of a send is logged once a minute for each kind of error and node on 1.14. On 1.15 a series of failed sends gives one line.
6. In the applications of a phone nothing changes. There the system reports the default interface, and without one there is no network at all: the node is down and waits, and its timers stand. A device pause works as before everywhere.

## Limits

- With `auto_detect_interface` a socket is opened only with a default route. A node that is up when the route is lost keeps its socket, and the local peers work on until the socket has to be reopened, for example by the self-heal of a dead path.
- A node whose server is beyond the lost route goes on with its attempts as with a server that does not answer: one initiation in 5 seconds while there is traffic or a keepalive.
- An application of a phone is told from a router by the platform interface. A core started on Android without an application counts as a router.

## Code

- 1.14: `transport/wireguard/endpoint_no_route_lx.go`; single lines in `Start`, `BindUpdate` and `onPauseUpdated` of `endpoint.go`. The fork of `wireguard-go`: `NetworkReturned` in `device/lx_network_return.go`. Guards: `TestBringUp_noDefaultRoute`, `TestBindUpdate_noDefaultRoute`, `TestNoRoute_*`, in the fork `TestNetworkReturned*`.
- 1.15: `protocol/wireguard/endpoint_no_route_lx.go`; single lines in `start` and `onPauseUpdated` of `endpoint.go`. Guards: `TestStartWithoutDefaultRoute`, `TestRouteLost`, `TestRouteLostDuringHandshake`, `TestRouteLostAsleep`. The phone: `TestNetworkReturn` and `TestStartWithoutNetworkOnPhone`.

It is to be removed when upstream itself keeps a node up without a default route: the guards pass without `staysUp` (`staysUpLx` on 1.15).
