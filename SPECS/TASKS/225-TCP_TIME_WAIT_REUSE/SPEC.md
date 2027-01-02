# SPEC: 225 — TCP_TIME_WAIT_REUSE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — gVisor: a new TCP connection from the address and port of one just closed is dropped without an answer |
| Status | I (implemented) — the 1.14 line only, in releases since `v1.14.13-lx.66`; reproduced and checked on a stand with two cores ([HISTORY.md](HISTORY.md)) |
| Source | The stand of 2026-12-20: 1–3 % of short TCP connections through tun and WireGuard did not open within 15 s |
| Line | 1.14 only. 1.15 has a TCP stack of its own, which accepts such a connection |

## Problem

A connection that the core closed first stays in TIME_WAIT for 60 s. If a new connection
comes from the same port to the same address within that time, the core answers neither
the first request nor its retransmissions. The client gives up at its own deadline, 15 s
in our core.

gVisor looks for a listening socket for such a request (`handleTimeWaitSegments`). The
core has none: its connections are accepted by `tcp.Forwarder`, the default handler. A
request with an initial number below the old one, for example after a restart of the
client, is dropped even earlier.

Affected is every place where `tun.NewTCPForwarder` accepts connections:

- a WireGuard or AmneziaWG server, also with `system: true` when the destination is not
  an address of the node itself;
- the `gvisor` stack of `tun`: the connections of the programs of the device itself;
- OpenVPN and OpenConnect. The code is the same, they were not checked on the stand.

The more short connections go to one address and port within a minute, the likelier the
match. A burst is not needed: at 10 connections per second through the `gvisor` stack,
37 of 1200 did not open.

## Fix

A request for a connection in TIME_WAIT closes the old connection and goes to the
default handler like any new one. There are no options.

| Request (SYN without ACK) | Before | Now |
|---|---|---|
| number above the old one, a socket listens on the port | to the socket | to the socket |
| number above the old one, no socket | dropped | to the handler |
| number below the old one, no socket | dropped | to the handler |
| number below the old one, a socket listens on the port | dropped | dropped |
| number equal to the initial number of the old connection | dropped | dropped: it is a late copy of the old request |
| RST or FIN set together with SYN | dropped | dropped, as in Linux |
| no default handler | dropped | dropped |

A retransmission of the new request that already waits in the queue of the old connection
is dropped with it. An RST in answer to it would end the new connection.

A late copy of a request of a still earlier connection from the same port is not
covered: the core no longer remembers its number. 1.15 does the same.

The code is in the gVisor fork ([Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx)):

- `pkg/tcpip/transport/tcp/time_wait_reuse_lx.go` — the rule;
- `pkg/tcpip/stack/default_handler_lx.go` — access to the default handler;
- `// lx: SPEC 225` insertions in `connect.go` (the call) and `rcv.go` (the initial number);
- the guard `time_wait_reuse_lx_test.go`, six cases over IPv4 and IPv6; `lx-ci` runs it.

## Acceptance

1. A fresh server and a second run right after it, 2000 short connections each through
   WireGuard: no failures.
2. The `gvisor` stack of `tun`, 10 and 50 connections per second: no failures.
3. A file transfer, a half-close by each side and a simultaneous close work on the
   `system`, `gvisor` and `mixed` stacks.
4. The guard is red without the fix, and without the check of the initial number the
   case of the late copy is red.

## Upstream

Removal condition: gVisor itself gives such a request to the default handler, or the base
moves to 1.15, which has no gVisor. On every bump of `sagernet/gvisor` carry the fix over
and run `TestTimeWaitReuse`.
