# ALGORITHM: 177 — retransmission of an unanswered UDP DNS query

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

The rules by which the UDP DNS transport sends a query again when no reply
has arrived. Approved by the owner on 2026-12-08. Context and rationale —
[SPEC.md](SPEC.md).

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Parameters](#3-parameters)
- [4. Rules](#4-rules)
- [5. Invariants](#5-invariants)
- [6. Traces](#6-traces)
- [7. Rule tests](#7-rule-tests)
- [8. What to check in the code](#8-what-to-check-in-the-code)

## 1. Model

The transport sees:

- the moment it sent the query;
- the replies that arrived over the shared connection, and which send each one belongs to;
- the caller's deadline and cancellation of the query;
- connection errors: a dial failure, a write error, a close and a read error.

The transport does not see:

- whether a datagram was lost or is still on its way;
- what exactly was lost — the query or the reply;
- whether the server is alive;
- the server's usual response time: it keeps no statistics.

## 2. Axioms

- A1. A UDP datagram may vanish in either direction without any signal.
- A2. A repeated query is harmless: a DNS query changes nothing on the server,
  and an extra reply is discarded.
- A3. The caller's deadline is a boundary: after it nothing is done for the query.
- A4. A reply to any send of the question is a valid reply to the question
  (RFC 1035 §7.3).
- A5. While the server answers faster than the interval, the query must look
  the same on the wire as upstream's.

## 3. Parameters

| Parameter | Value |
|---|---|
| `I` — the interval before the first retransmission | 1 s |
| the interval multiplier | 2 |
| `N` — the cap on retransmissions per query | 3 |
| the query deadline | unchanged: `C.DNSTimeout` (10 s) or the one set by the caller |

So the send moments are: 0, 1, 3, 7 s.

## 4. Rules

| No. | Condition | Action |
|---|---|---|
| R1 | A query arrives | Send one datagram over the transport's shared connection, as upstream does. Start a timer for `I` |
| R2 | The timer fired, the query is not finished | Send the same question once more over the transport's shared connection — as a new exchange, with its own identifier on the wire. The previous sends stay waiting for a reply |
| R3 | Retransmission number `k` is made | If `k < N`, start a timer for an interval twice the previous one. If `k = N`, start no more timers |
| R4 | A reply to any send arrives | The query is finished by this reply. Stop the timer, cancel the other sends. The caller gets the reply once |
| R5 | The first send ended with an error: a connection error, the deadline, a cancellation | The query is finished by this error. Stop the timer, cancel the other sends. Except R5a |
| R5a | The first send ended with `net.ErrClosed` (bare or wrapped as a write error), the query is not finished and its context is alive: the connection pool was reset under it (`UDPTransport.Reset` when a query raises the EDNS0 size, the router's reset of its transports) | Send the first send again at once, over the new shared connection. At most `N` such resends per query; after that, or with the context done, R5 applies. The timer of R2 and R3 is not touched |
| R6 | A retransmission could not be sent, but the connection is intact: no free identifier, the query is already cancelled | Discard the error. The query keeps waiting for the other sends; the next timer, if one is started, stays |
| R7 | The winning reply is truncated (TC) | Re-query over TCP, as upstream does. Retransmissions do not extend to the TCP exchange |
| R8 | The query came from a connection test with `fresh=true` ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)) | The upstream path without retransmissions: the test measures one connection |

A write error of a retransmission into the socket does not fall under R6. On a
write error upstream's multiplexer drops the connection, and all queries on it,
including the first send, get a connection error. The query finishes by R5 at
that moment. The multiplexer is not changed, so this stays as it is (trace T9,
test `TestLxUDPRetransmitT9WriteErrorEndsQuery`).

## 5. Invariants

- I1. The caller gets a result once: one reply or one error.
- I2. After the query is finished there are no timers and no new datagrams go
  out for it.
- I3. No more than `1 + N` = 4 datagrams go out per query, all before the deadline.
  Resends of R5a add at most `N` more, one per reset of the pool.
- I4. If the reply arrived before `I`, there is one datagram on the wire (A5).
- I5. While the connection is intact, the caller gets the same error at the same
  moment as with upstream: a retransmission produces no error and does not delay
  one (R5, R6). There is one exception: a retransmission that failed to write
  into the socket detects a dead connection before the deadline, and the query
  ends with a connection error at once, not waiting for the deadline (T9).
  A reset of the pool is not a failed connection: the query does not end with
  `net.ErrClosed` while its context is alive and the resends of R5a are not
  spent (T14). A closed transport fails each resend at once, so `Close` still
  ends the query without delay.
- I6. State lives within one query. There are no shared counters, statistics
  or memory between queries.
- I7. The merging of identical questions in the DNS client does not change:
  waiters get the same reply at the same moment as the first asker.

## 6. Traces

Time is in milliseconds from the arrival of the query. "→" — a datagram went
out, "←" — a reply arrived.

**T1. No losses** (R1, R4, I4).
`0 →`, `12 ←` — finished at 12. Datagrams: 1.

**T2. The query is lost** (R2, R4).
`0 →` (lost), `1000 →`, `1012 ←` — finished at 1012. Datagrams: 2.

**T3. The reply is lost.** Indistinguishable from T2 for the transport, same course.

**T4. The server answers in 1.5 s** (R4, A4).
`0 →`, `1000 →`, `1500 ←` to the first send — finished at 1500. The reply to
the second arrives at 2500 and is discarded: that send no longer exists.

**T5. The server is silent** (R3, R5, I3, I5).
`0 →`, `1000 →`, `3000 →`, `7000 →`, at 10000 the deadline — a deadline error,
as with upstream. Datagrams: 4.

**T6. Two in a row are lost** (R3).
`0 →` (lost), `1000 →` (lost), `3000 →`, `3012 ←` — finished at 3012.

**T7. An A and AAAA pair at startup, one query is lost on the way** (the stand from SPEC).
A: `0 →` (lost). AAAA: `0 →`, `3 ←`. A: `1000 →`, `1003 ←`. The client repeated
A at 300 and waited behind the first query (I7) — gets the reply at 1003.

**T8. The connection fails at 200 ms** (R5): a read returned an error, for example
ICMP "port unreachable". The first send gets a connection error — the query is
finished by it at 200. No retransmissions.

**T9. A retransmission failed to write into the socket** (R5, I5).
`0 →`, at 1000 the write of the retransmission returned an error, for example the network went away.
The multiplexer drops the connection, the first send gets a connection error —
the query is finished by it at 1000. With upstream the same query would wait until
10000. The client's repeated question will go over a new connection.

**T9a. A retransmission was not sent, the connection is intact** (R6).
`0 →`, at 1000 the multiplexer has no free identifier — the retransmission is
discarded, a timer for 3000 is started. `1400 ←` to the first send — finished at
1400.

**T10. The caller cancelled at 500** (R5, I2).
`0 →`, at 500 a cancellation — the first send gets a cancellation error, the query is
finished, the timer is stopped. Datagrams: 1.

**T11. A short deadline of 2 s** (I3).
`0 →`, `1000 →`, at 2000 the deadline. The timer for 3000 is stopped. Datagrams: 2.

**T12. A truncated reply after a loss** (R7).
`0 →` (lost), `1000 →`, `1010 ←` with TC — the exchange goes on over TCP, its result is
what the caller gets.

**T13. A connection test with `fresh=true`** (R8).
`0 →` over the test's connection; no reply — an error at the test's deadline. Datagrams: 1.

**T14. The pool is reset under the first send** (R5a, I5).
`0 →` A, `100 →` AAAA with EDNS0 4096: the transport raises its size and resets
the pool, A's connection is closed with `net.ErrClosed`. A: `100 →` at once over
the new connection, `103 ←` — finished at 103. With upstream and before R5a A
ended at 100 with `use of closed network connection`, although the server had
answered it (the lx-ci flake of `TestLxUDPFirstPairLargeEDNS0`, 2026-12-11).

The rules were checked against each other with the traces. The intersection of R4 and R5 —
a reply to a retransmission and an error of the first send at the same moment — is
decided by I1: whatever happened first finishes the query, the second is discarded.

## 7. Rule tests

Every rule has a test with its number in the name.

| Rule | Test |
|---|---|
| R1 | `TestLxUDPRetransmitR1OneDatagramWhenAnswered` |
| R2 | `TestLxUDPRetransmitR2ResendsAfterInterval` |
| R3 | `TestLxUDPRetransmitR3BackoffAndLimit` |
| R4 | `TestLxUDPRetransmitR4AnyAnswerWins` |
| R5 | `TestLxUDPRetransmitR5FirstAttemptErrorEnds` |
| R6 | `TestLxUDPRetransmitR6RetransmitErrorDropped` (identifiers exhausted) |
| T9 | `TestLxUDPRetransmitT9WriteErrorEndsQuery` |
| R5a | `TestLxUDPResetUnderInFlightQuery`, `TestLxUDPCloseUnderInFlightQuery` (`Close` still ends the query at once) |
| R7 | `TestLxUDPRetransmitR7TruncatedGoesTCP` |
| R8 | `TestLxUDPRetransmitR8FreshDoesNotRetransmit` |

In the tests the interval is shortened so that T5 and T6 do not take seconds. The R8 test
is built only with the tag `with_lx_command`: the `fresh=true` flag lives in the trace of the
connection test, and without the tag there is no trace and R8 never fires.

## 8. What to check in the code

- A send with an already cancelled context does not write into the socket (I2):
  the context check stands before the write, under the write lock.
- Every send gets its own identifier and releases it on cancellation; the counter
  of in-flight queries on the connection returns to its initial value (I2, I3).
- Cancelling the retransmissions after a reply arrives as a cancellation, not as a
  deadline: on a deadline the multiplexer drops the connection, on a cancellation it
  does not. The winning reply must not cost the other queries their connection.
- Calling completion from two places — the reply and the timer — does not call the
  caller twice (I1) and does not hold a lock during the call.
- A timer that fired but has not sent yet sends nothing after completion (I2).
- The synchronous and the asynchronous entry of the transport go through one wrapper.
- A retransmission takes the same shared connection and does not open a new one.
- A write error of a retransmission finishes the query with a connection error, and
  is neither lost nor hangs it (T9).
- A reset of the pool under the first send resends it (R5a), and a closed
  transport does not turn the resends into a wait for the deadline (T14).
- The constants of the interval and the cap match section 3.
