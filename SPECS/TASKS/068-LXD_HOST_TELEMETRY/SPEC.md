# SPEC: 068 — LXD_HOST_TELEMETRY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — telemetry of the **host** the daemon runs on: CPU, memory, temperature, disks, descriptors and network interfaces |
| Status | C (complete) — **DEVICE-VERIFIED**: the field run on a live OpenWrt router (MT7981) was confirmed by the owner 2026-08-13. Unit tests green under `-race` (including the Linux parsers on a fake `/proc`), live run on macOS |
| Branch | `lx` |
| Base | `b291fd5fc` |
| Related | [SPEC 065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md) (the observability plane — the same mux, the same pin, the same cache pattern; `/admin/memory` is about the **process**, this spec is about the **host**), [SPEC 066](../066-LXD_CLIENT_IDENTITY/SPEC.md) (the same technique of platform providers and "empty field = state"), [SPEC 067](../067-LXD_BUILD_TAG_SPLIT/SPEC.md) (the `with_lxd` tag), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** only the `lxd/` package — new files `hostinfo.go` (response shape,
cache, deltas), `hostinfo_linux.go`, `hostinfo_darwin.go`, `hostinfo_stub.go`
(platform readers), `hostinfo_net.go` and `hostinfo_exec.go` (shared by
`linux || darwin`: the interface "passport", running external processes, the list of
pseudo-filesystems) and routes in [lxd/admin.go](../../../lxd/admin.go). `runProvider`
moved from `clientinfo_linux.go` to `hostinfo_exec.go` — both platforms
needed it.
**The core is not edited.** No external dependencies are added: on darwin
interface counters are read through `golang.org/x/net/route`, which is already in
`go.mod` (pulled in transitively through `http2`, which the daemon uses anyway).

## Why

`/admin/memory` (SPEC 065) shows the memory of the **process**. When a router with
256 MB of RAM starts to slow down, this is not enough: it is unclear whether the hardware hit its limit, and
if so — on what. The operator goes over SSH and looks at `top`, `free`, `df` by hand —
that is, exactly what the observability plane was introduced to eliminate.

Three scenarios the knob covers:

- **"The router is slow"** — CPU at the ceiling, or memory is gone, or one core
  is busy with three free (on a four-core MT7981 the average hides this).
- **"Apply stopped working"** — the partition with the state-dir ran out of space.
  The symptom is not obvious: the core is alive, the config is not written.
- **"New connections do not open"** — the file descriptor limit was hit.
  The log has `too many open files` or nothing at all, with
  normal CPU and memory.

## Design

### Two knobs

```
GET /admin/host             hardware and OS: cpu, memory, thermal, disk, fd
GET /admin/host/interfaces  network interfaces with counters
```

They are separate because a router has a dozen interfaces and they update more often
than the hardware model. A single knob with `?include=` was rejected: a parameter that in
99% of cases is not specified is complexity with no use.

Both are on the same mux, behind the same mTLS pin as the whole observability plane
(SPEC 065), and **not** on the operator's loopback path: the point is for the
launcher to read them remotely. Both answer regardless of whether the core is up.

### Response shape: `/admin/host`

```json
{
  "model": "RouteRich AX3000",
  "os_family": "linux",
  "os_id": "openwrt",
  "os_id_like": ["lede", "openwrt"],
  "os": "RouteRich 24.10.5",
  "kernel": "5.15.167",
  "arch": "arm64",
  "uptime_seconds": 481203,

  "cpu": {
    "cores": 4,
    "usage_percent": 12.4,
    "per_core_percent": [8.1, 41.2, 5.0, 3.3],
    "interval_seconds": 47.2,
    "load_1": 0.42, "load_5": 0.38, "load_15": 0.31
  },

  "memory": {
    "total_bytes": 268435456,
    "available_bytes": 121634816,
    "free_bytes": 38273024,
    "buffers_bytes": 8192000,
    "cached_bytes": 75169792,
    "used_percent": 54.7,
    "swap_total_bytes": 0,
    "swap_free_bytes": 0
  },

  "thermal": {
    "zones": [
      {"name": "cpu-thermal",  "celsius": 62.3},
      {"name": "phy0-thermal", "celsius": 58.1}
    ],
    "max_celsius": 62.3
  },

  "disk": {
    "mounts": [
      {"path": "/overlay", "fstype": "f2fs", "total_bytes": 104857600,
       "available_bytes": 41943040, "used_percent": 60.0,
       "read_only": false, "holds_state_dir": true},
      {"path": "/tmp", "fstype": "tmpfs", "total_bytes": 134217728,
       "available_bytes": 121634816, "used_percent": 9.4, "read_only": false},
      {"path": "/", "fstype": "squashfs", "total_bytes": 8388608,
       "available_bytes": 0, "used_percent": 100.0, "read_only": true}
    ],
    "state_dir_path": "/etc/sing-box-lx/state",
    "max_used_percent": 60.0
  },

  "fd": {
    "open": 143, "limit": 8192,
    "system_open": 4128, "system_limit": 65536
  },

  "updated_unix": 1786620403
}
```

