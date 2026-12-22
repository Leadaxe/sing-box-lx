# SPEC: 183 — LXD_FOREIGN_DIRS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · [SECURITY](../../FEATURES/022-SECURITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — a function of the daemon whose folder another user can write is skipped with a `WARN`, instead of root writing, truncating or deleting there |
| Status | I (implemented) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2`; the Taildrop records in `path_problems` (§3.2) — in `v1.14.9-lx.54` and `v1.15.0-lx.1-rc.2` — owner's decisions and AI PM's answers 2026-12-11 ([HISTORY](HISTORY.md)); unit tests on macOS, the root tests in lx-ci, cross-built for Linux and Windows; not run on a router or under the Windows service ([report](IMPLEMENTATION_REPORT.md)) |
| Branch | `lx` |
| Build tag | `with_lxd`; package `lxd/`, `cmd/sing-box/cmd_lxd_lx.go` |
| Release | lx.53, together with [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) and [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) |
| Related | [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (the directories, the core's log, the start checks), [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) (Taildrop: `taildrop_owner`, the Taildrop folders), [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (cleanup of Tailscale state), [063](../063-LXD_RESOURCE_STORE/SPEC.md) (resources), [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) and [135](../135-LXD_HOOKS/SPEC.md) (the root-owned chain of the hooks) |

## Contents

- [1. Problem](#1-problem)
- [2. The trusted folder](#2-the-trusted-folder)
- [3. Messages](#3-messages)
- [4. The functions](#4-the-functions)
- [5. When the check runs](#5-when-the-check-runs)
- [6. What changes for users](#6-what-changes-for-users)
- [7. Edge cases](#7-edge-cases)
- [8. Tests](#8-tests)
- [9. Files](#9-files)
- [10. Answers](#10-answers)

## 1. Problem

The daemon usually runs as root (procd, systemd, a launchd LaunchDaemon, the Windows service) and the core runs inside it. [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) made its folders configurable: `core.dir`, `resources.dir`, `tailscale.dir`, `daemon.log.file`, and the core's log file `log.output` with its rotation. Any of them may be set to a folder that belongs to another user.

The owner of a folder can replace any entry in it, also between the daemon's check and its action. Root then writes, truncates or deletes the file the link points to. Examples:

- The core's log `/srv/logs/core.log`, `/srv/logs` belongs to `alice`. Alice replaces `core.log` with a link to `/etc/shadow`; the rotation copies `/etc/shadow` to `core.log.1` in her folder and truncates it to zero (`os.Open` and `os.Truncate` by name, `logrotate.go:210-240`).
- The same link before the core starts: the core opens `log.output` itself, as root, with `O_CREATE|O_APPEND` and follows the link (`log/observable.go:79`); log lines are appended to `/etc/passwd`.
- `core.dir` of `alice`: she puts `cache.db` as a link to a path of her choice; the core opens `cache.db` by name with `O_RDWR|O_CREATE` as root and follows the link (`experimental/cachefile/cache.go:178`): root creates the target file anywhere, and bbolt writes a database into it when it is empty.

The hooks already have the answer: the root-owned chain is checked before every run, and a hook that fails is not run (`lxd/hooks.go:289`, [135](../135-LXD_HOOKS/SPEC.md)). The owner's principle (2026-12-11): **without the needed access to a folder, the function is skipped**, with a `WARN` that names the path, the owner and the reason. Taildrop is solved the same way in [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md).

## 2. The trusted folder

### 2.1 The rule

A folder is **trusted** when, after links are resolved (§2.2), every directory from the root of the file system down to the folder itself:

1. is a real directory (`Lstat`);
2. belongs to root or to the user the daemon runs as;
3. has no `w` for group and others.

One exception: a directory with the sticky bit (`/tmp`, `1777`) that belongs to root or to the daemon's user may have `w` for others when it lies **above** the folder and the next component below it belongs to root or to the daemon's user. Others create entries in a sticky directory but cannot remove or replace ours. The folder itself is never sticky-writable: others could create the daemon's file names in it before the daemon does.

"The daemon's user" is root for a daemon that runs as root; for a daemon that runs as a user (macOS `install-user`, a console run) it is that user, and root still counts.

### 2.2 Links on the way

The daemon walks the path itself, component by component from `/`, with `Lstat` on each; `filepath.EvalSymlinks` and `checkRootOwnedChain` (`lxd/execsafe.go:86`) are not used: the first follows every link without showing its owner, the second refuses every link (macOS `/tmp` → `/private/tmp`, `/var` → `/private/var`) and knows only root and no sticky bit.

- A directory is checked by §2.1 and the walk goes on.
- A link is followed only when the link itself belongs to root or to the daemon's user; its target is walked the same way (a relative target from the link's directory, an absolute one from `/`), at most 40 links per path. A link of another user fails the check: in a sticky `/tmp` anyone can put `/tmp/x → /etc`.
- The first missing component ends the walk. The daemon creates the rest itself, one directory at a time (`Mkdir`, `0700`, owner the daemon's user); `EEXIST` means another process made it first, and that component is checked as an existing one. A component created by the daemon in a sticky parent cannot be replaced by anyone else.
- Nothing is created before every existing component has passed: a folder that fails gets no subdirectory from the daemon.

[181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.4 walks the Taildrop folders the same way with stricter owners (root only); one helper serves both, the set of accepted owners is its parameter.

### 2.3 A file in a trusted folder

The two log files (§4.1, §4.2) are files, not folders. A log file is **trusted** when its folder passes §2.1, with one more allowance: the folder that holds the file may be a sticky directory (a router's `/tmp/core.log`), because the next component is the file, and then:

- an existing file is a regular file (not a link, FIFO, socket or device), has one link (`nlink == 1`) and belongs to root or to the daemon's user. One link matters in a sticky folder: on macOS any user can make a hard link to a root's file (`/tmp/core.log` → `/etc/sudoers`), and it looks like a root's regular file;
- a missing file is created by the daemon before anything else opens it: `O_CREATE|O_EXCL|O_WRONLY|O_NOFOLLOW`, mode `0600`. `EEXIST` means someone made it first, and it is checked as an existing file.

### 2.4 Windows

There are no uids. The daemon checks what it can see without reading ACLs: every component from the volume root down is not a reparse point (a symbolic link or a junction: `fs.ModeSymlink`, `fs.ModeIrregular`), the folder is a directory, a file is a regular file. **The owner and the write rights are not checked on Windows**: that needs reading the ACL of every component, a task of its own. The daemon's default folders lie under `<ProgramData>\sing-box-lxd`, protected by the ACL of [103](../103-LXD_WINDOWS_SERVICE/SPEC.md). A junction can be made by any user in a folder they can write, so the reparse-point check does catch the planted link.

### 2.5 The defaults on each system

| System | Folders by default | Result |
|---|---|---|
| OpenWrt (procd, root) | `/etc/sing-box-lxd/state/{core,resources,tailscale}`, log `/etc/sing-box-lxd/lxd.log` | root's, `0700`/`0755`: trusted |
| Linux, systemd (root) | `/var/lib/sing-box-lxd/state/…` | root's: trusted |
| Linux, systemd user service | `~/.local/state/sing-box-lxd/state/…` | the daemon's user, folders `0700` from the daemon: trusted when the home is not group-writable |
| macOS LaunchDaemon (root) | `/Library/Application Support/sing-box-lxd/…` | `/Library` root `0755`, `Application Support` root:admin `0755`: trusted |
| macOS `install-user` | `~/Library/Application Support/sing-box-lxd/…` | `/Users` root, the home and below the user's: trusted |
| Console run as a user | `./lxd-state/…` from the start directory | trusted unless the start directory is group-writable (umask `002`, `0775`): then the state directory fails and the daemon does not start (§4.8), §10, answer 1 |
| `sudo sing-box lxd` from a user's folder (TUN needs root) | `./lxd-state/…` under `/home/alice` | `/home/alice` belongs to `alice`, the daemon runs as root: the state directory fails, the daemon does not start (§4.8; in a terminal it exits with the text) |
| `--state-dir` on a router's USB disk (`vfat`, `exfat`, `ntfs`) | owners and modes come from the mount options (`uid`, `gid`, `umask`/`dmask`), not from the disk | mounted as root with `umask=022` (`0755`): trusted; with `umask=000` (`0777`): fails, and `chmod` does nothing there: the operator changes the mount options |
| Windows service | `<ProgramData>\sing-box-lxd\…` | no reparse point: trusted |
| Core's log `/tmp/sing-box.log` on a router | `/tmp` sticky `1777`, root's | trusted when the file is root's with one link, or missing (§2.3) |

## 3. Messages

### 3.1 `WARN`

One shape for every function:

```
WARN lxd: <key> <path>: <what failed>; <what is off>. <what to do>
```

- `<key>` is the `daemon.json` key (`core.dir`, `resources.dir`, `tailscale.dir`, `daemon.log.file`) or `core log` for the core's `log.output`.
- `<what failed>` names the component and its owner and mode, one of:
  - `/srv/x belongs to uid 1000 (alice), mode 0755`
  - `/srv/x is root's, mode 0775, writable by its group` (`… writable by others` for `o+w`)
  - `/tmp/x is a symbolic link owned by uid 1000 (alice)`
  - `/srv/x is not a directory`
  - `/tmp/core.log is not a regular file` / `… has 2 links` / `… belongs to uid 1000 (alice)`
  - Windows: `C:\data\x is a reparse point`
