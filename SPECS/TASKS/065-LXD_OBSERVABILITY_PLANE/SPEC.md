# SPEC: 065 — LXD_OBSERVABILITY_PLANE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the third payload of the admin plane: diagnostics of the daemon itself (log, metrics, profiles) |
| Status | C (complete) — in the tree, unit tests green (`go test -tags with_lxd ./lxd/ ./daemon/`), the binary built with `make -f Makefile.lx lx-build`, live run on macOS done: all nine routes, `go tool pprof` opens both the heap and the CPU profile with symbolization |
| Branch | `lx` |
| Base | `0fca919b5` |
| Related | [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.md) (admin plane), [SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md) (mTLS pin), [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md) (route registration pattern), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** the `lxd/` package — new files `debugplane.go` (metrics + pprof),
`logtail.go` (log tail) + routes in [lxd/admin.go](../../../lxd/admin.go).
Reads `logRotator.path` from [lxd/logrotate.go](../../../lxd/logrotate.go) and
`trafficManager`/`startedAt` through `controller.service`. Upstream files are
not touched.

## Why

The daemon exists so that management stays alive when the data plane is down. But
today, when **the daemon itself** is down (leaking memory, stuck in a deadlock, eating CPU),
there is nothing to diagnose it with from outside.

**The daemon log is unreachable over the network.** `SubscribeLog` over gRPC returns the logs of **the core** —
what passed through the instance's `PlatformLogWriter`
([daemon/instance.go:128](../../../daemon/instance.go)). But `log.Info("lxd: …")`,
bootstrap errors and panics go to the global logger, that is, into `lxd.log` through
dup2 of stdout/stderr. They cannot be fetched over the network: `GET /admin/info` returns only
`log_path` ([lxd/admin.go:320](../../../lxd/admin.go)) — a path to a file on the
remote host, useless for the launcher. In the worst scenario — no core,
`SubscribeLog` empty, the cause in `lxd.log` — there is no channel.

**Profiling is possible only through a hole.** The only way today is to write
`experimental.debug.listen` into the core config and raise a **second port with no authentication
at all** ([debug_http.go](../../../debug_http.go)). On a server facing the
network this is unacceptable.

**Traffic and connections are not visible without gRPC.** The numbers exist in `readStatus()`
([daemon/started_service.go:473](../../../daemon/started_service.go)), but only
through a gRPC stream. A client that needs a one-off snapshot has to
subscribe to the stream.

## Design

Everything lives on the **existing mTLS port**, in the main `mux`
([lxd/admin.go:27](../../../lxd/admin.go)) — next to `/admin/resources`, under the
same client certificate pin. There is no separate debug listener by construction:
the knobs are needed precisely **remotely** (the launcher takes a profile from the server),
and a second unprotected port is exactly the hole this feature closes.

Client certificate = full access to profiles. A deliberate trade-off: the same cert
already allows `POST /admin/apply` with an arbitrary config, that is, running code
in the daemon's context. A profile is strictly a smaller privilege.

All knobs profile **the whole daemon process**. They cannot separate "core memory" from
"daemon memory" — the core lives inside the same process, and Go has no
per-subsystem accounting.

### Endpoints

| Endpoint | Semantics |
|---|---|
| `GET /admin/memory` | process memory snapshot: heap, goroutines, RSS |
| `GET /admin/stats` | **core** uptime, total traffic, active connections |
| `GET /admin/logs?tail=N` | tail of `lxd.log` (the daemon log) |
| `GET /admin/pprof` | list of profiles with counters and status |
| `GET /admin/pprof/{name}` | snapshot: `heap`\|`allocs`\|`goroutine`\|`threadcreate`\|`block`\|`mutex` |
| `GET /admin/pprof/profile?seconds=N` | CPU profile, holds the connection for N seconds |
| `GET /admin/pprof/trace?seconds=N` | runtime trace, holds the connection for N seconds |
| `POST /admin/pprof/block?rate=N` | enable/disable block profiling (0 = off) |
| `POST /admin/pprof/mutex?fraction=N` | enable/disable mutex profiling (0 = off) |

