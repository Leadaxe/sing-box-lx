# TASKS — 007-B-AWG_OVER_WIREGUARD_DETOUR_GUARD

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

> ⛔️ **HISTORICAL DOCUMENT.** The guard was **removed from the core on 2026-07-18** (see
> [SPEC.md](SPEC.md)). The checklist below refers to an implementation that no longer exists.

## Iteration 1 — lazy dialer guard (lx.8) — ROLLED BACK
- [x] guard in `common/dialer/detour.go` `init()` + passing through `dialer.Options`
- [x] **Removed** (did not work on the device; `common/dialer/{detour,dialer}.go` → upstream)

## Iteration 2 — Start guard (lx.9) — field-verified
- [x] `protocol/wireguard/endpoint.go`: fields `awgActive`/`detour`/`awgChainBlocked`,
      `awgDetourChainReachesWireGuard` (transitive detour walk, stops at a group),
      variant B in `Start` (the device does not come up, `started=false`, a log line, `return nil`)
- [x] `awg_start_guard_test.go`: direct/transitive/no-WG/selector skip/cycle/unknown
- [x] Error text — "amneziawg over wireguard is not supported" (architecture, not platform)

## Iteration 3 — selector guard (runtime switching)
- [x] `adapter/outbound.go`: `OutboundManager.ConsumersOf` + marker `AmneziaWGSuspendable`
- [x] `adapter/outbound/manager.go`: `ConsumersOf` implementation (reverse deps under RLock)
- [x] `protocol/wireguard/endpoint.go`: `IsAmneziaWG()` + `SuspendAmneziaWG()` (CAS + log)
- [x] `transport/wireguard/endpoint.go`: `Suspend()` (device.Down, idempotent)
- [x] `protocol/group/selector.go`: suspension **before** `Store` (Swap→Load+Store)
- [x] `protocol/group/awg_selector_guard.go`: `chainReachesWireGuard` + `suspendAmneziaWGConsumers`
- [x] `awg_selector_guard_test.go`: direct/transitive AWG suspend, non-AWG is left alone, non-WG → no-op

## Acceptance (DoD)
- [x] `go build ./...` without tags — ok
- [x] `go build -tags "...,with_awg" ./cmd/sing-box` — ok
- [x] `go test ./protocol/wireguard/... ./protocol/group/...` — green
- [x] `gofmt -l` of the changed lx files — empty
- [x] `go vet` of the affected packages — clean
- [x] **Field-verified** Start guard on Android lx.9; selector guard — by unit tests

## Closing
- [x] IMPLEMENTATION_REPORT.md, SPEC, DoD
- [x] `SPECS/README.md` roadmap row 007
- [x] GH issue #2: comments with commit links + closed
- [x] Status → `C` (SPEC.md header + Roadmap)
