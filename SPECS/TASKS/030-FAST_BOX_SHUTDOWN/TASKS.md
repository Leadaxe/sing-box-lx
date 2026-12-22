# TASKS: 030 — FAST_BOX_SHUTDOWN

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Step 1: `Router.QuiesceForShutdown` (route/reachability_common_lx.go) + call in box.Close
- [x] Step 2: `closing` flag in protocol/wireguard/endpoint.go (set in Close + abort in resumeOnDial)
- [x] Step 4: parallel close in adapter/endpoint/manager.go (task.Group Concurrency 8)
- [x] Mechanism units: protocol/wireguard/endpoint_fast_close_lx_test.go (red/green)
- [x] e2e smoke: lx-test/startclose/wireguard_fast_close_lx_test.go (until 2026-10-23 it lived in test/, which does not build and was never run)
- [x] Regression: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) units + [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)/[SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) stands
- [x] Both builds (idle-suspend on/off) + gofmt/vet
- [x] Changelog + SPECS/README.md row 030
- [x] Field test on a device (~30 nodes, ping → stop → measure) — not run; in the field with `v1.14.0-lx.14` without complaints, dropped by the owner 2026-09-24
- [x] 2026-10-23: the pre-pass was restored with an explicit `QuiesceForShutdown` (adapter/protocol/transport), transport unit `endpoint_quiesce_lx_test.go` (the socket is closed), router unit `quiesce_shutdown_lx_test.go` (the walk), protocol unit (the `closing` gate); CONSTRAINT in FEATURES/005; lx-ci step for `transport/wireguard`, `protocol/wireguard`, `route`, `lx-test/startclose`
