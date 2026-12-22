# SPEC: 024 — RUNTIME_LOOP_GUARD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [RESEARCH](../../FEATURES/011-RESEARCH/FEATURE.md)

| Field | Value |
|---|---|
| Type | F (feature) — protective guard |
| Status | W (wait) — deferred by the owner's decision 2026-07-06: the design is worked out and verified, not implemented in the core; the protection is on the UI side |
| Branch | *(none — no code is written in the core)* |
| Files | *(none — the core is not touched; if it returns to the core, the touch zone is listed in §8)* |
| Related | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) (CommandClient), [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md) (Connection.Detour), [SPEC 019](../019-URLTEST/SPEC.md) (urltest balancer), [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (idle-suspend reachability) |

Switching a selector through the API can close the outbound graph into a loop, and the first dial then
kills the whole core process. The spec is a design record: the sing-box-lx core is not changed by it.
The document records: (1) how the core behaves when the outbound
graph has a loop, (2) the full event model of a core guard that we worked out, (3) proof
(by adversarial review) that even a correct core guard is not watertight without
covering 6+ more mutation paths, and (4) the final decision — protection at the UI level
(LxBox).

The protection is implemented at the UI level: LxBox validates the selection before calling
`SelectOutbound` through `CommandClient`.
Target base: lx-1.14.

## Contents

- [1. Problem](#1-problem)
- [2. What we implement (the model) — and why it is deferred in the core](#2-what-we-implement-the-model--and-why-it-is-deferred-in-the-core)
- [3. How the core behaves today (reference baseline)](#3-how-the-core-behaves-today-reference-baseline)
- [4. The E1–E5 event model (the core design, for reference)](#4-the-e1e5-event-model-the-core-design-for-reference)
- [5. The race and its solution (topologyMu) — verified](#5-the-race-and-its-solution-topologymu--verified)
- [6. Why even the full core guard is not watertight (adversarial verdict: BREAKS)](#6-why-even-the-full-core-guard-is-not-watertight-adversarial-verdict-breaks)
- [7. Decision — protection at the UI level (LxBox)](#7-decision--protection-at-the-ui-level-lxbox)
- [8. The upstream touch zone if the guard returns to the core](#8-the-upstream-touch-zone-if-the-guard-returns-to-the-core)
- [9. Decisions made (log)](#9-decisions-made-log)
- [10. What is not in scope / deferred](#10-what-is-not-in-scope--deferred)
- [11. Verification (done at the design stage)](#11-verification-done-at-the-design-stage)

---

## 1. Problem

The core treats outbounds as a directed graph; edges come from
`Dependencies() []string` (`adapter/outbound.go:20`). A regular outbound → its
`detour` (one edge), a selector → all its members (`options.Outbounds`,
`protocol/group/selector.go:50`).

**A static loop is caught at startup.** `startOutbounds`
(`adapter/outbound/manager.go:96`) does a Kahn topological sort: a node starts
only when all its `Dependencies()` are started. If a pass makes no progress,
`lintOutbound` (`adapter/outbound/manager.go:147`) walks the not-yet-started
dependencies and returns, on a repeated tag in the path:

```
circular outbound dependency: sel1 -> sel2 -> sel1   (manager.go:153)
```

`box.Start()` → error, the instance does not come up. This covers both a static
`detour` and a loop with a selector link (a selector declares all members as
dependencies, so the cycle is visible regardless of `default`).

**A runtime loop is not caught.** `SelectOutbound`
(`protocol/group/selector.go:125`) applies the selection unconditionally — before
`s.selected.Store(detour)` there is neither a check that it reaches itself nor a hop
counter. The startup detection is not run again at runtime. The scenario:

1. a valid (acyclic) start;
2. through the Clash API / `CommandClient` the selectors are switched so that the active
   edges close up (`sel1.Now → vpn(detour=sel2)`, `sel2.Now → sel1`);
3. the next dial: `DialContext → DialContext → …` with no terminator;
4. **`fatal error: stack overflow`** — a Go runtime fatal, not caught by
   `recover()`, kills the whole process (the entire core, not one connection).

`Selector.DialContext` (`protocol/group/selector.go:161`) just forwards to the
selected node with no depth limit. The only `visited` guard in the fork is in the
detour-chain tracker ([SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md), `common/trafficcontrol/tracker.go:122`) — it is
metadata, not the dial path; it does not prevent a loop in dial.

## 2. What we implement (the model) — and why it is deferred in the core

**The model (an event guard).** Invariant: the active routing graph is acyclic.
An active edge is the one the dial will follow now: selector → `Now()`,
urltest(round_robin) → `ActiveTags()` (the whole pool; on the 1.15 line `poolReferences` in `References()`), urltest(legacy) →
`selectedOutboundTCP/UDP`, a regular outbound → its static `detour`.

Lemma: a cycle is completed by one mutation event
(the closing edge). If every event checks before the commit "do I reach myself down the
active edges" (`reachesDown(candidate, selfTag)`), the closing edge is never committed.
The walk goes down from the candidate; walking up (`ConsumersOf`) is redundant — the
closer catches the loop earlier than the victim. The dial path is not touched.

**Why deferred (owner's decision 2026-07-06).** The adversarial review (§6) showed that
even a correct core guard is not watertight without a wide rework: it covers
direct writes to the selection fields but misses the endpoint manager, `Remove`,
clash-mode, history side channels, and provably breaks on the divergence
between the pointer graph (which dial follows) and the tag graph (which the guard walks)
after a runtime `Create`. Closing all of this in the core = a wide delta against upstream
(rewrite selector/urltest to tag-resolve, a guard in two managers, a generation-aware
DetourDialer, converting fields to atomics), while in LxBox practice a loop is created
only by a selection that the app itself initiates. So the protection goes where the
edge is created — in the UI.

## 3. How the core behaves today (reference baseline)

| Phase | Trigger | Protection in the core | Behavior |
|---|---|---|---|
| Startup | Static `detour` loop | ✅ topological sort | `box.Start()` → `circular outbound dependency`, the start is rejected |
| Startup | Loop with a `selector` link | ✅ (selector = all members in `Dependencies()`) | Same |
| Runtime dial | Acyclic detour | ⚪ not needed | Normal, the recursion is finite |
| Runtime API | Loop via `SelectOutbound` after start | ❌ none | Valid start → dial → `fatal stack overflow`, the process crashes |

## 4. The E1–E5 event model (the core design, for reference)

`reachesDown(from, targetTag)` — a DFS over active edges from `from`, tags are
resolved live through `OutboundManager.Outbound()`, with a `visited` set;
returns true if `targetTag` is met. The dispatch is the same as in
`walkReachable` (`route/reachability_lx.go:115`): the `ActiveTags()` interface →
`adapter.OutboundGroup` (`Now()`) → `Dependencies()`. The order matters: urltest
implements `OutboundGroup` too, and falling through to `Dependencies()` for a group
would give false positives on diamonds. On the 1.15 line `walkReachable` is gone: the reachable set
is computed by upstream's `ReferenceManager` and published in `route/reference_lx.go`.

| # | Event | Edge commit | Guard | Reaction to a loop |
|---|---|---|---|---|
| E1 | `Selector.SelectOutbound(X)` | `s.selected.Store` (`selector.go:143`) | `reachesDown(X, self)` before Store | `return false` + warn in the log |
| E2 | `Selector.Start` cache restore | `s.selected.Store` (`selector.go:93`, bypassing E1) | the same check before Store | roll back to `default`/`tags[0]` + warn |
| E3 | urltest health check → `setSlots` | `setSlots` (`urltest_balance_lx.go:146`) | drop the loop tags from the occupancy plan (I/O stays outside the lock) | the tag does not enter the pool + warn (with anti-spam dedup) |
| E4 | urltest legacy `performUpdateCheck` | `selectedOutboundTCP/UDP` (`urltest.go:552/558`) | the same check before the assignment | keep the previous one + warn |
| E5 | `Manager.Create` (including replace) | a static edge, calls nobody | `lintOutbound` style: `reachesDown(dep, newTag)` for each dependency | `Create` → error, the node is not added |

**"Selection errors go to the log"** (an owner requirement): on a rejected E1/E2/E4 we
write `warn` and keep the previous valid state; on E3 a loop tag silently stays out of the
pool with a warn dedup (the health check is periodic, otherwise it would spam every tick);
on E5 — an error from `Create` (an external caller sees it as HTTP 400 / gRPC
InvalidArgument).

## 5. The race and its solution (topologyMu) — verified

**The race (TOCTOU).** Two events in different groups each check their own snapshot,
both see "acyclic", both commit, and together they close a loop. Example: in parallel
`sel1.Select(vpnA→sel2)` and `sel2.Select(vpnB→sel1)` — both checks pass, both
Store, a loop.

**The solution.** One topology mutex `topologyMu` on the Manager, held across the whole
pair [walk + commit] of each event E1–E5. Commits are linearized; the walk of
event k sees the commit of k-1. Induction: the graph is acyclic before commit k → walk k
sees the true active graph → the closing edge is always detected. The dial path
never takes `topologyMu` → zero cost on connections.

**Rejected alternatives:** optimistic (generation + rollback) — between the commit
and the rollback the loop exists, a dial in the window crashes; per-group locks —
the loop is cross-group, local locks do not linearize cross-group commits.

**Deadlock verdict: HOLDS** (the adversary could not build an inversion) under four
conditions confirmed by the lock inventory:
1. The order is `topologyMu` outer, `{m.access, b.access, g.access, endpointMgr,
   resumeMu}` inner leaves; `topologyMu` is not reachable from under any inner lock.
2. `onChange` after `setSlots` stays lock-free (currently an atomic store,
   `urltest_balance_lx.go:152-157`); it must never call route locks.
3. The network I/O of URL tests stays outside `topologyMu`: under the lock only
   [the plan filter + `setSlots`]. `balancePoolFirstLive`
   (`urltest.go:691`) is the only place that needs to be split into phases (the I/O
   `:604/:647` is interleaved with building the plan); reuse the pure planner
   `planFirstLivePool` (`urltest_balance_lx.go:245`).
4. Fix the existing inversion: PostStart holds `g.access` through
   `seedPool→setSlots` (`urltest.go:360-366`) — take `topologyMu` in PostStart
   before `g.access`, not at the `setSlots` layer.

Post-commit side effects (`cacheFile.StoreSelected` — a bbolt disk write `selector.go:148`;
`Interrupt`; `NotifyUpdated`) are moved after releasing `topologyMu`.

## 6. Why even the full core guard is not watertight (adversarial verdict: BREAKS)

Three attacking agents (deadlock / TOCTOU / false positives). **False positives:
HOLDS** — no legitimate configuration is rejected falsely (diamonds, shared
chains, over-approximation of the pool are all correct; an implementation trap: `reachesDown`
lives in `adapter/outbound`, so it cannot type-assert `*group.Selector` because of an
import cycle → interface dispatch only). Deadlock: HOLDS with the fixes of
§5. But TOCTOU: BREAKS along two independent axes:

**(A) A coverage hole — the set E1–E5 is not complete.** Outside the set (verified):
1. **endpoint Manager.Create/Remove** (`adapter/endpoint/manager.go:120/97`) —
   WG/AWG endpoints are hot-replaced with the same replace semantics, carry
   `Dependencies()`, and `Outbound()` falls through to `m.endpoint.Get`
   (`manager.go:208`) → endpoints are equal nodes of the graph, but E5 does not cover them.
   **Critical:** the round_robin pool resolves tags live per dial → a loop through an
   endpoint would execute with no staleness. Fix: E5 verbatim on the endpoint manager +
   registering the endpoint deps in `dependByTag`.
2. **outbound Manager.Remove** — reassigns `m.defaultOutbound` to
   `outbounds[0]` (`manager.go:249-254`) before checking `dependByTag`; a rejected
   Remove still unmaps the tag → the walk under-approximates. Fix: check
   `dependByTag` first, mutate after.
3. **clash-mode switch** (`clashapi/server.go:218`) — changes a rule→outbound edge
   (routers are not cycle nodes, low risk).
4. **URL-test history side channels** (`clashapi/proxies.go`, dial-error deletes
   `urltest.go:243/269`) — in the cold-start window (the pool is empty, `selectedOutbound*` is nil)
   the effective edge is recomputed per dial from history with no Store event.
   Fix: model a group with a nil/empty committed edge as having active
   edges to all members (a safe over-approximation in the cold window).

**(B) A soundness hole — pointer graph ≠ tag graph.** The race claim proves
the acyclicity of the tag graph, but the dial follows the pointer graph
(`selector.selected` / frozen urltest slices / `sync.Once` DetourDialers),
which diverges from the tag graph after any `Create` replace. Verified staleness
(§ below): after a replace three holders go stale —
(1) `DetourDialer` (`common/dialer/detour.go:52-77`) resolves the tag once, lazily,
and caches the pointer and the error forever;
(2) `Selector` (`selector.go:77-84`) snapshots the members into `s.outbounds` at Start,
`SelectOutbound`/`DialContext` use only the cache;
(3) urltest legacy freezes `[]adapter.Outbound` at Start (`urltest.go:82-91`),
and `testNodes` (`:518`) health-checks the new object by the live tag while
traffic goes to the old pointer.

The adversary gives a concrete two-`Create` sequence in which all of E1–E5
pass, the live tag graph is provably acyclic, and the first dial through a selector
recurses into a stack overflow. **The induction "the walk sees the current graph" is false
as stated** — it holds only for tag edges. Fix: make the dial graph = the tag graph
(selector/urltest legacy store tags and resolve per dial — a pattern already proven
by the [SPEC 019](../019-URLTEST/SPEC.md) balancer `urltest.go:195-201`, the cost is one map lookup per
connection) + a generation-aware DetourDialer.

**A limit of both scenarios:** they require a runtime call of
`Manager.Create`, of which there is none in the tree right now. The very existence of E5
shows that a runtime `Create` is in the design's threat model, so the guard must
work there too, and there it breaks.

## 7. Decision — protection at the UI level (LxBox)

An edge is created by a selection; selections in LxBox are initiated by the app. So the
validation goes in the app before calling `SelectOutbound` through `CommandClient`:

- before applying a selection, LxBox builds the active graph from the data the core already
  serves (`GetGroups`/`GetOutbounds` — [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md); `Connection.Detour` — [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md)) and
  checks `reachesDown(candidate, selfTag)`;
- on a loop it does not call `SelectOutbound` and shows the user that the selection
  creates a loop;
- the core stays a minimal delta against upstream.

**Residual risks of the UI approach (accepted):**
1. **urltest auto-switch** — the health check changes the pool inside the core, the app is
   not in the loop. In practice it does not close a loop: the closing edge is the *selection of a member*
   that leads back, while auto-switch selects by latency among already
   configured members; if the config is statically acyclic (guaranteed by the startup
   `lintOutbound`), auto-switch creates no new back edges.
2. **cache restore when the config changed between launches** — the core restores the
   selection from the cache (`selector.go:93`) with no check; if the config changed, the selection could have become
   a loop. Mitigation: LxBox clears/validates the saved selection when loading
   the profile.
3. **Direct Clash REST bypassing LxBox** (an external dashboard via `with_clash_api` on
   desktop — see [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) §3.4) — the UI guard does not cover it;
   on this path there is no protection, the core will crash. Acceptable: a desktop scenario,
   an expert user.

## 8. The upstream touch zone if the guard returns to the core

An estimate for a future decision (not applied now):

- **New (lx-owned):** `adapter/outbound/loop_guard_lx.go` (`reachesDown` +
  `topologyMu` wrappers), `protocol/group/loop_guard_lx.go` (the E1–E4 hooks).
- **Changed upstream (under `lx:begin/lx:end`):** `adapter/outbound/manager.go`
  (E5 + `topologyMu` + the Remove reorder), `adapter/endpoint/manager.go` (E5 on
  endpoints), `protocol/group/selector.go` (E1/E2 + tag-resolve),
  `protocol/group/urltest.go` (E3/E4 + the phase split of `balancePoolFirstLive` +
  the `selectedOutbound*` fields → `TypedValue`), `common/dialer/detour.go`
  (generation-aware invalidation).
- **Build tag:** `with_lx_runtime_loop_guard` + `*_stub_lx.go` (per CONSTITUTION
  §3.2), because compilable machinery is added.

That is ~6 upstream files and a rewrite of the dial resolve in two groups — which is
the reason to defer in favor of the UI.

## 9. Decisions made (log)

1. **The guard goes down, not up.** `reachesDown(candidate, self)` at the mutation point; a walk
   up through `ConsumersOf` is rejected as redundant (the closer catches the
   loop earlier than the victim).
2. **`topologyMu` linearizes [walk+commit], no optimistic rollback.** Rollback
   is rejected: in the commit↔rollback window the loop is real, the dial crashes.
3. **The dial path is not touched.** The check only in edge-change events, not on the
   connection → zero overhead on dial. Confirmed by the lock inventory (dial takes
   only an atomic/`b.access`/one `m.access.RLock`).
4. **The core implementation is deferred, the protection goes to the UI** (2026-07-06, owner). Reason:
   the adversarial verdict BREAKS for a core guard without covering the endpoint manager,
   Remove, history side channels and without removing the pointer/tag divergence —
   a wide delta against upstream; in LxBox a loop is created only by an app-initiated
   selection.
5. **E5 static-only asymmetry.** The core E5 would check only the active graph;
   a `Create` with a static-only cycle (through a non-selected member) would pass at
   runtime but fail `lintOutbound` at the next restart. Acceptable to
   document (irrelevant in the UI approach).

## 10. What is not in scope / deferred

- The implementation in the core is deferred (this document; on return — §8 as
  the starting point, §5–6 as the list of mandatory fixes).
- Coverage of direct Clash REST bypassing LxBox — out of scope of the UI approach (§7 risk 3).
- The generation-aware DetourDialer, tag-resolve in selector/urltest legacy — needed
  only for the core path, not done here.

## 11. Verification (done at the design stage)

Not unit tests (there is no code) but an adversarial review of the design (a 7-agent workflow,
verified against the tree at commit `8dc7e2ff`):

- **Facts:** staleness (3 stale holders after a replace), the lock inventory (a flat
  set of leaf locks, the only inversion is PostStart/`g.access`), completeness of the
  mutation points (E1–E5 is not complete: +endpoint manager, +Remove, +clash-mode,
  +history), doc conventions.
- **Attacks:** deadlock → HOLDS (with the fixes of §5); false positives → HOLDS
  (no false rejections); TOCTOU → BREAKS (a coverage hole + pointer/tag
  soundness).

This result is the rationale for decision §9.4: a single check in `SelectOutbound` is not enough for a core guard, it needs
all the fixes of §5–6.
