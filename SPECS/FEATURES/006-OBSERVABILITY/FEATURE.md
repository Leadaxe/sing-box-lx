# FEATURE 006 — OBSERVABILITY — the control and observation channel for the UI

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature (a contract with the client application) |
| Build tag | `with_lx_command` |
| Consumer | **LxBox** (the Android client) |
| State | ✅ Works on a device |

## Purpose

The application needs to show the live state of the core — nodes, rules, connections,
DNS queries — and to control it. The standard channel for this (a REST interface
in the Clash style) requires an open HTTP port and gives no streaming updates.

The feature moves control to the libbox protocol, built into the library itself,
and extends it with what it lacked: targeted node probing, delivery of
groups and rules, the composition of the load-balancing pool, the proxying chain of a connection
and a live stream of DNS queries.

## Controlled parameters

The feature has no config keys: the contract is a set of calls and protocol fields.

### Build

| Knob | Value |
|-------|----------|
| `with_lx_command` | Enables the protocol extensions. Without the tag only the base set of calls is available |
| `with_clash_api` | The REST interface. ⚠️ **Turned off only in the mobile library.** Desktop and CLI builds must keep it — external panels control them |

### Embedding parameters (`SetupOptions`)

| Field | Type | Default | Meaning |
|------|-----|--------|-------|
| `OomMemoryLimitHeap` | bool | `false` | The oom-killer memory limit is compared with the Go runtime memory, not with the process RSS; watching the free memory of the system is not turned off. For a core embedded in someone else's process (LxBox on Android) ([148](../../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md)) |

### Calls

