# TASKS: 124 — LXD_DEFAULT_EXEC_DIR_CREATE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. SPEC/PLAN/TASKS; row 124 in the Roadmap and FEATURE 014
- [x] 2. `checkExecDir(leafOnly)`: creating the last component of the default in install/copy, `would create` in dry-run
- [x] 3. `TestServiceDefaultExecDirCreated`; the tests of [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) are green
- [x] 4. the `--exec-dir` usage, lxd-daemon EN/RU, [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (a note about the replacement), changelog
- [x] 5. IMPLEMENTATION_REPORT.md; status I
- [ ] 6. A live run of `sudo sing-box lxd --service=install` on a clean Mac (without `/Library/PrivilegedHelperTools`)
