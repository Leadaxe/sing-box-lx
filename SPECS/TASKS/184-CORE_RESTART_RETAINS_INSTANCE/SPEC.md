# SPEC: 184 — CORE_RESTART_RETAINS_INSTANCE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: every core start in the same process keeps the previous instance alive |
| Status | I (implemented) — red/green tests and a host stand with the emulator's profile; the emulator check is pending, see [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md) |
| Source | emulator run of LxBox 2.26.3 on 2026-12-11: about 9–10 MB of live heap per core start that never comes back; the owner's go-ahead on 2026-12-11 |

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

## How it works now

The code is upstream's and behaves the same on `lx`, on `lx-1.15` and on pure
`upstream/stable`.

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

1. A closed instance is not reachable from the std logger: `Instance.Close`
   puts back the logger the instance replaced, unless a newer instance has
   taken the std logger over.
2. The report recorders of a command server log through the std logger at
   call time and keep no logger of their own.
3. The platform gets objects that do not reach the instance:
   - the interface listener is a proxy; the monitor's `Close` detaches it, and
     a late platform callback is a no-op;
   - `OpenTun` gets a copy of the tun options without interface monitor,
     interface finder and logger;
   - `ExchangeContext` carries only the cancellation of the query context; its
     context ends when the exchange returns.
4. `CommandServer.CloseService` drops the wrapper's network manager after the
   instance is closed, unless a newer instance has set its own.

What does not change:

- the gomobile API seen from Java and Swift: no type, method or field is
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

- `daemon/instance_stdlogger_lx.go`: `stdLoggerSwapLx`, set on start,
  restored on close.
- `daemon/instance.go`: a field and two `// lx:` lines instead of
  `log.SetStdLogger`.
- `experimental/libbox/platform_retain_lx.go`: the listener proxy, the tun
  options copy, the detached exchange context, the release of the network
  manager, the forwarding std logger, with the reasons in comments.
- `// lx:` lines in `experimental/libbox/monitor.go`, `service.go`, `dns.go`,
  `command_server.go`, `oom_report.go`, `power_report.go`.
- Tests: `experimental/libbox/platform_retain_lx_test.go`.

The conflict zone on sync: the marked lines in the eight upstream files.

## Removal condition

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