### `GET /admin/memory`

A cheap snapshot suitable for periodic polling — a graph in the launcher, leak
detection, an answer to "why did the daemon eat 800 MB".

```json
{
  "heap_inuse_bytes": 41943040,
  "heap_idle_bytes": 12582912,
  "stack_inuse_bytes": 2359296,
  "sys_bytes": 98566144,
  "inuse_bytes": 54525952,
  "goroutines": 412,
  "num_gc": 1843,
  "gc_pause_total_ns": 284917653,
  "rss_current_bytes": 73400320,
  "rss_peak_bytes": 91226112
}
```

**Numbers are in bytes, not formatted strings.** The divergence from
[debug_http.go:36](../../../debug_http.go), where `byteformats.FormatMemoryBytes`
gives `"40.0 MiB"`, is intentional: that knob is for an operator in a browser, here
the consumer is a program building a graph. Parsing `"40.0 MiB"` back is pointless
work plus a loss of precision.

**The unit is in the field name.** Since the numbers are raw, the `_bytes` suffix removes the question
"bytes or megabytes" on the spot, without reading the docs; fields without a suffix (`goroutines`,
`num_gc`) have no unit, and `gc_pause_total_ns` carries its own. The same principle as
`_seconds`/`_ns` in the other responses of the admin plane.

Sources: `runtime.MemStats` (heap/stack/sys/gc), `runtime.NumGoroutine()`,
`memory.Inuse()` from `sing/common/memory` (the same formula
`Stack+Heap+Idle-Released` as the libbox OOM killer).

**The RSS pitfall — two different numbers.** `rusageMaxRSS()`
([debug_unix.go:10](../../../debug_unix.go)) returns `ru_maxrss` — **the peak over the
process lifetime**, monotonically non-decreasing. Today this field is called `"rss"`, and
a reader almost certainly understands it wrongly. It is useless for a graph: a leak
is visually indistinguishable from a one-off spike. So we return both, under exact
names:

- `rss_peak_bytes` — `Getrusage(RUSAGE_SELF).Maxrss`, as now;
- `rss_current_bytes` — the **current** RSS: on linux `/proc/self/statm`, the second field ×
  `os.Getpagesize()` (a plain file read, no cgo). On darwin an exact
  `task_info` needs cgo, and `lxd` is pure Go for now — we return `-1`
  (not supported); servers are Linux anyway, darwin is our dev host. Windows is
  `-1`, like the whole rest of the lxd stub.

**Throttling.** `runtime.ReadMemStats` does a stop-the-world (tens of microseconds
on a healthy process, but not free), `NumGoroutine` takes the scheduler lock.
The result is cached for 200 ms — the same order as
`minSubscribeInterval`
([daemon/started_service.go:431](../../../daemon/started_service.go)), where we already
caught a client burning a CPU core with a bad interval (nanoseconds vs
milliseconds, fix `fca1d367e`). Protection against a repeat of the same class of bug,
invisible to the client.

### `GET /admin/stats`

```json
{
  "core_uptime_seconds": 3612,
  "uplink_total": 184320917,
  "downlink_total": 2947183640,
  "connections": 47
}
```

The sources are the same as in `readStatus()`
([daemon/started_service.go:473](../../../daemon/started_service.go)):
`trafficManager.Total()`, `trafficManager.ConnectionsLen()`,
`StartedService.startedAt`.

**The uptime here is the core's, not the daemon's.** The daemon uptime is already returned by
`GET /admin/info` (`uptime_seconds`).

**When there is no core — all fields are `null`, the response is 200.** The knob is about the daemon and must
work always: in `idle` and in `fatal` it is itself the source of the answer "there is
no core". A 503 for the whole knob would make it useless exactly when the client wants to
understand the state.

We **do not return** the rate — only accumulated totals. The client computes the rate
itself from two polls if it needs it; keeping a rate counter in the daemon for
that is pointless.

