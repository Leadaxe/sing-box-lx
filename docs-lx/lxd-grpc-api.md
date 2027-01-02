# lxd gRPC API — observability for client tooling

> 🌐 Русская версия: **[lxd-grpc-api.ru.md](lxd-grpc-api.ru.md)**.

How a client (the launcher, a profiler, any diagnostic tool) reads live state out
of a `sing-box lxd` daemon over gRPC. The proto is the contract; when it and this
document disagree, [`daemon/started_service.proto`](../daemon/started_service.proto)
wins. This document covers what the proto does not: delta semantics, which fields
are populated in which event, and what a client gets when the core restarts.

The daemon serves `StartedService`, gRPC health and server reflection, so
`grpcurl` works without the proto file. With `tls: true` the client is identified
by its certificate and sends no secret; without TLS the secret goes into the
metadata as `authorization: Bearer <secret>`. How to get a certificate, and the
admin REST — [lxd-daemon.md](lxd-daemon.md). The whole area —
[observability feature](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md). The same calls
from a terminal are the `sing-box api` commands: [lx-cli.md](lx-cli.md).

> ⚠️ The proto file lives in `daemon/`, not in `lxd/`. The daemon serves the
> same `StartedService` the Android line speaks. Anything added for mobile
> observability therefore reaches the server too, and vice versa.

