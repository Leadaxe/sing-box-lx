# TASKS: 127 — LXD_INFO_PLATFORM

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. PLAN/TASKS; row 127 in the Roadmap and FEATURE 014
- [x] 2. Owner's decisions 2026-10-11: the host's `init_system` + the process's `service`; one linux detector; `platform` from build info — the spec was rewritten
- [x] 3. `detectLinuxInit` shared by the recipe and the passport; `detectInitSystem`; `releasePlatform`; the platform `platformInitSystemEnv`
- [x] 4. Five fields in `/admin/info`
- [x] 5. Table tests; `fakeInit` on `linuxInitProbe`; the package tests are green, the linux tests compile
- [x] 6. lxd-daemon EN/RU, changelog, FEATURE, Roadmap
- [x] 7. IMPLEMENTATION_REPORT.md; status I
- [ ] 8. Manual check: a router `linux-arm64`/`procd`/`true`, a Mac with the service `darwin-arm64`/`launchd`/`true`, `sing-box lxd` by hand — `service:false`. 2026-10-12 partly: on RouteRich the test build `bab56fe12` shows `Platform: linux-arm64`, `Init: procd` in `sing-box version`; Mac — `darwin-arm64`/`launchd`; the `/admin/info` fields — through the launcher, when it gets support
