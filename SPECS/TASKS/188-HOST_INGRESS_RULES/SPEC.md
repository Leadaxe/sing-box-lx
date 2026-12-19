# SPEC: 188 — HOST_INGRESS_RULES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) — proposed, the owner has not confirmed it yet

| Field | Value |
|-------|-------|
| Type | B (bug) — a regression of upstream 1.15: `route.rules` are not asked about a connection from a tunnel peer to the device itself |
| Status | O (open) — the algorithm waits for the owner; no core code is written |
| Line | 1.15 only (`lx-1.15`); the 1.14 line asks the rules and has no such defect |
| Source | [LxBox#228](https://github.com/Leadaxe/LxBox/issues/228) and the owner's words of 2026-12-19: "we seem to have rules that can forbid connections from outside" |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Problem

A tunnel endpoint carries traffic both ways: a peer on the other side can open a connection to
the tunnel address of this device.

- **1.14, and 1.15 with `stack: system`.** The core accepts the connection, runs `route.rules`
  and dials `127.0.0.1`. A `reject` rule works. The application sees `127.0.0.1` as the sender.
- **1.15 with sing-tun's own stack** (no `stack`, `go`, `gvisor` or `mixed`). The packet is
  written into the tun with the peer's real address (upstream "Forward endpoint local flows to
  tun", `adapter/host.go`). KDE Connect works this way (LxBox#228). `route.rules` are not asked:
  a `reject` for the endpoint does nothing.

The `tunnel-ingress` preset of L×Box and the launcher closes tunnels with exactly such a rule.
With sing-tun's own stack a node without "Allow access to this device" still lets its peer reach
the services that listen on the device. Access to the local network and to the internet through
the device is not affected: those flows still go through the rules.

Upstream removes the `stack` option in 1.17, so later every user gets the second path.

### Reproduction

A Go test in one process (2026-12-19, `d45fb576b`): two `wireguard` endpoints over loopback and
a stand-in for the tun port that records the packets.

| Rules | Own stack (tun port present) | `system` (no tun port) |
|---|---|---|
| reject everything from the endpoint | 3 TCP packets (SYN and its repeats) and 1 UDP datagram written to the tun, sender `10.99.0.2` | "connection refused"; the application sees nothing |
| `127.0.0.0/8` → `direct`, then reject | the same packets written to the tun | connected; the application sees `127.0.0.1` |
| either, destination `192.168.50.1` | "connection refused" | "connection refused" |

## Behaviour

| Case, sing-tun's own stack | Now | Will be |
|---|---|---|
| A rule rejects or drops | delivered to the device | refused or dropped |
| A rule leads to `direct` | delivered, peer's address | the same, and visible in the connection list |
| A rule leads to another outbound | delivered to the device | not delivered to the device; goes to that outbound, as on 1.14 |
| No rule matched | delivered, peer's address | the same |
| No rule matched, `final` is a `block` outbound | delivered to the device | refused |
| A `reject` by site name or protocol stands below a matched `sniff`, TCP | delivered to the device | the full pass decides, as on 1.14: if a rule or `final` leads to `direct`, the sender is `127.0.0.1`; if `final` is a proxy, the device is not reached |
| A rule changes the address or the port | delivered to the original port | the change acts, as on 1.14; the sender is `127.0.0.1` |
| DNS query to the device, `hijack-dns` matches | delivered to the device | answered by the core under `dns.rules`, as on 1.14 |
| Ping of the device, a rule rejects it | answered | not answered |

With `stack: system` nothing changes.

## Scope

- Endpoints: `wireguard` (AWG included), `tailscale`, `openvpn` and `openconnect`, `ikev2`,
  `masque`, client and server sides. The upstream sync of 2026-12-19 adds `sstp`.
- No option and no build tag: the fix is always on. A config where no rule matches such
  connections behaves as upstream, except `final` on `block`.
- Not in scope: endpoints with a system interface (`system: true`) — the operating system decides
  there; the 1.14 line; presets of L×Box and the launcher.

## Where the code goes

| File | Change |
|---|---|
| `adapter/host_ingress_lx.go`, new | asks the router, then hands the flow to upstream's function |
| `route/host_ingress_lx.go`, new | the pass over the rules, the connection list, the counters |
| `route/rule/rule_unknown_lx.go`, new | "yes / no / unknown" for a rule whose name or protocol is not known yet |
| `protocol/{wireguard,openvpn,openconnect,ikev2,masque}/endpoint.go`, `protocol/tailscale/port.go` | one marked line each: 6 lines in 6 upstream files |
| `protocol/sstp/endpoint.go` | the seventh line, after the sync of 2026-12-19 |

`adapter/host.go`, `adapter/router.go`, `route/route.go` and the sing-tun fork are not edited.

Merge touch zone beyond these lines: the new files repeat the walk over the rule actions and read
the private fields of the rules, so a new action or condition in upstream needs a look. An
unfamiliar action or condition gives "accept", which asks the rules in full.

## Feature and alternatives

Recommended: **004 HOTFIXES**. Up to 1.14 upstream itself asked the rules here, the change is a
regression, the fix adds no setting and is removed when upstream closes the hole.

- A new feature 024 fits only if the behaviour gets a key of its own. A key that is off leaves
  the hole open until L×Box and the launcher learn to write it.
- [023 FAST_FAIL](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/023-FAST_FAIL/FEATURE.md)
  is about outbounds that cannot carry a connection, off by default.
- [022 SECURITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/022-SECURITY/FEATURE.md)
  is about root and the daemon `lxd`.

## Removal condition

Upstream asks `route.rules` before it forwards an endpoint's local flow to the tun. Checked on
every merge by the callers of `JudgeHostFlow`. As of 2026-12-19 `upstream/testing` does not.
Upstream made the change on purpose, so the condition may never come true and the fix may stay.

## Acceptance

1. A test per rule of the algorithm, with the rule number in its name.
2. The reproduction above: with the reject rule no packet reaches the tun port; with the allowing
   rule the packets arrive with the sender `10.99.0.2`.
3. The same two checks for every endpoint type at the level of its judging function.
4. A guard test: no code outside the lx file calls `JudgeHostFlow` directly. It catches a new
   endpoint type after a merge.
5. A live check on an Android emulator with stack `mixed`: a closed WireGuard node does not let
   the peer in; KDE Connect or a plain listener through Tailscale sees the peer's address. The
   same run before the fix shows the defect in practice, which CONSTITUTION §3.1 asks of a hotfix.

## Not verified

- Delivery through a real tun and the peer's address in a real application: a stand-in port was
  used here. LxBox#228 confirms it for Tailscale on `2.27.0-rc.4`.
- The defect on endpoints other than `wireguard`: read in the code, they call the same function.
- Ping: read in the code, not run.
- The cost for the first packet of a flow: not measured.
