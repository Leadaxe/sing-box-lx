# SPEC: 136 — REFERENCE_MANAGER_START_MUX_LOCK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (removal condition)

| Field | Value |
|------|----------|
| Type | B (bug) — the upstream `ReferenceManager` (`fd9a076d2` → `07130365d` → `813ddfa98`, in the fork since lx.12) blocks `Box.Start` on someone else's mutex |
| Status | D (done) — released in `v1.14.3-lx.22`; 2026-10-19: a `// lx:` block in `route/reference.go`, the unit test red before the fix and green after (including `-race`), the build under `LX_TAGS` passes; not run on the reporter's device; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | — (the `route` core) |
| Source | [issue #49](https://github.com/Leadaxe/sing-box-lx/issues/49): Android (libbox), 55 outbounds + 6 endpoints, 13 groups, two `vless` + ws + TLS + `multiplex`; goroutine dumps once a second over the whole `Starting` window |
| Related | [019](../019-URLTEST/HISTORY.md#task-019) · [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109) (the CONSTRAINT about `References()` in [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)), [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (the same class: one node stops the process lifecycle) |

`Box.Start` takes 10–16 s at the `Started` stage: the core's start waits until one
arbitrary URL test through a mux outbound finishes (or times out).

## 1. Cause

Two upstream details add up to one lock:

1. `route/reference.go`, `ReferenceManager.Start` (the `Started` stage) calls `m.update()`
   synchronously. It walks all outbounds and gives `SetKeepIdleConnections(false)` to each one
   nobody references. For `vless`/`vmess`/`trojan`
   with `multiplex` this goes into sing-mux `Client.SetKeepIdleConnections` →
   `Client.CloseIdleConnections` → `c.access.Lock()`.
2. sing-mux `client.go`, `Client.offer` takes `c.access` for the whole `offerNew()`,
   that is, for a full network dial (TCP + TLS + WebSocket upgrade, the `TCPTimeout` timeout). The
   groups' URL test starts at `PostStart`, before `Started`, and the very first probe through a
   mux outbound holds `access` for the duration of the network dial.

As a result, `Started` waits for the handshake of a remote node. On Android the tunnel hangs in
`Starting` all this time; the other URL tests of the same node stand in the queue behind the same
lock (`offer`). The dump stack is in issue #49, the start is in the same place
(`route/reference.go:94` → `sing-mux/client.go:322`) on every snapshot.

Before this task the file `route/reference.go` had no lx markers.

## 2. Fix

`route/reference.go`, `ReferenceManager.Start`, the `// lx: SPEC 136` block: the first
`update()` is taken off the start path and runs in the same goroutine as
`loop()`, before it:

```go
go func() {
	m.update()
	m.loop()
}()
```

What does not change because of this:

- **`update()` stays single-threaded.** `loop()` is the only other
  caller; both calls go sequentially in one goroutine, the maps
  `keepIdle` and `unreferencedTransports` belong to it alone.
- **Signals are not lost.** The `subscriber` is created and subscribed to the hooks
  (`urltest.HistoryStorage`, `clashmode.Manager`) before the goroutine starts; the subscription
  buffer is 1, `Emit` is non-blocking, so an event that arrives during the
  first `update()` will wait for `loop()`.
- **The public `ReferenceManager.CloseIdleConnections()`** (manual closing of idle
  connections, `Box.CloseIdleConnections` ← libbox
  `CloseConnections`) does not read the manager's state: it walks the outbound and DNS
  transport managers directly. No synchronization is needed.
- Closing: `scope.Add(m.subscriber.Close)` closes `done`, `loop()` exits.
  If at the moment of closing the first `update()` is still standing on someone else's lock, the goroutine
  will live until it is released and exit by itself; it does not hold `Box.Start`.

What changes: idle connections of unused outbounds are closed
a moment after `Box.Start` returns, not before it. This is an optimization, it has
no consumers that need the guarantee "already closed by the end of `Start`".

**Wakes first (2026-12-28).** A pass gives all its orders to wake, then its orders to close: `applyKeepIdle` and the
reset of an unreferenced DNS transport put the closes off to the end of the pass (`runSleepsLx`,
`route/reference_hold_lx.go`). Otherwise a close that waits on the lock of one node holds up the wake of
the nodes after it in the config. A pass that comes after a close that hangs still waits for it.

The cause in sing-mux (`offer` under a lock for the duration of a dial) stays:
a fifth fork submodule is not created for this, and we do not propose it to upstream (ban).
Its side effect — a queue of parallel streams behind one slow
dial at runtime — is not removed by this task.

## 3. Removal condition

The fix is removed when upstream sing-box stops calling `update()` on the start path of
`ReferenceManager.Start` (for example, moves it into `loop()` itself) or sing-mux
stops holding `Client.access` over `offerNew()` (reserving a slot under the
lock, dialing without it). Either of the two is enough. On a merge: a conflict in
`ReferenceManager.Start` = check against §2; a sing-mux bump = look at `offer`.

## 4. Verification

- `route/reference_start_lx_test.go`, `TestReferenceManagerStart_doesNotWaitForKeepIdle`:
  a fake outbound whose `SetKeepIdleConnections` blocks on a channel, in a
  context with stub managers; `Start(Started)` must return within a second
  while the call is still blocked, and the call itself must arrive with `keep=false`.
  Before the fix — red (`Start(Started) blocked …`), after — green, `-race`,
  `-count=3`.
- The same file, `TestReferenceManagerUpdate_wakesBeforeSleeps`: a close that hangs, a needed outbound after it in
  the config gets its order all the same.
- `go test ./route/...` under `LX_TAGS` — green; `make -f Makefile.lx lx-build` —
  passes.
- Live: on the reporter's config (issue #49) `Starting → Started` without a
  multi-second pause; in a dump at start there is no `ReferenceManager.Start` under
  `sync.Mutex.Lock` in `sing-mux.(*Client).CloseIdleConnections`. Up to the reporter.

## 5. Files

- `route/reference.go` — `Start`: the first `update()` in a goroutine before `loop()`, `applyKeepIdle`: the closes put off (`// lx: SPEC 136`)
- `route/reference_start_lx_test.go` — the regression test (new)
