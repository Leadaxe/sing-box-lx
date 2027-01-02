# sing-box-lx — energy optimization on mobile (idle-suspend × urltest)

> 🌐 Русская версия: **[lx-energy.ru.md](lx-energy.ru.md)** · Features: [ENERGY](../SPECS/FEATURES/008-ENERGY/FEATURE.md), [URLTEST_BALANCE](../SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.md), [AWG](../SPECS/FEATURES/003-AWG/FEATURE.md)

The fork puts idle WireGuard/AmneziaWG endpoints to sleep and bounds health-check probes so that they do not wake the sleepers.

Upstream sing-box keeps a WireGuard endpoint awake 24/7 regardless of traffic, unless it has `on_demand`. An awake endpoint holds its sockets with their receive buffers, the network stack and the goroutines of its peers. Its keepalive and handshake timers wake the radio.

By default nothing sleeps. The key `lx.wg.idle.suspend` turns the feature on, in the mobile build only (the AAR, tag `with_lx_idle_suspend`). It pays off when the config has several WireGuard nodes and most of them carry no traffic. A ready config is in [§8](#8-recommended-mobile-configuration).

This document is about WireGuard and AmneziaWG endpoints. `masque-client` endpoints sleep by their own key, `lx.masque.idle_timeout`, by traffic alone: the rules of this document (reachability, the tick, the gates) and the `with_lx_idle_suspend` tag do not apply to them. Rules and costs: [masque-explained §5](masque-explained.md#5-idle-and-wake-up).

## Contents

- [1. The savings come from three layers: reachability, tick, endpoint](#1-the-savings-come-from-three-layers-reachability-tick-endpoint)
- [2. An endpoint is reachable if a new connection can land on it](#2-an-endpoint-is-reachable-if-a-new-connection-can-land-on-it)
- [3. Unreachable and reachable nodes fall asleep on different thresholds](#3-unreachable-and-reachable-nodes-fall-asleep-on-different-thresholds)
- [4. The tick checks six conditions before suspending an endpoint](#4-the-tick-checks-six-conditions-before-suspending-an-endpoint)
- [5. A wake within 180 s is free, after that it costs +1 RTT, after teardown a rebuild](#5-a-wake-within-180-s-is-free-after-that-it-costs-1-rtt-after-teardown-a-rebuild)
- [6. urltest probes wake sleepers, so five mechanisms bound them](#6-urltest-probes-wake-sleepers-so-five-mechanisms-bound-them)
- [7. Timelines](#7-timelines)
  - [Night (balancer pool=3, interval=15m, idle_timeout=30m, thresholds 30s/30m)](#night-balancer-pool3-interval15m-idle_timeout30m-thresholds-30s30m)
  - [Selector switching away from a group](#selector-switching-away-from-a-group)
- [8. Recommended mobile configuration](#8-recommended-mobile-configuration)
- [9. Sleep cuts no connections and keeps the bookkeeping intact](#9-sleep-cuts-no-connections-and-keeps-the-bookkeeping-intact)
- [10. Suspend, wake and teardown show up in the log](#10-suspend-wake-and-teardown-show-up-in-the-log)
- [11. Lazy build and the build budget keep devices from being built for nothing](#11-lazy-build-and-the-build-budget-keep-devices-from-being-built-for-nothing)
- [12. A manual switch turns an endpoint off without a config change](#12-a-manual-switch-turns-an-endpoint-off-without-a-config-change)

---

## 1. The savings come from three layers: reachability, tick, endpoint

```
┌─────────────────────────────────────────────────────────────────┐
│ LAYER 1 · REACHABILITY (Router)                                 │
│ "Where can traffic land right now?"                             │
│ event-driven cache: recomputed only when the active tree changes│
└───────────────┬─────────────────────────────────────────────────┘
                │ reachable[tag] → bool
┌───────────────▼─────────────────────────────────────────────────┐
│ LAYER 2 · THE TICK (Router, every max(threshold/2, 5s),         │
│ pause-aware) — for every WG/AWG endpoint:                       │
│ SuspendIfIdle(reachable, T1, T2)                                │
└───────────────┬─────────────────────────────────────────────────┘
                │ gate-chain decision (§4)
┌───────────────▼─────────────────────────────────────────────────┐
│ LAYER 3 · THE ENDPOINT (suspend/resume + teardown/rebuild)      │
│ Suspend: sockets closed, timers silent, session keys kept       │
│ Teardown (slept past lx.wg.idle.teardown): only the config stays│
│ Wake is dial-only: free within 180 s, then +1 RTT, or a rebuild │
└─────────────────────────────────────────────────────────────────┘
```

The urltest health check (probes) is not part of these layers. Every probe is an ordinary dial, so it wakes sleeping endpoints. Half of the optimizations limit probes to the cases where they are needed (§6).

## 2. An endpoint is reachable if a new connection can land on it

An endpoint is reachable if a new connection can land on it right now. The walk starts from these entry points (seeds):

- `route.final` (the default outbound);
- the target of every route/bypass rule; a rule with `clash_mode` counts only in its mode;
- every DNS server's detour. DNS is dialed on every resolution, so a DNS-only node is always reachable. Otherwise it would fall asleep and wake around every quiet gap;
- the outbounds that inbounds, services and HTTP clients (rule-set downloads, for example) use themselves.

The walk descends as follows, transitively, with cycles cut:

- a selector → its current choice only (`Now()`);
- a `balancer` urltest → its whole current pool;
- a `fastest` urltest → the nodes selected now for TCP and for UDP: they may differ;
- a `failover` urltest → the currently selected node;
- an ordinary outbound → its detour chain.

The set is cached and recomputed only on events: a selector switch, a urltest auto-switch (including the very first selection), a pool rebuild, a config reload. Between events the tick reads the ready map: one map lookup plus a couple of atomics per endpoint.

## 3. Unreachable and reachable nodes fall asleep on different thresholds

```jsonc
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",                // threshold for UNREACHABLE endpoints (feature switch)
      "suspend_reachable": "5m",       // optional: threshold for REACHABLE endpoints
      "teardown": "5m"                 // optional: how long to SLEEP before full teardown;
                                       //   defaults to suspend_reachable, "0" = off
    }
  }
}
```

The keys live in the `lx.wg.idle` block of the root `lx` block ([lx-block.md](lx-block.md)).
A flat `lx.wg.idle_suspend` fails to load with an error naming the new key, and
`route.lx_idle_suspend` fails as an unknown key: [Removed keys](lx-block.md#removed-keys).

| | Unreachable endpoint | Reachable endpoint | Any sleeping endpoint |
|---|---|---|---|
| Threshold | `lx.wg.idle.suspend` (30s idle) | `lx.wg.idle.suspend_reachable` (5m idle); `0`/absent — never | `lx.wg.idle.teardown` (5m of sleep, counted from falling asleep); an explicit `0` never tears down, an absent key inherits the reachable window |
| What happens | sleep: sockets closed, timers stopped | sleep: sockets closed, timers stopped | teardown: the device, the network stack and the session keys go too |
| Wake | dial; +1 RTT if the session is older than 180 s | dial; +1 RTT if the session is older than 180 s | dial; a rebuild and a handshake on the first request |

The third level is teardown. A sleeping node has closed its sockets and stopped its timers, but keeps the network stack and the session keys. A node that has slept through one more window is torn down entirely; nothing but its config remains. The sleep window counts from the moment of falling asleep, not from the last dial, so it does not depend on which threshold put the node to sleep. Teardown leaves live connections alone: a node with flows never falls asleep (§4), and only sleepers are torn down.

The core checks that `suspend_reachable` and `teardown` are set together with `lx.wg.idle.suspend` and that `suspend_reachable` is not below it; otherwise it does not start. Recommendation: `>=` the `idle_timeout` of your urltest groups; §7 explains why.

Idle time is the time since the last dial through the endpoint, i.e. since a new connection was created. Data on established connections bypasses the dial path; gates §4.5–4.6 protect it.

## 4. The tick checks six conditions before suspending an endpoint

Every tick, each endpoint goes through a chain of checks, cheapest first:

1. **Listen mode** (`listen_port` set) → never suspend: inbound peers have no way to wake it.
2. **Window selection**: unreachable → `lx.wg.idle.suspend`; reachable → `lx.wg.idle.suspend_reachable` (or bail out if unset).
3. **Idle clock**: `IdleSince() < window` → too early.
4. **Already down** (stopped or closed) → someone else's state, don't touch.
5. **Live TCP flows**: the endpoint's count of established TCP connections > 0 → established connections exist (a download, a push socket) → don't suspend. The gate is precise, and keepalives do not affect it: a keepalive is not a TCP flow. The endpoint counts the connections that end in its own stack: the ones dialed through it and not yet closed on this side, and the ones accepted from a peer. Flows carried as packets, without a connection in the core, are not in the count; gate 6 protects them. An open socket of another WG/AWG endpoint that runs through this one by its `detour` holds it the same way ([the lower node of a chain](../SPECS/TASKS/210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md)): the upper endpoint falls asleep first, the lower one on the next tick.
6. **Counter delta**: rx+tx grew by ≥ 4096 bytes since the previous decision → live UDP/QUIC traffic → refresh the clock, don't suspend. The gate compares against a threshold instead of catching any change: WG keepalive (32 B/interval) and rekeys (~240 B/~2 min) move the counters forever. A `persistent_keepalive_interval` peer must still be able to sleep, because silencing its timers is half the win. A silent QUIC flow with rare pings below the threshold will be suspended. That is an accepted trade-off: QUIC migrates or re-establishes.
7. All quiet → the endpoint is suspended, log `lx idle: suspend <tag>`.

## 5. A wake within 180 s is free, after that it costs +1 RTT, after teardown a rebuild

**Sleep** (levels 1–2) closes the UDP sockets and stops the timers of every peer: keepalive, handshake retries, the AmneziaWG junk that goes with them. Packets that waited for a handshake are dropped. The session keys, the network stack and the device objects stay.

**Teardown** (level 3, `lx.wg.idle.teardown`) releases the device, the network stack and the keys. Only the config remains in memory.

Only a dial through the endpoint wakes it (`DialContext`/`ListenPacket`/L3 forwarding). What the first request waits for depends on how long ago the last handshake was:

| At the moment of the wake | What the first request waits for |
|---|---|
| The session is younger than 180 s | Nothing. The endpoint opens a socket on a new port and sends a keepalive at once, so the server learns the new address |
| The session is older | One handshake: +1 RTT, 14–21 ms on a nearby server, up to ~450 ms intercontinental |
| The endpoint is torn down | A rebuild of the device and a handshake |

The 180 s are counted from the last handshake, not from the moment of falling asleep, and the sleep of the device itself counts too. For AmneziaWG 3.x the limit is the upper bound of `reject_after_time`. So a short sleep after recent traffic costs nothing, and a sleep longer than three minutes always costs a handshake.

If the server does not accept the old session from the new address, the core notices the silence and starts a handshake itself: 15 s after the first unanswered packet, and with Cloudflare WARP at once, by its refusal.

What each level frees:

| Level | Frees |
|---|---|
| 1–2, sleep | the sockets with their receive buffers, the send and receive goroutines of the peers, all timers |
| 3, teardown | also the network stack, the WireGuard device with its encryption workers, the queues and the keys |

On Linux and Android the receive buffers of a socket take 64 KiB while traffic is light and grow to 1 MiB after a burst; they shrink back only when the socket is closed, that is, with sleep. A tunnel without `detour` listens on two sockets, IPv4 and IPv6. So sleep pays off mostly in silent timers, and in memory after a node has carried heavy traffic; teardown pays off with dozens of nodes.

**The attempt itself wakes, not its success.** The wake happens at dial entry, before anything is sent. If the connection then fails (target unreachable), the tunnel is already awake and will fall asleep again after its window. Any app whose traffic is routed into this tunnel wakes it; traffic going direct or through another channel does not.

**An open TCP socket keeps the tunnel awake** (the established-flows gate, §4.5). So for TCP there is no "app writes into a socket while the tunnel already sleeps" case. A silent UDP/QUIC session may fall asleep; QUIC then re-establishes with a fresh dial, and that dial wakes the tunnel.

Two events do not wake an endpoint: screen-on and a network change (pause-wake). The endpoint remembers that it is asleep and skips them. Otherwise one screen cycle would wake every device and desync the bookkeeping until restart.

For domain destinations, DNS resolution happens before the wake, so a failed lookup does not pay a handshake. A sleeping tunnel does not break DNS. Ordinary DNS does not go through the tunnel: a failed lookup means DNS is broken even with the tunnel awake. A DNS server detoured through this very tunnel sends its query as a separate dial to the server's IP, and that dial wakes the tunnel itself. The "asleep, therefore can't resolve" deadlock cannot happen.

## 6. urltest probes wake sleepers, so five mechanisms bound them

A health-check probe is an ordinary dial through the node, so it wakes a sleeping node. Five mechanisms bound probes:

| Mechanism | Level | Effect |
|---|---|---|
| `idle_timeout` (upstream, 30m) | group | no traffic through the group for longer → the probe ticker stops for good; the next dial (`Touch`) restarts it and runs an immediate re-test |
| Reachability gate (lx) | group | with `lx.wg.idle.suspend` set: group unreachable (selector left) → cycles are skipped immediately, without waiting for idle_timeout; the ticker stays alive and self-recovers |
| `tolerance: false` and `mode: failover` (lx) | mode | hold (`fastest` with `tolerance: false`): only the held node is probed each `interval` (one probe instead of N), other nodes only when the held one fails (full run) or on a manual test. `failover`: the current node and the nodes above it; nodes below only while the group looks for a replacement for a silent or failed current node |
| balancer pool (lx) | mode | with `pool_tolerance: 0` the pool and a reserve of half its size are probed (3 + 2 nodes with `pool: 3`), not all N nodes; the rest only when the group looks for a replacement |
| Manual test | — | a forced check, not skipped by the reachability gate: every node in `fastest` and `balancer`, the current node and every node above it in `failover`; a request that comes during such a check or less than 5 s after it gets its result ([lx-urltest.md §5](lx-urltest.md#5-how-a-group-checks-its-nodes)) |

An active `fastest` group probes every member each `interval` and wakes sleepers. These are upstream semantics: picking the best node requires measuring all of them. Where that cost matters, set `tolerance: false`: the group holds the working node and probes only it, so the other nodes sleep for as long as the held one answers.

The hold has its own price: while the held node works, the group does not look for a faster one, and the delays of the other nodes in the UI stay as of the last full run. A held node that fails a probe or collects penalties for failed connections moves the selection to the fastest live node; a manual test measures everyone and re-selects the fastest. Mode semantics: [lx-urltest.md](lx-urltest.md#holding-a-node-tolerance-false).

`mode: failover` costs as much while the first node of the list is alive: one probe per `interval`. When the group sits lower in the list, each `interval` probes the current node and every node above it, and the nodes below are woken by single probes and retried connections only when the current node is silent or fails ([lx-urltest.md §4](lx-urltest.md#4-failover--first-live-node-in-list-order)).

## 7. Timelines

### Night (balancer pool=3, interval=15m, idle_timeout=30m, thresholds 30s/30m)

```
T=0        last user dial
T=0..30m   probe tail: the ticker is still alive, probes at T=15m and T=30m
           dial the pool (nodes don't sleep — every probe resets their clocks)
T≈45m      Since(lastActive) > idle_timeout → probe ticker STOPS
T≈60m      pool members' idle (since the last probe at T=30m) > 30m →
           the tick suspends all 3 nodes — complete silence until morning
MORNING    the first dial wakes ONE node (+1 RTT); Touch restarts the ticker;
           an immediate re-test refreshes the pool within seconds
```

A probe cannot wake a node that is falling asleep: probes go silent at `T = idle_timeout`, and reachable nodes fall asleep no earlier than `T = last probe + reachable`. With `reachable >= idle_timeout` the probes have stopped by the time the nodes sleep. Violating the recommendation breaks nothing: the tail gets 1–2 flap cycles.

### Selector switching away from a group

```
T=0   the selector moves off group AUTO
      → InvalidateReachability: AUTO and its members become unreachable
T=0+  AUTO's scheduled probe cycles are SKIPPED (reachability gate)
~30s+ AUTO's members fall asleep on the SHORT threshold (they are unreachable)
T=30m idle_timeout retires AUTO's ticker for good
```

Without the reachability gate an abandoned group would keep probing and waking all members for another 30 minutes: up to 10 cycles × N handshakes for nothing.

## 8. Recommended mobile configuration

```jsonc
{
  "lx": {
    "wg": {
      "idle": {
        "suspend": "30s",
        "suspend_reachable": "30m"
      }
    }
  },
  "outbounds": [{
    "type": "urltest",
    "tag": "auto",
    "outbounds": ["node-1", "…", "node-N"],
    "interval": "15m",          // rarer cycles where they still run
    "idle_timeout": "30m",      // = the reachable threshold (see §7)
    "mode": "fastest",
    "tolerance": false          // hold the working node, probe only it (one wake per interval)
    // load balancing instead: "mode": "balancer", "balancer": { "pool": 3, "pool_tolerance": 0 }
  }]
}
```

Threshold coordination rules:

| Constraint | Enforced by | Consequence of violation |
|---|---|---|
| `interval <= idle_timeout` | core (upstream), start error | — |
| `lx.wg.idle.suspend_reachable >= lx.wg.idle.suspend` | core (lx), start error | — |
| `lx.wg.idle.suspend_reachable >= idle_timeout` of groups | recommendation | 1–2 probe flaps in the falling-asleep tail |
| a low reachable value (e.g. `5m`) | allowed | fast sleep during pauses; the cost is the same 1–2 extra handshakes during the first ~half hour of silence (until probes retire) plus one handshake on the first connection after every ≥5m pause |
| `interval` > `lx.masque.idle_timeout` for groups with `masque-client` nodes | recommendation | probes keep the MASQUE tunnel from sleeping |
| `pool_tolerance <= 15000` | core (lx), start error | — |

Notes:

- `pool_tolerance > 0` is discouraged on mobile: in that mode the group measures all candidates every cycle and wakes every sleeper outside the pool.
- `persistent_keepalive_interval` on peers is compatible with suspend: the timer is stopped while asleep, and keepalive noise does not block falling asleep (§4.6). An awake node with keepalive keeps waking the radio; that is the user's choice.
- Without `lx.wg.idle.suspend` the whole feature is off (kill switch, zero overhead). It exists only in the mobile AAR (`with_lx_idle_suspend`); a desktop binary given this key starts, logs one warning and keeps its endpoints up.

## 9. Sleep cuts no connections and keeps the bookkeeping intact

- **Live connections are never cut**: a node carrying an established TCP flow or bulk UDP traffic is not suspended, however "idle" it looks by dials (§4.5–4.6). The `interrupt_exist_connections=false` promise holds.
- **Screen-off/on and network changes don't desync anything**: suspended devices stay suspended through pause/wake cycles.
- **The first request after sleep always works**: it goes through the last known node and wakes it, while an immediate re-test refreshes the selection in parallel. If that node died overnight, one request fails and the re-test repairs the pool right away.
- **Kill switch**: without `lx.wg.idle.suspend` not even the tick starts.

## 10. Suspend, wake and teardown show up in the log

- `lx idle: suspend <tag> idle=…` / `lx idle: wake <tag> by=dial` — edge-triggered pairs in the log. Frequent suspend↔wake pairs for one tag mean flapping: check threshold coordination (§8) and that the probe gates are active.
- `lx idle: teardown <tag> slept=…` — the node slept past `lx.wg.idle.teardown` and was torn down; `lx idle: rebuild <tag> by=dial` — the next dial built it again; `lx idle: lazy <tag> (device not built)` — `lazy_build` left it unbuilt at start (§11).
- `lx idle: wake <tag> failed: …` — the wake did not work; the endpoint stays asleep, and the next dial tries again.
- A sleeping node has no open sockets and zero rx/tx.
- A node won't sleep although it should: check whether it is reachable (selector, pool, rule, DNS detour — §2) and whether it carries established TCP or bulk UDP.
- Probes run at night: check whether there is traffic through the group (`Touch` keeps the ticker alive). Background push connections count as traffic too.
- `lx idle: teardown <tag> by=budget` — the build budget tore the node down to make room for another (§11); `lx idle: build over budget N+1/N <tag>` — a build went over `build_max` because every built node carried live connections (`build_overflow: "build"`); `lx idle: build budget: build budget exhausted (N built, none idle)` — the dial gave up waiting for a slot (`build_overflow: "wait"`).

## 11. Lazy build and the build budget keep devices from being built for nothing

Sleep and teardown free an endpoint's memory once it has been idle. At start, though, a config with a dozen AWG nodes builds a device, a network stack and sockets for all of them at once. Two keys keep devices from being built for nothing.

**`lx.wg.idle.lazy_build: true`** — endpoints start at level 3 (§5): the detour is resolved at start, as without the key, but the device and its netstack are not built. The first dial through the node (a user connection or a urltest probe) builds it along the same path a wake after teardown takes, and pays that cost once: the build plus the first handshake. A listen-mode endpoint (`listen_port`) is never lazy — nothing dials it. Requires `lx.wg.idle.suspend`.

**`lx.wg.idle.build_max: N`** — at most N devices are built at once. Without a cap, laziness only postpones the peak: a urltest probe of the whole group builds every node right after start. With a cap, a dial that needs device N+1 first tears down a victim:

1. devices built over the cap (`build_overflow: "build"`) go first;
2. then the node with the fewest **manual** refs — edges from a selector's current choice, the `final` outbound, a rule target;
3. then the fewest **auto** refs — a urltest pool, another node's `detour`, a DNS server's `detour`, a chain position;
4. then the node dialed longest ago.

The order is lexicographic: any number of auto refs loses to one manual ref. A ref is an edge leading straight into the node; nothing is inherited along the tree (selector → urltest → X gives X one auto ref). Sleep plays no part in the order: an asleep node with a ref outlives an awake node without one. Traffic plays no part in the order either; it only guards: a node with a dial in flight, an established TCP flow or ≥ 4096 bytes moved since the budget's previous sample of it is never torn down. A node without refs that was built a moment ago is a legal victim — probes cannot wait out a sleep threshold.

When every built node is guarded, `lx.wg.idle.build_overflow` decides:

| Value | Behaviour |
|---|---|
| `wait` (default) | the dial waits for a slot until its own deadline, at most 15 s; a released slot, a node falling asleep or a flow ending (checked every second) lets it retry. Past the deadline the dial fails and the node counts as unreachable for this probe, not dead |
| `build` | the device is built over the cap with a warning; the next build tears the over-cap device down first |

Probes under a cap run in waves: a group of K nodes with `build_max: N` is measured N builds at a time, so a probe round takes longer while memory stays bounded. If a wave does not fit into the probe timeout, the tail of the group is reported unavailable for that round.

`build_max` without `lazy_build` is legal: devices are built at start, and the cap applies from the first rebuild (a wake after `idle.teardown`). A cap below the number of nodes in simultaneous use makes nodes tear each other down on every switch (each dial pays a build); LxBox sets `build_max` for probe sessions only.

**States.** `GetOutbounds` reports each WG/AWG endpoint's state in `endpointState` (with seconds since its last dial in `idleSinceSeconds`):

| State | Meaning |
|---|---|
| `never_built` | lazy endpoint, no dial yet |
| `building` | a build is in progress (the budget wait included) |
| `up` | device built and awake |
| `asleep` | device built, asleep (levels 1–2) |
| `torn_down` | device released (level 3, or evicted by the budget) |
| `down` | not started yet, or closed |
| `disabled` | switched off by hand (§12), whatever the device level underneath |

"Not built" is a state, not an error: the app shows "node not brought up" and does not treat it as a timeout.

---

## 12. A manual switch turns an endpoint off without a config change

The gRPC `SetEndpointEnabled(tag, enabled)` (`with_lx_command`, served by `lxd`) switches a WG/AWG endpoint off and on without a config change; it works for a Tailscale endpoint too. The response carries the endpoint state after the call. LxBox calls it through libbox `CommandClient.SetEndpointEnabled`, which returns an `EndpointToggleResult` object (`State`). For a WG/AWG endpoint:

- **Off:** an awake endpoint is suspended the same way the idle tick does it, so established connections through it are cut. Every dial, UDP listen and L3-forwarded packet is refused with `WireGuard endpoint is disabled`; nothing wakes it. The idle tick can still tear it down after `idle.teardown`, and the build budget can evict it.
- **On:** a suspended endpoint is woken at once. If its session is younger than 180 s, traffic goes on without a handshake; if it is older, the handshake starts right away, without waiting for a packet. A torn-down or never-built one stays as it is and is built by the next dial, through the budget. If the wake fails, the call returns `Unavailable`; the endpoint is on but asleep and the next dial retries.
- **Not persisted:** a reload or `/admin/apply` creates every endpoint switched on.
- Works without `with_lx_idle_suspend`; on desktop a switched-off endpoint keeps its device, asleep, until it is switched on or closed.
- **In the log:** `lx endpoint: disable <tag>` and `lx endpoint: enable <tag>`.

Errors: `NotFound` (no endpoint with that tag), `InvalidArgument` (an endpoint of another type), `FailedPrecondition` (core not started, endpoint closing), `Unimplemented` (build without `with_lx_command`).
