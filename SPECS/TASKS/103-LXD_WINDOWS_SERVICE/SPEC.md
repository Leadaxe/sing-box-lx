# SPEC: 103 — LXD_WINDOWS_SERVICE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — `lxd` as a Windows service (SCM) with a protected copy of the core, carrying the [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) model over |
| Status | D (done) — shipped in `v1.14.2-lx.2` (rc.1–rc.3); a live run on Windows 10 through the launcher: a service-context defect was found and closed in rc.3 (§4.4), the full install/status/uninstall cycle was confirmed by the owner 2026-09-25 |
| Branch | `spec103-lxd-windows-service` (from `lx`) |
| Base | `85c19039f` (after `v1.14.2-lx.1`) |
| Release | `v1.14.2-lx.2` |
| Related | [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (copy model, sidecar, verdicts, exit codes), [057](../057-LXD_MTLS_SERVICE/SPEC.md) (`--service`, `daemon.json`, invite), [065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md) (`/admin/logs`); launcher: SPEC 141 (the pair of this task, §3 — the agreed interface), SPEC 139 (launcher without privileges), SPEC 140 (installer) |

The owner's decision 2026-09-24: "we do it as a Windows service". The interface with the launcher
was agreed by the core session on 2026-09-24 (launcher SPEC 141, §3).

**Merge cost:** zero upstream files (since rc.3 — two `// lx:` lines in `daemon/server.go`, §4.4). The changes are the `lxd/` package (new files with the tag
`with_lxd && windows`, name decoupling in `execcopy.go`, a cancellation branch in `daemon.go`),
`cmd/sing-box/cmd_lxd_lx.go` and the new `cmd/sing-box/*_windows_lx.go`,
`.github/workflows/lx-ci.yml`, documentation.

## Contents

- [1. Motivation](#1-motivation)
- [2. Solution: an SCM service runs a protected copy](#2-solution-an-scm-service-runs-a-protected-copy)
  - [2.1 Paths](#21-paths)
  - [2.2 The "protected path" invariant](#22-the-protected-path-invariant)
  - [2.3 The data directory: taking ownership](#23-the-data-directory-taking-ownership)
  - [2.4 Placing the set (shared by install and copy)](#24-placing-the-set-shared-by-install-and-copy)
  - [2.5 The Windows sidecar](#25-the-windows-sidecar)
  - [2.6 `--service=install` (elevated)](#26---serviceinstall-elevated)
  - [2.7 `--service=copy` (elevated)](#27---servicecopy-elevated)
  - [2.8 `--service=uninstall` (elevated)](#28---serviceuninstall-elevated)
  - [2.9 States and `--service=status` (without privileges)](#29-states-and---servicestatus-without-privileges)
  - [2.10 The daemon under the SCM](#210-the-daemon-under-the-scm)
  - [2.11 Self-check at start](#211-self-check-at-start)
  - [2.12 The daemon log](#212-the-daemon-log)
  - [2.13 Invite to a file (all platforms)](#213-invite-to-a-file-all-platforms)
  - [2.14 DLL search](#214-dll-search)
  - [2.15 Privileges and platform details](#215-privileges-and-platform-details)
  - [2.16 Under SYSTEM](#216-under-system)
- [3. Interface for the launcher](#3-interface-for-the-launcher)
- [4. Boundaries and open points](#4-boundaries-and-open-points)
  - [4.1 Boundaries](#41-boundaries)
  - [4.2 Core decisions on open points (2026-09-24)](#42-core-decisions-on-open-points-2026-09-24)
  - [4.3 Checked only on a live Windows](#43-checked-only-on-a-live-windows)
  - [4.4 The rc.1/rc.2 defect and the fix (rc.3)](#44-the-rc1rc2-defect-and-the-fix-rc3)
- [5. Acceptance criteria](#5-acceptance-criteria)

---

## 1. Motivation

On Windows `lxd` builds (the release `windows-amd64`/`windows-arm64` carry `with_lxd`), but
everything that makes it a service is a stub:

- `lxd/service_stub.go` (`with_lxd && !darwin && !linux`): `--service=install|copy|uninstall|status`
  return "macOS only", `ServiceInstallIsAdvisory = true`.
- `lxd/logredirect_stub.go`: `logRotationSupported = false`, the daemon does not own the log.
- `lxd/execsafe_other.go`: `lstatOwner` is always an error; `CheckServiceExecutable` reads
  `os.Geteuid()`, which is `-1` on Windows, so the self-check is not run.

On Windows the launcher starts the core with administrator rights from
`%LOCALAPPDATA%\singbox-launcher\bin` — a directory any user process can write to
(launcher SPEC 141 §1). Whoever replaces `sing-box.exe` or `libcronet.dll` there runs their own
code with high integrity at the next VPN start: the same class of defect [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) closed on macOS.
The second reason is VPN before the user logs in: a service with autostart is needed that brings up
last-good without the launcher.

## 2. Solution: an SCM service runs a protected copy

The [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) semantics are carried over one to one: launchd → SCM, uid 0 and mode → owner and
DACL, `ProgramArguments[0]` → argv[0] from `BinaryPathName`, a copy of one file → a set of files.
The states, verdicts, exit codes and texts of the `lxd:` lines are the same, unless stated otherwise.

### 2.1 Paths

The roots are taken through `windows.KnownFolderPath` (`FOLDERID_ProgramFiles`,
`FOLDERID_ProgramData`); `C:\` below is only an example.

| What | Path | Owner / DACL |
|---|---|---|
| copy directory | `<ProgramFiles>\sing-box-lxd\` | Administrators; `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FRFX;;;AU)` |
| executable | `…\sing-box-lxd\sing-box-lxd.exe` | Administrators; `D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;AU)` |
| libraries | `…\sing-box-lxd\libcronet.dll`, `…\sing-box-lxd\wintun.dll` (since 2026-12-28 `sing-tun` has no copy of it inside) — those that lie next to the source | as for the exe |
| sidecar | `…\sing-box-lxd\sing-box-lxd.install.json` | as for the exe |
| data directory | `<ProgramData>\sing-box-lxd\` | Administrators; `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)` (inheritable) |
| state | `<ProgramData>\sing-box-lxd\state\` = `DefaultServiceStateDir(false)`: `daemon.json`, tls, clients, `resources`, `tailscale` | as the data directory |
| logs | `<ProgramData>\sing-box-lxd\logs\`: the daemon's `lxd.log` (+ `lxd.log.1`); the launcher writes `classic.log` there too | as the data directory |

Read and execute of the set for Authenticated Users (`FRFX`, no write bits) is needed by the
launcher without privileges: it computes the sha of the set and reads the sidecar (SPEC 141 §6). This does
not contradict invariant 2.2: a foreign SID is forbidden to write, reading is allowed.

`--exec-dir <dir>` overrides the copy directory, as on macOS. Unlike
`/Library/PrivilegedHelperTools`, the default directory is ours: install and copy create it.
`sing-tun` loads `wintun.dll` from the directory of the exe only and checks its SHA-256
(`internal/wintun/dll_windows.go`). Without the file a TUN does not start.

The SCM service name is `sing-box-lxd` (it matches the base name of the copy; the launchd label
`com.leadaxe.sing-box-lxd` is not used on Windows). In `lxd/execcopy.go` the base name
(`execCopyBase`) and the copy's file name (`execCopyName`, with `.exe` on Windows) are separate:
the sidecar is named after the base name, otherwise it would be `sing-box-lxd.exe.install.json`.
On macOS the names do not change.

### 2.2 The "protected path" invariant

The model is upstream's `experimental/boxdd/security_windows.go`; the code is not copied, our own
implementation is written on the same `x/sys/windows` calls.

Allowed SIDs (allowlist): SYSTEM (`S-1-5-18`), Administrators (`S-1-5-32-544`),
TrustedInstaller (`S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464`).
Any other SID is "foreign".

| Link | Owner | A foreign SID in the DACL is forbidden |
|---|---|---|
| ancestors: from the volume root to the parent of the copy directory | from the allowlist | `DELETE`, `WRITE_DAC`, `WRITE_OWNER`, `GENERIC_WRITE`, `GENERIC_ALL`, `FILE_DELETE_CHILD` |
| the copy directory and every file of the set | SYSTEM or Administrators | in addition `FILE_WRITE_DATA`/`FILE_ADD_FILE`, `FILE_APPEND_DATA`/`FILE_ADD_SUBDIRECTORY`, `FILE_WRITE_EA`, `FILE_WRITE_ATTRIBUTES` |

Walking rules:

- every link is opened without following links (`FILE_FLAG_OPEN_REPARSE_POINT`,
  `FILE_FLAG_BACKUP_SEMANTICS`), the owner and DACL are read from the same handle; a reparse
  point in any link is a violation;
- directories are directories, files of the set are regular files;
- ACEs of type `ACCESS_ALLOWED` without `INHERIT_ONLY` are counted; `ACCESS_DENIED` does not interfere;
  any other allowing type (object, callback) is a violation (fail closed); a NULL DACL is a
  violation;
- the volume of the copy directory is `DRIVE_FIXED` and NTFS.

The ancestors' mask lets `FILE_ADD_SUBDIRECTORY` through for Authenticated Users on the volume root:
creating folders in `C:\` does not allow replacing our path.

The error names the path and the subject: `<path>: owner <name> (<SID>) is not SYSTEM, Administrators
or TrustedInstaller`; `<path>: <name> (<SID>) is granted <rights>, must not be writable by a
non-administrative principal`; `<path>: is a reparse point, must be a real file or
directory`; `<path>: not on a fixed NTFS volume`.

The predicate is separated from reading the ACL: it takes the owner's SID string and a list of ACEs (type,
flags, mask, SID string) and does not touch the system, so its table test runs on Linux in
CI. The portable parts of [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) — `ServiceVerdict`, the severity order, exit codes,
`evaluateSelfCheck` — stay shared; on Windows `execsafe_windows.go` is built instead of
`execsafe_other.go`.

### 2.3 The data directory: taking ownership

install and copy bring `<ProgramData>\sing-box-lxd` to the norm before any write into it
(including before `daemon.json`: a file with a secret created in a directory with a foreign owner
would inherit a foreign DACL). Over the tree, each link from a handle without following links:

1. Enable `SeTakeOwnershipPrivilege` and `SeRestorePrivilege` in the token.
2. The root, then `state\`, `logs\` (created if missing) and all contents: the root gets
   the owner Administrators and a protected inheritable DACL (2.1); a node below that has fallen out of
   the norm gets the owner Administrators and its own explicit protected DACL (a directory —
   `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)`, a file — `D:P(A;;FA;;;SY)(A;;FA;;;BA)`), rather than
   inheritable ACEs: an intermediate empty or inherit-only DACL could be read as
   a NULL DACL before inheritance is applied. The owner SYSTEM on files and directories the
   daemon created with the root's inheritable ACEs is the norm, such nodes are not touched.
3. Output lines — one per link where something changed:
   `lxd: took ownership of <path> (was <name> (<SID>))`, `lxd: replaced DACL on <path>`.
   An already normalized tree — one line `lxd: data dir <path> is protected`.

A refusal happens if ownership cannot be taken (the privilege did not turn on, an API error), and also:
a reparse point inside the tree (`<path> is a reparse point; remove it: Remove-Item <path>` —
changing the ACL through a link would change a foreign object, and the daemon's write under SYSTEM would go through it)
and a file with a hard link count above one (the same argument). install and copy themselves do not
delete such things.

### 2.4 Placing the set (shared by install and copy)

1. The source is `EvalSymlinks(os.Executable())`, a regular file of at most 512 MiB; the source's
   set = it plus `libcronet.dll` and `wintun.dll` from the same directory, if the files exist.
2. The copy directory: the ancestors pass invariant 2.2 (a violation is a refusal before any changes);
   the directory itself is created with the DACL of 2.1, an existing one is brought to the norm (owner, DACL) with
   output lines; a reparse point in its place is a refusal.
3. Leftovers of a previous run are deleted: `<set member>.old` and the temporary files
   `.<set member>.tmp-<hex>`. If one could not be deleted (the image is still executing) — the line
   `lxd: <path> is still in use, left for the next install`.
4. Extra files: everything that is not a member of the current set, not the sidecar and not a leftover of item 3. A file
   that is named in the previous sidecar and dropped out of the set (for example, the previous build's `libcronet.dll`) is deleted. An unknown file is a refusal:
   `<path>: unknown file in the copy directory; remove it: Remove-Item <path>` (the analog of
   the "legacy layout" of [SPEC 100 §2.1](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)).
5. Idempotency by set: the member names and the sha256 of each match the source —
   the files are not touched, `lxd: binary set unchanged (sha256 <hex exe>[, libcronet.dll <hex>]), copy skipped`.
6. Replacing a set member: a temporary file in the same directory (`CREATE_NEW`) → copying the bytes →
   `FlushFileBuffers` → the DACL of 2.1 → sha256 of the copy == the source (otherwise the temporary file
   is deleted, a refusal) → if the target file exists: `rename` to `<name>.old` → `rename` of the temporary
   into place → delete `<name>.old`. There is no overwrite in place: an executing image
   cannot be opened for writing and cannot be deleted, but it can be renamed.
7. The sidecar (2.5) — after the set, through a temporary file and `rename`.

### 2.5 The Windows sidecar

```json
{
  "source": "C:\\Users\\u\\AppData\\Local\\singbox-launcher\\bin\\sing-box.exe",
  "version": "1.14.2-lx.2",
  "installed_at": "2026-09-24T12:00:00Z",
  "service": "sing-box-lxd",
  "files": [
    {"name": "sing-box-lxd.exe", "sha256": "<hex>"},
    {"name": "libcronet.dll", "sha256": "<hex>"}
  ],
  "warnings": [
    {"code": "state_dir_foreign_before_install", "text": "<warning text of 4.2 item 6>"}
  ]
}
```

`warnings` — warnings of the last install/copy that the operator will not see in the console
(the launcher runs install through `runas` without a console and reads the sidecar without privileges): an array
`{code, text}`; a missing field or an empty array means no warnings. Every install/copy
rewrites the field anew (the sidecar is rewritten even if the set did not change).
Codes: `state_dir_foreign_before_install` (4.2 item 6); `wintun_missing` — the set has no `wintun.dll`
(`WARN: no wintun.dll next to <exe>: TUN will not start; unpack the whole archive and install the service again`). New codes are added to this list.

`service` is the name of the SCM service the copy is bound to; `""` means a copy without a service. `files` is
the whole set, `sha256` is the hash of the copy's file (equal to the source's hash). The macOS sidecar (`sha256`,
`plist_path`, `label`) does not change, neither in keys nor in values:
Windows writes a separate structure ([PLAN](PLAN.md), "Implementation decisions"). If the set did not change and the sidecar says the same
(`files`, `service`), it is not rewritten: `lxd: already up to date <hex exe>`. When installing
from the copy itself, `source` is taken from the previous sidecar.

### 2.6 `--service=install` (elevated)

1. Privilege check: the process token is elevated (`windows.GetCurrentProcessToken().IsElevated()`),
   otherwise `--service=install needs an elevated token (run as administrator)`.
2. The data directory — 2.3.
3. `daemon.json` — as now (`prepareServiceConfig`: the address is kept or the first
   free port from 19091, `tls: true`, the secret is kept or generated) plus
   `log_file` = `<ProgramData>\sing-box-lxd\logs\lxd.log`, if the key is absent (2.12).
4. The service exists and is not `STOPPED` — stop and wait for `STOPPED` for up to 30 s
   (`lxd: stopping service sing-box-lxd (Ns)`); if it did not stop — a refusal, the files are untouched.
5. The set — 2.4 with `service: "sing-box-lxd"`.
6. The service is created (`CreateService`) or updated (`UpdateConfig`):
   `BinaryPathName = windows.ComposeCommandLine([<copy>, "lxd", "--state-dir", <abs>, …])` —
   the arguments are as on macOS (`daemonArgsForService`), an argv[0] with a space gets quotes;
   `LocalSystem`, `StartAutomatic`, the dependency `Tcpip`; recovery — restart ×3 with a 5 s
   delay, counter reset 86400 s, `FailureActionsOnNonCrashFailures = true` (otherwise a stop
   with a non-zero code, like the `Run` error in 2.10, does not trigger a restart).
7. The service DACL is `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)`. `0x2008d` = `READ_CONTROL`,
   `SERVICE_QUERY_CONFIG`, `SERVICE_QUERY_STATUS`, `SERVICE_ENUMERATE_DEPENDENTS`,
   `SERVICE_INTERROGATE`; without `START`, `STOP`, `CHANGE_CONFIG`, `WRITE_DAC`, `WRITE_OWNER`,
   `DELETE`.
8. Start and wait for `RUNNING` for up to 30 s.
9. The status report (2.9) on the service; a verdict other than `OK` and `WARNING` is an install error (code 1).
10. The summary (`printServiceSummary`) and the invite — 2.13.

If after the service is stopped (item 4) the placement of the set or the service configuration failed,
install starts the service back on the previous image (`.old` is returned into place if
the replacement got as far as `rename`) and only then returns the error: a failed update must not
leave the host without a VPN. The line `lxd: install failed, previous service image restarted`.

A repeated install with the same binary does not touch the files, keeps `daemon.json`, the secret and the clients,
and restarts the service (like bootout/bootstrap on macOS): an install through the installer
(the launcher's SPEC 140) interrupts the VPN for the time of the restart.

`--service=install-user` on Windows is an error:
`--service=install-user is not supported on Windows; use --service=install`.

### 2.7 `--service=copy` (elevated)

2.3 and 2.4 without a service: the SCM is not touched. The sidecar gets `service: ""`, and if the service
`sing-box-lxd` exists and the previous sidecar is bound to it, the binding is kept
([SPEC 100 §2.5](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)). A running service keeps executing the previous image until restarted:
`lxd: the service still runs the previous image until restarted`. Repeating with the same
binary is a no-op. The command is for the launcher's classic mode with privileges (SPEC 141 §8): the
copy is then started by the launcher itself.

### 2.8 `--service=uninstall` (elevated)

1. If the service exists: the directory of argv[0] is taken from `BinaryPathName` (a candidate for the copy, if the file
   name is `sing-box-lxd.exe`); stop with waiting for `STOPPED`; `DeleteService`;
   `lxd: uninstalled service sing-box-lxd`.
2. For the candidates (the argv[0] directory and the copy directory — `--exec-dir` or the default) the set
   is deleted only if the sidecar exists, its `service` is `sing-box-lxd` or empty, and the sha256
   of each file of the set equals the sidecar. A single mismatch — nothing is deleted, with
   the reason (`lxd: copy left in place: sha differs from sidecar …`, `… no sidecar …`,
   `… sidecar … belongs to …`). After the set, the sidecar and the `.old` leftovers are deleted; the default directory
   `<ProgramFiles>\sing-box-lxd` is deleted if empty (it is ours, unlike
   `/Library/PrivilegedHelperTools`); a directory from `--exec-dir` stays.
   A file of the set that cannot be deleted because its image is running (uninstall started from the
   installed copy) is renamed to `<name>.old` — or to `.<name>.tmp-<hex>` when another process holds
   that name — and queued for deletion at the next restart (`MoveFileEx` with
   `MOVEFILE_DELAY_UNTIL_REBOOT`); the line
   `lxd: <path> is in use: parked as <new path>, removed at the next restart`. If the queue refuses,
   the line ends with `removed by the next install`: install clears both names, a later uninstall
   finds no sidecar and does not. The default directory is queued after the files, with the line
   `lxd: <directory> is removed at the next restart`, only when nothing but files queued by this run
   is left in it: the restart deletes empty directories only. Uninstall goes on to item 4 and exits 0;
   it fails only when the file can be neither deleted nor renamed.
3. `--keep-copy`: the service is removed, the set and sidecar stay, the sidecar is rewritten with the same checks
   with `service: ""` (copy only); the line
   `lxd: copy kept for non-service use: <path>; remove with --service=uninstall without --keep-copy`.
4. `--purge`: in addition the whole `<ProgramData>\sing-box-lxd` is deleted (state and logs, including
   the launcher's `classic.log`).
5. `--dry-run` prints the same decisions with the word `would`.

### 2.9 States and `--service=status` (without privileges)

The state table is [SPEC 100 §2.7](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) with the plist replaced by an SCM service.

status does not require elevation and changes nothing. The SCM is opened with `SC_MANAGER_CONNECT`,
the service with `SERVICE_QUERY_CONFIG | SERVICE_QUERY_STATUS | READ_CONTROL`: `mgr.Connect()` from
`x/sys` asks for `SC_MANAGER_ALL_ACCESS` (`svc/mgr/mgr.go`) and fails without privileges, so the
handles are opened directly and wrapped in `mgr.Service`.

The report prints blocks: the service (name, whether it exists, `BinaryPathName` as is and argv[0], start
type, account, state, pid, check of the service DACL, whether the core is up); the copy (directory, chain
invariant, for each file of the set — owner, sha256 against the corresponding file of the caller's
set, extra files); the sidecar; the data directory (owner, whether the DACL is protected —
informational, does not affect the verdict). The last line is `lxd: verdict: <VERDICT>`, for
MISMATCH/UNSAFE/WARNING with the reason and the fix command after ` — `.

The `core` line is the daemon's `/admin/status`, the same request `lxd update` makes. The secret for it
lies in `daemon.json`, so without an elevated token the line is `not checked: run status as administrator`
and the verdict does not account for the core. A daemon that gives no answer is `unknown` and does not
change the verdict: right after the start the channel is not up yet.

The caller's set is its exe and `libcronet.dll` next to it, if present. Paths are compared
case-insensitively after `filepath.Clean`. The canonical copy is `<copy directory>\sing-box-lxd.exe`
taking `--exec-dir` into account: status checks an install in a non-standard directory with the same flag.

| Verdict | When | Code |
|---|---|---|
| `OK` | the service exists, argv[0] is the canonical copy, the service DACL and the invariant are fine, the sidecar is bound to `sing-box-lxd`, files == sidecar == the caller's set, no extra files, `CurrentState == SERVICE_RUNNING` | 0 |
| `WARNING` | everything as for `OK`, but the set has no `wintun.dll`, or the core inside the service did not start (`/admin/status`: `fatal`; the reason carries its last error). A service without a TUN in its config works without the file, so this is not an error | 0 |
| `MISMATCH` | the invariant holds, but: the set ≠ the caller's (a different presence of `libcronet.dll` too); the sidecar is missing or foreign; a file ≠ the sidecar; the sidecar exists, the file does not; the sidecar is bound to a nonexistent service; an extra file in the copy directory | 2 |
| `UNSAFE` | `QueryServiceConfig` cannot be read (including access denied); `BinaryPathName` is not parsed by `DecomposeCommandLine`; argv[0] ≠ the canonical copy; a path with a space without quotes; the service DACL gives a foreign SID `SERVICE_CHANGE_CONFIG`, `WRITE_DAC`, `WRITE_OWNER`, `DELETE`, `GENERIC_WRITE` or `GENERIC_ALL`; the chain or the set violate invariant 2.2 | 2 |
| `NOT INSTALLED` | `OpenService` → `ERROR_SERVICE_DOES_NOT_EXIST` (1060), no copy and no sidecar | 3 |
| `COPY ONLY` | no service, the copy passes the invariant, the sidecar has `service: ""`, files == sidecar == the caller's set | 4 |
| `NOT RUNNING` | on disk and in the service configuration everything is as for `OK`, but `CurrentState != SERVICE_RUNNING` (including `START_PENDING`); the reason holds `sc.exe start sing-box-lxd` (as administrator) or `--service=install` | 5 |
| error | the SCM did not open, the caller's binary cannot be read | 1 |

The difference from macOS: an argv[0] that does not point to the canonical copy is `UNSAFE`, not
`MISMATCH` (agreed with the launcher, SPEC 141 §6.2). The overall verdict is the heaviest
(`OK` < `WARNING` < `COPY ONLY` < `NOT RUNNING` < `MISMATCH` < `UNSAFE`).

### 2.10 The daemon under the SCM

`lxd` with `svc.IsWindowsService() == true` goes through `svc.Run("sing-box-lxd", handler)`;
without this the SCM cancels the start by timeout (error 1053). The handler's `Execute`:

1. `StartPending`.
2. `daemon.json` (as in `lxdMain`), then the log (2.12), then the self-check (2.11): a self-check
   refusal goes into `lxd.log`.
3. `lxd.Run` in a goroutine with a context that the handler cancels; `Running` at once with
   `AcceptStop | AcceptShutdown` (the core's bootstrap may take longer than the SCM start timeout, and
   the control channel comes up first anyway).
4. `Interrogate` — answered with the current status. `Stop`/`Shutdown` — context
   cancellation and waiting for `Run` to return, with `StopPending` reported again every 3 s (a growing
   `CheckPoint`, `WaitHint` 15 s) while the core closes; then `Stopped` with exit code 0. The same
   `Stopped` ends a stop that does not finish: when the core close deadline
   ([182](../182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)) fires, or after 65 s, with a log line. A stop that was
   asked for is never a failure to the SCM, otherwise the recovery of 2.6 item 6 would start the service
   again. `install` and `uninstall` wait for the stop up to 70 s.
5. `Run` returned an error itself — it is written to the log, `Execute` returns code 1 (the service is
   stopped with an error, the recovery of 2.6 item 6 restarts it).

Errors before the log is opened (`daemon.json` cannot be read) — only exit code 1: the Event Log is not
used, the SCM writes the code into the system journal itself.

The `lxd.Run` loop (`lxd/daemon.go`, `for { select … }`) waits for `serveErr`, signals and context
cancellation: the `<-ctx.Done()` branch handles the stop the same way as SIGTERM (`applyAccess`,
`closed`, `shutdown`). The branch is shared by all platforms.

### 2.11 Self-check at start

On Windows `CheckServiceExecutable` checks its own binary (`EvalSymlinks(os.Executable())`)
against invariant 2.2 — the chain of ancestors, the directory and the files of the set next to it.

| Context | Invariant violation |
|---|---|
| the `lxd` command with `svc.IsWindowsService()` | the start is refused (the text goes to `lxd.log`, code 1) |
| an elevated token outside the SCM (`lxd` or `run`, including the launcher's classic) | `WARN`, start |
| `lxd --allow-unsafe-exec` | `WARN`, start |
| the token is not elevated | no check |

The refusal text follows [SPEC 100 §2.8](../100-LXD_ROOT_OWNED_BINARY/SPEC.md): ``lxd: refusing to run as a Windows service from
<binary>: <violation>; run `sing-box lxd --service=install` to reinstall from a protected
copy``. The `sing-box run` wrapper (already in `cmd_lxd_lx.go`, `init`) gives a `WARN` on Windows
with an elevated token and a binary not from a protected copy.

When the check passes in service context — one `INFO` line, on both platforms
(the wish of [SPEC 100 §5](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) item 8): macOS — `lxd: self-check ok: root-owned <path>, launchd
service com.leadaxe.sing-box-lxd`; Windows — `lxd: self-check ok: protected <path>, windows
service sing-box-lxd`.

### 2.12 The daemon log

`logredirect_windows.go`: `logRotationSupported = true`. The Unix scheme (dup2 onto fd 1/2 and
`rename` of the live file) does not carry over to Windows:

- Go opens files without `FILE_SHARE_DELETE` (`syscall.Open`, `sharemode =
  FILE_SHARE_READ | FILE_SHARE_WRITE`), so `rename` of a file someone holds fails;
- the writers hold an `*os.File`: the standard logger is created in the `init` of package `log` over
  `os.Stderr` (`log/export.go`), the core's logger in `box.New` over `os.Stderr` at the moment
  the instance is created (`log/log.go`). After `rename` they would write to the old file.

So on Windows there is one handle for the whole life of the process and rotation by copying:

1. The rotator opens `lxd.log` for append (share read/write) — the handle `H`.
2. `SetStdHandle(STD_OUTPUT_HANDLE, H)`, `SetStdHandle(STD_ERROR_HANDLE, H)`;
   `os.Stdout = os.Stderr = os.NewFile(H)`; `log.SetStdLogger` onto a logger over it (under the SCM the
   original `os.Stderr` is an empty handle). Panics and fatal runtime errors go into `H`
   by themselves: the Windows runtime takes `GetStdHandle` on every write (`runtime/os_windows.go`,
   `write1`), `debug.SetCrashOutput` is not needed.
3. Rotation (by size and age, limits from `daemon.json` as now): the contents of
   `lxd.log` are copied into a temporary file → the backups are shifted → `rename` of the temporary file to
   `lxd.log.1` → `lxd.log` is truncated to zero with a second handle. Lines written between
   the copy and the truncation are lost.
4. `lxd.log` cannot be deleted while the daemon is alive (there is no `FILE_SHARE_DELETE`): the "log was deleted
   from under the daemon" branch is not needed on Windows.

The redirect, as now, happens only when stdout is not a terminal (`lxd/daemon.go:79`). Under the SCM
`os.Stdout` is a `NewFile` over an empty handle, `Stat` returns an error,
`stdoutIsTerminal()` gives `false` — to be confirmed by a live run (§5 item 8).

The path: install writes the key `log_file` =
`<ProgramData>\sing-box-lxd\logs\lxd.log` into `daemon.json` if it is absent; `cmd_lxd_lx.go:194-200` already
prefers `log_file` over the path `DefaultLogPath(stateDir)` (which would give
`<ProgramData>\sing-box-lxd\lxd.log`, missing `logs\`). `DefaultLogPath` does not change.
`/admin/logs` reads `lxd.log` and `lxd.log.1` as now.

### 2.13 Invite to a file (all platforms)

Two flags write the invite to a file:

- `lxd --service=install --invite-out <file> [--invite-name <name>]` — the default name is
  `singbox-launcher`; without `--invite-out` the invite is minted as now, with the name from
  `--invite-name` if the flag is set, otherwise empty (macOS behavior does not change);
- `lxd client add --invite-out <file>` — the name through the existing `--name`.

The file is created before minting: Unix — `O_CREAT|O_EXCL|O_NOFOLLOW`, `0600`; Windows —
`CREATE_NEW`, and after creation `GetFinalPathNameByHandle` must match the requested path
(a junction in the parent would send the elevated process's write into a foreign directory) — otherwise the file
is deleted, a refusal. If the file already exists — a refusal before any changes (install checks this as the first
step). The contents are the invite string `address#fingerprint#code` and a newline. With the flag the
invite is not printed to stdout, `lxd: invite written to <file>` is printed instead.

The client name (`--invite-name`, `--name`, the `name` field in `/admin/client-code`) is normalized
at minting: after trimming spaces at the edges — from 1 to 64 characters, printable only
(no control characters), otherwise `400` with the text `client name: …`; an empty name is allowed and means
"no name" (as now). On Windows the launcher sets the name per user account
(`singbox-launcher-<user>`), so that a second account does not knock out the first one's pairing (4.2 item 7).

The name reaches the client record: `MintClientCode(name)` sends it to `/admin/client-code`,
the registry stores it as `activeCodeName`, and at enroll it wins over the name offered
by the client (`lxd/clients.go`, `enroll`). The wait for the daemon is up to 15 s, as in
`printServiceSummary`; if it did not come up with `--invite-out` — exit code 1 (the service stays
installed, the file is deleted): the launcher judges by the code. A repeated install without the flag
does not touch the clients.

### 2.14 DLL search

The file `cmd/sing-box/dllsearch_windows_lx.go`, tag `with_lxd && windows`: `init()`
calls `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_APPLICATION_DIR |
LOAD_LIBRARY_SEARCH_SYSTEM32)`. The `init` of package `main` runs after the `init` of all
dependencies and before `main`; that the dependencies' `init` do not load DLLs without a path must be
verified against the import tree at implementation time. The procedure is looked up in advance
(`NewLazySystemDLL("kernel32.dll").NewProc(…).Find()`): `windows.SetDefaultDllDirectories`
panics on a missing procedure (Windows 7 without KB2533623). The call also covers a
classic start from the copy.

Checked against the code:

- `libcronet.dll` is loaded lazily (`checkLibrary()` → `cronet.LoadLibrary("")` when a
  naive outbound is created), by full path: `findLibrary` in
  `cronet-go/internal/cronet/loader_windows.go` goes through the exe directory, then the `PATH`
  directories; it does not look at the current directory. `SetDefaultDllDirectories` does not affect loading
  by full path, but it controls the search for the library's own dependencies.
- `wintun.dll` is loaded by its full path in the exe directory, after the check of its SHA-256; its imports are system DLLs.

`SetDefaultDllDirectories` does not cover one case: the set has no `libcronet.dll` (the source had
none), while the config has a naive outbound. The library is then searched through `PATH` under SYSTEM,
and a directory in the system `PATH` that is writable by the user allows DLL planting. This case is
closed by §4.2 item 2.

### 2.15 Privileges and platform details

- `prepareServiceConfig` checks the rights with a platform predicate "privileged": Unix — euid 0,
  Windows — an elevated token (`os.Getuid()` on Windows is always `-1`). The same predicate is used
  in install/copy/uninstall.
- `printServiceSummary`: the `restart command` line is per platform. Windows —
  `Restart-Service sing-box-lxd` (PowerShell as administrator): the pair
  `sc.exe stop … && sc.exe start …` does not wait for the stop, and `start` fails with 1056 while the service
  is in `STOP_PENDING`. The hint when minting fails (`sudo <binary> lxd client add`) is also
  per platform.
- `client add`/`list`/`remove` without privileges: `daemon.json` under the DACL of 2.1 cannot be
  read, and the command answers with the error `run as administrator` instead of silently falling
  back to `lxd-state`.
- The text of the flags `--service`, `--exec-dir` (the default path) is per platform.

### 2.16 Under SYSTEM

- tailscale: the launcher puts the node's `state_directory` into `<StateDir>\tailscale\<tag>`; the directory
  is created by the upstream endpoint itself (`protocol/tailscale/endpoint.go`, `Start`,
  `filemanager.MkdirAll`), the DACL is inherited from `state\`. Nothing needs to be added.
- `find_process` without restrictions; the core does not touch the system DNS; the system proxy is set
  by the launcher in the user's profile (SPEC 141 §7).
- The channel is TCP loopback + mTLS from `daemon.json`, as now; no named pipe is introduced.

## 3. Interface for the launcher

The numbering is launcher SPEC 141 §3.

| # | What | Core |
|---|---|---|
| 1 | service | `sing-box-lxd`, `LocalSystem`, `StartAutomatic`, `Tcpip`, restart ×3/5 s, reset 86400 s, restart also on a stop with an error; `BinaryPathName` — `ComposeCommandLine`, argv[0] = the canonical copy (2.6) |
| 1a | service DACL | `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)`; AU has `ENUMERATE_DEPENDENTS` and `INTERROGATE` on top of `QUERY_*` and `READ_CONTROL` — harmless |
| 2 | commands | `lxd --service=install\|copy\|status\|uninstall [--keep-copy] [--purge] [--exec-dir] [--dry-run]`; install/copy/uninstall — an elevated token, status — without privileges |
| 2a | taking over `ProgramData` | 2.3; the lines `took ownership of …`, `replaced DACL on …` |
| 3 | set and sidecar | 2.4, 2.5 |
| 3a | image replacement | 2.4 item 6; install stops the service before the replacement (2.6 item 4) |
| 4 | invariant | 2.2 |
| 5 | self-check | 2.11 |
| 6 | status | 2.9, codes 0/2/3/4/5/1 |
| 7 | invite | 2.13; for a "fresh invite" — `client add --name singbox-launcher --invite-out <file>` |
| 8 | logs | `logs\lxd.log` with the rotation of 2.12; `classic.log` — the launcher's file |
| 9 | `/admin/info` | `executable`, `executable_sha256` — already present ([SPEC 100 §2.9](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)) |
| 10 | under SYSTEM | 2.16 |
| 11 | channel | TCP loopback + mTLS |
| 12 | DLL search | 2.14 |

Output lines: `lxd: copied <src> -> <dst> (sha256 <hex>, …)`,
`lxd: binary set unchanged (…), copy skipped`, `lxd: already up to date <hex>`,
`lxd: took ownership of …`, `lxd: replaced DACL on …`, `lxd: copy left in place: …`,
`lxd: invite written to <file>`, `lxd: verdict: …`; the refusal and `WARN` of the self-check (2.11).

What the launcher must take into account on top of SPEC 141 (the decisions of §4.2): install replaces the DACL of
`logs\classic.log` too (item 4); `.old` leftovers and temporary files in the copy directory are not
`Stale` (item 5); repeated pairing under the same name replaces the client record (item 7);
install warnings are in the sidecar `warnings` (2.5); the client name is ≤ 64 printable characters
(2.13); `daemon.json` and state lie in `<ProgramData>\sing-box-lxd\state\`, the log in `logs\lxd.log`
through `log_file`; a mint failure with `--invite-out` is exit code 1 with the service
installed; `--invite-name` exists only on install, on `client add` the name is set by `--name`.

## 4. Boundaries and open points

### 4.1 Boundaries

- Linux — no changes (printing a recipe). macOS — the behavior is as before; only the
  flags of 2.13 and the `INFO` line of 2.11 are added. Android, libbox, AAR — zero changes.
- Win7 (`windows-386-legacy-windows-7`) — without a service: the release drops `with_lxd`
  (`lx-release.yml`, the Build step).
- The copy's signature (Authenticode) is neither checked nor set.
- Simultaneous install/copy with different binaries — no locking, as on macOS: status
  will show `MISMATCH`, repeating the command fixes it.
- The Event Log is not used; a service in the user's session is not introduced.
- The ancestors of the data directory (`C:\ProgramData`) are not checked by the core invariant: the core
  normalizes only its own tree (2.3). The chain of `logs\` for `classic.log` is checked by the
  launcher (SPEC 141 §8).
- `ERROR_SERVICE_MARKED_FOR_DELETE` (1072): install right after uninstall with the
  Services snap-in open will not create the service — an error with a hint to close the snap-in or
  reboot.

### 4.2 Core decisions on open points (2026-09-24)

1. **The service's working directory.** As on every system it is `core.dir` (default
   `state\core`, [SPEC 180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §4), entered before `Run`:
   relative config paths (`cache.db`) resolve there, not into `System32`. The service arguments stay
   as on macOS. A `core.dir` that is not trusted is not entered, and the core does not start until it is
   fixed ([SPEC 183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.6).
2. **`libcronet.dll` from `PATH`.** The `PATH` search is off: in service context and with an elevated `run`,
   if `<exe directory>\libcronet.dll` is absent, at start `cronet.LoadLibrary(<exe directory>\libcronet.dll)`
   is called — `loadOnce` remembers the error, and the
   naive outbound gets it instead of a `PATH` search. The file has the tag
   `with_lxd && windows && with_purego && with_naive_outbound`.
3. **The tag of `dllsearch_windows_lx.go`** is `with_lxd && windows` (CONSTITUTION §3.2: a build
   without the fork's tags = upstream). The protected copy from which classic starts with privileges
   exists only in builds with `with_lxd`.
4. **The DACL of `classic.log`.** Option (a): the core normalizes the whole tree without exceptions, the launcher
   restores its read access for the user at every elevated start. Passed to the
   launcher session to edit SPEC 141 §8.
5. **Leftovers in the copy directory.** `<set member>.old` and the temporary files of 2.4 item 3 are not
   extra: a line in the status report, they do not change the verdict. The launcher repeats the rule
   (SPEC 141 §6.2); passed to the launcher session.
6. **The secret after the takeover.** The secret and the server pair are not regenerated: the launcher keeps
   `daemon_secret` in `settings.json`, a change would break its operator routes, and
   reissuing the pair would unpair the clients. If 2.3 took ownership from a SID outside the allowlist
   or a foreign SID had read access to `state\`, install prints `WARN: <path> was readable by
   <name> (<SID>) before this install; rotate the admin secret in daemon.json and re-pair
   clients if the host is shared`, and puts the same warning into the sidecar (`warnings`,
   code `state_dir_foreign_before_install`, 2.5) — install under `runas` has no console.
   A fresh install without a previous `daemon.json` — no warning.
7. **Repeated clients.** Enroll by an invite with a name (`activeCodeName` not empty)
   replaces the client record with the same name: the old certificate is revoked, the new one takes its
   place. An invite without a name (`client add` without `--name`, install without flags) behaves
   as now — it adds. This way the launcher's repeated "Install or update service" does not
   accumulate `singbox-launcher` records. Passed to the launcher session.
8. **The DACL of `state\` in the verdict** stays informational: status without privileges cannot
   read the DACL of a directory closed to everyone except SYSTEM and Administrators, and
   `UNSAFE` on that ground would be false.
9. **CI on `windows-latest`** — introduced: the repository is public, Windows runners are free for
   it. The `test-windows` job: `go vet` and `go test` with the full tag set for
   `./lxd/ ./cmd/sing-box/`, plus a live SCM test under `LX_WINDOWS_SCM_LIVE=1` if the
   runner has administrator rights (checked in the job's first step; without rights the test is
   skipped with a note). On every push to `lx` and on tags, like the other lx-ci jobs;
   if a run turns out to be longer than 15 min — narrow it to `workflow_dispatch` and tags.

### 4.3 Checked only on a live Windows

`stdoutIsTerminal()` under the SCM; the time to `Running` against the 1053 timeout; `rename`
of a running `sing-box-lxd.exe` and a loaded `libcronet.dll`; taking over `ProgramData`
created in advance by an ordinary user; rotation of `lxd.log` by copying;
`GetFinalPathNameByHandle` with a junction in the `--invite-out` path; the administrator rights of the
`windows-latest` runner.

### 4.4 The rc.1/rc.2 defect and the fix (rc.3)

A live run on Windows 10: `Execute` gave the service body `context.Background()` without the core's service
registry, the first `/admin/apply` panicked (`missing service registry in context`), net/http
closed the connection (the client saw EOF), the stack went into a dead stderr. The console `lxd` ran on `globalCtx`
and did not have the defect. The fix: the service body runs `lxd.Run` on a context derived from `globalCtx` (cancelled on
the SCM stop); `lxd.Run` without the registry returns an error; panics of the admin REST and gRPC (`// lx:` in
`daemon/server.go`, two lines) are written to the daemon log; the stdlib `log` on Windows also goes into `lxd.log`.

## 5. Acceptance criteria

1. Portable table tests (Linux in CI): the ACL predicate (owner, masks of ancestors and
   the copy, `INHERIT_ONLY`, NULL DACL, an unknown allowing ACE type); the set sidecar
   (write/read, the JSON keys of 2.5); the uninstall and `--keep-copy` decisions by set (everything
   matched → deleted; one file differs → everything left; a foreign service; no sidecar;
   a sidecar without files → deleted as stale); set idempotency; extra files;
   `--invite-out` (the file exists → refusal, created exclusively, not printed to stdout);
   a golden test of the macOS sidecar — the JSON is as before byte for byte; `lxd.Run` returns on context
   cancellation.
2. Windows tests (`with_lxd && windows`) through a substitutable SCM and ACL reading (the analog of
   darwin's `serviceEnv`), without a real service: the transitions none → copy only → installed →
   (core update) → copy only (`--keep-copy`, repeat — no-op) → installed → none with
   the verdict and code after each step; anomalies: argv[0] is not the copy, a path without quotes,
   AU with `CHANGE_CONFIG` → `UNSAFE`; an extra file, a different presence of `libcronet.dll` →
   `MISMATCH`; `STOPPED`/`START_PENDING` → `NOT RUNNING`; `ComposeCommandLine` →
   `DecomposeCommandLine` for paths with spaces; the handler's `Execute` on substituted
   requests (the order of statuses, `Interrogate`, a stop that does not finish).
3. The self-check by the contexts of 2.11 on both platforms, including the `INFO` line.
4. CI: `GOOS=windows go vet ./lxd/ ./cmd/sing-box/` with the full tag set in lint;
   the darwin vet and the Linux tests are green without changes of semantics.
5. The darwin, linux, android builds and a build without the fork's tags — the behavior is as before.
6. Docs: `docs-lx/lxd-daemon.md` and `.ru.md` — a Windows section modeled on §7/§7.1 of macOS;
   feature 014 — the knobs `--invite-out`, `--invite-name`, Windows paths; changelog
   `v1.14.2-lx.2`.
7. The `test-windows` job (§4.2 item 9) is green; a live SCM test under
   `LX_WINDOWS_SCM_LIVE=1` — install → status `OK` → uninstall.
8. A live run on Windows (the owner's machine or a launcher session): install → status `OK`
   → repeated install = copy skipped → copy → uninstall `--keep-copy` → `COPY ONLY` →
   uninstall → `NOT INSTALLED`; `sc qc`, `sc qfailure`, `sc sdshow`, `icacls` of the copy and
   `ProgramData\sing-box-lxd`, the sidecar, `Get-FileHash` (SPEC 141 §12 item 1); `sc stop` →
   `NOT RUNNING`; `sc config binPath=` to a foreign exe → `UNSAFE`, the service does not start from
   a foreign binary; rotation of `lxd.log`; the launcher pairs through `--invite-out`; the items of §4.3.
