# SPEC: 176 — LXD_TAILSCALE_STATE_GC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the daemon owns the Tailscale state directories: it provides the path and it cleans up |
| Status | I (implemented). List and deletion by name shipped in `v1.14.7-lx.50`. The 2026-12-07 revision (path substitution, automatic cleanup, `touch`, deletion by tag) is approved by the owner and shipped in `v1.14.8-lx.51`. The 2026-12-10 revision (the zone is `tailscale.dir`, explicit paths are kept with a warning, `tailscale.state_gc`, relative paths from the core's directory; [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)) is approved by the owner and shipped in `v1.14.8-lx.53` |
| Branch | `lx` |
| Build tag | `with_lxd`; package `lxd/` |
| Source | Launcher 2.4.8: in daemon mode the tailscale state directories are created by the daemon's user (root, SYSTEM), and the launcher cannot delete them; AI PM request 2026-12-07; owner's decisions 2026-12-07 ([HISTORY](HISTORY.md)) |

The cleanup rules with invariants and traces are in [ALGORITHM.md](ALGORITHM.md).

## Contents

- [1. Problem](#1-problem)
- [2. The daemon zone](#2-the-daemon-zone)
- [3. Path substitution](#3-path-substitution)
- [4. Routes](#4-routes)
- [5. Busyness](#5-busyness)
- [6. Automatic cleanup](#6-automatic-cleanup)
- [6a. Retention of incoming Taildrop](#6a-retention-of-incoming-taildrop)
- [7. Deletion without following symlinks](#7-deletion-without-following-symlinks)
- [8. Rejected options](#8-rejected-options)
- [9. Tests](#9-tests)

## 1. Problem

Under the daemon the core runs as root (SYSTEM), and the state directories of Tailscale nodes belong to it. Three problems follow:

- the launcher cannot delete the directory of a node that the user deleted: the directories of dead nodes pile up together with device keys;
- the directory path is written by the client. On macOS the launcher wrote the path into its own data folder, and root wrote into the user's directory;
- a node without `state_directory` lands in the shared `tailscale` directory, and a second such node overwrites the keys of the first.

## 2. The daemon zone

The daemon zone is `<tailscale_dir>`: the key `tailscale.dir` of `daemon.json`, `<state_dir>/tailscale` by default, served as `tailscale_dir` by `GET /admin/info` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3). A node's state lies in `<tailscale_dir>/<name>`: one directory per node, exactly one segment under the root. Outside this zone the daemon creates and deletes nothing; a path the config sets outside the zone is the user's and is kept (§3.2).

In classic mode (the core without the daemon) nothing changes: the path is set by the config, as in upstream.

## 3. Path substitution

### 3.1 When

The daemon stores and serves exactly the config text that the client sent: `active_sha256`, `last_good_sha256`, and the dump of the config and of last-good on disk are computed from it. The launcher compares `active_sha256` with its own config, and this check must not break.

The path is substituted into the copy that goes to the core, every time:

- when the config is checked before applying;
- when the core starts and reloads;
- on rollback to last-good;
- when the daemon starts after the machine reboots.

Substitution is a pure function of the config text, `<tailscale_dir>` and `<core_dir>`: the same config gives the same result, nothing has to be stored. The same function is used by the busyness check (§5), by cleanup (§6) and by the facts for hooks: all of them look at what the core will receive, not at the text that was sent.

### 3.2 What

For every endpoint with `type: tailscale`:

| In the config | The core gets | Log |
|---|---|---|
| `state_directory` not set | `<tailscale_dir>/<name from the tag>` | — |
| `state_directory` = `<tailscale_dir>/<one segment>` | as is | — |
| `state_directory` = any other path: outside the zone, the zone itself, deeper than one segment | as is | `WARN` |
| `taildrop_directory` not set | `<taildrop_dir>/<node name>` ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §6) | — |
| `taildrop_directory` inside `<taildrop_dir>` or strictly inside the node's state directory | as is | — |
| `taildrop_directory` = the node's state directory itself or a path containing it, or a path among the daemon's directories ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §4.3) | rejected (`422`) | — |
| `taildrop_directory` = any other path | as is | `WARN` |

- A path is compared after expanding environment variables; a relative one is taken from `<core_dir>`, the process's working directory ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §4), the way the core takes it. Substituted paths are absolute.
- The warnings, one line per endpoint and key: `WARN lxd: tailscale "<tag>": state_directory <path> is outside <tailscale_dir>; kept as set` and `WARN lxd: tailscale "<tag>": taildrop_directory <path> is outside <taildrop_dir> and <node directory>; kept as set`. They are written on the check before an apply, on an apply, on a rollback and on the daemon's start with last-good; the busyness check, cleanup and the listing do not write them.
- `<taildrop_dir>` is `tailscale.taildrop_dir` of `daemon.json`, by default `<temp>/sing-box-lxd/taildrop` in the system temporary directory ([180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3.1); the node name there is always the name from the tag (§3.3), whatever `state_directory` is set to. Two endpoints with the same resulting Taildrop folder — `422`, as for state directories.
- A node whose state directory is outside the zone has no record and no name in the zone: cleanup, `touch` and deletion by tag do not see it.
- Only these two keys are edited in the endpoint's source JSON. The rest of the config passes through without being parsed into option structures: fields unknown to the core and empty lists are not lost.
- A config in which there is nothing to substitute goes to the core byte for byte.
- Paths are compared without regard to case on macOS and Windows.
- A config that cannot be parsed goes to the core as is: the core names the reason for the refusal.
- Two endpoints of one config with the same final state directory — the config is rejected (`422`), the core is not touched.

Consequence for clients: under the daemon the launcher writes neither `state_directory` nor `taildrop_directory`. The paths it wrote earlier (`<state_dir>/tailscale/<tag>`) lie in the zone and stay as they are: nodes on routers and Windows do not ask for a new sign-in.

A new sign-in to the tailnet is needed once:

- for a node with an explicit path outside the zone that the daemon replaced before: the core gets the configured path again;
- for a node with a relative path: it is taken from `<core_dir>` now;
- for a node without a path whose state lay directly in the `tailscale` root;
- for a node whose tag changed, if its path is substituted by the daemon.

### 3.3 Name from the tag

`<cleaned tag>-<hash>`:

- the cleaned tag — the tag's characters from the set `A-Z a-z 0-9 . _ -`, the others dropped; leading dots removed; no longer than 40 characters;
- the hash — the first 8 hexadecimal characters of SHA-256 of the original tag (UTF-8), lowercase;
- if no characters of the tag are left — the name consists of the hash alone, without a hyphen.

Examples: `ts-home` → `ts-home-867eda84`; `🇩🇪 Берлин` → `b16ebff1`.

The name rule is part of the contract and does not change: changing the rule would mean a new sign-in for all nodes.

## 4. Routes

The same plane and the same access as for the resources ([SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md)): a client certificate over mTLS, in development mode — a secret. The client always names a node by its tag or a directory by its name; it never passes paths.

### `GET /admin/tailscale-state`

```json
{
  "root": "/var/lib/sing-box-lxd/state/tailscale",
  "retention_seconds": 604800,
  "directories": [
    {"name": "ts-home-867eda84", "in_use": true, "used_by": ["ts-home"], "tags": ["ts-home"]},
    {"name": "x7k2p9", "in_use": false, "tags": ["old-node"], "expires_in_seconds": 518400}
  ]
}
```

- Only directories are listed: files and symlinks in the root are not shown.
- `used_by` — the tags of the endpoints of the active and last-good config whose state directory is this one (§5).
- `tags` — the tags under which the daemon saw this directory in applied configs (§6); empty if it did not.
- `expires_in_seconds` — after how much daemon running time cleanup will remove the directory; a busy directory has no such field, nor does a directory the daemon has not yet seen in a pass.
- No root — `200` with an empty list.

### `DELETE /admin/tailscale-state/{name}` and `DELETE /admin/tailscale-state?tag=<tag>`

Deleting one directory immediately: by name or by the node's tag. By tag the daemon finds the directory itself: first by its own "tag → directory" record (§6), with no record — by the name from the tag (§3.3).

| Reply | When |
|---|---|
| `200 {"removed": true, "name": "<name>"}` | the directory is deleted with all its contents |
| `400` | the name is not one segment: empty, `.`, `..`, containing `/`, `\`, NUL, on Windows containing `:`; the path is a file or a symlink; neither a name nor `tag` (or `tag` is empty) |
| `404` | no such directory, no root, nothing found by tag |
| `409 {"error", "used_by"}` | the directory is busy (§5) |
| `500` | the root is not a directory or failed the check (§7), the config cannot be read, a deletion error |
| `503` | the daemon is shutting down or does not know its `state_dir` |

### `POST /admin/tailscale-state/touch`

The client names the nodes it remembers although they are not in the config (disabled ones). The cleanup period of their directories starts anew.

```json
{"tags": ["ts-home", "ts-office"]}
```

```json
{"touched": {"ts-home": "ts-home-867eda84"}, "missing": ["ts-office"]}
```

- The directory is looked up as in deletion by tag.
- `missing` — tags for which there is no directory: there is nothing to keep, this is not an error.
- For a busy directory `touch` changes nothing: its period does not run.

Deletion, `touch` and cleanup run under the same lock as config apply.

## 5. Busyness

A directory is busy if it is the state directory of a tailscale endpoint from the active or last-good config after substitution (§3). Last-good is counted because a rollback would bring its endpoints back.

- A config that cannot be parsed (comments are parsed) gives `500` instead of deletion, and cleanup skips the pass: an unreadable config does not mean "not busy".
- A stopped core does not clear busyness: last-good remains.

## 6. Automatic cleanup

The daemon itself deletes a directory under the root that has not been busy for longer than the period. The detailed rules are in [ALGORITHM.md](ALGORITHM.md), the summary is here.

- **Switch** — `tailscale.state_gc` in `daemon.json`, on by default; `false` turns off only the deletion of directories by a pass (ALGORITHM G3). The counter, the records, `touch`, deletion on request and the Taildrop retention (§6a) keep working.
- **Period** — 7 days, the key `tailscale.state_retention_days` in `daemon.json`; 0 or no key — 7; a negative value — the daemon does not start.
- **What it is measured by** — the daemon's running time, not the machine clock: the daemon accumulates its own counter of running seconds and keeps it on disk. A router without a clock shows an arbitrary time after a reboot, and by the machine clock everything could be wiped at once. While the daemon is not running, the period does not run.
- **Records** — the file `tailscale_gc.json` in `state_dir`: the counter, and for every directory — the tags under which the daemon saw it and the counter mark from which the directory has not been busy.
- **When the period starts** — when the directory stopped being busy (a config without its node was applied), on `touch`, and for a directory without a record — at the moment the daemon first saw it. In the pass where a directory is first seen, it is never deleted.
- **A pass** — at daemon start and once an hour.
- Files and symlinks in the root itself (including state left by nodes without a path) are not touched by cleanup.

The price of the period: a disabled node that the client has not extended with `touch` for more than a week of daemon running time will sign in to the tailnet again, and without a valid reusable key — manually, and it will appear there as a new device.

## 6a. Retention of incoming Taildrop

Received Taildrop files lie in the node's inbox folder `<taildrop_dir>/<node name>` (§3.2) and belong to `tailscale.taildrop_owner` ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §3), not to root. The folder is in the system temporary directory: files nobody downloaded are lost on reboot. The client shows and downloads them through the core's API (`SubscribeTaildropInbox`, `DownloadTaildropFile`) and deletes them with `DeleteTaildropFile`. Downloading does not delete the file, so an inbox that nobody deletes from would pile up on the disk of the machine with the daemon.

The daemon deletes a received file that has lain in the inbox for longer than the period. The rules are in [ALGORITHM.md](ALGORITHM.md) §4a, the summary is here.

- **Period** — 7 days, the key `tailscale.taildrop_retention_days` in `daemon.json`; 0 or no key — 7; a negative value — the daemon does not start. The owner's decision of 2026-12-07: the period and the setting belong to the daemon; the default value is the same as for directories.
- **What it is measured by** — the same daemon running-time counter as the directory period (§6): from the pass in which the daemon first saw the file. Whether the client downloaded the file, the daemon does not know and does not take into account.
- **What is deleted** — regular files directly in the inbox folder of a node from the active or last-good config, if that folder lies in `<taildrop_dir>`. An inbox set elsewhere (§3.2), inside the node's state directory included, is not touched. Partially downloaded files and files marked for deletion by the core (`*.partial`, `*.deleted`) are not touched: the core removes them itself. Symlinks and nested directories are not touched.
- **How it is deleted** — for a running node through the core, by the same path as `DeleteTaildropFile`: the inboxes of subscribers are updated. For a node that is not running now — directly from disk, without following symlinks.
- The inbox `<taildrop_dir>/<node name>` of a node that is not in the config is deleted together with its state directory (§6, deletion on request).

## 7. Deletion without following symlinks

The root is opened as an `os.Root` and checked: no path component is a symlink, except symlinks owned by root (`/var` → `/private/var` on macOS; on Windows any symlink is rejected), and the opened directory is the same one the path names now (`os.SameFile`). `Lstat` of the name and `RemoveAll` run inside the opened directory: a symlink inside the tree being deleted is deleted itself, its target stays.

## 8. Rejected options

- **Additional roots from `daemon.json` (`tailscale_state_roots`)** — were written for the launcher's data folder on macOS and removed before release: root must neither write nor delete in a user's directory. Instead the state moves into the daemon zone (§3).
- **The daemon suggests the path, the client writes it itself** — the name rule would live in two programs, and old clients and hand-written configs would stay unprotected.
- **Substitution when the config is saved** — `active_sha256` would diverge from the client's config.
- **An RPC "keep this set, delete the rest"** — a mistake in the set would wipe other people's keys at once. `touch` only extends, deletion is one directory at a time.
- **A period by the machine clock or by file dates** — see §6.
- **Taildrop delivery by the daemon into the user's folder** (an event from the core, the user and folder in `daemon.json`, a change of owner) — the file already reaches the user through the core's API: the client downloads it and saves it itself, as itself. All that is left for the daemon is not to pile up the inbox (§6a).
- **Replacing an explicit path outside the zone** (the lx.51 revision) — an explicit path is the user's decision; the daemon warns instead ([HISTORY](HISTORY.md)).
- **A period of 1 day and of 30 days** — a day costs a node that was switched off for the weekend a sign-in; 30 days keep the keys of dead nodes for a month. The owner chose a week.

## 9. Tests

`lxd/`: unit tests on Linux, macOS, Windows in lx-ci.

- **Substitution**: an empty path, the root, a path deeper than one segment, a path outside the zone, an absolute path in the zone, a relative one in the zone, an environment variable; `taildrop_directory` inside and outside the node's directory; a config without tailscale endpoints and a config where there is nothing to change — byte for byte; unknown fields and empty lists of the endpoint are intact; a config with comments; two nodes with one directory — a refusal.
- **Name from the tag**: the character set, leading dots, length, a tag with no valid characters, a table of pinned "tag → name" pairs (it holds both examples from §3.3).
- **What was sent is what is stored**: after apply, `active_sha256` and the config dump are by the original text, the core received the text with the substituted paths; the same on rollback and on daemon start with last-good.
- **Busyness**: a node without a path is busy in its computed directory (`in_use`, `409` on deletion), not in the root.
- **Cleanup**: the traces from [ALGORITHM.md](ALGORITHM.md) §5 — each as a separate test.
- **Inbox retention**: the traces of [ALGORITHM.md](ALGORITHM.md) §6a — each as a separate test; `*.partial`, `*.deleted`, a symlink and a nested directory are intact.
- **Tag → directory**: `touch` and deletion by tag find a directory with the name the client wrote (not from the tag), by the daemon's record; with no record — by the computed name.
- **lx.50 routes**: list, deletion by name, refusals for the names `..`, `.`, `../outside`, an absolute path, NUL; a file and a symlink — `400`; a substituted root path and a user's symlink in the root path — a refusal. Symlink tests are skipped on Windows.
- **Explicit paths**: the table of §3.2 row by row with the warning texts; no warning from the busyness check; a relative path taken from `<core_dir>`; an inbox outside `<taildrop_dir>` is not touched by the retention; two endpoints with one Taildrop folder — `422`; cleanup of a directory removes its Taildrop folder; `state_gc: false` deletes no directory.
