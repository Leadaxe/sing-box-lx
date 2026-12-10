# SPEC: 181 — LXD_TAILDROP_FILE_OWNER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — files received over Taildrop under the daemon are not root's: their own owner, `0600`, written only inside the Taildrop directory |
| Status | D (draft) — owner's decisions 2026-12-10 ([HISTORY](HISTORY.md)); to be shown to the owner, no code |
| Branch | `lx` |
| Build tag | `with_lxd` (the daemon), `with_tailscale` (the core's Taildrop, one `// lx:` block per write) |
| Related | [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (`tailscale.taildrop_dir`, the placement check, the fallback), [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (the Taildrop term), [135](../135-LXD_HOOKS/SPEC.md) (the hooks' owner gate), [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) §4 (the sender of a file) |

## 1. Threat

The daemon runs as root, and the core runs inside it. A peer of the tailnet sends a file over Taildrop; the core writes it, and the file belongs to root. A root-owned file that no one else can write passes every check of the form "owned by root and not writable by others", the one the hooks' gate of [135](../135-LXD_HOOKS/SPEC.md) makes among them. If any path ever lets a file from the Taildrop directory be included, sourced or run, the sender's bytes run with root's trust. The `x` bit protects nothing: `sh file` runs a file without it.

The goal: a received file is never root's. It belongs to a separate unprivileged owner, has `0600`, and the core writes it only inside the Taildrop directory, through links neither the sender nor that owner can redirect.

## 2. `tailscale.taildrop_owner`

A new key in `daemon.json` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §2):

| Value | Meaning |
|---|---|
| absent | `nobody`, its primary group |
| `"user"` | that user, its primary group |
| `"user:group"` | that user and that group |

- A name or a number is accepted for either part.
- `root`, uid `0` or a user that does not exist → `nobody` and one `WARN`, the daemon starts: `WARN lxd: tailscale.taildrop_owner "root": received files must not belong to root; they belong to nobody` / `… "alice": no such user; …`. A group that does not exist → the user's primary group and a `WARN`.
- macOS: `nobody` as well (uid `-2`), group `nobody`.
- Windows: the key has no effect; files get the ACL of the daemon's other files ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §7.4). A set key gives `WARN lxd: tailscale.taildrop_owner has no effect on Windows`.
- With a group the modes open to it: `0750` directories, `0640` files; without, `0700` and `0600`.

## 3. Owners and modes

| Object | Owner | Mode |
|---|---|---|
| directories the daemon creates above `taildrop_dir` (`/tmp/sing-box-lxd`) | root | `0755` |
| `taildrop_dir` | `taildrop_owner` | `0700` (`0750` with a group) |
| a connection's folder `<taildrop_dir>/<name>` | `taildrop_owner` | `0700` (`0750`) |
| received files, partial files (`*.partial`), deletion markers (`*.deleted`) | `taildrop_owner` | `0600` (`0640`) |

The directories above `taildrop_dir` stay root's: an owner of a directory can replace its entries, and the owner of `/tmp/sing-box-lxd` could put a link in place of `taildrop_dir`.

## 4. How the core writes

- The daemon tells the core in-process: an lx file of `protocol/tailscale` holds the Taildrop root (`taildrop_dir`), the owner and the modes, set by the daemon before the core starts. Outside the daemon (libbox, the CLI) nothing is set and the core behaves as upstream, except the mode of §8.
- **The folder.** A connection's folder inside `taildrop_dir` is opened from an `os.Root` on `taildrop_dir`, then `Root.OpenRoot(<name>)`. Today the core opens it by its full path (`filemanager.OpenRoot(m.directory)`), which follows a link at the last component: the owner of `taildrop_dir` could swap the folder for a link to `/etc`. A folder set outside `taildrop_dir` (allowed, [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6) is opened from a root on its parent, and the parent must pass the check of §5 on apply, else `422`.
- **A file.** Every create goes through the opened root (`os.Root` does not leave it). Right after the open, by the descriptor: `fstat` — a regular file, one link (`nlink == 1`), owner `taildrop_owner` or root; otherwise the file is closed untouched (no truncate, no write) and the receive fails. Then `fchown` and `fchmod` on the same descriptor, never by name.
- The link count check is added by this spec: `os.Root` stops symbolic links, not hard ones. The owner of `taildrop_dir` can make a hard link to a root file of the same file system under a partial file's name; a resumed receive would truncate it and `fchown` would hand it over.
- **A folder the core creates** (`MkdirAll` when the folder is gone while the core runs) is opened by its root right after, `fchown`/`fchmod` by the descriptor.
- The two writes of the core are `protocol/tailscale/taildrop.go`: the partial file (`root.OpenFile(partialName, O_CREATE|O_RDWR, 0o666)`) and the deletion marker (`root.OpenFile(… taildropDeletedSuffix, O_CREATE|O_WRONLY, 0o666)`). Each gets one `// lx:` block calling the lx file; the opening of the folder gets one more.

## 5. Placement check

[180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2 step 5 changes:

- Under `<temp>`: every directory the daemon creates or finds between `<temp>` and `taildrop_dir` must be root's, a directory, not a link, not writable by group or others; `taildrop_dir` itself must be `taildrop_owner`'s or root's (root's = left by an earlier version, given to `taildrop_owner` by the descriptor).
- An explicit `taildrop_dir`: every existing directory above it, up to `/`, must be root's and not writable by group or others, **unless it has the sticky bit and is root's** (`/tmp` is `1777`: others can write, but not replace what they do not own).
- A failed check is not a refusal: Taildrop goes to the fallback with a `WARN` naming the directory, what is wrong with it (owner `uid N (name)`, a link to where, a file in place of a directory, writable by others) and what to do — as in [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.2.

## 6. Overlaps

- `taildrop_dir` must not be equal to, contain or lie inside: `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the directory of the `sing-box` executable. A violation refuses the start: `lxd: daemon.json: tailscale.taildrop_dir <path> must not overlap <key> <path>: received files would land among the daemon's own`.
- The fallback `<state_dir>/taildrop` of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) lies inside `<state_dir>` and contradicts this rule; see §12, question 1.
- A connection's explicit `taildrop_directory` in any of these places or inside them → the config is rejected (`422`): `tailscale "<tag>": taildrop_directory <path> lies in <key> <path>`. This is the one exception to "a path the config sets is kept" ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6), and it changes a row of that table: a `taildrop_directory` strictly inside the node's state directory, accepted there without a warning, now lies in `tailscale.dir` and is rejected; see §12, question 2.

## 7. Files received before the update

A one-time change of owner and modes at the boundary of the old and the new version:

- On the first start of this version the daemon walks the Taildrop folders of the nodes of the active and last-good config, including the old default `<node directory>/taildrop`, and gives every received file and folder there `taildrop_owner` and `0600`/`0700` (`0640`/`0750` with a group). Nothing is moved or deleted.
- Through `os.Root` and by the descriptor (`fchown`/`fchmod`); links are neither followed nor changed; a file with more than one link is skipped with a `WARN`.
- Done = a marker `<state_dir>/taildrop_owner.done` (`0600`); the walk does not run again. One line `INFO lxd: Taildrop: <n> received files given to <owner>`; an error on a file is a `WARN` on that file and does not stop the start.

## 8. What changes against upstream

- Received files, partial files and markers are `0600` instead of `0666` (minus the umask) — always, with or without the daemon; under the daemon they belong to `taildrop_owner` instead of root.
- The connection's folder is opened from its parent, not by the full path.
- An existing file is used only if it is a regular file with one link.
- Why: §1. How it reaches users: the next release; files received before it get the new owner on the first start (§7).

## 9. Edge cases

- **Other services as `nobody`.** On many systems several daemons run as `nobody`; each of them can read and replace the received files. They cannot redirect the core's writes outside `taildrop_dir` (§4) and cannot make root run the files. A separate user is set with `taildrop_owner`.
- **The launcher reads received files** through the core's API (root), so the owner does not limit it.
- **A partial file left root's by an earlier version** is accepted once (owner root, one link) and given to `taildrop_owner` on resume.
- **`taildrop_owner` changed between starts**: new writes get the new owner; files already received keep the old one; the §7 walk does not run again.

## 10. Tests

`lxd/` with `with_lxd`, `protocol/tailscale/` with `with_tailscale`; unix, the owner tests as root (`os.Geteuid() == 0`, skipped otherwise, run in lx-ci's container).

- A link in place of a partial file; a link in place of a finished file; a hard link to a file outside under a partial file's name — nothing outside `taildrop_dir` is written, truncated or re-owned.
- A link in place of a connection's folder inside `taildrop_dir` — the receive fails, nothing is written where it points.
- The owner and the mode of every object of §3, with and without a group, under umask `000`.
- `root` as `taildrop_owner`, uid `0`, a user that does not exist, a group that does not exist — `nobody` (the primary group) and the `WARN` text.
- Every overlap of §6, one by one: the start refusal; the same as a connection's `taildrop_directory` — `422`.
- The hooks' gate rejects a received file put into `<state_dir>/hooks`.
- §7: root files `0644` before the first start — after it the new owner and mode, the marker is there; a second start changes nothing; a link in the old folder is untouched.
- Windows: a set key gives its `WARN`, files are written as before.

## 11. Files

- `lxd/dirs.go` and a new `lxd/taildrop_owner.go` (+`_unix.go`, `_other.go`): the key, the checks, the walk of §7.
- `protocol/tailscale/taildrop_owner_lx.go` (new, `with_tailscale`): the setter, the open of the folder, the check and `fchown`/`fchmod` of a file.
- `protocol/tailscale/taildrop.go`: three `// lx:` blocks (the folder, the partial file, the marker).

## 12. Open questions

1. **The fallback inside `<state_dir>`.** [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) sends Taildrop to `<state_dir>/taildrop` when the default cannot be trusted; §6 forbids `taildrop_dir` inside `<state_dir>`. Recommended: keep exactly `<state_dir>/taildrop` as the one allowed place inside `<state_dir>` (the state directory is root's `0700`, so no unprivileged process reaches it, and nothing reads files from it but the Taildrop API); every other path inside `<state_dir>` is refused.
2. **`taildrop_directory` inside the node's state directory.** Older launchers wrote `<node>/taildrop`; under §6 such a config gets `422` after the update. Recommended: reject as decided, and name the case in the changelog; the launcher 2.4.8 no longer writes the key.
3. **The link-count rule** of §4 is beyond the brief: recommended to keep — without it the owner of `taildrop_dir` can hand a root file of the same file system over to itself.
4. **The parent of an explicit connection folder** outside `taildrop_dir` (§4): recommended `422` when the parent fails §5, rather than a fallback — a connection's path is not the daemon's to move.
