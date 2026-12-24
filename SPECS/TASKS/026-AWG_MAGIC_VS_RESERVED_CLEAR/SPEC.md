# SPEC: 026 — AWG_MAGIC_VS_RESERVED_CLEAR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) |
| Status | C (complete) |

An AWG endpoint with small padding (`s1`/`s2`/`s4` = 0..3) and ranged `h1..h4` did not come
up: the core silently dropped all its packets, including the handshake. The cause: every bind
unconditionally zeroed the Cloudflare WARP reserved bytes (bytes 1–3 of the datagram) on each
received packet, while AmneziaWG 2.0 with small padding writes its magic header into the same
bytes. The fix: zero the reserved bytes only when reserved is configured (WARP). On the 1.15 line this and the stamp on
send are done by our AmneziaWG layer (§3).

A bug in feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) /
[005 AWG2_RANGED_MAGIC_HEADERS](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md). Found in the code
while analysing [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) (it has
a different root — path MTU; this bug did not show up for the issue author, see §1).
The defect is in the delta of the fork (the reserved-clear is an lx mechanism for WARP), so it is in
scope (CONSTITUTION §3.1).

---

## 1. Problem / context

The code in this section — the binds, `DeterminePacketTypeAndPadding` — is the `wireguard-go` fork in which the bug was found.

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

**Two bind paths** (the choice was in `bindDevice` of `protocol/wireguard/endpoint.go`):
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
- Bytes 1–3 are zeroed on receive only for a datagram that came from a peer with a non-zero `reserved`:
  `linkDevice.Receive` asks `reservedPeer` before decoding
  ([`link_lx.go`](../../../transport/wireguard/link_lx.go)). The sender is told by its address: the one the peer last
  answered from, and for a peer named by a domain that has not answered yet — any address of the name with the port of the peer.
  An IPv4 address inside IPv6 (`::ffff:…`) is the same address.
- When every peer of the endpoint has `reserved` (the usual WARP, one peer), the address is not compared: WARP may
  answer from another one (`TestReservedInAnswersFromAnotherAddress`, `TestReservedPeer`).
- An AmneziaWG endpoint without `reserved` is not touched at all, so the magic header arrives as it was sent.
- Plain WireGuard is left to the module: it zeroes the bytes and stamps them itself (`udp/transport.go`, `udp/endpoint.go`
  of `sing-wireguard`), also only when a peer has `reserved`.

### 3.2 All receive-clears
- For an AmneziaWG endpoint there is one place, `linkDevice.Receive`: every datagram passes it, from a socket of our own and
  from one dialed through a `detour`. The module is not told about `reserved` of such an endpoint
  (`Link.Endpoint` hands it zeros), so it neither clears nor stamps.

### 3.3 Isolation
- The rule is in our own file, `link_lx.go`, and in `awgLayer.stampsReserved`.
- In the `sing-wireguard` fork one condition is ours: a cookie reply is stamped only when there is something to
  stamp (`source.Reply` in `udp/endpoint.go`), or it would overwrite the bytes the layer has put there.

### 3.4 The reserved stamp only on WireGuard messages

- Reserved goes into bytes 1–3 of the datagram. For a WireGuard message these are the three zero bytes after the type; for anything else they are arbitrary data.
- The AmneziaWG burst before the initiation — handshake decoys ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)), static `i1..i5` and `Jc` junk — are not WireGuard messages and go out verbatim. A decoy imitating another protocol otherwise loses its point: for `i1 = <b 0xc0000000010811…>` bytes 1–3 are the QUIC version.
- The mechanism: the burst goes out through `linkPeer.sendBurst`, which does not stamp; the messages of the module go through `linkPeer.send`, which stamps the encoded datagram.
- What is stamped: the initiation, the response, the data and keepalives, and a cookie reply to the peer that has `reserved` (`linkSource.Reply`).
- A message is stamped only when its kind has no padding (`S1`–`S4` of that kind is 0) and its type word is the standard one (`stampsReserved`): behind a padding or in a word from `H1..H4` there is no place for the three bytes, and the stamp would spoil the padding or the header.
- A peer with `reserved` in an endpoint with padding or `H1..H4`: such messages have no place for the bytes. They are neither stamped on the way out nor cleared on the way in (`awgLayer.decode`), and the node works as without the key; the padding and the type word stay whole, the nonce of the header protection with them ([SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md)). Test `TestReservedWithoutPlace`.

## 4. Acceptance criteria

- Ranged `h1..h4` without padding pass both ways against the `wireguard-go` fork, over a socket of our own
  (`TestAWGAgainstReference`, the profile "ranged headers without padding") and through a detour
  (`TestLinkOverDetour`).
- §3.4: `TestReservedOnMessagesOnly` — a node with reserved, `i1` in the form of a QUIC long header, and `Jc`; the server is a plain UDP socket. `i1` arrives byte for byte, the junk is as long as it was made, the initiation starts with type 1 and reserved; over a socket of our own and through a detour.
- WARP's answers carry the bytes and are taken, from a server given by an address and by a domain
  (`TestReservedInAnswers`); a cookie reply carries them only to that peer (`TestReservedInCookieReply`).
- WARP: with reserved set, the zeroing/stamp work as before. A live WARP server was not run on the 1.15 line since 2026-12-24.
- On the 1.14 line, on `StdNetBind` and `ClientBind`: a pair of Devices with `padding=0`, delivery GREEN with the fix, timeout RED without; without the fix of §3.4 — `c0a1b2c3…` on the wire instead of `c0000000…`. The tests are named in [HISTORY.md](HISTORY.md).
- All GOOS (linux/darwin/windows) build; `gofmt` is clean.

## 5. Out of scope

- A mixed WARP+AWG in one endpoint needs nothing more: the gate goes by the sender, so an AWG peer without
  reserved next to a WARP peer keeps its magic and the nonce of the header protection (`TestReservedOfAnotherPeer`).

## 6. References

- `transport/wireguard/link_lx.go` — `Link.Endpoint`, `linkPeer.send`, `linkPeer.sendBurst`, `linkSource.Reply`, `linkDevice.Receive`,
  `reservedPeer`; `awg_layer.go` `stampsReserved`
- `submodules/sing-wireguard/udp/{transport,endpoint}.go` — the clear and the stamp for plain WireGuard
- The first implementation: `submodules/wireguard-go/device/receive.go` `DeterminePacketTypeAndPadding`
  (magic = `Uint32(packet[padding:])`), `conn/{bind_std,bind_windows}.go`
- [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) — where it was found (the root
  of that ticket is different: path MTU)
- Related: [025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) (the same graft, a crash class)
