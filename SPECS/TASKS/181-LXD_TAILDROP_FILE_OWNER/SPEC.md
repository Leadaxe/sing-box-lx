# SPEC: 181 — LXD_TAILDROP_FILE_OWNER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — files received over Taildrop under the daemon are not root's: their own owner, `0600`, opened only inside the Taildrop folders and never through a link |
| Status | D (draft) — owner's decisions and review fixes of 2026-12-10 ([HISTORY](HISTORY.md)); to be shown to the owner, no code |
| Branch | `lx` |
| Build tag | `with_lxd` (the daemon); the shared helper `common/lxtaildrop` has no tag; `protocol/tailscale/taildrop.go` (`with_tailscale`) calls it from `// lx:` lines |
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

- A name or a number is accepted for either part.
- `root`, uid `0`, or a user that does not exist → `nobody` and one `WARN`, the daemon starts:
  - `WARN lxd: tailscale.taildrop_owner "root": received files must not belong to root; they belong to nobody`
  - `WARN lxd: tailscale.taildrop_owner "alice": no such user; received files belong to nobody`
- A group that does not exist → the user's primary group and a `WARN`: `WARN lxd: tailscale.taildrop_owner "alice:media": no such group; the group is alice's primary group`.
- macOS: `nobody` as well (uid `-2`, group `nobody`).
- Windows: the key has no effect; files get the ACL of the daemon's other files ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.4). A set key gives `WARN lxd: tailscale.taildrop_owner has no effect on Windows`.
- A daemon that does not run as root (macOS `install-user`, a console run as a user): the key has no effect, files belong to the daemon's user as in [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md); "root" in §4.2 means the daemon's user. A set key gives `WARN lxd: tailscale.taildrop_owner has no effect: the daemon does not run as root`. See §11, question 1.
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
| `<state_dir>/taildrop_owner.done` (§6) | root | `0600` |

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

Every directory above the checked folder, from `/` down, after links are resolved (§4.4), must be one of:

- root's and writable only by root (no `w` for group and others);
- root's with the sticky bit (`/tmp` is `1777`: others create entries in it but cannot replace root's).

Any root-owned sticky directory qualifies, not only `/tmp`. Where the rule applies:

- **`taildrop_dir`**: the directories above it, at start. A failure is not a refusal: Taildrop goes to `<state_dir>/taildrop` with one `WARN` naming the directory, what is wrong with it, and what to do:
  - `WARN lxd: tailscale.taildrop_dir /srv/x/taildrop: /srv/x belongs to uid 1000 (alice), mode 0755; every directory above the Taildrop folder must be root's and writable only by root, or root's with the sticky bit. Taildrop goes to <state_dir>/taildrop. Give /srv/x to root (chown root /srv/x) or set another tailscale.taildrop_dir`
  - `WARN lxd: tailscale.taildrop_dir /srv/x/taildrop: /srv/x is root's, mode 0775, writable by its group; … Remove the write bit (chmod go-w /srv/x) or set another tailscale.taildrop_dir`
- **A connection's explicit folder** (§4.3): the directories above its parent, on the check before an apply, the apply, a rollback and a start with last-good. A failure gives a `WARN` and Taildrop of that node stays off (§5.1); the config is applied.

This rule replaces the check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 for the directories above `taildrop_dir`; the rest of step 5 (not a file, the fallback) stays, and a link on the way is judged by §4.4.

`taildrop_dir` itself: the daemon creates a missing one (`Mkdir` from its parent, given to `taildrop_owner` by the descriptor). An existing one must belong to `taildrop_owner`, except the daemon's own paths left root's by the build of 180 — the default `<temp>/sing-box-lxd/taildrop` and the fallback `<state_dir>/taildrop` — which §6 gives to `taildrop_owner`. Any other existing `taildrop_dir` that is not `taildrop_owner`'s — the fallback and `WARN lxd: tailscale.taildrop_dir <path> belongs to uid 0 (root), not to taildrop_owner nobody; the daemon does not take over an existing folder. Taildrop goes to <state_dir>/taildrop. Give it to nobody (chown nobody <path>) or remove it`. See §11, question 2.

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

