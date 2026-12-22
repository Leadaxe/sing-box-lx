# SPEC: 128 — LXD_COMMANDS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — commands declared in advance by the admin, which a client runs by name |
| Status | D (done) — released in `v1.14.3-lx.16`; 2026-10-12: code and tests ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); design approved 2026-10-11, question round closed 2026-10-12 (uniform gate, outcome next to the log); live check on the router — together with [127](../127-LXD_INFO_PLATFORM/SPEC.md)/[129](../129-LXD_UPDATE/SPEC.md) before the tag; 2026-10-13: a live `update` lx.17 → lx.18 on RouteRich rolled back — the child inherited the TUN fd, `FD_CLOEXEC` added before spawning (§2.3), live check — on the next update after a manual transition; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_lxd` (lx files `lxd/commands*.go`, `lxd/admin.go`, `lxd/daemonconfig.go`) |
| Source | The launcher's SPEC 161 (Service window): maintaining the machine — updating the core, restarting — requires SSH; a button is needed. Discussion with the owner 2026-10-11 |
| Related | [127](../127-LXD_INFO_PLATFORM/SPEC.md) (`platform`, `init_system`, `service` — the commands' environment), [129](../129-LXD_UPDATE/SPEC.md) (`sing-box lxd update` — the standard `update` command), [057](../057-LXD_MTLS_SERVICE/SPEC.md) (the operator-route gate), [066](../066-LXD_CLIENT_IDENTITY/SPEC.md) (client names for the audit), [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (the "client does not execute code" boundary) |

At install time the admin lists named commands in `daemon.json` — `"commands":
{"update": "/usr/bin/sing-box lxd update"}`. The client (the launcher) sees the list with the
command text and its last result, and runs a command by name; it cannot pass any data of
its own. The command runs as the daemon's user (root) in a separate detached process; the
output and exit code are saved in the state dir and survive a daemon restart. Without the `commands` key there are no
routes. The model is taken from `sudoers` with `Cmnd_Alias … NOPASSWD`: whoever has root on the host lists
exactly what a network client is allowed to do.

## Contents

- [1. Problem](#1-problem)
- [2. Behavior](#2-behavior)
- [3. Acceptance criteria](#3-acceptance-criteria)
- [4. Consumer (for reference, not in the core's scope)](#4-consumer-for-reference-not-in-the-cores-scope)

## 1. Problem

The launcher can update the core or restart the service only over SSH with the operator's keys,
and the Service window is half made of "do it by hand" hints. The daemon runs as root, manages
the network configuration, reads logs and resources, but does not execute code. This is the
[SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) boundary: the service starts only from a root-owned copy, so that whoever can replace
the file or holds a client certificate does not get root.

Rejected:

- **"Upload a binary/script and run it"** — breaks the [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) boundary: a stolen client
  certificate or a compromised launcher = a root shell on the router.
- **The same behind a `daemon.json` flag** (`allow_exec`) — an opt-in does not keep the
  boundary: while it is on, the mTLS channel equals root, and it can be turned off only by the
  very SSH it was meant to replace.
- **Arguments from the client to the command** (version, URL) — injection; with the first
  argument the "admin listed what is allowed" model stops working. Variability lives in the command
  text: two commands `update` and `update-rc` instead of one with a parameter.
- **Signed self-update as the only path** — it is a different task
  ([129](../129-LXD_UPDATE/SPEC.md)), and it is done; a general knob is also needed for restart, `reboot`,
  `logread` and other commands the admin chooses.
- **A separate, stricter gate for `commands`** (certificate only with `tls:true`, loopback only
  with `tls:false`) — the owner's decision 2026-10-12: the barrier is uniform, with no
  per-route exceptions. If mTLS is configured, it is everywhere; if Bearer, everywhere;
  `apply` under root does no less.
- **Command outcome in flash** (`<state_dir>` on OpenWrt is the overlay): every run would write
  a log to flash. The files live next to the daemon log (tmpfs on the router); "the last
  outcome since boot" is enough for a button.

## 2. Behavior

### 2.1 The `daemon.json` key

```jsonc
"commands": {
  "update":    "/usr/bin/sing-box lxd update",
  "update-rc": "/usr/bin/sing-box lxd update --prerelease",
  "restart":   "/etc/init.d/sing-box-lxd restart"
}
```

| Rule | Value |
|---|---|
| Name | `^[a-z0-9][a-z0-9_-]{0,31}$` — safe in a URL and a file name; otherwise the daemon does not start, with an error naming the name |
| Text | a non-empty string; executed as `/bin/sh -c "<text>"` as is, without substitutions |
| Key missing / empty object | no `/admin/commands*` routes at all (like `/admin/resources` without a store) |
| Old daemon | the top level of `daemon.json` is read by `json.Unmarshal` without `DisallowUnknownFields` — a pre-128 daemon silently ignores the key and starts; the client sees the missing knob as `404` |
| Platforms | unix (linux, darwin) with one code; Windows — the key is accepted with a warning in the log, no routes (`/bin/sh`, `setsid` are unix). The first target and live check — Linux/OpenWrt |

Changing the set of commands = editing the file + restarting the service, like every key.

### 2.2 REST (operator routes, the gate exactly as for `/admin/apply` — the owner's decision, see §1)

| Route | Response |
|---|---|
| `GET /admin/commands` | `{"commands": [<command>, …]}` — by name, sorted |
| `POST /admin/commands/{name}` | `202` + `<command>` in state `running`; `404` — the name is not in the config; `409` + `<command>` — already running; `400 "commands take no input"` — a non-empty body: the "client passes nothing" contract is checked by code, not by documentation |
| `GET /admin/commands/{name}` | `<command>` with the log tail; `404` — the name is not there |

`<command>`:

```jsonc
{
  "name": "update",
  "command": "/usr/bin/sing-box lxd update",   // the text — the client shows it before the click
  "state": "idle" | "running" | "done" | "lost",
  "started_at": "2026-10-11T18:02:11Z",         // "" if it never ran
  "finished_at": "2026-10-11T18:02:40Z",        // "" while running / lost
  "exit_code": 0,                                // null until there is one
  "client": "launcher",                          // the client name from the certificate; "operator" with Bearer
  "log": "update: installed 1.14.3-lx.15 …"      // tail ≤ 64 KiB; only in GET by name
}
```

The command text is given to the client on purpose: the client is an authenticated operator,
and the launcher shows exactly what will run and how it ended last time.

### 2.3 Execution

- **Detached.** The daemon spawns `/bin/sh -c 'exec >"$LXD_CMD_LOG" 2>&1; /bin/sh -c "$LXD_CMD";
  code=$?; umask 077; echo $code >"$LXD_CMD_EXIT"'` with `Setsid`, stdin `/dev/null`, cwd `/`. The process is in its
  own session: a service restart (and `update` does exactly that) kills the daemon but not the
  command. The exit code is written by the wrapper, not by the daemon — so the result exists
  even when the daemon is gone.
