# SPEC: 112 — TAILSCALE_DIRECT_PATH_SEND_HEADROOM

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a regression from our graft: the AWG change in wireguard-go breaks Tailscale |
| Status | D (done) — option A, released in `v1.14.2-lx.10`; the Tailscale direct path was checked in the field 2026-09-29 |
| Branch | `lx` |
| Base | `350f92ae1` (v1.14.2-lx.9) |
| Related | Issue [#33](https://github.com/Leadaxe/sing-box-lx/issues/33); [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) (the invariant `MessageEncapsulatingTransportSize`: was 0, now 8); [SPEC 051](../051-UPSTREAM_MERGES/SPEC.md) (re-graft); field analysis 2026-09-29 |

> **This code is not on the 1.15 line since 2026-12-24.** Tailscale there is `sing-tailscale` on top of `sing-wireguard` ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)); the `replace` of our `wireguard-go` fork serves only the AmneziaWG tests, and there is no `offset` agreed between two libraries. AmneziaWG is a layer of the core and does not reach the Tailscale tunnel. Below is the 1.14 line.

**Touches:** `submodules/wireguard-go` (`device/noise-protocol.go`, possibly `device/send.go`,
`device/peer.go`), [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) (the section on load-bearing invariants and the re-graft procedure).

## Why

A Tailscale node does not pass traffic to a peer as soon as a direct UDP path to the peer is established. Through DERP
traffic flows. From the outside the node looks healthy: status running, the device list is filled in, the device
check (`tailcfg.PingDisco`) answers. A TCP connection to the peer fails after 15 s
(`context deadline exceeded`, the [SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) timeout).

### Cause

1. The AWG graft zeroed the headroom before the packet in our wireguard-go:
   `submodules/wireguard-go/device/noise-protocol.go:71`, `MessageEncapsulatingTransportSize = 0`.
   In sagernet/wireguard-go the value is 8.
2. This value goes as the `offset` parameter into `conn.Bind.Send()` (`device/peer.go:191`,
   `device/peer.go:502`).
3. The `replace` in `go.mod` is global, so the WireGuard device inside Tailscale is built from the same
   fork.
4. On the direct UDP path magicsock accepts only `offset == 8`
   (`sagernet/tailscale@v1.102.1-sing-box-1.14-mod.5`, `wgengine/magicsock/rebinding_conn.go:85`) and
   otherwise returns an error. It writes the Geneve header for the peer relay into the headroom.
5. The path through DERP contains no check (`buff[offset:]`), and disco messages do not
   go through this function. That is why ping and traffic through the relay work.

[SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) calls zero a load-bearing invariant of the graft, with the reason "sing-box-lx does not use the headroom".
For a WireGuard node that is true, for Tailscale it is not.

### Field facts (2026-09-29)

- Core 1.14.2-lx.8, Android, a `tailscale` node without `detour` and without an exit node, the peer on the same Wi-Fi.
- The default tailnet policy (allow all), all nodes of one user, no tags.
- The same peer and port from the same phone are reachable through other Tailscale clients.
- Trace-level log, order of events:
  1. `wg: [peer] - Sending handshake initiation` (no direct path yet, goes through DERP);
  2. `magicsock: disco: node [peer] now using <lan-ip>:<port>`, `new contact ... via=direct`;
  3. `wg: [peer] - Received handshake response`;
  4. 15 s later `Retrying handshake because we stopped hearing back after 15 seconds`;
  5. `wg: [peer] - Failed to send handshake initiation: RebindingUDPConn.WriteWireGuardBatchTo: [unexpected] offset (0) != Geneve header length (8)`.
- At the `info` and `debug` levels the error is not visible: the tsnet `Logf` is mapped to `trace`.

### Why it went unnoticed

- The graft checks ([SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md), the re-graft procedure) cover `transport/wireguard`,
  `protocol/wireguard` and a live AWG tunnel. A Tailscale node is not in them.
- The constant changes no types, the build passes.
- Only the direct path fails; a node behind a `detour`, where no direct path is built, works.

## What

The WireGuard device that Tailscale creates passes `offset == 8` to `Bind.Send()`, and before
every packet the buffer has 8 free bytes. The behavior of WireGuard and AWG nodes does not change.

### Conditions