| Call | What it returns |
|-------|----------------|
| `URLTestOutbound` | A latency measurement of **a specific node** (not the whole group), cancellable |
| `GetGroups` · `GetOutbounds` | Groups and nodes for the selection screens. The list of groups is lean: at most 10 nodes per group, the selected one first; for a `urltest` group — the mode and, in `fastest`, the node for UDP when it does not match the selected one. `GetGroup` adds the rest: the `tolerance` threshold, the `hold` retention, the `interval_seconds` period, the check state (`check_running`, `check_forced`, `check_urgent`, `last_check_time`) and, for every node of a `fastest` group, the `penalties` with halving taken into account ([168](../../TASKS/019-URLTEST/HISTORY.md#6-наблюдаемость-и-лог)); for a WG/AWG node — the device state (`endpointState`, `idleSinceSeconds`), no peers here |
| `GetGroup` | One group by tag in full, for its properties screen: every node and the status that the lean list of `GetGroups` / `SubscribeGroups` leaves out — see [URLTEST_BALANCE](../007-URLTEST_BALANCE/FEATURE.md) |
| `GetWireGuardStatus` | The status of one WG/AWG node by tag: the device state and, for every peer, the last handshake, address, traffic ([114](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers)) |
| `GetTailscaleStatus` | The status of one Tailscale node by tag — the same snapshot as in the stream, but fresh: the path to every peer (direct / peer relay / DERP), the handshake, backend warnings ([115](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md)) |
| `GetRules` | Routing and DNS rules; for each — the position in its config list, the number of hits since the core started (zeros included) and the traffic of the connections for which the rule chose the route; at the end of each list — the final record ([167](../../TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)) |
| `GetPool` | The occupied pool slots — see [URLTEST_BALANCE](../007-URLTEST_BALANCE/FEATURE.md) |
| `GetDNSGroups` | The state of DNS groups: mode, winner, rating, down members — see [DNS_GROUP](../013-DNS_GROUP/FEATURE.md) |
| `GetRunningConfig` | The canonical JSON of the config from which the running core was actually built (the post-override start snapshot). The source of truth when the profile and the core are out of sync; the application cuts the JSON of a single node out of it by tag |
| `GetEffectiveConfig` · `GetOutboundConfig` | The config as the core assembled it after the lx pre-pass, in the same canonical form as `GetRunningConfig`; and for one node by tag — `original`, `effective` and the list of `changes` (field, from, to, by what) that turns the first into the second — see [CHAIN](../015-CHAIN/FEATURE.md) |
| `GetURLViaOutbound` | An HTTP GET of an arbitrary URL **through a specific node** (outbound or endpoint) returning the response body — a diagnostic probe: exit IP, geo, `warp=` and any other text endpoint. It returns both the response headers and the chain of redirects passed with the headers of each step — you can see who answered and who sent where ([058](../../TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md) §2.4) |
| `SubscribeLog` | The log of the core: the kept tail, then the live stream. Every line comes as separate values — time, time since core start, level, tag, connection number, connection start, the bare message; on the line 1.14 only with `structured` in the request ([192](../../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)) |
| `SubscribeDNSQueries` | A subscription to the stream of DNS queries |
| `SubscribeConnections` with `includeRefused` | Besides connections — what `reject` rules of `route.rules` and `dns.rules` ended: application, address or name, rule, how many times, when. Identical refusals are one entry; the core keeps 1000. Sent only to a client that asks ([189](../../TASKS/189-REFUSED_CONNECTIONS/SPEC.md)). CLI `sing-box api connection refused` |
| `GetChainStatus` | The state of one `chain` outbound by tag: for every position the resolved node, whether it is a group, disabled or passing the dial to the hop below, and its errors; the dials and errors of the chain — see [CHAIN](../015-CHAIN/FEATURE.md) |
| `SetChainPositionEnabled` | Turning one position of a `chain` outbound on and off on the fly, by the chain tag and the position number — see [CHAIN](../015-CHAIN/FEATURE.md) |
| `SetEndpointEnabled` | Manual enabling and disabling of a WG/AWG and Tailscale node; the response carries the node state after the call — see [ENERGY](../008-ENERGY/FEATURE.md). A disabled Tailscale node leaves the tailnet keeping its identity, dials through it are rejected at once; a reload brings it up enabled ([149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) |
| `TailscaleLogin` | Login of a Tailscale node with a new auth key (an empty key — an interactive login with an AuthURL in the status) without restarting the core. A logged-in or disabled node — a refusal; a rejected key is visible in the backend state and the status warnings, as at start ([149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) |
| `ClearDNSCache` | Clearing the DNS cache of the running core without the Clash API: the same as `/cache/dns/flush`; it does not touch FakeIP. libbox `ClearDNSCache()`, CLI `sing-box api dns clear-cache` ([SPEC 172](../../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md)) |
| `StartConnectionTest` | An active connection check **on behalf of a source** (a package, a process, a device address, an inbound) through the whole pipeline of the core: the application's DNS → rule → group → node → its detours → tunnel → HTTP. A stream of stages with nesting (resolving the node's address is a child of the node's dial, the DNS server of this resolve is a child of the resolve), a result with the root cause and conclusions as codes. The depth is selectable: DNS only, up to route selection with no connections, up to a raised tunnel, up to the HTTP response. Through the router or directly through a node. The result carries the status, body and headers of the same response; it does not follow a redirect ([139](../../TASKS/139-CONNECTION_TEST/SPEC.md)) The upstream `StartSTUNTest` with an empty tag goes the same way through the router and returns the same stages (SPEC 139 §3.5). |
| `SetImpair` · `ScheduleImpair` · `GetImpairStatus` | Control of the test outbound `impair` on the fly: one change of its link now, a replacement of its schedule (an empty one returns the link from the config), and its running state — see [IMPAIR](../020-IMPAIR/FEATURE.md); only in a build with `with_lx_impair` |

### WG/AWG peer fields (`GetWireGuardStatus`)

| Field | Meaning |
|------|-------|
| Key | The peer's public key — its identifier; peers have no names |
| Address | The peer's **last known** address; on a server it is learned from the handshake. It stays after the peer leaves — it is not a sign of connectivity |
| Handshake time | `0` — never happened. The core does not issue the verdict "connected": the application derives the threshold |
| Empty list | There is no device (not built, taken down, being built) — the reason is in the `endpointState` of the same response |

The principle: **every endpoint type has its own unary status request**, `GetOutbounds` stays a list of nodes (owner's decision 2026-10-07).

### Tailscale peer fields (`GetTailscaleStatus`, stream)

| Field | Meaning |
|------|-------|
| Path | The core's verdict on the magicsock choice: direct → peer relay → DERP (the node has sent to the peer at least once) → none. `direct` on an idle peer is normal: the path is chosen, there is no traffic |
| Address, relay, DERP region | The path details; the home region is given on any path, empty while unknown |
| Handshake | `0` — never happened |
| Warnings (`health`) | What bothers the backend: no DERP, exit node offline and so on; empty = healthy |
| Freshness | In a request — as of the call; in the stream — as of the last event. A path change is not an event, there is no tick in the stream |

### Connection fields

| Field | Meaning |
|------|-------|
| `detourList` | The proxying tail of the final node — **as a separate field**; the main chain intentionally does not include it |

### DNS stream records

| Field | Meaning |
|------|-------|
| Domain, query type | What was asked |
| Response code | The result of the resolve; **`-1` means "there was no response at all"** (a timeout, a network error) — a separate value, not a generic error code |
| The failure flag and its cause | The only reliable way to tell a failure: some failures (for example SERVFAIL) come with a **real** response code, not with `-1` |
| Answer chain | The full path through intermediate names (CNAME) |
| The initiating process | Who asked |
| The server and its type | Where the query went; for a group — **the member that actually answered** (the leaf when nested), a cache hit and a total failure carry the group tag |
| Node | What it went through; **an empty value = directly** |
| Group path | From inside out; **empty = the query went past a group** — see [DNS_GROUP](../013-DNS_GROUP/FEATURE.md) |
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
  (`MemoryRuntime`) — so that an application in a shared process can tell its own from someone else's.

## Data flow

```
app ──call/subscription──► core
                                 │
     core events (connections, DNS, measurements)
                                 │
app ◄──response / stream──────┘
```

The exchange goes over one multiplexed channel — the feature does not open
a separate network port.

## Rules and guarantees

- **An empty field is a state, not an absence of data.** An empty node
  in a DNS record means "the query went directly" and is a normal
  value. Before looking for a breakage in the core or suspecting a library
  version mismatch, check the semantics of the field.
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
- **A probe is real traffic through a real node** (on limited nodes — a
  cost, on sleeping WG — a wake-up). It is called only by an explicit
  user action; background periodic sweeps of nodes with the probe
  are forbidden on the client side.
- **A rule counter is a fact of a match, not a conclusion.** A rule is counted when it matched during
  routing of a connection or a DNS query, including non-terminal actions (`sniff`,
  `resolve`). A flow decided by early TUN matching is credited once to the deciding
  rule. A connection check does not touch the counters. The count starts anew with every start of the
  core, including a config reload. The core does not tell a dead rule from a shadowed one —
  both give zero, the application draws the conclusion.
- **The proxying chain and its tail are separated** on purpose — the application
  builds the display itself.
- **The connection check goes by the combat path.** Through the router it enters
  as an ordinary incoming connection with the source metadata: rules,
  sniff, group selection and detours are the same as for real traffic.
  The trace shows the actual path, not the expected one.
- **A skip is not disguised as a success.** A stage not run because of
  a cache, a live connection or a raised tunnel is marked as
  reused with an age; a step whose success the protocol does not
  confirm is marked as unconfirmed, and only the next stage confirms it.
- **The root is the deepest failure** that stopped the pipeline; it may
  lie outside the route (the DNS server of the node's address goes through a dead
  node). Conclusions are codes, the text is written by the application; the dictionaries of stages
  and conclusions are open, an unknown kind the application draws as is.
- **The check does not change the core state:** the selector's choice, the urltest
  history, penalties, pins, the DNS cache (on a check "from scratch"). It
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
  HTTP client; extending the surface is a separate decision, not
  a "finishing touch" of this call.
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
| [114 — WG_PEER_STATUS](../../TASKS/114-WG_PEER_STATUS/SPEC.md) | A consolidated task (2026-12-08): the status of WG/AWG peers and the peer session; rows 114 and 145 below are its records in HISTORY.md | D |
| [114 — WG_PEER_STATUS](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114) | `GetWireGuardStatus(tag)`: the state of the device and of every WG/AWG peer; CLI `api peers`; scenarios — [CONSUMERS.md](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers) | D |
| [145 — WG_PEER_SESSION_STATUS](../../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-145) | The WG/AWG peer status by sessions: after enabling, wake-up or a network pause the handshake of the previous session is not given; `sessionRxBytes`/`sessionTxBytes` next to the device total | D |
| [148 — OOM_KILLER_RUNTIME_MEMORY](../../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md) | The oom-killer limit by Go runtime memory (the `runtime_limit` mode by the `SetupOptions` flag), runtime memory in `Status` next to RSS; closes [#62](https://github.com/Leadaxe/sing-box-lx/issues/62) | D |
| [115 — TAILSCALE_PEER_PATH_STATUS](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) | `GetTailscaleStatus(tag)`: the path to every Tailscale peer (direct / peer relay / DERP), handshake, `health`; CLI `api tailscale peers`; scenarios — [CONSUMERS.md](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md) | D |
| [149 — TAILSCALE_LOGIN_TOGGLE](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) | `TailscaleLogin(tag, authKey)` without restarting the core, and disabling/enabling a Tailscale node via `SetEndpointEnabled`: `WantRunning`, dials refused, not persisted; the `disable_taildrop` key and `senderID` on a received Taildrop file (§4) | D (§4 — I) |
| [172 — CLEAR_DNS_CACHE_RPC](../../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md) | `ClearDNSCache`: clearing the DNS cache by a gRPC call for a core without `clash_api` (the launcher in daemon mode) | I — in `lx`, shipped in v1.14.7-lx.45 |
| [174 — RULE_SET_INSPECT](../../TASKS/174-RULE_SET_INSPECT/SPEC.md) | libbox `InspectRuleSet`: a summary of a rule set for the viewer window in L×Box — counters, a tree with truncated lists, the verdict "flat or composite"; memory no higher than an ordinary load of the set | I — in `lx`, shipped in v1.14.7-lx.47 |
| [139 — CONNECTION_TEST](../../TASKS/139-CONNECTION_TEST/SPEC.md) | `StartConnectionTest`: an active connection check through the whole pipeline on behalf of a source, a stream of stages with nesting, the root cause; release 1 — stages, root, depths; release 2 — all conclusions of §6 with levels, `fresh` on nested DNS levels (cache and pool), the REALITY verdict, `wake`/`wg_handshake`, MASQUE and TrustTunnel `quic`/`auth`, `reuse=uncontrolled`, the fakeip state; a recovered step does not become the root | D |
| [189 — REFUSED_CONNECTIONS](../../TASKS/189-REFUSED_CONNECTIONS/SPEC.md) | Refused connections and DNS queries in the connection stream, for the clients that ask | I — in `lx-1.15`, released in v1.15.0-lx.1-rc.6 |
| [167 — RULE_MATCH_COUNTERS](../../TASKS/167-RULE_MATCH_COUNTERS/SPEC.md) | Hit counters of route and DNS rules and the final in `GetRules`: the index in its config list, the number of matches since the core started, traffic by the routing rule | I |
| [192 — PLATFORM_LOG_ENTRY](../../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md) | A log line as an object — time, level, tag, connection number, message — for a receiver that asks and for every `SubscribeLog` subscriber | I |

## Maintenance notes

- **A node's conn may have no address.** `RemoteAddr()` and `LocalAddr()` of the conn
  of a naive node (cronet-go) return nil. The consumer of the address in an lx handler
  checks nil before `String()`; otherwise the whole process crashes (SPEC 099).
- **The memory limit has two meanings.** For a process under an external restriction
  (iOS NE, cgroup) the measure is RSS, as in upstream; for a core in someone else's process —
  the runtime memory by an explicit flag. Automation by platform was rejected (SPEC 148).
- **The two build sets differ on purpose.** The mobile library
  and desktop have a different composition; an edit "for uniformity" breaks
  external panels — this has happened already.
- **Some complaints of "the core is silent" are client-side.** A stream that went silent once
  turned out to be a missing reconnect on the application side with a fully
  working core.
- **Protocol regeneration drags in foreign edits** — only what belongs to the task
  should go into the commit.
- **A call does not return text or bytes directly.** The value is given
  as an object with a getter, even when exactly one document is needed outside.
  A direct return of text destroys the mobile process on every call —
  not in a rare case but always; verified in the field and by the bridge generation
  ([038](../../TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)).
  The build and tests do not catch this: the defect appears only in the mobile
  library on a device.
