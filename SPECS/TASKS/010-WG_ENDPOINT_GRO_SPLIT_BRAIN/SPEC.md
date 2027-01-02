# SPEC: 010 — WG_ENDPOINT_GRO_SPLIT_BRAIN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — investigation |
| Status | D (done) — fixed and verified on a device; since 1.14 the fix is upstream's, our patch is dropped; on 1.15 the socket code is another one (see "Decision") |
| Zone | the `sing-box-lx` core + the `wireguard-go` submodule (`conn/`) |

## Contents

- [Symptom](#symptom)
- [The fork of paths — `detour` changes the UDP bind implementation](#the-fork-of-paths--detour-changes-the-udp-bind-implementation)
- [Root — a build-tag / runtime-GOOS split-brain in `StdNetBind` on Android](#root--a-build-tag--runtime-goos-split-brain-in-stdnetbind-on-android)
- [Refuted hypotheses (by the code — do not repeat)](#refuted-hypotheses-by-the-code--do-not-repeat)
- [Open second candidate (if the GRO fix does not cure it fully)](#open-second-candidate-if-the-gro-fix-does-not-cure-it-fully)
- [Verification plan (an experiment, not a release)](#verification-plan-an-experiment-not-a-release)
- [Decision](#decision)
- [Acceptance criteria](#acceptance-criteria)
- [Sources (checked against live code)](#sources-checked-against-live-code)

---

## Symptom

Before the fix a WireGuard endpoint on Android without `detour` cut download to 0.44 Mbps while
upload was alive. The same config with `"detour": "direct"` on the endpoint gave a normal download.
The asymmetry (download killed, upload alive) pointed to a defect on receive (RX) only.

---

## The fork of paths — `detour` changes the UDP bind implementation

`transport/wireguard/endpoint.go:200-215`:

```go
wgListener, isWgListener := common.Cast[dialer.WireGuardListener](e.options.Dialer)
if isWgListener {
    bind = conn.NewStdNetBind(wgListener.WireGuardControl())   // ← NO-DETOUR
} else {
    bind = NewClientBind(..., e.options.Dialer, ...)           // ← DETOUR
}
```

- `WireGuardListener` (`common/dialer/wireguard.go`) is implemented only by
  `DefaultDialer` (`common/dialer/default.go:374`).
- `common.Cast` is recursive over `Upstream()` (`sing/common/upstream.go:13`).
- **No-detour:** the dialer wraps `DefaultDialer` → the cast succeeds → `StdNetBind`
  (the wireguard-go path with UDP offload GSO/GRO).
- **Detour:** the dialer = `DetourDialer`; its `Upstream()` (`detour.go:82`) returns the
  resolved `direct *Outbound`, which does not implement `WireGuardControl()`/
  `Upstream()` → the cast fails → `ClientBind` (through `direct`, without
  offload, packet by packet).

`detour: direct` changes the implementation of the UDP bind. The only functional difference on receive between `StdNetBind` and
`ClientBind` is GSO/GRO offload.

---

## Root — a build-tag / runtime-GOOS split-brain in `StdNetBind` on Android

On Android `runtime.GOOS == "android"`, not `"linux"`. Hence the split:

1. **GRO is potentially enabled (`rxOffload` depends on the kernel).** The files
   `conn/*_linux.go` (`controlfns_linux.go`, `features_linux.go`) are compiled for
   android — the name `*_linux.go` assigns them to the linux family, which includes
   android. In `controlfns_linux.go` the android guards (`runtime.GOOS != "android"`,
   lines 40, 47) exist only around `IP_PKTINFO`/`IPV6_PKTINFO` —
   `setsockopt(IPPROTO_UDP, UDP_GRO, 1)` (`controlfns_linux.go:64`) runs
   without an android guard. Then `supportsUDPOffload` (`features_linux.go:32-36`)
   reads `UDP_GRO` back: `rxOffload = (opt == 1)`. Whether `rxOffload` is set is a
   runtime question to the android kernel, not a guarantee of the code: if the kernel returns
   `opt == 1`, `rxOffload` is set to `true` and the kernel starts coalescing incoming UDP into a
   GRO "superpacket". The PKTINFO guards in this same file show that
   android was fixed here point by point; the guard was not extended to `UDP_GRO`.

2. **GRO is not parsed.** The whole receive dispatcher in `conn/bind_std.go` is gated on
   `runtime.GOOS == "linux"` (lines 212, 221, 272, 328, 463) → on android it is false.
   `receiveIP` goes into the else branch (`bind_std.go:289`) — a single `ReadMsgUDP`,
   `numMsgs=1`; `splitCoalescedMessages` is never called. The parser
   `getGSOSize` (`control_linux.go`) has the tag `//go:build linux && !android` → on
   android the stub from `control_default.go` is taken.

3. **Packets are lost.** A glued GRO blob (several WG transport packets in one
   recv, up to ~64 KB) is treated as one packet: `device/receive.go` reads only the
   first header, the tail breaks the AEAD → the packet is dropped → download degrades.

`ClientBind` (the detour path) does not call `controlFns`/`supportsUDPOffload`, reads
one datagram at a time (`BatchSize()=1`) — there is no offload machinery, so the path
is not affected and `detour: direct` cures it.

**Only the dead RX parsing branch is deterministic** (the split path on android never
calls `splitCoalescedMessages`). The activation of offload is not: `rxOffload`
is set only if the android kernel returned `UDP_GRO == 1` (see item 1), and even with
`rxOffload` set, the bug shows up only when the kernel coalesces at that moment —
a dense incoming flow (download) is needed. On sparse traffic the kernel delivers one packet at a time —
no gluing — and it works. The bug has two parts: unparsed GRO is
deterministic in the code, enabling GRO depends on the runtime and needs
a repro or a direct measurement of `rxOffload` (see step 0).

---

## Refuted hypotheses (by the code — do not repeat)

| # | Hypothesis | Why it was rejected |
|---|------------|---------------------|
| 1 | MTU / fragmentation | The symptom is asymmetric (RX-only); with MTU it would cut symmetrically. |
| 2 | No-detour has no network strategy / smart interface choice | The endpoint and direct call the same constructor `dialer.NewWithOptions → NewDefault`; `networkStrategy` is gated only on `AutoDetectInterface`/`platformInterface`/`!disableDefaultBind` — the same for both. On Android both are bound to the interface through `ProtectFunc == AutoDetectInterfaceFunc` (`route/network.go:340,368`). The difference is not in the interface choice. |
| 3 | The `DirectOutbound` flag affects the dialer | `DirectOutbound` is a write-only field; it is not passed to `NewDefault` and is not read anywhere. |
| 4 | A "bare `ListenPacket` without a strategy" (`client_bind.go:89`) is the root | That branch is multi-peer / without an explicit endpoint. Single-peer + a valid endpoint gives `isConnect=true` (`endpoint.go:208`) → `DialContext`, not `ListenPacket`. And on no-detour `ClientBind` is not used at all. |

---

## Open second candidate (if the GRO fix does not cure it fully)

**A silent handover / an IP change without an interface change.** The re-bind of the socket on a network change goes
through `onPauseUpdated` → `device.Up()` → `BindUpdate()`. But the `NetworkWake` event
is emitted only from `notifyInterfaceUpdate`, and the mobile monitor
(`experimental/libbox/monitor.go:95-98`) deduplicates by Name+Index, ignoring
Addresses. A change of source IP on the same interface → the event is suppressed → the socket is not
reopened. This is a standalone network candidate, unrelated to the
`StdNetBind`/`ClientBind` fork. The GRO fix cured the symptom completely, the candidate was not needed.

An objection to the GRO version, which a repro removes: if the bug is purely in the
GOOS logic, it must hit download on a stable network too, not only on cellular.
If download is alive on a stable network — either GRO coalesces differently on different
interfaces, or GRO is not the only cause (then the weight shifts to candidate no. 2).

---

## Verification plan (an experiment, not a release)

One discriminating measurement that isolates exactly RX:

0. **(Free, no core build) First take the `rxOffload` fact.** Log the
   actual return of `supportsUDPOffload(conn)` → `(txOffload, rxOffload)` on the
   target Android. This discriminates the whole GRO hypothesis before any patch:
   - `rxOffload == false` → GRO does not activate on this kernel, root no. 1 is dead without a
     repro; the weight immediately goes to candidate no. 2 (a silent handover).
   - `rxOffload == true` → GRO is set, go to step 1 (isolate exactly RX).

1. Patch `conn/controlfns_linux.go`: skip `setsockopt(UDP_GRO)` when
   `runtime.GOOS == "android"` (do not touch TX/GSO, so that `txOffload` stays
   `true` and the experiment tests only RX). Then `rxOffload` reads `false` and
   receive goes the ordinary way.
2. Build the core and reproduce a no-detour WG endpoint on any Android
   (emulator/device — the bug is deterministic in the code, no operator needed), take
   download under a dense flow.
3. Preferably a packet-level check: does `recvmsg` return datagrams >MTU on
   this socket (confirms that GRO coalesces).

Outcomes:
- download got fixed while upload is alive → root = GRO-on-android confirmed, and the
  minimal fix was found in the same step;
- not fixed → go to candidate no. 2 (a silent handover).

---

## Decision

The root is confirmed on hardware: probe v2.1 showed `rxoffload=true` and `dispatch=single`.

**The fix on the 1.13 base:** the `UDP_GRO` setsockopt (`controlfns_linux.go`) and the read of `rxOffload`
(`features_linux.go`) are gated behind `!android`, so that `StdNetBind` on android does not declare an
offload it cannot parse. This rolls android back to "no offload" — behavior identical to the working
detour path. Download rose from 0.44 to 20.7 Mbps, on par with the control node. The fix is merged into
`lx` (submodule `fb8d8d8`).

**Since 1.14 the patch is not needed.** On migration to wireguard-go v0.0.3 (re-graft of the submodule) the
fix became upstream's: upstream commit `24ea133 "conn: harmonize GOOS checks between "linux" and "android""`
added `|| runtime.GOOS == "android"` to the gates of the receive path in `conn/bind_std.go` (lines
206/215/267/323/458). Our guard was dropped on migration.

**On the 1.15 line since 2026-12-24** there is neither `StdNetBind` nor `ClientBind`: the socket is opened by
`sing-wireguard`, and one file serves linux and android
([`udp/batch_linux.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/batch_linux.go), the name of the file assigns android to
it too). `newBatchConn` turns `UDP_GRO` on, `readPackets` cuts what arrived by the segment size from the control message;
neither looks at `runtime.GOOS`, so the split-brain of this task cannot come back in that form. When the kernel refuses
the offload on receive, GRO is turned off and reading goes on. A socket dialed through a `detour` takes the same path
only when the detour returns a bare `*net.UDPConn`; any other conn is read through `sing` without the offload code.
Checked by code, not on a device.

> ⚠️ On the 1.14 line GRO on Android is enabled (`controlfns_linux.go:104`, without an android guard) and parsed by
> upstream code, so it needs the large `MaxSegmentSize=65535`
> (`device/queueconstants_android.go`). Rolling `MaxSegmentSize` back to 2200 to save memory would cut
> download speed again. Treat memory growth from many WG devices by their number, not by the buffer size.
> On 1.15 a read with GRO takes a 64 KiB buffer for the same reason.

A fix "add an RX self-disable to the linux branch" on the 1.13 base would be a no-op: that branch on
android is dead code. The root is the GOOS split-brain, not the absence of a fallback.

---

## Acceptance criteria

- [x] A no-detour WG endpoint on Android gives download comparable to `detour: direct`.
- [x] The fix does not break offload/performance on Linux (non-android) —
      the gate is behind `!android`, not a global disable.
- [x] Regression: plain WG and an AmneziaWG endpoint; single-peer (`isConnect`) and
      multi-peer (`ListenPacket`) paths.
- [x] A unit/integration test for coalesced receive (there was none, and the
      defect went unnoticed) — not needed: the patch was dropped on migration to 1.14, the fix became upstream-native

---

## Sources (checked against live code)

The files and lines are those of the 1.13 base, on which the defect was found.

- `transport/wireguard/endpoint.go:200-215` — the StdNetBind vs ClientBind fork.
- `common/dialer/wireguard.go`, `default.go:374` — `WireGuardListener` / `WireGuardControl`.
- `common/dialer/detour.go:82` — `DetourDialer.Upstream()` → direct.
- `sing/common/upstream.go:13` — `common.Cast` recursion over `Upstream()`.
- `transport/wireguard/client_bind.go:53-99` — `isConnect` Dial vs Listen, the `c.conn` cache.
- `conn/controlfns_linux.go:40,47` — PKTINFO under the `runtime.GOOS != "android"` guard;
  `controlfns_linux.go:64` — `setsockopt(UDP_GRO,1)` without an android guard.
- `conn/features_linux.go:32-36` — `supportsUDPOffload` reads `UDP_GRO` back,
  `rxOffload = (opt == 1)` (runtime-dependent on the kernel).
- `conn/bind_std.go:212,221,272,328,463` — the offload dispatcher under `runtime.GOOS=="linux"`.
- `conn/control_linux.go` (`linux && !android`) vs `control_default.go` (the stub on android).
- `device/receive.go` — a coalesced blob is treated as one packet.
- `route/network.go:340,368` — `ProtectFunc == AutoDetectInterfaceFunc` on android.
- `experimental/libbox/monitor.go:95-98` — the mobile monitor dedups by Name+Index.