- `<what to do>`: `Give /srv/x to root (chown root /srv/x) or set another <key>`; for the mode `Remove the write bit (chmod go-w /srv/x) or set another <key>`; for a link `Replace the link /tmp/x with a folder of root or set another <key>`; for a file `Remove /tmp/core.log or set log.output elsewhere`. For a daemon that does not run as root, `root` in the text is the daemon's user.

The `WARN` is written when a function turns off and again only after it was on in between; a function that stays off does not repeat its line every minute. The texts per function are in §4.

### 3.2 `/admin/info`

A new field `path_problems`: what is off now, one entry per function, empty list when nothing is.

```json
"path_problems": [
  {"key": "core.dir", "path": "/srv/core", "problem": "/srv belongs to uid 1000 (alice), mode 0755", "off": "the core does not start"}
]
```

Taildrop turned off at the start is listed here too ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §2, §4.2): `tailscale.taildrop_dir` with `off` `Taildrop is off on the nodes without taildrop_directory`, `tailscale.taildrop_owner` with `off` `Taildrop is off on all nodes`; the problem is the text of the `WARN` with `; fix it and restart the service`. Both keys are read only at the start, so their entries stay until the service restarts and are not removed earlier.

The other fields of `/admin/info` keep their meaning; `log_path` is empty when the daemon writes no log file (§4.2).

