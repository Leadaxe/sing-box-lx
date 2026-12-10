# SPEC: 096 — NAIVE_ENGINE_POOL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

> **Draft.** Written at the owner's request on 2026-09-24 before any measurement; all numbers are from memory — an estimate from the engine's composition, not a measurement. The measurement (§4) is postponed until a live naive server is available. The decision among the options of §3 is the owner's.

| Field | Value |
|------|----------|
| Type | F (feature) — a resource optimization of naive outbounds: Cronet engines on demand and without duplicates |
| Status | W (wait) — postponed by the owner 2026-09-24: first the run and release of lx.10, then the §4 measurement when a live naive server appears; there is no code |
| Branch | `lx` |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (the same class: a resource per node that lives without use; sleep levels and wake-up on dial), [031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) §methodology ("grep does not prove — verify by a run"), the memory note `naive-purego-needs-libcronet-shipped` (on darwin a local naive build does not come up) |

---

## 1. How it works now

The upstream `protocol/naive/outbound.go` creates a `cronet.NaiveClient` for each naive outbound, and `Start(StartStateStart)` calls `client.Start()`: a Cronet engine comes up — an initialized Chromium network stack (a network thread, `URLRequestContext`, a resolver with a cache, socket pools, TLS/H2/QUIC session caches). With `insecure_concurrency: N` there are N engines per node (one per connection pool), except on iOS: there it is `singleEngine`, one engine and N pools, separated by the header `-network-isolation-key` on each stream.

What is bound to the engine at start (cronet-go `startEngine`): the TCP/UDP dialer (callbacks into our sing-box dialer with `detour`), a DNS override to a local socket served by our resolver, the trusted CA bundle, enabling QUIC and congestion control, the QUIC/HTTP2 windows, the socket pool limits. What lives on a stream: the server URL, `-connect-authority` (the target), `proxy-authorization`, `-force-quic`, `Padding`, `-network-isolation-key`. So the naive server itself is **not** baked into the engine: one engine can serve different servers.

`DialEarly` can wait for `started`: a dial before `Start()` does not fail but blocks until the start. This makes a lazy start possible without changes to cronet-go.

The cost estimate (§4 — measurement): 2–5 MB of heap per engine at rest, 3–8 MB under traffic; the `libcronet` code is one per process. For comparison, the measured price of a WG/AWG endpoint is 17.5 MB (start batches, SPEC 020 / LxBox profile 519).

## 2. Problem

1. A subscription of K naive nodes brings up K engines at core start whether or not traffic goes through them; with `insecure_concurrency: N` — K×N engines on Android and desktop.
2. Core start pays for the initialization of all engines sequentially (the same sum as with WG endpoints).
3. In an LxBox probe session (a 150 MB limit) naive nodes add up with the WG pools.

By estimate the gain is tens of megabytes on a dozen nodes, not hundreds; that is the reason to measure first (§4) and build second.

## 3. Options

### A. A single engine per node on all platforms (the iOS approach)

`cronet.NaiveClientOptions.TestForceSingleEngine = true` in our `NewOutbound`. One engine and N isolated pools instead of N engines. The change is one line in the upstream file (the marker `// lx: SPEC 096`) or an lx file with a wrapper of the constructor. The gain is only for nodes with `insecure_concurrency > 1`; the price is a shared network thread for N pools (upstream lives like this on iOS). Risk: the option name says "Test…", upstream may rename it — a guard test on compilation.

### B. Lazy engine start on the first dial

`Start(StartStateStart)` does not call `client.Start()`; `DialContext`/`ListenPacket` do it under `sync.Once` (or by CAS), a start error is returned to the dial and resets the `Once` so that the next dial repeats. `Close()` stops the client in the unstarted state too (check that `NaiveClient.Close` from `clientStateCreated` is correct; by the code `Start` from a closed state answers `net.ErrClosed`).

It gives: unused nodes cost nothing, core start does not pay for engines. It does not give: nodes that urltest probes still get an engine; after the first dial the engine lives until the core stops. The price: the first request through a fresh node waits for the engine initialization (hundreds of milliseconds); the first urltest measurement of such a node is longer. Observability: `GetOutbounds`/the node status must tell "engine not up" from an error — a state, not a failure (on the model of `empty-observability-field-is-state-not-bug`).

