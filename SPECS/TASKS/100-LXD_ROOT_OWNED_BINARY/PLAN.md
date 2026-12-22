# PLAN: 100 — LXD_ROOT_OWNED_BINARY

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Files

| File | Tag | Contents |
|------|-----|----------|
| `lxd/execsafe.go` | `with_lxd` | the label `launchdLabel`; the predicate `rootOwnedViolation` (uid, mode → error); the walk `checkRootOwnedChain`; the pass that creates directories `ensureRootOwnedDir`; `ServiceVerdict` with severity order and exit codes; the self-check `CheckServiceExecutable` / `evaluateSelfCheck` |
| `lxd/execsafe_unix.go` | `with_lxd && unix` | `lstatOwner`: uid/gid/mode from `syscall.Stat_t` |
| `lxd/execsafe_other.go` | `with_lxd && !unix` | `lstatOwner` — a "not supported" error |
| `lxd/execcopy.go` | `with_lxd` | `resolveOwnExecutable`, `sha256File`, `installExecCopy` (temp+fsync+chown+chmod+verify+rename, dry-run, the `beforeVerify` hook), the sidecar `installMarker` (write temp+rename / read), the uninstall decision `removeInstalledCopy`, `executableIdentity` (background hash for `/admin/info`) |
| `lxd/execsafe_test.go`, `lxd/execcopy_test.go` | `with_lxd` | predicate, chain, directory, self-check; copying, sidecar, uninstall decisions — on any CI host without root |
| `lxd/service_darwin.go` | `with_lxd && darwin` | `serviceEnv` (source, root/chown, scopes, launchctl — replaceable); `placeCopy` (the shared install/copy step); `InstallService`, `InstallServiceCopy`, `UninstallService`, `ServiceStatus`; dry-run plans; the status report and the judges `judgeDaemon`/`judgeCopyOnly`/`judgeUserAgent`; plist parsing (`Program`/`ProgramArguments`, binary plist via `plutil`) and `launchctl print` |
| `lxd/service_darwin_test.go` | `with_lxd && darwin` | a table test of state transitions and anomalies through `serviceEnv` in a temporary directory; plist round trip; dry-run install/copy; `launchctl print` |
| `lxd/service_linux.go`, `lxd/service_stub.go` | | signatures of `InstallService`/`UninstallService` (+`execDir`); `InstallServiceCopy`, `ServiceStatus` — "macOS only" |
| `lxd/service_linux_test.go` | | calls updated for the new signature |
| `lxd/apply.go`, `lxd/daemon.go`, `lxd/admin.go`, `lxd/admin_test.go` | | the controller field `executable`, background hash at start, `executable`/`executable_sha256` in `/admin/info` |
| `cmd/sing-box/cmd_lxd_lx.go` | `with_lxd` | `--service=copy|status`, `--exec-dir`, `--allow-unsafe-exec`; the status exit code; the self-check before the daemon starts; a wrapper `commandRun.Run` with the same check (only `WARN` outside the service) |
| `.github/workflows/lx-ci.yml` | | the step `GOOS=darwin go vet ./lxd/ ./cmd/sing-box/` in lint |

Upstream files: zero (`cmd_run.go` is untouched: `Run` is wrapped from the `init()` of our file).

## Implementation decisions

- **The predicate is separate from stat.** `rootOwnedViolation(path, uid, mode)` does not touch the disk;
  the walks take stat from the package variable `ownerLstat` — tests substitute a table or
  "root owns everything" (a real tree with uid 0).
- **Copying writes its steps to an `io.Writer`**: install prints to stdout, a test reads the buffer.
  `chown` is an option (root is present), dry-run is an option, `beforeVerify` corrupts the temporary file
  in the sha mismatch test.
- **One placement step** (`placeCopy`) for install and copy: the only difference is the
  `plist_path` of the sidecar. Hence "copy → install without copying again" and a no-op
  on repeated copy.
- **`serviceEnv`** separates the state machine from the machine: source, root/chown flags,
  scopes, `launchctl` are fields. The table test runs the install/copy/uninstall/
  status in a temporary directory without root and launchd.
- **The sidecar carries `plist_path` and `label`**: uninstall removes only its own copy; status
  tells installed, copy only and half-dismantled states apart.
- **Service context** = `ppid == 1 && XPC_SERVICE_NAME == label`: launchd sets this
  variable for every job; `nohup`/double fork give ppid 1 without the label. A strict refusal is
  only for the service.
- **The hash for `/admin/info` is in the background**: on a router, sha256 of a 40 MB binary takes seconds,
  and the control channel comes up first (FEATURE 014 §4).
- **status without root**: the plist, the sidecar and the copy are readable by everyone;
  `launchctl print system/…` works without root.
- **Codes 3 and 4** (NOT INSTALLED, COPY ONLY) are separate from both `OK` and "a reinstall
  is needed": the launcher in service mode and in classic mode needs different answers.

## Risks

- Existing system installs do not start after the binary is updated until
  reinstalled — release notes and docs; after the pin bump the launcher sees `UNSAFE` in status and
  reinstalls.
- Parsing `launchctl print` — Apple's text format with no contract; it is used only
  for printing, the verdict does not depend on it.
