# PLAN: 128 — LXD_COMMANDS

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `lxd/commands.go` | `validateCommands`, `commandRunner` (outcome directory, `view` from files, `start` under a mutex), `commandEnv`, `commandOutcomeDir`, three handlers, `clientNameOf` |
| `lxd/commands_unix.go`, `lxd/commands_windows.go` | `spawnDetached` (`/bin/sh` wrapper, `Setsid`, wrapper variables do not leak into the command); Windows — `commandsSupported = false` |
| `lxd/daemonconfig.go` | `Commands map[string]string`, validation in `LoadDaemonConfig` |
| `lxd/daemon.go`, `lxd/apply.go`, `lxd/admin.go` | `Options.Commands`, `controller.commands`, routes under `if c.commands != nil` |
| `lxd/clients.go` | `nameOf(fingerprint)` for the audit and `LXD_CLIENT` |
| `cmd/sing-box/cmd_lxd_lx.go` | `Commands: fileConfig.Commands` |
| `lxd/commands_test.go` | tests from §3 |
| `docs-lx/lxd-daemon.md`, `.ru.md` | the `commands` row in §3, three routes in §10, §8.5 |
| `docs-lx/lx-changelog.md`, `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`, `SPECS/README.md` | rows for 128 |

## What does not change

- The admin-plane gate, `/admin/apply`, `/admin/logs`; zero upstream files.

## Verification

- `gofmt`, `go vet` (darwin, `GOOS=linux/windows`), `go test -tags "$(make -s -f Makefile.lx lx-print-tags)" -ldflags=-checklinkname=0 ./lxd/`.
