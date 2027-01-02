# SPEC: 221 — MASQUE_PAUSE_CUT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: after failed attempts a `masque-client` node refuses connections for up to a minute, although the network works again; after a sleep of the phone it loses connections for up to 30 s in a tunnel the server has forgotten |
| Status | I (implemented) — the `lx-1.15` line only: the pause since v1.15.0-lx.1-rc.18, the check after a sleep since v1.15.0-lx.1-rc.19; checked by tests, not on a phone ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `masque-client` endpoint |
| Related | [110 §15](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel) (the wait for the tunnel), [204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.md) (`handshake.detour`) |

## Problem

A phone wakes up, its network works, and the WARP (MASQUE) node refuses every connection with `endpoint is not ready yet`. A restart of the VPN helps at once.

The node opens its tunnel by itself and pauses after a failure: 1, 2, 4 … 60 s. While the phone sleeps or its network is still coming up, the attempts fail and the pause grows. Only the end of the pause, a change of the network or a restart began the next attempt; a connection of an application did not.

On the owner's phone, 2026-12-30: an attempt failed at 10:22:12.479, the next one began at 10:23:12.479 and opened the tunnel in 1.5 s.

## Rule

1. A connection comes while the node is in a pause, and 5 s or more have passed since the last failed attempt: the next attempt begins at once, and the connection waits for it, 15 s at most.
2. Less than 5 s have passed: a refusal at once, as before. So a dead server gets an attempt no oftener than 5 s after the end of the one before, however many connections there are.
3. Without connections the pauses stay as they were, up to a minute. An attempt begun by a connection does not reset them.
4. A packet of a forwarded flow begins the attempt too. The packet itself is dropped, as before, and the sender repeats it.
5. It holds with `on_demand` and after the idle sleep as well.

What does not cut a pause:

| Case | Why |
|------|-----|
| A delay measurement | it is no traffic of the user |
| A tunnel paused by an order or asleep | there is no pause between attempts: the order or the sleep has its own rules |
| WARP refused the registration | the server has answered, the network is not to blame |

## A tunnel that died in the sleep

The same phone, 2027-01-01: the node is `up`, and the first check after the sleep gets no answer. Between 06:39 and 14:01 the journal has 71 lines `connection closed: timeout: no recent network activity`. In 31 of the 70 intervals between them the core counted 48 s; over all of them it counted 34 % of the real time.

The monotonic clock of Go stands still while the phone sleeps, and the keep-alive and the idle timeout of QUIC stand with it. The server gets nothing for minutes and forgets the connection. After the wake-up the core takes the tunnel for an open one for the rest of the idle timeout, up to 30 s, and loses every connection in it.

1. Every new connection through the node, a forwarded flow and a delay measurement too, compares how far the wall clock and the monotonic one have gone since the last look. A difference of 10 s or more is a sleep.
2. After a sleep the packets of that connection are the question. Any QUIC packet of the server is the answer, and nothing changes. The count begins 250 ms after the connection: a packet that has waited in the socket since before the sleep is no answer. A sleep during the check begins it anew.
3. Packets have been sent and for 3 s the server has not sent one: the tunnel is opened again, as after a change of the network. The journal has `no answer from the server after a sleep of the device, reopening the tunnel`.
4. The connection is not held for the check, and the check sends no packets of its own.
5. Without a sleep everything is as before: a server that has gone silent is noticed by the idle timeout.

The pause manager of upstream is not the sign: the application reports the sleep to it, and L×Box does so only in two of its three background modes, not in the default one. The comparison of the clocks is the one `round_robin` of `urltest` already makes.

## Price

- While the server is out of reach and applications go on connecting, attempts are more frequent: 5 s after the previous one and not up to 60 s. Each is a handshake, with `handshake.detour` through the jump server as well.
- The connection that begins an attempt, and those that come during it, wait for its end and are not refused at once.

- After a sleep a dead tunnel is reopened by the first connection and not by the idle timeout. A phone that wakes up for short moments in the night may open it more often than before; with `handshake.detour` each opening goes through the jump server.
- A live connection whose server needs more than 3 s to answer is reopened in vain, 1.5–3 s without the tunnel. Connections inside the tunnel survive when its addresses stay the same.

## Limits

- The check after a sleep is for HTTP/3. Over HTTP/2 a dead tunnel is noticed by its own ping, as before.
- Connections that were open before the sleep do not begin the check; the first new one does.
- The first connection after the sleep is not made faster and is not moved to the new tunnel. Its packets sent into the dead one are lost, and it comes alive with its next retransmission.
- A wall clock set forward by 10 s or more is taken for a sleep and begins the check too. With a live server nothing changes.
- On Windows the clocks do not part: Go reads the interrupt time of the system there, and it goes on during a sleep. The check does not begin, and the idle timeout of QUIC runs out in the sleep itself, as before.
- Checked by tests, not on a phone.
- If the network does not carry UDP to the server, the tunnel does not come up. The rule shortens the wait after the network is back.
- Why the attempts failed on the owner's phone is not established.

## Code

`transport/masque/client_pause_cut_lx.go`; one line in each of `attemptEndedLx`, `connectLx` and the struct `Client`; calls in `waitReadyLx` and `WritePackets` of `protocol/masque`. The loop of upstream is not changed: the cut wakes it as a resume does.

The check after a sleep: `transport/masque/client_wake_lx.go`, the packet counts from `transport/http/client_h3_packets_lx.go`; calls in `waitReadyTracedLx` and `PreMatchFlow` of `protocol/masque`.

Tests: `protocol/masque/pause_cut_lx_test.go`, `transport/masque/client_pause_cut_lx_test.go`, `transport/masque/client_wake_lx_test.go`.