1. A Tailscale node, a direct UDP path to the peer: the handshake and data go out without the `offset` error.
2. A Tailscale node, a path through DERP: works as before the change.
3. A WireGuard node without AWG fields: the bytes on the wire are the same as before the change.
4. An AWG node (2.0 and 3.x: `s1`–`s4`, `h1`–`h4`, `i1`–`i5`, header protection, padding): the bytes on
   the wire are the same as before the change. The headroom does not get into the datagram.
5. Changing `s4` on the fly (moving an item into `RoutineEncryption`) works as before the change.

### Change options

Option A is implemented: the checks below passed (section "Implementation"). Option B is the fallback.

**A. Return the constant 8 globally.** The current `send.go` already computes the layout as
`[headroom][padding s4][header][content]` and everywhere adds the headroom to the padding
(`plaintextOffset`, `outboundLayout`, `RoutineReadFromTUN`, `RoutineEncryption`). If this holds on
all send paths, the change comes down to one constant and removes the difference from upstream. What to check:
- the handshake, cookie, junk and `i1`–`i5` paths: the buffer is built with headroom and goes out with the same `offset`;
- the WireGuard node's `Bind` (`transport/wireguard`) strips the headroom and does not send it to the network;
- `MaxContentSize` shrinks by 8: MTU and `allocLength` do not give `EMSGSIZE` on AWG with padding
  (a [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) finding of 2026-06-10).

**B. Headroom per device.** If A breaks the AWG layout: a device field, 8 without obfuscation and 0 with
AWG parameters; the constant in the offsets is replaced by the field. More expensive on re-graft, so only
if A does not pass.

A change in tailscale (removing the `offset` check) is not considered: we have no tailscale fork, and the headroom
is needed for the peer relay.

## Test

1. A unit test in `submodules/wireguard-go/device`: a `Bind` stub records `offset` and the buffer contents;
   for a device without obfuscation `offset == 8`, the packet starts at `buf[8]`.
2. An AWG unit test: the datagram at the `Bind` output is byte-for-byte equal to the reference from before the change (the existing 8
   AWG tests stay green).
3. A unit or integration test for a Tailscale node: sending through `RebindingUDPConn` without the
   `offset` error.
4. Device: a Tailscale node without `detour`, the peer on the same network, TCP to the peer opens; the trace log
   has no `WriteWireGuardBatchTo: [unexpected] offset` line.
5. Device: a live AWG tunnel (2.0 and 3.x) and plain WireGuard work.

## Documents

- [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md): the invariant `MessageEncapsulatingTransportSize = 0` is replaced with the actual rule — 8, as in
  upstream; the re-graft procedure checks the headroom in all buffers that go into `Bind.Send()`.
- `docs-lx/lx-changelog.md`, the index `SPECS/README.md`: a task row.

## Implementation

Option A. In `submodules/wireguard-go`:

- `device/noise-protocol.go`: `MessageEncapsulatingTransportSize = 8`, the line as in upstream.
- `device/send.go`: the handshake, response, cookie and `i1`–`i5` buffers are allocated with headroom, the datagram
  is built after it; the cookie goes out with `offset` = headroom (was 0).
- `device/noise-protocol.go`, `JunkPackets`: junk buffers with headroom.
- The data and keepalive path (`plaintextOffset`, `outboundLayout`, `RoutineReadFromTUN`,
  `RoutineEncryption`) already added the headroom to the padding, no change was needed.

Checked in the code: `StdNetBind`, `WinRingBind` and `ClientBind` strip `offset` before writing to the socket,
`reserved` is written after the headroom. `MaxContentSize` shrank by 8, as in upstream; the `MaxMessageSize`
buffer holds the headroom for any `s4` from uapi at the tunnel MTU.

Tests:

- `device/lx_send_headroom_test.go`: a pair of devices (WireGuard, AWG 2.0 with `jc`/`s1`–`s4`/`h`/`i1`/`i3`,
  AWG 3.x with header protection and padding). A `Bind` wrapper checks `offset == 8`, overwrites the headroom with
  `0xff`, as magicsock does with the Geneve header, and passes traffic in both directions. With the constant 0 the test
  fails.
- `protocol/tailscale/send_headroom_lx_test.go`: the headroom equals `packet.GeneveFixedHeaderLength`.
- The existing tests of `device`, `transport/wireguard`, `protocol/wireguard` are green; the submodule
  builds for windows/linux/android/ios.
