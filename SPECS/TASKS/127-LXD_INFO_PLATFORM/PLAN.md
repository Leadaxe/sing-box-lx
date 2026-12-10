# PLAN: 127 — LXD_INFO_PLATFORM

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `lxd/initsystem.go` | `platformInfo`, `initSystemEnv`/`linuxInitEnv`, the pure `detectInitSystem` (host init + `service`), `detectLinuxInit` (the shared detector), `releasePlatform` from build info, `readPlatformInfo` |
| `lxd/initsystem_{linux,darwin,windows,stub}.go` | `platformInitSystemEnv()`: ppid, `XPC_SERVICE_NAME`, `IsWindowsService()`; linux — `linuxInitProbe` (replaceable in the recipe tests) |
| `lxd/service_linux.go` | `detectInit` — a wrapper over `detectLinuxInit`; the probe path variables are removed |
| `lxd/service_linux_test.go` | `fakeInit` replaces `linuxInitProbe`; `TestDetectInitPrefersPID1` moved to `initsystem_test.go` |
| `lxd/hostinfo.go`, `lxd/hostinfo_linux.go` | `parseOSRelease` — moved to a platform-independent file (os-release tests on any host) |
| `lxd/apply.go`, `lxd/daemon.go`, `lxd/admin.go` | `controller.platform`, computed in `Run`; five fields in `handleInfo` |
| `lxd/initsystem_test.go`, `lxd/admin_test.go` | table tests of the three pure functions; fields in the `/admin/info` tests |
| `docs-lx/lxd-daemon.md`, `.ru.md` | the `GET /admin/info` row, a phrase in §6 |
| `docs-lx/lx-changelog.md`, `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`, `SPECS/README.md` | rows 127 |

## What does not change

- `/admin/host`, `daemon.json`, flags; the `--service` recipes (only the source of detection).

## Verification

- `gofmt`, `go vet` (darwin and `GOOS=linux/windows/freebsd` with `with_lxd`), `go test -tags "$(make -s -f Makefile.lx lx-print-tags)" -ldflags=-checklinkname=0 ./lxd/` (go1.26.8), compiling the linux tests, building `./cmd/sing-box`.
