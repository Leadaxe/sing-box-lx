# SPEC: 228 — WINDOWS_FIREWALL_STALE_RULES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: on Windows, firewall rules of the core pile up, one for every folder it was ever started from |
| Status | I (implemented) — on branches `lx-win-firewall-stale` and `lx-1.15-win-firewall-stale`, not released ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the fix is always on |
| Related | [224](../224-WINDOWS_FIREWALL_REAL_PATH/SPEC.md) (the rule itself and the path in it) |

## Problem

With the `system` and `mixed` stacks the core adds a rule `sing-tun (<path>)` to Windows Firewall for its own file. Nobody removed these rules. A program that starts the core from a new folder after every update leaves a rule for each folder, and the list in Windows Firewall grows with rules for files that no longer exist.

## Rule

After its own rule is in place, the core removes the rules for which all of this is true:

1. The name is `sing-tun (<path>)`, and the program inside the rule is the same `<path>`.
2. The rule is as the core makes it: incoming, allowing, TCP, enabled. A rule that somebody disabled or turned into a blocking one stays.
3. The program is not the file of the running core.
4. Windows answers that there is no such file, and the disk is present: a local disk with a letter whose root opens. For a disk mounted into a folder, the nearest existing folder on the way must open too. A network path or drive, a removable or absent disk, a refusal of access: the rule stays.

Every other rule is left alone.

- Windows removes a rule by name only and does not say which one goes when several share the name. So rules with one name are removed together, and only if each of them meets the conditions. If one does not, all of them stay.
- The file is checked twice: when the rules are listed and right before the removal. A core that starts from the same folder meanwhile keeps its rule.
- The start does not wait for the removal: it runs in the background. What a stopped core did not finish, the next start does; the log line comes at the end, so a stopped core does not write it.
- One `INFO` line lists what was removed: `removed Windows Firewall rules of missing programs: <path>, <path>`. If nothing was removed, the log has nothing.
- If a rule cannot be removed, one `WARN` line: `remove Windows Firewall rules of missing programs: sing-tun (<path>): <reason>`. It names the first failure, the other rules are still tried. The core works on. A panic in the removal ends in the same kind of line: `remove Windows Firewall rules of missing programs: panic: <reason>`.
- If the core's own rule could not be added, nothing is removed.

## Limits

- Other programs built on sing-tun, such as upstream sing-box, name their rules the same way. Their rules for missing files are removed as well. Such a program adds its rule again at its next start.
- A disk that Windows reports as local but that is unplugged, its letter now on another disk: the file is not found there, and the rule is removed. The core adds it again when it starts from the first disk.
- A disk mounted into a folder is unplugged and its mount point is removed, an empty folder is left: Windows sees an ordinary folder without the file, and the rule is removed. The core adds it again when it starts from that disk.
- Files under `C:\Windows\System32` are not checked: a 32-bit core sees another folder under this name. Their rules stay.
- The rules are removed only by a start with the `system` or `mixed` stack.

## Code

Fork submodule `submodules/sing-tun`: `stack_system_firewall_stale_lx_windows.go` (which rules), `internal/winfw/remove_lx.go` (listing and removal), a stub for other systems in `stack_system_firewall_stale_lx_other.go`, an insertion `// lx: SPEC 228` in `System.start` (`stack_system.go`).

## Acceptance

1. Windows with the firewall on, both lines: three updates into a new folder by the build before the fix leave 3 rules; the build with the fix leaves only its own. TCP goes through the tunnel.
2. Among the rules of the whole machine only the stale ones disappear. These stay: an existing file, a file without access, an absent disk with a letter and one mounted into a folder, a network drive and a network path, another name, another program under our name, a blocking, disabled or UDP rule, two rules with one name of which one is not stale.
3. A second start changes nothing and writes nothing.
4. Without administrator rights the core ends as before, on creating the tunnel, and no rule changes.
5. The time of the start does not grow, with hundreds of stale rules too; a core stopped in the middle leaves the rest to the next start.
6. `TestFirewallMissingProgram` and `TestFirewallStaleRules` in the fork, run by `lx-ci` on Windows on the real firewall; the second one also covers a file that appears between the listing and the removal, and a panic.
