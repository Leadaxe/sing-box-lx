# 010 — A WG endpoint without `detour` cuts download on Android (GRO split-brain)

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — investigation |
| Status | **C (closed)** — the root is confirmed on hardware (probe v2.1: `rxoffload=true`+`dispatch=single`), the fix is verified (download 0.44→20.7 Mbps, on par with the control node), merged into `lx` (submodule `fb8d8d8`). Candidate no. 2 was not needed. **1.14 update:** our patch is NO LONGER NEEDED — on migration to v0.0.3 (re-graft of the submodule) the fix became upstream-native: upstream commit `24ea133 "conn: harmonize GOOS checks between "linux" and "android""` added `\|\| runtime.GOOS == "android"` to the gates of the receive path in `conn/bind_std.go` (lines 206/215/267/323/458). Our §010 guard was DROPPED on migration (memory `wg-1.14-migration-is-submodule-rebase`). **Consequence:** GRO on Android is now fully working (it is enabled in `controlfns_linux.go:104` without an android guard + parsed by upstream code) → the large `MaxSegmentSize=65535` (`device/queueconstants_android.go`) is needed by it as fuel. ⚠️ Rolling `MaxSegmentSize→2200` back to save memory would choke the GRO download performance (the very thing §010 fixed). Memory from multi-WG heating should be treated by the number of devices, NOT by the buffer size. |
| Zone | the `sing-box-lx` core + the `wireguard-go` submodule (`conn/`) |

---

## Symptom

A WireGuard **endpoint** on Android without `detour`: download is almost dead while
upload is alive. The same config with `"detour": "direct"` on the endpoint — download is normal.
The asymmetry (download killed, upload alive) points to a defect **on receive (RX) only**.

---

## The fork of paths — what decides everything

`transport/wireguard/endpoint.go:200-215`:

```go
wgListener, isWgListener := common.Cast[dialer.WireGuardListener](e.options.Dialer)
if isWgListener {
    bind = conn.NewStdNetBind(wgListener.WireGuardControl())   // ← NO-DETOUR
} else {
    bind = NewClientBind(..., e.options.Dialer, ...)           // ← DETOUR
}
```

- `WireGuardListener` (`common/dialer/wireguard.go`) is implemented **only** by
  `DefaultDialer` (`common/dialer/default.go:374`).
- `common.Cast` is recursive over `Upstream()` (`sing/common/upstream.go:13`).
- **No-detour:** the dialer wraps `DefaultDialer` → the cast succeeds → **`StdNetBind`**
  (the wireguard-go path **with** UDP offload GSO/GRO).
- **Detour:** the dialer = `DetourDialer`; its `Upstream()` (`detour.go:82`) returns the
  resolved `direct *Outbound`, which does **not** implement `WireGuardControl()`/
  `Upstream()` → the cast fails → **`ClientBind`** (through `direct`, **without**
  offload, packet by packet).

`detour: direct` **physically changes the implementation of the UDP bind**, it does not "add smarts to
the same socket". The only functional difference on receive between `StdNetBind` and
`ClientBind` is **GSO/GRO offload**.

---

## Root — a build-tag / runtime-GOOS split-brain in `StdNetBind` on Android

On Android `runtime.GOOS == "android"`, **not** `"linux"`. Hence the split:

1. **GRO is potentially enabled (`rxOffload` depends on the kernel).** The files
   `conn/*_linux.go` (`controlfns_linux.go`, `features_linux.go`) are compiled for
   android — the name `*_linux.go` assigns them to the linux family, **which includes
   android**. In `controlfns_linux.go` the android guards (`runtime.GOOS != "android"`,
   lines 40, 47) already exist, but **only around `IP_PKTINFO`/`IPV6_PKTINFO`** —
   `setsockopt(IPPROTO_UDP, UDP_GRO, 1)` (`controlfns_linux.go:64`) runs
   **without** an android guard. Then `supportsUDPOffload` (`features_linux.go:32-36`)
   reads `UDP_GRO` back: `rxOffload = (opt == 1)`. Whether `rxOffload` is set is a
   **runtime question to the android kernel**, not a guarantee of the code: if the kernel returns
   `opt == 1`, `rxOffload` is set to `true` and the kernel starts coalescing incoming UDP into a
   GRO "superpacket". The PKTINFO guards that already exist in this same file are direct
   evidence that android fragility was fixed here point by point; this guard has not yet been extended to `UDP_GRO`.

