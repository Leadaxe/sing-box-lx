# SPEC: 020 — MULTI_WG_IDLE_BUFFER_HEAT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | D (done) — verified live (desktop + Android device) and by unit tests |
| Build tag | `with_lx_idle_suspend` (mobile-only, in the AAR; not in desktop/CLI) |
| Feature flag | `lx.wg.idle.suspend: "<duration>"` (absent/`0` = off); before [SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) the keys lived in `route` as `lx_idle_*` (aliases removed 2026-11-02), then flat in `lx.wg` (until 2026-11-23, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §2.1) — the `lx_idle_*` names below are historical: `lx_idle_suspend` = `lx.wg.idle.suspend`, `lx_idle_suspend_reachable` = `lx.wg.idle.suspend_reachable`, `lx_idle_teardown` = `lx.wg.idle.teardown` |

On Android idle WG/AWG endpoints heat the device and hold memory. The `lx_idle_suspend` feature puts to sleep an endpoint that is unreachable from the active routing tree and idle for longer than a threshold: its socket is closed and its timers stop, the session keys stay. Wake-up is lazy, on the next dial through the endpoint, and needs no handshake while the session is younger than 180 s. An optional second threshold `lx_idle_suspend_reachable` also puts reachable endpoints to sleep after a longer idle window (see "Configuration"). The third level, `lx_idle_teardown`, frees everything but the config.

