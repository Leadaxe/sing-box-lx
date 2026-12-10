# ALGORITHM: 176 — automatic cleanup of Tailscale state directories

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

The rules by which the lxd daemon deletes directories under `<tailscale_dir>` on its own (`tailscale.dir` of `daemon.json`, `<state_dir>/tailscale` by default; [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3). Approved by the owner on 2026-12-07 in the discussion ([HISTORY](HISTORY.md)); counting time by the daemon's own running time is a clarification of how the same decision is carried out ("count by the daemon's records, not by the machine clock").

## 1. Model

The daemon sees:

- the directories that lie directly under the root `<tailscale_dir>` right now;
- the active and the last-good config, and from them, after path substitution (SPEC §3), the state directory of every tailscale node and its tag;
- the client's `touch(tags)` calls and deletion by name or by tag;
- its own counter `T` — the seconds the daemon has been running over its whole lifetime — and its own records on disk.

The daemon does not see:

- nodes that the client keeps disabled: they are not in the config;
- whether a node is alive in the tailnet and whether its key is still valid;
- the correct time: on a router without a clock it is arbitrary after a reboot.

## 2. Axioms

- A1. A directory of a busy node must never be deleted: it holds the keys of a working device.
- A2. Losing the directory of a disabled node costs a new sign-in, sometimes a manual one. One extra week of keeping the directory of a dead node costs nothing.
- A3. The machine clock may jump in any direction by any amount.
- A4. The daemon may be killed without a clean shutdown.

From A2: every doubt is resolved in favor of "do not delete".

## 3. Records

The file `tailscale_gc.json` in `state_dir`, written atomically:

- `T` — the counter of the daemon's running seconds;
- for a directory `name`: `tags` — the tags under which it was the state directory in the applied config; `idle_since` — the value of `T` from which the directory has not been busy (no field — busy or not evaluated yet).

`T` grows only while the daemon is running, by the process's monotonic clock. The records are saved to disk: once an hour, on a clean shutdown, and on every change of `tags` or `idle_since`.

## 4. Rules

The retention period `R` is `tailscale.state_retention_days` in seconds, 7 days by default.

| No. | Condition | Action |
|---|---|---|
| G1 | A config is applied (including a rollback and a daemon start with last-good) | For every tailscale node of the active and last-good config: write its tag into `tags` of its directory, clear `idle_since`. For every directory with a record that is now not busy and has no `idle_since`: `idle_since = T` |
| G2 | A pass finds a non-busy directory under the root without a record | Create a record with `idle_since = T`. Do not delete in this pass |
| G3 | A pass finds a non-busy directory with `T − idle_since ≥ R`, and `tailscale.state_gc` is not `false` | Delete the directory and the Taildrop folder `<taildrop_dir>/<name from the tag>` of every tag in its record (SPEC §7), delete the record, an `INFO` line with the name and tags. With `state_gc: false` — nothing; the record stays |
| G4 | `touch(tag)`, the directory is found and is not busy | `idle_since = T` |
| G5 | `touch(tag)`, the directory is busy or not found | Nothing; if not found — the tag goes into `missing` |
| G6 | Deletion by name or tag, the directory is not busy | Delete the directory, the Taildrop folders of the tags in its record and the record |
| G7 | A record of a non-busy directory exists, the directory is not under the root | Delete the record. The record of a busy directory stays: the core creates the directory when the node starts, and the tags from the record are needed for lookup by tag |
| G8 | The active or last-good config cannot be read or parsed | Skip the whole pass; deletion on request — `500` |
| G9 | The records file cannot be read or is corrupted | Start with empty records and `T = 0`: all directories go through G2 |

Looking up a directory by tag (G4–G6): the record whose `tags` contain the tag; if there are several — the one that is busy now, otherwise the one with the largest `idle_since`; if there is no record — the directory named after the tag (SPEC §3.3), if it exists.

A pass: at daemon start after the core is restored and then once an hour. A pass begins with G1 over the current active and last-good configs: a busy directory gets a record with tags and without `idle_since`, even if the apply did not get as far as writing to disk before. A pass, `touch`, deletion and config apply do not run concurrently: they share the apply lock.

## 4a. Rules: incoming Taildrop

The owner's decision of 2026-12-07: received files that nobody has deleted from the inbox are removed by the daemon itself after a period from its own config.

The daemon sees the regular files in the inbox folder of every node of the active and last-good config (after path substitution) whose inbox lies in `<taildrop_dir>` (`tailscale.taildrop_dir`). Other inboxes are not looked at (SPEC §3.2, §6a). It does not see whether the client has downloaded a file and whether it is still needed.

The retention period `RT` is `tailscale.taildrop_retention_days` in seconds, 7 days by default. The record: in `tailscale_gc.json`, in the node's directory entry — `files`: file name → the value of `T` at which a pass first saw the file.

| No. | Condition | Action |
|---|---|---|
| F1 | A pass finds a regular file in the inbox without a record | Write `first_seen = T`. Do not delete in this pass |
| F2 | A pass finds a file with `T − first_seen ≥ RT` | Delete the file and the record, an `INFO` line with the node and the name |
| F3 | A record exists, the file does not | Delete the record |
| F4 | The name ends in `.partial` or `.deleted`; it is a symlink or a directory | Do not touch, do not create a record |
| F5 | The config cannot be read (G8) or the records file is corrupted (G9) | As for directories: the pass is skipped; from empty records all files go through F1 |

Deletion in F2: if the core is running and the node is in the active config — through the core, with the same call that serves `DeleteTaildropFile`; otherwise from disk through the opened `os.Root` of the node's folder. If the core refuses to delete (the file is already gone, the node is stopped), or the file is still in place after the core's reply — deletion from disk.

A file with the same name that is received again after deletion is a new file: there is no record, the period starts from the beginning (F1).

## 5. Invariants

- I1. A busy directory is deleted neither by a pass nor by a request (A1). Busyness is computed from the config after path substitution.
- I2. A pass deletes a directory no earlier than `R` seconds of daemon running time after it stopped being busy, was extended, or was first seen.
- I3. A jump of the machine clock affects no period: the rules contain no time of day (A3).
- I4. After the daemon is killed (A4), the counter lags by at most an hour: periods can only get longer.
- I5. Losing the records file deletes nothing earlier than after `R` (G9, G2).
- I6. Automatic cleanup deletes only directories exactly one segment below the root; it does not touch files and symlinks of the root.
- I7. A received file is deleted by a pass no earlier than `RT` seconds of daemon running time after the pass that first saw it; partially downloaded files, symlinks and directories in the inbox are not deleted.

## 6. Traces

1. **A removed node.** Node `a` is in the config, the directory `a-…` is busy. A config without `a` is applied, last-good is also without it → G1: `idle_since = T`. After 6 days of running the pass does nothing; after 7 → G3: the directory is deleted.
2. **The node stayed in last-good.** A config without `a` is applied, but the apply failed and was rolled back: `a` is in the active config. The directory is busy, there is no `idle_since`. The period does not run.
3. **A disabled node, the client extends it.** `a` is disabled (not in the config), `idle_since = T0`. Once a day the client sends `touch(["a"])` → G4. The directory lives as long as needed.
4. **A disabled node, the client is gone.** No `touch` for 7 days of daemon running time → G3. When the node is enabled, it signs in anew.
5. **A laptop is switched off for a month.** The daemon did not run, `T` stood still. After switching on, the period continues from the same place: the directory is not deleted.
6. **A router without a clock.** After a reboot the date is 1970, a minute later NTP sets the correct one. `T` does not change from this (I3), no directory is deleted.
7. **A directory from an old client.** `x7k2p9` lies under the root, there is no record → G2: the period runs from this pass. If a node with this path is in the config → G1: `tags = ["old"]`, busy.
8. **A tag → a directory not named from the tag.** Node `old` with the path `tailscale/x7k2p9` left the config. `touch(["old"])` finds `x7k2p9` by the record → G4. Deletion by the tag `old` → G6 deletes `x7k2p9`.
9. **The node came back.** `a` is disabled, enabled after 3 days: G1 clears `idle_since`. The directory is the same, no sign-in is needed.
10. **Corrupted records.** `tailscale_gc.json` is truncated → G9. All directories get their period anew, busy ones stay busy.
11. **An unreadable config.** The last-good on disk cannot be parsed → G8: the pass is skipped, nothing is deleted.
12. **The daemon is killed.** The daemon is killed 50 minutes after saving. `T` on disk lags by 50 minutes: the directory will live 50 minutes longer (I4).

## 6a. Traces: incoming Taildrop

1. **Nobody deleted the file.** The node received `a.pdf`. A pass: F1. After 6 days of daemon running the file is in place; after 7 → F2: deleted.
2. **The client deleted it itself.** The client called `DeleteTaildropFile`. The next pass: F3, there is no record.
3. **The file was just received.** The file appeared a minute before the pass: F1, not deleted in this pass.
4. **A resumed download.** `big.iso.<id>.partial` has lain in the inbox for two weeks: F4, intact.
5. **The same file again.** `a.pdf` was deleted by F2, received again a day later: F1, it lives the full period.
6. **The daemon did not run.** A laptop switched off for a month: `T` stood still, the file is not deleted.
7. **The node is stopped.** The core is stopped, the node is in last-good: the period runs, F2 deletes from disk.
8. **Foreign items in the inbox.** The inbox holds a symlink to `/etc/passwd` and a directory: F4, intact, the symlink target is intact.

## 7. What to check in the code

- Busyness and G1 take directories from the config after path substitution, not from the submitted text: a node without `state_directory` is busy in the computed directory.
- In G3 the comparison goes by `T`, and the cleanup code has no `time.Now()` used as a time-of-day value.
- G2 and G3 do not fire for one directory in one pass.
- Deletion in G3 and G6 goes through the same opened `os.Root` as the lx.50 deletion.
- A pass holds the apply lock and releases it on every outcome.
- F2 does not delete a file in the same pass in which F1 created the record; the names `.partial` and `.deleted` are the same as the core's constants (`taildropPartialSuffix`, `taildropDeletedSuffix` in `protocol/tailscale/taildrop.go`); the constants are not exported, so in `lxd/` they are repeated with a comment naming the source.
- Deletion through the core does not hold the apply lock longer than one call and is not called when the core is stopped.
- The file write is atomic (a temporary file and a rename), a write error does not stop the daemon.
