# TASKS: 150 — QUIC_DETOUR_OVERSIZE_DATAGRAM

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Order — per [PLAN.md](PLAN.md).

- [x] 1. SPEC (EN + RU) / PLAN / TASKS
- [x] 2. `common/lxdatagram`: `TruncateReads`, `Dialer`, units
- [x] 3. Seams: masque (`connectH3WithBudget`), hysteria2, tuic; the masque red/green test
- [x] 4. Tests of the four packages under `-race`, the `LX_TAGS` build, gofmt, lx-ci
- [x] 5. A live run on a Mac through relays with UDP (n009 plain/XUDP 4/4 in 20 s; n002 broke on its own that day)
- [x] 6. Docs: FEATURE 009, FEATURE 004, the index, the Roadmap
- [x] 7. A hysteria2/tuic loopback stand through a vless detour with a thrown-in WARP ladder: before the fix `short buffer`, with the fix 7/7 (SPEC §3)
- [ ] 8. The reporter's device (LxBox) — left to the reporter
