# SPEC: 196 — MASQUE_H3_MTU_LIMIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a `masque-client` endpoint over HTTP/3 accepts an `mtu` it cannot carry and says nothing ([issue #100](https://github.com/Leadaxe/sing-box-lx/issues/100)) |
| Status | I (implemented) — in `lx-1.15`, not released. Checked: unit tests on a loopback HTTP/3 and HTTP/2 server (acceptance 1–5, 8), under `-race`, of the alignment (acceptance 7), and of a packet of the limit size sent through the tunnel to a server with a 20-byte connection ID; the bytes of the calculation are measured by a test for connection IDs of 4 and 20 bytes, request numbers of 1 and 2 and packet numbers of 2 and 3. Measured on the board against a live WARP 2026-12-22 before the limit became 1408: packets up to 1410 bytes pass, 1411 and 1412 do not. Acceptance 6 passed on the board 2026-12-22, build `bb7970407`. The default of 1300 for WARP (R9, acceptance 9) is checked by unit tests; a node with `mtu` 1300 set by hand was run on the board. The default on narrow paths was run on the board 2026-12-22: TCP over IPv6 passes from a path of 1361 as with 1280 ([197](../197-MASQUE_PATH_PROBE/SPEC.md#warp-the-path-ipv6-downloads-need)); where the network drops fragments, a path of 1359 or 1370 takes the node to HTTP/2 after 6.9 s, and 1280 stays on HTTP/3 |
| Source | the owner's decisions of 2026-12-21 ([HISTORY](HISTORY.md)); a run on the NanoPi board against a live WARP 2026-12-21 |
| Lines | 1.15 (`lx-1.15`) only: the endpoint `masque-client` exists there. Code: `protocol/masque/client_mtu_lx.go`, `transport/masque/client_mtu_lx.go`, `transport/http/client_h3_requests_lx.go`, `common/lxmtu/masque_h3.go`, the default of the profile in `option/masque_client_lx.go` and `// lx: SPEC 196` insertions in `protocol/masque/client.go`, `transport/masque/client.go`, `transport/masque/client_conntest_lx.go`, `transport/http/client_h3.go` |

## Contents

- [Problem](#problem)
- [Limit calculation](#limit-calculation)
  - [Packet layout](#packet-layout)
  - [Every byte and its proof](#every-byte-and-its-proof)
  - [What is not in the sum](#what-is-not-in-the-sum)
  - [Packet number: 3 bytes and 4](#packet-number-3-bytes-and-4)
  - [Two size checks in quic-go](#two-size-checks-in-quic-go)
  - [Match with the measurement](#match-with-the-measurement)
  - [Result](#result)
- [IPv6 through WARP: only whole packets](#ipv6-through-warp-only-whole-packets)
  - [Proof](#proof)
  - [Effect](#effect)
  - [What it asks of the configuration](#what-it-asks-of-the-configuration)
- [Behaviour](#behaviour)
- [Not covered](#not-covered)
- [Acceptance](#acceptance)
- [Removal condition](#removal-condition)
- [Related](#related)

## Problem

Over HTTP/3 one inner IP packet travels as one QUIC datagram. The QUIC library
does not send a packet larger than 1452 bytes, and the headers take part of it,
so an inner packet has at most 1408 bytes; every byte is counted in
[Limit calculation](#limit-calculation). A larger datagram can pass the size
check of the library and then be dropped without an error. Over HTTP/2 there is no
such limit: packets go as capsules in a stream.

The endpoint hands `mtu` from the config to the network stack as it is. With
`mtu` above the limit:

- an inner packet of 1414 bytes or more (1413 from request 64) is refused inside
  the core, and the sender gets an ICMP "packet too big". TCP lowers its segment
  size and goes on, so pages and downloads work;
- a packet between the limit and that size is dropped without an answer;
- traffic that does not react to that answer (UDP with large datagrams, forwarded
  packets of other devices) loses every large packet;
- the log has no line about it at any level.

Measured on the board, `masque-client` to a live WARP over HTTP/3, `mtu` 1280,
1413 and 1440, a small page, a 2 MB download and a 1 MB upload, IPv4 and IPv6,
3 runs each: 53 cells of 54 passed, with no line about the packet size in the
debug log. One cell (`mtu` 1413, upload, IPv6, first run) timed out; the cause is
not known.

## Limit calculation

The code of the QUIC library is `github.com/sagernet/quic-go`
`v0.66.0-sing-box-mod.1.0.20261130042949-65dfae751cb1`; paths without a repository are
relative to it. "The size test" is `TestLXHTTP3DatagramSize` in
`transport/http/client_h3_datagram_size_lx_test.go`: a loopback server measures the
UDP payload of an inner packet of a known size, checks that the largest one
arrives and that one byte more does not.

### Packet layout

```
 bytes
      ┌────────────────────────────────────┐
   40 │ IPv6 header (IPv4 has 20)          │
    8 │ UDP header                         │
      ╞════════════════════════════════════╡ ◄─ the QUIC packet starts here,
    1 │ first byte of the header           │    at most 1452
 ≤ 20 │ connection ID                      │
  ≤ 3 │ packet number                      │
      ├────────────────────────────────────┤ ◄─ encrypted from here
    1 │ type of the content                │
  ≤ 2 │ request number                     │
    1 │ MASQUE mark                        │
      │ ┌────────────────────────────────┐ │
 1408 │ │ the whole packet of the tunnel │ │ ◄─ this is the mtu
      │ └────────────────────────────────┘ │
   16 │ encryption tag                     │
      └────────────────────────────────────┘

 1 + 20 + 3 + 1 + 2 + 1 + 1408 + 16 = 1452
 1452 + 8 + 40 = 1500 — the usual packet size of a network
```

"≤" marks a field of variable length; the largest length possible for
`masque-client` is taken. The AEAD encrypts from the type of the content to the
end; the packet number and part of the first byte are masked separately (header
protection, RFC 9001 §5.4), which adds no bytes.

### Every byte and its proof

| Part | Smallest – largest | Taken | Left | Standard | Code | Reachable, test |
|---|---|---|---|---|---|---|
| QUIC packet, the UDP payload | 1200 – 1452 | 1452 | 1452 | RFC 9000 §14: 40 bytes of IPv6 header (20 for IPv4) and 8 of UDP; 1500 − 40 − 8 = 1452 | `internal/protocol/protocol.go`, `MaxPacketBufferSize`; `connection.go`, `maxPacketBufferSize` | yes; the size test: a 1452-byte payload |
| first byte of the header | 1 | 1 | 1451 | RFC 9000 §17.3.1: 8 bits of form, flags and packet number length | `internal/wire/short_header.go`, `AppendShortHeader` | always; the size test |
| connection ID | 0 – 20, chosen by the server | 20 | 1431 | RFC 9000 §17.3.1: 0..160 bits; §19.15: a new one is 1 to 20 bytes | `internal/protocol/protocol.go`, `MaxConnIDLen`; `internal/wire/short_header.go`, `ShortHeaderLen` | yes, WARP: 20 (seen in open headers, see below); the size test with 4 and 20 |
| packet number | 2 – 4; the standard also allows 1 | 3 | 1428 | RFC 9000 §17.1: 1 to 4 bytes, by the distance to the last acknowledged packet | `internal/protocol/packet_number.go`, `PacketNumberLengthForHeader`; `internal/ackhandler/sent_packet_handler.go`, `PeekPacketNumber` | 2 and 3 yes, 4 no, see [below](#packet-number-3-bytes-and-4); the size test with 2 and 3 |
| encryption tag | 16 | 16 | 1412 | RFC 9001 §5.3: 16 bytes for every cipher suite QUIC allows | `packet_packer.go`, `maybeGetShortHeaderPacket` (`sealer.Overhead()`) | always; the size test |
| type of the content: DATAGRAM frame | 1 | 1 | 1411 | RFC 9221 §4: 0x30 or 0x31, one byte as a varint (RFC 9000 §16) | `internal/wire/datagram_frame.go`, `Append`, `Length` | always; the size test |
| length of the frame | 0 – 2 | 0 | 1411 | RFC 9221 §4: without the LEN bit the field is absent and the data runs to the end of the packet | `packet_packer.go`, `composeNextPacket`: clears `DataLenPresent` when the frame does not fit with the field, and for the last frame of a packet | the field appears only when there is room for it; the size test |
| request number: quarter stream ID | 1, 2, 4 or 8 | 2 | 1409 | RFC 9297 §2.1: the stream ID divided by 4, a varint; RFC 9000 §16: 1 byte up to 63, 2 up to 16383, 4 above | `http3/conn.go`, `sendDatagram` | 1 and 2 yes, 4 no because of R5; the size test on requests 0 and 64, `TestLXHTTP3RequestLimit`, `TestLXHTTP3RequestLimitVarint` |
| MASQUE mark: context ID | 1 | 1 | 1408 | RFC 9484 §6: 0 for an IP packet, a varint, one byte | this repository, `transport/http/capsule.go`, `PrependContextID` | always; the size test |

1452 − 1 − 20 − 3 − 16 − 1 − 0 − 2 − 1 = **1408**.

By the lengths that vary in practice, with a 20-byte connection ID:

| Request number, from 0 | Packet number of 2 bytes | Packet number of 3 bytes |
|---|---|---|
| 0 – 63 | 1410 | 1409 |
| 64 – 16383 | 1409 | **1408** |

### What is not in the sum

- **1452 is not the path MTU.** It is the largest UDP payload the library sends at
  all: a path of 1500 gives an IP packet of 1500 over IPv6 and 1480 over IPv4, and
  a path with a larger MTU does not raise it. A path that carries less is
  [197](../197-MASQUE_PATH_PROBE/SPEC.md).
- **Limits announced by the server.** `max_udp_payload_size` (RFC 9000 §18.2) and
  `max_datagram_frame_size` (RFC 9221 §3) can be smaller than ours. For WARP
  the second is at least 1413: the packet of 1410 bytes made a frame of that size
  and passed; at the limit the frame is 1412. A server that announces less is
  outside this calculation.
- **Other frames in the same packet**, an ACK for example (RFC 9221 §5 allows
  it). A datagram that does not fit because of them waits for a later packet
  (`composeNextPacket`); the limit does not change. After more than 10 such
  delays in a row (`DatagramFrameMaxPeekTimes`) the library drops the datagram.
- **PADDING.** Added only to a payload shorter than 4 bytes together with the
  packet number (`packet_packer.go`, `appendShortHeaderPacket`).

### Packet number: 3 bytes and 4

`PacketNumberLengthForHeader` takes the distance from the last acknowledged packet
to the one being sent (before the first acknowledgement, all packets sent): 2 bytes
below 2^15 = 32768, 3 below 2^23 = 8388608, 4 from there. It never takes 1 byte.

- **3 bytes are reachable.** The library stops sending new data at
  `MaxOutstandingSentPackets` = 40000 tracked packets
  (`internal/protocol/params.go`; `sent_packet_handler.go`, `SendMode`), which is
  above 32768. It takes many packets in flight or acknowledgements that stop
  coming: at a round trip of 300 ms, about 110000 packets a second. The size
  test does it: the server stops answering, the client sends 32868 packets.
- **4 bytes are not.** At `MaxTrackedSentPackets` = 50000 the library sends
  nothing at all. The count covers the whole range of numbers from the oldest
  tracked packet, packets with only an ACK included
  (`internal/ackhandler/sent_packet_history.go`, `checkPacketNumberUse`, `Len`),
  and no more than 19 of those go in a row (`MaxNonAckElicitingAcks`). Without
  acknowledgements a packet leaves the count only at a probe timeout, one or two at a
  time, and the timeouts grow. So the distance stays near 50000, about 168 times
  below 2^23.

**When 1408 becomes too much.** With `Config.ChromeParrot` the library sizes the
packet number as Chrome does (`shortPacketNumbers`,
`PacketNumberLengthForHeaderChrome`): 1, 2 or 4 bytes, 4 from a distance or a
congestion window of 16384 packets. `masque-client` does not set it. If it is turned
on for `masque-client`, the limit becomes 1452 − 1 − 20 − 4 − 16 − 1 − 0 − 2 − 1 =
**1407**.

### Two size checks in quic-go

1. **On entry to the queue**: `connection.go`, `SendDatagram`, against
   `estimateMaxPayloadSize` = 1452 − 1 − 20 − 16 = 1415. It subtracts the first
   byte, 20 bytes of connection ID whatever the real length is, and the tag. The
   packet number and the frame type are not subtracted. A larger datagram gets
   `DatagramTooLargeError`.
2. **When the packet is built**: `packet_packer.go`, `maybeGetShortHeaderPacket` and
   `composeNextPacket`, with the real header and the frame type. A datagram that does
   not fit into an empty packet is removed from the queue; the only trace is a qlog
   event, the caller gets no error.

The former limit of 1412 came from the first check: 1415 − 2 (quarter stream ID) −
1 (context ID) = 1412. The missing 4 bytes, 3 of the packet number and 1 of the frame
type, give 1408. The packets between the two checks, 1411 to 1413 on a fresh
connection, are the ones that vanished silently.

With a connection ID shorter than 20 bytes the first check is the stricter one: with
4 bytes a packet of 1426 would fit, and 1413 is the most it lets through (1412 from
request 64). Both are above 1408.

### Match with the measurement

On the board against a live WARP, 2026-12-22, over HTTP/3: an inner packet of 1410
bytes passes and makes a UDP payload of 1452; 1411 and 1412 do not pass. The same
table for a fresh connection, with a packet number of 2 bytes and a request number of
1: 1452 − 1 − 20 − 2 − 16 − 1 − 0 − 1 − 1 = **1410**.

The length of the WARP connection ID was read from the open headers on the relay,
2026-12-22, 4 connections: 20 bytes in all 23 long headers from the server. The first
short packet of the client carries that ID, then the client changes once to another
one, also of 20 bytes. The measurement agrees: 1452 − 1410 = 42 bytes of headers, minus
1 + 2 + 16 + 1 + 0 + 1 + 1 = 22, leaves 20.

### Result

The limit is **1408**, the worst case, not the measured 1410. A connection starts at
1410 and loses a byte at request 64 and another when 32768 packets are not
acknowledged. The MTU is set once, when the tunnel opens (R2), so a larger number would
lose full-size packets silently later in the life of the connection. The price is 2
bytes per packet on a fresh connection.

## IPv6 through WARP: only whole packets

WARP loses IPv6 packets split into fragments, so a packet larger than the endpoint's
`mtu` does not get through over IPv6. This is a property of WARP, not of the limit of
1408, and it sets a lower bound for a useful `mtu`. Measured on the board, 2026-12-22.

### Proof

The same requests, ping and DNS over UDP, to 9 addresses; a packet of 1298 bytes sent as
1280 + 74, the fragments built by the same probe on every path:

| Path | Fragmented IPv6 | Whole IPv6, 1280 bytes |
|---|---|---|
| without WARP | 20/20 | — |
| WARP over HTTP/3, `mtu` 1280 | 0/20 | 10/10 |
| WARP over HTTP/2, `mtu` 1280 | 0/20 | 10/10 |

- With `mtu` 1360 the same fragments are lost too: 0/10 over each version.
- Fragmented IPv4 passes: 16/16 without WARP, over HTTP/3 and over HTTP/2.
- The core fragments correctly: 34 packets reassembled by a separate parser on a
  loopback server, over HTTP/3 and HTTP/2, no errors in length, offsets, flags,
  identification or checksum.

### Effect

QUIC over IPv6 with a first packet above 1232 bytes of payload (1280 − 48) does not come
up. Chrome sends 1250, a packet of 1298 bytes; quic-go sends 1280, a packet of 1328.

| Traffic over IPv6 | `mtu` 1280 | `mtu` 1360 |
|---|---|---|
| QUIC, first packet 1250, through a proxy inbound | 0/6 | 6/6 |
| QUIC, first packet 1250, through TUN with the default MTU or 1500 | 0/6 each | 6/6 each |
| QUIC, first packet 1250, through TUN with MTU 1280 | 0/6 | 0/6 |
| QUIC, first packet 1280, through a proxy inbound, over HTTP/3 and HTTP/2 | 0/3 each | 3/3 each |
| TCP, over HTTP/3 and HTTP/2 | 3/3 each | 3/3 each |

- Through a proxy inbound the core splits the packet and WARP loses the fragments.
- Through TUN with an MTU above the packet the core answers with an ICMPv6 "packet too
  big"; the test client (quic-go) does not lower its packet and times out.
- Through TUN with MTU 1280 the system refuses the packet at once (`message too long`), so
  the endpoint's `mtu` does not matter.
- A packet of 1328 bytes passes with `mtu` 1328 (6/6) and does not with 1298 and 1280
  (0/6 each).

### What it asks of the configuration

The core has one way out: an `mtu` of the endpoint not smaller than the packet. The MTU of
the TUN interface must not be smaller than the packet either. The price over HTTP/3 is the
path to the server: `mtu` + 51 + 28 bytes over IPv4 and `mtu` + 51 + 48 over IPv6.

| `mtu` | Path, IPv4 server | Path, IPv6 server |
|---|---|---|
| 1280 | 1359 | 1379 |
| 1300 | 1379 | 1399 |
| 1360 | 1439 | 1459 |

A WARP node without `mtu` therefore works with 1300 (R9), the owner's decision of
2026-12-22: it carries the first packet of Chrome, 1298 bytes, and costs 20 bytes of the
path. On the board, HTTP/3, first packet 1250, through TUN with the default MTU and with
1500: 12/12 with `mtu` 1300 and 12/12 with 1298. quic-go with its 1328 bytes needs a
larger `mtu` set by hand.

On a narrow path 1300 is no worse than 1280. The board, live WARP, IPv4 server, HTTP/3, no
path probe, 1 MB 6 times; IPv4 passes 6/6 in every cell:

| Path | IPv6, `mtu` 1280 | IPv6, `mtu` 1300 |
|---|---|---|
| 1280, 1340, 1359, 1360 | 0/6 | 0/6 |
| 1361, 1370, 1379, 1380, 1381, 1400, 1500 | 6/6 | 6/6 |

The threshold is the same because WARP lowers TCP segments to fit the path, but not below
1280 bytes over IPv6 ([197](../197-MASQUE_PATH_PROBE/SPEC.md)). The difference shows when
the network loses fragments of the outer packets: on paths of 1359 and 1370 the node with
1300 goes over to HTTP/2 in 6.9 s and everything passes; the node with 1280 stays on
HTTP/3, where everything passes on 1370 and IPv6 hangs on 1359.

## Behaviour

| Before | Now |
|---|---|
| `mtu` from the config goes to the stack over any HTTP version; packets above the HTTP/3 limit are refused or dropped one by one, silently | While the tunnel is over HTTP/3 the endpoint's MTU is at most 1408; over HTTP/2 it is `mtu` from the config |
| A WARP node (`profile: cloudflare`) without `mtu` works with 1280 | It works with 1300 |

Rules:

- **R1.** The limit is a fixed 1408 ([calculation](#limit-calculation)), the smallest
  number a connection can come to under R5, not 1410 for a fresh connection: the
  value must not change while a connection lives.
- **R2.** The MTU is set when the tunnel opens, before the first packet, and
  again on every opening. It is not lowered after a refusal.
- **R3.** The MTU follows the HTTP version of the tunnel. When the endpoint
  reopens the tunnel over another version, the MTU becomes
  `min(mtu, 1408)` for HTTP/3 and `mtu` for HTTP/2 and HTTP/1.1.
- **R4.** `mtu` at or below 1408, both defaults included, is not changed, and
  nothing is logged.
- **R5.** A QUIC connection does not open a request with a number of 16384 or
  more: the endpoint opens a new QUIC connection for it. So 1408 always fits.
  Every request opened on the connection counts, not only tunnel openings; the
  old connection is not cut, it closes when its last request ends.
- **R6.** The rule applies to every `masque-client` endpoint, with or without
  `profile: cloudflare`: the limit belongs to the QUIC library, not to WARP.
- **R7.** The packet size of nodes above the endpoint (`lx.detour.mtu_align`:
  through `detour`, a group or a chain) is counted from `min(mtu, 1408)` when
  HTTP/3 is available to the endpoint (`version` not set or 3), and from `mtu`
  with `version` 2 or 1. The size is computed once at start, and the tunnel can
  move between HTTP/3 and HTTP/2 later, so the smaller number applies over
  HTTP/2 too. The endpoint's own `mtu` is not changed by this rule. The reason in
  the alignment line reads `warp[masque-client] mtu 1440, HTTP/3 limit 1408`.
- **R8.** A packet above 1408 that still reaches the tunnel over HTTP/3 is
  answered with an ICMP "packet too big" that names 1408. Such packets come from a
  forwarded flow that began over HTTP/2: it keeps the MTU of that time.
- **R9.** With `profile: cloudflare` and no `mtu` the endpoint works with 1300, over
  HTTP/3 and HTTP/2. The first outer QUIC packet (`mtu` + 51 = 1351) and the packet
  size of the nodes above follow it; with a path probe the packet is 1352 and the
  full-size ping 1310 ([197](../197-MASQUE_PATH_PROBE/ALGORITHM.md#21-the-ping-and-the-quic-packet-for-warp)). Any `mtu` written
  in the config applies as it is, 1280 included. Without the profile and in
  `masque-server` the default stays upstream's 1280. The profile fills the value in
  before the endpoint is created, so upstream files have no insertion for it. For
  `lx.detour.mtu_align` it is a default, not a written value: `fill` may lower it.

The log, level WARN, when the limit lowers the MTU:

```
mtu 1440 exceeds the HTTP/3 limit, using 1408
```

One line per opening of the tunnel over HTTP/3.

## Not covered

- A path between the device and the server that does not carry full-size QUIC
  packets: [197](../197-MASQUE_PATH_PROBE/SPEC.md).
- The endpoint `masque-server`.
- The 1.14 line.

## Acceptance

1. `mtu: 1440`, tunnel over HTTP/3: the stack's MTU is 1408, the log has the WARN line once.
2. `mtu: 1440`, tunnel over HTTP/2 (`version: 2`): the stack's MTU is 1440, no line.
3. `mtu: 1440`, `version: 3`, HTTP/3 fails and the endpoint falls back to HTTP/2: MTU 1440; back on HTTP/3 — 1408.
4. `mtu: 1280`, and `mtu` unset without the profile: MTU 1280 over both versions, no line.
5. A QUIC connection that has opened 16384 requests (numbers 0–16383) is replaced by a new one for the next request.
6. On the board against a live WARP, `mtu: 1440` over HTTP/3: a UDP datagram that makes a 1408-byte inner packet passes; the log has the WARN line. **Done 2026-12-22, build `bb7970407`:** `mtu` 1440 became 1408, one WARN line; the packet of 1408 bytes passed 6/6 on a fresh connection and 6/6 after 20 MB in the same tunnel (IPv4 and IPv6); with a list of probe addresses the tunnel stays on HTTP/3.
7. `mtu: 1440`, `version` not set or 3: a hysteria2 node above gets `initial_packet_size` 1380 for an IPv4 server and 1360 for an IPv6 one, a WireGuard node `mtu` 1348 and 1328, directly and through a group; with `version` 2 or 1, for IPv4 — 1412 and 1380. With `mtu` at or below 1408 nothing changes.
8. `mtu: 1440`, tunnel over HTTP/3, forwarded packets of 1409, 1412 and 1440 bytes: each gets an ICMP "packet too big" with 1408; a packet of 1408 bytes passes.
9. `profile: cloudflare` without `mtu`: MTU 1300 over both versions, the first outer QUIC packet 1351, a hysteria2 node above 1272 for an IPv4 server and 1252 for an IPv6 one. With `mtu: 1280` written: 1280, 1331, 1252 and 1232.

## Removal condition

Upstream itself limits the MTU of `masque-client` over HTTP/3 and the request
number of an HTTP/3 connection. Then the three lx files and their insertions are
removed; `common/lxmtu/masque_h3.go` stays, with upstream's number. On every merge of `upstream/stable` look at how
`protocol/masque/client.go` passes `MTU` to the tunnel and the stack, and at
`acquire` and `dialConn` in `transport/http/client_h3.go`.

The default of 1300 (R9) is separate: `warpMTU` and `MTUByProfile` in
`option/masque_client_lx.go` and one `// lx:` block in `common/lxmtu/graph.go`. It is
removed when WARP starts to pass fragmented IPv6, or when upstream's own default is
1300 or more.

## Related

- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client` with the WARP layer.
- [120](../120-MTU_ALIGN/SPEC.md) — MTU alignment of nested tunnels; R7 sets what a `masque-client` carries in it.
