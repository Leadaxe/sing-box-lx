# SPEC: 018 — DNS_QUERY_STREAM

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — DNS observability via the command multiplex |
| Status | C (complete) — v2 (DNS stream in the command multiplex) implemented and shipped |
| Priority | Medium — LxBox profiler: attribution of DNS queries to an app in real time |
| Core files | `common/dnstrack/*`, `dns/client.go`, `dns/client_log.go`, `dns/client_log_lx.go`, `daemon/started_service.proto`, `daemon/started_service_command_lx.go`, `experimental/libbox/*` |
| History | [HISTORY.md](HISTORY.md) — v1 standalone subscription → v2 multiplex; the bug, rejected paths |
| Related | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) · [SPEC 016](../016-CONNECTIONS_MAP_MUTEX/SPEC.md) · [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md) |

## Contents

- [What it is](#what-it-is)
- [Architecture](#architecture)
- [Event contract](#event-contract)
- [Isolation and merge zone](#isolation-and-merge-zone)
- [Acceptance criteria](#acceptance-criteria)

---

## What it is

A structured live stream of DNS resolutions with attribution to a process, symmetric to the
connections stream. Every resolution (success and failure) produces an event with the domain, qtype, rcode,
ttl, source (cache/network), owner process, DNS server and, optionally, the
CNAME chain. It replaces text parsing of the core log, which has no attribution to the app.

**Transport: DNS is an ordinary member of the command multiplex, built identically to
`CommandConnections`.** The client subscribes via `addCommand(CommandDNS)`; the stream lives on the
shared `c.ctx` of `CommandClient` and is restored automatically together with all profiler streams
on reconnect (`Connect()` restarts `dispatchCommands` over `options.commands`).
It goes up and down together with the profiler client — it is not a separate entity, not an eternal
goroutine, there is no independent `Close()` (on-demand control is on the client side
via the profiler's refcount).

## Architecture

Two independent layers: the event source in the core (emission) and the transport outward
(the multiplex). The source does not know about the transport.

### Layer 1 — event source (`common/dnstrack`)

```
common/dnstrack/manager.go:
  Manager{ eventSubscriber *observable.Subscriber[QueryEvent] }   // mirror of trafficcontrol
  NewManager() → Subscriber(256) + Observer(64)
  SubscribeEvents() / UnSubscribeEvents() / Emit(QueryEvent)
  HasSubscribers() bool                                            // atomic subscription counter

box.go:  service.MustRegisterPtr(ctx, dnstrack.NewManager())       // read via PtrFromContext

dns/client_log_lx.go:  emitQueryEvent / emitFailedQuery
  manager := service.PtrFromContext[dnstrack.Manager](ctx)
  if manager == nil || !manager.HasSubscribers() { return }        // gate before building
  manager.Emit(QueryEvent{ domain, qtype, rcode, ttl, source, processInfo, answers, … })
```

**The `HasSubscribers` gate is mandatory.** Without an open profiler, the DNS hot path builds
no event, no `answers`, no tags. The gate sits in both
emit functions (success and failure) — they are behind one condition, so "no subscriber" silences both
success and failure consistently.

**Emit points** (`dns/client.go` `Exchange`): success — from `log*Response` (`client_log.go`),
failure — from `emitFailedQuery` before `return nil, err` (timeout/loopback/rejected-cached/
SERVFAIL). ProcessInfo is taken from `adapter.ContextFrom(ctx).ProcessInfo`.

**ProcessInfo on the fast path.** Hijacked DNS (most UDP DNS on a VPN) goes to
`hijackDNSStream`/`hijackDNSPacket` (`route/dns.go`) before `matchRule`, where
`metadata.ProcessInfo` is filled in. So `r.searchProcessInfo(ctx, &metadata)` must be called
before both fast-path hijack calls (idempotent, cached by `{network,source,
destination}`), otherwise the event reaches the emit with `ProcessInfo==nil`.

**When the search itself breaks.** On Android and Apple systems the application that embeds libbox answers
which app opened a connection. If that call fails, connections and DNS queries stay without an app, and the
package and process rules do not match them; the application may not see it, because the failure can happen
before its code is reached. The core warns at the `warn` level: about the first failure at once, with its
reason, then at most once a minute, with the number of failures in between. "The owner was not found" is a
usual answer and gives no warning. The `info` line `failed to search process` for every connection stays
(`route/process_failure_lx.go`; line 1.15).

### Layer 2 — transport (command multiplex)

The server gRPC stream and proto are the same as for any `Subscribe*`. The client calls them from
the multiplex, not through a separate method.

```
proto (daemon/started_service.proto):
  rpc SubscribeDNSQueries(SubscribeDNSQueriesRequest) returns (stream DnsQueryEvent) {}

server (daemon/started_service_command_lx.go, behind with_lx_command):
  SubscribeDNSQueries: manager := PtrFromContext[dnstrack.Manager]; SubscribeEvents;
    defer UnSubscribeEvents; select-loop { event → server.Send }

libbox client (experimental/libbox/):
  command.go:            CommandDNS  (next in iota, like CommandConnections)
  command_client.go:     case CommandDNS: go c.handleDNSStream()   // in the shared row of dispatchCommands
                         CommandClientOptions.DNSIncludeAnswers     // a field, like StatusInterval
                         CommandClientHandler.WriteDNSQuery(*DnsQuery)   // next to WriteConnectionEvents
  handleDNSStream():     a copy of handleConnectionsStream — client.SubscribeDNSQueries(c.ctx, req),
                         for { Recv → WriteDNSQuery | err → Disconnected }

LxBox (BoxCommandClient.kt):
  connectProfilerClient(): options.addCommand(CommandDNS); options.setDNSIncludeAnswers(true)
  ProfilerHandler.writeDNSQuery(query): mapping → dnsQueriesEmitter (like writeConnectionEvents)
```

**The DNS stream is built like connections at all levels:**
a constant in the shared iota, a `case` in the shared switch, a method in the shared handler interface, an options field
like `StatusInterval`. Reconnect needs no separate code (shared `c.ctx` + `dispatchCommands`); there is no separate
`OnError` path — a drop goes through `Disconnected()`.

## Event contract

**`dnstrack.QueryEvent` (Go):**
```go
type QueryEvent struct {
    Domain        string
    QueryType     uint16
    Rcode         int32                     // dns.Rcode; -1 when there is no response (timeout)
    TTL           uint32
    Source        Source                    // exchanged/cached/optimistic/refreshed/rejected/failed
    Failed        bool                      // true on timeout/loopback/rejected-cached/SERVFAIL-reject
    Error         string                    // "timeout"/"loopback"/"rejected"/…; "" on success
    ProcessInfo   *adapter.ConnectionOwner
    Answers       []Answer                  // the whole response.Answer; nil if includeAnswers=false
    DNSServer     string                    // transport.Tag()
    DNSServerType string                    // transport.Type(): udp/tls/https/quic
    Outbound      []string                  // detour tag of the DNS server; empty on cached/optimistic
}
type Answer struct { Name string; Type uint16; RData string; TTL uint32 }
```

**proto (additive):**
```proto
rpc SubscribeDNSQueries(SubscribeDNSQueriesRequest) returns (stream DnsQueryEvent) {}
message SubscribeDNSQueriesRequest { bool includeAnswers = 1; }
message DnsQueryEvent {
  string domain = 1; uint32 queryType = 2; int32 rcode = 3; uint32 ttl = 4;
  string source = 5; ProcessInfo processInfo = 6;
  bool failed = 7; string error = 8;
  repeated DnsAnswer answers = 9;               // only with includeAnswers
  string dnsServer = 10; string dnsServerType = 11; repeated string outbound = 12;
}
message DnsAnswer { string name = 1; uint32 type = 2; string rdata = 3; uint32 ttl = 4; }
```

**Field semantics:**

- **`Rcode = -1` when `response == nil`** (timeout): the sentinel "no response", distinct from
  `0`=NOERROR. proto `int32` (signed varint) — `-1` on the wire is not equal to `65535`. The client
  maps `rcode == -1` → "no response" before `.toUInt()`, otherwise `-1` becomes `4294967295`.
- **`Source` + `Failed`.** `SourceFailed="failed"` on all failure paths (plus
  `Failed=true`). Success — `exchanged`/`cached`/`optimistic`/`refreshed` (cache vs network is
  a signal of DNS efficiency).
- **`Answers[]` — the whole `response.Answer` in the original order** (CNAME hops and the final
  A/AAAA, not filtered down to IPs). The profiler needs the intermediate CNAMEs for `cnameChain`.
  Sent only with `includeAnswers=true` (variable size — otherwise empty traffic).
- **`DNSServer`/`DNSServerType`** = `transport.Tag()`/`Type()`, available on all paths
  (success+failure). `Outbound` = the detour tag of the transport (`OutboundTag()` from
  `DialerOptions.Detour`); the core puts in a static tag, the server unfolds the selector into the
  active node via `Now()` when serving (like `Connection.Detour` in [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md)). Empty on
  `cached`/`optimistic` (no query was sent).

## Isolation and merge zone

- **Core / server / proto — behind `with_lx_command`**, like [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) and [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md). `common/dnstrack` is
  a new package. `.pb.go` is a regenerated artifact (see §3.3 CONSTITUTION).
- **Upstream contact (3 points, a deliberate price for uniformity)** — all in
  `experimental/libbox/`, marked `// lx:begin dns` / `// lx:end dns`:
  1. `command.go` — `CommandDNS` next in the iota block;
  2. `command_client.go` `dispatchCommands` — `case CommandDNS: go c.handleDNSStream()`;
  3. `command_client.go` `CommandClientHandler` — the method `WriteDNSQuery(*DnsQuery)`;
  plus the field `DNSIncludeAnswers` in `CommandClientOptions` (cold zone).
- `handleDNSStream`, `DnsQuery`/`DnsAnswer`, `dnsQueryFromGRPC` — in the lx-owned
  `command_client_command_lx.go` (0 merge risk).
- A merge conflict on re-graft — only when upstream itself adds a command (rare);
  it resolves trivially (our lines shift below the upstream ones, different hunks).

## Acceptance criteria

- Every resolution (success: exchanged/cached/optimistic/refreshed; failure: timeout/SERVFAIL/
  rejected/loopback) emits an event with `domain` + `processInfo`; failures carry `failed=true`
  and/or a non-zero rcode + error.
- `qtype/rcode/ttl/source/dnsServer` are filled in; `answers[]` behind the `includeAnswers` flag.
- ProcessInfo is non-empty on the cached/optimistic paths, not only exchanged (a cache-hit
  test separately — it covers the fast-path searchProcessInfo fix).
- The DNS stream is a member of the multiplex: `addCommand(CommandDNS)` brings it up together with
  connections; on a drop/background/Doze it is restored automatically via `Connect()` without separate
  reconnect code on the client; it goes down together with the profiler client.
- An old core without `with_lx_command` → `codes.Unimplemented`; proto additive; `go build ./...`
  is green; `gofmt -l` is clean on lx files.
- **Device-verify:** the profiler DNS stream (LxBox §180) comes alive after going to the background and back, without a Kotlin
  reconnect hook (proves that the multiplex reconnect brought DNS back up); events arrive with
  attribution (`processInfo`, `answers[]` CNAME, `outbound`, `rcode`).
