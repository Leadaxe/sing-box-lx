# SPEC: 007 — AWG_OVER_WIREGUARD_DETOUR_GUARD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) → guard removed |
| Status | C (complete). The guard was removed on 2026-07-18 — the root cause went away on the new graft. |

## Contents

- [0. TL;DR](#0-tldr)
- [1. What the guard was (the historical problem)](#1-what-the-guard-was-the-historical-problem)
- [2. Why the guard was removed (2026-07-18)](#2-why-the-guard-was-removed-2026-07-18)
- [3. What was removed from the core](#3-what-was-removed-from-the-core)
- [3.1 What was kept and why](#31-what-was-kept-and-why)
- [4. Removal of the gate in LxBox in sync (app-side §130)](#4-removal-of-the-gate-in-lxbox-in-sync-app-side-130)
- [5. History of the guard's implementation (for context)](#5-history-of-the-guards-implementation-for-context)
- [6. Out of scope](#6-out-of-scope)
- [7. Links](#7-links)

## 0. TL;DR

This task introduced a guard against the combination "an AmneziaWG node with a `detour`
to a WireGuard tunnel": on the old base (`v1.13.13`) such a configuration hung the
core on Android. The guard did not bring such a node up (variant B: the core lives, the node does not
come up, an error goes to the log).

**On 2026-07-18 the guard was removed from the core entirely.** On the current base
(`v1.14.0-lx.10`) the AmneziaWG-over-WireGuard combination no longer hangs the core —
it comes up and carries traffic (verified e2e). The root cause was cured by adjacent
tasks (see §2). What remains is the Android field test (the historical hang was
Android-specific).

---

## 1. What the guard was (the historical problem)

### 1.1 Symptom

A matrix from the author's on-device tests (base `v1.13.13`):

| Source (`detour`s) | Target | Result (then) |
|---|---|---|
| **AWG** | **WG** (plain WireGuard) | ❌ the core hangs / the handshake does not go out |
| **AWG** | **AWG** | ❌ same |
| **AWG** | **VLESS** | ✅ works |
| **WG** (without AWG fields) | AWG | ✅ works |

The trigger is an AWG source + a target that is any WireGuard tunnel (AWG inside WG, packet-wise). By config — "the AWG node has a `detour` set to WG/AWG".

### 1.2 The presumed mechanism (not proven statically)

An analysis of `submodules/wireguard-go`: `SendHandshakeInitiation` (device/send.go)
synchronously generates junk and calls `SendBuffers` → `bind.Send()` without a write
timeout, holding `device.net.RLock()`. When AWG traffic is wrapped into a
WireGuard device, the write blocks on the lower tunnel; on Android (no
watchdog) — a hang. The root cause was not proven statically: the task was about the
guard, not about a cure.

The bug is in the feature [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) of our
delta (the AWG wiring + the merged wireguard-go fork), not upstream → it was in scope under
CONSTITUTION §3.1.

### 1.3 What the guard did (variant B)

The core starts, other nodes work, the AWG-over-WG node does not come up, an error goes to the log.
The implementation went through three iterations (in full — in
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md), in short — in §5 below):

1. **lx.8 — a lazy guard in `DetourDialer.init()`** (on the first dial). It did not
   work: the hang is synchronous in `Endpoint.Start`, before the first dial. **Rolled back.**
2. **lx.9 — a Start guard in `protocol/wireguard.Endpoint.Start`** — a static
   transitive walk of the detour chain; the device was not brought up. Field-verified on Android.
3. **a selector guard in `protocol/group`** — for the case "a selector/urltest in the
   middle" (a runtime target, not visible statically): when a group switched
   to a WireGuard member, it suspended the AWG consumers before committing the selection.

In total, before removal there were two complementary guards + a pause-wake gate that did not
resurrect a suspended node.

---

## 2. Why the guard was removed (2026-07-18)

### 2.1 The root cause went away on the new graft

Since the task was set, the core changed its base and cured the AWG detour path with three
adjacent tasks:

- **lx.8 — re-graft of AmneziaWG 2.0 onto `sagernet/wireguard-go` v0.0.5** (a new
  foundation instead of `v1.13.13`, on which the §1.2 diagnosis was made).
- **[SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) — s4 transport-padding
  overrun** (a `send.go` crash on every data packet when `s4>0`).
- **[SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) — the reserved-clear gate
  (lx.9)** — the fix of the detour path itself: `ClientBind` (the bind of the detour path) always
  wiped bytes 1-3, destroying the ranged AWG magic → AWG through any `detour` did not
  come up at all. After the `hasReserved()` gate the AWG detour path came alive.

The old diagnosis (§1.2) was not rechecked on the new base and was not proven
statically. On the stand the combination comes up (§2.2).

### 2.2 How it was verified (Mac stand, 2026-07-18)

Two `sing-box` CLI processes on loopback:

- **client**: an upper AWG endpoint (`jc=4, jmin=8, jmax=80, s4=12`, ranged
  `h1..h4`) with a `detour` to a lower plain WireGuard;
- **server**: a WG server (accepts the lower tunnel) + an AWG server behind a
  route rule with `override_address`/`override_port` (wraps the inner traffic
  of the upper tunnel into the second endpoint).

Result: the upper AWG handshake through the lower WG passes, keepalives go in
both directions, HTTP through socks (through both layers) answers `200/301`. The core
start does not hang (~1 s), the graceful shutdown is clean. For the duration of the experiment the guard was
bypassed with a temporary env gate, then removed for good.

**Diagnostic pitfalls of the stand** (not of the core, useful for the future):

- The upper tunnel's `allowed_ips` must cover the test's target addresses
  (`0.0.0.0/0`); a narrowed one gave a false lead "data does not flow" —
  `RoutineReadFromTUN` of `wireguard-go`, on which the stand ran, silently drops on `allowedips.Lookup == nil`.
  On the 1.15 line such a packet is answered with an ICMP "no route" (`writeUnmatched` in
  `protocol/wireguard/endpoint.go`).
- The client's and the server's `s4` must match: the receiver parses transport strictly
  by its own `s4`; with a live handshake (s1/s2 zero) an s4
  asymmetry silences data in both directions.

### 2.3 What remains (owed)

**The Android field test.** The historical hang was an Android-specific
symptom (`Libbox.newService` did not return control; in logcat the last
line is `defaultNetwork`, then silence). The Mac stand does not cover Android:
we need a core build with the guard removed → AAR → APK → a run of the AWG→WG combination on the
device (CPH2411). The app-side gate §130 in LxBox was removed in sync (see §4).

The mechanism presumed in §1.2 has no counterpart on the 1.15 line, where WireGuard is `sing-wireguard`: the burst and
the initiation leave on the goroutine of the peer's timer with the peer's lock released (`tick` in
[`timers.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/timers.go)), there is no device-wide lock around a send, and the dial of
the detour socket is bounded by 15 seconds ([SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md)). This is by code; the
combination was not run on a device on 1.15.

---

## 3. What was removed from the core

| Layer | Removed |
|---|---|
| **Start guard** — `protocol/wireguard/endpoint.go` | the function `awgDetourChainReachesWireGuard`; fields `awgActive` / `detour` / `awgChainBlocked` and their initialization; methods `IsAmneziaWG` / `SuspendAmneziaWG`; the guard block in `Endpoint.Start`; the `strconv` import |
| **selector guard** — `protocol/group/` | the file `awg_selector_guard.go` as a whole (`chainReachesWireGuard`, `suspendAmneziaWGConsumers*`); the call in `selector.go` (`SelectOutbound`); two calls in `urltest.go` (`performUpdateCheck` auto-switch + `balancer.onChange` pool) |
| **adapter markers** — `adapter/` | the method `OutboundManager.ConsumersOf` (interface + the `Manager` implementation); the interface `AmneziaWGSuspendable` |
| **tests** | `protocol/wireguard/awg_start_guard_test.go`, `protocol/wireguard/awg_chain_group_lx_test.go`, `protocol/group/awg_selector_guard_test.go`, the test `TestSuspendAmneziaWG_clearsTeardownState` |

Commit: `5fa3a0a1` (branch `lx-1.14`), lx-changelog `v1.14.0-lx.11`.

## 3.1 What was kept and why

- **The suspend and resume of the tunnel** — they are held by [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)
  idle-suspend, not only by the removed guard. On the 1.15 line they are `Suspend` / `Resume` in
  [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) and upstream's flag `idle` of the endpoint;
  on 1.14 — `transport/wireguard/endpoint.go` with a `suspended` flag.
- **The pause gate** (a suspended endpoint does not come up when the network
  wakes) — also [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md): without it pause/wake would resurrect
  an idle-lowered node. Kept; on 1.15 it is `updateNetworkPause` in `protocol/wireguard/endpoint.go`, which reopens the
  socket only when `idle` is not set.
- **`groupTag`** in urltest — needed by [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (probe gating), not only by the guard.
  Kept; the reference to the AWG guard was removed from its comment.
- **The `dependByTag` ledger** in `adapter/outbound/manager.go` — an upstream mechanism
  (also in `dns/transport_manager.go`); the guard read it through `ConsumersOf`.
  The ledger is kept, only `ConsumersOf` was removed.
- **The idle-suspend invariant "a stopped endpoint is not resurrected by a dial"** —
  holds independently of the guard (Close / a failed Start give
  `started=false && idleAsleep=false`). The three tests that checked it were kept,
  renamed `guardSuspended*` → `stopped*`.

---

## 4. Removal of the gate in LxBox in sync (app-side §130)

While the core guard was in place, LxBox hid WireGuard targets from the detour picker
for AWG nodes (§130) so that the user would not build a combination that does not work. The gate was removed
in one commit with this (LxBox `b1ffc66`, branch `develop`):

- `node_settings_screen.dart` — the `excludeWireguard` filter, the reset of the saved
  detour, `_detourTargetIsWireguard` / `_logResetDetour`, an info note;
- `detour_target_picker.dart` — the `excludeWireguard` parameter and two filters;
- `build_config.dart` — the advisory `_warnAwgDetourViaWgChannels` (its reason
  is gone) and the structures that were built only for it;
- the ru.json dictionary key + the advisory test.

`_isAwg` in the app was kept — it is still needed for the label of the scheme "AmneziaWG
(wireguard)".

---

## 5. History of the guard's implementation (for context)

This section explains what exactly §3 removed. The full history is in
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).

- **lx.8 — a lazy dialer guard** (`DetourDialer.init()`, on the first dial):
  copied the core's ban on "empty direct detour". Field test: **did not work** —
  AWG→WG hangs synchronously in `Endpoint.Start` (resolving the peer domain through detour +
  junk handshake), before the first dial. Rolled back, `common/dialer/*` returned to
  upstream.
- **lx.9 — a Start guard** (`Endpoint.Start`, stage `StartStateStart`): a static
  transitive walk of the detour chain through `OutboundManager` + `Dependencies()`;
  a group was resolved through the current selection (`ActiveTags()`/`Now()`, not `All()`).
  On reaching `Type()==wireguard` the device was not brought up (`return nil`,
  variant B). Field-verified on Android.
- **a selector guard** (`SelectOutbound`, before `s.selected.Store`): when
  a group switched to a WireGuard member, it went up through `ConsumersOf`
  (reverse deps) and suspended the AWG consumers (`SuspendAmneziaWG` → `device.Down`).
  Suspending before the commit closed the race.
- **The 2026-07-15 revision** (the audit of [SPEC 019](../019-URLTEST/SPEC.md) and [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)) closed three coverage holes:
  the Start guard through the group's current selection (a restart with a restored WG selection),
  the urltest guard (auto-switch + pool rebuild), the pause-wake gate. All three mechanisms
  were removed together with the guard; the pause-wake gate was kept as part of [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (§3.1).

---

## 6. Out of scope

- **Curing the root cause** in the library (timeouts/non-blocking
  junk sending) — if the Android field test reveals a residual blocking, that is
  a separate task. The e2e stand did not require a separate cure.
- AWG-over-WireGuard chains through a route-rule action, not `detour`.

## 7. Links

- Feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)
- Related fixes: [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md),
  [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)
- Shared machinery kept after the removal: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)
- Removal commits: core `5fa3a0a1` (`lx-1.14`), LxBox `b1ffc66` (`develop`)
- `submodules/wireguard-go/device/send.go` — junk in `SendHandshakeInitiation`
  (the historical mechanism §1.2; on the 1.15 line the fork is used by tests only)
