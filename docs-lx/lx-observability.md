# sing-box-lx — observability: CommandClient extensions

> RU: [lx-observability.ru.md](lx-observability.ru.md) · Feature: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)

These are client-API additions, not config: methods on libbox's `CommandClient` (the native
gRPC management channel), called by LxBox. They add nothing to a sing-box config file. The
client methods are in every libbox build; the core answers them when it is built with
`with_lx_command`, and without the tag a call returns `Unimplemented`. Details are in the
[OBSERVABILITY feature](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md).

The methods the fork adds to `CommandClient`:

- **`URLTestOutbound(tag, link, timeout)`** — synchronously measures the latency of a single
  outbound or endpoint on demand, outside a group's periodic test. The result comes only in the
  reply: it does not go into the core's delay record, so it changes no node's liveness for the
  groups and does not show up in the group stream ([lx-urltest.md §5](lx-urltest.md#5-how-a-group-checks-its-nodes)).
- **`GetRules()`** — returns a snapshot of the routing rule table: route rules and DNS rules.
  Each entry carries `Index`, its position in `route.rules` or `dns.rules` of the running
  config, and `MatchCount`, how many times the rule matched since the core started (zero
  counts included; a config reload starts from zero). Routing rules also carry `Upload` and
  `Download`, the bytes of the connections the rule chose the route for, closed and open. The
  last entry of each list is its final (`Type = "final"`, `Index` = the number of rules,
  `Payload` = the final outbound or DNS server): connections and queries no rule matched count
  there. A flow decided by the TUN pre-match counts once for the deciding rule, the
  `auto_redirect` queue included; connection tests are not counted
  ([rule match counters](../SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)).
- **`GetGroups()`** — returns a snapshot of the outbound groups; the group stream pushes the
  same data. A `fastest` group whose UDP node differs from the selected one carries it in
  `SelectedUDP`; otherwise the field is empty. Since lx.51 the list is light: at most 10 nodes
  per group (the selected ones first, then config order) plus `ItemsTotal` and `PoolSize`; the
  check state, the settings and the node penalties are left empty there.
- **`GetGroup(tag)`** — returns one group in full: every node in config order with its
  penalties, the check state and the settings. An empty tag, an unknown tag and a core that is
  not started return an error ([lxd-grpc-api.md](lxd-grpc-api.md)).
- **`GetOutbounds()`** — returns the flat outbound and endpoint list. It is needed alongside
  `GetGroups` because standalone outbounds are not in any group. A WG/AWG endpoint's item also
  carries `EndpointState` (`never_built` / `building` / `up` / `asleep` / `torn_down` / `down`
  / `disabled`) and `IdleSinceSeconds`, the time since its last dial. Both are empty or 0 for
  other outbounds ([lx-energy.md §11](lx-energy.md#11-lazy-build-and-the-build-budget-keep-devices-from-being-built-for-nothing)).
  The `disabled` state is set by `SetEndpointEnabled` (below;
  [lx-energy.md §12](lx-energy.md#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change)).
  A Tailscale endpoint reports `up` / `down` / `disabled`, and `failed` when its start failed
  and the box runs without it; its status then has `BackendState` `Failed` with the error in
  `Health` ([Tailscale state recovery](../SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md)).
- **`GetPool(groupTag)`** — returns a `urltest` group's current `balancer` rotation pool,
  slot by slot ([lx-urltest.md](lx-urltest.md)). Per slot it also returns
  `Quarantined`, `Connections` and `ConfirmedFailures`.
- **`GetPoolState(groupTag)`** — returns the same slots plus the group-wide `ShiftedKeys`,
  `MarkedKeys`, `Frozen` and `FrozenSeconds`
  ([self-heal](lx-urltest.md#pool-self-heal)).
- **`GetDNSGroups()`** — returns the live state of every DNS `group` server
  ([lx-dns-group.md](lx-dns-group.md)): per member `clean` / `liveErrors` / `lastErrorAgeMs` /
  `liveWins` / `current`.
- **`GetRunningConfig()`** — returns the canonical JSON options the running box was built
  from, post-override. The result is an object with a `Content()` accessor: a bare `string`
  return would crash gomobile on android/arm64.
- **`GetEffectiveConfig()`** — returns the config after the lx pre-pass, in the same canonical
  form as `GetRunningConfig`: chain hops (type `chain-hop`) added, `detour` of the nodes on chain
  positions rewritten, MTU aligned, `lx.detour` written out expanded
  ([chain as a `detour` rewrite](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)). Same `Content()` object.
- **`GetOutboundConfig(tag)`** — returns one outbound, endpoint, group or chain hop as a JSON
  object `{tag, original, effective, changes}`: `original` as in `GetRunningConfig`, `effective`
  as in `GetEffectiveConfig`. Each change is `{field, from, to, by}`: `field` is a dotted path
  (`tls.server_name`), `from` is absent when the field was absent, `to` is absent when the field
  was removed, and `by` names the cause — `type` (`chain`, `chain_rewrite`, `lx.detour`, `mtu_align`, `masque_profile`) with
  `chain`, `position`, `node_type`, `mode`, `below`, `overhead`, `reason` as they apply. Changes go
  in the order they were made (`chain` → `chain_rewrite` → `masque_profile` → `lx.detour` → `mtu_align`); applied to `original`
  they give `effective`. Values are given as they are, the keys and passwords of the node included, as in
  `original` and `effective`. A hop has only `effective`. An unknown tag is an error (`NotFound` over
  gRPC).

  ```json
  {
    "tag": "NL-FREE#114",
    "original":  { "type": "wireguard", "tag": "NL-FREE#114", "detour": "o-ru" },
    "effective": { "type": "wireguard", "tag": "NL-FREE#114", "detour": "c-proton#0" },
    "changes": [
      { "field": "detour", "from": "o-ru", "to": "c-proton#0",
        "by": { "type": "chain", "chain": "c-proton", "position": 1 } }
    ]
  }
  ```
- **The `CommandDNS` command** in the client options — subscribes to a structured live
  DNS-query stream; the events come to the handler's `WriteDNSQuery` (gRPC
  `SubscribeDNSQueries`). Per query it delivers the `domain`, `qtype`, `rcode`, the CNAME chain and
  answers (with the `DNSIncludeAnswers` option), process attribution, and `dnsServer` / `dnsServerType` /
  `outbound`. An `rcode` of `-1` means a lookup failure, a first-class state. An empty
  `outbound` means an answer from the cache or a DNS server without a `detour`, also a valid
  state, not a bug.
- **`GetChainStatus(tag)`** — returns the state of one `chain` outbound
  ([lx-chain.md](lx-chain.md)): per position the tag, whether it is a group, the node it resolves
  to now, `transparent` (a `direct` on position ≥ 1, the dial goes to the hop below), `disabled`
  and its dial errors; plus the chain's dial and error counters.
- **`SetChainPositionEnabled(chain, position, enabled)`** — switches one chain position off or on
  at runtime; returns only an error.
- **`SetEndpointEnabled(tag, enabled)`** — switches a WG/AWG endpoint off or on at runtime
  ([lx-energy.md §12](lx-energy.md#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change)). Returns an
  `EndpointToggleResult` object whose `State` is the endpoint state after the call.
- **`GetWireGuardStatus(tag)`** — returns the status of one WG/AWG endpoint: the device state,
  the idle time, and the handshake, address and transfer of each peer. The call neither builds
  nor wakes a device.
- **`GetTailscaleStatus(tag)`** — returns the status of one Tailscale endpoint, the same object
  `SubscribeTailscaleStatus` delivers, read at the time of the call: per peer the path
  (`direct` / `peer_relay` / `derp`) and the last handshake.
- **`TailscaleLogin(tag, authKey)`** — logs a Tailscale endpoint in with a new key without
  restarting the core; an empty key starts an interactive login with the `AuthURL` in the status.
- **`GetURLViaOutbound(tag, link, timeout, maxBytes, headers)`** — sends an HTTP GET through one
  outbound or endpoint and returns the status, the headers, the redirects and the body (256 KiB by
  default, 1 MiB at most). It is real traffic and wakes a sleeping endpoint
  ([lxd-grpc-api.md](lxd-grpc-api.md)).
- **`StartConnectionTest(request, handler)`** — runs a connection test by the routing rules or
  through a node and delivers its stages one by one, then the result
  ([lxd-grpc-api.md](lxd-grpc-api.md)).
- **`StartSTUNTestWithStages(server, tag, handler)`** — is `StartSTUNTest` that, with an empty tag,
  goes by the routing rules and also delivers the stages.
- **`SetImpair` / `ScheduleImpair` / `GetImpairStatus`** — control an `impair` test outbound at
  runtime ([lx-impair.md](lx-impair.md)).
- **`ClearDNSCache()`** — clears the DNS cache of the running core, as the Clash API
  `/cache/dns/flush` does; FakeIP is left alone. From the command line:
  `sing-box api dns clear-cache`.

One addition is a package function rather than a `CommandClient` method and needs no running
core: **`Libbox.InspectRuleSet(path, listLimit)`** reads a rule-set file (`.srs` or a source
`.json`, told apart by content) and returns JSON with exact counters per rule kind, the rules
with every list cut to `listLimit` (a cut list gets a `<key>_total` beside it), and a `flat` /
`compound` verdict. Memory use stays at the level of a plain load of the set.

The connection stream is extended too: a tracked `Connection` carries a separate
**`Detour`** field (`detourList` in gRPC), the transport-detour tail of the final outbound. It is exposed
separately from the proxy `chain`, because the `chain` omits the detour.

With `CommandClientOptions.IncludeRefused` the same stream carries the connections and DNS
queries a `reject` rule ended: `HasRefused` is set, and `Refused` gives the rule index, the
method (`reject` / `drop`), the number of identical attempts and the times of the first and the
last one. The filter state `ConnectionStateRefused` selects them. `RefusedIncluded()` on the first
events tells whether the core reports refusals; an older core ignores the option
([refused connections](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.md)).

Log lines arrive as objects. In `LogEntry`, `Message` is the text alone, without the time, the
colour codes and the connection number; these are in `TimeUnixMilli`, `Tag`, `ConnectionID`,
`ConnectionStartUnixMilli` and `SinceStartMilli`
([log line as an object](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)). `TimeUnixMilli` of 0
means an older core whose `Message` is the ready coloured line.

One upstream method measures differently: **`StartNetworkQualityTest`** with an empty outbound
tag follows the routing rules. Upstream sends such a test through `route.final`; here every
connection of the test enters the router as an ordinary one, and rules, sniffing, groups and
`detour` decide for it. With a tag the test goes through that node, as in upstream. A test by
rules has its own conditions:

- one runs at a time; a second one, or a test while every connection-test slot is taken, ends
  with the error `busy`;
- `http3` returns an error that asks for a node tag;
- a refusal by the router (a `reject` rule, a missing outbound) arrives as the error of the test;
  a core without a router answers `Unavailable`, and the test does not fall back to `route.final`;
- the connections show in the connection stream with the inbound type `lx-nq-test`; their traffic
  counts towards the nodes, the rule counters of `GetRules` do not count them.

On a NanoPi, speed and idle latency by rules matched a test with a tag within 3.4 %;
responsiveness (RPM) by rules came out 21–38 % lower, because the node setup falls into the TLS
time. RPM by rules and RPM with a tag are not compared with each other.

The core answers the methods in a build with the tag:

```sh
make -f Makefile.lx lx-build   # includes with_lx_command (and with_xhttp/with_awg)
```

From the command line, `sing-box api group pool` shows a group's pool over the same channel:

```sh
sing-box api group pool auto     # slots, state, connections and failures of the balancer pool of group auto
```
