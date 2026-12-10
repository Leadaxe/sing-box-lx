# SPEC: 029 — ENDPOINT_DETOUR_START_ORDER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a WG/AWG endpoint with a `detour` is dead forever if the detour provider is declared in the config AFTER the consumer |
| Status | C — the root cause was removed by upstream (`f39ab0e9`, lx.15); we keep only a fail-fast resolve at start, the red/green e2e stand is green |
| Owner | The moment the `wireguard` endpoint resolves its detour (`protocol/wireguard/endpoint.go`). The start-ordering mechanism (the `startOutbounds` topological sort) is upstream, we do not touch it |

## 0. TL;DR

A WG/AWG endpoint with `detour: X` resolved its detour **too early — right in the
`NewEndpoint` constructor**, in the `Create` phase, before the whole node graph was built.
Endpoints are created strictly in the order of the `endpoints[]` array and get into the
registry only at the **end** of their `Create`. So if the detour provider (`X`)
is declared in the config **after** the consumer, at the moment of the resolve it is not yet in
the registry → `DetourDialer` caches the error via `sync.Once`
`outbound detour not found: X` **forever** → the tunnel sends not a single byte,
and the log forever shows `connect to server: outbound detour not found: X`.

Changing the order in the config (the provider before the consumer) "fixed" the symptom
by accident. The core **can** order the start by dependencies (the
`startOutbounds` topological sort: a node does not start until all its `Dependencies()`
have started, and `detour` is declared as a dependency) — but the resolve **leaked from under** this
barrier into the `Create` phase, where there is no ordering.

**The state now:** the premature resolve was removed **by upstream** (`f39ab0e9`,
lx.15) — the constructor cast was deleted, the egress-anchor probe moved into the transport
layer, into the Start phase. The bug is closed by code that is not ours.

We keep one change: **an explicit detour resolve in `Start(StartStateStart)`** — behind the
topological-sort barrier, where the provider has surely already started. It does not fix the bug,
it insures against a silent failure: `not found` there = a typo in the tag →
fail-fast at start, **with no retries**, instead of a mute forever `sync.Once` cache.
The history of the two-part fix and its dissolving in the merge is in [HISTORY.md](HISTORY.md).

## 1. The symptom (device)

The chain `awg2-home` (AWG) with `detour: wg-parnas` (flat WG), where `awg2-home`
is declared in `endpoints[]` **before** `wg-parnas`:

```
ERROR endpoint/wireguard[awg2-home]: connect to server: outbound detour not found: wg-parnas
```
— repeats endlessly (observed 216 times in a row), `awg2-home` is dead
(delay = −1). Meanwhile `wg-parnas` itself is alive (the delay goes). Changing the order
(`wg-parnas` before `awg2-home`) → `awg2-home` comes up (delay ≈ 200 ms),
`outbound detour not found` disappears (0 times). Diagnosed from the debug-API :9269
telemetry + the core log.

## 2. The root cause (proven by a stack-trace repro)

An instrumented two-endpoint repro caught the stack at the point of failure:

```
DetourDialer.init  detour=wg-parnas loaded=false
  common/dialer/detour.go   (*DetourDialer).Dialer   ← sync.Once fires init
  common/dialer/detour.go   (*DetourDialer).Upstream
  sing/common.Cast[...]                               ← Cast walks Upstream()
  protocol/wireguard/endpoint.go  NewEndpoint         ← common.Cast[dialer.UDPListener](outboundDialer)
  adapter/endpoint/manager.go     Manager.Create
  box.go                          box.New  (Create loop)
```

The trigger is `common.Cast[dialer.UDPListener](outboundDialer)` in `NewEndpoint`
(the SPEC 020 egress-anchor probe). `common.Cast` walks `Upstream()` recursively;
`DetourDialer.Upstream()` calls `d.Dialer()` → `initOnce.Do(init)` →
`Outbound("wg-parnas")` **immediately, in the constructor**.

The timing from the repro (home-first, the broken order): `Create ENTER awg2-home` →
`init detour=wg-parnas loaded=false` → `Create EXIT awg2-home` →
`Create ENTER wg-parnas` (~1 ms later). The provider is created **after** the resolve.
`sync.Once` freezes `initErr` for the whole life cycle of the process; every
`receive()`/`Send()` (`client_bind.go`) reads the dead cache forever.

**Why "the tree has not been read yet, but the order helped":** the invariant
"all `Create()` before any `Start`" is true but **irrelevant** — the resolve happens
not in `Start`, but in the middle of the `Create` loop. Before the topological-sort barrier, where the order
is guaranteed.

## 3. Why this is specific to the endpoint

| The detour consumer | Protected from the order? | Why |
|---|---|---|
| DNS transports (udp/quic/tls/https/tcp) | Yes | They explicitly call `InitializeDetour` in their Start phase (after the topological sort) |
| Regular outbounds (vless/trojan/ss) | Yes | They resolve the detour lazily, on the first connect from the router — the graph has long been assembled |
| **WG/AWG endpoint** | **No (it was)** | The only one that (a) initiates traffic itself and (b) resolved the detour in the **constructor** through the egress-anchor cast |

