# SPEC: 188 — HOST_INGRESS_RULES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a regression of upstream 1.15: `route.rules` are not asked about a connection from a tunnel peer to the device itself |
| Status | I (implemented) — written, tested and merged into `lx-1.15` (2026-12-19), released in v1.15.0-lx.1-rc.6 |
| Line | 1.15 only (`lx-1.15`); the 1.14 line asks the rules and has no such defect |
| Source | [LxBox#228](https://github.com/Leadaxe/LxBox/issues/228) and the owner's words of 2026-12-19: "we seem to have rules that can forbid connections from outside" |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Contents

- [Problem](#problem)
- [Behaviour](#behaviour)
- [Scope](#scope)
- [Where the code is](#where-the-code-is)
- [Feature and alternatives](#feature-and-alternatives)
- [When we remove it](#when-we-remove-it)
- [Acceptance](#acceptance)
- [Live check](#live-check)
- [Not verified](#not-verified)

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

L×Box plans to make sing-tun's own stack the default (the owner, 2026-12-19), and upstream removes
the `stack` option in 1.17: the second path becomes everyone's.

### Reproduction

A Go test in one process (2026-12-19, `d45fb576b`): two `wireguard` endpoints over loopback and
a stand-in for the tun port that records the packets.

| Rules | Own stack (tun port present) | `system` (no tun port) |
|---|---|---|
| reject everything from the endpoint | 3 TCP packets (SYN and its repeats) and 1 UDP datagram written to the tun, sender `10.99.0.2` | "connection refused"; the application sees nothing |
| `127.0.0.0/8` → `direct`, then reject | the same packets written to the tun | connected; the application sees `127.0.0.1` |
| either, destination `192.168.50.1` | "connection refused" | "connection refused" |

A throwaway prototype of the single hook (the core untouched, `go test -overlay`): the hook found
the endpoint's tag and type by itself; with the reject rule nothing reached the tun — TCP and UDP
over IPv4 and IPv6, ping over IPv4; with the allowing rule all of them arrived with the peer's
address. It did not implement the pass of the algorithm, only the hook.

## Behaviour

| Case, sing-tun's own stack | Now | Will be |
|---|---|---|
| A rule rejects or drops | delivered to the device | refused or dropped; recorded by [SPEC 189](../189-REFUSED_CONNECTIONS/SPEC.md) |
| A rule leads to `direct` | delivered, peer's address | the same, and in the connection list |
| A rule leads to another outbound | delivered to the device | not delivered to the device; goes to that outbound, as on 1.14 |
| No rule matched | delivered, peer's address | the same, and in the connection list |
| No rule matched, `final` is a `block` outbound | delivered to the device | refused |
| A `reject` by site name or protocol stands below a matched `sniff`, TCP or UDP | delivered to the device | the full pass decides, as on 1.14: if a rule or `final` leads to `direct`, the sender is `127.0.0.1`; if `final` is a proxy, the device is not reached |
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

- Where the full pass refuses instead (`stack: system`, or a name rule above the reject), the refusal
  entry has the peer's address, but the destination is `127.0.0.1`, as that pass sees it.

## Where the code is

| File | Change |
|---|---|
| `adapter/host.go`, upstream | one marked block of a few lines — ask first, return if the answer is not "deliver" — and one marked line that puts a delivered flow into the connection list |
| `adapter/host_ingress_lx.go`, new | finds the endpoint and the router through the context, turns the answer into a verdict |
| `route/host_ingress_lx.go`, new | the pass over the rules, the rule counters, the entries of the connection list and the refusals |
| `route/rule/rule_unknown_lx.go`, new | "yes / no / unknown" for a rule whose name or protocol is not known |

One upstream file. All endpoint types call this function, so none of them is edited; `sstp` from
the upstream sync of 2026-12-19 is covered the same way. `adapter/router.go`, `route/route.go`
and the sing-tun fork are not edited.

Merge touch zone beyond the marked lines: the new files repeat the walk over the rule actions and read
the private fields of the rules, so a new action or condition in upstream needs a look. An
unfamiliar action or condition gives "accept", which asks the rules in full.

## Feature and alternatives

Recommended: **004 HOTFIXES**. Up to 1.14 upstream itself asked the rules here, the change is a
regression. The owner expects upstream to fix it and the patch to go (2026-12-19). The register
of 004 exists for such patches: a removal condition is checked on every merge.

- A new feature 024 would outlive its only content: after the removal an empty feature stays. It
  fits only a lasting setting of our own, and a key would have to be removed from the configs of
  L×Box and the launcher later. A key that is off would also leave the default stack open.
- [023 FAST_FAIL](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/023-FAST_FAIL/FEATURE.md)
  is about outbounds that cannot carry a connection, off by default.
- [022 SECURITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/022-SECURITY/FEATURE.md)
  is about root and the daemon `lxd`.

## When we remove it

**What it replaces.** Upstream's `JudgeHostFlow` sends a connection from a tunnel peer to the
device's own address into the tun without asking `route.rules`. As of 2026-12-19 this is so in
`upstream/testing` (`cabe4b238`): the function has not changed since it was added.

**The sign.** A merge brings a change in `adapter/host.go` or in its callers that asks the router.
The marked block then gives a merge conflict or stands next to upstream's own check. If upstream
leaves the behaviour as intended, the fix stays.

**The check.** Remove the marked block and run the end-to-end tests. All of these must pass
without our code:

1. Reject for the endpoint: no TCP, UDP or ICMP packet reaches the tun, over IPv4 and IPv6.
2. `127.0.0.0/8`, `::1` → `direct`, then reject: the packets arrive with the peer's address. It
   fails if upstream asks the rules with the tunnel address instead of loopback; then the presets
   of L×Box and the launcher have to change first.
3. `sniff` first, then reject for the endpoint: refused.
4. `sniff` first, then `direct` for the endpoint: the peer's address is kept.
5. No rule for the endpoint, `final` is a proxy: delivered (LxBox#228).
6. Delivered connections are in the connection list.

**If some fail.** 1 or 3 — the hole is not closed, the fix stays. 2, 4, 5 or 6 — the hole is closed
by upstream, but users lose something: the owner decides.

**What goes.** The marked lines, the three lx files, the unit tests and the line of the register.
The end-to-end tests stay as a guard. Configs need no change: there is no key.

## Acceptance

1. A unit test per rule of the algorithm, with the rule number in its name.
2. End-to-end tests in `lx-test/hostingress`: the six checks above, with the stand-in tun port, over
   WireGuard; closed and open over OpenVPN, IKEv2 and MASQUE.
3. The packages `./route/rule/` and `./lx-test/hostingress/` are added to the list in `lx-ci.yml`; `./route/`,
   `./adapter/` and `./common/trafficcontrol/` are there already. Without a line in the list CI does not run them.
4. For every endpoint type — that its context carries its tag, so that the pass runs.
5. A live check on an Android emulator with sing-tun's own stack: a closed WireGuard node does not
   let the peer in; a listener through Tailscale sees the peer's address. The same run before the
   fix shows the defect in practice, which CONSTITUTION §3.1 asks of a hotfix.

## Live check

Android emulator, 2026-12-19: L×Box `2.27.0-rc.4-dev.55`, stack `go` by default, a WireGuard node whose
peer runs on the host. From the peer: TCP, UDP and ping, each over IPv4 and IPv6.

| Node | Core `v1.15.0-lx.1-rc.5` | Core of this branch, without the `libbox` part of SPEC 189 |
|---|---|---|
| closed (preset `tunnel-ingress`) | all six reach the device | none reaches the device |
| "Allow access to this device" on | not run | all six, with the peer's address |
| no rule for the node, `final` is a tunnel | not run | all six, with the peer's address; listed as `no rule`, `device` |

The VPN itself carried an HTTP request through the node with the node closed and with access on; no crashes.

## Not verified

- Tailscale through a real tun on Android: the emulator run used WireGuard. For Tailscale on
  `2.27.0-rc.4` LxBox#228 confirms delivery with the peer's address.
- The refusal entries in the application: the library under test had no `libbox` part of SPEC 189.
- Android was an emulator, with the new core library put into an L×Box build from CI, not a build of
  its own; no physical phone and no real KDE Connect.
- Tailscale was run once over a local control server (closed, open, KDE Connect; TCP, UDP and ping,
  IPv4 and IPv6). That server is not a part of the repository, so CI checks only the endpoint's context.
- `openconnect`: the core has no server for it. A test checks that its context carries the tag; the
  function it calls is the same.
- The cost for the first packet of a flow: not measured on a phone or a router. On an Apple M1 a delivery takes
  about 1 µs with 30 rules and 6 µs with 300. A refusal costs more under a flood of new flows, because
  upstream's flood counter walks every refusal of the last 30 s: 3 µs at 50 of them, 16 µs at 1000,
  0.2 ms at 10000. The full pass uses the same counter. Repeats of a refused packet are not judged again.
