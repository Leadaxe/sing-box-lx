# SPEC: 181 — LXD_TAILDROP_FILE_OWNER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — files received over Taildrop under the daemon are not root's: their own owner, `0600`, opened only inside the Taildrop folders and never through a link |
| Status | D (draft) — owner's decisions and review fixes of 2026-12-10 ([HISTORY](HISTORY.md)); to be shown to the owner, no code |
| Branch | `lx` |
| Build tag | `with_lxd` (the daemon and its file manager); the shared helper `common/lxtaildrop` has no tag; `protocol/tailscale/taildrop.go` (`with_tailscale`) calls it from six `// lx:` lines |
| Related | [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (`tailscale.taildrop_dir`, the start checks, the fallback, §6 paths), [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (the Taildrop term, cleanup of node folders), [135](../135-LXD_HOOKS/SPEC.md) (the hooks' owner gate), [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) §4 (the sender of a file) |

## 1. Threat

The daemon runs as root, and the core runs inside it. A peer of the tailnet sends a file over Taildrop; the core writes it, and today the file belongs to root. A root-owned file that no one else can write passes every check of the form "owned by root and not writable by others", the hooks' gate of [135](../135-LXD_HOOKS/SPEC.md) among them. If any path ever lets a file from a Taildrop folder be included, sourced or run, the sender's bytes run with root's trust. The `x` bit protects nothing: `sh file` runs a file without it.

The second half of the threat is the folder. Once received files belong to an unprivileged owner, the Taildrop folders belong to that owner too, and the owner (or any process running as that user) can put links, hard links and FIFOs into them. The core, running as root, must not be led by them outside the folder: today it opens a node's folder by its full path (`filemanager.OpenRoot(m.directory)`), which follows a link put in place of the folder. Example: a process as `nobody` puts a file named `shadow` into a node's folder, then replaces the folder with a link to `/etc`; the Taildrop term ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §6a) deletes the expired `shadow` through the core and removes `/etc/shadow`.

The goal:
- a received file is never root's: it belongs to a separate unprivileged owner and has `0600`;
- the core and the daemon open a Taildrop folder and every file in it only as the entry itself, never through a link, a hard link to a file elsewhere or a FIFO;
- received files never land among the daemon's own files or the core's binary.

## 2. `tailscale.taildrop_owner`

A new key in `daemon.json` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §2):

| Value | Meaning |
|---|---|
| absent | `nobody`, its primary group |
| `"user"` | that user, its primary group |
| `"user:group"` | that user and that group |

- A name or a number is accepted for either part. A number is taken as is, without a lookup (a build with `CGO_ENABLED=0` on macOS sees only `/etc/passwd`, not the directory service); a name is looked up, and a failed lookup is a user that does not exist.
- `root`, uid `0`, or a user that does not exist → `nobody` and one `WARN`, the daemon starts:
  - `WARN lxd: tailscale.taildrop_owner "root": received files must not belong to root; they belong to nobody`
  - `WARN lxd: tailscale.taildrop_owner "alice": no such user; received files belong to nobody`
- A group that does not exist → the user's primary group and a `WARN`: `WARN lxd: tailscale.taildrop_owner "alice:media": no such group; the group is alice's primary group`.
- macOS: `nobody` as well (uid `-2`, group `nobody`).
- Windows: the key has no effect; files get the ACL of the daemon's other files ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.4). A set key gives `WARN lxd: tailscale.taildrop_owner has no effect on Windows`.
- A daemon that does not run as root (macOS `install-user`, a console run as a user): the key has no effect, files belong to the daemon's user as in [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md); "root" in §4.2 means the daemon's user. A set key gives `WARN lxd: tailscale.taildrop_owner has no effect: the daemon does not run as root` (owner's decision, §11).
- With a group the modes open to it: `0750` for folders, `0640` for files; without one, `0700` and `0600`.
- **Set explicitly** = the key is present and resolved to its user without a replacement by `nobody`.

## 3. Owners and modes

| Object | Owner | Mode |
|---|---|---|
| `<temp>/sing-box-lxd`, the daemon's folder above the default `taildrop_dir` | root | `0700`; `0755` when `taildrop_owner` is set explicitly (§2), so that its user reaches the files |
| `taildrop_dir` | `taildrop_owner` | `0700` (`0750` with a group) |
| a node's folder `<taildrop_dir>/<node name>` | `taildrop_owner` | `0700` (`0750`) |
| a connection's explicit folder (`taildrop_directory`) created by the daemon or the core | `taildrop_owner` | `0700` (`0750`) |
| received files, partial files (`*.partial`), deletion markers (`*.deleted`) | `taildrop_owner` | `0600` (`0640`) |

- The daemon sets the mode of `<temp>/sing-box-lxd` on every start, while the folder is root's and a real directory (otherwise the fallback of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2).
- The folders above `taildrop_dir` stay root's: the owner of a folder can replace its entries, and the owner of `/tmp/sing-box-lxd` could put a link in place of `taildrop_dir`.
- The mode of a folder that already existed and belongs to `taildrop_owner` is not changed: its owner can change it anyway.
- In the default layout `<temp>/sing-box-lxd` is root's `0700` and the fallback lies in `<state_dir>` (root's `0700`): no unprivileged process, `nobody` included, reaches the files. They become reachable for the user of `taildrop_owner` when the key is set explicitly (`0755` above), or when `taildrop_dir` or a connection's folder is set to a reachable place.

## 4. Where Taildrop may lie

### 4.1 `taildrop_dir` and the daemon's directories

`taildrop_dir` may lie inside `<state_dir>`: the fallback `<state_dir>/taildrop` of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) is legal. It must not:

- be equal to or contain: `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the directory of the running `sing-box` executable;
- lie inside: `<state_dir>/hooks`, `resources.dir`, `tailscale.dir`, `core.dir` (the last is already refused by [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2: two of the four directories nested).

A violation refuses the start: `lxd: daemon.json: tailscale.taildrop_dir <path> must not contain <key> <path>: received files would land among the daemon's own` / `… must not lie inside <key> <path>: …`. The key name in the text is the one that met the violation; the directory of the executable is named `the directory of sing-box`.

### 4.2 The folders above

The rule applies to a daemon that runs as root on unix. A daemon that does not run as root (§2) keeps the check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5: the folder and the daemon's own components under `<temp>` are directories, not links, owned by the daemon's user. On Windows §4.2 does not apply either: the check of 180 §3.2 step 5 (not a reparse point, not a file) stays, and the folder inherits the ACL of its parent (180 §7.4).

Every directory above the checked folder, from `/` down, after links are resolved (§4.4), must be one of:

- root's and writable only by root (no `w` for group and others);
- root's with the sticky bit (`/tmp` is `1777`: others create entries in it but cannot replace root's).

Any root-owned sticky directory qualifies, not only `/tmp`. Where the rule applies:

- **`taildrop_dir`**: the directories above it, at start. A failure is not a refusal: Taildrop goes to `<state_dir>/taildrop` with one `WARN` naming the directory, what is wrong with it, and what to do:
  - `WARN lxd: tailscale.taildrop_dir /srv/x/taildrop: /srv/x belongs to uid 1000 (alice), mode 0755; every directory above the Taildrop folder must be root's and writable only by root, or root's with the sticky bit. Taildrop goes to <state_dir>/taildrop. Give /srv/x to root (chown root /srv/x) or set another tailscale.taildrop_dir`
  - `WARN lxd: tailscale.taildrop_dir /srv/x/taildrop: /srv/x is root's, mode 0775, writable by its group; … Remove the write bit (chmod go-w /srv/x) or set another tailscale.taildrop_dir`
- **A connection's explicit folder** (§4.3): the directories above its parent, on the check before an apply, the apply, a rollback and a start with last-good. A failure gives a `WARN` and Taildrop of that node stays off (§5.1); the config is applied.

This rule replaces the check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 for the directories above `taildrop_dir`; the rest of step 5 (not a file, the fallback) stays, and a link on the way is judged by §4.4.

`taildrop_dir` itself: the daemon creates a missing one (`Mkdir` from its parent, given to `taildrop_owner` by the descriptor). An existing one must belong to `taildrop_owner`; the daemon does not take over an existing `taildrop_dir`, its own default path included. One that is not `taildrop_owner`'s — the fallback and `WARN lxd: tailscale.taildrop_dir <path> belongs to uid 0 (root), not to taildrop_owner nobody; the daemon does not take over an existing folder. Taildrop goes to <state_dir>/taildrop. Give it to nobody (chown nobody <path>) or remove it`. 180 and 181 ship in one release (lx.53), so no released version leaves a root's `taildrop_dir` behind; the test machines that ran a build of 180 are fixed by hand.

### 4.3 A connection's folder

The paths of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6 with these changes:

| `taildrop_directory` in the config | Result |
|---|---|
| not set | `<taildrop_dir>/<node name>` |
| directly in `<taildrop_dir>` (one segment), or strictly inside the node's own state directory (`…/tailscale/<node>/taildrop`) | as is |
| deeper inside `<taildrop_dir>` | as is; Taildrop of the node off with a `WARN`: `taildrop_dir` lies above the parent and belongs to `taildrop_owner` (§4.2) |
| equal to the node's state directory or containing it | `422` |
| equal to or containing `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the directory of `sing-box` | `422` |
| inside `<state_dir>/hooks`, `resources.dir`, `core.dir`, or inside `tailscale.dir` other than strictly inside its own node's state directory | `422` |
| any other path | as is, `WARN` (180 §6) |

- `422` texts: `tailscale "<tag>": taildrop_directory <path> must not contain <key> <path>` / `… must not lie inside <key> <path>`; for the node's own state directory the key is `the state directory of the node`.
- Equal to the node's state directory is `422`, not a `WARN` as in 180: otherwise `taildrop_owner` would get the folder that holds the node's identity and keys.

An explicit folder is not the daemon's to move, so the daemon does not refuse it for its parent; two rules decide whether Taildrop works there:

1. **An existing folder is not taken over.** The folder is either created now — `Mkdir` from the opened parent succeeds (no `EEXIST`), and the new folder is given to `taildrop_owner` by its descriptor — or it already belongs to `taildrop_owner`. Otherwise Taildrop of the node stays off: `WARN lxd: tailscale "<tag>": taildrop_directory <path> belongs to uid 0 (root), not to taildrop_owner nobody; the daemon does not take over an existing folder. Taildrop of this node is off: give it to nobody (chown nobody <path>) or remove it`. The one exception is §6: the old default `<node state directory>/taildrop`, given to `taildrop_owner` when it is root's.
2. **The directories above the parent** pass §4.2. The parent itself may belong to anyone: its owner can only swap the folder's entry, and §5.1 refuses a swapped folder.

Worked examples (`taildrop_owner` `nobody` unless said):

| `taildrop_directory` | Checked | Result |
|---|---|---|
| `/srv/inbox`, `/srv` root's `0755`, `inbox` missing | above `/srv`: `/` | created, `nobody` `0700`; works |
| `/srv/inbox`, `taildrop_owner` `alice` | same | created, `alice` `0700`; works |
| `/tmp/inbox` (macOS: `/private/tmp/inbox`) | above `/private/tmp`: `/`, `/private` | created, works; if another user created `/tmp/inbox` first, it is theirs → rule 1, off |
| `/home/alice/Downloads/inbox`, `/home/alice` `alice` `0750` | above `Downloads`: `/`, `/home`, `/home/alice` | `/home/alice` is not root's → off with `WARN`, for any `taildrop_owner`, `alice` included |
| `/etc` | above `/`: none | `/etc` exists and is root's → rule 1, off; nothing is changed in `/etc` |
| `<tailscale_dir>/<node>/taildrop` | above `<tailscale_dir>/<node>` | works; the folder is reachable only by root (`<tailscale_dir>` is `0700`) |

So a folder in a user's home does not work: a user owns their home and could replace any folder under it. The way to a user's own folder is the launcher: it downloads the file through the core's API and saves it as that user ([176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §8).

### 4.4 Resolved paths

- Every check of §4.1–§4.3 and every overlap check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 runs on paths with links resolved. The daemon resolves them itself, component by component from `/`, with `Lstat` on each: a directory is kept, a link is read and its target is walked the same way (a relative target from the link's directory, an absolute one from `/`), at most 40 links per path; the first missing component ends the walk, and the rest of the path is appended. `filepath.EvalSymlinks` is not used: it follows every link without showing who owns it. On macOS `/tmp` is `/private/tmp`, and the checks see `/private/tmp`.
- Every link met on the way, the links inside a link's target included, is followed only when it belongs to root (on unix; the rule `trustedSymlink` of `lxd/tailscale_state_unix.go`, as for the Tailscale zone). A link of another user fails the check like a directory of another user: in a sticky `/tmp` anyone can put `/tmp/sing-box-lxd → /etc`, and after resolution the chain `/`, `/etc` would pass §4.2. For `taildrop_dir` — the fallback and a `WARN` naming the link and its owner; for a connection's folder — Taildrop of the node off with a `WARN`. Windows: a reparse point on the way fails the check.
- After the start checks the daemon uses only the resolved `taildrop_dir` (and the other three directories): it goes into the core's config for nodes without `taildrop_directory`, into `/admin/info`, into the comparisons with a connection's `taildrop_directory`, and into §5.
- A connection's `taildrop_directory` stays in the core's config as set (180 §6); the daemon resolves it for the checks and registers the resolved parent for §5.1.
- Case is ignored on macOS and Windows, as in [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.2.

## 5. Opening a folder and a file

The rules live in one helper, package `common/lxtaildrop` (new, no build tag). The daemon reaches the core's openings of folders through a file manager of its own; the openings of files go to the helper from `// lx:` lines in `taildrop.go`.

### 5.1 A folder

The daemon registers every Taildrop folder of the config it starts (§5.3), the ones whose Taildrop is off included. For a registered folder:

1. The parent is opened by its resolved path (`os.OpenRoot`) and checked to be the entry itself: `Lstat` of the path is a directory, not a link, and the same file (`os.SameFile`: device and inode) as the opened root's `"."`.
2. When the caller creates (`MkdirAll`): `Mkdir(<name>, 0o700)` from the opened parent. Success = created now; `EEXIST` = existed.
3. The folder is opened from the parent (`Root.OpenRoot(<name>)`) and checked the same way: `Lstat` of the name from the parent, taken after the open, is a directory, not a link, and the same file as the opened folder's `"."`. `os.Root` follows a link that stays inside the root, so a folder replaced by a link to another node's folder is refused here.
4. Created now → `fstat` first: the folder belongs to the daemon's uid (it is the one just made, not one put in its place); then `fchown` to `taildrop_owner` and `fchmod` by the descriptor. Existed → it must belong to `taildrop_owner`; a folder of root or of anyone else is refused (except the root's folders of §6, given away first).
5. The result is a `*filemanager.Root` around the opened folder (`&filemanager.Root{Root: folder}`), so the callers in `taildrop.go` keep their types.