### `GET /admin/logs?tail=N`

A snapshot of the tail of the `lxd.log` file — what `SubscribeLog` does not have. Works always,
even when there is no core at all; a win7 client fetches it with plain stdlib HTTP (grpc-go is
unavailable there — see [launcher constraints](../../../SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md)).

- `tail=N` — the last N lines, default 200, ceiling 5000.
- The path is taken from the same `DefaultLogPath(stateDir)` that
  `/admin/info.log_path` returns; the client does not build the path.
- No file (log goes to a terminal, dev mode) → 404 with a clear text, not 500.
- The rotated `lxd.log.1` is read on when the current one has fewer than N lines.
- `Content-Type: text/plain`.

A live `tail -f` over REST (SSE/chunked) is **out of scope**: a one-off snapshot plus
the live gRPC `SubscribeLog` cover the scenarios, and streaming needs its own
timeout discipline on a server with `IdleTimeout: 120s`.

### `GET /admin/pprof/*`

The semantics of the routes are set by one distinction: Go profiles fall into two
classes.

**Snapshots** — `heap`, `allocs`, `goroutine`, `threadcreate`. The runtime keeps them
continuously from the very start of the process, with no enabling (heap sampling is
`MemProfileRate`, one sample per 512 KB, always on). `GET` **starts nothing**,
it serializes what has been accumulated and returns it within milliseconds. A profile taken after an hour
of running covers that whole hour.

**Recordings over an interval** — `profile` (CPU) and `trace`. Here `GET` really
starts a recording, holds the connection for `seconds` seconds, then returns. Data from before
the moment of the request is not covered at all.

**A special case** — `block` and `mutex`: built like snapshots, but they accumulate only when
a rate is enabled, and by default it is zero (checked on this binary:
`pprof.Profiles()` → `block count=0`, `mutex count=0`). Unlike
heap sampling, which is built into the allocator almost for free, lock accounting
takes a timestamp on every operation with a synchronization primitive — noticeable on the hot
path.

Hence there is no background tax from the knobs themselves: `heap`/`goroutine` read what the
runtime writes anyway, and the expensive `block`/`mutex` are off until they are explicitly
enabled.

**A whitelist of names, not `pprof.Index`.** The standard `net/http/pprof` returns
an HTML page and serves `/debug/pprof/*` reflectively
([debug_http.go:54](../../../debug_http.go)). We need an API for a program:
an unknown name → `404 {"error": "no such profile"}`, not an index page.

**`/symbol` and `/cmdline` are not carried over.** `cmdline` exposes the full command line
of the daemon, `symbol` is an address resolver; neither is needed for `go tool pprof` over
a downloaded file (symbolization happens on the developer's machine, where the
binary with DWARF lies) and both are extra surface.

**Format.** The raw output of `p.WriteTo(writer, 0)` — gzipped protobuf, exactly
what `go tool pprof` consumes:

```
Content-Type: application/octet-stream
Content-Disposition: attachment; filename="heap-20260813T141530Z.pb.gz"
X-Content-Type-Options: nosniff
```

`debug=1` → human-readable text (`text/plain`); `debug=2` for `goroutine` →
a full stack dump, the same one printed on panic. The latter is the most
useful knob for "the daemon hung".

**CPU profile: three limits.**

1. **A ceiling on `seconds`** — default 30, maximum 120, more → 400. The reason is not
   CPU (sampling costs a few percent), but holding the connection: the lxd
   HTTP server has `IdleTimeout: 120s`
   ([lxd/daemon.go:64](../../../lxd/daemon.go)), and a longer profile would run into
   the infrastructure's own timeout. The ceiling makes the refusal clear instead of a
   mysterious disconnect.
2. **Mutual exclusion** — `runtime.StartCPUProfile` returns an error if a recording
   is already running. A second parallel request → `409` with the text "CPU profile
   already running". Implemented with `atomic.Bool`, not a mutex: waiting 30 seconds in
   a queue is worse than getting a clear refusal at once. The same for `trace`.
