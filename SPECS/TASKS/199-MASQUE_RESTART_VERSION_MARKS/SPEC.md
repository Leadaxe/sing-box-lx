# SPEC: 199 — MASQUE_RESTART_VERSION_MARKS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug, upstream code) — after a network change a `masque-client` endpoint that had fallen back to HTTP/2 often reopens the tunnel over HTTP/2 again, although HTTP/3 works on the new network |
| Status | I (implemented) — in releases since `v1.15.0-lx.1-rc.9`. Checked: a unit test on a loopback HTTP/3 and HTTP/2 server, red before the fix (11 and 15 of 20 runs in two series), green after (300 of 300) |
| Source | found while implementing [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md), 2026-12-22 ([HISTORY](HISTORY.md)) |
| Lines | 1.15 (`lx-1.15`) only: the endpoint `masque-client` exists there. Code: the `// lx: SPEC 199` lines in `transport/masque/client.go` (`RestartSession`, `loop`), `transport/masque/client_restart_lx.go` |

## Problem

The HTTP client of the endpoint remembers that HTTP/3 failed and skips it for a
while (5 s, doubling up to 5 min). On a network change the endpoint calls the
tunnel client's `RestartSession`, which:

1. cancels the current session and wakes the reconnect loop;
2. only then calls `ResetConnections`, which closes the connections and forgets
   the failure.

The loop may open the next tunnel between the two steps. Then:

- it still sees HTTP/3 as broken and opens the tunnel over HTTP/2, and stays
  there until the next reconnect after the backoff has run out;
- or, when nothing was remembered, `ResetConnections` closes the tunnel that has
  just been opened, and the endpoint reconnects once more after a second.

What the user sees: the endpoint fell back to HTTP/2 on a network without UDP
(a hotel Wi-Fi); on the next network, where UDP works, the tunnel still goes
over HTTP/2. On the stand it happened in more than half of the runs.

## Behaviour

| Before | Now |
|---|---|
| A network change may reopen the tunnel over HTTP/2 while the HTTP/3 failure of the old network is still remembered | A network change forgets the failures of HTTP/3 and HTTP/2 before the reconnect loop wakes up: the tunnel tries the configured order, HTTP/3 first |
| The tunnel opened right after a network change may be closed at once and opened again a second later | The old connections are closed before the new tunnel is opened |

`RestartSession` is upstream's; around it the reconnect loop is held: it opens
nothing until `ResetConnections` returns. The hold is not under the client's
lock. Closing a QUIC connection flushes its last packets, and through a `detour`
over a TCP connection that no longer drains this lasts until that connection
dies; every packet of the tunnel takes the lock. Meanwhile the packets are
dropped, as whenever there is no tunnel. Nothing else changes: a reconnect
without a network change keeps the memory of the failure, as upstream.

## Removal condition

Upstream itself resets the connections before it wakes the reconnect loop
(`ResetConnections` before `notifyStateLocked` in `RestartSession`, or the loop
resets them itself). On every merge of `upstream/stable` look at
`RestartSession` in `transport/masque/client.go`; before removal run
`TestRestartSessionRetriesHTTP3` and
`TestRestartSessionStuckCloseKeepsPacketPath` in `protocol/masque`.

## Acceptance

1. An endpoint with `version: 3` falls back to HTTP/2 while UDP is blocked; UDP is unblocked and the network changes: the next tunnel is over HTTP/3 and is opened once, every run. `TestRestartSessionRetriesHTTP3`
2. The close of the old connection is stuck in a write: a packet sent into the endpoint returns at once, no new tunnel is opened until the close ends, then the tunnel comes up. `TestRestartSessionStuckCloseKeepsPacketPath`

## Related

- [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md) — its test of the version change no longer clears the failure by hand.
- [197](../197-MASQUE_PATH_PROBE/SPEC.md) — the QUIC connection opened after a network change starts with the small MSS again (S2, S3).
