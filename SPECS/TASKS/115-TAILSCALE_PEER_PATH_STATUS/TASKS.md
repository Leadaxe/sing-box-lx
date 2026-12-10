# TASKS: 115 — TAILSCALE_PEER_PATH_STATUS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. Contract with the launcher: fields, enum, unary call, no tick — agreed and approved by the owner 2026-10-07
- [x] 2. proto: `GetTailscaleStatus`, `TailscaleStatusRequest`, `TailscalePeer` 18–22, `TailscaleEndpointStatus.health`, the `TailscalePeerPath` enum; regeneration
- [x] 3. `adapter`: path constants, `TailscaleStatusProvider`, fields in `lx:` blocks
- [x] 4. `protocol/tailscale`: common collector, `TailscaleStatus()`, `fillTailscalePeerPath`, `Health`
- [x] 5. daemon: handler + stub + enum mapping; fields in the stream converter
- [x] 6. libbox: `GetTailscaleStatus`, `TailscalePeer` fields, `Health()`
- [x] 7. CLI `sing-box api tailscale peers`
- [x] 8. Tests: `protocol/tailscale`, `daemon`, `experimental/libbox` with `-race` and `LX_TAGS`; `go build ./...` without tags
- [x] 9. SPEC, PLAN, TASKS, CONSUMERS, report; FEATURE 006; Roadmap; `lxd-grpc-api(.ru).md`; changelog
- [ ] 10. Live run on a tailnet through the launcher after rc.2 → D
- [ ] 11. Next spec: `Connection.tailscalePeerID` via `PeerForIP` (after the launcher resyncs daemonpb)