3. **Do not set `WriteTimeout`.** Right now the `http.Server`
   ([lxd/daemon.go:141](../../../lxd/daemon.go)) does not set it, so there is
   no problem — but this must be recorded in a code comment: the first added
   `WriteTimeout` would silently cut long profiles. A lesson from
   [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) — deadlines in
   this code behave differently from what they seem to.

**Enabling block/mutex.** Two different calls with different semantics:
`runtime.SetBlockProfileRate(rate)` — rate in **nanoseconds** (sample a block
of this average duration; `10000` ≈ a working choice, `1` = every
event, very expensive); `runtime.SetMutexProfileFraction(n)` — record `1/n`
of contention events. `0` turns both off; for mutex `0` does **not reset** what
has already been accumulated.

`POST` only — this changes the process state. The state **does not survive a
daemon restart**: no write to `daemon.json`; enable → work → take the profile →
disable.

**`GET /admin/pprof` — a list with status**, so the client does not guess why it is empty:

```json
{
  "profiles": [
    {"name": "heap",         "count": 4821, "enabled": true},
    {"name": "allocs",       "count": 4821, "enabled": true},
    {"name": "goroutine",    "count": 412,  "enabled": true},
    {"name": "threadcreate", "count": 12,   "enabled": true},
    {"name": "block", "count": 0, "enabled": false, "hint": "POST /admin/pprof/block?rate=10000"},
    {"name": "mutex", "count": 0, "enabled": false, "hint": "POST /admin/pprof/mutex?fraction=100"}
  ],
  "cpu_profile_running": false
}
```

`enabled: false` — a direct answer to "why is it empty" without going to the documentation;
`cpu_profile_running` saves an attempt that would get a 409.

### Client cycle

```
"daemon eats CPU"      → GET  /admin/pprof/profile?seconds=30
"daemon hung"          → GET  /admin/pprof/goroutine?debug=2
"memory grows"         → GET  /admin/memory  (graph)
                       → GET  /admin/pprof/heap  (twice, compare)
"suspected lock"       → POST /admin/pprof/mutex?fraction=100
                         … under load …
                       → GET  /admin/pprof/mutex
                       → POST /admin/pprof/mutex?fraction=0
"what happened"        → GET  /admin/logs?tail=500
```

## Out of scope

- **A separate `debug` flag in daemon.json.** Discussed (profiles reveal function names
  and stacks), rejected by the owner: the knobs are behind the mTLS pin, and the same cert already
  gives `apply` of an arbitrary config — that is, more.
- **Live log streaming over REST** (SSE/chunked) — a snapshot + gRPC `SubscribeLog`
  cover the scenarios.
- **Merging the daemon log into `SubscribeLog`** — discussed as a way to give a single
  live feed (daemon + core); a separate task, needs a hook in `log.Factory`.
- **Traffic rate** — the client computes it from two polls.
- **`connections_out`** (`connectionManager.Count()`), breakdown of connections by
  outbound, urltest latencies — available for free, but not requested.
- **`/symbol`, `/cmdline`** — see Design.
- **Splitting memory into "core vs daemon"** — impossible, one process.
- `/admin/memory` **does not replace** the libbox OOM reports
  ([experimental/libbox/report.go](../../../experimental/libbox/report.go)): there the
  snapshot is taken automatically at the moment when polling from outside is already too late.
  Different mechanisms, both are needed.

## Acceptance

- [x] `GET /admin/memory` → 200 with numbers in bytes; a repeated request within
  200 ms returns the cache (does not call `ReadMemStats` again).
  (`TestMemoryEndpointReportsRawBytes`, `TestMemoryCacheThrottles`,
  `TestMemoryCacheNilSafe`; live — all ten fields on a running daemon)
