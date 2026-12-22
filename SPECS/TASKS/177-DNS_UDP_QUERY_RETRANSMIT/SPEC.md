# SPEC: 177 — DNS_UDP_QUERY_RETRANSMIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: one lost UDP datagram makes a DNS query hang for the whole 10 s timeout |
| Status | I (implemented) — rule tests under `-race`; checked on the NanoPi stand against the real loss (2026-12-08), see [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md). Released in `v1.14.8-lx.51`, rule R5a in `v1.14.9-lx.54` |
| Source | the NanoPi runs of the upstream syncs: [sync v1.14.7, §10](../051-UPSTREAM_MERGES/HISTORY.md#sync-171), [sync v1.14.8 + 5, §10](../051-UPSTREAM_MERGES/HISTORY.md#sync-177) |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Contents

- [Problem](#problem)
- [How upstream works](#how-upstream-works)
- [Why it is a defect and not a design choice](#why-it-is-a-defect-and-not-a-design-choice)
- [Contract](#contract)
- [Scope](#scope)
- [The loss on the stand](#the-loss-on-the-stand)
- [Implementation](#implementation)
- [Removal condition](#removal-condition)
- [Acceptance](#acceptance)
- [Not checked](#not-checked)

## Problem

A DNS server of type `udp`. A client asks for a name; the datagram with the
query, or the one with the answer, is lost on the way. The query stays
unanswered for 10 seconds and ends with `context deadline exceeded`.

The client cannot help itself. A browser or `nslookup` repeats the question
after a couple of seconds, but the core merges identical questions: the
repeated one is not sent to the server, it waits for the first. Everyone who
asks for that name waits the 10 seconds and gets an error, or an answer after
the timeout — in practice a failed lookup, because clients do not wait that
long.

On the stand, in the run of the v1.14.7 sync, this happened on 9 cold starts
of 10: `nslookup` sends A and AAAA at once, one of the two
is answered in milliseconds, the other hangs for 10 s.

## How upstream works

The code is the same on `lx` without the fix and on pure
`upstream/stable` (`8c1ccdcbf`).

- The UDP transport writes a query once and waits for the answer until the
  deadline of the query (`C.DNSTimeout`, 10 s). `UDPTransport.Exchange` and
  `ExchangeAsync` in `dns/transport/udp.go` make a single exchange through
  the multiplexer; the only write is `writePooled` in
  `queryMultiplexer.exchangeAsync` (`dns/transport/multiplexer.go`). Nothing
  sends the query again.
- The DNS client parks an identical question behind the exchange that is
  still waiting: `cacheLock.LoadOrStore` in `dns/client.go`, then a wait on
  the channel of the first exchange. The retransmissions of the client's own
  stub resolver therefore never reach the server.
- Queries the core makes for itself — resolving the address of an outbound's
  server — have no stub resolver behind them at all.

Each of the two decisions is reasonable alone: "the transport sends once, the
client will repeat" and "identical questions are merged so they are not sent
twice". Together they leave a loss without a retry: the merging assumes the transport is
reliable, the transport assumes somebody else repeats. For DoH and DoT the
merging is right; for UDP nobody repeats.

## Why it is a defect and not a design choice

### The standards require retransmission

| Requirement | Source | Upstream | With this fix |
|---|---|---|---|
| Queries sent over UDP may be lost, so a retransmission strategy is required | RFC 1035 §4.2.1 | no retransmission | rules R2, R3 |
| A resolver MUST implement retransmission controls and MUST bound the resources spent on a single request | RFC 1123 §6.1.3.3 (1) | — | three retransmissions at most, all inside the deadline of the query |
| After several retransmissions without a response an implementation MUST give up and return a soft error | RFC 1123 §6.1.3.3 (2) | error at the deadline | the same error at the same moment |
| The retry interval of a UDP query SHOULD follow an exponential backoff and SHOULD have upper and lower bounds | RFC 1123 §6.1.3.3 (5) | — | 1 s, 2 s, 4 s |
| A resolver that retransmits should be able to use a response from any of the transmissions | RFC 1035 §7.3 | — | rule R4 |
| A truncated UDP answer is retried over TCP | RFC 1123 §6.1.3.2 | done | unchanged |

None of these sections makes an exception for a resolver whose own client
retransmits.

Where the fix departs from the recommendations, and why:

- **The first interval is 1 s.** RFC 1035 §4.2.1 recommends a minimum of
  2–5 s, the implementation note of RFC 1123 §6.1.3.3 (5) — no less than 5 s
  when no round-trip time is measured. Both figures are from 1987–1989 and
  guard authoritative servers against aggressive resolvers. Here the query
  goes to the one resolver the user configured; the price is one extra
  datagram per unanswered query after a second of silence, three at most.
  With a 5 s interval a lost datagram would still cost 5 s, and most clients
  have given up by then.
- **Other servers are not tried first** (RFC 1035 §4.2.1 recommends trying
  other addresses before repeating to the same one). A transport has one
  address; choosing between servers is the job of the DNS rules and of the
  [DNS group](../../FEATURES/013-DNS_GROUP/FEATURE.md), and it is not changed.
- **No round-trip statistics.** The intervals are fixed.

### The consequence is out of proportion

A lost datagram is an ordinary event on Wi-Fi, on a mobile network, inside a
tunnel. Here it costs 10 seconds to everyone waiting for the name.

### It is reproduced by a test on pure upstream

A fake server stays silent on one datagram and answers everything else at
once. The query hangs until its deadline, and a repeated identical question
waits behind it. The tests are red on `lx` without the fix and on
`upstream/stable`.

## Contract

1. A query is sent as before. If the answer arrives within a second, nothing
   changes on the wire: one datagram.
2. If there is no answer after 1 s, the transport sends the same question
   again over the same connection. The first attempt keeps waiting.
3. The next retransmissions follow after 2 s and after 4 s. Datagrams leave
   at 0, 1, 3 and 7 s; three retransmissions at most.
4. The first answer wins, whichever attempt it belongs to. The other attempts
   are cancelled, the caller gets one answer.
5. The caller sees an error only from the first attempt or from the deadline.
   One error arrives earlier than upstream's: if a retransmission cannot be
   written to the socket, upstream's multiplexer drops the connection, and the
   query ends with that connection error at once instead of waiting for the
   deadline. A reset of the connection pool under the first attempt is not an
   error: the attempt is sent again at once over the new connection, three
   times at most (rule R5a; upstream ends the query with
   `use of closed network connection`).
6. A truncated answer is retried over TCP, as before.

What does not change:

- the timeout of a query: a dead server gives the same error at the same
  moment, at the price of up to three extra datagrams per query;
- the merging of identical questions in the DNS client: those who wait are
  released together with the answer — after a second, not after ten;
- a connection test with `fresh=true`
  ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)): it does not retransmit, so the
  measurement stays clean.

No config keys, build tags or dependencies.

## Scope

Only DNS over plain UDP: the `udp` server type and every transport built on
the same code — `local` when it talks to the system's servers itself, `dhcp`,
the `resolved` service, and the DNS transports of Tailscale, OpenVPN and
OpenConnect. A `udp` member of a DNS group is covered as any other `udp`
server.

Not touched: `tcp`, `tls`, `https`, `h3`, `quic`. There the lower layer —
TCP or QUIC — retransmits lost packets itself, and a lost packet costs a
fraction of a second, not the timeout.

The fix does not prevent the loss itself: it cuts its price from 10 seconds to
one.

## The loss on the stand

The stand resolved through `udp 1.1.1.1` via `direct`. A probe written in
plain Go, without sing-box, repeated what the core does — a fresh UDP socket,
A and AAAA back to back — and a packet capture on the interface counted
queries and answers.

- Both queries leave the interface, one answer comes back; the loss is
  beyond the board. Not once did a query fail to leave or an answer fail to
  reach the socket.
- It happens only for `1.1.1.1:53` and `8.8.8.8:53`. Queries to these
  addresses are answered by another resolver: a transparent
  DNS interceptor above the board — by indirect signs on the provider's side;
  the router was not inspected. Other resolvers, other ports and the
  gateway's own DNS lose nothing.
- A and AAAA sent from two separate sockets are both answered. A pause
  between the two queries only postpones the loss to the next back-to-back
  pair.
- In the runs of 2026-12-08 a datagram was lost in 14 of 15 cold starts, each
  time the first of the pair. In the six starts with the fix the same
  question, sent again a second later from the same socket, was answered in
  12 ms.

Sending every query from its own socket was considered as a cure for this
loss and rejected by the owner: it treats one interceptor rather than loss in
general, costs file descriptors and ports, and changes upstream's multiplexer.
For stands and generated configs the advice is not to send plain UDP to port
53 of public resolvers through `direct`.

## Implementation

- `dns/transport/udp_retransmit_lx.go`: the retransmission around a single
  multiplexer exchange.
- `dns/transport/udp.go`: two inserts `// lx: SPEC 177` — `Exchange` and
  `ExchangeAsync` call the wrapper in place of the multiplexer.
- The interval and the limit are package variables, so that the tests can
  shorten them; there is no config key behind them.
- `dns/transport/multiplexer.go`, `conn_pool.go` and `dns/client.go` are not
  changed.

## Removal condition

Upstream starts retransmitting an unanswered UDP query itself (check
`dns/transport/udp.go` and `multiplexer.go` on each merge). Then remove
`udp_retransmit_lx.go`, the two inserts and the tests; before removing, run
the lost-datagram tests against the upstream code.

## Acceptance

1. Each rule of [ALGORITHM.md](ALGORITHM.md) has a test with the rule's
   number in its name; all green under `-race`.
2. `TestLxUDPLostDatagramOfFirstPair` and
   `TestLxDNSClientRetryAfterLostDatagram` are red without the fix and on
   `upstream/stable`, green with it.
3. `TestLxUDPFirstPair`, `TestLxUDPFirstPairAsync` and
   `TestLxUDPFirstPairLargeEDNS0` stay green: a pair of simultaneous queries
   on a fresh connection is not lost by the transport.
4. The whole `./dns/...` is green; `go vet` of the package for linux, windows
   and darwin; the core builds with `LX_TAGS`.
5. The stand of the [v1.14.8 + 5 sync run, §10](../051-UPSTREAM_MERGES/HISTORY.md#sync-177)
   with `udp 1.1.1.1`: the first A query after a cold start is answered in
   about a second, without `context deadline exceeded` in the log.

## Not checked

- Two losses in a row on a real network (the answer after 3 s) and a silent
  server on a real network: covered by the rule tests only.
- The transports built on the same code — `local`, `dhcp`, `resolved`, the
  DNS of Tailscale, OpenVPN and OpenConnect — were not run live; the stand
  used the `udp` server type.
- After the answer the stand watched the core for about two seconds. That
  nothing more is sent at the 3rd and the 7th second once an answer has won
  is shown by the rule tests only.
- Windows: `go vet` only. The unit tests ran on darwin; on Linux lx-ci runs
  them after the push. The stand is linux/arm64.
- A device behind the L×Box app.
