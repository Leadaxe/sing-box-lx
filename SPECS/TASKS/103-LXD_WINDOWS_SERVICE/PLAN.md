# PLAN: 103 — LXD_WINDOWS_SERVICE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Files

| File | Tag | Contents |
|------|-----|----------|
| `lxd/aclcheck.go` | `with_lxd` | portable predicate of invariant 2.2: `aclViolation(path, ownerSID, aces, level)` over SID strings and masks (own constants, no `x/sys/windows`); "ancestor" and "copy" levels; SID allowlist; error texts |
| `lxd/aclcheck_test.go` | `with_lxd` | table test of the predicate — runs on Linux in CI |
| `lxd/execset.go` | `with_lxd` | copy set: the `installSetMarker` sidecar (`source`, `version`, `installed_at`, `service`, `files[{name, sha256}]`), read/write via temp+rename, set hash, set comparison, classification of directory files (member, sidecar, `.old`/temp leftover, extra), uninstall/`--keep-copy` decisions by set |
| `lxd/execset_test.go` | `with_lxd` | sidecar, idempotency, uninstall/keep-copy decisions, extra files — on Linux |
| `lxd/execcopy.go` | `with_lxd` | name decoupling: `execCopyBase = "sing-box-lxd"`, `execCopyName` = base + the platform's exe suffix, `installMarkerName = execCopyBase + ".install.json"`; on darwin the values stay as they were |
| `lxd/execcopy_test.go` | `with_lxd` | golden test of the macOS sidecar JSON |
| `lxd/execsafe.go` | `with_lxd` | `selfCheckEnv` is generalized: `privileged`, `serviceContext`, `serviceLabel`, `check func(path) error` instead of `euid`/`ppid`/`xpcService`; `evaluateSelfCheck` also returns an `INFO` line for a check passed in service context; `ServiceVerdict`, severity, codes — unchanged |
| `lxd/execsafe_unix.go` | `with_lxd && unix` | `lstatOwner` as is; builds `selfCheckEnv` from euid, ppid, `XPC_SERVICE_NAME` (the semantics of [SPEC 100 §2.8](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) do not change) |
| `lxd/execsafe_windows.go` | `with_lxd && windows` | reads the owner and DACL from a handle without following links, translates them into predicate input; chain from the volume root; volume check (`GetDriveType`, `GetVolumeInformation`); enabling token privileges; `selfCheckEnv` from `IsElevated()` and `svc.IsWindowsService()` |
| `lxd/execsafe_other.go` | `with_lxd && !unix && !windows` | stub as it is now |
| `lxd/privilege_unix.go`, `lxd/privilege_windows.go`, `lxd/privilege_other.go` | `with_lxd` + platform | `ServiceActionPrivileged() bool` and the hint text (`sudo` / `run as administrator`) |
| `lxd/service_windows.go` | `with_lxd && windows` | paths (`KnownFolderPath`), `windowsServiceEnv` with the interfaces `scmAPI` (open/create/update/delete/start/stop/query/config/security) and `aclAPI`; `PrepareServiceHome` (2.3); placing the set (2.4); `InstallService`, `InstallServiceCopy`, `UninstallService`, `ServiceStatus`, `InstallUserService` (error), `DefaultServiceStateDir`, `ServiceInstallIsAdvisory = false`, `ServiceRestartCommand`, `ServiceDefaultLogFile`; verdict judges; dry-run plans |
| `lxd/service_windows_test.go` | `with_lxd && windows` | state transitions and anomalies through substituted `scmAPI`/`aclAPI` in a temporary directory; `ComposeCommandLine`/`DecomposeCommandLine`; live test under `LX_WINDOWS_SCM_LIVE=1` |
| `lxd/svcrun_windows.go` | `with_lxd && windows` | `IsWindowsService()`, the `svc.Handler` handler (2.10), `RunService(prepare, run)` |
| `lxd/svcrun_other.go` | `with_lxd && !windows` | `IsWindowsService() = false`, `RunService` is not called |
| `lxd/logredirect_windows.go` | `with_lxd && windows` | `logRotationSupported = true`; opening a single handle, `SetStdHandle`, replacing `os.Stdout`/`os.Stderr`, `log.SetStdLogger`; rotation by copy with truncation |
| `lxd/logrotate.go` | `with_lxd` | seam for the rotation strategy: `rename` (Unix, as now) or copy with truncation (Windows); the "log was deleted" check only with `rename` |
| `lxd/logredirect_stub.go`, `lxd/service_stub.go` | `with_lxd && !darwin && !linux && !windows` | narrowing the tags |
| `lxd/service_darwin.go`, `lxd/service_linux.go` | | `ServiceRestartCommand`, `ServiceDefaultLogFile` (empty), `PrepareServiceHome` (no-op) |
| `lxd/daemon.go` | `with_lxd` | a `<-ctx.Done()` branch in the `Run` loop, handled like SIGTERM |
| `lxd/invitefile_unix.go`, `lxd/invitefile_windows.go` | `with_lxd` + platform | `CreateInviteFile(path)`: `O_EXCL|O_NOFOLLOW` / `CREATE_NEW` + a `GetFinalPathNameByHandle` check |
| `cmd/sing-box/cmd_lxd_lx.go` | `with_lxd` | flags `--invite-out`, `--invite-name` (on `lxd`) and `--invite-out` (on `client add`); `ServiceActionPrivileged` instead of `os.Getuid()`; `PrepareServiceHome` before `prepareServiceConfig`; `log_file` by `ServiceDefaultLogFile`; the restart line and the mint hint by platform; exit code 1 when minting with `--invite-out` fails; an SCM branch in `lxdMain` (`RunService`); an access error on `daemon.json` in `clientStateDir`; `install-user` on Windows is an error |
| `cmd/sing-box/cmd_lxd_lx_test.go` | `with_lxd` | invite flags, name selection, print decisions |
| `cmd/sing-box/dllsearch_windows_lx.go` | `with_lxd && windows` | `init()`: `SetDefaultDllDirectories` with a prior `Find()` of the procedure |
| `cmd/sing-box/cronetpin_windows_lx.go` | `with_lxd && windows && with_purego && with_naive_outbound` | §4.2 item 2: remembering the `cronet.LoadLibrary` failure when `libcronet.dll` is missing next to the exe |
| `.github/workflows/lx-ci.yml` | | a `GOOS=windows go vet` step in lint; a `test-windows` job on `windows-latest` (§4.2 item 9) |
| `docs-lx/lxd-daemon.md`, `docs-lx/lxd-daemon.ru.md`, `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`, `docs-lx/lx-changelog.md` (section `v1.14.2-lx.2`) | | documentation (TASKS item 9) |