The change is only `protocol/naive/outbound.go` (an upstream file, markers) and, if wanted, an lx file with a wrapper; cronet-go is not touched.

### C. Engine sleep on idle (level 3 of SPEC 020 for naive)

The idle-suspend tick (`route/reachability_lx.go`) sees only `adapter.IdleSuspendable` endpoints. The extension: the naive outbound implements the same interface, on idle calls `client.Close()` (Shutdown/Destroy of the engine) and recreates the client on the next dial. A full analogue of level 3 for WG: the price is recreating the engine on wake-up, on top of B. It requires that a `NaiveClient` can be created anew from the same options — the constructor is pure, `NaiveClientOptions` can be stored. The tick today iterates `Endpoints()`, outbounds need a second list — this is a change of the lx tick code, without upstream.

Do it only if the measurement shows that an engine at rest is expensive; otherwise B is enough.

### D. A shared engine per group of nodes (a cronet-go fork)

`NaiveClient` owns its engines and accepts none from outside; upstream contributions are closed; copying the client is not allowed (the owner's rule) — so a fifth fork submodule `cronet-go-lx` (pure Go bindings, `libcronet` does not need rebuilding). In it:
- an "engine profile" = a hash of engine-level parameters (the CA bundle, QUIC/CC/windows, H2 windows, pool limits); nodes with the same profile share one engine;
- the engine's dialer callback is a dispatcher by destination address (the server's host:port) to the dialer of the owning outbound (its `detour`); the resolver is a dispatcher by server name to the node's DNS options;
- the nodes' pools are separated by `-network-isolation-key` (the iOS approach);
- CAs are merged into one bundle per profile — the root of node A becomes trusted for node B (state this in the docs);
- the case that cannot be separated: two nodes with the same server host:port and different `detour` — they get separate engines (a fallback to the "own engine" profile).

The gain is (K−1) engines per profile; by estimate tens of megabytes on a dozen nodes. The price is a fork, dispatchers, a new class of races when a node closes (the engine lives while at least one node of the profile lives), a change to `.gitmodules`/CI. **Do not do this without a measurement showing that A+B is not enough.**

## 4. Measurement (the condition for a decision)

Postponed by the owner 2026-09-24 until a live naive server appears (the machine and the app side have none; the LxBox fixtures are stubs). The method: an emulator, one AAR, `adb shell dumpsys meminfo <package>` (Native Heap PSS and TOTAL PSS — Cronet memory is native, the core's pprof does not see it), a control without naive; three configs on one node — (1) one node, (2) the same with `insecure_concurrency: 4`, (3) four nodes; two measurements each — after start and after a minute of traffic. (2)−(1) = the price of three engines of one node, (3)−(1) = the price of three nodes.

Thresholds for the decision (a proposal): an engine < 3 MB at rest — do only B; 3–8 MB — A+B; > 8 MB or probe sessions hit the limit — discuss C and D.

## 5. Boundaries

- The naive wire does not change in any option: the same CONNECT streams, headers, padding.
- A/B add no new config keys; C reuses `lx.wg.idle.suspend`; D has no keys (the profile is computed).
- The server (the naive inbound) is not affected.
- Locally on darwin naive comes up only with a CGO build (tags without `with_purego`; `libcronet.a` from the module cache `cronet-go/lib/darwin_*`); a purego build has no library on darwin. The memory measurement is on the emulator anyway: the target is Android.

## 6. Acceptance criteria (for the option the owner approves)

1. The §4 measurement before and after: memory at rest and under traffic, core start with K naive nodes.
2. Units: the lazy start starts the engine exactly once under parallel dials; a start error is given to the dial and does not stick; `Close` before the first dial neither panics nor leaks.
3. A run on the emulator: a naive node under urltest in a selector, switches, stop/start ×3, `insecure_concurrency: 4` (for A).
4. Observability: a node without a running engine is visible as a state, not as an error.
