# SPEC: 189 — REFUSED_CONNECTIONS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — the core remembers the connections a rule refused and hands them to clients |
| Status | O (open) — recording is written and tested; the form of delivery is being decided with the owner |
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

## Why not the connection list

The profilers of L×Box and the launcher mark a TCP connection that closed within a second without
traffic as a probable network reset (`traffic_profiler.dart`, `internal/traffic/profiler.go`). Every
refusal would look like a fault, in released versions too. The list also keeps 1000 closed
connections, and an ad-blocking rule would push the rest out. A separate stream is invisible to the
clients that do not ask for it.

## Scope

- The core: the store, the RPC, the `libbox` command, the CLI.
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
| `daemon/started_service.proto`, `experimental/libbox` | the stream and the command, in the lx blocks |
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
- R3 waits for SPEC 188.
- On the full pass the method is the one written in the rule: when a flood turns it into silence, the
  entry still says "reject". The early pass records the real one.
- The cost was measured on an Apple M1 only: a repeated refusal 0.2 µs without allocation, a new one
  in a full store 0.8 µs, without the look-up of the device's own addresses. Other connections pay one type check per matched rule.