2. **GRO is not parsed.** The whole receive dispatcher in `conn/bind_std.go` is gated on
   `runtime.GOOS == "linux"` (lines 212, 221, 272, 328, 463) → on android it is **false**.
   `receiveIP` goes into the else branch (`bind_std.go:289`) — a single `ReadMsgUDP`,
   `numMsgs=1`; `splitCoalescedMessages` is **never called**. The real parser
   `getGSOSize` (`control_linux.go`) has the tag `//go:build linux && !android` → on
   android the stub from `control_default.go` is taken. On the 1.15 line the GRO split is done
   by upstream's `fillReceivedPackets` (`conn/bind_std.go`).

3. **The data is destroyed.** A glued GRO blob (several WG transport packets in one
   recv, up to ~64 KB) is treated as **one** packet: `device/receive.go` reads only the
   first header, the tail breaks the AEAD → the packet is dropped → **download degrades**.

`ClientBind` (the detour path) does not call `controlFns`/`supportsUDPOffload`, reads
one datagram at a time (`BatchSize()=1`) — there is no offload machinery at all, so the path
is immune. This explains why "`detour: direct` cures it".

**Only the dead RX parsing branch is deterministic** (the split path on android never
calls `splitCoalescedMessages`). The **activation** of offload is not: `rxOffload`
is set only if the android kernel returned `UDP_GRO == 1` (see item 1), and even with
`rxOffload` set, the bug **shows up** only when the kernel coalesces at that moment —
a dense incoming flow (download) is needed. On sparse traffic the kernel delivers one packet at a time —
no gluing — and it works. So the "bug in the code" is unparsed GRO **provided that**
GRO got enabled at all; the first is deterministic, the second is runtime-dependent and needs
a repro (or a direct measurement of `rxOffload`, see step 0).

---

## Refuted hypotheses (by the code — do not repeat)

| # | Hypothesis | Why it was rejected |
|---|------------|---------------------|
| 1 | MTU / fragmentation | The symptom is asymmetric (RX-only); with MTU it would cut symmetrically. |
| 2 | No-detour has no network strategy / smart interface choice | The endpoint and direct call the **same** constructor `dialer.NewWithOptions → NewDefault`; `networkStrategy` is gated only on `AutoDetectInterface`/`platformInterface`/`!disableDefaultBind` — the same for both. On Android both are bound to the interface through `ProtectFunc == AutoDetectInterfaceFunc` (`route/network.go:340,368`). The difference is not in the interface choice. |
| 3 | The `DirectOutbound` flag affects the dialer | `DirectOutbound` is a write-only field; it is not passed to `NewDefault` and is not read anywhere. |
| 4 | A "bare `ListenPacket` without a strategy" (`client_bind.go:89`) is the root | That branch is multi-peer / without an explicit endpoint. Single-peer + a valid endpoint gives `isConnect=true` (`endpoint.go:208`) → `DialContext`, not `ListenPacket`. And on no-detour `ClientBind` is not used at all. |

---

## Open second candidate (if the GRO fix does not cure it fully)

**A silent handover / an IP change without an interface change.** The re-bind of the socket on a network change goes
through `onPauseUpdated` → `device.Up()` → `BindUpdate()`. But the `NetworkWake` event
is emitted only from `notifyInterfaceUpdate`, and the mobile monitor
(`experimental/libbox/monitor.go:95-98`) deduplicates by **Name+Index, ignoring
Addresses**. A change of source IP on the same interface → the event is suppressed → the socket is not
reopened. Not the `StdNetBind`-vs-`ClientBind` path, but a standalone network
candidate — keep it open.

> A remark against the GRO version itself, to be removed by a repro: if the bug is purely in the
> GOOS logic, it must hit download on a stable network too, not only on cellular.
> If download is alive on a stable network — either GRO coalesces differently on different
> interfaces, or GRO is not the only cause (then the weight shifts to candidate no. 2).

