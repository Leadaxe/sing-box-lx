# TASKS: 127 — LXD_INFO_PLATFORM

> 🌐 English version: **[TASKS.md](TASKS.md)**.

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · план — [PLAN.md](PLAN.ru.md)

- [x] 1. PLAN/TASKS; строка 127 в Roadmap и FEATURE 014
- [x] 2. Решения владельца 2026-10-11: `init_system` хоста + `service` процесса; один детектор linux; `platform` из build info — спека переписана
- [x] 3. `detectLinuxInit` общий для рецепта и паспорта; `detectInitSystem`; `releasePlatform`; платформенные `platformInitSystemEnv`
- [x] 4. Пять полей в `/admin/info`
- [x] 5. Табличные тесты; `fakeInit` на `linuxInitProbe`; тесты пакета зелёные, linux-тесты компилируются
- [x] 6. lxd-daemon EN/RU, changelog, FEATURE, Roadmap
- [x] 7. IMPLEMENTATION_REPORT.md; статус I
- [ ] 8. Ручная проверка: роутер `linux-arm64`/`procd`/`true`, Mac со службой `darwin-arm64`/`launchd`/`true`, `sing-box lxd` руками — `service:false`. 2026-10-12 частично: на RouteRich тестовая сборка `bab56fe12` показывает `Platform: linux-arm64`, `Init: procd` в `sing-box version`; Mac — `darwin-arm64`/`launchd`; поля `/admin/info` — через лаунчер, когда получит поддержку
