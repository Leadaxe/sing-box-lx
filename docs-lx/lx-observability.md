# sing-box-lx — observability: CommandClient extensions

> 🌐 Русская версия: **[lx-observability.ru.md](lx-observability.ru.md)** · Feature: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)

This is a reference to the methods the fork adds to libbox's `CommandClient`, the native gRPC
management channel of an app. An app reads the state of the running core through them: groups, rules,
DNS queries, endpoints, the config. LxBox uses them. They have no keys in a sing-box
config.

The methods work in a build with `with_lx_command`; the desktop binaries and the AAR have the tag. A
core without it answers `Unimplemented`, and the upstream command set works as usual.

> 📖 The same calls over gRPC, with every field of the messages, are in
> [lxd-grpc-api.md](lxd-grpc-api.md).

## Contents

- [Nodes and groups](#nodes-and-groups)
- [Rules and DNS](#rules-and-dns)
- [The config of the running core](#the-config-of-the-running-core)
- [Endpoints and chains](#endpoints-and-chains)
- [Tests](#tests)
- [Streams](#streams)
- [Functions outside `CommandClient`](#functions-outside-commandclient)
- [From the command line](#from-the-command-line)

---

## Nodes and groups

- **`URLTestOutbound(tag, link, timeout)`** — measures the latency of one outbound or endpoint on
  demand, outside a group's scheduled test. The result comes only in the reply: it does not go into
  the core's delay record, changes no node's liveness for the groups and does not show up in the group
  stream ([lx-urltest.md §5](lx-urltest.md#5-how-a-group-checks-its-nodes)). A node whose tunnel is still
  coming up answers at once with the error `endpoint is not ready yet`: a measurement does not wait for the tunnel.
- **`GetURLViaOutbound(tag, link, timeout, maxBytes, headers)`** — sends an HTTP GET through one node
  and returns the response: status, headers, redirects, body. It answers what exit IP or country the
  node gives. The body is cut at `maxBytes`: `0` is 256 KiB, the ceiling is 1 MiB
  ([HTTP request through a node](../SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md)).
- **`GetGroups()`** — returns a snapshot of the outbound groups; the group stream pushes the same
  data. The list is light: at most 10 nodes per group, the selected ones first, then config order, plus
  `ItemsTotal` and `PoolSize`. A `fastest` group whose UDP node differs from the selected one carries
  it in `SelectedUDP`; otherwise the field is empty. The list carries no check state, settings or
  penalties: these fields are empty for every group, not only for a group without penalties. `GetGroup`
  returns them.
- **`GetGroup(tag)`** — returns one group in full: every node in config order with its penalties, the
  check state and the settings. An empty tag, an unknown tag and a core that is not started return an
  error.
- **`GetOutbounds()`** — returns the flat list of outbounds and endpoints, the ones outside any group
  included. For an endpoint it also carries `EndpointState` and `IdleSinceSeconds`, see
  [Endpoints and chains](#endpoints-and-chains).
- **`GetPool(groupTag)`** — returns the pool of a `balancer` group slot by slot: the node, its delay,
  `Quarantined`, `Connections` and `ConfirmedFailures`. For another group the list is empty.
- **`GetPoolState(groupTag)`** — returns the same slots plus the state of the group: `ShiftedKeys`,
  `MarkedKeys`, `Frozen` and `FrozenSeconds` ([pool self-heal](lx-urltest.md#pool-self-heal)).

## Rules and DNS

**`GetRules()`** returns a snapshot of the route rules and the DNS rules. Each entry carries:

| Field | Meaning |
|---|---|
| `Index` | the position in `route.rules` or `dns.rules` of the running config |
| `MatchCount` | how many times the rule matched since the core started; zero counts are listed too, a config reload starts from zero |
| `Upload`, `Download` | route rules only: the bytes of the connections the rule chose the route for, closed and open |

The last entry of each list is its final: `Type` is `final`, `Index` is the number of rules, `Payload`
is the final outbound or DNS server. Connections and queries that no rule matched count there. A flow
decided by the TUN pre-match counts once, for the deciding rule, the `auto_redirect` queue included.
Connection tests are not counted
([rule match counters](../SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)).

**`GetDNSGroups()`** returns the live state of every DNS server of type `group`
([lx-dns-group.md](lx-dns-group.md)). Per member: `Clean`, `LiveErrors`, `LastErrorAgeMs` (`-1` — no
errors), `LiveWins`, `Current` and `LastRTTMs`.

**`ClearDNSCache()`** clears the DNS cache of the running core, as `/cache/dns/flush` of the Clash API
does. FakeIP is left alone.

## The config of the running core

- **`GetRunningConfig()`** — returns the JSON options the running core was built from, after the
  overrides of the app. Compare it with your profile by meaning, not as text: the order of the fields
  differs, and defaults are dropped.
- **`GetEffectiveConfig()`** — returns the same config after the fork's own processing: chain hops
  (type `chain-hop`) added, `detour` of the nodes on chain positions rewritten, MTU aligned,
  `lx.detour` written out in full
  ([chain as a `detour` rewrite](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)). It is for reading: the
  short forms in it are expanded, and it does not load back. To load a config, take `GetRunningConfig`.
- **`GetOutboundConfig(tag)`** — returns one outbound, endpoint, group or chain hop as a JSON object
  `{tag, original, effective, changes}`. An unknown tag is an error, `NotFound` over gRPC.

The result of all three is an object, and the JSON is in its `Content()`.

In `GetOutboundConfig`, `original` is the node as in `GetRunningConfig`, `effective` as in
`GetEffectiveConfig`; a chain hop has only `effective`. Values are given as they are, the
keys and passwords of the node included. The changes come in the order they were applied: `chain`,
`chain_rewrite`, `masque_profile`, `lx.detour`, `mtu_align`; applied to `original`, they give
`effective`. Each change is `{field, from, to, by}`:

| Field | Meaning |
|---|---|
| `field` | a dotted path: `tls.server_name` |
| `from` | the old value; absent when the field was absent |
| `to` | the new value; absent when the field was removed |
| `by` | the cause: `type` (`chain`, `chain_rewrite`, `lx.detour`, `mtu_align`, `masque_profile`) and, where they apply, `chain`, `position`, `node_type`, `mode`, `below`, `overhead`, `reason` |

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

## Endpoints and chains

`GetOutbounds` gives the state of an endpoint in `EndpointState`, and the seconds since its last dial
in `IdleSinceSeconds`. For other outbounds the fields are empty and 0.

| Endpoint | States |
|---|---|
| WireGuard, AmneziaWG | `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled` ([what they mean](lx-energy.md#11-lazy-build-and-the-build-budget-keep-devices-from-being-built-for-nothing)) |
| Tailscale | `up`, `down`, `disabled`, and `failed`: its start failed and the core runs without it. The status of such an endpoint has `BackendState` `Failed` and the error in `Health` ([Tailscale state recovery](../SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md)) |

- **`GetWireGuardStatus(tag)`** — returns the state of one WG/AWG endpoint and, per peer, the last
  handshake, the address and the traffic. The call neither builds nor wakes the device
  ([WireGuard peer status](../SPECS/TASKS/114-WG_PEER_STATUS/SPEC.md)).
- **`GetTailscaleStatus(tag)`** — returns a fresh status of one Tailscale endpoint: the path to each
  peer (`direct`, `peer_relay`, `derp`), handshakes, the warnings of the backend
  ([Tailscale peer path](../SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)).
- **`GetMasqueStatus(tag)`** — returns the state of the tunnel of one `masque-client` endpoint, WARP
  included: `connecting`, `up`, `down` or `asleep`, the HTTP version (`h3`, `h2`) and the time it was
  opened, the last error and, apart from it, why HTTP/3 gave way to HTTP/2, and the node the tunnel
  was opened through (`handshake.detour`). For such a node the last opening is seen too: over the UDP of
  that node or through a temporary tunnel, whether the connection has moved to the direct line, and the
  code of the cause if the opening failed; while an opening runs, its step too (`handshakeDetourStage`: `udp`, `tunnel`, `moving`). The call neither opens nor
  wakes the tunnel ([fields](lxd-grpc-api.md#message-field-reference),
  [MASQUE tunnel status](../SPECS/TASKS/203-MASQUE_STATUS/SPEC.md)).
- **`TailscaleLogin(tag, authKey)`** — logs a Tailscale endpoint in with a new key without restarting
  the core; with an empty key it starts an interactive login, and the link comes in the status. A node
  that is already logged in or switched off is an error
  ([Tailscale login and switch](../SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)).
- **`SetEndpointEnabled(tag, enabled)`** — switches a WG/AWG or Tailscale endpoint off or on until the
  next reload ([lx-energy.md §12](lx-energy.md#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change)).
  Returns an object whose `State` is the endpoint state after the call.
- **`GetChainStatus(tag)`** — returns the state of one `chain` outbound ([lx-chain.md](lx-chain.md)):
  per position the tag, whether it is a group, the node it resolves to now, `transparent` (a `direct`
  on position ≥ 1, the dial goes to the hop below), `disabled` and its dial errors; plus the chain's
  dial and error counters.
- **`SetChainPositionEnabled(chain, position, enabled)`** — switches one chain position off or on at
  runtime; returns only an error.

## Tests

- **`StartConnectionTest(request, handler)`** — opens a real connection to a URL and reports every
  stage: DNS, the rule, the group, the dial, the response. Without a tag it goes by the routing rules,
  with a tag through that node. The request can name the app, the process or the source address the
  test runs for. The default timeout is 15 s, the maximum 60 s
  ([connection test](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)).
- **`MatchRoute(request)`** — tells which route rule the running core applies to a connection the
  request describes, by which rule set, in which other sets the target lies and to which node it goes.
  Nothing is connected to. For an app behind TUN call `SetAppDNS(true)`: such an app connects to an
  address, and rules by address apply to it. An invalid request comes in `ErrorMessage`
  ([fields](lxd-grpc-api.md#message-field-reference),
  [MatchRoute: which rule applies](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.md#37-matchroute-which-rule-applies)).
- **`StartSTUNTestWithStages(server, tag, handler)`** — the upstream STUN test that also reports the
  stages when it goes by the routing rules, that is with an empty tag.
- **`SetImpair`**, **`ScheduleImpair`**, **`GetImpairStatus`** — control the test outbound `impair`
  at runtime ([lx-impair.md](lx-impair.md#runtime-control)).

At most 4 connection tests run at a time, the STUN and network quality tests by rules included; one
more ends with the error `busy`.

> 🔀 `StartNetworkQualityTest` and `StartSTUNTest` with an empty outbound tag follow the routing rules:
> rules, sniffing, groups and `detour` decide for each connection. Upstream sends them through
> `route.final`. With a tag the test goes through that node, as in upstream.

A network quality test by rules has its own conditions:

- one runs at a time; a second one ends with the error `busy`;
- `http3` returns an error that asks for a node tag;
- a refusal by the router (a `reject` rule, a missing outbound) arrives as the error of the test;
  a core without a router answers `Unavailable`, and the test does not fall back to `route.final`;
- the connections show in the connection stream with the inbound type `lx-nq-test`; their traffic
  counts towards the nodes, the counters of `GetRules` do not count them.

On a NanoPi, speed and idle latency by rules matched a test with a tag within 3.4 %. Responsiveness
(RPM) by rules came out 21–38 % lower, because the node setup falls into the TLS time: do not compare
RPM by rules with RPM by a tag.

## Streams

**DNS queries** (gRPC `SubscribeDNSQueries`). Add the command `CommandDNS` to the client options, and every DNS query comes to
`WriteDNSQuery` of the handler: the domain, `QueryType`, `Rcode`, the app that asked, the DNS server
and its type, `Outbound`, the path through DNS groups. With the option `DNSIncludeAnswers` the answers
come too, the CNAME chain first. `Rcode` `-1` means that there was no response; the cause is in
`Error`. An empty `Outbound` means that the answer came from the cache or the DNS server has no
`detour`.

**Connections.** `Detour()` of a `Connection` gives the transport-detour tail of the final
outbound. `Chain()` does not include it.

With `CommandClientOptions.IncludeRefused` the same stream carries the connections and DNS queries a
`reject` rule ended ([refused connections](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.md)). Such an
entry has `HasRefused` set, and `Refused` gives the rule index, the method (`reject` or `drop`), the
number of identical attempts and the times of the first and the last one. The filter state
`ConnectionStateRefused` selects them. `RefusedIncluded()` on the first events tells whether the core
reports refusals; an older core ignores the option.

**Log.** A log line comes as a `LogEntry` object. `Message` is the text alone, without the time, the
colour codes and the connection number; these are in `TimeUnixMilli`, `Tag`, `ConnectionID`,
`ConnectionStartUnixMilli` and `SinceStartMilli`
([log line as an object](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)). `TimeUnixMilli` of 0 means an
older core, and its `Message` is the ready coloured line.

## Functions outside `CommandClient`

- **`InspectRuleSet(path, listLimit)`** — reads a rule-set file, `.srs` or a source `.json`, and
  returns JSON: exact counters per rule kind, the rules with every list cut to `listLimit` (a cut list
  gets a `<key>_total` beside it) and a `flat` / `compound` verdict. It needs no running core.
- **`CommandServer.RebindStaleEndpoints()`** — asks the WG/AWG endpoints whose session is dead to open
  a new socket and repeat the handshake. An app calls it when the device wakes. Live and sleeping
  endpoints are left alone
  ([WireGuard handshake rebind](../SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)).
- **`SetQuicGSODisabled(disabled)`**, **`SetQuicECNDisabled(disabled)`** — turn GSO or ECN off for the
  QUIC sockets opened after the call. They are for diagnostics on phones whose kernel loses such
  packets.

## From the command line

The same channel serves `sing-box api`:

| Command | What it shows or does |
|---|---|
| `sing-box api group pool <group>` | slots, state, connections and failures of a `balancer` pool |
| `sing-box api group show <group>` | one group in full |
| `sing-box api connection-test <url>` | a connection test with its stages |
| `sing-box api peers [tag]` | the peers of WG/AWG endpoints |
| `sing-box api masque [tag]` | the tunnels of `masque-client` endpoints and their last errors |
| `sing-box api tailscale peers` | the peers of a Tailscale endpoint with the path to each |
| `sing-box api dns clear-cache` | clears the DNS cache |
| `sing-box api stun` | a STUN test; without `--outbound` it goes by the rules and prints its stages |
| `sing-box api impair status <tag>`, `set`, `schedule` | the state and control of an `impair` outbound |

A binary with these commands is built with:

```sh
make -f Makefile.lx lx-build   # includes with_lx_command
```
