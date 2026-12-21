# SPEC: 187 — FAST_FAIL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [023 FAST_FAIL](../../FEATURES/023-FAST_FAIL/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | I (implemented) — [ALGORITHM.md](ALGORITHM.md) approved by the owner on 2026-12-19, released in v1.14.10-lx.57 and v1.15.0-lx.1-rc.6. The second edition for the 1.15 line, `auto` and `ipv6_probe` (the owner's decision 2026-12-22), is in `lx-1.15`, not released |
| Source | the owner's complaint: L×Box on a phone in a mobile network (`system` stack, `sniff` first, IPv6 in the tunnel turned on) — sites over IPv6 "connect and drop" instead of going to IPv4. NanoPi stand 2026-12-19 (`lx` d5b7200f0). The scope — the owner's decision 2026-12-19 |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |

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
- **With the lookahead for IPv4 (`true` or a list with 4) a config "allowed by a list of domains,
  the rest is `reject`" stops letting IPv4 through:** the refusal comes before the name, and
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

A `selector` is judged by its current choice. A `urltest` is refused only if every member
refuses. A `bypass` rule is not judged. Every other type never refuses by fast-fail: `direct`, `bridge`, `tailscale`,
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

## Compatibility

- A config without `lx.fast_fail` and `tcp_lookahead` behaves as upstream, byte for byte.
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
- A check "the outbound does not work" (`outbound_available`) — rejected: it needs probes.
- Hold the answer to the application until the outbound has dialled — rejected.
- Packet mode together with sniffing — rejected.
- ICMP flows — not judged.
- `direct`: whether the host network has IPv6 is not a setting of the outbound.

## Next

Out of this task:

- An IPv6 probe of proxy nodes during the node check, as a field inside `lx.fast_fail`.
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
