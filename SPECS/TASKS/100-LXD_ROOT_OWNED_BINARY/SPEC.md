# SPEC: 100 — LXD_ROOT_OWNED_BINARY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · [SECURITY](../../FEATURES/022-SECURITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — privilege escalation through the system service of [SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md) |
| Status | D (done) — released in `v1.14.1-lx.11` (a file named after the label) and `v1.14.1-lx.12` (the `sing-box-lxd` file); a live install run on the owner's Mac on 2026-09-24 on build dc496c563 (§5 item 8): copy, sidecar, plist, waiting for the old service to unload, status `OK`, launcher pairing preserved; the release darwin-arm64 asset is arm64, adhoc linker-signed. A repeated install/copy-only/uninstall was not run live, covered by table tests |
| Branch | `spec100-lxd-root-owned-binary` (from `lx`) |
| Base | `4146bc8ce` |
| Release | `v1.14.1-lx.11`; the copy file name `sing-box-lxd` — `v1.14.1-lx.12` |
| Related | [124](../124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md) (install and copy create the default directory), [057](../057-LXD_MTLS_SERVICE/SPEC.md) (the `--service` service), [065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md) (`/admin/info`); launcher: SPEC 137 (classic TUN on macOS through `--service=copy`) |

The owner's decision of 2026-09-24, the norms agreed with the session that owns the core.

**Merge cost:** zero upstream files. The changes are the `lxd/` package,
`cmd/sing-box/cmd_lxd_lx.go`, `.github/workflows/lx-ci.yml`, documentation. The
`sing-box run` wrapper (§2.8) is installed from `init()` in `cmd_lxd_lx.go`, `cmd_run.go` is untouched.

## Contents

