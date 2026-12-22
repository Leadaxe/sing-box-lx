# SPEC: 167 — RULE_MATCH_COUNTERS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — an extension of the `GetRules` call |
| Status | I (implemented) — code and tests are in the tree; not run on a device, there is no screen in LxBox yet; shipped in `v1.14.4-lx.39` |
| Build tag | `with_lx_command` (without the tag there are no counters, the field arrives as zero) |
| Consumer | LxBox, the Rules tab: the number of hits for each rule and the filter "never matched" |
| Related | [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (`GetRules`) · [SPEC 139](../139-CONNECTION_TEST/SPEC.md) (the connection check is not counted) |

## Contents

- [0. TL;DR](#0-tldr)
- [1. Problem](#1-problem)
- [2. What is counted](#2-what-is-counted)
- [3. Contract for the app](#3-contract-for-the-app)
- [4. Cost](#4-cost)
- [5. Acceptance criteria](#5-acceptance-criteria)
- [6. Limits](#6-limits)
- [7. Removal condition](#7-removal-condition)

## 0. TL;DR

The core counts how many times each rule of `route.rules` and `dns.rules` and the final of each
list has matched since the service started, and for routing rules also the traffic of the connections for which the
rule chose the route. Counting runs always; a client does not have to be connected to the command channel.
The app reads the counters with the same `GetRules` as the rules table: every record has gained
`index` (the position in its own config list), `matchCount`, `upload` and `download`, and at the end of each
list there is a final record. Zero counters are returned like the others; the app builds from them
a filter of dead and shadowed rules. The cost on the hot path is one atomic increment per
rule hit, with no allocations and no locks; traffic adds nothing per packet.

## 1. Problem

Without counters, only the debug log shows which rules have never matched. Rules accumulate for
years — site lists, processes, rule sets — and some of them never match: the site moved, the rule
set became empty, or a rule above intercepts the same traffic. Counting in the app is not possible: the app sees connections
only while a screen is open, and does not see DNS rules at all. The counter must live in the core, next to the matching.

## 2. What is counted

The counting rules are numbered, and the tests carry their numbers.

- **П1. Hit** — a top-level rule matched (`Match` returned true) while routing a
  connection. Non-terminal actions are counted too: `sniff`, `resolve`, `route-options` also
  "hit". A rule with `invert` is counted when it matched with the inversion taken into account.
- **П2. Top level only.** Nested `logical` rules and rules inside a rule set have no counters of their own: the counter belongs to the record
  `route.rules[i]` / `dns.rules[i]`, not to its parts.
- **П3. TUN early matching** (the decision on the first packet of a flow, before the TCP/UDP stack). One rule
  (or the final) that issued the verdict is counted, and only if the verdict ends the flow before the stack:
  reject, drop, hijack-dns, while flow and bypass only when the node has a port for packets (WG/AWG,
  Tailscale, OpenVPN endpoint, `direct` for ICMP). Flow or bypass without a TUN port is turned
  into a normal accept: the flow goes into the stack and is counted by the main matching, like a flow without a verdict. This way
  every connection is counted once. Non-terminal rules that matched during early matching before
  the verdict (for example `sniff` before `hijack-dns`) are not counted for this flow. Without П3 the rule
  `hijack-dns` would show zero even where it works: DNS packets that the inbound did not take itself
  (§6) are intercepted by the verdict of early matching and never reach the main one.
- **П3а. The `auto_redirect` queue (Linux, nfqueue).** Here the first packet of a flow is judged twice:
  first in the kernel queue, then, if the kernel sent the packet to the TUN, once more in the TUN. In the queue
  only the verdicts after which the flow does not reach the TUN are counted: drop, reject for TCP (the kernel
  answers with RST) and bypass (the flow goes around the TUN). The other queue verdicts — flow, hijack-dns,
  reject for UDP, a flow without a verdict — are not counted: the packet goes to the TUN and is counted by П3 or the main
  matching. TCP without a verdict goes to the redirect server and is counted by the main matching. Verified by
  a stand on NanoPi (nfqueue enabled): each verdict is counted once, except drop (§6).
- **П4. A DNS rule** is counted on a match in all three paths of the DNS router: legacy mode,
  the rules pass, the deferred (armed) rule of the race — at the moment of the match, not of arming. A repeated
  check of the same rule after the pass is suspended is not counted a second time. A and AAAA of one name are
  two queries and two hits. In the legacy DNS rules mode a rule is counted when
  the query conditions match, before the response addresses are checked: a rule with an address filter (`ip_cidr`,
  `ip_is_private` on the response) whose response is rejected every time will not show zero.
- **П5. The core's own checks are not counted.** Connections and DNS queries of `StartConnectionTest`, of the
  STUN test and of the network quality test through the router ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)) touch neither the match counters nor
  the traffic of a rule (П8): the check does not change the core's state, and a single check of a dead rule
  would otherwise make it "alive".
- **П6. Reset.** The counters live in the routers of the running core and are zeroed at every core start,
  including a config reload (a new core means new routers). Between starts the count is monotonic.
- **П7. The final.** A connection or DNS query for which no rule with a routing decision matched
  goes to the final (`route.final`, `dns.final`, and without them the first outbound or DNS server).
  The final is counted as one more rule at the end of its list, by the same П3, П3а, П5. In the legacy DNS rules
  mode the final is counted on every pass of the list to the end, including after a response rejected
  by addresses.
- **П8. Traffic.** For routing rules and the final of `route` — the bytes of the connections for which the rule
  chose the route: `upload` from the client to the remote side, `download` back, payload without
  tunnel overhead, as in the general traffic counter in the status. The bytes go to one rule
  per connection — the one where matching stopped (`route`, `bypass`, etc.) — or to the final;
  `sniff`, `resolve`, `route-options` get no traffic. The sum = closed connections +
  the current bytes of open ones at the moment of the request. Connections cut off by an early verdict (reject, drop,
  hijack-dns) give no traffic; flow streams (WG/AWG, etc.) do. DNS records have no traffic, the fields
  are zero. The source is the core's connection tracker; in the libbox daemon it always runs.

`ALGORITHM.md` is not needed: the counter is passive and makes no decisions (SPECS/README §3a).

## 3. Contract for the app

### 3.1 The call

`CommandClient.GetRules()` → an iterator of `Rule`. First all rules of `route.rules` in order
(`IsDNS = false`) and the `route` final record, then all `dns.rules` (`IsDNS = true`) and the DNS final
record. New fields:

| Field | Type (Java) | Meaning |
|------|------------|-------|
| `Index` | `int` | The position of the rule in its own list of the final config: `route.rules[Index]` or `dns.rules[Index]`; for the final — the length of the list |
| `MatchCount` | `long` | Hits since the last core start (П1–П7). `0` — never matched |
| `Upload` | `long` | Bytes from the client over the rule's connections (П8); `0` for DNS records |
| `Download` | `long` | Bytes to the client over the rule's connections (П8); `0` for DNS records |

The final record: `Type = "final"`, `Payload` — the tag of the final outbound (`route`) or of the final
DNS server (DNS), `Action = "route"`. There are no other records with the type `final`: for rules `Type` is
`default` or `logical`. An app that shows `GetRules` line by line must tell the final
records apart by type, otherwise it will show them as two extra rules.

The fields `Type`, `Payload`, `Action` of the rules did not change. A core without `with_lx_command` answers `GetRules` with
`Unimplemented`, as before; an old core with the tag returns `Index = 0` and `MatchCount = 0` in all
records and returns no final — the app tells it apart by the core version, not by zeros.

### 3.2 Mapping an index to its own rule

The config is assembled by the app, so it builds the map "index → its own rule" itself during generation:
`route.rules[i]` in the JSON given to the core is the i-th record that the generator put there (service
`sniff`/`hijack-dns`/`private → direct` and user rules mixed together). The core does not
change the order: the lx preprocessing of the config (chains, `lx.detour`, MTU) does not insert, delete or
reorder routing and DNS rules. The source of truth in case of doubt is `GetEffectiveConfig`: its
`route.rules[Index]` is the rule that was counted.

Protection against desynchronization (the profile was changed, the core is still on the old config): the app checks the number
of rule records (without the `final` record at the end of each list) and the `Type`/`Action` of the record against the expected ones;
on a mismatch it does not show the counters and waits for a restart.

### 3.3 How to read

- Poll when the screen opens and, while the screen is open, once every few seconds. The call is cheap: a snapshot
  of the counter array, no locks on the traffic path. There is no stream — counters are not an event.
- "Never matched" = `MatchCount == 0` for rule records; the final is not part of that filter. The core does not tell a dead rule from a shadowed one:
  shadowing is the app's conclusion (a rule above matches the same traffic), the core gives only the fact
  of zero.
- How fresh a zero is depends on the core's uptime: a zero a minute after the start means nothing.
  The app knows the start time itself; after a config reload the count started over (П6).

## 4. Cost

**Hot path.** For each rule match — one bounds check and `atomic.Uint64.Add` by
index into an array allocated once when the router is initialized. There are no locks or allocations.
It is paid per connection (and per DNS query), not per packet: rules are matched once when a
connection is established. For П5 a lookup of a value in `context` is added on a match (the same one that [SPEC 139](../139-CONNECTION_TEST/SPEC.md) already
does in the DNS path for the trace). The benchmark is in [IMPLEMENTATION_REPORT](IMPLEMENTATION_REPORT.md).

The counters of neighboring rules lie in one cache line; at thousands of connections per second on many cores
this would cause false sharing, but at the client's connection rates there is no difference.

**Traffic (П8)** adds nothing per packet: the core's tracker counts the bytes of each connection without
SPEC 167 anyway. What is added is adding the bytes to the rule's sum when a connection closes — a map lookup under
the lock that closing takes anyway — and a pass over open connections on `GetRules`, the same
as on every status poll.

**The queue (П3а)** is one flag check in the deferred counting of early matching.

Without `with_lx_command` no counting is done at all: the hook functions are empty, the behavior and cost are upstream's.

**Merge (§3.6 item 8, §3.1 a3).** The shared files touched:

| File | What |
|------|-----|
| `daemon/started_service.proto` | four fields in `message Rule` (inside the lx block of the message) + regeneration of `*.pb.go` |
| `route/router.go` | the field `ruleHits` in `Router`, the initialization call in `Initialize` — 2 lines |
| `route/route.go` | a line in `matchRule`; in `PreMatch` — a named result, a `defer` and two index lines; counting the final in two routing paths |
| `dns/router.go` | the field `ruleHits` in `Router`, initialization in `Initialize`; two existing `traceDNSRule` lines (`// lx: SPEC 139`) replaced with a wrapper call; counting the final in two places |
| `adapter/inbound.go` | the flag `PreMatchQueueLx` in `InboundContext` (П3а) |
| `protocol/tun/inbound.go` | the `auto_redirect` handler judges through a router wrapper that sets the queue flag |
| `common/trafficcontrol/manager.go` | a call that adds bytes to the rule's sum when a connection closes |

Everything else is new files `route/rule_hits_lx.go` + `rule_hits_stub_lx.go`, the same in `dns/`,
`common/trafficcontrol/rule_traffic_lx.go` and `protocol/tun/queue_router_lx.go` with stub pairs, edits to the
lx files `daemon/started_service_command_lx.go` and `experimental/libbox/command_client_command_lx.go`
with the libbox `command_types`.

## 5. Acceptance criteria

1. A rule that matched N times in the main matching returns N; one that did not match — 0 (П1). Connections
   with no matching rule are counted by the final record (П7).
2. The verdict of TUN early matching is counted once for the deciding rule; a flow without a verdict
   is counted only by the main matching (П3).
3. A DNS rule is counted in the rules pass and in legacy mode (П4).
4. A connection and a DNS query with a connection-check trace are not counted, neither as a match nor as
   traffic of the rule (П5).
5. `GetRules` returns `index`, `matchCount`, `upload`, `download` for route and DNS records, zeros
   included, and a final record at the end of each list.
6. A build without `with_lx_command`: the routers do not count, `GetRules` — `Unimplemented`.
7. The increment has no allocations (benchmark `-benchmem`).
8. The bytes of a connection go to the rule that chose the route, or to the final; closed connections
   stay in the sum (П8).
9. In the `auto_redirect` queue drop, reject for TCP and bypass are counted; flow, hijack-dns, reject
   for UDP are not (П3а).

## 6. Limits

- There is no breakdown by outcome (reject versus route): if needed, a separate decision.
- There is no history or time series: only the sum since the last start.
- There is no reset on command: only a core restart resets.
- The core does not compute rule shadowing.
- **DNS intercepted by the TUN inbound itself does not pass the `hijack-dns` rule.** With `auto_route`
  the TUN inbound by default (`dns_mode: hijack`) takes DNS itself at the tunnel's DNS address, and
  with `auto_redirect` — all UDP/TCP port 53, before the router. The `hijack-dns` rule does not
  see such queries, and its counter may stay at zero while DNS works. Zero does not make this rule "dead":
  the app should not suggest deleting service rules by the zeros filter. DNS queries are still
  counted by DNS rules and the DNS final (П4, П7).
- **Drop in the `auto_redirect` queue counts every attempt.** The queue does not remember the verdict of
  a dropped packet: a SYN retry and each next UDP datagram of the same flow are judged
  and counted again (stand: two TCP connections with a 2 s timeout gave 4). In the TUN without the queue the drop
  verdict is remembered and the flow is counted once.
- The traffic of an open connection written after its close (the last bytes in flight) does not get into the
  rule's sum.
- Traffic is not counted for DNS rules: a DNS query is not a tracker connection.

## 7. Removal condition

Upstream gives rule hit counters in the libbox protocol — we switch to its field.
