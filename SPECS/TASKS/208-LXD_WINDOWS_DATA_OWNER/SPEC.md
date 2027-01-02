# SPEC: 208 — LXD_WINDOWS_DATA_OWNER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — ours: the first service command on Windows left its folders to the account that ran it |
| Status | I (implemented) — in releases since `v1.14.11-lx.62` and `v1.15.0-lx.1-rc.13`; checked by the real commands on Windows in lx-ci |
| Source | the launcher's check of the core on a GitHub runner, 2026-12-25 ([run](https://github.com/Leadaxe/singbox-launcher/actions/runs/51807139197)) |
| Related | [103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.3 (the data directory) |

## Problem

`lxd --service=copy` and `--service=install` bring `<ProgramData>\sing-box-lxd` to one norm: the owner is
Administrators, only SYSTEM and Administrators have access. They did it by a walk over what exists, and
created `state\` and `logs\` after the walk, without naming an owner. `daemon.json` came later still.

Windows then takes the owner from the token of the process, and the shell the command is started from decides
what is there. Measured on one machine and one account, the built-in Administrator of a GitHub runner:

| First `lxd --service=copy` started from | Owner of `state\` and `logs\` |
|-----------------------------------------|-------------------------------|
| PowerShell or cmd, as administrator | Administrators |
| Git Bash, as administrator | the account itself |

What followed after Git Bash:

- the launcher with administrator rights did not start the core with a TUN. Before the start it checks
  `logs\` and refused: `owner …\runneradmin (S-1-5-21-…-500) is not SYSTEM or Administrators`;
- the second run of the same command cured it: the folders existed by then, and the walk reached them;
- the second `install` found `daemon.json` with a foreign owner and advised to rotate the admin secret,
  though nobody else could read it.

The service itself did not suffer: SYSTEM has access by the inherited rights, and the daemon does not
check the owner on Windows.

## Fix

- `state\` and `logs\` are created with the owner Administrators and the protected DACL of the data
  directory, `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)`, from birth. This is what the second run used to leave.
- The command tells Windows to give everything else it creates to Administrators (the default owner in the
  token of the process). This covers `daemon.json`, its `.bak`, the files of the copy and the invite file.
  Access rights do not change by it.

A machine where the folders already belong to the account is cured by the next `copy` or `install`, as before.

Code: `prepareDataDir` in `lxd/datadir_windows.go`, `createAsAdministrators` in `lxd/execsafe_windows.go`.

## Check

- `TestPrepareDataDirFirstRunOwner` (Windows, elevated): the token gives new files to the account; after the
  first run the root, `state\`, `logs\` and `daemon.json` belong to Administrators with full access for
  SYSTEM and Administrators only, and the second run changes nothing and warns of nothing.
- The step `lxd --service on the runner` of the job `test-windows` in lx-ci, the commands started from Git
  Bash: `copy` on a clean machine, then `install`, the service runs and writes its log, every file
  belongs to Administrators or SYSTEM, the second `install` finds nothing foreign.
