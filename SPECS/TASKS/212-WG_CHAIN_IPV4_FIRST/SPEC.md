# SPEC: 212 — WG_CHAIN_IPV4_FIRST

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: a WireGuard node over another WireGuard node takes the IPv6 address of its server, and HTTPS through it does not open |
| Status | I (implemented) — on branches of `lx` and `lx-1.15`, not released; the cause is confirmed by a capture on a live WARP; the rule with two initiations is measured there, four on 1.15 are checked by tests ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `wireguard` endpoint |
| Related | [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the self-heal of a handshake), [210](../210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md) (the sleep of the lower node) |

## Problem

A WireGuard or AmneziaWG node has a `detour` to another one, and its server is given by a name with an IPv4 and an IPv6 address, as `engage.cloudflareclient.com`. A handshake is sent to all addresses of the name, and the one that answers first carries the session. If that is IPv6, plain HTTP works and HTTPS does not: 0 requests of 10 on rc.15 and rc.16, against 5 of 5 over IPv4.

A full packet of the upper node takes 1280 + 80 = 1360 bytes over IPv6 and does not fit the lower tunnel with its MTU of 1280, so it leaves in two parts. WARP loses the parts of IPv6 packets sent into the tunnel, whatever the address: a UDP packet of 1200 bytes gets through 3 times of 3, one of 1260 bytes in two parts 0 of 3. The parts of a UDP packet over IPv4 arrive, so the same chain works over IPv4. Only large packets on the way up are lost: HTTPS with a large first message (1488 bytes, a post-quantum key) 0 of 5, small requests 5 of 5. Measured by a capture on a router-class board, 2026-12-28.

The address was drawn more than once:

| Line | When the address is drawn |
|------|---------------------------|
| 1.14 | at every handshake, so also every two minutes, when the keys are renewed: the initiation goes to the address of the session and to all addresses of the name |
| 1.15 | at the first handshake, after a change of the network or a wake, and when the first initiation of a renewal is left unanswered. A renewal answered at once stays where it is |

So a chain could work for a few minutes and then stop.

A second defect, on 1.14 only. The socket through a lower node without `system` is an IPv4 one. A write to the IPv6 address failed on it, and the core closed the socket right after the initiation to IPv4 had left through it: the answer had nowhere to come. It happened at every attempt, so a chain with such a name did not come up at all: 0 requests of 24 on lx.62 against a live WARP.

## Rule

It holds for a node whose server is given by name, whose `detour` leads through a WireGuard or AmneziaWG node, unless the config asks for IPv6.

1. The first initiations of a handshake go to the IPv4 addresses alone: two on 1.14, four on 1.15.
2. The ones after that, left unanswered, go to all addresses, as before: the lower node may have no way out over IPv4. That is about 10 s later on 1.14 and about 20 s on 1.15; after a change of the network about 12 s on 1.15 ([SPEC 223](../223-WG_CHAIN_FAST_RETRY/SPEC.md)).
3. A new session, a change of the network, a wake and a new handshake begin the count anew. The renewal of the keys is a handshake like any other.
4. A session that came up over IPv6 is renewed by the same rule, so the first renewal brings it back to IPv4. Until the answer its data stays on the old address, so nothing waits for the attempt.
5. A name without IPv4 addresses goes to IPv6 at once.

An address given by digits, a node without a `detour` and a node over another kind of tunnel behave as before. A strategy decides so:

| Strategy | The rule |
|----------|----------|
| none, `prefer_ipv4` | holds |
| `ipv4_only` | makes no difference: there are no IPv6 addresses |
| `prefer_ipv6`, `ipv6_only` | does not hold, as before |

The strategy of the node (`domain_strategy`, or `strategy` in its `domain_resolver`) counts first; without a `domain_resolver` on the node, that of `route.default_domain_resolver`; then `dns.strategy`. So `prefer_ipv6` on the node switches the rule off under `dns.strategy: prefer_ipv4`. A strategy set by a DNS rule cannot be seen from the node; `prefer_ipv6` there is recognised by the order of the addresses.

**What the `detour` leads through.** The path is followed through the `detour` of every node on it, a proxy between the two included. A group counts by the member it has picked for UDP at the moment of the handshake.

