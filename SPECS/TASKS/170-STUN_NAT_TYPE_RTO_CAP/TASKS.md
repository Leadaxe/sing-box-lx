# TASKS: 170 — STUN_NAT_TYPE_RTO_CAP

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

[SPEC](SPEC.md) · [PLAN](PLAN.md)

- [x] The analysis of the L×Box check was verified against the code of `common/stun/stun.go` (it matches `upstream/stable`)
- [x] The approach was agreed with the owner 2026-12-01: a cap of 1 s and warm latency, retries are not cut
- [x] `common/stun/rto_lx.go`: `maxRTOLx`, `clampRTOLx`
- [x] `common/stun/stun.go`: `// lx: SPEC 170` insertions in `Run` and `detectNATMapping`
- [x] `rto_lx_test.go`: `TestClampRTO_LX`, `TestNATTypeSlowFirstRequest_LX` (red on the upstream code: 17.3 s)
- [x] `common/stun` added to the `lx-ci` test step (the package was not tested in CI before)
- [x] The daemon's STUN tests (an explicit tag and the path through the router) are green with `-race`
- [x] The [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register, a row in the roadmap
- [x] Release `v1.14.6-lx.43`
- [ ] A live run for criterion 3 of the SPEC: L×Box on the emulator on the pin `v1.14.6-lx.43`
