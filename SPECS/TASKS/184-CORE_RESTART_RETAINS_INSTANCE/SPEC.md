# SPEC: 184 — CORE_RESTART_RETAINS_INSTANCE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: every core start in the same process keeps the previous instance alive |
| Status | I (implemented) — red/green tests and a host stand with the emulator's profile; the emulator check is pending, see [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md). Released in `v1.14.9-lx.55` (2026-12-12). Parts 1–2 (contract items 1–2) **removed 2026-12-14** ([`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98)): upstream no longer puts the instance logger into the std logger, see "Closed upstream"; part 3 (items 3–4) is held |
| Source | emulator run of LxBox 2.26.3 on 2026-12-11: 9–10 MB of live heap per core start that never comes back; the owner's go-ahead on 2026-12-11 |

## Contents

- [Problem](#problem)
- [How the instance stayed in memory](#how-the-instance-stayed-in-memory)
- [Contract](#contract)
- [Scope](#scope)
- [Implementation](#implementation)
- [Removal condition](#removal-condition)
- [Acceptance](#acceptance)
- [Not checked](#not-checked)
- [Closed upstream](#closed-upstream)
- [Line 1.15: sing-ffi](#line-115-sing-ffi)

## Problem

On Android the core lives in the VPN process of the app. Every time the core
starts again in that process, the previous instance — its router, outbounds,
parsed config, rule sets — stays in memory. Nothing frees it: not a forced
garbage collection, not five minutes of waiting.

With a profile of about 1000 nodes that is 9–10 MB per start. In the
emulator run the live heap under `StartedService.newInstance` grew from 11.8
to 59.3 MB over six starts in one process; on a phone with a tight memory
limit the system kills the VPN process.

It grows only while the process lives. A release build of LxBox ends the VPN
process after Stop when nothing holds it, so a plain Stop and a later Start
cost nothing. It grows when the core starts again without a new process:

- the latency check of nodes while the VPN is off (a command server per run,
  often many runs in a row while the window is open);
- Stop and Start in quick succession, an automatic restart by the watchdog
  after the core died or another VPN took over;
- the start guard that disables failing nodes and starts again.

## How the instance stayed in memory

Points 1–2 describe upstream before the sync of 2026-12-13: since then the instance no longer sets the std logger, see "Closed upstream". Points 3–7 are still upstream code and behave the same on `lx` and on pure `upstream/stable`; on the 1.15 line points 5–6 are gone, see "Line 1.15: sing-ffi".

1. `daemon/instance.go`: a new instance makes its logger the process-wide
   std logger (`log.SetStdLogger`). Closing the instance never puts the old
   one back. The logger reaches the whole instance through the context of its
   factory, so after Stop the closed instance stays reachable from a global.
2. `experimental/libbox/oom_report.go` and `power_report.go`: a new command
   server gives its OOM and power report recorders `log.StdLogger()` — at that
   moment the logger of the previous instance. The recorders live as long as
   the server.
3. The context of an instance grows from the context of its command server,
   where the server's platform wrapper and recorders are registered.

Together this is a chain through every start of the process:
std logger → instance N → server N → its recorder → instance N−1 →
server N−1 → … Each new command server adds one link. Reloading the config
in the same server adds none, but one stopped instance always stays behind
the std logger.

Three more places hand objects of the instance to the platform side. Through
gomobile such an object stays in the Go ref table until the platform's own GC
collects its proxy, and the VPN process allocates almost nothing on the Java
heap:

4. `experimental/libbox/monitor.go`: the default interface monitor itself is
   the listener the platform keeps; it holds the callbacks and the logger of
   the instance.
5. `experimental/libbox/service.go`: `OpenTun` gets `*tun.Options` with the
   instance's interface monitor, interface finder and logger.
6. `experimental/libbox/dns.go`: every query to a `local` DNS server hands the
   platform an `ExchangeContext` that holds the query context, which carries
   the instance's service registry.
7. `experimental/libbox/command_server.go`: the server's platform wrapper
   keeps the network manager of the last instance (router, managers, context)
   for the life of the server.

On the emulator the heap dump after a forced full Java GC showed the chain of
1–3: Java held 35 Go objects and none of the old libbox proxies, while Go
still held one `BoxVpnService` and one `BoxService` per core start. Points 4–7
are the same class of defect seen from the platform side; the host stand
reproduces them with a platform stub that keeps what it was given.

## Contract

1. A closed instance is not reachable from the std logger: since upstream
   `402569b6f` the instance does not set it at all (until 2026-12-14 our
   `Instance.Close` put the replaced logger back).
2. The report recorders of a command server keep `log.StdLogger()` taken when
   the server is created (upstream code again); since that is no longer the
   logger of an instance, they reach no instance.
3. The platform gets objects that do not reach the instance:
   - the interface listener is a proxy; the monitor's `Close` detaches it, and
     a late platform callback is a no-op;
   - `OpenTun` gets a copy of the tun options without interface monitor,
     interface finder and logger;
   - `ExchangeContext` carries only the cancellation of the query context; its
     context ends when the exchange returns.
4. `CommandServer.CloseService` drops the wrapper's network manager after the
   instance is closed, unless a newer instance has set its own. A network
   change still running at that moment finishes with its own reference to the
   manager or ends quietly; the close does not wait for it.

On the 1.15 line items 3–4 hold for the listener and the network manager
only, see "Line 1.15: sing-ffi".

What does not change:

- the API seen from Java and Swift (gomobile on 1.14, sing-ffi on 1.15): no type, method or field is
  added or removed; `TunOptions` getters return the same values;
- logging: the recorders and the std logger write where they wrote, while an
  instance runs;
- a platform DNS query is still cancelled on the platform when the query
  context ends; in addition the platform's `onCancel` callback now also runs
  right after a finished exchange (the query is done by then).

No config keys, build tags or dependencies.

## Scope

Every embedding through libbox: the Android AAR and the Apple framework.
`sing-box run` and `lxd` start the core once per process and are not
affected by the chain; the std-logger fix applies to them too and is
harmless.

Not covered here: the netstack that `openconnect` and `openvpn` create in
their constructor and close only in `Start`, so a config check keeps its
instance (about 5 MB per check). Upstream fixed it on 1.15 by moving the
creation to `Start` (`b7cb50b00`); on 1.14 it is a separate decision of the
owner.

## Implementation

- Parts 1–2 (removed 2026-12-14): `daemon/instance_stdlogger_lx.go` with
  `stdLoggerSwapLx`, its lines in `daemon/instance.go`, the forwarding std
  logger and its lines in `oom_report.go` and `power_report.go`.
- `experimental/libbox/platform_retain_lx.go`: the listener proxy, the tun
  options copy, the detached exchange context, the release of the network
  manager, with the reasons in comments.
- `// lx:` lines in `experimental/libbox/monitor.go`, `service.go`, `dns.go`,
  `command_server.go`.
- Tests: `experimental/libbox/platform_retain_lx_test.go`.

On `lx-1.15` only the listener proxy and the release of the network manager
are left, in `monitor.go` and `command_server.go`; see "Line 1.15: sing-ffi".

The conflict zone on sync: the marked lines in the four upstream files.

## Removal condition

Parts 1–2 are met (upstream `402569b6f`, 2026-12-13) and removed 2026-12-14. Part 3 waits for the last clause below.

Upstream restores or stops replacing the std logger per instance, stops
capturing `log.StdLogger()` in the recorders, and hands the platform objects
that do not reach the instance. Each part can be dropped on its own when its
upstream counterpart changes; check the marked lines on every merge.

## Acceptance

1. Tests in `experimental/libbox/platform_retain_lx_test.go` are red without
   the fix and green with it: the closed monitor's callbacks, the query
   context and three stopped instances (a command server per start, a
   platform that keeps everything) are collected.
2. Host stand with the emulator's profile (986 nodes), six starts, a command
   server per start: live routers stay at one, the heap does not grow.
3. Emulator: three core starts in one VPN process, then `heap?gc=1` — the
   share under `StartedService.newInstance` is one instance, not one per
   start.
4. `./daemon/` and `./experimental/libbox/` green in lx-ci.

## Not checked

- Acceptance item 3 — after the push, by the emulator owner session.
- A real tun on the host (needs root): the tun options copy is checked by a
  unit test and by reading the getters.
- The 1.15 line on a device: a heap dump on the emulator with an AAR of
  `lx-1.15` after several core starts in one VPN process — live
  `route.Router` objects and the size of the sing-ffi `refs` table.

## Closed upstream

| What | Commit | Date |
|------|--------|------|
| Our fix, all three parts | [`0eed30b5a`](https://github.com/Leadaxe/sing-box-lx/commit/0eed30b5a0ff4d3511842d0931e3a61f4a08355f) | 2026-12-11, released in `v1.14.9-lx.55` (2026-12-12) |
| Upstream fix of parts 1–2 | [`402569b6f`](https://github.com/SagerNet/sing-box/commit/402569b6f98b8c55774343b19d3455f01128d0bd) "Fix the global logger retaining stopped service instances" | 2026-12-13 |
| Parts 1–2 removed on our side | [`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98) | 2026-12-14 |

**Parts 1–2 — done differently, with the same effect.** Upstream removed the
`log.SetStdLogger(...)` call from `newInstance`: an instance never becomes the
std logger, and the debug HTTP server logs through the logger of its box.
Ours kept the call and put the old logger back in `Instance.Close`, and the
recorders read the std logger at call time. Upstream did not touch the
recorders: part 2 is closed as a consequence, since the std logger they keep
is no longer an instance's. The upstream commit has a one-line message, no
`Co-authored-by`, no issue or pull request; ours was public a day earlier,
nothing shows it was taken from us.

Difference: in a libbox process `log.StdLogger()` no longer writes into the
log of the running instance. The OOM and power report recorders and the
"start power report recorder" error of the command server write to the
process default logger.

**Part 3 stays ours.** It is contract items 3–4: the objects the core hands
to the Android or Apple app (the interface listener, the tun options, the DNS
query context, the network manager kept by the command server) reach the
instance, and the app keeps them until its own garbage collection. Ours gives
the app small objects cut off from the instance. `402569b6f` does not touch
this; on `upstream/stable` of 2026-12-18 `monitor.go`, `service.go` and
`dns.go` still hand over the monitor itself, the full tun options and the
query context. Held on `lx`; on `lx-1.15` only the listener proxy and the
release of the network manager are left, see "Line 1.15: sing-ffi".

## Line 1.15: sing-ffi

Checked 2026-12-19 by reading and by the package tests on `origin/lx-1.15`
`854df7463` (synced with `upstream/testing` `cabe4b238`); sing-ffi
`v0.1.0-beta.5`. None of the commits below is on `upstream/stable`; their
hashes are those of `upstream/testing` at `cabe4b238` and change if upstream
rebases that branch.

**How objects cross.** On 1.15 libbox is bound with sing-ffi instead of
gomobile ([`f084c7b87`](https://github.com/SagerNet/sing-box/commit/f084c7b87996ea0e8ec5c36c6801b15b54411d73)
"Migrate libbox bindings to sing-ffi", 2026-12-13). Numbers, strings, structs
and slices of them are packed into a buffer and the other side gets a copy;
the generator refuses a struct with a pointer or interface field. A pointer to
a Go struct, or a Go value under an interface handed to the host, goes as a
handle: the generated Go code puts the value into its `refs` table and drops
it only when the host releases the handle — in Kotlin on `close()` of the
wrapper or in its `finalize()`, in Swift in `deinit`. A handle that arrives as
a callback argument is not released when the callback returns. Every transfer
is a new handle, so `Start` and `Close` of the monitor make two. A
`context.Context` of a host callback never leaves Go: the host gets a call id,
cancellation goes by that id, the entry is removed when the call ends. In
Kotlin a Go `Close()` of an object becomes `goClose()`, and `close()` only
releases the handle (by the generator template; no client on the new API was
checked).

So the class of defect stays: on Android a handle lives until the Java GC
unless the app closes it, on Apple until the last Swift reference is gone.

**The four places of part 3.**

| Place | `upstream/testing` | `lx-1.15` |
|-------|--------------------|-----------|
| Interface listener | the monitor itself goes to the host as a handle; through its logger it keeps a stopped instance when logging is on | our proxy is in place and works |
| Tun options in `OpenTun` | `TunOptions` is a struct passed by value, no Go references ([`f4ff2cdc3`](https://github.com/SagerNet/sing-box/commit/f4ff2cdc3b9928600025bd4287135421fa2d957b) "Pass libbox data types by value…", 2026-12-15) | our copy was dropped on sync — correctly |
| DNS query context | `ExchangeContext` is gone: `Lookup` and `Exchange` are async callbacks with `ctx`, which stays in Go ([`5edb6a7b8`](https://github.com/SagerNet/sing-box/commit/5edb6a7b8ea9e545c950aeef623a27f385884d38) "Use async DNS callbacks…", 2026-12-13) | our detached context was dropped on sync — correctly |
| Network manager of the wrapper | the host holds the `*CommandServer` handle; through its context the wrapper keeps the network manager of the last instance | our release is in place and works |

Parts 1–2: [`402569b6f`](https://github.com/SagerNet/sing-box/commit/402569b6f98b8c55774343b19d3455f01128d0bd)
is on `upstream/testing` too; the recorders keep `log.StdLogger()`, which is
no longer an instance logger.

**Tests.** The tests of `platform_retain_lx_test.go` do not go through
sing-ffi: its glue is generated at build time. The platform stub stands in
for the `refs` table and keeps everything it got, which is what the table does
until the host releases. The test of three stopped instances, with parts of
the fix taken out locally:

| Variant | Logging off (as in the test) | Logging on |
|---------|------------------------------|------------|
| `lx-1.15` as is | collected | collected |
| without the listener proxy | collected | instance 1 stays alive |
| without the release of the network manager | instance 1 stays alive | — |
| `lx-1.15` as is, `find_neighbor` on | collected | instance 1 stays alive |

The listener proxy matters through the instance logger: the network manager
removes its own monitor callback on close, so with logging off nothing of the
instance is left behind the monitor. The test of the closed monitor's
callbacks fails without the proxy in either case.

**Not covered by part 3, both lines.** The neighbor monitor: the host gets
the router's neighbor resolver under a handle, with the instance logger. When
neighbor rules, neighbor DNS or `find_neighbor` are on and logging is on, a
stopped instance stays alive; the last row of the table above, and the same
run on `lx` (1.14) fails the same way. The fix is the same pattern as the
listener: a proxy cut off on `CloseNeighborMonitor`. A hypothesis, not
tested (Linux only, it does not build on macOS): the auto-redirect handler on
Android ([`3e605f6f3`](https://github.com/SagerNet/sing-box/commit/3e605f6f30e098c4cd73c5a15b38309214037ca4),
1.15 only) goes to the host with the logger of the tun options.

**Status on 1.15.** Part 3 is two places — the listener proxy and the
release of the network manager; both are needed and work. The tun options and
the DNS query context are closed upstream. The neighbor monitor is a gap of
the same class on both lines, not fixed. The removal condition is the same
for the places left.