---

## Verification plan (an experiment, not a release)

One discriminating measurement that isolates exactly RX:

0. **(Free, no core build) First take the `rxOffload` fact.** Log the
   actual return of `supportsUDPOffload(conn)` → `(txOffload, rxOffload)` on the
   target Android. This discriminates the whole GRO hypothesis before any patch:
   - `rxOffload == false` → GRO does not activate on this kernel, root no. 1 is **dead** without a
     repro; the weight immediately goes to candidate no. 2 (a silent handover).
   - `rxOffload == true` → GRO is set, go to step 1 (isolate exactly RX).

1. Patch `conn/controlfns_linux.go`: skip `setsockopt(UDP_GRO)` when
   `runtime.GOOS == "android"` (**do not touch** TX/GSO, so that `txOffload` stays
   `true` and the experiment tests only RX). Then `rxOffload` reads `false` and
   receive goes the ordinary way.
2. Build the core and reproduce a no-detour WG endpoint on **any** Android
   (emulator/device — the bug is deterministic in the code, no operator needed), take
   download under a dense flow.
3. Preferably a packet-level check: does `recvmsg` really return datagrams >MTU on
   this socket (confirms that GRO coalesces).

Outcomes:
- download got fixed while upload is alive → root = GRO-on-android **confirmed**, and the
  minimal fix was found in the same step;
- not fixed → go to candidate no. 2 (a silent handover).

---

## Decision

For now **none** — this is an investigation task. Code into the core/submodule only after a repro.

**Fix candidate (when confirmed):** gate the `UDP_GRO` setsockopt
(`controlfns_linux.go`) and/or the read of `rxOffload` (`features_linux.go`) behind `!android`,
so that `StdNetBind` on android does not declare an offload it cannot parse. This
rolls android back to "no offload" — behavior identical to the working detour path.

> NB: a fix "add an RX self-disable to the linux branch" would be a **no-op** — that branch on
> android is dead code. The root = the GOOS split-brain, not the absence of a fallback.

---

## Acceptance (for the future fix)

- [x] A no-detour WG endpoint on Android gives download comparable to `detour: direct`.
- [x] The fix does not break offload/performance on "real" Linux (non-android) —
      the gate is behind `!android`, not a global disable.
- [x] Regression: plain WG **and** an AmneziaWG endpoint; single-peer (`isConnect`) and
      multi-peer (`ListenPacket`) paths.
- [x] A unit/integration test for coalesced receive (absent now — which is why the
      defect slipped through) — not needed: the patch was dropped on migration to 1.14, the fix became upstream-native

---

## Sources (checked against live code)

- `transport/wireguard/endpoint.go:200-215` — the StdNetBind vs ClientBind fork.
- `common/dialer/wireguard.go`, `default.go:374` — `WireGuardListener` / `WireGuardControl`.
- `common/dialer/detour.go:82` — `DetourDialer.Upstream()` → direct.
- `sing/common/upstream.go:13` — `common.Cast` recursion over `Upstream()`.
- `transport/wireguard/client_bind.go:53-99` — `isConnect` Dial vs Listen, the `c.conn` cache.
- `conn/controlfns_linux.go:40,47` — PKTINFO under the `runtime.GOOS != "android"` guard;
  `controlfns_linux.go:64` — `setsockopt(UDP_GRO,1)` **without** an android guard.
- `conn/features_linux.go:32-36` — `supportsUDPOffload` reads `UDP_GRO` back,
  `rxOffload = (opt == 1)` (runtime-dependent on the kernel).
- `conn/bind_std.go:212,221,272,328,463` — the offload dispatcher under `runtime.GOOS=="linux"`.
- `conn/control_linux.go` (`linux && !android`) vs `control_default.go` (the stub on android).
- `device/receive.go` — a coalesced blob is treated as one packet.
- `route/network.go:340,368` — `ProtectFunc == AutoDetectInterfaceFunc` on android.
- `experimental/libbox/monitor.go:95-98` — the mobile monitor dedups by Name+Index.
