# SPEC: 191 — QUIC_REFUSAL_MEMORY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: a QUIC connection refused by a rule on the domain gets through when the client repeats it |
| Status | I (implemented) — rule tests under `-race`, reproduced with real fragments of a Chromium ClientHello. Not checked: on the emulator and on a device (acceptance item 8). Released in `v1.14.10-lx.57` |
| Source | an L×Box emulator check 2026-12-19: a site with a Reject rule on its domain opened in Chrome 4 times of 4; the same in the released L×Box 2.26.5 (core v1.14.9-lx.54). The owner's decisions of 2026-12-19: remember the refused connection by the source and destination address and port for 30 seconds, no option |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Problem

The log of L×Box 2.26.5, rule `rule_set → reject` on `example.com`, `sniff`
first with a 300 ms timeout:

| Time | What happened |
|---|---|
| 31.374 | Chrome, QUIC, `172.16.0.1:42804 → 104.20.23.154:443`: the ClientHello comes in two packets, the domain is read in 10 ms, the rule refuses |
| 32.428 | the same four values: Chrome repeats the attempt; the core starts a new session, gets one fragment and waits for the rest |
| 32.733 | 300 ms are over, the domain is unknown, no rule on the domain matches, the session goes to the tunnel |

A UDP refusal leaves nothing behind: the session is closed, and the next packet
with the same addresses is a new connection for the rules. A client that has
already sent its ClientHello repeats only a part of it, so the second judgement
has no domain. The page then opens, and the user's ban does not hold.

Only QUIC is affected: its first message is split between packets. Rules on an
IP address, a port or an application answer the same way every time. TCP repeats
the whole ClientHello and was refused every time in the same log.

## Behaviour

| Before | Now |
|---|---|
| A repeat of a refused QUIC connection is judged from scratch and may get through | A refused QUIC connection is remembered by source address and port, destination address and port; everything with the same four values is refused at once, without sniffing, until 30 seconds pass without a new attempt |

- Every repeat starts the 30 seconds again.
- The answer is given by the same rule: its method, its match counter and its protection from floods work as for a first attempt.
- A connection that differs in any of the four values is judged by the rules as before.
- Only a refusal by a `reject` rule after the core has recognised QUIC. Other UDP
  and TCP do not change.
- A restart of the core or a config reload starts with an empty memory.
- There is no option.

What a user notices: a site banned by domain no longer opens over QUIC; the
browser falls back to TCP, where the rule refuses too. If a rule set, the mode or
a group, or the network changes so that the connection would now be allowed, an attempt already
refused stays refused until its client is silent for 30 seconds or takes another
port.

## Not covered

- A first attempt whose ClientHello did not arrive in full within the sniff
  timeout (packet loss, a very slow client). There is no refusal to remember yet;
  the connection goes on without a domain, as before.
- Encrypted ClientHello: the core sees the public name, not the site.
- Inbounds that give every session the address of the client's connection
  (`hysteria2`, `tuic`): all QUIC connections of one client to one address and port
  share an entry. While a banned site is being tried, and 30 seconds after, another
  site on the same address is refused over QUIC for that client; it takes TCP. Behind
  the tun every program has its own port.

## Acceptance

1. A refused QUIC connection repeated with one fragment is refused; the outbound is not dialled.
2. A repeat within 30 seconds moves the limit; after 30 seconds of silence the connection is judged by the rules.
3. Another source port, destination, or inbound is judged by the rules.
4. Refusals of other UDP, and refusals before sniffing, leave no entry.
5. The memory does not grow over 1024 entries.
6. A refusal of the early pass (the whole ClientHello in one packet) is remembered too, except in the `auto_redirect` queue.
7. A connection test neither writes nor reads the memory.
8. On the emulator: L×Box, a Reject rule on `example.com`, Chrome — the page does not open; a site without a rule opens over QUIC.

## Removal condition

Upstream itself keeps the verdict of a refused UDP session, or does not let a
QUIC session with an incomplete ClientHello past rules on the domain. Then
`route/udp_refusal_lx.go` and its insertions in `route/route.go` are removed. On
every merge look at `routePacketConnection`, `actionSniff` and the UDP part of
the sing-tun dispatcher.

## Related

- [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) — sniffers of the first packet.