### 3.3 API answers

A request that needs a function that is off gets `503 Service Unavailable`, body `{"error": "<key> <path>: <what failed>; <what is off>"}` (other fields of the route, such as `"applied": false`, stay). `503`, not `409` or `422`: the request and the config are right, the host is not ready, and the same request works once the operator fixes the folder, without a restart of the daemon.

## 4. The functions

### 4.1 The core's log (`log.output`)

**What.** `log.output` of the config the core gets names a file (not empty, `stderr`, `stdout`); a relative one is taken from `core.dir`. The file passes §2.3, or the daemon removes `output` from the `log` object of the core's copy of the config. The core then writes its lines to its standard error, which is the daemon's output: the daemon's log file, or the system log when there is none (§4.2). There is nothing to rotate. The text the client sent, `active_sha256` and `/admin/config` do not change: the edit is in the core's copy only, as for the Tailscale paths ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3).

`WARN lxd: core log /srv/logs/core.log: /srv/logs belongs to uid 1000 (alice), mode 0755; the core's log goes to the daemon's log. Give /srv/logs to root (chown root /srv/logs) or set log.output elsewhere`

**Why the daemon, not a refusal of the config.** The core opens the file itself, as root, following a link (`log/observable.go:79`, upstream code). The daemon cannot change how the core opens it, only which path the core gets. The price: on OpenWrt the system log (`logread`) is a small buffer in memory, and the core's lines push out older ones.

**When.** Every time the core's copy is made: the check before an apply, the apply, a start, a rollback, the boot (all through `coreContent`, `lxd/tailscale_path.go:459`: `apply.go:279`, and `startContent`, `tailscale_path.go:476`, for `apply.go:470`, `apply.go:520`, `daemon.go:503`). A missing file is created only right before the core starts, next to `prepareNodeDirs` (`apply.go:312`, `startContent` at `tailscale_path.go:481`), not in the check: a rejected config leaves no empty file behind. A file that fails at that moment (another user created it between the check and the creation) is removed from the core's copy the same way. The `WARN` is written once per apply. And before every rotation (`corelog.go:95`, once a minute): a file that fails is not rotated, with the same `WARN` once.

**Where in the code.**
- `coreContent` (`tailscale_path.go:459`): the check and the edit of `log.output`; it must work also when the config has no Tailscale endpoint (`tailscaleCoreConfig` returns early on an empty zone, `tailscale_path.go:107`).
- `coreLogPath` (`corelog.go:119`) reads the final copy, so the rotation follows `""` for a removed `output`.
- `coreLogRotator.follow` (`corelog.go:61`) and `checkOnce` (`corelog.go:95`): the check of §2.3 replaces the `Lstat` "regular file" of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §5.
- `copyAndTruncate` (`logrotate.go:210`), second line of defence: the file is opened once with `O_RDWR|O_NOFOLLOW`, checked by `fstat` (regular, one link, owner), copied from that descriptor and truncated by it (`File.Truncate`), not by name.

**The check subprocess** (`check -c`, `apply.go:288`) does not open the log file: the core opens it in `preStart` (`box.go:579`), which `check` never reaches.

### 4.2 The daemon's log (`daemon.log.file`)

**What.** The file passes §2.3, or the daemon does not take its output over: no file is opened, nothing is redirected, the lines go where the service manager sends the standard output.

| System | Without the file the lines go to |
|---|---|
| OpenWrt (procd `stdout 1`, `stderr 1`) | `logread` |
| systemd | the journal |
| macOS launchd | the default log file, see below |
| Windows service | the SCM gives no standard output: see below |
| console | the terminal (the log is not taken over in a terminal anyway, `daemon.go:389`) |

`WARN lxd: daemon.log.file /srv/logs/lxd.log: /srv/logs belongs to uid 1000 (alice), mode 0755; the daemon writes no log file, its lines go to the system log. Give /srv/logs to root (chown root /srv/logs) or set another daemon.log.file`

`/admin/info` serves `log_path: ""` and `/admin/logs` answers `404`, as for a run without a log file (`apply.go:131`).

