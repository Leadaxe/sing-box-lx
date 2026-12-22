# PLAN: 030 — FAST_BOX_SHUTDOWN

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Phases

### Phase 0 — Localisation (DONE)
- [x] Symptom: `stop` hangs 10 s+ on Android with ~30 pinged WG/AWG nodes.
- [x] Audit (3 parallel read-only passes + synthesis): the dominant cost is `resumeMu` contention
      with an in-flight ping wake, summed sequentially; the worker drain is not the cause.
- [x] Order in `box.Close`: `{endpoint}` is closed before `{router}` →
      the idle tick is still alive and sends wakes while the endpoints are being closed.
- [x] The "hard drain drop" was rejected: use-after-free in the gVisor netstack (unsafe.Pointer).

### Phase 1 — Fix (DONE)
- [x] Step 1: `Router.QuiesceForShutdown` (stop tick + DevicePause) in
      `reachability_common_lx.go`; called at the start of `box.Close`.
- [x] Step 2: `closing atomic.Bool` in the WG endpoint; set in `Close` before resumeMu;
      `resumeOnDial` returns false when closing (fast path + under the lock).
- [x] Step 3: consequence of step 1 (sockets are closed ahead of time → stopping.Wait returns at once).
- [x] Step 4: `endpoint.Manager.Close` → `task.Group` Concurrency(8), Run without FastFail.

### Phase 2 — Verification (DONE, except field)
- [x] Mechanism units (closing gate): red (does not compile without the field) / green.
- [x] e2e smoke: 20 nodes, Close ~5 ms, no panic or deadlock in the parallel close.
- [x] Regression: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) units + [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)/[SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) detour stands.
- [x] Both builds (idle-suspend on/off) + gofmt/vet.
- [x] **Field test on a device** (SPEC §6): ~30 nodes, ping → stop → measure — not run; in the field with `v1.14.0-lx.14` without complaints, dropped by the owner 2026-09-24

## Risks
- `task.Group` without FastFail is mandatory — join all closes (otherwise abandon →
  use-after-free). Concurrency is capped (memory under the gVisor teardown).
- `QuiesceForShutdown` lives in an always-compiled file — it works without the idle-suspend tag too
  (stopIdleSuspend is a no-op there, DevicePause is always valid).
