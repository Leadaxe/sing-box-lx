# TASKS: 029 — ENDPOINT_DETOUR_START_ORDER

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Localization: a stack-trace repro → the resolve in the constructor via the egress cast
- [x] Fix A: wrap `common.Cast[dialer.UDPListener]` in `if options.Detour == ""`
- [x] Fix B: `dialer.InitializeDetour(w.outboundDialer)` in `Start(StartStateStart)`
- [x] A red/green stand: `test/wireguard_detour_order_lx_test.go` (consumer before provider)
- [x] Regression: the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) units + the [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) stand
- [x] gofmt/vet/build lx tags
- [x] Changelog `#### v1.14.0-lx.12-rc.2`
- [x] SPECS/README.md: the 029 row
- [x] A field test on the device (the broken order + AWG-over-AWG) — was not run; in the field with `v1.14.0-lx.13` with no complaints, dropped by the owner 2026-09-24
