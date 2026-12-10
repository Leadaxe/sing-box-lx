# TASKS: 106 — WG_ENDPOINT_TOGGLE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Order — per [PLAN.md](PLAN.md).

- [x] 1. SPEC/PLAN/TASKS
- [x] 2. Core: `EndpointToggle`, `SetEnabled`/`Enabled`, `disabled` in `resumeOnDial`/`SuspendIfIdle`/`IdleState`, `notReadyError()` in five places
- [x] 3. RPC: `.proto`, `pb.go` regeneration (protogen noise and gofumpt reverted), handler and stub
- [x] 4. Unit tests for `protocol/wireguard` and `daemon` (both builds)
- [x] 5. Builds and tests per PLAN stage 3; gofmt
- [x] 6. Docs and changelog
- [ ] 7. Live run through the launcher (`lxd`): disable an active node, dial refusal, enable, `GetOutbounds`
- [x] 8. Wrapper in `experimental/libbox` for LxBox: `CommandClient.SetEndpointEnabled` → `EndpointToggleResult`, unit tests
