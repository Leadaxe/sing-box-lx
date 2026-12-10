# PLAN: 129 — LXD_UPDATE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `lxd/update.go` | pure `parseLxVersion`/`compareLxVersion`, `parseChecksums`, `extractBinary` (sha256 stream → gzip → tar → `.new`), `serviceCommands`; the `runUpdate(env, options)` orchestrator with an injectable `updateEnv`; `Update()` — the real environment (HTTP client with a 10 min timeout, proxy from env) |
| `lxd/update_unix.go`, `lxd/update_windows.go` | `freeBytes` (`Statfs`), `runCombined`, `runtimeGOOS/GOARCH` |
| `lxd/initsystem.go` | `PlatformSummary()` for `sing-box version` |
| `cmd/sing-box/cmd_lxd_lx.go` | the `lxd update` subcommand with flags; `Long` of `lxd` about `commands` and `update` |
| `cmd/sing-box/cmd_version.go` | one `// lx:` hook line `versionExtraLx()` |
| `cmd/sing-box/cmd_version_lx.go`, `cmd_version_nolx.go` | hook body under `with_lxd` / an empty stub |
| `scripts-lx/openwrt/lxd-openwrt-setup*.sh`, `README*.md` | `commands.update` in `daemon.json`; lines in "Service and logs" (`Служба и логи`) |
| `lxd/update_test.go` | tests from §3 |
| `docs-lx/lxd-daemon.md`, `.ru.md` | a row in §4, §8.4, §8.6 |
| `docs-lx/lx-changelog.md`, `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`, `SPECS/README.md` | rows for 129 and the "127→128→129" paragraph |

## What does not change

- `daemon.json`, state, resources, the init script; macOS/Windows install paths.

## Verification

- `gofmt`, `go vet` (darwin, `GOOS=linux/windows`), `go build ./cmd/sing-box` without tags and with the full set, `go test -tags "$(make -s -f Makefile.lx lx-print-tags)" -ldflags=-checklinkname=0 ./lxd/`.
