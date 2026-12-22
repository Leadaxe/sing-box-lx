# SPEC: 016 — CONNECTIONS_MAP_MUTEX

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — core debt: data race → fatal |
| Status | C (complete) — `sync.Mutex` added to `Connections`, the race test is green under `-race` |
| Priority | High — caused a `fatal error` and an abort of the whole process with ≥2 `CommandConnections` subscribers |
| File | `experimental/libbox/command_connections.go` |
| Related | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) |

With two `CommandConnections` subscribers on one `*Connections` the core crashed with a `fatal error`:
the methods of the class read and wrote a shared map without a mutex. The mutex is added. The LxBox §170
client workaround (per-client accumulators) stays the standard scheme for consumers of different speed and filter.

## Contents

- [Implementation (Fixed)](#implementation-fixed)
- [Symptom](#symptom)
- [Root cause](#root-cause)
- [Why the race showed up](#why-the-race-showed-up)
- [Client workaround (already done, does not replace the core fix)](#client-workaround-already-done-does-not-replace-the-core-fix)
- [Proposed core fix](#proposed-core-fix)
- [Verification](#verification)
- [Client-side reference](#client-side-reference)

## Implementation (Fixed)

`Connections` has `access sync.Mutex`, in `// lx:` blocks. The three methods that touch the
map run under it: `ApplyEvents`, `Get`, `Query`. None of them calls another, and `Get` and
`Query` return copies, so nothing leaves the lock.

Verification: `experimental/libbox/command_connections_race_lx_test.go` —
`go test -race -run TestConnectionsConcurrentAccess`: two writers `ApplyEvents`, readers `Get`
and `Query` on one `*Connections`.

The sections below describe the accumulator of the 1.14 line, where the race was found; how it
came back on 1.15 is in [HISTORY.md](HISTORY.md).

## Symptom

With two simultaneous subscribers to `CommandConnections` (for example a client with
the Stats screen open + a profiler client, both listening to the connections stream)
the process crashed:

```
fatal error: concurrent map iteration and map write
goroutine ... [running]:
libbox.(*Connections).ApplyEvents(...)
    experimental/libbox/command_types.go:170
... WriteConnectionEvents → handleConnectionsStream
```

→ `SIGABRT`, the whole process dies (on the host app — the whole Android process).

## Root cause

`Connections` (command_types.go:115) holds shared mutable state
without any synchronization:

```go
type Connections struct {
    connectionMap map[string]*Connection  // ← map, read+written
    input         []Connection
    filtered      []Connection
    filterState   int32
    filterApplied bool
}
```

The methods that read/write this state are called from different goroutines (one
per gRPC subscriber of `handleConnectionsStream`), but are not protected:

| Method | Lines | Access to connectionMap/input/filtered |
|---|---|---|
| `ApplyEvents` | 129-179 | writes the map (142/157), recreates it (134), deletes, iterates the map (170) |
| `evictClosedConnections` | 181-190 | iterates + deletes from the map (182/187) |
| `FilterState` | 192-212 | reads input, writes filtered |
| `SortByDate/Traffic/TrafficTotal` | 214-252 | sorts filtered in place |
| `Iterator` | 254+ | reads filtered |

When subscriber A iterates `connectionMap` in `ApplyEvents` (range at :170),
and subscriber B writes to the same map at the same time (:142), the Go runtime detects
`concurrent map iteration and map write` and raises a `fatal error` (not catchable,
not `recover()`-able).

Every core CommandClient subscriber gets its own `WriteConnectionEvents` callback
→ if the facade/host shares one `*Connections` between subscribers, the race
is unavoidable with ≥2 active consumers.

## Why the race showed up

Before the CommandClient migration, real hosts had at most one consumer
listening to the connections stream. When a second one appeared (LxBox §168 started profilerClient
in parallel with screenClient), the race became reproducible in ~20s under traffic
(device CPH2411/Android15).

## Client workaround (already done, does not replace the core fix)

LxBox §170 split the accumulator per client: a separate `*Connections` for each
subscriber (`screenAccumulator` + `profilerAccumulator` in `BoxCommandClient.kt`)
→ two independent maps, the goroutines do not intersect. This removes the crash for the two
known consumers, but:
- it does not fix the race class itself in the core;
- a third `CommandConnections` consumer (or any host that shares one
  `*Connections`) brings back the `fatal error`;
- it duplicates state (each client holds its own copy of connectionMap).

## Proposed core fix

Add a `sync.Mutex` (or `RWMutex`) to `Connections` and wrap in it all methods
that touch `connectionMap`/`input`/`filtered`/`filterState`:

```go
type Connections struct {
    access        sync.Mutex
    connectionMap map[string]*Connection
    input         []Connection
    filtered      []Connection
    filterState   int32
    filterApplied bool
}

func (c *Connections) ApplyEvents(events *ConnectionEvents) {
    c.access.Lock()
    defer c.access.Unlock()
    // ... the existing body ...
}
// likewise: evictClosedConnections (or call it under the already-held lock from
// ApplyEvents — it is private), FilterState, SortBy*, Iterator snapshot.
```

`Iterator()` hands the `filtered` slice outward — under the lock make a
copy for the iterator, so that the consumer does not hold the lock during the walk and does not
read a slice mutated by a parallel `ApplyEvents`.

After the core fix, the LxBox §170 client workaround can be simplified back to one
shared accumulator (optional — the current per-client one is correct too).

## Verification

- Race detector: `go test -race` with two goroutines running `ApplyEvents`
  and `Iterator()` on one `*Connections`.
- Integration: two CommandClient subscribers of `CommandConnections` under traffic
  for >60s — no `fatal error: concurrent map`.

## Client-side reference

LxBox: `docs/spec/tasks/170-connections-accumulator-per-client-race.md`,
`BoxCommandClient.kt` (screenAccumulator/profilerAccumulator).
