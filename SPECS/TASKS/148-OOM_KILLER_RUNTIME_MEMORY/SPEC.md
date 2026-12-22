# SPEC: 148 — OOM_KILLER_RUNTIME_MEMORY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the oom-killer memory limit by the Go runtime memory instead of the process RSS (a mode for a core embedded in a foreign process) + the runtime memory in `Status` |
| Status | D (done, device-verified) — released in `v1.14.4-lx.29` 2026-11-01; LxBox develop (pin d579253a) on an arm64 AVD, release APK with lx.29: no `memory threshold reached` at start with a limit of 200, `Memory` 331 MB against `MemoryRuntime` 50.3 MB, switching to Auto without a restart. Threshold firing on a leak — only a unit. Sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `d31a43ff3` removed the "sticky" triggered and decides a repeated reset through `resetDue`; for `runtime_limit` `resetDueRuntimeLimit` was added (both conditions of the mode), without it the second reset would never happen |
| Branch | `lx` |
| Build tag | — (the `oom-killer` service, `daemon`, `libbox` are always built) |
| Source | [#62](https://github.com/Leadaxe/sing-box-lx/issues/62) (LxBox, Android): RSS 461 MB with a limit of 200 MB, the live Go heap by the allocs profile is 42 MB |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (heat from the allocation turnover of the WG pools — a separate topic, not the limit), [114](../114-WG_PEER_STATUS/HISTORY.md#task-114) (the "unary status by type" contract, not touched here) |

The contract was agreed with the LxBox session 2026-11-01 and recorded as a comment in #62.

## 1. What is wrong

LxBox embeds libbox into the main process of the app: the Go core, Flutter and Dalvik are one PID.
The app passes the user's "memory limit" (200/384/512/768 MB) as
`SetupOptions.OomMemoryLimit`. With a limit the `oom-killer` service works in the `memory_limit` mode
and compares it with the RSS of the whole process (`/proc/self/statm`), the thresholds being `limit − 5 MiB`
(reset) and `limit − 10 MiB` (armed). In a shared process the RSS also includes what the core does not own:
the code of `libbox.so`/Flutter/oat, graphics, Dalvik, the Dart heap.

Consequences on the reporter's device (RSS 461 MB, limit 200):

- the first poll 100 ms after the start breaks the threshold → `ResetNetwork`, `FreeOSMemory`, a report;
- the hysteresis keeps the timer in `triggered` forever (leaving requires RSS < 190 MB), polling
  `/proc/self/statm` ten times a second;
- any limit > 0 turns off the watch on the free system memory (`Available` is read
  only in the `available` and `network_extension` modes) — an explicit limit removes the anti-LMK protection.

The thesis of the issue that the GC soft limit (`limit*4/5` = 160 MiB) "sits below the live heap with
the WG pools" is not confirmed by the allocs profile: the live heap is 42 MB, the soft limit is not binding. The heat,
if it comes from GC, is allocation turnover (WG pools 108 MB over the lifetime at 16 MB live, datagram receive
`x/net socket.recvMsg` 43 MB); this is the topic of [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), not of this
task.

## 2. Decision

### 2.1 The "core memory" value

The memory that the Go runtime holds from the OS:

```
/memory/classes/total:bytes − /memory/classes/heap/released:bytes   (runtime/metrics)
```

This is the value that `debug.SetMemoryLimit` manages: the heap with idle spans,
goroutine stacks, GC metadata. It is read without stop-the-world (unlike `runtime.ReadMemStats`,
on which `memory.Inuse()` from sing is built). A single source both for the threshold and for `Status`.
The code of `libbox.so` and cgo is not included; on Android the core has no noticeable native memory.

### 2.2 The runtime-memory threshold mode

An explicit flag, not automation by platform: the limit path is common for libbox, boxdd and lxd, and in the last
two the process is separate, RSS ≈ core. With automation by GOOS the same limit would mean different things on different platforms, and the user would not see it.

| Where | Name | Semantics |
|-----|-----|-----------|
| `SetupOptions` (libbox, gomobile) | `OomMemoryLimitHeap bool` | the default `false` — upstream behavior; LxBox sets `true` on Android |
| Options of the `oom-killer` service | the internal field `MemoryLimitHeap`, not serialized to JSON (like `MemoryLimitOverride`) | filled from `SetupOptions` by the same path as the limit |

There is no config key: the OBSERVABILITY feature has no config keys, we do not touch the upstream schema;
the mode is available only to the app through `SetupOptions`. If it is needed from the config —
a separate decision.

Behavior with the flag and a limit > 0 (the new policy mode `runtime_limit`):

- the `usage` of a sample = the §2.1 value; the thresholds `limit − 5 MiB` / `limit − 10 MiB` and the GC soft limit
  `limit*4/5` do not change. "200 MB" means: GC target 160 MiB, reset at 195 MiB of runtime.
  Since GC does not squeeze below live data, the threshold is reachable only by a leak or
  when the live data exceeds the limit; the sawtooth between collections is cut by the soft limit itself.
- The watch on the free system memory stays on, as with limit 0:
  the sample carries `Available` too, the state — by either of two conditions (`usage ≥ threshold`
  or `available ≤ the available threshold`). The `available` thresholds — as in the `available` mode
  without an explicit `safety_margin` (32…128 MiB from `usage/4`); an explicit `safety_margin` from the config
  applies to both conditions.
- A zero `Available` reading is treated as unknown (the `available` condition is not applied):
  on macOS with cgo `os_proc_available_memory` returns 0 outside a jetsam limit, and without this the mode
  would get stuck in `triggered` with a reset every 100 ms. The upstream modes are not touched.
- While `triggered` holds, the reset repeats when a condition has got worse by the distance between its
  two thresholds since the best sample after the last reset. Only a condition past its own trigger
  threshold counts: with low `available` a core far below the limit may grow without new resets, and
  the other way round ([HISTORY.md](HISTORY.md)).
- The rate trigger (reset by growth speed) does not change; on Android it is not armed
  (the baseline is set only by the darwin pressure callback), a sawtooth heap growth will not wake it.
- Without the flag, with limit 0, on iOS NE, in boxdd and lxd — nothing changes.

### 2.3 Runtime memory in `Status`

The field `MemoryRuntime` (uint64, bytes) next to `Memory` in the `SubscribeStatus` stream, the same tick.
`Memory` stays the process RSS. daemon proto: `memoryRuntime = 10` in `Status`. Through gomobile —
the new field `StatusMessage.MemoryRuntime`, the javap delta: one additive getter. It is always given,
regardless of the flag and of whether oom-killer is on. The LxBox UI: a line "Core runtime: X / limit"
next to the process RSS.

## 3. Isolation

The logic is in new lx files (`service/oomkiller/*_lx.go`, a helper package for reading metrics);
in the upstream files only the switch points as `// lx:` blocks: the mode choice, the sample,
the state transitions, the "below the trigger" threshold, the log details, carrying the flag
`SetupOptions → StartedService → OOMKillerServiceOptions`, the proto field and a line in `readStatus`.
The `service/oomkiller` package is actively edited by upstream (three commits in October 2026, including
a change of the `nextPressureState` signature) — conflicts on merge are expected, mechanical.

## 4. Verification

- Units (`service/oomkiller`, the helper package; both added to lx-ci):
  the mode choice by the flag and the limit; a sample in the new mode carries `Available`; growth of `usage`
  to the threshold gives `triggered`, a low `available` at a small `usage` — too; the exit hysteresis;
  the §2.1 value grows when a live slice is held and is ≥ `HeapInuse + StackInuse`.
- Device — the LxBox run of 2026-11-01 on an arm64 AVD (release APK, `libbox.so` = 1.14.4-lx.29),
  limit 200 MB: in the core log after the start only `status=Starting/Started`, no
  `memory threshold reached` lines; `Status`: `Memory` 331 MB (RSS), `MemoryRuntime` 50.3 MB,
  in the shade "Core memory 50.3 MB / 200 MB"; switching to Auto through `reloadSetupOptions`
  applied without a restart. Threshold firing on a leak cannot be reproduced on a device
  (the app has nothing to grow the core heap with) — it stays on the unit `runtime_limit_lx_test.go`.
  The owner's phone — after the LxBox rc.2 release.

## 5. The log line at start

- An Info line at the oom-killer start: `memory pressure monitoring started, mode: runtime_limit,
  limit: 200 MB, trigger: 195 MB, armed: 190 MB` — for all modes, including the upstream ones
  (`available` — the mode only), the suffix `, report only` at `killer_disabled`.
  `service/oomkiller/start_log_lx.go`, the call in `startTimer`; the test `start_log_lx_test.go`.
