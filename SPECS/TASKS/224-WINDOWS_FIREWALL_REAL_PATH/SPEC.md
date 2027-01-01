# SPEC: 224 — WINDOWS_FIREWALL_REAL_PATH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: on Windows, TCP does not go through the tunnel when the core is started by a short path, a link or a bare name |
| Status | I (implemented) — on branches `lx-win-firewall` and `lx-1.15-win-firewall`, not released ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the fix is always on |
| Related | [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (the same listener of the `system` stack) |

## Problem

The `system` and `mixed` stacks accept the TCP of the tunnel on an ordinary listener, and Windows Firewall sees it as incoming connections to the core. So at every start the core adds a rule that allows incoming TCP to its own file. Upstream took the path for the rule from the command line, and the rule was useless or missing:

| The core is started by | The rule | TCP through the tunnel |
|---|---|---|
| the ordinary path | added, works | works |
| a short path, `C:\Users\RUNNER~1\…`, by a service too | Windows refuses it: `0x80070057`, invalid parameter | does not work |
| a name found through `PATH` | added for a file that does not exist: the working folder and the name without `.exe` | does not work |
| a symlink to the file or to its folder, a junction | added for the path of the link, never matches | does not work |

The error was dropped, and the log had nothing about it.

## Rule

1. The rule is added for the real path of the core: short names are expanded, symlinks and junctions are followed. If Windows cannot give such a path, as on a volume without a drive letter, the long form of the path is taken, and if there is none, the path itself.
2. If the rule cannot be added, the log gets a `WARN` with the path and the reason: `add Windows Firewall rule: <path>: <reason>`. The core starts as before: with the firewall off, or with a rule added by hand, TCP works without it.
3. The name of the rule is still `sing-tun (<path>)`, and a rule with this name is not added twice.

## Limits

- A core on a volume that has no drive letter and is mounted into a folder: the rule is added for the path through that folder and does not match, as before. Keep the core on a volume with a letter.
- Rules are not removed, as before. One file has one rule, but a program that starts the core from a new folder after every update leaves a rule for each. This now includes a start through a junction that is moved to the folder of the new version.

## Code

Fork submodule `submodules/sing-tun`: `firewallApplicationPath` and `realPath` in `stack_system_firewall_windows.go`, insertions `// lx: SPEC 224` in `fixWindowsFirewall` (`stack_system_windows.go`) and in `System.start` (`stack_system.go`).

## Acceptance

1. Windows with the firewall on for all profiles, a request through the tunnel to a local site, both lines, stacks `system` and `mixed`. Before the fix it passes by the ordinary path only, with the fix it passes for every row of the table above, and the firewall shows one rule with the long path.
2. A second start, by another path to the same file, adds no second rule.
3. The rule cannot be created: the core starts, the log has the `WARN`.
4. `TestFirewallRealPath` in the fork, run by `lx-ci` on Windows: a short path, a junction, a symlink, a missing file.
