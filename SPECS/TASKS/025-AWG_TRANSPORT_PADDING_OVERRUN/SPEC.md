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
the AWG wiring, so they are in scope (CONSTITUTION §3.1). The fixes go into
`submodules/wireguard-go` (a separate step on the submodule, CONSTITUTION §4): plain WireGuard (`s4=0`) does not execute the broken branches, so the fix
has to live where the obfuscation lives.

## Contents

- [1. Problem / context](#1-problem--context)
- [2. Goal](#2-goal)
- [3. Requirements](#3-requirements)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. Out of scope](#5-out-of-scope)
- [6. References](#6-references)

---

## 1. Problem / context

Five defects, all under the `with_awg` tag, all in `submodules/wireguard-go/device`.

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
only the injection paths are vulnerable. On the 1.15 line upstream removed `InputPacket` and
rebuilt the buffers; the remaining injection path `InputPackets` (`newInputElement`) and the other send
paths size the buffer through `outboundLayout`/`placeOutbound` (`device/lx_buffers.go` of the fork),
with room for `s4` and the tail.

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
  that could kill a goroutine are checked on the spot — a second layer to the
  fail-fast validation of [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) (which catches
  `jmin>jmax` in the builder but does not cover the raw UAPI path).

## 3. Requirements

### 3.1 Transport padding (`send.go`)
- `InputPacket` / `InputPackets`: `allocLength += device.paddings.transport` —
  the buffer is allocated with a margin for the shift.
- `RoutineSequentialSender`: the manual byte-by-byte loop is replaced with an overlap-safe
  `copy` (memmove). If the buffer is too small (`need > len(elem.buffer)`) —
  a defensive grow through the pool; if `need > MaxMessageSize` (cannot be sent as a single
  WG message; the sing allocator also returns `nil` for `size > 65536`) —
  the packet is dropped with an `Errorf`, without overflowing memory.

### 3.2 rx duplicate (`receive.go`)
- The repeated `rxBytes`/timers block is removed; one remains (as in upstream).

### 3.3 Value guards
- `send.go` `SendHandshakeInitiation`: when `jmax < jmin` — swap the local
  bounds (rejecting the config is the job of [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md),
  here only protection from the panic on the raw UAPI path).
- `obf.go` `parseObfLen`: the length of `i1`–`i5` is clamped to `[0, MaxMessageSize]`;
  the four builders (`obf_rand`/`obf_randchars`/`obf_randdigits`/`obf_datasize`)
  call it instead of a bare `strconv.Atoi`.
- `magic-header.go` `Generate`: `high := int64(h.end) - int64(h.start) + 1` —
  widening before the arithmetic, so that the full range does not give a zero bound.

### 3.4 Isolation
- All fixes are in `submodules/wireguard-go/device` (the fork is entirely under the AWG graft).
  We add no upstream seams outside the submodule. The tests are alongside, in `device/` (package
  `device`, internal): `transport_padding_test.go` (a pair of devices over an in-memory bind/tun,
  `s4=60`) and `obf_guards_test.go`.

## 4. Acceptance criteria

- `transport_padding_test.go` is red on `1adc4c7` (the same panic `[123] length
  76`), green with the fix; both injection paths and the tun path (the in-place branch) are covered.
- `obf_guards_test.go`: `parseObfLen` clamps sign/magnitude; a full-range
  magic header does not panic; a `jmin>jmax` triple brings the tunnel up without a panic.
- `go test ./device/` is green; `go build ./device/` and `go vet ./device/` are clean;
  the core builds with the full `LX_TAGS` (`with_awg` enabled).
- Device-verified: an AmneziaWG profile that crashed under load keeps traffic flowing;
  download in the statistics is not doubled.

## 5. Out of scope

- Extending the fail-fast validation of [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) to
  `i1`–`i5` / `s4` in `awgIpcLines` — here only the runtime guards in the fork (the second
  layer). Config-level rejection of broken values is a separate step, if it is needed.
- An upper limit for `s4` in the UAPI/option layer: the overrun is eliminated, a huge `s4`
  now gives a controlled drop + `Errorf` instead of a crash; a hard limit is out of scope.
- Synchronizing `paddings.*`/`headers.*` under a mutex on the data path: there is a
  race (lock-free reads, writes under `ipcMutex`), but it does not trigger in production —
  the single `IpcSet` is called before `Up` (`transport/wireguard/endpoint.go`),
  there is no live reconfiguration. If it appears — make it `atomic` or document
  the IpcSet-before-Up contract.

## 6. References

- `submodules/wireguard-go/device/send.go` — `InputPacket`/`InputPackets`
  (alloc), `RoutineSequentialSender` (the shift), `SendHandshakeInitiation` (junk)
- `submodules/wireguard-go/device/receive.go` — `RoutineSequentialReceiver`
  (the rx duplicate)
- `submodules/wireguard-go/device/obf.go` `parseObfLen` + `obf_*.go` (builders)
- `submodules/wireguard-go/device/magic-header.go` `Generate`
- `submodules/wireguard-go/device/transport_padding_test.go`,
  `obf_guards_test.go`
- [003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) / [005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) /
  [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) — the features the defects belong to
- Release: `v1.14.0-lx.8-rc.1` (`docs-lx/lx-changelog.md`)
