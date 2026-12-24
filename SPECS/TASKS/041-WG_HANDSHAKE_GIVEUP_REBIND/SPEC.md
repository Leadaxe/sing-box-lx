# SPEC: 041 — WG_HANDSHAKE_GIVEUP_REBIND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)
**Touches:** P5 — the task owns this promise (self-healing of a dead WG/AWG node path); P1 — the register row 041 carries the removal condition. Other promises are not affected. The adjacent [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md) is not affected: none of the triggers wakes sleeping nodes.

| Field | Value |
|------|----------|
| Type | B (bug) — a behaviour gap in upstream `wireguard-go`, hitting our users |
| Status | D (done) — v1 (rebind on give-up) in rc.4, live BindUpdate in the field dump of 01.08; v2 (early rebind + wake nudge) implemented 02.08, uphold 6/6. The early trigger is confirmed by the field stand of the complaint (CPH2411, rc.3, 02.08): 4 live `trigger=early` firings in 25 min of observation, in the recorded episode 13:04:00 — a rebind after 7 deaf initiations and `received handshake response` in the same second (observed through the LxBox §345 verbose logs). What remains is only `trigger=nudge` end-to-end (the LxBox USER_PRESENT chain §340; not caught on the stand: the owner's active manual testing restarted the tunnel, the sessions did not have time to go stale outside the debounce window) |
| Branch | `lx` (at the owner's direction — no separate branch, no release cut) |
| Base | v1: 311eb0f9f (rc.4); v2: f7a7d1a2d (commit 768398e12 + submodule f007282..1255464) |
| Related | [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (sleep gate), [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) (both bind paths), [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) (the original ClientBind analysis); the nudge consumer is the LxBox wake-nudge task (a USER_PRESENT receiver → `RebindStaleEndpoints()`, filed in the LxBox repo) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The self-heal lives in [`link_heal_lx.go`](../../../transport/wireguard/link_heal_lx.go). The triggers and the debounce are the same (three unanswered initiations without a valid session; the end of the cycle, from 75 s on; the nudge; one rebind per 90 s). The initiation that found the path dead leaves on the new socket, not on both.

## Contents

- [Problem](#problem)
- [What to build](#what-to-build)
- [Rebase cost (§3.1a3)](#rebase-cost-31a3)
- [Acceptance criteria](#acceptance-criteria)
- [Out of scope](#out-of-scope)
- [Removal condition (a HOTFIXES duty)](#removal-condition-a-hotfixes-duty)

## Problem

Before this task WARP/AWG nodes went to ERR after the device slept and did not recover on their own: only a
tunnel reconnect or a network change healed them (dewch complaints
#1298/#1337/#1341/#1363/#1373/#1394, LxBox 2.18.1). The degradation mechanics: during sleep the per-flow
state on the path (the NAT mapping and/or the DPI classification of this 5-tuple)
dies. Upstream `wireguard-go`, after the handshake cycle fails (90 s of retries,
the give-up branch), drops the staged packets and keeps retrying forever into the
same socket — the same outgoing port, the same dead 5-tuple. A manual reconnect
heals because it creates a new socket with a new ephemeral port. For
masquerade profiles (id/ip/ib) a new 5-tuple additionally means a fresh decoy
`i1` in the first initiation — opening the flow anew to the DPI.

Analysis of the v1 dumps (`DumpWARPsleep.zip`, 2×snapshot 2026-07-27, core lx.15):
all 5 WG/AWG nodes without `detour` (the `StdNetBind` path); the recv workers have been alive for
33 minutes, the sockets are open, the outgoing port never changed; handshake
cycles start (there is demand from urltest), there are no replies.

**The v1 field remainder** (`lxbox-dump-2026-08-01T18-49-34`, LxBox v2.19.x,
core rc.5, a repeat complaint "the WARPs go stale over time"): the v1 mechanism
works — the recv workers of all 5 devices were recreated via `BindUpdate`, and at the
moment of the dump all 5 endpoints were receiving inbound. But under the v1 contract the healing
comes only at about the 90th second after the first demand, while the user measures
ping in the first 5–35 s after the device wakes (in the log — three mass pings in
half a minute and a dump at the 42nd second), sees ERR on all nodes and considers them
dead. The remaining complaint is the 0–90 s window; DNS does not work in this window either if the
resolver goes through a WG group.

## What to build

One self-healing mechanism — recreating the UDP socket with a new
ephemeral port and an immediate re-initiation — with three triggers:

1. **Give-up (v1, the safety net).** The initiation cycle is exhausted (~90 s of retries under
   traffic demand) → a single rebind. Covers all paths without exception,
   including non-Android builds and the path dying while the screen is on.
   The re-initiation follows at once only if a packet asked for the tunnel
   since the last retry; otherwise the next packet starts a new cycle on the
   new socket.
2. **Early give-up on a provably dead session (v2).** In the retry branch of the
   cycle: if unanswered initiations ≥ 3 and the session is provably dead
   (see the dead-session predicate below) — the same rebind, without waiting for the cycle to be exhausted.
   The ERR window shrinks from ~90 to ~15 s. The retry cycle keeps
   going: the early trigger does not end it, it only moves the socket.
3. **An event nudge from the consumer (v2).** The public libbox method
   `CommandServer.RebindStaleEndpoints()` — a mirror of the existing
   `ResetNetwork()`: the consumer (the LxBox BoxService on `USER_PRESENT`) reports
   "the device woke up". The core walks the endpoints; every WG/AWG node
   with a provably dead session gets a rebind + an immediate initiation, the others get
   a no-op. The ERR window collapses to one handshake RTT, without waiting for
   traffic demand.

**The dead-session predicate** (shared by triggers 2 and 3): the peer has no current
keypair or the last successful handshake is older than `RejectAfterTime`
(180 s — after that the keys are invalid and there is nothing to lose). A live session with
temporary packet loss (an LTE hole) does not pass the predicate — for it there is no
early rebind, only the give-up heals.

**Traffic demand during a pending cycle.** The early and give-up triggers count
the attempts of one handshake cycle, so traffic must not restart that count.
In the fork (`SendHandshakeInitiation` in `device/send.go`, `// lx:` blocks):

- While a cycle is pending (the retransmit timer is armed), a packet that
  needs a handshake sends no initiation: the retry timer alone drives the
  cycle. With no cycle pending, demand starts one as in upstream.
- The attempt counter and its limit restart only when a fresh (non-retry)
  initiation actually goes out, past the `rekeyMinTimeout` limit; a call
  stopped by that limit leaves the counter alone.

Under steady traffic over a dead path the counter therefore reaches 3 and
the early trigger fires at about the 15th second.
This rule holds for every device built on the fork, including ones where the
rebind is off (see "Who it is enabled for"): it changes only how demand
interacts with a pending cycle, not when a cycle starts or gives up.

**The mechanism does not feed itself.** A new cycle starts only on outgoing
traffic to the peer (a `persistent_keepalive_interval` set by the user counts as
traffic) or on the nudge. After a give-up without traffic the device is silent, as
in upstream: a node with a dead server sends nothing, keeps its socket and falls
asleep by idleness.

**Initiation after rebind.** After the socket is recreated, each peer gets
one initiation, immediately and through the new socket, on any trigger except a
give-up without traffic:

- The `rekeyMinTimeout` limit (no more than one initiation per ~5 s) is lifted for
  an initiation sent before the rebind started: it went into the old socket, there will be no reply
  to it. Without this, a nudge that arrived right after traffic following
  wake-up waited for the retransmit timer for ~5 s
  ([#70](https://github.com/Leadaxe/sing-box-lx/issues/70)).
- The cycle of an initiation sent before the rebind started belonged to the
  closed socket: the rebind stops its retransmit timer, so the demand rule
  above does not swallow the re-initiation, and the re-initiation starts a new
  cycle with its own timer.
- An initiation sent during the rebind goes through the new socket and
  is not sent again; its cycle and timer stand.
- On the early trigger, the next retry of the cycle does not send an initiation itself — the
  rebind sends it. Two initiations in a row are treated by the server as a repeat: it
  accepts the first and drops the second, while the client waits for a reply to the second — the same ~5 s.
  The attempt counter and the retransmit timer go as usual: this initiation is a
  retry of the running cycle and does not restart the count, so the cycle still
  ends in the give-up. If the socket
  could not be recreated, the retry sends the initiation itself, the cycle does not lose a step.

**Who it is enabled for.** In the `wireguard-go` fork the mechanism is off until the consumer
calls `SetGiveUpRebind`. Only the sing-box WG/AWG endpoint enables it
(`transport/wireguard/endpoint.go`), where the core owns the socket. The embedded
Tailscale builds its device on the same fork but does not enable the mechanism: its
magicsock closes the sockets on `Close` and does not reopen them on `Open`, so
a rebind there leaves the tailnet without direct UDP — all traffic goes to DERP until
a restart ([#66](https://github.com/Leadaxe/sing-box-lx/issues/66)).
A device with default settings does no rebind on any of the three
triggers (`lx_giveup_default_test.go` in the submodule).

The contract (invariants of all three triggers):

1. **The outgoing port changes.** If `listen_port` is not set by the user,
   the recreated socket gets a new ephemeral port (a new 5-tuple).
   An explicitly set `listen_port` is kept — self-healing by a port change is impossible
   in that case, which is documented.
2. **Passivity.** In the healthy, sleeping and closed states the mechanism has
   no cost: no new goroutines, no timers, no traffic, no allocations.
   Triggers 1–2 live in the already existing event-driven retry cycle; trigger 3
   fires only on an external call and does not block the caller (the work is
   in one goroutine per call, the gomobile thread is released at once).
3. **Both bind paths.** A direct node (`StdNetBind`) and a node with `detour`
   (`ClientBind`) recover by the same mechanism; on the detour path
   a new socket means a new dial through the detour chain.
4. **Flapping is excluded, the window is shared.** No more than one socket recreation per
   device per `RekeyAttemptTime` window (90 s) — a shared debounce for all three
   triggers: an early rebind at about the 15th second suppresses the give-up rebind
   of the same series at about the 90th; a storm of broadcasts on the native side gives no
   more than one rebind per window. A repeat firing requires a new proven failure.
5. **Compatibility with sleep ([ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)).**
   No trigger wakes sleeping nodes or interferes with falling asleep: for a sleeping node
   the timers are stopped (triggers 1–2 are unreachable), the nudge skips
   idle-asleep/torn-down/non-started endpoints; for a closed/suspended
   device the socket recreation degenerates into a no-op.
6. **Observability.** A firing leaves a line in the core log: the node,
   the trigger (`giveup`/`early`/`nudge`), the port change.
7. **The config is not extended.** The behaviour of triggers 1–2 is always on;
   the only new surface is the libbox API method for trigger 3
   (not a config knob; an uncalled method does not change behaviour).

## Rebase cost (§3.1a3)

- `transport/wireguard/endpoint.go` — already touched by v1 (1 line
  `SetGiveUpRebind` behind a marker); the forwarding method of v2,
  `RebindIfSessionStale()`, is in our `endpoint_suspended_lx.go`.
- `protocol/wireguard/endpoint.go` — a wrapper method with sleep gates; in the
  existing lx block of [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) or a new file
  `protocol/wireguard/endpoint_rebind_lx.go` (preferred — 0 new lines
  in shared files).
- `experimental/libbox/command_server_rebind_lx.go` — a new file, a method on the
  existing `CommandServer` type; the upstream libbox files are not touched,
  §3.6 is not involved (a direct gomobile method, like upstream `ResetNetwork()`,
  without `.proto`).
- The `wireguard-go` fork submodule (our delta, a rebase does not get more expensive):
  an lx block of ~5 lines in the retry branch of `device/timers.go`; the dead-session predicate and
  the public device method — in an lx file next to `handleHandshakeGiveUp`
  (`device/lx_giveup_rebind.go`, which also ends the voided cycle before the
  re-initiation); two `// lx:` blocks in `SendHandshakeInitiation`
  (`device/send.go`) for the demand rule.

## Acceptance criteria

- [x] red/green (early trigger): the v1 stand (a blackhole on the first socket) →
      `TestEarlyRebindSelfHeal` RED on the v1 base (timeout 20 s), GREEN with the fix
- [x] unit: a fresh session (handshake < `RejectAfterTime`, keypair alive) →
      the early rebind does not fire (`TestEarlyRebindFreshSessionNoop`,
      `TestEarlyRebindNeedsMinAttempts`)
- [x] unit: shared debounce — an early/nudge rebind suppresses the
      give-up rebind of the same series; the next series is healed (the window is sliding,
      not a latch — `TestSharedDebounceAcrossTriggers`)
- [x] unit (nudge): a stale endpoint → rebind + an immediate initiation
      (`TestNudgeRebindsStaleSession`, `TestNudgeExpiredHandshakeIsStale`);
      a healthy one → no-op; idle-asleep ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)) → no-op and not woken
      (`TestRebindStale_asleepNotWoken`); a pinned `listen_port` is kept
- [x] unit (demand): a packet staged during a pending cycle keeps the attempt
      count, the 3rd retry fires the early rebind
      (`TestDemandDoesNotResetPendingAttempts`); after `RekeyTimeout`, demand
      does not send a fresh initiation ahead of the retry timer
      (`TestDemandLeavesPendingCycleToRetryTimer`) — both in
      `lx_demand_attempts_test.go`; without traffic the cycle ends in the give-up
      and the device is silent, with traffic it re-initiates at once
      (`TestSelfHealSilentWithoutTraffic`, `TestGiveUpReinitiatesOnlyUnderTraffic`
      in `lx_giveup_rebind_test.go`); a nudge during a pending cycle sends an
      initiation through the new socket at once
      (`TestNudgeReinitiatesDuringPendingCycle`, `lx_nudge_pending_test.go`)
- [x] races: the nudge against `Close()`/suspend under `-race`
      (`TestNudgeRacesClose`/`TestNudgeRacesSuspend`, 25 iterations)
- [x] the nudge does not block the caller (the endpoint walk in a goroutine,
      the rebind — in the device goroutine)
- [x] libbox: a direct gomobile method on `CommandServer` (the export into the AAR is
      mechanical, like `ResetNetwork`; the AAR build is in the release CI); a build
      where the method is not called is behaviourally equivalent by construction
- [x] neighbours untouched: the existing submodule tests and the v1 tests are green
- [x] `gofmt -l` clean on the lx files, `go vet` green, the core build green
- [x] verification grade: **synthetic** (a stand in tests) — reached;
      **device/field** — the remainder: the nudge from a real BoxService on the
      complaint stand (CPH2411, sleep → unlock → ping green in the first seconds)

## Out of scope

- The escalation ladder / gate probes on the app side (LxBox §088 stays
  frozen — the nudge implements only its entry event).
- An active watchdog (periodic liveness checks/pings) — rejected by the
  owner: a background cost.
- NAT keepalive tuning, port persistence, the LxBox UI reaction.
- Diagnosing the root cause of the 5-tuple death (NAT vs DPI) — not
  required for the fix, the mechanism heals both.
- The `tailscale` endpoint: the sockets are managed by magicsock, it does not survive a rebind —
  the mechanism is off there (see "Who it is enabled for").
- The server side (the fork is client-first).

## Removal condition (a HOTFIXES duty)

Triggers 1–2: remove when upstream `wireguard-go`/`sing-box` adds its
own bind recreation on a handshake cycle failure (watch the give-up
branch of `device/timers.go` on submodule bumps). The demand rule goes with
them, unless upstream stops traffic demand from restarting a pending cycle
itself (watch `SendHandshakeInitiation` in `device/send.go`). Trigger 3: remove when
upstream provides its own wake API of equivalent power (a rebind of stale sessions
on an external event).