- [1. The defect](#1-the-defect)
- [2. The solution: root executes only a root-owned copy](#2-the-solution-root-executes-only-a-root-owned-copy)
  - [2.1 Canonical path](#21-canonical-path)
  - [2.2 The root-owned invariant](#22-the-root-owned-invariant)
  - [2.3 Placing the copy (shared by install and copy)](#23-placing-the-copy-shared-by-install-and-copy)
  - [2.4 `--service=install` (root)](#24---serviceinstall-root)
  - [2.5 `--service=copy` (root)](#25---servicecopy-root)
  - [2.6 `--service=uninstall`](#26---serviceuninstall)
  - [2.7 States and `--service=status`](#27-states-and---servicestatus)
  - [2.8 Self-check at start](#28-self-check-at-start)
  - [2.9 `/admin/info`](#29-admininfo)
- [3. Interface for the launcher](#3-interface-for-the-launcher)
- [4. Boundaries](#4-boundaries)
- [5. Acceptance criteria](#5-acceptance-criteria)

---

## 1. The defect

`sing-box lxd --service=install` (the system LaunchDaemon, root) wrote into
`ProgramArguments[0]` of the plist the path it was started from — `os.Executable()`.
In practice this is the binary in the launcher bundle (`/Applications/singbox-launcher.app/…/bin/sing-box`,
owned by the user) or in `~/Library/Application Support/…`. launchd executes
this file as root at every start, KeepAlive restart and machine boot. Any
user process that can overwrite the file (or any directory on the path to
it — `/Applications` itself is `root:admin 0775`) gets code execution as root:
a local privilege escalation.

## 2. The solution: root executes only a root-owned copy

### 2.1 Canonical path

| What | Path | Owner / mode |
|---|---|---|
| the binary copy | `/Library/PrivilegedHelperTools/sing-box-lxd` | `root:wheel 0755` |
| the sidecar | `/Library/PrivilegedHelperTools/sing-box-lxd.install.json` | `root:wheel 0644` |

Apple's convention for privileged helpers: a flat file right in
`/Library/PrivilegedHelperTools`, without its own directory. The file name is `sing-box-lxd`, not
the label: macOS truncates the process name (`comm`) to 16 characters, `sing-box-lxd` fits entirely
and contains `sing-box`, so `pgrep`, `pkill` and `ps -c` find the daemon without `-f`; by the
fork's constitution the binary is `sing-box`, this is its derivative. The service label, the plist and
`XPC_SERVICE_NAME` stay `com.leadaxe.sing-box-lxd`.

The files that `v1.14.1-lx.11` installed (`/Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd`
and `….install.json` next to it) do not belong to this core: it does not read, rewrite or
delete them; a plist that points to such a file is treated by status as not our copy (`MISMATCH`, 2),
a reinstall moves the service to `sing-box-lxd`. There is no migration: there are no lx.11 installs in the field.

`--exec-dir <dir>` — the directory where both files are placed with the same names; the default is
`/Library/PrivilegedHelperTools`. The invariant (2.2) is checked along the chain from `/` to
the directory and on the file itself. On a clean macOS the default directory does not exist until
the first SMJobBless: install and copy create its last component `root:wheel 0755`
([SPEC 124](../124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md)). In a path from `--exec-dir`
all missing components are created, also `root:wheel 0755`.

**The old layout.** If a directory lies at the copy path (a leftover of the pre-release with
the layout "a directory with the binary inside"), install and copy refuse:
`target is a directory (legacy layout); remove it: sudo rm -rf <path>` — and delete
nothing themselves; status gives `MISMATCH` (2) with the same reason, uninstall and `--keep-copy`
leave the directory with the message `… is a directory (legacy layout), left in place; remove
it: sudo rm -rf <path>`.

### 2.2 The root-owned invariant

A path passes the invariant if every component from `/` up to and including it
(by `Lstat`, not following symlinks):

- is not a symlink;
- is owned by uid 0;
- has no write bit for group and other (`mode & 022 == 0`; sticky/setuid do not interfere).

A violation is a refusal with the text `<path>: owned by uid N, mode NNNN, must be root-owned
and not group/world-writable` (for a symlink — `<path>: is a symbolic link, must be a
real file or directory owned by root`). The predicate is platform-neutral (uid, mode,
the symlink flag) — its table test runs in CI on Linux without root. ACLs and file system
flags are not checked (`/Library/PrivilegedHelperTools` has none by default).

### 2.3 Placing the copy (shared by install and copy)

1. Source = `filepath.EvalSymlinks(os.Executable())`; it must be a regular file
   (`Lstat`, not a symlink) of no more than 512 MiB.
2. The copy directory is walked from `/`: every component is a directory that passes the invariant.
   Of the default directory only the last component may be missing: it is created `root:wheel 0755`
   ([SPEC 124](../124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md)), a missing parent is a refusal. For
   `--exec-dir` all missing components are created, also `root:wheel 0755`. A violation is a refusal before any change on disk. A directory
   in place of the copy is a "legacy layout" refusal (2.1).
3. The binary:
   - the source is the copy itself (started from it) — skip;
   - the copy exists and its sha256 matches the source — skip,
     `lxd: binary unchanged (sha256 <hex>), copy skipped` (owner/mode are brought back to
     `root:wheel 0755` if they were knocked off);
   - otherwise: a temporary file in the same directory with a unique random name (`O_EXCL`,
     `0600`) → copy the bytes → `fsync` → `chown root:wheel` → `chmod 0755` → sha256 of the copy
     == sha256 of the source (otherwise the temporary file is deleted, refusal) → `rename` into
     place → `fsync` of the directory; `lxd: copied <src> -> <dst> (sha256 <hex>, root:wheel 0755)`.
   - Overwriting in place is forbidden: a running daemon holds the old inode, and the macOS kernel
     kills a process whose signed code pages have changed. `rename`
     is atomic and does not touch the old inode. Two simultaneous calls do not leave
     half-copies: each has its own temporary file, a whole one takes the place.
   - No xattrs (only the bytes are copied, no quarantine) and no re-signing:
     the ad-hoc signature is embedded in the Mach-O, re-signing would break the sha.
   - The copy is self-contained: the darwin release links libcronet statically (CGO).
4. The sidecar — after the binary, the same way (a temporary file + `rename`), `root:wheel 0644`,
   readable without root:
   ```json
   {
     "source": "/Applications/singbox-launcher.app/Contents/MacOS/bin/sing-box",
     "sha256": "<sha256 of the copy, hex>",
     "version": "1.14.1-lx.11",
     "installed_at": "2026-09-24T12:00:00Z",
     "plist_path": "/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist",
     "label": "com.leadaxe.sing-box-lxd"
   }
   ```
   `version` is the core version constant: status shows the version of the copy without running it.
   `plist_path` is the plist that executes the copy; `""` for a copy without a service. When installing
   from the copy itself, `source` is taken from the previous sidecar.
   If the binary did not change and the sidecar already says the same (sha, label, plist_path) —
   nothing is written, `lxd: already up to date <sha256>`.
   The sidecar is also rewritten by `lxd update` after the copy is replaced
   ([SPEC 129 §2.8](../129-LXD_UPDATE/SPEC.md)): `sha256`, `version`, `installed_at` of the new
   file, `source` — the asset URL; `label` and `plist_path` as before. On rollback the previous one
   is restored.

### 2.4 `--service=install` (root)

Placing the copy (2.3) with `plist_path` = the system plist, then the plist, in which only
`ProgramArguments[0]` changes — to the copy path. The arguments, the state-dir/config/log paths,
`daemon.json` (address, secret), trusted clients — as they were. The support directory
(`/Library/Application Support/sing-box-lxd/` and `state/` in it) is brought to `root:wheel`
explicitly: by BSD semantics it inherited the `admin` group of its parent. At the end — a status report on the
system scope; a verdict other than `OK` is an install error.

`--service=install-user` (LaunchAgent, no root) does not change: the agent runs as the same
user who owns the binary, there is no escalation. The status report is
printed at the end there too.

Reloading the job. `launchctl bootout` returns as soon as the request is accepted, but a job with
a live core unloads for a few more seconds: about 3 s in the live check of 2026-09-24.
`bootstrap` fails in this window with `Bootstrap failed: 5: Input/output error` (in the launchd log —
`37: Operation already in progress`), and the service stays unloaded. So after bootout install
waits for the job to disappear: `launchctl print` → not found, polled every 250 ms, up to 55 s,
with the message `waiting for the old service to unload (Ns)`. Then it does bootstrap and
repeats it for up to 10 s on "already in progress" / "Input/output error" errors; other bootstrap
errors are final.

### 2.5 `--service=copy` (root)

Only the placement of the copy (2.3) with `plist_path: ""` — no plist is written, launchd is not
touched. The same paths, `--exec-dir` and checks as install. The command is for a launcher that
itself runs the core as root (classic TUN on macOS, the launcher's SPEC 137). A repeated call with a matching sha is a no-op. If the system service
already executes this copy, `copy` refreshes the binary and keeps the `plist_path` binding.
A later `install` binds the same copy to the plist without copying again.
A core update by the launcher = `--service=copy` again (and `install`, if there is a service);
the core tracks nothing itself.

### 2.6 `--service=uninstall`

The copy and the sidecar are deleted only if the sidecar exists, its `label` is this label,
`plist_path` is the system plist being removed or empty (a copy without a service), the file is regular and
its sha256 equals the sha256 from the sidecar. Otherwise the file stays with a message
(`lxd: copy left in place: sha differs from sidecar …`, `… no sidecar …`,
`… sidecar … belongs to …`). An arbitrary `ProgramArguments[0]` is never deleted.
The candidates are the directory of `ProgramArguments[0]` (if the file is called
`sing-box-lxd`) and the copy directory (`--exec-dir` or the default). A sidecar without
a file is deleted as stale. The directory itself is never deleted; a directory of the old
layout in place of the copy stays with a message (2.1). `--purge` concerns only the
support directory. `--dry-run` prints the same decisions with the word `would`.

`--keep-copy` removes the plist and launchd, but leaves the copy and the sidecar: a sidecar
bound to the plist being removed is, with the same checks (label, plist, file sha ==
sidecar), rewritten with `plist_path: ""` — the copy only state, status gives
`COPY ONLY` (4). It prints `lxd: copy kept for non-service use: <copy path>; remove
with --service=uninstall without --keep-copy`. `--purge` here too concerns only state.
With no service installed and a live copy without a binding — a no-op with the same message,
exit 0. A copy that did not pass the checks stays as it was, with a reason.

### 2.7 States and `--service=status`

| State | What is on disk | Transitions |
|---|---|---|
| none | neither plist nor copy | `copy` → copy only; `install` → installed |
| copy only | copy + sidecar (`plist_path: ""`) | `install` → installed (without copying again); `uninstall` → none (copy and sidecar) |
| installed | plist → copy, sidecar with this plist's `plist_path` | `copy` → installed (binary refreshed); `uninstall` → none (plist, copy, sidecar); `uninstall --keep-copy` → copy only (plist removed, sidecar unbound) |

status does not need root and changes nothing. For the system side (the LaunchDaemon, and without
it — the copy directory) and for the user agent it prints: the plist path and whether it exists;
`ProgramArguments[0]` (or the `Program` key); whether the file exists, uid/gid, mode; whether the
invariant passes (for the agent — informational); the sha256 of the program against the sha256 of the calling
binary; the sidecar contents; the launchd state (`launchctl print <domain>/<label>`:
state, pid, loaded program); the block's verdict. The last line is
`lxd: verdict: <VERDICT>`, for MISMATCH/UNSAFE — with a reason and a fix command
after ` — `.

| Verdict | When | Code |
|---|---|---|
| `OK` | installed: the copy passes the invariant, the sidecar is bound to this plist, file sha == sidecar sha == sha of the calling binary; or the user agent executes a binary equal to the calling one | 0 |
| `MISMATCH` | any other combination with the invariant met: copy ≠ calling binary; no sidecar or it is foreign; file ≠ sidecar; sidecar exists, file does not; the sidecar is bound to a vanished plist; the plist executes a root-owned file that is not our copy | 2 |
| `UNSAFE` | the executable (or a directory on the path to it) does not pass the invariant | 2 |
| `NOT INSTALLED` | neither plist nor copy | 3 |
| `COPY ONLY` | copy only: the copy passes the invariant, a sidecar without a plist, file sha == sidecar == calling binary | 4 |
| `NOT RUNNING` | everything on disk is as for `OK`, but launchd has no running job of this label (`launchctl print` → not loaded or state ≠ running): bootstrap failed or only bootout was done; the reason contains the command `launchctl bootstrap <domain> <plist>` (or `--service=install` to reload) | 5 |
| error | the plist cannot be read/parsed, the calling binary cannot be read | 1 |

The overall verdict is the heaviest of the blocks present
(`OK` < `COPY ONLY` < `NOT RUNNING` < `MISMATCH` < `UNSAFE`).

### 2.8 Self-check at start

macOS only (on Windows it has its own, [SPEC 103 §2.11](../103-LXD_WINDOWS_SERVICE/SPEC.md); on other platforms there is no check —
[132](../132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md)). A core started as root (euid 0) by the `lxd` or `run` command checks its own
binary (`EvalSymlinks(os.Executable())`) with the invariant 2.2.

| Context | Invariant violation |
|---|---|
| service: `ppid == 1` and `XPC_SERVICE_NAME == com.leadaxe.sing-box-lxd` | start refused |
| `ppid == 1` without the label (nohup, double fork), a foreign label, `sudo` from a terminal, the launcher via AEWP | `WARN` in the log, start |
| the flag `lxd --allow-unsafe-exec` (debugging) | `WARN` in the log, start |
| not root | no check |

The refusal text: `lxd: refusing to run as a root service from <binary> (uid N, mode NNNN):
<offending component>: owned by uid N, mode NNNN, must be root-owned and not
group/world-writable; run `sing-box lxd --service=install` to reinstall from a
root-owned copy`. launchd writes it to `lxd.log` (StandardErrorPath) on every restart
attempt. The `WARN` names the same path, owner, mode and context (`ppid`,
`XPC_SERVICE_NAME`).

**Existing system installs** (the plist points to a binary in the bundle) stop starting at the nearest restart after
the binary is updated to this version, until the machine's owner reinstalls the service:
`sudo sing-box lxd --service=install`. This is intentional: such a service executes as root
a file the user can overwrite (§1).

### 2.9 `/admin/info`

Two fields:

- `executable` — `EvalSymlinks(os.Executable())` of the running daemon;
- `executable_sha256` — the sha256 of this file, computed once at start in the background
  (the control channel does not wait for the hash on routers); an empty string until the hash is ready or
  if the file could not be read.

## 3. Interface for the launcher

- **Paths:** the binary `/Library/PrivilegedHelperTools/sing-box-lxd`, the sidecar
  `/Library/PrivilegedHelperTools/sing-box-lxd.install.json` (JSON of 2.3 item 4,
  readable without root); the plist `/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist`.
  With `--exec-dir <dir>` — the same names in `<dir>`.
- **Commands** (from the bundle binary):

  | Command | root | What it does | Exit |
  |---|---|---|---|
  | `sing-box lxd --service=copy` | yes | copy + sidecar, no service | 0 / 1 error |
  | `sing-box lxd --service=install` | yes | copy + sidecar + plist + launchd | 0 / 1 |
  | `sing-box lxd --service=status` | no | report | 0 OK, 2 MISMATCH/UNSAFE, 3 NOT INSTALLED, 4 COPY ONLY, 5 NOT RUNNING, 1 error |
  | `sing-box lxd --service=uninstall [--purge]` | yes (for the system scope) | remove the service and/or the copy by the sidecar | 0 / 1 |
  | `sing-box lxd --service=uninstall --keep-copy` | yes | remove the service, keep the copy to run without a service (→ copy only) | 0 / 1 |

  All accept `--exec-dir <dir>`; `--dry-run` — all except status.
- **"Does the daemon have the same core version"** — a comparison of sha256, not of paths:
  `executable_sha256` from `/admin/info` (or the `sha256` of the sidecar) against the sha256 of its own
  binary. The daemon's path always differs from the path in the bundle. The version of the copy without
  running it — the `version` field of the sidecar.
- **Classic TUN (root without launchd):** `sudo sing-box lxd --service=copy`, then run
  `/Library/PrivilegedHelperTools/sing-box-lxd run …` as root.
  A core update — `--service=copy` again.
- **Output lines:** `lxd: copied <src> -> <dst> (sha256 <hex>, root:wheel 0755)`;
  `lxd: binary unchanged (sha256 <hex>), copy skipped`; `lxd: already up to date <hex>`;
  `lxd: copy left in place: sha differs from sidecar …`; `lxd: verdict: …`; the refusal and
  the `WARN` of the self-check (2.8).
- **The old launcher** (before the pin bump) compares paths and will show "another core"; this
  does not affect how the daemon works.

## 4. Boundaries

- Linux: the service prints a recipe, the operator chooses the binary in the unit; `--exec-dir`
  is ignored with a note, `copy` and `status` — "macOS only". There is no self-check on Linux
  (neither refusal nor `WARN`): it is only for platforms where the core itself installs the service —
  macOS and Windows ([132](../132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md)).
- Simultaneous `copy`/`install` with different binaries: each binary and sidecar lands
  atomically, but the last `rename` of the binary and the last `rename` of the sidecar may belong to
  different calls — status shows `MISMATCH` (file ≠ sidecar), repeating the command fixes it.
  There is no locking.
- ACLs and file system flags (`uchg`) are not checked by the invariant.
- The signature of the copy is neither checked nor changed.

## 5. Acceptance criteria

1. A table test of the predicate and the chain (uid, mode, symlink, a missing component,
   sticky) — on Linux in CI without root. Done (`TestInvariant*`).
2. Copying in a temporary directory: not a regular file, symlink, sha mismatch
   (the temporary file is deleted, the old copy is intact), skip unchanged, skip "source =
   copy", replacement by `rename` (the old inode is readable), dry-run; chown without root
   is skipped; a directory of the old layout in place of the copy — refusal, uninstall does not touch it.
   Done (`TestCopy*`).
3. The sidecar: write/read, JSON keys, uninstall decisions (match, a copy without plist →
   deleted; sha mismatch, foreign plist, no sidecar → left; a sidecar without a file →
   deleted) and `--keep-copy` (unbinding one's own copy; a no-op for an unbound one; without root, dry-run,
   sha mismatch, foreign plist, a sidecar without a file — no changes). Done (`TestSidecar*`).
4. The self-check by the contexts of 2.8. Done (`TestInvariantSelfCheck`).
5. darwin: a table test of the transitions none → copy only → installed → (core update) →
   copy only (`--keep-copy`, repeat — no-op) → installed → none and copy only → none with the verdict and code after every step; anomalies → code 2 with
   a reason; plist ↔ `ProgramArguments` round trip; dry-run install/copy; parsing
   `launchctl print`; a missing default directory is created (`TestServiceDefaultExecDirCreated`), the old layout — refusal and exit 2.
   Done (`TestServiceStateTransitions`, `TestServiceExecDirAndLegacyLayout`,
   `TestServiceLeavesEarlierBuildFiles`,
   `TestServiceStatusAnomalies`, `TestBuildPlist*`, `TestDryRun*`, `TestServiceLaunchctlPrint`).
6. `admin_test`: `executable`, `executable_sha256`. Done (`TestAdminInfo*`).
7. CI: `GOOS=darwin go vet` for `./lxd/ ./cmd/sing-box/` in the lint job. Done.
8. A manual check by the owner (sudo needed) — docs-lx/lxd-daemon.md §7.1: install →
   `ls -l`, `plutil -p`, `shasum -a 256`, `launchctl print`, `--service=status` = `OK`;
   a repeated install and copy = skip; uninstall removes the plist, the copy and the sidecar; copy →
   status `COPY ONLY` → uninstall.

   Done 2026-09-24 (the owner's Mac, arm64, build dc496c563 = lx.12, by the launcher side):

   - After `sudo rm -rf` of the lx.11 files — `sudo … lxd --service=install`: `/Library/PrivilegedHelperTools` passed the invariant (`drwxr-xr-t root:wheel`, `/Library` `drwxr-xr-x root:wheel`); the copy `sing-box-lxd` root:wheel 0755, source sha == copy sha, xattr only `com.apple.provenance`; the sidecar 0644 with `plist_path`/`label`; support-dir chown root:wheel; in the plist only `ProgramArguments[0]` changed.
   - The §2.4 race is closed: `waiting for the old service to unload (1s…3s)`, bootstrap on the first try (launchd: `removing service` 14:19:56.114 → `Successfully spawned sing-box-lxd[81941]` 14:19:56.163).
   - Status at the end of install: `OK`, program sha == caller, launchd running, pid 81941; `pgrep -x sing-box-lxd` finds it without `-f`.
   - The launcher (build 135, pin lx.8) loaded 9 proxies from the lx.12 daemon after about 10 s; `daemon.json` and the secret were kept. BTM without refusals.
   - Not run live: a repeated install (skip by sha), `--service=copy` → `COPY ONLY`, uninstall — covered by the table tests `TestServiceStateTransitions`.
   - The service-context sign (§2.8) is confirmed on a live job: `launchctl print system/com.leadaxe.sing-box-lxd` shows `environment = { XPC_SERVICE_NAME => com.leadaxe.sing-box-lxd }`, the daemon's ppid is 1 — a strict refusal in the launchd context is reachable.
   - There are no self-check lines in `lxd.log`: when the invariant passes it is silent, the WARN "not the launchd service" is absent. A wish for the next release (not a blocker): one INFO line `lxd: self-check ok: root-owned <path>, launchd service <label>` on a successful check in the service context, so that the fact of the check can be read from the log rather than from the absence of a WARN.
