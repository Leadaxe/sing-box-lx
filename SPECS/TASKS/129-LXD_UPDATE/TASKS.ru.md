# TASKS: 129 — LXD_UPDATE

> 🌐 English version: **[TASKS.md](TASKS.md)**.

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · план — [PLAN.md](PLAN.ru.md)

- [x] 1. SPEC утверждена 2026-10-11; раунд вопросов 2026-10-12 (`--service`, restart упал ≠ откат, прокси из env, репо зашит, `check` пропускается без `last_good.json`)
- [x] 2. Чистые функции: версии, `SHA256SUMS`, потоковая распаковка, команды init
- [x] 3. `runUpdate` с инжектируемым окружением; `Update()`; подкоманда `lxd update`
- [x] 4. `sing-box version`: `Platform:` / `Init:` / `Update:` через `// lx:`-хук
- [x] 5. Инсталлятор OpenWrt: `commands.update`; README
- [x] 6. Тесты: версии, `SHA256SUMS`, распаковка/сумма/два бинаря, успех, откат, restart упал, `--no-restart`/неизвестный init, `--dry-run`/актуально/даунгрейд, `--prerelease`/гварды
- [x] 7. lxd-daemon EN/RU, changelog, FEATURE, Roadmap; IMPLEMENTATION_REPORT; статус I
- [x] 8. Живой прогон на роутере до тега: `POST /admin/commands/update` → `done: … is running`, `/admin/info.version` новая; повтор → `already up to date`. 2026-10-12 частично: на RouteRich `sing-box lxd update --dry-run` → `installed 1.14.3-lx.15-test128, available 1.14.3-lx.15 (linux-arm64) … would download … via procd`, exit 0; настоящая подмена — кнопкой лаунчера (тестовая сборка помечена не-релизной версией, апдейтер поставит штатный lx.15); 2026-10-12 полный: лаунчер → `POST /admin/commands/update`, lx.15-test128 → lx.16, `done: 1.14.3-lx.16 is running`, exit 0 — но ядро нового демона не поднялось (`TUNSETIFF: device or resource busy`, VPN ~80 с до ручного restart) → §2.6
- [x] 9. §2.6: ретрай `EBUSY` на старте демона (`startRetryingBusy`), `/admin/status` операторским маршрутом, шаг 8b `waitForCore` в update; тесты; lxd-daemon EN/RU, changelog, отчёт — 2026-10-12
- [x] 11. §2.7 (issue #79): режим малого места — `lxd/update_lowspace.go`, переход из `runUpdate` при нехватке места, `--low-space`, скрытые флаги передачи, тесты обеих сторон — 2026-11-23
- [x] 12. Шаг UPX в `lx-release.yml`: `qemu-user` там, где нет `qemu-user-static` (ubuntu-26.04) — 2026-11-23; проверяется первым же тегом
- [ ] 13. Живая проверка §2.7: стенд с `--low-space` (порядок, простой, пик RAM), затем роутер с ubifs-оверлеем — поведение при `ENOSPC`, `stop` у procd не убивает апдейтер, `/tmp` исполняемый
- [ ] 10. Живая проверка §2.6 на следующем update роутера (lx.16 → lx.17): `core started` в `update.log`, без `staying up` в `lxd.log`
