# TASKS: 100 — LXD_ROOT_OWNED_BINARY

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. SPEC/PLAN/TASKS; lines in feature 014, the feature index and the Roadmap
- [x] 2. Invariant predicate + chain walk + table tests (Linux without root)
- [x] 3. Safe copying + sidecar + uninstall check + tests
- [x] 4. darwin: install (directory, copy, sidecar, chown support, plist), `--service=copy`, dry-run with a plan, uninstall by the sidecar (with and without plist), `--service=status` with codes 0/2/3/4, `--exec-dir`; table test of transitions and anomalies, plist, dry-run, `launchctl print`
- [x] 5. Self-check at start (`ppid 1` + `XPC_SERVICE_NAME`), `--allow-unsafe-exec`, the same check for `sing-box run`; test of the contexts
- [x] 6. `/admin/info`: `executable`, `executable_sha256`; admin_test
- [x] 7. CI: `GOOS=darwin go vet ./lxd/ ./cmd/sing-box/` in lint
- [x] 8. Docs `lxd-daemon(.ru).md`, feature 014, changelog `v1.14.1-lx.11`, release notes, IMPLEMENTATION_REPORT
- [ ] 9. Manual check by the owner under sudo (install/status/reinstall/copy/uninstall) → status D
