# SPEC: 196 — MASQUE_H3_MTU_LIMIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a `masque-client` endpoint over HTTP/3 accepts an `mtu` it cannot carry and says nothing ([issue #100](https://github.com/Leadaxe/sing-box-lx/issues/100)) |
| Status | I (implemented) on the 1.15 line only, in releases since `v1.15.0-lx.1-rc.9`; the current text is the [copy in the `lx-1.15` branch](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md). The 1.14 line has no code: `masque-client` does not exist there |
| Source | the owner's decisions of 2026-12-21 ([HISTORY](HISTORY.md)); a run on the NanoPi board against a live WARP 2026-12-21 |
| Lines | 1.15 (`lx-1.15`) only: the endpoint `masque-client` exists there |

## Problem

Over HTTP/3 one inner IP packet travels as one QUIC datagram. The QUIC library
does not send a packet larger than 1452 bytes, and the headers take up to 44 of
them, so an inner packet has at most 1408 bytes. Every byte is counted in the
[calculation of the `lx-1.15` copy](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md#limit-calculation).
A larger datagram can pass the size check of the library and then be dropped
without an error. Over HTTP/2 there is no such limit: packets go as capsules in a
stream.

The endpoint hands `mtu` from the config to the network stack as it is. With
`mtu` above the limit:

- an inner packet above the limit is refused inside the core or dropped without an
  answer. On a refusal the sender gets an ICMP "packet too big". TCP lowers its segment size and goes on, so
  pages and downloads work;
- traffic that does not react to that answer (UDP with large datagrams, forwarded
  packets of other devices) loses every large packet;
- the log has no line about it at any level.

Measured on the board, `masque-client` to a live WARP over HTTP/3, `mtu` 1280,
1413 and 1440, a small page, a 2 MB download and a 1 MB upload, IPv4 and IPv6,
3 runs each: 53 cells of 54 passed, with no line about the packet size in the
debug log. One cell (`mtu` 1413, upload, IPv6, first run) timed out; the cause is
not known.

## Behaviour

| Before | Now |
|---|---|
| `mtu` from the config goes to the stack over any HTTP version; packets above the HTTP/3 limit are refused one by one, silently | While the tunnel is over HTTP/3 the endpoint's MTU is at most 1408; over HTTP/2 it is `mtu` from the config |

Rules:

- **R1.** The limit is a fixed 1408, not 1410 for a fresh connection: the value
  must not change while a connection lives.
- **R2.** The MTU is set when the tunnel opens, before the first packet. It is
  not lowered after a refusal.
- **R3.** The MTU follows the HTTP version of the tunnel. When the endpoint
  reopens the tunnel over another version, the MTU becomes
  `min(mtu, 1408)` for HTTP/3 and `mtu` for HTTP/2.
- **R4.** `mtu` at or below 1408, the default 1280 included, is not changed, and
  nothing is logged.
- **R5.** A QUIC connection does not open a request with a number of 16384 or
  more: the endpoint opens a new QUIC connection for it. So 1408 always fits.
- **R6.** The rule applies to every `masque-client` endpoint, with or without
  `profile: cloudflare`: the limit belongs to the QUIC library, not to WARP.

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
4. `mtu: 1280` and `mtu` unset: MTU 1280 over both versions, no line.
5. A QUIC connection that has opened 16384 requests (numbers 0–16383) is replaced by a new one for the next request.
6. On the board against a live WARP, `mtu: 1440` over HTTP/3: a UDP datagram that makes a 1408-byte inner packet passes; the log has the WARN line.

## Removal condition

Upstream itself limits the MTU of `masque-client` over HTTP/3. Then the lx file
with the limit and its insertion in `protocol/masque/client.go` are removed. On
every merge of `upstream/stable` look at how `protocol/masque/client.go` passes
`MTU` to the tunnel and the stack.

## Related

- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client` with the WARP layer.
- [120](../120-MTU_ALIGN/SPEC.md) — MTU alignment of nested tunnels.
