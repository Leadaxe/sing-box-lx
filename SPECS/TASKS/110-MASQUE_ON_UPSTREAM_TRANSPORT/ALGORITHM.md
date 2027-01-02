# ALGORITHM: 110 — idle sleep of the masque-client endpoint

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

The rules by which the core puts the tunnel of a `masque-client` endpoint to sleep after a
period without traffic and wakes it on use. 1.15 line only. Approved by the owner on
2026-12-19; implemented in `protocol/masque/idle_lx.go`. Context — [SPEC.md](SPEC.md) §7.3.

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Parameters](#3-parameters)
- [4. Rules](#4-rules)
- [5. Invariants](#5-invariants)
- [6. Limits](#6-limits)
- [7. Traces](#7-traces)
- [8. What to check in the code](#8-what-to-check-in-the-code)
- [9. Open questions](#9-open-questions)

## 1. Model

A `masque-client` endpoint consists of two parts with different lifetimes:

- **the tunnel** — the HTTP connection to the server (QUIC on h3, TCP+TLS on h2) with the
  CONNECT-IP session on it. Upstream's client keeps it in a loop: connect, run the session,
  reconnect with a backoff of 1 s … 1 min;
- **the device** — the internal network stack that turns connections into IP packets. It is
  created at start and lives until the endpoint closes.

Upstream has a pause for the tunnel: `Suspend` ends the session and stops the loop, `Resume`
lets it connect again. The device is not touched by either. Upstream pauses the tunnel in two
cases only, and only for an endpoint with `on_demand: true`: nothing in the routing refers to
the endpoint, or the device (phone) is paused. The same endpoint resumes itself on a dial and
on an outgoing packet. An endpoint without `on_demand` is never paused; a dial through it
while the tunnel is down fails at once with `endpoint is not ready yet` in upstream, and in the
fork waits for a tunnel that is coming up ([SPEC.md](SPEC.md) §15).

Traffic reaches the tunnel by two paths. A **dial**: an inbound such as `mixed`, a `urltest`
probe or a node that uses the endpoint as its `detour` opens a connection inside the device,
and the device emits packets. A **forwarded flow**: the `tun` inbound hands the IP packets of
a connection straight to the endpoint, with no dial and no connection inside the device. On a
phone and on a router nearly all traffic takes the second path.

The core sees:

- every IP packet the device sends into the tunnel;
- every IP packet the `tun` inbound forwards into the tunnel;
- every IP packet the tunnel delivers to the device;
- every dial and every packet-connection open through the endpoint;
- every pause and resume order from upstream's reference manager.

The core does not see, and does not count as traffic:

- the keepalive of the tunnel (every 10 s by default), capsules, QUIC acknowledgements;
- ICMP errors the endpoint builds itself;
- what the applications behind open connections intend to do.

## 2. Axioms

- A1. `Suspend` and `Resume` are idempotent and safe from any goroutine.
- A2. While the tunnel is paused it sends nothing: no keepalive, no reconnect attempts. The
  QUIC connection is closed once the session's stream ends, whichever comes first — the end
  of the stream or the order to drop idle connections. A connect attempt in flight at the
  moment of the pause is not interrupted: it ends by itself within 15 s, and its result is
  discarded. Read from the code, not measured (§8).
- A3. A packet handed to the tunnel while no session is up is dropped without an error.
- A4. The pause does not close the device: connections inside it stay open and die only by
  their own timeouts.
- A5. No packet can arrive from the server while the tunnel is paused.

## 3. Parameters

| Name | Value | Where |
|---|---|---|
| `T` | `lx.masque.idle_timeout`; duration ≥ 0, default 0 (off) | root `lx` block; read once, when the endpoint is created |
| wake wait | 15 s (`C.TCPTimeout`) | the same bound upstream uses for `on_demand` |
| wake queue | 512 packets per endpoint | constant in the lx file; not in the config |

There is no key in the endpoint itself: every `masque-client` endpoint of the config gets the
same `T` (the owner's decision of 2026-12-19).

## 4. Rules

State of one endpoint: the time of the last activity and three flags — `asleep` (our timer
paused the tunnel), `held` (upstream ordered a pause), `waking` (woken by us, not yet seen
ready).

- **R1. Off means untouched.** With `T = 0` no timer exists, no flag changes, and the endpoint
  behaves as upstream's. Rules R2–R9 apply only with `T > 0`.
- **R2. Activity.** The time of the last activity is set to now by: an IP packet sent into the
  tunnel, from the device or forwarded from `tun`; an IP packet delivered by the tunnel; a dial or a packet-connection open through the
  endpoint, and the end of its wait if the tunnel came up (R5, §15 of the [SPEC](SPEC.md)); the
  start of the endpoint. Nothing else sets it.
- **R3. Sleep.** One timer per endpoint fires at `last activity + T`. If by then the activity
  moved, the timer is set again for the remainder. Otherwise: `asleep = true`, `waking =
  false`, the tunnel is paused, one log line `idle for <duration>, tunnel suspended`. The
  state of the tunnel does not matter: a tunnel that is still trying to reconnect is paused
  the same way. One exception, for `T` below 15 s: while a dial waits for the wake (R5) the
  timer is set again for `T`, otherwise the sleep would fail that dial (I5).
- **R4. Wake.** An outgoing IP packet on either path, a dial or a packet-connection open
  while `asleep`: `asleep = false`, `waking = true`, activity is set (R2), the timer is set,
  and the tunnel is resumed. While `held` a use wakes nothing and waits for nothing: it is upstream's, and upstream
  refuses it (since the slice of 2026-12-28). The wake stands before upstream's
  readiness check of the forwarded path. One log line `tunnel resumed by <dial | packet>`.
- **R5. A dial waits for the wake.** A dial or a packet-connection open that finds `waking`
  set waits for the tunnel to become ready, at most 15 s, and clears `waking` on success. On
  failure it returns the tunnel's last connect error or the timeout. A dial that finds
  neither `asleep` nor `waking` follows §15 of the [SPEC](SPEC.md): it waits for a tunnel that
  is coming up.
- **R6. Packets wait in the wake queue.** The packet that woke the tunnel, and every
  outgoing packet on either path while `waking`, is put into the endpoint's queue instead of
  being dropped; the sender gets no error. When the tunnel becomes ready the queue is sent in
  the order of arrival and `waking` is cleared. A packet that finds the queue full is
  dropped. If the tunnel is not ready 15 s after the first packet of the queue, the queue is dropped whole;
  `waking` stays, and the next packet starts a new queue with a new 15 s. Sleep (R3) and
  close (R9) drop the queue. The queue takes memory only for the packets in it, and the send
  and every drop free that memory at once. A packet that arrives while the queue is being sent may overtake
  it; IP allows that.
- **R7. Upstream's orders.** A pause order: `held = true`, `waking = false`, the wake queue is
  dropped, the tunnel is paused; the timer does not put a held tunnel to sleep. A resume
  order: `held = false`; the tunnel is resumed only if not `asleep`. A resume order is not
  activity and does not wake a sleeping tunnel. One exception: a tunnel held for longer than `T` counts its `T` from
  the resume, otherwise it would sleep at once.
- **R8. `lx.fast_fail` reads, never wakes.** Its reading of the endpoint's addresses is not
  activity and changes no flag. With `address` set in the config the addresses are known
  while asleep and the judgement is the same as awake; without it a sleeping tunnel is read
  as a tunnel between sessions ([ALGORITHM 187](../187-FAST_FAIL/ALGORITHM.md), J2).
- **R9. Close.** Closing the endpoint stops the timer. Nothing is kept across a reload: the
  new endpoint starts awake with the activity set to its start.

## 5. Invariants

- I1. After any rule completes, the tunnel is paused exactly when `asleep` or `held`.
- I2. Between the last activity and the sleep at least `T` passes.
- I3. A sleeping tunnel sends nothing to the network (A2).
- I4. Sleep never closes the device and never resets a connection inside it (A4).
- I5. A tunnel asleep by our timer is not a failed one: no dial fails because the tunnel is asleep; it
  fails only if the wake fails.

## 6. Limits

- **The first connection after sleep pays for the tunnel**: handshake plus CONNECT-IP, bounded
  by 15 s on a dial. On the forwarded path the first packets wait in the queue (R6) and leave
  the moment the tunnel is ready, so the delay is the time of the wake itself. Past the 512
  packets or the 15 s the sender's own retransmission takes over. On the stand of 2026-12-13 against WARP the fallback to h2 with silently dropped
  QUIC took 7.5 s. Upstream's client remembers a failed h3 for 5 s, doubling up to 5 min,
  and goes straight to h2 meanwhile; the sleep does not clear this memory, but with `T` of
  5 min or more it has usually expired by the wake, so with QUIC closed every wake costs
  those 7.5 s.
- **A connection that was open during the sleep** continues only if the server still knows
  it. WARP does not keep the flow across a new session: after the wake it answers the first packet
  of such a connection with an RST, and the connection breaks (2026-12-20, 2 of 2, `T` = 5 s for the
  test). A server that gives every session a new address (the core's own `masque-server`
  does, seen in a test) always breaks it.
- **Every packet is activity**, including TCP keepalives and retransmissions of connections
  that stay open. The fork's `masque` outbound killed such connections with the stack; here
  an application that keeps a connection with a keepalive shorter than `T` keeps the tunnel
  awake. On the NanoPi run against WARP (2026-12-20) a packet came from the far side about every
  16 s while any connection through the tunnel stayed open, also one the application left silent
  (servers at three hosting providers): the tunnel slept `T` after the last connection closed and
  never with an open one.
- **Periodic dials keep the tunnel awake.** A `urltest` probe is a dial. A group that probes
  more often than `T` never lets its `masque-client` members sleep; one that probes less
  often wakes them on every round.
- **Traffic started by the server side does not wake** (A5). It matters only for own servers
  that route into the client. For the same servers: a sleeping endpoint stops attracting the
  traffic of the routes the server advertised, and that traffic cannot wake it.
- **Memory of the device is not freed.** The fork's `masque` outbound closed the stack on
  sleep; here the pause frees the connection and stops the radio wake-ups, the stack stays.
- **The tunnel connects at start**, as upstream's does, and sleeps `T` later if unused. The
  fork's `masque` outbound connected on the first dial.

## 7. Traces

`T = 5m` in all of them.

1. **Single WARP as the default node, phone idle, traffic through `tun`.** 12:00:00 last
   packet. 12:05:00 timer fires, activity did not move → asleep, keepalive stops. 12:31:10 an
   application opens a connection → its SYN wakes the tunnel and waits in the queue (R4, R6); the
   tunnel is ready at 12:31:10.4 and the SYN leaves at once. Timer set for 12:36:10.
2. **The same through a `mixed` inbound.** 12:31:10 the connection is a dial → R4 resume, R5
   the dial waits 0.4 s for the tunnel → connected.
3. **Open TCP connection across the sleep.** 12:05:00 asleep. 12:20:00 the application writes
   → the packet wakes the tunnel and waits in the queue (R6); the tunnel comes up and the
   packet is sent → delivered, if the server kept the flow (§6).
4. **Server unreachable.** 12:00:00 last activity, 12:01:00 the server dies, the client loop
   retries with a backoff. 12:05:00 asleep: retries stop (A2). 12:40:00 a dial → resume, the
   connect fails → the dial returns the connect error within 15 s; `waking` stays set, the
   timer sleeps the tunnel again at 12:45:00.
5. **`on_demand: true`, node deselected.** Upstream orders a pause at once → `held`. The node
   is selected again at 12:10:00 → resume order → the tunnel connects (not `asleep`). If the
   timer had fired in between, the tunnel stays asleep until first use (R7).
6. **`urltest` with a 3-minute interval.** Every probe is a dial (R2): the activity never gets
   5 minutes old, the tunnel never sleeps.

## 8. What to check in the code

- The activity marks stand on all paths of R2 and on no other: not on the endpoint's own
  ICMP errors, not on capsules.
- The insertions into upstream's endpoint file are single marked lines (activity and wake on the
  three packet paths, the wake before a dial, the two orders of R7); everything else is in an lx
  file.
- With `T = 0` the timer is not created and no insertion changes the flow (R1).
- `lx.fast_fail` reads a sleeping endpoint without waking it (R8).
- A2 on the wire: after the sleep the socket is silent for longer than two keepalive periods,
  on h3 and on h2.
- Tests: sleep after `T`; no sleep while packets flow in either direction; wake by a dial with
  the wait; wake by a packet on each path with the packet delivered after the wake; the queue keeps the order, drops the 513th packet and is dropped whole after 15 s; `held` plus `asleep` in both orders; resume order does not wake;
  the reconnect loop stops on sleep; `T = 0` leaves upstream's behaviour.
- Live check on WARP: traces 1, 2 and 3, the journal lines of R3 and R4.

## 9. Open questions

None. Decided by the owner on 2026-12-19: no key in the endpoint itself; selecting the node
(a resume order of R7) does not wake a sleeping tunnel; packets wait for the wake in a queue
(R6).
