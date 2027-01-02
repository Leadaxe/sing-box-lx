# SPEC: 200 — SOCKS4_UDP_NETWORK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: a `socks` outbound of version 4 or 4a says it carries UDP |
| Status | I (implemented) — in releases since `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9`; reproduced and checked on a loopback stand with a live SOCKS4 server ([HISTORY.md](HISTORY.md)) |
| Source | [issue #98](https://github.com/Leadaxe/sing-box-lx/issues/98) (Grey0808, with a fix branch and tests), 2026-12-21. Taken by the owner's word of 2026-12-22, the spec first |

## Problem

SOCKS4 and SOCKS4a have no UDP command. A `socks` outbound still reports the networks
of its `network` field as they are, and an empty field means TCP and UDP. So with
`version: "4"` or `"4a"` the core believes the node carries UDP and learns otherwise
only at the dial, from `socks4: udp unsupported`.

| Where | Upstream | Expected |
|-------|----------|----------|
| A route rule sends UDP to the node | the dial is tried and fails on every connection | refused before the dial: `UDP is not supported by outbound: <tag>` |
| The node is a member of a `urltest` group | it can be selected for UDP while other members carry it | it is skipped for UDP |
| Clash API, `GET /proxies` | `"udp": true` | `"udp": false` |
| `network: "udp"` in the config | the core starts, the node never carries a packet | the core does not start |

`udp_over_tcp` carries UDP inside a TCP connection, but it addresses the server by a
domain name, and SOCKS4 passes IPv4 addresses only. So it helps version 4a and does
not help version 4: there every UDP flow fails with
`lookup sp.v2.udp-over-tcp.arpa: no such host`.

## Fix

| Version | `udp_over_tcp` | Networks of the node |
|---------|----------------|----------------------|
| 5, or empty (it is 5) | any | as in `network`, unchanged |
| 4a | on | as in `network`, unchanged |
| 4a | off | UDP taken out |
| 4 | any | UDP taken out |

If the list is then empty, that is `network: "udp"`, the outbound is not created. For
version 4:

```
socks4 does not support UDP
```

For version 4a:

```
socks4a does not support UDP; enable udp_over_tcp or use version 5
```

A config with `network: "udp"` on such a node started before and stops starting. It
could not carry a packet.

Code: the rule in a new file `protocol/socks/outbound_network_lx.go`, one
`// lx: SPEC 200` insertion in `NewOutbound` (`protocol/socks/outbound.go`) that takes
the list from it; guard `protocol/socks/outbound_network_lx_test.go`, eleven cases
grown from the reporter's seven. `./protocol/socks/` is already in `lx-ci`. Both
lines, `lx` and `lx-1.15`.

## Acceptance

1. Before the code: a stand with a live SOCKS4 server shows the upstream column of the
   table on `lx`.
2. With the fix, the same stand shows the expected column on `lx` and on `lx-1.15`.
3. Version 5, an empty version and version 4a with `udp_over_tcp` report TCP and UDP
   as before, and UDP passes through them on the stand.
4. Version 4 with `udp_over_tcp` is refused for UDP before the dial and still carries
   TCP.
5. The guard is red without the insertion and green with it.

## Upstream

Removal condition: upstream itself drops UDP from the networks of a SOCKS4 outbound by
the table above. On a merge check the `NewAdapterWithDialerOptions` call in
`NewOutbound`; before removal run `outbound_network_lx_test.go`.
