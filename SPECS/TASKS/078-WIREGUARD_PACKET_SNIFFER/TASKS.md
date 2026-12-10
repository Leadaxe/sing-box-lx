# TASKS: 078 — WIREGUARD_PACKET_SNIFFER

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. `constant/protocol.go`: `ProtocolWireGuard` under a marker
- [x] 2. `common/sniff/wireguard_lx.go`: sniffer by type/size
- [x] 3. `route/route.go`: `sniff.WireGuard` before `sniff.UTP` in the defaults
- [x] 4. `route/rule/rule_action.go`: name `wireguard` in `sniffer`
- [x] 5. Tests `common/sniff/wireguard_lx_test.go` (positive, negative, order vs uTP)
- [x] 6. Docs: a row in `docs/configuration/route/sniff.md` + `.zh.md`
- [x] 7. `go test ./common/sniff/ ./route/...`, `go vet`, `make -f Makefile.lx lx-build`, `sing-box check`
- [x] 8. Live run through the binary: initiation → `wireguard`, uTP SYN → `bittorrent`
- [x] 9. FEATURE 016-SNIFF, rows in `SPECS/README.md` and `SPECS/FEATURES/README.md`
- [x] 10. Changelog section (`v1.14.0-lx.33`); the field run on RouteRich was not done, dropped by the owner 2026-09-24
