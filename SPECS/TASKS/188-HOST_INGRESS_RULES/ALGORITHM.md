# ALGORITHM: 188 — rules for connections from a tunnel peer to the device

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · the contract is [SPEC.md](SPEC.md)

Approved by the owner on 2026-12-19 and written.

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Definitions](#3-definitions)
- [4. Rules](#4-rules)
- [5. Invariants](#5-invariants)
- [6. Scenarios](#6-scenarios)
- [7. Limits](#7-limits)
- [8. Intersection with SPEC 187](#8-intersection-with-spec-187)
- [9. What to check in the code](#9-what-to-check-in-the-code)
- [10. Decisions for the owner](#10-decisions-for-the-owner)

## 1. Model

A **host flow** is a new TCP, UDP or ICMP flow that came out of a tunnel endpoint and is
addressed to the endpoint's own address. sing-tun judges its first packet once and remembers
the verdict for the flow.

| Verdict | What happens |
|---|---|
| deliver | the packets go into the tun; the application sees the peer's address |
| accept | the endpoint's stack takes the flow, the full pass runs `route.rules` with sniffing and dials `127.0.0.1`; the application sees `127.0.0.1`. A ping is answered by the endpoint itself, without the rules |
| reject | RST for TCP, ICMP unreachable for UDP and ICMP |
| drop | silence |
| hijack-dns | the datagram goes to the core's DNS |

The pass sees the addresses, the ports and the endpoint's tag. It does not see the name and the
protocol: TCP has no data before the handshake, and upstream's function that the fix hooks into
does not get the first UDP datagram.

## 2. Axioms

- **A1.** For TCP and UDP "accept" never skips a prohibition: the full pass asks every rule. Its
  only cost is the peer's address.
- **A2.** The full pass asks the rules with the destination replaced by loopback (`127.0.0.1` or
  `::1`). Existing configs, the `tunnel-ingress` preset included, are written for it.
- **A3.** `ip_is_private` matches loopback, so "Expose local network" opens the device too, on
  1.14 as well.
- **A4.** The core's early pass (`PreMatch`) cannot answer for a host flow. It returns the same
  "continue" for "a rule leads to `direct`", for "stopped at `sniff`" and for "no rule matched"
  (checked by a test). "Not a reject, so deliver" would lose a prohibition below `sniff`.
- **A5.** The launcher puts `sniff` first for all inbounds, endpoints included. L×Box limits it
  to its own inbounds. `hijack-dns` by `protocol: dns` or port 53 stands above the preset in both.

## 3. Definitions

- **Blind** — the state of the pass after a matched `sniff`, for TCP and UDP: the name and the
  protocol exist, but the pass does not know them.
- **Known condition** — one that the first packet and the state of the device decide: the
  inbound, network, IP version, source and destination addresses and ports, user, process and
  package, Clash mode, network type and state, Wi-Fi, interface addresses, the gateway's MAC, the neighbour's MAC and
  name. Every other condition is a **name condition**: `protocol`, `client`, the `domain` family,
  `rule_set`, `preferred_by`, and any condition upstream adds later.
- **Match result** — yes, no or unknown. Outside the blind state there is no unknown. In the
  blind state every name condition is unknown, and the parts of a rule combine as usual: "no and
  unknown" is no, "yes or unknown" is yes, the inverse of unknown is unknown.
- **Override** — `override_address` or `override_port`.

## 4. Rules

### 4.1 Entry

- **E1.** No tun port, or the tun has no address of the packet's IP version, or the protocol is
  not TCP, UDP or ICMP → accept, as upstream.
- **E2.** The rules are asked with the endpoint's tag and type as the inbound, the peer as the
  source and loopback as the destination (A2).
- **E3.** The endpoint is found by the tag that the core puts into its context at creation. No tag,
  no such endpoint or no router → accept. A new endpoint type that upstream adds is covered at
  once. If its context has no tag, the full pass still asks the rules for TCP and UDP; a ping is
  then answered without them.

### 4.2 Pass

The rules are walked in order. "No" → the next rule. For "yes" and "unknown":

| # | Action of the rule | Yes | Unknown |
|---|---|---|---|
| **P1** | `sniff` | TCP and UDP: blind, next rule. ICMP: next rule | next rule |
| **P2** | `reject` | reject; method `drop` → drop; ICMP with method `reply` → accept, the endpoint answers itself | accept |
| **P3** | `route` without an override, the outbound resolves to `direct` | deliver | remember, next rule (P12) |
| **P4** | `route` to anything else or with an override; the outbound is missing | accept | remember, next rule (P12); outbound `block`: accept |
| **P5** | `bypass` with an outbound | as `route` | as `route` |
| **P6** | `bypass` without an outbound, `resolve` | next rule | next rule |
| **P7** | `route-options` with an override | accept | accept |
| **P8** | `route-options` without an override | next rule | next rule |
| **P9** | `hijack-dns` | UDP: hijack-dns. TCP: accept. ICMP: next rule | port 53: accept; other port: next rule |
| **P10** | any other action | accept | accept |

- **P11.** A `selector` is resolved to its current choice; `urltest` is not, so a rule that leads
  to it gives accept.
- **P12.** An unknown `route` does not forbid: it only says where a connection with some name
  goes, and a peer that sends no such name passes by it. So a remembered `route` does not stop a
  later deliver. If the pass ends in reject, drop or hijack-dns after a remembered `route`, the
  verdict is accept: by the name the full pass may still allow the flow.

### 4.3 End of the rules

- **F1.** No rule matched → deliver, whatever `route.final` is. The absence of a rule is not a
  prohibition; otherwise LxBox#228 and every config without such rules would break.
- **F2.** Exception: `route.final` resolves to a `block` outbound → accept; the full pass refuses.

### 4.4 Delivery and observation

- **D1.** Deliver — upstream's own forwarding: the destination becomes the tun address, the
  source stays the peer.
- **D2.** Every delivered flow is in the connection list: the endpoint as the inbound, the peer as
  the source, the address the peer asked for, the traffic. It can be closed from there. P3 and P5
  show the rule and its outbound. F1 shows `no rule` instead of a rule and `device` instead of an
  outbound.
- **D3.** A flow refused by the pass (P2) is recorded as a refusal by
  [SPEC 189](../189-REFUSED_CONNECTIONS/SPEC.md), not in the connection list.
- **D4.** A flow with the verdict accept is not listed here: the full pass lists it if it finds an
  outbound. A datagram handed to DNS is in the stream of DNS queries, not in this list.
- **L1.** One debug line per matched rule, as the early pass writes. One debug line for accept,
  with the reason: the rule number and "needs a name", "other outbound" or "override".
- **H1.** The rule counters ([SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md)) count the rule that
  gave deliver, reject, drop or hijack-dns. Accept counts nothing here: the full pass counts. F1
  counts nothing: `final` did not carry the flow, and its bytes are not added to `final`.

### 4.5 Life of a verdict

- **V1.** A config reload recreates the core and closes every flow, as now.
- **V2.** A `rule_set` update or a Clash mode change acts on new flows. An open flow lives on,
  as a routed connection does. A `selector` change interrupts a flow whose rule went through it.
- **V3.** A refused flow stays refused while it keeps sending; a new connection is judged anew.

## 5. Invariants

- **I1.** A flow is delivered only by P3, P5 or F1.
- **I2.** A `reject` that the full pass would apply is never skipped. Where the pass cannot know,
  it accepts (A1). Two unknown rules are passed by on purpose, and neither forbids: a `route`
  (P12) and a `hijack-dns` on a port other than 53 (P9).
- **I3.** `stack: system` behaves as before (E1).
- **I4.** The pass never dials, never resolves a name and never wakes a tunnel.
- **I5.** Tailscale: the tailnet filter comes first and is not weakened. It checks every packet
  from a peer before the packet reaches the endpoint's stack, where the flow is judged.

## 6. Scenarios

The endpoint is `wg` unless stated; the peer asks for the device's tunnel address.

| # | Rules in order | Flow | Result |
|---|---|---|---|
| S1 | preset, node closed: `wg` → reject | TCP, UDP | P2: reject |
| S2 | preset, "Allow access to this device": `wg` + `127.0.0.0/8` → `direct`, then reject | TCP | P3: deliver, peer's address |
| S3 | preset, "Expose local network" only: `wg` + `ip_is_private` → `direct`, then reject | TCP | P3: deliver (A3), as on 1.14 |
| S4 | preset, "Allow as gateway" only: `wg` → `vpn-1` | TCP | P4: accept → `vpn-1`; the device is not reached |
| S5 | preset, closed, the rest goes to an outbound: `wg` → `vpn-1` | TCP | as S4 |
| S6 | launcher: `sniff` → `protocol: dns` or port 53 → hijack → preset, closed | TCP 8080 | P1: blind; P9: unknown, next; P2: reject |
| S7 | launcher, "Allow access to this device" | TCP 8080 | P1, P9, P3: deliver, peer's address |
| S8 | S6 or S7 | TCP 53 | P9: accept; the full pass hands it to DNS |
| S9 | L×Box, node closed | UDP 53 | P9: hijack-dns; the preset's DNS rule refuses |
| S10 | `sniff` → `protocol: ssh` → reject → `ip_is_private` → `direct` | TCP 22 | blind; unknown reject → accept: the full pass sniffs and refuses |
| S11 | the same | TCP 8080, not SSH | accept: allowed, the sender is `127.0.0.1` |
| S12 | LxBox#228: `tailscale`, UDP 1716 → `direct` | UDP 1716, then TCP 1716 | P3, then F1: deliver both, peer's address |
| S13 | no rule for the endpoint, `final` is `vpn-1` | TCP | F1: deliver |
| S14 | no rule, `final` is `block` | TCP | F2: accept → refused |
| S15 | `wg` + port 8080 → `direct`, `override_port` 80 | TCP 8080 | P4: accept; the application on port 80 gets it, the sender is `127.0.0.1` |
| S16 | preset, closed | ping | P2: no answer from the device |
| S17 | preset of tunnel routes: `preferred_by: ts` → `ts` before `private` → `direct` | TCP from a tailnet peer | asked with loopback: "no", then P3. With the tunnel address the rule could send the flow back into the tunnel |
| S18 | `sniff` → a site list (`rule_set`) → `proxy`; no rule for the endpoint, `final` is `proxy` | TCP | P12, F1: deliver, peer's address |
| S19 | `sniff` → an ad list (`rule_set`) → reject; no rule for the endpoint, `final` is `proxy` | TCP | unknown reject → accept → `final`: **the device is not reached**, as on 1.14; now it is |
| S20 | `sniff` → `protocol: ssh` → `direct`, then `wg` → reject | TCP 22 | P12: remembered, then reject → accept; the full pass finds SSH and lets it in, the sender is `127.0.0.1` |

## 7. Limits

- A config with `sniff` first and a name rule above the allowing one (S11) loses the peer's
  address for TCP and UDP.
- A config with `sniff` first, a `reject` by name and no rule that allows the endpoint (S19) loses
  access to the device over TCP and UDP when `final` is not `direct`. The same config does not reach the
  device on 1.14 and with `system`. The remedy for both: a rule for the endpoint leading to
  `direct`, above the name rules. With L×Box's template neither happens: its `sniff` does not
  cover endpoints.
- Ping differs between stacks: with `system` the endpoint answers it without asking the rules, as
  on 1.14.
- With delivery into the tun a service that listens on `127.0.0.1` only is not reachable by the
  peer; on the path through `127.0.0.1` it is. This is upstream's behaviour and is not changed.
- After 50 matches of one `reject` in 30 s the refusal becomes silence, as for any rule without
  `no_drop`.
- A refusal made by the full pass (after accept) is recorded by SPEC 189 as well.

## 8. Intersection with SPEC 187

[SPEC 187](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.md)
changes `PreMatch`. This pass is separate and does not call it, for three reasons: A4; the
fast-fail judgement asks whether an outbound can carry the flow, and a delivered flow goes to no
outbound; `tcp_lookahead` acts only when switched on. Both tasks read the rules and neither edits
the other's lines. A `tcp_lookahead` key changes nothing for a host flow.

## 9. What to check in the code

1. The context of every endpoint type carries its tag (SPEC acceptance item 4).
2. The match result "unknown" for `invert`, logical rules, `rule_set` and a rule with both
   `domain` and `ip_cidr`.
3. A `reject` consults its flood counter once per flow.
4. The unknown evaluation reads the private fields of the rules, and the pass repeats the walk
   over the actions: both are compared with upstream on every merge.
5. The pass holds no lock of the endpoint and runs outside the packet loop.
6. An entry without an outbound does not break the readers of the list (the Clash API, the daemon,
   `libbox`).

## 10. Decisions for the owner

1. The algorithm as a whole, always on, without a key; S19 included.
2. F1: without a matching rule the device stays open to the peer. The stricter choice (follow
   `final`) breaks LxBox#228 for configs without a rule.
3. P2 for ping: the prohibition acts. The alternative keeps the 1.14 answer, but then an explicit
   rule for ICMP still does nothing.
4. Decided on 2026-12-19: a connection from outside to the device must be seen in the connection
   list (D2); refused ones are recorded too (D3).
