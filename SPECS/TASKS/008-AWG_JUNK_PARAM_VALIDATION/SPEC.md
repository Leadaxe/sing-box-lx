# SPEC: 008 — AWG_JUNK_PARAM_VALIDATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) |
| Status | C (complete) |

AmneziaWG values that crash the process, take its memory or do not fit the format are rejected at the
config level, when the endpoint is built (§3.1): `sing-box check` and the start fail with an error that
names the field. A value that only keeps this node's handshake from completing is not an error but a
warning in the log (§3.2): the other nodes keep working.

A bug in the feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.md).
Found while analyzing [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) /
[issue #2](https://github.com/Leadaxe/sing-box-lx/issues/2). A bug of our delta
(the merged wireguard-go fork + our AWG wiring) → in scope (CONSTITUTION §3.1).
What changed and when is in [HISTORY.md](HISTORY.md).

---

## 1. Problem / context

The first implementation, the `wireguard-go` fork that the 1.14 line still ships, takes any uint32 for
`jc`/`jmin`/`jmax` and any uint16 for `s1`–`s4` and trusts them later, in the goroutines of the handshake
timer and of the send path. What that led to there:

- `jmin > jmax` is an inverted range. The first version of the graft passed it to `rand.Int`,
  which panics on an argument ≤ 0. Later `JunkPackets` swapped the pair
  ([SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)), but the config was still wrong.
- `jc` datagrams of up to `jmax` bytes are all built in memory before every initiation: at 4294967295
  the process is killed for lack of memory (on a 32-bit system the slice itself cannot be allocated, a
  panic).
- `s4` near the size of the message buffer puts the payload past its end: a slice out of range on the
  first keepalive or the first packet read from the TUN, from 65512 up.
- `s1`–`s4` and `persistent_keepalive_interval` over 65535 were rejected by the device, but only at
  `IpcSet`, that is at start: `sing-box check` passed them.
- `jmax`, `s1`, `s2` over the UDP payload limit crash nothing: the datagram fails to send, or cannot
  exist, and this one node never comes up with nothing in the log that names the cause. For a junk
  packet the failed send also ends the burst before the initiation.

On the 1.15 line the values are used by our own layer
([`awg_layer.go`](../../../transport/wireguard/awg_layer.go)), and it relies on the checks of §3 having been
made: `burst` builds all the junk in memory at once and picks a size from `jmax − jmin + 1`. The last
bullet holds as it is: the first failed send ends the attempt (`sendInitiation` in `link_lx.go`).

## 2. Goal

A value that crashes the process is rejected when the endpoint is built with a clear error. A value that
works, even an unusual one, keeps working. A dead node stays one dead node and says why: an error stops
the whole config, and a subscription with one broken node must not do that.

## 3. Requirements

### 3.1 Errors

| Field | Limit | Where the number comes from |
|-------|-------|-----------------------------|
| `jmin` | ≤ `jmax` | an inverted range; amneziawg-go checks the same |
| `jc` | 65535 | the uint16 of amneziawg-tools and the kernel module |
| `jc` × `jmax` | 8388608 (8 MiB) | the memory of one burst |
| `jmax`, when `jc` > 0 | 65535 | the same uint16 |
| `s1` | 65379 | the largest UDP payload there is, 65527 over IPv6, minus the 148-byte initiation |
| `s2` | 65435 | the same minus the 92-byte response |
| `s3` | 65535 | uint16; the client neither sends a cookie reply on its own nor depends on receiving one |
| `s4` | 63487 | 65535 minus 2048: a packet of the smallest IPv6 MTU, 1280 bytes, still fits a datagram and a pooled buffer with it |
| `persistent_keepalive_interval`, the end of a range too | 65535 | WireGuard keeps the interval in 16 bits |

Below the `s4` limit large packets may still not fit; they are not sent, and the MTU warning of
[SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) names it. The limits are the same on every system. On the
1.14 line `s4` is limited by the buffer of the device: 65495, on Windows 1976, on iOS 1660.

Not limited: `jc > 0` without `jmin`/`jmax` (empty junk is skipped, the tunnel comes up) and sizes
without `jc` (no junk is built, so `jmax` is not checked either).

What the reference implementations check: amneziawg-tools and the kernel module parse `jc`, `jmin`,
`jmax` and `s1`–`s4` as uint16 and nothing else; amneziawg-go v1 rejects `jmax`, `148 + s1` and
`92 + s2` from 65535; amneziawg-go v3 checks only `jmin <= jmax`. The README of the kernel module
recommends `Jc ≤ 128`, and `Jmax ≤ 1280`, `S1 ≤ 1132`, `S2 ≤ 1188` for an MTU of 1280. These are
recommendations: a node over them works, so they are not limits here.

### 3.2 Warnings

The endpoint is built and the log gets a WARN with the field, the value and the reason:

| Field | From | Reason |
|-------|------|--------|
| `jmax`, when `jc` > 0 | 65508 | a junk packet above 65507 bytes is not sent over IPv4, and the initiation is not sent after it; sizes are random, so some handshakes may pass |
| `s1` | 65360 | the initiation does not fit a datagram over IPv4 |
| `s2` | 65416 | the response does not fit a datagram over IPv4 |

Receiving sets no limit of its own: the receive buffers are sized by the parameters
(`awgLayer.receiveSize`), on Windows too.

### 3.3 The check point
- `validateSizes` in `transport/wireguard/device_awg.go`, called from `newAWGLayer`, which
  `NewEndpoint` in `protocol/wireguard/endpoint.go` reaches through `NewAmneziaWG` (→ `sing-box check` and
  start). Under the tag `with_awg`; without the tag an AWG config is rejected anyway ("awg support not built").
- The warnings: `warnAWGSizes`, called next to it; a no-op without the tag.
- The keepalive: `awgKeepalive`, called by `NewEndpoint` for every peer, in the
  builds with and without the tag; the number is a field of plain WireGuard too.

### 3.4 Isolation
- The checks are in our files: `device_awg.go`, `device_stub_awg.go`, `option/wireguard_awg.go`
  (`AWGRange.SpecMax`). In `protocol/wireguard/endpoint.go`, the `lx: awg` blocks.

## 4. Acceptance criteria

- `jmin > jmax` → the endpoint is not built, an error mentioning `jmin`/`jmax`, no panic
  (`TestAWGLayerJminGreaterThanJmax`).
- The limits of §3.1: the limit itself passes, the next value gives an error naming the field; `jc=129`,
  `jc=1000 jmax=1280` and `jc=65535` without sizes pass (`TestAWGLayerSizeLimits`,
  `TestAwgKeepalive`, `TestAwgKeepaliveStub`).
- The values of §3.2 pass and give one warning naming the field (`TestAwgSizeWarnings`).
- The endpoint is built with the largest `s4` (`TestAWGLayerSizeLimits`). Traffic with it was tested on the
  1.14 device (`TestAwgLargestTransportPaddingRuns`), not on the layer.
- A valid triple (`jc=4 jmin=40 jmax=70`), `jc=4` without sizes, and junk-off pass; the test configs
  `awg2_basic`/`awg2_ranged` are valid.

## 5. Out of scope

- `h1`–`h4` and the ranges of AWG 3.x are checked by `AWGRange.Spec()` and `newAWGLayer`, the lengths inside
  `i1`–`i5` by `parsePacketTemplate`: a number outside 0–65535 is an error, at `sing-box check` too.
- A burst datagram within the limits but over the path MTU with fragmentation forbidden: the send
  fails and the initiation does not go out without its masquerade
  (`sendInitiation` in `link_lx.go`; the test of it, `TestLXHandshakeBurstStopsAtFailedDatagram`, is in the
  `wireguard-go` fork).
- MTU warnings — `awgMTU` in `endpoint_awg_mtu_lx.go`.

## 6. Links

- `transport/wireguard/device_awg.go` `validateSizes`, `awgSizeWarnings`, `awgKeepalive`;
  `transport/wireguard/awg_layer.go` `newAWGLayer`, `burst`
- The first implementation: `submodules/wireguard-go/device/noise-protocol.go` `JunkPackets`,
  `device/uapi.go` (parsing of `jc`…`s4`)
- [amneziawg-linux-kernel-module, Configuration](https://github.com/amnezia-vpn/amneziawg-linux-kernel-module#configuration)
- [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) / [issue #2](https://github.com/Leadaxe/sing-box-lx/issues/2) — where the bug was found