**macOS and Windows.** Neither has a system log for the service's output. On macOS launchd keeps writing the standard output into `StandardOutPath` of the plist — the default `lxd.log` in the support folder, written into the plist at install (`service_darwin.go:49`, `:60`), not `daemon.log.file` — and nothing rotates it: it grows without a limit. The Windows service has no standard output at all (on Windows the rule is the reparse-point check, §2.4), so lines without the file would be lost. On these two systems a failing `daemon.log.file` therefore falls back to the default log file — macOS: the `StandardOutPath` of the plist, in the root's support folder (the user's for `install-user`); Windows: `<ProgramData>\sing-box-lxd\logs\lxd.log`, protected by [103](../103-LXD_WINDOWS_SERVICE/SPEC.md) — which the daemon takes over and rotates as usual, and the `WARN` says so: `…; the daemon writes its log to /Library/Application Support/sing-box-lxd/lxd.log. …` (§10, answer 2). `log_path` then names that file.

**When.** At start, in `TakeOverLog` (`daemon.go:388`) before `logRotator.Start` (`logrotate.go:100`). And before every rotation and re-open (`checkOnce`, `logrotate.go:150`, once a minute). After the start the standard output is the file itself (`dup2`); the descriptor the service manager gave is gone. A folder that fails later (root changed its owner or mode) therefore cannot send the lines back to the system log: the daemon keeps writing into the descriptor it already holds — the file it opened while the folder was trusted — and stops rotating and re-opening it, with the `WARN` once.

**Where in the code.**
- `logRotator.Start` (`logrotate.go:101`): `MkdirAll` replaced by the walk of §2.2 (it creates the missing folders).
- `openAndRedirect` (`logrotate.go:180`): `O_NOFOLLOW` added, the opened descriptor checked by `fstat` (§2.3).
- `rotateByCopy` (Windows) goes through `copyAndTruncate` of §4.1.

### 4.3 Cleanup of Tailscale state (`tailscale.dir`)

**What.** With `tailscale.dir` not trusted, the daemon deletes nothing in it:

- the automatic deletion ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) G3, `tailscale_gc.go:339`) is off, as with `tailscale.state_gc: false` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6): the counter, the records and `touch` work, a directory that expired is deleted after the folder is fixed, on the next pass;
- the deletion on request (`DELETE` by name or tag, `tailscale_state.go:142`, `:159`, `:204`) answers `503` (§3.3);
- the daemon does not create the nodes' directories in the zone before the core starts (`prepareNodeDirs`, `tailscale_path.go:489`); the core creates them itself, as outside the daemon, so their mode depends on the umask the core inherits, which [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.4 wanted to avoid (§10, answer 7). The daemon's `mkdirPrivate` (`dirs.go:128`) runs `Chmod` by name after `Mkdir` (`dirs.go:145-148`): in a zone of another user the new directory can be replaced by a link between the two, and root changes the mode of the link's target to `0700` (`/etc`).

The nodes work: the core keeps its state in the zone. An explicit zone is the operator's choice ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6, decided earlier).

`WARN lxd: tailscale.dir /srv/ts: /srv belongs to uid 1000 (alice), mode 0755; unused Tailscale state is not cleaned up. Give /srv to root (chown root /srv) or set another tailscale.dir`

