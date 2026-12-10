# TASKS: 129 — LXD_UPDATE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. SPEC approved 2026-10-11; question round 2026-10-12 (`--service`, restart failed ≠ rollback, proxy from env, repo hardcoded, `check` skipped without `last_good.json`)
- [x] 2. Pure functions: versions, `SHA256SUMS`, streaming unpack, init commands
- [x] 3. `runUpdate` with an injectable environment; `Update()`; the `lxd update` subcommand
- [x] 4. `sing-box version`: `Platform:` / `Init:` / `Update:` through the `// lx:` hook
- [x] 5. OpenWrt installer: `commands.update`; README
- [x] 6. Tests: versions, `SHA256SUMS`, unpack/checksum/two binaries, success, rollback, restart failed, `--no-restart`/unknown init, `--dry-run`/up to date/downgrade, `--prerelease`/guards
- [x] 7. lxd-daemon EN/RU, changelog, FEATURE, Roadmap; IMPLEMENTATION_REPORT; status I
- [x] 8. Live run on the router before the tag: `POST /admin/commands/update` → `done: … is running`, `/admin/info.version` is new; a repeat → `already up to date`. 2026-10-12 partial: on RouteRich `sing-box lxd update --dry-run` → `installed 1.14.3-lx.15-test128, available 1.14.3-lx.15 (linux-arm64) … would download … via procd`, exit 0; the real swap — by the launcher button (the test build is marked with a non-release version, the updater will install the regular lx.15); 2026-10-12 full: launcher → `POST /admin/commands/update`, lx.15-test128 → lx.16, `done: 1.14.3-lx.16 is running`, exit 0 — but the core of the new daemon did not come up (`TUNSETIFF: device or resource busy`, VPN down for ~80 s until a manual restart) → §2.6
- [x] 9. §2.6: `EBUSY` retry at daemon start (`startRetryingBusy`), `/admin/status` as an operator route, step 8b `waitForCore` in update; tests; lxd-daemon EN/RU, changelog, report — 2026-10-12
- [x] 11. §2.7 (issue #79): low-space mode — `lxd/update_lowspace.go`, switch from `runUpdate` when space runs short, `--low-space`, hidden handoff flags, tests for both sides — 2026-11-23
- [x] 12. UPX step in `lx-release.yml`: `qemu-user` where there is no `qemu-user-static` (ubuntu-26.04) — 2026-11-23; checked by the very next tag
- [ ] 13. Live check of §2.7: a stand with `--low-space` (order, downtime, peak RAM), then a router with a ubifs overlay — behavior on `ENOSPC`, procd `stop` does not kill the updater, `/tmp` is executable
- [ ] 10. Live check of §2.6 on the router's next update (lx.16 → lx.17): `core started` in `update.log`, no `staying up` in `lxd.log`
