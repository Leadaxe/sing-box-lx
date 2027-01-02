# SPEC: 205 — GO_STACK_ZERO_WINDOW_PROBES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream: the TCP stack of `sing-tun` probes a closed receive window without a limit, also when the peer is gone |
| Status | I (implemented) — in releases since `v1.15.0-lx.1-rc.12`. Checked: tests of the fork under `-race`, red without the fix; two cores on the loopback, before and after (§5). Not checked: a device, a router |
| Source | the load runs of 2026-12-24 on the loopback: connections cut in the middle of a transfer stayed open on the server for 25 minutes ([HISTORY](HISTORY.md)) |
| Lines | 1.15 only: its tunnels and TUN run on the `go` stack of `sing-tun`. On 1.14 the gVisor stack gives up after 15 unanswered probes |
| Build tag | — (the fork `submodules/sing-tun`) |

## 1. Problem

A client of a WireGuard node downloads slower than the server sends, so its receive window is closed when it disappears: the process is killed, the network is gone. The server side has data for it and asks for the window with a probe, at most once a minute. The stack never stops asking.

What stays until the core stops, per connection: the connection in the stack with its unsent data, the socket to the destination, and the destination's own socket. In a tunnel every probe is also traffic: it starts the handshakes with the dead peer again, so the node neither goes silent nor falls asleep.

The other timers of the same stack do give up: a retransmission after 8 attempts, a keepalive after 9.

## 2. Behaviour

| Case | Before | Now |
|---|---|---|
| The peer is gone, its window was closed | probes once a minute until the core stops | after 15 unanswered probes in a row the connection is closed with a reset, 9–16 minutes after the last answer: the longer the window had been closed, the rarer the probes, up to once a minute |
| The peer is alive and does not read | kept without a limit | the same: any segment from it starts the count again, and a live TCP answers every probe |
| No unsent data: a silent push connection, SSH | not probed this way | the same |

15 is the limit of Linux (`tcp_retries2`) and of gVisor. There is no option.

The rule holds for every connection of the `go` stack: WireGuard, `masque-client`, the VPN endpoints, a `tun` inbound.

## 3. What is left as it is

A connection with nothing to send to the client who is gone, for example an upload cut in the middle, is closed by the TCP keepalive of the stack: 2 hours 4 minutes of silence and 9 probes 75 s apart, about 2 hours 15 minutes. That is upstream's choice; the gVisor stack of 1.14 has 2 hours and the same probes. A client that restarts under the same address does not end such a connection either.

A shorter keepalive is not safe to turn on for everybody. The probes go through the tunnel to the client: they wake a phone, keep a WireGuard node from falling asleep, and cut a quiet push or SSH connection of a phone that was without a network for 11 minutes.

## 4. Implementation

- `submodules/sing-tun/stack_go_persist_lx.go` — `persistGiveUp`, the limit `goPersistProbeLimit`;
- `stack_go_tcp_input.go` — the call in `expirePersist`; `stack_go_conn.go` — one field. Both are marked `// lx:`.

## 5. Acceptance

1. `TestGoPersistVanishedPeer`: the peer vanished with a closed window — the writer gets a timeout.
2. `TestGoPersistPausedReader`: the peer does not read and some probes are lost — the connection lives and all the data arrives once it reads.
3. Two cores on the loopback, four WireGuard nodes, one stopped download on each, the client killed: before the fix all four sockets to the destination are there after 13.5 minutes, with the fix they close between the 12th and the 14th.

The tests are in `stack_go_persist_lx_test.go` of the fork: two stacks over memory links, no root. They run in `lx-ci` under `-race`.

## 6. Removal condition

Upstream bounds the unanswered probes itself. On a merge of `sing-tun` look at `expirePersist`; before removal run both tests without the fix.

## 7. Related

- [186](../186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md) — a connection one side of which has finished; here neither has.
- [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) — a node with a dead server goes silent without traffic; the endless probes were such traffic.
