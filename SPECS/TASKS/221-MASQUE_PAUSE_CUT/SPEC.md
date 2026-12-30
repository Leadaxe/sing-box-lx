# SPEC: 221 — MASQUE_PAUSE_CUT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: after failed attempts a `masque-client` node refuses connections for up to a minute, although the network works again |
| Status | I (implemented) — the `lx-1.15` line only, not released; checked by tests, not on a phone ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `masque-client` endpoint |
| Related | [110 §15](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel) (the wait for the tunnel), [204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.md) (`handshake_detour`) |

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

## Price

- While the server is out of reach and applications go on connecting, attempts are more frequent: 5 s after the previous one and not up to 60 s. Each is a handshake, with `handshake_detour` through the jump server as well.
- The connection that begins an attempt, and those that come during it, wait for its end and are not refused at once.

## Limits

- If the network does not carry UDP to the server, the tunnel does not come up. The rule shortens the wait after the network is back.
- Why the attempts failed on the owner's phone is not established.

## Code

`transport/masque/client_pause_cut_lx.go`; one line in each of `attemptEndedLx`, `connectLx` and the struct `Client`; calls in `waitReadyLx` and `WritePackets` of `protocol/masque`. The loop of upstream is not changed: the cut wakes it as a resume does.

Tests: `protocol/masque/pause_cut_lx_test.go`, `transport/masque/client_pause_cut_lx_test.go`.