**What the skip adds.** The deletion goes through `os.Root` with links refused (`openTailscaleStateRoot`, `tailscale_state.go:286`) and cannot leave the zone today. The skip keeps to the principle (root does not act in another user's folder) and closes the `Chmod` of `prepareNodeDirs` above for the nodes in the zone: through a planted link it reaches outside. An explicit `state_directory` outside the zone ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6, kept as set) is not covered by the trust of `tailscale.dir` and has its own rule.

**An explicit `state_directory` outside the daemon's folders** (not under the state directory, `core.dir` or `tailscale.dir`), under a root daemon on unix. The daemon creates nothing there and changes no mode: neither the directory nor its missing parents. An existing directory is used as it is. A missing one fails this node alone: its status is `Failed` with the reason, the rest of the core works, and before the start of the core the log has the same text: `WARN lxd: tailscale "ts": state_directory /home/alice/ts does not exist and lies outside the daemon's folders, where the daemon creates nothing; the node does not start. Create it (mkdir -p -m 700 /home/alice/ts) or remove state_directory from the config`. The core asks the daemon through `common/lxtailscale` before the endpoint would create the directory itself (`protocol/tailscale/start_failure_lx.go`). A daemon of a user, and Windows, create the directory as before.

**When.** At start (`PrepareDaemonDirs`, `dirs.go:56`) and before every pass (`tailscaleGCPass`, `tailscale_gc.go:282`, hourly), every deletion on request (`removeTailscaleState`, `tailscale_state.go:204`) and every `prepareNodeDirs`. A few `Lstat` each.

### 4.4 Resources (`resources.dir`)

**What.** With `resources.dir` not trusted, the API does not touch the folder: `GET /admin/resources`, `PUT`, `GET …/{name}`, `GET …/{name}/content` and `DELETE` (`admin.go:44-49`) answer `503` (§3.3). The core reads what already lies there: rule sets referenced by the config load as before.

The reading routes are off too, not only upload and deletion: `Stat`, `List` and `Read` read every file by name and follow a link (`resources.go:141`, `:161`, `:183`), so `GET …/content` would hand the bytes of `/etc/shadow` to the API client (§10, answer 3).

The kept copies of [159](../159-LXD_RESOURCE_REPLACE/SPEC.md) are not touched either: `confirmReplacedResources` and `revertReplacedResources` (`resource_replace.go:194`, `:211`) do nothing while the folder is not trusted. No copy can appear while `PUT` is off.

`WARN lxd: resources.dir /srv/res: /srv belongs to uid 1000 (alice), mode 0755; rule sets cannot be uploaded, read or deleted through the API. Give /srv to root (chown root /srv) or set another resources.dir`

**When.** At start (`PrepareDaemonDirs`, `dirs.go:70-77`; `newResourceStore`, `daemon.go:146`, whose `MkdirAll` must not refuse the start for a folder that fails) and before every request of these routes. A request after the operator fixed the folder works without a restart.

### 4.5 `tailscale.taildrop_owner` not usable

The rule lives in [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §2, with its `WARN` texts and tests; this task does not restate it. In short (AI PM, 2026-12-11): an explicitly set value that cannot be used turns Taildrop off on every node through `disable_taildrop` in the core's copy; an absent key on a system without `nobody` takes uid and gid `65534` without a lookup, and Taildrop works.

### 4.6 The core's working directory (`core.dir`)

**What.** With `core.dir` not trusted, the daemon starts and the control channel works, but the core does not start:

- nothing is created in the folder, the process does not enter it (`enterCoreDir`, `cmd/sing-box/cmd_lxd_lx.go:333-343`, `Chdir` at `:341`) and stays in its start directory; the daemon opens nothing by a relative path ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §4);
- the controller's `workDir` is `core.dir` itself, not `os.Getwd()` (`daemon.go:167`, `:184`): the Tailscale path rules and §4.1 compute paths as for a working core;
- every start of the core answers with the reason: `POST /admin/apply`, `/admin/start`, `/admin/rollback` — `503` (§3.3), with `"applied": false` or `"started": false`; nothing is staged, last-good does not change; a `SIGHUP` reload (`daemon.go:606`) writes the reason to the log;
- the boot (`bootstrap`, `daemon.go:467`) does not start the core and records the reason as the core's error (`setFatal`): `/admin/status` shows it, `/admin/info.path_problems` too;
- no hook runs: the check comes before `pre_start` (`daemon.go:496`) and, in `Apply`, before the stage;
- the conversion of `daemon.json` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.1) is not written while the core has an error (`writeConvertedConfigLater`, `apply.go:217`): the old file stays, the next start converts in memory again.

`WARN lxd: core.dir /srv/core: /srv belongs to uid 1000 (alice), mode 0755; the core does not start. Give /srv to root (chown root /srv) or set another core.dir`

**Without a restart.** The check runs again before every start of the core: `Apply` (`apply.go:270`, before `coreContent` at `:279`), `Rollback` (`apply.go:470`), `Start` (`apply.go:520`), `bootstrap` (`daemon.go:467`, before the hook). Once the operator fixed the folder, the next apply or start passes: the daemon creates what is missing (§2.2), enters `core.dir` (`os.Chdir`, before the core starts) and starts the core. A folder that fails while the core runs (root changed it) refuses the next start; the running core keeps running.

This replaces the refusal of the start of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 for this case. The same holds for the other refusals of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 for `core.dir`: a file in its place, a folder that cannot be created, `Chdir` failing in a trusted folder — the daemon starts, the core does not, with the cause in the `WARN`, `/admin/status` and `path_problems` (§10, answer 6). Two directories that overlap stay a refusal of the start: that is a wrong `daemon.json`. The state directory keeps its refusals.

### 4.7 What stays

- **The state directory** (`--state-dir`): §4.8.
- **DHCP lease files** (`clients.dhcp_lease_files`): read only, never written. A lease file is read only when it is a regular file: `existingFiles` (`clientinfo.go:263-264`) checks `!info.IsDir()` and a size above zero; it becomes `info.Mode().IsRegular()`, so a device is skipped as well as a FIFO.
- **Taildrop folders**: [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md).
- **The hooks**: [135](../135-LXD_HOOKS/SPEC.md), unchanged.
- **The other paths of the core's config** (`cache_file.path` set as an absolute path, certificates, a local rule set elsewhere): the core opens them itself, the daemon does not check them ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §4). `cache.db` with a relative path lands in `core.dir`, covered by §4.6.

### 4.8 The state directory (`--state-dir`)

The only refusal of the start in this task (owner, 2026-12-11): without its state directory the daemon cannot work at all (`daemon.json`, the keys, the client registry, last-good, the hooks).

**What.** Before `daemon.json` is read, the state directory passes §2.1 and §2.2 with root and the daemon's user accepted; a missing one is created as in §2.2 (`0700`). One that fails is a start error of §4.9, with the text

`ERROR lxd: state directory /home/alice/lxd-state: /home/alice belongs to uid 1000 (alice), mode 0755. Give /home/alice to root (chown root /home/alice) or start with another --state-dir`

On Windows the rule of §2.4 applies (no reparse point on the way).

**Where in the code.** `cmd/sing-box/cmd_lxd_lx.go` before `lxdDaemonOptions`, through `lxd.CheckStateDir`; `PrepareDaemonDirs` creates the folder through the same walk.

### 4.9 Start errors that persist

A refusal of the start that a restart cannot fix — the state directory of §4.8, a `daemon.json` that cannot be read or is wrong, the refusals of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 that stay (overlapping folders), the root-owned copy of [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) — no longer ends the process at once under a service manager (owner, 2026-12-11):

- the error is written once, to the log and to the standard error, with the tail `; checking again every minute, exiting after an hour`;
- every 60 s the daemon runs the same start checks again, without a line; once they pass it starts by itself (`INFO lxd: the start error is fixed, starting`); a different error is written once as well;
- after an hour of waiting the process exits with the error and code 1: the service manager restarts it, and that exit is not a quick one for the limits of §4.11;
- a `SIGTERM` or `SIGINT` (the Windows service: Stop) ends the waiting at once with code 0: stopping the service does not hang.

In a terminal (standard output is a terminal, a console run) the error ends the process at once, as before: a typo in a flag or a file should not leave the operator waiting. The interval and the limit are variables of the package for tests.

**Where in the code.** `lxd.WaitStart` (`lxd/startwait.go`); `lxdMain` and the body of the Windows service in `cmd/sing-box/cmd_lxd_lx.go` (on Windows the waiting runs inside the body, after the service reported Running, as the SCM gives the start 30 s).

### 4.10 The address of the control channel

At boot the address of `api.listen` may not exist yet (the router's interface comes up later; `net.Listen` at `lxd/daemon.go:319` answers `EADDRNOTAVAIL`, "cannot assign requested address"), or the port is still held (`EADDRINUSE`, the previous process). The daemon does not exit: it closes the listeners it opened, writes one line

`WARN lxd: listen control channel at 192.168.1.1:9091: <error>; trying every 2 s, exiting after an hour`

and tries all addresses again every 2 s. Once they all bind it goes on (`INFO lxd: control channel listening at …`). After an hour it exits with the error, code 1. A `SIGTERM` or `SIGINT` (the Windows service: Stop) ends the waiting at once. Other errors of `net.Listen` end the start as before, and in a terminal so do these two.

### 4.11 Restarts by the service manager

The service manager restarts the daemon after it exits; a daemon that exits soon after every start is stopped after a few tries (owner, 2026-12-11: «если в первые 10 минут не более 10 попыток»):

| System | Setting |
|---|---|
| OpenWrt (procd) | `procd_set_param respawn 600 5 10`: an exit within 600 s of the start counts, 5 s pause, 10 such exits in a row stop the service; an exit after 10 minutes of work is restarted always. Replaces `respawn 3600 5 0` of [182](../182-LXD_CORE_CLOSE_DEADLINE/SPEC.md) rule 10 |
| systemd | `[Unit]` `StartLimitIntervalSec=600`, `StartLimitBurst=10`; `[Service]` `Restart=always`, `RestartSec=2` as before |
| macOS (launchd), Windows (SCM) | unchanged: launchd has no such limit and the SCM recovery is its own. Empty restarts are prevented by the waiting of §4.9 and §4.10 inside the daemon |

The persistent errors (§4.9) and the missing address (§4.10) wait an hour inside the daemon, so they do not use up the tries. The templates: `lxd/service_linux.go`, `scripts-lx/openwrt/lxd-openwrt-setup.sh`, the example in `docs-lx/lxd-daemon.md`. Installed routers get the new script on the next run of the installer or `--service=install`; `lxd update` does not rewrite it.

## 5. When the check runs

| Function | At start | Later |
|---|---|---|
| core's log | — | every core's copy (check before apply, apply, start, rollback, boot); before every rotation |
| daemon's log | `TakeOverLog` | before every rotation and re-open |
| Tailscale cleanup | `PrepareDaemonDirs` | every pass, every deletion on request, every `prepareNodeDirs` |
| resources | `PrepareDaemonDirs`, `newResourceStore` | every request of `/admin/resources` |
| `taildrop_owner` | reading `daemon.json`, [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §2 | — (the key is read at start only) |
| `core.dir` | `enterCoreDir` | every start of the core |
| state directory | before `daemon.json` is read | — (§4.9: every minute while the start waits) |

A folder that passes stays trusted unless root changes it: only root or the daemon's user can change the owner and mode of a trusted component. The checks after the start catch that change and are cheap (one `Lstat` per component), as for the hooks.

## 6. What changes for users

- A folder of another user in `daemon.json` or in `log.output` no longer refuses the start or gets root's writes: its function is off, with a `WARN` and an entry in `/admin/info.path_problems`.
- A config whose `log.output` points into such a folder logs into the daemon's log: on OpenWrt into `logread`.
- Nothing changes for the service defaults (§2.5). It does change for an existing installation whose state directory lies in another user's folder (`sudo sing-box lxd` from a home folder) or on a disk mounted writable for everyone: the daemon does not start (§4.8) and waits for the fix (§4.9). `lxd update` to lx.53 on such a machine does not roll back: the service process is up, the control channel does not answer, and an unanswered status probe is not a reason for a rollback ([129](../129-LXD_UPDATE/SPEC.md), `waitForCore` in `lxd/update.go`); the update stands and the daemon waits for the folder to be fixed. The owner accepted this risk (2026-12-11): the check and the move of the folders can only come in the same release, and a release with the check alone first would be a delay for nothing. From lx.53 on the check has already passed on every machine that runs (§7; §10, answer 5).
- Under a service manager a start error that persists and a control address that does not exist yet keep the process waiting up to an hour instead of exiting (§4.9, §4.10); procd and systemd stop the service after 10 quick exits within 10 minutes (§4.11).
- How it reaches users: release lx.53, together with [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) and [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md); no version released before lx.53 has the configurable folders.

## 7. Edge cases

- **`log.output` equal to `daemon.log.file`**: [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §5 already gives the file to the daemon's rotation; with both off the core's lines and the daemon's go to the system log.
- **The core's log directly in `/tmp`** on a router: works (§2.3); if another user made `/tmp/sing-box.log` first, the core's log goes to the daemon's log with the `WARN` naming its owner.
- **A file of the core's log removed between applies**: created again by the daemon on the next apply; between applies the core writes into the removed inode, as today.
- **`core.dir` fixed by the operator** while the daemon runs: the next `/admin/start` or apply starts the core, no restart.
- **A console run as root in a terminal**: the daemon's log is not taken over (`daemon.go:389`), so §4.2 does not apply; the others do.
- **A daemon that does not run as root** with a folder of its own user: trusted. A folder of root: trusted. A folder of a third user: the function is off.
- **`tailscale.dir` not trusted and `tailscale.state_gc: false`**: one `WARN` of §4.3, nothing else changes.
- **Several functions off at once**: one `WARN` and one entry of `path_problems` each.
- **`lxd update` over an untrusted `core.dir`**: the new daemon is up, its core is `fatal` with the reason, `lxd update` rolls back ([129](../129-LXD_UPDATE/SPEC.md), `lxd/update.go:739`); the old binary has no `core.dir` and starts its core. The rollback message carries the `WARN` text, so the operator sees what to fix.

## 8. Tests

`lxd/` and `cmd/sing-box/` with `with_lxd`. The walk of §2.2 takes an `lstat` function, like `ownerLstat` of `lxd/execsafe.go:31`: its table runs on any machine without root. The tests with real owners run as root (`os.Geteuid() == 0`, skipped otherwise); lx-ci runs as an unprivileged user, so they join the `sudo go test` step of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §9.

- **The walk (table, no root)**: root's and the daemon user's folders pass; another user's folder; group-writable and other-writable; sticky above with ours below — passes, sticky as the folder itself — fails, sticky above with another user's below — fails; a link of root followed (macOS `/tmp`), a link of another user refused, a chain of links, 41 links refused; a missing tail created, `EEXIST` re-checked; the `WARN` text of each case.
- **The core's log (root)**: `log.output` in a folder of another user with `core.log → <test file>` — the core's copy has no `output`, the target is untouched after an apply and after a rotation, the core's line appears in the daemon's output; a file directly in a sticky folder: missing — created `0600` by the daemon before the core, a hard link to a root's file and a link put there by another user — refused; a FIFO — refused without blocking; a config without Tailscale endpoints gets the edit too; `active_sha256` unchanged; the folder changed by root after the apply — the next rotation is skipped with the `WARN` once.
- **The daemon's log (root)**: a folder of another user — no file, no redirect, `log_path` empty, `/admin/logs` `404`, the `WARN` on standard error; the folder turning bad after the start — writing goes on into the held descriptor, no rotation, one `WARN`; macOS — the default file of the plist taken over and rotated, `log_path` names it.
- **Tailscale (root)**: an expired directory in a zone of another user — not deleted, deleted on the first pass after the fix; `DELETE` by name and by tag — `503` with the text; `prepareNodeDirs` creates nothing in the zone.
- **Resources (root)**: every route of `admin.go:44-49` — `503` with the text; `confirmReplacedResources`, `revertReplacedResources` touch nothing; the core starts with a rule set already in the folder; after the fix the routes work without a restart.
- **`core.dir` (root)**: the daemon starts, the control channel answers, `/admin/info.path_problems` names the folder, the process did not enter it, nothing was created in it; `apply`, `start`, `rollback` — `503`, nothing staged, no hook ran; the boot leaves the reason in `/admin/status`; the folder fixed — `/admin/start` starts the core, the working directory is `core.dir`.
- **Leases**: a FIFO and a device in `dhcp_lease_files` — skipped without blocking.
- **Windows**: a junction on the way of each folder — the same function off; a regular folder — works; `daemon.log.file` behind a junction — the log goes to the default file with its `WARN`.
- **A non-root daemon**: its own folders pass; a folder `0775` of its own group fails with the `chmod go-w` text.
- **The state directory**: another user's folder, a folder `0777` — the start error of §4.8 with its text; in a terminal the process exits at once.
- **Waiting (§4.9, §4.10)**, time through hooks: the error written once, the start after the fix without a new line, the exit after the limit with code 1, `SIGTERM` during the waiting ends it at once; the address taken (`EADDRINUSE`) — waits and binds once it is free.
- **Service templates (§4.11)**: the procd script has `respawn 600 5 10`, the systemd unit `StartLimitIntervalSec=600` and `StartLimitBurst=10` in `[Unit]`.

## 9. Files

- `lxd/trustdir.go` (new, `+_unix.go`, `_windows.go`): the walk of §2.2, the file check of §2.3, the texts of §3.1; shared with [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.4.
- `lxd/dirs.go`: `PrepareDaemonDirs` checks before creating, records the functions that are off.
- `cmd/sing-box/cmd_lxd_lx.go`: `enterCoreDir` without `Chdir` for a folder that fails.
- `lxd/daemon.go`: `TakeOverLog`, `workDir`, `newResourceStore` not fatal, `bootstrap`.
- `lxd/apply.go`: the gate of §4.6 in `Apply`, `Rollback`, `Start`, an outcome for `503`.
- `lxd/tailscale_path.go`: `coreContent` edits `log.output`; `prepareNodeDirs` gated.
- `lxd/corelog.go`, `lxd/logrotate.go`: §4.1, §4.2.
- `lxd/admin.go`: `503` of the resource routes, `path_problems` in `handleInfo` (`admin.go:393`).
- `lxd/resources.go`, `lxd/resource_replace.go`: the gate of §4.4.
- `lxd/tailscale_gc.go`, `lxd/tailscale_state.go`: the gate of §4.3.
- `lxd/clientinfo.go`: `existingFiles` reads regular files only.
- `.github/workflows/lx-ci.yml`: the root tests of §8 in the `sudo` step of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md).
- `docs-lx/lxd-daemon.md` and `.ru.md`: the rule of §2, the table of §2.5, what each `WARN` means, the waiting and the restart limits.
- `lxd/startwait.go` (new): §4.9; `lxd/daemon.go`: §4.10; `lxd/service_linux.go`, `scripts-lx/openwrt/lxd-openwrt-setup.sh`: §4.11.

## 10. Answers

AI PM answered the questions of the draft on 2026-12-11, each as recommended ([HISTORY](HISTORY.md)):

1. **A console run with umask `002`** (§2.5): the rule stays as the owner gave it for every daemon; a start directory `0775` makes `core.dir` fail, and the `WARN` tells to `chmod go-w`.
2. **The daemon's log on macOS and Windows** (§4.2): a failing `daemon.log.file` falls back to the default log file in the daemon's folder, taken over and rotated.
3. **The reading routes of resources** (§4.4): reading is off too, with upload and deletion.
4. **The state directory** (§4.8): first out of scope; the owner (2026-12-11) moved it into this task: «да сразу в проверке папок делать не плодить задачи». It is the only refusal of the start.
5. **Existing installations** in another user's folder or on a world-writable disk (§2.5, §6): accepted; the `WARN` names the fix, and the rollback of `lxd update` keeps the machine working when `core.dir` fails. An untrusted state directory (§4.8, added later) is not rolled back on the move to lx.53; the owner accepted the risk (§6).
6. **The other refusals of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) for `core.dir`** (§4.6): overlaps stay a refusal of the start; a file in its place, a folder that cannot be created and a failed `Chdir` become "the core does not start".
7. **Deletion on request and node folders in an untrusted zone** (§4.3): `503` to `DELETE` by name or tag; the daemon does not create the nodes' folders there.
8. **One walk shared with [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md)** (§2.2, §9): whichever task is coded first writes the helper, the second uses it.
9. **Start errors that persist** (§4.9): the error once, a check every minute, the exit after an hour (owner, 2026-12-11: «перепроверяет раз в минуту, но через час закрывается»).
10. **The control address** (§4.10): wait for it every 2 s, the exit after an hour (owner: «ждет до часу — потом закрывается»); a port in use the same.
11. **Restart limits** (§4.11): procd `respawn 600 5 10`, systemd `StartLimitIntervalSec=600`, `StartLimitBurst=10` (owner: «если в первые 10 минут не более 10 попыток»); launchd and the SCM unchanged.
