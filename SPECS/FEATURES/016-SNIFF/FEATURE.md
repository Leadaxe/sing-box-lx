# FEATURE 016 — SNIFF — recognizing protocols in other people's traffic

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (the sniffers are built into the core: files `common/sniff/*_lx.go`, `lx:begin sniff-lx` markers in three upstream files) |
| State | ✅ In releases since `v1.14.0-lx.33`; checked by unit tests and live runs of the binary, no router run |

## Purpose

The feature adds five sniffers to the core — `wireguard`, `openvpn`, `ike`, `tailscale` and `sip` —
so that routing rules can match other people's tunnels and calls by protocol name.

On a router or in tun mode the core sees the traffic of other devices as bytes. Upstream's sniffers
cover web protocols and bittorrent, not tunnels. Upstream does not recognize a WireGuard flow from a
laptop behind the router, and its uTP check (`bittorrent.go`) takes the WireGuard handshake
initiation for uTP data, so a bittorrent rule catches it.

The core does not sniff its own endpoints: their sockets bypass tun through `auto_detect_interface`.

## Controlled parameters

The feature has no keys of its own. The sniffer names go into two upstream keys: `sniffer` of the
`sniff` action sets which sniffers run, `protocol` of a rule matches what was recognized.

## What we recognize

| Name | Network | `Domain` | Task |
|-----|------|----------|--------|
| `wireguard` | UDP | — | [078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) |
| `openvpn` | UDP, TCP | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `ike` | UDP | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `tailscale` | UDP | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `sip` | UDP, TCP | Request-URI host | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |

None of them fills `Client`.

Each sniffer is one file `*_lx.go` in `common/sniff`, a protocol name in `constant/protocol.go`, a
place in the default order in `route/route.go` and a branch by name in `route/rule/rule_action.go`.

## Difference from upstream by default

The sniffers stand in the default lists and are not enabled by an option. A `sniff` action without
`sniffer: [...]` therefore works differently from upstream even in a config without lx fields:

- **Packets:** `wireguard`, `openvpn`, `ike`, `tailscale` and `sip` go before uTP. A WireGuard
  handshake initiation gets `wireguard`, not `bittorrent`, and `protocol: bittorrent` rules catch
  less.
- **Streams:** `sip` and `openvpn` go after `rdp`. Upstream's sniffers stand earlier and keep their
  streams; the streams upstream did not recognize get a name.
- **Domains:** `sip` writes the host of the Request-URI into `Domain`, so domain rules can catch a
  SIP stream.

No option restores the upstream order.

## Rules and guarantees

- **P1. Plain WireGuard is recognized by shape and routed by name.** A datagram of type 1, 2 or 3
  with the exact size (148, 92, 64), or of type 4 with length `>= 32` and `(len-32) % 16 == 0`, gets
  `protocol: wireguard`, and the rule `{"protocol": "wireguard"}` catches it. The reserved bytes are
  not checked: WARP writes a client id there. Witness: in the live run of
  [078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) an initiation went through the binary to
  the rule `protocol=wireguard`, and the server's reply came back. Mutation: uTP is first in the
  default order again.
- **P2. Upstream sniffers are not edited.** A false positive is cured by a sniffer placed in front.
  `bittorrent.go` is byte for byte equal to `upstream/stable`, and a merge gives no conflicts there.
  Mutation: any line of ours in an upstream sniffer file.
- **P3. Obfuscated AWG is not recognized, on purpose.** Non-zero `S1`–`S4` and non-default `H1`–`H4`
  exist to break the shape, and the sniffer does not guess. Witness: the unit test
  `TestSniffNotWireGuard` (shifted sizes, a foreign type).
- **P4. The client's first packet decides.** The sniffer sees one datagram or the first bytes of a
  stream and recognizes the protocol from them. Heuristics such as entropy, timings or "looks like"
  are not part of the feature. Witness: every sniffer has a negative vector of a foreign protocol
  with the same first byte. Mutation: a sniffer without a condition that separates it from arbitrary
  data of the same length.

## Boundaries

RTP and RTCP, L2TP and PPTP, KCP, VNC and obfuscated transports are not recognized and are not
planned (owner's decision 2026-09-05).

## Tasks of the feature

| Task | What it did | Status |
|---|--------|--------|
| [078 — WIREGUARD_PACKET_SNIFFER](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) | The `wireguard` sniffer before uTP; the name in `sniffer` and `protocol` | D |
| [079 — VPN_VOIP_PACKET_SNIFFERS](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) | `openvpn` (UDP and TCP), `ike` (IKEv2 and IKEv1, ports 500 and 4500), `tailscale` (disco), `sip` (UDP and TCP, the domain from the Request-URI) | D |

## Documentation

[docs-lx/lx-sniff.md](../../../docs-lx/lx-sniff.md) — the table of sniffers, the order, the limit of
the first packet and an example for a router; section 11 of
[lx-config](../../../docs-lx/lx-config.md).

## Maintenance notes

- **The order of default sniffers on a merge:** `sniff.WireGuard` stands before `sniff.UTP`.
- **Upstream's uTP check** (`common/sniff/bittorrent.go`): since 2026-12-13 it refuses a WireGuard
  initiation with zero reserved bytes and still accepts one with a client id whose first byte is zero
  (`01 00 xx xx`, WARP). P1 stays needed for that shape and for the protocol name in rules.
