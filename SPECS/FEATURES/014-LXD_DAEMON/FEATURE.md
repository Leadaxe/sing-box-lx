# FEATURE: 014 — LXD_DAEMON

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

The headless `lxd` daemon: the core lives **inside the daemon process**, and the control
gRPC channel belongs to the process — so it survives any config change and
any broken config. The foundation for remote control of server (and, in
the future, local) cores from the launcher.

📖 Installation and setup in practice — the operator's guide:
[docs-lx/lxd-daemon.md](../../../docs-lx/lxd-daemon.md)
([RU](../../../docs-lx/lxd-daemon.ru.md)).

## 1. Purpose

`sing-box run` restarts as a whole on SIGHUP: the control channel dies
with the instance, and a fatally broken config leaves the host without control.
`lxd` breaks this coupling: a long-lived process keeps the control channel
up **always**, and a config change is a swap of the core object inside the
process. Control is available exactly when it is needed most — when the
data plane is down.

Consumers: the launcher (remote servers — phase 1; local mode — phase 2),
`grpcurl`/tools, dashboards. The protocol is the same as on the Android line
(CommandClient): everything that is improved for mobile observability
the server gets automatically, and vice versa.

## 2. Controlled parameters

| Knob | Type / default | Meaning |
|---|---|---|
| `lxd` | subcommand (bare) | start the daemon |
| `-c <file>` | path, **optional** | seed config: used only when there is no last-good; without it the daemon starts empty (IDLE); `-C` directories are not supported |
| `--config-force <file>` | path | **always** boot from this file, over last-good; after a successful start it becomes last-good |
| `--run` | flag | forces the core up regardless of the run-state memory; without it: the recorded memory (`was_running`) must be honored, and **a fresh state with a config = run** (an explicit `-c` on a clean host boots by itself; it stays down only after an explicit `stop`) |
| `<state-dir>/daemon.json` | file `0600`, **not flags** | grouped by sections ([daemon.json sections](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)); the only source of the daemon's connection settings: `api.listen` (default `127.0.0.1:9091`; a `"host:port"` string or `{"address": [...], "port": N}` — several addresses, both planes on each, bind is all-or-nothing, the first address is the advertised one; no masks), `api.tls` (mTLS with client enrollment; without it h2c loopback-only), `api.secret` (Bearer for the operator routes and the only gate of plain h2c; empty = off); the command has NO connection flags by construction; no file = dev defaults, only `--service=install` or the operator's editor creates it |
| `commands` | daemon.json key, `{name: command}`, none by default | named root commands for the client to run by name through `/admin/commands` (SPEC 128); name `[a-z0-9][a-z0-9_-]{0,31}`; the outcome in `<log dir>/commands/`; environment `LXD_*`; unix |
| `hooks` | daemon.json key, `{enabled, timeout_seconds, unsafe_skip_owner_check}`, off by default | admin scripts `<state_dir>/hooks/{pre_start,post_start,post_reload,post_stop}` on the boundaries of the core's life (SPEC 135): facts about the core in `LXD_*` (`LXD_EVENT`, `LXD_REASON`, `LXD_TUN_ADDRESS`/`LXD_TUN_INTERFACE`/`…_PREV`), `pre_start` fail-closed, `post_*` recovering and idempotent; `hooks/core_snapshot.json` is written by the daemon — `post_stop(recover)` after an emergency exit; synchronous, timeout 15 s, a root-owned gate before every run, `flock`; unix |
| `daemon.log.max_size_mb` / `max_backups` / `max_age_hours` | daemon.json keys, default `1` / `1` / `24` | rotation limits of the daemon log ("about a day of history": rotation by age once per 24 h, the current one + 1 backup; size is a safety net); 0/absent = default, there is no "unlimited" |
| `core` / `resources` / `tailscale` / `clients` | daemon.json sections, none required | `core.dir` (default `<state_dir>/core`) and the limits of the core's own log file `core.log` (default `3` MB / `1` / `24` h); `resources.dir`; the Tailscale zone `tailscale.dir`, `state_gc` (on by default), `state_retention_days` and `taildrop_retention_days` (`7`), `taildrop_dir`, `taildrop_owner` (`nobody`); `clients.dhcp_lease_files` |
| `--state-dir` | path, default `lxd-state` (service — absolute `<support>/state`; Windows — `<ProgramData>\sing-box-lxd\state`) | the state directory: daemon.json, last-good, candidate, pending, was_running, the server pair, trusted clients; the process works from `core.dir` inside it on every system (`<state_dir>/core` by default, entered before the start, [daemon.json sections](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §4) |
| `--service` | `install` \| `install-user` \| `copy` \| `uninstall` \| `status` | install as a service, a protected copy without a service, removal, a report (see below); on Windows `install`/`copy`/`uninstall` need an elevated token, `status` needs no rights, `install-user` is refused |
| `--exec-dir <dir>` | path; macOS — default `/Library/PrivilegedHelperTools` (created `root:wheel 0755` if absent, SPEC 124; a given one is created with its parents); Windows — default `<ProgramFiles>\sing-box-lxd` (created) | with `--service=install\|copy\|uninstall\|status` — the directory of the protected copy and its sidecar; macOS: every component from `/` is owned by root with no write for group/other; Windows: a copy of `sing-box-lxd.exe` (+ `libcronet.dll`, if it lies next to the source), the owner and DACL of every link from the volume root — the invariant of SPEC 103 §2.2 |
| `--allow-unsafe-exec` | flag, debugging | the service (a launchd root job, an SCM service) starts even from a binary that is not the protected copy — with `WARN` instead of refusal |
| `--purge` | flag | with `--service=uninstall` — remove the state directory too (Windows: the whole `<ProgramData>\sing-box-lxd`, state and `logs\`, including the launcher's `classic.log`) |
| `--keep-copy` | flag | with `--service=uninstall` — remove the service, leave the protected copy and sidecar for running without a service (the "copy only" state; on Windows the sidecar gets `service: ""`) |
| `--dry-run` | flag | with `--service` (except `status`) — show what would be done without changing anything (on linux any action is print-only anyway) |
| `--invite-out <file>` | path, with `--service=install` (macOS, Windows; refused on Linux) | the pairing invite into a new file instead of stdout (`address#fingerprint#code` and a newline; Unix — `O_CREAT\|O_EXCL\|O_NOFOLLOW` `0600`, Windows — `CREATE_NEW` with a check of the final path); an existing file — refused before any changes; a failed mint (waiting up to 15 s) — exit 1, the service stays, the file is deleted |
| `--invite-name <name>` | string, with `--service=install`; default `singbox-launcher` with `--invite-out`, otherwise empty | the name of the client the install invite pairs; the name norm is the same as for `--name` |
| `client add [--name] / list / remove <tag>` | subcommands | register/list/revoke trusted clients on a live daemon; the operator routes are **loopback-only** (minting a code = granting trust, not reachable from the network); the name (`--name`, `--invite-name`, the `name` field in `/admin/client-code`) — empty or 1–64 printable characters after trimming spaces, otherwise refusal / `400 client name: …`; a named invite replaces the client with the same name on enroll (the old certificate is revoked), an unnamed one adds |
| `client add --invite-out <file>` | path | the `client add` invite into a new file instead of stdout, the same file-creation rules; on all platforms |
| build tag | `with_lxd` | without the tag the subcommand does not exist |

**Admin plane (REST, the same port as gRPC):** `POST /admin/apply`
(body = config, 200 / 422 invalid / 500 failure or failed start +`rolled_back`),
`POST /admin/rollback` (to last-good, 404 if none), `POST /admin/start` and
`POST /admin/stop` (the core's life separately from the config), `GET /admin/config`
(the active config), `GET /admin/status` (`status: idle|started|fatal`, sha
of the active and last-good, `last_error`, `interrupted_apply`), `POST /admin/enroll`
(client registration by a one-time code — the only route before trust).

**Observability plane (SPEC 065, the same port and the same pin):** `GET
/admin/memory` (heap/stack/sys/goroutines/GC + **two** RSS values: `rss_current_bytes`
and `rss_peak_bytes` — the peak separately, because it does not decrease and hides a leak;
the numbers are raw, in bytes, the unit is in the field name; a 200 ms cache, `ReadMemStats` is
stop-the-world), `GET /admin/stats` (**core** uptime, `uplink_total`/
`downlink_total`, active connections; **without a core all fields are `null` and the status
is 200** — the route describes the daemon and must answer in `idle`/`fatal`), `GET
/admin/logs?tail=N` (the tail of `lxd.log` — the only channel to the **daemon's** log:
gRPC `SubscribeLog` carries the core's logs, while `lxd:` lines, bootstrap errors and panics
go to the file; it reads on into `lxd.log.1` after rotation), `GET /admin/pprof` (a list
with counters; `block`/`mutex` show `enabled:false` and a hint),
`GET /admin/pprof/{name}` (a whitelist of six snapshots — `heap`, `allocs`,
`goroutine`, `threadcreate`, `block`, `mutex`; `debug=2` on `goroutine` = a stack
dump; an unknown name = a 404 JSON, **not** the pprof index page; `/symbol` and
`/cmdline` are not carried over), `GET /admin/pprof/profile|trace?seconds=N`
(a recording over an interval: default 30 s, ceiling 120 — bounded by the server's `IdleTimeout`;
a parallel request = 409), `POST /admin/pprof/block?rate=N` and
`POST /admin/pprof/mutex?fraction=N` (turning on/off; the state lives
only in process memory and does not survive a restart). There is no separate debug port
by construction: the core's `experimental.debug.listen` brings up a second **entirely
unauthenticated** port, while these routes sit behind a client certificate —
the same one that already allows `apply`, that is, strictly the greater privilege.

**mTLS (`--tls`):** the daemon is its own CA — on the first start it self-signs
the server pair (a stable fingerprint in the state-dir; an IO error reading the pair =
a refusal to start, not a silent regeneration of the fingerprint); with zero clients it prints
the invitation `address#fingerprint#code` — **only to an interactive terminal**: under
a service the code is not written to the persistent log (the log outlives the code; instead there is
a hint about `client add`). The client pins the server by fingerprint and registers with
a one-time code (it burns after one client, no TTL — cannot be guessed);
the client pin is required on **both** planes (the TLS config announces ALPN
`h2` — gRPC is dead without it); the only exceptions to the pin are `/admin/enroll`
(behind the code) and the operator routes (loopback-only + Bearer).

**Service (`--service`):** `install` — a system LaunchDaemon (root, for a server,
TUN, before login); `install-user` — a user LaunchAgent (no sudo,
desktop UX); both carry the current command line (minus `--service`) into the plist,
making paths absolute, and create the directories themselves; `--dry-run` — a dry run
(prints the plan and the plist, touching nothing);
`uninstall` (+`--purge`) — remove the service (and optionally the state). **macOS** — a
real install.

**Root runs only a root-owned copy (macOS).** The LaunchDaemon starts not the
file it was installed from, but a copy
`/Library/PrivilegedHelperTools/sing-box-lxd` (`root:wheel 0755`, a flat file by
Apple's convention; the name fits into the 16-character `comm` and contains `sing-box` — `pgrep`/`ps -c`
find the daemon without `-f`; the service label stays `com.leadaxe.sing-box-lxd`; the path is checked from `/`, the copy is placed by an atomic
swap after the sha256 check) with a sidecar `sing-box-lxd.install.json` next to it (`source`, `sha256`, `version`, `installed_at`,
`plist_path`, `label`; readable without root). Only the first element of `ProgramArguments`
changes in the plist. `copy` — the same copy without a plist and without launchd (for the launcher, which
itself runs the core as root); a later `install` binds it without copying again,
a repeated `copy` with the same binary does nothing. `uninstall` removes the
copy only if the sha matches its sidecar. `status` (without root) prints the plist,
the program, the owner and mode, the hashes, the sidecar and the launchd state and exits with code
0 `OK`, 2 `MISMATCH`/`UNSAFE` (a reinstall is needed), 3 `NOT INSTALLED`, 4 `COPY ONLY`, 5 `NOT RUNNING` (fine on disk, the job is not running).
The core under root (`lxd` and `run`) on macOS checks its own binary at start: a service with a launchd
label (`ppid 1` and `XPC_SERVICE_NAME` = the label) on a non-root-owned binary does not start,
any other run under root gets a `WARN`. The self-check exists only on macOS and Windows, where the core
itself installs the service; on Linux and the rest — neither refusal nor `WARN` (SPEC 132). `GET /admin/info` returns `executable` and
`executable_sha256` — the client compares the core by hash, not by path — and also the platform
card `goos`, `goarch`, `platform`, `init_system`, `service` (SPEC 127): the client learns the host's platform, the asset
to download and the init system from the daemon.

**Windows — the SCM service `sing-box-lxd` (SPEC 103).** `LocalSystem`, autostart, dependency
`Tcpip`, restart ×3 after 5 s (and on a stop with a non-zero code), service DACL
`D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)`. The service runs the protected copy
`<ProgramFiles>\sing-box-lxd\sing-box-lxd.exe` (+ `libcronet.dll`, if it was next to the
source) with a sidecar `sing-box-lxd.install.json` (`source`, `version`, `installed_at`,
`service`, `files[{name, sha256}]`, `warnings[{code, text}]`); the invariant — the owner and DACL of
every link from the volume root (SYSTEM/Administrators/TrustedInstaller on ancestors, no foreign write),
no reparse points, a fixed NTFS. install and copy first take
`<ProgramData>\sing-box-lxd` (`state\`, `logs\`) into the ownership of Administrators with a protected DACL,
install stops the service before replacing the image (replacement — temp → sha → `rename` of the old one to
`.old`), and on failure brings the service back up on the previous image. `status` without rights, codes 0/2/3/4/5/1;
an argv[0] that is not the canonical copy — `UNSAFE`. The daemon under SCM — `svc.Run`, working directory =
state, log `logs\lxd.log` with rotation by copying, a self-check (refusal to start only under
SCM), `SetDefaultDllDirectories`, pinning of `libcronet.dll` to the exe directory. Win7-386
builds without `with_lxd` — there is no service. **Linux — print the recipe only** (the principle: everything that changes
the disk is done by the operator): init detection (`/proc/1/comm`, fallbacks
`/etc/openwrt_release` and `/run/systemd/system`), printing a link to the right
section of the guide, the daemon's home + `daemon.json` (the secret is generated by substitution
`$(head -c 32 /dev/urandom …)` — it does not reach the screen), the unit/init script,
the enable commands and the pairing step; `uninstall --purge` prints `rm -rf` rather than
running it.

Roadmap of knobs (not implemented): confirm/dead-man, version history
(content-addressed), a reverse proxy of the internal Clash API, a Linux service
(systemd `LoadCredential=`), scoped tokens. Merging the daemon log into the gRPC stream
`SubscribeLog` (for now there are two feeds: the core over gRPC, the daemon through
`GET /admin/logs`).

## 3. Inputs / Outputs

**Inputs:** a config file on disk (read at start and on SIGHUP; JSONC
is allowed — the core is tolerant); SIGHUP = re-read and apply; SIGINT/SIGTERM =
graceful shutdown; gRPC calls of `daemon.StartedService` (the full protocol,
including the lx observability RPCs: the balancer pool, rules, the DNS stream, etc.).

**Outputs:** a working data plane according to the config; a status stream
(STARTED/STOPPING/STARTING/FATAL with the error text) — one stream sees all
transitions without reconnecting; core logs in the channel's ring buffer and on stderr.
Under a service (stdout is not a terminal) the daemon itself owns `<support>/lxd.log`:
dup2 of stdout/stderr onto the file (everything lands there, including panics) and rotation by
age/size with the limits from daemon.json; in a terminal the log stays on
the screen. darwin/linux — dup2 and `rename`; Windows — one handle for the whole life of the process
(`SetStdHandle`) and rotation by copying with truncation (SPEC 103 §2.12).

## 4. Data flow

```
config file ──read──► daemon ──as a string──► in-process swap of the box instance
     ▲                    │                        │
   SIGHUP                 │ channel (gRPC) LIVES   ▼
                          │ across swaps       data plane
 client ◄── statuses/RPC ─┘
```

The start order is strict: **first** the control listener, **then** the core.

## 5. Rules and guarantees

- The control channel comes up before the first core start and is not closed
  when the config changes or fails; a config change does not break connections and streams.
- **The apply pipeline** (REST and SIGHUP — one entry, applies are
  serialized): the candidate is staged to disk → validation **by a subprocess**
  (`check` by the binary itself, with a timeout; a validation panic does not kill the daemon;
  refusal = 422, the running instance is untouched) → instance swap → last-good
  is rewritten **only after a successful start**; a failed start (bind/tun —
  what a check without Start does not catch) causes an **automatic rollback** to last-good.
- **Root runs only a root-owned file.** The system service (macOS) starts
  a copy in which every path component from `/` is owned by root and closed for writing
  to group/other; a service on another binary does not start. On Windows the same by owner and
  DACL (SPEC 103): the SCM service runs only the protected copy of the set. The copy is replaced only
  atomically and only after the sha256 check; only its own is removed (by the sidecar).
- **The config source at start**: last-good → the seed file (`-c`, if given
  explicitly; the first successful start writes it as last-good) → empty (IDLE).
  The candidate is never loaded at start; an apply interrupted by
  process death is marked in the status (`interrupted_apply`).
- **The client does not run code — it chooses from what the operator listed.** `commands`
  (SPEC 128): the command text is written by the operator into `daemon.json` on the host, the client passes only
  a name (a request body — `400`); the command's environment is facts from the daemon, not client input. The gate is
  the same as for all admin routes, without exceptions (owner's decision 2026-10-12).
- **The boundaries of the core's life are announced to the admin, the policy stays with them.** `hooks` (SPEC 135):
  four scripts in a root-owned directory of the state-dir, the client does not touch them and passes them nothing;
  the daemon guarantees a call on every boundary — including `post_stop` after a process
  panic (`recover` by `core_snapshot.json`) and on `update`/service restart (under `flock`, so that the
  old and new daemon under procd do not mix up the recovery). System DNS and its snapshot are
  the script's business, not the daemon's (issue #12).
- The `fatal` status means "there is no instance"; after a successful rollback the status is
  `started`, and the cause of the failure stays in `last_error` for information.
- Authentication of both planes: with `--tls` — a pinned client
  cert, Bearer is the second factor; without `--tls` there is no encryption and Bearer is the
  only factor, listening on a non-loopback address without `--tls` is not allowed. REST
  compares the secret in constant time.
- The daemon's security rules — whom it defends against, what root may run, write and
  delete — are in [SECURITY](../022-SECURITY/FEATURE.md).

## 6. Limits

- It does not replace the Clash API: if the config contains `experimental.clash_api`,
  it works as usual inside the instance.
- It is not a supervisor of itself: process death is cured by systemd/launchd/SCM.
- **Maintenance from the launcher without SSH — three tasks on one line.** 127: the daemon names
  the platform, the release asset, the host's init and its service status. 128: the operator lists
  root commands in `daemon.json`, the client runs them by name — client code is not executed.
  129: `sing-box lxd update` — the regular `update` command, self-update with a checksum check,
  an atomic swap and a rollback. On Windows only the platform card (127) works: named commands (128) are unix-only, and `lxd update` (129) refuses there and points to the launcher's installer. macOS has 127 and 128, and 129 since 2026-12-09. Linux/OpenWrt has all three.
- It is not a manager of a fleet of cores: one daemon — one core.
- Android (libbox) is not affected (a different entry point).
- Rollback, mTLS, the admin plane, the resource store and the observability plane are
  implemented (056/057/063/065); the macOS and Windows service — 057/100/103; ahead on the
  roadmap — confirm/dead-man, version history, a Clash API reverse proxy,
  a Linux service, scoped tokens.
- The observability plane profiles **the daemon process as a whole**: the core lives
  inside the same process, and it cannot separate "core memory" from "daemon memory"
  — Go has no per-subsystem accounting. The question "which outbound is leaking"
  is answered by a heap profile with function names, not by the numbers of `/admin/memory`.

## 7. Feature tasks

| Task | What it did |
|---|---|
| [055-LXD_DAEMON_SKELETON](../../TASKS/055-LXD_DAEMON_SKELETON/SPEC.md) | The skeleton: the subcommand, the daemon, a channel across instance swaps, SIGHUP reload, FATAL survivability; a demo on macOS |
| [056-LXD_APPLY_ROLLBACK](../../TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md) | The admin plane MVP: REST on the same port, apply with validation-before-kill (a subprocess), last-good, automatic rollback, start without a config (IDLE), restart from last-good; a demo on macOS |
| [057-LXD_MTLS_SERVICE](../../TASKS/057-LXD_MTLS_SERVICE/SPEC.md) | The mTLS channel (the daemon is its own CA, the invitation `address#fingerprint#code`, a one-time code), `client add/list/remove`, start/stop of the core's life, the was_running memory, `--config-force`/`--run`, daemon.json as the only source of connection settings + log rotation; the service `--service=install` (system LaunchDaemon) / `install-user` (LaunchAgent without sudo) / `uninstall [--purge]`, paths are made absolute, directories are created by themselves; device-verified on macOS (both service roles, a crash loop on a cwd-relative path caught and fixed) |
| [063-LXD_RESOURCE_STORE](../../TASKS/063-LXD_RESOURCE_STORE/SPEC.md) | The second use of the admin plane: REST CRUD over file resources (`.srs`, geo databases), addressing by name + sha256 for the diff, a reference guard (409 on a busy name), name sanitizing; a demo on macOS |
| [068-LXD_HOST_TELEMETRY](../../TASKS/068-LXD_HOST_TELEMETRY/SPEC.md) | **Host** telemetry (unlike `/admin/memory`, which is about the process): `GET /admin/host` — CPU split by cores, memory (percent of available, not free), thermal zones as an array, disks with a mark of the state-dir partition, process and system descriptors; `GET /admin/host/interfaces` — all interfaces with raw counters and speeds. Percentages and speeds = deltas with `interval_seconds`; the first measurement returns `null`. A 500 ms cache; outside Linux the shape is the same, what is unavailable is `null`; on darwin the byte counters are extended to 64 bits (the kernel gives 32-bit ones). A live run on macOS |
| [067-LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) | The daemon moved to its own build tag `with_lxd`; `with_lx_command` stayed with the RPCs of SPEC 015 (`URLTestOutbound`, `GetRules`, `GetGroups` — used by LxBox). This allows a build without the daemon but with the command extensions: that is how legacy-Win7 is built now. The logic did not change — only tags and comments |
| [066-LXD_CLIENT_IDENTITY](../../TASKS/066-LXD_CLIENT_IDENTITY/SPEC.md) | The IP → device directory for the network inspector: `GET /admin/clients-info` returns `name`/`mac`/`ssid`/`iface`/`port`/`source` for each client, operator labels through `PUT`/`DELETE` (key = IP or MAC). Five providers with priority by call order (`lease` → `arp` → `bridge` → `wireless` → `label`), platform ones through build tags, the core is not touched; a 60 s cache; a live run on macOS |
| [065-LXD_OBSERVABILITY_PLANE](../../TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md) | Daemon diagnostics: `/admin/memory` (two RSS values — current and peak, a 200 ms cache), `/admin/stats` (core uptime, traffic, connections; without a core `null`, not 503), `/admin/logs` (the tail of `lxd.log` — the **daemon's** log, which is not in the gRPC stream), `/admin/pprof/*` (six snapshots by whitelist, CPU/trace with a ceiling and 409, block/mutex on/off) — behind the same mTLS pin, with no separate debug port; a live run on macOS |
| [100-LXD_ROOT_OWNED_BINARY](../../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) | The system service runs a root-owned copy of the binary, not the file it was installed from (privilege escalation through a user-writable binary in the plist is closed): the copy `/Library/PrivilegedHelperTools/sing-box-lxd` (a flat file), the sidecar `sing-box-lxd.install.json`, `--exec-dir`, `--service=copy` (a copy without a service, for the launcher's classic TUN), `--service=status` with exit codes, uninstall of its own copy only, the `lxd`/`run` self-check under root, `executable`/`executable_sha256` in `/admin/info`; a table test of state transitions |
| [103-LXD_WINDOWS_SERVICE](../../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md) | Done (D): the Windows service (SCM `sing-box-lxd`, LocalSystem, autostart, recovery) on the model of 100 — the protected copy `<ProgramFiles>\sing-box-lxd\` (exe + `libcronet.dll`, a sidecar with `files[]`/`service`/`warnings`), the owner and DACL invariant from the volume root, taking over `<ProgramData>\sing-box-lxd` before the secret is written, install (stop → image replacement → configure → start, rollback to the previous image), copy, uninstall by the sidecar, status without rights with codes 0/2/3/4/5/1; `svc.Run` with the state working directory, log `logs\lxd.log` with rotation by copying, `SetDefaultDllDirectories` and pinning of `libcronet.dll`; `--invite-out`/`--invite-name`, the client name norm, a named enroll replaces the record; the CI job `test-windows`. Confirmed by the owner on Windows 10 through the launcher 2026-09-25; a pair with the launcher's SPEC 141 |
| [124-LXD_DEFAULT_EXEC_DIR_CREATE](../../TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md) | Done (D): a clean macOS has no `/Library/PrivilegedHelperTools` (SMJobBless creates it at the first helper) — `--service=install`/`copy` failed; now they create the last component of the default `root:wheel 0755` after checking the `/Library` chain, dry-run writes `would create`, status/uninstall do not create; an existing directory is checked as in 100 |
| [127-LXD_INFO_PLATFORM](../../TASKS/127-LXD_INFO_PLATFORM/SPEC.md) | Done (D): the platform card in `GET /admin/info` — `goos`/`goarch` (`runtime`), `platform` (the release asset by `GOARM`/`GOMIPS` from build info: `linux-armv7`, `linux-mipsle-softfloat`), `init_system` (the **host's** init: `procd` / `systemd` / `openrc` / `launchd` / `scm` / `""`) and `service` (**this process** is started by the service under it); once at start. The linux detector is shared with the `--service` recipe (`/proc/1/comm`, then probes; +openrc). The launcher stops storing the machine's platform by hand and asking for init |
| [128-LXD_COMMANDS](../../TASKS/128-LXD_COMMANDS/SPEC.md) | Done (D) 2026-10-12: `"commands": {name: string}` in `daemon.json` — the admin lists root commands, the client runs them by name without login (the `sudoers` model); `GET/POST /admin/commands[/{name}]`, detached execution, the outcome next to the daemon log (tmpfs on a router), the `LXD_*` environment from the daemon, the gate is as for the other operator routes (uniform, owner's decision); the boundary of 100 is kept |
| [129-LXD_UPDATE](../../TASKS/129-LXD_UPDATE/SPEC.md) | Done (D) 2026-10-12: `sing-box lxd update` — self-update on Linux from the release's `SHA256SUMS` by `platform` 127, a stream into `.new`, a hardlink `.old`, an atomic `rename`, a restart by init and a rollback; `--dry-run`/`--prerelease`/`--no-restart`; `sing-box version` prints `Platform:`/`Init:`. 2026-11-23 (issue #79): the low-space mode §2.7 — when a second copy next to the binary does not fit, the copies are kept in `/tmp`, the swap goes with the service stopped, a rollback from a gzip copy; `--low-space`. 2026-12-09: macOS (§2.8) — the same flow through launchd (`kickstart -k`), a check that "this file is the service's program", rewriting the copy's sidecar, the installer writes `commands.update`; a live run on a Mac passed |
| [132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY](../../TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md) | Done (D) 2026-10-14: the binary self-check at start under root — only macOS and Windows; on Linux (incl. OpenWrt) and the rest it is removed entirely — a launchd WARN with unexecutable advice (issue #40, Asus Merlin `/` = `0777`) |
| [135-LXD_HOOKS](../../TASKS/135-LXD_HOOKS/SPEC.md) | Done (D) 2026-10-17; the owner's manual checks (the Mac launcher, `kill -9`, `update` on RouteRich) are open: the scripts `pre_start`/`post_start`/`post_reload`/`post_stop` in `<state_dir>/hooks/`, the `hooks` key in `daemon.json` (`enabled`, `timeout_seconds`, `unsafe_skip_owner_check`); the environment `LXD_EVENT`/`LXD_REASON`/`LXD_TUN_*`/`_PREV`; `pre_start` fail-closed, `post_*` idempotent; the daemon's `core_snapshot.json` and `post_stop(recover)`; synchronous execution, output to a file, `flock`, a root-owned gate; the `hooks` status in `/admin/status`; a `// lx:` accessor `InterfaceName()` on the tun inbound |
| [159-LXD_RESOURCE_REPLACE](../../TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md) | Implemented (I) 2026-11-23: `PUT` of a rule set (`.srs`/`.json`) that the active or last-good config references replaces the file: before the swap the set is loaded the same way as in the core (a bad one → 422); the previous copy is kept until the core has re-read the new one on the fly or started with it, and is restored if the core did not accept it or the start failed. Other files and `DELETE` — 409 as in 063 |
| [176-LXD_TAILSCALE_STATE_GC](../../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) | Implemented (I), in releases since `v1.14.7-lx.50`, the current form since `v1.14.8-lx.53`: the daemon's Tailscale zone is `tailscale.dir` (default `<state_dir>/tailscale`). A node without `state_directory` gets `<zone>/<tag>-<hash>` in the config copy for the core, without `taildrop_directory` — a folder under `tailscale.taildrop_dir`; a path the config sets outside the zone is kept with a `WARN`, the text sent and `active_sha256` do not change. Unoccupied directories of the zone are deleted by the daemon itself after 7 days of its own running (`tailscale.state_retention_days`, turned off by `tailscale.state_gc: false`, records in `tailscale_gc.json`, the machine clock does not take part); `DELETE` by name or tag, `touch` extends the term of disabled nodes. Deletion through `os.Root` without following symlinks, those occupied by the active or last-good config — 409. The extra roots `tailscale_state_roots` were rejected by the owner and cleaned out before the release; classic mode is not affected |
| [180-LXD_DAEMON_JSON_SECTIONS](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) | Implemented (I) 2026-12-10, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2`: `daemon.json` by sections (`api`, `daemon`, `core`, `resources`, `tailscale`, `clients`, `commands`, `hooks`), the old flat form converted by the daemon after its core first starts, with `daemon.json.bak`; the process works from `core.dir` (default `<state_dir>/core`); `resources.dir` and `tailscale.dir` configurable, checked at start (not equal, not nested, not containing `state_dir`); `/admin/info` serves the four paths; the core's log file bounded by `core.log` with copy-and-truncate; explicit Tailscale paths outside the zone kept with a `WARN`, `tailscale.state_gc`, received Taildrop files in `tailscale.taildrop_dir` (the system temporary directory by default) |
| [181-LXD_TAILDROP_FILE_OWNER](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) | Implemented (I) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2`: received Taildrop files belong to `tailscale.taildrop_owner` (default `nobody`), `0600`, set by one hook right after the core creates a partial file; the Taildrop folders stay root's (`0750`, the owner's group), so only root writes them; every directory down to a Taildrop folder root's and writable only by root, an existing folder with the owner's group; on every start root's files in the daemon's folders go to the owner; `taildrop_dir` and a connection's folder must not overlap the daemon's directories; a folder that cannot be used turns Taildrop off on its nodes (`disable_taildrop` in the core's copy, a `WARN`), with no fallback folder |
| [182-LXD_CORE_CLOSE_DEADLINE](../../TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md) | Implemented (I) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2`: a close of the core that does not return ends the daemon — one line to the daemon's log past the core's `log` section, a record `core_close_timeout.json` in the state directory, exit code 1 — right after the close watchdog's report, at the latest 31 s; the init system restarts it with the last good config; a core that failed to start and hung is not started again by itself with the same config and daemon version (status `fatal`, an apply or an explicit start is accepted); `core_close_timeout` in `GET /admin/status` until a successful apply, start or rollback; a successful apply resets `interrupted_apply`; the OpenWrt service templates set `respawn 3600 5 0` |
| [183-LXD_FOREIGN_DIRS](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) | Implemented (I) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2`: a function of the daemon whose folder another user can write is skipped with a `WARN` and an entry in `/admin/info.path_problems`; a trusted folder belongs to root or the daemon's user and no one else writes it, a root's sticky folder above is allowed, a link on the way only if root's or the daemon user's. The core's log goes to the daemon's log, the daemon's log to the system log, Tailscale cleanup and the resource routes are off (`503`), an unusable `taildrop_owner` follows 181 §2, an untrusted `core.dir` keeps the daemon up without the core (`503` on apply and start). An untrusted state directory is the only refusal of the start; under a service manager such start errors and a control address not yet there wait up to an hour; procd and systemd stop the service after 10 quick exits within 10 minutes |

## 8. Maintenance notes

- The `daemon.StartedService` contract is shared with the Android line and the upstream
  desktop daemon; its semantics are changed by upstream without semver. A change in the
  semantics of config apply will affect us too — caught by a build and an
  end-to-end run.
- Apply kills the old instance **before** parsing the new one — "check before
  kill" (like the SIGHUP path of `sing-box run`) and the automatic rollback have to be built
  on top, in the admin plane.
- The subcommand is registered by its own file through `init()` — there are no edits in
  upstream files; it gives no conflicts on upstream merges.
- In release builds the `with_lxd` tag is already on; without the tag the package builds
  empty (a stub) — both sides are checked by CI. The tag is **separate** from
  `with_lx_command` (which gates the RPCs of SPEC 015 — `URLTestOutbound`, `GetRules`,
  `GetGroups`, which LxBox lives on): removing `with_lxd` removes the daemon and
  leaves the RPCs working. That is how legacy-Win7 is built: without `with_lxd` it has neither the
  daemon nor the Windows service (SPEC 067, SPEC 103).
