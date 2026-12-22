# SPEC: 057 — LXD_MTLS_SERVICE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — mTLS channel with client enrollment, system service, start/stop, run-state memory |
| Status | D (done) — in the tree, units green, device-verified on macOS: mTLS enrollment, both service roles (user without sudo + system under sudo), a crash loop on a cwd-relative path caught and fixed |
| Branch | `lx` |
| Base | `02357244a` ([SPEC 055](../055-LXD_DAEMON_SKELETON/SPEC.md)) + the [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.md) diff |
| Related | [SPEC 055](../055-LXD_DAEMON_SKELETON/SPEC.md), [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.md), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** only package `lxd/` (new files tlsca/clients/localclient/service_*) and
`cmd/sing-box/cmd_lxd_lx.go`. Upstream files are not touched.

## Contents

- [Why](#why)
- [Design (the owner's, 2026-08-08)](#design-the-owners-2026-08-08)
- [Verification](#verification)
- [From the 056 review (included in this same code)](#from-the-056-review-included-in-this-same-code)
- [From the 055–057 review (multi-agent, 2026-08-08; included right after)](#from-the-055057-review-multi-agent-2026-08-08-included-right-after)
- [Revision of the ownership model (2026-08-09): daemon.json is the daemon's home](#revision-of-the-ownership-model-2026-08-09-daemonjson-is-the-daemons-home)

## Why

The design session with the owner (2026-08-08) fixed the daemon's CLI contract and
the access model. The skeleton ([055](../055-LXD_DAEMON_SKELETON/SPEC.md)) and apply ([056](../056-LXD_APPLY_ROLLBACK/SPEC.md)) give a local loopback channel without
encryption. A remote server needs a mutually authenticated channel,
client enrollment on the WG-peer model, control of the core's life separate from the
config, state recovery after a restart and installing the daemon as a
system service with one command.

## Design (the owner's, 2026-08-08)

**CLI contract.** The daemon is the bare command `sing-box lxd` (not `run`): the port is built in
(`--listen`, default `127.0.0.1:9091`), `-c` is optional. Client management is
`sing-box lxd client add|list|remove`.

**Config source and start.** `--config-force <file>` — always boot from it;
otherwise last-good; otherwise the `-c` seed; otherwise idle. `--run` forces the core up;
without it the start is decided by the run-state memory (`was_running` in state-dir:
"1"/"0"; no file = a fresh state, the intent was never written, and if a config
exists the core starts: the [056](../056-LXD_APPLY_ROLLBACK/SPEC.md) contract "`-c` on a clean host boots" is kept). The upstream boxdd model: a restart restores "as it was";
an explicit `/admin/stop` writes "0" and survives restarts, a successful apply and
auto-rollback write "1".

**start/stop.** `/admin/start` and `/admin/stop` control the life of the core without touching
the daemon and the channel; stop writes "stopped" into the memory (a restart will not bring the core up).

**mTLS + enrollment.** The daemon is its own CA (`--tls`): on the first start it
self-signs the server pair (ECDSA P-256, stable fingerprint in state-dir;
an IO error reading the pair or a key without a cert = start refused, there is no regeneration: it would invalidate all pins without a warning). The TLS config advertises ALPN
`h2, http/1.1` — without `h2` the gRPC plane over TLS is unreachable for
grpc clients. No registered clients → it prints an invitation
`address#fingerprint#code`, only to an interactive terminal (stdout TTY): under
a service the code is not written to the persistent log (the code has no TTL and the 0644 log is kept; the log gets a hint about `client add`). The launcher pins the server by the fingerprint from the
string, generates its own client pair, `POST /admin/enroll` with the code → the server
pins the client cert. The code is one-time (it burns after one client is enrolled),
without a TTL (it cannot be guessed — `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, 3 groups
of 4). All planes (admin REST and gRPC observation) require a pinned
client cert; enroll is the only route to trust, behind a one-time
code. The operator routes (`/admin/clients`, `/admin/client-code`,
`/admin/client-remove`) are an exception from the pin for the CLI on the
host itself: loopback-only (RemoteAddr) + Bearer; minting a code = issuing trust, and it is not
reachable from the network. `client add [--name]` mints a new code on a live daemon (without a restart; the operator's label wins over the name suggested by the client at
enroll), `list`/`remove` — viewing and revoking.

**Secret.** ⚠️ The paragraph below is the original design, cancelled by the revision "daemon.json is the daemon's home": `--secret-file`, env and `--secret` are removed entirely, the secret
lives only in daemon.json, and Bearer is an operator mandate, not a second factor
on top of the pin. Kept for the history of the decision.

~~`--secret-file` (0600) → env `SING_BOX_LXD_SECRET` → argv flag
`--secret` (visible in ps); constant-time comparison. Bearer is a second factor
on top of the pin. `--secret` is not carried into the service: the plist is world-readable, so
install/install-user/print with `--secret` **refuse** with a hint about
`--secret-file` (silently disarming the service is forbidden).~~

**Service.** `--service=install|install-user|uninstall|print`. `install` is
a system LaunchDaemon (root, for a server: TUN, before login, `/Library/…`);
`install-user` is a user LaunchAgent (no sudo, desktop UX like ordinary
.app bundles, `~/Library/…`, `gui/<uid>`). Both roles carry the daemon's command line
(minus `--service`) into the plist (`RunAtLoad`+`KeepAlive` = the launchd analog of
`Restart=always`), making all paths absolute (state-dir/config-force/`-c`) — otherwise
a launchd unit with cwd `/` crash-loops on a relative `--state-dir`; the service's default
state-dir is `<support>/state` (absolute). install itself creates the log/state
directories (`0700` — the server key, trusted clients and last-good are inside).
`print` is a dry run of the plist (system scope). `uninstall` removes whichever scope
it finds (user first, then system; the system one without root is rejected with a
sudo hint) and by default leaves the state (clients/last-good/
keys — so that a reinstall keeps the enrollment), printing a hint about
`--purge`; `--purge` removes the support directory (a custom `--state-dir` outside the
support directory is not touched). Non-interactive (no Y/N) — uninstall runs
from scripts/a service without a TTY. Linux/Windows are stubs.

## Verification

- Units (green): the apply/rollback pipeline (056), store (atomicity,
  pending/was_running, a ReadFile error ≠ absence of the file), admin auth.
- Build ± tag (the stub without the tag is empty), gofmt, go vet clean.
- End-to-end mTLS demo on macOS (build `1.14.0-lx.23-lxd3`, port 19092):
  bare start → idle; plain HTTP rejected; invitation printed; the server pin by
  fingerprint matched; enroll by code + client cert; without a cert → "client
  certificate not trusted"; a repeated enroll with the same code → "no active
  enrollment code" (burned); apply/stop over mTLS, the channel alive after stop; run-state
  memory (stop→restart idle; `--run`→started); the invitation is not printed
  when a client exists; `client list/add/remove` through a live daemon;
  the dry run gives a correct plist (command line → ProgramArguments; at the
  time of the run it was invoked as `--service=print`, now
  `--service=install --dry-run`).
- **The service is device-verified on macOS (both roles):** `install-user` without sudo →
  launchd `state = running`, `runs = 1`, `never exited`, the port is listened on,
  the invitation is in the log; `KeepAlive` restarted it after `kill -9` (new pid);
  `uninstall` without `--purge` left the state + a hint, with `--purge` it removed the directory.
  The system `install` (sudo, by the owner): the first run caught a crash loop
  (`runs=5`, `last exit code=1`, `mkdir lxd-state: read-only file system` —
  the relative state-dir resolved to `/`); after the fix with absolute paths —
  `state = running`, `runs = 1`, `never exited`, pid from root, port 19093 LISTEN,
  the invitation in the log, `uninstall --purge` removed the plist and cleaned the directory.

## From the 056 review (included in this same code)

Bootstrap under `applyAccess` (a race with the first apply); shutdown under the mutex +
a signal buffer of 4 (loss of SIGTERM); store errors → a separate `applyError` outcome
(500, not 422); `setFatal` clears active (config does not serve a dead config);
ReadFile distinguishes "no file" from an IO error; http.Server with timeouts
(ReadHeader/Idle); the dead temp-files test fixed.

## From the 055–057 review (multi-agent, 2026-08-08; included right after)

Closed on confirmed findings: the operator routes became loopback-only
(minting a code was reachable from the network, bypassing the pin); ALPN `h2` in the
TLS config (gRPC over mTLS did not work — confirmed by a probe, the negotiated
ALPN was empty); the invitation is not written to the service log (a code without a TTL settled in
the world-readable `lxd.log`); install with `--secret` refuses (the secret was silently
dropped from the plist); a fresh state with an explicit `-c` boots without `--run`
(the `was_running` gate made the seed dead, `/admin/start` answered 404;
`was_running` is now a tri-state "1"/"0"/no file); an IO error reading the server
pair does not regenerate the fingerprint; infrastructure failures of the validator → 500, not
422; auto-rollback writes `was_running=1`; `client add --name` reaches enroll;
the env channel of the secret `SING_BOX_LXD_SECRET`; teardown is symmetric on both paths
(serve-error and signal) + the controller's `closed` flag; the service support directory
0700; a sudo hint on uninstall of the system scope; `-C` is rejected explicitly.
Test debt: HTTP contracts of all admin routes, tlsca (fingerprint stability),
plist/path absolutization, store/clients invariants, the integration
`TestControlPlaneSurvivesBrokenApply` on a real core; the lxd tests are included in
lx-ci (go test -race, vet, the gofmt filter covers `lxd/`).

## Revision of the ownership model (2026-08-09): daemon.json is the daemon's home

In the original model the Bearer secret — the daemon's credentials — lay in the
client's directory (the launcher's `bin/daemon/secret`, passed through
`--secret-file` into the plist). So reinstalling or removing the launcher broke the service on the next start, the launcher wrote the secret inside its own
.app bundle, the secret "belonged" to one client.

In the new model everything the daemon needs lies in its state-dir:

- **`<state-dir>/daemon.json`** (0600, atomic write) — the daemon's base settings:
  `listen`, `tls`, `secret`, log rotation limits
  (`log_max_size_mb`/`log_max_backups`/`log_max_age_hours`). The plist degenerates to
  `sing-box lxd --state-dir <dir>`; changing settings = editing the file + restarting the
  service, not a reinstall.
- **One source of truth (revision 2026-08-10): there are no connection flags.** `--listen`/`--tls`/`--secret`/
  `--secret-file` and the env secret are removed, so there is no precedence between sources.
  daemon.json exists → the settings come only from it; no file →
  fixed dev defaults (plain h2c on 127.0.0.1:9091, no secret),
  the file is not created implicitly. `--service=install` decides everything itself: the address is
  the existing one from the file (a reinstall does not move the channel under paired
  clients) or the first free loopback port from 19091; mTLS — always;
  the secret — the existing one or generated. At the end install prints
  a summary: the channel address, the admin secret, the path to daemon.json, the command
  to restart the service and a one-time invitation. The boot parameters
  (`-c`/`--config-force`/`--run`) remain flags. The `client` subcommands
  read only daemon.json (no file — an error: a fileless dev daemon
  runs plain without a client registry, `client …` against it is meaningless).
- **The secret is generated by the daemon** (`--service=install` if absent), a reinstall
  keeps the existing one. Clients do not know the secret and do not store it.
- **Authentication is split by role:** a trusted client certificate is the
  full mandate of the mTLS plane (admin + gRPC, Bearer on top is not required;
  Bearer without a cert does not open the pinned zone). Bearer is the operator mandate of the
  loopback routes (`client-code`/`clients`/`client-remove`) and the only
  gate of plain h2c (dev). The gRPC secret interceptor is disabled under TLS — the cert pin
  already sits in the h2c wrapper.
- **`GET /admin/info`** — the daemon's passport: `version`, `state_dir`, `listen`,
  `tls`, `fingerprint`, `pid`, `uptime_seconds`, `log_path`. Clients take
  paths from here instead of hardcoding (the launcher: the directory for `cache_file`).
- **Pairing bootstrap:** `--service=install --tls` after the service starts
  mints a one-time invitation through the operator route (install under root
  knows the secret from daemon.json) and prints it to stdout — the operator's terminal or
  the capture of the launcher's privileged call; it does not get into the service log, the code
  burns on the first enroll. Re-pairing: `sudo sing-box lxd client add`
  — with no flags it finds the state-dir of the installed service (system → user) and
  takes listen/tls/secret from its daemon.json.

### The daemon log: the daemon owns the file and rotates it (2026-08-11)

launchd `StandardOutPath` is appended without a limit (growth to 39 MB in about
1.5 days was observed with info-level core logs), `newsyslog.conf` cannot handle
paths with spaces (`/Library/Application Support/…`) and does not cover the user scope.
So rotation is in-process, the same for both installation scopes:

- At start, if stdout is not a terminal (a service), the daemon reopens
  `<support>/lxd.log` and dup2s it onto fd 1/2: all output gets into rotation — its
  own log, the core's log, runtime panics. The plist does not change: the launchd redirect
  to the same path stays as an emergency channel for output before the capture
  (existing installations get rotation without a reinstall). In a terminal
  (dev) the log stays on screen; a fileless dev run does not create a file.
- A background ticker (once a minute): rotation by file age and by size;
  generations shift `lxd.log.1…N`, the tail beyond `log_max_backups` is deleted;
  a file deleted from under the daemon is recreated. Open descriptors follow the rename —
  concurrent writers lose nothing.
- Defaults of "≈a day of history": 24 h age, 1 backup, 20 MB safety
  ceiling; daemon.json keys (0 = default, there is no "unlimited").
- darwin (dup2) and linux (dup3 — arm64 has no dup2); Windows is a stub
  (renaming an open file does not work there; waits for Windows services).

### `--service` on linux: print the recipe only (2026-08-11)

On linux `--service` only prints. Everything that changes the disk — the unit/init
script, `daemon.json`, removing the state — is done by the operator. launchd has one
vendor and one API; on linux the init differs (systemd, OpenWrt/procd, containers
with neither), and a wrong guess would damage `/etc`. An installer that writes nothing
will not leave the host between two configurations.

- **Init detection:** `/proc/1/comm` decides first (it is the running init, not what lies on
  disk); fallbacks are `/etc/openwrt_release` and
  `/run/systemd/system` (the same check as in `sd_booted()`; `/run` is tmpfs,
  a chroot cannot fake it). The paths are factored into variables — tests substitute the root.
- **install/print** print: a link to the right section of
  [docs-lx/lxd-daemon.md](../../../docs-lx/lxd-daemon.md) (the anchor by the
  detected init), an explicit "NOTHING was installed", then the steps — the daemon's home
  + `daemon.json`, the unit/init script, the enable commands, the pairing step.
  `print` is identical to install by construction.
- **The secret is not printed on the screen:** the recipe contains
  `$(head -c 32 /dev/urandom | xxd -p -c 64)` — generated at execution, it does not
  settle in the scrollback or in the ssh session log.
- **uninstall** prints the removal steps; `--purge` prints `rm -rf` but does not
  delete: the state holds the client registry and the server key.
- **Default homes:** procd — `/etc/sing-box-lxd/state` (on OpenWrt `/var` is
  tmpfs, `/etc` is a persistent overlay), systemd — `/var/lib/…`, user scope —
  XDG `~/.local/state/…`. For procd the recipe additionally warns about
  NAND wear without extroot and about `/etc/sysupgrade.conf`.
- In the shared install branch (`cmd/sing-box`) there is a gate,
  `lxd.ServiceInstallIsAdvisory`: where the installer only prints, it must not
  materialize daemon.json or mint an invitation (the daemon is not running yet).

### The service's descriptor ceiling on linux

The service runs with a ceiling of **1 000 000** open descriptors
(`serviceNofile`). The number is taken from the upstream `release/config/openwrt.init`;
that file and the upstream systemd units are not part of our releases, the lxd service
recipe is written separately.

- **Recipes.** procd: `procd_set_param limits nofile="1000000 1000000"`;
  systemd, system and user unit: `LimitNOFILE=1000000`.
- **The daemon at start** (`raiseServiceNofile`, linux only, before the first core socket).
  If the limit is already not below the target, it does nothing. Otherwise it raises the hard and
  soft limits to the target, but not above `fs.nr_open`. No rights over the hard limit
  (a user service) — it raises the soft limit to the hard one and writes a warn with
  what remained. A successful raise is one info line
  `lxd: open files limit raised from … to …`.
- **Why both.** On linux the recipe is applied by hand once, and a binary update does not touch
  the init script. The raise in the daemon reaches already installed services
  with a core update; the line in the recipe makes the ceiling visible in the service
  configuration.
- **What was not taken from the upstream launch files** (checked 2026-12-01):
  `limits core="unlimited"` (memory dumps onto the router's flash), restart on
  a config file change and `ExecReload` on `SIGHUP` (the lxd config arrives
  through the daemon), `User=` with a set of capabilities (the daemon runs as root),
  `Restart=on-failure` with `RestartSec=10s` (ours is `always` and 2 s). The upstream
  openrc script has no limits; we have no openrc recipe.
- **Verification.** `TestRaiseNofile` — a table of cases on fake calls
  (root with the system limit, already raised, `nr_open` below the target, a service without
  rights); `TestRaiseNofileOnHost` — on the host kernel the limit does not drop and
  matches the report; `TestProcdRecipeContents`, `TestSystemdRecipeContents`
  — the lines in the recipes. The tests are linux-only: they run in `lx-ci`, they are not
  run on the Mac. Not verified on a router.
- The reason and what was rejected — [HISTORY.md](HISTORY.md).

### Deferred (plan, not implemented)

- Secret rotation from the console (`lxd secret rotate`) and of the server pair
  (`lxd identity rotate` — invalidates the pins of all clients, prints a fresh
  invitation).
- Debug dumps on request into `<state-dir>/debug/` (goroutine dump, pprof .pb —
  as in the Android app).
- An audit log of admin access (`<state-dir>/logs/admin_access.log`: time,
  client/loopback, route, result).
