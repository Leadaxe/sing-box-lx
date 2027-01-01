# SPEC: 041 — WG_HANDSHAKE_GIVEUP_REBIND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)
**Touches:** P5 — the task owns this promise (self-healing of a dead WG/AWG node path); P1 — the register row 041 carries the removal condition. Other promises are not affected. The adjacent [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md) is not affected: none of the triggers wakes sleeping nodes.

| Field | Value |
|------|----------|
| Type | B (bug) — a behaviour gap in upstream `wireguard-go`, hitting our users |
| Status | D (done) — v1 (rebind on give-up) in rc.4, live BindUpdate in the field dump of 01.08; v2 (early rebind + wake nudge) implemented 02.08, uphold 6/6. The early trigger is confirmed by the field stand of the complaint (CPH2411, rc.3, 02.08): 4 live `trigger=early` firings in 25 min of observation, in the recorded episode 13:04:00 — a rebind after 7 deaf initiations and `received handshake response` in the same second (observed through the LxBox §345 verbose logs). What remains is only `trigger=nudge` end-to-end (the LxBox USER_PRESENT chain §340; not caught on the stand: the owner's active manual testing restarted the tunnel, the sessions did not have time to go stale outside the debounce window); v3 (28.12, the 1.15 line) — another port for every repetition |
| Branch | `lx` (at the owner's direction — no separate branch, no release cut) |
| Base | v1: 311eb0f9f (rc.4); v2: f7a7d1a2d (commit 768398e12 + submodule f007282..1255464) |
| Related | [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (sleep gate), [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) (both bind paths), [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) (the original ClientBind analysis); the nudge consumer is the LxBox wake-nudge task (a USER_PRESENT receiver → `RebindStaleEndpoints()`, filed in the LxBox repo) |

## Contents

- [Problem](#problem)
- [What to build](#what-to-build)
- [Rebase cost (§3.1a3)](#rebase-cost-31a3)
- [Acceptance criteria](#acceptance-criteria)
- [Out of scope](#out-of-scope)
- [Removal condition (a HOTFIXES duty)](#removal-condition-a-hotfixes-duty)

The text describes the 1.15 line, where WireGuard is `sing-wireguard`
([SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)) and the mechanism is ours,
outside the library: [`link_heal_lx.go`](../../../transport/wireguard/link_heal_lx.go). On the 1.14 line it sits in the fork `wireguard-go`
([HISTORY](HISTORY.md)).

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

One self-healing mechanism — reopening the UDP socket on a new ephemeral port and
sending the handshake initiation from it.

**Another port for every repetition (`retry`, v3).** On a node without a valid session every repetition of an
initiation leaves from a new port, the first one about 5 s into the cycle. A server that is silent to one
port of the client may answer another: WARP behaves so. The intervals and the number of the initiations are
the same, and the pause of 90 s does not apply to this rule. It holds when the config sets no port
(`listen_port`), the node has no `detour` and no peer of the node has a valid session. Otherwise a change of
the port is impossible, would never let a slow dial through the lower node end, or would hit the session of another peer.

- **Several peers without an answer change the port together.** If the node has left its port since the last
  initiation of the peer — because of another peer or the nudge — the repetition leaves from the current port. Otherwise the
  repetition of one would lose the answer to the other.
- **An initiation that has not left yet is not counted as unanswered.** While the previous one waits for the DNS name of the
  server, this rule does not change the port: a new socket would begin the lookup anew every 5 s.
- **A cookie reply holds the port for one repetition.** A server under load answers an initiation with a cookie, good only for
  the address and port it came from; the repetition leaves from the same port, and a new cookie holds it once more.
- **The first initiation of a new cycle** — after a pause of more than 30 s — leaves from the old port, its repetition takes a new one.

**Three triggers** work where this rule does not, and the nudge always does:

1. **Early (`early`, v2).** Three initiations of the cycle are unanswered and the session is
   dead (the predicate is below): the fourth, about 15 s into the cycle, leaves from the new
   socket. On 1.15 it is about 7 s for a node with a `detour` after a change of the network
   ([SPEC 223](../223-WG_CHAIN_FAST_RETRY/SPEC.md)). The retry cycle keeps going.
2. **Late (`late`, v1, the safety net).** The session still has valid keys, but initiations
   have stayed unanswered for 75 s: the next one leaves from the new socket, before the
   module ends the cycle at about the 90th second. Covers the path dying under a live
   session, with the screen on.
3. **An event nudge from the consumer (`nudge`, v2).** The public libbox method
   `CommandServer.RebindStaleEndpoints()` — a mirror of the existing
   `ResetNetwork()`: the consumer (the LxBox BoxService on `USER_PRESENT`) reports
   "the device woke up". The core walks the endpoints; every WG/AWG node that has a peer
   with a dead session gets a new socket and an immediate initiation to every such peer,
   the others get a no-op. The ERR window collapses to one handshake RTT, without waiting for
   traffic demand.

**The dead-session predicate** (shared by `early` and `nudge`): the peer has no current
keypair or it is older than 180 s (on AWG 3.x — than the upper bound of `reject_after_time`):
the keys are invalid and there is nothing to lose. It is `Peer.Active()` of the module. A live
session with temporary packet loss (an LTE hole) does not pass the predicate — for it there is
no early rebind, only `late` heals.

**How the attempts are counted.** Every initiation passes through the link on its way to the
socket (`linkPeer.SendInitiation`), and it counts them itself (`handshakeCycle`). Any
authenticated packet from the peer zeroes the count. A pause between two initiations
of more than 30 s, or of three `rekey_timeout` of AmneziaWG if that is longer, starts a new cycle. Traffic does not restart the count: while a handshake is
running the module sends initiations by its own timer only, not more often than once in 5 s.

**The mechanism does not feed itself.** `retry`, `early` and `late` live in a running cycle, and a
cycle starts only with outgoing traffic to the peer (a `persistent_keepalive_interval` set by
the user counts as traffic) or with the nudge. When the module has ended a cycle and there is
no traffic, the tunnel is silent: a node with a dead server sends nothing, keeps its socket and
falls asleep by idleness.

**The initiation that found the path dead leaves only from the new socket.** The rebind runs in
a goroutine of its own and then sends this very initiation, with the masquerade burst in front
of it on AWG. If it went out on the old socket as well, the server would answer the first of the
two, to an address nobody listens on, and drop the second as a repeat — and the client would
lose ~5 s ([#70](https://github.com/Leadaxe/sing-box-lx/issues/70)).

**The nudge starts the handshake anew.** A peer whose session is dead drops its keys and the
initiation that is out (`Peer.Restart`) and sends a new one at once, past the limit of one per
5 s: the previous one left on the closed socket.

**A link that fell asleep or closed meanwhile** is left alone: nothing is sent and nothing is
logged.

**If the socket did not open**, the core writes an error, the initiation is dropped, and the tunnel
stays without a socket until the next rebind: a network change or the next trigger, not earlier than in 90 s. With `retry`
the next repetition tries again in 5 s, so the line in the log is debug, not an error.

**Who it is enabled for.** All WG/AWG endpoints of the core. Tailscale has its own transport in
`sing-tailscale` and does not pass through this link; on the 1.14 line the mechanism had to be
off for it by a separate switch, because its magicsock did not survive a rebind
([#66](https://github.com/Leadaxe/sing-box-lx/issues/66)).

The contract (invariants of the whole mechanism; the window of item 4 is of the three triggers only):

1. **The outgoing port changes.** If `listen_port` is not set by the user,
   the recreated socket gets a new ephemeral port (a new 5-tuple).
   An explicitly set `listen_port` is kept — self-healing by a port change is impossible
   in that case, which is documented.
2. **Passivity.** In the healthy, sleeping and closed states the mechanism has
   no cost: no new goroutines, no timers, no traffic, no allocations.
   `retry`, `early` and `late` are checked when an initiation is about to leave; the nudge
   fires only on an external call and does not block the caller (the work is
   in one goroutine per call, the gomobile thread is released at once).
3. **Both paths.** A direct node and a node with `detour` recover by the same
   mechanism; on the detour path a new socket means a new dial through the detour chain.
4. **Flapping is excluded, the window is shared.** `retry` changes the port no more than once per repetition and does not take the window. For the triggers — no more than one socket recreation per
   endpoint per 90 s — a shared debounce for all three
   triggers: an early rebind at about the 15th second suppresses the late one
   of the same series; a storm of broadcasts on the native side gives no
   more than one rebind per window. A repeat firing requires a new proven failure.
5. **Compatibility with sleep ([ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)).**
   No trigger wakes sleeping nodes or interferes with falling asleep: for a sleeping node
   the timers are stopped (`retry`, `early` and `late` are unreachable), the nudge skips
   idle-asleep/torn-down/non-started endpoints; a closed or suspended
   link is not reopened.
6. **Observability.** A firing leaves a debug line of the endpoint in the core log:
   `rebound socket for self-heal (trigger=retry|early|late|nudge, fresh port=true|false)`, one per repetition with `retry`; a failure is an
   error, debug with `retry`: `rebind for self-heal (trigger=…): …`. The end of a cycle is a line of the module:
   the warning `handshake timed out after N attempts, queued packets dropped: M` when packets were waiting,
   the debug line `handshake timed out after N attempts` when none were. The mark
   `trigger=giveup, no traffic` is of the 1.14 line and of 1.15 up to rc.11.
7. **The config is not extended.** `retry`, `early` and `late` are always on;
   the only new surface is the libbox API method for the nudge
   (not a config knob; an uncalled method does not change behaviour).

## Rebase cost (§3.1a3)

- `transport/wireguard/link_heal_lx.go` — our file: the triggers, the count of attempts, the
  rebind. It is called from one place of our link (`linkPeer.SendInitiation` in `link_lx.go`).
- `protocol/wireguard/endpoint_rebind_lx.go` — our file: `RebindStale()` with the sleep gates.
- The module `sing-wireguard` and the upstream part of `protocol/wireguard/endpoint.go` carry nothing
  for this task: `Rebind`, `Peer.Active` and `Peer.Restart` are upstream's.
- `experimental/libbox/command_server_rebind_lx.go` — a new file, a method on the
  existing `CommandServer` type; the upstream libbox files are not touched,
  §3.6 is not involved (a direct gomobile method, like upstream `ResetNetwork()`,
  without `.proto`).

## Acceptance criteria

The 1.15 line, tests of [`link_lx_test.go`](../../../transport/wireguard/link_lx_test.go) and
[`endpoint_rebind_lx_test.go`](../../../protocol/wireguard/endpoint_rebind_lx_test.go):

- [x] the server is silent to the first port of the node — the handshake is made with the second initiation, to two
      ports — with the third, all ports differ; plain WireGuard and AWG (`TestRetryFromFreshPort`)
- [x] a server that is off: as many initiations as before, each from its own port, one line in the log per repetition,
      then silence (`TestRetryFromFreshPortEnds`)
- [x] two peers without an answer change the port together (`TestRetryFromFreshPortShared`); an initiation waiting for the
      name of the server keeps its socket (`TestRetryKeepsLookup`)
- [x] a server under load: the second initiation comes from the same port with the cookie, the handshake is made — WireGuard and AWG
      (`TestRetryWithCookie`), WARP with `profile` (`TestWARPProfileCookie`); the port is held for one repetition (`TestCookieHoldsPortOnce`)
- [x] a `detour`, a configured port, a live session of another peer: the socket is reopened ahead of the fourth initiation,
      once per window, the initiation is not doubled (`TestSelfHealAfterThree`)
- [x] repetitions during a sleep, a wake, a network change and the close, under `-race` (`TestRetryFromFreshPortRaces`)
- [x] with `profile` of WARP the count of the initiations with the tag goes on over the changes of the port
      (`TestWARPProfileFreshPorts`)
- [x] the nudge heals a dead session at once, leaves a live one and a suspended link alone
      (`TestRebindIfSessionStale`); a self-heal that meets a link just suspended sends and logs
      nothing (`TestSelfHealSuspended`)
- [x] one packet to a server that is off: the initiations end within 100 s and nothing leaves for an hour,
      the next packet starts them again; with a persistent keepalive they go on
      (`TestSilentWithoutTraffic`, plain and AWG, on a fake clock)
- [x] a sleeping, stopped, closing or torn-down endpoint is a no-op and is not woken
      (`TestRebindStale_*`)
- [ ] no test of their own: `late` and the shared debounce across the triggers

The 1.14 line, tests of the fork `wireguard-go`:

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
- The `tailscale` endpoint: its sockets are managed by its own library (see "Who it is enabled for").
- The server side (the fork is client-first).

## Removal condition (a HOTFIXES duty)

`retry`, `early` and `late`: remove when `sing-wireguard` itself reopens the socket after a failed
handshake cycle (watch the `giveUp` branch of `tick` in `timers.go` on submodule bumps). The
nudge: remove when upstream provides its own wake API of equivalent power (a rebind of stale
sessions on an external event).