The text describes the 1.15 line, where WireGuard is `sing-wireguard` ([SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The measurements were taken on the 1.14 line, on `wireguard-go` and gVisor; none has been repeated on the new library.

The root cause of the heating and the heap A/B are in [RESEARCH.md](RESEARCH.md). The chronology (the bug found, the rejected alternatives, the evolution of the paths) is in [HISTORY.md](HISTORY.md).

## Contents

- [What this is](#what-this-is)
- [Architecture](#architecture)
- [The full model of operation — states, gates, timelines](#the-full-model-of-operation--states-gates-timelines)
- [The sleep and wake mechanism](#the-sleep-and-wake-mechanism)
- [What it relies on in sing-wireguard](#what-it-relies-on-in-sing-wireguard)
- [Configuration](#configuration)
- [Invariant: interaction with pause.Manager (screen off / network change)](#invariant-interaction-with-pausemanager-screen-off--network-change)
- [Invariant: a stopped endpoint is not brought up](#invariant-a-stopped-endpoint-is-not-brought-up)
- [Files](#files)
- [Verified](#verified)
- [Third level — `lx_idle_teardown` (netstack teardown, Tier B)](#third-level--lx_idle_teardown-netstack-teardown-tier-b)
- [Deferred (deliberately)](#deferred-deliberately)
- [Battery measurement (batterystats)](#battery-measurement-batterystats)
- [Path A (keys-safe / reduced-bind wake) is rejected](#path-a-keys-safe--reduced-bind-wake-is-rejected)
- [Accepted costs](#accepted-costs)

---

## What this is

Before the feature the core on Android heated up and pinned the CPU: every live WG/AWG endpoint ran 24/7 regardless of traffic. With N endpoints, all N held (the 1.14 line, `wireguard-go`):
- **recv workers** with their `bufsArrs` (`make([]*[65535]byte, BatchSize)`) — at `BatchSize=128` this is ~8 MB/worker, 2 workers/device. They give the main part of the GC-scan heating (heap A/B, [RESEARCH.md](RESEARCH.md)).
- **per-peer timers** (keepalive, handshake retransmit) + the junk machinery for AWG — they wake the radio and burn CPU/battery while idle.
- a userspace **network stack** per endpoint (gVisor `stack.Stack`; on the 1.15 line `tun.Go` of sing-tun).

On the 1.15 line there are no 128-buffer batches. An awake endpoint holds the timers, the network stack, the WireGuard device with its encryption workers, and its sockets. On Linux and Android an open socket with UDP GRO holds one receive buffer of 64 KiB; under a burst their number doubles up to 16 and does not go down until the socket is closed ([`batch_linux.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/batch_linux.go)), so up to 1 MiB per socket. A tunnel without `detour` listens on two sockets, IPv4 and IPv6. This is read from the code, not measured.

Before the feature the core had only the global pause (screen off, shuts down all) and a full `Close()`. Idle nodes did not sleep selectively.

## Architecture

Three parts: (1) the reachability model — who is reachable right now; (2) publication and events — recomputed only when the tree changes; (3) the endpoint side — idle accounting, sleep and wake.

### Layer 1 — the reachability model

An endpoint is reachable if traffic can reach it right now. On the 1.15 line the reachable set is computed by
upstream: `ReferenceManager` (`route/reference.go`, the commit "Improve idle connection management"). The fork has no walk of its own.

**Upstream seeds:**
- **final**: `outboundManager.Default()`, unless it is shadowed by a rule that always matches.
- **Rules**: the targets of `route`/`bypass`, with the clash mode taken into account — a rule of an inactive mode gives no seed.
- **DNS**: the servers DNS rules lead to, the default server, the node resolvers; their `detour`.
- **Inbounds, services, HTTP clients**: everything that declares `References()`.
- **An endpoint without `on_demand`**: a seed for itself — it runs regardless of references.

**Walk down:** for a group — `References()` (selector: the current choice; urltest: the selected TCP/UDP and
the whole `balancer` pool, [SPEC 109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109)), for the rest — `Dependencies()` (the `detour` chain, chain positions).

**Our seam — three lines in `update()`:**

| Seam | Why |
|---|---|
| A WG/AWG endpoint under `lx.wg` does not become a seed for itself (`selfSuspendingLx`) | Otherwise every such node is always reachable, and the threshold for unreachable ones would never fire. It is reachable only through the tree. Applies when `idle_suspend`, `lazy_build` or `build_max` is set |
| A snapshot of the seeds on the routing side (`manualSeedsLx`) | The [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) edge classes |
| `publishLx` at the end of `update()` | Hands the set and the edge counters to the router |

**The [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) edge counters** (`countSelectionRefs` in `route/reference_lx.go`) are derived from the finished
set in one pass, without a descent: a seed on the routing side and a selector's choice are a manual edge;
urltest references, `detour`, a chain position are auto. The weight is not inherited. A reachable tag without a single edge
(a seed from DNS, an inbound, a service) gets one auto edge.

**In urltest a dial wakes, the idle tick puts to sleep.** A health-check probe goes through the node's `DialContext` — that is, an ordinary dial. The same lazy wake on a dial that serves traffic wakes a sleeping node for a probe. A node in the pool is probed every `interval` → it is not idle → it is not suspended; a node that dropped out of the pool is no longer probed → it will sit idle > threshold → the tick suspends it. A probe does not put the node back to sleep by itself — that is the tick's job, by timeout.

**Gating probes by group reachability.** Probes of an unreachable group have a cost too: after the selector moves away from a urltest group, its ticker would keep probing until `idle_timeout` (default 30m = 10 cycles over N nodes), each probe waking the sleeping members for nothing. So `loopCheck` asks `adapter.ReachabilityReporter` (the Router, from ctx) before a probe: an unreachable group skips the probe cycle (the ticker is alive, `idle_timeout` will stop it; returning traffic via `Touch` — or the return of reachability — resumes probes immediately). With the feature off (`lx_idle_suspend: 0`) or without the build tag the reporter answers `true` for everything — the gate does not interfere, the behavior is bit-for-bit upstream. The cost: the history of an unreachable group goes stale, and the first selection after the return is made from stale history, as after `idle_timeout`.

**Differences from the walk of the 1.14 line.** There are more seeds (clash mode, inbounds, services, HTTP clients);
a DNS server that no rule leads to is not a seed (previously any one was).

### Layer 2 — publication and events

The recomputation is started by upstream: `ReferenceManager` is subscribed to updates of `urltest.HistoryStorage`, to a change of
the clash mode, to device pause and wake-up; the computation runs in its goroutine, not on the dial path.

| Event | Who notifies |
|---|---|
| `Selector.SelectOutbound` | upstream: `history.NotifyUpdated` right after the atomic `Swap`, only on a real change of the choice |
| a urltest selection, including the first one | upstream |
| rebuild of the `balancer` pool | `balancer.onChange` → `history.NotifyUpdated` (our code, [SPEC 019](../019-URLTEST/SPEC.md)) |
| a selection moved by the [SPEC 054](../019-URLTEST/HISTORY.md#task-054) penalty | `history.NotifyUpdated` (our code) |
| config reload | a new Box, a new manager |

The result is `referenceSnapshotLx` in `Router.referenceLx` (`atomic.Pointer`). The tick reads it and makes
one idle comparison per endpoint. Before the first publication (the first `update()` is moved out of start,
[SPEC 136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md)) the tick puts nothing to sleep, and `OutboundReachable` answers `true`.

**`on_demand` and our layer — one owner of the device.** Upstream puts an `on_demand` node to sleep as soon as
its reference is gone or the device goes into pause (`SetKeepIdleConnections`), and wakes it from its own dial,
listen and packet paths. Upstream's calls act on the link past our accounting, so in the endpoint both
go through it ([`endpoint_ondemand_lx.go`](../../../protocol/wireguard/endpoint_ondemand_lx.go)):

| Upstream call | What happens |
|---|---|
| `SetKeepIdleConnections(false)` | The node falls asleep without the threshold, but not under live traffic: an open TCP connection, a dial in flight or 4096 bytes and more since the previous decision put the sleep off, and it is tried again every 30 s until `on_demand` takes the request back. A build puts it off the same way. The sleep goes through our accounting: `asleep`, the freeing clock, a ceiling notification. A listening or switched-off node is not touched |
| `SetKeepIdleConnections(true)` | Only what `on_demand` itself put to sleep is woken; any other wake ends that sleep. A node that fell asleep by the threshold or is not built waits for traffic; a switched-off one waits for the switch. Switched on while `on_demand` wants it asleep, a node stays asleep: `on_demand` asks once and would not ask again |
| Wake-up by traffic: a dial, a routed packet (`WritePackets`), a dial through a selected peer (`peerStack.prepare` in [`peer.go`](../../../protocol/wireguard/peer.go)) | Goes through `resumeOnDial`: the state is cleared together with the opening of the socket. A switched-off node is not woken, a freed one is built through the ceiling |

The last row closes a hole of the first 1.15 builds: a routed packet brought a suspended device up
inside the transport, the node ran in the `asleep` state, and the tick, which suspends only on the
"awake → asleep" transition, no longer suspended it; a node switched off by hand ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)) was woken the same way.

`on_demand: true` and the `lx.wg` keys combine: an `on_demand` node falls asleep as soon as its reference is gone and nothing live runs through it,
the rest by the thresholds; freeing, lazy build and the ceiling apply to all.

### Layer 3 — the endpoint side (idle accounting, sleep and wake)

The state is the structure `lifecycleLx` in [`endpoint_start_lx.go`](../../../protocol/wireguard/endpoint_start_lx.go), embedded in the endpoint:
- `lastActivity atomic.Int64` (unix-nanos) — stamped in PostStart (the base mark) and on every entry into a dial.
- `IdleSince() time.Duration`, `idleAsleep atomic.Bool` (true while asleep due to idleness; a stopped or closed endpoint has `started=false` without `idleAsleep`), `resumeMu sync.Mutex` (serializes the tick's "put to sleep" against a dial's "wake" and against `Close`).
- `listenMode bool` — an endpoint with `listen_port` (incoming peers) is never suspended: it has no dial path that would wake it.
- `lastTransferSum uint64` — the rx+tx of all peers seen by the previous tick decision (only under `resumeMu`).

**`SuspendIfIdle(reachable, threshold, reachableThreshold)`** — the tick's decision (entirely under `resumeMu`):
```
if disabled or building: exit                   // switched off by hand; a rebuild is running
if listenMode: exit                             // no wake-up path
eff = threshold
if reachable:
    if reachableThreshold <= 0: exit            // reachable ones are left alone by default
    eff = reachableThreshold                    // opt-in long window
if IdleSince() < eff: exit
if !started.Load(): exit                        // already down (asleep / not started / closed)
if tunnel.ActiveTCPFlows() > 0: exit            // live TCP flows in the stack (no stamp)
delta = tunnel.TransferTotals() - lastTransferSum     // rx+tx of the peers, candidates only
lastTransferSum += delta
if delta >= 4096:                               // real (non-TCP) traffic of established flows
    stampActivity(); exit
idleAsleep.Store(true)
if nodeSockets > 0 or                           // another WG/AWG node keeps a socket through this one (SPEC 210)
   dialsInFlight > 0 or IdleSince() < eff:      // a dial entered since the first look
    idleAsleep.Store(false); exit
started.Store(false)
tunnel.Suspend()                                // the socket closes, the timers stop
log INFO "lx idle: suspend <tag>"               // edge-triggered
```

The second look closes the race with a dial that entered while the gates below were being computed. A dial raises `dialsInFlight` and stamps its activity **before** it reads `idleAsleep`, the tick raises `idleAsleep` **before** it reads them: either the tick sees the dial and stays off, or the dial sees the sleep, waits for `resumeMu` and wakes the endpoint. The transition is one function for the tick, the manual switch ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)) and the build budget ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)): `fallAsleepLocked`.

**The live-traffic gates** do not let an endpoint with live traffic be shut down. Dials alone are not enough to count activity: the data of an established connection goes app→conn→netstack→device without entering the protocol Endpoint. Without the gates an endpoint with a live download that fell out of the active tree (the selector moved away, the pool was rebuilt) would be shut down in the middle of the transfer despite `interrupt_exist_connections=false`. There are two gates, both outside the hot path (only for suspend candidates):
1. **`ActiveTCPFlows()`** — the number of TCP connections that end in the tunnel's stack: an exact sign of live flows (downloads, push sockets), immune to WG keepalive/rekey. Without a stamp — as soon as the last flow closes, the endpoint is idle again. The `tun.Go` stack keeps no such counter, so the endpoint counts itself ([`flows_lx.go`](../../../protocol/wireguard/flows_lx.go)): a dial through it (+1 on success, −1 on the first `Close`) and a connection a peer opens into it (+1 when the stack hands it to the handler, −1 when the handler reports it closed). A connection the far side has finished but the owner has not closed yet still counts (errs towards staying awake). A tun flow the router forwards to the endpoint packet by packet (pre-match `PreMatchFlow`: no `sniff` or other rule that needs the stream before the route) never ends in the stack and is not counted. Each packet it sends stamps the activity, so it is protected only while it is not silent in both directions for longer than the threshold. A dial through a system interface (`system: true`) is not counted either. The same gate guards the build budget's eviction ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)).
2. **A threshold on the counter delta** (`delta >= 4096` bytes between decisions) — for non-TCP traffic (QUIC/UDP flows). A "the counters moved" check is not enough: keepalive (32 B/interval) and periodic rekey (~240 B/~2 min) move rx/tx constantly, and a peer with `persistent_keepalive` would never fall asleep, its keepalive timers would go on waking the radio. This noise does not reach the threshold, a live flow exceeds it at once. The cost: a silent QUIC flow (rare pings) will not reach the threshold and will be put to sleep; QUIC re-establishes or migrates, the case is accepted.

**The socket of another node** is neither of the two: a WG/AWG node above, with a `detour` here, dials once and then sends a few bytes, so both gates miss it. The endpoint counts such sockets and does not fall asleep under them: [the lower node of a chain does not sleep under a live upper one](../210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md).

**`resumeOnDial()`** — at the start of every dial:
```
stampActivity()                          // always, before idleAsleep is read
if disabled or closing: return false     // checked again under the lock
if !idleAsleep: return started           // fast path
under resumeMu:
    if torndown: rebuild                  // see the third level
    if tunnel.Resume() returned an error: // the socket did not open
        log ERROR "lx idle: wake <tag> failed"
        return false                      // flags not touched → the next dial retries
    started.Store(true); idleAsleep.Store(false)
    log INFO "lx idle: wake <tag> by=dial"; return true
```

**A `Resume()` error must leave the sleep flags untouched.** `Resume` opens the socket (`Link.Start` in [`link.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/link.go)) and fails when it cannot: a network change at the moment of wake-up, the protect callback refused the fd. The link then stays stopped: no socket, the peers do not send. If the layer above had set `started=true`, the endpoint would remain marked alive over a stopped link forever: the fast path returns `started` and the link is no longer started, `Rebind` from `InterfaceUpdated` does nothing on a stopped link, and the handshake timers on which the self-healing of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) rests are stopped together with the peers. Every dial would end by its timeout ([SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md)), and only a restart would cure it. Keeping `idleAsleep=true` turns this into an ordinary retry: the next dial opens the socket again, and as soon as it opens the endpoint revives by itself. The `torndown` branch is built the same way (see "Wake-up (rebuild-on-dial)"). A tunnel with `detour` opens its socket with the first datagram, so its `Resume` does not fail there.

While the network is paused `Resume` opens nothing and succeeds: the endpoint counts as awake, and the socket opens when the network returns.

For domain destinations `DialContext`/`ListenPacket` first resolve through `dnsRouter` and only then call `resumeOnDial` — a failed DNS lookup does not wake the node in vain (a DNS detour through the endpoint itself is safe: it re-enters `DialContext` already with an IP and wakes it by itself).

An endpoint's `Close()` takes `resumeMu` and clears the flags before it releases the tunnel: the box closes endpoints earlier than the Router stops the tick — without the mutex the tick's decision would race with the teardown.

Logging is edge-triggered — a line only inside a successful CAS. A suspend↔wake pair in the log is a flap signal.

## The full model of operation — states, gates, timelines

> 📖 [docs-lx/lx-energy.md](../../../docs-lx/lx-energy.md) — a guide with configuration recipes. Here is the model for the core developer.

### Endpoint states

A WG/AWG endpoint has two flags (`started`, `idleAsleep`) and four reachable states:

```mermaid
stateDiagram-v2
    direction LR
    AWAKE: AWAKE (started=true, idleAsleep=false) — the socket is open, the timers run
    IDLE_ASLEEP: IDLE-ASLEEP (started=false, idleAsleep=true) — the socket is closed, the keys are kept
    IDLE_TORNDOWN: IDLE-TORNDOWN (idleAsleep=true, torndown=true) — no device, no network stack
    CLOSED: CLOSED (started=false, idleAsleep=false)

    [*] --> AWAKE: PostStart (stampActivity)
    AWAKE --> IDLE_ASLEEP: tick - SuspendIfIdle (all gates passed)
    IDLE_ASLEEP --> IDLE_TORNDOWN: tick - asleep longer than lx_idle_teardown
    IDLE_ASLEEP --> AWAKE: dial - resumeOnDial (a handshake only for a session older than 180 s)
    IDLE_ASLEEP --> IDLE_ASLEEP: dial - the socket did not open - flags held, the dial does not pass
    IDLE_TORNDOWN --> AWAKE: dial - rebuild (~0.5-1 s, measured on 1.14)
    AWAKE --> CLOSED: Close (under resumeMu)
    IDLE_ASLEEP --> CLOSED: Close
    IDLE_TORNDOWN --> CLOSED: Close (idempotent, there is no tunnel already)
```

Transition invariants:
- **IDLE-ASLEEP → AWAKE** is done only by a dial. The return of the network and a network change do not bring the endpoint up: they check the flag `idle`. The exception is what `on_demand` itself put to sleep. A dial does not wake a manually disabled endpoint ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)): `resumeOnDial` checks `disabled` first.
- **The transition to AWAKE happens only on a successful `Resume()`.** If the socket did not open, the endpoint stays in IDLE-ASLEEP, and the dial gets "unavailable"; the next dial retries. Marking an endpoint alive over a stopped link is irreversible: no mechanism (neither `InterfaceUpdated` nor the self-healing of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)) will bring it back, only a restart.
- **A stopped endpoint** (`started=false` without `idleAsleep`: not started or closed) is not brought up by a dial: `resumeOnDial` returns `started` (false) on the fast path, the tick exits on `!started`.
- All transitions (`Suspend`/`Resume`/`Teardown`/`Rebuild`/`Close`) are serialized by `resumeMu`. The one exception is the shutdown pre-pass of [SPEC 030](../030-FAST_BOX_SHUTDOWN/SPEC.md), it suspends without this lock.

### The tick's decision — the `SuspendIfIdle` gate chain

```mermaid
flowchart TD
    T[tick: every max of its threshold/2, 5s\npause-aware] --> R{"reachable[tag]?\n(reachability cache)"}
    R -- no --> W1[window = lx_idle_suspend]
    R -- yes --> RT{lx_idle_suspend_reachable > 0?}
    RT -- no --> OUT1([exit: a reachable one is not shut down])
    RT -- yes --> W2[window = lx_idle_suspend_reachable]
    W1 --> LM{listen_port endpoint?}
    W2 --> LM
    LM -- yes --> OUT2([exit: nobody to wake it])
    LM -- no --> IDLE{"IdleSince() >= window?\n(clock = last dial)"}
    IDLE -- no --> OUT3([exit: too early])
    IDLE -- yes --> ST{started?}
    ST -- no --> OUT4([exit: already down - asleep/closed])
    ST -- yes --> TCP{"ActiveTCPFlows() > 0?\n(live TCP in the stack)"}
    TCP -- yes --> OUT5([exit: live TCP flows])
    TCP -- no --> DELTA{"delta rx+tx >= 4096 B\nsince the last decision?"}
    DELTA -- yes --> STAMP[stampActivity - reset the clock] --> OUT6([exit: live UDP/QUIC traffic])
    DELTA -- no --> CAS["idleAsleep=true, no dial entered\nstarted=false\ntunnel.Suspend()"]
    CAS --> LOG[log: lx idle suspend]
```

Notes on the gates:
- The order is cheap→expensive: a map lookup and atomics before the counters of the tunnel. Gates 5–6 (TCP/delta) are executed only for real suspend candidates — outside the hot path.
- **The TCP gate without a stamp**: when the last flow closes, the endpoint is a candidate again already on the next tick.
- **The 4096 B threshold** separates a live flow from keepalive/rekey noise (32 B/interval + ~240 B/~2 min): a peer with `persistent_keepalive` falls asleep (silencing its timers is the goal of the feature), a silent QUIC flow falls asleep too, that is the accepted cost.

### The night timeline (the canonical scenario)

Config: `balancer` pool=3, `interval=15m`, `idle_timeout=30m`, `lx_idle_suspend=30s`, `lx_idle_suspend_reachable=30m`.

```
T=0        the last user dial (Touch updated the group's lastActive)
T=0..30m   probe tail: the group ticker is alive (Since(lastActive) <= idle_timeout),
           the probes at T=15m, T=30m dial the pool members -> their IdleSince is reset
T~45m      loopCheck tick: Since(lastActive)=45m > 30m -> the ticker goes out (no more probes)
T~60m      IdleSince of the pool members (from the last probe at T=30m) > reachable(30m)
           -> the tick puts all 3 nodes to sleep: sockets closed, timers silent, the radio sleeps
...night... complete silence: no probes, no keepalive, no sockets
MORNING    the first dial: pick -> slot -> resumeOnDial wakes one node (the session is long dead: +1 handshake);
           Touch starts the ticker; loopCheck does an immediate re-test (lastActive is old)
           -> the pool/selection is refreshed with fresh measurements within seconds
```

A probe cannot wake a node that is falling asleep: probes go silent at `T = idle_timeout`, the sleep of reachable nodes comes no earlier than `T = last probe + reachable`; with `reachable >= idle_timeout` there are no probes left by the time of sleep. The hard validation is only `reachable >= lx_idle_suspend`; `>= idle_timeout` is a recommendation to the config (a violation = 1–2 flap cycles in the tail, not a breakage).

### Who wakes and who silences whom — the summary matrix

| Event | Sleeping (idle) endpoint | The group's probe ticker |
|---|---|---|
| A traffic dial through the endpoint | **wakes** (`resumeOnDial`) | `Touch` starts/keeps |
| A urltest probe (it is a dial) | **wakes** — that is why probes are gated | — |
| Screen on / network change (pause-wake) | does not wake (the `idle` flag) | pause-registered: resumes |
| the group's `idle_timeout` | — | **shuts it down for good** (until Touch) |
| The group is unreachable (the SPEC 020 gate) | — | cycles are skipped (the ticker is alive) |
| A manual test (force) | wakes everyone it probes | — |

## The sleep and wake mechanism

The steps are in [`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) (`tunnelOpsLx`), on top of `Link` of the module.

**Falling asleep** (`Suspend`): the peers stop — timers off, the queued packets are dropped, the initiation that is out is forgotten, the send and receive goroutines of the peers exit — and the socket is closed together with its receive buffers.

**Waking** (`Resume`): a new socket on a new port (an endpoint with `listen_port` keeps its port; idleness does not put it to sleep, the manual switch does). What happens next depends on the keys:

| At the moment of wake-up | What goes out |
|---|---|
| The session is younger than 180 s | A keepalive at once: the server learns the new address, traffic flows without a handshake |
| The session is older | A handshake at once, without waiting for the first packet; the first packet waits for it, ~1 RTT plus on AWG the whole masquerade burst |
| There was no session | A handshake with the first packet, as on a cold start |

The age is counted by the wall clock, so the sleep of the device counts too. On AWG 3.x the limit is the upper bound of `reject_after_time`.

If the server does not take the old session from the new address, the WARP refusal starts a handshake at once ([SPEC 195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md)); under silence the module's own timer does it 15 s after the first unanswered packet.

**What survives the sleep:** the session keys, the WireGuard device with its encryption workers, the network stack, the traffic counters. The third level frees them (see § "Third level").

On the 1.14 line `device.Down()` wiped the keys, and every wake cost a handshake: +14–21 ms on a near server (≈ 3 RTT), a one-time ~+450 ms on the first packet at an RTT of ~150 ms (latency only, throughput does not suffer). On 1.15 this price remains for a session older than 180 s.

## What it relies on in sing-wireguard

- `Link.Suspend` / `Start` / `Close` of [`udp/link.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/link.go). Upstream's own `on_demand` stands on the first two.
- `Device.Suspend` stops the peers without wiping their keys (`stop(false)` in [`peer.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/peer.go)); the keys go only when the device is closed, or three key lifetimes (540 s) after the handshake while the endpoint is awake.
- `Peer.start` arms an immediate keepalive for a peer that had a session. This is what makes the server learn the new address.
- `Link.Rebind` does nothing on a stopped link: a network change does not wake a sleeping endpoint.

## Configuration

```jsonc
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",                 // idle threshold of unreachable ones; "0"/absent = the feature is off
      "suspend_reachable": "5m",        // optional: idle threshold of reachable ones; "0"/absent = reachable ones are not suspended
      "teardown": "5m"                  // optional: how long to sleep before a full teardown (Close);
                                        //   default = suspend_reachable; "0" = no teardown
    }
  }
}
```

- The fields `option.LXWGIdleOptions.Suspend` / `SuspendReachable badoption.Duration` / `Teardown *badoption.Duration` in [`option/lx.go`](../../../option/lx.go) ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)).
- **`lx_idle_teardown`** — the third level (netstack teardown), see §"Third level". The count starts from falling asleep; default = `lx_idle_suspend_reachable`; requires `lx_idle_suspend` to be enabled. The field is a pointer (`*badoption.Duration`), because an explicit `"0"` (no teardown) must differ from absence (inherit the reachable window): with a value type both collapse into one zero, and the kill-switch ceases to exist. The preconditions (`requires lx_idle_suspend`, refusal in a build without the tag) are checked by the presence of the field, not by the size of the window — otherwise an explicit `"0"` would slip past them.
- **`lx_idle_suspend_reachable`** — the threshold for reachable ones: without it the `balancer` pool is alive 24/7 even at zero traffic. A reachable endpoint (a pool member, the selected node, final) that has been idle longer than this window is also put to sleep and lazily woken by the next dial (with a window over 180 s that is ~1 handshake RTT on the first packet — so the window must be larger than the main threshold: the wake cost is paid on every "cold" visit). Validation: requires `lx_idle_suspend`; must be `>= lx_idle_suspend`; the recommendation is `>= idle_timeout` of all urltest groups above the endpoint (the probes have already died by the time of sleep, otherwise a probe flap). The live-traffic gates protect live connections through a reachable endpoint from being shut down.
- **Build tag `with_lx_idle_suspend` (mobile-only).** The tick is compiled only with the tag; it is added to the mobile AAR (`LX_FFI_TAGS_ADD` in [`Makefile.lx`](../../../Makefile.lx)), not to the desktop `LX_TAGS` (the feature is meant for a phone with a dozen idle nodes). A binary without the tag that receives a config with an effective `lx.wg.idle` key starts and logs one warning that the block is ignored ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §3). The gate is `startIdleSuspend` ([`route/reachability_lx.go`](../../../route/reachability_lx.go) / the stub [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go)). The dial hot path (`resumeOnDial`) is not split (without the tag there is no tick, `idleAsleep` is set only by `on_demand` and the manual switch).
- **By default (absent/`0`) — off** (kill-switch): the tick does not start, zero overhead. Orthogonal to the build tag.
- The tick period: `max(threshold / idleTickDivisor, idleTickFloor)` = `max(XX/2, 5s)` (constants in [`route/reachability_lx.go`](../../../route/reachability_lx.go)). The period is counted from the main threshold; the reachable threshold is caught with the same step (the delay is at most half a tick).
- **The tick is pause-aware**: the ticker is registered in `pause.Manager` (`pause.RegisterTicker`, like the urltest ticker) — when the device is paused (screen off / no network) the tick is silent. A network pause closes the sockets of all endpoints by itself; a device pause does not (upstream `6364d9a5f`), except for `on_demand` nodes. The stop channel is passed to the tick goroutine as a parameter (Close closes it and nils the field; rereading the field from the loop was a race: a nil channel blocks forever — a goroutine and ticker leak).

| `lx_idle_suspend` | tick period |
|---|---|
| `30s` | 15s |
| `60s` | 30s |
| `8s` | 5s (floor) |
| `0` | the tick is not started |

## Invariant: interaction with pause.Manager (screen off / network change)

Upstream's pause handler closes the socket when the network is gone and opens it when the network returns (`updateNetworkPause` in [`endpoint.go`](../../../protocol/wireguard/endpoint.go)). An unconditional opening would bring sleeping endpoints up past the state machine: the protocol flags stay `started=false`, `SuspendIfIdle` exits forever on `!started`, and an unreachable endpoint gets no dials — a single wifi↔cellular cycle cancelled the saving on all sleeping endpoints until a restart.

So the endpoint holds the flag `idle` (set by `Suspend()`, cleared by `Resume()`), and the handler opens the socket only without it. Whoever put it to sleep wakes it: idle-suspend through `resumeOnDial`.

**A session does not outlive its network.** The module keeps the keys through a suspend and goes on in the old session afterwards. A server that takes a session only where its handshake came from (one address with many machines behind it, as WARP) may say nothing to that, and the module starts a handshake only 15 seconds after the first unanswered packet. So a pause of the network and a change of the interface under a sleeping endpoint are counted at the event itself (`networkLosses`), and the link drops the sessions before it opens again (`openLinkLx`): a pause that ends before its goroutine has run is not lost, nor a wake right after the event. The first packet then starts a handshake, as on the 1.14 line. A sleep without a network change keeps the keys, and so does an awake endpoint whose interface changes without a pause. Tests: `TestNetworkReturn`, `TestReboundSocketKeepsSession`.

**A reopened socket keeps its port.** After a return of the network the socket is opened several times: by the end of the pause and by each interface update, on Android a second one comes about 1.5 seconds after the first. On another port WARP refuses the session made a second earlier, and a new handshake waits for the limit of one in 5 seconds: that was the 15–18 seconds of v1.15.0-lx.1-rc.12 on the emulator. Only the self-heal of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) takes a new port (`RebindFresh`). Where the answer to a handshake under way is lost for certain — a connected socket (`lx.wg.connected_socket` with a server given as an address, and macOS and iOS with one peer), a `detour`, a port that has changed — `Rebind` repeats the initiation, not sooner than 100 ms after the last one; a series of updates makes one repetition, and the moment the handshake gives up does not move. Tests: `TestInterfaceUpdateDuringHandshake`; `TestPortIsKept` and `TestSocketReplaced` in the fork.

**One return of the network opens the socket once.** The network manager announces a return twice, by the end of the pause and by the interface update, milliseconds apart. An initiation that leaves in between and is still resolving the name of the peer when its socket closes fails with `net.ErrClosed`: nothing is sent, nothing is logged, and the module tries again after 5 seconds. So an update that comes within 300 ms of the opening, on the same default interface, does not reopen the socket (`updateFollowsOpenLx`; not behind a `detour`, whose carrier resets its own connections). For any other reopening on the same port an initiation without an answer is repeated a second after it left. Not sooner: a network that has just come up may hold two initiations back and let them go together, the server drops the second, and the answer to the first is no longer taken. On the emulator a repetition after 300 ms cost 1.2 seconds in two returns of four. Tests: `TestReturnOpensSocketOnce`; `TestInitiationCutByRebind` in the fork.

**A packet is not lost with the socket.** On every interface update the box closes the connections, the client sends its DNS query anew at once, and the socket is reopened within a millisecond: the module gave the query to a closed socket, wrote nothing in the log, and the client waited for its timeout, 10 seconds. A send now goes out on the old socket or waits for the new one (`binding.hold`). The replacement waits for the sends under way for 100 ms at most: one that hangs ends with the close of its socket. Not behind a `detour`, where a send may block for long. Tests: `TestDataDuringRebind` and `TestRebindOverStuckSend` in the fork.

**A dial does not run ahead of the socket.** Between the return of the network and the opening of the socket the module drops what it is given, and a DNS query is one packet with a timeout of 10 seconds. A dial in that gap opens the link itself (`awaitLinkLx`). Test: `TestDialAheadOfLink`.

## Invariant: a stopped endpoint is not brought up

A stopped endpoint has `started=false` without `idleAsleep`. idle-suspend leaves it alone without a separate flag:
- `SuspendIfIdle` exits early on `!started` → the tick neither suspends nor tears down a stopped endpoint.
- `resumeOnDial` without `idleAsleep` returns `started` (false) → a dial does not bring it up.

Verified by the unit tests `TestSuspendIfIdle_stoppedNotTouched`, `TestTeardownIfSlept_stoppedNotTornDown`, `TestResumeOnDial_stoppedNotWoken`.

The rule appeared for the AWG detour guard, which shut down an AWG endpoint whose detour chain reached a WG node. The guard was removed from the core on 2026-07-18 together with `SuspendAmneziaWG`: the cause of the hang went away on the new base ([SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md)).

## Files

New (lx-owned):
- [`route/reference_lx.go`](../../../route/reference_lx.go) — no tag: a snapshot of the upstream set, the edge counters, the "not a seed for itself" condition.
- [`route/reachability_lx.go`](../../../route/reachability_lx.go) — `//go:build with_lx_idle_suspend` — the idle tick (pause-registered), `suspendIdleEndpoints`, `startIdleSuspend`/`stopIdleSuspend`, `OutboundReachable`, `SelectionRefs`.
- [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go) — `//go:build !with_lx_idle_suspend` — stubs (a warning and no suspend if the option is set, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §3; `OutboundReachable`→true).
- [`route/reachability_common_lx.go`](../../../route/reachability_common_lx.go) — no tag: `lxWG`, `QuiesceForShutdown`.
- [`protocol/wireguard/endpoint_ondemand_lx.go`](../../../protocol/wireguard/endpoint_ondemand_lx.go) — upstream's `on_demand` through our accounting.
- [`protocol/wireguard/endpoint_idle_lx.go`](../../../protocol/wireguard/endpoint_idle_lx.go) — `SuspendIfIdle`, `TeardownIfSlept`, `resumeOnDial` and the clocks they use.
- [`protocol/wireguard/endpoint_start_lx.go`](../../../protocol/wireguard/endpoint_start_lx.go) — the state (`lifecycleLx`), `Start` against `Close`, `Close` under `resumeMu`.
- [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — the steps: `Suspend()`, `Resume()`, `Teardown()`, `Rebuild()`, `TransferTotals()`, `ActiveTCPFlows()`; the tunnel as a replaceable state.
- [`protocol/wireguard/flows_lx.go`](../../../protocol/wireguard/flows_lx.go) — the count of TCP connections that end in the stack.

Changed:
- [`route/reference.go`](../../../route/reference.go) — three seam lines in `update()`.
- [`option/lx.go`](../../../option/lx.go) — `LXWGIdleOptions` (`Suspend`, `SuspendReachable`, `Teardown`; moved from `option/route.go` by [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)).
- [`route/router.go`](../../../route/router.go) — the tick state (+pause callback), PostStart→`startIdleSuspend()`, stop in Close.
- [`box.go`](../../../box.go) — registration of the Router as `ReachabilityReporter`.
- [`Makefile.lx`](../../../Makefile.lx) — the tag in `LX_FFI_TAGS_ADD` (mobile).
- [`adapter/outbound.go`](../../../adapter/outbound.go) — the interfaces `IdleSuspendable` (3-arg `SuspendIfIdle`), `ReachabilityReporter` (now in `adapter/idle_suspend_lx.go`).
- [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go), [`peer.go`](../../../protocol/wireguard/peer.go) — the DNS lookup before the wake, `resumeOnDial` in the dial and packet entries (without the tag — cheap), the views of the tunnel in place of upstream's fields.
- `protocol/group/urltest.go` — the probe gate by `ReachabilityReporter`, `balancer.onChange` → `history.NotifyUpdated`. `selector.go` no longer has a SPEC 020 seam.

## Verified

The live runs of this section are of the 1.14 line (`wireguard-go`, gVisor).

- **The 1.15 line, `sing-wireguard`**: `TestLiveTunnel` ([`endpoint_live_lx_test.go`](../../../protocol/wireguard/endpoint_live_lx_test.go)) — two endpoints with real stacks over loopback: the flow count on both sides, a sleep and a wake within the life of the session leave the handshake time as it was, after a teardown the rebuilt tunnel starts with a new handshake. `TestTunnelSwap_race`, `TestRebuild_keepsReturnPath`, `TestTeardownIfSlept_*`, `TestOnDemand_*`, `TestPacketWake_goesThroughState`. Not checked: a phone, memory.
- **Unit tests**: the walk (final/detour/selector-Now/urltest pool/cycles/dedup/nested/DNS-detour seeds), the cache (recompute-only-when-dirty, lock-free invalidate), the tick's integration seam (iterating both managers), the endpoint side (idle/threshold/CAS idempotence/guard invariant/dial-versus-tick race/reachable threshold/listenMode/transfer gate), the transport's pause-wake gate, `OutboundReachable` (feature-off→true, cache read), first-selection invalidation, the pool's live health check (`balancePoolFirstLive`: replace-in-slot, dead-keeps-slot, a full pool does not probe outside the pool). Adversarially: breaking the walk (`Now()`→`All()`) fails dedup/dormant; breaking the tick (only `Outbounds()`) fails both-managers.
- **Live desktop** (real nodes): suspend of unreachable ones, wake by dial/probe, selector switch (the old one fell asleep, the new one woke up), the reachability matrix on the production config, the guard invariant, no-flap, kill-switch. Resource A/B (8 nodes suspended): recv workers 16→0, RSS −31%.
- **Android device** (CPH2411, Android 15): a heap A/B on the target platform — `bufsArrs` (`PopulatePools.func3`) 223.93→89.89 MB (−60%, −134 MB), recv workers 18→2. ~8.4 MB/worker, matches the `BatchSize=128` estimate from RESEARCH.md. Artifacts — [ANDROID_RESEARCH](ANDROID_RESEARCH/README.md).
- **Device-verified (2026-07-15, CPH2411, LxBox v2.15.4 + core rc.2)**: the owner confirmed on the device the work of the behavior before and after the revision (suspend/wake/probe semantics, `lx_idle_suspend_reachable` at the client default 5m, passive_check). Promotion of rc.2 → stable v1.14.0-lx.5.
- **Level 3 (`lx_idle_teardown`, v1.14.0-lx.7)** — unit tests: the window from falling asleep (not from a dial), 0=off, awake/guard are not torn down, the guard clears the teardown state, the tick seam (both decisions + the threshold), the default threshold resolver; transport: a teardown→rebuild cycle on a live gVisor stack (+ a repeated cycle), PortAddresses on a torn-down one (cache, no nil panic), carry-over of the L3 return path through rebuild, rollback of a partial rebuild, idempotent Close, a dial error instead of a panic.
- **Level 3 device-verified (2026-07-15, CPH2411, rc.2)**: the cycle suspend(43s)→teardown(slept=5m19s)→rebuild(by=dial) on 3 endpoints, including AWG with junk; the Device goroutines are 0 after teardown and all came back (+2 recv workers) after the rebuild; the node is alive through the new netstack (161–252 ms). The timings matched the model. Promotion of rc.2 → stable v1.14.0-lx.7. Details and the RAM correction (the global `buf` pool holds 63% of the heap and survives Close by design — the teardown gain = the netstack, noticeable with many nodes) — [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.md).

The details of the runs — [TEST_PLAN](TEST_PLAN_idle_suspend.md).

## Third level — `lx_idle_teardown` (netstack teardown, Tier B)

Sleep does not free everything: the socket and its buffers are released, the timers are silent, while the network stack (~5.9 MB/device, measured on gVisor, 1.14) stays alive together with the WireGuard device and its workers. The third threshold frees them too.

### The count and the default

`lx_idle_teardown` is counted from the moment of falling asleep (the transition to IDLE-ASLEEP), not from the last dial — so the threshold does not depend on which of the two windows the node fell asleep by, and means the time asleep.

Three distinguishable states:

| Value | Meaning |
|----------|-------|
| absent | inherits `lx_idle_suspend_reachable` (and if that is not set either — there is no teardown) |
| `"0"` | **teardown is off**: nodes stay merely suspended, waking costs ~1 RTT instead of a rebuild |
| `"5m"` | teardown after 5 minutes of sleep |

An example on the client defaults (`30s` / `5m` / teardown by default `5m`): an unreachable node falls asleep after 30 s of idleness, after another 5 min of sleep — it is torn down. A reachable one: 5 min idle → sleep → +5 min → teardown.

### What happens on teardown

`Teardown` ([`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go)) removes the pause callback and closes the link, the WireGuard device and the network stacks: the endpoint's own and those of its selected peers. The keys, the peers, the queues and the workers go with them — nothing is left of a sleeping-torn-down node except the config in memory.

**The tunnel is one-shot, the endpoint is not.** The network stack, the WireGuard device and the link live in one immutable `tunnelState` behind an atomic pointer. A closed one is not started again: teardown publishes `nil`, a rebuild makes a new state from the config of the endpoint and publishes it complete. The dial, routing and pause paths read the pointer without a lock and get an error, "no peer" or a value of the config while there is no tunnel.

### The cost and why it was accepted

| | Sleep (levels 1–2) | Teardown (level 3) |
|---|---|---|
| Freed | the socket with its receive buffers, timers | **everything**, including the netstack (~5.9 MB/node on gVisor) and the keys |
| Wake-up | a new socket; a handshake (≈ +1 RTT) if the session is older than 180 s | rebuild device+netstack + handshake ≈ 0.5–1 s (measured on 1.14) |
| In-flight connections | paused (the gates do not let it sleep during live traffic) | **broken** (but the gates are the same — with live traffic there will be no teardown) |

The owner's decision (2026-07-15): the user does not notice 0.5–1 s on the first request after ≥5 min of sleep; a broken connection will be re-established by the app; the feature is mobile-only, it does not touch desktop/router. The gain is not only RAM but also moving away from the `SetMemoryLimit` ceiling (LxBox §271): the less live heap the unused nodes hold, the rarer the GC cycles of the active ones.

**The scale of the gain (measured on the device on the 1.14 line, [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.md)).** Level 3 frees the netstack + the Device objects + goroutines (verified — all Device goroutines go to 0). The global `sing/common/buf` pool (`GetOutboundBuffer → buf.Get`, [pools.go:113](https://github.com/Leadaxe/wireguard-go-awg2-lx/blob/39a5e884ae607ce9f92d019b1a5d6acade4db8b9/device/pools.go)) is shared by the process and survives `Close` by design — on the test config it held 63% of the heap (23.4 MB), so the heap before/after the teardown of 3 nodes changed by 0.4 MB (36.7→36.3 MB). The main RAM comes from level 1 (recv buffers, −134 MB with 8 nodes), level 3 picks up the netstack (~5.9 MB/node) and is noticeable only with many nodes. On 1.15 there are no such receive batches: what each level frees there is in "What this is", the figures have not been measured.

### Gates and invariants (the same as for suspend, plus two)

The teardown decision is made in the same tick and under the same `resumeMu`, after all the suspend gates:

```
if lx_idle_teardown <= 0 or building: exit
if !idleAsleep || torndown: exit           // we tear down only already sleeping ones, once
if SleepSince() < lx_idle_teardown: exit
if torndown.CAS(false→true):
    tunnel.Teardown()                      // the device and the netstack are freed
    log INFO "lx idle: teardown <tag> slept=<...>"
```

A separate live-traffic gate is not needed here (and there is none in the code): a node with live flows does not pass the suspend TCP/delta gates and therefore is never `idleAsleep`; it is impossible to wake up without clearing `idleAsleep` under `resumeMu` — so `idleAsleep=true` at the moment of the decision already guarantees the absence of traffic.

- **`torndown` is a separate flag**, it does not reuse `idleAsleep`: a torn-down node stays `idleAsleep=true` (it is still "asleep due to idleness"), but needs a rebuild instead of `Resume()`. The three sleep states are distinguishable: AWAKE / IDLE-ASLEEP / IDLE-TORNDOWN.
- **A stopped endpoint is not torn down**: the teardown requires `idleAsleep`, which is cleared on it — otherwise a rebuild on a dial would bring up what was stopped.
- **A listen-mode endpoint is not torn down** — just as it is not suspended (no wake-up path).
- **pause-wake does not resurrect**: the pause callback is removed together with the tunnel, and the flag `idle` stays set.
- **An endpoint's `Close()`** (the box's teardown) over an already torn-down node is idempotent (there is no tunnel already).

### Wake-up (rebuild-on-dial)

`resumeOnDial` gets a third branch before the ordinary `Resume()`:

```
under resumeMu:
    if torndown:
        take a slot of the build budget                         // SPEC 097
        tunnel.Rebuild()                                        // initialize() + start(), as a cold start
        torndown=false; idleAsleep=false; started=true
        log INFO "lx idle: rebuild <tag> by=dial"
        return true
    else if idleAsleep: ... (the existing Resume path)
```

Both branches treat an error the same way: they log, return `false` and do not touch the flags, leaving the endpoint in the sleep state it could not leave. The only difference is the rollback — the torndown branch needs an explicit `Teardown()` (see below), the Resume branch does not: a link that failed to open its socket stays stopped.

The rebuild is synchronous and holds `resumeMu` — parallel dials wait for one rebuild instead of starting N. An error of any step (a stack that was not created, a socket that did not open) → a log + a `Teardown()` rollback back to the cleanly-torn-down state + `false` ("WireGuard is not ready yet"); the flags are not reset, the next dial repeats from scratch. The rollback is mandatory: `Rebuild()` does nothing over an existing tunnel, so a half-started one would be taken for a finished one by the next dial. The domain of a peer is resolved by the first handshake, not by the rebuild: an unresolved name does not fail it.

Two things the L3 layer sees across the cycle: `PortAddresses()` and `PortMTU()` answer from the config (it may ask a torn-down endpoint), and the attached L3 return path is carried over to the new stack (sing-tun does not know about our cycle and does not attach a second time).

## Deferred (deliberately)

- **An A/B battery measurement** (an absolute reading is taken, there is no paired run) — see §"Battery measurement" below.

## Battery measurement (batterystats)

An absolute reading on the target device is taken, the paired A/B (feature off/on) is not. Below are the procedure, the baseline and the limits of applicability.

### Procedure

```bash
D=<serial|ip:port>
# the app's uid: batterystats writes it as u0aXXX, where XXX = uid − 10000
adb -s $D shell "pm list packages -U | grep <package>"    # e.g. uid:10574 → u0a574

adb -s $D shell dumpsys batterystats --reset              # zero before the window
# ... the observed window (VPN up, the phone in normal use) ...
adb -s $D shell dumpsys batterystats | grep "UID u0aXXX:"  # the mAh estimate
adb -s $D shell dumpsys batterystats | grep -A 22 "^  u0aXXX:"  # radio/wifi/wakelock in detail
```

> ⚠️ While charging Android does not accumulate statistics, and the numbers come out empty or wrong. Before the measurement check `dumpsys battery` → `AC/USB powered: false`.

### How to read

`UID u0aXXX: <total>` includes screen — the screen backlight while the app's UI is open. It has nothing to do with the cost of the core. The price of a background VPN is the `fgs:` field (foreground service). The work of the sleep mechanism is shown by: `wakelock` (the tick and the timers), `Mobile radio AP wakeups` / `WiFi AP wakeups` (radio wake-ups), `WiFi Sleep time %`.

### Baseline (2026-07-15, CPH2411, LxBox v2.15.7 + core v1.14.0-lx.7, defaults 30s/5m/teardown 5m, 3 WG/AWG endpoints)

A window of ~3h45m of VPN uptime, normal use, not charging:

```
UID u0a574: 74.8 mAh  fg: 4.82  bg: 0.00749  fgs: 17.2  cached: 0.00403
  screen=50.6 (10m of screen)      ← not the core's consumption
  cpu=16.4 (of which fgs=10.5)
  mobile_radio=4.48 (24m of active radio, 19 AP wakeups)
  wifi=3.31 (WiFi Sleep time 3h44m = 99.5%)
  wakelock=0.000765 (290 ms over 4 hours)
```

Interpretation: the background VPN service ≈ 17.2 mAh / 3h45m ≈ 4.6 mAh/hour ≈ 0.13%/hour of a 3432 mAh battery (≈3%/day). **`wakelock` 290 ms over 4 hours** confirms that the tick is pause-aware and the timers of sleeping nodes are silenced; `bg ≈ 0.007 mAh` is all the background work outside the service.

### What this measurement does not prove

This is an absolute reading, not an A/B: it shows that the consumption is small, but does not measure the contribution of the feature itself. For a delta, a paired run in identical conditions is needed, 8+ hours each, with `--reset` before each: without `lx.wg.idle.suspend` (the kill-switch) against the enabled ladder. Compare `fgs:` and `wakelock`, not the full value (the screen gets into it).

## Path A (keys-safe / reduced-bind wake) is rejected

**On the 1.15 line the question is gone.** `sing-wireguard` keeps the keys over a sleep by itself and closes the socket completely, so a wake within 180 s costs no handshake and nothing is held for it. The session age check (a) and the fallback for a stale NAT mapping (b), named at the end of this section, are in the module: it refuses keys older than 180 s and starts a handshake after 15 s without an answer. The thresholds were not changed for this. Below is the decision as it was taken on the 1.14 line.

**The decision of 2026-07-15 (the owner): closed, not "deferred".** The idea: `Device.BindUpdate()` rebuilds the sockets on a live device without touching the keys (source-verified: [device.go:507](https://github.com/Leadaxe/wireguard-go-awg2-lx/blob/39a5e884ae607ce9f92d019b1a5d6acade4db8b9/device/device.go) — `closeBindLocked` + `bind.Open`, the crypto state does not take part, the source address cache is cleaned at the end). So a sleeping node could be kept with a reduced bind and woken without a handshake — the session is intact, the "+1 RTT" disappears, and reachable nodes could be put to sleep aggressively (seconds instead of minutes).

**Why it is closed** — three independent arguments:

1. **At our thresholds the session expires before the wake-up.** A WireGuard session lives `RekeyAfterTime = 120s`, after `RejectAfterTime = 180s` it is invalid ([device/constants.go:17,22](https://github.com/Leadaxe/wireguard-go-awg2-lx/blob/39a5e884ae607ce9f92d019b1a5d6acade4db8b9/device/constants.go)). The client default of the reachable threshold is 5 minutes, of unreachable ones — 30 seconds + real traffic pauses. That is, by the time of wake-up the session is almost always dead and the handshake is needed in any case: path A saves nothing, but holds ~0.5 MB per sleeping node (the bind is alive) instead of zero for path B.
2. **A network change (Wi-Fi ↔ LTE) is common on mobile, and it cancels the gain.** The keys survive an interface change, but the server remembers the old endpoint of the peer. At best, roaming saves it: the first data packet from the new address is decrypted, the server updates the endpoint — a wake without a handshake took place. At worst — the NAT/CGNAT mapping went stale during the sleep, no reply comes, and instead of "+1 RTT" we get a timeout + retransmit, i.e. worse than an ordinary handshake. For AWG there is also an unverified path: the junk/I1 obfuscation is tied to the handshake phase, moving with an old session has not been validated in production.
3. **Three implementation traps** (two showed up in the "GRO off + batch 8" experiment, see [HISTORY](HISTORY.md)): `Device.BatchSize()` = `max(bind, tun)` → the cut must be made consistently in the bind and the TUN, otherwise the `msgsPool` of 8 buffers gets a `[:128]` slice → a panic at start; GRO at batch<128 must be off; all of this is synchronous edits of three layers of the submodule. The continuation of the small-batch idea, now as a config setting — [SPEC 158, part 2](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md).

**What has to change to bring the question back:** the sleep thresholds become noticeably shorter than `RekeyAfterTime` (aggressive dozing ~30s), and a complaint about first-packet latency appears. Then path A is no longer a RAM optimization but a UX feature, and will require: (a) a session age check (younger than 120s → keys-safe wake, otherwise a handshake at once), (b) a timeout fallback for a stale NAT mapping. That is +2 states in the sleep machine, the cost is justified only by a measured complaint.

## Accepted costs

- **The legacy least_test probe flap.** An active least_test group probes all members every `interval` (upstream semantics, we do not touch it); each probe wakes a sleeping unreachable member (a handshake, unless the previous one is younger than 180 s), the tick puts it back to sleep after ~the threshold. With N members = up to N handshakes per interval while the group is active. The saving between probes remains; the radio cost grows with N and the frequency. Config mitigations: `interval` 15m instead of the default 3m for WG groups on mobile (see the LxBox brief), or the pool mode (`balancer`, probes only the pool). The former mitigation `passive_check` was removed on 2026-10-07: a config with it does not load ([SPEC 019](../019-URLTEST/SPEC.md)).
- **`pool_tolerance > 0` probes everyone.** Picking the "best by delay" must measure all candidates every interval → it wakes all sleeping ones outside the pool. On mobile prefer `pool_tolerance: 0` (first-live) or a long `interval`.
- **MASQUE + probes.** The `masque-client` endpoint sleeps by its own timer, `lx.masque.idle_timeout` (off by default, [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md)), and does not take part in the SPEC 020 tick; a urltest probe with an `interval` shorter than this window does not let its tunnel fall asleep. On mobile set the group's `interval` > `lx.masque.idle_timeout`.