- [x] `rss_current_bytes` on linux is read from `/proc/self/statm`; on
  darwin/windows = `-1`; both numbers describe one process.
  (`TestMemoryRSSFieldsHonest`; **live on macOS**: `rss_current_bytes: -1`,
  `rss_peak_bytes: 30511104` — the per-platform divergence is confirmed)
  ⚠️ The invariant "peak ≥ current" **is wrong**: the numbers come from different sources
  non-atomically (`ru_maxrss` is updated lazily, `/proc/self/statm` is instant), and
  on a growing process current overtakes peak by a few pages. The first
  version of the test asserted it and failed in CI on linux (`peak 121065472 <
  current 121446400`); on macOS it was not caught, because there current = `-1`.
- [x] `GET /admin/stats` with a live core → traffic non-zero after a run;
  `core_uptime_seconds` grows. (`TestStatsWithLiveCore`; **live**: after
  a request through the mixed inbound `uplink_total: 74`, `downlink_total: 874`)
- [x] `GET /admin/stats` without a core → **200**, all fields `null` (not 503, not 500).
  (`TestStatsWithoutCoreIsNullNot503`, `TestStatsWithPlainReloaderReportsNoCore`;
  **live**: after `POST /admin/stop` all four fields are `null`, `/admin/memory`
  keeps answering)
- [x] `GET /admin/logs?tail=N` returns the last N lines; `tail` is clamped;
  no file → 404, not 500; when the current log is short it reads on into `lxd.log.1`.
  (`TestLogTailReturnsLastLines`, `TestLogTailReadsRotatedGeneration`,
  `TestLogEndpointMissingFileIs404`, `TestLogTailClamp`; **live** under nohup
  the daemon lines `lxd: core started from seed` are visible, which are not in the gRPC stream)
- [x] `GET /admin/pprof` lists 6 profiles; `block`/`mutex` have
  `enabled:false` before enabling and `true` after `POST`.
  (`TestProfileListReportsEnabledState`, `TestBlockAndMutexToggle`; **live**:
  `block` after `rate=1000` reached `count=15` with zero before enabling)
- [x] `GET /admin/pprof/heap` returns a valid pb.gz — **live**: `go tool pprof
  -top` opened the file with symbolization (`runtime.allocm`, `observable.NewSubscriber`).
  (`TestProfileSnapshotServesGzip` — checks the gzip magic and headers)
- [x] `GET /admin/pprof/goroutine?debug=2` returns `text/plain` with stacks.
  (`TestProfileGoroutineDebugIsText`; live — a dump with function names)
- [x] `GET /admin/pprof/nosuch` → 404 JSON, **not** the pprof index page;
  `cmdline`/`symbol` are 404 too. (`TestProfileUnknownNameIs404JSON`,
  `TestProfileNotWhitelistedIsRejected`; confirmed live)
- [x] `GET /admin/pprof/profile?seconds=N` returns a profile; `seconds=999` → 400;
  two parallel requests → the second gets 409. (`TestCPUProfileSecondsBounds`,
  `TestCPUProfileConcurrentIs409`; **live**: a recording of 3.05 s, a parallel
  request 409, `cpu_profile_running:true` during the recording)
- [x] `POST /admin/pprof/block?rate=…` enables, `rate=0` disables; garbage → 400.
  (`TestBlockAndMutexToggle`, `TestBlockRateRejectsGarbage`)
- [x] All routes require a trusted client cert (without it → 401) and are **not**
  on the operator's loopback-only path — a trusted client reaches them from a
  non-loopback address. (`TestObservabilityRoutesArePinned`,
  `TestObservabilityRoutesReachableRemotely`)
- [x] Unit tests green: `go test -tags with_lxd ./lxd/ ./daemon/`; the build
  without the tag (`go build ./lxd/`) does not break; `gofmt` clean.
- [x] Build `make -f Makefile.lx lx-build`; live run on macOS done.
- [x] A field check under a real service (`--service=install`) with log
  rotation and an mTLS client — not done; the service has been in the field with `v1.14.0-lx.25-rc.9` without complaints, removed by the owner 2026-09-24
