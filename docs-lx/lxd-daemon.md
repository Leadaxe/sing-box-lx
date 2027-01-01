# The lxd daemon: what it is and how to set it up

> 🌐 Русская версия: **[lxd-daemon.ru.md](lxd-daemon.ru.md)**.

`sing-box lxd` is a daemon that runs the sing-box core and is managed over one
network port. This guide is for the administrator of the host and for authors of
clients: how to install the daemon, configure it, pair a client, update it and
fix it.

> 🧭 **Where to look.** Install: [macOS](#7-macos--automatic-installation),
> [Windows](#7a-windows--automatic-installation),
> [Linux and OpenWrt](#8-linux--setup-approaches). Configure:
> [daemon.json](#3-daemonjson--the-daemons-settings). Connect a launcher:
> [pairing](#9-pairing-a-client-the-same-on-every-os). Update and go back:
> [`lxd update`](#86-updating-sing-box-lxd-update). Something fails:
> [symptoms and actions](#111-symptom-cause-action).

## Contents

- [1. lxd hosts the sing-box core behind a persistent control channel](#1-lxd-hosts-the-sing-box-core-behind-a-persistent-control-channel)
- [2. Quick start (dev, no installation)](#2-quick-start-dev-no-installation)
- [3. daemon.json — the daemon's settings](#3-daemonjson--the-daemons-settings)
  - [Features the administrator allows](#features-the-administrator-allows)
  - [Taildrop: who owns the received files](#taildrop-who-owns-the-received-files)
  - [Folders another user can write](#folders-another-user-can-write)
  - [3.1. listen: one address or several](#31-listen-one-address-or-several)
- [4. Command-line keys](#4-command-line-keys)
- [5. Clients authenticate by certificate, the operator by secret](#5-clients-authenticate-by-certificate-the-operator-by-secret)
- [6. Logs](#6-logs)
- [6a. Hooks: the daemon runs the admin's scripts when the core changes state](#6a-hooks-the-daemon-runs-the-admins-scripts-when-the-core-changes-state)
- [6b. A core that does not close ends the daemon](#6b-a-core-that-does-not-close-ends-the-daemon)
- [7. macOS — automatic installation](#7-macos--automatic-installation)
  - [7.1. The root-owned copy of the binary](#71-the-root-owned-copy-of-the-binary)
- [7a. Windows — automatic installation](#7a-windows--automatic-installation)
  - [7a.1. The protected copy of the binary set](#7a1-the-protected-copy-of-the-binary-set)
  - [7a.2. Checking by hand](#7a2-checking-by-hand)
- [8. Linux — setup approaches](#8-linux--setup-approaches)
  - [8.1. Common part (any init)](#81-common-part-any-init)
  - [8.2. systemd (a regular server/desktop)](#82-systemd-a-regular-serverdesktop)
  - [8.3. OpenWrt / procd (routers)](#83-openwrt--procd-routers)
  - [8.4. Linux has no automatic install and no init-driven self-update](#84-linux-has-no-automatic-install-and-no-init-driven-self-update)
  - [8.5. Maintenance from the launcher: named commands](#85-maintenance-from-the-launcher-named-commands)
  - [8.6. Updating: `sing-box lxd update`](#86-updating-sing-box-lxd-update)
- [9. Pairing a client (the same on every OS)](#9-pairing-a-client-the-same-on-every-os)
  - [9.1 Your own client enrolls in four steps](#91-your-own-client-enrolls-in-four-steps)
- [10. Admin REST (reference)](#10-admin-rest-reference)
  - [10.1. Fields of `GET /admin/status`](#101-fields-of-get-adminstatus)
  - [10.2. Fields of `GET /admin/info`](#102-fields-of-get-admininfo)
  - [10.3. Resources: the files a config refers to](#103-resources-the-files-a-config-refers-to)
  - [10.4. Tailscale state directories](#104-tailscale-state-directories)
- [10a. `GET /admin/clients-info` turns LAN addresses into device names](#10a-get-adminclients-info-turns-lan-addresses-into-device-names)
- [10b. `GET /admin/host` describes the machine, not the process](#10b-get-adminhost-describes-the-machine-not-the-process)
- [11. The daemon is diagnosed through the same control port](#11-the-daemon-is-diagnosed-through-the-same-control-port)
  - [11.1. Symptom, cause, action](#111-symptom-cause-action)

---

## 1. lxd hosts the sing-box core behind a persistent control channel

`sing-box lxd` is a daemon that runs the sing-box core in its own process and
keeps a long-lived control channel. How it differs from `sing-box run`:

- **The channel survives reloads.** With `run`, a config change means a process
  restart: the client (launcher) loses its connection, status and observability
  streams break. With lxd the listening port belongs to the daemon, not to the
  box instance. Apply swaps the core under a live server, and the client sees
  the STARTED/STOPPING/… transitions on one `SubscribeServiceStatus` stream
  without reconnecting.
- **The daemon stays online while traffic is down.** The control channel comes
  up before the core, so a broken or missing config does not take the daemon
  offline. You fix the config over the same channel while the data plane is
  down.
- **A config that fails is rolled back.** `POST /admin/apply` validates the
  candidate (`sing-box check` with the daemon's own binary). If a start fails,
  the daemon rolls back to the last config known to work (last-good). It
  remembers an interrupted apply and the run intent (`was_running`) across
  restarts and reboots.
- **Remote management over mTLS.** The daemon is its own CA; clients enroll
  with a one-time invite and are recognized by their certificate from then on.

Typical roles: a local engine for the launcher on the same Mac (the channel
survives reloads), and a remote node — e.g. the core on a router or server
managed by the launcher over the network.

One port carries two planes:

| Plane | Protocol | What it provides |
|---|---|---|
| observability | gRPC `daemon.StartedService` | statuses, logs, groups/urltest, DNS stream, connections — the protocol shared with the Android line |
| administration | REST `/admin/*` | apply / rollback / start / stop / config / status / info, client enrollment |

## 2. Quick start (dev, no installation)

```bash
sing-box lxd --state-dir lxd-state -c config.json
```

Without a `daemon.json` the dev defaults apply: plain h2c on
`127.0.0.1:9091`, no secret, no mTLS, no client registry. The log stays on the
screen. `-c` is an optional seed: it is only used while there is no last-good.
Without it the daemon starts empty (IDLE) and waits for the first apply.

Check:

```bash
curl -s http://127.0.0.1:9091/admin/status
```

`"status":"started"` in the answer means the core runs. `"idle"` means there is
no config yet, `"fatal"` that the core did not start; the reason is in
`last_error`.

In this mode the daemon answers programs of this machine. A request from a web page
(with an `Origin` header) gets `403`, and so does a request by a name other than
`localhost` and the names in `api.listen`. Any IP address works.

## 3. daemon.json — the daemon's settings

The file lives in `<state-dir>/daemon.json` (0600) and is the only source of
connection settings: the command has no `--listen/--tls/--secret` flags. With
no file the dev defaults apply. The file is never created implicitly: it is
written by `--service=install` on macOS and Windows or by the operator in an
editor.

A service needs three keys: `api.listen`, `api.tls` and `api.secret`, and install
fills them in. Change `api.listen` to manage the daemon from another machine, and
`daemon.log.file` on a router, to keep the log off the flash. The `tailscale`
section matters only to configs with Tailscale nodes. The other keys work at
their defaults.

The keys are grouped by who uses them ([daemon.json sections](../SPECS/TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)):

```json
{
  "api": {"listen": "127.0.0.1:9091", "tls": true, "secret": "…"},
  "daemon": {"log": {"file": "/tmp/lxd.log", "max_size_mb": 1, "max_backups": 1, "max_age_hours": 24}},
  "core": {"dir": "core", "log": {"max_size_mb": 3, "max_backups": 1, "max_age_hours": 24}},
  "resources": {"dir": "resources"},
  "tailscale": {"dir": "tailscale", "taildrop_dir": "/tmp/sing-box-lxd/taildrop", "state_gc": true,
                "state_retention_days": 7, "taildrop_retention_days": 7},
  "security": {"allowed_features": ["tailscale.ssh_server"]},
  "clients": {"dhcp_lease_files": ["/tmp/dhcp.leases"]},
  "commands": {"update": "/usr/bin/sing-box lxd update"},
  "hooks": {"enabled": true}
}
```

| Key | Default | Meaning |
|---|---|---|
| `api.listen` | `127.0.0.1:9091` | channel address (both planes); a `"host:port"` string, or `{"address": [...], "port": N}` to bind several addresses — [3.1](#31-listen-one-address-or-several) |
| `api.tls` | `false` | mTLS with client enrollment; `false` = plain h2c without certificates, for development on loopback ([5](#5-clients-authenticate-by-certificate-the-operator-by-secret)) |
| `api.secret` | empty | Bearer secret for the operator routes. With `tls: true` and an empty value the daemon makes a secret when it starts and writes it here; with `tls: false` it is the only protection (empty = no authentication) |
| `daemon.log.file` | `<parent of state-dir>/lxd.log` | the daemon's rotated log: `/tmp/lxd.log` for tmpfs on a router; a relative path is taken from the state directory. On Windows install writes `<ProgramData>\sing-box-lxd\logs\lxd.log` when the key is absent. `/admin/info` advertises the actual path |
| `daemon.log.max_size_mb`, `max_backups`, `max_age_hours` | `1`, `1`, `24` | rotation of the daemon's log: size ceiling, rotated generations (`lxd.log.1…N`), age |
| `core.dir` | `<state_dir>/core` | the core's working directory: a relative path of the config (`cache.db` of `cache_file`, `log.output`, a local rule set) lands here |
| `core.log.max_size_mb`, `max_backups`, `max_age_hours` | `3`, `1`, `24` | bounds of the core's own log file, when the config sets `log.output` to a file: the daemon copies it to `.1` and truncates it in place |
| `resources.dir` | `<state_dir>/resources` | the resource store; `/admin/info.resources_dir` |
| `tailscale.dir` | `<state_dir>/tailscale` | the zone of Tailscale state directories |
| `tailscale.taildrop_dir` | `<temp>/sing-box-lxd/taildrop` | received Taildrop files; `<temp>` is `$TMPDIR` or `/tmp`, on Windows the SYSTEM temporary directory. A folder that cannot be used turns Taildrop off on the nodes without their own `taildrop_directory`, with a `WARN`; the daemon starts — [below](#taildrop-who-owns-the-received-files) |
| `tailscale.taildrop_owner` | `nobody` | who owns the received files under a daemon running as root: `"user"` or `"user:group"`, a name or a number. `root`, uid `0`, group `0` or a name that is not found turns Taildrop off on every node with a `WARN`. No effect on Windows and for a daemon that does not run as root ([Taildrop file owner](../SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md)) |
| `tailscale.state_gc` | `true` | `false` stops the automatic removal of unused state directories; the Taildrop term keeps working |
| `tailscale.state_retention_days` | `7` | how long, in days of the daemon's own running time, an unused state directory is kept before the daemon removes it. `0` or absent = 7; negative refuses the start. The machine clock plays no part ([Tailscale state cleanup](../SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)) |
| `tailscale.taildrop_retention_days` | `7` | how long, in days of the daemon's running time, a received file stays in a node's inbox under `taildrop_dir`. `0` or absent = 7; negative refuses the start ([Tailscale state cleanup](../SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) §6а) |
| `security.allowed_features` | empty | what the core's config may use on this machine besides carrying traffic; everything not listed is off. A misspelled name is an error of the file, with the right names in it ([below](#features-the-administrator-allows)) |
| `clients.dhcp_lease_files` | the distro's | lease files for client names ([10a](#10a-get-adminclients-info-turns-lan-addresses-into-device-names)); an empty list is the same as no key |
| `commands` | absent | named root commands a client may start by name over `/admin/commands`: `{"update": "/usr/bin/sing-box lxd update"}`. The name is `[a-z0-9][a-z0-9_-]{0,31}`; with a bad name or an empty command the daemon refuses to start; absent = no such routes. Every command runs as the daemon's user (root) with no input from the client — [8.5](#85-maintenance-from-the-launcher-named-commands) |
| `hooks` | absent | the admin's scripts in `<state_dir>/hooks/` that the daemon runs when the core changes state: `{"enabled": true, "timeout_seconds": 15, "unsafe_skip_owner_check": false}`. Absent or `enabled: false` means no hooks, though the directory and the stubs are still created. With a negative timeout the daemon refuses to start. Details — [6a](#6a-hooks-the-daemon-runs-the-admins-scripts-when-the-core-changes-state) |

A relative directory is taken from the state directory. The daemon creates
missing directories with `0700` and writes its files with `0600`. A directory
that is the state directory or contains it, lies in `<state_dir>/hooks`, or
equals or nests another of `core.dir`, `resources.dir`, `tailscale.dir` refuses
the start with the key and the path in the message. A folder another user can
write does not refuse the start: the function that needs it is off
([below](#folders-another-user-can-write)); `taildrop_dir` turns Taildrop off
([below](#taildrop-who-owns-the-received-files)). `/admin/info` gives `core_dir`, `resources_dir`,
`tailscale_dir` and `taildrop_dir`, absolute.

**The old flat form** (`listen`, `log_file`, `tailscale_state_retention_days`, …)
is still read. The daemon converts it in memory and, once its core has first
started, writes the file in sections with the previous one in
`daemon.json.bak` (`INFO lxd: daemon.json converted to sections …`). A daemon
whose core is not to start writes it a minute after its own start. A key set
both ways takes the section's value, with a `WARN` for the old one. A
relative `log_file` counts from the start directory and is written absolute.
Unknown top-level keys are kept in the file and have no effect. A binary older
than `v1.14.8-lx.53` on the 1.14 line or `v1.15.0-lx.1-rc.2` on the 1.15 line
does not read the sections: before going back to one by hand, restore `daemon.json.bak` ([8.6](#86-updating-sing-box-lxd-update)).

The rotation defaults keep about a day of history. In the rotation keys `0` or
an absent key means the default, a negative value refuses the start, and there is
no "unlimited" value. Any setting changes with a file edit and a service restart,
without a reinstall.

Under the daemon a Tailscale endpoint keeps its state in
`<tailscale_dir>/<name>`, and the daemon sets the paths itself: a client need
not write `state_directory` or `taildrop_directory`. With no `state_directory`
the node gets `<tailscale_dir>/<tag>-<hash>`; with no `taildrop_directory`,
`<taildrop_dir>/<tag>-<hash>`. A path the config sets is kept as set; one
outside the zone is logged once per apply
(`WARN lxd: tailscale "<tag>": state_directory … is outside …; kept as set`)
and the collection does not see it. A daemon running as root creates nothing
outside its own folders: such a directory must exist (`mkdir -p -m 700`),
otherwise that node fails with the reason in its status and the rest of the core
works. Two endpoints with one state or Taildrop
folder are rejected (`422`). The daemon changes only the copy the core gets:
`active_sha256`, last-good and `GET /admin/config` stay the text the client
sent. Directories no node uses are removed after
`tailscale.state_retention_days`, together with the node's Taildrop folder
([Tailscale state cleanup](../SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)).

### Features the administrator allows

⚠️ Six options of a config work under the daemon only when the administrator of the machine allows them. Without `security.allowed_features` all six are off:

| Name in the list | Option of the config | Without it |
|---|---|---|
| `tailscale.ssh_server` | `ssh_server` of a `tailscale` endpoint | the endpoint works without the SSH server |
| `openconnect.csd.wrapper_path`, `openconnect.hip.wrapper_path`, `openconnect.tncc.wrapper_path` | `csd`, `hip` and `tncc` → `wrapper_path` of `openconnect` | the endpoint works, a gateway that checks the device gets the report the core builds itself |
| `ntp.write_to_system` | `write_to_system` of `ntp` | the core uses the time from NTP, the system clock is left alone |
| `tor` | a `tor` outbound | the outbound is off, connections through it end with an error |

The rest of the config works. What is off is said by a `WARN` line of the daemon's log and by the field `warning` in the answer to `POST /admin/apply`: the node, the option, the file and the name to add. A `tailscale` endpoint shows it in its status, an `openconnect` one when its tunnel does not come up.

To allow an option:

```bash
sudo sing-box lxd feature list
sudo sing-box lxd feature allow tailscale.ssh_server   # deny takes it back
```

The command changes the list in `daemon.json` and leaves the rest of its text as it was. The same by hand: `"security": {"allowed_features": ["tailscale.ssh_server"]}`. Then restart the service; it reads the file only when it starts. A client cannot change the list.

With a misspelled name the running service goes on, and the next start waits until the file is fixed ([the start waits](#folders-another-user-can-write)). `lxd update` refuses such a file before it changes anything.

### Taildrop: who owns the received files

A peer of the tailnet chooses the bytes and the name of a file it sends. Under
a daemon running as root such a file would belong to root, and root's files
pass every check of the form "owned by root", the hooks' gate among them. So
on Linux, OpenWrt and macOS a received file belongs to
`tailscale.taildrop_owner` (`nobody` by default), mode `0600`, and the
Taildrop folders belong to root, group the owner's group, mode `0750`:

| Object | Owner | Mode |
|---|---|---|
| `<temp>/sing-box-lxd`, `taildrop_dir`, a node's folder `<taildrop_dir>/<tag>-<hash>` | `root:<group of taildrop_owner>` | `0750` |
| a received file, a partial one (`*.partial`) | `taildrop_owner` | `0600` |

Only root writes a Taildrop folder. The owner lists it and reads the files,
but cannot delete or rename them by hand: the launcher deletes them through
the daemon, and the rest go after `tailscale.taildrop_retention_days`. Several
services often run as `nobody` on one system; each of them can read and change
the received files, none can add, replace or run one as root. For isolation
set a user of its own in `taildrop_owner`.

A Taildrop folder — `taildrop_dir` or a connection's `taildrop_directory` — is
used only when every directory from `/` down to it belongs to root and is
writable only by root (a sticky `/tmp` above it is fine), with links followed
only when root owns them, and when an existing folder is root's with the
owner's group and no write for group and others. A missing folder is created
in that shape. So `/etc` and `/root` are refused, and so is a folder in a
user's home: files reach a user through the launcher. A folder that fails is
not replaced by another one: the node gets `disable_taildrop` in the copy of
the config the core gets, receives and sends nothing, and the daemon writes
what to fix:

```
WARN lxd: tailscale "<tag>": taildrop_directory /etc: group root, mode 0755; an existing Taildrop folder must have the group of taildrop_owner (nogroup) and no write for group and others. Taildrop is off on this node (no receiving, no sending). Run chgrp nogroup /etc and chmod 0750 /etc only if the folder is made for Taildrop; otherwise set another taildrop_directory
```

| `taildrop_directory` (owner `nobody`, group `nogroup`) | Result |
|---|---|
| `/srv/inbox`, `/srv` root's `0755`, `inbox` missing | created `root:nogroup 0750`; works |
| `/srv/inbox` made as `root:root 0755` | Taildrop off on the node, `WARN` with `chgrp`/`chmod` |
| `/tmp/inbox`, created first by another user | Taildrop off on the node, `WARN` |
| `/home/alice/Downloads/inbox` | `/home/alice` is not root's: Taildrop off on the node |
| the node's state directory, `<state_dir>`, `core.dir`, `resources.dir`, `tailscale.dir`, `<state_dir>/hooks`, the folder of `sing-box`, or a folder that contains one of them | `422` |
| inside `<state_dir>/hooks`, `resources.dir`, `core.dir`, or inside `tailscale.dir` other than inside its own node's state directory | `422` |

`taildrop_dir` follows the same rules, checked at start. When it cannot be
used — including when it is or contains one of the daemon's directories —
Taildrop is off on the nodes without their own `taildrop_directory`, and the
daemon, the VPN and the other nodes work. If another user created
`/tmp/sing-box-lxd` before the daemon, the daemon moves that entry aside once to
`/tmp/sing-box-lxd.foreign-<time>` (nothing is deleted or entered) and creates
its own; if it is taken again, Taildrop is off with the uid in the `WARN`.
Taildrop comes back on the next start (`taildrop_dir`) or the next apply (a
connection's folder) once the folder is fixed. A node the user set
`disable_taildrop` on gets no check and no `WARN`, and the core does not touch
its folder: files received earlier stay on disk and are not listed until
Taildrop is on again.

On every start the daemon gives its own folders their group and mode and the
files in the nodes' folders their owner (`INFO lxd: Taildrop: 3 received files
in <path> given to nobody`); a connection's explicit folder is never walked.
A changed `taildrop_owner` takes effect on the next start. On a USB disk
without owners (`vfat`, `exfat`, `ntfs`) no folder passes: Taildrop is off with
a `WARN`. Outside the daemon (L×Box, the CLI) files keep the upstream owner and
mode.

### Folders another user can write

The daemon runs as root, and the owner of a folder can replace any file in it
with a link, even between the daemon's check and its write. So a function of
the daemon works in a folder only when the folder is **trusted**: every
directory from `/` down to it is a real directory, belongs to root or to the
user the daemon runs as, and is not writable by its group or others. A link on
the way is followed only when root or the daemon's user owns it (macOS `/var`
→ `/private/var` passes, another user's link in `/tmp` does not). A sticky
directory such as `/tmp` may lie above the folder, never be the folder. A log
file may lie right in a sticky folder (`/tmp/sing-box.log` on a router); the
file itself must then be a regular file of root or the daemon's user with one
link, and a missing one is created by the daemon, `0600`. On Windows the
daemon checks only that no folder on the way is a symbolic link or a junction.

A folder that fails turns its function off, nothing else:

| Folder | What is off |
|---|---|
| `core.dir` | the core does not start: `POST /admin/apply`, `/admin/start`, `/admin/rollback` answer `503`, the boot records the reason in `/admin/status`; the daemon and the control channel work. The next apply or start after the fix starts the core, no restart |
| `resources.dir` | every `/admin/resources` route answers `503`; the core still loads the rule sets already in the folder |
| `tailscale.dir` | unused Tailscale state is not removed, `DELETE /admin/tailscale-state` answers `503`; the nodes work |
| `log.output` of the config | the core's log goes to the daemon's log; the text the client sent does not change |
| `commands/` beside the daemon's log | the named commands do not run, their routes answer `503`; `commands` in `path_problems` |
| `hooks/` beside the daemon's log | the output of the hooks is not kept, the hooks run; `hooks log` in `path_problems` |
| `daemon.log.file` | the daemon writes no log file: `logread` on OpenWrt, the journal under systemd, `log_path` is `""`. On macOS and Windows the daemon writes the default log file instead |

The daemon writes one `WARN` when a function turns off, with the path, its
owner and mode, and what to do:

```
WARN lxd: core.dir /srv/core: /srv belongs to uid 1000 (alice), mode 0755; the core does not start. Give /srv to root (chown root /srv) or set another core.dir
```

`GET /admin/info` lists what is off now in `path_problems`
(`[{"key", "path", "problem", "off"}]`, `[]` when nothing is), and a `503`
carries the same text. The checks run again before every start of the core,
every request of these routes and every rotation, so a fixed folder works
without a restart. A folder that turns bad while the daemon writes its log
there: the daemon keeps writing into the file it holds and stops rotating it.
Taildrop turned off at the start by its folder or by `tailscale.taildrop_owner`
is listed there too (keys `tailscale.taildrop_dir`, `tailscale.taildrop_owner`);
these two are read only at the start, so fix them and restart the service.

The service defaults pass: OpenWrt `/etc/sing-box-lxd`, systemd
`/var/lib/sing-box-lxd`, macOS `/Library/Application Support/sing-box-lxd`,
Windows `<ProgramData>\sing-box-lxd`, a user's own home for a user service.
They fail for `sudo sing-box lxd` started from another user's folder, a start
directory with mode `0775` (umask `002`) and a USB disk mounted writable for
everyone (`umask=000`; there `chmod` does nothing, change the mount options).
The state directory (`--state-dir`) follows the same rule, but there the
daemon does not start at all: `daemon.json` and the keys are kept there.

```
ERROR lxd: state directory /home/alice/lxd-state: /home/alice belongs to uid 1000 (alice), mode 0755. Give /home/alice to root (chown root /home/alice) or start with another --state-dir; checking again every minute, exiting after an hour
```

Started from a terminal, the daemon exits with this text at once. Under a
service manager (procd, systemd, launchd, the Windows service) it does not
exit: it checks again every minute and starts by itself once the folder is
fixed, and exits after an hour. The same waiting applies to the other start
errors a restart cannot fix: a `daemon.json` that cannot be read, overlapping
folders, a launchd copy not owned by root. A control address that does not
exist yet at boot (`api.listen` on an interface that comes up later), or a
port still held, is tried every 2 s, with one `WARN`, up to an hour. A stop of
the service ends either waiting at once
([Folders another user can write](../SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md)).

A daemon that does not run as root checks its Taildrop folders by the same
rule, the whole chain above included; a folder that fails turns Taildrop off
on its node with a `WARN`.

### 3.1. listen: one address or several

The `api.listen` key takes two forms with one meaning: the addresses the control
channel binds. Both planes (gRPC and admin REST) are served identically on every
address. The key is `listen` in the `api` section:

```jsonc
"listen": "127.0.0.1:19091"                                  // one address
"listen": {"address": ["127.0.0.1", "192.168.10.1"], "port": 19091}  // several
```

The second form is for a daemon that must be reachable from both a LAN
interface and loopback: a single bind cannot express that. `0.0.0.0` does not
fit: it also exposes every other interface on the host, including ones you
never meant to serve on.

Rules for the address list:

- **All or nothing.** The daemon listens on every configured address or on none,
  so it never comes up healthy from the outside but unreachable where it is
  needed. Under a service manager an address that does not exist yet (a bridge or
  a tunnel configured after boot) or a held port is tried every 2 s for up to an
  hour, with one `WARN` naming the address; after that, and in a terminal at
  once, the daemon exits with the error. Any other bind error ends the start at
  once. To shorten the wait, order the service
  after that interface.
- **Loopback goes first.** The `client` commands dial the first address, and from
  a LAN address the daemon refuses them. The same address goes into invites, so
  for a remote launcher replace it by hand ([9](#9-pairing-a-client-the-same-on-every-os)).
- **No netmasks.** `192.168.10.1/32` is rejected: the kernel binds one address,
  never a range, and a mask would make the file claim something the daemon
  does not do. Restricting who may connect is the firewall's job.
- **The two forms are equal.** When the daemon or install rewrites the file, the
  value keeps the form it had.

## 4. Command-line keys

| Key | Meaning |
|---|---|
| `--state-dir <dir>` | the daemon's home: daemon.json, last-good, run-state, client registry, keys (default `lxd-state`); the daemon works from `core.dir` inside it on every system, so a relative path of the config (`cache.db`) lands there |
| `-c <file>` | seed config (exactly one file; `-C` directories are not supported) |
| `--config-force <file>` | always boot from this file, overriding last-good |
| `--run` | bring the core up regardless of the recorded run state |
| `--service install\|install-user\|copy\|uninstall\|status` | service installation, a protected copy without a service, removal, a status report (see the OS sections, [7.1](#71-the-root-owned-copy-of-the-binary) and [7a](#7a-windows--automatic-installation)); on Windows `install`/`copy`/`uninstall` need an elevated token and `install-user` is refused |
| `--exec-dir <dir>` | with `install`/`copy`/`uninstall`/`status` — directory of the protected copy and its sidecar. macOS: `sing-box-lxd`, default `/Library/PrivilegedHelperTools`, created `root:wheel 0755` if missing; a directory given here is created with any missing parents. Windows: `sing-box-lxd.exe` (with `libcronet.dll` and `wintun.dll` when they lie beside the source), default `<ProgramFiles>\sing-box-lxd`, created if missing |
| `--allow-unsafe-exec` | debug only: let the service (root launchd job, Windows SCM service) start from a binary that is not a protected copy (WARN instead of a refusal) |
| `--purge` | with `uninstall` — also delete the state directory (Windows: all of `<ProgramData>\sing-box-lxd`, state and logs) |
| `--keep-copy` | with `uninstall` — remove the service but keep the protected copy for non-service use ([7.1](#71-the-root-owned-copy-of-the-binary), [7a](#7a-windows--automatic-installation)) |
| `--dry-run` | with `--service` (except `status`) — show what would be done, change nothing |
| `--invite-out <file>` | with `--service=install` (macOS, Windows) — write the pairing invite into this new file instead of stdout; an existing file refuses the command, a failed mint exits 1 ([9](#9-pairing-a-client-the-same-on-every-os)) |
| `--invite-name <name>` | with `--service=install` — the name of the client the invite pairs (default `singbox-launcher` with `--invite-out`, no name without it) |
| `client add [--name <label>] [--invite-out <file>]` | mint a one-time invite for a new client; `--invite-out` writes it into a new file instead of printing it |
| `client list` / `client remove <name-or-fingerprint>` | list / revoke trusted clients; a revoked client also loses the streams it has open |
| `update [--dry-run] [--prerelease] [--no-restart] [--low-space] [--service <name>]` | self-update from the latest release for this binary's platform and a service restart through the init (Linux as root, macOS; [8.6](#86-updating-sing-box-lxd-update)) |

`client` and `update` find the state directory of an installed service by
themselves; `--state-dir` names another one. On Linux `install`, `install-user`
and `uninstall` only print the steps, `copy` and `status` are refused
([8](#8-linux--setup-approaches)).

The subcommand exists only in builds with the `with_lxd` tag; `sing-box version`
lists the tags of a binary.

## 5. Clients authenticate by certificate, the operator by secret

- **A client (the launcher)** authenticates with the trusted certificate
  obtained at enrollment. The certificate grants full access to both planes; a
  client needs no Bearer and never learns the secret.
- **The operator (a human with a shell on the host)** authenticates with the
  Bearer secret from daemon.json on the loopback-only routes
  (`client add/list/remove`). Minting an invite grants trust, so these routes
  are unreachable from the network. They exist only with `tls: true`: a daemon
  without mTLS keeps no client registry, and the `client` commands fail against
  it. The `client` commands and `lxd update` recognise the daemon by
  `server_cert.pem` in its state directory: when another certificate answers on
  the port, the request is not sent.
- **Enrollment** is the only road to trust: a one-time code
  (`address#server-fingerprint#code`) burns on first use, and the client pins
  the server by its fingerprint.
- **With `tls: false` (dev)** only the Bearer protects the daemon, and with no
  secret there is no authentication. Without `daemon.json` the daemon runs this
  way, on `127.0.0.1:9091` and with no secret. It then answers programs, not web
  pages ([2](#2-quick-start-dev-no-installation)). It is
  reached by an IP address; by a name such as `router.lan` it answers `403`: use the
  address, put the name into `api.listen` or set `api.secret`.

> ⚠️ The daemon does not check `api.listen` against `tls`: with `tls: false` it also starts
> on a LAN address or `0.0.0.0`, with no warning. Traffic is then unencrypted, the Bearer
> included. With an empty `api.secret`, anyone who reaches the port can replace the core's
> config and run the `commands` from `daemon.json`. Keep `listen` on `127.0.0.1` in this
> mode; for access from the network set `tls: true` and pair clients ([9](#9-pairing-a-client-the-same-on-every-os)).

## 6. Logs

Under a service manager (stdout is not a terminal) a daemon with a `daemon.json`
owns its log file: `daemon.log.file`, by default `lxd.log` beside the state
directory. It captures the process's stdout/stderr, so
everything lands in the file, including the core's log and runtime panics. The
file rotates by age and size with the daemon.json limits. When run by hand in a
terminal the log stays on the screen and no file is touched. Clients discover
the log path and state dir from `GET /admin/info` and hard-code nothing. The
same response names the binary's platform and release asset, the host's init
system and whether the daemon runs as its service. So a client keeps no
uname → GOARCH table and does not ask the user which init runs the host.

**Windows.** The service's log is `<ProgramData>\sing-box-lxd\logs\lxd.log`: install
writes that `daemon.log.file` into daemon.json. The file sits beside the launcher's `classic.log`.
A live file cannot be renamed on Windows (Go opens files without `FILE_SHARE_DELETE`), and
a writer holding it would stay on the old file. So the daemon keeps one handle for its
whole life. The process's standard output and error handles point at it, and runtime
panics go there too. Rotation copies the content to `lxd.log.1` and truncates `lxd.log`;
lines written between the copy and the truncation are lost. The file cannot be deleted
while the daemon runs.
`/admin/logs` reads `lxd.log` and `lxd.log.1` as on the other platforms.

**The core's log and the daemon's log are two channels.** The gRPC `SubscribeLog`
stream carries the core's log — what the running instance emits. The
daemon's own lines (`lxd: …`, bootstrap errors, runtime panics) go to
stdout/stderr, i.e. into `lxd.log`. If the core did not come up, there is
nothing to stream, and the reason is in the file. `GET /admin/logs?tail=N`
serves the last N lines of the file over the network (200 by default, 5000 at
most), so a remote client does not need shell access to the host:

```bash
curl -s --cert client.pem --key client.key -k \
  "https://server:9091/admin/logs?tail=500"
```

## 6a. Hooks: the daemon runs the admin's scripts when the core changes state

The core on a host with TUN changes the routes but never touches the system
DNS: on macOS, on Linux without `systemd-resolved` and on routers the resolver
keeps pointing at the ISP. The core does not switch DNS because it cannot know
every network service and the order to restore them in, and a failed restore
leaves the host without DNS. So the policy lives with the admin, in four
scripts. The daemon only calls them at the right moment and passes the facts
about the core ([lxd hooks](../SPECS/TASKS/135-LXD_HOOKS/SPEC.md)).

**Files.** At every start the daemon creates `<state_dir>/hooks/` (root-owned,
`0755`) and puts a stub for every missing script:

| File | Who writes it | Purpose |
|---|---|---|
| `hooks/pre_start`, `post_start`, `post_reload`, `post_stop` | you | the scripts (executables run directly, your shell is the `#!` line) |
| `hooks/core_snapshot.json` | the daemon | facts of the last live core; its presence at boot = the previous process never reached `post_stop` |
| `hooks/.lock` | the daemon | `flock` around every run, across processes |
| `<log dir>/hooks/<event>.log` | the script (redirected) | output of the last run; without a log file — `hooks/log/`. Kept only in the daemon's own directory (`0700`, not a link); otherwise the hook runs and its output is dropped with a WARN |
| anything else in `hooks/` | you | your snapshot of the system state, in your format |

A stub left byte-for-byte as created (by this version or an earlier one), or a missing file, means "not
configured": the event is skipped with a Warn. The stub's comment lists the
variables of its event, so the documentation sits where you write the script.

**daemon.json:**

```jsonc
"hooks": {
  "enabled": true,                 // default false: no key = no hooks (the stubs are still created)
  "timeout_seconds": 15,           // per hook; 0/absent = 15; negative = the daemon refuses to start
  "unsafe_skip_owner_check": false // true = the ownership gate is off; WARN at every start
}
```

**Events.** The "current" core is what exists after the event, `_PREV` is what
no longer exists.

| Event | When | `LXD_REASON` | If the script fails (non-zero exit, timeout, gate) |
|---|---|---|---|
| `pre_start` | before the core starts | `boot` (daemon boot), `start` (`POST /admin/start` or `/admin/rollback` with no core running), `apply` / `sighup` (an apply that brings the core up from nothing) | fail-closed: the core does not start, `status: fatal`, `last_error` names the hook |
| `post_start` | after the core came up — tun and routes exist | `boot`, `start`, `apply` / `sighup` (same case), `rollback` (the same case, but the new config did not come up and last-good did) | the core keeps running; Error in the log, label in `/admin/status` |
| `post_reload` | after the instance was swapped in the live process | `apply`, `sighup`, `rollback` (the new config did not come up, last-good is up; also `POST /admin/rollback` or `/admin/start` over a live core) | the core keeps running; Error, label in the status |
| `post_stop` | after the core is gone | `stop`, `shutdown` (SIGTERM, `update`, service restart), `fatal` (the start failed after `pre_start` passed, or the rollback failed too), `recover` (see below) | log only; nothing blocks the stop |

Every start ends with either `post_start` or `post_stop(fatal)`. A rollback
inside an apply is a `post_reload(rollback)`, or a `post_start(rollback)` when no
core was running before the apply; `LXD_ERROR` holds why the new config was
rejected. There is no `pre_stop` or `pre_reload`: a crash of the
daemon process takes the core with it, and nothing before the crash can be
relied on. Hence the contract for the `post_*` scripts: they are idempotent and
restore state. Read your own snapshot in `$LXD_HOOK_DIR`, act on it, and never
assume that `post_start` preceded this `post_stop`. `pre_start` is a
precondition check (the uplink is up, the disk is not full) with no side
effects.

**`recover`.** After every successful start the daemon writes
`hooks/core_snapshot.json`; after `post_stop` it deletes it. If the daemon finds
the file at boot, the previous process died without `post_stop` (core panic,
`kill -9`, power loss). The daemon then calls `post_stop` with
`LXD_REASON=recover` and `_PREV` from the file, before its own `pre_start`.
For the script it is an ordinary stop. This is the only way a core panic is
covered: the core lives in the daemon process, there is no child supervision.

**Environment.** The daemon fills the variables; client input never reaches
them. Empty means unknown or not applicable. Common variables: `LXD_EVENT`,
`LXD_REASON`, `LXD_PLATFORM`, `LXD_VERSION`, `LXD_INIT_SYSTEM`,
`LXD_STATE_DIR`, `LXD_BIN`, `LXD_HOOK_DIR`, plus:

- `LXD_CLIENT` — the client name when a REST request caused the transition:
  by certificate, or `operator` over Bearer. Empty for `boot`, `sighup`,
  `shutdown`, `fatal`, `recover`;
- `PATH` — as for `commands`;
- `LXD_LOG_FILE` — empty in a terminal run;
- `LXD_HOOK_TIMEOUT` — the timeout in seconds.

Facts about the core: current ones without a suffix, previous ones with `_PREV`:

| Variable | Value |
|---|---|
| `LXD_CONFIG_SHA` / `_PREV` | sha256 of the config, as in `/admin/status` |
| `LXD_TUN_ADDRESS` / `_PREV` | addresses of all tun inbounds, comma-separated, v4 and v6 together, config order |
| `LXD_TUN_INTERFACE` / `_PREV` | the actual interface names (`utunN`, `tunN`), same order; in `pre_start` and in `post_stop(fatal)` only an explicit `interface_name`, otherwise empty |
| `LXD_TUN_MTU` / `_PREV` | mtu per tun inbound (9000 when not set) |
| `LXD_TUN_AUTO_ROUTE` / `_PREV` | `1`/`0` per tun inbound — with `0` pointing the system DNS at the tun is pointless |
| `LXD_ERROR` | the core's error on `rollback` and `fatal` |

`pre_start` has only current facts, `post_stop` only `_PREV`, `post_reload`
both; no tun inbound = all `LXD_TUN_*` empty.

The values come from the config as written. Use them quoted, as data: do not
pass them to `eval` or splice them into a command line unquoted.

**Execution.** A hook runs synchronously, in the daemon process. The file is
run directly (no shell), cwd `/`, stdin `/dev/null`, stdout and stderr
redirected to `<event>.log`, which is overwritten on each run. The hook runs in
its own process group; on timeout the whole group gets `SIGKILL`. The daemon
does not wait for a backgrounded child (`nohup … &`), but a child without
`setsid` dies with the daemon under the service's SIGTERM. So whatever DNS
depends on must finish before `exit`.

Before every run the daemon checks the path: every component from `/` to the
script is root-owned, not group/world-writable and not a symlink, and the file
is regular and executable. A violation is a hook failure. The transition waits
for the hook, so `POST /admin/apply` may take up to `timeout_seconds` longer.
Across processes the runs are serialized by a `flock` on `hooks/.lock`. On
`update` procd starts the new daemon before the old one finished; without the
lock the new `post_start` would snapshot a system DNS that still holds the VPN
DNS.

**Stop budget.** Under SIGTERM `post_stop` runs before the control planes
close. The init system sets the window: procd kills after `term_timeout`
(default 5 s, the OpenWrt templates set 50), launchd after `ExitTimeOut`
(default 20 s, `--service=install` sets 50; a service installed earlier gets it on
the next install). A `SIGKILL` in the middle of `post_stop` leaves DNS pointing at a dead
tun, so keep the script inside that window.

**Windows:** the `hooks` key is accepted with a Warn and ignored (unix only).

**Sample for macOS.** `post_start` points the Wi-Fi service's DNS at the tun,
`post_stop` restores DNS from the snapshot:

```sh
#!/bin/sh
# post_start
set -e
SERVICE="Wi-Fi"
case "$LXD_TUN_AUTO_ROUTE" in 1*) ;; *) exit 0 ;; esac
[ -f "$LXD_HOOK_DIR/dns.snapshot" ] || networksetup -getdnsservers "$SERVICE" > "$LXD_HOOK_DIR/dns.snapshot"
DNS=$(printf '%s' "$LXD_TUN_ADDRESS" | cut -d, -f1 | cut -d/ -f1)
networksetup -setdnsservers "$SERVICE" "$DNS"
```

```sh
#!/bin/sh
# post_stop — idempotent: with no snapshot there is nothing to restore
SERVICE="Wi-Fi"
[ -f "$LXD_HOOK_DIR/dns.snapshot" ] || exit 0
if grep -q "aren't any" "$LXD_HOOK_DIR/dns.snapshot"; then
  networksetup -setdnsservers "$SERVICE" empty
else
  networksetup -setdnsservers "$SERVICE" $(cat "$LXD_HOOK_DIR/dns.snapshot")
fi
rm -f "$LXD_HOOK_DIR/dns.snapshot"
```

**Sample for Linux with `systemd-resolved`.** DNS is set per link, and there
is nothing to restore: the setting dies with the interface:

```sh
#!/bin/sh
# post_start
IFACE=$(printf '%s' "$LXD_TUN_INTERFACE" | cut -d, -f1)
DNS=$(printf '%s' "$LXD_TUN_ADDRESS" | cut -d, -f1 | cut -d/ -f1)
[ -n "$IFACE" ] && resolvectl dns "$IFACE" "$DNS" && resolvectl domain "$IFACE" '~.'
```

`GET /admin/status` carries a `hooks` object with the last outcome per event
(`ok` / `failed` / `timeout` / `skipped` / `never`, `reason`, `exit_code`,
`finished_at`, `detail`), so a client can show a label next to the core state.

## 6b. A core that does not close ends the daemon

The daemon closes a core on every apply, stop, rollback, start and service
stop. A close that does not return would hold every later request and keep
the tunnel down until somebody restarts the service. So the daemon bounds it
([core close deadline](../SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)).

When a close of the core has not returned, the daemon waits until the close
watchdog has written what has not closed and a goroutine dump (about 20 s
after the close began), at the latest 30 s, and then:

1. writes one line to its own log, past the `log` section of the config, so
   it is there even with `"disabled": true`:

   ```
   lxd: the core did not close within 21s (apply), exiting; the service restarts lxd
   ```

   The duration is the real wait; the operation is one of `apply` (a reload
   by SIGHUP included), `stop`, `rollback`, `start`, `shutdown`, `boot`;
2. leaves `core_close_timeout.json` in the state directory;
3. exits with code 1, at the latest a second after the first two steps
   began, whether they finished or not. The request that waited gets no
   answer: the connection breaks.

The init system starts the daemon again (procd after 5 s, systemd after 2 s,
launchd within 10 s, the Windows service after 5 s; run by hand, nobody
does). The boot runs as after any crash: the recovery `post_stop` hook,
then the last good config. After an interrupted apply the new config is not
applied and `interrupted_apply` is `true` until the next successful apply;
after a stop the core stays stopped.

If the core that did not close had failed to start, and the boot would
start the same config with the same version of the daemon, the daemon does
not start it by itself: it would fail and hang the same way, and the daemon
would restart in a loop. The status is then `fatal`, `last_error` gives the
reason, and an apply of a config or `POST /admin/start` is accepted. Another
version of the daemon (after `lxd update`) tries the config again.

`GET /admin/status` carries the reason from the restart until the next
successful apply, start or rollback, which also remove the record:

```json
"core_close_timeout": {"operation": "apply", "at": "2026-12-10T12:28:31Z", "waited_seconds": 21}
```

A cause that repeats on every apply costs up to a minute without the tunnel
on each apply, and the new config is never applied. On OpenWrt the service
templates restart the daemon after such an exit (`procd_set_param respawn 600
5 10`, see [8.3](#83-openwrt--procd-routers)): only ten exits in a row within
10 minutes of the start stop the service, systemd likewise
(`StartLimitIntervalSec=600`, `StartLimitBurst=10`). A start error that
persists, or a control address that does not exist yet, keeps the daemon
waiting up to an hour instead of exiting, so it does not use up the tries
([Folders another user can write](../SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) §4.9–§4.11).
A router installed by an earlier release keeps its old line; `lxd update` does not rewrite
the service file, so rerun the installer or edit the line by hand.

## 7. macOS — automatic installation

macOS and Windows ([7a](#7a-windows--automatic-installation)) have a full `--service`; this
section is macOS. There are two install scopes:

```bash
sudo sing-box lxd --service=install    # system LaunchDaemon: root, starts before login, TUN
sing-box lxd --service=install-user    # LaunchAgent: no sudo, starts at login, desktop UX
```

`install-user` runs as the logged-in user and therefore cannot own TUN. Run it without
sudo: root does not write into a user's folder, so `sudo … --service=install-user` is refused.
Creating the interface on macOS needs root, so a config with a `tun` inbound
fails with a permission error under the user scope. The `tls` setting in
daemon.json does not affect this; for TUN install the system scope
(`sudo … --service=install`).

Install does everything itself, in five steps:

1. creates `…/Application Support/sing-box-lxd/` (0700; system scope — `root:wheel`)
   with `state/` inside;
2. writes daemon.json: an existing address is kept so that a reinstall never
   moves the channel out from under enrolled clients; otherwise it takes the
   first free loopback port from 19091 up. `tls` is always on; the secret is
   kept or generated. When the file names no `update` command yet, install adds
   `"commands": {"update": "<the service's binary> lxd update"}`, so the
   launcher's Update button works ([8.6](#86-updating-sing-box-lxd-update));
3. system scope: copies the binary to
   `/Library/PrivilegedHelperTools/sing-box-lxd`, root-owned, and
   the service runs that copy, not the file you installed from
   ([7.1](#71-the-root-owned-copy-of-the-binary));
4. writes the plist (`com.leadaxe.sing-box-lxd`) and bootstraps the service.
   After a bootout it waits for the old job to disappear (up to 55 s,
   `waiting for the old service to unload (Ns)`) and retries a bootstrap that
   answers "already in progress": a live core takes seconds to exit. The plist
   reduces to `sing-box lxd --state-dir <dir>`; every setting lives in
   daemon.json;
5. prints the status report ([7.1](#71-the-root-owned-copy-of-the-binary)) and the
   summary: channel address, admin secret, daemon.json path, the restart command
   and a one-time invite to pair the launcher. With `--invite-out` the invite goes
   into a file ([9](#9-pairing-a-client-the-same-on-every-os)).

A finished system install prints `lxd: verdict: OK` in the report. Any other
verdict makes the command fail; the verdicts are in
[7.1](#71-the-root-owned-copy-of-the-binary).

Paths: system — `/Library/Application Support/sing-box-lxd/`, user —
`~/Library/Application Support/sing-box-lxd/`. The log is `lxd.log` beside
`state/`.

Other actions:

```bash
sing-box lxd --service=install --dry-run  # show the copy plan, the plist and what would happen, touch nothing
sing-box lxd --service=status             # what is installed; exit 0/2/3/4/5 (see 7.1), no root needed
sudo sing-box lxd --service=copy          # only the root-owned copy, no service (7.1)
sudo sing-box lxd --service=uninstall          # remove the service (sudo for the system one); state is kept
sudo sing-box lxd --service=uninstall --purge  # remove the service AND the state (clients, keys, last-good)
sing-box lxd --service=uninstall               # without sudo: remove the per-user agent; under sudo it is left in place
sing-box lxd --service=uninstall --dry-run --purge   # show what would be removed
sudo sing-box lxd client add --name mac-book   # a fresh invite on a live daemon (state-dir is found automatically)
```

### 7.1. The root-owned copy of the binary

A LaunchDaemon runs as root at every boot and every KeepAlive restart. The logged-in
user can replace the binary inside the launcher bundle. If the plist pointed at that
file, any process of that user could get code run as root. So the system service
never runs the file it was installed from; `--service=install` copies it first:

| What | Path | Owner / mode |
|---|---|---|
| binary | `/Library/PrivilegedHelperTools/sing-box-lxd` | `root:wheel 0755` |
| sidecar | `/Library/PrivilegedHelperTools/sing-box-lxd.install.json` | `root:wheel 0644` |

Apple's convention for privileged helpers: one flat file, no directory of its own. It is
named `sing-box-lxd`, not by the service label: macOS truncates a process name to 16
characters. `sing-box-lxd` fits whole and contains `sing-box`, so `pgrep sing-box`, `pkill`
and `ps -c` find the daemon without `-f`. The service label, the plist and
`XPC_SERVICE_NAME` stay `com.leadaxe.sing-box-lxd`.

A clean macOS has no `/Library/PrivilegedHelperTools` until SMJobBless installs the first
privileged helper. Then `install` and `copy` create it `root:wheel 0755`, as
`sudo mkdir -m 0755` would (`lxd: created … (root:wheel 0755)`; `--dry-run` prints
`would create`). Only that last component is created: `/Library` must exist and pass the
invariant. An existing directory is checked and never repaired, and `status` and
`uninstall` never create it.

- **The invariant.** Every path component from `/` down to the binary is a real
  directory or file (not a symlink), owned by uid 0, with no write bit for group or
  other. `/Applications` itself is `root:admin 0775`, so a bundle binary fails it.
- **How the copy lands.** A temporary file with a unique name in the same directory,
  fsync, `chown root:wheel`, `chmod 0755`, sha256 compared with the source, then
  `rename` over the old copy. The copy is never rewritten in place: a running daemon
  keeps the old file, and macOS kills a process whose signed pages change. No xattrs,
  no re-signing. An identical copy is left alone: `lxd: binary unchanged (sha256 …), copy skipped`.
- **The plist** changes only in `ProgramArguments[0]`; daemon.json, the address, the
  secret and the enrolled clients stay as they were.
- **The sidecar** `sing-box-lxd.install.json` is readable without root:
  ```json
  {
    "source": "/Applications/singbox-launcher.app/Contents/MacOS/bin/sing-box",
    "sha256": "…",
    "version": "1.14.1-lx.11",
    "installed_at": "2026-09-24T12:00:00Z",
    "plist_path": "/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist",
    "label": "com.leadaxe.sing-box-lxd"
  }
  ```
  `version` is the copy's core version, readable without running it; `plist_path` is
  empty for a copy without a service.
- **`--exec-dir <dir>`** puts both files, under the same names, into another directory;
  a missing one is created `root:wheel 0755`. The same invariant covers every component
  of `<dir>` and the file itself; otherwise install refuses:
  `<path>: owned by uid N, mode NNNN, must be root-owned and not group/world-writable`.
- **A directory where the file belongs** stops install and copy:
  `target is a directory (legacy layout); remove it: sudo rm -rf <path>`. No command
  deletes it: status reports it (exit 2), uninstall leaves it with the same hint.
- **The core leaves files of earlier builds alone.** `v1.14.1-lx.11` named the copy by the
  label (`/Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd` and its
  `.install.json`); early pre-releases left a directory of that name. The current core
  never reads, rewrites or deletes them; a plist running such a file shows as `MISMATCH`
  (exit 2) until `sudo sing-box lxd --service=install` moves the service to
  `sing-box-lxd`. Remove the leftovers by hand:
  `sudo rm -rf /Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd*`.

**A copy without a service.** `sudo sing-box lxd --service=copy` lays down the same copy
and sidecar, with no plist and no launchd. It serves a launcher that runs the core as
root by itself (classic TUN mode). Repeating it with the same binary changes
nothing (`lxd: already up to date <sha256>`); a later `--service=install` binds this copy
to the plist without copying again. To update the core, run `--service=copy` again
(and `--service=install`, if the service exists) from the new binary; an installed
service can also update its own copy with `lxd update`
([8.6](#86-updating-sing-box-lxd-update)). The core does not watch for updates.

**Status** needs no root and changes nothing:

```bash
sing-box lxd --service=status; echo "exit $?"
```

For the LaunchDaemon (or, without one, the copy) and for a user agent status prints the
plist, the program it runs, owner and mode, whether the invariant holds, the program's
sha256 against this binary's, the sidecar, and `launchctl print`'s state and pid. The
last line is the verdict:

| Verdict | Meaning | Exit |
|---|---|---|
| `OK` | the service runs a root-owned copy of this same binary | 0 |
| `MISMATCH` | reinstall needed: another binary, a missing or foreign sidecar, a copy changed behind its sidecar, a sidecar without its copy | 2 |
| `UNSAFE` | the program, or a directory above it, fails the invariant | 2 |
| `NOT INSTALLED` | neither a plist nor a copy | 3 |
| `COPY ONLY` | a good copy of this binary, no service | 4 |
| `NOT RUNNING` | installed and consistent on disk, but launchd has no running job for the label (a failed bootstrap, a bootout without bootstrap); the reason carries the `launchctl bootstrap` command | 5 |

**Uninstall** removes the copy and its sidecar under two conditions: the sidecar belongs
to this service (or to no plist), and the file's sha256 equals the sidecar's. Otherwise the
file stays and the reason is printed (`lxd: copy left in place: …`). Uninstall never
deletes an arbitrary `ProgramArguments[0]`.

`sudo sing-box lxd --service=uninstall --keep-copy` removes the plist and the launchd job
but keeps the copy and its sidecar and clears the sidecar's `plist_path`. The result is the
copy-only state (status `COPY ONLY`, exit 4):
`lxd: copy kept for non-service use: <path>; remove with --service=uninstall without --keep-copy`.
`--purge` here too concerns only the state. With no service installed and a copy already
unbound the command changes nothing, prints the same line and exits 0.

**Self-check at start.** A core started as root (`lxd` or `run`) checks its own binary
against the invariant. The check exists on macOS and Windows only, where the core installs
the service itself; on Linux and other systems there is no self-check and nothing is
logged. The launchd job (parent pid 1, `XPC_SERVICE_NAME=com.leadaxe.sing-box-lxd`)
refuses to start from a binary that fails the invariant and says why in `lxd.log`; it
checks again every minute and exits after an hour:

```
lxd: refusing to run as a root service from /Applications/…/sing-box (uid 501, mode 0755): /Applications: owned by uid 0, mode 0775, must be root-owned and not group/world-writable; run `sing-box lxd --service=install` to reinstall from a root-owned copy
```

Any other root run only logs a WARN with the same path, owner and mode: sudo from a
terminal, nohup, a launcher elevating the core. `lxd --allow-unsafe-exec` turns the
refusal into a WARN for debugging. A passed check in the launchd job logs one INFO line:
`lxd: self-check ok: root-owned /Library/PrivilegedHelperTools/sing-box-lxd, launchd service com.leadaxe.sing-box-lxd`.

> ⚠️ A system install made by a core older than `v1.14.1-lx.11` stops starting after
> the binary is updated. Its plist runs the bundle binary, and the self-check of the
> updated binary refuses the next restart of the service. Reinstall the service once:
> `sudo sing-box lxd --service=install`; daemon.json, clients and keys are kept.

**Checking by hand:**

```bash
ls -ld / /Library /Library/PrivilegedHelperTools
ls -l /Library/PrivilegedHelperTools/sing-box-lxd*                         # root wheel -rwxr-xr-x the binary, -rw-r--r-- .install.json
plutil -p /Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist            # ProgramArguments[0] = the copy
shasum -a 256 /Library/PrivilegedHelperTools/sing-box-lxd
cat /Library/PrivilegedHelperTools/sing-box-lxd.install.json               # the same sha256
pgrep -l sing-box                                                          # the daemon shows as sing-box-lxd
launchctl print system/com.leadaxe.sing-box-lxd | grep -E '^[[:space:]](state|pid|program) ='
sing-box lxd --service=status
```

## 7a. Windows — automatic installation

On Windows `--service` installs a service of the Service Control Manager (SCM) named
`sing-box-lxd`: account `LocalSystem`, automatic start at boot (before anyone logs on),
dependency on `Tcpip`. The model is the macOS one ([7.1](#71-the-root-owned-copy-of-the-binary)):
the service never runs the file it was installed from, only a protected copy.

```powershell
# PowerShell "Run as administrator" for everything but status and --dry-run
sing-box lxd --service=install                  # the service, the protected copy, daemon.json, an invite
sing-box lxd --service=install --dry-run        # the plan: data dir, copy, BinaryPathName; touches nothing
sing-box lxd --service=status                   # no elevation; exit 0/2/3/4/5, 1 on an error (see below)
sing-box lxd --service=copy                     # the protected copy only, the SCM untouched (7a.1)
sing-box lxd --service=uninstall                # remove the service and its copy; state and logs are kept
sing-box lxd --service=uninstall --keep-copy    # remove the service, keep the copy (status COPY ONLY)
sing-box lxd --service=uninstall --purge        # also delete <ProgramData>\sing-box-lxd (state and logs)
sing-box lxd --service=install --invite-out C:\Users\me\invite.txt   # the invite into a new file (9)
sing-box lxd client add --name office-pc        # a fresh invite on a live daemon (state dir is found automatically)
```

`install`, `copy` and `uninstall` need an elevated token; without it they refuse before
touching anything (`--service=install needs an elevated token (run as administrator)`).
`status` and `--dry-run` work from a regular prompt. `--service=install-user` does not
exist here: `--service=install-user is not supported on Windows; use --service=install`.
`--exec-dir <dir>` moves the copy elsewhere, as on macOS; `status` and `uninstall` of such
an install need the same flag.

Paths (the roots come from the Known Folders `ProgramFiles` and `ProgramData`; `C:\` is
only the usual value):

| What | Path | Owner / DACL |
|---|---|---|
| copy directory | `<ProgramFiles>\sing-box-lxd\` | Administrators; `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FRFX;;;AU)` |
| binary | `…\sing-box-lxd\sing-box-lxd.exe` | Administrators; `D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;AU)` |
| libraries | `…\sing-box-lxd\wintun.dll`, `…\sing-box-lxd\libcronet.dll` — those that lie beside the source binary | as the binary |
| sidecar | `…\sing-box-lxd\sing-box-lxd.install.json` | as the binary |
| data directory | `<ProgramData>\sing-box-lxd\` | Administrators; `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)` |
| state | `<ProgramData>\sing-box-lxd\state\` — daemon.json, TLS pair, clients, `resources`, `tailscale` | SYSTEM or Administrators, SYSTEM and Administrators only |
| logs | `<ProgramData>\sing-box-lxd\logs\` — `lxd.log`, `lxd.log.1`; the launcher writes its `classic.log` there | as state |

Authenticated Users may read and execute the copy but not write it: the launcher hashes
it and reads the sidecar without elevation. The data directory is closed to everyone
except SYSTEM and Administrators. Without `wintun.dll` the service runs, but a config with a
TUN does not start: install from the unpacked release archive, not from a lone exe. Install, the
sidecar and `--service=status` warn about the missing file.

What `--service=install` does, in order:

1. Checks the token; with `--invite-out`, an existing file refuses the whole command
   before any change.
2. **Prepares the data directory** before anything is written into it. A
   `<ProgramData>\sing-box-lxd` that another account owns or may write into is not used:
   it is renamed to `sing-box-lxd.foreign-<unix time>` beside it, unread, and a new one is
   created. Install says so in one line, and the launcher has to be paired again. If the
   folder cannot be renamed, install refuses. The service's own folder is brought to the norm. daemon.json
   carries the secret, and a file created under a foreign owner would inherit a foreign
   DACL. Install enables `SeTakeOwnershipPrivilege` and `SeRestorePrivilege` and walks
   `<ProgramData>\sing-box-lxd` top-down, opening every node through a handle that does not
   follow links. The root gets owner Administrators and the protected DACL from the table.
   A node below it that is out of the norm gets owner Administrators and an explicit
   protected DACL of its own: inheritable for directories, `D:P(A;;FA;;;SY)(A;;FA;;;BA)` for
   files. Files the daemon created as SYSTEM with the inherited entries are in the norm and
   stay as they are. Each changed node logs `lxd: took ownership of <path> (was <name>
   (<SID>))` or `lxd: replaced DACL on <path>`; otherwise a single line covers the whole
   directory: `lxd: data dir <path> is protected`. `state\` and `logs\` are created if
   missing. The launcher's `classic.log` gets the same DACL; the launcher restores its own
   read access when it next starts elevated. A reparse point or a file with more than one
   hard link inside refuses (`<path> is a reparse point; remove it: Remove-Item <path>`):
   changing an ACL through a link would change someone else's object. Install never deletes
   them itself.
3. **daemon.json**, as on macOS: an existing address is kept, otherwise the first free
   loopback port from 19091; `tls: true`; the secret is kept or generated. If the file has
   no `daemon.log.file`, install writes `<ProgramData>\sing-box-lxd\logs\lxd.log`.
4. A running service is stopped, waiting up to 30 s for `STOPPED`
   (`lxd: stopping service sing-box-lxd (Ns)`); if it does not stop, install fails and
   nothing is changed.
5. The binary set and the sidecar go into the copy directory ([7a.1](#7a1-the-protected-copy-of-the-binary-set)).
6. The service is created or updated: `BinaryPathName` is the quoted copy path plus
   `lxd --state-dir <abs>` (and `-c`/`--config-force`/`--run` if given, as on macOS);
   `LocalSystem`, automatic start, dependency `Tcpip`; recovery — restart three times
   after 5 s, counter reset after 86400 s; recovery also applies when the service stops
   with a non-zero exit code. The service DACL is `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)`: Authenticated
   Users may read the configuration and the status, but not start, stop, reconfigure or
   take the service over.
7. Start, waiting up to 30 s for `RUNNING`. A service that stops while starting is an
   error with its exit codes; the reason is in `lxd.log`. `RUNNING` does not mean yet that
   the control channel is up; the invite in step 9 does.
8. The status report; a verdict other than `OK` and `WARNING` makes install fail (exit 1).
9. The summary: channel address, admin secret, daemon.json path,
   `restart command: Restart-Service sing-box-lxd (PowerShell as administrator)` and a
   one-time invite — printed, or written to the `--invite-out` file.

If the copy or the service configuration fails after the stop in step 4, install puts the
previous image back, starts the service on it and only then returns the error
(`lxd: install failed, previous service image restarted`): a failed update does not leave
the host without its VPN. A repeated install from the same binary leaves the files alone
(`lxd: binary set unchanged (…), copy skipped`), keeps daemon.json, the secret and the
clients, and restarts the service, so the VPN drops briefly.

Restart the service with `Restart-Service`, not `sc.exe stop` + `sc.exe start`: `sc.exe stop`
does not wait, and `start` fails with error 1056 while the service is still `STOP_PENDING`.
An install right after an uninstall can hit `ERROR_SERVICE_MARKED_FOR_DELETE` (1072) while
the Services console (`services.msc`) is open. Close it, or reboot, and install again.

Install may have taken ownership from an account outside SYSTEM, Administrators and
TrustedInstaller, or such an account could read `state\`. If a daemon.json was already
there, the secret and the server key pair are not regenerated: the launcher keeps the
secret, and a new pair would unpair every client. Instead, install prints
`WARN: <path> was readable by <name> (<SID>) before this install; rotate the admin secret
in daemon.json and re-pair clients if the host is shared` and records the same text in the
sidecar (`warnings`), because a launcher running install through `runas` has no console to
show it.

**Status** needs no elevation and changes nothing. It opens the SCM with
`SC_MANAGER_CONNECT` and the service with query rights only, and prints three blocks:

- `[service]` — name, `BinaryPathName` and its argv[0], start type, account, state, pid,
  whether the service DACL is protected, whether the core is up inside the service (asked only
  with administrator rights, `not checked` otherwise);
- `[copy]` — directory, the invariant of the chain, owner and sha256 of each file against
  the caller's set, extra files, leftovers, the sidecar with its warnings;
- `[data dir]` — owner and whether the DACL is protected. Without administrator rights the
  block is usually unreadable, which is expected: it is informational only.

The last line is the verdict:

| Verdict | Meaning | Exit |
|---|---|---|
| `OK` | the service runs the canonical copy, the service DACL and the invariant hold, the sidecar is bound to `sing-box-lxd`, files = sidecar = the calling binary's set, no extra files, state `RUNNING` | 0 |
| `WARNING` | everything as for `OK`, but the set has no `wintun.dll` or the core did not start; the reason follows the verdict. Without a TUN in the config the service works without the file | 0 |
| `MISMATCH` | the invariant holds, but: another set than the caller's (including a library present on one side only); no sidecar or a foreign one; a file differs from the sidecar; a sidecar names a missing file; the sidecar is bound to a service that does not exist; an extra file in the copy directory | 2 |
| `UNSAFE` | the service configuration cannot be read (access denied included); `BinaryPathName` does not parse; argv[0] is not the canonical copy; an unquoted path with a space; the service DACL gives another account `SERVICE_CHANGE_CONFIG`, `WRITE_DAC`, `WRITE_OWNER`, `DELETE`, `GENERIC_WRITE` or `GENERIC_ALL`; the chain or the set fails the invariant | 2 |
| `NOT INSTALLED` | no service, no copy, no sidecar | 3 |
| `COPY ONLY` | no service; the copy passes the invariant, its sidecar has `service: ""`, files = sidecar = the caller's set | 4 |
| `NOT RUNNING` | everything as for `OK`, but the state is not `RUNNING` (`START_PENDING` included); the reason carries `sc.exe start sing-box-lxd` (as administrator) or `--service=install` | 5 |
| error | the SCM does not open, the calling binary cannot be read | 1 |

A service installed without `wintun.dll` ends the report with this line:

```
lxd: verdict: WARNING — no wintun.dll in the service's set, a config with a tun inbound will not start; install the service again from the unpacked release archive
```

Run status as administrator to see a failed core: `WARNING — the core did not start: <error>`.
Without those rights the verdict can be `OK` while the core is down.

Unlike macOS, a service whose argv[0] is not the canonical copy is `UNSAFE`, not
`MISMATCH`. The caller's set is its own `.exe` plus `libcronet.dll` and `wintun.dll` beside it, if any; paths
compare case-insensitively.

**Uninstall** stops and deletes the service (`lxd: uninstalled service sing-box-lxd`), then
looks at two places: the directory of the service's argv[0] (when that file is named
`sing-box-lxd.exe`) and the copy directory. The set there is removed only if the sidecar
exists, its `service` is `sing-box-lxd` or empty, and the sha256 of every file equals the
sidecar's; one difference and nothing is removed, with the reason
(`lxd: copy left in place: …`). Leftovers go with the set; the default
`<ProgramFiles>\sing-box-lxd` is removed once empty, a directory given by `--exec-dir`
stays. `--keep-copy` removes only the service and rewrites the sidecar with `service: ""`
(`lxd: copy kept for non-service use: <path>; remove with --service=uninstall without --keep-copy`).
`--purge` also deletes the whole `<ProgramData>\sing-box-lxd`, the launcher's `classic.log`
included. `--dry-run` prints the same decisions with `would`.

The command works from any copy of the program, the installed one included. Windows does not
delete the file of a running program, so in that case the file stays until the restart as
`sing-box-lxd.exe.old`, together with the default program folder
(`lxd: <path> is in use: parked as <path>.old, removed at the next restart`). Everything else,
the `--purge` data included, goes at once, and the exit code is 0. You can install the service
again without restarting.

**Logs.** The daemon writes `logs\lxd.log` and rotates it by copying, as section
[6](#6-logs) describes.
Events of the service itself (start, stop, exit code) are in the System event log, written
by the SCM; the daemon does not use the Event Log. While `daemon.json` cannot be read, the
errors go to the default `logs\lxd.log`.

**Under the SCM** the daemon reports `RUNNING` at once, before its own checks: the core's
start may take longer than the SCM start timeout. It then runs the self-check, reads
daemon.json, takes the log over and changes its working directory to `core.dir`, so relative
config paths such as `cache.db` resolve there, not in `System32`. A start error that a restart
cannot fix keeps the service `RUNNING` without a control channel for up to an hour, as
section [3](#folders-another-user-can-write) describes; the reason is in `lxd.log`. A stop or
shutdown cancels the daemon and waits for it for 10 s; past that the process logs a line and exits with code 1. The channel is the same TCP
loopback + mTLS as elsewhere; no named pipe.

A panic in an admin REST or gRPC handler goes to `lxd.log` with its stack.

Windows 7 builds (`windows-386-legacy-windows-7`) ship without `with_lxd`, so there is no
`lxd` and no service there.

### 7a.1. The protected copy of the binary set

- **The invariant.** Every component from the volume root down to the parent of the copy
  directory is owned by SYSTEM, Administrators or TrustedInstaller, and no other account
  holds `DELETE`, `WRITE_DAC`, `WRITE_OWNER`, `GENERIC_WRITE`, `GENERIC_ALL` or
  `FILE_DELETE_CHILD` on it. Creating folders in `C:\` is still allowed: it cannot replace
  our path. The copy directory and every file of the set are owned by SYSTEM or
  Administrators, and no other account holds any write right on them either. Each component
  is opened without following links, and its owner and DACL are read from that handle; a
  reparse point anywhere, a NULL DACL, or an allow entry of an unknown type (object,
  callback) is a violation. The volume must be a fixed NTFS drive. Messages name the path
  and the account: `<path>: owner <name> (<SID>) is not SYSTEM, Administrators or
  TrustedInstaller` (for the copy itself: `is not SYSTEM or Administrators`), `<path>: <name> (<SID>) is granted <rights>, must not be writable by a
  non-administrative principal`, `<path>: is a reparse point, must be a real file or
  directory`, `<path>: not on a fixed NTFS volume`.
- **The set.** The resolved `os.Executable()` (a regular file, at most 512 MiB) plus
  `libcronet.dll` and `wintun.dll` from the same directory, if present. The copy is always named
  `sing-box-lxd.exe`.
- **How the set lands.** The ancestors are checked first (a violation refuses before any
  change); the copy directory is created with its DACL or brought back to it. Leftovers of
  a previous run (`<member>.old`, `.<member>.tmp-<hex>`) are removed; one still in use stays
  for the next install (`lxd: <path> is still in use, left for the next install`). A file
  named in the previous sidecar that is no longer part of the set (a `libcronet.dll` of an
  earlier build) is removed; an unknown file refuses:
  `<path>: unknown file in the copy directory; remove it: Remove-Item <path>`. Each changed
  member goes through a temporary file created in the same directory, flushed, given its
  DACL, and compared by sha256 with the source; then the old file is renamed to
  `<name>.old`, the temporary file is renamed into place and `.old` is deleted. There is no
  rewrite in place: a running image cannot be opened for writing, but it can be renamed. An
  identical set is left alone:
  `lxd: binary set unchanged (sha256 <exe>[, libcronet.dll <hex>]), copy skipped`.
- **The sidecar** `sing-box-lxd.install.json` is written after the set, through a temporary
  file and a rename, and is readable without elevation. It is a different structure from
  the macOS one:
  ```json
  {
    "source": "C:\\Users\\u\\AppData\\Local\\singbox-launcher\\bin\\sing-box.exe",
    "version": "1.14.2-lx.2",
    "installed_at": "2026-09-24T12:00:00Z",
    "service": "sing-box-lxd",
    "files": [
      {"name": "sing-box-lxd.exe", "sha256": "…"},
      {"name": "libcronet.dll", "sha256": "…"}
    ],
    "warnings": [
      {"code": "state_dir_foreign_before_install", "text": "WARN: … before this install; …"}
    ]
  }
  ```
  `service` is the SCM service the copy is bound to, `""` for a copy without a service.
  `files` is the whole set with the sha256 of each copy. `warnings` holds what the last
  install or copy warned about; absent or empty means nothing, and every run rewrites it.
  The warning codes: `state_dir_foreign_before_install` and `wintun_missing` (no `wintun.dll`
  beside the source binary: unpack the whole archive and install again). If the files, the binding and
  the warnings are all unchanged, the sidecar is not rewritten
  (`lxd: already up to date <sha256>`). Installing from the copy itself keeps the previous
  `source`.
- **A copy without a service.** `--service=copy` takes the data directory over and lays down
  the set and the sidecar; the SCM is not touched. The sidecar gets `service: ""`, unless it
  was bound to an existing `sing-box-lxd` service — then the binding stays. A running service
  keeps executing the old image until it is restarted
  (`lxd: the service still runs the previous image until restarted`). Repeating it with the
  same binary changes nothing. The mode serves a launcher that runs the core elevated by
  itself.
- **Self-check at start.** An elevated core (`lxd` or `run`) checks its own binary with the
  invariant: the chain above its directory, the directory, the binary and `libcronet.dll`
  beside it. `lxd` started by the SCM does not come up on a violation. It writes the reason to
  `lxd.log`, checks again every minute and exits with code 1 after an hour:
  ```
  lxd: refusing to run as a Windows service from <binary> (owner <name> (<SID>)): <violation>; run `sing-box lxd --service=install` to reinstall from a protected copy
  ```
  Any other elevated run — `lxd` outside the SCM, `run` (the launcher's classic mode
  included) — and `lxd --allow-unsafe-exec` only log a WARN; a non-elevated process is not
  checked. A passed check under the SCM logs one INFO line:
  `lxd: self-check ok: protected <path>, windows service sing-box-lxd`.
- **DLL search.** Every `with_lxd` build on Windows restricts the search for DLLs loaded
  without a full path to the application directory and `System32`
  (`SetDefaultDllDirectories`). A privileged core therefore does not pick up a library
  planted in its working directory or in a user-writable `PATH` entry. `libcronet.dll`
  itself is loaded lazily by full path: from the executable's directory, then from `PATH`.
  When the set carries no `libcronet.dll`, the service and an elevated `run` pin the load to
  the executable's directory at start, so a naive outbound gets a load error instead of a
  `PATH` search under SYSTEM.

What the protection does not cover:

- Authenticode signatures of the copy are neither checked nor applied;
- two concurrent install/copy runs with different binaries are not locked against each
  other: status then shows `MISMATCH`, and repeating the command fixes it;
- the core does not check the ancestors of `<ProgramData>`.

### 7a.2. Checking by hand

From PowerShell (the `icacls` and `Get-Acl` of the data directory need administrator
rights):

```powershell
sc.exe qc sing-box-lxd                     # BINARY_PATH_NAME = "C:\Program Files\sing-box-lxd\sing-box-lxd.exe" lxd --state-dir …, AUTO_START, LocalSystem, DEPENDENCIES Tcpip
sc.exe qfailure sing-box-lxd               # RESTART -- Delay = 5000 milliseconds (three times), RESET_PERIOD 86400
sc.exe sdshow sing-box-lxd                 # D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)
sc.exe query sing-box-lxd                  # STATE 4 RUNNING
icacls "C:\Program Files\sing-box-lxd"     # SYSTEM:(OI)(CI)(F), Administrators:(OI)(CI)(F), Authenticated Users:(OI)(CI)(RX); no inherited entries
icacls "C:\Program Files\sing-box-lxd\sing-box-lxd.exe"
(Get-Acl "C:\Program Files\sing-box-lxd\sing-box-lxd.exe").Owner   # BUILTIN\Administrators
icacls C:\ProgramData\sing-box-lxd /t      # SYSTEM and Administrators only (plus the launcher's own entry on classic.log)
Get-FileHash "C:\Program Files\sing-box-lxd\sing-box-lxd.exe"      # SHA256, compare with the sidecar
Get-Content "C:\Program Files\sing-box-lxd\sing-box-lxd.install.json"
Get-Content C:\ProgramData\sing-box-lxd\logs\lxd.log -Tail 50
sing-box lxd --service=status; "exit $LASTEXITCODE"
```

## 8. Linux — setup approaches

On Linux `--service` only prints. Everything that touches the disk — the
unit/init script, `daemon.json`, deleting state — the operator runs by hand.
launchd is one vendor with one API, while Linux init systems differ: systemd
hosts, OpenWrt/procd routers, containers with neither. A wrong guess that
changes `/etc` is worse than an exact printout. Printing also leaves no
half-states: the recipe is never partially applied and cannot leave the host
between two configurations.

So `--service=install` detects the init system and prints a ready-to-paste
recipe — the daemon home, `daemon.json`, the unit/init script, the enabling
commands and the pairing step — with a link to the matching section here.
`--service=uninstall` prints the removal steps the same way; `--purge` prints
the `rm -rf` command instead of running it. `--dry-run` is accepted and
changes nothing here: every action is already a printout. `--service=copy` and
`--service=status` are refused: place the binary yourself and ask the init for
the state (`systemctl status sing-box-lxd`, `/etc/init.d/sing-box-lxd status`).

The daemon itself works fully on Linux: mTLS, apply/rollback, log rotation.
The binary is static and runs on musl systems, OpenWrt included.
The secret is never printed on screen: the recipe generates it in place, so it
exists only inside `daemon.json` on the host. It takes the first of `openssl`, `od`
and `hexdump` the host has.

The sections below are the same steps for doing it by hand.

### 8.1. Common part (any init)

```bash
# OpenWrt: /etc/sing-box-lxd/state — see 8.3
LXD_SECRET=$(openssl rand -hex 32 2>/dev/null)
[ ${#LXD_SECRET} -eq 64 ] || LXD_SECRET=$(od -An -v -tx1 -N32 /dev/urandom 2>/dev/null | tr -d ' \n')
[ ${#LXD_SECRET} -eq 64 ] || LXD_SECRET=$(hexdump -vn32 -e '1/1 "%02x"' /dev/urandom 2>/dev/null)
(umask 077
[ ${#LXD_SECRET} -eq 64 ] || { echo "no secret: install openssl, od or hexdump and start again; nothing was written" >&2; exit 1; }
mkdir -p /var/lib/sing-box-lxd/state && cat > /var/lib/sing-box-lxd/state/daemon.json) <<EOF && chmod 700 /var/lib/sing-box-lxd /var/lib/sing-box-lxd/state && chmod 600 /var/lib/sing-box-lxd/state/daemon.json
{
  "api": {
    "listen": "127.0.0.1:19091",
    "tls": true,
    "secret": "$LXD_SECRET"
  }
}
EOF
unset LXD_SECRET
```

If none of the three programs gives a secret, the commands say so and write
nothing. Install one of them and start again; do not go on to the next step.

To manage the daemon from another machine, add a LAN address after loopback:
`{"address": ["127.0.0.1", "192.168.10.1"], "port": 19091}`. A LAN address alone
leaves the host without the `client` commands
([3.1](#31-listen-one-address-or-several)). mTLS is mandatory; do not open the
port outward in the firewall without need.

### 8.2. systemd (a regular server/desktop)

`/etc/systemd/system/sing-box-lxd.service`:

```ini
[Unit]
Description=sing-box-lx daemon
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=600
StartLimitBurst=10

[Service]
ExecStart=/usr/local/bin/sing-box lxd --state-dir /var/lib/sing-box-lxd/state
Restart=always
RestartSec=2
LimitNOFILE=1000000

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable --now sing-box-lxd
sing-box lxd client list                    # as root
```

`no clients registered` in the answer means that the daemon is up and answers.
`reach daemon (is it running?)` means that it does not listen: read
`journalctl -u sing-box-lxd` and `/var/lib/sing-box-lxd/lxd.log`.

Under systemd stdout is not a terminal, so the daemon takes the log over into
`/var/lib/sing-box-lxd/lxd.log` and rotates it; journald only receives the
early output produced before the takeover.

### 8.3. OpenWrt / procd (routers)

Platform specifics:

- `/var` is tmpfs and is cleared on reboot, so keep the state directory somewhere
  persistent: `/etc/sing-box-lxd/state` (overlay) or extroot (`/root/…`).
- A log beside the state dir writes into the NAND overlay and wears the
  flash. Set `"daemon": {"log": {"file": "/tmp/lxd.log"}}` in daemon.json; the
  [OpenWrt installer](../scripts-lx/openwrt/README.md) does it itself, the
  `--service=install` recipe does not. The log
  then lives on tmpfs and is lost on reboot. The rotation limits (1 MB × 2 files)
  bound the RAM it takes.

**Uploading the binary.** OpenWrt often ships no sftp-server, so `scp`/`rsync`
fail. Stream it over ssh instead. Download and unpack the archive on your
workstation, not the router: the router may lack the room for the tar.

```bash
ssh root@HOST 'cat > /root/sing-box' < sing-box            # the unpacked binary
ssh root@HOST 'chmod +x /root/sing-box && /root/sing-box version'
```

Use a static build (`GOOS=linux`, musl-compatible) and confirm it before
running: `file sing-box` must say `statically linked` for the right arch. A
glibc-dynamic binary will not start on a musl router. Check the `version` output
for the `with_lxd` tag: without it there is no `lxd` and no `client`.

`/etc/init.d/sing-box-lxd`:

```sh
#!/bin/sh /etc/rc.common
START=95
USE_PROCD=1

start_service() {
    procd_open_instance
    procd_set_param command /root/sing-box lxd --state-dir /etc/sing-box-lxd/state
    # an exit within 600 s of the start counts; 10 such exits in a row stop the service (SPEC 183 §4.11); errors that persist wait inside the daemon
    procd_set_param respawn 600 5 10
    procd_set_param limits nofile="1000000 1000000"
    procd_set_param stdout 1
    procd_set_param stderr 1
    # a stop waits for the core to close (up to 31 s, SPEC 182) and for the post_stop hook; procd's default 5 s would kill both
    procd_set_param term_timeout 50
    procd_close_instance
}
```

```bash
chmod +x /etc/init.d/sing-box-lxd
/etc/init.d/sing-box-lxd enable
/etc/init.d/sing-box-lxd start
/root/sing-box lxd client list              # no clients registered = the daemon is up
```

If the answer is `reach daemon (is it running?)`, the reason is in
`/tmp/lxd.log` and `logread`.

`sysupgrade` keeps neither the init script, nor the state, nor the binary. Add
`/etc/init.d/sing-box-lxd`, `/etc/sing-box-lxd/` and `/root/sing-box` to
`/etc/sysupgrade.conf`, or a firmware upgrade wipes the installation.

To build a separate VPN Wi-Fi over the daemon (Wi-Fi → bridge → tun → fail-closed
firewall) — [openwrt-vpn-ssid.md](openwrt-vpn-ssid.md).

**Open files limit.** The recipes give the service 1,000,000 descriptors
(`limits nofile` under procd, `LimitNOFILE` under systemd). Without the line
the service runs at the system default — 4096 on OpenWrt — and every TCP
connection through the tun costs two sockets and usually a pipe. A service
installed from an older recipe needs no edit: on Linux the daemon raises the
limit to the same value itself at start and logs
`lxd: open files limit raised from … to …`. A daemon that may not raise it
(a user service) logs a warning with the limit it stays at. The current value
is `fd.limit` in `GET /admin/host`.

### 8.4. Linux has no automatic install and no init-driven self-update

The recipe is printed and the operator runs it; the reasons open
[section 8](#8-linux--setup-approaches). The service manager does not update the
binary either: the binary updates itself with `sing-box lxd update`
([8.6](#86-updating-sing-box-lxd-update)).

### 8.5. Maintenance from the launcher: named commands

The daemon runs as root, so a client cannot hand it code to execute: a client
configures the network, nothing more. It can only pick a command from a list
the operator wrote on the host, as with `sudoers`. `daemon.json`:

```json
"commands": {
  "update":  "/usr/bin/sing-box lxd update",
  "restart": "/etc/init.d/sing-box-lxd restart"
}
```

On macOS the installer writes the `update` entry itself
([8.6](#86-updating-sing-box-lxd-update)).

A client sees the list with the command text and the last outcome
(`GET /admin/commands`) and starts a command by name
(`POST /admin/commands/update`). It cannot pass anything: a request with a body
gets `400`. The command runs detached in its own session, so a service restart
kills the daemon but not the command; under systemd, which stops a service with
everything it started, the daemon gives the command a scope of its own
(`systemd-run --scope`). The command holds none of the daemon's
descriptors: `FD_CLOEXEC` is set on all of them before the spawn. Otherwise a
detached command with a copy of the TUN fd would keep the interface alive
across a restart, and the new core could not open it.

Output and exit code are written to `<dir of the log file>/commands/`, or to
the state dir when the daemon has no log file. The directory must be the
daemon's own (`0700`, not a link): when another program took the name, the
command routes answer `503` and `path_problems` says why, its files stay. On a router with the log in `/tmp`
([8.3](#83-openwrt--procd-routers)) that is tmpfs, so a run wears no
flash. The records survive the daemon's restart:
`GET /admin/commands/update` afterwards shows `done`, the exit code and the log
tail. `lost` means the process died, or the host rebooted, before it could
record an exit code.

The command's environment carries facts from the daemon, never from the
client: `LXD_PLATFORM` (release asset, e.g. `linux-arm64`), `LXD_VERSION`,
`LXD_INIT_SYSTEM`, `LXD_STATE_DIR`, `LXD_BIN` (the running binary),
`LXD_CLIENT` (who pressed the button); `PATH` is set to the usual
`/usr/sbin:/usr/bin:/sbin:/bin` when the service manager gave none. Every
start is logged with the client's name.

Each command runs as root. A `wget http://…` without a checksum hands root to
whoever sits in the traffic path. Use `sing-box lxd update`
([8.6](#86-updating-sing-box-lxd-update)) instead of a hand-written download.
Access to commands is checked like on every admin route: the client certificate
under mTLS, the Bearer secret without it. The `commands` key works on unix only
(Linux, macOS); on Windows it is ignored with a warning.

### 8.6. Updating: `sing-box lxd update`

```bash
sing-box lxd update            # latest stable, restart via the init, roll back if it does not come up
sing-box lxd update --dry-run  # installed / available / asset — changes nothing
```

The config and the core are checked through the daemon's state directory:
`--state-dir`, else `LXD_STATE_DIR` (set for the named commands), else the
installed service's default. A service without `daemon.json` is checked at the
daemon's own defaults (`127.0.0.1:9091`). When the directory is not found or
`daemon.json` cannot be read, the update refuses with exit 1 and changes nothing; `--no-restart` replaces the binary without these checks.

The binary knows what a hand-written script has to guess: its own path
(`os.Executable`, symlinks resolved — that is the file to replace), its
version, its release asset (`Platform:` in `sing-box version`, e.g.
`linux-armv7`, `linux-mipsle-softfloat`) and the host's init. Steps:

1. `SHA256SUMS` of the latest stable release (`--prerelease` also asks the GitHub API for the release list) gives the asset name, the
   version and the sum in one request. Same version → `already up to date`,
   exit 0. An installed version newer than the available one is refused —
   no downgrades. The latest stable release is taken, of the next line too (1.15.x after
   1.14.x). `--prerelease` adds the rc builds of the running version's own line
   and never takes an rc of another one. A UPX-packed binary (`UPX!` in its first 4 KiB) takes the
   packed copy, `sing-box-<ver>-<platform>.upx.tar.gz`, so a router whose
   overlay fits only the packed core keeps it; a release without that copy
   falls back to the plain archive and says so.
2. Free space beside the binary ≥ its size + 10 %; when there is less, the
   update switches to the low-space mode below instead of steps 3–7 (on macOS
   it stops with exit 1).
3. The archive streams straight into `<binary>.new` on the same filesystem:
   sha256 over the compressed bytes, gunzip, tar, only the `sing-box` entry
   is written — nothing lands in `/tmp` (RAM on a router). Before the write
   the free space is checked again against the size in the entry's tar header
   (+ 10 %): the plain binary replacing a packed one is 4–5× larger. When it does
   not fit, the download is dropped after the first kilobytes and the update
   switches to the low-space mode below (on macOS it stops with exit 1). Progress goes to
   the output at most once a second (`downloading <asset>: 3.2 / 14.1 MiB
   (23%)`; bytes only when the server gave no length). A sum mismatch
   deletes `.new`.
4. `<binary>.new version` must run; with an applied config
   (`<state>/last_good.json`) `<binary>.new check -c` must accept it.
5. Swap: the new file is synced to the disk, `link(binary, binary.old)` keeps
   the old inode for free, `rename(new, binary)` is atomic — no `ETXTBSY`, the running daemon keeps its old inode.
6. Restart through the init: `/etc/init.d/<service> restart` (procd),
   `systemctl restart <service>` (systemd), `rc-service <service> restart`
   (openrc); `--service` names a unit called differently. An unknown init,
   `--no-restart`, or a restart command that itself fails leaves the new
   binary in place and asks you to restart — nothing to roll back from.
7. Health: the init must report the service running within 15 s and still
   running 3 s later (a crash loop under procd flickers). Otherwise
   `binary.old` and the `daemon.json` saved before the restart go back and the
   service is restarted again — exit 2.
8. The core, not just the process. The init's "running" is the daemon. A
   daemon that lost the TUN to the old process during the restart stays up
   with a control channel but no VPN. So the updater asks the new daemon's
   `GET /admin/status` (loopback, the secret from `daemon.json`) once a second
   for up to 20 s:
   - `started` → `core started`, the update is complete;
   - `fatal` → rollback as in step 7 with `ERROR: <ver> is up but the core did
     not start: <last_error>`, exit 2; still `idle` after 20 s → the same;
   - a probe that never gets an answer is not a verdict: `core status unknown
     (…); the service is running, not rolling back`, exit 0;
   - `core status not checked: <why>` — there is no probe at all: `listen` not on
     loopback, or the core stopped by the operator.

   The daemon itself retries a busy TUN at boot for 10 s (every 500 ms), so an
   ordinary `restart` under procd does not lose this race either.

**Low-space mode.** A router whose `/usr/bin` sits on a small flash overlay
cannot hold a second copy beside the binary (the plain linux-arm64 one is
~76 MB). When the room check of step 2 or 3 fails, or `--low-space` is given, the
update keeps its copies in the temp directory (`/tmp`, RAM on a router) and the
flash holds one binary at a time:

1. Stage, flash untouched: the archive is extracted into a new directory
   `/tmp/sing-box-lxd-update-<random>/`, the sum, `version` and `check` are verified as
   above, and the running binary is gzipped there as the rollback copy. The
   temp directory must have room for both (statfs capped by `MemAvailable`);
   any failure here leaves nothing changed.
2. The updater execs the staged new binary — a process started from
   `/usr/bin/sing-box` pins that file, so removing it would free nothing.
3. `stop` the service, wait until it has exited, remove the old binary, write
   the new one (`.new`, fsync, rename), `start`. The VPN is down for 10–20 s,
   and the device must stay powered: between the removal and the end of the
   write there is no binary on the flash and the copy is in RAM.
4. Health as in steps 7–8. A failed write (out of space included — on ubifs
   and jffs2 the write itself is the check, statfs does not see compression),
   a service that does not come up or a core that is not `started` restores
   the old binary from the copy and starts it — exit 2. If even that fails —
   exit 3: both copies stay in the temp directory and the log prints the
   command that restores the old binary by hand.

`--no-restart` is refused in this mode. A router on a release without this mode
needs the new binary run by hand once: the old release's updater stops at the
room check.

| Exit code | Meaning |
|---|---|
| `0` | updated or already current; after `--no-restart`, an unknown init or a failed restart command the service still runs the old version until you restart it |
| `1` | nothing changed |
| `2` | rolled back |
| `3` | the low-space rollback failed |

**Going back to an earlier version** is a step by hand: `lxd update` refuses a
version older than the installed one (`installed … is newer than …`, exit 1).

1. When going to a version before `v1.14.8-lx.53` on the 1.14 line or before
   `v1.15.0-lx.1-rc.2` on the 1.15 line, copy `daemon.json.bak` over `daemon.json` in the state directory: such a binary does not see the sections
   and would come up on the dev defaults, without mTLS. If there is no `.bak`, write
   `listen`, `tls` and `secret` at the top level of the file by hand.
2. On Linux, stop the service, put the older binary in place of the current one
   and start the service. On macOS and Windows run `--service=install` from the
   older binary.
3. Check: `sing-box version` names the older version, and `GET /admin/status`
   gives `started`. Clients, keys and the last-good config stay in the state
   directory.

To go back to the previous config of the core, not to another version, use
`POST /admin/rollback` ([10](#10-admin-rest-reference)).

Downloads honour `HTTPS_PROXY` / `ALL_PROXY` / `NO_PROXY`. Where GitHub is
unreachable, the command can go through the core's own inbound:
`"update": "HTTPS_PROXY=socks5://127.0.0.1:2080 /usr/bin/sing-box lxd update"`.
TLS roots come from the system: on OpenWrt that is `ca-bundle`, which the
installer requires. `lxd update` works on Linux and macOS; Windows has its own
installation path ([7a](#7a-windows--automatic-installation)). The OpenWrt
installer writes `"commands": {"update": "/usr/bin/sing-box lxd update"}` into
`daemon.json`, so the launcher's Update button runs this command.

**macOS.** The steps are the same, with launchd as the init:

- The service runs a copy of the binary it was installed from
  ([7.1](#71-the-root-owned-copy-of-the-binary)), and `lxd update` replaces the
  file it is started from. So it first checks that the launchd job is loaded
  and that its plist runs this very file; otherwise it stops with exit 1 and
  prints the command to run, having downloaded nothing. Start it from the
  service's binary: `sudo /Library/PrivilegedHelperTools/sing-box-lxd lxd update`.
- As root it updates the system service (`system/com.leadaxe.sing-box-lxd`);
  without root, the caller's own LaunchAgent (`gui/<uid>/…`).
- After the swap the copy's sidecar (`sing-box-lxd.install.json`) is rewritten
  to describe the new file, so `--service=status` still recognises the copy; a
  rollback puts the previous sidecar back.
- The restart is `launchctl kickstart -k`; "running" is `state = running` in
  `launchctl print`. Steps 7–8 and the rollback are as on Linux.
- There is no low-space mode: without room for a second copy beside the binary
  the update stops with exit 1.
- `--service=install` and `--service=install-user` write
  `"commands": {"update": "<the service's binary> lxd update"}` into
  `daemon.json` when it has no `update` command yet. A service installed by an
  earlier release gets the entry on its next `--service=install`.
- After an update, `--service=status` run from an older binary (the launcher's
  own copy of the core) reports a mismatch: the installed copy is newer than
  the caller. Reinstalling the service from that older binary brings the old
  version back.

## 9. Pairing a client (the same on every OS)

1. On the daemon's host, run `sing-box lxd client add --name <label>`. On macOS
   with a system-scope service it needs sudo. On Windows it needs an elevated
   shell: an unelevated run says `cannot read <path>: access denied — run as administrator`.
   The command prints a one-time invite `address#fingerprint#code`. A daemon with
   `tls: true` and no clients, started by hand in a terminal, prints an invite itself.
2. Paste the invite into the launcher. The launcher pins the server by the
   fingerprint and registers with the code (`POST /admin/enroll`). From then on
   the daemon trusts it by its certificate, and the code burns.
3. Inspect and revoke: `client list`, `client remove <name-or-fingerprint>`.

**The client name.** `--name`, `--invite-name` and the `name` field of
`POST /admin/client-code` are trimmed of surrounding spaces. The result must be empty (no
name) or 1 to 64 printable characters. Otherwise the command refuses and the route answers
400 `client name: …`. A named invite replaces an enrolled client of the same name when it
is redeemed: the old certificate is revoked and the new one takes its place. A launcher
that re-pairs on every install therefore does not pile up entries. An invite without a
name adds a client.

**The invite into a file.** `client add --invite-out <file>` and
`--service=install --invite-out <file>` write the invite line (`address#fingerprint#code`
and a newline) into a new file instead of printing it, and print
`lxd: invite written to <file>`.

- The file is created before the mint, exclusively. On Unix with
  `O_CREAT|O_EXCL|O_NOFOLLOW` and mode 0600. On Windows with `CREATE_NEW`, after which the
  final path of the opened file must be the requested one. An 8.3 short name in the
  request is accepted; a junction on the path refuses and the file is deleted.
- An existing file refuses the command before anything changes.
- Install waits up to 15 s for the daemon to mint the invite. If it does not, install with
  `--invite-out` exits 1: the service stays installed and the file is removed. The
  launcher judges by the exit code.
- With `--invite-out` install names the client `singbox-launcher` unless `--invite-name`
  says otherwise. Without `--invite-out` the name is `--invite-name`, or there is none.
- `--service=install --invite-out` works where install installs a service (macOS,
  Windows). On Linux install prints a recipe, and the command is refused.
  `client add --invite-out` works everywhere.

Pairing over the network follows three rules:

- **Operator commands (`client add/list/remove`) run on loopback only.** Over
  the network the daemon answers `403 operator routes are loopback-only`:
  minting an invite is granting trust, so that route is closed outward. If
  the first address in `listen` is a LAN one, the commands dial it and get this
  refusal even on the host itself. The fix is the object form of listen with
  loopback first: `{"address": ["127.0.0.1", "192.168.10.1"], "port": 19091}`.
  Section [3.1](#31-listen-one-address-or-several) describes the format. You do
  not need `0.0.0.0` just for this, and it is unsafe.
- **The code lives in the process memory, not the state dir.** A daemon
  restart between `client add` and entering the code resets enrollment: the
  client gets `enroll: no active enrollment code`. The order is: set listen →
  restart the service → mint the code → enter it in the launcher → only then
  change anything else.
- **The invite's address is the first one in `listen`.** It is usually loopback,
  which another machine cannot reach: replace it in the launcher with a reachable one
  (`192.168.10.1:19091`); leave fingerprint and code as-is. On success the trust
  lands in `clients.json` and survives a daemon restart and a host reboot.

### 9.1 Your own client enrolls in four steps

The launcher does all of this itself. This section is the contract for
third-party clients and for debugging with curl.

The invite is three `#`-separated segments: `address#fingerprint#code`:

| Segment | Meaning |
|---|---|
| `address` | where to connect (`host:port`) |
| `fingerprint` | SHA-256 of the server certificate DER, lowercase hex; the client pins the server by it |
| `code` | the one-time code (`XXXX-XXXX-XXXX`); only this segment goes into the `code` field |

1. **Generate a client identity.** Any parseable X.509 certificate works: the
   daemon pins its SHA-256 fingerprint and never validates a chain, so
   self-signed is the norm. The private key never leaves the client. The model
   is the one WireGuard peers use: the sides exchange only public certificates
   (fingerprints). The daemon's own identities are ECDSA P-256 valid for 10 years:

   ```bash
   openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
     -keyout client_key.pem -out client_cert.pem -days 3650 \
     -subj "/CN=my-client" -addext "extendedKeyUsage=clientAuth"
   ```

2. **Connect over TLS pinning the server.** The server certificate is
   self-signed, so the client replaces chain validation with a pin: sha256 of
   the leaf certificate DER must equal the invite's `fingerprint` segment. curl
   cannot express this pin: `--pinnedpubkey` hashes the public key, not the
   certificate. For curl experiments use `-k` and compare the fingerprint by hand:

   ```bash
   openssl s_client -connect 127.0.0.1:19091 </dev/null 2>/dev/null \
     | openssl x509 -outform DER | openssl dgst -sha256
   ```

3. **`POST /admin/enroll`** — no `Authorization` header. The code is the only
   guard here, and this is the single route reachable before trust. The body is
   JSON with three fields. `cert_pem` is the client certificate from step 1;
   when it is missing or not PEM, the daemon answers `invalid client certificate PEM`:

   ```bash
   curl -sk https://127.0.0.1:19091/admin/enroll \
     -H 'Content-Type: application/json' \
     -d "$(jq -n --rawfile cert client_cert.pem --arg code XXXX-XXXX-XXXX \
           '{code: $code, name: "my-client", cert_pem: $cert}')"
   ```

   Success is `{"enrolled":true,"name":…,"fingerprint":…}`. The label given to
   `client add --name` wins over the `name` in the request. Such a named code
   replaces an enrolled client of that name (the rule is in section
   [9](#9-pairing-a-client-the-same-on-every-os), paragraph "The client name").
   The code burns on success. Only one code is active at a time: a new mint replaces the old.

4. **Everything after enrollment is mTLS with that certificate.** The certificate
   is the full credential for both planes (admin REST and gRPC), no Bearer on top:

   ```bash
   curl -sk --cert client_cert.pem --key client_key.pem \
     https://127.0.0.1:19091/admin/status
   ```

Error map:

| Answer | Cause | What to do |
|---|---|---|
| `400` `invalid client certificate PEM` | `cert_pem` missing, or not a PEM `CERTIFICATE` block | send the whole contents of `client_cert.pem` |
| `403` `invalid enrollment code` | a typo, a code replaced by a newer mint, or the whole invite pasted into `code` instead of the last segment | send the last segment of the latest invite |
| `403` `no active enrollment code` | the daemon restarted after `client add` (the code lives in process memory), or the code was already redeemed | mint a new invite: `client add` |
| `401` `client certificate not trusted` (any other route) | the certificate was never enrolled or was revoked, or the daemon state was purged | enroll again |

## 10. Admin REST (reference)

In the examples below `...` stands for the address with the client certificate:
`--cert client_cert.pem --key client_key.pem -k https://192.168.10.1:19091`. An
error comes as JSON with an `error` field.

| Route | What it does |
|---|---|
| `POST /admin/apply` | body = config, up to 32 MiB; `200` applied (`warning`: [what is off](#features-the-administrator-allows) or a last-good that was not saved), `400` empty body, `422` invalid, `500` failure (`rolled_back` tells whether last-good is up), `503` a folder the core needs cannot be used ([3](#folders-another-user-can-write)) |
| `POST /admin/rollback` | roll back to last-good; `404` — nothing recorded |
| `POST /admin/start` · `POST /admin/stop` | start the core from last-good (`404` — nothing recorded) and stop it, apart from the config; a stop is remembered across restarts |
| `GET /admin/config` | the active config, the text the client sent; `404` — no core runs |
| `GET /admin/status` | the state of the core and the last errors — [10.1](#101-fields-of-get-adminstatus) |
| `GET /admin/info` | the daemon's identity card: version, paths, platform — [10.2](#102-fields-of-get-admininfo) |
| `POST /admin/enroll` | client registration with a one-time code — [9.1](#91-your-own-client-enrolls-in-four-steps) |
| `GET /admin/resources` · `GET`/`PUT`/`DELETE /admin/resources/{name}` · `GET /admin/resources/{name}/content` | the files a config refers to — [10.3](#103-resources-the-files-a-config-refers-to) |
| `GET`/`DELETE /admin/tailscale-state` · `DELETE /admin/tailscale-state/{name}` · `POST /admin/tailscale-state/touch` | Tailscale state directories — [10.4](#104-tailscale-state-directories) |
| `GET /admin/memory` | process memory: heap/stack/sys, goroutines, GC, and two RSS numbers — `rss_current_bytes` and `rss_peak_bytes` (raw bytes, `-1` when the platform cannot measure it). The peak never decreases, so it is reported apart from the current size |
| `GET /admin/stats` | `core_uptime_seconds`, `uplink_total`, `downlink_total`, `connections` (active ones); all `null` when no core is up, status still 200 |
| `GET /admin/logs?tail=N` | the last N lines of `lxd.log`, the daemon's own log (default 200, max 5000); `404` when the daemon writes no log file. The gRPC log stream carries the core's log |
| `GET /admin/pprof` | profiles with counts; `block`/`mutex` report `enabled:false` until a rate is set |
| `GET /admin/pprof/{name}` | `heap`, `allocs`, `goroutine`, `threadcreate`, `block`, `mutex` — served instantly from what the runtime already collects; `?debug=2` on `goroutine` is a stack dump |
| `GET /admin/pprof/profile?seconds=N` | CPU profile; this route records for N seconds (default 30, from 1 to 120, otherwise `400`), a second concurrent request gets `409` |
| `GET /admin/pprof/trace?seconds=N` | runtime trace, same recording rules |
| `POST /admin/pprof/block?rate=N` · `POST /admin/pprof/mutex?fraction=N` | turn the two lock profiles on/off (`0` = off); `rate` is in nanoseconds, `fraction` records one event in N; not persisted, gone after a restart |
| `GET /admin/clients-info` | IP → device directory: `name`, `mac`, `ssid`, `iface`, `port`, `source` for every client the host knows about; answers with no core up — [10a](#10a-get-adminclients-info-turns-lan-addresses-into-device-names) |
| `PUT`/`DELETE /admin/clients-info/labels/{key}` | operator's own name for a client; key is an IP or a MAC (`400` otherwise) |
| `GET /admin/host` | the machine the daemon runs on: CPU (per-core), memory, thermal zones, disks, file descriptors — [10b](#10b-get-adminhost-describes-the-machine-not-the-process). `/admin/memory`, by contrast, is about the process |
| `GET /admin/host/interfaces` | every network interface with raw counters and derived rates |
| `GET /admin/commands` | the operator's named commands: name, command text, state of the last run (`idle` / `running` / `done` / `lost`), `started_at`, `finished_at`, `exit_code`, `client` — [8.5](#85-maintenance-from-the-launcher-named-commands) |
| `POST /admin/commands/{name}` | start a command by name, no body: `202` + the running view; `404` not configured; `409` already running; `400` non-empty body |
| `GET /admin/commands/{name}` | the same view plus `log` — the last 64 KiB of the command's output |

**Operator routes** — `GET /admin/clients`, `POST /admin/client-code`,
`POST /admin/client-remove`. The `client list / add / remove` subcommands run
through them, and they are not part of the remote surface. They are served on
loopback only and require the Bearer secret. They are the only routes that do not
require a client certificate: the operator standing on the host has none. Minting
an invite code is handing out trust, so it is not reachable from the network.
`GET /admin/status` is reachable both ways. A certless request from a loopback peer
takes the operator path (secret): that is how `lxd update` learns whether the core
came up. A request with a trusted certificate, or from any non-loopback peer, takes
the pinned path.

On SIGHUP the daemon reads the config file (`--config-force`, else `-c`) again and
applies it as `POST /admin/apply` does, with the check and the rollback. A daemon
started without either file ignores the signal with a `WARN`.

### 10.1. Fields of `GET /admin/status`

| Field | Meaning |
|---|---|
| `status` | `started` — the core runs; `idle` — it does not and nothing failed; `fatal` — the last start failed |
| `active_sha256`, `last_good_sha256` | sha256 of the running and of the last-good config, `""` when there is none |
| `last_error` | why the last start failed; after a rollback it stays filled while `status` is `started`. A config refused by `POST /admin/apply` with `422` or `503` does not change it, the reason is in that answer |
| `interrupted_apply` | `true` when the previous process died during an apply; until the next successful apply |
| `hooks` | `enabled` and, per event, the last outcome: `state` (`ok`, `failed`, `timeout`, `skipped`, `never`), `reason`, `exit_code`, `finished_at`, `detail` ([6a](#6a-hooks-the-daemon-runs-the-admins-scripts-when-the-core-changes-state)) |
| `core_close_timeout` | `operation`, `at`, `waited_seconds`; present when the previous process ended because the core did not close ([6b](#6b-a-core-that-does-not-close-ends-the-daemon)) |

### 10.2. Fields of `GET /admin/info`

| Field | Meaning |
|---|---|
| `version`, `pid`, `uptime_seconds` | the daemon's version, process number and running time |
| `listen`, `tls`, `fingerprint` | the first control address, whether mTLS is on, the server fingerprint |
| `state_dir`, `core_dir`, `resources_dir`, `tailscale_dir`, `taildrop_dir`, `log_path` | absolute paths; `log_path` is `""` when there is no log file |
| `executable`, `executable_sha256` | the running binary. Compare cores by hash, not by path; the hash is computed once at start and reads `""` until it is ready |
| `goos`, `goarch`, `platform` | the platform; `platform` is the release asset to download for this machine (`linux-armv7`, `linux-mipsle-softfloat`) |
| `init_system`, `service` | what runs the host: `procd`, `systemd`, `openrc`, `launchd`, `scm`, `""` when none is recognised; `service` — `true` when this process runs under it as a service |
| `packed` | `true` when the running binary is a UPX-packed copy: download the `<platform>.upx.tar.gz` asset for it, as `lxd update` does |
| `path_problems` | the functions off for a folder another user can write ([3](#folders-another-user-can-write)) |

### 10.3. Resources: the files a config refers to

A resource is a file the config names by path: a rule set (`.srs`, `.json`) or a
geo base. The client uploads it under a name and puts the `path` from the answer
into the config.

| Route | What it does |
|---|---|
| `GET /admin/resources` | the list: `name`, `sha256`, `size`, `path` |
| `GET /admin/resources/{name}` | the same fields for one file |
| `GET /admin/resources/{name}/content` | the file itself |
| `PUT /admin/resources/{name}` | upload, up to 64 MiB; the name has no `/` or `\` and does not start with a dot |
| `DELETE /admin/resources/{name}` | remove; `409` while the active or last-good config references the name |

A referenced file is replaced by `PUT` only when it is a rule set the core can
load: `422` if it cannot or the running core refuses it, `409` for any other
file. The previous copy is kept until a core has reloaded or started with the
new one and comes back if a start fails. The answer says which it was:
`"replace": "confirmed"` — the running core took the new set, `"pending"` — the
next start of the core confirms it. A set that no rule of the running config uses
is always `pending`: the core does not watch its file. There is no `replace` when
nothing was replaced: the same bytes, a new file, or a name no config references.

### 10.4. Tailscale state directories

The routes list and remove the directories under `tailscale.dir`. The daemon
removes unused ones by itself after `tailscale.state_retention_days`
([Tailscale state cleanup](../SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)).

| Route | What it does |
|---|---|
| `GET /admin/tailscale-state` | `root`, `retention_seconds` and `directories`: per directory `name`, `in_use`, `used_by` (tags of the active and last-good config), `tags` (tags the daemon saw it under), `expires_in_seconds` (daemon running time left before removal) |
| `DELETE /admin/tailscale-state/{name}` | remove one directory at once, together with the node's folder under `taildrop_dir` and the files received in it, when the daemon has a record of the directory and no node of the active or last-good config uses the folder; the name is one path segment, symlinks are refused |
| `DELETE /admin/tailscale-state?tag=<tag>` | the same by a node's tag: the daemon finds the directory from its own records, else by the name it computes from the tag |
| `POST /admin/tailscale-state/touch` | body `{"tags": [...]}`: restarts the term of the directories of nodes the client keeps disabled; answers `touched` (tag → name) and `missing` |

A directory in use by the active or last-good config answers `409`. Received
Taildrop files left in a node's inbox are removed after
`tailscale.taildrop_retention_days`, through the core while it runs the node; the
client downloads them through the core's Taildrop API.

## 10a. `GET /admin/clients-info` turns LAN addresses into device names

A connection inspector showing `192.168.20.238:50558` is readable for one
device and useless for fifteen. `GET /admin/clients-info` is the lookup table
that turns those addresses into devices. It is a directory, not a per-connection
field: names change on a scale of hours, so a client fetches the map once a
minute and joins it against connection source addresses itself. The connection
stream does not change.

```bash
curl -s .../admin/clients-info
```

```json
{
  "clients": {
    "192.168.20.238": {"name": "iPhone-Vasya", "mac": "be:ab:bd:ec:70:40",
                       "ssid": "LexVPN2G", "iface": "phy0-ap1", "port": "",
                       "source": "lease+arp+wireless"},
    "192.168.20.51":  {"name": "NAS", "mac": "dc:a6:32:de:ad:be", "ssid": "",
                       "iface": "br-lan", "port": "lan2",
                       "source": "lease+arp+bridge"}
  },
  "sources": ["lease", "arp", "bridge", "wireless"],
  "updated_unix": 1755087234
}
```

Five providers fill the map, later ones refining earlier ones:

| Provider | Fills | From |
|---|---|---|
| `lease` | `name`, `mac` | DHCP leases (`/tmp/dhcp.leases` and the usual distro paths) |
| `arp` | `mac`, `iface` | `/proc/net/arp`; also covers clients with a static IP, which no lease knows |
| `bridge` | `port` | `bridge fdb show`: which port a wired client is plugged into |
| `wireless` | `ssid`, `iface` | `ubus call hostapd.*` on OpenWrt; refines `br-lan` to the actual AP |
| `label` | `name` | your own labels; they override the other providers |

`source` is part of every entry so that, when a device loses its name, you can
tell which provider went quiet. `"source": "label"` alone says the DHCP lease
expired. An empty field is a state, not an error: a wired client has no `ssid`,
and off Linux `arp`, `bridge` and `wireless` report nothing at all. The route
still answers, with leases and labels.

`processInfo` cannot do this job: it looks a process up in the local socket
table, and a LAN client's connection was opened by a different host.

Labels are yours and survive restarts (`<state_dir>/client-labels.json`):

```bash
curl -X PUT -d '{"name":"Living room TV"}' .../admin/clients-info/labels/192.168.20.77
curl -X PUT -d '{"name":"Work laptop"}'   .../admin/clients-info/labels/be:ab:bd:ec:70:40
curl -X DELETE .../admin/clients-info/labels/192.168.20.77
```

A MAC label follows the device across addresses and wins over an IP label. Modern phones randomize their
MAC per network and change it on reconnect. For those, an IP label plus a DHCP
reservation is the stabler pairing.

The map is cached for 60 seconds; a label write takes effect immediately.
Leases are looked for in the usual places, overridable in `daemon.json`:

```json
{"clients": {"dhcp_lease_files": ["/etc/custom/leases"]}}
```

## 10b. `GET /admin/host` describes the machine, not the process

`/admin/memory` describes the daemon process. When the router itself starts
struggling, that is not enough. `GET /admin/host` describes the machine:

```bash
curl -s .../admin/host
curl -s .../admin/host/interfaces
```

What it answers:

| Section | Tells you |
|---|---|
| `cpu` | `usage_percent` plus `per_core_percent`: the average hides one core at 100% among three idle. `load_1/5/15` come ready-made from the kernel |
| `memory` | `used_percent` is computed from `available_bytes`, not `free_bytes`. A router keeps most of its RAM in page cache, and a free-based figure shows "full" with 120 MB free |
| `thermal` | every sensor as `zones[]`, plus `max_celsius` for a single indicator. `null` when the machine has no sensors |
| `disk` | `mounts[]` with `read_only` and `holds_state_dir`. `max_used_percent` ignores read-only filesystems: OpenWrt's squashfs root is always 100% full, and an always-red indicator is one nobody reads |
| `fd` | the daemon's open descriptors and limit, plus the system's. Hitting either stops new connections, with no clear line in the log |

**Percentages need two samples.** `usage_percent` is a delta between two reads
of `/proc/stat`, so the first request after startup reports `null` with
`interval_seconds: 0`. A zero would read as "idle", which is a different
statement. `interval_seconds` tells you the window each percentage describes:
12.4% over five seconds and over an hour mean different things.

**Cached for 500 ms.** You can poll the route up to twice a second and get a
fresh answer every time. Polling more often returns the same snapshot with the
same `updated_unix`. Percentages are deltas between two samples, so a shorter
window makes the number noisier, not more accurate. For a smooth graph, average
on the client rather than polling faster.

**Counters and rates both.** Interfaces report raw `rx_bytes` alongside
`rx_bytes_per_second`. A counter survives restarts and gaps; a rate is
convenient but wrong across them. Graph the counter, read the rate.

Every interface is listed, `lo` and down ones included: "wan went down" is
what you want to see. Filtering is the UI's job.

**The machine-readable fields identify the platform, not the `os` string.** The
`os` string is human-facing and formatted by the distribution:

| Field | Example | Answers |
|---|---|---|
| `os_family` | `linux` | is there a `/proc` (kernel, syscalls) |
| `os_id` | `openwrt` | is there a `ubus` (distribution) |
| `os_id_like` | `["lede","openwrt"]` | a fork of something known? |

A RouteRich router calls itself `RouteRich` but reports `ID="openwrt"` in
`/etc/os-release`, so matching the human string would fail to recognise the
platform. `os_id_like` covers forks that set their own `ID` and name their base
only there. Off Linux `os_id` is a constant (`macos`, `windows`) and
`os_id_like` is an empty array, not `null`.

**Off Linux the shape stays the same and unavailable fields are `null`.** On
macOS that means no thermals (they need CGO) and no CPU percentages (Mach API);
memory, disks, descriptors and load averages work. A client checks for `null`
rather than branching on `os`. On Windows only `cpu.cores`, `arch` and the
platform ids are filled: `memory.total_bytes` and `uptime_seconds` are `0`,
`disk.mounts` is `null`, the interface list is empty. Treat `total_bytes: 0` as
no data.

## 11. The daemon is diagnosed through the same control port

Every request below goes through the normal control port with the normal client
certificate. There is no second, unauthenticated debug port to open. The core's
own `experimental.debug.listen` opens such a port, with no authentication; do
not use it on a server reachable from the network.

**Is anything wrong** — these requests are cheap enough to poll on a schedule:

```bash
curl -s .../admin/memory   # goroutines and heap over time tell you about leaks
curl -s .../admin/stats    # core uptime, traffic totals, live connections
```

A steadily climbing `goroutines` or `heap_inuse_bytes` is a sign of a leak.
Watch `rss_current_bytes` rather than `rss_peak_bytes`: the peak is the maximum
over the whole life of the process and never comes back down.

**The daemon is wedged** — the fastest answer; the stack dump comes back instantly:

```bash
curl -s ".../admin/pprof/goroutine?debug=2" > stacks.txt
```

The answer holds every goroutine with its stack, as in a panic dump; whatever
is stuck is visible in it.

**The daemon is eating CPU** — this route records a profile and answers after
the number of seconds set in `seconds`:

```bash
curl -s ".../admin/pprof/profile?seconds=30" > cpu.pb.gz
go tool pprof -top sing-box cpu.pb.gz
```

**Memory is growing** — fetch a heap profile twice, an hour apart, and compare:

```bash
curl -s .../admin/pprof/heap > heap-1.pb.gz
# … later …
curl -s .../admin/pprof/heap > heap-2.pb.gz
go tool pprof -base heap-1.pb.gz sing-box heap-2.pb.gz
```

`heap`, `allocs`, `goroutine` and `threadcreate` are snapshots. The runtime
keeps them continuously, so a GET returns in milliseconds and already covers
the whole life of the process. Nothing has to be switched on in advance, and
leaving these routes available adds no background load.

**Lock contention** is the one case to enable first: the `mutex` and `block`
profiles cost resources.

```bash
curl -s -X POST ".../admin/pprof/mutex?fraction=100"
# … let it run under load …
curl -s .../admin/pprof/mutex > mutex.pb.gz
curl -s -X POST ".../admin/pprof/mutex?fraction=0"     # turn it back off
```

Pass `go tool pprof` the same binary that runs on the host. Symbolization
happens on your machine, which is why the daemon does not serve `/symbol`.

### 11.1. Symptom, cause, action

| Symptom | Cause | Action |
|---|---|---|
| `client add` prints `reach daemon (is it running?)` | the daemon does not listen on the first address of `api.listen` | read `lxd.log`; check the address and that the service runs |
| `client …` or `update` prints `the certificate at … is not …/server_cert.pem` | another program holds the daemon's port, or `--state-dir` is another daemon's | see who listens on the port (`ss -ltnp`, `lsof -i`, `netstat -abno`), stop it and restart the service; check `--state-dir` |
| `client …` prints `no daemon certificate …` | the service has not started yet, or `--state-dir` is not its directory | start the service; check `--state-dir` |
| `client add` prints `operator routes are loopback-only` | the first address of `api.listen` is not loopback | put `127.0.0.1` first in the object form ([3.1](#31-listen-one-address-or-several)) and restart the service |
| `client add` prints `no daemon.json in …` | no installed service was found | pass `--state-dir`; for a system service run as root |
| the service runs, the port does not answer | the daemon waits for a start error to be fixed or for an address to appear, up to an hour | the `ERROR` or `WARN` line in `lxd.log` names the path or the address ([3](#folders-another-user-can-write)) |
| `status` is `fatal` | the core did not start | the reason is in `last_error`; send a corrected config with `POST /admin/apply` or go back with `POST /admin/rollback` |
| `status` is `idle` after a restart of the host | the core was stopped with `POST /admin/stop`, and the stop is remembered | `POST /admin/start` |
| `POST /admin/apply` answers `503` | `core.dir` or a folder above it can be written by another user | do what `path_problems` in `GET /admin/info` says, then apply again; no restart is needed |
| the connection breaks during an apply, `core_close_timeout` in the status | the old core did not close and the daemon restarted itself | apply again; if it repeats, take the goroutine dump from `lxd.log` ([6b](#6b-a-core-that-does-not-close-ends-the-daemon)) |
| after `lxd update` the version is the old one, exit code 2 | the new version did not come up and was rolled back | the reason is in the last lines of the output or of `GET /admin/commands/update` |
| the service refuses to start: `refusing to run as …` | the service runs a binary that is not the protected copy | `--service=install` from the needed binary ([7.1](#71-the-root-owned-copy-of-the-binary), [7a.1](#7a1-the-protected-copy-of-the-binary-set)) |
