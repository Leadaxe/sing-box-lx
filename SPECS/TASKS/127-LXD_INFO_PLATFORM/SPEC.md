# SPEC: 127 — LXD_INFO_PLATFORM

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the daemon reports its platform, release asset, the host init system and its own service status |
| Status | D (done) — released in `v1.14.3-lx.16`; 2026-10-11, the design agreed with the owner; a manual check on a router and a Mac comes after the tag; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_lxd` (the lx files `lxd/initsystem*.go`, `lxd/admin.go`, `lxd/service_linux.go`) |
| Source | The launcher's SPEC 161 (the Service window): the "Home" machine record held `linux/amd64`, while the router is aarch64; the "Download core" button would have downloaded the wrong binary. The launcher's user picks the init system (procd/systemd) by hand |
| Related | [057](../057-LXD_MTLS_SERVICE/SPEC.md) (`/admin/info`), [068](../068-LXD_HOST_TELEMETRY/SPEC.md) (`/admin/host`: `os_id`, `arch` by uname), [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (`executable` in info, the self-check by ppid/XPC_SERVICE_NAME), [103](../103-LXD_WINDOWS_SERVICE/SPEC.md) (the SCM service context) |

`GET /admin/info` returns a platform card of five fields. `goos` and `goarch` come from
`runtime`. `platform` is the suffix of the release asset to download for this machine
(`linux-armv7`, `linux-mipsle-softfloat`). `init_system` is the host's init (`procd` / `systemd` /
`openrc` / `launchd` / `scm`, `""` — not recognized). `service` says whether this process runs
under it as a service.
From these fields the launcher sets the machine record's platform by itself, picks the
maintenance recipe and drops the manual choice.

## 1. The problem

The launcher builds the config and the maintenance recipes (download the core for the machine, restart the
service, read the log) from the machine record fields `goos/goarch` and from the init system that the
user picks in the window. The daemon does not report these values, and they diverge from the machine:

- `goos/goarch` are typed in by hand when a machine is added; the default is `linux/amd64`. For the owner
  the router record stayed `amd64` while the router is `aarch64`.
- `/admin/host` does not contain the init system; it gives `os_id` ("openwrt") and `arch`
  by uname ("aarch64"), but this is telemetry with a different cache, and `arch` needs a
  uname → GOARCH table on the client side (`aarch64`→`arm64`, `x86_64`→`amd64`, `armv7l`→`arm`,
  mips with softfloat is indistinguishable). A binary that is already running knows its platform
  exactly — `runtime.GOOS/GOARCH`.

Rejected:

- **Computing init from the paths in the passport** (`/etc/sing-box-lxd/state` + `/tmp/lxd.log` ⇒
  OpenWrt) — a heuristic over other people's defaults, on a custom layout it gives a wrong answer without an error.
- **Taking `os_id`/`arch` from `/admin/host`** — see above: a separate cache (refreshed on
  its own interval and not on every platform), a uname string instead of GOARCH, and init is still
  unknown.
- **One field `init_system` = "init if a service, otherwise `""`"** (the first edition of this
  spec). It mixes two questions — which init is on the host (a property of the machine, all recipes depend on it) and whether the process runs under it (a property of the process). The single field loses a
  common manual scenario: a daemon in a terminal on a systemd host would give `""`, and the launcher
  could not tell "init unknown" from "systemd is there, no service" — yet the recipe "install the
  service" is needed in this case. Besides, the only heuristic (`ppid == 1` on linux) would end up in the
  field from which the recipes are built.
- **Only `goos`/`goarch` for downloading.** The `lx-release.yml` matrix: `linux-armv7`,
  `linux-mipsle-softfloat`, `linux-mips-softfloat` — `GOARCH=arm`/`mips` do not name the asset,
  `GOARM`/`GOMIPS` are needed; the problem "softfloat is indistinguishable" that got the uname
  table rejected would return in a new form on the main fleet of OpenWrt routers.
- **Its own init detector for `/admin/info`, separate from `detectInit` of the `--service` recipe.**
  Two detectors with different answers on one host (`--service=install` prints one thing,
  the passport says another) leave the launcher no way to pick the right one. There is one detector.

## 2. Behavior

### 2.1 The `/admin/info` fields

| Key | Value |
|------|----------|
| `goos` | `runtime.GOOS` |
| `goarch` | `runtime.GOARCH` |
| `platform` | the release asset suffix of `lx-release.yml` for the binary's platform: `<goos>-<goarch>`; for `arm` — `<goos>-armv<GOARM>` (`linux-armv7`); for `mips`/`mipsle` (`mips64`/`mips64le`) — `-<GOMIPS>` (`-<GOMIPS64>`): `linux-mipsle-softfloat`; `windows/386` — `windows-386-legacy-windows-7` (the only 386 asset). The settings come from `debug.ReadBuildInfo().Settings`, they are always recorded in the binary, defaults included; the Legacy build of darwin/amd64 for macOS 10.13 gets its name at link time: `darwin-amd64-legacy-macos-10.13` ([SPEC 004](../004-BUILD_CI_RELEASE/SPEC.md)) |
| `init_system` | the **host** init: `procd` / `systemd` / `openrc` / `launchd` / `scm` / `""` |
| `service` | `true` — this process runs under `init_system` as a service |

The fields are always present (`""` / `false` mean "unknown", the key is still there). The rest of the
response and `/admin/host` do not change. The asset naming convention lives in
this repo next to the workflow and changes together with it — so it is implemented here once,
not as a table in every client.

### 2.2 Determining `init_system` and `service`

Computed once at daemon start (like `executable`; the ppid changes after re-parenting,
so a snapshot of "who started me" is needed), a pure function of the environment, no network or
expensive calls:

| Platform | `init_system` | `service` |
|---|---|---|
| windows | always `scm` | the SCM service context (the same sign as `serviceContext` of the self-check, [SPEC 103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.11) |
| darwin | always `launchd` | `ppid == 1` and `XPC_SERVICE_NAME != ""` (a LaunchAgent `install-user` is a service too: for an agent `XPC_SERVICE_NAME` is set) |
| linux | the shared host detector (below): `procd` / `systemd` / `openrc` / `""` | `init_system != ""` and `ppid == 1` |
| others | `""` | `false` |

**The linux detector** is one for the `--service` recipe (`detectInit`, `service_linux.go`) and for
the passport: first `/proc/1/comm` (the live pid 1 — `systemd` → `systemd`, `procd` → `procd`;
an OpenWrt userland under systemd is a systemd machine), file probes only when pid 1 says
nothing (a container with a hidden procfs, sysvinit `init` under openrc):
`/etc/openwrt_release` → `procd`; the directory `/run/systemd/system` (= `sd_booted()`) →
`systemd`; the directory `/run/openrc` → `openrc`; otherwise `""`. `/run` is tmpfs, a chroot cannot
fake it; `/sbin/openrc` is not a sign — installed ≠ running. For the recipe `openrc`
reads as "unknown init" (there is no recipe).

`service` on windows and darwin is exact (SCM and launchd mark their own processes), on
linux it is a heuristic: `ppid == 1` is where systemd, procd and openrc put services, but an orphaned
`nohup sing-box lxd &` lands there too. That is why it is a separate field: an error in it
does not spoil `init_system`, from which the recipes are built. A container without init — `""`/`false`;
a run by hand on a router — `procd`/`false`.

### 2.3 Documentation and changelog

- `docs-lx/lxd-daemon.md` and `.ru.md`: the `GET /admin/info` row in the API table — five fields added; in §6/§8 one phrase: the client learns the
  platform and init from the daemon, and does not need to keep a uname table.
- `docs-lx/lx-changelog.md`: an item in the section of the next release with a link to the SPEC.
- `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`: a line about 127.

### 2.4 What not to do

- Do not change `/admin/host` and its structures.
- Do not add flags and `daemon.json` keys — the field is informational.
- Do not touch upstream files; all code is lx files under `with_lxd`.

## 3. Acceptance criteria

- Table tests of the pure functions: `detectLinuxInit` (pid 1 takes precedence over file markers, probes
  as a fallback, openrc under sysvinit, a container with no signs → `""`); `detectInitSystem`
  (all rows of the §2.2 table: `service` separate from `init_system`, a run by hand on a
  procd/systemd host → init is named, `service=false`); `releasePlatform` (the asset names of the
  matrix, `GOARM` like `7,softfloat`, `windows/386`).
- The `/admin/info` tests (`admin_test.go`) check all five fields; without a card — `""`/`false`,
  the keys are present.
- The recipe tests `service_linux_test.go` are green on the shared detector; [057](../057-LXD_MTLS_SERVICE/SPEC.md)/[100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)/[103](../103-LXD_WINDOWS_SERVICE/SPEC.md) are green;
  `go vet` over the lx files is clean on darwin/linux/windows/others.
- A manual check by the owner after the tag: on a router `curl … /admin/info` →
  `"goos":"linux","goarch":"arm64","platform":"linux-arm64","init_system":"procd","service":true`;
  on a Mac with the service — `darwin`/`arm64`/`darwin-arm64`/`launchd`/`true`; when
  `sing-box lxd` is started by hand in a terminal — `init_system` is named, `service:false`.

## 4. The consumer (for reference, not part of the core scope)

The launcher (a follow-up to its SPEC 161): on every passport, if `goos/goarch` are non-empty and
differ from the machine record, the record is updated (with a log entry), the platform in the machine
row and in the Service window is taken from the passport; "Download core" downloads the asset by `platform`.
If `init_system` is non-empty, the selector in the Service window header is hidden and the recipes are built from
it; with `service:false` the recipes get a fitting step "install the service". If `init_system` is empty,
the selector stays. The minimum core version for this is the tag that will include 127.
