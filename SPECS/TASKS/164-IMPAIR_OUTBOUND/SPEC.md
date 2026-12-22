# SPEC: 164 — IMPAIR_OUTBOUND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [IMPAIR](../../FEATURES/020-IMPAIR/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — client outbound for testing |
| Status | I (implemented) — shipped in `v1.14.4-lx.37`; code, model units and integration tests on loopback are in the tree and green; there is no field check in this build |
| Branch | `lx-spec164-impair` |
| Issue | [issue #86](https://github.com/Leadaxe/sing-box-lx/issues/86) |
| Build tag | `with_lx_impair`; part of `LX_TAGS` and of the AAR (owner's decision 2026-11-25) |
| Related | [073](../073-CHAIN/SPEC.md) (a model of wiring an outbound behind a tag) · [019](../019-URLTEST/SPEC.md) (what is being tested under a degraded line) |

## Contents

- [0. TL;DR](#0-tldr)
- [1. Problem](#1-problem)
- [2. Requirements](#2-requirements)
- [3. New-feature criteria (CONSTITUTION §3.1)](#3-new-feature-criteria-constitution-31)
- [4. Merge cost](#4-merge-cost)
- [5. Acceptance criteria](#5-acceptance-criteria)
- [6. Removal condition](#6-removal-condition)

## 0. TL;DR

A new outbound `"type": "impair"`. It connects like `direct` or through its own `detour`, and deliberately
degrades all connections through it in both directions: a bottleneck with a queue, delay and jitter,
random and bursty loss, rate jumps, stalls, outages by schedule and on command at runtime,
separate sublines for some of the connections (by site, port, every N-th), named line profiles.
No root and no netem. How to degrade is defined by a single `link_params` object, the same everywhere. Datagrams are lost,
streams are delayed (a loss turns into a stream stall, like a retransmission in TCP). The outbound is
part of release builds and does nothing without `type: impair` in the config. User documentation — [docs-lx/lx-impair.md](../../../docs-lx/lx-impair.md).

## 1. Problem

The logic of selecting and switching nodes (`urltest` in the `round_robin` and `failover` modes, the `least_test` penalties,
self-healing of the pool), chains and transports has to be tested under a bad line. The line to
the test servers is usually faster and smoother than needed, and netem requires root and a kernel module: a phone
does not have it, and a consumer router does not always. Repeating the same degradation scenario (jumps,
bursty loss, an outage at the 55th second) by hand with netem is hard.

## 2. Requirements

**Schema.** How to degrade the line is defined by a single `link_params` object, the same in five places: on the
outbound, in a subline, in a schedule entry, in the `SetImpair` command and in a profile. Outside `link_params` the
outbound has only the `direct` dial keys (`detour`, `connect_timeout`, …), `seed`, `start`,
`sublinks`, `schedule`, `schedule_repeat`; a line parameter outside `link_params` is a load error.

1. `link_params`: the line keys `rate`, `queue`, `delay`, `jitter`, `reorder`, `loss`, `loss_burst`,
   `stream_stall`, `vary`, `outage` at the top level apply to both directions; `up` and `down` with the same
   keys apply to one direction; `stall` — random stalls of the whole line; `reset`; `profile`. The table of
   keys and ranges is in the user documentation.
2. `profile` is a template: the line returns to the defaults, the template is applied on top of it, and the other keys of the same
   `link_params` adjust it. Changing the profile resets everything the previous one set, including
   `stall` and `outage`. Without `profile` only the named keys change. Templates: the built-in `dsl`,
   `lte-walk`, `wifi-lossy` and custom ones in the root `lx.impair_profiles` (`{"name": {"link_params":
   {...}}}`), shared by all `impair` outbounds of the config. A profile can build on another (depth up to 8,
   a loop is an error); a custom name overrides a built-in one; `reset` in a profile is an error. All custom profiles
   are validated at load, even unused ones.
3. `reset` is allowed only in a schedule entry, in `SetImpair` and in a subline, and only if an outage begins in the same
   `link_params` (`outage: true` or a profile with it). On the outbound's line it breaks all connections through
   it; in a subline it immediately rejects its connections.
4. Switching off is done with the value `false`: `"vary": false`, `"stall": false`, `"sublinks": false` in an entry and
   in `SetImpair`. Empty `[]` and `{}` are forbidden, with a hint about `false`: the sing-box config decoder
   repacks the outbounds and drops empty arrays and objects, so in a file they would silently
   disappear, while through the API they would arrive. `match` needs at least one field.

**Lines.**

5. A line is one bottleneck per direction, shared by all connections through it. Every connection
   passes through the outbound's line.
6. `sublinks` is a list of `{"match": {...}, "link_params": {...}}`, both keys are required. A subline is a
   second stage, not a replacement: a matching connection passes through the outbound's line, then through its own
   subline with its own bottleneck and counters; its `link_params` are computed from neutral values.
   An outage of the outbound's line also stops the subline connections. A subline is chosen when the
   connection opens, the first one that matches; already open connections stay on the old one when the list is replaced.
7. `match`: `domain`, `domain_suffix`, `ip_cidr`, `port`, `network` (`tcp`, `udp`), `every` (every
   N-th of those matching by the other fields), `share` (a fraction, from `seed`). Fields are combined with "and", values of one
   field with "or". The domain is taken from the destination or, if the router has already resolved it to an address, from the
   route metadata. Under a proxy `impair` sees only the proxy server, so selection by site
   works when `impair` sits above a node (a group member with a `detour` to the node). The `every` counter and
   the `share` generator are separate for each subline and start over when the list is replaced.
8. Datagrams: dropped when the queue is full, by `loss` (bursts by the Gilbert model), during an outage;
   delay jitter reorders them only with `reorder: true`.
9. Streams: data is neither lost nor reordered; a full queue and an outage at any stage delay
   writing and reading; the end of the carrier's stream and its read error reach the reader the same way,
   after `delay` and not during an outage; `loss` causes a connection stall of `stream_stall` on average every
   1448/`loss` bytes. `Close` returns immediately, reads and writes after it fail, and what was written
   before it (`Write`, `CloseWrite`) is delivered to the carrier in the background for no longer than 5 s (`flushLimit`), then the
   carrier is closed; what did not make it is lost. An outage with `reset` and closing the outbound break
   the connection immediately. Datagrams that have not left by `Close` are lost.
10. Dial waits while sending is cut (`up` or the whole line, at any stage) or a `stall` is in progress,
    but no longer than the outbound's `connect_timeout` (by default `C.TCPConnectTimeout`, 5 s), and
    fails on timeout. An outage on receive only does not prevent opening: the connection opens and
    receives nothing. An outage with `reset` rejects the dial immediately. A reset and a rejection return ECONNRESET with a
    reason: `link reset by schedule at …`, `by impair set`, `by sublink […]`.

**Time.**

11. `schedule` — entries `{"at": ..., "link_params": {...}}`, `{"at": ..., "sublinks": [...]}` or
    both parts at once; `sublinks` in an entry replaces the whole list. `at` ascending, from 0 to 168 h.
    `start`: `process` (from the creation of the outbound) or `first_use` (from the first traffic: a new
    connection or a piece of data in either direction on an already open one, whichever is earlier).
12. `schedule_repeat` is the length of a cycle: after it the schedule starts over; all `at` are less than it.
13. The event loop applies schedule entries and the `stall` boundaries of the outbound's line on time, whether there
    is traffic or not; an outage with `reset` happens at its own moment.

**Control and observability.**

14. Three `StartedService` commands (`with_lx_command`) by tag, the response is the state as JSON
    (`ImpairStatus.json`): `SetImpair` — an entry without `at`, applied now on top of the running
    schedule; `ScheduleImpair` — the line and sublines return to the config, the randomness generators
    restart from `seed` (the same scenario on the same traffic gives the same result), then the new list
    runs from the call (`now`) or from the first traffic (`first_use`), repeating by `repeat`; an empty
    list only returns to the config; `GetImpairStatus`. Requests are JSON in the config schema,
    validated by the same rules, an invalid one is rejected as a whole. Without `with_lx_impair` the commands
    answer `InvalidArgument`, without `with_lx_command` — `Unimplemented`. CLI — `sing-box api impair
    set|schedule|status`. In libbox — the `CommandClient` methods `SetImpair`, `ScheduleImpair`,
    `GetImpairStatus`, the response is an `ImpairStatus` object with JSON in the `Content` field (not a bare string:
    [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)).
15. Status: the template (`profile`, no key — no template) and the state of the outbound's line (`link_params`: `up`, `down`, `stall`),
    its counters, each subline with its `match`, the number of connections taken, its own state and
    counters, the position in the schedule (entries, applied, length and number of the cycle, whether it waits for traffic,
    how much has passed, when the next one is).
16. Log: WARN at start with a description of the line; INFO for every schedule entry and command; DEBUG on the
    start and end of a `stall`; `vary` is not logged; INFO with the counters on stop.
17. The outbound's `Close` is registered in the scope at the Initialize stage: stopping the core, including a
    restart inside the process (Android, the launcher, SIGHUP), stops the event loop, the datagram pumps
    and the connections; the counters are written once.

**Build.**

18. The `with_lx_impair` tag is part of `LX_TAGS` and of the AAR; without `type: impair` in the config the outbound does
    nothing. A build without the tag rejects `type: impair` with the error "rebuild with -tags with_lx_impair".
19. The hot path has no memory allocations per chunk of data and no timer per packet.

## 3. New-feature criteria (CONSTITUTION §3.1)

- **(a1) Needed.** The owner's request: a testing tool for the stands of load balancing, failover,
  chains and transports on live servers, including from a phone and a router, where netem cannot be installed without root and a kernel module.
- **(a2) Upstream does not provide it.** sing-box has no outbound that degrades the line; upstream does not include
  testing tools of this kind in its delivery.
- **(a3) Cheaper than the alternatives.** The alternative is netem with root and a kernel module on the client or on
  a separate machine on the path: unavailable on a phone and does not reproduce a scenario by `seed`. The cost to us is a new
  package and insertions into three upstream files (§4).
- **(b) Isolation.** A new package, new `*_lx.go` files, wiring through `include/*_stub.go` behind the tag.
- **(c) Spec Kit.** [FEATURE 020](../../FEATURES/020-IMPAIR/FEATURE.md) → this task.

## 4. Merge cost

| Upstream file | Edit | Marker |
|---|---|---|
| `include/registry.go` | 3 lines: a call to `registerImpairOutbound(registry)` in `OutboundRegistry()` next to the `chain` insertion | `lx:begin impair` |
| `cmd/internal/build_libbox/main.go` | 1 line: `with_lx_impair` in the AAR's `sharedTags` | `lx:begin impair` |
| `daemon/started_service.proto` (+ `*.pb.go`) | 3 RPCs and 4 messages inside the existing block | `lx:begin lx_command` |

Everything else is new files: the package `protocol/impair/`, `option/impair_lx.go`, `constant/impair_lx.go`,
`include/lx_impair.go`, `include/lx_impair_stub.go`, `daemon/started_service_impair_lx{,_stub}.go`,
`cmd/sing-box/cmd_api_impair_lx.go`, plus the `impair_profiles` field in the lx file `option/lx.go`. `go.mod` does not change: there are no new dependencies.
`constant/proxy.go` (`ProxyDisplayName`) is not touched: the Clash API shows `impair` as "Unknown",
which is enough for a testing outbound.

## 5. Acceptance criteria

1. `go build ./...` without tags — OK; `type: impair` is rejected with an error about the tag.
2. `go build -tags with_lx_impair ./...` — OK; `sing-box check` accepts a config with `impair`
   (both positions, `schedule`, `profile`) and rejects a wrong unit with a clear error.
3. `go vet` and `go test -race` of the `protocol/impair` package are green without the tag (model units: profiles and
   their change, sublines as a second stage, `every`/`share`, `schedule_repeat`, rejection of `[]`/`{}`) and with the tag
   (plus integration tests on loopback: UDP and TCP rate, delay, loss, outage, `reset`,
   dial timeout during an outage, `Close` in the scope, the chain `impair → impair`, the shared bottleneck,
   runtime control, config v2 through `box.New` with `lx.impair_profiles`, a subline by port and
   `false`). The command bridge in `daemon` — on a fake.
4. In upstream files — only the insertions from §4 behind markers, in a separate commit.

## 6. Removal condition

Upstream gets an outbound with the same purpose, or the feature is no longer needed by the stands. Then the package,
the `*_lx.go` files, the `include` pair, the insertions into `include/registry.go` and `cmd/internal/build_libbox/main.go` and the tag in
`LX_TAGS` are removed entirely.
