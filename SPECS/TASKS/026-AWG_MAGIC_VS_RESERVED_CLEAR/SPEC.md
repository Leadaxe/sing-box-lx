# SPEC: 026 — AWG_MAGIC_VS_RESERVED_CLEAR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) |
| Status | C (complete) |

The Cloudflare WARP reserved bytes (bytes 1–3 of the datagram) were zeroed **unconditionally
on every received packet** in all binds. AmneziaWG 2.0 writes its own
magic header into the same bytes when the padding is small → the zeroing destroys the magic →
the packet is silently dropped, including the handshake → the AWG endpoint does not come up
at all. The fix: zero the reserved bytes only when reserved is actually configured (WARP).

A bug in feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT) /
[005 AWG2_RANGED_MAGIC_HEADERS](../005-AWG2_RANGED_MAGIC_HEADERS). Found in the code
while analysing [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) (there
the root turned out to be different — path MTU; this bug did NOT show up for that user, see §1).
A defect in **our** delta (the reserved-clear is an lx mechanism for WARP on top of the fork) → in
scope (CONSTITUTION §3.1).

---

## 1. Problem / context

**Where the magic lives on receive.** `submodules/wireguard-go/device/receive.go`
`DeterminePacketTypeAndPadding` reads the type as
`binary.LittleEndian.Uint32(packet[padding:])`, where `padding` = `s1`/`s2`
(handshake init/response) or `s4` (transport). That is, the magic lies in bytes
**`[padding .. padding+3]`** from the start of the datagram. `magicHeader.Validate`
checks `start <= val <= end` for the configured range `h1..h4`.

**Reserved-clear.** For Cloudflare WARP the bind zeroes the "reserved" bytes 1–3 of the
incoming datagram (WARP echoes them, and the core needs zeros). This was done
**unconditionally** on every received packet, in all receive paths of all binds.

**The collision.** When `padding` is small (0–3), the magic range `[padding..padding+3]`
**overlaps** bytes 1–3:

| `s`-padding | magic in bytes | overlaps [1..3]? |
|---|---|---|
| 0 | [0..3] | yes |
| 1 | [1..4] | yes |
| 2 | [2..5] | yes |
| 3 | [3..6] | yes |
| ≥4 | [≥4..] | no |

With an overlap, zeroing the high bytes leaves `val ≤ 255`, which falls outside
any real `h1..h4` (hundreds of millions) → `MessageUnknownType` → the packet is
dropped. This breaks **both the handshake and the transport** → the node does not come up.

**Why it went unnoticed for so long:**
- Plain WireGuard: the type = 1/2/3/4, bytes 1–3 are already zeros → zeroing is harmless.
- AWG with `padding ≥ 4` (typical exports set `s1`/`s2` together with `h1..h4`):
  the magic is shifted past bytes 1–3 → zeroing is harmless. So issue #8 (`s1=15`,
  `s4=12`) did not suffer from THIS bug — the magic lived in bytes 12–18.
- It shows only with `s1`/`s2`/`s4` = 0..3 and ranged `h1..h4` set.

**Two bind paths** ([transport/wireguard/endpoint.go](../../../transport/wireguard/endpoint.go)
`bindDevice`):
- No detour: the dialer = `DefaultDialer` (implements `WireGuardListener`) → the fork
  `StdNetBind` (linux `receiveIP`, darwin msgx, windows `WinRingBind`).
- With a detour: another dialer → the core `ClientBind` (`transport/wireguard/client_bind.go`).

The zeroing was unconditional in **both** → the bug affected both detour and non-detour.

## 2. Goal

An AWG endpoint with ranged `h1..h4` and small padding comes up and keeps traffic flowing.
The reserved bytes are touched only in WARP mode (reserved is configured).
WARP behavior does not change; plain WG is not affected.

## 3. Requirements

### 3.1 A gate on the presence of reserved
On the 1.15 line the gate is upstream's own: the receive-clear checks the reserved of the source endpoint (`reservedForEndpoint`, in `ClientBind` also the global `reserved`), there is no `hasReserved()`; §3.1–3.3 describe the 1.14 line, §3.4 holds on both.

- Zero bytes 1–3 on receive **only** when a non-zero reserved is configured
  (`hasReserved()`): the global one (`ClientBind.reserved`) or any
  per-endpoint one (`reservedForEndpoint`).
