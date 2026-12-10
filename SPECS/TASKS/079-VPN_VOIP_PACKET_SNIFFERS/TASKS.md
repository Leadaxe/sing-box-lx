# TASKS: 079 — VPN_VOIP_PACKET_SNIFFERS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. Spec/plan/feature/roadmap
- [x] 2. `constant/protocol.go`: four constants (marker `sniff-lx`)
- [x] 3. `common/sniff/openvpn_lx.go` + tests (plain, tls-auth, tls-crypt, TCP, stream)
- [x] 4. `common/sniff/ike_lx.go` + tests (v2 500/4500, v1 main/aggressive)
- [x] 5. `common/sniff/tailscale_lx.go` + tests
- [x] 6. `common/sniff/sip_lx.go` + tests (INVITE/REGISTER, domain, stream)
- [x] 7. Cross-test of the default lists on all vectors (own + upstream)
- [x] 8. `route/route.go` (packet + stream defaults), `route/rule/rule_action.go`
- [x] 9. `go test` (+`-race`), `go vet`, `lx-build`, `sing-box check`
- [x] 10. Run through the binary's `direct` inbound (all four, synthetic packets; no real server)
- [x] 11. Docs: sniff.md/.zh.md; `docs-lx/lx-sniff.md` + `.ru.md`; link from lx-config
- [x] 12. Changelog (`v1.14.0-lx.33`); status D in SPEC/feature/roadmap (owner, 2026-09-24)
