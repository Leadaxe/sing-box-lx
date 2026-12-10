# TASKS: 097 — LAZY_WG_DEVICE_BUILD

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. PLAN/TASKS; status O in SPEC and the Roadmap (after the 098 merge)
- [x] 2. Transport: `EndpointOptions.LazyDevice` — a constructor without `NewDevice`, addresses from the options, a nil-safe `returnDevice`; a replaceable `newDeviceFn` for tests
- [x] 3. Endpoint: `lazy`/`neverBuilt`/`building`; `Start` under lazy = level 3 from birth; `resumeOnDial(ctx)`; `IdleState()`; `TeardownForBudget()`
- [x] 4. `BuildBudget`: a registry, `Acquire` (victim asleep → awake without threads → `wait`/`build`), `Release`, signals to waiters; registration in `box_lx.go`; lock order per PLAN
- [x] 5. Observability: `adapter.IdleStateReporter`; proto `GroupItem.endpointState`/`idleSinceSeconds`, pb.go regeneration; `GetOutbounds`; libbox `OutboundGroupItem`
- [x] 6. Tests per PLAN §Tests (1–6); the stand `lx-test/lazywg` (7) was not created — the invariant "no more than N live devices" is covered by the unit `TestLazyBudget_probesKeepAtMostN` (see IMPLEMENTATION_REPORT)
- [x] 7. `go build` without tags / `LX_TAGS` / `with_lx_idle_suspend`; `go test` of `transport/wireguard`, `protocol/wireguard`, `route`, `daemon`, `experimental/libbox` (with `-checklinkname=0`); gofmt
- [x] 8. Docs: `lx-energy(.ru).md` (lazy build, budget, states), `lx-config(.ru).md` (the keys take effect), FEATURE 008, changelog; IMPLEMENTATION_REPORT; status I
- [ ] 9. A measurement on the emulator (11 endpoints, `build_max: 3`): heap after start and after "check on all", time up to `tunnel=connected`; a run of runbook §1.4 → D
