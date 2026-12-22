# SPEC: 129 — LXD_UPDATE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — `sing-box lxd update`: core self-update from GitHub releases on Linux and macOS |
| Status | D (done) — released in `v1.14.3-lx.16`; 2026-10-12: code and tests ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); design approved 2026-10-11, question round closed 2026-10-12; the live run lx.15-test128 → lx.16 on RouteRich on 2026-10-12 passed, but exposed a restart race under procd (§2.6) — a TUN retry at daemon start and step 8b were added the same day, the live run lx.17 → lx.18 on 2026-10-13 rolled back for a different reason: the `commands` child inherited the TUN fd, see §2.6 and [128](../128-LXD_COMMANDS/SPEC.md) §2.3; closed by the owner 2026-11-14. 2026-12-09: macOS (§2.8) — code and unit tests; the live run on a Mac passed in the user scope (update, update with the core stopped, rollback) and in the system scope (launcher service, started through the launcher, core stopped); Linux on NanoPi — no regression |
| Branch | `lx` |
| Build tag | `with_lxd` (lx files `lxd/update*.go`, `cmd/sing-box/cmd_lxd_lx.go`; one `// lx:` hook line in `cmd/sing-box/cmd_version.go`) |
| Source | Discussion with the owner 2026-10-11: the standard `update` command for [128](../128-LXD_COMMANDS/SPEC.md) |
| Related | [127](../127-LXD_INFO_PLATFORM/SPEC.md) (`releasePlatform`, `detectInit` — the core knows the asset and the init), [128](../128-LXD_COMMANDS/SPEC.md) (run by a button), [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (macOS: the service runs a copy with a sidecar, §2.8), [103](../103-LXD_WINDOWS_SERVICE/SPEC.md) (Windows — a different layout, no command), `scripts-lx/openwrt/lxd-openwrt-setup.sh` (download with a `SHA256SUMS` check — the same algorithm in shell) |

`sing-box lxd update` updates the core from GitHub releases in a separate process. It finds out
its own path, version, asset and the host's init, takes `SHA256SUMS` of the latest stable release
and streams the archive of its platform into `<binary>.new` on the same filesystem. Then it checks
the sum, verifies the new binary (`version`, `check` on the current config), swaps the file
atomically (the old one stays as a hardlink) and restarts the service through the init. If the new
service did not come up, it rolls the swap back. The only thing downloaded over the network is an
archive with a checksum check. The admin
turns the button on with one line: `"commands": {"update": "/usr/bin/sing-box lxd update"}`.

## Contents

- [1. Problem](#1-problem)
- [2. Behavior](#2-behavior)
- [3. Acceptance criteria](#3-acceptance-criteria)
- [4. Consumer (for reference, not in the core's scope)](#4-consumer-for-reference-not-in-the-cores-scope)

## 1. Problem

The core on a router can be updated only over SSH, by the installer or by hand: guess the platform
and download the asset, check the sum, stop the service, replace the file, start it, check. The
launcher needs a button. [SPEC 128](../128-LXD_COMMANDS/SPEC.md) provides the mechanism for running a command, and the update
procedure itself is done by this command.

Rejected:

- **A shell script in the repo, installed on the host by the installer** — it depends on the host's versions of busybox,
  uclient-fetch and `ca-bundle`; changing the logic requires a reinstall; the knowledge of the
  platform and init duplicates what the core already knows.
- **A script from a raw GitHub branch (`wget … | sh`)** — root executes the URL's content at
  the moment of the click; the branch changes without the release ritual; `| sh` executes a
  truncated fragment.
- **A script as a release asset + a local bootstrap** — the trust is the same as for the binary
  and the logic is updated by a release; but it is the same shell on different hosts and a line in
  `daemon.json` that the admin will not read. It has one plus: a broken updater is repaired
  without updating. It was judged weak: the update path is checked on a stand before the tag.
- **A temporary archive in `/tmp`** — tmpfs = the router's RAM, a 20 MB archive + 20 MB unpacked.
  Streaming unpack of a single entry straight into the target directory. The update goes
  through `/tmp` only where a second copy next to the binary does not fit (§2.7).
- **A copy of the old binary `.old`** — two copies do not fit on a 16 MB overlay; a
  hardlink takes no space and gives the same rollback.

## 2. Behavior

### 2.1 The command

```
sing-box lxd update [--dry-run] [--prerelease] [--no-restart] [--low-space] [--service <name>] [--state-dir <dir>]
```

| Flag | Meaning |
|---|---|
| `--dry-run` | steps 1–3 (who am I, what is available, space) — print and exit; nothing changes. For diagnostics over SSH and for `"check-update": "… lxd update --dry-run"` in the launcher |
| `--prerelease` | the target release is the newest of the latest stable one and the releases of the running version's line, including rc; by default — `releases/latest` (stable) |
| `--no-restart` | stop after the swap (step 5); the admin restarts the service |
| `--low-space` | low-space mode (§2.7) even when a second copy fits next to the binary; without the flag the mode switches on by itself when there is no room. Not on macOS (§2.8) |
| `--service` | the service name for restart/health (`/etc/init.d/<name>`, `systemctl … <name>`); default `sing-box-lxd` |
| `--state-dir` | as for `lxd` — where `last_good.json` for `check` and `daemon.json` for step 8b live. Not given — `LXD_STATE_DIR` from the environment (the daemon sets it for every named command, [128](../128-LXD_COMMANDS/SPEC.md) §2.3), else the directory of the installed service. A service without `daemon.json` is legal: the daemon then runs on its defaults, and so does the check |

Linux and macOS (`runtime.GOOS`); on Windows — a refusal with a hint (the launcher's
installer). On Linux not root — an immediate refusal; on macOS the service scope is chosen by
the caller (§2.8). The output is `update: …` lines in stdout, errors are `update: ERROR: …` in stderr; exit codes:
`0` — updated or already current, `1` — nothing changed, `2` — rollback performed,
`3` — rollback in low-space mode failed (§2.7).

### 2.2 Steps

1. **Who am I.** The binary path is `os.Executable()` + `EvalSymlinks` (this is the file to
   replace); the version is `constant.Version`; the asset is `releasePlatform(...)` ([127](../127-LXD_INFO_PLATFORM/SPEC.md)); the
   init is `detectInit` ([127](../127-LXD_INFO_PLATFORM/SPEC.md)). Leftover `.new`/`.old` from a failed previous run are removed.
2. **What is available.** `GET https://github.com/Leadaxe/sing-box-lx/releases/latest/download/SHA256SUMS`
   (with `--prerelease`: the tag from the API, then `releases/download/<tag>/SHA256SUMS`).
   The latest stable release is taken whatever its line (major.minor): a host on 1.14 moves to
   1.15 with an ordinary update once 1.15 has a stable release. `--prerelease` compares it by
   version with the newest release of the running version's own line, from the API list
   (`releases?per_page=30&page=N`, up to 10 pages), and takes the newer one. An rc of another line
   is never taken: there is no way back from it. A build whose version is not a release's has no
   line and takes the latest stable release.
   The
   line `<sha256>  sing-box-<ver>-<platform>.tar.gz` gives the version, name and sum; no line
   for the platform → `ERROR: no asset for <platform>`. A binary packed with UPX (`packedWithUPX`:
   `UPX!` in the first 4 KiB of the file) looks for `sing-box-<ver>-<platform>.upx.tar.gz` — the
   release CI puts such copies for linux-arm64 and linux-mipsle-softfloat, and a router with a
   small overlay stays on the compressed core; no copy (the UPX step in CI is optional) — the
   line `no UPX-packed copy in this release, falling back to the plain binary` and the regular
   archive. Version comparison: upstream semver, then
   `lx.N`, then `rc.M` (without rc is newer than with rc). Equal → `already up to date`, exit 0.
   The available one older than the installed → `ERROR: installed <v> is newer than <v'>` (a hint
   about `--prerelease`), exit 1 — there is no downgrade.
3. **Space.** `statfs` of the binary's directory: free ≥ the size of the current binary × 1.1.
   The size of the new binary is unknown before the download, so the same check is repeated at
   step 4 on the size from the tar header of the `sing-box` entry, before the first byte is
   written: a regular binary is 4–5 times larger than a packed one. No room on either check —
   the line `no room for a second copy on the flash (need N KiB free beside <path>, have M)` and
   a switch to low-space mode (§2.7); steps 4–8 below are the regular path, when there is room.
4. **Streaming download.** `GET releases/download/v<ver>/<asset>` → `TeeReader` into sha256 →
   `gzip` → `tar`: the only entry `sing-box` is written to `<binary>.new` (a new file, `0600`; `0755` only after
   the sum matched and the file read back is what the stream held; the same directory ⇒ the same FS). Progress goes to the log, no more than once a second
   (`progressInterval`): `update: downloading <asset>: 3.2 / 14.1 MiB (23%)`, the total from
   `Content-Length` (none — bytes only); more often makes no sense — the log is given as a
   tail, the launcher polls once a second, and `\r` does not work in a file. The sum of the
   compressed stream is checked against `SHA256SUMS` after writing; mismatch — `.new` is
   deleted, exit 1. The timeout of the whole download is 10 min, the HTTP client is the
   standard Go one (no dependence on `wget`/`ca-bundle` variants; the system root certificates,
   on OpenWrt — `ca-bundle`, which the installer requires). The proxy is the standard
   `HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY` from the environment (`http.ProxyFromEnvironment`):
   where GitHub is unreachable, the admin writes `"update": "HTTPS_PROXY=socks5://127.0.0.1:2080 /usr/bin/sing-box
   lxd update"` through a local inbound of the core; there is no flag of its own.
5. **Check before the swap.** `<binary>.new version` (runs on this CPU) and, if
   `<state_dir>/last_good.json` exists, `<binary>.new check -c last_good.json` (the new version
   accepts the current config); no file (the daemon has not applied anything yet) — the line
   `no applied config, skipping check`, not a refusal. A failure → `.new` is deleted, exit 1. The
   running daemon is untouched all this time.
6. **Swap.** `fsync(binary.new)`; `link(binary, binary.old)`; `fsync` of the directory;
   `rename(binary.new, binary)`; `fsync` of the directory. Without the `fsync` a power cut in the
   first seconds after the update leaves an empty binary on ubifs and jffs2. Atomic, without
   `ETXTBSY`; the daemon process lives on the old inode.
7. **Restart.** `procd` → `/etc/init.d/<service> restart`; `systemd` → `systemctl restart
   <service>`; init not recognized or `--no-restart` → `unlink(.old)`, print "binary replaced,
   restart the service yourself", exit 0. The restart command itself finished with an error
   (the unit is named differently, no init script) — the same: the binary is fine, nothing to
   roll back, `unlink(.old)`, exit 0 with the restart error text; a rollback happens only in
   step 8, when the restart went through but the service does not hold. The daemon that spawned
   the command dies here ([128](../128-LXD_COMMANDS/SPEC.md) — detached, the updater is alive).
8. **Health and rollback.** Wait up to 15 s for the init to consider the service running
   (`/etc/init.d/… running` / `systemctl is-active`), then another 3 s to check that it holds (a
   respawn loop under procd shows as flicker). Does not hold → `rename(.old, binary)`, a second
   restart, `ERROR: <ver> did not come up, rolled back to <old>`, exit 2.
8b. **The core inside the daemon.** The init's "running" is the daemon process, not the core: a
   daemon that lost the race for the TUN (§2.6) stands with the control channel and without the
   VPN. So after step 8 the updater polls `GET /admin/status` of the new daemon once a second for
   up to 20 s (the daemon itself retries the busy device for 10 s, the reserve is for a slow
   router start). `started` → `core started`, `unlink(.old)`, `done: <ver> is running`, exit 0.
   `fatal` is the final answer at once (the daemon already retried and gave up): `ERROR: <ver> is
   up but the core did not start: <last_error>, rolled back to <old>`, rollback by the rules of
   step 8, exit 2; `idle` for all 20 s — the same with the text `still idle after 20s`. Probes
   without an answer (the daemon is unreachable, `401` on the secret) do not count as a verdict: the
   init says the process is alive, and the admin plane may be unreachable because of the
   configuration itself; it prints `core status unknown (<error>); the service is running, not rolling
   back`, exit 0. **No state directory, or a `daemon.json` in it that cannot be read — a refusal, exit 1, before
   anything is downloaded**: neither the config nor the core could be checked. No `daemon.json` at
   all is not a refusal: the probe goes where the daemon listens without it, `127.0.0.1:9091`
   without TLS and secret (`DefaultListen`); so does a file without `api.listen`. The text names `--state-dir` and
   the way past, `--no-restart` (it checks nothing after the swap); `--dry-run` only prints that
   the update would refuse. No probe with the state directory in place — the line `core status not
   checked: <why>` and exit 0 by step 8: `listen` not on loopback (the daemon listens on LAN addresses
   only — the operator route requires a loopback peer; `0.0.0.0`/`::` → `127.0.0.1`/`::1`);
   run-state is recorded as `stopped` (the core was stopped by the operator, `idle` is normal).
   The address, secret and `tls` come from the state-dir's `daemon.json`, as for `lxd client`.
   For this, `GET /admin/status` is open as an operator route too: without a certificate from a
   loopback peer — the Bearer secret; with a trusted certificate or not from loopback — the
   certificate pin (a remote client without a certificate gets `401`).

### 2.3 `sing-box version` and `--help`

- `sing-box version` prints an lxd section — through one `// lx:` hook in `cmd_version.go`
  (`versionExtraLx`), the body in an lx file under `with_lxd`:
  ```
  Platform: linux-arm64          ← release asset (127), the core to download for it
  Init: procd                    ← the host's init (127)
  Update: sing-box lxd update    ← hint, Linux and macOS
  ```
  Without `with_lxd` there is no section; `Update:` only on Linux and macOS, where the command
  works; `Platform:` is useful also to an operator who downloads by hand.
- `sing-box lxd --help` and `sing-box lxd update --help`: the subcommand with the flags above
  and a paragraph about `commands` in `daemon.json` ([128](../128-LXD_COMMANDS/SPEC.md)) with a link to `docs-lx/lxd-daemon.md`.

### 2.4 Documentation and changelog

- `docs-lx/lxd-daemon.md` and `.ru.md`: §8 (Linux) — the "Update" (`Обновление`) subsection: the
  command, flags, steps in brief, what requires space and `ca-bundle`, exit codes; a row in §4
  (CLI keys).
- `scripts-lx/openwrt/lxd-openwrt-setup.sh` and `-ru`: write `"commands": {"update":
  "/usr/bin/sing-box lxd update"}`; `README` — a paragraph "update by a button or `sing-box lxd update`".
- `docs-lx/lx-changelog.md`: an item with a link to the SPEC; `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`:
  a line about 129.

### 2.5 What not to do

- Do not touch `daemon.json`, state, resources, the init script — only the binary file.
- Do not implement Windows: it has its own path through the SCM and the launcher's installer.
- Do not download code: only an archive with a checksum check.
- Do not touch upstream files, except for one marked hook line in `cmd_version.go`.
- Do not introduce `--repo`/mirrors: the repository is the trust anchor (the sum from the same
  release); a mirror would be a second anchor and a separate decision.
- Release — together with [127](../127-LXD_INFO_PLATFORM/SPEC.md) and [128](../128-LXD_COMMANDS/SPEC.md) under one tag (the owner's decision).

### 2.6 Restart race under procd (live run 2026-10-12)

`/etc/init.d/sing-box-lxd restart` under procd starts the new process before the old one has
released the TUN: the kernel keeps the interface until the old fd is closed, and the new core's
`TUNSETIFF` gets `EBUSY` for a few seconds. On RouteRich (lx.15-test128 → lx.16):
12:59:47 the old process releases `lxd-tun0`, 12:59:50 the new daemon already writes `boot from
last-good; staying up — … open tun: TUNSETIFF: device or resource busy`, 12:59:52 `lxd-tun0` is
removed; step 8 saw `running` from procd and returned `done`, the VPN was down ~80 s
until a manual `restart`. Two fixes in the core:

- **A start retry on `EBUSY` (the daemon, `bootstrap`).** The old daemon's window is seconds, so
  the boot repeats the whole `StartOrReloadService` every 500 ms for up to 10 s while the error
  is "device busy" (`errors.Is(err, EBUSY)` along the cause chain; the text `device or resource
  busy` is a safety net for a flattened error). A failed start closes the instance, nothing
  leaks between attempts. Any other error is final at once — a bad config does not improve by
  waiting. Boot only: the REST apply goes with the old instance of the same process already
  closed, there is nobody to wait for. This fixes a plain `restart` too, not only update. The
  first attempt is logged as `WARN lxd: boot: device busy (the previous instance is still shutting down?), retrying for up to 10s`.
- **Step 8b** (above): the updater waits for `started` from `/admin/status`, `fatal` → rollback.

The live run lx.17 → lx.18 (RouteRich, 2026-10-13) went through both fixes and rolled
back: the interface was held not by the old daemon but by `update` itself. Spawned through `commands`
([128](../128-LXD_COMMANDS/SPEC.md)), it inherited a copy of the `lxd-tun0` fd (sing-tun opens the TUN without `CLOEXEC`), and
the interface lived while `update` waited in step 8b; the daemon's 10 s retry is shorter than
that wait. Stopping the core from inside `update` would not have helped — the copy of the fd is
already in it. The fix is in [128](../128-LXD_COMMANDS/SPEC.md) §2.3: the daemon sets `FD_CLOEXEC` before spawning. A
transition from lx.17/lx.18 to a version with the fix through the button is impossible (the old
daemon spawns): one time `stop` → `update` → `start` from the launcher or `lxd update` over SSH.

The launcher on its side, after the daemon returns, checks `CoreStatus` and, if not `started`,
shows "updated, but the core did not start: <error>" instead of a green `done`.

### 2.7 Low-space mode (issue #79)

On a router where `/usr/bin` sits on a small flash overlay, there is no room for a second copy
of the binary next to the first: a regular linux-arm64 weighs ~76 MB, the ubifs partition is
70.8 MB. The mode turns on by itself when the space check of step 3 or 4 failed, and is forced
by the `--low-space` flag (a stand where there is enough room). On the flash there is one
binary at every moment; the new binary and a copy of the old one for the rollback live in a
temporary directory (`os.TempDir()`, on the router tmpfs = RAM).

Two processes take part. The process started from `<binary>` holds its inode: while it is
alive, `unlink` of the file does not free the space, even with the service stopped. So the
installed version only prepares, and the swap is done by the new one, started from the
temporary directory.

**Preparation (the installed version; the flash is untouched, any failure — exit 1, directory removed).**

1. An immediate refusal: `--no-restart` (the swap is possible only with the service stopped);
   an init that is not `procd`/`systemd`/`openrc`.
2. Space in the temporary directory: `statfs`, capped from above by `MemAvailable` from
   `/proc/meminfo` (tmpfs spends RAM); here the numbers are true, there is no compression.
   Before the download — an estimate "the size of the current binary × 1.5 + 10 %" (the new
   binary + a gzip copy of the old one), then an exact check by the tar header. Too little —
   `ERROR: low-space mode needs N KiB free in <directory|RAM>, have M`.
3. `--dry-run` at this point prints what would be done and exits with 0.
4. A new directory `<tmp>/sing-box-lxd-update-<random>` (`0700`): root runs a binary from it, so
   a directory that was already there is never used, and the way to it must be trusted
   ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §2.1), otherwise exit 1. Leftovers of previous runs are
   removed when they are the updater's own (its user, closed to others). The archive streamed into `sing-box` with a sum check, then `version` and `check -c
   last_good.json` — the same as in step 5 of the regular path.
5. A copy of the old binary is `sing-box.old.gz` (gzip, BestSpeed level: the copy lives a
   minute, and the router's CPU compresses 76 MB several times faster at the cost of a few MB).
6. Handoff: `exec` of the new binary from the temporary directory with the arguments `lxd update
   --finish-low-space <directory> --target <binary> --from-version <version> --service <name>
   [--state-dir <directory>]`. The process is the same (pid, stdout to the command log, the exit
   code file of [128](../128-LXD_COMMANDS/SPEC.md) — everything keeps working), but the new version is now executing.

**Swap (the new version).**

7. Check that both files are in the directory and `<binary>` is in place; otherwise exit 1.
8. The line `stopping <service> via <init>: the VPN is down for 10-20 s while the flash is
   written; do not power the device off`, then `stop` of the service and a wait of up to 55 s (the stop time of the
   procd templates, [182](../182-LXD_CORE_CLOSE_DEADLINE/SPEC.md) rule 10, and 5 s) until the init stops considering it running (`stop` under procd returns at once; the old
   binary's blocks are freed only when the process exits). `stop` failed or the service did not
   exit — `start`, directory removed, exit 1: nothing changed.
9. `unlink(<binary>)`; write the new one to `<binary>.new` with `fsync`, `rename`, `fsync` of the
   directory — no half-written file ever lies on the working path. Space on the flash is not
   checked beforehand: ubifs and jffs2 compress (76 MB take ~35 MB), `statfs` there does not
   account for compression, so the write itself is the check, and `ENOSPC` is a reason to roll back.
10. `start` of the service and the health check of steps 8–8b of the regular path. Success —
    the directory removed, `done: <ver> is running`, exit 0.

**Rollback.** Reasons: a write error (including `ENOSPC`), `start` finished with an error, the
service does not hold, the core is not `started`. `stop`, wait, `unlink` of the new one,
unpacking `sing-box.old.gz` by the same `.new` + `rename` path (the old binary fit on the flash
before the swap), `start`, directory removed, `ERROR: <reason>, rolled back to <old>`, exit 2. The
restore failed — exit 3: both files stay in the temporary directory, the log has the line
`restore by hand: gzip -dc <copy> > <binary> && chmod 755 <binary> && <start command>`.

**Contract between versions.** The installed version prepares, the version being installed
finishes: the arguments of step 6 and the names `sing-box` / `sing-box.old.gz` must be readable
by every following release. A version that does not understand them exits before any changes
(an unknown flag is a cobra error before `stop`).

**What the mode does not cover.**

- Power loss or the process dying between `unlink` and the end of the write: there is no binary
  on the flash, the copy was in RAM. The router boots without the VPN and without the daemon, to
  be repaired over SSH. The window is the write to the flash, 10–20 s; it cannot be removed
  without a second copy on the flash.
- A transition from a version without the mode: its updater fails on the space check. Once, the
  new binary has to be run by hand (`/tmp/sing-box lxd update --low-space` or a swap over SSH).
- `systemd`: a stop of the service kills its whole cgroup. The daemon therefore starts a named
  command in a scope of its own ([128](../128-LXD_COMMANDS/SPEC.md) §2.3), and the updater lives
  through `stop` and `restart`. Where `systemd-run` does not work, and on the update made by a
  daemon older than 2026-12-22, the updater dies with the service: no health check, no rollback,
  and after the `stop` of this mode the service stays down. Not checked on a live host.

### 2.8 macOS (launchd)

The owner's decision 2026-12-09 (passed on by AI PM): the daemon on a Mac is updated from the
launcher the same way as on a router — by the named command `update`.

The steps are those of §2.2; the differences:

1. **Whose binary this is.** On macOS the service runs not the file it was installed from but a
   copy ([SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)): `/Library/PrivilegedHelperTools/sing-box-lxd`.
   `lxd update` replaces the file it runs from itself, so before any action it checks: the job
   `<domain>/<label>` is loaded (`launchctl print`), and the program of its plist is the same
   file. Otherwise exit 1 with a ready command (`sudo <service program> lxd update`), nothing is
   downloaded or changed. Without the check, a run from another file would replace it, restart
   the service on the old copy and report success.
2. **Scope.** Root → `system/com.leadaxe.sing-box-lxd` (LaunchDaemon). Not root →
   `gui/<uid>/com.leadaxe.sing-box-lxd` (a LaunchAgent updates its own file; root is not needed
   for this). `--service` sets another label.
3. **Asset** — by `Platform` from `sing-box version`: `darwin-arm64`, `darwin-amd64`,
   `darwin-amd64-legacy-macos-10.13`. Only the `sing-box` entry is taken from the archive.
4. **There is no low-space mode.** Not enough room next to the binary — exit 1; `--low-space` is
   rejected.
5. **Sidecar.** If the replaced file is a copy with its own `sing-box-lxd.install.json`, the
   sidecar is rewritten right after the swap, before the restart: `sha256` and `version` of the
   new file, `installed_at`, `source` — the asset URL; `label` and `plist_path` do not change.
   Without this `--service=status` would consider the copy foreign. On rollback the old
   sidecar is returned before the second restart.
6. **Restart** — `launchctl kickstart -k <domain>/<label>`; the service is up when
   `state = running` in `launchctl print`, twice with a 3 s pause, as in step 8. Then step 8b
   (`/admin/status`) unchanged.
7. **Rollback** — the old file and the old sidecar back in place, a second `kickstart -k`,
   exit 2.

**Installer.** `--service=install` and `--service=install-user` append to `daemon.json`
`"commands": {"update": "<service program> lxd update"}` if the `update` key is not there yet:
in the system scope — the path of the copy, in the user scope — the installed binary itself; a
path with spaces is put in single quotes (the command is executed by `/bin/sh -c`). A service
that is already installed gets the key at the next `--service=install`.

**Boundary.** `--state-dir` by default finds the service directory the same way as the other
subcommands: first the system scope, then the user one. The system service's directory is
closed (`0700`, root), so a LaunchAgent update without root does not see it and takes the user
one — this is how the live run went on a machine with both services. Under root with both
services and without `--state-dir`, `check` and the core are verified against the system
service's directory.

**Consequence for the client.** After an update, `--service=status` called from an older binary
(the core in the launcher's folder) returns MISMATCH "the installed binary … differs from this
one": the copy is newer than the caller. Reinstalling the service from that binary would
bring back the old version.

## 3. Acceptance criteria

- macOS (§2.8), on a fake host, tests without the darwin tag: success in the system scope (the
  order of calls `launchctl print`, `version`, `kickstart -k`, `print`×2; the sidecar describes
  the new file); rollback (`state` is not `running` → the old file and the old sidecar,
  two `kickstart`s, exit 2); the job is not loaded, the job's program is another file,
  `--low-space`, not enough room — exit 1, nothing changed; not root → the `gui/<uid>` domain;
  the installer writes `commands.update` and does not touch an existing key.
- A live run on a Mac before the tag: a service on a build with a version below the release →
  `POST /admin/commands/update` → `done: … is running`, `/admin/info.version` is new,
  `--service=status` from the updated copy — OK. First, check that the command survives the
  `kickstart -k` of its own daemon: otherwise there is neither a health check nor a rollback.
  Passed 2026-12-09 in both scopes, the command survives the restart ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)).

- Table tests of the pure functions: parsing `SHA256SUMS` (the line of its own platform among
  neighbors, absence, garbage); version comparison (`1.14.3-lx.15` < `1.14.3-lx.16`, `lx.16-rc.2` < `lx.16`,
  `1.14.3-lx.20` < `1.15.0-lx.1`); asset name → version.
- A streaming unpack test on a synthetic `.tar.gz` with several entries: only `sing-box` lands
  in `.new`, the sum is checked after writing, a mismatch deletes `.new`.
- A swap/rollback test on a temp directory with fake `exec` and init: `link`+`rename`, success →
  `.old` removed; "the service did not come up" → the original inode in place, exit 2; "the restart itself failed" →
  the new binary stays, exit 0; `--no-restart`; `--service` is substituted into the init commands.
- A `--dry-run` test: nothing is created; the "already up to date" and "installed is newer" tests.
- `sing-box version` with `with_lxd` contains `Platform:`; without the tag — it does not
  (`cmd_schema_lx_test.go` style).
- `EBUSY` retry: two `EBUSY` in a row → the third attempt succeeds, two pauses; a flattened text
  is retried; another error — one attempt without a pause; a refused pause (shutdown) returns
  the busy error; through `bootstrap` the daemon ends up `running` after one `EBUSY`.
- Step 8b: `idle, idle, started` → exit 0 and `core started`; `fatal` → exit 2, the binary is
  the old one, the text with `last_error`; `idle` for the whole window → exit 2 `still idle after 20s`; the probe is unreachable →
  exit 0 and `core status unknown`; no probe → `core status not checked: <why>`.
  `loopbackAdminAddress`: `127.0.0.1`/`0.0.0.0`/`[::]`/`:port`/multi → a loopback address,
  LAN-only → empty; `coreProbe` with run-state `stopped` — no probe, with a reason.
- `/admin/status` as an operator route: loopback + secret without a certificate → 200; a wrong
  secret → 401; a remote peer without a certificate → 401 `client certificate not trusted` (the pin).
- Low-space mode (§2.7), on a fake host, both sides: success (the order of calls
  `version`, `check`, `stop`, `running`, `start`, `running`×3; the handoff arguments; directory
  removed); `--low-space` with free space; the new binary larger than the old one (a switch by
  the tar header); preparation failures — little space in the directory, smaller `MemAvailable`, the binary
  does not run, `--no-restart`, unknown init, a download failure — nothing touched, `stop`
  was not called; rollback — the service did not come up, the core `fatal`, `ENOSPC` on write, `start` failed
  — the old binary in place and executable, exit 2; rollback failed — exit 3, the copies stay,
  the manual restore line; `stop` failed, the service did not exit, an incomplete handoff — exit 1,
  the binary is the old one; `--dry-run`.
- `go vet` on darwin/linux/windows; the existing `lxd` tests are green.
- A live run by the owner before the tag: a router on lx.N-1 → button/`POST /admin/commands/update`
  → `GET` shows `done: … is running`, `/admin/info.version` is new; a repeated run →
  `already up to date`; `--dry-run` prints the asset `linux-arm64`.

## 4. Consumer (for reference, not in the core's scope)

The launcher: the Update button = `POST /admin/commands/update` ([128](../128-LXD_COMMANDS/SPEC.md)); "Check for updates" =
`check-update` with `--dry-run`, the "installed … available …" line from the log. The recipe
collection offers these two `commands` lines for procd and systemd. On macOS the
`update` line is written by the service installer (§2.8).
