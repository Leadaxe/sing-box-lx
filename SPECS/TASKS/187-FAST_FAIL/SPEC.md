# SPEC: 187 — FAST_FAIL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [023 FAST_FAIL](../../FEATURES/023-FAST_FAIL/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | I (implemented) — [ALGORITHM.md](ALGORITHM.md) §1–§9 approved by the owner on 2026-12-19, released in `v1.14.10-lx.57` and `v1.15.0-lx.1-rc.6`. The second edition for the 1.15 line, `auto` and `ipv6_probe` (ALGORITHM §10, approved by the owner on 2026-12-22), is in releases since `v1.15.0-lx.1-rc.9` |
| Source | the owner's complaint: L×Box on a phone in a mobile network (`system` stack, `sniff` first, IPv6 in the tunnel turned on) — sites over IPv6 "connect and drop" instead of going to IPv4. NanoPi stand 2026-12-19 (`lx` d5b7200f0). The scope — the owner's decision 2026-12-19 |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

## Contents

- [Problem](#problem)
- [Behaviour](#behaviour)
- [Compatibility](#compatibility)
- [Upstream does not give it (CONSTITUTION §3.1 a2)](#upstream-does-not-give-it-constitution-31-a2)
- [Cost of keeping it (CONSTITUTION §3.1 a3)](#cost-of-keeping-it-constitution-31-a3)
- [What we do not do](#what-we-do-not-do)
- [Next](#next)
- [Acceptance](#acceptance)
- [Removal condition](#removal-condition)
- [Related](#related)

## Problem

When an outbound cannot carry a connection by its very settings — a WireGuard tunnel without
an IPv6 address gets a connection to an IPv6 address — the application should get a refusal
at once and move to the next address of the site. Instead, with a `sniff` line first in
`route.rules`, every TCP connection is first accepted by the core and then dropped when the
outbound fails to dial. A dual-stack application treats this as a made connection and does
not try IPv4.

The NanoPi stand of 2026-12-19:

- `sniff` first: every TCP connection below it is "connected, then dropped" in 8–17 ms; a
  dual-stack `curl` gets no answer over IPv4. The same through WireGuard without IPv6,
  `direct` without IPv6 and a VLESS node without IPv6, on the `system` and `mixed` stacks. On
  `gvisor` without sniffing WireGuard and `direct` give a real refusal and an answer over IPv4
  in 19–28 ms.
- A `reject ip_version 6` rule above `sniff`: a refusal in 3–4 ms and an answer over IPv4 in
  21–22 ms on all three stacks. A UDP refusal by a rule: ICMP in 3–5 ms on all stacks.
- UDP over IPv6 through WireGuard without IPv6: ICMP in 5–9 ms on `gvisor` and `mixed`, 3 s of
  silence on `system`.

The cause: the early pass of the core, which judges the first packet of a flow on the TUN,
stops for TCP at the first `sniff` line and accepts the flow; the outbound is not asked. For a
flow that does reach a tunnel outbound, the packet path accepts a flow of an IP version the
tunnel has no address for instead of refusing it.

## Behaviour

### Config

```json
"lx": { "fast_fail": true }
"lx": { "fast_fail": { "ip_version": true, "allowed_ips": true } }
```

- `true` — both checks; an object — only the checks named `true`.
- `ip_version` — the tunnel has no address of the destination's IP version (IPv4 or IPv6).
- `allowed_ips` — the destination is outside the `allowed_ips` of the tunnel's peers.
- The facts come from the settings of the tunnel, without probes and without dialling.

TCP stops at a `sniff` line unless the line carries `tcp_lookahead`:

```json
{ "action": "sniff", "network": ["tcp", "udp"], "timeout": "1s", "tcp_lookahead": true }
{ "action": "sniff", "tcp_lookahead": { "ip_version": [6], "allowed_ips": true } }
```

- `true` — both IP versions, the checks of `lx.fast_fail`. An object narrows them:
  `ip_version` is a list of versions `[4]`, `[6]`, `[4, 6]` — only TCP of these versions goes on
  past `sniff`, and for it the `ip_version` check runs; without `ip_version` both versions go on
  without that check. `allowed_ips` is `true` or `false`. TCP of a version outside the list stops
  at `sniff`, as now (the decision of AI PM 2026-12-19).
- With the key, the early pass for TCP goes on past the `sniff` line to the following rules,
  without a name. A `reject` rule that matches there without a name is a real refusal (the
  owner: "if without a domain it hit a reject, that is a refusal, not a second attempt; make the
  second one over v4"); `drop` drops. The outbound refuses by its checks.
- `tcp_lookahead` can only narrow `lx.fast_fail`.
- The price: rules by name are not seen there. A flow that the main pass would route by name
  elsewhere can be refused by a `reject` rule or by `route.final` (ALGORITHM S1, S3b, S19). With
  `{ip_version: [6]}` this touches only IPv6: the application moves to IPv4, which takes the
  usual path with the name; IPv6 is then not used for such sites.
- With the lookahead for IPv4 (`true` or a list with 4) a config "allowed by a list of domains,
  the rest is `reject`" stops letting IPv4 through: the refusal comes before the name, and
  over IPv4 the application has nowhere to go. A `reject` that matches without a name is a real
  refusal for both IP versions; whoever writes a `reject` without conditions and turns the
  lookahead on for IPv4 takes that on as the author of the config (the owner, 2026-12-19).
- **The boundary.** A `sniff` line without `tcp_lookahead` below stops the lookahead: "below
  without a name, do not decide". It is the recommended form for configs where a `reject` is
  passed only by a rule by name. The owner's example:

  ```json
  { "action": "sniff", "tcp_lookahead": { "ip_version": [6] } },
  { "rule_set": ["russian:ru-domains"], "outbound": "direct-out" },
  { "action": "reject", "port": 25 },
  { "action": "sniff" },
  { "action": "reject" }
  ```

  IPv6 to port 25 gets a real refusal; a Russian site over IPv6 is accepted and goes directly
  over IPv6; the rest is accepted and dropped by the last `reject`, as today. Both `sniff` lines
  carry the same `sniffer` list, otherwise the second line, after the first one failed, waits out
  its timeout once more (ALGORITHM §6.1, S20).

UDP needs no key: its early pass reaches the outbound anyway, with the name.

### Which outbounds refuse

| Outbound | `ip_version` | `allowed_ips` |
|---|---|---|
| `wireguard` endpoint: WireGuard, AmneziaWG, WARP over WireGuard | by `address` in the config, in any state of the endpoint (asleep, built lazily, switched off) | by `peers[].allowed_ips` in the config |
| `openvpn` client | by the addresses of the current session; `block-ipv6` (config or pushed) means no IPv6; no session — no refusal | — |
| `openconnect` | by the addresses of the current session; no session — no refusal | — |
| `masque-client` endpoint, the 1.15 line (WARP over MASQUE included) | by `address` in the config, in any state of the endpoint; without `address`, by the addresses the server assigned to the current session; no session — no refusal | — |
| `ikev2-client`, `sstp-client`, the 1.15 line | by the addresses of the current session; no session — no refusal | — |

A `selector` is judged by its current choice. A `urltest` is refused only if every member
refuses. A `bypass` rule is not judged. On the 1.14 line every other type never refuses by fast-fail: `direct`, `bridge`, `tailscale`,
the `masque` outbound, `masque-server`, proxy protocols, `chain`.

### What the application sees

- TCP: RST in answer to the SYN, before the handshake — "connection refused"; a dual-stack
  application goes to IPv4 at once.
- UDP: ICMP port unreachable from the destination address; a connected UDP socket gets
  "connection refused". On the `system` stack this replaces today's silence.
- The same on the `system`, `gvisor` and `mixed` stacks and in the `auto_redirect` queue.
- A `debug` line per refusal, for example
  `pre-match: fast-fail reject tcp connection from 172.19.0.1:50000 to [2001:db8::1]:443: outbound/wireguard[wg-de] has no IPv6 address`.

### Defaults

- No `lx.fast_fail` — everything as now, UDP included.
- The recommended form for the project's clients (L×Box, the launcher), approved by the owner on
  2026-12-19: `"lx": {"fast_fail": true}` and `"tcp_lookahead": {"ip_version": [6]}` on the
  `sniff` line.
- No `tcp_lookahead` — TCP stops at `sniff`, as now.
- Generators put refusals that need no name (`reject ip_version 6`) above `sniff`. This is a
  recommendation, not code.
- A refusal of an outbound by fast-fail is never turned into a silent drop: it does not pass the
  flood counter of `reject` rules (past 50 matches of a line in 30 s without `no_drop` a `reject`
  rule drops silently). A `reject` rule, above `sniff` or matched in the lookahead, keeps that
  counter as now (ALGORITHM O4). *Recommendation, approved by the owner 2026-12-19:*
  generators put `"no_drop": true` on a `reject` line that matches every connection.

### Load errors

Verbatim; ALGORITHM C5–C6:

- `lx.fast_fail must be true, false or an object`
- `lx.fast_fail: unknown key <key>`
- `lx.fast_fail.ip_version must be true or false`, the same for `allowed_ips`
- `tcp_lookahead must be true, false or an object`
- `tcp_lookahead: unknown key <key>`
- `tcp_lookahead.ip_version must be a list of IP versions: 4, 6`
- `tcp_lookahead.ip_version: empty list; list the versions, or leave the key out`
- `tcp_lookahead.allowed_ips must be true or false`
- `route.rules[<i>]: tcp_lookahead requires lx.fast_fail`
- `route.rules[<i>]: tcp_lookahead.ip_version requires lx.fast_fail.ip_version`
- `route.rules[<i>]: tcp_lookahead.allowed_ips requires lx.fast_fail.allowed_ips`

### The 1.15 line

The subsections above describe the 1.14 line as released in v1.14.10-lx.57; on the 1.15 line
they stay the base, and this subsection says what changes there. The rules are ALGORITHM §10,
approved by the owner on 2026-12-22.

```json
"lx": { "fast_fail": true }
"lx": { "fast_fail": {
  "auto": { "ip_version": true, "allowed_ips": true, "network": true },
  "ipv6_probe": {
    "exclude": ["wireguard", "openvpn-client", "openconnect", "masque-client"],
    "addresses": ["2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1",
                  "1.1.1.1", "8.8.8.8", "223.5.5.5"],
    "ttl": "30m", "timeout": "5s"
  }
} }
```

- **The form.** `true` is exactly the object above. `false` or no key — off, as upstream. In an
  object a key not named takes its default, so `{"auto": true}` turns the probe on too; the probe
  is turned off by `"ipv6_probe": false`. The flat object `{ip_version, allowed_ips}` of the 1.14
  line is a load error. The recommended form for the project's clients stays
  `"lx": {"fast_fail": true}` with `"tcp_lookahead": {"ip_version": [6]}`.
- **Two filters in a row:** `auto` first, then the probe; what `auto` passes, the probe still
  judges (a WireGuard server gave the client `fd00::…` and has no NAT66).
- **`auto`**, from the settings and the host state, without network:
  - `ip_version` — tunnels as on 1.14; `socks` 4 and 4a refuse IPv6 always; `direct` by the
    addresses of its interface (`bind_interface` or the default one): `fe80::` is enough for a
    link-local destination, a ULA or a global address for a ULA one, only a global one for the
    internet; loopback always passes; taken again at every network change;
  - `allowed_ips` — WireGuard as on 1.14; `tailscale` by the routes of the tailnet (device
    addresses, subnets behind subnet routers, the exit node);
  - `network` — UDP through an outbound without UDP gets ICMP at once instead of silence:
    `shadowtls`, `ssh`, `tor`, `naive` and `socks` 4a without `udp_over_tcp`, `socks` 4 always, any
    protocol with `network: tcp`.
- **`ipv6_probe`** — whether IPv6 goes through a node:
  - every outbound except the types in `exclude`, `direct` and `tailscale` included; a group is
    judged by the node it resolves to; `wireguard` in `exclude` covers AWG and WARP; a node that
    carries no TCP (`network: udp`) is not judged by the probe, since the probe is TCP;
  - a TLS 1.3 handshake to port 443 of every address in `addresses` at once, through the outbound:
    the ClientHello is ≈1.6 KB, the answer 4.8–5.7 KB, so full packets go both ways and the
    1280-byte IPv6 floor is checked too (RFC 8200 §5, RFC 8201 §4); the certificate is not checked,
    no data is sent; the IPv4 addresses of the same servers are the control: an IPv6 answer is
    "works", an IPv4 answer without an IPv6 one within `timeout` is "fails"; no answer at all
    sets no mark: a proxy node is broken and stays unknown, while through `direct` (and a tunnel
    out of `exclude`) IPv6 passes as if there were no probe, since there is no ground to claim it
    does not work; after such silence the traffic repeats the probe at most once in 5 minutes with
    one pair (an IPv6 and an IPv4 address, the next pair in turn), and a pair that answers starts
    the full probe at once;
  - only a completed handshake is an answer, so the servers of a custom `addresses` have to support
    TLS 1.3 with X25519MLKEM768; otherwise the node is taken for one that does not answer. A
    handshake refused by the server is named in the log, the verdict is the same;
  - only global IPv6 destinations are judged by the probe; `::1`, link-local, ULA, multicast,
    `::` and IPv4-mapped are not;
  - only after real traffic: the first bytes through the node to a destination that is not an IPv6
    address, or the first IPv6 flow to it. A node not probed yet refuses IPv6 and probes in the background; the application goes to
    IPv4 at once. A node without traffic is not probed;
  - `ttl` only ages the mark; an aged mark acts until a new probe confirms or changes it;
  - the mark of a proxy node is reset only by a reload of the config: IPv6 leaves on its server.
    The mark of `direct` and of a tunnel taken out of `exclude` is reset at a change of the network
    or of the path to the node;
  - the default `addresses` are three pairs: Cloudflare, Google and Alibaba DNS. The third pair is
    for `direct`, whose probe leaves from the user's own network: in China Cloudflare and Google
    are blocked, and without any answer `direct` would stay unknown and refuse IPv6 for good;
    Alibaba DNS works in China and is not blocked in Russia and Iran (ALGORITHM K1);
  - the cost: ≈42 KB per probe, less than 90 KB per hour per node with live traffic; a node or a
    network that answers nothing — ≈14 KB in 5 minutes, ≈170 KB per hour at worst.
- **The lookahead.** `tcp_lookahead` gains the key `network`; its list `ip_version` also brings
  the probe for IPv6, so the recommended form gets it with no change.
- **Load errors** of the new form — ALGORITHM K6 and K8, verbatim; among them
  `lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)`.

## Compatibility

- A config without `lx.fast_fail` and `tcp_lookahead` behaves as upstream, byte for byte.
- `"lx": {"fast_fail": true}` loads on both lines. The object form of the 1.14 line does not load
  on the 1.15 line: the owner changed the form without compatibility.
- An upstream sing-box rejects a config with these keys as unknown fields.
- The keys act in every build, no build tag (CONSTITUTION §3.2: off by default).
- Fast-fail acts only where the early pass runs: the TUN inbound, the `auto_redirect` queue,
  L3 traffic of endpoint peers. `mixed`, `socks` and `http` inbounds do not change: there the
  failed dial is already a refusal for the application.
- The rule match counters of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) count a fast-fail refusal at the rule that led to the
  outbound, as any refusal of the early pass.

## Upstream does not give it (CONSTITUTION §3.1 a2)

Upstream 1.14 stops the early pass for TCP at `sniff` and accepts a flow to a packet port that
has no address of the version; there is no option to refuse instead.

## Cost of keeping it (CONSTITUTION §3.1 a3)

Touched upstream files, each edit behind `// lx:`; the details are in [PLAN.md](PLAN.md):

| File | Edit |
|---|---|
| `route/route.go` | 3 short blocks and 3 marked lines, all in `PreMatch`: the `sniff` case (entering the lookahead), the head of the action switch (the lookahead steps), after the rule loop (the final outbound in the lookahead); the calls for `route` and `route.final` go through the judgement wrapper `preMatchFlowLx` |
| `option/rule_action.go` | 1 line: the `tcp_lookahead` field of `RouteActionSniff` |
| `route/rule/rule_action.go` | 2 lines: the field of `RuleActionSniff` and its copy |
| `route/router.go` | 2 lines: the resolved block read once at construction |
| `option/rule.go` | 1 short block: `tcp_lookahead` checked on the raw rule, before `badjson` drops an empty list |

The sing-tun fork submodule is not touched. The merge zone is `PreMatch` of
`route/route.go`, where [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) already keeps its blocks.

## What we do not do

- Remember addresses that failed before: rejected by the owner, the checks come from the
  settings only.
- Rescue by name: resolve the name found by sniffing and judge its addresses — rejected.
- A separate rule condition for fast-fail, keys under `lx.route.*` — rejected.
- A condition "no rule by name was met" — rejected.
- A check "the outbound does not work" (`outbound_available`) — rejected. The only probe is the
  IPv6 probe of the 1.15 line.
- Hold the answer to the application until the outbound has dialled — rejected.
- Packet mode together with sniffing — rejected.
- ICMP flows — not judged.
- The 1.14 line: `direct` is not judged (whether the host network has IPv6 is not a setting of the
  outbound). On the 1.15 line `auto` judges it by its interface.
- Move an established connection to IPv4 by Packet Too Big — rejected: a PTB below 1280 is
  dropped, one of 1280 or more only lowers the packet size, an ICMP error on an established TCP
  connection is a soft error (RFC 5461); an application picks the IP version only when it connects.
- An IPv6 probe over HTTP on port 80 — rejected: 2001:4860:4860::8888 does not answer on :80, and a
  small HTTP exchange passes a path that cuts large IPv6 packets (ALGORITHM A10).
- Listing the protocols in the config (which ones carry UDP or IPv6) — rejected: the facts come
  from the outbounds.
- A QUIC probe and separate TCP and UDP marks — rejected: the TLS probe over TCP checks the
  1280 floor for both (RFC 8200 §5, RFC 8201 §4).

## Next

Out of this task:

- A refusal for UDP whose sniffing needs more than the first datagram (a QUIC ClientHello in two
  packets): in this version it is accepted without a judgement.
- A QUIC refusal rule in the L×Box template.

## Acceptance

1. A config without `lx.fast_fail` gives the same verdicts of the early pass as before, on
   TCP and UDP (rule tests).
2. Every load error of the list above, by its exact text.
3. The scenarios S1–S20 of the algorithm as rule tests of the early pass, with the rule number
   in the test name.
4. NanoPi stand by the matrix of 2026-12-19 (`system`, `gvisor`, `mixed`; WireGuard without
   IPv6; `sniff` first with `tcp_lookahead`): TCP over IPv6 gets RST before the handshake, a
   dual-stack `curl` answers over IPv4; UDP over IPv6 gets ICMP, `system` included.
5. L×Box built with the core on the Android emulator, `system` stack: TCP refused and moved to
   IPv4; whether an application receives the ICMP of a UDP refusal is recorded.

6. The 1.15 line: the scenarios S23–S40 of ALGORITHM §10 as tests; the load errors of K6 and K8
   by their exact text; a stand with a node without IPv6 and with a path that cuts large IPv6
   packets: IPv6 refused, the application answers over IPv4.

## Removal condition

Upstream refuses in its early pass a flow that the outbound cannot carry by its settings,
also behind a `sniff` line. Then this task's code is removed in favour of the upstream form.
On every merge of `upstream/stable` check `PreMatch` and `preMatchFlow` in `route/route.go` and
the fallback of the sing-tun flow dispatcher for a port without an address of the version.

## Related

- [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) — counters of the early pass.
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) —
  sleeping and lazy WireGuard endpoints, whose addresses fast-fail reads without waking them.
- [SPEC 019](../019-URLTEST/SPEC.md) — `urltest` picking a node per connection.
- [SPEC 196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md), [SPEC 197](../197-MASQUE_PATH_PROBE/SPEC.md) — the MTU limit of
  `masque-client` over HTTP/3 and its smaller TCP segments: the case where IPv6 through a tunnel loses large
  packets (ALGORITHM A10).
