# FEATURE 006 — OBSERVABILITY — the control and observation channel for the UI

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature (a contract with the client application) |
| Build tag | `with_lx_command` |
| Consumers | LxBox (the Android client), the launcher and the `sing-box api` command |
| State | ✅ Works on a device |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Build](#build)
  - [Embedding parameters (`SetupOptions`)](#embedding-parameters-setupoptions)
  - [Calls](#calls)
  - [Connection check (`StartConnectionTest`)](#connection-check-startconnectiontest)
  - [WG/AWG peer fields (`GetWireGuardStatus`)](#wgawg-peer-fields-getwireguardstatus)
  - [Tailscale peer fields (`GetTailscaleStatus`, stream)](#tailscale-peer-fields-gettailscalestatus-stream)
  - [Connection fields](#connection-fields)
  - [DNS stream records](#dns-stream-records)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The feature gives the client application a channel to watch the core and control it: nodes, groups,
rules, connections, DNS queries. The channel is the libbox command protocol (gRPC), extended with what
it lacked: a measurement of a single node, delivery of groups and rules, the composition of the
load-balancing pool, the proxying chain of a connection and a live stream of DNS queries.

The other channel, the REST interface in the Clash style, requires an open HTTP port and does not carry
this data. The mobile library is built without it.

## Controlled parameters

The feature has no config keys. Its contract is a set of calls and protocol fields.

### Build

| Knob | Value |
|-------|----------|
| `with_lx_command` | Enables the protocol extensions. Without the tag only the base set of calls is available |
| `with_clash_api` | The REST interface. Turned off only in the mobile library; desktop and CLI builds must keep it, because external panels control them |

### Embedding parameters (`SetupOptions`)

| Field | Type | Default | Meaning |
|------|-----|--------|-------|
| `OomMemoryLimitHeap` | bool | `false` | The oom-killer memory limit is compared with the Go runtime memory, not with the process RSS; watching the free memory of the system is not turned off. For a core embedded in someone else's process: LxBox on Android ([SPEC 148](../../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md)) |

### Calls

The table names the gRPC methods; the methods of the libbox client are described in
[lx-observability](../../../docs-lx/lx-observability.md).

| Call | What it returns |
|-------|----------------|
| `URLTestOutbound` | A latency measurement of one node, not of the whole group; cancellable. Wakes the node and waits for its tunnel outside the measured time |
| `GetGroups` | Groups for the selection screens, a light list: up to 10 nodes of each group and the total number of nodes; for a `urltest` group — the mode and, in `fastest`, the node for UDP when it differs from the selected one |
| `GetGroup` | One group in full: all nodes, the `tolerance` threshold, the `hold` retention, the `interval_seconds` period, the check state (`check_running`, `check_forced`, `check_urgent`, `last_check_time`) and the `penalties` of every node of a `fastest` group with halving taken into account ([SPEC 168](../../TASKS/019-URLTEST/HISTORY.md#6-наблюдаемость-и-лог)) |
| `GetOutbounds` | A flat list of nodes; for a WG/AWG node also the device state (`endpointState`, `idleSinceSeconds`), without peers |
| `GetWireGuardStatus` | The status of one WG/AWG node by tag: the device state and, for every peer, the last handshake, address, traffic ([SPEC 114](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers)) |
| `GetTailscaleStatus` | The status of one Tailscale node by tag — the same snapshot as in the stream, but fresh: the path to every peer (direct / peer relay / DERP), the handshake, backend warnings ([SPEC 115](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md)) |
| `GetMasqueStatus` | The tunnel of one `masque-client` node by tag: state, HTTP version, time of opening, the last error and why HTTP/3 gave way to HTTP/2 ([SPEC 203](../../TASKS/203-MASQUE_STATUS/SPEC.md)) |
| `GetRules` | Routing and DNS rules; for each — the position in its config list, the number of hits since the core started (zeros included) and the traffic of the connections for which the rule chose the route; at the end of each list — the final record ([SPEC 167](../../TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)) |
| `GetPool` | The occupied pool slots — see [URLTEST_BALANCE](../007-URLTEST_BALANCE/FEATURE.md) |
| `GetDNSGroups` | The state of DNS groups: mode, winner, rating, down members — see [DNS_GROUP](../013-DNS_GROUP/FEATURE.md) |
| `GetRunningConfig` | The canonical JSON of the config the running core was built from (a snapshot at start, after overrides). The source of truth when the profile and the core are out of sync |
| `GetEffectiveConfig` · `GetOutboundConfig` | The same config after the lx pre-pass (`chain`, MTU alignment), whole or for one node by tag; for a node — with the list of changes and their causes (see [CHAIN](../015-CHAIN/FEATURE.md)) |
| `GetURLViaOutbound` | An HTTP GET of any URL through one node (outbound or endpoint), a diagnostic probe: exit IP, geo, `warp=`. Returns the response body, its headers and the chain of redirects with the headers of each step ([SPEC 058](../../TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md), §2.4) |
| `SubscribeLog` | The log of the core: the kept tail, then the live stream. Every line comes as separate values — time, time since core start, level, tag, connection number, connection start, the bare message; on the 1.14 line only with `structured` in the request ([SPEC 192](../../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)) |
| `SubscribeDNSQueries` | A subscription to the stream of DNS queries |
| `SubscribeConnections` with `includeRefused` | Besides connections, the stream carries what `reject` rules of `route.rules` and `dns.rules` ended: application, address or name, rule, how many times, when. Identical refusals are one entry; the core keeps 1000. Sent only to a client that asks ([SPEC 189](../../TASKS/189-REFUSED_CONNECTIONS/SPEC.md)). CLI `sing-box api connection refused` |
| `GetChainStatus` | The state of one `chain` outbound: for every position the resolved node, whether it is a group, disabled or passes the dial to the hop below, and its errors; the dials and errors of the chain — see [CHAIN](../015-CHAIN/FEATURE.md) |
| `SetChainPositionEnabled` | Switching one position of a chain off and on, by the chain tag and the position number |
| `SetEndpointEnabled` | Manual enabling and disabling of a WG/AWG and Tailscale node; the response carries the node state after the call — see [ENERGY](../008-ENERGY/FEATURE.md). A disabled Tailscale node leaves the tailnet keeping its identity, dials through it are rejected at once; a reload brings it up enabled ([SPEC 149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) |
| `TailscaleLogin` | Login of a Tailscale node with a new auth key without restarting the core; an empty key starts an interactive login with an AuthURL in the status. For a logged-in or disabled node the call is refused. A rejected key is visible in the backend state and the status warnings, as at start ([SPEC 149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) |
| `ClearDNSCache` | Clearing the DNS cache of the running core without the Clash API: the same as `/cache/dns/flush`; it does not touch FakeIP. libbox `ClearDNSCache()`, CLI `sing-box api dns clear-cache` ([SPEC 172](../../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md)) |
| `StartConnectionTest` | An active check of a connection on behalf of a source through the whole pipeline of the core, see [below](#connection-check-startconnectiontest) |
| `MatchRoute` | Which route rule the running core applies to a described connection, by which rule set, in which other sets the target lies and to which node it goes; nothing is connected to ([MatchRoute](../../TASKS/139-CONNECTION_TEST/SPEC.md#37-matchroute-which-rule-applies)) |
| `StartSTUNTest` | An upstream call. With an empty tag the test goes through the router and returns the same stages as the connection check ([SPEC 139](../../TASKS/139-CONNECTION_TEST/SPEC.md), §3.5) |
| `StartNetworkQualityTest` | An upstream call. With an empty tag every connection of the test follows the routing rules, in upstream it goes through `route.final` ([SPEC 139](../../TASKS/139-CONNECTION_TEST/SPEC.md), §3.6) |
| `SetImpair` · `ScheduleImpair` · `GetImpairStatus` | Control of a test `impair` node: one change of its link now, a replacement of its schedule (an empty one returns the link from the config), its running state — see [IMPAIR](../020-IMPAIR/FEATURE.md); only in a build with `with_lx_impair` |

Outside the protocol there is the libbox function `InspectRuleSet`: a summary of a rule-set file without
a running core ([SPEC 174](../../TASKS/174-RULE_SET_INSPECT/SPEC.md)).

### Connection check (`StartConnectionTest`)

The check sets up a connection on behalf of a source — a package, a process, a device address, an
inbound — and follows it through the core: the application's DNS → rule → group → node → its detours →
tunnel → HTTP. The full contract is [SPEC 139](../../TASKS/139-CONNECTION_TEST/SPEC.md).

- **A stream of stages with nesting**: resolving the node's address is a child of the node's dial, the
  DNS server of this resolve is a child of the resolve.
- **A result**: the root cause and conclusions as codes, the status, body and headers of the same
  response. The check does not follow a redirect.
- **A choice of depth**: DNS only; route selection without connections; a raised tunnel; the HTTP
  response.
- **A choice of path**: through the router or directly through a node.

### WG/AWG peer fields (`GetWireGuardStatus`)

| Field | Meaning |
|------|-------|
| Key | The peer's public key — its identifier; peers have no names |
| Address | The peer's last known address; on a server it is learned from the handshake. It stays after the peer leaves and is not a sign of connectivity |
| Handshake time | `0` — never happened. The core does not decide whether the peer is connected: the threshold is up to the application |
| Empty list | There is no device (not built, taken down, being built) — the reason is in the `endpointState` of the same response |

Every endpoint type has its own unary status request; `GetOutbounds` stays a list of nodes.

### Tailscale peer fields (`GetTailscaleStatus`, stream)

| Field | Meaning |
|------|-------|
| Path | Where the next packet would go: direct, peer relay, DERP (the node has sent to the peer at least once) or none. An idle peer goes from `direct` to `DERP` about a minute after the traffic: the direct path is looked for again with the next packet |
| Address, relay, DERP region | The path details; the home region is given on any path, empty while unknown |
| Handshake | `0` — never happened |
| Warnings (`health`) | What is in the way: messages of the control server, an exit node that cannot be used, a failed Tailnet Lock check; empty = healthy. A rejected auth key is not there: the state is `NeedsLogin`, the cause is in the log |
| Freshness | In a request — as of the call; in the stream — as of the last event. A path change is not an event, there is no tick in the stream |

### Connection fields

| Field | Meaning |
|------|-------|
| `detourList` | The proxying tail of the final node. The main chain does not include it |

### DNS stream records

| Field | Meaning |
|------|-------|
| Domain, query type | What was asked |
| Response code | The result of the resolve; `-1` means that there was no response (a timeout, a network error) |
| The failure flag and its cause | How to tell a failure: some of them (SERVFAIL) come with a real response code, not with `-1` |
| Answer chain | The full path through intermediate names (CNAME) |
| The initiating process | Who asked |
| The server and its type | Where the query went; for a group — the member that answered (the leaf when nested), a cache hit and a total failure carry the group tag |
| Node | What it went through; empty = directly |
| Group path | From inside out; empty = the query went past a group — see [DNS_GROUP](../013-DNS_GROUP/FEATURE.md) |
| Probe timeline | The group members asked, in order: the outcome (`answered`/`timeout`/`network_error`/`servfail`) and rtt; a snapshot as of the moment of the record — late answers of the race are not included |
| The racer flag | This query started the group's race |

## Inputs

- **Requests from the application** — the calls and subscriptions above.
- **Core events** — connection setup and close, DNS queries,
  measurement results.

## Outputs

- **Responses to calls** and **event streams** to the application.
- **The state of connections** with the proxying chain.
- **The core status** once a second: the process RSS and, separately, the Go runtime memory
  (`MemoryRuntime`), so that an application in a shared process sees how much the core takes.

## Data flow

```
app ──call / subscription──► core
                              │
     core events (connections, DNS, measurements)
                              │
app ◄──response / stream──────┘
```

The exchange goes over one multiplexed channel — the feature does not open
a separate network port.

## Rules and guarantees

- **An empty field is a state.** An empty node
  in a DNS record means "the query went directly" and is a normal
  value.
- **DNS errors get into the stream on a par with successes** — by the failure
  flag, not by the response code: `-1` means only "there was no response", while
  a rejected response carries its real code. The absence of a record means
  that there was no query, not that it failed.
- **A measurement of an individual node is cancellable**: a client that closed the request
  stops the measurement itself too. The same holds for the HTTP probe.
- **For the probe, the server's response is always a result, not an error.** Any
  HTTP status (403, 500, a redirect chain that hit the limit) is returned
  to the client as data; only a failed exchange is an error:
  the tag not found, dial/TLS failed, a timeout.
- **The probe body is bounded.** The core cuts the body at the requested limit
  with an explicit truncation flag; the limit has a default and a hard ceiling —
  you cannot order an unbounded load into memory.
- **A probe sends live traffic through the node** (on limited nodes — a
  cost, on sleeping WG — a wake-up). It is called only by an explicit
  user action; background periodic sweeps of nodes with the probe
  are forbidden on the client side.
- **A rule counter is a fact of a match, not a conclusion.** A rule is counted when it matched during
  routing of a connection or a DNS query, including non-terminal actions (`sniff`,
  `resolve`). A flow decided by early TUN matching is credited once to the deciding
  rule. A connection check does not touch the counters. The count starts anew with every start of the
  core, including a config reload. The core does not tell a dead rule from a shadowed one —
  both give zero, the application draws the conclusion.
- **The proxying chain and its tail are separate fields**: the application builds the display
  itself.
- **The connection check goes by the path of real traffic.** Through the router it enters
  as an ordinary incoming connection with the source metadata: rules,
  sniff, group selection and detours are the same as for real traffic.
  The trace shows the actual path, not the expected one.
- **A skip is not disguised as a success.** A stage not run because of
  a cache, a live connection or a raised tunnel is marked as
  reused with an age; a step whose success the protocol does not
  confirm is marked as unconfirmed, and only the next stage confirms it.
- **The root cause is the deepest failure** that stopped the pipeline; it may
  lie outside the route (the DNS server of the node's address goes through a dead
  node). Conclusions are codes, the text is written by the application; the dictionaries of stages
  and conclusions are open, an unknown kind the application draws as is.
- **The check does not change the core state**: the selector's choice, the urltest
  history, penalties, sticky bindings, the DNS cache (on a check "from scratch"). It
  closes its own connections at the end and does not hand them to the live pools.

## Boundaries

- **Intercepted DNS queries do not enter connection accounting** — they are
  handled before the connection accounting point. They do enter the DNS stream
  and make up the bulk of it (on a mobile VPN — most queries):
  the initiating process is determined before interception specifically for this.
- **The feature does not store history.** The stream gives events from the moment of subscription;
  accumulation is the application's job.
- **Reconnecting a subscription is the client's duty.** The core does not restore
  broken subscriptions on its own.
- **The probe is GET only.** Arbitrary methods and request bodies are intentionally
  not exported: it is a diagnostic tool, not a general-purpose
  HTTP client.
- **The core does not interpret the probe body.** Parsing the formats of external services
  (`cdn-cgi/trace`, geo JSON) is the application's side; a change of someone else's service format
  is not a core bug and does not require its release.
- **The node probe does not answer the question "what am I going through now".**
  That is answered by the connection check on behalf of a source; the probe
  speaks only about the properties of a single node.
- **The connection check is not a retrospective.** It does not analyze past failures, including
  connections rejected before accounting. It does not reproduce the application's behavior
  (its own DNS, ECH, its own ClientHello):
  it replays the rules for a source, not its network behavior.
  It does not edit the config and proposes no edits.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [014 — CLASH_API_TO_COMMANDCLIENT_MIGRATION](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) | Changing the control channel; splitting the build sets | C |
| [015 — COMMAND_PROTOCOL_RPC_EXTENSIONS](../../TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) | The calls: node measurement, rules, groups, nodes | C |
| [016 — CONNECTIONS_MAP_MUTEX](../../TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.md) | Robustness of connection accounting under parallel access | C |
| [017 — CONNECTION_DETOUR_CHAIN](../../TASKS/017-CONNECTION_DETOUR_CHAIN/SPEC.md) | The proxying tail as a separate field | C |
| [018 — DNS_QUERY_STREAM](../../TASKS/018-DNS_QUERY_STREAM/SPEC.md) | A stream of DNS queries with attribution | C |
| [035 — DNS_GROUP_OBSERVABILITY](../../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md) | The trace of group probes in the stream + `GetDNSGroups` (a double role with [DNS_GROUP](../013-DNS_GROUP/FEATURE.md)) | C |
| [037 — RUNNING_CONFIG_RPC](../../TASKS/037-RUNNING_CONFIG_RPC/SPEC.md) | A snapshot of the running config as the source of truth when the profile and the core are out of sync | C |
| [038 — GOMOBILE_STRING_RETURN_FRAME_KILL](../../TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) | The return form of the snapshot: a bare string across the bridge killed the core on Android | C |
| [058 — GET_URL_VIA_OUTBOUND](../../TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md) | The node HTTP probe: a GET through a tag returning the response body | D |
| [099 — GETURL_NAIVE_NIL_REMOTEADDR_PANIC](../../TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md) | The probe killed the process on a naive node: a cronet-go conn with no address, `RemoteAddr().String()` on nil | D |
| [114 — WG_PEER_STATUS](../../TASKS/114-WG_PEER_STATUS/SPEC.md) | A consolidated task (2026-12-08): the status of WG/AWG peers and the peer session; the next two rows are its records in HISTORY.md | D |
| [114 — WG_PEER_STATUS](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114) | `GetWireGuardStatus(tag)`: the state of the device and of every WG/AWG peer; CLI `api peers`; [scenarios for clients](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers) | D |
| [145 — WG_PEER_SESSION_STATUS](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-145) | The WG/AWG peer status by sessions: after enabling, wake-up or a network pause the handshake of the previous session is given only while its keys are valid (180 s); `sessionRxBytes`/`sessionTxBytes` next to the device total | D |
| [148 — OOM_KILLER_RUNTIME_MEMORY](../../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md) | The oom-killer limit by Go runtime memory (the `runtime_limit` mode by the `SetupOptions` flag), runtime memory in `Status` next to RSS; closes [#62](https://github.com/Leadaxe/sing-box-lx/issues/62) | D |
| [115 — TAILSCALE_PEER_PATH_STATUS](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) | `GetTailscaleStatus(tag)`: the path to every Tailscale peer (direct / peer relay / DERP), handshake, `health`; CLI `api tailscale peers`; [scenarios for clients](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md) | D |
| [149 — TAILSCALE_LOGIN_TOGGLE](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) | `TailscaleLogin(tag, authKey)` without restarting the core, and disabling/enabling a Tailscale node via `SetEndpointEnabled`: `WantRunning`, dials refused, not persisted; the `disable_taildrop` key and `senderID` on a received Taildrop file (§4) | D (§4 — I) |
| [172 — CLEAR_DNS_CACHE_RPC](../../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md) | `ClearDNSCache`: clearing the DNS cache by a gRPC call for a core without `clash_api` (the launcher in daemon mode) | I |
| [174 — RULE_SET_INSPECT](../../TASKS/174-RULE_SET_INSPECT/SPEC.md) | libbox `InspectRuleSet`: a summary of a rule set for the viewer window in L×Box — counters, a tree with truncated lists, the verdict "flat or composite"; memory no higher than an ordinary load of the set | I |
| [139 — CONNECTION_TEST](../../TASKS/139-CONNECTION_TEST/SPEC.md) | `StartConnectionTest`: an active connection check through the whole pipeline on behalf of a source, a stream of stages with nesting, the root cause, conclusions with levels; the STUN test through the router; `MatchRoute`: the rule and the rule set for a described connection | D |
| [189 — REFUSED_CONNECTIONS](../../TASKS/189-REFUSED_CONNECTIONS/SPEC.md) | The 1.15 line, released in `v1.15.0-lx.1-rc.6`: refused connections and DNS queries in the connection stream, for the clients that ask | I |
| [167 — RULE_MATCH_COUNTERS](../../TASKS/167-RULE_MATCH_COUNTERS/SPEC.md) | Hit counters of route and DNS rules and the final in `GetRules`: the index in its config list, the number of matches since the core started, traffic by the routing rule | I |
| [192 — PLATFORM_LOG_ENTRY](../../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md) | A log line as an object for a receiver that asks and for every `SubscribeLog` subscriber: time, level, tag, connection number, message | I |
| [203 — MASQUE_STATUS](../../TASKS/203-MASQUE_STATUS/SPEC.md) | The 1.15 line, released in `v1.15.0-lx.1-rc.10`: `GetMasqueStatus(tag)` — the tunnel of a `masque-client` node with its last errors; CLI `api masque` | I |

## Documentation

The client methods with fields and examples —
[docs-lx/lx-observability.md](../../../docs-lx/lx-observability.md); the gRPC API of the core under the
daemon — [docs-lx/lxd-grpc-api.md](../../../docs-lx/lxd-grpc-api.md).

## Maintenance notes

- **A node's conn may have no address.** `RemoteAddr()` and `LocalAddr()` of the conn
  of a naive node (cronet-go) return nil. The consumer of the address in an lx handler
  checks nil before `String()`; otherwise the whole process crashes ([SPEC 099](../../TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md)).
- **The memory limit has two meanings.** For a process under an external restriction
  (iOS NE, cgroup) the measure is RSS, as in upstream; for a core in someone else's process —
  the runtime memory by an explicit flag. There is no choice by platform ([SPEC 148](../../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md)).
- **The two build sets differ on purpose.** The mobile library
  and desktop have a different composition; an edit "for uniformity" breaks
  external panels.
- **A stream that went silent may be a client fault.** The core does not restore a broken
  subscription; first check that the application reconnects.
- **Protocol regeneration drags in foreign edits** — only what belongs to the task
  should go into the commit.
- **A call does not return text or bytes directly.** The value is given
  as an object with a getter, even when exactly one document is needed outside.
  A direct return of text kills the mobile process on every call ([SPEC 038](../../TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)).
  The build and tests do not catch this: the defect appears only in the mobile
  library on a device.
