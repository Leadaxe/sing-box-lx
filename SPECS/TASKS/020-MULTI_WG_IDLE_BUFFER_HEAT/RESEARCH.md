# 020 — Many WG/AWG nodes heat the phone: eager devices hold bufsArrs → scan-bound GC

> 🌐 Русская версия: **[RESEARCH.ru.md](RESEARCH.ru.md)**.

| Field | Value |
|------|----------|
| Type | B (bug) — the root cause is PROVEN on a reproduction (heap before/after); the fix was chosen and implemented, see [SPEC.md](SPEC.md) |
| Status | **C (complete)** — fixed by Down of inactive devices, see [SPEC.md](SPEC.md); the holder is proven by a profile on the stand (**confidence high**): 180 MB = `bufsArrs` of the recv workers of live WG devices. The workaround ("remove the extra WGs") is reproduced: 11 ep → 1 ep takes 269 MB → 0. ⚠️ **The original primary lever (a smaller `BatchSize()`) is REJECTED by the code survey — it breaks GRO receive** (the GRO unpacking array is hardcoded to `IdealBatchSize`=128; `bind_std.go:269/565`; GRO is enabled on android). **The real lever is Down of inactive devices** (lever 3) — it frees `bufsArrs` entirely and leaves the active node's GRO intact. Implemented (rc.18). **Device verification is CLOSED on Android** ([ANDROID_RESEARCH](ANDROID_RESEARCH/README.md)): heap A/B on CPH2411 — `PopulatePools.func3` (`bufsArrs`) **223.93 → 89.89 MB (−134 MB)** when 8 of 9 WGs are suspended, recv workers 18→2 = 16 × ~8.4 MB (`BatchSize=128`), about 10× the desktop figure. |
| Area | submodule `wireguard-go` (`device/receive.go`, `conn/bind_std.go` — batch size / bufsArrs) + the `sing-box-lx` core (`transport/wireguard/endpoint.go` — bind choice / lifecycle of inactive devices) |
| Related | [010-WG_ENDPOINT_GRO_SPLIT_BRAIN](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) (GRO needs the 65535 buffer — do NOT touch the size), [007-AWG_OVER_WIREGUARD_DETOUR_GUARD](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) (Suspend is the quiescing point, but does NOT free bufsArrs), memory `android-cpu-heat-multi-wg-gc` |
| Reporter | Iliya, 2026-06-28 (CPH2411 / OnePlus, Adreno 642L, Android) |

## Contents

