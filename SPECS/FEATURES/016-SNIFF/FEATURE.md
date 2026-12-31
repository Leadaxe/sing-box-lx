# FEATURE 016 — SNIFF — recognizing protocols in other people's traffic

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (the sniffers are built into the core: `wireguard` and `tailscale-disco` are upstream's, the fork's files are `common/sniff/*_lx.go`; `lx:begin sniff-lx` markers in three upstream files) |
| State | ✅ In releases since `v1.14.0-lx.33`; checked by unit tests and live runs of the binary, no router run. The `dht` sniffer of task 222 is implemented in the tree, not released yet |

## Purpose

The feature adds four protocols to the core's sniffers — `openvpn`, `ike`, `sip` and Mainline DHT
(`dht`) — and extends `wireguard`, so that routing rules can match other people's tunnels, calls and
DHT traffic by protocol name.

On a router or in tun mode the core sees the traffic of other devices as bytes. Upstream's sniffers
cover web protocols, bittorrent, plain WireGuard (`wireguard`) and the Tailscale service exchange
(`tailscale-disco`); they have no name for OpenVPN, IKE and SIP. Upstream's WireGuard sniffer requires
zero reserved bytes, so it does not recognize Cloudflare WARP from a laptop behind the router, and the
uTP check (`bittorrent.go`) takes the WARP handshake initiation for uTP data, so a bittorrent rule
catches it.

The core does not sniff its own endpoints: their sockets bypass tun through `auto_detect_interface`.

## Controlled parameters

The feature has no keys of its own. The sniffer names go into two upstream keys: `sniffer` of the
`sniff` action sets which sniffers run, `protocol` of a rule matches what was recognized.

## What we recognize

