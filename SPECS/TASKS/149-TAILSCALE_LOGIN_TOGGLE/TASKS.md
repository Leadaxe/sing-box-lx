# TASKS: 149 — TAILSCALE_LOGIN_TOGGLE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Order — per [PLAN.md](PLAN.md).

- [x] 1. SPEC/PLAN/TASKS
- [x] 2. The core: `TailscaleLoginProvider`, `SetEnabled`/`Enabled`/`IdleState`/`TailscaleLogin`, the checks in `DialContext`/`ListenPacketWithDestination`/`Logout`
- [x] 3. RPC: `.proto`, regeneration of `pb.go`, the handler and the stub, the libbox wrapper
- [x] 4. Units of `protocol/tailscale`, `daemon` (both builds), `experimental/libbox`
- [x] 5. Builds and tests per PLAN stage 3; javap; gofmt
- [x] 6. Docs
- [x] 7. Live run: login by key from `NeedsLogin`, turning off and on on a tailnet (LxBox, AVD, SaaS, 2026-11-02)
- [x] 8. Taildrop (SPEC §4): `disable_taildrop`, `senderID` in `TaildropFile`, units, docs
- [ ] 9. Live Taildrop run: refusal of receiving and sending, `senderID` of a received file (LxBox)
