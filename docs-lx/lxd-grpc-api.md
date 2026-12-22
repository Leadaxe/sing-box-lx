# lxd gRPC API — observability for client tooling

> 🌐 Русская версия: **[lxd-grpc-api.ru.md](lxd-grpc-api.ru.md)** · Feature: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)

How a client (the launcher, a profiler, any diagnostic tool) reads live state out
of a `sing-box lxd` daemon over gRPC.

The proto is the contract; this document explains it. When the two disagree,
[`daemon/started_service.proto`](../daemon/started_service.proto) wins. This file
covers what the proto does not: delta semantics, which fields are populated in
which event, and the traps that have already caused production incidents.

For connecting to the daemon (mTLS, client certificates, admin REST) see
[lxd-daemon.md](lxd-daemon.md). The same calls from a terminal are the `sing-box api` commands:
[lx-cli.md](lx-cli.md).

> ⚠️ The proto file lives in `daemon/`, not in `lxd/`. The daemon serves the
> same `StartedService` the Android line speaks. Anything added for mobile
> observability therefore reaches the server too, and vice versa.

## Table of contents

- [One contract, served over gRPC and libbox](#one-contract-served-over-grpc-and-libbox)
- [This document covers observability only](#this-document-covers-observability-only)
- [Fork RPCs exist only in builds with `with_lx_command`](#fork-rpcs-exist-only-in-builds-with-with_lx_command)
- [Rules that apply to every stream](#rules-that-apply-to-every-stream)
- [Connection plane](#connection-plane)
  - [`SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`](#subscribeconnectionssubscribeconnectionsrequest--stream-connectionevents)
  - [Populated fields depend on the event type](#populated-fields-depend-on-the-event-type)
  - [`Connection`](#connection)
  - [Refused connections and DNS queries](#refused-connections-and-dns-queries)
  - [Closing connections](#closing-connections)
- [DNS plane](#dns-plane)
  - [`SubscribeDNSQueries(SubscribeDNSQueriesRequest) → stream DnsQueryEvent`](#subscribednsqueriessubscribednsqueriesrequest--stream-dnsqueryevent)
- [Supporting RPCs](#supporting-rpcs)
  - [Message field reference](#message-field-reference)
- [observability-api-lx](#observability-api-lx)
  - [Added](#added)
  - [Extended](#extended)
  - [Changed](#changed)
- [A remote machine is profiled over gRPC only](#a-remote-machine-is-profiled-over-grpc-only)
- [Sources](#sources)

---

## One contract, served over gRPC and libbox

This observability surface is not lxd-specific. The same set of RPCs and messages
is exposed over two carriers:

| Carrier | Where | Client entry point |
|---|---|---|
| **gRPC** (`StartedService`) | the `sing-box lxd` daemon — desktop / server | `daemon/started_service.proto` |
| **libbox `CommandClient`** | the Android / iOS AAR (gRPC over a local socket) | `experimental/libbox/command_client_command_lx.go` |

The lx extensions (`SubscribeDNSQueries`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`URLTestOutbound`, `GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`,
`GetTailscaleStatus`, `StartConnectionTest`)
are implemented once in the core and reached through either carrier with the same field semantics. The field tables below
therefore describe the Android AAR just as much as a remote lxd machine. Only the
wire framing and the method-call syntax differ. Transport-specific rules are
called out where they apply. For example, without the tag libbox receives the same
`codes.Unimplemented`, but the app sees it as a plain error with text such as
`get rules: rpc error: code = Unimplemented desc = …`: there is no separate code,
and the failure can be recognised only by its text.

## This document covers observability only

`StartedService` is the data plane of the daemon: everything about the running
core (status, connections, DNS, groups, rules). `ManagedService` is the control
plane (stop, reload, system proxy). It is small enough to read straight from
[`daemon/managed_service.proto`](../daemon/managed_service.proto).

This document covers the observability subset of `StartedService`. The service
also carries dozens of Tailscale, OpenVPN, OpenConnect, USB-IP and common VPN
(`SubscribeVPNStatus`: IKEv2, SSTP) RPCs and the notifications of the core. None of
them relate to observing traffic, so they are left out here; read the proto.

REST endpoints for profiling the daemon process itself (memory, pprof, its own
log) are a separate plane on the admin port: `/admin/memory`, `/admin/stats`,
`/admin/logs`, `/admin/pprof/*`, plus host telemetry in `/admin/host`. They are
documented in [lxd-daemon.md](lxd-daemon.md).

## Fork RPCs exist only in builds with `with_lx_command`

Sixteen RPCs live inside an `lx:begin lx_command` … `lx:end lx_command` block and
exist only when the binary is built with `with_lx_command`:

`URLTestOutbound`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`, `SubscribeDNSQueries`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`, `GetTailscaleStatus`, `StartConnectionTest`.

The same block also carries control RPCs outside this document's scope:

- `SetChainPositionEnabled` — enabling and disabling positions of a `chain` at
  runtime ([CHAIN feature](../SPECS/FEATURES/015-CHAIN/FEATURE.md));
- `SetEndpointEnabled` — manual on/off of a WG/AWG or Tailscale endpoint, see
  [lx-energy.md §12](lx-energy.md#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change);
- `TailscaleLogin` — login of a Tailscale endpoint with a new auth key without a box restart;
- `SetImpair`, `ScheduleImpair`, `GetImpairStatus` — runtime control of the `impair` test
  outbound, see [lx-impair.md](lx-impair.md#runtime-control);
- `ClearDNSCache` — clears the DNS cache of the running core; FakeIP is left alone.

Against a binary built without the tag they return `codes.Unimplemented`. The
generated client stubs still contain the methods: the gate is server-side, so
this is a runtime failure, not a compile error. A client that depends on the DNS
plane should probe once at startup (`GetRules` is the cheapest) and degrade
explicitly rather than surfacing `Unimplemented` per call.

Everything else in this document — `SubscribeConnections`, `SubscribeStatus`,
`CloseConnection`, `GetStartedAt` — is ungated and present in every build.

## Rules that apply to every stream

**`interval` is nanoseconds.** `SubscribeStatusRequest.interval` and
`SubscribeConnectionsRequest.interval` are a `time.Duration` count, following the
sing-box/libbox convention. Values below the 200 ms floor are clamped to it, a
positive one with a warning in the log; `0` gives 200 ms silently (`minSubscribeInterval` /
`clampSubscribeInterval` in [daemon/started_service.go](../daemon/started_service.go)).

> ⚠️ A client that sends `1000` meaning milliseconds gets 200 ms, not the 1 s it
> intended. Without the clamp the server read that value as 1 µs and the ticker
> burned a full CPU core: this happened with the launcher, and the clamp was added
> in `fca1d367e`. Send `int64(time.Second)`, never a bare number.

**Streams wait for the core.** Handlers call `waitForStarted` before doing
anything: subscribing while the core is starting blocks rather than failing. A
client may open its streams immediately after connecting. When the core is stopped,
the call returns at once with `Unknown` and the text `invalid argument`. When the
start failed, before the call or while it waited, it returns the error of the core
with `FailedPrecondition`, `SubscribeConnections` with `Unknown`. `SubscribeGroups`
and `SubscribeOutbounds` stay open across a stop or a restart and send an empty list
while no core runs. `SubscribeStatus`, `SubscribeLog` and `SubscribeServiceStatus` do
not wait and work without a core.

**No core, no connection tracking.** If the instance has no `trafficManager`,
`SubscribeConnections` returns `Unimplemented`. Only the context distinguishes this
from the build-tag case. Do not treat `Unimplemented` as "wrong binary" without
checking whether the core is running at all.

**Stream break means your state is stale.** On a `Recv` error or the end of the
stream (`EOF`: the core stopped or is restarting), every connection you remember is
unconfirmed, so drop the table. Holding it shows long-dead
connections as live.

## Connection plane

### `SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`

**This is a delta protocol, not a repeated snapshot.** Each `ConnectionEvents`
carries what changed, not the current list of connections. Treating it as the list
is the most common mistake.

```
SubscribeConnectionsRequest { int64 interval; bool includeRefused; }
ConnectionEvents { repeated ConnectionEvent events; bool reset; bool refusedIncluded; }
ConnectionEvent  { ConnectionEventType type; string id; Connection connection;
                   int64 uplinkDelta; int64 downlinkDelta; int64 closedAt; }
```

| `ConnectionEvent` field | Type | Meaning |
|---|---|---|
| `type` | enum | `CONNECTION_EVENT_NEW` (0) \| `CONNECTION_EVENT_UPDATE` (1) \| `CONNECTION_EVENT_CLOSED` (2); **lx**: `CONNECTION_EVENT_REFUSED` (100) \| `CONNECTION_EVENT_REFUSED_REMOVED` (101), [refusals](#refused-connections-and-dns-queries) |
| `id` | string | connection UUID — the key you index by, present on every event; `refused-<N>` for a refusal |
| `connection` | `Connection` | full object on `NEW`, always `nil` on `UPDATE`, may be `nil` on `CLOSED` ([when](#populated-fields-depend-on-the-event-type)) |
| `uplinkDelta` / `downlinkDelta` | int64 | bytes since the last tick (not a rate), on `UPDATE` and on a [repeated `NEW`](#populated-fields-depend-on-the-event-type) |
| `closedAt` | int64 | Unix milliseconds, only on `CLOSED` |
| `ConnectionEvents.reset` | bool | this frame replaces your whole table |
| `ConnectionEvents.refusedIncluded` | bool | **lx**: in the first frame — the core serves refusals to this stream |

**The first frame carries `reset = true`** and contains the full current state as
a batch of `NEW` events: every active connection, plus recently closed ones
(already carrying `closedAt`). Clear your table before applying the events of that
frame. Later frames of the same stream carry no `reset`. When the core stops or
restarts (an `apply`, a Start/Stop), the stream ends; subscribe again, and the first
frame of the new stream carries `reset` and the state of the new core.

Subsequent frames arrive on two schedules. When the core opens or closes a
connection, a frame goes out immediately; these events are drained in a batch, so
one frame may hold many of them. Traffic deltas arrive on the interval tick.

### Populated fields depend on the event type

| Event type | `connection` | `uplinkDelta` / `downlinkDelta` | `closedAt` |
|---|---|---|---|
| `NEW` | full object | — | — |
| `NEW` for a known `id` | full object, replaces the entry | the delta since the last tick, already in the totals of the object | — |
| `UPDATE` | always `nil` | the delta since the last tick | — |
| `CLOSED` | usually full, may be `nil` | — | set |

**`UPDATE` never carries the connection object.** It holds only `id` and the two
deltas. A client that reads `ev.GetConnection()` and skips the event when it is
`nil` will show connections that never accumulate any traffic. The client must
maintain traffic counters itself, adding deltas onto the totals from the `NEW`
event.

**A `NEW` may repeat for a known `id`.** A `balancer` group picks the node after the
connection has been announced, so the core announces the connection again with the
node it really uses. The object replaces the entry as a whole, totals included, and
stands in for the `UPDATE` of that tick: do not add its `uplinkDelta` /
`downlinkDelta` to the totals you took from the object.

**`CLOSED` may have a `nil` connection** when the metadata is no longer
retrievable. `id` and `closedAt` are always present, so key your removal on `id`,
never on the embedded object.

**Connections can close without a close event reaching you.** A connection may
disappear from the active set between ticks without producing a subscription
event. The server then synthesizes a `CLOSED` on the next tick. Its `closedAt` is
the current moment, not the real close time. `connection` is filled only if the
connection was still in the closed-connections ring. Treat `closedAt` as
approximate.

**A zero-delta `UPDATE` is meaningful.** It marks a connection that was
transferring and has stopped. On that edge a client drops the row's rate to zero
instead of leaving the last non-zero value on screen forever. Idle connections
that never moved produce no events at all.

**A delta is never negative.** When a counter turns out lower than on the last
tick, the server takes the new value as the base and sends a zero `UPDATE`. An `id`
is a UUID made for one connection and is not reused.

### `Connection`

| Field | Type | Meaning |
|---|---|---|
| `id` | string | UUID; the key for `CloseConnection` and for your own table |
| `inbound`, `inboundType` | string | which inbound accepted it |
| `network` | string | `tcp` / `udp`; for a refusal also `icmp` / `dns` |
| `ipVersion` | int32 | 4 or 6; `0` when the destination is a hostname |
| `source`, `destination` | string | `host:port`; destination may be an IP or a hostname |
| `domain` | string | the sniffed domain; empty when sniffing did not fire |
| `protocol` | string | sniffed application protocol (`http`, `tls`, `quic`, …) |
| `user` | string | inbound auth user, when the inbound has auth |
| `createdAt`, `closedAt` | int64 | Unix milliseconds; `closedAt` zero while open |
| `uplink`, `downlink` | int64 | bytes since the last tick, filled only in a repeated `NEW`, `0` otherwise; compute the rate from the event deltas |
| `uplinkTotal`, `downlinkTotal` | int64 | bytes accumulated by this connection |
| `rule` | string | the matched rule, rendered as a string; `GetRules` gives the structure |
| `outbound`, `outboundType` | string | the final outbound |
| `chainList` | repeated string | the outbound chain, final → outward |
| `detourList` | repeated string | **lx**: the final outbound's transport detour tail |
| `processInfo` | `ProcessInfo` | `processId` (uint32), `userId` (int32), `userName`, `processPath`, `packageNames` (repeated) |
| `fromOutbound` | string | set when the connection originated from an outbound itself |
| `refused` | `ConnectionRefusal` | **lx**: set only on a [refusal](#refused-connections-and-dns-queries) |

**`chainList` omits the detour by design**, hence `detourList`, which the fork
adds. Order is final outbound → outward. Empty for outbounds without a detour. A
profiler that shows the full path needs both lists, concatenated.

**`domain` versus `destination`.** A client that wants to know the host should
prefer `domain` and fall back to the host part of `destination`. The launcher does
this in `ProtoConnToClash` (`singbox-launcher/internal/traffic/grpc_tracker.go`).

**Connections of a tunnel peer to the device itself** are in the list too: the
inbound is the endpoint, `source` is the peer's address, the outbound is `direct`,
also when no rule matched
([rules for connections from tunnel peers](../SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.md)).

### Refused connections and DNS queries

**lx**, a build with `with_lx_command`. Connections and queries that a `reject` or
`drop` rule refused never become connections, so the plain stream does not have
them. A client that sets `includeRefused` (field 100) gets them in the same stream
([refused connections](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.md)); without the
flag nothing changes for it.

- `CONNECTION_EVENT_REFUSED` — a refusal recorded or repeated. `connection` replaces
  the entry with the same `id`.
- `CONNECTION_EVENT_REFUSED_REMOVED` — the core dropped the entry to make room; only
  `id` is set.
- The first frame carries every recorded refusal, the changes come on the tick, at
  most once a second. The core keeps 1000 refusals, apart from the closed connections.
- `ConnectionEvents.refusedIncluded` is `false` when the core does not serve them (an
  older core or a build without the tag).

Repeated refusals of one kind add up in one entry. In its `connection` the outbound is
empty, `createdAt` and `closedAt` are the first and the last refusal, `network` may be
`icmp` or `dns`. `CloseConnection` does not apply to it. A connection that a rule sent
to a `block` outbound, or whose dial failed, is an ordinary connection. `ConnectionRefusal`:

| Field | Type | Meaning |
|---|---|---|
| `ruleIndex` | uint32 | position of the rule in `route.rules`; for `network` = `dns` — in `dns.rules` |
| `method` | string | `reject` / `drop` |
| `count` | int64 | how many refusals the entry holds |
| `firstAt`, `lastAt` | int64 | the first and the last refusal, Unix ms |
| `queryType` | uint32 | DNS type code, only for `network` = `dns` |

### Closing connections

- `CloseConnection(CloseConnectionRequest{id})` — one connection, by UUID.
- `CloseAllConnections(Empty)` — all of them.

## DNS plane

### `SubscribeDNSQueries(SubscribeDNSQueriesRequest) → stream DnsQueryEvent`

**A remote client does not need the core's text log for DNS.** This stream is the
structured equivalent, and it carries attribution the log does not have. On a
remote machine the log file is on someone else's filesystem and Clash API
`/connections` is not exposed.

The request has a single field: `includeAnswers` (bool). Set it `true` to receive
the response records in `answers`.

| Field | Type | Meaning |
|---|---|---|
| `domain` | string | the queried name |
| `queryType` | uint32 | DNS type code of the question (1 = A, 28 = AAAA, 65 = HTTPS, …) |
| `rcode` | int32 | response code; `-1` when there was no response at all |
| `ttl` | uint32 | answer TTL, seconds |
| `source` | string | resolver verb: `exchanged` / `cached` / `optimistic` / `refreshed` / `failed` |
| `failed` | bool | true on timeout / SERVFAIL / rejected — failures are first-class |
| `error` | string | the failure detail, when `failed` |
| `answers` | repeated `DnsAnswer` | `{name, type (uint32), rdata, ttl (uint32)}` in wire order; only when `includeAnswers` |
| `dnsServer` | string | which transport (DNS server tag) resolved it |
| `dnsServerType` | string | that server's type |
| `outbound` | repeated string | the `detour` of that server, for a group followed by its current node; empty on cached/optimistic and for a server without a `detour` |
| `processInfo` | `ProcessInfo` | app attribution — package / uid |
| `dnsGroupPath` | repeated string | group nesting, inside-out; empty = no group involved |
| `attempts` | repeated `DnsGroupAttempt` | probe chronology at answer time: `{server, serverType, outcome, rttMs (uint32)}` |
| `fanned` | bool | a fan-out (rescue / election / parallel) was involved |
| `survival` | bool | answer came from the least-dirty server when none was clean |

`DnsGroupAttempt.outcome` vocabulary: `answered` \| `timeout` \| `network_error` \|
`servfail`. `answered` includes NXDOMAIN and empty answers: they are valid
responses, not failures.

**CNAME chains come from `answers`.** The response records arrive in wire order:
CNAME hops first, then the A/AAAA records. Walk them in order to reconstruct the
chain. There is no separate CNAME field and none is needed. The launcher does this
in `core/services/lxd_remote_transport.go` (see `dnsTypeCNAME`).

**Empty `outbound` is state, not a bug.** Either the answer was cached or
optimistic and the query never left the device, or the DNS server has no
`detour`; `source` tells which. Likewise, an empty `dnsGroupPath`
means the query did not go through a DNS group. Check the SPEC semantics before
suspecting the core.

**`attempts` is a snapshot, not the whole truth.** It deliberately omits fan-out
stragglers that resolved after the answer was returned. `GetDNSGroups` gives the
full picture.

## Supporting RPCs

| RPC | Use |
|---|---|
| `SubscribeStatus(interval) → stream Status` | memory, goroutines, `connectionsIn`/`connectionsOut`, traffic since the last frame and totals — the header line of a profiler |
| `GetStartedAt → StartedAt` | core start time, for uptime |
| `GetRules → RuleList` | **lx**: structured rules with match counters — resolves `Connection.rule` |
| `GetGroups → Groups` / `SubscribeGroups` | **lx** (`GetGroups`) / upstream (stream) — the group list: at most 10 nodes per group, no check state, penalties or settings |
| `GetGroup(tag) → Group` | **lx**: one group in full — every node with its penalties, the check state, the settings; an empty tag is `InvalidArgument`, an unknown one `NotFound` |
| `GetOutbounds → OutboundList` | **lx**: outbound tags, to resolve chain entries; WG/AWG state (`endpointState`); Tailscale `up`/`disabled`/`down`/`failed` |
| `SubscribeOutbounds → stream OutboundList` | upstream: the same list as a stream, without the lx states |
| `GetWireGuardStatus(tag) → WireGuardEndpointStatus` | **lx**: one WG/AWG endpoint — device state and per-peer last handshake, address, transfer |
| `GetTailscaleStatus(endpointTag) → TailscaleEndpointStatus` | **lx**: one Tailscale endpoint, a fresh snapshot: per-peer path (direct / peer relay / DERP), handshake, backend health |
| `SubscribeTaildropInbox(endpointTag) → stream TaildropInbox` | upstream; **lx**: a received file carries `senderID`, the sender's stable node ID, empty for files that were on disk before the core restarted |
| `GetPool(GetPoolRequest) → PoolList` | **lx**: rotation and self-heal state of a balanced urltest group |
| `GetDNSGroups → DnsGroupList` | **lx**: full DNS group state |
| `GetRunningConfig → RunningConfig` | **lx**: the config the core is running |
| `GetEffectiveConfig → RunningConfig` | **lx**: the same config after the lx pre-pass — chain hops, rewritten `detour`, aligned MTU, `lx.detour` expanded |
| `GetOutboundConfig(tag) → OutboundConfig` | **lx**: one node as JSON `{tag, original, effective, changes}`; an unknown tag is `NotFound` |
| `URLTestOutbound → delay` | **lx**: probe a single node; the result does not go into the core's delay record |
| `GetURLViaOutbound → body` | **lx**: probe returning the response body, headers and redirects — which exit IP this node gives |
| `StartConnectionTest(ConnectionTestRequest) → stream ConnectionTestProgress` | **lx**: walks the path of a connection stage by stage — DNS, rule, group, node, tunnel, HTTP — through the router or through one node, and names the stage that failed |
| `StartSTUNTest(server, outboundTag) → stream STUNTestProgress` | upstream: external address and NAT type; **lx**: with an empty `outboundTag` the test goes through the router and streams its stages |
| `StartNetworkQualityTest → stream NetworkQualityTestProgress` | upstream: speed, idle latency and RPM; **lx**: with an empty `outboundTag` it follows the routing rules ([lx-observability.md](lx-observability.md)) |
| `GetChainStatus(tag) → ChainState` | **lx**: state of one `chain` outbound — per position the resolved node, `transparent`, `disabled`, errors; dial and error counters |
| `SubscribeLog → stream Log` | the core's log, not the daemon's; the daemon's log is served by the admin REST ([lxd-daemon.md](lxd-daemon.md)); **lx**: each line comes as separate values, see `Log.Message` below |
| `GetDefaultLogLevel` / `ClearLogs` | upstream: the level set in the config / clears the lines the core keeps for new subscribers |

`Status.trafficAvailable` distinguishes "zero traffic" from "traffic accounting
not available". When it is false, do not render zeros.

### Message field reference

The response shapes of the supporting RPCs.

**`Log`** (`SubscribeLog`): `messages` (repeated `Log.Message`), `reset` (bool: drop the
lines shown so far) and `defaultLevel` (the level set in the config, filled in the first
frame, with `reset` and when the level changes).

**`Log.Message`** (`SubscribeLog`) — one line of the log as separate values
([a log line as an object](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md#how-to-connect),
with code samples):

| Field | Type | Meaning |
|---|---|---|
| `level` | enum | the level |
| `message` | string | the text alone, no colors and no prefixes |
| `timeUnixMilli` | int64 | when the line was logged, ms |
| `tag` | string | the part of the core that logged it (`dns`, `outbound/vless[proxy-1]`); may be empty |
| `connectionID` | uint32 | the number of the connection; 0 = the line belongs to none |
| `connectionStartUnixMilli` | int64 | when that connection began, ms; 0 without one |
| `sinceStartMilli` | int64 | from the start of the core to the line, ms; 0 for a line that did not come through the core's log |

An older core fills only `level` and `message`, and `message` is then the whole
line with terminal color codes: `timeUnixMilli` is 0, show the line as one string.
On the line 1.14 the fields come only to a request with `structured` = 100; 1.15
ignores the flag.

**`Status`** (`SubscribeStatus`) — the profiler header line:

| Field | Type | Meaning |
|---|---|---|
| `memory` | uint64 | resident bytes of the core process |
| `memoryRuntime` | uint64 | **lx**: the part of it the Go runtime holds |
| `goroutines` | int32 | live goroutine count |
| `connectionsIn` / `connectionsOut` | int32 | active inbound / outbound connections |
| `trafficAvailable` | bool | false = accounting off; do not render the byte fields as zero |
| `uplink` / `downlink` | int64 | bytes since the last frame; a rate in bytes/s only at an interval of 1 s. Negative in the frame after the core stopped or restarted, since the totals start from zero: show `0` |
| `uplinkTotal` / `downlinkTotal` | int64 | bytes since core start |

**`ServiceStatus`** (`SubscribeServiceStatus`): `status` enum
`IDLE|STARTING|STARTED|STOPPING|FATAL`, plus `errorMessage` (set on `FATAL`).
**`Version`** (`GetVersion`): `version` (string), `apiVersion` (int32).
**`StartedAt`** (`GetStartedAt`): `startedAt` (int64, Unix ms).

**`Group`** / **`GroupItem`** (`GetGroups` / `SubscribeGroups` / `GetGroup`):

`GetGroups` and every `SubscribeGroups` frame carry the list: per group at most 10
nodes (`selected` first, then `selected_udp` if it differs, then the rest in config
order), `items_total` and `pool_size`. The fields marked *GetGroup only* are empty
there. `GetGroup(tag)` returns the same `Group` with every node in config order and
all fields; a client polls it while the group's properties are open. The limit
applies to selectors too. Since `v1.14.8-lx.51`.

| Field | Type | Meaning |
|---|---|---|
| `Group.tag`, `Group.type` | string | group tag and kind (`selector` / `urltest`) |
| `Group.selectable` | bool | whether `SelectOutbound` applies |
| `Group.selected` | string | current node; for `balancer` only a hint, read rotation from `GetPool` |
| `Group.isExpand` | bool | UI expand state |
| `Group.mode` | string | **lx**: `fastest` / `balancer` / `failover`; empty for non-urltest groups |
| `Group.selected_udp` | string | **lx** (`with_lx_command`): the node for UDP; set only in `fastest` and only when it differs from `selected` |
| `Group.tolerance` | int32 | **lx** (`with_lx_command`), *GetGroup only*: the switch threshold in ms; `0` outside `fastest` and when the group holds its node |
| `Group.hold` | bool | **lx** (`with_lx_command`), *GetGroup only*: the group holds its node (`fastest` with `tolerance: false`) |
| `Group.interval_seconds` | int64 | **lx** (`with_lx_command`), *GetGroup only*: the check period; penalties halve over the same period |
| `Group.check_running` | bool | **lx** (`with_lx_command`), *GetGroup only*: a check of the group is running now |
| `Group.check_forced` | bool | **lx** (`with_lx_command`), *GetGroup only*: the running check is a forced one |
| `Group.check_urgent` | bool | **lx** (`with_lx_command`), *GetGroup only*: the running check has made an urgent switch away from a node without a delay record |
| `Group.last_check_time` | int64 | **lx** (`with_lx_command`), *GetGroup only*: the end of the last check, Unix seconds; `0` — none yet. In `fastest` — of a check of every node; in the hold — of that check or of the scheduled check of the held nodes, whichever ended later (since `lx.52`; before, of a check of every node only); in `failover` and the balancer — of their scheduled or forced check (since `v1.14.8-lx.51`; before, forced only) |
| `Group.items` | repeated `GroupItem` | member nodes; in the list at most 10 |
| `Group.items_total` | int32 | **lx** (`with_lx_command`): how many nodes the group has |
| `Group.pool_size` | int32 | **lx** (`with_lx_command`): `balancer` — how many nodes are in the rotation pool now (its composition is `GetPool`); `0` in the other modes |
| `GroupItem.tag`, `GroupItem.type` | string | node tag and type |
| `GroupItem.urlTestTime` | int64 | the last probe, Unix seconds |
| `GroupItem.urlTestDelay` | int32 | last probe delay in ms; `0` = dead / not measured |
| `GroupItem.penalties` | int32 | **lx** (`with_lx_command`), *GetGroup only*: the node's penalties in this group, halving already applied; `0` outside `fastest`. From `3` the node is bad and ranks below the good ones ([lx-urltest.md §2](lx-urltest.md#connection-errors-and-penalties)) |
| `GroupItem.endpointState` | string | **lx** (`with_lx_command`), `GetOutbounds` only: WG/AWG — `never_built` / `building` / `up` / `asleep` / `torn_down` / `down` / `disabled`; Tailscale — `up` / `down` / `disabled` / `failed`; empty for the other types, `masque-client` included |
| `GroupItem.idleSinceSeconds` | int64 | **lx** (`with_lx_command`), `GetOutbounds` only: seconds since the last dial through the endpoint |

**`Rule`** (`GetRules` → `RuleList.rules`) — **lx**:

| Field | Type | Meaning |
|---|---|---|
| `type` | string | `default` / `logical`; `final` for the last entry of each list |
| `payload` | string | the conditions as text; for `final` — the outbound or DNS server tag |
| `action` | string | the action as text |
| `isDNS` | bool | `true` — a rule of `dns.rules`, `false` — of `route.rules` |
| `index` | int32 | position in that list; for `final` — the number of rules |
| `matchCount` | uint64 | matches since the core started |
| `upload` / `download` | int64 | bytes of the connections the rule chose the route for; `0` for DNS |

**`WireGuardEndpointStatus`** (`GetWireGuardStatus`) — **lx**: `endpointTag`,
`endpointState`, `idleSinceSeconds` (as in `GroupItem`) and `peers`. The call neither
builds nor wakes the device. An unknown tag is `NotFound`, an endpoint of another type
`InvalidArgument`. `PeerStatus`:

| Field | Type | Meaning |
|---|---|---|
| `publicKey` | string | the peer's key |
| `endpoint` | string | the address packets to the peer go to now |
| `lastHandshakeUnix` | int64 | the handshake of the current session, Unix seconds; `0` — none |
| `rxBytes` / `txBytes` | int64 | bytes since the device was built |
| `sessionRxBytes` / `sessionTxBytes` | int64 | bytes of the current session |

**`TailscaleEndpointStatus`** (`GetTailscaleStatus`, `SubscribeTailscaleStatus`) — the
fork adds `health` (warnings of the backend) and, per `TailscalePeer`, `path` (direct /
peer relay / DERP / none), `endpoint`, `peerRelay`, `derpRegionCode` and
`lastHandshake` (Unix seconds).

**`PoolSlot`** (`GetPool` → `PoolList.slots`) — **lx**:

| Field | Type | Meaning |
|---|---|---|
| `slot` | uint32 | fixed slot index in the rotation |
| `tag` | string | the node currently in that slot |
| `delay` | uint32 | last test result in ms; `0` = dead / not measured (the server clamps a live node to ≥ 1) |
| `quarantined` | bool | the node is out of rotation for failing more than its neighbours, until the next scheduled or manual check or a network change |
| `connections`, `confirmedFailures` | uint32 | counters of the slot since the node took it; both are halved when `connections` reaches 256 |

`PoolList` also carries the state of the whole group: `shiftedKeys` (uint32, keys moved
off their own slot), `markedKeys` (uint32, keys marked as an address problem), `frozen`
(bool, the self-heal draws no conclusions after a wake or a network change) and
`frozenSeconds` (uint32, how long that lasts).

A non-`balancer` group returns an empty `slots` list: "no pool here", not an
error.

**`DnsGroupState`** / **`DnsGroupMember`** (`GetDNSGroups`) — **lx**:

| Field | Type | Meaning |
|---|---|---|
| `DnsGroupState.tag`, `.mode`, `.current` | string | group tag, mode, sticky target |
| `DnsGroupMember.tag`, `.serverType` | string | member tag and server type |
| `DnsGroupMember.clean` | bool | zero live errors |
| `DnsGroupMember.liveErrors` | uint32 | current live error count |
| `DnsGroupMember.lastErrorAgeMs` | int64 | age of the newest live error; `-1` = none |
| `DnsGroupMember.liveWins` | uint32 | live win records (fastest mode) |
| `DnsGroupMember.current` | bool | is this the group's sticky target |
| `DnsGroupMember.lastRttMs` | uint32 | last successful probe; `0` = never measured |

**`URLTestOutbound`** (**lx**) — request `{outboundTag, link, timeout}`, where the tag names
an outbound or an endpoint; response
`{delay (uint32, ms), error}`. `timeout` is in milliseconds; `0` = no extra
deadline (bounded only by the call). On failure `delay` is unset and `error` is
populated. The probe neither writes nor erases the core's delay record: the delay comes only in
this reply, it does not show up in `SubscribeGroups` or `SubscribeOutbounds`, and a failed probe
does not change any node's liveness for the groups.

Both `URLTestOutbound` and `GetURLViaOutbound` verify TLS as the core does: with the
roots of the `certificate` section of the config and the time of the core.

**`GetURLViaOutbound`** (**lx**) — a diagnostic HTTP probe through one node. It
returns the response body and answers which exit IP, geo or warp state this node
gives:

| Request field | Type | Meaning |
|---|---|---|
| `outboundTag` | string | the node to probe through |
| `link` | string | URL to fetch |
| `timeout` | uint32 | ms; `0` = no extra deadline |
| `maxBytes` | uint32 | body cap; `0` → 256 KiB default, hard ceiling 1 MiB |
| `headers` | repeated `{key, value}` | extra request headers |

| Response field | Type | Meaning |
|---|---|---|
| `httpStatus` | uint32 | HTTP status code |
| `body` | bytes | response body; bytes rather than string, because an arbitrary endpoint is not guaranteed to return valid UTF-8 |
| `truncated` | bool | body hit `maxBytes` and was cut |
| `contentType` | string | response `Content-Type` |
| `remoteAddr` | string | the address the final request was sent to, as the node dialed it; empty when the node does not report it. The exit IP is in the body the service returns, not here |
| `elapsedMs` | uint32 | the whole exchange, redirects and body included |
| `responseHeaders` | repeated `{key, value}` | headers of the final response |
| `headersTruncated` | bool | the headers did not fit the shared 16 KiB limit; those of the redirects are dropped first |
| `redirects` | repeated `GetURLRedirect` | the redirects followed, in order, at most 10: `{link, httpStatus, location, remoteAddr, responseHeaders}` |
| `error` | string | set when the fetch never completed (unknown tag, dial/TLS failure, timeout) |

An HTTP status other than 2xx is a result, not an `error`.

**`StartConnectionTest`** (**lx**) — a connection test by stages
([connection test](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)):

| Request field | Type | Meaning |
|---|---|---|
| `link` | string | http or https URL |
| `outboundTag` | string | empty — through the router; a tag — directly through that node or endpoint |
| `source` | `ConnectionTestSource` | on whose behalf the test runs, for the rules: `inbound`, `packageName`, `uid`, `processPath`, `sourceIP`, `sourceMAC`, `authUser` |
| `appDNS` | bool | first issue the DNS queries the app would issue |
| `connectIP` | string | connect to this address instead of the DNS answer |
| `fresh` | bool | `true` — no caches and no live connections |
| `depth` | enum | `DEPTH_HTTP` (0, the full path) \| `DEPTH_DNS` \| `DEPTH_ROUTE` \| `DEPTH_CONNECT` |
| `network` | string | `tcp` (default) / `udp` |
| `timeout` | uint32 | ms; `0` → 15000, ceiling 60000 |
| `maxBytes`, `headers` | uint32, repeated `{key, value}` | as in `GetURLViaOutbound` |

Each `ConnectionTestProgress` carries either `stage` (a new stage, or the end of one
with the same `id`) or `result`, the last message of the stream: `rootCause` is the `id`
of the stage that broke the path (`0` — the path was completed), `findings` are the
conclusions, the rest is the HTTP response as in `GetURLViaOutbound`.

**`RunningConfig`** (`GetRunningConfig`, **lx**): a single `content` field
(string) — the canonical serialization of the options the core built from
(post-override). It is not byte-identical to the profile text the client sent:
field order, `omitempty` and `[]`→`null` differ. Compare semantically, not
textually. `GetEffectiveConfig` returns the same message with the config after
the lx pre-pass, in the same canonical form.

**`OutboundConfig`** (`GetOutboundConfig`, **lx**): a single `content` field
(string), a JSON object `{tag, original, effective, changes}`. `original` is the
node as in `GetRunningConfig`, `effective` as in `GetEffectiveConfig`; a chain hop
has only `effective`. `changes` is a list of `{field, from, to, by}` in the order
they were made, and applied to `original` it gives `effective`; the fields are in
[lx-observability.md](lx-observability.md).

## observability-api-lx

What the fork does to this plane relative to upstream sing-box.

### Added

Sixteen RPCs behind `with_lx_command`, all absent upstream:

| RPC | Why |
|---|---|
| `SubscribeDNSQueries` | structured DNS stream; failures first-class; replaces log parsing |
| `GetRules` | rule table, to resolve `Connection.rule` |
| `GetGroups`, `GetOutbounds` | one-shot reads where upstream offers only streams |
| `GetGroup` | one group in full, for its properties: what the list leaves out |
| `GetWireGuardStatus`, `GetTailscaleStatus` | per-endpoint status on demand; `GetOutbounds` stays a plain node list |
| `GetPool` | rotation state of a balanced urltest group |
| `GetDNSGroups` | DNS group state |
| `GetRunningConfig` | the config in effect |
| `GetEffectiveConfig`, `GetOutboundConfig` | the config as built after the lx pre-pass, and what changed in each node |
| `URLTestOutbound` | probe one node, get a delay |
| `GetURLViaOutbound` | probe one node, get the response body |
| `StartConnectionTest` | the path of a connection stage by stage, with the stage that failed |
| `GetChainStatus` | state of one `chain` outbound by tag |

### Extended

Upstream messages the fork adds fields to. These fields are plain proto additions:
upstream clients ignore them, fork clients get more.

| Message | Field | Why |
|---|---|---|
| `Connection` | `detourList` | the transport detour tail, which `chainList` omits by design |
| `SubscribeConnectionsRequest`, `ConnectionEvents`, `Connection` | `includeRefused`, `refusedIncluded`, `refused` | refused connections and DNS queries, on request; a build with `with_lx_command` |
| `Status` | `memoryRuntime` | how much of the process memory the Go runtime holds |
| `Log.Message` | `timeUnixMilli`, `tag`, `connectionID`, `connectionStartUnixMilli`, `sinceStartMilli` | a log line as separate values |
| `Group` | `mode` | `fastest` / `balancer` / `failover`; empty for non-urltest groups, so it also tells whether the group is balanced without calling the gated `GetPool` |
| `Group` | `selected_udp` | the UDP node of a `fastest` group when it differs from `selected`; empty otherwise and outside `fastest`; a build with `with_lx_command` |
| `Group` | `tolerance`, `hold`, `interval_seconds` | the group settings a UI needs to explain a selection: the threshold, the hold, the check period; a build with `with_lx_command` |
| `Group` | `check_running`, `check_forced`, `check_urgent`, `last_check_time` | the state of the group's check: whether one is running, whether it is forced, whether it has made an urgent switch, when the last check ended; a build with `with_lx_command`. Since `v1.14.8-lx.51` only in `GetGroup` |
| `Group` | `items_total`, `pool_size` | how many nodes the group has, since the list carries at most 10; the size of a balancer's rotation pool; a build with `with_lx_command` |
| `GroupItem` | `penalties` | the penalties of a node in a `fastest` group, with halving applied; `0` outside `fastest`; a build with `with_lx_command`. Since `v1.14.8-lx.51` only in `GetGroup` |

| `GroupItem` | `endpointState`, `idleSinceSeconds` | the state of a WG/AWG or Tailscale endpoint in `GetOutbounds`; a build with `with_lx_command` |
| `TailscaleEndpointStatus`, `TailscalePeer` | `health`; `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake` | warnings of the backend and the path to each peer |
| `TaildropFile` | `senderID` | who sent the file |
| `STUNTestProgress` | `stage`, `routed`, `rootCause`, `stagesTruncated` | the stages of a STUN test through the router; a build with `with_lx_command` |

### Changed

Same wire contract, different behaviour.

| What | Change |
|---|---|
| `interval` of `SubscribeStatus` and `SubscribeConnections` | clamped to a 200 ms floor, a positive value with a warning naming the unit. Upstream honoured whatever it was given, which let a client spin the CPU (`fca1d367e`) |
| `SubscribeLog` | `message` is the text alone; upstream sends the formatted line with color codes |
| `Group.selected` | for `mode: balancer` there is no single current node. The field carries the last node the balancer happened to pick; treat it as a hint and read rotation state from `GetPool` |
| `GetGroups` / `SubscribeGroups` | since `v1.14.8-lx.51` at most 10 nodes per group, selected first; `tolerance`, `hold`, `interval_seconds`, the check state and the penalties are left empty and read from `GetGroup`. In a build with `with_lx_command` only: without it there is no `GetGroup` and the list stays full. Groups without nodes are listed too; upstream skips them |

## A remote machine is profiled over gRPC only

A remote lxd machine exposes only this gRPC plane. Its Clash API is not reachable
and its `sing-box.log` is on a filesystem you do not have access to. The calls
below replace both.

```
once at startup:
  GetRules            → rule table for resolving Connection.rule
  GetOutbounds        → tag table for resolving chains
  GetStartedAt        → uptime baseline

streams, held open:
  SubscribeConnections{interval: int64(time.Second)}   → the connection table
  SubscribeDNSQueries{includeAnswers: true}            → DNS + CNAME chains
  SubscribeStatus{interval: int64(time.Second)}        → totals, goroutines, memory

on demand:
  CloseConnection{id}                                  → kill one connection
  GetURLViaOutbound{outboundTag, link}                 → what does this node see
```

Four client-side invariants; breaking each of them has already caused bugs:

1. Keep a table keyed by connection `id`. `NEW` inserts or replaces, `UPDATE` adds deltas to
   the running totals (the event has no connection object), `CLOSED` removes.
2. On `reset`, on any stream error and on the end of the stream, clear the table.
3. Distinguish "no data yet" from "no connections". An empty table before the
   first frame does not mean an empty machine. Rendering it as zero makes a graph
   drop to zero on every reconnect. The launcher tracks this with a `live` flag in
   `ConnTracker`.
4. Send intervals as `int64(time.Second)`, not `1000`.

A working client of this shape lives in the launcher:
`internal/traffic/grpc_tracker.go` (the table),
`core/services/lxd_remote_transport.go` (the remote stream and DNS decoding).

## Sources

- [`daemon/started_service.proto`](../daemon/started_service.proto) — the contract
- [`daemon/started_service.go`](../daemon/started_service.go) — delta construction:
  `SubscribeConnections`, `applyConnectionEvent`, `buildTrafficUpdates`
- [lxd-daemon.md](lxd-daemon.md) — transport, mTLS, admin REST
- [lxd observability plane](../SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md) — profiling the
  daemon process itself (REST, not gRPC)