- **Under systemd — a scope of its own.** A stop of the service kills its whole cgroup, a session
  does not protect from it. With `LXD_INIT_SYSTEM=systemd` the wrapper runs through `systemd-run
  --scope --quiet --collect` (`--user` for a daemon of a user): `systemd-run` registers the scope
  for itself and becomes the wrapper, the pid, environment and session stay. It is tried on an
  empty command first; when it does not work, one `WARN`, and the command runs inside the service.
- **Descriptors are not inherited.** Before spawning, the daemon walks its open fds
  (`/proc/self/fd`; without `/proc` — iterating up to the soft limit, no higher than 65536) and
  sets `FD_CLOEXEC` on every one above stderr that lacks it (`markInheritableCloseOnExec`,
  `commands_unix.go`; the same call before `check` in `apply.go`). Go opens everything with
  `CLOEXEC`, sing-tun does not: the `/dev/net/tun` fd and the monitor's netlink socket have no
  flag, and the child got a copy of the TUN. The kernel keeps the interface while the last copy
  is open: a detached `lxd update` held `lxd-tun0` through the service restart, the new core got
  `EBUSY` for longer than its retry ([129](../129-LXD_UPDATE/SPEC.md) §2.6), went to `fatal` and rolled back (RouteRich,
  lx.17 → lx.18, 2026-10-13). The flag changes behavior only on `exec` in the child; nothing is
  closed in the daemon itself. The fix is in lxd, not in the sing-tun fork: only `commands`
  reaches the fds, upstream does not spawn long-lived children. A transition from lx.17/lx.18
  (a daemon without the fix) to a version with it through `commands` is impossible — one time
  `stop` the core → `update` → `start` from the launcher, or `lxd update` over SSH.
- **Files** in `<dirname(log_file)>/commands/` — next to the daemon log (`/tmp` on the router,
  tmpfs: no flash wear); when started without `log_file` (a terminal) — `<state_dir>/commands/`.
  There are no new routes for them: the log is given only inside `<command>` in `GET` by name.
  The directory is the daemon's own: no link, `0700`, on a trusted path
  ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §2.1). Another one under that name is not used and not
  cleaned: the routes answer `503`, `commands` appears in `/admin/info.path_problems`. It is
  checked at the start and on every request. All files are `0600`, whatever the umask.
  `<name>.json` (the daemon writes it **before** the start with `started_at`, `client` and `pid` 0,
  and completes it right after with `pid` and `process`, the mark of that very process: on Linux
  the boot id and the start time, on macOS the start time),
  `<name>.log` (the output), `<name>.exit` (the exit code; `finished_at` = its mtime).
  The state is derived from the files, not from memory: `.json` without `.exit` and that
  process alive → `running`; `.json` without `.exit` and the process gone, or its `pid` taken by
  another one after a reboot → `lost` (the daemon or the command was killed before finishing); `.exit` holds a
  code → `done` (the shell creates the file before it writes the code, so an empty one is not an end yet). A new `POST` overwrites all three.
