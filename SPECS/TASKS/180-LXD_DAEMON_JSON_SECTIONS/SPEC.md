# SPEC: 180 — LXD_DAEMON_JSON_SECTIONS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — `daemon.json` grouped by sections, the core's own working directory, the daemon's directories set in `daemon.json`, the core's log file bounded, the old `daemon.json` converted by the daemon itself |
| Status | I (implemented) — owner's decisions 2026-12-10 ([HISTORY](HISTORY.md)); unit tests on macOS, cross-built for Linux and Windows; not run on a router or under the Windows service. Released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2` |
| Branch | `lx` |
| Build tag | `with_lxd`; package `lxd/`, `cmd/sing-box/cmd_lxd_lx.go` |
| Source | Router lex, 2026-12-10: the core under procd took a relative `tailscale` from `/` and the Tailscale sign-in broke; the fix "the daemon works from `state_dir`" mixed the core's files with the daemon's own |
| Related | [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (Tailscale zone, cleanup: the zone becomes `tailscale.dir`, explicit paths are kept), [063](../063-LXD_RESOURCE_STORE/SPEC.md) (resources directory), [135](../135-LXD_HOOKS/SPEC.md) (hooks) |

## Contents

- [1. Problem](#1-problem)
- [2. The new `daemon.json`](#2-the-new-daemonjson)
- [3. Directories](#3-directories)
- [4. The working directory of the process](#4-the-working-directory-of-the-process)
- [5. The core's log file](#5-the-cores-log-file)
- [6. Tailscale](#6-tailscale)
- [7. Migration of `daemon.json`](#7-migration-of-daemonjson)
- [8. Edge cases](#8-edge-cases)
- [9. Tests](#9-tests)
- [10. Rejected options](#10-rejected-options)

## 1. Problem

- `daemon.json` is a flat list of keys of different owners: the control channel, the daemon's log, Tailscale cleanup, the client directory. A new key has no obvious place, and a reader cannot tell what a key belongs to.
- The core resolves a relative path of its config (`cache_file` with its default `cache.db`, `log.output`, a local rule set, a Tailscale `state_directory`) against the process's working directory. Under procd, systemd and launchd that directory is `/`; the core writes into the root of the disk.
- Making the daemon work from `state_dir` fixes the root but puts the core's files next to `daemon.json`, the keys and the trusted clients.
- The directories of resources and of Tailscale state are fixed under `state_dir`. On a router with a small flash the operator cannot move them to another disk.
- When the core's config writes its log into a file, the file grows without a limit.

## 2. The new `daemon.json`

```json
{
  "api": {
    "listen": {"address": ["192.168.1.1", "127.0.0.1"], "port": 19091},
    "tls": true,
    "secret": "…"
  },
  "daemon": {
    "log": {"file": "/tmp/lxd.log", "max_size_mb": 1, "max_backups": 1, "max_age_hours": 24}
  },
  "core": {
    "dir": "core",
    "log": {"max_size_mb": 3, "max_backups": 1, "max_age_hours": 24}
  },
  "resources": {"dir": "resources"},
  "tailscale": {
    "dir": "tailscale",
    "taildrop_dir": "/tmp/sing-box-lxd/taildrop",
    "state_gc": true,
    "state_retention_days": 7,
    "taildrop_retention_days": 7
  },
  "clients": {"dhcp_lease_files": ["/tmp/dhcp.leases"]},
  "commands": {"update": "/usr/bin/sing-box lxd update"},
  "hooks": {"enabled": false, "timeout_seconds": 15, "unsafe_skip_owner_check": false}
}
```

A section is named after the owner of its settings. Every key is optional; a missing key or section takes its default.

| Key | Meaning | Default | Old key |
|---|---|---|---|
| `api.listen` | control channel address: `"host:port"` or `{"address": [...], "port": N}` | `127.0.0.1:9091` without the file; `--service=install` picks a free port | `listen` |
| `api.tls` | mTLS control channel with enrollment | `false` | `tls` |
| `api.secret` | Bearer secret of the operator routes | none; `--service=install` generates it | `secret` |
| `daemon.log.file` | the daemon's own log | `<parent of state_dir>/lxd.log`, Windows `<ProgramData>\sing-box-lxd\logs\lxd.log` | `log_file` |
| `daemon.log.max_size_mb` | rotation by size, MB | `1` | `log_max_size_mb` |
| `daemon.log.max_backups` | rotated copies kept | `1` | `log_max_backups` |
| `daemon.log.max_age_hours` | rotation by age, hours | `24` | `log_max_age_hours` |
| `core.dir` | the core's working directory (§3) | `core` | — |
| `core.log.max_size_mb` | the bound of the core's log file (§5), MB | `3` | — |
| `core.log.max_backups` | rotated copies of the core's log file | `1` | — |
| `core.log.max_age_hours` | rotation by age of the core's log file, hours | `24` | — |
| `resources.dir` | the resources directory ([063](../063-LXD_RESOURCE_STORE/SPEC.md)) | `resources` | — |
| `tailscale.dir` | the Tailscale zone ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §2) | `tailscale` | — |
| `tailscale.taildrop_dir` | received Taildrop files, one folder per node (§6) | `<temp>/sing-box-lxd/taildrop` (§3.1) | — |
| `tailscale.state_gc` | automatic cleanup of unused state directories (§6) | `true` | — |
| `tailscale.state_retention_days` | retention of an unused state directory, days of daemon running time | `7` | `tailscale_state_retention_days` |
| `tailscale.taildrop_retention_days` | retention of a received Taildrop file | `7` | `taildrop_retention_days` |
| `clients.dhcp_lease_files` | where the client directory looks for DHCP leases | the platform list | `dhcp_lease_files` |
| `commands` | named root commands ([128](../128-LXD_COMMANDS/SPEC.md)) | none | `commands` (same place) |
| `hooks` | lifecycle scripts ([135](../135-LXD_HOOKS/SPEC.md)) | off | `hooks` (same place) |

- The value rules of the old keys stay: `0` or no key for a limit or a retention means the default, a negative retention refuses the start, `listen` keeps both forms, `commands` and `hooks` are checked as before.
- A relative `daemon.log.file` is taken from `state_dir`, like the directories (§3.1). The old `log_file` was taken from the directory the daemon was started in; the migration makes it absolute (§7.2). A `daemon.log.file` in a folder another user can write, or one that is not a regular file, is not written: [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.2.
- `commands` and `hooks` keep their keys and their place: a file that has only them is already in the new form.

## 3. Directories

### 3.1 Paths

| Directory | Key | Default | Holds |
|---|---|---|---|
| `<state_dir>` | `--state-dir` | as today | `daemon.json`, last-good, keys, trusted clients, records of cleanup, `hooks/` |
| `<core_dir>` | `core.dir` | `<state_dir>/core` | whatever the core's config writes by a relative path: `cache.db`, a log file, a local rule set |
| `<resources_dir>` | `resources.dir` | `<state_dir>/resources` | resources uploaded by the client |
| `<tailscale_dir>` | `tailscale.dir` | `<state_dir>/tailscale` | the Tailscale zone: one directory per node |
| `<taildrop_dir>` | `tailscale.taildrop_dir` | `<temp>/sing-box-lxd/taildrop` | received Taildrop files: one folder per node |

`<temp>` is the system temporary directory of the daemon's process (Go `os.TempDir()`):

| System | `<temp>` |
|---|---|
| OpenWrt, Linux (procd, systemd, console) | `$TMPDIR`, otherwise `/tmp` |
| macOS, system service (LaunchDaemon) | `/tmp` (no `TMPDIR` under launchd) |
| macOS, user service (`install-user`) | the user's `$TMPDIR`, `/var/folders/…/T` |
| Windows service (SYSTEM) | `C:\Windows\SystemTemp` (`GetTempPath2W`, readable only by SYSTEM); without that call (Windows 7, older Windows 10) — `C:\Windows\Temp` |

- An absolute path is taken as is. A relative path is taken from `<state_dir>`, never from the directory the daemon was started in. Environment variables are not expanded.
- `GET /admin/info` serves `core_dir`, `resources_dir`, `tailscale_dir`, `taildrop_dir` next to `state_dir`, absolute, after the start checks.
- A change takes effect after the daemon restarts.

### 3.2 Start checks

At start, after `daemon.json` is read and before the control listener comes up:

1. The four paths are made absolute (§3.1) and cleaned.
2. The checks below run on the cleaned paths; on macOS and Windows case is ignored, as in [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.2. Symlinks are not resolved; [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.4 changes this: the checks run on resolved paths.
3. A missing directory is created with its parents; the daemon sets `0700` on every directory it creates (§7.4); the Taildrop folders get the owners and modes of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §3. A path that exists and is not a directory, or that cannot be created, refuses the start; for `taildrop_dir` it turns Taildrop off instead ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.1).
4. The process enters `<core_dir>` (§4). Failure does not refuse the start: the core does not start, the daemon and its control channel work and name the cause, the next start of the core enters the folder ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.6).
5. `<taildrop_dir>` is checked: the directory itself and, for the default, every component the daemon creates under `<temp>` (`sing-box-lxd`, `taildrop`) must be a directory, not a symlink (on Windows, not a reparse point), and on unix owned by the daemon's user; on Windows a component under `<temp>` must belong to the daemon's account, SYSTEM, Administrators or TrustedInstaller. `/tmp` is writable by every user, and a directory planted there must not receive root's files. [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.2 replaces the owner part for a daemon that runs as root on unix: every directory down to `taildrop_dir` must be root's and writable only by root (a root's sticky directory above is allowed), and an existing `taildrop_dir` must have the group of `tailscale.taildrop_owner`. A failed check does not refuse the start, and no other folder takes its place: Taildrop is off on every node without its own `taildrop_directory`. The daemon writes `disable_taildrop: true` ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) into the core's copy of the config; the node and the rest of the core work, the node neither receives nor sends files, and the core does not touch the folder ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.2, §5.4). Taildrop comes back on the next start once the folder passes. One line names the cause:
   - `WARN lxd: tailscale.taildrop_dir: /tmp/sing-box-lxd is a symlink to /home/alice/x; Taildrop is off on the nodes without taildrop_directory. Remove /tmp/sing-box-lxd or set tailscale.taildrop_dir in daemon.json`
   - `WARN lxd: tailscale.taildrop_dir /tmp/sing-box-lxd/taildrop: /tmp/sing-box-lxd belongs to uid 501 (alice) again after it was moved aside; Taildrop is off on the nodes without taildrop_directory. Find who creates /tmp/sing-box-lxd` (the text of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.2)
   - `WARN lxd: tailscale.taildrop_dir: /tmp/sing-box-lxd is not a directory; Taildrop is off on the nodes without taildrop_directory. Remove it or set tailscale.taildrop_dir in daemon.json`

   The same applies to a `tailscale.taildrop_dir` the operator set. `/admin/info` serves the directory actually used.

| Check | Refusal (the start fails, the text goes to the daemon's log and stderr) |
|---|---|
| a directory equals `<state_dir>` or contains it | `lxd: daemon.json: core.dir <path> must not be the state directory or contain it` |
| two of the four are equal or one lies inside another | `lxd: daemon.json: core.dir <path> and tailscale.dir <path> must not be the same directory or lie inside each other` |
| a directory lies inside `<state_dir>/hooks` | `lxd: daemon.json: resources.dir <path> must not lie inside <state_dir>/hooks` |
| a directory cannot be created | `lxd: create core.dir <path>: <cause>` |
| a path exists and is not a directory | `lxd: core.dir <path> is not a directory` |
| the process cannot enter `<core_dir>` | not a refusal: the core does not start ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.6) |

The key name in the text is the one that failed. `tailscale.taildrop_dir` is the exception: a check of this table that fails on it, alone or in a pair with another directory, does not refuse the start; Taildrop is off on the nodes without their own `taildrop_directory`, with a `WARN` of the same text ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.1). The daemon and the VPN never stop because of Taildrop. Lying inside `<state_dir>` is allowed: three of the defaults do. The reasons: Tailscale cleanup deletes subdirectories of `<tailscale_dir>`, the resource store owns its whole directory, and the hooks directory is root-gated.

[183](../183-LXD_FOREIGN_DIRS/SPEC.md) changes this for a folder another user can write (§2 there): `core.dir`, `resources.dir` and `tailscale.dir` in such a folder do not refuse the start and get nothing created in them; only the function of that directory is off, with a `WARN`. For `core.dir` the process does not enter it (step 4) and the core does not start while the control channel works ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.6). For `core.dir` the rows "cannot be created", "is not a directory" and "cannot enter" become the same "the core does not start" ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.6); the overlaps stay refusals of the start.

### 3.3 Changing a directory on a working machine

Nothing is moved by the daemon.

- `tailscale.dir`: the state of the nodes stays in the old directory; the nodes sign in again. If the default directory `<state_dir>/tailscale` holds node directories and another one is configured, the start writes one line: `WARN lxd: <state_dir>/tailscale holds Tailscale state of <n> nodes, tailscale.dir is <path>; the state is not moved`. Cleanup does not look at the old directory.
- `resources.dir`: the old directory stays; the resources list is empty, and the client uploads its rule sets again. Configs that name the old path keep it.
- `core.dir`: the old `cache.db` stays; once, the selection in groups and the rule-set cache are reset.

## 4. The working directory of the process

The process works from `<core_dir>` on every system and in every mode: console, procd, systemd, launchd, the Windows service.

- The daemon itself opens nothing by a relative path: its own paths come from the absolute `<state_dir>` and from `daemon.json`; `--state-dir`, `-c` and the log are made absolute against the start directory before the process leaves it.
- Named commands and hooks run from `/` (they set it themselves); they exist only on unix. On Windows they are not run at all, nothing to set.
- The Tailscale path rules ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.2) take a relative path of the config from `<core_dir>`, the way the core takes it.
- The daemon neither checks nor changes the other paths of the core's config (`cache_file.path`, `log.output`, rule sets, certificates): an absolute path goes where the user pointed, a relative one lands in `<core_dir>`. The daemon adds no `log.output`: without it the core's lines go to the daemon's log. [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.1 changes this for `log.output`: a file in a folder another user can write is removed from the core's copy, and the core's lines go to the daemon's log.

## 5. The core's log file

If the active config sets `log.output` to a file (not empty, `stderr`, `stdout`), the daemon bounds that file by `core.log` with the copy-and-truncate rotation it already uses for its own log on Windows ([103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.12):

- the path is the core's: `log.output` of the copy of the config the core receives, a relative one from `<core_dir>`; `daemon.json` sets only the limits;
- the core opens the file with `O_APPEND` (`log/observable.go`), so after the truncate it writes at the new end; lines written between the copy and the truncate may be lost, as for the daemon's own log;
- by size: when the file exceeds `max_size_mb`; by age: every `max_age_hours` from the daemon's start; copies `<file>.1` … `<file>.<max_backups>`;
- the daemon holds no descriptor of the file between rotations and rotates only while the core is running with this config; the path follows the config on every apply;
- the file is rotated only if it is a regular file (`Lstat`, not a symlink, not a device or a pipe); otherwise one line per apply: `WARN lxd: core log <path> is not a regular file; not rotated`;
- [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.1 replaces the check above: the folder and the file pass its rule before the core gets the config and before every rotation; a file that fails is not given to the core at all, and the rotation opens the file once without following a link and truncates it by its descriptor;
- if the path is the daemon's own log, the daemon's rotation owns it and the core limits are not applied: `WARN lxd: core log <path> is the daemon's log; rotated by daemon.log`.

The default 3 MB / 1 copy / 24 h applies to existing configs too: a log file that used to grow without a limit is now rotated.

## 6. Tailscale

The rules of [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) with the zone `<tailscale_dir>`:

| In the config | The core gets | Log |
|---|---|---|
| `state_directory` not set | `<tailscale_dir>/<name from the tag>` | — |
| `state_directory` = `<tailscale_dir>/<one segment>` | as is | — |
| `state_directory` = any other path: outside the zone, the zone itself, deeper than one segment | as is | `WARN` |
| `taildrop_directory` not set | `<taildrop_dir>/<node name>` | — |
| `taildrop_directory` inside `<taildrop_dir>` or strictly inside the node's state directory | as is | — |
| `taildrop_directory` = the node's state directory itself or a path containing it, or a path among the daemon's directories ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.3) | rejected (`422`) | — |
| `taildrop_directory` = any other path | as is | `WARN` |

- **The node name** in `<taildrop_dir>` is always the name from the tag (`<cleaned tag>-<hash>`, [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.3), whatever `state_directory` is set to. Example: `state_directory` `…/tailscale/Tailscale_LexNet`, no `taildrop_directory` → `<taildrop_dir>/TailscaleLexNet-<hash>`. Cleanup of the node's Taildrop folder uses the same name.
- Two endpoints with the same resulting Taildrop folder — the config is rejected (`422`), as for state directories.
- **A Taildrop folder that cannot be used** (a connection's folder that fails [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.2, or every node without `taildrop_directory` when `taildrop_dir` failed at start): no other folder; the daemon writes `disable_taildrop: true` for that node into the core's copy of the config, with a `WARN` ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.2).
- **A node with `disable_taildrop: true` set by the user** gets no check of its Taildrop folder: none of the rows above, no comparison with other endpoints, no `WARN`.

- The warning texts, one line per endpoint and key:
  - `WARN lxd: tailscale "<tag>": state_directory <path> is outside <tailscale_dir>; kept as set`
  - `WARN lxd: tailscale "<tag>": taildrop_directory <path> is outside <taildrop_dir> and <node directory>; kept as set`
- They are written on the check before an apply, on an apply, on a rollback and on the daemon's start with last-good; the busyness checks, the hourly pass and the listing do not write them.
- Two endpoints with the same resulting state directory — the config is rejected (`422`), as before.
- **Retention of received files** (`tailscale.taildrop_retention_days`) looks only into `<taildrop_dir>`: a node's inbox there is retained, an inbox set elsewhere is not touched.
- **Cleanup of a state directory** ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) G3, deletion on request) also deletes the node's folder `<taildrop_dir>/<node name>`.
- `tailscale.state_gc: false` turns off only the automatic deletion of directories ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) ALGORITHM G3). The counter, the records, `touch`, deletion on the client's request and the Taildrop retention work as before.

## 7. Migration of `daemon.json`

### 7.1 When

The daemon converts the file in memory at every start (`sing-box lxd` without `--service`), right after it is read, and runs with the converted settings. It writes the converted file to disk only after its core has started for the first time in this run (status `started`). Until then the old file stays on disk: if `lxd update` ([129](../129-LXD_UPDATE/SPEC.md)) rolls back to the old binary because the new core did not come up, the old binary reads its own file. This holds for the very first update to this version, which the old updater carries out. A core that failed to start (`fatal`) — the file is not written; the next start converts in memory again. A core that is not to start (no last-good, stopped by the operator) — the file is written after one minute of the daemon's running time, unless the core failed by then.

From this version on, `lxd update` also keeps the file itself: before restarting the service it copies `daemon.json` to `daemon.json.update` (`0600`), on a rollback puts the copy back before the old binary starts, and removes it when the update stands. Both mechanisms work together: the copy covers the updates done by this updater, the write after `started` covers the first update, done by the old one. The commands that only read the file (`client add/list/remove`, the status probe of `lxd update`) understand both forms and do not write it. `--service=install` writes only the new form; on an existing old file it converts it by the same rules.

### 7.2 Rules

| Case | Action |
|---|---|
| The file has none of the old keys of §2 | Nothing written |
| The file has old keys | Each goes to its place in the sections; a relative `log_file` becomes absolute against the start directory. When the core has started: the previous file is kept as `daemon.json.bak` (`0600`, replaced if it exists), the new file is written atomically (`0600`); one line `INFO lxd: daemon.json converted to sections (listen → api.listen, log_file → daemon.log.file, …); the previous file is daemon.json.bak` |
| A key is set both the old way and in its section | The section wins; per dropped key: `WARN lxd: daemon.json: <old key> dropped, <new key> is set` |
| The new file or the `.bak` cannot be written | The daemon goes on with the converted settings: `WARN lxd: daemon.json: converted in memory only: <cause>`; no refusal; the next start tries again |
| Keys unknown to the daemon | Kept with their values at the top level of the rewritten file |

- Old keys keep being read for the conversion; their removal is a later task, not before two releases.
- Running an old daemon by hand after a successful update, on the converted file, is not supported (owner's decision): the old binary does not know the sections.

### 7.3 The `.bak` file

`daemon.json.bak` holds the secret and has the mode of `daemon.json`. It is a copy for the operator; the daemon never reads it.

### 7.4 Permissions of what the daemon creates

Everything the daemon creates gets the least rights and no execution, set explicitly, not left to the umask: directories `0700` (`core.dir`, `resources.dir`, `tailscale.dir`, `taildrop_dir` and its parts, the nodes' directories), files `0600` (`daemon.json`, `daemon.json.bak`, the rotated copies of both logs), no `x` bit on any file. The one exception is the hooks: `<state_dir>/hooks` and the stubs in it are `0755`, because the admin edits the stub in place and the daemon runs the file directly ([135](../135-LXD_HOOKS/SPEC.md) §2.1); only root writes them. From [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §3 on, the Taildrop folders stay root's with the group of `tailscale.taildrop_owner` and `0750`, and the received files belong to `tailscale.taildrop_owner` with `0600`. On Windows the files and directories get the ACL of the daemon's other files: the protected data directory of [103](../103-LXD_WINDOWS_SERVICE/SPEC.md), inherited from `<ProgramData>\sing-box-lxd`; `<taildrop_dir>` under `C:\Windows\SystemTemp` inherits that directory's SYSTEM-only ACL.

## 8. Edge cases

- **Windows, the first start after the update**: the core used to work from `<state_dir>`; `cache.db` stays there, the core starts a new one in `<core_dir>`. The selection in groups and the rule-set cache are reset once.
- **Unix, the first start**: `cache.db`, `Taildrop`, `tailscale` left in `/` by older versions are not moved or deleted.
- **A relative `state_directory` like `tailscale/<name>`**: it is taken from `<core_dir>`, lands outside the zone, is kept with a `WARN`; the node's state is in a new place, the node signs in again.
- **An explicit `state_directory` outside the zone** that versions lx.51–lx.52 replaced with `<tailscale_dir>/<name from the tag>`: the core gets the path from the config again; the node signs in again unless its old directory still has the state.
- **`daemon.log.file` relative**: taken from `<state_dir>`.
- **`core.dir` on tmpfs**: `cache.db` is lost on every reboot; that is the operator's choice.
- **The core's log file on tmpfs** and `daemon.log.file` the same file: §5, the daemon's limits win.
- **The core stopped by the operator**: the core's log file is not rotated; directories are still created and checked.
- **Taildrop in the temporary directory**: received files that nobody downloaded are lost on reboot; macOS also cleans `/tmp` on its own. A file the client has downloaded is already with the user.
- **Files received before the update** stay in `<node directory>/taildrop`; retention no longer looks there, they go away with the node's directory.
- **Taildrop on a user service on macOS**: the folder is in the user's `$TMPDIR`, not in `/tmp`.
- **An empty `"dir": ""` or `"taildrop_dir": ""`**: the default.

## 9. Tests

`lxd/` and `cmd/sing-box/` with `with_lxd`; Linux, macOS, Windows in lx-ci.

- **Reading**: the new form, the old form, both at once (the section wins, a `WARN` per key), `listen` in both forms inside `api`, defaults for missing keys and sections, negative retentions refused.
- **Migration**: nothing is written before the core has started, a core that never starts leaves the old file; after `started` the rewritten file has only sections; the `.bak` equals the previous file and has `0600`; unknown keys are kept; a relative `log_file` became absolute; a file in the new form is not touched (same bytes, same mtime); a read-only directory — the start goes on with a `WARN`.
- **Directories**: defaults, `<temp>` per system; `taildrop_dir` is a symlink, a file or owned by another user — Taildrop off (`disable_taildrop: true` on the nodes without `taildrop_directory`) with its `WARN`, for the default and for an operator's path; absolute and relative paths; a missing directory is created; a file in the place of a directory, `core.dir` = `<state_dir>`, `tailscale.dir` containing `<state_dir>`, `resources.dir` inside `tailscale.dir`, equal paths, `resources.dir` inside `hooks` — each refused with its text; case on macOS and Windows.
- **Working directory**: after the start it is `<core_dir>`; a relative `cache.db` lands there; `--state-dir`, `-c`, the log keep their paths from the start directory.
- **`/admin/info`**: the four new fields, absolute.
- **Permissions** (unix, umask `000` in the test): every directory the daemon creates is `0700`, every file `0600`, no `x` bit.
- **Tailscale**: the table of §6 row by row, the node name for each kind of `state_directory`, two endpoints with one Taildrop folder — `422`, the warning texts, no warning in the busyness check; retention only in `<taildrop_dir>`; cleanup of a state directory removes its Taildrop folder; `state_gc: false` deletes no directory and still deletes an expired Taildrop file.
- **Core log**: a file over the size bound is copied and truncated, the core keeps writing at the new end; a symlink and a FIFO are not touched; the daemon's own log is not rotated twice; Windows — the truncate of a file the core holds.

## 10. Rejected options

- **The core inside `<state_dir>`**: the core's files mixed with the daemon's own (keys, trusted clients).
- **Flat keys with prefixes (`core_dir`, `tailscale_dir`)**: the list grows and the owner of a key is still not visible.
- **The daemon replacing explicit Tailscale paths outside the zone**: an explicit path is the user's decision; the daemon warns instead.
- **Keeping old daemons working on a converted file**: the users of lxd move forward with the core.