### Response shape: `/admin/host/interfaces`

```json
{
  "interfaces": [
    {
      "name": "br-lan", "up": true, "mac": "a4:b1:c2:d3:e4:f5",
      "addresses": ["192.168.20.1/24", "fd00::1/64"], "mtu": 1500,
      "rx_bytes": 48372615424, "tx_bytes": 61093847552,
      "rx_packets": 51203847, "tx_packets": 48372615,
      "rx_errors": 0, "tx_errors": 0, "rx_dropped": 12, "tx_dropped": 0,
      "rx_bytes_per_second": 184320.5, "tx_bytes_per_second": 912384.2
    },
    {
      "name": "wg0", "up": true, "mac": "",
      "addresses": ["10.7.0.2/32"], "mtu": 1420,
      "rx_bytes": 8372615424, "tx_bytes": 9093847552,
      "rx_packets": 8203847, "tx_packets": 7372615,
      "rx_errors": 0, "tx_errors": 0, "rx_dropped": 0, "tx_dropped": 3,
      "rx_bytes_per_second": 0.0, "tx_bytes_per_second": 0.0
    }
  ],
  "interval_seconds": 47.2,
  "updated_unix": 1786620403
}
```

**An array, not an object keyed by name** — order matters: the UI shows `wan` and
`br-lan` first, not alphabetically. **All interfaces are returned**, including `lo`
and down ones (the owner's decision): "wan went down" is exactly what the operator wants to see,
and filtering junk like `ifb0` is a task for the UI, which knows what it shows.

`mac: ""` on a tunnel interface and `addresses: []` on an AP interface in a bridge are
valid states, not errors (the same principle as in SPEC 066).

### Counters versus derived values: deltas and `interval_seconds`

`/proc/stat` and `/proc/net/dev` return **monotonic counters**, not percentages and
not rates. Percentages are computed as a delta between two samples, so the
daemon keeps the previous sample and returns `interval_seconds` next to the derived number —
the interval over which it was computed. Without it `12.4%` over
5 seconds and over an hour look the same, but mean different things.

**The first request after the daemon starts** returns `usage_percent: null`,
`per_core_percent: null`, `interval_seconds: 0` — there is nothing to compute from, and
substituting zero is not allowed: it reads as "idle".

Raw counters are returned **together with** the derived values, not instead of them: a counter
survives everything, a rate is convenient but lies across gaps. The client chooses.

### Cache

TTL **500 ms** (the owner's decision) — shorter than for the client directory (60 s), because
the data changes constantly; longer than for `/admin/memory` (200 ms), because
reading `/proc` is more expensive and polling is done for graphs. The same technique: `now()` as
a test seam, so that unit tests check the throttle and do not race with time.

A sample under the cache **updates the delta base**. A consequence worth
knowing: `interval_seconds` is the interval between the last two **actual**
samples, not between client requests.

500 ms was chosen so that the UI can poll at 2 Hz and get a fresh
snapshot every time. That is four passes over `/proc` per second instead of one every two
seconds — **measured on a live MT7981 with 2 Hz polling: it does not affect
CPU load at all**. As expected: reading `/proc` copies a couple of kilobytes from
kernel structures, with no disk operations; the most expensive is `readMounts` with `statfs`
per mount, but on a router with three or four partitions it is free too.

If one ever wants to lower the TTL even further — that is when to measure
again, and the first suspect will be the mount walk, not `/proc`.

What the TTL does **not** change: percentages and rates remain deltas between two
actual samples. A shorter window gives a **noisier** number, not a
more accurate one — a client that needs a smooth graph must average, not
poll more often.

### Platform readers

The same pattern as in SPEC 065/066: same-named package-private functions +
build tags, **no interface**.

```go
// hostinfo_linux.go   //go:build with_lxd && linux
// hostinfo_darwin.go  //go:build with_lxd && darwin
// hostinfo_stub.go    //go:build with_lxd && !linux && !darwin
func numCPU() int
func readStaticInfo() staticInfo                     // model, OS, kernel, arch
func readUptimeSeconds() int64
func readLoadAverage() (*float64, *float64, *float64)
func readCPUTicks() ([]cpuTicks, bool)               // [0] = aggregate, then cores
func readMemory() memoryInfo
func readThermal() *thermalInfo                      // nil = no sensors
func readMounts() []mountInfo
func markStateDirMount(mounts []mountInfo, stateDir string)
func readFD() fdInfo
func readInterfaces() []rawInterface
```

The readers return **raw data**, not a ready response: percentages and rates are
computed by the shared part, because they need the previous sample, and it lives in
the cache. `readCPUTicks` returns ticks (`(ticks, ok)`, where `ok=false` = the platform has
no source), `readInterfaces` returns counters; conversion into `cpuInfo` and
`interfaceInfo` does not concern the platform.

The three files share two common ones: `hostinfo.go` (shape, cache, deltas) and
`hostinfo_net.go` + `hostinfo_exec.go` under `linux || darwin` — the interface
"passport" through `net.Interfaces()`, running external processes and the list of
pseudo-filesystems are the same on both platforms, no reason to duplicate them.

Sources by platform:

| Data | Linux | macOS |
|---|---|---|
| CPU ticks | `/proc/stat` | ❌ (needs the Mach API) |
| load average | `/proc/loadavg` | `sysctl vm.loadavg` |
| memory | `/proc/meminfo` | `sysctl hw.memsize` + `vm_stat` |
| temperature | `/sys/class/thermal/*` | ❌ (needs SMC/IOKit → CGO) |
| disks | `/proc/self/mounts` + `statfs` | `getfsstat` |
| descriptors | `/proc/self/fd`, `/proc/sys/fs/file-nr` | `getrlimit`, `sysctl kern.num_files` |
| interfaces | `/proc/net/dev` | `x/net/route`, `NET_RT_IFLIST2` |
| model | `/proc/device-tree/model`, `/tmp/sysinfo/model` | `sysctl hw.model` |

**One response shape for all platforms; an unavailable field = `null`.** The client does not
parse `os` before reading — it just checks for `null`.

When the client needs to know the platform — for example, to tell "there are no
thermal sensors here" from "the sensor is silent" — there are **three machine-readable fields** for that, and
they answer different questions:

| Field | Level | Question |
|---|---|---|
| `os_family` | kernel, syscalls | "is there a `/proc` here" |
| `os_id` | distribution | "is there a `ubus` here" |
| `os_id_like` | compatibility | "is this a fork of something familiar?" |

The `os` string is human-readable, its format is set by the distribution, and the client
must not parse it.

`os_id` and `os_id_like` are taken from `ID` and `ID_LIKE` in `/etc/os-release`.
**That is exactly why `os-release` is read first and `openwrt_release` only as a
fallback**: the standard file has machine-readable keys that the second
lacks entirely, and its `PRETTY_NAME` is cleaner. On the owner's router this is clearly visible:

```
/etc/os-release:      NAME="RouteRich"  ID="openwrt"  ID_LIKE="lede openwrt"
                      PRETTY_NAME="RouteRich 24.10.5"
/etc/openwrt_release: DISTRIB_DESCRIPTION='RouteRich 24.10.5 r29087-… RR-3.9.0'
```

The fork calls itself `RouteRich`, but `ID` says `openwrt` — that is, a
client matching the human string would not recognize the platform, but by
`os_id` it does. `ID_LIKE` is needed for forks that set their own `ID`
(for example `immortalwrt`) and name the base only there; it is returned as an array, because
in the standard it is a space-separated list, and there is no reason to make every client split the string.

Outside Linux there is no `/etc/os-release`, so `os_id` is a constant (`macos`,
`windows`): the field is filled wherever the platform is known at all, and the client needs
no separate branch. `os_id_like` is then an empty array, **not** `null`. This is a direct consequence of
the owner's decision "take what we can, do not return what we cannot".

There is **no** separate `unsupported` list (my recommendation, accepted by
default): the UI draws a dash the same way for "the platform cannot" and for
"the sensor is silent", and telling them apart is needed once — when debugging, where knowing the platform
from the `os` field is enough.

### macOS: interface counters are 32-bit

Checked on a live machine: `NET_RT_IFLIST2` returns `if_data64`, where **packets and
errors are 64-bit and exact** (checked against `netstat -ib` down to the unit), but **byte
counters are in fact 32-bit** — they overflow every 4 GB. This is kernel behavior,
not a parsing defect: the values match `netstat` modulo 2³².

The decision (my recommendation, accepted by default): **the daemon extends byte
counters to 64 bits**, accumulating deltas with overflow accounting. The state for this
already exists — the previous sample is stored for rates, one field per
interface is added.

Limits:

- the counter starts from zero when the daemon restarts (it is "its own", not the system's);
- if more than 4 GB of traffic passed between samples, the overflow is invisible and the
  delta is lost — at a TTL of 500 ms this is ~69 Gbit/s, out of reach of the stand;
- on Linux the extension is not needed and not applied — `/proc/net/dev`
  is 64-bit.

Alternatives rejected: returning the truncated value → the graph drops to
zero every 4 GB (on Wi-Fi that is hours); returning `null` → macOS loses what
comes almost for free.

### Summary fields

`max_celsius` and `max_used_percent` are next to the arrays, so that the UI shows
one number and expands on click, and each client does not write its own `max()`.

**`max_used_percent` is computed only over writable filesystems** (my recommendation,
accepted by default). On OpenWrt the `squashfs` root is read-only and always 100%:
without the filter the summary is always red, and an indicator that is always red is
an indicator people stop looking at. The `read_only` flag stays in
every entry, so the full picture is visible.

### state-dir among the mounts

The partition holding the state-dir is marked `holds_state_dir: true`, and the
path itself is returned in a separate field `state_dir_path`. **No duplicate entry
is created** — it is one filesystem, and a second entry would break both the sum of `total_bytes`
and the summary.

It is found by comparing the **device id** from `statfs` of the state-dir with the mounts, **not by
path prefix**: on OpenWrt `/etc` is a symlink into the overlay, and `/etc/sing-box-lx/state`
does not start with `/overlay`, although it physically lies there.

Edge case: if there is no match (bind mount, exotic filesystem, a race while reading),
`holds_state_dir` does not appear on any entry, and `state_dir_path`
remains the only pointer. That is better than inventing an entry.

### What turned out during implementation

Four things that were not in the original design and were found only on a
live run — recorded so that the next reader does not "fix" them back.

**`struct loadavg` on darwin is 24 bytes, not 32.** Three `fixpt_t` (4 bytes each)
plus padding to the alignment of `long`, which lies at offset **16**.
The first implementation read the scale from 24 and silently returned `null` in all three
fields. The offsets were checked with an `offsetof` probe against the SDK headers of this machine.

**`/dev/fd` on darwin cannot be read with `os.ReadDir`.** It needs
`os.Open` + `Readdirnames`; `ReadDir` returned an empty result, and `fd.open`
was `null` with a live source. Opening the directory itself takes a descriptor —
it is subtracted.

**Pseudo-filesystems must be filtered on macOS too.** `devfs` got into `mounts[]` with
`used_percent: 100` and dragged `max_used_percent` with it. The list of pseudo-filesystems
moved to the shared file and was extended with darwin names (`devfs`, `ctlfs`,
`fdesc`).

**`syscall.Utsname` has different signedness on ARM.** `Release` is `[]int8` on
arm64 and amd64, but `[]uint8` on 32-bit arm. A helper with a signature for one of the
types compiles on some Linux targets and fails on the rest: the `linux-armv7` release
build went down exactly on this, having passed on arm64. The helper
was made generic, `[T ~int8 | ~uint8]`. The general lesson: the field types of `syscall` structs
depend on the architecture, and a single cross-build for arm64 is not enough —
the whole release matrix must be checked.

**`runProvider` moved from `clientinfo_linux.go` to the shared
`hostinfo_exec.go`.** The darwin memory reader (`vm_stat`) needed it,
and there must not be a second copy — the discipline of running external processes (LookPath,
timeout, "no binary = state, not an error") is the same for all providers.

## Out of scope

- **History and graphs.** Storing time series on a router with 256 MB and a flash drive
  is a separate task with its own storage device and rotation. The knob returns
  "now", the client accumulates history.
- **Thresholds and alerts** ("temperature above 80 — warn"). This is policy,
  its place is in the UI, not the daemon.
- **Per-process telemetry of the host** (who eats CPU). This is `top` over the network — a different
  scale of task and a different privacy.
- **Windows** — a stub, all fields `null`. The daemon is incomplete there anyway: no service,
  no log rotation (SPEC 067 — the Win7 build is built without `with_lxd` at all).
- **Control** (reset counters, bring an interface up). The knob only reads.
- **A bridge to the Clash API / Prometheus.** The format is our JSON; exporters, if
  needed, live on the client side.

## Acceptance

- [x] `GET /admin/host` on a live OpenWrt returns non-empty `cpu`, `memory`,
  `disk`, `fd`; `model` matches `cat /tmp/sysinfo/model`, `uptime_seconds`
  matches the first number of `/proc/uptime`.
- [x] `per_core_percent` has length exactly `cores`; with load on one core
  (`while :; do :; done`) the array shows one high value, not a flat
  average.
- [x] The first request after the daemon starts: `usage_percent: null`,
  `per_core_percent: null`, `interval_seconds: 0`. The second (after the TTL) — numbers.
- [x] `memory.used_percent` is computed from `available_bytes`; with a full
  page cache the percentage does **not** jump to 100 (checked on a fake
  `/proc/meminfo` with a large `Cached`).
- [x] `thermal.zones` matches `for z in /sys/class/thermal/thermal_zone*/;
  do cat $z/type $z/temp; done`; `max_celsius` = the maximum over the array.
  No thermal zones → `thermal: null` (not an empty array).
- [x] `disk.mounts` contains no pseudo-filesystems (`proc`, `sysfs`, `cgroup`,
  `devtmpfs`, `debugfs`); `holds_state_dir: true` is on exactly one entry
  and matches the partition from `df <state-dir>`.
- [x] `max_used_percent` ignores read-only filesystems: on OpenWrt with `squashfs` in
  the root (100%) the summary shows the maximum over writable ones, and the `read_only` flag
  of the root is set.
- [x] `fd.open` grows when connections are opened and comes back down;
  `fd.limit` matches the process's `ulimit -n`.
- [x] `GET /admin/host/interfaces` lists **all** interfaces, including
  `lo` and down ones; the counters match `/proc/net/dev`.
- [x] Rates: under known load `rx_bytes_per_second` is non-zero and
  plausible; on an idle interface — zero, not garbage.
- [x] macOS: the response arrives with `memory`, `disk`, `fd`,
  `load_*`, `uptime_seconds`, `model` filled; `thermal: null`, `usage_percent: null`,
  `per_core_percent: null` — and this is **not** a 500 and not an empty response.
- [x] macOS: `/admin/host/interfaces` returns packets and errors matching
  `netstat -ib`; byte counters are extended — after pushing >4 GB the value
  keeps growing and does not reset to zero.
- [x] Cache: two requests within the TTL do not re-read `/proc` (checked through a
  test seam, not by time).
- [x] The routes are behind the mTLS pin (without a certificate → 401) and **not** on the operator's
  loopback path.
- [x] The core is not up (`idle`/`fatal`) → both knobs keep answering.
- [x] The build without the `with_lxd` tag and on a platform with no implementation (stub) does not
  break; `gofmt` clean; `go vet` clean; unit tests green under `-race`.
