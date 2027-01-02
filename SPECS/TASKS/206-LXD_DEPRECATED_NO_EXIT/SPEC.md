# SPEC: 206 — LXD_DEPRECATED_NO_EXIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — ours: the daemon took over the deprecation manager of the console command |
| Status | I (implemented) — the 1.15 line only, in releases since `v1.15.0-lx.1-rc.13`; reproduced and checked with a running daemon |
| Source | a stand of the launcher's session, 2026-12-25 |

## Problem

An option that upstream removes in the next minor version ends the console command: it logs
`to continuing using this feature, set environment variable ENABLE_DEPRECATED_<NAME>=true` and exits. On 1.15
these are the options deprecated in 1.14, for example a DNS rule with `ip_cidr` and no `match_response`.

`sing-box lxd` used the same manager, so such a config ended the daemon and not the core alone:

- the control channel went down, and the device could no longer be reached to send another config;
- the service manager started the daemon again, into the same config;
- a config that worked on 1.14 is enough, after an update of the binary to 1.15.

## Fix

The daemon only warns, one line per option, as libbox does. The clients still get the note in
`GetDeprecatedNotes`, with `Impending` set. `ENABLE_DEPRECATED_<NAME>` is not needed for `lxd`.

`sing-box run` keeps upstream's behaviour: there the exit is upstream's decision, the message names the
variable, and nothing but the core is lost.

Code: `cmd/sing-box/deprecated_lxd_lx.go`, put into the context of both starts of the daemon in
`cmd/sing-box/cmd_lxd_lx.go` (the console and the Windows service).

## Check

- `TestLxdDeprecatedOnlyWarns`: the option gives one warning, does not end the process, and the note reaches
  the clients.
- By hand, a daemon started with `--config-force` and a DNS rule with `ip_cidr`, version `1.15.0-lx.1-rc.12`:
  before — exit code 1; after — the daemon stays, the core starts and its port listens.
