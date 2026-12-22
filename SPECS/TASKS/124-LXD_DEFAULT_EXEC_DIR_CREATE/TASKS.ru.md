# TASKS: 124 — LXD_DEFAULT_EXEC_DIR_CREATE

> 🌐 English version: **[TASKS.md](TASKS.md)**.

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · план — [PLAN.md](PLAN.ru.md)

- [x] 1. SPEC/PLAN/TASKS; строка 124 в Roadmap и FEATURE 014
- [x] 2. `checkExecDir(leafOnly)`: создание последнего компонента дефолта в install/copy, `would create` в dry-run
- [x] 3. `TestServiceDefaultExecDirCreated`; тесты [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.ru.md) зелёные
- [x] 4. usage `--exec-dir`, lxd-daemon EN/RU, [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.ru.md) (пометка о замене), changelog
- [x] 5. IMPLEMENTATION_REPORT.md; статус I
- [ ] 6. Живой прогон `sudo sing-box lxd --service=install` на чистом маке (без `/Library/PrivilegedHelperTools`)
