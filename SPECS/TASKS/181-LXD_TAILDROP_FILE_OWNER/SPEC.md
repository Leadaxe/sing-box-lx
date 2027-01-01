# SPEC: 181 — LXD_TAILDROP_FILE_OWNER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · [SECURITY](../../FEATURES/022-SECURITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — files received over Taildrop under the daemon belong to an unprivileged owner; the Taildrop folders stay root's and only root writes them |
| Status | I (implemented) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2` — owner's decisions 2026-12-10, model of 2026-12-11 ([HISTORY](HISTORY.md)); unit tests on macOS, the root tests in lx-ci, cross-built for Linux and Windows; not run on a router ([report](IMPLEMENTATION_REPORT.md)) |
| Branch | `lx`, `lx-1.15`. On 1.15 the Taildrop receiver is in `sing-tailscale`, and the hook reaches it through `InboxOptions.OnCreate`, a field of our fork; on 1.14 the receiver is sing-box's own `protocol/tailscale/taildrop.go`. §5 describes 1.15 and names the difference |
| Build tag | `with_lxd` (the daemon); `common/lxtaildrop` (the hook, no tag); one `// lx:` line in `protocol/tailscale/taildrop.go` and the insertions of `disable_taildrop` of [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) (`with_tailscale`) |
| Release | lx.53, together with [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) |
| Related | [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (`tailscale.taildrop_dir`, the start checks, §6 paths), [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (the Taildrop term, cleanup of node folders), [135](../135-LXD_HOOKS/SPEC.md) (the hooks' owner gate), [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) §4 (the sender of a file), `disable_taildrop` |

## Contents

- [1. Threat](#1-threat)
- [2. `tailscale.taildrop_owner`](#2-tailscaletaildrop_owner)
- [3. Owners and modes](#3-owners-and-modes)
- [4. Where Taildrop may lie](#4-where-taildrop-may-lie)
- [5. How files get their owner](#5-how-files-get-their-owner)
- [6. A daemon that does not run as root, Windows](#6-a-daemon-that-does-not-run-as-root-windows)
- [7. What changes against upstream](#7-what-changes-against-upstream)
- [8. Edge cases](#8-edge-cases)
- [9. Tests](#9-tests)
- [10. Files](#10-files)
- [11. Owner's answers](#11-owners-answers)

## 1. Threat

The daemon runs as root, and the core runs inside it. A peer of the tailnet sends a file over Taildrop; the core writes it, and without this task the file belongs to root. A root-owned file that no one else can write passes every check of the form "owned by root and not writable by others", the hooks' gate of [135](../135-LXD_HOOKS/SPEC.md) among them. If any path ever lets a file from a Taildrop folder be included, sourced or run, the sender's bytes run with root's trust. The `x` bit protects nothing: `sh file` runs a file without it.

The second half of the threat is the place. The sender chooses the file name, dot files included (`.profile`, `.bashrc`). If a Taildrop folder is a directory that something reads as configuration (`/root`, `/etc/profile.d`), the name alone makes the file active.

The goal:
- a received file never belongs to root: it belongs to `taildrop_owner`, mode `0600`;
- the Taildrop folders belong to root and only root writes them, so no one else can put a link, a hard link or a FIFO into them, and the core opening entries there by name stays safe;
- received files never land among the daemon's own files, the core's binary or a directory not made for Taildrop.

## 2. `tailscale.taildrop_owner`

A new key in `daemon.json` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §2):

| Value | Meaning |
|---|---|
| absent | `nobody`, its primary group |
| `"user"` | that user, its primary group |
| `"user:group"` | that user and that group |

- A name or a number is accepted for either part. A number is taken as is, without a lookup (a build with `CGO_ENABLED=0` on macOS sees only `/etc/passwd`, not the directory service); a name is looked up.
- A value set explicitly and unusable — `root` or uid `0`, a user name not found, a group name not found, group `0` — turns Taildrop off on every node of the daemon: `disable_taildrop: true` in the core's copy of the config (§4.2, §5.4), one `WARN` with the cause at start; the daemon, the nodes and the rest of the core work. There is no replacement by `nobody`: the operator asked for a particular owner, and files must not silently go to another one.
  - `WARN lxd: tailscale.taildrop_owner "root": received files must not belong to root; Taildrop is off on all nodes`
  - `WARN lxd: tailscale.taildrop_owner "alice": no such user; Taildrop is off on all nodes`
  - `WARN lxd: tailscale.taildrop_owner "alice:media": no such group; Taildrop is off on all nodes`
  - `WARN lxd: tailscale.taildrop_owner "alice:0": the group must not be root's; Taildrop is off on all nodes`
- Taildrop comes back on the next start once the value is fixed. Until then `/admin/info.path_problems` has the entry `tailscale.taildrop_owner` (path — the value, `off` — `Taildrop is off on all nodes`, the problem ending in `; fix it and restart the service`), as does `tailscale.taildrop_dir` for a folder that turned Taildrop off (§4.2); both stay until the service restarts ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §3.2).
- The group is not given and the user's primary group is `0` → the group of `nobody` (`65534` when there is no `nobody`); Taildrop works.
- The key is not set and there is no user `nobody` on the system (minimal images): uid and gid `65534` without a lookup, with a `WARN`; Taildrop works.
- macOS: `nobody` as well (uid `-2`, group `nobody`).
- **The group** of `taildrop_owner` (the given one or the primary one) is the group of the Taildrop folders (§3): it lets the owner list the folders and read the files.
- A daemon that does not run as root, and Windows: §6.

## 3. Owners and modes

| Object | Owner | Group | Mode |
|---|---|---|---|
| `<temp>/sing-box-lxd`, the daemon's folder above the default `taildrop_dir` | root | the group of `taildrop_owner` | `0750` |
| `taildrop_dir` the daemon created | root | the group of `taildrop_owner` | `0750` |
| a node's folder `<taildrop_dir>/<node name>`, the old default `<tailscale_dir>/<node>/taildrop` | root | the group of `taildrop_owner` | `0750` |
| a connection's explicit folder the daemon created | root | the group of `taildrop_owner` | `0750` |
| received files and partial files (`*.partial`) | `taildrop_owner` | the group of `taildrop_owner` | `0600` |

- Only root writes a Taildrop folder: no `w` for group and others. The owner of the files lists the folder and reads its files through the group, but cannot create, rename or delete an entry in it.
- The daemon sets owner, group and mode of the folders of this table on every start (§5.2), so a changed `taildrop_owner` changes the group of the folders on the next start.
- A folder that existed before and is not the daemon's (an operator's `taildrop_dir`, a connection's explicit folder) keeps its mode and group; §4.2 decides whether it is used.
- Deletion markers (`*.deleted`) are created by the core on Windows only, where the key has no effect (§6).

## 4. Where Taildrop may lie

### 4.1 `taildrop_dir` and the daemon's directories

`taildrop_dir` may lie inside `<state_dir>`. It must not:

- be equal to or contain: `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the directory of the running `sing-box` executable;
- lie inside: `<state_dir>/hooks`, `resources.dir`, `tailscale.dir`, `core.dir` (the last is already refused by [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2: two of the four directories nested).

A violation does not refuse the start: there is no folder, so Taildrop is off on every node without its own `taildrop_directory` (`disable_taildrop: true` in the core's copy of the config, §4.2), and one `WARN` at start names the cause: `WARN lxd: tailscale.taildrop_dir <path> must not contain <key> <path>: received files would land among the daemon's own; Taildrop is off on the nodes without taildrop_directory` / `… must not lie inside <key> <path>: …`. The same holds for the checks of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 that fail on `taildrop_dir`. The daemon and the VPN never stop because of Taildrop; a connection's folder keeps its `422` (§4.3): the launcher sees it on the apply. The key name in the text is the one that met the violation; the directory of the executable is named `the directory of sing-box`.

### 4.2 The folder and the folders above

A Taildrop folder — `taildrop_dir` or a connection's explicit folder — is used when, after links are resolved (§4.4):

1. **Every directory from `/` down to the folder itself** is a real directory (`Lstat`), belongs to root and has no `w` for group and others. A root's directory with the sticky bit and `w` for others (`/tmp`, `1777`) is allowed above the folder when the next component below it belongs to root: others create entries in a sticky directory but cannot remove or replace root's.
2. **An existing folder** has the shape the daemon gives its own: owner root, group the group of `taildrop_owner`, no `w` for group and others. A missing folder is created by the daemon in that shape (§3). So `/etc` (`root:root 0755`) and `/root` (`root:root 0700`) are refused although only root writes them: a received `.profile` would land where something reads it. An operator who wants an existing folder runs `chgrp <group> <folder>` and `chmod 0750 <folder>`.
3. **The overlaps** of §4.1 (for `taildrop_dir`) or §4.3 (for a connection's folder).

The daemon checks `taildrop_dir` at start, a connection's folder on the check before an apply, the apply, a rollback and a start with last-good. A folder that fails is not used, and no other folder takes its place: Taildrop is off. The daemon writes `disable_taildrop: true` ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) into the core's copy of the config:

- for every node without its own `taildrop_directory` when `taildrop_dir` failed;
- for the node whose `taildrop_directory` failed.

The same holds when the daemon cannot make a folder or give it its owner: `mkdir` or `fchown` fails, or the file system keeps no owners (§8). The daemon starts, the config applies, the node and the rest of the core work; the node neither receives nor sends files, and the core does not touch its folder (§5.4). Taildrop comes back by itself once the folder passes: for `taildrop_dir` on the next start of the daemon, for a connection's folder on the next apply.

A node with `disable_taildrop: true` set by the user gets no check at all: its folder is not resolved, created, checked or compared, §4.3 included, and no `WARN` is written for it.

At start one `WARN` names `taildrop_dir`, what is wrong with it and what to do; on every apply each node that gets Taildrop off has one `WARN` with its tag:

- `WARN lxd: tailscale.taildrop_dir /srv/x/taildrop: /srv/x belongs to uid 1000 (alice), mode 0755; every directory down to the Taildrop folder must be root's and writable only by root. Taildrop is off on the nodes without taildrop_directory. Give /srv/x to root (chown root /srv/x) or set another tailscale.taildrop_dir`
- `WARN lxd: tailscale "<tag>": Taildrop is off (no receiving, no sending): tailscale.taildrop_dir /srv/x/taildrop cannot be used, see the start of the daemon`
- `WARN lxd: tailscale "<tag>": taildrop_directory /etc: group root, mode 0755; an existing Taildrop folder must have the group of taildrop_owner (nogroup) and no write for group and others. Taildrop is off on this node (no receiving, no sending). Run chgrp nogroup /etc and chmod 0750 /etc only if the folder is made for Taildrop; otherwise set another taildrop_directory`
- `WARN lxd: tailscale.taildrop_dir /tmp/sing-box-lxd/taildrop: /tmp/sing-box-lxd belongs to uid 501 (alice) again after it was moved aside; Taildrop is off on the nodes without taildrop_directory. Find who creates /tmp/sing-box-lxd`

**`<temp>/sing-box-lxd` taken before the daemon.** `<temp>` is `/tmp`, sticky and writable by everyone, so another user can create `/tmp/sing-box-lxd` first. The rule covers every folder of the daemon's own layout whose parent is sticky (by default only `<temp>/sing-box-lxd`); an operator's folder is judged by the rules above.

1. The daemon makes the folder with `Mkdir`. On `EEXIST` it opens the existing entry with `O_NOFOLLOW|O_DIRECTORY` and checks it by `fstat`: owner root, no `w` for group and others. A link or a file in its place fails the open.
2. A foreign entry gets one attempt: the daemon renames it aside to `<name>.foreign-<unix time>` in the same parent (`renameat` is atomic; without replacing an existing entry: `RENAME_NOREPLACE` on Linux, `RENAME_EXCL` on macOS), then repeats step 1. Nothing is deleted, nothing inside the foreign entry is touched, there is no recursion. `WARN lxd: /tmp/sing-box-lxd belonged to uid 501 (alice); moved to /tmp/sing-box-lxd.foreign-1765430000 and created anew`.
3. When the rename fails or the new entry is foreign again (the other user was faster once more) — the fourth `WARN` above, with the uid of the one who took it, and Taildrop off.

The daemon starts in every case: refusing the start would let any local user turn off the VPN with one `mkdir`; at worst Taildrop is off. The entry is not deleted instead of renamed: root would remove a foreign tree recursively, which is a risk of its own, and the race is the same. A folder root created in a sticky `/tmp` cannot be removed or replaced by anyone else.

This replaces the check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 for a daemon that runs as root on unix. A failed check ends the same way under both: Taildrop off (§6).

### 4.3 A connection's folder

The paths of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6 with these changes:

| `taildrop_directory` in the config | Result |
|---|---|
| not set | `<taildrop_dir>/<node name>` |
| inside `<taildrop_dir>`, or strictly inside the node's own state directory (`…/tailscale/<node>/taildrop`) | as is, §4.2 |
| equal to the node's state directory or containing it | `422` |
| equal to or containing `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the directory of `sing-box` | `422` |
| inside `<state_dir>/hooks`, `resources.dir`, `core.dir`, or inside `tailscale.dir` other than strictly inside its own node's state directory | `422` |
| any other path | as is, §4.2, `WARN` of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6 |

- `422` texts: `tailscale "<tag>": taildrop_directory <path> must not contain <key> <path>` / `… must not lie inside <key> <path>`; for the node's own state directory the key is `the state directory of the node`.
- Equal to the node's state directory is `422`, not a `WARN` as in [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md): the node's identity and keys lie there.

Worked examples (`taildrop_owner` `nobody`, group `nogroup`):

| `taildrop_directory` | Result |
|---|---|
| `/srv/inbox`, `/srv` root's `0755`, `inbox` missing | created `root:nogroup 0750`; works |
| `/srv/inbox` made by the operator as `root:nogroup 0750` | works |
| `/srv/inbox` made by the operator as `root:root 0755` | Taildrop off on the node, `WARN` with `chgrp`/`chmod` |
| `/tmp/inbox` (macOS: `/private/tmp/inbox`), missing | created by root in the sticky `/tmp`; works |
| `/tmp/inbox` created first by another user | it is theirs → Taildrop off on the node, `WARN` |
| `/home/alice/Downloads/inbox`, `/home/alice` `alice` `0750` | `/home/alice` is not root's → Taildrop off on the node, `WARN`; for any `taildrop_owner`, `alice` included |
| `/etc`, `/root` | the group is not the owner's → Taildrop off on the node, `WARN`; nothing changes there |
| `<tailscale_dir>/<node>/taildrop` | works; reachable only by root (`<tailscale_dir>` is `0700`) |

A folder in a user's home does not work: a user owns their home and could replace any folder under it. Files reach a user through the launcher: it downloads them through the core's API and saves them as that user ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §8).

### 4.4 Resolved paths

- Every check of §4.1–§4.3 and every overlap check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 runs on paths with links resolved. The daemon resolves them itself, component by component from `/`, with `Lstat` on each: a directory is kept, a link is read and its target is walked the same way (a relative target from the link's directory, an absolute one from `/`), at most 40 links per path; the first missing component ends the walk, and the rest of the path is appended. `filepath.EvalSymlinks` is not used: it follows every link without showing who owns it. On macOS `/tmp` is `/private/tmp`, and the checks see `/private/tmp`.
- Every link met on the way, the links inside a link's target included, is followed only when it belongs to root (the rule `trustedSymlink` of `lxd/tailscale_state_unix.go`, as for the Tailscale zone). A link of another user fails the check like a directory of another user: in a sticky `/tmp` anyone can put `/tmp/x → /etc`.
- After the start checks the daemon uses only the resolved `taildrop_dir` (and the other three directories): it goes into the core's config for nodes without `taildrop_directory`, into `/admin/info` and into the comparisons with a connection's `taildrop_directory`.
- A connection's `taildrop_directory` that passes stays in the core's config as set ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6); the daemon resolves it only for the checks. The resolved chain consists of root's directories, so it cannot change between the check and the core's use.
- Case is ignored on macOS and Windows, as in [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.2.

## 5. How files get their owner

### 5.1 The hook in the core

Every file the core creates in a Taildrop folder on unix is a partial file: the receiver of `sing-tailscale` opens it with `root.OpenFile(partial, O_CREATE|O_WRONLY, 0o666)` (`writePartial` in `submodules/sing-tailscale/taildrop/receive.go`), and a finished file is the same inode renamed (`root.Rename` in `savePartial`), so it keeps its owner. The other create, the deletion marker (`Inbox.Delete`), runs on Windows only.

- `common/lxtaildrop` (no build tag) holds one variable: `var FileCreated func(*os.File) error`. Outside the daemon it is `nil`.
- `protocol/tailscale/taildrop.go` hands it to the receiver when the endpoint starts: `InboxOptions.OnCreate`, one `// lx:` line. The receiver calls it right after the partial file is opened, before the content; an error closes the file and fails the receive like any other write error (the timer of the receiver removes the partial file an hour later).
- The daemon sets `FileCreated` before the core starts: `fchown` to `taildrop_owner` and its group, then `fchmod 0600`, on the descriptor. On a resumed receive the call repeats on the existing partial file, which also takes back a mode the owner changed.
- Besides this line and the import, only the insertions of §5.4.
- Between the create and `fchown` the partial file is root's `0644` (the umask of the daemon) in a folder only root writes and only the group lists: nothing outside reaches it. A crash in that window leaves a root's file; §5.2 gives it away on the next start.
- On the 1.14 line `putFile` of `protocol/tailscale/taildrop.go` opens the file and calls `FileCreated` itself, in one `// lx:` block.

### 5.2 The start pass

On every start, before the core starts, for the daemon's folders of §3 that exist (`<temp>/sing-box-lxd`, `taildrop_dir` when the daemon made it, `<taildrop_dir>/<node name>` and `<tailscale_dir>/<node>/taildrop` of the nodes of the active and last-good config):

- the folder: opened with `O_NOFOLLOW|O_DIRECTORY` from its parent; `fchown root:<group of taildrop_owner>`, `fchmod 0750` on the descriptor;
- every entry directly in it (no recursion): opened with `O_NOFOLLOW|O_NONBLOCK`, `fstat`; a regular file that is not `taildrop_owner`'s or has another mode than `0600` → `fchown taildrop_owner:<group>`, `fchmod 0600` on the descriptor. Anything else — a link, a directory, a FIFO — is skipped with a `WARN`: only root could have made it.
- One line only when something changed: `INFO lxd: Taildrop: 3 received files in <path> given to nobody`. An error on a file is a `WARN` on that file and does not stop the start.
- A folder that failed §4.2 is skipped, by this pass and by the cleanup of [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md): root does not act in a foreign folder. A folder whose `fchown` fails gives Taildrop off on its nodes (§4.2).

The pass covers a crash between create and `fchown`, files written by lx.52 after a rollback of `lxd update`, the old default `<tailscale_dir>/<node>/taildrop` of earlier versions, and a changed `taildrop_owner`. It never walks a connection's explicit folder or an operator's `taildrop_dir`: an operator's root file there (a folder that passed §4.2 by its shape) must not be given away. In explicit folders the hook of §5.1 is the only way files get their owner.

### 5.3 Why the core needs nothing more

The owner of the files can change the content of a file, its mode (`+x`, setuid on itself), and make a hard link to it from a folder they can write. Each operation of the core and the daemon against that:

| Operation | What happens |
|---|---|
| the Taildrop term and a deletion through the API (`root.Remove`) | removes the name in the root's folder; a hard link elsewhere keeps the inode, which is the owner's file anyway |
| rename partial → final (`root.Rename`) | moves a name inside the root's folder; the entry was made by the core |
| the comparison of a received file with a partial one, the checksums for the peer, the download through the API | read the owner's content, which the owner controls anyway; the entries are the core's own regular files, no link and no FIFO can be there |
| the start pass (§5.2) | opens with `O_NOFOLLOW`, acts only on regular files, by descriptor; a hard link the owner made elsewhere points to the owner's own file |
| setuid / setgid by the owner | the file runs as the owner, not root; setgid needs the file's group, which is the owner's group, never `0` (§2) |
| the hooks' gate | a received file belongs to `taildrop_owner` and fails it |

So the core keeps its upstream code: no file manager of the daemon, no opening of folders by descriptor, no link-count or identity checks, no refusal of root's files at receive.

### 5.4 A node with Taildrop off

`disable_taildrop` of [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) refuses receiving and sending. That alone is not enough: the core uses the folder without a transfer too. It creates it at start (`MkdirAll` in `StartStateInitialize`, a failure fails the start of the node), walks it for old partial files (`Inbox.sweep`), and reads, opens and deletes in it for the API (`Inbox.Files`, `Open`, `Delete`). For a folder that failed §4.2 that is root acting in a foreign directory: `MkdirAll` through another user's link, a delete through a name the other user chose, a file in place of the folder failing the node. So with `disable_taildrop` the core:

- does not create the folder: the `MkdirAll` of `StartStateInitialize` is skipped;
- makes no inbox: there is neither the walk nor a receiver in the peer API;
- answers the API with `ErrTaildropDisabled` on the list of received files, on opening and on deleting a file. On the 1.14 line the list is empty instead of an error.

This holds outside the daemon as well: a node with `disable_taildrop` set by the user (libbox, the CLI) does not create its folder, and files received before the flag stay on disk and do not show in the API until the flag is removed.

## 6. A daemon that does not run as root, Windows

- A daemon that does not run as root (macOS `install-user`, a console run as a user): the key has no effect, files belong to the daemon's user, `FileCreated` stays `nil`; the folders and every directory above them get the rule of [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §2.1 through the same walk (§4.4): root or the daemon's user, not writable by group or others, a sticky directory allowed above, links only of those two; not §4.2. A folder that fails gives Taildrop off, as in §4.2, with the `WARN` of §4.2 naming the component. A set key gives `WARN lxd: tailscale.taildrop_owner has no effect: the daemon does not run as root`.
- Windows: the key has no effect, files get the ACL of the daemon's other files ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.4), the check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 (not a reparse point, not a file, under `<temp>` not of another account) stays, for `taildrop_dir` and for a connection's `taildrop_directory`, with Taildrop off when it fails. A set key gives `WARN lxd: tailscale.taildrop_owner has no effect on Windows`.

## 7. What changes against upstream

- Under the daemon on unix, a partial file gets `taildrop_owner`, its group and `0600` right after it is created; the finished file keeps them.
- Outside the daemon (libbox, the CLI) `FileCreated` is `nil`, and files keep upstream owner and modes.
- Everywhere, a node with `disable_taildrop` no longer creates, walks or reads its Taildrop folder (§5.4).
- Why: §1. How it reaches users: release lx.53, together with [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md).

## 8. Edge cases

- **The owner cannot delete or rename received files by hand**: the folder is root's. The launcher deletes them through the daemon's API (`DeleteTaildropFile`), and the Taildrop term removes the rest after `tailscale.taildrop_retention_days`. The documentation for users says so.
- **Other services as `nobody`.** On many systems several daemons run as `nobody`. Each of them reads and changes the content of the received files where the folder is reachable for it; none of them can add, remove or redirect a file, or make root run one. For isolation set a separate user in `taildrop_owner`. The documentation for users says the same.
- **The launcher reads received files** through the core's API (root), so neither the owner nor the modes limit it.
- **A connection folder inside the node's state directory** works, but `taildrop_owner` cannot reach it: `<tailscale_dir>` is root's `0700`.
- **`hooks.unsafe_skip_owner_check: true`** turns the hooks' gate off; received files still cannot reach `<state_dir>/hooks` (§4.1, §4.3).
- **A file system without owners** (`vfat`, `exfat`, `ntfs` on a USB disk): `fchown` fails or does nothing, every file shows the owner of the mount, and no folder there passes §4.2 unless mounted as root. The daemon sees it at start (after `fchown` of a folder it made, the folder does not have the expected owner and group): Taildrop is off on the nodes of that folder (§4.2), with `WARN lxd: tailscale.taildrop_dir <path>: the file system does not keep owners (vfat); received files cannot belong to nobody. Taildrop is off on the nodes without taildrop_directory. Use a file system with owners, or set another tailscale.taildrop_dir`. Mount options (`uid=`, `gid=`) give every file one owner and do not help.
- **Files already in a folder that fails** stay on disk untouched; while Taildrop is off the API does not show them; they show again once the folder passes.
- **`disable_taildrop` set by the user** (in the launcher, in L×Box): no check and no `WARN`; the core does not touch the folder, whatever `taildrop_directory` says (§5.4). Files received earlier are not deleted, but while Taildrop is off the user neither sees nor downloads them; they show again once it is turned on.
- **`taildrop_owner` changes** while the daemon runs: it takes effect on the next start, like every key of `daemon.json`; §5.2 then changes the group of the folders and the owner of the files.
- **A file a peer sends while the hook fails** (for example, the owner's uid was removed from the system): the receive fails, the core's timer removes the partial file. On the next start a name that is not found turns Taildrop off with its `WARN` (§2); a number is taken as is and keeps working.

## 9. Tests

`lxd/` with `with_lxd`, `protocol/tailscale/` with `with_tailscale`, on 1.15 also `submodules/sing-tailscale/taildrop/`; unix; the owner tests run as root (`os.Geteuid() == 0`, skipped otherwise; lx-ci runs as an unprivileged user, so a `sudo go test` step for the owner tests is added to it).

- **The hook**: a receive under the daemon — the partial file and the finished file belong to `taildrop_owner` and its group, `0600`, under umask `000`; a resumed receive after the owner made the file `0755` — `0600` again; a failing hook — the receive fails, no root's file stays after the core's timer; outside the daemon — upstream modes and owner. On the 1.15 line this is covered in two halves: `TestOnCreate` of the fork (the call on a new and a resumed file, a failing hook) and `TestTaildropRootOwnerReadsOnly` in `lxd` (the hook of the daemon gives a file away, as root). No test there receives a file with the hook of the daemon in place.
- **Owners and modes** of every folder of §3: `root:<group> 0750`; the owner reads a file, cannot create, rename or delete an entry.
- **The start pass**: a root's file `0644` in `<taildrop_dir>/<node>` and in `<tailscale_dir>/<node>/taildrop` — after a start `taildrop_owner` and `0600`, one `INFO` line; a second start changes nothing and writes no line; a link and a FIFO put there by root — untouched, `WARN`; a changed `taildrop_owner` — the folders get the new group and the files the new owner; a root's file in a connection's explicit folder — untouched.
- **The owner's operations**: the owner makes a hard link to a received file from `/tmp`, sets `+x` and setuid — the Taildrop term, a deletion through the API, a rename, a download and the start pass stay inside the file; the setgid bit cannot be set to group `0`.
- **`taildrop_owner`**: `root`, uid `0`, a user that does not exist, a group that does not exist, group `0` set explicitly — Taildrop off on all nodes (`disable_taildrop` in the core's copy), the `WARN` text, the daemon and the nodes work; fixed value — Taildrop back on the next start; a primary group `0` with no group given — the group of `nobody`, Taildrop works; no key and no `nobody` — `65534` with its `WARN`, Taildrop works; a number — taken without a lookup.
- **§4.1 overlaps**, each one: the daemon starts, Taildrop off on the nodes without `taildrop_directory`, the `WARN` with its text; the same for a `taildrop_dir` that is a file or cannot be created; `taildrop_dir` inside `<state_dir>` — allowed.
- **§4.3**, each row: `422` with its text; strictly inside the node's own state directory — allowed; equal to it — `422`.
- **§4.2**: a directory of another user on the way; a root's group-writable directory; a root's sticky `/tmp` with a root's folder below — allowed, with a folder of another user below — refused; an existing folder `root:root 0755` (`/etc`-like) and `root:root 0700` (`/root`-like) — refused; `root:<group> 0750` — works; a connection's folder that fails — `disable_taildrop: true` for that node in the core's config, its `WARN`, the other nodes untouched; `taildrop_dir` that fails — the flag on every node without `taildrop_directory`, the start `WARN` and one per node; the folder fixed — Taildrop back on the next start (`taildrop_dir`) or apply (a connection's folder); `mkdir` or `fchown` of a folder failing — Taildrop off; a node with `disable_taildrop` set by the user and `taildrop_directory` `<state_dir>/hooks` — no `422`, no check, no `WARN`.
- **`/tmp/sing-box-lxd` taken first**: created by another user, a link, a file — moved aside to `.foreign-<time>` untouched, created anew, used, one `WARN`; the name `.foreign-<time>` already taken — no replacement, Taildrop off; taken again right after the rename (a test hook between the steps) — Taildrop off with the uid in the `WARN`; the start pass and the cleanup of [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) do not enter the foreign folder; created by root earlier — used; the start never fails.
- **§4.4**: `taildrop_dir` given through a link to `<state_dir>/hooks` — refused; a link of another user inside the target of a root's link — refused; more than 40 links — refused; `/tmp` on macOS through `/private/tmp` — the default works.
- **The hooks' gate** rejects a received file put into `<state_dir>/hooks`.
- **A file system without owners**: a `vfat` image as `taildrop_dir` — Taildrop off with its `WARN`.
- **Taildrop off in the core** (`protocol/tailscale/`): with `disable_taildrop` no folder is created (a file or a link in its place neither fails the start nor is followed), no walk and no receiver, `ErrTaildropDisabled` on the list, open and delete (on 1.14 an empty list).
- **Not root, Windows**: the key ignored with its `WARN`; files written as before; a failed check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 — Taildrop off.

## 10. Files

- `common/lxtaildrop/` (new, no tag): the variable `FileCreated`.
- `protocol/tailscale/taildrop.go`: the line `OnCreate` (§5.1) and the import; no inbox and the refusals with `disable_taildrop` (§5.4).
- `protocol/tailscale/endpoint.go`: no `MkdirAll` with `disable_taildrop` (§5.4).
- `submodules/sing-tailscale/taildrop/inbox.go`, `receive.go`: the field `OnCreate` and its call (§5.1).
- `lxd/taildrop_owner.go` (new, `+_unix.go`, `_other.go`): the key, the hook, §4.2, §5.2.
- `lxd/dirs.go`: the overlap checks on resolved paths (§4.1, §4.4), the creation of `<temp>/sing-box-lxd` (§4.2), owner, group and mode of the daemon's folders.
- `lxd/tailscale_path.go`: the `422` of §4.3, `disable_taildrop: true` for a node whose folder fails §4.2, `prepareNodeDirs` with the owner, group and mode of §3.
- `lxd/daemonconfig.go`: the key `tailscale.taildrop_owner`.
- `.github/workflows/lx-ci.yml`: the `sudo` step of §9.
- `docs-lx/lxd-daemon.md` and `.ru.md`: the key, the owners, the price of §8 (delete through the launcher), the note on other services as `nobody`, the examples of §4.3.

## 11. Owner's answers

The questions of the draft and of the review are closed ([HISTORY](HISTORY.md)):

1. **A daemon that does not run as root**: the key has no effect, a `WARN`, files belong to the daemon's user (§6).
2. **A root's `taildrop_dir` left by a build of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) without this task**: both tasks shipped in one release (lx.53); no released version leaves one behind. With the model of 2026-12-11 a root's folder is the expected shape anyway.
3. **`taildrop_owner` changed between starts** and **files written by an older binary**: §5.2 on every start.
4. **A folder in a user's home** does not work (§4.3): files reach a user through the launcher.
5. **The forks 3 and 6 of the review** (what the start pass may give away, whether the daemon takes over its own folder): gone with the model of 2026-12-11. Only root writes a Taildrop folder, so every regular file in the daemon's folders was made by the core and may be given to `taildrop_owner`, and the daemon's folders stay root's, so there is nothing to take over.
6. **A folder that cannot be used** (decision of 2026-12-11): no fallback folder; Taildrop is off on the node, `disable_taildrop` in the core's copy and a `WARN` (§4.2).
7. **Overlaps of `taildrop_dir`** with the daemon's directories (decision of 2026-12-11): not a refusal of the start but Taildrop off with a `WARN` (§4.1); a connection's folder keeps its `422` (§4.3).
