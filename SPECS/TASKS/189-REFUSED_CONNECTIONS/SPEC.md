# SPEC: 189 — REFUSED_CONNECTIONS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — the core remembers the connections a rule refused and hands them to clients |
| Status | I (implemented) — written, tested and merged into `lx-1.15` (2026-12-19), released in v1.15.0-lx.1-rc.6 |
| Line | 1.15 (`lx-1.15`) |
| Build-tag | `with_lx_command` |
| Source | The owner, 2026-12-19: a refused connection did exist, and observability must show that it did not pass |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules |

## Problem

A connection enters the core's connection list after an outbound is chosen for it. A `reject` rule
ends the connection earlier, so it is nowhere to be seen: not in the list of open ones, not among
the closed ones. What remains is a debug line in the log and the rule's counter
([SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md)), which tell neither the address nor the application.

This concerns the applications of the device, the connections that come from tunnels, and the DNS
queries refused by a rule of `dns.rules`: the stream of DNS queries gets only those that reached a
DNS server or the cache.

## Behaviour

| Case | Now | Will be |
|---|---|---|
| A rule refused an application's connection | only the log and the counter | an entry: application, address, rule, time, how many times |
| A rule refused a connection from a tunnel to the device ([SPEC 188](../188-HOST_INGRESS_RULES/SPEC.md)) | not refused at all with sing-tun's own stack | the same entry, with the peer's address |
| A rule of `dns.rules` refused a query | only the log and the counter | an entry with the name and the type of the query |
| The same refusal repeats | a log line each time | one entry, its count grows |
| A rule leads to a `block` outbound | in the connection list | the same |
| The outbound did not connect | in the connection list | the same |

Existing lists, traffic sums and rule counters do not change.

## Why a client has to ask

A released client knows nothing of refusals and has no way to show them, so it gets none. The
released launcher takes an event of an unknown type for a new connection
(`internal/traffic/grpc_tracker.go`) and drops a refusal only because `closedAt` is set; that is
luck, not a contract. Sent as an ordinary closed connection, a refusal would look like a network
reset: the profilers of L×Box and the launcher mark so any TCP connection that ended within a second
without traffic. Hence types of their own and the request field.

The store is separate from the 1000 closed connections, so an ad-blocking rule does not push them
out.

## Contract

| Where | What |
|---|---|
| `SubscribeConnectionsRequest.includeRefused` | the client asks for refusals |
| `ConnectionEvents.refusedIncluded` | in the first message: this core reports them. An older core leaves it unset |
| `CONNECTION_EVENT_REFUSED` (100) | a new or updated entry; the `connection` replaces the one with the same id |
| `CONNECTION_EVENT_REFUSED_REMOVED` (101) | the entry was replaced by a newer one; only the id |
| `Connection.refused` | `ruleIndex`, `method` (`reject`, `drop`), `count`, `firstAt`, `lastAt`, `queryType` for `network: "dns"` |

In such a connection `outbound` is empty, `createdAt` and `closedAt` are the first and the last
refusal. In `libbox`: `CommandClientOptions.IncludeRefused`, `Connection.Refused` with `HasRefused`,
`ConnectionEvents.RefusedIncluded()`,
`ConnectionStateRefused`; `Connections` keeps refusals until the core removes them, in "all" but not
in "active" or "closed". The CLI: `sing-box api connection refused`.

## Scope

- The core: the store, the connection stream, `libbox`, the CLI.
- Not in scope: the screens of L×Box and the launcher — tasks of their own repositories; the Clash
  API; traffic that goes past the core; `predefined` answers of `dns.rules` — that is an answer, not
  a refusal.

## Where the code goes

| File | Change |
|---|---|
| `common/refusal/`, new | the store: entries, limit, snapshot, changes |
| `route/refusal_lx.go`, new | what to record for a connection |
| `dns/refusal_lx.go`, new | what to record for a DNS query |
| `dns/router.go`, upstream | three `// lx:` lines, where a `reject` rule ends the query |
| `route/rule_hits_lx.go`, ours | the call from the existing pre-match hook |
| `route/route.go`, upstream | one line that is already ours (the counter in `matchRule`) also passes the connection |
| `daemon/started_service.proto`, `daemon/started_service.go`, `experimental/libbox` | fields and event types of the connection stream, marked `lx:` |
| `box.go`, upstream | registration next to the DNS query stream, in the lx block |

The connection router gets no new edit point, the DNS router gets three lines. Without the build-tag nothing is recorded.

## Acceptance

1. A unit test per rule of the algorithm, with the rule number in its name.
2. A stand: a refused TCP, UDP and ping, before and after `sniff`; a refused DNS query; each gives
   one entry with the right rule, application and address.
3. 10 000 refusals to different addresses: the store stays within its limit, the connection list
   and the rule counters are the same as without this task.
4. A client that does not subscribe receives exactly what it received before.
5. The packages are in the list of `lx-ci.yml`.

## Not verified

- On a device: an application's refusal through a real tun with `go` and `auto_redirect`. The tests
  call the router and the DNS router of a running core.
- R7 off the early pass: UDP refused after `sniff` and a silent refusal in the `auto_redirect` queue
  may count a repeated packet as a new attempt, as the rule counter does.
- On the full pass the method is the one written in the rule: when a flood turns it into silence, the
  entry still says "reject". The early pass records the real one.
- The cost was measured on an Apple M1 only: a repeated refusal 0.2 µs without allocation, a new one
  in a full store 0.8 µs, without the look-up of the device's own addresses. Other connections pay one type check per matched rule.
