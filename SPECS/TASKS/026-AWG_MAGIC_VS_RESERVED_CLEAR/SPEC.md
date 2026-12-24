# SPEC: 026 — AWG_MAGIC_VS_RESERVED_CLEAR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) |
| Status | C (complete) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). For an AmneziaWG endpoint the layer stamps the reserved bytes itself, on WireGuard messages without a padding or a type word of their own, never on the junk or the templates; on receive it clears them only in the datagrams of the peer that has `reserved`. Plain WireGuard leaves them to the module. Code: [`link_lx.go`](../../../transport/wireguard/link_lx.go), test `TestReservedOnMessagesOnly`.

An AWG endpoint with small padding (`s1`/`s2`/`s4` = 0..3) and ranged `h1..h4` did not come
up: the core silently dropped all its packets, including the handshake. The cause: every bind
unconditionally zeroed the Cloudflare WARP reserved bytes (bytes 1–3 of the datagram) on each
received packet, while AmneziaWG 2.0 with small padding writes its magic header into the same
bytes. The fix: zero the reserved bytes only when reserved is configured (WARP).

A bug in feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) /
[005 AWG2_RANGED_MAGIC_HEADERS](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md). Found in the code
while analysing [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) (it has
a different root — path MTU; this bug did not show up for the issue author, see §1).
The defect is in the delta of the fork (the reserved-clear is an lx mechanism for WARP), so it is in
scope (CONSTITUTION §3.1).

---

## 1. Problem / context

**Where the magic lives on receive.** `submodules/wireguard-go/device/receive.go`
`DeterminePacketTypeAndPadding` reads the type as
`binary.LittleEndian.Uint32(packet[padding:])`, where `padding` = `s1`/`s2`
(handshake init/response) or `s4` (transport). The magic lies in bytes `[padding .. padding+3]` from the start of the datagram. `UintRange.Contains`
checks `start <= val <= end` for the configured range `h1..h4`.

**Reserved-clear.** For Cloudflare WARP the bind zeroes the "reserved" bytes 1–3 of the
incoming datagram (WARP echoes them, and the core needs zeros). This was done
unconditionally on every received packet, in all receive paths of all binds.

**The collision.** When `padding` is small (0–3), the magic range `[padding..padding+3]`
overlaps bytes 1–3:

| `s`-padding | magic in bytes | overlaps [1..3]? |
|---|---|---|
| 0 | [0..3] | yes |
| 1 | [1..4] | yes |
| 2 | [2..5] | yes |
| 3 | [3..6] | yes |
| ≥4 | [≥4..] | no |

With an overlap, zeroing the high bytes leaves `val ≤ 255`, which falls outside
any `h1..h4` found in exports (hundreds of millions) → `MessageUnknownType` → the packet is
dropped. This breaks both the handshake and the transport → the node does not come up.

**When the bug shows:**

- Plain WireGuard: the type = 1/2/3/4, bytes 1–3 are already zeros → zeroing is harmless.
- AWG with `padding ≥ 4` (typical exports set `s1`/`s2` together with `h1..h4`):
  the magic is shifted past bytes 1–3 → zeroing is harmless. Issue #8 (`s1=15`,
  `s4=12`) is not affected by this bug: the magic there is in bytes 12–18.
- The bug shows only with `s1`/`s2`/`s4` = 0..3 and ranged `h1..h4` set.

**Two bind paths** ([protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go)
`bindDevice`):
- No detour: the dialer = `DefaultDialer` (implements `WireGuardListener`) → the fork
  `StdNetBind` (linux `receiveIP`, darwin msgx, windows `WinRingBind`).
- With a detour: another dialer → the core `ClientBind` (`transport/wireguard/client_bind.go`).

The zeroing was unconditional in both → the bug affected both detour and non-detour.

## 2. Goal

An AWG endpoint with ranged `h1..h4` and small padding comes up and keeps traffic flowing.
The reserved bytes are touched only in WARP mode (reserved is configured).
WARP behavior does not change; plain WG is not affected.

## 3. Requirements

### 3.1 A gate on the presence of reserved
- Zero bytes 1–3 on receive only for a datagram whose source endpoint has a non-zero
  reserved. The bind keeps a map `reservedForEndpoint`; `transport/wireguard/endpoint.go`
  fills it only for peers with a non-zero reserved. `ClientBind` also falls back to its own
  `reserved` (the detour bind has one server).
- The gate is upstream's (in the fork and in the core); our delta here is §3.4 only. On the
  1.14 line the gate was ours, a global `hasReserved()` — see [HISTORY.md](HISTORY.md).
- On send the stamp is set only when reserved is set and only on WireGuard messages — §3.4.

