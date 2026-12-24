# SPEC: 020 — MULTI_WG_IDLE_BUFFER_HEAT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | D (done) — verified live (desktop + Android device) and by unit tests |
| Build tag | `with_lx_idle_suspend` (mobile-only, in the AAR; not in desktop/CLI) |
| Feature flag | `lx.wg.idle.suspend: "<duration>"` (absent/`0` = off); before [SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) the keys lived in `route` as `lx_idle_*` (aliases removed 2026-11-02), then flat in `lx.wg` (until 2026-11-23, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §2.1) — the `lx_idle_*` names below are historical: `lx_idle_suspend` = `lx.wg.idle.suspend`, `lx_idle_suspend_reachable` = `lx.wg.idle.suspend_reachable`, `lx_idle_teardown` = `lx.wg.idle.teardown` |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). Levels 1–2 close the socket and stop the timers; the session keys now survive the sleep, so a wake while the session is valid (180 s) costs no handshake. On Linux and Android an open socket with UDP GRO holds one receive buffer of 64 KiB, up to 16 after a burst (a tunnel without `detour` listens on two sockets), and the sleep frees them. Level 3 frees the network stack, the device and the keys, as before. The TCP flows are counted at the endpoint ([`flows_lx.go`](../../../protocol/wireguard/flows_lx.go)), the steps are in [`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go).

On Android idle WG/AWG endpoints heat the device and hold memory. The `lx_idle_suspend` feature shuts down (`device.Down()`) an endpoint that is unreachable from the active routing tree and idle for longer than a threshold. Wake-up is lazy, on the next dial through the endpoint (`device.Up()`). An optional second threshold `lx_idle_suspend_reachable` also shuts down reachable endpoints after a longer idle window (see "Configuration").

The root cause of the heating and the heap A/B are in [RESEARCH.md](RESEARCH.md). The chronology (the bug found, the rejected alternatives, the evolution of the paths) is in [HISTORY.md](HISTORY.md).

## Contents

- [What this is](#what-this-is)
- [Architecture](#architecture)
- [The full model of operation — states, gates, timelines](#the-full-model-of-operation--states-gates-timelines)
- [The Down/Up mechanism](#the-downup-mechanism)
- [Compatibility with wireguard-go v0.0.5](#compatibility-with-wireguard-go-v005)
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

Before the feature the core on Android heated up and pinned the CPU: every live WG/AWG endpoint ran 24/7 regardless of traffic. With N endpoints, all N held:
- **recv workers** with their `bufsArrs` (`make([]*[65535]byte, BatchSize)`) — at `BatchSize=128` this is ~8 MB/worker, 2 workers/device. They give the main part of the GC-scan heating (heap A/B, [RESEARCH.md](RESEARCH.md)).
- **per-peer timers** (keepalive, handshake retransmit) + the junk machinery for AWG — they wake the radio and burn CPU/battery while idle.
- a userspace **network stack** per endpoint (`tun.Go` of sing-tun on the 1.15 line, gVisor `stack.Stack` on 1.14; the sizes below were measured on gVisor).

Before the feature the core had only the global pause (screen off, shuts down all) and a full `Close()`. Idle nodes did not sleep selectively.

## Architecture

Three parts: (1) the reachability model — who is reachable right now; (2) publication and events — recomputed only when the tree changes; (3) the endpoint side — idle accounting, Down/Up.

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

**In urltest a dial wakes, the idle tick puts to sleep.** A health-check probe goes through the node's `DialContext` — that is, an ordinary dial. The same lazy `Up()`-on-dial that serves traffic wakes a sleeping node for a probe. A node in the pool is probed every `interval` → it is not idle → it is not suspended; a node that dropped out of the pool is no longer probed → it will sit idle > threshold → the tick suspends it. A probe does not put the node back to sleep by itself — that is the tick's job, by timeout.

**Gating probes by group reachability.** Probes of an unreachable group have a cost too: after the selector moves away from a urltest group, its ticker would keep probing until `idle_timeout` (default 30m = 10 cycles over N nodes), each probe waking the sleeping members (a handshake) for nothing. So `loopCheck` asks `adapter.ReachabilityReporter` (the Router, from ctx) before a probe: an unreachable group skips the probe cycle (the ticker is alive, `idle_timeout` will stop it; returning traffic via `Touch` — or the return of reachability — resumes probes immediately). With the feature off (`lx_idle_suspend: 0`) or without the build tag the reporter answers `true` for everything — the gate does not interfere, the behavior is bit-for-bit upstream. The cost: the history of an unreachable group goes stale, and the first selection after the return is made from stale history, as after `idle_timeout`.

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
its reference is gone or the device goes into pause (`SetKeepIdleConnections`), and wakes a suspended
device from the transport on the dial, listen and packet paths. Previously both calls acted on
`device` bypassing our accounting. Now (`protocol/wireguard/endpoint_ondemand_lx.go`):

| Upstream call | What happens |
|---|---|
| `SetKeepIdleConnections(false)` | The node falls asleep without the threshold, but not under live traffic: an open TCP connection, a dial in flight or 4096 bytes and more since the previous decision put the sleep off, and it is tried again every 30 s until `on_demand` takes the request back. A build puts it off the same way. The sleep goes through our accounting: `asleep`, the freeing clock, a ceiling notification. A listening or switched-off node is not touched |
| `SetKeepIdleConnections(true)` | Only what `on_demand` itself put to sleep is woken; any other wake ends that sleep. A node that fell asleep by the threshold or is not built waits for traffic; a switched-off one waits for the switch |
| Wake-up from the transport (`resume()`) | Goes through the `wakeByTrafficLx` hook: the state is cleared together with bringing the device up. A switched-off node is not woken, a freed one is built only by a dial through the ceiling |

The last row closes a hole of the 1.15 line: a routed packet brought a suspended device up
inside the transport, the node ran in the `asleep` state, and the tick, which suspends only on the
"awake → asleep" transition, no longer suspended it; a node switched off by hand ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)) was woken the same way.

`on_demand: true` and the `lx.wg` keys combine: an `on_demand` node falls asleep as soon as its reference is gone,
the rest by the thresholds; freeing, lazy build and the ceiling apply to all.

### Layer 3 — the endpoint side (idle accounting, Down/Up)

State in [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) (`lx:begin/lx:end idle-suspend`):
- `lastActivity atomic.Int64` (unix-nanos) — stamped in PostStart (the base mark) and on every entry into a dial.
- `IdleSince() time.Duration`, `idleAsleep atomic.Bool` (true while asleep due to idleness; a stopped or closed endpoint has `started=false` without `idleAsleep`), `resumeMu sync.Mutex` (serializes the tick's "put to sleep" against a dial's "wake" and against `Close`).
- `listenMode bool` — an endpoint with `listen_port` (incoming peers) is never suspended: it has no dial path that would wake it.
- `lastTransferSum uint64` — the rx+tx of the device seen by the previous tick decision (only under `resumeMu`).

**`SuspendIfIdle(reachable, threshold, reachableThreshold)`** — the tick's decision (entirely under `resumeMu`):
```
if listenMode: exit                             // no wake-up path
eff = threshold
if reachable:
    if reachableThreshold <= 0: exit            // reachable ones are left alone by default
    eff = reachableThreshold                    // opt-in long window
if IdleSince() < eff: exit
if !started.Load(): exit                        // already down (asleep / not started / closed)
if endpoint.ActiveTCPFlows() > 0: exit          // live TCP flows in the stack (no stamp)
delta = endpoint.TransferTotals() - lastTransferSum   // rx+tx from IpcGet, candidates only
lastTransferSum += delta
if delta >= 4096:                               // real (non-TCP) traffic of established flows
    stampActivity(); exit
idleAsleep.Store(true)
if dialsInFlight > 0 or IdleSince() < eff:      // a dial entered since the first look
    idleAsleep.Store(false); exit
started.Store(false)
endpoint.Suspend()                              // device.Down()
log INFO "lx idle: suspend <tag>"               // edge-triggered
```

The second look closes the race with a dial that entered while the gates below were being computed. A dial raises `dialsInFlight` and stamps its activity **before** it reads `idleAsleep`, the tick raises `idleAsleep` **before** it reads them: either the tick sees the dial and stays off, or the dial sees the sleep, waits for `resumeMu` and wakes the endpoint. The transition is one function for the tick, the manual switch ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)) and the build budget ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)): `fallAsleepLocked`.

**The live-traffic gates** do not let an endpoint with live traffic be shut down. Dials alone are not enough to count activity: the data of an established connection goes app→conn→netstack→device without entering the protocol Endpoint. Without the gates an endpoint with a live download that fell out of the active tree (the selector moved away, the pool was rebuilt) would be shut down in the middle of the transfer despite `interrupt_exist_connections=false`. There are two gates, both outside the hot path (only for suspend candidates):
1. **`ActiveTCPFlows()`** — the `TCP.CurrentEstablished` gauge of the device's gVisor stack: an exact sign of TCP flows dialed through the stack (downloads, push sockets), immune to WG keepalive/rekey. Without a stamp — as soon as the last flow closes, the endpoint is idle again. A TCP connection forwarded as packets (`WritePackets`: a route rule reached without `sniff` above it) is not in this gauge; each packet it sends stamps the activity, so it is protected only while it is not silent in both directions for longer than the threshold. For a device with a system interface (no stack) the gauge = 0. This is the 1.14 line. On 1.15 the `tun.Go` stack keeps no such gauge, so the device counts the TCP connections that end in its stack (`device_stack_flows_lx.go`): a dial through it (+1 on success, −1 on the first `Close`) and a connection a peer opens into it (+1 when the stack hands it to the handler, −1 when the handler reports it closed). A connection the far side has finished but the owner has not closed yet still counts (errs towards staying awake). A tun flow the router forwards to the endpoint packet by packet (pre-match `PreMatchFlow`: no `sniff` or other rule that needs the stream before the route) never ends in the stack and is not counted, on 1.14 neither; for it only gate 2 works. The same gate guards the build budget's eviction ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)).
2. **A threshold on the counter delta** (`delta >= 4096` bytes between decisions) — for non-TCP traffic (QUIC/UDP flows). A "the counters moved" check is not enough: keepalive (32 B/interval) and periodic rekey (~240 B/~2 min) move rx/tx constantly, and a peer with `persistent_keepalive` would never fall asleep, its keepalive timers would go on waking the radio. This noise does not reach the threshold, a live flow exceeds it at once. The cost: a silent QUIC flow (rare pings) will not reach the threshold and will be put to sleep; QUIC re-establishes or migrates, the case is accepted.

**`resumeOnDial()`** — at the start of every dial:
```
stampActivity()                          // always, before idleAsleep is read
if !idleAsleep: return started           // fast path
under resumeMu:
    if endpoint.Resume() returned an error: // device.Up() did not bring the bind up
        log ERROR "lx idle: wake <tag> failed"
        return false                      // flags not touched → the next dial retries
    started.Store(true); idleAsleep.Store(false)
    log INFO "lx idle: wake <tag> by=dial"; return true
```

**A `Resume()` error must leave the sleep flags untouched.** `device.Up()` does `BindUpdate` as its first step, so it always fails when the UDP socket cannot be opened (a network change at the moment of wake-up, the protect callback refused the fd). wireguard-go then rolls back to `deviceStateDown` — the device is down, the bind is closed, the peers are stopped. If the layer above had set `started=true`, the endpoint would remain marked alive over a dead device forever: the fast path returns `started` and `Up()` is no longer called, `BindUpdate` from `InterfaceUpdated` on a down device only closes the socket, and the handshake timers on which the self-healing of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) rests are stopped together with the peers. Traffic through such an endpoint is lost without an error, dials hang until the gVisor timeout (~127 s), and only a restart cures it. Keeping `idleAsleep=true` turns this into an ordinary retry: the next dial tries `Up()` again, and as soon as the bind comes up the endpoint revives by itself. The `torndown` branch is built the same way (see "Wake-up (rebuild-on-dial)").

For domain destinations `DialContext`/`ListenPacket` first resolve through `dnsRouter` and only then call `resumeOnDial` — a failed DNS lookup does not pay for Up+handshake in vain (a DNS detour through the endpoint itself is safe: it re-enters `DialContext` already with an IP and wakes it by itself).

An endpoint's `Close()` takes `resumeMu` and clears both flags before `endpoint.Close()`: the box closes endpoints earlier than the Router stops the tick — without the mutex the tick's decision would race with the teardown (`Suspend` on a closed device).

Logging is edge-triggered — a line only inside a successful CAS. A suspend↔wake pair in the log is a flap signal.

## The full model of operation — states, gates, timelines

> 📖 [docs-lx/lx-energy.md](../../../docs-lx/lx-energy.md) — a guide with configuration recipes. Here is the model for the core developer.

### Endpoint states

A WG/AWG endpoint has two flags (`started`, `idleAsleep`) and four reachable states:

```mermaid
stateDiagram-v2
    direction LR
    AWAKE: AWAKE (started=true, idleAsleep=false) — device Up, workers alive
    IDLE_ASLEEP: IDLE-ASLEEP (started=false, idleAsleep=true) — device Down due to idleness
    IDLE_TORNDOWN: IDLE-TORNDOWN (idleAsleep=true, torndown=true) — device Closed, netstack freed
    CLOSED: CLOSED (started=false, idleAsleep=false)

    [*] --> AWAKE: PostStart (stampActivity)
    AWAKE --> IDLE_ASLEEP: tick - SuspendIfIdle (all gates passed)
    IDLE_ASLEEP --> IDLE_TORNDOWN: tick - asleep longer than lx_idle_teardown (Close)
    IDLE_ASLEEP --> AWAKE: dial - resumeOnDial (device.Up, +1 RTT handshake)
    IDLE_ASLEEP --> IDLE_ASLEEP: dial - device.Up failed (bind) - flags held, the dial does not pass
    IDLE_TORNDOWN --> AWAKE: dial - rebuild (new Endpoint + Start, ~0.5-1 s)
    AWAKE --> CLOSED: Close (under resumeMu)
    IDLE_ASLEEP --> CLOSED: Close
    IDLE_TORNDOWN --> CLOSED: Close (idempotent, device is already nil)
```

Transition invariants:
- **IDLE-ASLEEP → AWAKE** is done only by a dial. Screen pause/wake and a network change see the transport flag `suspended` and do not bring the endpoint up. A dial does not wake a manually disabled endpoint ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)): `resumeOnDial` checks `disabled` first.
- **The transition to AWAKE happens only on a successful `device.Up()`.** A failed `Up()` (the bind did not open) leaves the endpoint in IDLE-ASLEEP, and the dial gets "unavailable"; the next dial retries. Marking an endpoint alive over a device in `deviceStateDown` is irreversible: no mechanism (neither `InterfaceUpdated` nor the self-healing of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)) will bring it back, only a restart.
- **A stopped endpoint** (`started=false` without `idleAsleep`: not started or closed) is not brought up by a dial: `resumeOnDial` returns `started` (false) on the fast path, the tick exits on `!started`.
- All transitions that touch the device (`Suspend`/`Resume`/`Close`) are serialized by `resumeMu`.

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
    DELTA -- no --> CAS["idleAsleep=true, no dial entered\nstarted=false\ndevice.Down()"]
    CAS --> LOG[log: lx idle suspend]
```

Notes on the gates:
- The order is cheap→expensive: a map lookup and atomics before `IpcGet`/stats. Gates 5–6 (TCP/delta) are executed only for real suspend candidates — outside the hot path.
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
           -> the tick shuts down all 3 nodes: workers exit, timers are silent, the radio sleeps
...night... complete silence: no probes, no keepalive, no recv workers
MORNING    the first dial: pick -> slot -> resumeOnDial wakes one node (+1 RTT);
           Touch starts the ticker; loopCheck does an immediate re-test (lastActive is old)
           -> the pool/selection is refreshed with fresh measurements within seconds
```

A probe cannot wake a node that is falling asleep: probes go silent at `T = idle_timeout`, the sleep of reachable nodes comes no earlier than `T = last probe + reachable`; with `reachable >= idle_timeout` there are no probes left by the time of sleep. The hard validation is only `reachable >= lx_idle_suspend`; `>= idle_timeout` is a recommendation to the config (a violation = 1–2 flap cycles in the tail, not a breakage).

### Who wakes and who silences whom — the summary matrix

| Event | Sleeping (idle) endpoint | The group's probe ticker |
|---|---|---|
| A traffic dial through the endpoint | **wakes** (`resumeOnDial`) | `Touch` starts/keeps |
| A urltest probe (it is a dial) | **wakes** — that is why probes are gated | — |
| Screen on / network change (pause-wake) | does not wake (the `suspended` flag) | pause-registered: resumes |
| the group's `idle_timeout` | — | **shuts it down for good** (until Touch) |
| The group is unreachable (the SPEC 020 gate) | — | cycles are skipped (the ticker is alive) |
| A manual test (force) | wakes everyone it probes | — |

## The Down/Up mechanism

`device.Down()→Up()` is a full reconnect, not a timer toggle (source-verified against the submodule).

`Down()` (`downLocked`): zeroes the crypto keys + handshake (`peer.Stop()`→`ZeroAndFlushAll()`), closes the UDP socket (`BindClose` + the `stopping.Wait()` barrier until the recv workers exit), tears down `2·N+1` goroutines. A recv worker exits only on `net.ErrClosed` → "recv workers → 0" proves that the socket is closed and `bufsArrs` are freed.

`Up()` is synchronous and non-network (it brings up the bind + *initiates* a handshake). The first packet pays the price — it waits ~1 RTT while WG finishes the handshake (plus, on AWG, all the I1 obfuscation + junk). Identical to a cold dial.

**What survives the cycle** (this is `changeState`, not `Close`): the Device/Peer objects, ClientBind, the buffer pools, the encryption queues + workers, the port. `Down()` does not free the network stack (~5.9 MB/device) — the third level frees it (see § "Third level").

The trade-off: a sleeping node holds zero recv memory at the cost of one handshake on wake-up. On a near server that is +14–21 ms (≈ 1 handshake, ≈ 3 RTT); on an intercontinental one (RTT ~150 ms) — a one-time ~+450 ms on the first packet (latency only, throughput does not suffer). The keys-safe path without a handshake (`BindUpdate`) is rejected (see § "Path A").

## Compatibility with wireguard-go v0.0.5

Idle-suspend relies on the stable device API of the vendored base (see [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)). On the current base v0.0.5:
- **`Down()`/`Up()`/`BindUpdate()` are present** ([device.go:237/241/507](../../../submodules/wireguard-go/device/device.go)) — the mechanism works unchanged.
- **`bufsArrs`** is still a recv-worker allocation from the fixed `messageBuffers` pool ([receive.go:89](../../../submodules/wireguard-go/device/receive.go)); `Down()` frees it by the workers' exit. The held holder, for which the feature was made, did not move.
- **`SetSinglePeerMode`** (a Darwin-only optimization from v0.0.5, breaks peer roaming) is not called by sing-box — it does not intersect with Suspend/Resume.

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
- **`lx_idle_suspend_reachable`** — the threshold for reachable ones: without it the `balancer` pool is alive 24/7 even at zero traffic. A reachable endpoint (a pool member, the selected node, final) that has been idle longer than this window is also shut down and lazily woken by the next dial (~1 handshake RTT on the first packet — so the window must be larger than the main threshold: the wake cost is paid on every "cold" visit). Validation: requires `lx_idle_suspend`; must be `>= lx_idle_suspend`; the recommendation is `>= idle_timeout` of all urltest groups above the endpoint (the probes have already died by the time of sleep, otherwise a probe flap). The live-traffic gates protect live connections through a reachable endpoint from being shut down.
- **Build tag `with_lx_idle_suspend` (mobile-only).** The tick is compiled only with the tag; it is added to the mobile AAR (`LX_FFI_TAGS_ADD` in [`Makefile.lx`](../../../Makefile.lx)), not to the desktop `LX_TAGS` (the feature is meant for a phone with a dozen idle nodes; the buffers of a running tunnel are the subject of `lx.wg.buffers`, [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9–10). A binary without the tag that receives a config with an effective `lx.wg.idle` key starts and logs one warning that the block is ignored ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §3). The gate is `startIdleSuspend` ([`route/reachability_lx.go`](../../../route/reachability_lx.go) / the stub [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go)). The dial hot path (`resumeOnDial`) is not split (without the tag `idleAsleep` is never true).
- **By default (absent/`0`) — off** (kill-switch): the tick does not start, zero overhead. Orthogonal to the build tag.
- The tick period: `max(threshold / idleTickDivisor, idleTickFloor)` = `max(XX/2, 5s)` (constants in [`route/reachability_lx.go`](../../../route/reachability_lx.go)). The period is counted from the main threshold; the reachable threshold is caught with the same step (the delay is at most half a tick).
- **The tick is pause-aware**: the ticker is registered in `pause.Manager` (`pause.RegisterTicker`, like the urltest ticker) — when the device is paused (screen off / no network) the tick is silent; the pause callbacks already shut down all WG devices, there is nothing to tick through a pause. The stop channel is passed to the tick goroutine as a parameter (Close closes it and nils the field; rereading the field from the loop was a race: a nil channel blocks forever — a goroutine and ticker leak).

| `lx_idle_suspend` | tick period |
|---|---|
| `30s` | 15s |
| `60s` | 30s |
| `8s` | 5s (floor) |
| `0` | the tick is not started |

## Invariant: interaction with pause.Manager (screen off / network change)

The upstream `onPauseUpdated` of the transport endpoint does `device.Down()` on pause and `device.Up()` on wake. An unconditional `Up()` brought suspended devices up past the state machine: the protocol flags stayed `started=false` (+`idleAsleep=true` for the idle case), `SuspendIfIdle` exited forever on `!started`, and an unreachable endpoint gets no dials — a single screen-off/on or wifi↔cellular cycle cancelled the saving on all sleeping endpoints until a restart.

The fix: the transport `Endpoint` holds `suspended atomic.Bool` (set by `Suspend()`, cleared by `Resume()`); `onPauseUpdated` on `DeviceWake`/`NetworkWake` skips a suspended device. Whoever put it to sleep wakes it: idle-suspend through `resumeOnDial`.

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
- [`protocol/wireguard/endpoint_ondemand_lx.go`](../../../protocol/wireguard/endpoint_ondemand_lx.go) — upstream's `on_demand` and the wake-up by packets through our accounting.

Changed:
- [`route/reference.go`](../../../route/reference.go) — three seam lines in `update()`.
- [`option/lx.go`](../../../option/lx.go) — `LXWGIdleOptions` (`Suspend`, `SuspendReachable`, `Teardown`; moved from `option/route.go` by [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)).
- [`route/router.go`](../../../route/router.go) — the tick state (+pause callback), `endpoint adapter.EndpointManager` (from ctx), PostStart→`startIdleSuspend()`, stop in Close.
- [`box.go`](../../../box.go) — registration of the Router as `ReachabilityReporter`.
- [`Makefile.lx`](../../../Makefile.lx) — the tag in `LX_FFI_TAGS_ADD` (mobile).
- [`adapter/outbound.go`](../../../adapter/outbound.go) — the interfaces `IdleSuspendable` (3-arg `SuspendIfIdle`), `ReachabilityReporter` (now in `adapter/idle_suspend_lx.go`).
- [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) — the state (+`listenMode`, `lastTransferSum`), DNS lookup before wake, `Close` under `resumeMu`, the `resumeOnDial` insertion into the dial gates (without the tag — cheap).
- [`protocol/wireguard/endpoint_idle_lx.go`](../../../protocol/wireguard/endpoint_idle_lx.go) — `SuspendIfIdle`, `TeardownIfSlept`, `resumeOnDial` and the clocks they use.
- [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — the `suspended` flag (the pause-wake gate).
- [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — `Suspend()`, `Resume()`, `TransferTotals()`, `ActiveTCPFlows()`; [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — `Teardown()`, `Rebuild()`, `TornDown()`.
- [`transport/device/stack.go`](../../../transport/device/stack.go) — the `flows` field of the stack device; [`flows_lx.go`](../../../protocol/wireguard/flows_lx.go) — `CurrentEstablished()` (on 1.14 the gVisor gauge, on 1.15 the count of TCP connections that end in the stack).
- `protocol/group/urltest.go` — the probe gate by `ReachabilityReporter`, `balancer.onChange` → `history.NotifyUpdated`. `selector.go` no longer has a SPEC 020 seam.

## Verified

- **Unit tests**: the walk (final/detour/selector-Now/urltest pool/cycles/dedup/nested/DNS-detour seeds), the cache (recompute-only-when-dirty, lock-free invalidate), the tick's integration seam (iterating both managers), the endpoint side (idle/threshold/CAS idempotence/guard invariant/dial-versus-tick race/reachable threshold/listenMode/transfer gate), the transport's pause-wake gate, `OutboundReachable` (feature-off→true, cache read), first-selection invalidation, the pool's live health check (`balancePoolFirstLive`: replace-in-slot, dead-keeps-slot, a full pool does not probe outside the pool). Adversarially: breaking the walk (`Now()`→`All()`) fails dedup/dormant; breaking the tick (only `Outbounds()`) fails both-managers.
- **Live desktop** (real nodes): suspend of unreachable ones, wake by dial/probe, selector switch (the old one fell asleep, the new one woke up), the reachability matrix on the production config, the guard invariant, no-flap, kill-switch. Resource A/B (8 nodes suspended): recv workers 16→0, RSS −31%.
- **Android device** (CPH2411, Android 15): a heap A/B on the target platform — `bufsArrs` (`PopulatePools.func3`) 223.93→89.89 MB (−60%, −134 MB), recv workers 18→2. ~8.4 MB/worker, matches the `BatchSize=128` estimate from RESEARCH.md. Artifacts — [ANDROID_RESEARCH](ANDROID_RESEARCH/README.md).
- **Device-verified (2026-07-15, CPH2411, LxBox v2.15.4 + core rc.2)**: the owner confirmed on the device the work of the behavior before and after the revision (suspend/wake/probe semantics, `lx_idle_suspend_reachable` at the client default 5m, passive_check). Promotion of rc.2 → stable v1.14.0-lx.5.
- **Level 3 (`lx_idle_teardown`, v1.14.0-lx.7)** — unit tests: the window from falling asleep (not from a dial), 0=off, awake/guard are not torn down, the guard clears the teardown state, the tick seam (both decisions + the threshold), the default threshold resolver; transport: a teardown→rebuild cycle on a live gVisor stack (+ a repeated cycle), PortAddresses on a torn-down one (cache, no nil panic), carry-over of the L3 return path through rebuild, rollback of a partial rebuild, idempotent Close, a dial error instead of a panic.
- **Level 3 device-verified (2026-07-15, CPH2411, rc.2)**: the cycle suspend(43s)→teardown(slept=5m19s)→rebuild(by=dial) on 3 endpoints, including AWG with junk; the Device goroutines are 0 after teardown and all came back (+2 recv workers) after the rebuild; the node is alive through the new netstack (161–252 ms). The timings matched the model. Promotion of rc.2 → stable v1.14.0-lx.7. Details and the RAM correction (the global `buf` pool holds 63% of the heap and survives Close by design — the teardown gain = the netstack, noticeable with many nodes) — [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.md).

The details of the runs — [TEST_PLAN](TEST_PLAN_idle_suspend.md).

## Third level — `lx_idle_teardown` (netstack teardown, Tier B)

`Down()` does not free everything: the recv workers and their buffers are freed, the timers are silent, while the network stack (~5.9 MB/device, measured on gVisor) stays alive together with the Device/Peer objects. The third threshold frees it too.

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

`Teardown` = `device.Down()` (if not already) + `device.Close()` + releasing the object: `stack.Close()` + `Abort()` of the cleanup endpoints + `stack.Wait()`. The netstack, the Device, the Peers, the bind, the encryption queues all go — nothing is left of a sleeping-torn-down node except the config in memory.

**The object is one-shot.** `stackDevice.Close` uses `closeOnce` and closes the `done`/`events` channels ([stack.go](../../../transport/device/stack.go)) — a repeated `Start` on it is impossible. So wake-up = rebuild: create a new `wireguard.Endpoint` from the saved `EndpointOptions` and go through both `Start` stages (including the resolve of the peer domain). Hence the requirement: `protocol/wireguard.Endpoint` keeps its `wireguard.EndpointOptions` (today they live only inside `NewEndpoint`).

### The cost and why it was accepted

| | Down (levels 1–2) | Teardown (level 3) |
|---|---|---|
| Freed | recv workers + buffers, timers | **everything**, including the netstack (~5.9 MB/node) |
| Wake-up | `Up()` + handshake ≈ +1 RTT | rebuild device+netstack + resolve + handshake ≈ 0.5–1 s |
| In-flight connections | paused (the gates do not let it sleep during live traffic) | **broken** (but the gates are the same — with live traffic there will be no teardown) |

The owner's decision (2026-07-15): the user does not notice 0.5–1 s on the first request after ≥5 min of sleep; a broken connection will be re-established by the app; the feature is mobile-only, it does not touch desktop/router. The gain is not only RAM but also moving away from the `SetMemoryLimit` ceiling (LxBox §271): the less live heap the unused nodes hold, the rarer the GC cycles of the active ones.

**The scale of the gain (measured on the device, [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.md)).** Level 3 frees the netstack + the Device objects + goroutines (verified — all Device goroutines go to 0). The global `sing/common/buf` pool (`GetOutboundBuffer → buf.Get`, [pools.go:113](../../../submodules/wireguard-go/device/pools.go); on the 1.15 line upstream rebuilt the buffers into `packetBuf` slabs, `device/pools.go`, and there is no `GetOutboundBuffer`) is shared by the process and survives `Close` by design — on the test config it held 63% of the heap (23.4 MB), so the heap before/after the teardown of 3 nodes changed by 0.4 MB (36.7→36.3 MB). The main RAM comes from level 1 (recv buffers, −134 MB with 8 nodes), level 3 picks up the netstack (~5.9 MB/node) and is noticeable only with many nodes.

### Gates and invariants (the same as for suspend, plus two)

The teardown decision is made in the same tick and under the same `resumeMu`, after all the suspend gates:

```
if lx_idle_teardown <= 0: exit
if !idleAsleep || torndown: exit           // we tear down only already sleeping ones, once
if SleepSince() < lx_idle_teardown: exit
if torndown.CAS(false→true):
    endpoint.Teardown()                    // Close: the netstack is freed
    log INFO "lx idle: teardown <tag> slept=<...>"
```

A separate live-traffic gate is not needed here (and there is none in the code): a node with live flows does not pass the suspend TCP/delta gates and therefore is never `idleAsleep`; it is impossible to wake up without clearing `idleAsleep` under `resumeMu` — so `idleAsleep=true` at the moment of the decision already guarantees the absence of traffic.

- **`torndown` is a separate flag**, it does not reuse `idleAsleep`: a torn-down node stays `idleAsleep=true` (it is still "asleep due to idleness"), but needs a rebuild instead of `Up()`. The three sleep states are distinguishable: AWAKE / IDLE-ASLEEP / IDLE-TORNDOWN.
- **A stopped endpoint is not torn down**: the teardown requires `idleAsleep`, which is cleared on it — otherwise a rebuild on a dial would bring up what was stopped.
- **A listen-mode endpoint is not torn down** — just as it is not suspended (no wake-up path).
- **pause-wake does not resurrect**: the transport flag `suspended` stays set, and the device is nil altogether — `onPauseUpdated` must not crash on it (a nil guard is mandatory).
- **An endpoint's `Close()`** (the box's teardown) over an already torn-down node is idempotent (the device is already nil).

### Wake-up (rebuild-on-dial)

`resumeOnDial` gets a third branch before the ordinary `Resume()`:

```
under resumeMu:
    if torndown:
        endpoint = wireguard.NewEndpoint(saved options)         // a new object
        endpoint.Start(false); endpoint.Start(true)             // resolve + bring up
        torndown=false; idleAsleep=false; started=true
        log INFO "lx idle: rebuild <tag> by=dial"
        return true
    else if idleAsleep: ... (the existing Resume path)
```

Both branches treat an error the same way: they log, return `false` and do not touch the flags, leaving the endpoint in the sleep state it could not leave. The only difference is the rollback — the torndown branch needs an explicit `Teardown()` (see below), the Resume branch does not: a failed `Up()` is rolled back to `deviceStateDown` by wireguard-go itself.

The rebuild is synchronous and holds `resumeMu` — parallel dials wait for one rebuild instead of starting N. An error of any step (rebuild/Start/PostStart, for example the resolve of a peer domain) → a log + a `Teardown()` rollback back to the cleanly-torn-down state + `false` ("WireGuard is not ready yet"); the flags are not reset, the next dial repeats from scratch. The rollback is mandatory: a tun device has an events channel with a buffer of 1 (one `EventUp` has already been sent) — a repeated `Start` over a half-built device would hang on this channel under `resumeMu`, hanging all dials. The transport additionally: `PortAddresses()` returns the cache (the L3 layer may ask a torn-down one — a nil panic is unacceptable), and `Rebuild()` carries the attached L3 return path over to the new wrapper (sing-tun does not know about our cycle and does not attach a second time).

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

**The decision of 2026-07-15 (the owner): closed, not "deferred".** The idea: `Device.BindUpdate()` rebuilds the sockets on a live device without touching the keys (source-verified: [device.go:507](../../../submodules/wireguard-go/device/device.go) — `closeBindLocked` + `bind.Open`, the crypto state does not take part, the source address cache is cleaned at the end). So a sleeping node could be kept with a reduced bind and woken without a handshake — the session is intact, the "+1 RTT" disappears, and reachable nodes could be put to sleep aggressively (seconds instead of minutes).

**Why it is closed** — three independent arguments:

1. **At our thresholds the session expires before the wake-up.** A WireGuard session lives `RekeyAfterTime = 120s`, after `RejectAfterTime = 180s` it is invalid ([device/constants.go:17,22](../../../submodules/wireguard-go/device/constants.go)). The client default of the reachable threshold is 5 minutes, of unreachable ones — 30 seconds + real traffic pauses. That is, by the time of wake-up the session is almost always dead and the handshake is needed in any case: path A saves nothing, but holds ~0.5 MB per sleeping node (the bind is alive) instead of zero for path B.
2. **A network change (Wi-Fi ↔ LTE) is common on mobile, and it cancels the gain.** The keys survive an interface change, but the server remembers the old endpoint of the peer. At best, roaming saves it: the first data packet from the new address is decrypted, the server updates the endpoint — a wake without a handshake took place. At worst — the NAT/CGNAT mapping went stale during the sleep, no reply comes, and instead of "+1 RTT" we get a timeout + retransmit, i.e. worse than an ordinary handshake. For AWG there is also an unverified path: the junk/I1 obfuscation is tied to the handshake phase, moving with an old session has not been validated in production.
3. **Three implementation traps** (two showed up in the "GRO off + batch 8" experiment, see [HISTORY](HISTORY.md)): `Device.BatchSize()` = `max(bind, tun)` → the cut must be made consistently in the bind and the TUN, otherwise the `msgsPool` of 8 buffers gets a `[:128]` slice → a panic at start (the 1.14 bind; on the 1.15 line upstream rebuilt the buffers and there is no `msgsPool`); GRO at batch<128 must be off; all of this is synchronous edits of three layers of the submodule. The continuation of the small-batch idea, now as a config setting — [SPEC 158, part 2](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md).

**What has to change to bring the question back:** the sleep thresholds become noticeably shorter than `RekeyAfterTime` (aggressive dozing ~30s), and a complaint about first-packet latency appears. Then path A is no longer a RAM optimization but a UX feature, and will require: (a) a session age check (younger than 120s → keys-safe wake, otherwise a handshake at once), (b) a timeout fallback for a stale NAT mapping. That is +2 states in the sleep machine, the cost is justified only by a measured complaint.

## Accepted costs

- **The legacy least_test probe flap.** An active least_test group probes all members every `interval` (upstream semantics, we do not touch it); each probe wakes a sleeping unreachable member (a handshake), the tick puts it back to sleep after ~the threshold. With N members = N handshakes per interval while the group is active. The saving of recv buffers between probes remains; the radio cost grows with N and the frequency. Config mitigations: `interval` 15m instead of the default 3m for WG groups on mobile (see the LxBox brief), or the pool mode (`balancer`, probes only the pool). The former mitigation `passive_check` was removed on 2026-10-07: a config with it does not load ([SPEC 019](../019-URLTEST/SPEC.md)).
- **`pool_tolerance > 0` probes everyone.** Picking the "best by delay" must measure all candidates every interval → it wakes all sleeping ones outside the pool. On mobile prefer `pool_tolerance: 0` (first-live) or a long `interval`.
- **MASQUE + probes.** The `masque-client` endpoint sleeps by its own timer, `lx.masque.idle_timeout` (off by default, [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md)), and does not take part in the SPEC 020 tick; a urltest probe with an `interval` shorter than this window does not let its tunnel fall asleep. On mobile set the group's `interval` > `lx.masque.idle_timeout`.
