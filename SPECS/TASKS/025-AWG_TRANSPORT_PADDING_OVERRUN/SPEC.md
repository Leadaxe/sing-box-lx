# SPEC: 025 — AWG_TRANSPORT_PADDING_OVERRUN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) |
| Status | C (complete) |

An AmneziaWG profile with `s4 > 0` killed the process with `SIGABRT` on the first data
packet: transport padding (`s4`) wrote past the end of the outgoing buffer. The defect is in
the AWG delta of the fork (the merged `wireguard-go` fork + AmneziaWG 2.0 obfuscation). The
analysis exposed four more defects of this delta: in three a value from the config or
subscription kills the send or receive goroutine, in one the receive statistics are doubled. All five are fixed.

A bug in feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) (magic header
— [005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md), junk — [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md)).
The main overrun was found on a device (CPH2411, an AmneziaWG profile with `s4=60`):
the app disappeared 20–90 s after connecting. The defects are in the delta of the fork and
the AWG wiring, so they are in scope (CONSTITUTION §3.1). All of them were in that fork,
`submodules/wireguard-go`; the 1.14 line ships it with the fixes. On the 1.15 line the obfuscation is our layer around
`sing-wireguard`, and §3 says how each defect is ruled out there.

## Contents

- [1. Problem / context](#1-problem--context)
- [2. Goal](#2-goal)
- [3. Requirements](#3-requirements)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. Out of scope](#5-out-of-scope)
- [6. References](#6-references)

---

## 1. Problem / context

Five defects, all under the `with_awg` tag, all in `submodules/wireguard-go/device`. The code quoted in
this section is the graft as it was when they were found; how it works on the 1.15 line is in §3.

### 1.1 Transport padding overrun (the main one, `SIGABRT`)

`RoutineSequentialSender` (`send.go`), when `paddings.transport (s4) > 0`,
shifts the packet content right by `s4` bytes inside `elem.buffer`, to
make room for a random prefix:

```go
for i := len(elem.packet) - 1; i >= 0; i-- {
    elem.buffer[i+padding] = elem.buffer[i]   // ← index out of range
}
```

But the injection paths `InputPacket` / `InputPackets` (`send.go`) allocate
`elem.buffer` tightly — `allocLength` includes headers, data,
`PaddingMultiple` (the WG alignment to 16) and the encryption overhead, but not `s4`.
After encryption `elem.packet` starts at `elem.buffer[0]`, so the shift by
`s4` goes past the end. On the device: payload 28 → buffer 76, sealed 64,
`s4=60` → a write to `elem.buffer[63+60] = [123]` at length 76 →
`panic: runtime error: index out of range [123] with length 76` → `SIGABRT`
of the whole process. Deterministic, on the first data packet. The base path
(`NewOutboundElement`, `send.go:69`) takes `MaxMessageSize` — there is enough room there;
only the injection paths are vulnerable.

### 1.2 Double rx accounting (statistics corruption)

`RoutineSequentialReceiver` (`receive.go`) contained the block
`peer.rxBytes.Add(...)` + timers (`keepKeyFreshReceiving`,
`timersAnyAuthenticatedPacket*`, `timersDataReceived`) twice in a row —
the AmneziaWG re-graft inserted it again (upstream `1adc4c7^` has it once).
Consequence: every received batch doubled `peer.rxBytes` (download in the statistics
was overstated twofold) and triggered `keepKeyFreshReceiving` one extra time.

### 1.3 `jmax < jmin` → handshake panic

`SendHandshakeInitiation` (`send.go`) generates the junk size via
`rand.Int(..., big.NewInt(int64(jmax-jmin+1)))`. With `jmax < jmin` the argument is ≤ 0
→ `rand.Int` panics. UAPI (`uapi.go`) validates `jc`/`jmin`/`jmax` only
individually (`> 0`), not the relation between them; the raw UAPI path bypassing `awgIpcLines` (see
[008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md)) stays open.

### 1.4 Lengths of the `i1`–`i5` obf templates have no bounds

The builders `newRandObf` / `newRandCharObf` / `newRandDigitsObf` /
`newDataSizeObf` (`obf_*.go`) parsed the length via `strconv.Atoi` with no check.
A negative length → `dst[written:written+obfLen]` with `obfLen < 0` → a slice
bounds panic; a huge one → `make([]byte, ObfuscatedLen(0))` in
`SendHandshakeInitiation` = a multi-gigabyte allocation → OOM. A broken subscription killed
the tunnel on the first handshake.

### 1.5 A magic header over the full range → a zero bound

`magicHeader.Generate` (`magic-header.go`) computed `high := int64(h.end - h.start
+ 1)` — the arithmetic is done in `uint32` before widening. For the range
`0-4294967295` (`newMagicHeader` accepts it, `end >= start`) `uint32`
overflows to 0 → `rand.Int(0)` panics. The defect is masked by `mergeWithDevice`:
it rejects overlapping headers. The protection against the panic is accidental here.

## 2. Goal

An AmneziaWG profile with obfuscation does not kill the process:

- `s4 > 0` keeps traffic flowing (the overrun is eliminated, the buffer has a margin);
- the rx statistics are exact (the duplicate is removed);
- values from the config/subscription (`jmin`/`jmax`, `i1`–`i5`, the magic range)
  that could kill a goroutine do not reach it: they are an error when the endpoint is built.

## 3. Requirements

### 3.1 Transport padding (`awg_layer.go`, `encode`)
- The room for `s4` is in front of the packet from the start: `awgLayer.apply` adds it to `FrontHeadroom` of the
  module, and the padding is written there after encryption with `ExtendHeader`. Nothing is shifted.
- A buffer without that room in front, or without room for a trailer behind, is replaced by a larger one, and the message is
  copied; there is no write past the end.
- The content padding of AWG 3.x is cut to the room left behind the packet (`padContent`).

### 3.2 rx duplicate (`link_lx.go`)
- The traffic of a peer is counted in one place, `linkPeer.Authenticated`: the module calls it once per batch of
  packets it has accepted, and the source it names carries the bytes of that batch.

### 3.3 Value guards
- `jmax < jmin` is an error of `validateSizes` ([008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md)). `burst` relies on it:
  there is no way to the layer around `newAWGLayer`.
- `awg_template.go` `parseTemplateTag`: a length in `i1`–`i5` outside 0–65535 is an error naming the field.
- `Range.Pick` of the `sing-wireguard` fork counts the span in `uint64`, so the full range `0-4294967295` gives no
  zero bound.

### 3.4 Isolation
- All of it is in our own package `transport/wireguard`; `Range` is in `lx.go` of the `sing-wireguard` fork.
- In the `wireguard-go` fork the same defects are fixed in place, in `device/`: `outboundLayout` and `RoutineEncryption`
  (`s4`), one rx block in `receive.go`, `JunkPackets` (swaps the bounds), `parseObfLen`, `UintRange.PickOne`. The 1.14
  line ships that code; on 1.15 it is used by the tests of the layer only.

## 4. Acceptance criteria

- Packets of many sizes from 40 to 1280 bytes with `s4` of 3–20 bytes pass both ways against the fork:
  `TestAWGAgainstReference` (`transport/wireguard/awg_reference_test.go`).
- `TestPacketTemplateErrors`: a negative length, 70000 and garbage in `i4` give an error naming `i4`;
  `TestAWGLayerJminGreaterThanJmax`: an error and no panic; `TestRangePick` in the `sing-wireguard` fork: the full
  range is not a constant.
- The rx counter after a handshake is exactly the 92 bytes of the response (`TestPeerStatusSession`).
- On the fork: `transport_padding_test.go` is red on `1adc4c7` (the same panic `[123] length
  76`), green with the fix; both injection paths and the tun path are covered; `obf_guards_test.go` covers the guards.
- Device-verified on the 1.14 line, on the `wireguard-go` fork: an AmneziaWG profile that crashed under load keeps
  traffic flowing; download in the statistics is not doubled.

## 5. Out of scope

- The limits of `jc`/`jmin`/`jmax`, `s1`–`s4` and the keepalive themselves —
  [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md).
- Changing the parameters of a running endpoint: the layer is immutable (`awgLayer`), a new config builds a new endpoint.
  In the fork `paddings.*`/`headers.*` were read without the lock they were written under, and this was safe
  only because the single `IpcSet` came before `Up`.

## 6. References

- `transport/wireguard/awg_layer.go` — `apply`, `padContent`, `encode`, `burst`; `awg_template.go` `parseTemplateTag`;
  `link_lx.go` `linkPeer.Authenticated`
- `submodules/sing-wireguard/lx.go` — `Range.Pick`
- The first implementation: `submodules/wireguard-go/device/` — `send.go`, `receive.go`, `noise-protocol.go`
  `JunkPackets`, `obf.go` `parseObfLen`, `noise-types.go` `UintRange.PickOne`; tests `transport_padding_test.go`,
  `obf_guards_test.go`
- [003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) / [005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) /
  [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) — the features the defects belong to
- Release: `v1.14.0-lx.8-rc.1` (`docs-lx/lx-changelog.md`)
