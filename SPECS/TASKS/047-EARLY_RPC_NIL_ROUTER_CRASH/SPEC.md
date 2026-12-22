# SPEC: 047 — EARLY_RPC_NIL_ROUTER_CRASH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream startup race, root cause proven by a crash dump from a device |
| Status | C (complete) — root cause proven by a crash dump plus red/green unit tests; remaining: field check after the AAR. Sync [095](../051-UPSTREAM_MERGES/HISTORY.md#sync-095): upstream registers the interface callback only in `Start` ("Bind network reset dispatch to manager lifecycle"), our `started` flag is removed; the nil gate in `ResetNetwork` stays |

Before the fix a `ResetNetwork` that arrived over the command protocol in the window between
the creation of `Box` and its start crashed the whole process with a
nil-pointer panic: the `NetworkManager` fields are not assigned yet. The call
gate checked `Box() != nil`, but `Box` stops being nil when it is created, not
when it is ready.

The fix gates early RPCs by service status (`ServiceStatus_STARTED`), as
`URLTest` and all our lx RPCs already do, plus an early nil guard in
`ResetNetwork` itself.

Build tag: none (the fix is unconditional). Scope: client-only.

## Contents

- [1. Problem](#1-problem)
- [2. Evidence](#2-evidence)
- [3. Requirements](#3-requirements)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. Boundaries](#5-boundaries)
- [6. Removal condition](#6-removal-condition)

---

## 1. Problem

Report (Telegram, 2026-08-03): "the app crashed". Crash bundle from a device,
core `1.14.0-lx.19-rc.3`, `go1.26.5, android/arm64`:

```
panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x50 ...]

goroutine 1942 [running, locked to thread]:
route.(*NetworkManager).ResetNetwork(0x7c949da600)
    route/network.go:485 +0x1a0
experimental/libbox.(*CommandServer).ResetNetwork(...)
    experimental/libbox/command_server.go:265 +0x34
main.proxylibbox_CommandServer_ResetNetwork(...)
```

`route/network.go:485` is `r.router.ResetNetwork()`, the last line of the
method. `addr=0x50` is a nil-pointer dereference with a field offset, that is,
`r.router == nil`.

### 1.1 Root cause: the RPC outruns the start of the box

`NetworkManager.router` is assigned once, at the
`StartStateInitialize` stage ([route/network.go:143](../../../route/network.go)):

```go
case adapter.StartStateInitialize:
    r.router = service.FromContext[adapter.Router](r.ctx)
```

The stage is dispatched by `Box.preStart` ([box.go:560](../../../box.go)).
Before it the field is nil, and no gate inside `NetworkManager` covers it.

The window in which an RPC passes the gate and hits the uninitialized field is
set by the order in `StartOrReloadService`
([daemon/started_service.go:210-232](../../../daemon/started_service.go)):

| Line | Event | What the RPC sees |
|---|---|---|
| 208 | `updateStatus(STARTING)` | — |
| 210 | `newInstance(...)` — `Box` is created, the `NetworkManager` fields are still nil | — |
| 214 | `s.instance = instance` | `Instance() != nil`, `Box() != nil` → gate passed |
| 220 | `instance.Start()` — all staged initialization | panic window |
| 232 | `updateStatus(STARTED)` | window closed |

The code is vulnerable for the whole run of `Box.Start()`, not only at
its beginning. `preStart` only makes the window wide: before the
`StartStateInitialize` stage there is `StartNamed(..., s.internalService)`
(cache-file, clash-api, v2ray-api), and the same crash dump shows the process
standing at this stage, on a disk bbolt transaction:

```
goroutine 17 [chan receive, locked to thread]:
bbolt.(*DB).Batch(...)
experimental/cachefile.(*CacheFile).start(...)
sing-box.(*Box).preStart(...)  box.go:560
sing-box.(*Box).Start(...)     box.go:529
daemon.(*StartedService).StartOrReloadService(...)
```

Both sides of the race are captured by one dump: `goroutine 17` opens
`cache.db`, while `goroutine 1942` enters `ResetNetwork` at the same moment and
crashes.

### 1.2 Why the existing gate does not catch it

[experimental/libbox/command_server.go:261](../../../experimental/libbox/command_server.go):

```go
func (s *CommandServer) ResetNetwork() {
    instance := s.StartedService.Instance()
    if instance == nil || instance.Box() == nil {
        return
    }
    instance.Box().Network().ResetNetwork()
}
```

`Instance()` returns `s.instance`, assigned on line 214 — before `Start()`.
The `Box() != nil` check cuts off only the states "the service never started"
and "stopped", but it does not protect from an early call: the whole `Box.Start()` lies
between the assignment and readiness.

### 1.3 Blast radius

**Fields.** Before crashing at 485, `ResetNetwork` walks `r.endpoint`,
`r.inbound`, `r.outbound` ([route/network.go:459-486](../../../route/network.go))
— all three are assigned at the same `StartStateInitialize` stage. The user
crashed on the last line; with slightly different timing the panic would have
come from any loop above. So the guard must be one early `return`, not four
point checks: `connectionManager.CloseAll()` at the start of the method must
not run on a half-initialized manager.

**Methods.** The weak `Box() != nil` gate sits on four `CommandServer`
methods. All were checked:

| Method | Dereference | Vulnerable |
|---|---|---|
| `ResetNetwork` (261) | `Network().ResetNetwork()` → `r.router`, `r.endpoint`, `r.inbound`, `r.outbound` | yes — crash in the field |
| `NeedWIFIState` (219) | `Network().NeedWIFIState()` → `return r.needWIFIState` | no — a plain field, set in the constructor |
| `UpdateWIFIState` (269) | `Network().UpdateWIFIState()` | no — all branches are nil-safe, there is an `else { return }` |
| `NeedFindProcess` (227) | `Box().Router()` → `return r.needFindProcess` | no — `Box.router` is assigned in `box.New` ([box.go:498](../../../box.go)), not at a stage |

The crash is proven for one method — `ResetNetwork`. The other three are brought to the
same gate for the sake of a single invariant "RPCs are not served before readiness".

### 1.4 The reference gate is already in the repository

The correct check is the status, not the presence of an object
([daemon/started_service.go:608](../../../daemon/started_service.go)):

```go
s.serviceAccess.RLock()
if s.serviceStatus.Status != ServiceStatus_STARTED {
    s.serviceAccess.RUnlock()
    return nil, os.ErrInvalid
}
```

This pattern is used by `URLTest`, `SelectOutbound`, `SetGroupExpand` and all
our lx RPCs ([daemon/started_service_command_lx.go](../../../daemon/started_service_command_lx.go),
7 places). The fix brings the lagging methods to the invariant the repository
already follows, and does not introduce a new mechanism.

**Obstacle:** `serviceStatus`/`serviceAccess` are private in the `daemon`
package, and `CommandServer` lives in `experimental/libbox` — a direct check
from there is impossible. An exported predicate on `StartedService` is needed
(at the time of the analysis there is none: of the status surface only `SubscribeServiceStatus` and
`SetError` are exported).

### 1.5 Who fires it in the field

The main source is the auto `resetNetwork()` on an interface change
(WiFi↔LTE), the LxBox client task §087: `DefaultNetworkMonitor` →
`BoxService.kt:421`. The monitor is registered in `startSingbox()` before
`startOrReloadService(...)`, so a network switch that lands on tunnel start
hits exactly this window.

Other callers of the same RPC are `ACTION_RESET_NETWORK` from the notification
shade, the automation handler `actionResetNetwork`, the recovery button in the
UI, and the Debug API. They remain after the client fix, so the gate is needed
in the core.

## 2. Evidence

- The crash dump from a device (`1.14.0-lx.19-rc.3`): crash at `network.go:485`,
  `addr=0x50`; in the same dump `goroutine 17` stands in `bbolt.Batch` inside
  `preStart` — both sides of the race are visible at once.
- The assignment of `r.router` is the only one, at `StartStateInitialize`
  (`grep -n "r.router" route/network.go` → 39, 143, 485).
- The order `s.instance = instance` (214) → `instance.Start()` (220) →
  `updateStatus(STARTED)` (232) in `StartOrReloadService` sets the window
  boundaries.

## 3. Requirements

- `ResetNetwork` called before the service is ready is a silent no-op, not a
  panic.
- The gate is by status (`ServiceStatus_STARTED`), not by `Box() != nil`: the
  latter does not reflect readiness.
- `NetworkManager.ResetNetwork` keeps an early nil guard (defense in depth for
  other call paths) that exits before `connectionManager.CloseAll()`.
- The neighbors from table 1.3 are brought to the same gate — a single
  invariant.
- After the service is ready the behavior of `ResetNetwork` does not change:
  §087 keeps closing stale sockets on a NIC change.
- The diff is minimal and follows the existing repository pattern; no new RPCs,
  protocol fields or build tags appear.

## 4. Acceptance criteria

- Red/green unit test: `ResetNetwork` on a `NetworkManager` that has not gone
  through `StartStateInitialize` does not panic (on the current code it
  crashes).
- Unit test: `CommandServer.ResetNetwork` at status `STARTING` does not reach
  `Network()`.
- Race test under `-race`: `StartOrReloadService` plus a parallel
  `ResetNetwork` in a loop — clean.
- `go vet`, `gofmt -l` on the touched files — clean.
- Field: a WiFi↔LTE switch at the moment of tunnel start does not crash the
  process.
  ⚠️ It is not verified on the emulator (a false green for startup races) —
  the remainder goes to a device after the AAR.

## 5. Boundaries

- **We do not change the order of the start stages.** We fix the gates, not the
  architecture of `preStart`.
- **The synchronous `cachefile.start` (bbolt) is out of scope** — it widens the
  window but does not create the bug: the window exists for the whole of
  `Box.Start()` even when `cache.db` opens instantly.
- **The client side** (do not call the RPC before `Started`) is an LxBox task,
  not described here; the core must be robust regardless of it.
- **We do not add a status gate to `Pause`/`Wake`**: they must work in
  `STARTING` (their own gate, `PauseManager() != nil`, is correct).
- The server side (inbound) is out of scope for the fork.

## 6. Removal condition

Upstream introduces its own readiness gate on the early command RPCs (check
`experimental/libbox/command_server.go` on merges) or stops publishing
`s.instance` before `Start()` finishes in `daemon/started_service.go`. Until
then the record is kept in the [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)
register.
