# SPEC: 030 — FAST_BOX_SHUTDOWN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug/perf) — `box.Close()` hangs 10+ seconds on Android when stopping many (≈30) WG/AWG endpoints, especially freshly pinged ones |
| Status | C (complete) — the fix is implemented; the pre-pass (step 1) was restored on 2026-10-23 after the lx.37 … lx.22 regression, units for all four steps are red/green and green, the stand is green; in the field without complaints since `v1.14.0-lx.14`. Step 5 (the close watchdog, §8) was added on 2026-10-23 for issue #50: `-race` units are green, it has not fired in the field yet |
| Owner | The order and parallelism of closing in `box.Close()` / `endpoint.Manager` + the `closing` gate and `QuiesceForShutdown` in the `wireguard` endpoint + the close watchdog `common/lxclosewatch`. The `device.Close` drain is not touched |
| Source of step 5 | [issue #50](https://github.com/Leadaxe/sing-box-lx/issues/50): LxBox on Android, the service stop hangs forever after ~6 h of idle; one report, no dump |

## Contents

- [0. TL;DR](#0-tldr)
- [State as of 2026-10-23](#state-as-of-2026-10-23)
- [1. Symptom](#1-symptom)
- [2. Root cause (proven by the audit + a repro trace)](#2-root-cause-proven-by-the-audit--a-repro-trace)
- [3. Why the worker drain must not be dropped (the rejected "hard" variant)](#3-why-the-worker-drain-must-not-be-dropped-the-rejected-hard-variant)
- [4. The fix (implemented)](#4-the-fix-implemented)
- [5. Verification](#5-verification)
- [6. Field plan](#6-field-plan)
- [7. Invariants (do not break)](#7-invariants-do-not-break)
- [8. Close watchdog — a goroutine dump on a hung stop (issue #50)](#8-close-watchdog--a-goroutine-dump-on-a-hung-stop-issue-50)
- [9. References](#9-references)

## 0. TL;DR

Stopping an instance with ~30 WG/AWG endpoints hung for 10+ seconds, because
`box.Close()` tore the endpoints down while the idle/urltest tick was still sending wake pings.
Every `Endpoint.Close()` blocked on `resumeMu`, waiting for the ping-woken `resumeOnDial` to finish a full device rebuild +
handshake (~0.5–5 s), and these waits added up sequentially over all
endpoints.

**The fix (4 steps + a watchdog; the worker drain is not touched — otherwise gVisor use-after-free):**

1. **Tick quiesce + sockets closed ahead of time** (`box.Close` → `Router.QuiesceForShutdown`): stop the idle tick (no new wakes), `pause.DevicePause()` (quiets the urltest pause tickers) and an explicit walk over the endpoints: `QuiesceForShutdown()` of every WG/AWG endpoint sets `closing` and calls `device.Down()` asynchronously — this closes the UDP/detour socket. (A pause broadcast has not closed sockets since lx.37 — see "State".)
2. **The `closing` gate** (`wireguard` endpoint): set in `Close()` before `resumeMu`; `resumeOnDial` sees it and refuses to wake (does not start a rebuild).
3. **Sockets closed ahead of time** (a consequence of step 1) → every `stopping.Wait()` in `device.Close()` returns at once (the receive worker leaves `ReadFrom` immediately) instead of blocking.
4. **Parallel close** (`endpoint.Manager.Close`): `task.Group` with `Concurrency(8)` instead of a sequential loop — the sum becomes a maximum.
5. **Close watchdog** (`common/lxclosewatch`, §8): a pass that has not returned within 20 s writes a goroutine dump with the tags of the unclosed endpoints to the log once and keeps waiting — evidence for hangs like issue #50, the close is not touched.

Result: 10 s+ → fractions of a second. The teardown runs in full: workers exit on their own,
the netstack is released, keys are zeroed, fds are closed. Only the wait for ping wakes is
removed.

## State as of 2026-10-23

The socket-closing pre-pass (step 1) is an explicit walk over the endpoints, not a pause
broadcast:

- `box.Close` → `Router.QuiesceForShutdown()` → `stopIdleSuspend()` +
  `pauseManager.DevicePause()` (only to stop the pause tickers —
  the urltest health check, the idle tick) + a walk over `EndpointManager.Endpoints()`:
  every endpoint that implements `adapter.ShutdownQuiescer`
  (`adapter/shutdown_quiesce_lx.go`) gets a `QuiesceForShutdown()` call.
- The protocol WG/AWG endpoint (`protocol/wireguard/endpoint_quiesce_lx.go`):
  sets `closing` (all wake paths — `resumeOnDial`, `Start`, the wait for the build
  budget — refuse from this moment), wakes the budget ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)) and
  calls the transport.
- The transport endpoint (`transport/wireguard/endpoint_quiesce_lx.go`):
  `device.Down()` asynchronously under `stateAccess`, the way upstream's pause handler
  `updateNetworkPause` applies an event on the 1.15 line: the walk does not block on a
  Down hung behind a dead detour; `Close` swaps the device out under the same mutex, so a
  quiesce that arrives late finds nothing to bring down, and `Close` does the Down itself.
  The device is not closed — teardown stays with `Close`. From the call on, the pause handler
  does not bring the device Up on a network wake (`quiescedLx`, a `// lx: SPEC 030` insert in
  `updateNetworkPause`): a wake applied after the quiesce leaves the released socket closed.
  (On the 1.14 line — under `pauseOpAccess` with a `pauseSeq` stamp, the contract of [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md);
  the stamp stops only the events queued before the quiesce, so the call also sets `quiesced`
  before the goroutine starts, and `applyPauseEvent` does not bring the device Up on a network
  wake once it is set, a `// lx: SPEC 030` check next to the `suspended` gate.)

**Why it is done this way.** The original pre-pass relied on `DevicePause()`: the upstream
`onPauseUpdated` of the transport endpoint answered `EventDevicePaused` with
`device.Down()`. The upstream commit `6364d9a5f` "Fix WireGuard endpoint
stopping on device sleep" (2026-09-08, in our tree since `v1.14.0-lx.37`) removed this
reaction on purpose: WG stays alive through device sleep, [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) relies on that, so it
must not be brought back. The pause handler (`updateNetworkPause` on the 1.15 line, our `applyPauseEvent` on 1.14) handles only
`EventNetworkPause`/`EventNetworkWake`. From lx.37 to `v1.14.3-lx.22` the pre-pass
closed no sockets at all; every `device.Close()` waited for
`stopping.Wait()` on its own `ReadFrom`. No test caught this: the stand
`test/wireguard_fast_close_lx_test.go` lived in the `test/` module, which does not
build (the main module's replace does not apply there), and
`endpoint_pause_dispatch_lx_test.go` checks the dispatch through a hook,
not the Down. Found while re-reading the close paths for issue #50.

**A variant that is cheaper to merge was considered and rejected.** Returning
`EventDevicePaused → Down()` to the pause handler (`applyPauseEvent` on the 1.14 line, `updateNetworkPause` on 1.15; three lines in an lx block of an
upstream file) would have restored the pre-pass without new files, but it would also have brought back
the upstream behaviour "WG goes down on device sleep", which upstream removed
on purpose and whose absence [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) depends on (the `suspended` gate on
wake). The explicit path costs four new lx files and zero edits of upstream files
beyond the lx blocks that already exist: the merge cost is the same, and the pause
semantics stay upstream's.

**Verification.** `transport/wireguard/endpoint_quiesce_lx_test.go`
(`with_gvisor`, a live device with `listen_port` on loopback):
`TestDevicePauseLeavesSocketOpen` pins the CONSTRAINT (after
`DevicePause()` the socket stays open), `TestQuiesceForShutdownClosesSocket` — after
`QuiesceForShutdown()` the port is released and the device is not closed;
`…ThenCloseIsClean`, `…NilDevice`, `TestNetworkWakeAfterQuiesceKeepsSocketClosed` — a
network pause and wake after the quiesce leave the port free (red without the gate: on the 1.15
line the one in `updateNetworkPause`, checked once the handler has run; on the 1.14 line the
`quiesced` check, the port watched for a second). "Held" counts only when three probes in a row
agree. The probe of the port does not bind it: it reads `ECONNREFUSED` from a datagram to
`127.0.0.1`, because a probe that bound the port while the device was binding it left the device
down (false failures of the first two tests on a run of the whole package). A temporary test "`DevicePause()` closes the
socket" on the tree before the fix was red (`REGRESSION: DevicePause did not close
the WireGuard socket`), which confirms the regression.
`route/quiesce_shutdown_lx_test.go` — the walk reaches every
`ShutdownQuiescer` exactly once, a router without managers is a no-op.
`protocol/wireguard/endpoint_quiesce_lx_test.go` — the `closing` gate, `Start`
after the quiesce = `os.ErrClosed`, the call reaches the transport. The stand
`lx-test/startclose/wireguard_fast_close_lx_test.go` (moved from `test/`):
20 live WG endpoints, `box.Close` — 0.56–2.5 ms before the fix, 0.8–0.96 ms after: on a
loopback stand with a cheap Down the difference is noise; the stand gates the hang and
the deadlock of the parallel close, not the gain of the pre-pass. The gain of the pre-pass is
where Down is expensive or sockets are many: all N Downs start in parallel
(not 8 at a time in the closing pool) and all N endpoints are marked `closing` before
the closing pool reaches them (urltest probes live until the outbounds are closed,
which happens after the endpoints).

**CI.** Until 2026-10-23 none of `transport/wireguard`, `protocol/wireguard`,
`route`, `lx-test/startclose` ran in CI: the upstream `test.yml`
(`go test ./...`) fires only on upstream branches, and `lx-ci` only ran
`go vet` on these packages. A step `go test (wireguard endpoint, route,
startclose stands)` was added to the `lint` job (`-race` for the packages, stands without `-race`,
tags `BASE_TAGS,with_awg,with_lx_idle_suspend`).

The constraint for the upstream sync is recorded as a CONSTRAINT in
[FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md).

**Close watchdog (step 5, 2026-10-23).** On top of the close pass sits the watchdog
`common/lxclosewatch`: if `closeEndpoints` or the whole `Box.Close` has not
returned within 20 s, the core writes once to the log at `Warn` a full goroutine dump and the
tags of the endpoints that have not returned from `Close` yet — and keeps waiting. The watchdog does
not interrupt or speed up the close: it gathers evidence for issue #50.
Details are in §8.

## 1. Symptom

Android, ~30 WG/AWG endpoints, just pinged (the urltest health check
woke them from idle-suspend, [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)). Before the fix `stop` hung 10+ seconds → ANR risk,
the user waits. Rarer on desktop (idle-suspend is more aggressive on Android).

## 2. Root cause (proven by the audit + a repro trace)

The dominant cost is `resumeMu` contention with unfinished ping wakes, summed
sequentially. The worker drain and the fixed teardown cost are orders of magnitude smaller:

- `box.Close()` closed `{endpoint}` before `{router}` (the order in the close
  list). The idle/urltest tick that sends the wake belongs to the router and
  was stopped only when it closed (`Router.Close → stopIdleSuspend`).
- While the endpoint manager went through its sequential close loop
  (one by one; `taskmonitor` only logs at 5 s, it does not interrupt), the group
  was still calling `resumeOnDial`, which holds `resumeMu` during the
  level-3 rebuild (`Rebuild()` + `Start(false)` + `Start(true)` = a new
  tun device + netstack (gVisor on 1.14, `tun.Go` on 1.15) + resolve of the peer domain + a fresh WG handshake).
- Every `Endpoint.Close()` blocked on `resumeMu.Lock()` until that wake
  finished — ~0.5–1 s per endpoint, or a full RekeyTimeout (~5 s) if the
  first handshake packet is lost on a flaky mobile link. Sequentially →
  tens of seconds.
- **Secondary factors:** the worker drain (`stopping.Wait`) is *fast*, because
  `Close` closes the UDP socket and the netpoller wakes `ReadFrom` at once;
  the sequential sum of 30 `device.Close()` is a floor of tens of ms, and it dominates
  only on a clean stop without wakes.

## 3. Why the worker drain must not be dropped (the rejected "hard" variant)

The receive worker touches the gVisor netstack through `unsafe.Pointer`
(`allowedips.Lookup` over the trie; `stackDevice.Write` → `DeliverNetworkPacket`).
If the netstack is freed without waiting for the worker (skipping `stopping.Wait`), Android
gets a use-after-free → segfault, which is worse than a hang. Skipping gains nothing: once the
socket is closed the drain is fast anyway. So the fix changes the teardown schedule and does
not skip a single close step.

That rationale is the 1.14 line. On 1.15 there is no gVisor: the WireGuard stack device writes into the
`memoryTun` of the `tun.Go` stack (`stackDevice.Write` → `memoryTun.WritePackets`). The rule stands: the
`Device.Close` of wireguard-go still waits for its workers (`stopping.Wait`), and nothing of ours skips it.
Whether skipping it would be a use-after-free on 1.15 is not verified. The place to check is the packet memory
of `tun.Go`: on linux and darwin it lives in mmap'd regions that are unmapped on release
(`stack_go_memory_arena.go`, `stack_go_memory.go`).

Only `stopSelf()` in LxBox (the client) can close safely without the drain: the OS kills the
whole process, so use-after-free is impossible. This is a
client-side backstop on top of `box.Close`, not part of this spec.

## 4. The fix (implemented)

| File | Step | What |
|---|---|---|
| `route/reachability_common_lx.go` | 1 | `Router.QuiesceForShutdown()` — `stopIdleSuspend()` (a no-op without the idle-suspend tag) + `pauseManager.DevicePause()` (pause tickers) + a walk over `endpoint.Endpoints()` calling `adapter.ShutdownQuiescer.QuiesceForShutdown()`. In an always-compiled file → present in every build. |
| `adapter/shutdown_quiesce_lx.go` | 1 | The interface `ShutdownQuiescer { QuiesceForShutdown() }` — the contract "return fast, start releasing the socket, do not wait". |
| `protocol/wireguard/endpoint_quiesce_lx.go` | 1+2 | `QuiesceForShutdown()`: `closing=true`, `budget.Notify()`, a call to the transport. |
| `transport/wireguard/endpoint_quiesce_lx.go` | 1 | `QuiesceForShutdown()`: `device.Down()` asynchronously under `stateAccess`, as upstream's pause handler (on the 1.14 line `pauseOpAccess` with a `pauseSeq` stamp, the [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) contract, plus a `quiesced` flag that `applyPauseEvent` checks before `Up`); the device is not closed. On 1.15 also `quiescedLx()`, which `updateNetworkPause` in `endpoint.go` checks before `Up` (a `// lx: SPEC 030` insert). |
| `box.go` (`Close`) | 1 | A call `s.router.QuiesceForShutdown()` at the start of `Close`, before the managers. |
| `protocol/wireguard/endpoint.go` | 2 | A field `closing atomic.Bool`; set in `Close()` before `resumeMu.Lock()`; `resumeOnDial` checks it on the fast path and under the lock and returns `false` (do not wake). |
| `adapter/endpoint/manager_close_lx.go` (since SPEC 117 — per-endpoint scope) | 4 | The sequential loop → `task.Group` with `Concurrency(8)`, `Run` (without FastFail: all closes are joined). |
| `common/lxclosewatch/watchdog.go` | 5 | The watchdog: a timer for the threshold, a callback "who has not returned yet", a `runtime.Stack(all)` dump in chunks of ≤ 3 KiB at line boundaries, a `completed after` record, a process-wide cooldown. |
| `adapter/endpoint/manager_close_lx.go`, `manager.go` (lx block `fast-close`) | 5 | The watchdog around `task.Group.Run`; `endpointClosers` carry a tag next to the scope to name the unclosed endpoints. |
| `box_close_watchdog_lx.go` + one line in `box.go` | 5 | The Box-level watchdog around `scope.Close()` — catches a hang before the endpoint pass. |

Step 3 is a consequence of step 1 (sockets closed ahead of time) and needs no separate code.

**The teardown invariants are untouched:** the full `device.Down()`+`device.Close()`
drain, the `stopping.Wait()` joins, key zeroing (`peer.Stop → ZeroAndFlushAll`),
fd release (`BindClose`, `EgressPool`, `rate.limiter`) — all of it runs in full.
The schedule changes, the set of steps is the same, so the safety analysis holds by
construction.

## 5. Verification

- **Mechanism units** (`protocol/wireguard/endpoint_fast_close_lx_test.go`,
  `with_lx_idle_suspend`): `resumeOnDial` returns `false` when `closing`
  (fast path and under the lock); `Close` sets `closing`. Red/green is proven: without
  the edits to endpoint.go they do not compile (no `closing` field) → with the fix PASS.
- **Pre-pass units** (step 1): `transport/wireguard/endpoint_quiesce_lx_test.go`
  (a live device, the socket is released after `QuiesceForShutdown`, not after
  `DevicePause`), `route/quiesce_shutdown_lx_test.go` (the walk),
  `protocol/wireguard/endpoint_quiesce_lx_test.go` (the `closing` gate).
- **e2e smoke** (`lx-test/startclose/wireguard_fast_close_lx_test.go`): 20 live
  WG endpoints (dead peers → busy receive workers), `box.Close()` in
    ~1 ms, no panic or deadlock in the parallel close. This is a smoke test (it does not
  reproduce the resumeMu race itself — that is in the units), it gates a hang/deadlock
  of the parallelism. In CI — an lx-ci step (see "State").
- **Regression:** [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) idle-suspend units (protocol/wireguard + route) PASS;
  [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) AWG-over-AWG + [SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) detour-order stands PASS (Close/manager
  were touched — the detour is not broken).
- **Watchdog (step 5):** `adapter/endpoint/manager_close_watchdog_lx_test.go` and
  `common/lxclosewatch/watchdog_test.go` — see §8.3; `-race` is green, both packages
  are in the `go test -race` step of lx-ci.
- Both builds (`with_lx_idle_suspend` and without) + `gofmt`/`go vet` — clean.

## 6. Field plan

Debug API :9269. On a device: ~30 WG/AWG nodes, ping them (wake), then
`stop` and measure. Before the fix — 10 s+ (a goroutine dump shows stacks in
`Endpoint.Close → resumeMu.Lock` behind a `resumeOnDial` rebuild). After — fractions of a
second, with no stacks in `resumeMu.Lock` at close. It complements the LxBox client
timeout wrapper around `closeService()` (that one unblocks the UI, this one
speeds up the Go Close itself so it does not burn CPU/battery in the background).

## 7. Invariants (do not break)

- No teardown step is skipped (no netstack use-after-free, keys
  are zeroed, fds are closed).
- The parallel close joins all goroutines before returning (Run without
  FastFail); concurrency is capped (memory under the gVisor teardown).
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) suspend/resume is intact: `QuiesceForShutdown` reuses
  `stopIdleSuspend` + `DevicePause` (already existing) and does not touch the transport's
  reaction to a pause (WG lives through device sleep — upstream `6364d9a5f`);
  the `closing` abort returns `false` = "do not wake" — the same contract as
  "stopped on purpose".
- The pre-pass does not block `box.Close`: an endpoint's `QuiesceForShutdown`
  returns at once, Down runs asynchronously under `stateAccess`; `Close`
  does the Down itself if the quiesce was not in time.
- Safe globally (not only Android): the order and parallelism are correctness
  and speed, they do not change semantics.
- A clean restart on desktop works (the `closing` flag is per-Close, the endpoint
  is thrown away after Close).
- The close watchdog only observes: no timeout, no `Close` bypassing the workers;
  after the dump the pass keeps waiting.

## 8. Close watchdog — a goroutine dump on a hung stop (issue #50)

### 8.1 Why

For [issue #50](https://github.com/Leadaxe/sing-box-lx/issues/50) the cause is
not found: there is one report without a dump. Re-reading the close paths (2026-10-23)
showed that the core context is cancelled in `daemon.Instance.Close` before
`box.Close`, so the pause manager's `WaitActive` and the bounded dials of
`ClientBind` are not to blame, and all the candidate mutexes (`bindAccess`,
`pauseOpAccess` — on 1.15 upstream's `stateAccess`, `resumeMu`) converge on the `stopping.Wait` of wireguard-go — that is, on
a receive/send worker that does not leave `ReadFrom`/`Write` on an established
detour connection. This is a hypothesis; the proof is a goroutine dump at the moment of
the hang, and the client cannot take it: Android kills the service before
anyone attaches pprof, and libbox's `GoroutineDump()`
(`experimental/libbox/debug.go`) has to be called from the app, which at that
moment is itself waiting for `Close`.

The owner's decision: fix only on evidence. With step 5 the core
gathers the evidence itself — into the log that every client has.

### 8.2 What was done

**`common/lxclosewatch` — the close watchdog.** `Start(logger, what, threshold,
pending)` arms a timer for `threshold` (by default `DefaultThreshold =
20 s`); `Stop()` disarms it when the close pass has returned. If the timer
fires first, the watchdog writes to the core log at `Warn` level once:

1. a header — `<what>: still running after 20s; not returned yet: [tags];
   goroutines=N; goroutine dump follows in M parts`;
2. a full `runtime.Stack(buf, true)` dump (the buffer grows by doubling from 1 MiB to
   64 MiB), cut into chunks of ≤ 3 KiB at line boundaries — logcat
   truncates a record at ~4 KiB, so no frame is lost; each chunk is
   a separate `goroutine dump [i/M]` record;
3. the marker `goroutine dump end`;
4. when the close has returned — `<what>: completed after X s (watchdog
   had fired)`, so the log shows that the hang resolved on its own and the
   process was not killed.

`pending` is a callback that at the moment of firing returns the names of the parts that have not
returned from `Close` yet; an empty list = everything managed to return between the timer and
`Stop`, no dump is written. A process-wide cooldown of 20 s: a second watchdog on the same
hang writes only a header with its own list and the note `goroutine dump
skipped (dumped X s ago)` — the state of the goroutines has not changed since.

**Where it is armed.**

- **`adapter/endpoint/manager_close_lx.go`, `closeEndpoints`** — around
  `task.Group.Run` (step 4). The `pending` callback returns the sorted tags of the
  endpoints whose `Close` has not returned yet; for this `endpointClosers` in the
  lx block of `manager.go` carry a tag next to the scope. The threshold is the package variable
  `closeWatchdogThreshold` (the test shortens it).
- **`box_close_watchdog_lx.go`, `Box.Close`** — around `s.scope.Close()`, without
  a list of parts (one `// lx:` line in `box.go`). It is needed because
  `closeEndpoints` is not first in the reverse order of cleanups: if the stop
  hangs earlier (the TUN inbound, outbounds, services), the endpoint watchdog is
  not armed at all. It fires first; the endpoint watchdog, after the cooldown,
  adds the tags to it.

The threshold is a constant in an lx file, not an environment variable: the core has no
`LX_*` knob through env (the only `LookupEnv` in lx code is a foreign Tailscale knob,
[SPEC 111](../111-TAILSCALE_CONTROL_NOISE_443/SPEC.md)), and the main consumer (LxBox) has no way for the user to set env. The choice of 20 s: above `C.StopTimeout` (5 s), on which the upstream
`taskmonitor` already writes `close <name> take too much time to finish!`, and below the
window after which Android considers a service hung and kills the process.

**What the watchdog does not do.** It does not interrupt the close: no timeout, no `Close` bypassing the workers — after the dump the pass keeps waiting, §3 stays in force. It does not fix #50: it is
a tool for gathering evidence; the fix comes from the dump. It does not change the order and
parallelism of the close and does not touch wireguard-go. It does not replace pprof: where it
exists, a live snapshot is richer — see 8.4.

### 8.3 Verification

- `adapter/endpoint/manager_close_watchdog_lx_test.go`,
  `TestCloseEndpointsWatchdogDumpsStuckTag`: two fake endpoints, one with a
  blocking `Close`; threshold 100 ms; the log shows the header
  `close endpoints: still running after 0.10s; not returned yet: [wg-stuck]`
  (the fast endpoint is absent from the list), the frame `(*blockingEndpoint).Close` in
  the dump and `goroutine dump end`; `root.Close()` does not return
  until the fake is released, and returns without an error after — with a
  `completed after` record. `…SilentOnFastClose`: a fast pass leaves
  nothing in the log.
- `common/lxclosewatch/watchdog_test.go`: the dump once and with markers, each
  record ≤ 3 KiB + header, the cooldown, silence on `Stop` before the threshold, no dump
  on an empty `pending`, line-boundary cutting.
- `go test -race ./adapter/endpoint/ ./common/lxclosewatch/` — green;
  `make -f Makefile.lx lx-build` under `LX_TAGS` (go1.26.8) — passes. Not run
  in the field: firing requires a live hang.
- lx-ci: both packages were added to the `go test -race` step (without a line in lx-ci the tests
  do not run anywhere — the upstream `test.yml` does not fire on `lx`).

### 8.4 Existing diagnostics — why they are not enough

| Channel | What it gives | Why it does not cover #50 |
|---|---|---|
| `taskmonitor` in `adapter.Scope.Start` (upstream) | the line `close <component> take too much time to finish!` after 5 s | only the component name, no stacks |
| `experimental/libbox` `GoroutineDump()` | a full dump on call | the app has to call it, and it is itself standing in `Close`; it is not in the #50 report |
| `service/powerreport` | `goroutine.pb.gz` in the report draft | written on its own schedule, not on a hang; a file, not a log |
| `lxd` `/admin/pprof/goroutine?debug=2` ([SPEC 065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md)) | a full dump over HTTP | only in `lxd` with the admin plane enabled; not on Android |
| `experimental/boxdd` | crash/OOM reports | a hang is not a crash |

In LxBox the pprof hook (§207 of the LxBox project) is the client side, the core does not
have it; that is why the log is mandatory. In `lxd`, on a live hang the dump can also be taken
by hand through `GET /admin/pprof/goroutine?debug=2` — it is more detailed than the log
(grouping), but the watchdog writes its own regardless of it.

### 8.5 Removal condition and what to ask the reporter

When upstream introduces its own goroutine dump on a hung `Close` (for example in
`taskmonitor` or `Scope.Close`), ours is removed entirely. Independently of
that: once the cause of #50 is found and fixed, the watchdog stays — it is cheap
(one timer per stop) and silent while the close fits in the threshold.

Ask the reporter for the core log (logcat with the app tag or the log file) for the
minute of the hung stop: all the `goroutine dump [i/M]` records in a row and the
`not returned yet` line are needed. The dump is found by the marker `still running after 20s`.

## 9. References

- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) — idle-suspend (the source of wake pings and `resumeMu`)
- [SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) — detour resolve in Start (a neighbouring edit of the Close/Start path)
- [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — nested tunnels (the same multi-WG context)
- [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) — asynchronous dispatch of pause events under `pauseOpAccess`/`pauseSeq`, reused by `QuiesceForShutdown` on the 1.14 line; on 1.15 removed, upstream's `updateNetworkPause` runs in a goroutine under `stateAccess` itself
- [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) — the same family as issue #50: one node holds the process lifecycle
- [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md) — CONSTRAINT: upstream `6364d9a5f` removed the WG reaction to `DevicePause`
