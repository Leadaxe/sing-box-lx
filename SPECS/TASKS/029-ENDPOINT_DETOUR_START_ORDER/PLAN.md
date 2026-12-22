# PLAN: 029 — ENDPOINT_DETOUR_START_ORDER

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Phases

### Phase 0 — Localization (COMPLETE)
- [x] Device telemetry (:9269): `awg2-home` (detour→`wg-parnas`) is dead with the
      order "consumer before provider"; changing the order fixes it.
- [x] The source of the error: only `DetourDialer.init` (`common/dialer/detour.go`),
      cached forever via `sync.Once`.
- [x] An instrumented stack-trace repro: the resolve was triggered by
      `common.Cast[dialer.UDPListener]` in `NewEndpoint` (the Create phase), before the
      graph was assembled.
- [x] Confirmed: the `startOutbounds` topological sort orders the start by
      `Dependencies()` (detour = a dependency), endpoints are merged into it — but
      the resolve leaked into Create, before the barrier.

### Phase 1 — Fix (COMPLETE)
- [x] A: the egress-anchor cast is wrapped in `if options.Detour == ""` (removing the
      premature resolve). Verified: the egress pool is not applicable to a detour,
      `UDPListener` exists only on `DefaultDialer`, the bind is re-derived in the transport.
- [x] B: `dialer.InitializeDetour(w.outboundDialer)` in
      `Start(StartStateStart)` after `endpoint.Start(false)` — behind the
      topological-sort barrier. The Start stage (not Started) is the earliest safe one.

### Phase 2 — Verification (COMPLETE, except field)
- [x] A red/green e2e: `test/wireguard_detour_order_lx_test.go` (consumer
      before provider). RED without the fix (FAIL ~92s), GREEN with the fix (~2.8s).
- [x] Regression: the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) idle-suspend units PASS; [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) AWG-over-AWG PASS.
- [x] gofmt/vet/build with the lx tags are clean.
- [x] **A field test on the device** (SPEC §6): the broken order +
      AWG-over-AWG through `awg2-home` — was not run; in the field with `v1.14.0-lx.13` with no complaints, dropped by the owner 2026-09-24

## Risks
- The fix touches `Endpoint.Start` — shared with the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) wake path; verified that
  `InitializeDetour` is durable through suspend/resume (one dialer per process).
- `StartStateStart` relies on the topological-sort order of endpoints — verified
  in the sources (`startOutbounds` + `Dependencies()` = detour).
