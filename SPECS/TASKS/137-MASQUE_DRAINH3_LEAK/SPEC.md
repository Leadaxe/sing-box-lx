# SPEC: 137 — MASQUE_DRAINH3_LEAK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — `vhttp: auto`: draining an already taken h3 result leaves a goroutine waiting forever; it holds the old `Outbound` and, through its context, the whole closed Box |
| Status | D (done) — 2026-10-20: a fix of one branch in `protocol/masque/outbound.go`, the unit test red before the fix and green after (including `-race`), the build under `LX_TAGS` passes; shipped in `v1.14.3-lx.22`; field check — the `heap_inuse` growth on the owner's router after a series of applies; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | — (masque without a tag, lx files) |
| Source | [issue #52](https://github.com/Leadaxe/sing-box-lx/issues/52): the owner's router (Routerich AX3000, arm64, 2 cores, 486 MB), `lxd` 1.14.3-lx.20, daemon uptime 6.2 days — CPU 94 % on both cores at zero traffic |
| Related | [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) (where the code comes from), [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) (the same `connect`), [121](../121-MASQUE_AUTO_MEMORY_TTL/SPEC.md) (why h3 fails often), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (what exactly is retained), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) (apply inside the process — the condition for it to show up) |

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). This spec describes the 1.14 line.

## 1. Symptom

After a few days of work the `lxd` daemon on the router takes both CPU cores at zero
traffic; the whole segment behind the TUN (games, calls) gets jitter. Removing nodes from the
config and restarting the core with the launcher button do not help: each such action is one more
apply inside the same process. Only a process restart frees it.

Taken through `/admin/memory`, `/admin/pprof/heap`, `/admin/pprof/goroutine` ([SPEC 068](../068-LXD_HOST_TELEMETRY/SPEC.md)):

| Metric | Before the process restart | After (same config, 2 min) |
|---|---|---|
| `heap_inuse_bytes` | 227 MB at `GOMEMLIMIT=200MiB`, idle 16 KB | 108 MB, idle 56 MB |
| `num_gc` | 1 964 328 in 6.2 days (≈ 3.7/s) | 29 |
| `gc_pause_total_ns` | 1056 s | 11 ms |
| CPU per core | 98 % / 95 % | 7.9 % / 5.1 % |

The heap stands at the soft limit, the collector works continuously at its 50 % CPU
ceiling: one core of the two is busy all the time. The top of `inuse_space` (190.6 MB):

```
39.31MB  sing-tun.newTCPGROTable
32.69MB  sing-tun.newUDPGROTable
27.13MB  wireguard-go/device.(*Device).PopulatePools.func3
 8.16MB  sing-tun.(*ForwardDispatcher).insertEntry
 7.35MB  sing-tun.(*TCPNat).Lookup
```

One `NativeTun` allocates one TCP and one UDP GRO table (≈ 1 MB and ≈ 0.8 MB) —
the heap holds about 40 TUNs, while a live `BatchRead` loop is one. The rest are the closed
TUNs of previous Boxes. The biggest group of goroutines:

```
61 @ … masque.(*Outbound).connect.func2.1  protocol/masque/outbound.go:661   (outcome := <-h3Done)
```

There is not a single `connectH3` frame in the dump: the legs these goroutines "drain"
returned long ago.

## 2. Cause

`connect()` in `auto` starts the h3 leg detached ([SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md)) and takes its
only result from `h3Done` (buffer 1) in the first `select`. If the leg
failed before the fallback timer, `h3Returned = true`, and control goes to h2.
The h2 win branch called `drainH3()` unconditionally:

```go
h2Closer, h2Conn, h2Err = connectH2(ctx)
if h2Err == nil {
    drainH3()             // the result was already taken above — the goroutine waits on an empty channel forever
```

The drain closure holds `o`; `o.ctx` is the Box's context, and through it the service
registry: the inbound manager → TUN (the sing-tun GRO tables), the endpoint manager →
WG devices with receive pools, the router → NAT tables and rule-sets. `Box.Close()`
does not touch this goroutine — it listens neither to the context nor to a close signal — and
after every rebuild inside the process (lxd apply, Stop/Start from the launcher,
a profile change in libbox) the old Box stays reachable for the GC.

On WARP about a quarter of h3 ups fail at once with
`PROTOCOL_VIOLATION` ([SPEC 121](../121-MASQUE_AUTO_MEMORY_TTL/SPEC.md)), and the expiry of the h2 window tries h3 again — the leak
accumulates both inside one Box (a goroutine per up) and between Boxes (a dead Box
per apply). The same leak probably caused the router hang on 25.09 with a heap peak of 326 MB, after which
`GOMEMLIMIT` was set.

The leak appeared in `6105c7a5b` ([SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md)); `v1.14.0-lx.27` and later are affected.

## 3. Fix

`drainH3()` is called only when the leg has not responded yet (`!h3Returned`). The two
other call points — the `ctx.Done()` branches — stand before the result is consumed and are
correct. The block is marked `// lx: SPEC 137`; the rest of the `auto` logic (the timer,
the mode memory, waiting for a late leg when h2 fails) does not change.

## 4. Verification

- `TestAutoFastH3FailureThenH2LeavesNoGoroutine` (`auto_vhttp_lx_test.go`): h3
  fails instantly, h2 comes up; after `connect` returns, the number of goroutines with the
  frame `masque.(*Outbound).connect.func` returns to the initial within 2 s.
  Before the fix: `FAIL … 1 goroutine(s) of connect() still parked`; after — `ok`,
  `-race` green.
- The build under `LX_TAGS` passes.
- Field check after the rollout: on the router after a series of applies `heap_inuse` does
  not grow in steps of 40–70 MB, `/admin/pprof/goroutine` has no group
  `connect.func2.1`. Not run as of this writing.

A test for "a closed Box is collected by the GC after apply" was not written: it requires a live
Box with a TUN. If after the rollout the heap keeps growing, look for a second retention chain
the same way (§1).

## 5. Boundaries

- `GOMEMLIMIT` in the OpenWrt installer (RAM/3) and `GOGC=50` are not touched: the limit
  was right, the leak was running into it.
- The base heap of a fresh process with the owner's full config is ≈ 110 MB, of which
  75 MB are the receive pools of four WG devices (two WireGuard, Tailscale, masque),
  ≈ 19 MB per device. This is the regular size ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md); the idle suspend
  `with_lx_idle_suspend` is mobile builds only), not part of this defect.
- The DTLS retries of openconnect and the Tailscale userspace stack, with which the investigation
  started, are not in the top of the heap and do not cause the symptom.

## 6. How to see it next time

Through the launcher (`POST /remote/machines/{id}/raw/rest`) or over SSH on loopback:

- `GET /admin/memory` — `heap_inuse_bytes` at the limit with `heap_idle_bytes ≈ 0`
  and `num_gc` growing by units per second = a GC spiral;
- `GET /admin/pprof/goroutine?debug=1` — a group with `connect.func` and a counter in
  the tens = this leak; a group with another frame = another chain;
- `GET /admin/pprof/heap` → `go tool pprof -top -sample_index=inuse_space`:
  the sing-tun GRO tables many times larger than 2 MB with one live TUN = the heap holds dead
  Boxes, regardless of who holds them.