- [Symptom](#symptom)
- [Root cause (PROVEN by an experiment on a reproduction, high confidence)](#root-cause-proven-by-an-experiment-on-a-reproduction-high-confidence)
- [False leads (excluded)](#false-leads-excluded)
- [Decision: shrink `bufsArrs` of inactive devices](#decision-shrink-bufsarrs-of-inactive-devices)
- [Why lever 1 (a smaller `BatchSize()`) does NOT work — code analysis](#why-lever-1-a-smaller-batchsize-does-not-work--code-analysis)
- [The fix logic (PRIMARY = lever 3, Down of inactive devices)](#the-fix-logic-primary--lever-3-down-of-inactive-devices)
- [Verification (the stand is available — Debug API)](#verification-the-stand-is-available--debug-api)
- [Residual risks](#residual-risks)

---

## Symptom

On Android the new 1.14 core (LxBox 2.5.0+) keeps all CPU cores at maximum and heats the
phone. The VPN works normally from the outside. The UI is closed — it still heats. At first
it looked independent of the protocol (VLESS/Trojan/WG). "Not on every device". Freeing
RAM **does not help**.

---

## Root cause (PROVEN by an experiment on a reproduction, high confidence)

The thing that heats is the **background Go garbage collector** scanning a large
pointer-dense live heap. The heap is the **`bufsArrs` of the recv workers of live WG
devices**.

### CPU (hot profile)

`runtime.gcDrain` 65.69%, `runtime.scanobject` 52.65%, `greyobject` 15%, `findObject`
11%. The GC is **scan-bound**. **There is NO crypto in the profile** (no chacha/poly/AEAD) —
the device was NOT processing traffic when the profile was taken, but the GC still burned
~3.5 cores scanning the heap.

### The holder — measured by heap inuse_space + goroutines on the stand

`PopulatePools.func3` = **269 MB (91.7%)** by `inuse_space` (these are `messageBuffers`,
`new([65535]byte)`). But they are held by **`RoutineReceiveIncoming` = 180.79 MB (61%) cum** —
the buffers sit **on the stacks of the recv workers** (`bufsArrs`); `peek` confirms that 100%
of them were handed out through `sync.Pool.Get` (in the workers' hands, not in the pool, not in
channels).

**Arithmetic (it adds up exactly):**
- 11 live wireguard endpoints (`RoutineTUNEventReader`×11).
- **22 `RoutineReceiveIncoming`, ALL on `StdNetBind` (batch=128)**, 0 on `ClientBind`.
  (2 per device: `makeReceiveIPv4` + `makeReceiveIPv6`.)
- Each holds `bufsArrs = make([]*[65535]byte, maxBatchSize)`, `maxBatchSize =
  bind.BatchSize() = 128` → **128 × 65535 ≈ 8 MB**, filled IMMEDIATELY when the goroutine
  starts (`receive.go:99-102`) and held for the whole lifetime by a strong reference.
- **22 × 8 MB = 176 MB ≈ 180.79 MB.** ✅

### A/B on the stand (Debug API `/diag/pprof`) — what is proven

| State | PopulatePools | RoutineReceiveIncoming | devices | recv |
|---|---|---|---|---|
| baseline (11 ep) | 269 MB | 180 MB | 11 | 22 |
| switch the active node WARP→home | 269 MB | 180 MB | 11 | 22 |
| **config with 1 endpoint + reload** | **0 MB** | **0 MB** | **1** | **2** |

1. **The buffers do NOT fall asleep.** Switching the active node/group does NOT free memory —
   inactive devices hold `bufsArrs` just like the active one.
2. **Memory ∝ the number of endpoints, not activity.** 11 ep → 1 ep: 269 MB → 0. That is
   Iliya's workaround, reproduced by the profile.

### Why batch=128 (and NOT 1)

`endpoint.go:200-202`: the bind is `StdNetBind` **if and only if**
`e.options.Dialer` implements `dialer.WireGuardListener`; otherwise `ClientBind` (batch=1).
WARP/AWG endpoints use a `WireGuardListener` dialer → `StdNetBind` →
`BatchSize()=128` on android (`bind_std.go:322`, `linux||android → IdealBatchSize=128`).
Earlier versions of this SPEC were wrong in both directions: the first — `bufsArrs`=8 MB, but
without proof; the second — "batch=1, held by channels/sync.Pool" (wrong: on the stand the bind
is `StdNetBind`, batch=128, and the holder is `bufsArrs`, NOT the channels/victim cache).

### Why scanobject is 52% although `[65535]byte` is noscan

The GC does not scan the inside of byte buffers. What burns CPU is the **pointers**: `*[65535]byte` in `bufsArrs`
(an array of pointers) + the pointer-dense `QueueInbound/OutboundElement`
(`buffer`/`packet`/`keypair`/`endpoint`/`peer`, `receive.go:28-34`), which are born
from these buffers under load and live in pools/channels. The number of pointers ∝ the number of
devices, **not** the buffer size.

### The role of MaxSegmentSize 2200 → 65535 (1.13 → 1.14)

The only thing that changed between 1.13 and 1.14 in this area is `MaxSegmentSize`
2200→65535 (submodule commit `2e0774f`, for GRO; `downLocked`/pools/channels/batch are
**identical** in 1.13↔1.14, verified by diff). It inflated the **bytes** of the holder ×30
(`bufsArrs` 22×128×2200 ≈ 6 MB → ×65535 ≈ 176 MB). A ×30 resident heap → more frequent
GC cycles → the same pointers are scanned more often → `scanobject` dominates. **MaxSegmentSize
is the trigger for "appeared in 1.14" (volume), but NOT the root holder** — the holder (eager
recv workers with a full batch) existed in 1.13 too, it was just cheaper.

---

## False leads (excluded)

- **`MaxSegmentSize` 65535 → 2200** — the buffer is needed for UDP_GRO (see [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md),
  the upstream-native fix in 1.14). A rollback would choke download speed. It is the volume
  trigger, not the holder — rolling it back is wrong.
- **Suspend draining of device channels / the sync.Pool victim cache** — REJECTED by the profile:
  the holder is the `bufsArrs` of the recv workers (61% cum), NOT the channels (`decryption.c` etc.) and NOT the
  victim cache. Proven: switching the node (which triggers Suspend) does NOT free
  memory.
- **lazy `sync.Pool` / a smaller `PreallocatedBuffersPerPool`** — irrelevant: `bufsArrs`
  holds the buffers by a STRONG reference, not through the pool/semaphore.
- **oomkiller / FreeOSMemory** — excluded (not active on Android by default).

---

## Decision: shrink `bufsArrs` of inactive devices

The holder = `maxBatchSize × 65535 × 2 recv × N_devices`. The active node needs
batch=128 for GRO throughput; inactive ones (they receive ~0 packets) do not. Goal: give inactive
devices a **small batch** (e.g. 8) → 8×65535×2 ≈ 1 MB/device instead of
16 MB.

> ⚠️ **A "lazy bufsArrs" in its naive form is IMPOSSIBLE.** On every `recv`, `StdNetBind.receiveIP`
> (`bind_std.go:260-279`) takes `getMessages()` — a fixed array of
> `IdealBatchSize=128` `ipv6.Message` — and maps **each** `bufs[i] → msgs[i].Buffers[0]`,
> then `ReadBatch(*msgs, 0)` reads into the whole array in one syscall. You cannot give it a `bufs`
> that is shorter or has holes. What has to shrink is **the batch itself** (both `bufsArrs` and `getMessages`,
> consistently), not a lazy fill of a fixed array.

### The throughput measurement is DONE on the stand (2026-06-29)

Method: a static arm64 `curl` in `/data/local/tmp` on the device, a download through the
tunnel (active WARP), `--resolve` to bypass DNS (DNS from the shell does not go through the tunnel),
`-k` (glibc curl does not find the CA store on Android). 50 MB × 5 runs.

- **Baseline (batch=128): 10.7 MB/s median (≈86 Mbit/s)**, steady at 9.1–11.2.
- **CPU under load (download active, 8s):** `Syscall6` **36%**, `scanobject` 6%,
  crypto ~3% (`aes.encryptBlock` 1.5%). CPU idle (no download): `Syscall6` 33.6%,
  `scanobject` 3.85%.

**Conclusion: an A/B of "batch 128 vs 16" on this class of channel is UNINFORMATIVE — and that is
the result.** Throughput is bounded by the **WARP channel + syscall overhead (36% CPU)**, NOT by
batch processing. GRO/batch saves syscalls and affects speed only at hundreds of
Mbit/s or gigabits; at ~86 Mbit/s the channel is the bottleneck long before that. So **reducing
the batch on a typical mobile/WARP channel does NOT drop speed.**

### Candidate levers (recommendation after the measurement)

> ⚠️ **UPDATED (submodule code survey): lever 1 is REJECTED — it breaks GRO receive.**
> This section originally put "a globally smaller `BatchSize()`" as PRIMARY. Reading the
> `wireguard-go` code **disproved** it: `BatchSize()` **cannot** be reduced without breaking
> GRO. Mechanics (see the detailed analysis in "The fix logic" below):
> - GRO on receive is **ENABLED** on android — `UDP_GRO` is set without an android gate
>   (`conn/controlfns_linux.go:90-104`; [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) gated under `!android` only GSO on
>   SEND, not GRO receive), so `rxOffload=true`.
> - On the GRO path `receiveIP` (`bind_std.go:267-275`) reads coalesced packets and calls
>   `splitCoalescedMessages`, which unpacks **one** GRO packet into **up to 64**
>   datagrams (`udpSegmentMaxDatagrams=64`). `readAt = len(*msgs) − IdealBatchSize/64`
>   (`bind_std.go:269`) **hardcodes `IdealBatchSize`=128**, and the message array has to
>   hold the unpacked result.
> - Cutting `bufsArrs`/batch to 8 → the array cannot hold a 64-datagram unpack →
>   `"splitting coalesced packet resulted in overflow"` (`bind_std.go:565`) **or**
>   a panic from the mismatch of `bufs`(8) vs `getMessages`(128). GRO cannot be choked ([SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md),
>   download would drop).
> **Conclusion:** "a single `BatchSize()` point" is technically unsound — it conflicts with GRO,
> which this very SPEC protects in [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md). **The feasible lever is No. 3 (Down of inactive devices):**
> `BindClose` terminates the recv workers and frees `bufsArrs` ENTIRELY, **without touching the GRO
> of the active node** (its batch stays 128). This is not the "most expensive fallback" but
> **the only viable one**. Implemented on branch `lx-spec020-idle-suspend`
> (see [SPEC.md](SPEC.md) §13).

1. ~~**[PRIMARY] A globally smaller batch on the android client** (`StdNetBind.BatchSize()`
   128→e.g. 8–16).~~ **REJECTED — breaks GRO** (see the box above). It would have cut `bufsArrs`
   from 8 MB to ~0.5–1 MB per recv goroutine, and on a mobile/WARP channel throughput does not drop
   — but the GRO receive message array must hold `IdealBatchSize`=128 slots for the
   unpacking of a coalesced packet, so it cannot be cut without overflow/panic.
2. **[SECONDARY] Dynamic batch: active=128, inactive=small.** ⚠️ Inherits the same
   GRO problem as lever 1 for the idle node: as long as `rxOffload=true` on the idle socket, a small batch will
   break its recv path. Viable ONLY if **GRO receive is also turned off** on the idle device
   (then a plain `ReadBatch` without split, any array size is fine). More complex than
   lever 3 and without its gain (the buffers are still held), so it was not chosen.
3. **[FEASIBLE / PRIMARY] Down of inactive devices** (BindClose terminates
   `RoutineReceiveIncoming`, the defer at `receive.go:104-110` frees `bufsArrs`). It cuts
   fully (to 0 per device) and **keeps the GRO of the active node**. Cost: switching the
   node does NOT suspend (proven), and the selector keeps members up for the urltest health check →
   a criterion "inactive AND unreachable from the active routing tree" is needed, plus reversibility
   (wake-on-dial). Implemented through a reachability walk on branch `lx-spec020-idle-suspend`.
   Since levers 1/2 fell away because of GRO, this is **the only working path**, not an expensive reserve.

---

## Why lever 1 (a smaller `BatchSize()`) does NOT work — code analysis

Cutting `BatchSize()` was considered as the main lever. The submodule code survey disproved
it; lever 3 (Down) became the main one. Below is the reasoning for the rejection.

**What was proposed.** `bufsArrs = make([]*[65535]byte, maxBatchSize)` (`receive.go:89`),
where `maxBatchSize = bind.BatchSize()`. For `StdNetBind` on android it is **128** → 8 MB per
recv goroutine × 22 = 176 MB. Cut `BatchSize()` 128→8 in `conn/bind_std.go:322` →
`bufsArrs` shrinks proportionally. The throughput measurement showed that on a mobile/WARP channel
speed does not drop from this (see above). At first glance — "one line".

**Why it breaks (GRO receive).** `bufsArrs` cannot be cut independently of the message array
of the GRO unpacking, and that one is rigidly tied to `IdealBatchSize`=128:

- **GRO on receive is ENABLED on android.** `UDP_GRO` is set for all linux/android kernels
  ≥5.12 without an android gate (`conn/controlfns_linux.go:90-104`); the android gate is only
  on `IP_PKTINFO`/sticky. `features_linux.go:22` → `rxOffload = (getsockopt UDP_GRO == 1)`
  → on modern android `rxOffload=true`. ([SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) gated under `!android` **GSO on
  send**, not GRO receive — they are different things.)
- **The GRO path needs a full array for the unpacking.** With `rxOffload=true`, `receiveIP`
  (`bind_std.go:267-275`) reads coalesced packets into the tail of the array and calls
  `splitCoalescedMessages`, which unpacks **one** GRO packet into **up to 64** datagrams
  (`udpSegmentMaxDatagrams=64`). The start position: `readAt = len(*msgs) −
  IdealBatchSize/udpSegmentMaxDatagrams` (`bind_std.go:269`) — **`IdealBatchSize`=128 is
  hardcoded**, not `s.BatchSize()`. And `getMessages()` (`bind_std.go:72`) allocates
  `make([]ipv6.Message, IdealBatchSize)` — also 128.
- **Consequence.** If only `BatchSize()` is cut (`bufsArrs`→8) while `getMessages`/`readAt`
  stay at 128 — a **mismatch** of `bufs`(8) vs array(128) → an out-of-bounds panic. If
  everything is cut consistently to 8 — one GRO packet of 64 datagrams **does not fit** into an
  8-slot array → `errors.New("splitting coalesced packet resulted in overflow")`
  (`bind_std.go:565`). So the earlier claim "packet loss is excluded, the array is just
  shorter" is **wrong for the GRO path**: the array there is not "just shorter", it must hold
  `IdealBatchSize` slots for the unpacking.
- GRO **cannot** be choked to work around this — it is needed for download throughput ([SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md),
  the upstream-native fix in 1.14; without GRO speed drops).

**Conclusion.** "A single `BatchSize()` point" is technically unsound: it conflicts with GRO receive,
which this very SPEC protects in [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md). Lever 1 (and lever 2, which inherits the same problem)
are rejected.

## The fix logic (PRIMARY = lever 3, Down of inactive devices)

**The point.** `device.Down()` of an inactive device closes the bind → terminates both
recv goroutines → their defer (`receive.go:104-110`) **frees `bufsArrs` entirely** (to 0
per device). The active node stays `Up` with the full batch=128 → **GRO is intact where it
is needed**. This is the only path that cuts the holder without breaking GRO.

**What it needs (and why it costs more than one line):** the criterion "which devices to shut down"
is non-trivial — switching the active node does NOT suspend (proven by the A/B), and the selector keeps members up for the
urltest health check. So only a device that is **idle AND unreachable
from the active routing tree** (final / rule target / active selector choice / member of
the active urltest pool / detour) can be shut down. Plus reversibility: wake-on-dial (on Up — a new handshake,
Down zeroes the crypto session). The implementation — a reachability walk + an event-driven cache + an idle tick
on branch `lx-spec020-idle-suspend`; the analysis is in [SPEC.md](SPEC.md)
§13 and the live-check plan in [TEST_PLAN_idle_suspend.md](TEST_PLAN_idle_suspend.md).

**Effect:** N inactive devices × ~16 MB (2 recv × 8 MB) → 0; the GC heating goes away
in proportion to the number of devices shut down. `MaxSegmentSize` (65535) and the batch of the active node are NOT
touched → GRO is intact.

---

## Verification (the stand is available — Debug API)

- **Done — proof of the root cause:** heap `/diag/pprof?profile=heap` at different numbers of
  endpoints: 11 ep → 269 MB, 4 ep → 104 MB, 1 ep → 0. The holder ∝ the number of devices,
  linearly. `RoutineReceiveIncoming` cum 180 MB at 11 ep.
- **Done — throughput measurement:** baseline batch=128 = 10.7 MB/s; the bottleneck = the channel/
  syscall, not batch (CPU profile under load).
- **For the fix (lever 3, Down):** run [TEST_PLAN_idle_suspend.md](TEST_PLAN_idle_suspend.md)
  — take the heap before/after the idle window: `RoutineReceiveIncoming`/`PopulatePools` inuse_space
  must drop in proportion to the number of devices shut down (~16 MB per device → 0).
  The throughput of the active node does not change (its batch=128 is not touched). ~~A build with `BatchSize()`=8~~
  — rejected (breaks GRO, see "Why lever 1 does not work").
- Commands: `adb forward tcp:9269`; `GET /diag/pprof?profile=heap&query=gc=1`;
  `GET /diag/pprof?profile=profile&query=seconds=8` (CPU); download —
  `curl -sk --resolve speed.cloudflare.com:443:<ip> .../__down?bytes=52428800`.

## Residual risks
1. ~~**A fast channel** (was the risk of lever 1).~~ Removed: lever 1 (a smaller batch) is rejected —
   it breaks GRO. Lever 3 (Down) does NOT touch the batch of the active node, so it has no throughput risk
   on a fast channel. But it brings its own risk — **the handshake on wake**: Down
   zeroes the crypto session, the first packet after wake-up waits for a new handshake (a latency
   spike, not a loss; see TEST_PLAN "No flapping" + min-dwell).
2. A device's "inactivity" is not trivial: switching the node does NOT suspend; the selector
   keeps all members up for the health check. Lever 3 needs a correct criterion
   (idle AND unreachable from the active tree) and reversibility (re-Up on a real dial). This is
   the main implementation complexity (the reachability walk) — but since lever 1 fell away because of GRO,
   there is no alternative.
3. 2 recv goroutines per device (v4+v6) — each holds its own `bufsArrs`. `Down` closes the
   bind → both terminate → both `bufsArrs` are freed (lever 3 hits both automatically).