## 4. The fix (current state)

The root cause — the premature resolve in the Create phase — was **removed by upstream**
(`f39ab0e9` "Fix wg detour", came with the merge `4cc0aec9` in lx.15): the constructor
egress-anchor cast was deleted from [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go)
entirely, the probe lives in the transport layer in the Start phase, i.e. already behind the barrier.
Our symmetric change (the `if options.Detour == ""` gate) dissolved in this merge
and is absent from the tree — there is nothing to keep. The analysis is in
[HISTORY.md](HISTORY.md).

We keep **one** change in [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go):

**An early resolve behind the barrier.** In `Endpoint.Start`, the branch
`case adapter.StartStateStart`, after `w.endpoint.Start(false)`:
`return dialer.InitializeDetour(w.outboundDialer)`. The rationale:
- A WG endpoint declares `detour` as `Dependencies()`
  (`adapter/endpoint/adapter.go`), endpoints are merged into the `startOutbounds`
  topological sort (`adapter/outbound/manager.go` — `append(outbounds,
  endpoints...)`), which **does not start the consumer until the provider has
  started**. → at this stage `wg-parnas` is guaranteed to be in the registry and running.
- `StartStateStart`, not `StartStateStarted`: the device and its receive worker
  come up already in Start/PostStart, `Started` would be too late. `StartStateStart`
  is the earliest safe point where the topological sort has already run.
- `InitializeDetour` for a no-detour endpoint is a cheap no-op (it returns nil
  for a non-`DetourDialer`).
- `not found` here = the provider is not in the graph at all (a typo) → **fail-fast**,
  the error surfaces from `Start` and does not drown in a forever `sync.Once` cache. **No
  retries** — a resolve behind the barrier is always unambiguous.

**Why we keep it if the bug is gone.** This is not a bug fix, it is protection against a **silent
failure**. With a typo in the `detour` tag (or a removed provider) a lazy resolve would
have cached the miss forever: the endpoint starts "successfully", the logs are silent,
traffic never goes — exactly the symptom whose debugging started this task.
The early resolve turns it into a clear start error.

**Removal condition:** upstream introduces the same early detour resolve with fail-fast itself.

**Durability through SPEC 020:** `DetourDialer` is created once in
`NewEndpoint`, `sync.Once` survives suspend/resume/rebuild. `resumeOnDial` does not
touch `outboundDialer`. The one-time `InitializeDetour` holds forever.

**We do not touch `sync.Once`** — behind the barrier the first resolve is always correct;
caching the right answer forever is correct.

## 5. The stand (red/green)

[test/wireguard_detour_order_lx_test.go](../../../test/wireguard_detour_order_lx_test.go)
(`with_gvisor && with_wireguard`, no AWG — the bug is protocol-independent). Two
in-process boxes on loopback: the client declares the consumer `wg-inner`
(`detour: wg-outer`) **before** the provider `wg-outer` in `endpoints[]` — exactly the
broken order. The server: outer-WG hairpin → inner-WG → echo. TCP+UDP
ping-pong + large-data through the double tunnel.

- **RED** (without the fix): FAIL, a ~92 s timeout — traffic does not go, `connect to server:
  outbound detour not found: wg-outer`.
- **GREEN** (with the fix): PASS ~2.8 s — the tunnel comes up regardless of the order.

Regressions: the SPEC 020 idle-suspend units PASS; the SPEC 028 AWG-over-AWG stand PASS
(the fix did not break nested tunnels).

## 6. Field plan

The debug API :9269. Repeat the broken order on the device: declare `awg2-home`
(`detour: wg-parnas`) **before** `wg-parnas`. Before the fix — the forever
`outbound detour not found: wg-parnas`, the node is dead. After — it comes up regardless
of the order. Also check AWG-over-AWG (`WARP AWG 1.5` through `awg2-home`).

## 7. Invariants

- A no-detour endpoint: the behavior is unchanged — the early resolve for it is a cheap
  no-op, and the egress anchor is now derived in the transport layer (upstream).
- The other protocols (DNS transports, regular outbounds): not affected.
- The start-ordering mechanism (the topological sort) is unchanged and was never broken —
  the resolve merely bypassed it, leaking into the Create phase.
- `not found` for a really non-existent detour is still an error
  (now fail-fast in Start instead of a mute runtime cache).
- SPEC 020 suspend/resume: the resolve is durable, not re-resolved.

## 8. References

- [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — nested tunnels (the same class of configs; the DF fix does not overlap)
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) — idle-suspend (the egress pool + suspend/resume, the durability of the fix)
- [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) — the removed AWG-over-WG guard (without that removal nesting did not start at all)
