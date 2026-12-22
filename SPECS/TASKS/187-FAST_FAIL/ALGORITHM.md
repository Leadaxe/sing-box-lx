# ALGORITHM: 187 — `lx.fast_fail`: a real refusal instead of "connected, then dropped"

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [023 FAST_FAIL](../../FEATURES/023-FAST_FAIL/FEATURE.md) · the contract is [SPEC.md](SPEC.md)

§1–§9 are approved by the owner on 2026-12-19 ("yes, I approve the algorithm, write the code"),
the readings of §8 included, and are implemented on the 1.14 line (v1.14.10-lx.57). The code is
written by these rules, every rule has a test with its number in the name. A finding of a stand or
a review first edits this document.

§10 — the 1.15 line: the form `{auto, ipv6_probe}`, the `auto` checks and the IPv6 probe of
nodes. Status of §10: approved by the owner on 2026-12-22; the code is in `lx-1.15`, not released. On the 1.14 line §10 does not apply.

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Definitions](#3-definitions)
- [4. Rules](#4-rules)
- [5. Invariants](#5-invariants)
- [6. Scenarios](#6-scenarios)
- [7. What to check in the code](#7-what-to-check-in-the-code)
- [8. Decisions and open points](#8-decisions-and-open-points)
- [9. Constants](#9-constants)
- [10. The 1.15 line: `auto` and `ipv6_probe`](#10-the-115-line-auto-and-ipv6_probe)

## 1. Model

The **early pass** is the judgement of the first packet of a new flow: a TCP SYN or the first
UDP datagram. It runs on the TUN inbound (stacks `system`, `gvisor`, `mixed`), in the
`auto_redirect` queue and for L3 traffic of peers of WireGuard, OpenVPN and OpenConnect
endpoints. It walks `route.rules` and gives one verdict:

| Verdict | What the stack does |
|---|---|
| accept | the stack takes the flow; the core routes it later in the **main pass**, with sniffing |
| flow | the packets go straight to the port of a tunnel outbound, without the main pass |
| bypass | the packets go around the TUN |
| reject | the stack answers the application with a refusal at once (§4.6) |
| drop | the packet is dropped silently |
| hijack-dns | the datagram goes to the DNS server of the core |

The early pass sees:

- the addresses, ports and IP version of the packet;
- the rules and the config of outbounds;
- the current choice of a `selector`;
- the session state of OpenVPN and OpenConnect (the addresses the server pushed), and on the
  1.15 line of `masque-client` (the addresses the server assigned, and whether the session is up);
- for UDP, the name and protocol a sniffer finds in the first datagram;
- a name from FakeIP or from DNS reverse mapping, when the destination has one.

The early pass does not see:

- for TCP, the name and the protocol: no data comes before the handshake;
- whether the remote host is reachable, whether the server behind the tunnel routes the
  address further;
- which node a `urltest` group will pick for this connection.

## 2. Axioms

- **A1.** An application gets "connection refused" only if its SYN is answered with RST
  before the handshake completes. Once the stack has completed the handshake, any later
  failure is "connected, then dropped". The `system` stack completes the handshake of every
  accepted TCP flow at once; `gvisor` completes it after the outbound has dialled; with a
  `sniff` line the core reads data first, so the handshake completes on every stack.
- **A2.** An application with Happy Eyeballs (RFC 8305) or with a plain loop over the
  addresses of `getaddrinfo` goes to the next address on a refusal at once. After
  "connected, then dropped" it does not: the connection was made.
- **A3.** A WireGuard or AmneziaWG tunnel sends a packet only from its own address of the
  same IP version, and only to a destination inside the union of `allowed_ips` of its peers.
  A packet of a version the tunnel has no address for cannot be sent: the packet path of the
  core already falls back from flow to accept for it.
- **A4.** The addresses (`address`) and `allowed_ips` of a WireGuard or AWG endpoint are
  static config: they are known without the device, also for an endpoint that is built
  lazily, asleep, torn down (`lx.wg.idle`) or switched off by hand.
- **A5.** OpenVPN and OpenConnect get their addresses from the server when the session is
  set up; before that they are unknown. OpenVPN `block-ipv6`, set in the config or pushed by the
  server, forbids IPv6 in the tunnel. `ikev2-client` and `sstp-client` (the 1.15 line) get their
  addresses and MTU from the session the same way.
- **A6.** The stack remembers a verdict per flow (the 5-tuple) for the idle time of the
  flow: a repeated SYN or datagram of the same flow gets the same answer without a new
  judgement.
- **A7.** The upstream `masque-client` endpoint (the 1.15 line; the 1.14 line has no such
  endpoint) sends a packet only from its own address of the same IP version. With `address` in
  the config those are the addresses of every session: the endpoint ignores the server's
  ADDRESS_ASSIGN, so they are known without a session, also for an endpoint asleep by
  `on_demand`. Without `address` the server assigns them (ADDRESS_ASSIGN) when the session is set
  up, and may refuse one version; the endpoint keeps the addresses of an ended session, so they
  are current only while a session is up. The routes the server advertises (ROUTE_ADVERTISEMENT)
  come with the session; the config has no list of destinations.

## 3. Definitions

- **Check** — `ip_version` or `allowed_ips`.
- **F** — the set of checks turned on by `lx.fast_fail` (C1–C3).
- **L** — the lookahead set of a TCP flow (C4, L1, L3): the IP versions that enter the
  lookahead and the checks of F that run there.
- **Lookahead** — the early pass of a TCP flow after a `sniff` line with `tcp_lookahead`
  (§4.5).
- **D** — the destination the checks look at: the destination after `route-options`. If it is
  a name (FakeIP), D is the address of the packet's IP version among the resolved addresses,
  if there is one; otherwise D has only a version, the version of the packet.
- **J(o, D, S)** — the judgement of outbound `o` for destination D with the set of checks S:
  `refuse(reason)` or `pass` (§4.2).

## 4. Rules

### 4.1 Config

- **C1.** `lx.fast_fail` absent, `false`, or an object without a check turned on — fast-fail is
  off. The early pass works as now, and a `tcp_lookahead` anywhere is a load error (C6).
- **C2.** `true` — F = {`ip_version`, `allowed_ips`}.
- **C3.** An object — the keys `ip_version` and `allowed_ips`, each `true` or `false`; a key not
  named is off.
- **C4.** `tcp_lookahead` is a key of the `sniff` action of a `route.rules` entry:
  - absent or `false` — no lookahead;
  - `true` — both IP versions enter the lookahead; the checks are those of F;
  - an object — `ip_version` is a list of versions from {4, 6}, a repeated version counts once:
    **only TCP of these versions enters the lookahead**, and for them the `ip_version` check
    runs. Without `ip_version` both versions enter and the `ip_version` check does not run.
    `allowed_ips` is `true` or `false`, absent is off. An object without a check turned on
    equals `false` (§8).
    *The decision of AI PM 2026-12-19:* the list sets which versions go into the lookahead at
    all; TCP of a version outside the list stops at the `sniff` line, as now, `allowed_ips`
    included.
- **C5.** Load errors of the form, verbatim:
  - `lx.fast_fail must be true, false or an object`
  - `lx.fast_fail: unknown key <key>`
  - `lx.fast_fail.ip_version must be true or false`, the same for `allowed_ips`
  - `tcp_lookahead must be true, false or an object`
  - `tcp_lookahead: unknown key <key>`
  - `tcp_lookahead.ip_version must be a list of IP versions: 4, 6`
  - `tcp_lookahead.ip_version: empty list; list the versions, or leave the key out`
  - `tcp_lookahead.allowed_ips must be true or false`
- **C6.** The cross check at load, for every `route.rules[i]` with `sniff` and `tcp_lookahead`
  turned on, verbatim:
  - fast-fail off → `route.rules[<i>]: tcp_lookahead requires lx.fast_fail`
  - the object names `ip_version` and F lacks it →
    `route.rules[<i>]: tcp_lookahead.ip_version requires lx.fast_fail.ip_version`
  - the object names `allowed_ips: true` and F lacks it →
    `route.rules[<i>]: tcp_lookahead.allowed_ips requires lx.fast_fail.allowed_ips`
  `tcp_lookahead: true` with fast-fail on never fails: it takes what F has.
- **C7.** A `sniff` line with `tcp_lookahead` whose conditions do not let TCP in
  (`network: udp`) is not an error: the key has no effect there.
- **C8.** The canonical form: the off forms of `lx.fast_fail` (C1) are dropped from the block,
  `tcp_lookahead: false` and an object without checks are dropped from the action; the rest
  stays as written.
- **C9.** No build tag: the keys act in every build.

### 4.2 The judgement of an outbound

- **J1. What is judged.** The outbound the rule names, or `route.final` at the end of the
  rules. A group is resolved first:
  - `selector` — its current choice, resolved again if it is a group;
  - `urltest` — it picks a node for every connection, so J refuses only if **every** member
    refuses (each member judged by J1–J7); one member that passes is enough to pass.
  A node with `detour` is judged by itself: the `detour` below it carries the tunnel, not the
  connection. `chain` and every type outside J2 pass.
- **J2. Types with a judgement.**

  | Type | `ip_version` | `allowed_ips` | Where the facts come from |
  |---|---|---|---|
  | `wireguard` endpoint (WireGuard, AmneziaWG, WARP over WireGuard) | yes | yes | config: `address`, the union of `peers[].allowed_ips` (A4) |
  | `openvpn` client endpoint | yes | no | the current session: the addresses of the session; `block-ipv6` counts as no IPv6 (A5) |
  | `openconnect` endpoint | yes | no | the current session: the addresses from the server (A5) |
  | `masque-client` endpoint, the 1.15 line (WARP over MASQUE included) | yes | no | `address` from the config, in any state; without it, the addresses the server assigned to the session that is up (A7) |
  | `ikev2-client` and `sstp-client` endpoints, the 1.15 line | yes | no | the current session: the addresses from the server (A5) |

  Every other type passes: `direct`, `bridge`, `tailscale`, the `masque` outbound, the
  `masque-server` endpoint, the `openvpn` server endpoint, proxy protocols, `chain`, `block`.
- **J3. Unknown is not "no".** An OpenVPN or OpenConnect endpoint without a configured
  session has no judgement: pass; neither has an `ikev2-client` or `sstp-client` whose session is
  not up, or an `sstp-client` still negotiating an address of either version. A WireGuard endpoint has facts from the config in any state:
  J never builds, wakes or dials a tunnel and does not look at whether it is up. A `masque-client`
  endpoint with `address` is judged like WireGuard, in any state; without `address` like OpenVPN:
  only while a session is up, otherwise pass. J never starts, resumes or dials its tunnel.
- **J4. `ip_version`.** v is the version of D. The outbound has no address of version v →
  `refuse("has no IPv<v> address")`. v = 6 and the MTU of the tunnel in its settings is below
  1280 → `refuse("has MTU <mtu>, below the IPv6 minimum 1280")`: IPv6 does not work in such a
  tunnel, and the packet path of the core already treats it so. In the lookahead the check runs
  only if L has it.
- **J5. `allowed_ips`.** D is an address and lies outside the union of `allowed_ips` →
  `refuse("outside allowed_ips")`. D without an address (a name not resolved) — the
  check is skipped. In the lookahead the check runs only if L has it.
- **J6. Order.** `ip_version` first, then `allowed_ips`; the first refusal gives the reason.
- **J7. Cost.** J reads two cached addresses and looks up one prefix set; no network, no
  locks held across a network call. For a `masque-client` endpoint without `address` J also reads
  whether the session is up: two short locks the client never holds across a network call.
- **J8. ICMP** flows are never judged.

### 4.3 The early pass for UDP

- **U1.** Fast-fail off — no change.
- **U2.** Fast-fail on — the pass runs as now. At every point where it asks an outbound —
  the `route` action and the end of the rules (`route.final`) — J with F runs first. `refuse` → verdict reject. `pass` → the pass continues as now: the
  outbound's own answer (flow, accept, its own reject) stands. A `bypass` with an outbound is not
  judged: its branch turns every answer of the outbound except flow into bypass, so a refusal
  would be lost there.
- **U3.** Where the pass stops without reaching an outbound, there is no judgement and the
  verdict is accept, as now: a `sniff` line that needs more data (a QUIC ClientHello in two
  Initial packets), an empty first datagram, an unknown action.

### 4.4 The early pass for TCP without `tcp_lookahead`

- **T1.** Now: TCP walks the rules until the first `sniff` or `hijack-dns` line it matches (on
  any port, not only 53) and stops there with accept; without such a line it reaches an outbound
  like UDP. On the way, as for UDP: a `resolve` that fails gives reject, and a `route` to a FakeIP
  destination without a resolved address of the packet's version gives the router's own reject
  (`route/route.go`, `PreMatch` and `preMatchFlow`).
- **T2.** Fast-fail on: until the first matched `sniff` line TCP is judged as UDP (U2) — a
  `route` or `route.final` reached before any `sniff` line gets J with F. A matched `sniff` line without `tcp_lookahead` — accept, as now.

### 4.5 The lookahead: continuing without a name

- **L1. Entry.** A TCP flow matches a `sniff` line with `tcp_lookahead` turned on, and the line
  admits the flow's IP version (C4). L is the set of that line. Nothing is sniffed; the pass goes
  on to the next rule. A version the line does not admit — stop at the line: accept, as now.
- **L2. Matching.** The rules are matched as usual. The name and the protocol are absent,
  except a name from FakeIP or reverse mapping, which the pass has for UDP too.
- **L3. By action** of the matched rule:

  | Action | What happens |
  |---|---|
  | `sniff` with `tcp_lookahead` | the line admits the version → L becomes the intersection of L and the set of this line, the pass goes on; it does not → stop: accept |
  | `sniff` without `tcp_lookahead` | stop: accept |
  | `route-options` | applied as now (override address and port); the pass goes on |
  | `route` | J(o, D, L): `refuse` → reject. Otherwise the outbound's own answer is asked: its reject or drop is executed; flow, bypass or "continue" → accept. The router's own refusal of a FakeIP destination without a resolved address does not apply: accept |
  | `bypass` with an outbound | stop: accept, not judged (U2) |
  | `bypass` without an outbound | stop: accept |
  | `reject` | executed as in the early pass now: reject; the method `drop` — drop. A rule that matched without a name refuses; the application goes on by itself (for example to IPv4, which with `{ip_version:[6]}` takes the usual path with the name). The flood counter of the rule applies as now: past 50 matches of the line in 30 s without `no_drop` the refusal turns into a silent drop (O4) |
  | `hijack-dns` | stop: accept, as now for TCP |
  | `resolve` | not run: no DNS query in the packet path; the pass goes on, D of a FakeIP name has only the version |
  | any other action | stop: accept |

- **L4. The end of the rules.** J(`route.final`, D, L): `refuse` → reject, otherwise accept.
- **L5. Never flow or bypass.** The lookahead gives only reject, drop or accept: TCP stays a stream,
  so the main pass sniffs it and applies the rules by name.
- **L6. The main pass** of an accepted TCP flow does not change.

### 4.6 What the application gets

- **O1.** Reject on TCP: RST with ACK in answer to the SYN, from the destination address; the
  handshake does not happen; the application gets "connection refused". Reject on UDP: ICMP
  port unreachable from the destination address (IPv4 type 3 code 3, IPv6 type 1 code 4); a
  connected UDP socket gets "connection refused" on the next call.
- **O2.** On `system`, `gvisor` and `mixed` the answer is built by the TUN flow dispatcher
  before the stack. In the `auto_redirect` queue TCP gets the reset mark (the kernel sends the
  RST); UDP goes on into the TUN, is judged there again and answered by the dispatcher.
- **O3.** The verdict is remembered for the flow (A6): TCP for the transitory timeout of the
  dispatcher, UDP for `udp_timeout`; every packet of the flow extends the entry. A flow refused
  while an OpenVPN session had no IPv6 stays refused while it keeps sending, even if the session
  gets IPv6 meanwhile.
- **O4.** The refusal of an outbound by fast-fail (J, U2, L3, L4) is the reject verdict itself, not
  a `reject` rule: it does not pass the flood counter of a rule (`RuleActionReject.Error`: past 50
  matches in 30 s without `no_drop` the method `default` becomes a drop) and stays a refusal however
  often it comes. A `reject` rule matched in the lookahead goes through that counter as any rule of
  the early pass now (L3).

### 4.7 Log

- **G1.** One `debug` line per refusal, after the common head
  `pre-match: fast-fail reject <network> connection from <source> to <destination>: `:
  - J4 — `outbound/<type>[<tag>] has no IPv<v> address` or
    `outbound/<type>[<tag>] has MTU <mtu>, below the IPv6 minimum 1280`;
  - a `reject` rule in the lookahead (L3) — `rule[<i>] matched without a name`;
  - J5 — `outside allowed_ips of outbound/<type>[<tag>]`;
  - a `urltest` (J1) — `no member of outbound/urltest[<tag>] can deliver it`.
- **G2.** No other new lines: the matched rules are already logged by the pre-match line of
  each rule.
- **G3.** The level is `debug`, as the upstream line for a FakeIP destination without an address
  of the packet's version.

### 4.8 The rule match counters ([SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md))

- **H1.** A fast-fail reject is counted once at the rule whose `route` led to the outbound, or at
  the final outbound index after the rules; a `reject` rule in the lookahead — at that rule. As
  any reject of the early pass now: the flow ends there.
- **H2.** A lookahead that ends with accept counts nothing in the early pass; the main pass
  counts the rule that routes the flow.
- **H3.** The lines a refused flow passed (`sniff`, `route-options`) are not counted, as for UDP
  flows decided in the early pass now.
- **H4.** In the `auto_redirect` queue a TCP reject is counted there (the flow never reaches the
  TUN); a UDP reject is counted in the TUN.

## 5. Invariants

- **I1.** Fast-fail off — the early pass behaves as upstream; any `tcp_lookahead` is a load
  error.
- **I2.** Fast-fail only adds reject. It never turns a refusal into acceptance and never sends
  packets anywhere new. A refusal can still hit a connection that the main pass would route by
  name elsewhere (S1, S3b, S19).
- **I3.** The judgement never builds, wakes or dials a tunnel (J3, J7).
- **I4.** An OpenVPN or OpenConnect endpoint without a session, or a `masque-client` endpoint
  without `address` and without a session, is never refused by `ip_version` (J3).
- **I5.** The lookahead never gives flow or bypass for TCP (L5).
- **I6.** A `urltest` group is refused only if all its members are (J1).
- **I7.** ICMP is not touched (J8).

## 6. Scenarios

Fast-fail is on (`true`) unless the row says otherwise. "wg-v4" is a WireGuard endpoint with
only an IPv4 address and `allowed_ips: 0.0.0.0/0, ::/0`. The stack is `system` unless said.

| # | Config (rules in order) | Connection | Result |
|---|---|---|---|
| S1 | `[sniff + tcp_lookahead {ip_version:[6]}] → [ru-domains → direct-out] → [reject]` | TCP over IPv6 to a Russian site | Lookahead: `ru-domains` does not match without a name; `[reject]` matches → reject (L3), RST. The application goes to IPv4; IPv4 does not enter the lookahead (L1), stops at `sniff`, the main pass finds the name → `direct-out`. The price: IPv6 is not used for such sites |
| S2 | `[sniff + tcp_lookahead] → [reject ip_version 6] → [ru-domains → direct]` | TCP over IPv6 | `[reject ip_version 6]` matches → reject (L3): RST before the handshake, the application goes to IPv4 |
| S3 | `[reject ip_version 6] → [sniff + tcp_lookahead] → [ru-domains → direct] → [reject]` | TCP over IPv6 | Early pass: reject before `sniff`, RST at once — as now, without fast-fail |
| S3a | the same | TCP over IPv4 to a non-Russian site | Lookahead: `ru-domains` does not match, `[reject]` matches → reject: RST before the handshake instead of "connected, then dropped" |
| S3b | the same | TCP over IPv4 to a Russian site | **A refusal before the name.** `ru-domains` does not match without a name, `[reject]` matches → RST; the site is not reachable over IPv4. Today it works. With `{ip_version:[6]}` IPv4 does not enter the lookahead and goes to `direct` by name (S1) |
| S4 | `[sniff + tcp_lookahead] → final wg-v4` | TCP over IPv6 | L4: J(wg-v4) refuses "has no IPv6 address" → RST before the handshake (a `reject` rule above `sniff` gave it in 3–4 ms on the stand); a dual-stack application goes to IPv4 |
| S5 | `[sniff + tcp_lookahead {ip_version:[6]}] → final wg-v4` | TCP over IPv4 | L1: IPv4 is not in the list → stop at `sniff`: accept |
| S6 | `[sniff] → final wg-v4` (no key) | TCP over IPv6 | accept at `sniff`, as now: "connected, then dropped" |
| S7 | `[route → wg-v4]`, no `sniff` line | TCP over IPv6 | T2: J refuses → RST |
| S8 | `[sniff] → final wg-v4` | UDP over IPv6, a DNS query | U2: J refuses → ICMP port unreachable on every stack (now `system` is silent for 3 s) |
| S9 | `[sniff] → final wg-v4` | QUIC over IPv6 with a two-packet ClientHello | U3: the sniffer needs more data → accept, as now |
| S10 | final wg-v4, asleep by `lx.wg.idle` | TCP over IPv6 without `sniff` | J from the config: RST; the endpoint is not woken |
| S11 | final: an OpenVPN endpoint while the session is reconnecting | UDP over IPv6 | J3: no session → pass → as now |
| S12 | final: `urltest [wg-v4, vless-node]` | TCP over IPv6, lookahead | J1: `vless-node` passes → accept |
| S13 | final: `urltest [wg-v4, awg-v4]` | TCP over IPv6, lookahead | J1: both refuse → RST, reason "no member of outbound/urltest[…] can deliver it" |
| S14 | final: WireGuard with `allowed_ips: 10.0.0.0/8` | TCP to 8.8.8.8, lookahead `true` | J5: outside `allowed_ips` → RST |
| S15 | the same, lookahead `{ip_version:[6]}` | TCP to 8.8.8.8 | L1: IPv4 does not enter the lookahead, `allowed_ips` is not checked → accept |
| S15a | the same, lookahead `{allowed_ips: true}` | TCP to 8.8.8.8 | both versions enter; J5 → RST; `ip_version` is not checked |
| S16 | `lx.fast_fail` absent, a `sniff` line with `tcp_lookahead` | — | load error `route.rules[0]: tcp_lookahead requires lx.fast_fail` |
| S17 | `lx.fast_fail: {ip_version: true}`, `tcp_lookahead: {allowed_ips: true}` | — | load error `route.rules[<i>]: tcp_lookahead.allowed_ips requires lx.fast_fail.allowed_ips` |
| S18 | `lx.fast_fail` absent | any | everything as now, UDP included |
| S19 | `[sniff + tcp_lookahead] → [ru-domains → direct-out] → final wg-v4` | TCP over IPv6 to a Russian site | **A false refusal.** Without a name `ru-domains` does not match, L4: J(wg-v4) refuses → RST, though by name the flow would go to `direct-out`. A dual-stack application moves to IPv4; with `{ip_version:[6]}` IPv4 takes the main pass and goes through `direct-out`. With `true` IPv4 enters the lookahead too and for `allowed_ips` or a site without IPv4 there is no other address: a connection that works today breaks |
| S20 | **The boundary.** `[sniff + tcp_lookahead {ip_version:[6]}] → [ru-domains → direct-out] → [reject port 25] → [sniff] → [reject]` | TCP over IPv6 to port 25 | Lookahead: `ru-domains` does not match without a name, `[reject port 25]` matches → reject (L3): a real refusal |
| S20a | the same | TCP over IPv6 to a Russian site, port 443 | Lookahead: `ru-domains` and `[reject port 25]` do not match, the second `sniff` has no `tcp_lookahead` → stop: accept (L3). The main pass finds the name → `direct-out` over IPv6 |
| S20b | the same | TCP over IPv6 to another site, port 443 | As S20a up to the second `sniff`: accept; the main pass finds no rule by name, the last `[reject]` drops it after the handshake, as today |
| S21 | `[sniff + tcp_lookahead {ip_version:[6]}] → final warp-v4`, a `masque-client` endpoint with `address` only IPv4, asleep by `on_demand` (1.15 line) | UDP over IPv6; TCP over IPv6 | J from the config: ICMP port unreachable; RST in the lookahead. The tunnel is not woken |
| S22 | final: a `masque-client` endpoint without `address`; the server assigned IPv4 and refused IPv6 (1.15 line) | UDP over IPv6 | session up: J refuses "has no IPv6 address" → ICMP; session reconnecting: J3, pass → flow, as now |

### 6.1 Limits

- Rules by name are invisible to the lookahead (S1, S3b, S19): a `reject` rule, `route.final` or
  the outbound of an IP rule can refuse a flow that the main pass would send elsewhere by name.
- **With `tcp_lookahead` for IPv4 (`true` or a list with 4) a config "allowed by a list of
  domains, the rest is `reject`" stops letting IPv4 through:** the refusal comes before the name
  (S3b). So generators are recommended `{"ip_version": [6]}`: for IPv6 the application has IPv4 to
  go to, for IPv4 it has nothing.
- **The boundary.** In a config where a `reject` is passed only by a rule by name ("allowed by a
  list of domains, the rest is `reject`"), a `sniff` line without `tcp_lookahead` is put after the
  rules that need no name and before the final `reject` (S20): the lookahead stops there with
  accept, so "below without a name, do not decide". The rules above the boundary refuse for real,
  the rest goes to the main pass as today. This is the recommended form for such configs, instead
  of leaving `tcp_lookahead` off. Both `sniff` lines carry the same `sniffer` list (both without
  one is the same): the main pass then skips the second line after the first one sniffed the
  protocol (`duplicate sniff skipped`) or failed on it (`sniff skipped due to previous error`).
  With different lists the second line sniffs again and, for a flow whose first sniff failed,
  waits out its timeout once more. One case waits again even with equal lists: the client sent
  part of a protocol message and the first line timed out wanting more data
  (`sniff.ErrNeedMoreData`).
- A `reject` rule that matches every connection (for example `reject ip_version 6` above `sniff`,
  or the last `reject` the lookahead reaches) turns from a refusal into a silent drop past 50
  matches in 30 s, as every `reject` rule does now (O4); on a phone with IPv6 that comes quickly.
  *Recommendation, approved by the owner 2026-12-19:* generators put `"no_drop": true`
  on such a line.
- A UDP flow whose sniffing needs more than the first datagram (a QUIC ClientHello in two
  packets) is accepted without a judgement in this version (U3).
- A `urltest` group is judged by all its members (J1): one proxy member is enough to accept.
- An application that does not fall back on a refusal (one address, no retry) sees a refusal
  instead of a dropped connection: the outcome for it is the same.
- A refused UDP flow reaches only applications with a connected socket (O1); whether Android
  delivers the ICMP to applications is not checked.
- The gVisor stack judges a TCP flow the dispatcher accepted a second time, in its TCP
  forwarder; the lookahead is cheap and gives the same verdict.
- A `masque-client` endpoint has no `allowed_ips` check: the routes the server advertises come
  with the session, not from the config. A destination outside them is accepted and gets "no
  route" from the endpoint after that, as now.
- The `ip_version` check sees only that a tunnel has an address of the version, not that the
  network behind it carries that version: a WARP node with both registration addresses in
  `address` is never refused, whether its IPv6 works or not.

## 7. What to check in the code

- The judgement looks at the final IP version after `route-options` (an override address of the
  other version) and at the resolved address of a FakeIP name.
- `ip_version` reads the addresses of a WireGuard endpoint from the cached config copy, not
  from the device (a lazy or torn-down endpoint has no device).
- `allowed_ips` uses the static prefix list from the config, not the device table (the table
  needs a started endpoint).
- `masque-client` reads `address` from the client's options, not from the device: the device
  gets the addresses only with a session. Without `address` the stored session state counts only
  while the client reports a session up: the state is not cleared when a session ends.
- The lookahead result is turned into accept before the counter of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) reads the result of
  the early pass.
- A second `sniff` line with `tcp_lookahead` narrows L, the list of versions included; it never
  widens it.
- The IP version of the flow is checked against the list of the line before entering the
  lookahead (L1); the version is that of the packet, not of D.
- `tcp_lookahead` on a `sniff` line of a logical rule is read from the action of the outer rule.

## 8. Decisions and open points

The owner's decisions of 2026-12-19:

- the checks `ip_version` and `allowed_ips`, from the settings of the tunnel, without probes or
  dials; TCP and UDP;
- the `lx.fast_fail` block, `true` or an object; off by default, as upstream; the recommended
  form for the project's clients is `lx.fast_fail: true`;
- UDP needs no key of its own;
- TCP: the key `tcp_lookahead` on the `sniff` action, which only narrows `lx.fast_fail`;
- in the lookahead the rules match without a name; a `reject` rule that matched without a name
  is executed as a real refusal (the owner: "if without a domain it hit a reject, that is a
  refusal, not a second attempt; make the second one over v4"); flow and bypass count as accept;
  `hijack-dns` stops the pass;
- refusals that need no name are put above `sniff` — a recommendation to generators, not code;
- the recommended form for generators (L×Box, the launcher): `"lx": {"fast_fail": true}` and
  `"tcp_lookahead": {"ip_version": [6]}`;
- a `reject` rule matched without a name is a real refusal, for both IP versions. Whoever writes
  a `reject` without conditions and turns the lookahead on for IPv4 gets a refusal before the
  name (S3b): that is the responsibility of the config's author, not a case for the code;
- the boundary (§6.1, S20): a `sniff` line without `tcp_lookahead` below stops the lookahead —
  "below without a name, do not decide". It is the recommended form for configs where a
  `reject` is passed only by a rule by name, instead of the advice not to turn `tcp_lookahead`
  on; both `sniff` lines carry the same `sniffer` list.

The owner approved the algorithm on 2026-12-19: "yes, I approve the algorithm, write the code".

The decision of AI PM 2026-12-19, approved by the owner with the algorithm: `tcp_lookahead.ip_version` sets which IP
versions enter the lookahead at all; TCP of a version outside the list stops at `sniff`, as now,
`allowed_ips` included; `true` and an object without `ip_version` — both versions.

Readings that went to the owner with the algorithm and were approved with it on 2026-12-19:

- **J1, `urltest`.** Judged by all members, not by the current pick, because the group picks
  per connection.
- **J2, J3.** OpenVPN and OpenConnect are judged by the addresses of the current session, not
  by the config; without a session they pass. `allowed_ips` applies only to WireGuard and AWG.
- **C3, C4.** A key not named in an object is off; an object without checks equals `false`.
- **C4, the double role of the list (kept).** `ip_version` in `tcp_lookahead` both admits
  versions and turns on the `ip_version` check. So there is no form "lookahead only for IPv6,
  only `allowed_ips`" when `lx.fast_fail` has no `ip_version` (the list is then a load error,
  C6), and `{"allowed_ips": false}` equals `false`, though a lookahead without outbound checks
  would still execute `reject` rules. Recommendation: keep it so; the recommended form does not
  hit either case.
- **J4, MTU.** A tunnel with MTU below 1280 counts as one without IPv6.
- **U2, L3, `bypass`.** A `bypass` with an outbound is not judged, so the upstream branch needs no
  edit; judging it would take one more insertion.
- **L3, `resolve`.** Not run in the lookahead: a DNS query per SYN would sit in the packet path.
- **S19.** The false refusal of a flow routed by name is the price of the lookahead; with the
  recommended `{ip_version:[6]}` it touches only IPv6, where the application has IPv4.

The owner's decision of 2026-12-19 on the upstream `masque-client` (the 1.15 line): to the note
"neither MASQUE refuses by IPv6 yet … the upstream client on 1.15 technically could, that is a
separate decision" the owner answered "do it." (in Russian: «сделать.»). The rule is A7 and the
`masque-client` row of J2: by `address` like WireGuard, by the session like OpenVPN, without
`allowed_ips`. The `masque` outbound stays outside J2.

## 9. Constants

None. The answer to the application and the remembered verdict use the timeouts of the TUN
flow dispatcher as they are.

## 10. The 1.15 line: `auto` and `ipv6_probe`

Status: approved by the owner on 2026-12-22, whole. The decisions it rests on are the owner's, 2026-12-21 —
2026-12-22, and of AI PM on the questions Q1–Q7, 2026-12-22 (§10.8). On the 1.15 line §1–§9 keep
acting, except what this section replaces: C1–C3 (by K1–K6), C6 (by K8), the row "every other type
passes" of J2 (by AU1–AU3). The 1.14 line keeps the form and the behaviour of v1.14.10-lx.57.

### 10.1 Model and axioms

- **P1.** `auto` judges an outbound by its settings and by the local state of the host, without
  network: `ip_version`, `allowed_ips`, `network`.
- **P2.** `ipv6_probe` judges whether IPv6 works through a node: a TLS handshake to an IPv6
  address through the outbound. The result is a mark of the outbound: unknown, works or fails,
  with the time it was set.
- **P3.** The filters run one after the other: `auto` first, then the probe. What `auto` passes,
  the probe still judges (the owner). Example: a WireGuard server gave the client `fd00::…`, and the
  server has no NAT66 — `auto` sees an IPv6 address and passes, the probe fails.
- **A8.** Every IPv6 link carries at least 1280 bytes (RFC 8200 §5); a Packet Too Big below 1280
  is dropped and the path MTU never goes below 1280 (RFC 8201 §4). So TCP with full packets both
  ways checks the 1280 floor too, for UDP as well: a separate QUIC probe and separate TCP and UDP
  marks are not needed.
- **A9.** Through a proxy node IPv6 leaves on the node's server: the client's network and the
  `detour` of the node do not change whether it works. Through `direct` and through an endpoint
  (a tunnel that carries the application's IP packets whole) it depends on the network up to the
  node.
- **A10.** The stand of 2026-12-22 on the router: on a path that cuts large packets
  (MASQUE over HTTP/3, MTU 1440) a small HTTP exchange over IPv6 passes (a request to :80 returns
  301), a TLS handshake over IPv6
  fails 0/3, over IPv4 passes 3/3; without a timeout of its own the failure came in 11–16 s. On a
  native IPv6 host the ClientHello with X25519MLKEM768 is ≈1.6 KB, the answer of
  2606:4700:4700::1111 is ≈4.8 KB and of 2001:4860:4860::8888 ≈5.7 KB; 2001:4860:4860::8888 gives no
  answer on port 80.

### 10.2 Config

- **K1.** `lx.fast_fail` absent or `false` — off, as upstream (C1 stays: a `tcp_lookahead` is a
  load error). `true` — everything by default, exactly:

  ```json
  "fast_fail": {
    "auto": { "ip_version": true, "allowed_ips": true, "network": true },
    "ipv6_probe": {
      "exclude": ["wireguard", "openvpn-client", "openconnect", "masque-client"],
      "addresses": ["2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1",
                    "1.1.1.1", "8.8.8.8", "223.5.5.5"],
      "ttl": "30m", "timeout": "5s"
    }
  }
  ```

  Why Alibaba DNS (`2400:3200::1`, `223.5.5.5`) is the third pair (the owner, 2026-12-22): the
  probe of a proxy node leaves from its server, usually abroad, but the probe of `direct` leaves
  from the user's own network. In China Cloudflare and Google are blocked; with neither IPv4 nor
  IPv6 answering, `direct` would stay unknown for good and refuse IPv6 even with working IPv6
  (PR4). Alibaba DNS works in China and is not blocked in Russia and Iran, so the probe gets an
  answer. Measured on 2026-12-22 from a Mac: `223.5.5.5:443` answers a TLS 1.3 handshake to the
  address written as a number, group X25519MLKEM768, 5744 bytes read and 1604 written — an answer
  above 1280, as with the other pairs.

- **K2.** An object has the keys `auto` and `ipv6_probe`. **A key not named takes its default**
  (the owner), at every level: `{"auto": true}` also turns the probe on with its defaults; the
  probe is turned off by `"ipv6_probe": false`. This differs from C3 of the 1.14 line, where a key
  not named is off.
- **K3.** `auto`: `true` — the three checks; `false` — none; an object of `ip_version`,
  `allowed_ips`, `network`, each `true` or `false`, a key not named is `true`.
- **K4.** `ipv6_probe`: `true` — the defaults of K1; `false` — off; an object of `exclude`,
  `addresses`, `ttl`, `timeout`, a key not named takes its default. A list that is given replaces
  the default list, it is not merged with it. `exclude: []` probes every type, tunnels included.
  `exclude` names outbound and endpoint types; `wireguard` covers WireGuard, AmneziaWG and WARP over
  WireGuard. `addresses` are IP addresses written as numbers, of both families: the IPv6 ones are
  the probe, the IPv4 ones are the control (PR4).
- **K5.** F on the 1.15 line is the set of `auto` checks turned on plus `ipv6_probe` if it is on.
  An empty F (`{"auto": false, "ipv6_probe": false}`) is fast-fail off (C1).
- **K6.** Load errors of the form, verbatim:
  - `lx.fast_fail must be true, false or an object`
  - `lx.fast_fail: unknown key <key>`
  - `lx.fast_fail.<key> is the form of the 1.14 line; here it is lx.fast_fail.auto.<key>` — for
    `ip_version` and `allowed_ips` at the top of the object: the flat form of the 1.14 line does not
    load (the owner: no compatibility)
  - `lx.fast_fail.auto must be true, false or an object`
  - `lx.fast_fail.auto: unknown key <key>`
  - `lx.fast_fail.auto.<key> must be true or false`
  - `lx.fast_fail.ipv6_probe must be true, false or an object`
  - `lx.fast_fail.ipv6_probe: unknown key <key>`
  - `lx.fast_fail.ipv6_probe.exclude must be a list of outbound types`
  - `lx.fast_fail.ipv6_probe.exclude: unknown outbound type <type>`
  - `lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses`
  - `lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)`
  - `lx.fast_fail.ipv6_probe.addresses: empty list; list the addresses, or leave the key out`
  - `lx.fast_fail.ipv6_probe.ttl must be a positive duration`, the same for `timeout`
- **K7.** `tcp_lookahead` keeps the forms of C4 and gains the key `network` (`true` or `false`).
  `true` takes all of F, the probe included. In an object a key not named is off, as on the 1.14
  line (it narrows F). The list `ip_version` admits the versions (L1) and turns on for them the
  IP-version judgements of F: `auto.ip_version` and, for IPv6, the probe. So the recommended form
  `{"ip_version": [6]}` gives TCP over IPv6 both; the probe has no key of its own in the
  lookahead (Q1).
- **K8.** The cross check (replaces C6), verbatim:
  - fast-fail off → `route.rules[<i>]: tcp_lookahead requires lx.fast_fail`
  - `ip_version` named, F has neither `auto.ip_version` nor the probe →
    `route.rules[<i>]: tcp_lookahead.ip_version requires lx.fast_fail.auto.ip_version or lx.fast_fail.ipv6_probe`
  - `allowed_ips: true`, F lacks it →
    `route.rules[<i>]: tcp_lookahead.allowed_ips requires lx.fast_fail.auto.allowed_ips`
  - `network: true`, F lacks it →
    `route.rules[<i>]: tcp_lookahead.network requires lx.fast_fail.auto.network`
- **K9.** The canonical form: as C8; `true` stays `true`, an object keeps the keys as written.
- **K10.** The recommended form for the project's clients stays `"lx": {"fast_fail": true}` with
  `"tcp_lookahead": {"ip_version": [6]}` on the `sniff` line.

### 10.3 `auto`

- **AU1. `ip_version`.**
  - The tunnel endpoints of J2 — J2–J4 as now.
  - `socks` with `version` `4` or `4a` — an IPv6 destination is refused always: the protocol has no
    IPv6 address (`outbound/socks[<tag>] is SOCKS4, without IPv6`).
  - `direct` — by the addresses of its interface: `bind_interface` if set, otherwise the default
    interface the core tracks. A loopback D always passes: `::1` and `127.0.0.0/8`. By the scope of D: a link-local D (`fe80::/10`) needs any IPv6
    address on the interface, `fe80::` included; a ULA D (`fc00::/7`) needs a ULA or a global
    one; any other IPv6 D needs a global one; an IPv4 D needs an IPv4 address. The facts are taken
    again at every change of the network. The interface is not known yet — pass (J3). The reason
    is `outbound/direct[<tag>] has no IPv6 address for <link-local|ULA|global> destinations on <interface>`,
    for an IPv4 D `outbound/direct[<tag>] has no IPv4 address on <interface>`. This replaces
    "`direct` passes" of J2.
  - A name without a resolved address (FakeIP) has no version yet: the `socks` 4/4a and `direct`
    checks above and the probe (PR3) do not judge it, it passes. The tunnel endpoints judge it by
    the version of the address, as on the 1.14 line.
- **AU2. `allowed_ips`.**
  - `wireguard` — J5 as now.
  - `tailscale` — by the routes of the tailnet: the addresses of the devices, the subnets behind
    subnet routers, `0.0.0.0/0` and `::/0` while an exit node is in use. Refusal only if D is in no
    route (`outside the routes of outbound/tailscale[<tag>]`). Before the endpoint has its network
    map — pass (J3).
  - The routes of OpenVPN, OpenConnect, `masque-client`, `ikev2-client` and `sstp-client` sessions
    are not judged, as on the
    1.14 line (Q2).
- **AU3. `network`.** The outbound does not carry the network of the flow → refuse
  (`outbound/<type>[<tag>] does not carry UDP`, the same for TCP). The fact is the list of networks
  the main pass checks before it fails with `UDP is not supported by outbound` (`resolveOutbound`
  of `route/route.go`): today the early pass accepts such a UDP flow and the application gets
  silence. By the code of the 1.15 line without UDP: `shadowtls`, `ssh`, `tor`; `naive` without
  `udp_over_tcp`; `socks` 4 always, `udp_over_tcp` included, and `socks` 4a without
  `udp_over_tcp` (the declared list, after [SPEC 200](../200-SOCKS4_UDP_NETWORK/SPEC.md)); any protocol with `network: tcp`.
  A protocol with `network: udp` refuses TCP the same way. `http` on the 1.15 line declares UDP
  (CONNECT-UDP) and is not refused: `network` judges by what the outbound declares, the same fact
  as the main pass (Q3).
- **AU4. Groups.** As J1: a `selector` by its choice; a `urltest` is refused only if every member
  is.
- **AU5. Order.** `network`, then `ip_version`, then `allowed_ips`; the first refusal gives the
  reason. Cost as J7: cached reads, no network.

### 10.4 `ipv6_probe`

- **PR1. What is probed.** Every outbound whose type is not in `exclude`, `direct` and `tailscale`
  included. Groups (`selector`, `urltest`) are not probed: the node a group resolves to is. `block`
  and `dns` are not probed: they open no connections. A node that carries no TCP (`network: udp`)
  is not probed either: the probe is TCP and says nothing of it, so its IPv6 goes by `auto` alone.
- **PR2. The mark.** One per outbound: unknown, works or fails, and the time it was set. A new
  outbound starts unknown. `direct` and endpoints out of `exclude` have one more state, "no
  answer" (PR4): no mark is set, and IPv6 passes as if there were no probe.
- **PR3. The judgement.** Only for a global IPv6 D — the probe addresses are global, they say
  nothing of other destinations — and only after `auto` passed (P3) (Q7). Not global, and not
  judged by the probe: `::1` (loopback), `fe80::/10` (link-local), `fc00::/7` (ULA), `ff00::/8` (multicast), `::`
  (unspecified), `::ffff:0:0/96` (IPv4-mapped).
  - works → pass;
  - fails → refuse, `outbound/<type>[<tag>] does not carry IPv6: no TLS answer through it`;
  - unknown → refuse, `outbound/<type>[<tag>] IPv6 is not probed yet`, and a probe starts in the
    background (PR5). The application moves to IPv4 at once.
  An aged mark (older than `ttl`) acts as it is (PR6).
- **PR4. The probe.** Through the outbound itself (its `detour` included), TCP to port 443 of
  every address of `addresses` at once, IPv6 and IPv4 together, and on each a TLS 1.3 handshake.
  The ClientHello carries X25519MLKEM768 and is ≈1.6 KB — more than 1280 towards the server; the
  answer with the certificate is 4.8–5.7 KB — full packets back (A8, A10). The certificate is not
  checked, no data is sent, the connection is closed after the server's handshake messages. An
  answer is only a completed handshake: every server of `addresses` has to support TLS 1.3 with
  X25519MLKEM768. One that refuses the handshake with an alert counts as silent, although packets
  go both ways, and with such servers alone the node is taken for one that does not answer; the
  log tells the two apart (PR10). The result:
  - any IPv6 address answered → "works", the other attempts are cancelled;
  - an IPv4 address answered and no IPv6 one within `timeout` → "fails";
  - nobody answered within `timeout`, neither IPv4 nor IPv6:
    - a proxy node — the node is broken, no mark is set: it stays unknown, IPv6 through it is
      refused (PR3), and the probe is repeated by the pair retry (PR5, Q4);
    - `direct` and endpoints out of `exclude` — the probe leaves from the user's network, and
      silence says nothing of IPv6 there: no mark is set, the state is "no answer", IPv6 passes as
      if there were no probe, and the probe is repeated by the pair retry (PR5) (the owner, 2026-12-22: "exactly so; there is no ground to claim something does not work" —
      «именно так. нет основания утверждать что что-то не работает»).
  The IPv4 control replaces "the dial to the node failed" as the sign of a broken node: VLESS,
  Trojan and Shadowsocks count a connection as made before the server answers, and a broken
  REALITY would give a false "no IPv6".
- **PR5. When.** Only after real traffic to the node: the first bytes received through the node on
  any connection whose destination is not an IPv6 address (IPv4, a domain name, UDP), or the first
  IPv6 flow judged at the node with the mark unknown (PR3), even when nothing else has gone through
  the node yet; a tunnel taken out of `exclude` included. An aged mark is probed again by the same triggers. At most one probe per outbound at a
  time. A node without traffic is not probed. An IPv6 flow judged at a `urltest` starts a probe
  only for the node the group selects now (Q5).
  After a probe with no answer over IPv4 or IPv6 (PR4) the full probe is not repeated with every
  flow. The pair retry takes its place:
  - at most once in 5 minutes, and only after traffic by the same triggers; the 5 minutes are a
    constant, not a key of the config;
  - the retry dials one pair: an IPv6 and an IPv4 address of `addresses`, the next pair in turn
    each time. Pair k is the k-th IPv6 address and the k-th IPv4 address in the order of the list,
    each family counted by itself and wrapped modulo its own length; so a family with more
    addresses walks its extra ones in turn by itself. The default `addresses` lists the providers
    in the same order in both families, so a pair is one provider: Cloudflare → Google →
    Alibaba → Cloudflare …;
  - a pair that answered over either family starts the full probe at once, and only the full
    probe sets the result (PR4); a pair alone sets nothing. If that full probe gets no answer
    again, the turn goes on from the next pair;
  - while the pair does not answer, the state stays as PR4 left it: unknown for a proxy node
    (refuse), "no answer" for `direct` and endpoints out of `exclude` (pass);
  - a reset of PR7 drops the pause and the turn: the next probe is full and is not held by the
    5 minutes. The owner, 2026-12-22: "in turn of course … agreed, yes, update the spec" —
    «по кругу конечно … согласен да, делаем спеку обновить».
- **PR6. `ttl`** only ages the mark. An aged mark keeps acting until a new probe, started by PR5,
  confirms or changes it. A probe of an aged mark that gets no answer over IPv4 or IPv6 leaves the
  aged mark acting, and the pair retry follows in 5 minutes (PR5).
- **PR7. Reset to unknown.**
  - A proxy node: only when the outbound is created again (a config reload). A change of the
    client's network or of the `detour` does not reset it (A9).
  - `direct` and endpoints taken out of `exclude` (the application's packets go inside whole):
    a change of the network (the default interface or its addresses) and a change of the path to the
    node (the outbound under its `detour`, resolved through groups, is another one). The owner:
    "where the packets go inside whole, we reset if the configuration of the network up to the node
    changed".
  - A reset while a probe is running: a new probe does not start until the running one ends, and
    the result of the running one is dropped.
- **PR8. Cost.** One probe ≈42 KB (six handshakes of ≈7 KB, three IPv6 and three IPv4 with the
  default `addresses`); with `ttl: 30m` less than 90 KB per hour per node with live traffic. A
  node or a network that answers nothing costs one pair of ≈14 KB in 5 minutes at worst, ≈170 KB
  per hour; a full probe after every flow would cost ≈30 MB per hour at a flow every 5 seconds.
- **PR9.** A probe never builds, wakes or dials a tunnel by itself: it follows a flow the
  application has sent to the node (PR5).
- **PR10. Log.** One `debug` line per probe result:
  `fast-fail: ipv6 probe through outbound/<type>[<tag>]: works (<address>, <ms> ms)` or
  `fast-fail: ipv6 probe through outbound/<type>[<tag>]: fails, no TLS answer in <timeout>`
  or `fast-fail: ipv6 probe through outbound/<type>[<tag>]: node does not answer over IPv4 or IPv6 in <timeout>, no mark`
  or, for the pair retry, `fast-fail: ipv6 probe through outbound/<type>[<tag>]: pair <IPv6>, <IPv4> does not answer, next in 5m`.
  When a server refused the handshake with a TLS alert, the line ends with
  `; <address> refused the handshake: <error>` for each such server, and with no answer at all it
  reads `no TLS answer over IPv4 or IPv6 in <timeout>, no mark; <address> refused …` instead of
  `node does not answer …`. A
  refusal is logged by G1 with the reasons of AU1–AU3, PR3.

### 10.5 Where it acts

- **W1.** The judgement of an outbound is J (§4.2) with `auto` (AU1–AU5) and then the probe
  (PR3), wherever J runs now: U2, T2, L3, L4. The main pass and the proxy inbounds do not change.
- **W2.** The answer to the application is §4.6: RST for TCP, ICMP for UDP; O4 stays.
- **W3.** Invariants I1–I7 stay, with one change of I3: a probe dials through a node, but only
  after the application has sent a flow to the node (PR5, PR9); the judgement itself never dials.

### 10.6 Scenarios

Fast-fail is `true` on the 1.15 line, the lookahead `{ip_version:[6]}`, unless the row says
otherwise.

| # | Setup | Connection | Result |
|---|---|---|---|
| S23 | `final: direct`, the interface has only `fe80::` and IPv4 | TCP over IPv6 to a global address | AU1: refuse, RST; the application goes to IPv4 |
| S23a | the same | TCP over IPv6 to `fe80::1` | AU1: link-local is enough → `auto` passes; the probe does not judge a link-local D (PR3) → pass |
| S24 | `final: direct`, the interface has a ULA and no global address | TCP to a ULA; TCP to a global address | ULA → `auto` passes; global → refuse |
| S25 | `final`: `socks` with `version: 4a` | TCP over IPv6 | AU1: refuse |
| S26 | `final`: an `ssh` node | UDP | AU3: ICMP port unreachable at once (now: accepted, then `UDP is not supported by outbound`, silence) |
| S27 | `final`: a fresh VLESS node | the first TCP over IPv6 | PR3: unknown → RST, the application goes to IPv4; the probe starts; "works" → the next IPv6 flow passes |
| S28 | a VLESS node whose server has no IPv6 | TCP over IPv6 | the probe fails → RST until a probe after `ttl` finds otherwise |
| S29 | `exclude: []`, `final`: `masque-client` over HTTP/3 with MTU 1440 | TCP over IPv6 | `auto` passes; the probe fails (A10) → RST; IPv4 works |
| S30 | `exclude: []`, `final`: WireGuard with `address: fd00::2/128`, the server without NAT66 | TCP over IPv6 | `auto` passes, the probe fails → RST (P3). With the default `exclude` — as now |
| S31 | `"lx": {"fast_fail": {"ip_version": true, "allowed_ips": true}}` | — | load error `lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version` |
| S32 | `{"auto": true}` | — | the probe is on with its defaults (K2) |
| S33 | a proxy node marked "works"; the Wi-Fi changes to LTE | TCP over IPv6 | the mark stays (PR7) → pass |
| S34 | `direct` marked "works"; the Wi-Fi changes to LTE | TCP over IPv6 | the mark resets; `auto` judges the new interface; then unknown → RST, the probe starts |
| S35 | a node marked "works" 40 min ago, `ttl: 30m` | TCP over IPv6 | the aged mark acts → pass; this flow starts a probe |
| S36 | `final: direct`, the interface has only IPv4 | TCP over IPv6 to `::1` | AU1: `::1` always passes; the probe does not judge `::1` (PR3) → pass |
| S37 | a node whose server is down, mark unknown | TCP over IPv6 | refuse (unknown); the probe gets no answer over IPv4 or IPv6 → no mark; IPv6 flows keep getting refused; the traffic dials one pair at most once in 5 minutes, Cloudflare → Google → Alibaba → … (PR4, PR5) |
| S38 | `final: direct`, the interface has a global IPv6 address, all probe addresses blocked in the network | TCP over IPv6 | the first flow: unknown → RST, the probe starts; no answer over IPv4 or IPv6 → "no answer"; the next IPv6 flows pass as if there were no probe; the traffic dials one pair at most once in 5 minutes, in turn (PR4, PR5) |
| S39 | as S37, the server comes back during the pause | TCP over IPv6 | refuse until the next pair retry; the pair answers over IPv4 → the full probe at once; its result sets the mark, e.g. "works" → pass (PR5) |
| S40 | as S38, the Wi-Fi changes to LTE during the pause | TCP over IPv6 | the reset of PR7 drops the pause: the first flow: unknown → RST, the full probe starts at once (PR5, PR7) |

### 10.7 What to check in the code

- An empty list `exclude: []` reaches the decoder as an empty list, not as "no key": `badjson`
  collapses `[]` to nil (as for `tcp_lookahead`, PLAN §3 point 6).
- The mark is kept per outbound object: an outbound created again starts unknown.
- The probe goes through `DialContext` of the outbound, not through the router: no rules, no loop.
- The trigger "first bytes over IPv4" costs a connection nothing after the first read.
- The judgement reads the mark without waiting for a probe in flight.

### 10.8 Decisions

The owner's decisions of 2026-12-21 — 2026-12-22 (passed by AI PM):

- only the 1.15 line; the 1.14 line stays as in v1.14.10-lx.57;
- the form `{auto, ipv6_probe}`; the flat form of the 1.14 line is a load error ("no, we change the
  form of course" — «нет меняем форму конечно»); `true` is everything by default, a key not named
  takes its default; the defaults of K1 ("maybe keep the short form? propose a default for the
  short form" — «может короткую форму оставим? предложи дефолт для короткой формы»);
- `auto` first, then the probe; what `auto` passes, the probe still judges;
- `auto`: AU1 (`socks` 4/4a, `direct` by the interface with scopes), AU2 (`tailscale` routes), AU3;
- the probe: all outbounds except `exclude`, groups by their node; TLS 1.3 to port 443 by an IPv6
  address; any IPv6 answer is success, with an IPv4 control (amendment of 2026-12-22); only after real traffic; unknown refuses; `ttl` only ages;
  the reset of PR7 ("where the packets go inside whole, we reset if the configuration of the network
  up to the node changed" — «там где ходят пакеты внутри целиком — там сбрасываем если конфигурация
  сети до узла поменялась»);
- rejected: moving an established connection to IPv4 by Packet Too Big, a probe over HTTP on port 80,
  listing the protocols in the config, a QUIC probe (SPEC, "What we do not do").

Decided by AI PM on 2026-12-22, as part of §10 that the owner approves whole:

- **Q1** (K7) — decided: the probe in the lookahead rides on `ip_version`, without a key of its
  own; the recommended form gets the probe with no change.
- **Q2** (AU2) — decided: session routes of OpenVPN, OpenConnect, `masque-client` are not judged,
  as on the 1.14 line.
- **Q3** (AU3) — decided: `network` judges by what the outbound declares, the same fact as the
  main pass; `http` on the 1.15 line declares UDP and is not refused.
- **Q4** (PR4) — decided: a broken node sets no mark (unknown); the traffic repeats the probe by the
  pair retry of PR5 (the owner's amendment of 2026-12-22). For `direct` and endpoints out of `exclude` no answer at all means "no answer": IPv6
  passes (the owner's amendment of 2026-12-22). A broken node is told by the IPv4 control: no answer over IPv4 or IPv6 (the owner's
  amendment of 2026-12-22, "yes, accepted" — «да принято»).
- **Q5** (PR5) — decided: for a `urltest`, an IPv6 flow starts a probe only for the node selected
  now; the members get probed by their own IPv4 traffic.
- **Q6** (PR1) — decided: `sstp-client` and `ikev2-client` are not in the default `exclude`; they
  are probed and reset as endpoints.
- **Q7** (PR3) — decided: the probe judges only global IPv6 destinations; the ones listed in PR3
  go by `auto` alone. Named explicitly by the owner's amendment of 2026-12-22.

### 10.9 Constants

| Name | Value |
|---|---|
| port of the probe | 443 |
| probes per outbound at a time | 1 |
| defaults | K1 |