Upstream files: zero. `x/sys/windows/svc` and `svc/mgr` are already in the module (`golang.org/x/sys
v0.47.0`, used by `experimental/boxdd`); there are no new dependencies. Token privileges
are enabled through `x/sys/windows` (`LookupPrivilegeValue`, `AdjustTokenPrivileges`), without
`go-winio`.

## Implementation decisions

- **A separate sidecar for Windows.** A shared structure with `omitempty` on the new fields
  would keep the macOS JSON unchanged, but the Windows sidecar would carry empty `sha256`,
  `plist_path`, `label` fields that are not in the contract of SPEC 141 §3 item 3. A separate
  `installSetMarker` lives in the portable `execset.go`: the macOS sidecar and its decisions
  (`removeInstalledCopy`, `unbindInstalledCopy`) are not touched, and the set decisions are
  tested on Linux. The price is two parallel branches of uninstall decisions; they share
  `sha256File`, the temp+rename write and the line texts.
- **The ACL predicate works on strings.** SIDs are strings, masks are our own constants. The
  test runs on Linux without Windows, like the predicate of [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md). Reading the ACL and
  translating it into these types lives in `execsafe_windows.go`, covered by a Windows test.
- **`windowsServiceEnv`** repeats the darwin `serviceEnv`: the SCM and ACL reading are
  interfaces, file operations are real, in a temporary directory. The table test of the
  transitions runs on `windows-latest` without a real service.
- **status opens the SCM itself** (`OpenSCManager(SC_MANAGER_CONNECT)`,
  `OpenService(QUERY_CONFIG|QUERY_STATUS|READ_CONTROL)`) and wraps the handle in
  `mgr.Service`: `mgr.Connect()` does not work without privileges.
- **The install order on Windows:** privileges → data directory (2.3) → `daemon.json` → stop →
  set → service configuration → start → status → invite. The data directory comes before
  `daemon.json` because `prepareServiceConfig` writes a secret.
- **The log is one handle and rotation by copying.** `rename` of a live file on Windows is
  impossible without `FILE_SHARE_DELETE` and would leave writers on the old file; a channel
  through a pipe was rejected: on `throw` the runtime stops the world, the pump goroutine does
  not read, writing a panic into a full pipe hangs the process, and the SCM does not see the crash.
- **The service context on Windows** = the `lxd` command and `svc.IsWindowsService()`. The
  service name cannot be determined cheaply from the process; an `lxd` installed as a service
  under another name also gets the strict mode.
- **The `ctx.Done()` branch in `Run`** is shared by all platforms: on Unix nobody calls the
  cancel, so the behavior does not change.
- **`--invite-name` is only on install.** On `client add` the name is already set by `--name`
  (`cmd_lxd_lx.go:117`); the launcher calls `client add --name singbox-launcher --invite-out`
  (SPEC 141 §5.1). The default `singbox-launcher` applies only with `--invite-out`, so that
  the install invite on macOS without flags does not change the client name.

## Risks

- **SCM start timeout (1053).** The initialization of the sing-box packages before `main` and
  reading `daemon.json` must fit into 30 s before `StartPending`; checked by a live run.
- **Lost lines during rotation** in the window between copying and truncation — an accepted
  price of the copy scheme.
- **Taking over `ProgramData` through TOCTOU.** The walk goes over handles opened without
  following links, ownership is taken before walking the children; hard links and reparse
  points are a refusal. What remains is an open foreign handle taken before the takeover: it
  survives a DACL change. The secret question is §4.2 item 6.
- **The `test-windows` job.** A Windows runner is slower than Linux; a build with the full tag
  set plus tests is estimated at 10–15 min per run. The repository is public, minutes are free;
  if it takes longer than 15 min, narrow it to `workflow_dispatch` and tags (§4.2 item 9). The
  runner's administrator rights are checked in the first step; the live SCM test is skipped without them.
- **The launcher and `classic.log`, `.old` leftovers** — need changes in SPEC 141 (§4.2
  items 4, 5); until then the launcher may show `Stale` after an update while classic is alive.
- **Repeated install with the Services snap-in open** (1072) — an error with a hint,
  there is no automatic workaround.
