# TASKS 037 — GetRunningConfig

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] A seam in `started_service.proto`: rpc + `message RunningConfig` (lx markers)
- [x] Regeneration of pb with the pinned toolchain (`protogen` + `gofumpt`), a revert of non-SPEC noise
      (submodule `wireguard-go`, `route/rule/rule_item_rule_set_test.go`)
- [x] `Instance.runningConfig` + the capture in `newInstance` (lx seams in `instance.go`)
- [x] `captureRunningConfig` — the tag pair `instance_command_lx{,_stub}.go`
- [x] The handler in `started_service_command_lx.go` + the stub twin
- [x] `CommandClient.GetRunningConfig()` in `command_client_command_lx.go`
- [x] Units: the capture round trip, the handler state machine, stub equivalence
- [x] Builds: `daemon`+`libbox` with/without the tag; the full binary (LX tags minus
      `badlinkname`/naive, go1.25 host); `check -c lx-test/config/minimal.json`
- [x] `gofmt -l` clean on the lx files
- [x] SPEC/PLAN/TASKS/REPORT + Roadmap + FEATURE.md (OBSERVABILITY)
- [x] A field check from LxBox — not run separately: LxBox has read the config with this RPC since `v1.14.0-lx.17`; dropped by the owner 2026-09-24
