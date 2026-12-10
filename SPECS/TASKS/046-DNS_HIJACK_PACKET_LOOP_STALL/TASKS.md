# TASKS: 046 — DNS_HIJACK_PACKET_LOOP_STALL

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. `route/router.go`: the field `dnsHijackSem` + initialisation (cap 256)
- [x] 2. `route/dns.go`: `HijackDNSPacket` → TryAcquire + go-wrap, `// lx: 046`
- [x] 3. Behaviour test `route/dns_hijack_test.go`: a hung exchange does not block the next hijack; a limit overflow drops, does not block
- [x] 4. `go build ./...` + `go test ./...`
- [x] 5. AAR build (CI run 30760597706), emulator repro: 6 min of hammering the dead ru path → ICMP 120/120 ok, DNS of live paths 117/120 (3 fails — the netd pool, did not reach the core), the core answers in 30–50ms. On the old core the same scenario — a full death of ICMP+DNS in waves
- [x] 6. Device verification on CPH2411 (the incident config) — not performed; in the field with `v1.14.0-lx.20-rc.2` without complaints, lifted by the owner 2026-09-24
- [x] 7. A row in the register `SPECS/FEATURES/004-HOTFIXES/FEATURE.md`
- [x] 8. The rc release: `v1.14.0-lx.20-rc.2` (notes `docs-lx/releases/v1.14.0-lx.20-rc.2.md`, a changelog section)
