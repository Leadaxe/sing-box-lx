# TASKS: 128 — LXD_COMMANDS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. SPEC approved 2026-10-11; question round 2026-10-12 (uniform gate, outcome next to the log, body → 400, unix, `LXD_CLIENT`)
- [x] 2. The `commands` key + validation; `Options.Commands`; runner, detached wrapper, outcome files, environment
- [x] 3. Routes `GET/POST /admin/commands[/{name}]`; audit
- [x] 4. Tests: validation, outcome, environment, `409`+detached+restart+`lost`, routes/`400`/`404`, directory and cleanup
- [x] 5. lxd-daemon EN/RU (§3, §8.5, §10), changelog, FEATURE, Roadmap; IMPLEMENTATION_REPORT; status I
- [x] 6. The OpenWrt installer writes `commands.update` — done together with [129](../129-LXD_UPDATE/SPEC.md)
- [ ] 7. Live check on the router (together with [127](../127-LXD_INFO_PLATFORM/SPEC.md)/[129](../129-LXD_UPDATE/SPEC.md)): `"echo": "echo $LXD_PLATFORM"` → `POST` → `GET` = `linux-arm64`, `exit_code: 0`. 2026-10-12: RouteRich runs a test build with `commands` (`update`, `echo`) in `daemon.json` — the daemon started, the `/root/commands/` directory was created; `POST`/`GET` — through the launcher, once it gets support