### 3.2 All receive-clears
Three places in the fork + one in the core, all gated by the source endpoint:
- `submodules/wireguard-go/conn/bind_std.go` — one wrapper in `Open` over every receive
  function: the per-socket ones (`receiveIP` on linux/android, `makeReceiveMsgX` on darwin) and
  the egress receive (`egressProvider != nil`);
- `conn/bind_windows.go` `receiveIPv4` + `receiveIPv6`;
- `transport/wireguard/client_bind.go` `receive` (the detour path, the core).

### 3.3 Isolation
- The receive gate is upstream code, nothing of ours.
- §3.4 is ours: in the fork `conn.VerbatimSender` and its implementations under the `// lx:` marker
  (changing the submodule is a separate step, CONSTITUTION §4); in the core a `// lx: SPEC 026`
  block in `transport/wireguard/client_bind.go`.

### 3.4 The reserved stamp only on WireGuard messages

- The bind puts reserved into bytes 1–3 of the datagram. For a WireGuard message these are the three zero bytes after the type; for anything else they are arbitrary data.
- The AmneziaWG burst before the initiation — handshake decoys ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)), static `i1..i5` and `Jc` junk — are not WireGuard messages and go out verbatim. A decoy imitating another protocol otherwise loses its point: for `i1 = <b 0xc0000000010811…>` bytes 1–3 are the QUIC version.
- The mechanism: an optional bind interface `conn.VerbatimSender` (`SendVerbatim`) in the fork. The device sends through it all datagrams of the burst except the last one — the initiation; that one goes through the normal `Send` with the stamp. A bind without the interface gets everything through `Send`.
- All three binds with a stamp implement it: `StdNetBind`, `WinRingBind` (the fork) and `ClientBind` (the core).
- The other WireGuard messages (response, cookie, transport, keepalive) are all stamped by the bind. The change does not affect receive.
- Known limitation: reserved together with `S1..S4` padding or `H1..H4` headers. The bind stamps bytes 1–3 of the datagram and does not know where the message is in it: with padding the stamp lands in the padding, with `H1..H4` it would overwrite three bytes of the magic header. To put reserved into the message header after the padding, the stamp has to move from the bind into the device, which knows the layout, and it has to be decided what the stamp means next to a magic header; that is a rework of the mechanism. WARP, the only consumer of reserved, uses neither padding nor `H1..H4`.

## 4. Acceptance criteria

- e2e red/green: a pair of Devices through `StdNetBind` and through `ClientBind` with `padding=0`
  (the magic in bytes 0–3) — packet delivery GREEN with the fix, timeout RED without.
  (`device/awg_stdnetbind_reserved_lx_test.go`,
  `transport/wireguard/awg_detour_clientbind_lx_test.go`.)
- The `hasReserved()` gate is pinned by unit tests (`conn/reserved_gate_lx_test.go`,
  `transport/wireguard/client_bind_reserved_lx_test.go`) — on the 1.14 line; on 1.15 the gate is upstream's and both tests are gone.
- WARP: with reserved set, the zeroing/stamp work as before.
- §3.4: a device with reserved, `i1` in the form of a QUIC long header, and `Jc`; the server is a plain UDP socket. `i1` arrives byte for byte, the junk has no reserved, the initiation starts with type 1 and reserved. Through `StdNetBind` (`device/lx_reserved_verbatim_test.go`) and through `ClientBind` (`transport/wireguard/client_bind_verbatim_lx_test.go`). Without the fix both tests fail: on the wire `c0a1b2c3…` instead of `c0000000…`.
- All GOOS (linux/darwin/windows) build; the fork `go test ./device ./conn` and
  the core `-tags with_awg,with_gvisor` are green; `gofmt` is clean.

## 5. Out of scope

- The `c.conn` race in `ClientBind.connect()` (a fast-path read without `connAccess`) surfaced under
  `-race` in the e2e test of this fix. It has nothing to do with reserved. On the 1.15 line upstream's `ClientBind` already
  keeps `conn` in an `atomic.Pointer[wireConn]`; nothing of ours is left there.
- A mixed WARP+AWG in one bind: the receive gate is keyed by the source endpoint, so an AWG peer without
  reserved next to a WARP peer keeps its magic.

## 6. References

- `submodules/wireguard-go/device/receive.go` `DeterminePacketTypeAndPadding`
  (magic = `Uint32(packet[padding:])`), `noise-types.go` `UintRange.Contains`
- `submodules/wireguard-go/conn/{bind_std,bind_windows}.go`
  (receive-clear by `reservedForEndpoint`, `VerbatimSender`)
- `transport/wireguard/client_bind.go` (the detour bind, receive+send gates)
- [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) — where it was found (the root
  of that ticket is different: path MTU)
- Related: [025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) (the same graft, a crash class)