## Contents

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
  - [Upstream RPCs of the core state and control](#upstream-rpcs-of-the-core-state-and-control)
  - [Message field reference](#message-field-reference)
- [What the fork changes in the upstream API](#what-the-fork-changes-in-the-upstream-api)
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

The fork's extensions ([list](#fork-rpcs-exist-only-in-builds-with-with_lx_command))
are implemented once in the core and reached through either carrier with the same
field semantics. The field tables below therefore describe the Android AAR just as
much as a remote lxd machine. Only the wire framing and the method-call syntax differ. Transport-specific rules are
called out where they apply. For example, without the tag libbox receives the same
`codes.Unimplemented`, but the app sees it as a plain error with text such as
`get rules: rpc error: code = Unimplemented desc = …`: there is no separate code,
and the failure can be recognised only by its text.

## This document covers observability only

`StartedService` is the data plane of the daemon: everything about the running
core (status, connections, DNS, groups, rules). The core is started, stopped and
reconfigured over the admin REST of the daemon.

> 🔀 `ManagedService` (stop, reload, system proxy) from
> [`daemon/managed_service.proto`](../daemon/managed_service.proto) is served by
> the mobile and desktop applications, not by `sing-box lxd`: the daemon answers
> it with `Unimplemented`.

This document covers the observability subset of `StartedService`. The same
service carries the RPCs of protocols, which do not observe traffic; read them in
the proto:

- Tailscale: `SubscribeTailscaleStatus`, `StartTailscalePing`,
  `SetTailscaleExitNode`, `TailscaleLogout`, `TailscaleReauthenticate`,
  `GetTailscaleCertificate`, `StartTailscaleSSHSession`;
- Taildrop: `MarkTaildropInboxRead`, `SendTaildropFiles`, `DownloadTaildropFile`,
  `DeleteTaildropFile`, `CancelTaildropReceiving`;
- OpenConnect and OpenVPN: `SubscribeOpenConnectStatus`,
  `SubmitOpenConnectAuthResponse`, `CancelOpenConnectAuthChallenge`,
  `SubscribeOpenVPNStatus`, `SubmitOpenVPNChallengeResponse`,
  `CancelOpenVPNChallenge`;
- common VPN (IKEv2, SSTP): `SubscribeVPNStatus`, `SubmitVPNAuthResponse`,
  `CancelVPNAuthChallenge`;
- USB/IP: `ProvideUSBDevices`, `SubscribeUSBIPServerStatus`;
- NetBird: `SubscribeNetBirdStatus`, `StartNetBirdPing`, `SetNetBirdExitNode`,
  `SetNetBirdNetworks`, `NetBirdLogin`, `NetBirdLogout`. They need a
  `netbird` endpoint in the config; without one the answer is `NotFound`.

REST endpoints for profiling the daemon process itself (memory, pprof, its own
log) are a separate plane on the admin port: `/admin/memory`, `/admin/stats`,
`/admin/logs`, `/admin/pprof/*`, plus host telemetry in `/admin/host`. They are
documented in [lxd-daemon.md](lxd-daemon.md).

## Fork RPCs exist only in builds with `with_lx_command`

Eighteen observability RPCs live inside an `lx:begin lx_command` … `lx:end lx_command` block and
exist only when the binary is built with `with_lx_command`:

`URLTestOutbound`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`, `SubscribeDNSQueries`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`, `GetTailscaleStatus`,
`GetMasqueStatus`, `StartConnectionTest`, `MatchRoute`.

The same block also carries control RPCs outside this document's scope:

- `SetChainPositionEnabled` — enabling and disabling positions of a `chain` at
  runtime ([CHAIN feature](../SPECS/FEATURES/015-CHAIN/FEATURE.md));
- `SetEndpointEnabled` — manual on/off of a WG/AWG or Tailscale endpoint, see
  [lx-energy.md §12](lx-energy.md#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change);
- `TailscaleLogin` — login of a Tailscale endpoint with a new auth key without a box restart;
- `SetImpair`, `ScheduleImpair`, `GetImpairStatus` — runtime control of the `impair` test
  outbound, see [lx-impair.md](lx-impair.md#runtime-control);
- `ClearDNSCache` — clears the DNS cache of the running core as Clash API `/cache/dns/flush`
  does; FakeIP is not touched.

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
> intended: the server reads the value as 1 µs and raises it to the floor. Send
> `int64(time.Second)`, never a bare number.

**Streams wait only for a core that is starting.** A subscription made while the
core is `STARTING` blocks until it is up. When the core is stopped, the call returns
at once with `Unknown` and the text `invalid argument`. When the start failed, before
the call or while it waited, the call returns the error of the core with
`FailedPrecondition`, `SubscribeConnections` with `Unknown`. `SubscribeGroups` and
`SubscribeOutbounds` stay open across a stop or a restart and send an empty list while
no core runs. `SubscribeServiceStatus`, `SubscribeStatus` and `SubscribeLog` do not
wait and work without a core: watch `SubscribeServiceStatus` and open the others on
`STARTED`.

**A restart of the core ends two streams.** An apply, a stop or a start replaces
the core instance, and `SubscribeConnections` and `SubscribeDNSQueries` of the old
one end without an error (`io.EOF`). Subscribe again after `STARTED`. The other
streams go on.

**`Unimplemented` has two causes.** One is a build without the tag. The other is a
core without connection or DNS tracking; its text is `connection tracking not
available` or `DNS query tracking not available`. Tell them apart by the text.

**Stream break means your state is stale.** On any end of `Recv`, every connection
you remember is unconfirmed, so drop the table. Holding it shows long-dead
connections as live.

## Connection plane

### `SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`

**This is a delta protocol, not a repeated snapshot.** Each `ConnectionEvents`
carries what changed, not the current list of connections.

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
| `uplinkDelta` / `downlinkDelta` | int64 | bytes since the last tick (not a rate), on `UPDATE` and on a repeated `NEW` |
| `closedAt` | int64 | Unix milliseconds, only on `CLOSED` |
| `ConnectionEvents.reset` | bool | this frame replaces your whole table |
| `ConnectionEvents.refusedIncluded` | bool | **lx**: in the first frame — the core serves refusals to this stream |

**The first frame carries `reset = true`** and contains the full current state as
a batch of `NEW` events: every active connection, plus recently closed ones
(already carrying `closedAt`, up to 1000 of them). Clear your table before applying
the events of that frame. Later frames of the same stream carry no `reset`. When the
core stops or restarts, the stream ends; subscribe again, and the first frame of the
new stream carries `reset` and the state of the new core.

Subsequent frames arrive on two schedules. When the core opens or closes a
connection, a frame goes out immediately; these events are drained in a batch, so
one frame may hold many of them. Traffic deltas arrive on the interval tick.

### Populated fields depend on the event type

| Event type | `connection` | `uplinkDelta` / `downlinkDelta` | `closedAt` |
|---|---|---|---|
| `NEW` | full object | empty; on a repeated `NEW` the delta since the last tick, already counted in the totals of the object | — |
| `UPDATE` | always `nil` | the delta since the last tick | — |
| `CLOSED` | usually full, may be `nil` | — | set |

**`UPDATE` never carries the connection object.** It holds only `id` and the two
deltas. A client that reads `ev.GetConnection()` and skips the event when it is
`nil` will show connections that never accumulate any traffic. The client must
maintain traffic counters itself, adding deltas onto the totals from the `NEW`
event.

**`NEW` may repeat for a connection you already have.** A group in `balancer` mode
picks the node after the connection has been announced. The server then sends the
connection again with the chosen node in `outbound` and `chainList`. Replace the
whole row and do not add the deltas of this event: the totals in the object
already contain them.

**`CLOSED` may have a `nil` connection** when the metadata is no longer
retrievable. `id` and `closedAt` are always present, so key your removal on `id`,
never on the embedded object.

**A close event can arrive later than the close.** If a connection disappears from
the active set without a subscription event, the server sends `CLOSED` on the next
tick. For a connection still among the last 1000 closed ones it has the real close
time and the full object. For others `closedAt` is the current moment and
`connection` is `nil`.

**A zero-delta `UPDATE` is meaningful.** It marks a connection that was
transferring and has stopped. On that edge a client drops the row's rate to zero
instead of leaving the last non-zero value on screen forever. Idle connections
that never moved produce no events at all.

**A negative delta never arrives.** When a counter drops, the server takes the new
value as the base and sends a zero `UPDATE` if the connection was transferring,
otherwise nothing. An `id` is a UUID made for one connection and is not reused.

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
| `uplink`, `downlink` | int64 | bytes since the last tick, filled only in a repeated `NEW`, otherwise `0`; compute the rate from the deltas |
| `uplinkTotal`, `downlinkTotal` | int64 | bytes accumulated by this connection |
| `rule` | string | the matched rule, rendered as a string; `GetRules` gives the structure |
| `outbound`, `outboundType` | string | the final outbound |
| `chainList` | repeated string | the final outbound first, then the groups that led to it, from the inner to the outer |
| `detourList` | repeated string | **lx**: the final outbound's transport detour tail |
| `processInfo` | `ProcessInfo` | `processId` (uint32), `userId` (int32), `userName`, `processPath`, `packageNames` (repeated) |
| `fromOutbound` | string | set when the connection originated from an outbound itself |
| `refused` | `ConnectionRefusal` | **lx**: set only on a [refusal](#refused-connections-and-dns-queries) |

**`chainList` does not contain the detour**: the fork gives it in `detourList`.
Order is final outbound → outward. Empty for outbounds without a detour. A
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
| `failed` | bool | true on timeout / SERVFAIL / rejected; a failed query arrives as an event like any other |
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
in `core/services/dns_query.go` (see `dnsTypeCNAME`).

**Empty `outbound` is state, not a bug.** Either the query never left the
device, because the answer was cached or optimistic, or the DNS server has no
`detour`; `source` tells which. Likewise, an empty `dnsGroupPath` means the query did
not go through a DNS group.

**`attempts` is a snapshot at answer time.** It omits fan-out members that
answered after the answer was returned. `GetDNSGroups` gives the
full picture.

## Supporting RPCs

| RPC | Use |
|---|---|
| `SubscribeStatus(interval) → stream Status` | memory, goroutines, `connectionsIn`/`connectionsOut`, traffic per tick and totals — the header line of a profiler |
| `GetStartedAt → StartedAt` | core start time, for uptime; negative while no core runs |
| `GetRules → RuleList` | **lx**: structured rules with match counters — resolves `Connection.rule` |
| `GetGroups → Groups` / `SubscribeGroups` | **lx** (`GetGroups`) / upstream (stream) — the group list: at most 10 nodes per group, no check state, penalties or settings |
| `GetGroup(tag) → Group` | **lx**: one group in full — every node with its penalties, the check state, the settings; an empty tag is `InvalidArgument`, an unknown one `NotFound` |
| `GetOutbounds → OutboundList` | **lx**: outbound tags, to resolve chain entries; WG/AWG state (`endpointState`); Tailscale `up`/`down`/`disabled`/`failed` |
| `GetWireGuardStatus(tag) → WireGuardEndpointStatus` | **lx**: one WG/AWG endpoint — device state and per-peer last handshake, address, transfer |
| `GetTailscaleStatus(endpointTag) → TailscaleEndpointStatus` | **lx**: one Tailscale endpoint, a fresh snapshot: per-peer path (direct / peer relay / DERP), handshake, backend health |
| `GetMasqueStatus(tag) → MasqueEndpointStatus` | **lx**: one `masque-client` endpoint — whether the tunnel is up, over which HTTP version and since when, the last errors |
| `SubscribeTaildropInbox(endpointTag) → stream TaildropInbox` | upstream; **lx**: a received file carries `senderID`, the sender's stable node ID, empty for files that were on disk before the core restarted |
| `GetPool(GetPoolRequest) → PoolList` | **lx**: rotation and self-heal state of a balanced urltest group |
| `GetDNSGroups → DnsGroupList` | **lx**: full DNS group state |
| `GetRunningConfig → RunningConfig` | **lx**: the config the core is running |
| `GetEffectiveConfig → RunningConfig` | **lx**: the same config after the lx pre-pass — chain hops, rewritten `detour`, aligned MTU, `lx.detour` expanded |
| `GetOutboundConfig(tag) → OutboundConfig` | **lx**: one node as JSON `{tag, original, effective, changes}`; an unknown tag is `NotFound` |
| `URLTestOutbound → delay` | **lx**: probe a single node; the result does not go into the core's delay record |
| `GetURLViaOutbound → body` | **lx**: probe returning the response body, headers and redirects — which exit IP this node gives |
| `StartConnectionTest(ConnectionTestRequest) → stream ConnectionTestProgress` | **lx**: walks the path of a connection stage by stage — DNS, rule, group, node, tunnel, HTTP — through the router or through one node, and names the stage that failed |
| `MatchRoute(MatchRouteRequest) → MatchRouteResponse` | **lx**: which route rule applies to a described connection, by which rule set, and to which node it goes; nothing is connected to |
| `GetChainStatus(tag) → ChainState` | **lx**: state of one `chain` outbound — per position the resolved node, `transparent`, `disabled`, errors; dial and error counters |
| `SubscribeLog → stream Log` | the core's log, not the daemon's; the daemon's log is served by the admin REST ([lxd-daemon.md](lxd-daemon.md)); **lx**: each line comes as separate values, see `Log.Message` below |

`Status.trafficAvailable` distinguishes "zero traffic" from "traffic accounting
not available". When it is false, do not render zeros.

### Upstream RPCs of the core state and control

These RPCs came from upstream and work in every build:

| RPC | Use |
|---|---|
| `GetVersion → Version` | the version of the core and of the API |
| `SubscribeServiceStatus → stream ServiceStatus` | the state of the core and its changes; the stream survives an apply |
| `GetDefaultLogLevel`, `ClearLogs` | the log level of the config; clears the lines kept for new `SubscribeLog` subscribers |
| `GetClashModeStatus`, `SubscribeClashMode`, `SetClashMode` | the list of Clash modes and the current one, its changes, switching |
| `URLTest`, `SelectOutbound`, `SetGroupExpand` | start a check of a group, choose a node in a selector, keep the expand state of a group in the UI |
| `SubscribeOutbounds → stream OutboundList` | the list of outbounds and endpoints with the last delay; without the endpoint state, which only `GetOutbounds` gives |
| `StartNetworkQualityTest`, `StartSTUNTest` | speed, idle latency and RPM; external address and NAT type. In a `with_lx_command` build an empty `outboundTag` sends the test through the routing rules, and the STUN test streams its stages ([lx-observability.md](lx-observability.md#tests)) |
| `GetDeprecatedWarnings`, `SubscribeNotifications` | warnings about deprecated config options, notifications of the core |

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
| `memoryRuntime` | uint64 | **lx**: bytes held by the Go runtime, the quantity the Go memory limit governs |
| `goroutines` | int32 | live goroutine count |
| `connectionsIn` / `connectionsOut` | int32 | active inbound / outbound connections |
| `trafficAvailable` | bool | false = accounting off; do not render the byte fields as zero |
| `uplink` / `downlink` | int64 | bytes since the previous frame; equals bytes/s only at an interval of 1 s. Negative in the frame after the core stopped or restarted, since the totals start from zero: show `0` |
| `uplinkTotal` / `downlinkTotal` | int64 | bytes since core start |

**`ServiceStatus`** (`SubscribeServiceStatus`): `status` enum
`IDLE|STARTING|STARTED|STOPPING|FATAL`, plus `errorMessage` (set on `FATAL`).
**`Version`** (`GetVersion`): `version` (string), `apiVersion` (int32).
**`StartedAt`** (`GetStartedAt`): `startedAt` (int64, Unix ms).

**`Rule`** (`GetRules` → `RuleList.rules`) — **lx**. Route rules come first, then DNS
rules; the last entry of each list is its final:

| Field | Type | Meaning |
|---|---|---|
| `type` | string | `default`, `logical`, or `final` for the last entry |
| `payload` | string | the conditions as text; for `final` the tag of the outbound or DNS server |
| `action` | string | what the rule does |
| `isDNS` | bool | `false` — `route.rules`, `true` — `dns.rules` |
| `index` | int32 | position in that list of the running config; for `final` the number of rules |
| `matchCount` | uint64 | matches since the core started |
| `upload` / `download` | int64 | bytes of the connections the rule chose the route for, closed and open; `0` for DNS rules |

**`Group`** / **`GroupItem`** (`GetGroups` / `SubscribeGroups` / `GetGroup`):

`GetGroups` and every `SubscribeGroups` frame carry the list: per group at most 10
nodes (`selected` first, then `selected_udp` if it differs, then the rest in config
order), `items_total` and `pool_size`. The fields marked *GetGroup only* are empty
there. `GetGroup(tag)` returns the same `Group` with every node in config order and
all fields; a client polls it while the group's properties are open. The limit
applies to selectors too. Since `v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2`.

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
| `Group.last_check_time` | int64 | **lx** (`with_lx_command`), *GetGroup only*: the end of the last check, Unix seconds; `0` — none yet. In `fastest` — of a check of every node; in the hold — of that check or of the scheduled check of the held nodes, whichever ended later (since `lx.52` and `v1.15.0-lx.1-rc.2`; before, of a check of every node only); in `failover` and the balancer — of their scheduled or forced check (since `v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2`; before, forced only) |
| `Group.items` | repeated `GroupItem` | member nodes; in the list at most 10 |
| `Group.items_total` | int32 | **lx** (`with_lx_command`): how many nodes the group has |
| `Group.pool_size` | int32 | **lx** (`with_lx_command`): `balancer` — how many nodes are in the rotation pool now (its composition is `GetPool`); `0` in the other modes |
| `GroupItem.tag`, `GroupItem.type` | string | node tag and type |
| `GroupItem.urlTestTime` | int64 | Unix seconds of the last probe |
| `GroupItem.urlTestDelay` | int32 | last probe delay in ms; `0` = dead / not measured |
| `GroupItem.penalties` | int32 | **lx** (`with_lx_command`), *GetGroup only*: the node's penalties in this group, halving already applied; `0` outside `fastest`. From `3` the node is bad and ranks below the good ones ([lx-urltest.md §2](lx-urltest.md#connection-errors-and-penalties)) |
| `GroupItem.endpointState` | string | **lx**, `GetOutbounds` only: WG/AWG — `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled`; Tailscale — `up`, `down`, `disabled`, `failed`; empty for other types, `masque-client` included |
| `GroupItem.idleSinceSeconds` | int64 | **lx**, `GetOutbounds` only: seconds since the last dial through the endpoint |

**`PoolSlot`** (`GetPool` → `PoolList.slots`) — **lx**:

| Field | Type | Meaning |
|---|---|---|
| `slot` | uint32 | fixed slot index in the rotation |
| `tag` | string | the node currently in that slot |
| `delay` | uint32 | last test result in ms; `0` = dead / not measured (the server clamps a live node to ≥ 1) |
| `quarantined` | bool | the node is out of rotation for failing more than its neighbours, until the next scheduled or manual check or a network change |
| `connections`, `confirmedFailures` | uint32 | connections and confirmed failures of the node in this slot; both are halved when `connections` reaches 256 |

`PoolList` also carries the state of the group: `shiftedKeys` — keys moved off
their own slot, `markedKeys` — keys marked as an address problem, `frozen` and
`frozenSeconds` — the self-heal draws no conclusions for now after a wake or a
network change ([pool self-heal](lx-urltest.md#pool-self-heal)).

A non-`balancer` group and an unknown tag return an empty `slots` list: "no pool
here", not an error.

**`WireGuardEndpointStatus`** (`GetWireGuardStatus`) — **lx**: `endpointTag`,
`endpointState` and `idleSinceSeconds` as in `GroupItem`, and `peers` in config
order, empty while there is no device. The call neither builds nor wakes a device.
An unknown tag is `NotFound`, an endpoint of another type `InvalidArgument`.

| `PeerStatus` field | Type | Meaning |
|---|---|---|
| `publicKey` | string | base64, as `public_key` in the config |
| `endpoint` | string | the peer's last known `ip:port`; empty until known |
| `lastHandshakeUnix` | int64 | Unix seconds of the last handshake; `0` = none yet, or the endpoint has slept through the life of the session (180 s) |
| `rxBytes`, `txBytes` | int64 | bytes since the device was built, service traffic included |
| `sessionRxBytes`, `sessionTxBytes` | int64 | bytes since the current session began: a build, a wake or an enable |

**`MasqueEndpointStatus`** (`GetMasqueStatus`) — **lx**: the tunnel of one `masque-client`
endpoint, WARP included. The call neither opens nor wakes the tunnel. An unknown tag is
`NotFound`, an endpoint of another type `InvalidArgument`, a core that is not started
`FailedPrecondition`.

| Field | Type | Meaning |
|---|---|---|
| `endpointTag` | string | the tag from the config |
| `state` | string | `connecting` — an attempt is running; `up` — the tunnel is open; `down` — the last attempt failed or the open tunnel dropped, the next one waits for its pause (from 1 second to a minute); `asleep` — paused while unused, the next use opens it |
| `transport` | string | `h3`, `h2` or `h1`: the HTTP version carrying the tunnel; empty unless `up` |
| `connectedSinceUnix` | int64 | Unix seconds when the current tunnel was opened; `0` unless `up` |
| `lastError`, `lastErrorUnix` | string, int64 | the last failed attempt or break of an open tunnel; empty and `0` = there was none |
| `http3Error`, `http3ErrorUnix` | string, int64 | why HTTP/3 last gave way to HTTP/2; empty and `0` = it did not |
| `handshakeDetour` | string | the tag of the node the current tunnel was opened through ([`handshake.detour`](protocols-transports.md#313-opening-through-another-node--handshakedetour)); empty without the key and unless `up` |
| `handshakeDetourUDP` | string | the last opening over the UDP of that node: empty if it was not tried, `ok` if the server opened the tunnel, `failed` if it did not work: the server did not open the tunnel, or there was no answer after the move to the direct line and the node went through the temporary tunnel |
| `handshakeDetourTunnel` | string | the last opening through a temporary tunnel over HTTP/2: empty if there was none, `failed` if it did not open itself, `open` if it did and the server opened no tunnel through it, `ok` if the server did |
| `handshakeDetourMoved` | bool | the connection has moved to the direct line |
| `handshakeDetourFailure` | string | the code of the cause why the last opening failed (below); empty while it is going on, after one that worked and without the key |
| `handshakeDetourStage` | string | the step of the opening that runs now (below); empty when no opening runs |

| `handshakeDetourStage` | What goes on |
|---|---|
| `udp` | the handshake with the server over the UDP of the node in `handshake.detour` |
| `tunnel` | the temporary tunnel over HTTP/2 is being opened, or the handshake goes through it |
| `moving` | the connection moves to the direct line and checks it; without an answer this step lasts 5 s |
| empty | no opening runs: it has ended, well or with an error, the way is not chosen yet, or there is no key |

An opening that went over from UDP to the temporary tunnel takes `udp`, `moving`, `tunnel` and `moving` again; `state` is `connecting`
all that time.

The four fields before `handshakeDetourStage` stay until the next opening. While `state` is `connecting` they belong to the opening
that runs alone and are empty before it begins. `failed` in `handshakeDetourUDP` next to `ok` in
`handshakeDetourTunnel` means that UDP did not work and the tunnel came up the fallback way.

| `handshakeDetourFailure` | What happened |
|---|---|
| `helper` | nothing opened through the node of `handshake.detour`: most likely it is not available |
| `no_udp` | `handshake.mode` is `h3`, and the node carries no UDP or its UDP did not work |
| `server_no_http2` | another server answered every try of the temporary tunnel: the address may not accept WARP over HTTP/2 |
| `server_no_http3` | the temporary tunnel opened, but inside it the server did not answer or another server did: the address may not accept WARP over HTTP/3 |
| `handshake` | the server did not open the tunnel for another reason, for example refused the registration |
| `direct_line` | the connection did not move to the direct line: most often the line does not pass UDP to the server. A text with `over UDP: no answer; temporary tunnel: no answer` means there was no answer after both ways |

A successful attempt does not clear the errors: an error older than `connectedSinceUnix` is
a thing of the past. A tunnel that came up over HTTP/2 because HTTP/3 failed has the reason
in `http3Error`, not in `lastError`. `up` says the tunnel is open, not that traffic passes:
`URLTestOutbound` answers that. There are no traffic counters.

A reconnect after a network change and the sleep are not errors: they leave `lastError` as it is.
If HTTP/3 was silent for 3 seconds and the tunnel came up over HTTP/2, `http3Error` holds
`HTTP/3 unavailable: no answer in 3s`. If WARP did not accept the registration, `lastError` begins with
`WARP refused the registration` (with `handshake.detour`, after the tag of the jump server):
[what to do](masque-explained.md#9-common-failures).

The call has no stream. Ask it while the card of the node is open and when a delay test of the
node has failed: with `connecting` the tunnel is still coming up and the test is worth repeating,
with `down` the reason is already in `lastError`.

**`TailscaleEndpointStatus`** (`GetTailscaleStatus`) is the upstream message of
`SubscribeTailscaleStatus`; the fork adds `health` — the messages of the control server, an exit node
that cannot be used, a failed Tailnet Lock check or one that cannot be made; empty when all is well — and these fields
of `TailscalePeer`. A rejected auth key is in `health` as `auth key rejected: …`, the state is
`NeedsLogin`.

| Field | Type | Meaning |
|---|---|---|
| `path` | enum | the path to the peer now: `NONE`, `DIRECT`, `PEER_RELAY`, `DERP` (with the prefix `TAILSCALE_PEER_PATH_`) |
| `endpoint` | string | `ip:port` of the direct path; empty otherwise |
| `peerRelay` | string | `ip:port:vni` of the peer relay; empty otherwise |
| `derpRegionCode` | string | the peer's home DERP region, also filled on a direct path |
| `lastHandshake` | int64 | Unix seconds of the last WireGuard handshake; `0` = none yet |

**`ChainState`** (`GetChainStatus`) — **lx**: `tag`, `dials` and `errors` of the
whole chain, and `positions` in packet order: `tag`, `isGroup`, `now` (the node the
position resolves to), `transparent` (`direct` that passes the dial to the hop
below), `disabled`, `errors`.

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
deadline (bounded only by the call). Judge the outcome by `error`: with an empty
`error` a `delay` of `0` is a success under 1 ms. An unknown tag also comes in `error`. The probe neither writes nor erases the core's delay record: the delay comes only in
this reply, it does not show up in `SubscribeGroups` or `SubscribeOutbounds`, and a failed probe
does not change any node's liveness for the groups.

`URLTestOutbound` and `GetURLViaOutbound` wake a node that sleeps by `on_demand` and wait for a tunnel that is
not up yet, those of the nodes in its `detour` included; after the call the node goes back to sleep. The wait is not part
of `delay` or `elapsedMs`, but it is part of `timeout`; with `timeout` `0` it is 15 seconds at most. If
the tunnel does not come up, `error` is `endpoint is not ready yet: <reason>`. A node that is switched off, has
been refused for good or waits for a login answers at once. `URLTest` with the tag of a node,
`StartNetworkQualityTest` and `StartSTUNTest` with a tag do the same before they start, 15 seconds at most.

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
| `remoteAddr` | string | the address the final request was sent to, as the node dialed it; empty when the node does not report it. Not the exit IP of the node, which the body tells |
| `elapsedMs` | uint32 | the whole exchange, redirects and body included |
| `error` | string | set when the fetch never completed (unknown tag, dial/TLS failure, timeout); a status like 403 is a result, not an error |
| `responseHeaders` | repeated `{key, value}` | headers of the final response |
| `headersTruncated` | bool | the headers did not fit into 16 KiB, one budget for all responses; those of the redirects are dropped first |
| `redirects` | repeated `GetURLRedirect` | the redirects before the final response: `link`, `httpStatus`, `location`, `remoteAddr`, `responseHeaders`; 10 at most |

The method is always `GET`.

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

**`MatchRoute`** (**lx**) — which route rule the running core applies to a connection
you describe. Nothing is connected to
([MatchRoute: which rule applies](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.md#37-matchroute-which-rule-applies)).

| Request field | Type | Meaning |
|---|---|---|
| `target` | string | the only required one: a domain, an address, `host:port` or a URL; national letters are converted |
| `network`, `port` | string, uint32 | `tcp` (default) / `udp`; `0` — the port of `target`, else 443 |
| `appDNS` | bool | first ask DNS as an app does and match the address it gets |
| `domain` | string | the name of the connection when `target` is an address |
| `protocol`, `client` | string | what the sniffer would find: `quic`, `chromium`; the sniffer does not run then. Known from the first rule, while a real connection learns them at the `sniff` rule: set them only when you need them. To check a site over QUIC, set `network` = `udp` and `protocol` = `quic` |
| `source` | `ConnectionTestSource` | as in `StartConnectionTest` |
| `sourcePort`, `sourceHostname`, `user` | uint32, string, string | the source port, the name of the device, the system user of the program |

> [!IMPORTANT]
> For programs behind TUN set `appDNS = true`: they connect to an address, and rules and
> rule sets by address apply to them. Without it the answer is right for a connection that comes with
> a domain: through a proxy inbound or with fakeip.

Where each condition of a rule takes its value:

| Condition of a rule | From where |
|---|---|
| `domain`, `domain_suffix`, `domain_keyword`, `domain_regex` | `target`; `domain` when the target is an address |
| `ip_cidr`, `ip_is_private`, `ip_version` | the address in `target`, or the one found by `appDNS` or a `resolve` rule |
| `port`, `port_range` | `port`, else the port of `target`, else 443 |
| `network` | `network` |
| `protocol`, `client` | `protocol`, `client`; without them the sniffer, when a `sniff` rule runs |
| `inbound`, `auth_user` | `source.inbound`, `source.authUser` |
| `source_ip_cidr`, `source_ip_is_private` | `source.sourceIP`, else 127.0.0.1 |
| `source_port`, `source_port_range` | `sourcePort`, else a random one |
| `source_mac_address`, `source_hostname` | `source.sourceMAC`, `sourceHostname`, else the neighbor table by the source address |
| `process_name`, `process_path`, `process_path_regex` | `source.processPath` |
| `package_name`, `package_name_regex` | `source.packageName` |
| `user_id`, `user` | `source.uid` (or by the package on Android), `user`; `user` = `root` is also `user_id` 0 |
| `rule_set` | the same values, by the conditions inside the set |
| `clash_mode`, `network_type`, `network_is_expensive`, `network_is_constrained`, `wifi_ssid`, `wifi_bssid`, `gateway_mac_address`, `interface_address`, `network_interface_address`, `default_interface_address`, `dns_server_address`, `dns_search_domain`, `preferred_by` | the state of the core and the device at this moment; cannot be given |

| Response field | Type | Meaning |
|---|---|---|
| `error` | string | an invalid request or a refusal before the first rule, such as a fakeip address without a record (`ruleIndex` is -1, `rule` is empty), or why the core would refuse the connection at `rule`. `reject` is not an error |
| `ruleIndex`, `rule` | int32, string | the place in `route.rules` from zero, as `Rule.index`, and the text of the rule; -1 and `final` when no rule matched |
| `action` | string | `route`, `bypass`, `reject`, `hijack-dns` |
| `outbound`, `chain` | string, repeated string | what the rule named, and the way from it through the groups to the current node |
| `ruleSet` | string | the set by which the rule matched; empty when it matched by a condition of its own |
| `ruleSets` | repeated string | every set of the config that holds the target. A set no rule uses is unloaded by the core and never listed |
| `addresses` | repeated string | what DNS returned, for `appDNS` or a `resolve` rule |
| `dnsServer`, `dnsRule`, `dnsError` | string | the `appDNS` query: who answered, by which DNS rule, why there is no address |
| `notEvaluated` | repeated `{ruleIndex, rule, reason}` | the rules up to the matched one whose outcome depends on something unknown, such as the address of a domain |

The answer to `video.test` (`ruleIndex` 0 is not printed):

```json
{
  "rule": "rule_set=[ads video]",
  "action": "route",
  "outbound": "proxy",
  "chain": ["proxy", "inner", "node"],
  "ruleSet": "video",
  "ruleSets": ["video", "wide", "dns-only"]
}
```

The match is not counted in the rule counters and changes nothing in the groups. `appDNS`
and a `resolve` rule do ask DNS.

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

## What the fork changes in the upstream API

The differences of this plane from upstream sing-box: added RPCs, added fields and
changed behaviour.

### Added

Eighteen observability RPCs behind `with_lx_command`, all absent upstream:

| RPC | Why |
|---|---|
| `SubscribeDNSQueries` | structured DNS stream with failures; replaces log parsing |
| `GetRules` | rule table, to resolve `Connection.rule` |
| `GetGroups`, `GetOutbounds` | one-shot reads where upstream offers only streams |
| `GetGroup` | one group in full, for its properties: what the list leaves out |
| `GetWireGuardStatus`, `GetTailscaleStatus`, `GetMasqueStatus` | per-endpoint status on demand; `GetOutbounds` stays a plain node list |
| `GetPool` | rotation state of a balanced urltest group |
| `GetDNSGroups` | DNS group state |
| `GetRunningConfig` | the config in effect |
| `GetEffectiveConfig`, `GetOutboundConfig` | the config as built after the lx pre-pass, and what changed in each node |
| `URLTestOutbound` | probe one node, get a delay |
| `GetURLViaOutbound` | probe one node, get the response body |
| `StartConnectionTest` | the path of a connection stage by stage, with the stage that failed |
| `MatchRoute` | the rule and the rule set for a site, answered by the running core |
| `GetChainStatus` | state of one `chain` outbound by tag |

### Extended

Upstream messages the fork adds fields to. These fields are plain proto additions:
upstream clients ignore them, fork clients get more.

| Message | Field | Why |
|---|---|---|
| `Connection` | `detourList` | the transport detour tail, which `chainList` does not contain |
| `Status` | `memoryRuntime` | memory of the Go runtime apart from the resident size of the process |
| `Log.Message` | `timeUnixMilli`, `tag`, `connectionID`, `connectionStartUnixMilli`, `sinceStartMilli` | a log line as separate values |
| `SubscribeConnectionsRequest`, `ConnectionEvents`, `Connection` | `includeRefused`, `refusedIncluded`, `refused` | refused connections and DNS queries, on request; a build with `with_lx_command` |
| `GroupItem` | `endpointState`, `idleSinceSeconds` | the state of a WG/AWG or Tailscale endpoint in `GetOutbounds` |
| `TailscaleEndpointStatus`, `TailscalePeer` | `health`; `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake` | warnings of the backend and the path to each peer |
| `TaildropFile` | `senderID` | the sender's stable node ID |
| `STUNTestProgress` | `stage`, `routed`, `rootCause`, `stagesTruncated` | the stages of a STUN test sent through the rules; a build with `with_lx_command` |
| `Group` | `mode` | `fastest` / `balancer` / `failover`; empty for non-urltest groups, so it also tells whether the group is balanced without calling the gated `GetPool` |
| `Group` | `selected_udp` | the UDP node of a `fastest` group when it differs from `selected`; empty otherwise and outside `fastest`; a build with `with_lx_command` |
| `Group` | `tolerance`, `hold`, `interval_seconds` | the group settings a UI needs to explain a selection: the threshold, the hold, the check period; a build with `with_lx_command` |
| `Group` | `check_running`, `check_forced`, `check_urgent`, `last_check_time` | the state of the group's check: whether one is running, whether it is forced, whether it has made an urgent switch, when the last check ended; a build with `with_lx_command`. Since `v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2` only in `GetGroup` |
| `Group` | `items_total`, `pool_size` | how many nodes the group has, since the list carries at most 10; the size of a balancer's rotation pool; a build with `with_lx_command` |
| `GroupItem` | `penalties` | the penalties of a node in a `fastest` group, with halving applied; `0` outside `fastest`; a build with `with_lx_command`. Since `v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2` only in `GetGroup` |

### Changed

Same wire contract, different behaviour.

| What | Change |
|---|---|
| `interval` of `SubscribeStatus` and `SubscribeConnections` | clamped to a 200 ms floor, a positive value with a warning naming the unit; upstream takes any value |
| `SubscribeLog` | `message` is the text alone; upstream sends the formatted line with color codes |
| `Group.selected` | for `mode: balancer` there is no single current node. The field carries the last node the balancer picked; treat it as a hint and read rotation state from `GetPool` |
| `GetGroups` / `SubscribeGroups` | since `v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2` at most 10 nodes per group, selected first; `tolerance`, `hold`, `interval_seconds`, the check state and the penalties are left empty and read from `GetGroup`. In a build with `with_lx_command` only: without it there is no `GetGroup` and the list stays full. Groups without nodes are listed too; upstream skips them |

## A remote machine is profiled over gRPC only

A remote lxd machine exposes only this gRPC plane. Its Clash API is not reachable
and its `sing-box.log` is on a filesystem you do not have access to. The calls
below replace both.

```
once after STARTED:
  GetRules            → rule table for resolving Connection.rule
  GetOutbounds        → tag table for resolving chains
  GetStartedAt        → uptime baseline

streams, held open:
  SubscribeServiceStatus{}                             → the core state: when to reopen the rest
  SubscribeConnections{interval: int64(time.Second)}   → the connection table
  SubscribeDNSQueries{includeAnswers: true}            → DNS + CNAME chains
  SubscribeStatus{interval: int64(time.Second)}        → totals, goroutines, memory

on demand:
  CloseConnection{id}                                  → kill one connection
  GetURLViaOutbound{outboundTag, link}                 → what does this node see
```

Four rules for the client:

1. Keep a table keyed by connection `id`. `NEW` inserts or replaces the row,
   `UPDATE` adds deltas to the running totals (the event has no connection
   object), `CLOSED` removes.
2. On `reset` and on any end of the stream, clear the table.
3. Distinguish "no data yet" from "no connections". An empty table before the
   first frame does not mean an empty machine. Rendering it as zero makes a graph
   drop to zero on every reconnect. The launcher tracks this with a `live` flag in
   `ConnTracker`.
4. Send intervals as `int64(time.Second)`, not `1000`.

A working client of this shape lives in the launcher:
`internal/traffic/grpc_tracker.go` (the table),
`core/services/lxd_remote_transport.go` (the remote stream),
`core/services/dns_query.go` (DNS decoding).

## Sources

- [`daemon/started_service.proto`](../daemon/started_service.proto) — the contract
- [`daemon/started_service.go`](../daemon/started_service.go) — delta construction:
  `SubscribeConnections`, `applyConnectionEvent`, `buildTrafficUpdates`
- [lxd-daemon.md](lxd-daemon.md) — transport, mTLS, admin REST
- [lxd observability plane](../SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md) — profiling the
  daemon process itself (REST, not gRPC)