1. **An existing folder is not taken over.** The folder is either created now — `Mkdir` from the opened parent succeeds (no `EEXIST`), and the new folder is given to `taildrop_owner` by its descriptor — or it already belongs to `taildrop_owner`. Otherwise Taildrop of the node stays off: `WARN lxd: tailscale "<tag>": taildrop_directory <path> belongs to uid 0 (root), not to taildrop_owner nobody; the daemon does not take over an existing folder. Taildrop of this node is off: give it to nobody (chown nobody <path>) or remove it`. The one exception is §6: the old default `<node state directory>/taildrop`.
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

- Every check of §4.1–§4.3 and every overlap check of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 runs on paths with links resolved: the longest existing prefix of the path is resolved (`filepath.EvalSymlinks`), the missing rest is appended. On macOS `/tmp` is `/private/tmp`, and the checks see `/private/tmp`.
- A link met on the way is followed only when it belongs to root (on unix; the rule `trustedSymlink` of `lxd/tailscale_state_unix.go`, as for the Tailscale zone). A link of another user fails the check like a directory of another user: in a sticky `/tmp` anyone can put `/tmp/sing-box-lxd → /etc`, and after resolution the chain `/`, `/etc` would pass §4.2. For `taildrop_dir` — the fallback and a `WARN` naming the link and its owner; for a connection's folder — Taildrop of the node off with a `WARN`. Windows: a reparse point on the way fails the check.
- After the start checks the daemon uses only the resolved `taildrop_dir` (and the other three directories): it goes into the core's config for nodes without `taildrop_directory`, into `/admin/info`, into the comparisons with a connection's `taildrop_directory`, and into §5.
- A connection's `taildrop_directory` stays in the core's config as set (180 §6); the daemon resolves it for the checks and registers the resolved parent for §5.1.
- Case is ignored on macOS and Windows, as in [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3.2.

## 5. Opening a folder and a file

One helper, package `common/lxtaildrop` (new, no build tag), does every opening of a Taildrop folder and of a file in it, for the core and for the daemon. No other code opens them by name.

### 5.1 A folder

Under the daemon (a policy is set, §5.3):

1. The folder must be registered by the daemon: it passed §4.1–§4.3 on this apply. The path the core has (`m.directory`, made absolute against the process's working directory) is looked up; an unregistered folder → `taildrop: <path> is not a Taildrop folder approved by the daemon`.
2. The parent is opened by its resolved path (`os.OpenRoot`) and checked to be the entry itself: `Lstat` of the path is a directory, not a link, and the same file (`os.SameFile`: device and inode) as the opened root's `"."`.
3. When the caller creates (the receive): `Mkdir(<name>, 0o700)` from the opened parent. Success = created now; `EEXIST` = existed.
4. The folder is opened from the parent (`Root.OpenRoot(<name>)`) and checked the same way: `Lstat` of the name from the parent, taken after the open, is a directory, not a link, and the same file as the opened folder's `"."`. `os.Root` follows a link that stays inside the root, so a folder replaced by a link to another node's folder is refused here.
5. Created now → `fchown` to `taildrop_owner` and `fchmod` by the descriptor of the folder. Existed → it must belong to `taildrop_owner`; a folder of root or of anyone else is refused (except §6).
6. The result is a `*filemanager.Root` around the opened folder, so the callers in `taildrop.go` keep their signatures.

A refused folder: a receive fails (the peer gets an error status from the core's `handlePeerRequest`, as for any write error), the inbox is empty, an open or a deletion through the API returns the error. The daemon logs the reason once per apply (§4.2, §4.3).

Outside the daemon (libbox, the CLI) no policy is set: the folder is created and opened as upstream does (`filemanager.MkdirAll`, `filemanager.OpenRoot`), which keeps libbox's base path and the `SUDO_UID` owner of `cmd/sing-box`.

### 5.2 A file

Every file is opened from an opened folder, and right after the open, by the descriptor:

- a regular file, one link (`nlink == 1`), and the same file as `Lstat` of the name taken after the open (a link in place of the file, even to a file of the same folder, is refused);
- under the daemon: owned by `taildrop_owner`. A file of root is not trusted: only §6 handles those;
- a file that fails is closed untouched: no truncate, no write, no read, and the operation fails.

The opens:

| Operation | How |
|---|---|
| a new partial file | `O_CREATE\|O_EXCL\|O_RDWR`, mode `0o600` at creation (no window before `fchmod`); `O_EXCL` does not follow a link at the name. Under the daemon then `fchown` to `taildrop_owner`, and `fchmod 0640` with a group |
| a partial file that exists (resume) | `O_RDWR\|O_NONBLOCK`, without `O_CREATE`; the checks above |
| a deletion marker (Windows only in practice) | `O_CREATE\|O_EXCL\|O_WRONLY`, `0o600`; `EEXIST` = the marker is already there |
| reading: the launcher's download, the checksums for the peer, the comparison of a received file with a partial one | `O_RDONLY\|O_NONBLOCK`, so a FIFO does not block the open; the checks above |

- `os.Root` stops symbolic links, not hard ones: `nlink == 1` stops a hard link to a file elsewhere on the same file system (read through the API or truncated on resume). `/tmp` on OpenWrt is a separate `tmpfs`, but `taildrop_dir` may be set elsewhere.
- Owner and mode are set by the descriptor (`File.Chown`, `File.Chmod`), never by name: `Root.Chown` and `Root.Chmod` by name are racy (Go's documentation of `os.Root`).
- Rename partial → final (`Root.Rename`) and removals (`Root.Remove`, `RemoveAll`) act on the entry and do not follow a link; they stay as they are.
- Windows: no owner and no link count in `os.FileInfo`; the checks there are "a regular file, not a reparse point".

### 5.3 The core and the daemon

- **The policy.** The daemon sets it in-process before the core starts and on every apply, rollback and start with last-good: `taildrop_owner` (uid, gid, whether a group is set) and the registered folders (§5.1). The core reads it through `common/lxtaildrop`; nothing in `protocol/tailscale` knows the daemon.
- **`protocol/tailscale/taildrop.go`** — every place that opens the folder or a file goes to the helper, each a one-line `// lx:` replacement of the call (line numbers of the current `lx`):

| Line | Today | Becomes |
|---|---|---|
| 177 `readDirectory`, 186 `start`, 292 `deleteExpired`, 809 `openFile`, 835 `deleteFile`, 991 `writePartialChecksums` | `filemanager.OpenRoot(m.ctx, m.directory)` | open the folder, no create |
| 450 + 455 `putFile` | `filemanager.MkdirAll(…, 0o700)` + `filemanager.OpenRoot(…)` | open the folder, create |
| 461 `putFile` | `root.OpenFile(partialName, O_CREATE\|O_RDWR, 0o666)` | the partial file |
| 864 `deleteFile` | `root.OpenFile(… taildropDeletedSuffix, O_CREATE\|O_WRONLY, 0o666)` | the marker |
| 598 `fileChecksum`, 818 `openFile`, 993 `writePartialChecksums` | `root.Open(name)` | reading |

  That is 12 places, not one: the core opens the folder anew in each operation. Each is one line, the call's arguments do not change, and the helper keeps the upstream behaviour when no policy is set — a merge of `upstream/stable` that touches these lines resolves by re-applying the same call.
- **The daemon's own operations** inside Taildrop folders go through the same helper:
  - the creation of node folders before the core starts (`prepareNodeDirs`, `lxd/tailscale_path.go:497`; today `mkdirPrivate`, which works by name: `Stat`, `Mkdir`, `Chmod`) — opening with create from the parent;
  - the Taildrop term (`openTaildropInbox`, `removeTaildropFile`) — opening the node's folder; through the core the deletion goes to `deleteFile` and its opening;
  - the removal of a node's folder with its state directory (`removeTaildropFolders`, `RemoveAll` from the root on `taildrop_dir`) — `taildrop_dir` opened as in §5.1 step 2;
  - §6.
  The daemon's state directories (`<tailscale_dir>`, its own files) are root's and keep their own code.

## 6. Files and folders left by earlier versions

The build of 180 created `taildrop_dir`, the nodes' folders and every received file as root's. On the first start of this version the daemon gives them to `taildrop_owner`, once:

- **Where.** Only:
  - `taildrop_dir` itself, when it is the default `<temp>/sing-box-lxd/taildrop` or the fallback `<state_dir>/taildrop`;
  - `<taildrop_dir>/<node name>` of the nodes of the active and last-good config;
  - the old default `<node state directory>/taildrop` of the same nodes.
  Not: a connection's explicit folder elsewhere (`/etc`, `/home/alice/Downloads`), an operator's `taildrop_dir`, nested folders.
- **What.** The folder, when it is a real directory and root's; the files directly in it (no recursion) that are regular, root's and have one link. Links, FIFOs, nested folders, files of other owners and files with more than one link are untouched; a skipped file gets one `WARN` with the reason.
- **How.** Through §5: the parent opened, the folder opened as the entry itself, each file opened from it as the entry itself; `fchown` and `fchmod` (`0700`/`0600`, `0750`/`0640` with a group) by the descriptor. Nothing is moved or deleted.
- **Done** = the marker `<state_dir>/taildrop_owner.done` (`0600`) with the uid and gid it gave the files to; the walk does not run again. One line `INFO lxd: Taildrop: <n> received files and <m> folders given to nobody`; an error on a file is a `WARN` on that file and does not stop the start.
- **After the marker** a root's file in a Taildrop folder is not trusted (§5.2), a root's folder is not opened (§5.1): only root could have made them.
- **`taildrop_owner` changed between starts** (the marker's uid and gid differ): the walk runs again over the same places, from root or from the previous owner to the new one, and rewrites the marker. See §11, question 3.

## 7. What changes against upstream

- Received files, partial files and markers are created with `0600` instead of `0666` (minus the umask) — always, with or without the daemon.
- A file is used only as the entry itself: regular, one link, not a link; a read does not block on a FIFO — always.
- Under the daemon: files and folders belong to `taildrop_owner` instead of root; the folder is opened from its parent and only when the daemon approved it.
- Why: §1. How it reaches users: the next release; files received before it get the new owner on the first start (§6).

## 8. Edge cases

- **Other services as `nobody`.** On many systems several daemons run as `nobody`. Where the files are reachable (§3: `taildrop_owner` set explicitly, an explicit `taildrop_dir` or connection folder in a reachable place), each of them can read and replace the received files. They cannot redirect the core's writes outside the folder (§5) and cannot make root run the files. For isolation set a separate user in `taildrop_owner`. The documentation for users says the same.
- **The launcher reads received files** through the core's API (root), so neither the owner nor the modes limit it.
- **A partial file left root's by an earlier version** is given to `taildrop_owner` by §6, then resumed. One that §6 skipped is refused on resume; the sender starts over.
- **A connection folder inside the node's state directory** works, but `taildrop_owner` cannot reach it: `<tailscale_dir>` is root's `0700`.
- **`hooks.unsafe_skip_owner_check: true`** turns the hooks' gate off; received files still cannot reach `<state_dir>/hooks` (§4.1, §4.3).
- **Received files on another file system** than the rest: nothing changes; `nlink == 1` holds there too.
- **A FIFO, a socket or a device** in a Taildrop folder: not listed in the inbox (upstream lists regular files only), refused on any open.
- **No user `nobody`** on the system (minimal images): uid and gid `65534` are used, with a `WARN`.
- **The fallback `<state_dir>/taildrop` fails §4.2 itself** (a `<state_dir>` under a user's directory): there is no further fallback; Taildrop is off with a `WARN`, the daemon starts.
- **Root's folders in `taildrop_dir` of nodes in neither config**: §6 does not give them away; the core never opens them; they go with the node's state directory (176 cleanup, `RemoveAll` does not depend on the owner).
- **A rollback of `lxd update` after §6**: the old binary writes new files as root into the folders of `taildrop_owner`; after the update comes back, the marker is there and those files are refused (§5.2). See §11, question 5.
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
- **§6**: root files `0644` before the first start in `<taildrop_dir>/<node>` and in `<node state directory>/taildrop` — after it the new owner and mode, the marker with uid and gid; a second start changes nothing; a link, a FIFO, a file with two links, a nested folder — untouched; a root file in an explicit folder (`taildrop_directory` elsewhere) — untouched; a changed `taildrop_owner` — the walk runs again.
- **The hooks' gate** rejects a received file put into `<state_dir>/hooks`.
- **The Taildrop term** with the node's folder replaced by a link after the file was seen — the deletion does not leave the folder.
- **Without the daemon**: no policy — the folder is opened as upstream, files are `0600`, a link and a hard link are still refused.
- **Windows**: a set key gives its `WARN`; files are written as before; a reparse point in place of a file is refused.

## 10. Files

- `common/lxtaildrop/` (new): the policy, the opening of a folder (§5.1) and of a file (§5.2); `_unix.go` and `_windows.go` for the owner, the link count and the checks.
- `protocol/tailscale/taildrop.go`: the 12 one-line `// lx:` replacements of §5.3.
- `lxd/taildrop_owner.go` (new, `+_unix.go`, `_other.go`): the key, §4.2, §6.
- `lxd/dirs.go`: the overlap checks on resolved paths (§4.1, §4.4), the owner of `taildrop_dir`, the mode of `<temp>/sing-box-lxd`.
- `lxd/tailscale_path.go`: the `422` of §4.3, the registration of folders, `prepareNodeDirs` through the helper.
- `lxd/tailscale_taildrop.go`, `lxd/tailscale_gc.go`: the openings through the helper.
- `lxd/daemonconfig.go`: the key `tailscale.taildrop_owner`.
- `.github/workflows/lx-ci.yml`: `common/lxtaildrop/` in the list of tested packages (lx-ci tests only the packages it names) and the `sudo` step of §9.
- `docs-lx/lxd-daemon.md` and `.ru.md`: the key, the owners, the note on other services as `nobody` (§8), the examples of §4.3.

## 11. Open questions

1. **A daemon that does not run as root** (macOS `install-user`, a console run). It cannot give files to another user, and §4.2 "root's" fails on the user's own `$TMPDIR`. Recommended: the key has no effect there with a `WARN`; "root" in §4.2 means the daemon's user; files belong to that user, as in 180.
2. **An operator's `taildrop_dir` left root's by the build of 180.** §4.2 and §6 do not give an existing folder that is not the daemon's own path to `taildrop_owner`, so after the update Taildrop goes to the fallback with a `WARN` that names the `chown`. Recommended: keep — the daemon cannot tell a folder it created from `/etc`; the operator who set the path runs one command.
3. **`taildrop_owner` changed between starts.** Recommended: §6 runs again from root or the previous owner to the new one (the marker keeps uid and gid). Without it the folders of the previous owner are refused by §5.1 and Taildrop stops until the operator changes the owners by hand.
4. **A folder in a user's home** (§4.3, the example `/home/alice/Downloads/inbox`) never works: `/home/alice` is the user's, and §4.2 checks every directory above the parent. Recommended: keep — files reach a user through the launcher; a folder for direct access lies under a root-owned path (`/srv/<name>`).
5. **Files written by an older binary after §6** (a rollback of `lxd update`, a manual run of an older version). Recommended: the walk of §6 runs on every start over the same places; it is cheap (a few folders, no recursion) and changes only root's regular single-link files, which after the marker only root can have made. The marker then only keeps the uid and gid for question 3.