| Name | Network | `Domain` | `Client` | Source |
|-----|------|----------|----------|--------|
| `wireguard` | UDP | — | — | upstream and [078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) |
| `openvpn` | UDP, TCP | — | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `ike` | UDP | — | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `tailscale-disco` | UDP | — | `tailscale` | upstream |
| `sip` | UDP, TCP | Request-URI host | — | [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |
| `dht` | UDP | — | — | [222](../../TASKS/222-DHT_SNIFFER/SPEC.md) |

Each sniffer of the fork is one file `*_lx.go` in `common/sniff`, a protocol name in `constant/protocol.go`, a
place in the default order in `route/route.go` and a branch by name in `route/rule/rule_action.go`.
For a name upstream already has (`wireguard`) the fork's sniffer stands next to upstream's and takes what
that one leaves.

## Difference from upstream by default

The fork's sniffers stand in the default lists and are not enabled by an option. A `sniff` action without
`sniffer: [...]` therefore works differently from upstream even in a config without lx fields:

- **Packets:** `dns`, `quic`, `stun`, `wireguard`, `tailscale-disco`, `openvpn`, `ike`, `sip`,
  `dht`, `bittorrent` (uTP, tracker), `dtls`, `ntp`. The fork's sniffers go after `tailscale-disco`
  and before uTP. A WARP handshake initiation gets `wireguard`, not `bittorrent`, and `protocol: bittorrent` rules
  catch less.
- **Streams:** `sip` and `openvpn` go after `rdp`. Upstream's sniffers stand earlier and keep their
  streams; the streams upstream did not recognize get a name.
- **Domains:** `sip` writes the host of the Request-URI into `Domain`, so domain rules can catch a
  SIP stream.

No option restores the upstream order.

## Rules and guarantees

- **P1. Plain WireGuard is recognized by shape and routed by name.** A datagram of type 1, 2 or 3
  with the exact size (148, 92, 64), or of type 4 with length `>= 32` and `(len-32) % 16 == 0`, gets
  `protocol: wireguard`, and the rule `{"protocol": "wireguard"}` catches it. The reserved bytes are
  not checked: WARP writes a client id there. Upstream's sniffer also names the hybrid Tailscale
  handshake (1348/1196) and WireGuard inside a Tailscale peer relay. Witness: in the live run of
  [078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) an initiation went through the binary to
  the rule `protocol=wireguard`, and the server's reply came back. Mutation: uTP is first in the
  default order again.
- **P2. Upstream sniffers are not edited.** A false positive is cured by a sniffer placed in front.
  `bittorrent.go` is byte for byte equal to upstream's, and a merge gives no conflicts there.
  Mutation: any line of ours in an upstream sniffer file.
- **P3. Obfuscated AWG is not recognized, on purpose.** Non-zero `S1`–`S4` and non-default `H1`–`H4`
  exist to break the shape, and the sniffer does not guess. Witness: the unit test
  `TestSniffNotWireGuard` (shifted sizes, a foreign type).
- **P4. The client's first packet decides.** The sniffer sees one datagram or the first bytes of a
  stream and recognizes the protocol from them. Heuristics such as entropy, timings or "looks like"
  are not part of the feature. Witness: every sniffer has a negative vector of a foreign protocol
  with the same first byte. Mutation: a sniffer without a condition that separates it from arbitrary
  data of the same length.
- **P5. Mainline DHT is recognized by its KRPC envelope, not by bencode alone.** A KRPC datagram
  gets `protocol: dht` only when the whole UDP datagram is a bencode dictionary with non-empty `t`,
  `y` in `q`/`r`/`e`, and for requests/responses the argument/result dictionary with a 20-byte
  `id` (plus method `q` for a request, or a two-element error list `[integer code, string message]` for an error). Trailing bytes, truncation
  and invalid length prefixes are rejected. A bencoded tracker response (`d8:interval...`), random
  UDP starting with `'d'`, QUIC and DNS are not named `dht`. Witness: `TestSniffDHT`,
  `TestSniffNotDHT`, `TestDefaultPacketOrderLX` and the live `direct`-inbound run of
  [222](../../TASKS/222-DHT_SNIFFER/SPEC.md). Mutation: dropping the `t`/`y`/`id` check or accepting
  a trailing tail, so a tracker response or arbitrary dictionary matches.

## Boundaries

RTP and RTCP, L2TP and PPTP, KCP, VNC and obfuscated transports are not recognized and are not
planned (owner's decision 2026-09-05).

## Tasks of the feature

| Task | What it did | Status |
|---|--------|--------|
| [078 — WIREGUARD_PACKET_SNIFFER](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) | `wireguard` with non-zero reserved bytes (WARP) and transport data, next to upstream's sniffer and before uTP; the name in `sniffer` and `protocol` | D |
| [079 — VPN_VOIP_PACKET_SNIFFERS](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) | `openvpn` (UDP and TCP), `ike` (IKEv2 and IKEv1, ports 500 and 4500), `sip` (UDP and TCP, the domain from the Request-URI); the disco sniffer of the task is replaced by upstream's `tailscale-disco` | D |
| [222 — DHT_SNIFFER](../../TASKS/222-DHT_SNIFFER/SPEC.md) | `dht` for Mainline DHT KRPC (BEP 5) by strict bencode envelope on UDP, before uTP and bittorrent; the name in `sniffer` and `protocol` | I |

## Documentation

[docs-lx/lx-sniff.md](../../../docs-lx/lx-sniff.md) — the table of sniffers, the order, the limit of
the first packet and an example for a router; section 11 of
[lx-config](../../../docs-lx/lx-config.md).

## Maintenance notes

- **The order of default sniffers on a merge:** `sniff.WireGuardLx` stands after `sniff.WireGuard` and
  before `sniff.UTP`; `sniff.DHT` stands after `sniff.SIP` and before `sniff.UTP`.
- **Mainline DHT sniffer** (`common/sniff/dht_lx.go`, SPEC 222): a peer-to-peer discovery protocol over
  UDP; if upstream adds its own DHT sniffer, ours is removed.
- **Upstream's uTP check** (`common/sniff/bittorrent.go`) skips a WireGuard handshake with zero reserved
  bytes and still accepts one with non-zero bytes. If upstream closes that too, P1 is still needed for
  the protocol name in rules.
- **Upstream's WireGuard sniffer** (`common/sniff/wireguard.go`): if it starts to accept non-zero reserved
  bytes and transport data, `sniff.WireGuardLx` is removed.
