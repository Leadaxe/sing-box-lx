# PLAN: 097 — LAZY_WG_DEVICE_BUILD

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

Relies on the `lx.wg` block from [098](../098-LX_ROOT_CONFIG_BLOCK/PLAN.md): the keys
`lazy_build`, `build_max`, `build_overflow` are already parsed and validated, and the values
are available through `service.FromContext[*option.LXResolved](ctx)`.

## Files

| File | Tag | Contents |
|------|-----|-----------|
| `transport/wireguard/endpoint.go` | upstream, lx lines | `EndpointOptions.LazyDevice` (an lx field): `NewEndpoint` does not call `NewDevice`, stores the recipe (`deviceOptions`), `tunDevice == nil` from birth (already means `TornDown()`); `inet4/6Address` — from the option addresses, not from the device; `returnDevice` — a wrapper with a nil device that accepts `AttachReturn` before the first build (as `Rebuild` carries over `state`) |
| `transport/wireguard/endpoint_lazy_lx.go` | — | the lx logic of the lazy constructor moved out, if there are more than three lines in the upstream file |
| `protocol/wireguard/endpoint.go` | upstream, the lx idle-suspend block | `lazy bool`, `neverBuilt atomic.Bool`, `building atomic.Bool`; `Start`: under `lazy` the Start stage only resolves the detour ([SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)), PostStart does not build the device but sets `torndown=true, idleAsleep=true, started=false, neverBuilt=true`, `sleepSince=now`, `stampActivity`; `resumeOnDial(ctx)` — the rebuild path takes permission from the budget before `Rebuild()`; `IdleState()` for observability; `TeardownForBudget()` — a forced teardown of the victim |
| `protocol/wireguard/build_budget_lx.go` | — | `BuildBudget` (a registry of built endpoints, `max`, `overflow`, `cond`); `Acquire(ctx, self) error`: under `max` — there is room → ok; none → a victim (see the decisions) → its `TeardownForBudget()` → ok; no victim → `wait`: wait for a signal until the ctx deadline (or `buildWaitMax`), `build`: WARN and build over the budget; `Release(ep)` on teardown/close; `Built()`/`Snapshot()` for observability |
| `protocol/wireguard/build_budget_lx_test.go`, `endpoint_lazy_lx_test.go` | — | see the tests |
| `box_lx.go` (from [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)) | — | registers `*wireguard.BuildBudget` in the context when `build_max > 0` or `lazy_build` (a budget with `max=0` = no ceiling, but the registry is kept — it is needed for observability) |
| `adapter/idle_suspend_lx.go` | — | `ReachabilityReporter.SelectionRefs(tag) (manual, auto int)`; `IdleStateReporter { IdleState() IdleState }`, `IdleState{State string; IdleSince, SleepSince time.Duration}` with the strings `never_built` / `building` / `up` / `asleep` / `torn_down` |
| `daemon/started_service.proto` → `*.pb.go` | — | `GroupItem`: `string endpointState = 5; int64 idleSinceSeconds = 6;` (empty/0 for non-endpoints); regeneration `make -f Makefile.lx lx-proto`  |
| `daemon/started_service_command_lx.go` | `with_lx_command` | the `GetOutbounds`/`SubscribeOutbounds` builder fills the fields through `IdleStateReporter` |
| `experimental/libbox/command_client_command_lx.go` | — | `OutboundGroupItem` gets `EndpointState`, `IdleSinceSeconds` (gomobile: a string and an int64 in an object, not a bare string return, which kills the process, — [SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)) |
| `route/reachability_lx.go`, `route/idle_suspend_stub_lx.go` | `with_lx_idle_suspend` / stub | (on the 1.15 line the walk is upstream's `ReferenceManager`, the counting is in `route/reference_lx.go`) `walkReachable` counts incoming edges of two classes (`map[tag]refs{manual, auto}`: selector/root — manual; urltest/detour/chain/DNS detour — auto) alongside reachability, the same cache; `SelectionRefs`; the stub returns (0, 0) (it already rejects `lazy_build`/`build_max`, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)) |
| `docs-lx/lx-energy.md`, `.ru.md`, `lx-config.md`, `.ru.md`, FEATURE 008, changelog | — | lazy build, the budget, the states, "node not up ≠ dead" |

## Main decisions

- **A cold start = level 3 of [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md).** Nothing new in the state machine: a lazy
  endpoint is born in `torndown && idleAsleep`, and the first dial goes through the existing
  path `Rebuild → Start(false) → Start(true)`. The only difference from "fell asleep and
  was torn down" is the `neverBuilt` mark for observability and the absence of `NewDevice` in the
  constructor (otherwise the netstack of about 5.9 MB per node is still allocated at start).
- **The budget counts devices, not sleep.** "Built" = `tunDevice != nil` (levels
  0–2 of [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)). A level 1–2 wake-up (`Resume`) does not ask the budget — the node is already
  counted. Permission is needed only for `Rebuild` (level 3 → 0).
- **The victim is chosen by references (owner's decision 2026-09-24: "by references, not by traffic").**
  The candidates are built endpoints without live connections (`ActiveTCPFlows() == 0` and
  the `TransferTotals()` counters have not moved more than `idleSuspendTransferThreshold`
  since the previous budget sample — this is the "we do not break live ones" guard, not a rank), except the requester
  and those in `building`/`evicting`. Asleep and awake candidates are in one
  queue; the sleep flag is not a key. The victim is the candidate with the lowest priority:
  1. **the number of manual references** — how many edges lead into the node from a manual selector
     (its current `Now()`), plus the walk roots: `final` and the direct target of a routing
     rule (owner's decision 2026-09-24: "a two-pass sort");
  2. **the number of automatic references** — urltest (the pool/the selected one), the detour of another
     node, the `detour` of a DNS server, a chain hop — each counts +1;
  3. **the recency of the last access** — `IdleSince`, the time since the last dial
     through the node (nudged by the tick when traffic moves); the oldest first.
     Not "the age of falling asleep": awake candidates do not have it, and the queue is shared.
  Lexicographically, without summing: any number of auto references does not outweigh one
  manual one. The weight is per edge leading directly into the node, with no inheritance down the tree
  (selector → urltest → X gives X one auto reference). It is counted by the same walk that
  builds the reachable set (`walkReachable`; on the 1.15 line the walk published by `route/reference_lx.go`): incoming edges are counted before
  the visited check, a node is expanded once; the same cache (`reachCache`), given to the budget
  through `adapter.ReachabilityReporter.SelectionRefs(tag) (manual, auto int)`.
  Nodes with references are torn down only when there are no candidates with (0, 0) left
  (there is no strict immunity — otherwise with `build_max` lower than the number of selected
  nodes the requester would wait forever).
  Traffic does not take part in the ranking. No hysteresis by time (owner's
  decision): a freshly built node without references is a legitimate victim, urltest probes
  cannot wait for the sleep threshold (the `C.TCPTimeout` deadline).
- **Lock order.** `self.resumeMu → budget.mu (briefly) → victim.resumeMu`.
  A cycle is impossible: a torn-down endpoint is never a victim, and another's `resumeMu` is taken
  only by the requester on the rebuild path (that is, a torn-down one). The victim under its own
  `resumeMu` in `SuspendIfIdle`/`TeardownIfSlept`/`Resume` takes no foreign locks.
  The budget marks the victim `evicting` under `budget.mu`, so that two requesters do not pick
  the same one; after `TeardownForBudget` the mark is removed, `Release` wakes the waiters.
  The ranking runs under the requester's `resumeMu` and may run the router's walk, which takes
  the endpoint manager's lock. So whoever holds the endpoint manager's lock must not wait for an
  endpoint's `resumeMu` once lazy endpoints can dial: `Endpoint.Start` takes no lock on the
  `Started` stage, where it has no work. With the lock the start deadlocked (50 lazy endpoints,
  `build_max` 5), and without the cycle it still stalled for the whole budget wait.
- **`wait`** waits on a `sync.Cond`/channel until the dial's ctx deadline; the L3 forward path
  (`resumeOnDial` without ctx) gets `context.WithTimeout(w.ctx, buildWaitMax = C.TCPTimeout)`.
  The waking events: `Release` (teardown/close), an endpoint going to sleep
  (`SuspendIfIdle`), the end of another's `building`. A timeout → the dial error
  `lx idle: build budget exhausted (N built, none idle)`; the node is
  unavailable for urltest on this probe, not "dead forever".
- **`build`** — WARN `lx idle: build over budget N+1/N` and a build; over-budget
  endpoints are torn down first at the next `Acquire`.
- **`build_max` without `lazy_build`** is legal: devices are built at start (the
  behavior without `lazy_build`), and the ceiling starts to act from the first
  rebuild. To be documented.
- **Observability is a state, not an error.** `IdleState()` reads atomics without
  `resumeMu` (the snapshot may lag by a transition — acceptable). `building` — while
  `Rebuild+Start` run under `resumeMu`.
- **Chain clones ([SPEC 073](../073-CHAIN/SPEC.md))** are the same `*wireguard.Endpoint`, created with the same ctx →
  they register in the budget on their own; the tag for observability is the clone's tag.
- **Without the tag `with_lx_idle_suspend`** the keys are rejected by the stub ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)) — the lazy
  build code in `protocol/wireguard` always compiles but is unreachable.

## Upstream touch zone

`transport/wireguard/endpoint.go` (the constructor: the `LazyDevice` branch, ≤ 6 lines under a
marker; the rest is an lx file), `protocol/wireguard/endpoint.go` (inside the already
existing `lx:begin idle-suspend` block + the `resumeOnDial(ctx)` calls),
`daemon/started_service.proto` (two fields), `daemon/started_service.go` — do not touch
(the `SubscribeOutbounds` builder is upstream: the state fields are filled only by our
`GetOutbounds`; if LxBox needs the stream too — through a wrapper in an lx file, not by editing it).

## Tests

1. A lazy start: the `NewDevice` counter (through the replaceable `newDeviceFn` in the lx file
   of the transport) = 0 after `Start` of both stages; `IdleState() == never_built`.
2. The first dial: exactly one build; 10 parallel dials — one build; after that —
   `up`; `neverBuilt=false`.
3. `Close` before the first dial: no panic, no goroutine leak (a `goleak`-like
   check, as in `endpoint_start_close_race_lx_test.go`).
4. Budget N=2, three endpoints: the third build tears down the candidate with the lowest
   priority — a table: (manual, auto) = (1,0) / (0,2) / (0,1) / (0,0); one
   manual reference outweighs any number of auto ones; no inheritance through a nested
   group; recency on ties; an asleep node with a reference outlives an awake one without
   one; all with references — the one with the lowest pair is torn down; with live TCP flows on all — `wait` expires by ctx with an
   error, `build` builds with a WARN.
5. Lock order: two requesters at once + one victim — no deadlock
   (a test with a timeout); the manager's `Started` stage returns at once while an endpoint
   waits on the budget and ranks through the manager.
6. Observability: `GetOutbounds` returns `endpointState` for WG and empty for
   the others; the transitions `never_built → building → up → asleep → torn_down`.
7. An `lx-test` stand with 11 endpoints and `build_max: 3`: `sing-box run` under
   `with_lx_idle_suspend`, a urltest probe of all — no more than 3 built at once
   (by the log `rebuild ... by=dial` / `teardown ... by=budget`).

## Risks

- urltest probes with `wait`: K nodes with budget N go in waves; if a wave does not
  fit in `C.TCPTimeout`, the tail of the group is marked unavailable on this
  probe. A measurement on the emulator (§4 item 2 of the SPEC) decides whether a budget-aware
  probe queue is needed — a separate task, not this SPEC.
- Tearing down a node with a reference is possible only when there are no
  candidates without references: the next dial into it pays for a build. With
  `build_max` below the number of nodes in use the devices are rebuilt all the
  time; the docs warn about it, LxBox sets `build_max` only on probe sessions.
- A UDP/QUIC flow through an awake victim between counter samples: the window is
  one `Acquire`; the threshold is 4096 B per window. Accepted.
- `returnDeviceWrapper` with a nil device before the first build: sing-tun
  may call it before `AttachReturn` — check the nil safety of all methods.
- pb.go regeneration: protogen changes all files, compare the diff only on the
  two new fields.
