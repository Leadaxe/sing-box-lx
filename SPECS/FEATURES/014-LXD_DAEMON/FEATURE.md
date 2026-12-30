# FEATURE 014 — LXD_DAEMON — the headless daemon `sing-box lxd`

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | `with_lxd`; without it the subcommand does not exist. In `LX_TAGS` (desktop and router binaries), not in the Windows 7 build |
| State | ✅ Shipped: macOS, Windows, Linux and OpenWrt. The `daemon.json` sections, the Taildrop file owner, the close deadline and the folder check are in releases since `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2` |

> 📖 Installation, every key and every route with examples are in the operator's guide,
> [docs-lx/lxd-daemon.md](../../../docs-lx/lxd-daemon.md).

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Command line](#command-line)
  - [`daemon.json`](#daemonjson)
  - [Admin routes](#admin-routes)
  - [Observability routes](#observability-routes)
  - [Client trust](#client-trust)
  - [Service on macOS](#service-on-macos)
  - [Service on Windows](#service-on-windows)
  - [Service on Linux](#service-on-linux)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The daemon `sing-box lxd` runs the core inside its own process and keeps the control channel
(gRPC and REST on one port) in that process. The channel therefore survives a config change, a
config that does not start and a stopped core, and the host can be controlled remotely.

`sing-box run` restarts as a whole on SIGHUP: the control channel dies with the instance, and a
config that does not start leaves the host without control. `lxd` separates the two. A long-lived
process holds the channel, and a config change swaps the core object inside that process. Control
is available while the data plane is down.

The consumers are the launcher, `grpcurl` and other tools, and dashboards. The gRPC protocol is
the one of the Android line (CommandClient), so a call added for the phone works on the server
too, and the other way round.

## Controlled parameters

### Command line

| Key | Type and default | Meaning |
|---|---|---|
| `lxd` | subcommand without arguments | start the daemon |
| `-c <file>` | path, optional | the seed config, used only while there is no last-good config. Without it the daemon starts empty (`idle`). `-C` directories are not supported |
| `--config-force <file>` | path | always boot from this file, over last-good; after a successful start it becomes last-good |
| `--run` | flag | start the core whatever the recorded run state is. Without it the record (`was_running`) decides; a state directory without a record starts the core if there is a config |
| `--state-dir` | path, `lxd-state`; for the service `<support>/state`, on Windows `<ProgramData>\sing-box-lxd\state` | the daemon's directory: `daemon.json`, last-good, the candidate, the run state, the server key pair, the trusted clients |
| `--service` | `install` \| `install-user` \| `copy` \| `uninstall` \| `status` | install as a service, a protected copy without a service, removal, a report. On Windows `install`, `copy` and `uninstall` need an elevated token, `status` needs no rights, `install-user` is refused |
| `--exec-dir <dir>` | path; macOS `/Library/PrivilegedHelperTools`, Windows `<ProgramFiles>\sing-box-lxd` | with `--service` — the directory of the protected copy and its sidecar file. A missing directory is created |
| `--allow-unsafe-exec` | flag, debugging | the service starts from a binary that is not the protected copy, with a `WARN` instead of a refusal |
| `--purge` | flag | with `--service=uninstall` — delete the state directory too (on Windows the whole `<ProgramData>\sing-box-lxd`, including the launcher's `classic.log`) |
| `--keep-copy` | flag | with `--service=uninstall` — remove the service and leave the protected copy with its sidecar |
| `--dry-run` | flag | with `--service` (except `status`) — print the plan and change nothing |
| `--invite-out <file>` | path | with `--service=install` (macOS, Windows) and `client add` (all systems) — write the invite into a new file instead of stdout. An existing file is a refusal before any change; if the code is not issued within 15 s, `install` exits with 1, the service stays, the file is deleted |
| `--invite-name <name>` | string; `singbox-launcher` with `--invite-out`, otherwise empty | with `--service=install` — the name of the client the invite pairs |
| `client add [--name] \| list \| remove <tag>` | subcommands | issue an invite, list and revoke trusted clients of a running daemon. A name is empty or 1–64 printable characters. A named invite replaces the client with the same name, an unnamed one adds a client |
| `update` | subcommand; Linux, macOS | update this binary from the release and restart the service ([129](../../TASKS/129-LXD_UPDATE/SPEC.md)) |

### `daemon.json`

`<state-dir>/daemon.json` (`0600`) is the only source of the connection settings: the command has
no flags for them. Without the file the defaults below apply. Only `--service=install` or the
operator creates it. The keys are grouped by sections
([180](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)); a file in the old flat form is read, and
the daemon rewrites it after the first start of the core, keeping the previous one as
`daemon.json.bak`.

| Key | Default | Meaning |
|---|---|---|
| `api.listen` | `127.0.0.1:9091` | a `"host:port"` string or `{"address": [...], "port": N}`: several addresses, both planes on each, all of them or none. The first address is the advertised one |
| `api.tls` | `false` | mTLS with client enrollment; `false` is plain h2c for loopback and development |
| `api.secret` | empty: made at the start with `api.tls`, off without it | the Bearer secret of the operator routes; without `api.tls` it is the only check on both planes, and an empty one leaves them to programs, not web pages ([218](../../TASKS/218-LXD_LOCAL_AUTH/SPEC.md)) |
| `daemon.log` | 1 MB, 1 backup, 24 h | the daemon's log file and its rotation limits. 0 or no key is the default; there is no "unlimited" |
| `core.dir` | `<state_dir>/core` | the working directory of the process: relative paths of the config are taken from it |
| `core.log` | 3 MB, 1 backup, 24 h | the limits of the core's own log file when the config sets `log.output` to a file |
| `resources.dir` | `<state_dir>/resources` | the store of files the config refers to |
| `tailscale.*` | `<state_dir>/tailscale`, 7 days, on | the state directories of Tailscale nodes (`dir`, `state_gc`, `state_retention_days`) and received Taildrop files (`taildrop_dir`, `taildrop_owner`, `taildrop_retention_days`) |
| `clients.dhcp_lease_files` | the files of the distribution | the lease files for the names of LAN devices |
| `commands` | none | named root commands `{name: command}` that a client starts by name ([128](../../TASKS/128-LXD_COMMANDS/SPEC.md)); Unix only |
| `hooks` | off | `{enabled, timeout_seconds, unsafe_skip_owner_check}` — the admin's scripts at the points of the core's life ([135](../../TASKS/135-LXD_HOOKS/SPEC.md)); Unix only |

### Admin routes

| Route | What it does |
|---|---|
| `POST /admin/apply` | the body is a config: 200, 422 for an invalid one, 500 for a failure with `rolled_back` |
| `POST /admin/rollback` | return to last-good; 404 if there is none |
| `POST /admin/start`, `POST /admin/stop` | start and stop the core apart from the config; the stop is remembered |
| `GET /admin/config` | the active config, the text the client sent |
| `GET /admin/status` | `idle`, `started` or `fatal`, the hashes of the active and last-good configs, `last_error`, `interrupted_apply`, `hooks`, `core_close_timeout` |
| `GET /admin/info` | the daemon's card: version, directories, `executable` and `executable_sha256`, `path_problems`, and the platform — `goos`, `goarch`, `platform` (the release asset), `init_system`, `service` ([127](../../TASKS/127-LXD_INFO_PLATFORM/SPEC.md)). A client compares cores by hash, not by path |
| `/admin/resources` | list, upload, read and delete the files of the config. While the active or last-good config refers to a name, `DELETE` answers 409, and `PUT` replaces only a rule set the core can load ([159](../../TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md)) |
| `/admin/tailscale-state` | list and delete the state directories of Tailscale nodes; `touch` extends the term of disabled nodes ([176](../../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)) |
| `/admin/commands` | list the named commands, start one by name, read its outcome |
| `POST /admin/enroll` | register a client by a one-time code; the only route open before trust |
| `GET /admin/clients`, `POST /admin/client-code`, `POST /admin/client-remove` | the operator routes behind `lxd client …`: loopback only, no client certificate |

### Observability routes

They share the port and the client certificate with the admin routes
([065](../../TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md)).

| Route | What it returns |
|---|---|
| `GET /admin/memory` | heap, stack, goroutines, GC and two RSS values, `rss_current_bytes` and `rss_peak_bytes`: the peak never decreases and would hide a leak. Cached for 200 ms, because `ReadMemStats` stops the process |
| `GET /admin/stats` | the core's uptime, traffic and active connections; without a core every field is `null` and the code is 200 |
| `GET /admin/logs?tail=N` | the tail of `lxd.log`, the daemon's own log. The gRPC `SubscribeLog` carries the core's log only |
| `GET /admin/pprof`, `GET /admin/pprof/{name}` | the list of profiles and six snapshots: `heap`, `allocs`, `goroutine`, `threadcreate`, `block`, `mutex`. An unknown name is a 404 in JSON |
| `GET /admin/pprof/profile`, `GET /admin/pprof/trace` | a recording for `seconds=N`: 30 s by default, at most 120. A second concurrent recording gets 409 |
| `POST /admin/pprof/block`, `POST /admin/pprof/mutex` | turn the two lock profiles on and off until the restart |
| `GET /admin/host`, `GET /admin/host/interfaces` | the machine, not the process: CPU, memory, temperature, disks, descriptors, interface counters ([068](../../TASKS/068-LXD_HOST_TELEMETRY/SPEC.md)). What the system does not give is `null` |
| `GET /admin/clients-info` | the "IP → device" directory with the operator's labels ([066](../../TASKS/066-LXD_CLIENT_IDENTITY/SPEC.md)) |

There is no separate debug port. The core's `experimental.debug.listen` opens a port without
authentication; these routes sit behind the certificate that already allows `apply`.

### Client trust

With `api.tls` the daemon is its own CA. On the first start it signs the server key pair, and its
fingerprint stays in the state directory. A pair that cannot be read is a refusal to start, not a
new fingerprint. A broken pair with no client enrolled is a first start cut short, and a new pair is
made; with clients enrolled it is a refusal too.

- **Enrollment.** The invite is `address#fingerprint#code`. The client pins the server by the
  fingerprint and registers with the code, which works for one client.
- **The code does not reach the log.** With no clients the daemon prints an invite only to an
  interactive terminal; under a service it prints a hint about `client add`, because the log
  outlives the code.
- **A trusted certificate is the client's full credential** on both planes; a client never learns
  `api.secret`. The secret belongs to the operator on the host.
- **A revocation is immediate**: the client also loses the gRPC streams it has open.
- **Routes without a certificate** are `/admin/enroll` (by the code) and the operator routes
  (loopback and the secret). `GET /admin/status` accepts either way: `lxd update` reads it on the
  host.
- **The host's own commands** compare the daemon's certificate with `server_cert.pem` of the state
  directory before a request ([218](../../TASKS/218-LXD_LOCAL_AUTH/SPEC.md)).

### Service on macOS

`install` sets up a system LaunchDaemon that runs as root before login, `install-user` a
LaunchAgent of the user without `sudo`. Both carry the current command line into the plist with
absolute paths and create the directories. Root does not touch a user's folder: under `sudo`
`install-user` is refused, and `uninstall` removes the system service only and names the agent it left.

The system service runs a root-owned copy of the binary, not the file it was installed from
([100](../../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md)):

- **The copy** is `/Library/PrivilegedHelperTools/sing-box-lxd`, `root:wheel 0755`. It is swapped
  atomically after a sha256 check, and every directory from `/` down is checked.
- **The sidecar** `sing-box-lxd.install.json` next to it holds the source, the hash, the version
  and the plist path. `uninstall` deletes the copy only if its hash matches the sidecar.
- **`copy`** places the same copy without a service, for the launcher that runs the core as root
  itself. A later `install` uses this copy.
- **`status`** works without root and answers with the exit code: 0 `OK`, 2 `MISMATCH` or
  `UNSAFE`, 3 `NOT INSTALLED`, 4 `COPY ONLY`, 5 `NOT RUNNING`.
- **The self-check.** A launchd service on a binary that is not root-owned does not start; any
  other run as root gets a `WARN`. The check exists only on macOS and Windows, where the core
  installs the service itself ([132](../../TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md)).

### Service on Windows

`install` creates the SCM service `sing-box-lxd`: `LocalSystem`, autostart, dependency on `Tcpip`,
three restarts 5 s apart ([103](../../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md)).

- **The copy** is `<ProgramFiles>\sing-box-lxd\sing-box-lxd.exe` with `libcronet.dll`, if it lay
  next to the source, and a sidecar with the hash of each file. The owner and the DACL are checked
  on every directory from the volume root; reparse points are refused, the volume is a fixed NTFS.
- **The data** `<ProgramData>\sing-box-lxd` (`state\`, `logs\`) is taken into the ownership of
  Administrators with a protected DACL before the secret is written; what the command creates there
  belongs to Administrators from the first run, whatever shell it is started from
  ([208](../../TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.md)).
- **`install`** stops the service before it replaces the binary and brings the service back on the
  previous binary if a step fails.
- **`status`** needs no rights; its codes are the ones of macOS, and 1 for an error.
- **Under SCM** the daemon loads `libcronet.dll` only from the directory of the binary and rotates
  `logs\lxd.log` by copying: a file held open cannot be renamed on Windows.

### Service on Linux

`--service` changes nothing on the disk and prints a recipe for the operator. It detects the init
system (`/proc/1/comm`, then `/etc/openwrt_release` and `/run/systemd/system`) and prints the
daemon's directory, `daemon.json`, the unit or init script, the enable commands and the pairing
step. The secret is generated by the shell commands of the recipe and does not reach the screen; without one the recipe stops.
`uninstall --purge` prints `rm -rf` and does not run it.

## Inputs

- a config: the file of `-c` or `--config-force`, read at start and on SIGHUP, or the body of
  `POST /admin/apply`; comments are allowed;
- signals: SIGHUP re-reads and applies the file, SIGINT and SIGTERM stop the daemon;
- gRPC calls of `daemon.StartedService`, including the calls of
  [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md).

## Outputs

- a working data plane;
- a stream of statuses (`STARTED`, `STOPPING`, `STARTING`, `FATAL` with the error text): one stream
  sees every transition without reconnecting;
- the core's log in the channel;
- the daemon's log. Under a service the daemon owns `lxd.log`: stdout and stderr go there, panics
  included, and the file is rotated by age and size. In a terminal the log stays on the screen.

## Data flow

```
config file ──read──► daemon ──as a string──► in-process swap of the box instance
     ▲                    │                        │
   SIGHUP                 │ channel (gRPC) LIVES   ▼
                          │ across swaps       data plane
 client ◄── statuses/RPC ─┘
```

The control listener comes up before the core.

## Rules and guarantees

### Config and the core's life

- **The channel does not depend on the core.** It opens before the first start of the core and
  stays open when a config changes or fails; client streams are not broken.
- **An apply is checked before the old core stops.** REST and SIGHUP share one queue. The candidate
  goes to the disk, a subprocess of the same binary runs `check` with a timeout, and a refusal
  (422) leaves the running core untouched. Then the instance is swapped.
- **A failed start rolls back to last-good.** Last-good is rewritten only after a successful start.
  After a rollback the status is `started`, and the reason stays in `last_error`; `fatal` means
  there is no instance.
- **The config at start** is last-good, then the file of `-c`, then none (`idle`). The candidate is
  never loaded at start; an apply interrupted by the death of the process is marked
  `interrupted_apply` until the next successful apply.
- **A core that does not close ends the daemon** ([182](../../TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)).
  The daemon writes the reason to its log and to `core_close_timeout.json` and exits with 1, at the
  latest 31 s after the close began; the init system starts it again with last-good. A core that
  failed to start and then hung is not started again by itself with the same config and version.

### What runs as root

- **Root runs only a protected file**, and the copy is replaced only atomically after a hash check
  ([macOS](#service-on-macos), [Windows](#service-on-windows)).
- **A client chooses from what the operator listed.** The text of a command is written in
  `daemon.json` on the host, the client sends only a name, and a request body gets 400. The command
  receives facts from the daemon in `LXD_*`, no client input.
- **Hooks announce the points of the core's life.** The scripts `pre_start`, `post_start`,
  `post_reload` and `post_stop` lie in `<state_dir>/hooks/`, and their owner is checked before
  every run. A failed `pre_start` cancels the start. `post_stop` is called after a crash of the
  process too, with the reason `recover` and the facts from `core_snapshot.json`. The system DNS is
  the script's job, not the daemon's (issue [#12](https://github.com/Leadaxe/sing-box-lx/issues/12)).
- **A folder another user can write turns off the function that needs it**
  ([183](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md)): one `WARN`, an entry in
  `/admin/info.path_problems`, and `503` from the routes concerned. An untrusted `core.dir` leaves
  the daemon up without the core. An untrusted state directory is the only refusal to start.
- **An option that upstream is about to remove does not end the daemon**
  ([206](../../TASKS/206-LXD_DEPRECATED_NO_EXIT/SPEC.md)): it only warns, as libbox does, while
  `sing-box run` exits.
- The general rules — whom the daemon defends against, what root may run, write and delete — are in
  [SECURITY](../022-SECURITY/FEATURE.md).

### Tailscale under the daemon

- **The state of a node** without its own `state_directory` lies in `<tailscale_dir>/<tag>-<hash>`.
  A path from the config is kept; one outside the zone gets a `WARN`. The daemon changes only the
  copy the core receives, so `active_sha256` stays the hash of the text the client sent.
- **Unused directories** are deleted after 7 days of the daemon's own running time; the machine
  clock plays no part. A directory used by the active or last-good config is not deleted.
- **Received Taildrop files** belong to `taildrop_owner` (`nobody` by default), `0600`; the folders
  stay root's ([181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md)). A folder that cannot be used
  turns Taildrop off on its nodes.

### Waiting and restarts

- A start error that a restart does not fix, or a control address that does not exist yet, keeps the
  daemon under a service manager waiting for up to an hour. Started from a terminal, it exits at
  once.
- procd and systemd stop the service after 10 quick exits within 10 minutes.

## Boundaries

- The daemon does not replace the Clash API: `experimental.clash_api` of the config works as usual.
- The daemon does not restart itself: systemd, procd, launchd or SCM does.
- One daemon runs one core.
- Android (libbox) is not affected: it has another entry point.
- `/admin/memory` and `/admin/pprof` describe the whole process. Go does not count memory by
  subsystem, so a leaking outbound is found by the function names in a heap profile.
- Without `api.tls` there is no encryption, and the daemon does not check that the address is
  loopback: plain mode on a LAN address is protected by the Bearer secret only.
- Maintenance from the launcher without SSH depends on the system:

| | Linux, OpenWrt | macOS | Windows |
|---|---|---|---|
| Platform card ([127](../../TASKS/127-LXD_INFO_PLATFORM/SPEC.md)) | yes | yes | yes |
| Named commands ([128](../../TASKS/128-LXD_COMMANDS/SPEC.md)) | yes | yes | no |
| `lxd update` ([129](../../TASKS/129-LXD_UPDATE/SPEC.md)) | yes | yes | refused, points to the launcher's installer |

Not implemented: confirmation of an apply with automatic return, version history of configs, a
reverse proxy of the Clash API, automatic installation of the service on Linux, tokens with limited
rights, the daemon's log in the gRPC stream.

## Tasks of the feature

The statuses are those of the tasks: `C` and `D` — done, `I` — implemented.

| Task | What it did | Status |
|------|-------------|--------|
| [055 — LXD_DAEMON_SKELETON](../../TASKS/055-LXD_DAEMON_SKELETON/SPEC.md) | The subcommand, the core in the daemon's process, a channel across instance swaps, reload by SIGHUP | C |
| [056 — LXD_APPLY_ROLLBACK](../../TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md) | The admin plane: apply with a check before the swap, last-good, automatic rollback, start without a config | C |
| [057 — LXD_MTLS_SERVICE](../../TASKS/057-LXD_MTLS_SERVICE/SPEC.md) | mTLS with one-time codes, `client add/list/remove`, the remembered run state, `daemon.json`, log rotation, the macOS service | D |
| [063 — LXD_RESOURCE_STORE](../../TASKS/063-LXD_RESOURCE_STORE/SPEC.md) | The store of files the config refers to, with sha256 and a refusal to delete a used one | C |
| [065 — LXD_OBSERVABILITY_PLANE](../../TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md) | Memory, stats, logs and pprof of the daemon on the same port | C |
| [066 — LXD_CLIENT_IDENTITY](../../TASKS/066-LXD_CLIENT_IDENTITY/SPEC.md) | The "IP → device" directory with the operator's labels | D |
| [067 — LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) | The daemon under its own tag `with_lxd`, apart from the RPCs of `with_lx_command` | C |
| [068 — LXD_HOST_TELEMETRY](../../TASKS/068-LXD_HOST_TELEMETRY/SPEC.md) | CPU, memory, temperature, disks and interfaces of the machine | D |
| [100 — LXD_ROOT_OWNED_BINARY](../../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) | The macOS service runs a root-owned copy; `copy`, `status`, `--exec-dir`; also in [SECURITY](../022-SECURITY/FEATURE.md) | D |
| [103 — LXD_WINDOWS_SERVICE](../../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md) | The Windows service with a protected copy; `--invite-out`, `--invite-name` | D |
| [124 — LXD_DEFAULT_EXEC_DIR_CREATE](../../TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md) | `install` and `copy` create `/Library/PrivilegedHelperTools`, which a clean macOS does not have | D |
| [127 — LXD_INFO_PLATFORM](../../TASKS/127-LXD_INFO_PLATFORM/SPEC.md) | The platform card in `/admin/info` | D |
| [128 — LXD_COMMANDS](../../TASKS/128-LXD_COMMANDS/SPEC.md) | Named root commands of the operator | D |
| [129 — LXD_UPDATE](../../TASKS/129-LXD_UPDATE/SPEC.md) | `lxd update` with a checksum check, an atomic swap and a rollback; a mode for devices with little space | D |
| [132 — LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY](../../TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md) | The self-check of the binary only on macOS and Windows | D |
| [135 — LXD_HOOKS](../../TASKS/135-LXD_HOOKS/SPEC.md) | The admin's scripts at the points of the core's life | D |
| [159 — LXD_RESOURCE_REPLACE](../../TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md) | Replacing a rule set the config refers to, with the previous copy kept until the core accepts the new one | I |
| [176 — LXD_TAILSCALE_STATE_GC](../../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) | The daemon owns the state directories of Tailscale nodes and deletes unused ones | I |
| [180 — LXD_DAEMON_JSON_SECTIONS](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) | `daemon.json` by sections, the core's own working directory, configurable folders | I |
| [181 — LXD_TAILDROP_FILE_OWNER](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) | Received Taildrop files do not belong to root; also in [SECURITY](../022-SECURITY/FEATURE.md) | I |
| [182 — LXD_CORE_CLOSE_DEADLINE](../../TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md) | A close of the core that does not return ends the daemon | I |
| [183 — LXD_FOREIGN_DIRS](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) | A function whose folder another user can write is off; also in [SECURITY](../022-SECURITY/FEATURE.md) | I |
| [208 — LXD_WINDOWS_DATA_OWNER](../../TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.md) | The data folders on Windows belong to Administrators from the first command | I |
| [218 — LXD_LOCAL_AUTH](../../TASKS/218-LXD_LOCAL_AUTH/SPEC.md) | The host's commands recognise the daemon by its certificate, mTLS always has a secret, the plain mode answers programs only | I |

## Documentation

- [docs-lx/lxd-daemon.md](../../../docs-lx/lxd-daemon.md) — the operator's guide: installation per system,
  every key and every route with examples.
- [docs-lx/lxd-grpc-api.md](../../../docs-lx/lxd-grpc-api.md) — the gRPC API of the core under the daemon.

## Maintenance notes

- **The contract `daemon.StartedService` is shared** with the Android line and upstream's desktop
  daemon, and upstream changes its semantics without a version. A change in how a config is applied
  affects the daemon too; the build and an end-to-end run catch it.
- **Upstream's apply stops the old instance before it parses the new config.** The check before the
  stop and the automatic rollback are ours, in the admin plane.
- **No upstream file is edited for the subcommand**: it registers itself through `init()` in
  `cmd/sing-box/cmd_lxd_lx.go`, and a merge gives no conflicts there.
- **`with_lxd` and `with_lx_command` are separate tags**
  ([067](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md)). The second one gates `URLTestOutbound`,
  `GetRules` and `GetGroups`, which LxBox uses. The Windows 7 build has the RPCs and no daemon. CI
  builds the package both with `with_lxd` and without it.
- **A restart under procd can start the new daemon before the old one has closed the TUN.** The boot
  retries while the device is busy ([129 §2.6](../../TASKS/129-LXD_UPDATE/SPEC.md)).
