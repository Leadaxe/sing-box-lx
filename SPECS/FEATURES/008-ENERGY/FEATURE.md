# FEATURE 008 — ENERGY — power saving and sleep of idle tunnels

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | `with_lx_idle_suspend` (mobile builds only) |
| State | ✅ Verified on a device |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Manual switch](#manual-switch)
  - [Build](#build)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The feature puts idle WireGuard and AmneziaWG nodes to sleep, frees their resources and wakes them
on access. On top of that:

- nodes that have not been accessed yet can stay unbuilt;
- the number of nodes built at the same time can be limited by a ceiling;
- the client can switch a node off by hand: it falls asleep and does not wake on access until it is
  switched on.

Without this every live node holds its sockets, a network stack and the goroutines of its peers, and its
keepalive and handshake timers wake the radio. With ten nodes the phone heats up and drains the battery even
when traffic goes through a single node.

## Controlled parameters

The keys are in the root `lx` block, sub-block `wg.idle` ([SPEC 098](../../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md)). The flat names of earlier
versions (`lx.wg.idle_suspend` and the rest) are a load error that names the new key;
`route.lx_idle_*` are unknown keys.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `lx.wg.idle.suspend` | duration | not set = off | Idle time after which an unreachable node is put to sleep |
| `lx.wg.idle.suspend_reachable` | duration | not set = do not suspend | Idle time after which a reachable node (a pool member, selected, final) is put to sleep. Must be no less than `lx.wg.idle.suspend` |
| `lx.wg.idle.teardown` | duration | not set = the value of `lx.wg.idle.suspend_reachable` | How long a node may sleep before it is freed completely. Counted from falling asleep, not from the last access. An explicit `0` turns freeing off: nodes stay suspended, and a wake-up costs at most one handshake instead of a rebuild. A missing key and an explicit `0` are different states |
| `lx.wg.idle.lazy_build` | bool | `false` | Start without building devices, build on first access. Does not affect nodes with `listen_port`. Requires `lx.wg.idle.suspend` |
| `lx.wg.idle.build_max` | integer ≥ 0 | `0` = no ceiling | No more than N built devices at a time. Without `lazy_build` it applies from the first rebuild |
| `lx.wg.idle.build_overflow` | `wait` · `build` | `wait` | All N are taken by live connections: wait until the access deadline (no longer than 15 s) or build above the ceiling with a warning |

### Manual switch

The gRPC method `SetEndpointEnabled(tag, enabled)` (`with_lx_command`) switches a
WG/AWG node off and on. Switching off puts the node to sleep (established connections are dropped) and
rejects accesses with the error `WireGuard endpoint is disabled`; switching on wakes
a sleeping node at once and starts its idle clock anew, and a freed or not-built one is built on the next
access. The state is not persisted: a config reload switches all nodes on.
It works without `with_lx_idle_suspend` too. The contract and error codes are in
[SPEC 106](../../TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md).

A related setting in groups: `urltest` with `mode: fastest` and `tolerance: false` holds on to a
working node and probes only it every `interval`, while the other nodes sleep
(see [URLTEST_BALANCE](../007-URLTEST_BALANCE/FEATURE.md)).

### Build

| Knob | Value |
|------|-------|
| `with_lx_idle_suspend` | Turns on the `lx.wg.idle` block. Set only in mobile builds |

A desktop build that receives a config with an active key of the block (other than the default
`build_overflow: wait`) starts and logs one warning that the whole block is ignored, `lazy_build` and
`build_max` included; its WireGuard endpoints stay up ([SPEC 098](../../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md), §3). The other `lx.wg` keys
do not depend on the tag.

The split exists because the feature is meant for a phone with ten idle nodes.

## Inputs

- **Config** (the thresholds above).
- **Node activity** — accesses to them and the time of the last traffic.
- **Manual switch** of a node (`SetEndpointEnabled`).
- **Reachability of a node** from the active routing tree.

## Outputs

- **Freed resources** of sleeping nodes.
- **Delay of the first access** to a sleeping or not-yet-built node.
- **Node state** in observability (`GetOutbounds`): `never_built` /
  `building` / `up` / `asleep` / `torn_down` / `down` / `disabled` (switched off
  by hand, on top of any sleep level) and the time since the last access.

## Data flow

Three levels, in increasing order of savings and wake-up cost:

```
node active
     │ idle longer than the threshold (its own for reachable and unreachable)
     ▼
node asleep — sockets closed, timers stopped, session keys kept
     │ access → wake-up (free while the session is younger than 180 s,
     │          then one handshake)
     │
     │ sleep longer than lx.wg.idle.teardown
     ▼
node freed completely — only the config is left
       access → full restore (noticeably more expensive)
```

The measurements on a device were taken on the 1.14 line, with another WireGuard library: they are in
[SPEC 020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md).

Lazy build (`lx.wg.idle.lazy_build`) starts a node right at the lowest level:

```
start → node not built (never_built)
     │ first access → build (building) → node active
```

The ceiling (`lx.wg.idle.build_max`) is checked on every build:

```
a build is needed, N of N built
     │ there is a candidate (no live connections) → it is freed, the place is taken
     │   order: above the ceiling → fewer manual references (selector, final,
     │   rule) → fewer auto references (urltest, detour, chain,
     │   DNS detour) → older last access
     │ no candidate → wait: wait for freeing until the access deadline
     │               → build: build above the ceiling with a warning
```

## Rules and guarantees

- **All WG/AWG nodes of the profile are subject to sleep**, regardless of how
  they are declared in the config.
- **Reachable nodes are not suspended by default** — only with an explicitly set
  second threshold.
- **Wake-up is transparent to traffic**: an access to a sleeping node is not lost,
  it is paid for with delay.
- **The freeing countdown runs from falling asleep**, not from the last access.
- **On the 1.15 line reachability is computed by upstream** (`ReferenceManager`): the seeds are the rules with
  the clash mode taken into account, the default node, DNS, inbounds, services and HTTP clients.
- **A device has one sleep owner.** Upstream's `on_demand` on a WG node puts it to sleep and wakes it through
  the same state accounting: such a node falls asleep as soon as its reference is gone and no live connection runs through it, shows as `asleep` and is not
  woken while it is switched off by hand. It combines with the `lx.wg` keys.
- **A disabled feature starts nothing** — without a threshold the periodic
  sweep does not start at all.
- **A chain sleeps from the top**: a WG/AWG node does not fall asleep and is not freed while
  another WG/AWG node is awake over it ([SPEC 210](../../TASKS/210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md)).
- **The ceiling does not cut live connections**: a node with an unfinished access, an established
  TCP stream or noticeable traffic since the previous sample is not freed.
- **A switched-off node does not wake on access**, but it can be freed
  completely by `lx.wg.idle.teardown` or fall victim to the ceiling.
- **"Not built" is a state, not an error**: the app shows "node not
  up", not a timeout.

## Boundaries

- **Mobile builds only**, see [Build](#build).
- **Wake-up is not always free.** A node whose last handshake is older than 180 s costs one
  handshake, a completely freed one noticeably more, because it is restored from scratch.
- **The feature does not reduce the cost of active nodes** — it removes the cost
  of inactive ones.
- **The ceiling lengthens probes.** A group of K nodes with ceiling N is measured
  in waves of N builds; a tail that did not fit in the probe timeout is
  marked unavailable on this round. A ceiling below the number of nodes used at the same time
  makes them tear each other down on every switch.
- **The packet buffers of a working node are not configurable.** The WireGuard library allocates them by the
  size of the packet. The block `lx.wg.buffers` is accepted with a warning and does nothing
  ([SPEC 158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md), §10). On Linux and Android a socket keeps up to 1 MiB
  of receive buffers after a burst; sleep frees them.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [020 — MULTI_WG_IDLE_BUFFER_HEAT](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) | The whole mechanism: sleep levels, wake-up, thresholds | D |
| [041 — WG_HANDSHAKE_GIVEUP_REBIND](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) | A node that lost its path during sleep reopens the socket and restarts the handshake (shared with [HOTFIXES](../004-HOTFIXES/FEATURE.md)) | D |
| [096 — NAIVE_ENGINE_POOL](../../TASKS/096-NAIVE_ENGINE_POOL/SPEC.md) | A draft without code: Cronet engines of naive nodes on demand and without duplicates (one engine per node, lazy start, suspend, a shared engine through the cronet-go fork). Waits for a measurement on a live naive server | W |
| [097 — LAZY_WG_DEVICE_BUILD](../../TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md) | A WG/AWG device is built on the first dial (the node starts at level 3 of [SPEC 020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), freed), a ceiling of simultaneously built devices `lx.wg.idle.build_max`, endpoint state in observability | D |
| [098 — LX_ROOT_CONFIG_BLOCK](../../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) | The root `lx` config block: `lx.wg.idle` (sleep keys and the keys of [SPEC 097](../../TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md)), `lx.wg.buffers` and `lx.wg.connected_socket` ([SPEC 158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md), [SPEC 160](../../TASKS/160-WG_DIRECT_SEND_COST/SPEC.md)), `lx.masque.idle_timeout` (global default), `lx.naive` (reserved for [SPEC 096](../../TASKS/096-NAIVE_ENGINE_POOL/SPEC.md)) | D |
| [106 — WG_ENDPOINT_TOGGLE](../../TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md) | Manual switching on and off of a WG/AWG node through gRPC `SetEndpointEnabled`, the `disabled` state | D |
| [158 — WG_QUEUED_PACKET_BUFFERS](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) | `lx.wg.buffers` on the 1.14 line: how many 64 KB receive buffers a tunnel holds; on 1.15 the block does nothing (shared with [HOTFIXES](../004-HOTFIXES/FEATURE.md)) | I |
| [210 — WG_CHAIN_LOWER_NODE_SLEEP](../../TASKS/210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md) | The lower WG/AWG node of a chain does not fall asleep under a live upper one | I |

[SPEC 020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) also holds the measurements, the refuted first hypothesis about what holds the memory, the
test plan and the results.

## Documentation

A user guide with the recommended configuration — [docs-lx/lx-energy.md](../../../docs-lx/lx-energy.md).

## Maintenance notes

- **Any new periodic mechanism must respect sleep.** Regular
  sends wake sleeping nodes and zero out the savings — this includes
  timed decoys in [AWG](../003-AWG/FEATURE.md).
- **Liveness checks wake nodes too.** In a `urltest` group the holding mode reduces them: the group
  probes only the working node (see [URLTEST_BALANCE](../007-URLTEST_BALANCE/FEATURE.md)).
- **Measure on a device.** Neither heating nor battery drain can be reproduced
  on a desktop.
- **Stopping the core overlaps with wake-ups** — see
  [HOTFIXES](../004-HOTFIXES/FEATURE.md).