A folder whose Taildrop is off (§4.2, §4.3) or refused here: `MkdirAll` returns no error, so the endpoint starts (`protocol/tailscale/endpoint.go:289` would otherwise fail the start of the whole core); every opening returns `taildrop: <path>: Taildrop of this node is off: <reason>`. A receive fails (the peer gets an error status from the core's `handlePeerRequest`, as for any write error), the inbox is empty, an open or a deletion through the API returns the error. The daemon logs the reason once per apply (§4.2, §4.3).

A path that is not registered is not a Taildrop folder (the node's state directory, the cache file, a rule set): the daemon's file manager passes it to the manager it wraps, unchanged.

Outside the daemon (libbox, the CLI) the daemon's file manager is not there: folders are created and opened as upstream does, with libbox's base path and the `SUDO_UID` owner of `cmd/sing-box`.

### 5.2 A file

Under the daemon every file is opened from a folder of §5.1, and right after the open, by the descriptor:

- a regular file, one link (`nlink == 1`), and the same file as `Lstat` of the name taken after the open (a link in place of the file, even to a file of the same folder, is refused);
- owned by `taildrop_owner`. A file of root is not trusted: only §6 handles those, before the core starts;
- a file that fails is closed untouched: no truncate, no write, no read.

The opens:

| Operation | How |
|---|---|
| the partial file of a receive | first `O_CREATE\|O_EXCL\|O_RDWR`, mode `0o600` at creation (no window before `fchmod`); `O_EXCL` does not follow a link at the name. Created → `fchown` to `taildrop_owner`, `fchmod 0640` with a group. `EEXIST` → the existing one, `O_RDWR\|O_NONBLOCK` without `O_CREATE`, and the checks above. An existing one that fails is removed as an entry (`Root.Remove`, which does not follow a link) and created anew with `O_EXCL`; a second failure fails the receive |
| a deletion marker (Windows only in practice) | `O_CREATE\|O_EXCL\|O_WRONLY`, `0o600`; `EEXIST` = the marker is already there |
| reading: the launcher's download, the checksums for the peer, the comparison of a received file with a partial one | `O_RDONLY\|O_NONBLOCK`, so a FIFO does not block the open; the checks above |

- **New or existing partial** is chosen by `EEXIST`, not by the sender's offset. The offset only says where the sender resumes: an offset beyond the size of the file the core keeps (a new one has `0`) fails as upstream does (`offset out of range`), and the sender starts over.
- **A refused final file in the comparison.** When the partial is renamed and a file with the final name exists, the core compares the two; a refusal to open the existing one means "not identical", and the core takes the next name (`nextFileName`) instead of failing the receive.
- **The deletion timers** (`cancelDelete` at `taildrop.go:419`, `scheduleDelete` on every failure) need no change: a removed and re-created partial is the same name, and the timer of a failed receive removes it as before.
- `os.Root` stops symbolic links, not hard ones: `nlink == 1` stops a hard link to a file elsewhere on the same file system (read through the API or truncated on resume). `/tmp` on OpenWrt is a separate `tmpfs`, but `taildrop_dir` may be set elsewhere.
- Owner and mode are set by the descriptor (`File.Chown`, `File.Chmod`), never by name: `Root.Chown` and `Root.Chmod` by name are racy (Go's documentation of `os.Root`).
- Rename partial → final (`Root.Rename`) and removals (`Root.Remove`, `RemoveAll`) act on the entry and do not follow a link; they stay as they are.
- Windows: the key has no effect; no owner and no link count in `os.FileInfo`.

Outside the daemon the file helpers make exactly the upstream call.

### 5.3 The core and the daemon

- **The daemon's file manager.** The daemon puts a `filemanager.Manager` of its own (the interface of `github.com/sagernet/sing/service/filemanager`) into the context it gives the core (`daemon.ServiceOptions.Context`, `lxd/daemon.go:161`). Every instance of the core inherits it (`daemon/instance.go` builds the core's context from it). It wraps the manager already in that context (the `SUDO_UID` one of `cmd/sing-box/cmd.go:53`, or none): `OpenRoot` and `MkdirAll` of a registered folder follow §5.1, every other call and every other path go to the wrapped manager. It holds `taildrop_owner` and the registered folders; the daemon updates them before the core starts and on every apply, rollback and start with last-good.
- **What it covers without a change of an upstream file:** `filemanager.OpenRoot(m.ctx, m.directory)` at `taildrop.go` 177 `readDirectory`, 186 `start`, 292 `deleteExpired`, 455 `putFile`, 809 `openFile`, 835 `deleteFile`, 991 `writePartialChecksums`; `filemanager.MkdirAll` at `taildrop.go:450` and `protocol/tailscale/endpoint.go:289`. `m.directory` is already absolute there (`endpoint.go:203–204`).
- **What it cannot cover**: a file manager hands out a `*filemanager.Root`, and the core's file calls go to that root's methods, which the daemon cannot replace. These stay `// lx:` lines in `protocol/tailscale/taildrop.go`, each a one-line replacement of the call by the helper (line numbers of the current `lx`):

| Line | Today | Becomes |
|---|---|---|
| 461 `putFile` | `root.OpenFile(partialName, O_CREATE\|O_RDWR, 0o666)` | the partial file (§5.2) |
| 864 `deleteFile` | `root.OpenFile(… taildropDeletedSuffix, O_CREATE\|O_WRONLY, 0o666)` | the marker |
| 598 `fileChecksum`, 818 `openFile`, 993 `writePartialChecksums` | `root.Open(name)` | reading |
| 563 `renamePartial` | `return "", E.Cause(compareErr, …)` | a refusal of the helper = not identical, the next name |

  Six lines. Without the daemon the helper makes the upstream call; a merge of `upstream/stable` that touches these lines resolves by re-applying the same call.
- **The daemon's own operations** inside Taildrop folders go through the same helper:
  - the creation of node folders before the core starts (`prepareNodeDirs`, `lxd/tailscale_path.go:497`; today `mkdirPrivate`, which works by name: `Stat`, `Mkdir`, `Chmod`) — §5.1 with create;
  - the Taildrop term (`openTaildropInbox`, `removeTaildropFile`) — opening the node's folder; through the core the deletion goes to `deleteFile` and its opening;
  - the removal of a node's folder with its state directory (`removeTaildropFolders`, `RemoveAll` from the root on `taildrop_dir`) — `taildrop_dir` opened as in §5.1 step 1;
  - §6.
  The daemon's state directories (`<tailscale_dir>`, its own files) are root's and keep their own code.

## 6. Root's files in the daemon's layout

On every start of the daemon, before the core starts, the daemon gives the root's files and folders of its own Taildrop layout to `taildrop_owner`. There is no marker: the same walk handles files received by earlier versions, files written by an older binary after a rollback of `lxd update`, and a `taildrop_owner` changed between starts (root's files only).

- **Where.** Only the daemon's layout, for the nodes of the active and last-good config:
  - `<taildrop_dir>/<node name>` of a node without an explicit `taildrop_directory`;
  - the old default `<tailscale_dir>/<node>/taildrop`.
  Not: `taildrop_dir` itself, a connection's explicit folder (`/etc`, `/home/alice/Downloads`), nested folders.
- **What.** The folder, when it is a real directory and root's; the files directly in it (no recursion) that are regular, root's and have one link. Links, FIFOs, nested folders, files of other owners and files with more than one link are untouched; a skipped file gets one `WARN` with the reason.
- **How.** Through §5: the parent opened, the folder opened as the entry itself, each file opened from it as the entry itself; `fchown` and `fchmod` (`0700`/`0600`, `0750`/`0640` with a group) by the descriptor. Nothing is moved or deleted.
- **Log.** One line only when something changed: `INFO lxd: Taildrop: 3 received files and 1 folder in <path> given to nobody`, one line per folder. An error on a file is a `WARN` on that file and does not stop the start.
- **Between starts** a root's file in a Taildrop folder is not trusted (§5.2) and a root's folder is not opened (§5.1): only root could have made them, and the next start gives them away.
- **Cost.** A few folders, no recursion, one `Lstat` and one open per file.

## 7. What changes against upstream

- Under the daemon: received files, partial files and markers are created with `0600` instead of `0666` (minus the umask) and belong to `taildrop_owner` instead of root; a file is used only as the entry itself (regular, one link, not a link), a read does not block on a FIFO; the folder is opened from its parent as the entry itself.
- Outside the daemon (libbox, the CLI) nothing changes: the six `// lx:` lines make the upstream calls.
- Why: §1. How it reaches users: release lx.53, together with [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md); files received by earlier versions in the old default `<node state directory>/taildrop` get the new owner on the first start (§6).

## 8. Edge cases

- **Other services as `nobody`.** On many systems several daemons run as `nobody`. Where the files are reachable (§3: `taildrop_owner` set explicitly, an explicit `taildrop_dir` or connection folder in a reachable place), each of them can read and replace the received files. They cannot redirect the core's writes outside the folder (§5) and cannot make root run the files. For isolation set a separate user in `taildrop_owner`. The documentation for users says the same.
- **The launcher reads received files** through the core's API (root), so neither the owner nor the modes limit it.
- **A partial file left root's** (an earlier version, a rollback) in the daemon's layout is given to `taildrop_owner` by §6 on the next start, then resumed. One that §6 skipped is refused on resume; the sender starts over.
- **A connection folder inside the node's state directory** works, but `taildrop_owner` cannot reach it: `<tailscale_dir>` is root's `0700`.
- **`hooks.unsafe_skip_owner_check: true`** turns the hooks' gate off; received files still cannot reach `<state_dir>/hooks` (§4.1, §4.3).
- **Received files on another file system** than the rest: nothing changes; `nlink == 1` holds there too.
- **A file system without owners** (`vfat`, `exfat`, `ntfs` on a USB disk): every file shows the owner of the mount, and `fchown` fails or does nothing. The daemon sees it on the folder it creates or opens (after `fchown` the folder does not belong to `taildrop_owner`): for `taildrop_dir` — the fallback, for a connection's folder — Taildrop of the node off, with `WARN lxd: tailscale.taildrop_dir <path>: the file system does not keep owners (vfat); received files cannot belong to nobody. Mount it with uid=<uid>,gid=<gid> of taildrop_owner, or set another tailscale.taildrop_dir`. Mounted with that `uid=`, every file is the owner's and Taildrop works there.
- **A FIFO, a socket or a device** in a Taildrop folder: not listed in the inbox (upstream lists regular files only), refused on any open.
- **No user `nobody`** on the system (minimal images): uid and gid `65534` are used, with a `WARN`.
- **The fallback `<state_dir>/taildrop` fails §4.2 itself** (a `<state_dir>` under a user's directory): there is no further fallback; Taildrop is off with a `WARN`, the daemon starts.
- **Root's folders in `taildrop_dir` of nodes in neither config**: §6 does not give them away; the core never opens them; they go with the node's state directory (176 cleanup, `RemoveAll` does not depend on the owner).
- **A rollback of `lxd update`**: the old binary writes new files as root into the folders of `taildrop_owner`; when the new version starts again, §6 gives them to `taildrop_owner`.
- **`taildrop_owner` changed between starts**: §6 gives root's files and folders to the new owner. Folders and files of the previous owner are not root's and stay as they are: §5.1 refuses such a folder, Taildrop of the node is off with a `WARN`, and the operator gives the folder to the new owner (`chown -R <new owner> <folder>`) or removes it.
- **`taildrop_owner` changes** while the daemon runs: it takes effect on the next start, like every key of `daemon.json`.

## 9. Tests

`common/lxtaildrop/` (no tag), `lxd/` with `with_lxd`, `protocol/tailscale/` with `with_tailscale`; unix; the owner tests run as root (`os.Geteuid() == 0`, skipped otherwise, lx-ci runs as an unprivileged user, so a `sudo go test` step for `common/lxtaildrop/` and the owner tests of `lxd/` is added to it).

- **Links at files**: a link in place of a partial file (to a file outside the folder and to a received file of the same folder); a link in place of a finished file at download and at the checksum — nothing outside the entry is written, truncated, read or re-owned, the operation fails.
- **A link in place of a node's folder** inside `taildrop_dir` (to `/etc`-like test directory outside and to another node's folder) — receive, download, deletion and the Taildrop term all fail; nothing where the link points changes.
- **Hard link**: a hard link to a file outside under a partial file's name and under a received file's name — not truncated, not read, not re-owned.
- **FIFO** under a received file's name and a partial file's name — the download, the checksum and the resume return an error without blocking.
- **Owners and modes** of every object of §3, with and without a group, under umask `000`; `<temp>/sing-box-lxd` `0700` by default and `0755` with the key set.
- **The partial file is created with `0600`**: no moment with another mode (the mode at creation is checked before `fchmod`).
- **`taildrop_owner`**: `root`, uid `0`, a user that does not exist, a group that does not exist — `nobody` (the primary group) and the `WARN` text; a non-root daemon — the key ignored, its `WARN`.
- **Overlaps of §4.1**, each one: equal, containing, inside — the start refused with its text; `taildrop_dir` inside `<state_dir>` and the fallback — allowed.
- **Overlaps of §4.3**, each one: `422` with its text; strictly inside the node's own state directory — allowed; equal to it — `422`.
- **§4.2**: a parent owned by another user; root's and group-writable; root's with the sticky bit — allowed; `/tmp` on macOS through `/private/tmp` — the checks see the resolved path, the default works.
- **Resolved overlaps (§4.4)**: `taildrop_dir` given through a link to `<state_dir>/hooks` — refused.
- **Links on the way (§4.4)**: a link of another user under a sticky parent (`/tmp/sing-box-lxd → <dir>`) — the fallback with its `WARN`; the same in a connection's path — Taildrop of the node off; a link of root (macOS `/tmp`) — followed.
- **Deeper inside `taildrop_dir`**: `taildrop_directory` `<taildrop_dir>/a/b` — Taildrop of the node off with its `WARN`.
- **§4.3 rule 1**: an existing explicit folder of root — Taildrop of the node off, the folder unchanged; one created by the daemon — `taildrop_owner`.
- **§6**: root files `0644` in `<taildrop_dir>/<node>` and in `<node state directory>/taildrop` — after a start the new owner and mode, one `INFO` line; a second start changes nothing and writes no line; a link, a FIFO, a file with two links, a nested folder — untouched; a root file in an explicit folder (`taildrop_directory` elsewhere) and in a node folder of a node with an explicit `taildrop_directory` — untouched; a root file written between two starts (a rollback) — given away on the next start; a root's `taildrop_dir` — not taken over, the fallback with its `WARN`.
- **The hooks' gate** rejects a received file put into `<state_dir>/hooks`.
- **The Taildrop term** with the node's folder replaced by a link after the file was seen — the deletion does not leave the folder.
- **Without the daemon**: no file manager of the daemon — the folder and the files are opened exactly as upstream.
- **The daemon's file manager**: a path that is not registered goes to the wrapped manager unchanged (libbox's base path, the `SUDO_UID` owner); a folder whose Taildrop is off — `MkdirAll` succeeds, the endpoint starts, every opening fails with the reason.
- **A resend**: a partial file that fails the checks (a link, two links, a FIFO) — removed as an entry and created anew, the receive works; a link in place of the final name at the comparison — the next name, the receive works.
- **Links in the path (§4.4)**: a link of another user inside the target of a root's link — refused; more than 40 links — refused.
- **A file system without owners**: a `vfat` image mounted without `uid=` — the fallback with its `WARN`; with `uid=` of the owner — works.
- **A folder created now** whose `fstat` shows another owner than the daemon — not given away, refused.
- **`taildrop_owner` as a number** — taken without a lookup.
- **Windows**: a set key gives its `WARN`; files are written as before; a reparse point in place of a file is refused.

