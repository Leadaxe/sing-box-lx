# TASKS: 103 — LXD_WINDOWS_SERVICE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. SPEC/PLAN/TASKS; rows in the Roadmap and in feature 014; decisions on §4.2
- [x] 2. Portable part: decoupling the copy and sidecar names, the set sidecar `files[]` and the uninstall/keep-copy decisions by set, `--invite-out`/`--invite-name` (+ `client add --invite-out`), the self-check `INFO` line, the "privileged" predicate, the `ctx.Done()` branch in `lxd.Run`; tests on Linux, golden test of the macOS sidecar
- [x] 3. Windows invariant: portable ACL predicate + table test; `execsafe_windows.go` (reading owner/DACL without following links, chain from the volume, NTFS/fixed), self-check by the 2.11 contexts
- [x] 4. Copy and data: `PrepareServiceHome` (taking over `ProgramData`, `state\`, `logs\`), placing the set with `.old`/temp/sha/rename, DACL of the copy directory, extra files
- [x] 5. SCM: install (stop → set → `CreateService`/`UpdateConfig`, recovery with `NonCrashFailures`, service DACL → start), uninstall (`--keep-copy`, `--purge`, dry-run), status without privileges with codes 0/2/3/4/5/1; `svc.Run` and the handler; Windows tests through a substitute SCM
- [x] 6. Windows log: one handle, `SetStdHandle`, `SetStdLogger`, rotation by copying; `log_file` in `daemon.json` at install
- [x] 7. `dllsearch_windows_lx.go` (`SetDefaultDllDirectories` with a procedure check); remembering the `libcronet.dll` failure (§4.2 item 2); `Chdir` to the state dir in `Execute` (§4.2 item 1)
- [x] 8. CI: `GOOS=windows go vet ./lxd/ ./cmd/sing-box/` in lint; the `test-windows` job (§4.2 item 9)
- [x] 9. Docs `lxd-daemon(.ru).md` (Windows section modeled on §7/§7.1), feature 014 (knobs, Windows paths), changelog `v1.14.2-lx.2`, IMPLEMENTATION_REPORT; release notes — the lead session at release time
- [x] 10. Live run on Windows (§5 item 8, items of §4.3), launcher pairing through `--invite-out` → status D — done (rc.1→rc.3, owner 2026-09-25)