- On send the stamp is set only when reserved is set and only on WireGuard messages — §3.4.

### 3.2 All receive-clears
Six places in the fork + one in the core, all under `hasReserved()`:
- `submodules/wireguard-go/conn/bind_std.go` `receiveIP` (linux/android batch);
- `submodules/wireguard-go/conn/bind_std.go` egress receive (the branch
  `egressProvider != nil` in the receive-fn from `Open`) — the egress-anchoring path from the
  upstream endpoint-listen refactor; upstream stamps reserved there unconditionally,
  the `hasReserved()` gate was added at the re-graft onto the base `6f5e8b1947ae`. For
  WARP-over-egress the gate still fires (the bind is created on the `isUDPListener`
  path, where `SetReservedForEndpoint` is called for each peer);
- `conn/msgx_darwin.go` `receiveSingle` + `makeReceiveMsgX` (darwin msgx —
  the active path on darwin, `supportsMsgX=true`);
- `conn/bind_windows.go` `receiveIPv4` + `receiveIPv6`;
- `transport/wireguard/client_bind.go` `receive` (the detour path, the core).

### 3.4 The reserved stamp only on WireGuard messages

- The bind puts reserved into bytes 1–3 of the datagram. For a WireGuard message these are the three zero bytes after the type; for anything else they are arbitrary data.
- The AmneziaWG burst before the initiation — handshake decoys ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)), static `i1..i5` and `Jc` junk — are not WireGuard messages and go out verbatim. A decoy imitating another protocol otherwise loses its point: for `i1 = <b 0xc0000000010811…>` bytes 1–3 are the QUIC version.
- The mechanism: an optional bind interface `conn.VerbatimSender` (`SendVerbatim`) in the fork. The device sends through it all datagrams of the burst except the last one — the initiation; that one goes through the normal `Send` with the stamp. A bind without the interface gets everything through `Send`, as before.
- All three binds with a stamp implement it: `StdNetBind`, `WinRingBind` (the fork) and `ClientBind` (the core).
- The other WireGuard messages (response, cookie, transport, keepalive) are stamped as before. Receive does not change.
- Known limitation: reserved together with `S1..S4` padding or `H1..H4` headers. The bind stamps bytes 1–3 of the datagram and does not know where the message is in it: with padding the stamp lands in the padding, with `H1..H4` it would overwrite three bytes of the magic header. To put reserved into the message header after the padding, the stamp has to move from the bind into the device, which knows the layout, and it has to be decided what the stamp means next to a magic header; that is a rework of the mechanism, not a point fix. WARP, the only consumer of reserved, uses neither padding nor `H1..H4`.

### 3.3 Isolation
- The fork: the changes in `conn/` under the `// lx:` marker, a new method `hasReserved()` on
  `StdNetBind` and `WinRingBind`. Changing the submodule is a deliberate step (CONSTITUTION §4).
- The core: `ClientBind` — an lx file entirely, `hasReserved()` added.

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

- The `c.conn` race in `ClientBind.connect()` (a fast-path read without `connAccess`) —
  a pre-existing upstream connection-caching bug, it surfaced under `-race` in the
  e2e test of this fix. It has nothing to do with reserved, but it was **fixed along the way**
  (the same file, the same release `lx.9`): the `conn` field became `atomic.Pointer[wireConn]`,
  the double-checked-locking logic is untouched. `go test -race` is clean.
- A per-source-endpoint gate on receive: for now `hasReserved()` is global (any
  reserved in the bind). A mixed WARP+AWG in one bind is unrealistic (AWG is a
  device-global field, reserved is per-peer; the modes are mutually exclusive), so
  the global gate is enough. If a per-peer mix ever becomes real —
  key the receive gate by the source address, as send already does.

## 6. References

- `submodules/wireguard-go/device/receive.go` `DeterminePacketTypeAndPadding`
  (magic = `Uint32(packet[padding:])`), `magic-header.go` `Validate`
- `submodules/wireguard-go/conn/{bind_std,msgx_darwin,bind_windows}.go`
  (receive-clear + `hasReserved`)
- `transport/wireguard/client_bind.go` (the detour bind, receive+send gates)
- [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) — where it was found (the root
  of that ticket is different: path MTU)
- Related: [025](../025-AWG_TRANSPORT_PADDING_OVERRUN) (the same graft, a crash class)
