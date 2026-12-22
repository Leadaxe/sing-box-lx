# SPEC: 017 — CONNECTION_DETOUR_CHAIN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — extension of connection metadata |
| Status | C (complete) — implemented and shipped |
| Priority | Medium — UI: show the real physical path of the packet |
| Core files | `common/trafficcontrol/tracker.go`, `daemon/started_service.go`, `daemon/started_service.proto`, `experimental/libbox/command_types.go` |
| Related | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) · [SPEC 016](../016-CONNECTIONS_MAP_MUTEX/SPEC.md) |

## Contents

- [Task](#task)
- [Root cause: this is upstream's design, not a bug](#root-cause-this-is-upstreams-design-not-a-bug)
- [The data is already in the core](#the-data-is-already-in-the-core)
- [Why the resolution must be in the core, not in LxBox](#why-the-resolution-must-be-in-the-core-not-in-lxbox)
- [Decision: a separate `Detour` field, `Chain` untouched](#decision-a-separate-detour-field-chain-untouched)
- [Detour-walk algorithm (sketch)](#detour-walk-algorithm-sketch)
- [Acceptance criteria](#acceptance-criteria)
- [Client-side reference](#client-side-reference)

## Task

Before this task the `chain` of a connection gave the routing chain (`selector → … → chosen
outbound`), but did not unfold the `detour` tail of the outbound itself. The real path
of the packet:

```
rule → vpn-1(selector) → [BL]-3(node) → WARP(detour) → internet
       └──────── chain gives up to here ────────┘ └─ NOT in chain ─┘
```

The UI needs the full physical path. It has to be exposed to the client (LxBox) without breaking the
existing semantics of `chain` and the Clash API.

## Root cause: this is upstream's design, not a bug

The chain-building loop in `newTrackerMetadata` (`common/trafficcontrol/tracker.go:84-97`)
unfolds the chain only through `OutboundGroup` and stops at the first
non-group:

```go
for {
    detour, loaded := m.outbound.Outbound(next)
    if !loaded { break }
    chain = append(chain, next)
    outbound = detour.Tag()
    outboundType = detour.Type()
    outboundGroup, isGroup := detour.(adapter.OutboundGroup)
    if !isGroup { break }          // ← final outbound; detour is NOT read
    next = outboundGroup.Now()
}
```

`Now()`/`All()` are methods of the `OutboundGroup` interface (`adapter/experimental.go:127-131`);
a plain outbound does not have them. On `isGroup == false` the loop ends: there is nowhere
to take the next step from. `break` marks the exit beyond the group interface.

By design, `chain` answers the question "how routing chose the final outbound"
(group dynamics, the Clash contract), while the `detour` of a plain outbound is a transport detail
(`common/dialer/detour.go:19-21`: the field `DetourDialer`, resolved lazily on the first
`Dial`). Upstream deliberately does not mix these two axes, so the detour tail
is not part of the `chain` model.

## The data is already in the core

Every `Outbound` has `Dependencies() []string` (`adapter/outbound.go:20`). For a
plain outbound with a `detour` it returns exactly `[detour-tag]` — this is visible in the
constructor `NewAdapterWithDialerOptions` (`adapter/outbound/adapter.go:23-29`):

```go
var dependencies []string
if dialOptions.Detour != "" {
    dependencies = []string{dialOptions.Detour}
}
```

Semantics by node type (checked against all `protocol/*/outbound.go`):

| Node | constructor | `Dependencies()` |
|---|---|---|
| plain outbound (vless/trojan/ss/wg/…) | `NewAdapterWithDialerOptions` | `[detour]` or empty |
| group (selector/urltest) | `NewAdapter(…, options.Outbounds)` | **group members**, not the detour |
| block / dns | `NewAdapter(…, nil)` | empty |

`Dependencies()[0]` for a non-group is the detour (zero/one element,
there are no composite transports). For a group, you cannot walk `Dependencies()` — it holds the members;
a group is resolved through `Now()`.

`Dependencies()` is already used by the core for topological start
(`adapter/outbound/manager.go:103`), the cycle detector (`:124`) and the reachability
walk (`route/reference.go`) — this is an internal graph
of detour edges. The detour link is not exposed outward (chain/GetGroups/GetOutbounds).

## Why the resolution must be in the core, not in LxBox

A `detour` can lead into a group: `[BL]-3 --detour--> some-selector --Now()--> WARP`.
The active node of such a tail is the runtime `Now()` of the group, which switches. To
assemble the path on the client, LxBox would have to glue three sources (the connection's `chain` +
`Dependencies` from GetOutbounds + `Now()` from GetGroups), and between these calls the group
may switch → the client would show a path that never existed (distributed-state
reassembly).

`newTrackerMetadata` holds a consistent snapshot: `Now()` of all groups is taken at one
moment, when the tracker is created. So the detour tail is resolved there, atomically. The cost is
one-time (at connection creation), not on every subscription tick.

## Decision: a separate `Detour` field, `Chain` untouched

`Chain` stays byte-for-byte upstream (the route: groups + the final outbound).
The new field `Detour []string` carries the transport tail of the final outbound, unfolded
by the same rule as the main loop (group → `Now()`, otherwise → detour), with a guard
against cycles.

```
Chain  = ["[BL]-3", "vpn-2", "vpn-1"]   // route — untouched (N selectors + node)
Detour = ["WARP"]                        // transport tail — a separate axis
```

`Detour` is an array: a detour can be a chain (`node → WARP → …`) and/or contain
a group with its active node. In practice 1, rarely 2 hops.

### Edit points

1. **`common/trafficcontrol/tracker.go`** — the field `Detour []string` in `TrackerMetadata`;
   in `newTrackerMetadata`, after leaving the upstream loop, unfold the detour tail
   of the final outbound (an lx block; `chain`/`outbound`/`outboundType` are not touched).

2. **`daemon/started_service.proto`** — `repeated string detourList = 23;` in
   `message Connection` (additive, after `processInfo = 22`); regenerate with `make proto`.

3. **`daemon/started_service.go`** — `DetourList: metadata.Detour` in `connectionToProto`
   (next to `ChainList: metadata.Chain`, ~`:964`).

4. **`experimental/libbox/command_types.go`** — the field `Detour []string` in `Connection`
   (on the 1.14 line the getter `Detour() StringIterator`), the mapping from gRPC `conn.DetourList`.

5. **LxBox** — read `connection.Detour()` (separately from `Chain()`). The client glues
   nothing.

The Clash API (`experimental/clashapi/connections.go`) and the upstream loop are not touched.

### Channel

`Detour` travels in the hot stream `SubscribeConnections` (tick ~1s,
`daemon/started_service.go:709`) next to `ChainList`. The resolution is computed once at
connection creation (read from the ready `TrackerMetadata` on each tick), and on the wire it is
+1 short list of tags (usually 1 element) per connection. It needs no second channel/subscription —
unlike the variant "`Dependencies` in GetOutbounds + a live group graph".

## Detour-walk algorithm (sketch)

After the upstream loop, `detour` points to the final non-group outbound:

```go
// lx: unfold the detour tail of the final outbound into a separate field
var detourChain []string
cur := detour                       // final outbound from the upstream loop
seen := map[string]bool{next: true} // next = tag of the final outbound
for {
    deps := cur.Dependencies()
    if len(deps) == 0 || seen[deps[0]] { break }
    step, ok := m.outbound.Outbound(deps[0])
    if !ok { break }
    detourChain = append(detourChain, deps[0])
    seen[deps[0]] = true
    // a detour can lead into a group — descend to the active node
    if g, isGroup := step.(adapter.OutboundGroup); isGroup {
        now := g.Now()
        if now == "" || seen[now] { break }
        nb, ok := m.outbound.Outbound(now)
        if !ok { break }
        detourChain = append(detourChain, now)
        seen[now] = true
        cur = nb
        continue
    }
    cur = step
}
// Detour: detourChain   // order node→outward
```

**Order of elements (fixed in the implementation):** `Detour` goes from the final
outbound outward (`["WARP", …]`), `Chain` after `common.Reverse` goes from the final
outbound to the rule (`["[BL]-3", "vpn-2", "vpn-1"]`). Both start with the final
outbound node: `Chain[0]` = `[BL]-3`, `Detour[0]` = its immediate detour `WARP`.
The full physical path from the node outward for LxBox = `Chain[0]` ⊕ `Detour`. `Chain` itself
is not reversed to match `Detour` — the semantics of `Chain` stay upstream.

## Acceptance criteria

- `Chain` is identical to upstream (Clash API `/connections` and gRPC `ChainList` did not change).
- `Detour` contains the detour tail: for `node → WARP` = `["WARP"]`; for a detour into a group —
  the group tag + its active `Now()`.
- A detour cycle (theoretical `a→b→a`) does not loop (seen-guard).
- `block`/`dns`/no-detour outbound → `Detour` is empty.
- proto additive: old clients that do not know field 23 keep working.
- gofmt is clean on all touched lx files.

## Client-side reference

LxBox: add reading of `connection.Detour()` to the connection model and render the
full path next to `chains`.