- **Environment** — the daemon's environment plus: `LXD_PLATFORM`, `LXD_VERSION`,
  `LXD_INIT_SYSTEM` (from [127](../127-LXD_INFO_PLATFORM/SPEC.md)), `LXD_STATE_DIR`, `LXD_BIN` (the path of the running binary with
  symlinks resolved), `LXD_CLIENT` (who started it — the same name as in the audit; `operator`
  with Bearer); `PATH`, if empty, is `/usr/sbin:/usr/bin:/sbin:/bin` (under procd the
  environment is minimal). The values come from the daemon, not from the request; the command
  gets facts about the host, not the client's input.
- **One instance per name**; different names in parallel. The timeout is the admin's
  responsibility (`timeout 600 …`); the daemon does not kill commands, including on its own
  Close (they are detached).
- **The log** is written by the command directly to the file, without daemon buffers; `GET`
  gives a 64 KiB tail. The `commands/` directory is cleaned at start of the outcomes (a readable
  `<name>.json` of a run with its `.log` and `.exit`) of commands no longer in the config; other
  files are not touched.
- **Release** — together with [127](../127-LXD_INFO_PLATFORM/SPEC.md) and [129](../129-LXD_UPDATE/SPEC.md) under one tag (the owner's decision): the launcher
  needs all three for the Service window without SSH.

### 2.4 Audit

Each `POST` is an Info line in the daemon log: `lxd: command update started by launcher (pid 4242)`;
the daemon does not track completion (it may not exist by then), but `GET` after a restart
shows the outcome.

### 2.5 Documentation and changelog

- `docs-lx/lxd-daemon.md` and `.ru.md`: the `commands` key in the §3 table with the rules of
  2.1 and the warning "every command is root; `wget http://…` without checking the source =
  root for a MITM" and a pointer to the standard `lxd update`; three routes in §10; a paragraph
  in §8 (OpenWrt) about `commands.update`, which the installer writes.
- `scripts-lx/openwrt/lxd-openwrt-setup.sh` (and `-ru`): writes `"commands": {"update":
  "/usr/bin/sing-box lxd update"}` — after [129](../129-LXD_UPDATE/SPEC.md).
- `docs-lx/lx-changelog.md`: an item with a link to the SPEC; `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`:
  a line about 128 and a paragraph in the security section (the [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) boundary holds: the client
  chooses from what the admin listed).

### 2.6 What not to do

- No parameters, request body, or `{…}` substitutions in the command text.
- Do not kill commands (`DELETE`) — the admin stops a root detached process.
- Do not keep a run history — only the last outcome.
- Do not touch upstream files.

## 3. Acceptance criteria

- A table test of name and text validation (`daemonconfig_test.go`): valid names, `A`, `-x`,
  33 characters, empty text — the daemon does not start, with an error naming the name.
- An execution test on a fake command (`sh -c 'echo hi; exit 3'`): `POST` → `202 running`,
  `.json` before the start; then `GET` → `done`, `exit_code: 3`, `log` = `hi\n`; a second `POST`
  during `sleep` → `409`; after a "restart" of the controller over the same state dir the state
  is read from the files; `.json` without `.exit` with a dead pid → `lost`.
- A test: the command survives the controller's `Close()` (detached), `.exit` appears after it.
- A routes test: without the key — `404` on all three; a name not from the config — `404`; a
  non-empty body — `400`; `client` = the name from the certificate; the gate — the same test
  suite as for `/admin/apply`.
- Environment: a test checks `LXD_PLATFORM`, `LXD_STATE_DIR`, `LXD_BIN`, `LXD_CLIENT` and the
  default `PATH` through an `env` command; the outcome directory is next to `log_file`, without
  it — in the state dir.
- The existing [057](../057-LXD_MTLS_SERVICE/SPEC.md)/[066](../066-LXD_CLIENT_IDENTITY/SPEC.md)/[103](../103-LXD_WINDOWS_SERVICE/SPEC.md) tests are green; `go vet` over the lx files is clean on darwin/linux/windows.
- Manual check by the owner after the tag: on the router `"commands": {"echo": "echo $LXD_PLATFORM"}`
  → `POST` → `GET` shows `linux-arm64`, `exit_code: 0`.

## 4. Consumer (for reference, not in the core's scope)

The launcher, Service window: `GET /admin/commands` → a list of buttons with the command text
and the previous outcome; `404` → the section is hidden with the hint "add `commands` to
daemon.json"; no `update` in the list — the Update button is inactive with the same hint. After
`POST` — poll `GET` once a second; a dropped connection during `update` is expected, reconnect
and check `version` in `/admin/info`. The collection of recipes (ready-made `commands` for
procd/systemd) is on the launcher's side.