**The limit.** A server that has only IPv6, or is given by an IPv6 address in digits, still does not work through such a chain with an MTU of 1280. `mtu: 1200` on the upper node helps; the core takes the value as it is. IPv6 traffic inside the upper tunnel was not checked with it.

**Why four on 1.15.** WARP may be silent to one port of the node. Over a `detour` the core changes the port ahead of the fourth initiation, when there is no live session ([SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)). With two, IPv6 joined at the third, before IPv4 had been tried from another port, and in 3 starts of 48 it took the session. On 1.14 two were enough: 24 requests of 24.

## Price

- **The exit address may change.** Renewing the keys at another address of the server does not break connections in WireGuard itself. WARP may put the session on another machine then, with another exit address, and open connections through it end. It happens once, when a session leaves IPv6.
- **A lower node through which IPv4 is silent.** The first handshake is about 10 s longer on 1.14 and 20 s on 1.15, and so is every renewal; during a renewal the data goes on over IPv6. If the lower node has no IPv4 address at all, the 1.15 line sees that the initiation cannot leave and sends it to IPv6 at once. On 1.14 such a chain with a name did not work before and does not now: the socket through the lower node is an IPv4 one.
- **Lost packets.** If all the initiations to IPv4 are lost by chance, two on 1.14 or four on 1.15, the session may still come up over IPv6. It stays there until the next renewal, two minutes at most.

## Cases checked

| Case | Answer |
|------|--------|
| The DNS server is out of reach at a renewal over IPv6 | 1.15: the initiation goes to the address of the session. 1.14: the addresses resolved last are used |
| The name was not resolved | the attempt does not count |
| The answer over IPv6 to an earlier initiation comes after the answer over IPv4 to a later one | it is dropped: its handshake is over. The session stays on IPv4 |
| Two peers of one node at one name | each has a count of its own |
| Traffic goes on for longer than a handshake is repeated (90 s) | the next handshake begins with IPv4 |
| The masquerade burst of AmneziaWG | goes where the initiation goes |
| The sniff decoy asks for the path before the first datagram | it is told the address the initiation will go to |
| The answer over IPv4 comes beside a live session over IPv6, `reserved` is set | the list of addresses the peer may answer from is the list the initiation went to, so the bytes are taken off |

## Code

- Which nodes: `protocol/wireguard/ipv4_first_lx.go`, on both lines. The nodes of the path are noted at the start, because a handshake must not wait for the lock of the outbound manager. `dns/strategy_lx.go` tells `dns.strategy`.
- 1.15: `transport/wireguard/ipv4_first_lx.go`, called from `link_lx.go`. The fork of `sing-wireguard` is not touched: a renewal past the address of the session goes through a second endpoint of the same socket.
- 1.14: `transport/wireguard/ipv4_first_lx.go`; in the fork of `wireguard-go`, `device/lx_handshake_choice.go` with insertions in `sendHandshakeDatagrams` and `sendHandshakeBuffers`, because the library always added the address of the session. The socket that was closed: `send` in `transport/wireguard/client_bind.go`.

## Acceptance

1. Both addresses answer, IPv6 sooner: the session is over IPv4, and stays there through five renewals in a row. Without the rule the same test ends on IPv6.
2. IPv4 is silent: the third initiation on 1.14, the fifth on 1.15, goes to both, the session comes up over IPv6, its data goes on during a renewal, and it returns to IPv4 once that answers.
3. 1.15: IPv4 is silent to the first port and answers the second, IPv6 answers all along: the session is over IPv4. Only IPv6; a change of the network; a sleep; an AmneziaWG node.
4. A live config: the `detour` directly, behind a selector, behind `urltest`, behind a nested group and behind a proxy; every strategy and every place of it; a group that has picked another node.
5. A live chain on loopback with a server given by name.
6. A live WARP, a chain of two nodes with the server given by name. Done with two initiations on both lines, longer than two renewals; not done with four on 1.15.

## Upstream

Removal condition: upstream itself keeps a WireGuard node over another one off IPv6, or a packet of the upper node over IPv6 gets through the lower tunnel. On a merge check `send` in `udp/endpoint.go` of `sing-wireguard` (1.15), and `resolveEndpoints` and `sendHandshakeBuffers` in `device/peer.go` of `wireguard-go` (1.14).