## 10. Files

- `common/lxtaildrop/` (new): the owner and modes, the opening of a folder (§5.1) and of a file (§5.2); `_unix.go` and `_windows.go` for the owner, the link count and the checks.
- `lxd/taildrop_fs.go` (new): the daemon's file manager (§5.3), put into the core's context in `lxd/daemon.go`.
- `protocol/tailscale/taildrop.go`: the six one-line `// lx:` replacements of §5.3.
- `lxd/taildrop_owner.go` (new, `+_unix.go`, `_other.go`): the key, §4.2, §6.
- `lxd/dirs.go`: the overlap checks on resolved paths (§4.1, §4.4), the owner of `taildrop_dir`, the mode of `<temp>/sing-box-lxd`.
- `lxd/tailscale_path.go`: the `422` of §4.3, the registration of folders, `prepareNodeDirs` through the helper.
- `lxd/tailscale_taildrop.go`, `lxd/tailscale_gc.go`: the openings through the helper.
- `lxd/daemonconfig.go`: the key `tailscale.taildrop_owner`.
- `.github/workflows/lx-ci.yml`: `common/lxtaildrop/` in the list of tested packages (lx-ci tests only the packages it names) and the `sudo` step of §9.
- `docs-lx/lxd-daemon.md` and `.ru.md`: the key, the owners, the note on other services as `nobody` (§8), the examples of §4.3.

## 11. Owner's answers

The questions of the draft are closed by the owner on 2026-12-10 ([HISTORY](HISTORY.md)):

1. **A daemon that does not run as root**: the key has no effect, a `WARN`, files belong to the daemon's user (§2).
2. **A root's `taildrop_dir` left by a build of 180**: 180 and 181 ship in one release (lx.53); the daemon does not take over folders made by a build of 180, the test machines are fixed by hand (§4.2).
3. **`taildrop_owner` changed between starts** and 5. **files written by an older binary**: no marker; §6 runs on every start in the daemon's layout.
4. **A folder in a user's home** does not work (§4.3): files reach a user through the launcher.
