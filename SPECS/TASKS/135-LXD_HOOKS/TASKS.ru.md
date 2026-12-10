# TASKS: 135 — LXD_HOOKS

> 🌐 English version: **[TASKS.md](TASKS.md)**.

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · план — [PLAN.ru.md](PLAN.ru.md)

- [x] 1. SPEC утверждён владельцем 2026-10-17; английский основной, русская копия
- [x] 2. ключ `hooks` + валидация; `Options.Hooks`; раннер: каталог, заготовки, «не настроен», гейт, исходы, `core_snapshot.json`, `recover`
- [x] 3. Исполнение в Unix: группа процессов, вывод в файл, `flock`, таймаут → `SIGKILL`; заглушка для Windows
- [x] 4. События в `bootstrap`/`Apply`/`Rollback`/`Start`/`Stop`/`shutdown`; `hooks` в `/admin/status`; аксессор `InterfaceName()` и сбор имён
- [x] 5. Тесты из §3 (конфиг, заготовки, события, сбои, таймаут, fatal, rollback, core_snapshot.json, вывод, гейт, flock, аксессор); `go vet` для трёх ОС
- [x] 6. OpenWrt `term_timeout 30` + абзац в README; lxd-daemon EN/RU (§3, Hooks, §10); changelog; проверка формулировок FEATURE
- [x] 7. IMPLEMENTATION_REPORT; статус SPEC → I (оба файла)
- [ ] 8. Ручные проверки владельца (§3): круг DNS в Mac-лаунчере, `kill -9` → `post_stop(recover)`, `update` на RouteRich без наложения
