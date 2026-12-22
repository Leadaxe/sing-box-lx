# SPEC: 197 — MASQUE_PATH_PROBE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — TCP over IPv6 through WARP over HTTP/3 does not hang on a narrow path ([issue #101](https://github.com/Leadaxe/sing-box-lx/issues/101)) |
| Status | I (implemented) — in `lx-1.15`, not released; the acceptance on the board against a live WARP is ahead (acceptance 7). Checked under `-race`: the replacement of the MSS on ready packets; an endpoint from a config against a loopback HTTP/3 server through a relay that lets no datagram above the given path through to the client, and against an HTTP/2 server |
| Source | the owner's decision of 2026-12-22 ([HISTORY](HISTORY.md)); measurements on the board and on a Mac against a live WARP |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |
| Lines | 1.15 (`lx-1.15`). The same rules for the `masque` outbound of the 1.14 line are in [ALGORITHM §9](ALGORITHM.md#9-insertions-and-tests) |
| Related to | [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md): the MTU limit over HTTP/3 |

The task keeps the name of the path probe these rules replaced.

## Problem

What a person sees: the WARP node is connected over HTTP/3, DNS and small requests work, but
pages and downloads from servers reachable over IPv6 hang. This happens when the path to WARP
carries smaller packets than usual: another VPN under the tunnel, PPPoE, some mobile networks.
Over IPv4 and over HTTP/2 everything works on the same network.

WARP measures the path to the client and does not put into the tunnel a TCP segment that does not
fit it together with 53 bytes. Over IPv4 it asks the server for smaller segments. Over IPv6 it does
not go below 1280 bytes, so on a path narrower than 1361 bytes (1381 for a WARP server over IPv6)
the server sends 1280 and WARP drops them, with any `mtu` of the node.

Measured on the board, 2026-12-22, `mtu` 1280, 0.3 MB from three servers:

| Path | IPv6 | IPv4 |
|---|---|---|
| 1331, 1332, 1350, 1360 | 0/3 each | 2/2 each |
| 1361, 1362, 1380, 1500 | 3/3 each | 2/2 each |

## Behaviour

The size of the segments a server sends is set by the client: by the MSS in the SYN. While the node
does not know that the path is wide, it asks for smaller segments.

| The QUIC connection of the tunnel | SYNs and SYN-ACKs over IPv6 that go into the tunnel |
|---|---|
| has just opened | an MSS above 1087 is replaced with 1087 |
| two UDP datagrams from 1333 bytes have come over it | not changed, until the end of this QUIC connection |

- 1087 passes on any path WARP opens a tunnel on. The large datagrams are the probes WARP measures
  the path with; on a path of 1500 they come after 0.4–1.2 s.
- The node sends nothing of its own, and there is no setting: no key and no list of addresses.
- The rule applies to servers with `protocol: cf-connect-ip` (`profile: cloudflare` sets it too)
  while the tunnel is open over HTTP/3.
- An application behind a TUN and one through socks get the same.
- A new QUIC connection — after a network change, sleep or a break — starts with the small MSS again.
- Open TCP connections do not change: the agreement on the size lasts until their end.
- The tunnel stays on HTTP/3. The node goes to HTTP/2 only when HTTP/3 could not be set up; after a
  network change HTTP/3 is tried again ([199](../199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)).
- The first QUIC packet is `mtu` + 51 bytes, unless `initial_packet_size` is set.

What it costs: a connection with the small MSS gets 12% more packets with `mtu` 1280 and 14% more with
1300. A download of 10 MB on a path of 1500 took about 13% longer. On a wide path only the connections
opened in the first second of the tunnel go this way.

quic-go does not get the UDP socket of such a node with any `udp_fragment`, otherwise the size of the
datagrams is not seen. With `udp_fragment: false` the dialer forbids fragmentation on the socket.

## Limits

- UDP and QUIC inside the tunnel: smaller datagrams cannot be asked for. For them to pass on a narrow
  path `version: 2` is needed.
- TCP connections opened on a wide path hang on a narrow one: Wi-Fi gave way to a narrow network. New
  ones pass.
- A path that narrowed in the middle of a QUIC connection.
- A SYN without an MSS and a SYN with IPv6 extension headers are not changed.
- On a path of exactly 1361 only one large probe may pass, and the size stays small.

## Log

| Event | Level |
|---|---|
| the QUIC connection became wide: `path carries full-size packets, new TCP connections over IPv6 use them` | DEBUG |

One line per QUIC connection.

## Acceptance

1. A SYN and a SYN-ACK over IPv6 with an MSS above 1087 get 1087 and a right TCP checksum; an equal, a smaller or an absent MSS, extension headers and broken option lengths leave the packet byte for byte. `common/lxmss`
2. An endpoint from a config, `mtu` 1280 and 1300, `udp_fragment` not set, `true` and `false`: the small MSS for a packet from a TUN and for a connection of the stack; after two datagrams from 1333 bytes the full one; after a network change the small one again. IPv4 does not change. `TestPathWidthEndpoint`
3. The server measures the path itself: on 1280, 1340 and 1360 the size stays small, on 1500 it becomes full. `TestPathWidthMeasuredByServer`
4. The sign of the last opened of the sockets not closed is in force. `TestPathWidthSockets`
5. Over HTTP/2, over HTTP/1.1 and for a server of another protocol SYNs are not changed. `TestPathWidthNotApplied`, `TestClientWARPSessionOverHTTP1`
6. A connection that woke a sleeping tunnel gets the small size. `TestPathWidthAfterSleep`
7. Against a live WARP on the board, `mtu` 1280 and 1300, paths 1280, 1340, 1360, 1361, 1370 and 1500: downloads over IPv6 and IPv4 pass over HTTP/3; on 1500 a connection opened 3 s after the tunnel uses the full size.
8. `path_probe` in an endpoint and in `lx.masque` is a load error, `unknown field`.

## Related

- [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md) — the MTU limit over HTTP/3 and the default of 1300.
- [199](../199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) — the return to HTTP/3 after a network change.
- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client` with the WARP layer and its sleep.
- [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — fragmentation of the outer datagrams.
