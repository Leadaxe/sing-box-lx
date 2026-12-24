# SPEC: 097 — LAZY_WG_DEVICE_BUILD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — a WG/AWG device is built on the first dial, not at core start; a ceiling on simultaneously built devices; the endpoint state in observability |
| Status | D (done) — released in v1.14.1-lx.13 (2026-09-24); a heap measurement on the emulator (LxBox config 519, 11 endpoints, `build_max: 3`) and a run of runbook §1.4 were left to the LxBox coordinator on re-pinning to lx.13. The budget teardown rule is approved by the owner: manual references → auto references → recency of the last access (PLAN.md); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_lx_idle_suspend` (the same as [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md): the mechanism is shared) |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (sleep levels, `resumeOnDial`, `Rebuild`/`Teardown` — reused as a whole), [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) (closing endpoints), [019](../019-URLTEST/HISTORY.md#task-019) (urltest probes wake endpoints), [096](../096-NAIVE_ENGINE_POOL/SPEC.md) (the same class for naive), LxBox 519 (a profile on the emulator 2026-09-24) |

## 1. Problem

Measured on the 1.14 line, on `wireguard-go`. Before this task each WG/AWG endpoint held ≈17.5 MB from the moment of start, even if no traffic went through it. In the LxBox profile on the emulator (11 endpoints, core lx.8) the wireguard-go pools took 192 MB, 93 % of the heap; there is no leak, the dependence is linear. The cause is not `PopulatePools` (WaitPool is lazy) but the start batches of the goroutines `RoutineReadFromTUN` and `RoutineReceiveIncoming`: 128 buffers of 64 KB each (on Android `MaxSegmentSize` = 64 KB for GRO, [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md)), for the v4 and v6 binds, allocated at once on `Start`. A subscription with a dozen AWG nodes in an LxBox probe session (a 150 MB limit) is an OOM candidate. Core start also pays for building all devices sequentially (0.10 s for 11 nodes on a Mac; on an overloaded host — tens of seconds, see LxBox 519).

A parallel start does not reduce the sum and makes the memory peak simultaneous. What remains is not to build devices nobody uses. (The 64 KB receive buffers feed GRO, [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md), and could not be made smaller; the later settings of their number are in [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9.)

On the 1.15 line, on `sing-wireguard`, the start batches are gone: an open socket starts with one receive buffer ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), "What this is"). A built device still costs its network stack, the encryption workers and the sockets; how much a node weighs now is not measured. Building only what is used stays useful for that and for the start time.

## 2. Solution

### 2.1 A cold start in the "torn-down" state

[SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) level 3 already describes an endpoint without a device: `torndown = true`, `idleAsleep = true`, and `resumeOnDial` on the first dial does `Rebuild()`. The task is to arrive in this state right at start: with `lx.wg.idle.lazy_build` the start of an endpoint does not build the tunnel but marks the endpoint as asleep at level 3 with a "never came up" mark (`startLazy` in [`endpoint_lazy_lx.go`](../../../protocol/wireguard/endpoint_lazy_lx.go)). An endpoint with `listen_port` is never lazy: its peers connect without a dial. The first dial (a user one or a urltest probe) builds the tunnel the same way as a wake-up after sleep.

A rebuild is the cold start: `initialize()` makes the WireGuard device, the network stack (`newDeviceLx`) and the link, publishes them together through an atomic pointer, then `start()` opens the socket ([`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go)). The dial, routing and pause paths read the pointer without a lock and see either no tunnel or a complete one.

What is kept unchanged: the `detour` resolution at the Start stage ([SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) — it does not need a device), `InitializeDetour`, the registration of the pause callback (it moves to the moment of building), the behavior of `Close` over a torn-down endpoint (already idempotent, [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.md)).

### 2.2 A ceiling on simultaneously built devices

A lazy start alone is not enough: urltest probes all nodes of a group right after start, and all devices get built anyway: the same peak, but later. So the second mechanism is a budget of built devices: no more than N devices live at once. A dial that needs to build the (N+1)-th first tears down a victim — a built node with no live connections and the lowest priority by references and recency of access (the order is in §5 and PLAN.md), and if all N are busy with live connections — it waits for a release or builds over the budget with a warning (the choice is in §5). Under a budget, urltest probes go in a queue: measuring a group of K nodes takes longer (K/N builds in sequence), but memory is bounded.

The key: `lx.wg.idle.build_max` (an integer, 0 = no ceiling) in the root `lx` block ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)). The default is 0; LxBox sets it for probe sessions by the memory limit. An endpoint with `listen_port` is outside the ceiling: it is never taken down for it, because its peers come by themselves and could not bring it back, and it does not count towards it.

### 2.3 The endpoint state in observability

`GetOutbounds` returns for each WG/AWG endpoint the field `GroupItem.endpointState`: `never_built` / `building` / `up` / `asleep` (level 1–2) / `torn_down` (level 3) / `down` (not started or closed), plus `idleSinceSeconds` — seconds since the last dial; for other outbounds both are empty. The `SubscribeOutbounds` stream (the upstream builder) does not fill the fields; `ChainInfo` was not extended — chain hops are not listed in `GetOutbounds`. This is a state, not an error: the app shows "node not up", not a timeout.

## 3. Boundaries

- The WG/AWG wire and the WireGuard library do not change.
- Without `with_lx_idle_suspend` the behavior is the old one (devices at start).
- `lx.wg.idle.build_max` acts only on WG/AWG endpoints; MASQUE, naive, chain hops are out of scope (naive — [SPEC 096](../096-NAIVE_ENGINE_POOL/SPEC.md)).
- Handshake: the first dial through a freshly built device pays the build + the handshake (on the 1.15 line the domain of a peer is resolved when the first initiation is sent).

## 4. Acceptance criteria

1. Units: a start with `with_lx_idle_suspend` creates no devices (the counter of `newDeviceLx` calls = 0), the first dial creates exactly one, parallel dials — one; `Close` before the first dial is clean; budget N: the (N+1)-th build tears down a victim in the order of §5; urltest probes on K nodes with budget N give no more than N live devices at once.
2. A measurement on the emulator (the config from LxBox 519, 11 endpoints): Native/Go heap after start and after "check on all servers" with `lx.wg.idle.build_max: 3` against 192 MB on lx.8; the start time up to `tunnel=connected`.
3. A run per runbook §1.4: tunnel, DNS, urltest, WG/AWG nodes, stop/start ×3, a network change.
4. Observability: LxBox tells "not up" from "dead" by the state field.

## 5. Owner's decisions

- The default of `lx.wg.idle.build_max` = 0 (no ceiling); LxBox sets the ceiling for probe sessions itself.
- Budget exhausted by live connections: `build_overflow` = `wait` (the default, up to the dial's deadline) or `build` (over the ceiling with a warning); both behaviors are implemented, the key stays.
- The victim to tear down (2026-09-24): a two-pass sort — first the number of manual references (selector, `final`, a rule target), then the number of auto references (urltest, detour, chain, DNS detour), then the recency of the last access; no hysteresis by time, traffic does not rank, only the guard "we do not break a live connection"; the weight is per edge, with no inheritance down the tree. Details are in PLAN.md.
- Decided 2026-09-24 ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)): a separate key `lx.wg.idle.lazy_build` (default `false`; until 2026-11-23 — `lx.wg.lazy_build`), it requires `lx.wg.idle.suspend`; the 097 keys are parsed in [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) and act since 097.
