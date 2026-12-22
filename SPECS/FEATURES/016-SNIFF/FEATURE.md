# FEATURE 016 — SNIFF — recognizing protocols in other people's traffic

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (the sniffers are built into the core: `wireguard` and `tailscale-disco` are upstream's, the fork's files are `common/sniff/*_lx.go`; `lx:begin sniff-lx` markers in three upstream files) |
| State | D — `wireguard` ([078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md)); D — `openvpn`/`ike`/`tailscale-disco`/`sip` ([079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md)); not run on a router, in the field since `v1.14.0-lx.33` with no complaints — closed by the owner 2026-09-24 |

## Why

On a router or in tun mode the core sees the traffic of other devices only as bytes.
The upstream set of sniffers covers web protocols, bittorrent, plain WireGuard
(`wireguard`) and the Tailscale service exchange (`tailscale-disco`), but not all the tunnels and
calls our own clients use: OpenVPN, IKE and SIP have no name in it. Its WireGuard sniffer requires
zero reserved bytes, so Cloudflare WARP from a laptop behind the router stays unrecognized, and
the uTP heuristic (`bittorrent.go`) takes the WARP handshake initiation for ST_DATA and attaches a
bittorrent rule to it. The core never
sniffs its own endpoints — their sockets bypass tun through
`auto_detect_interface` — so "recognizing your own tunnel" is only possible by the shape
of the packets.

The feature holds the sniffers that we need, not upstream: one new
`*_lx.go` file per sniffer in `common/sniff`, the protocol name in `constant/protocol.go`,
a place in the default order in `route/route.go` and a by-name branch in
`route/rule/rule_action.go` — under `lx:begin sniff-lx` markers. For a name upstream already has
(`wireguard`) the fork's sniffer stands next to upstream's and takes what that one leaves.

## Promises

- **P1. Plain WireGuard is recognized by shape and routed by name.**
  A datagram of type 1/2/3 with the exact size (148/92/64) or of type 4 with length
  `>= 32` and `(len-32) % 16 == 0` gets `protocol: wireguard`; the rule
  `{"protocol": "wireguard"}` catches it. The reserved bytes are not checked
  (WARP writes a client id there). Upstream's sniffer also names the hybrid Tailscale
  handshake (1348/1196) and WireGuard inside a Tailscale peer relay. Witness: the live run of 078 — an initiation
  through the binary went to the rule `protocol=wireguard`, and the server's reply came back.
  Mutation: uTP first in the default order again.
- **P2. Upstream sniffers are not edited.** False positives are cured
  by a sniffer placed in front, not by patching `bittorrent.go`: the file is byte for byte equal to
  upstream's, no conflicts on merge. Mutation: any line of ours in
  an upstream sniffer file.
- **P3. Obfuscated AWG is deliberately not recognized.** Non-zero S1–S4 and
  non-default H1–H4 break the shape, and that is their purpose; the sniffer must not
  "guess". Witness: the unit test `TestSniffNotWireGuard` (shifted sizes,
  foreign type).
- **P4. The client's first packet decides.** The sniffer sees one datagram (or
  the first bytes of a stream) and must recognize the protocol from it; a shape that depends on
  heuristics (entropy, timings, "looks like") is not part of the feature. Witness:
  every sniffer holds at least one negative vector of a foreign protocol with
  the same first byte. Mutation: a sniffer that has no condition separating
  it from arbitrary data of the same length.

## Tasks

| # | Task | Status |
|---|--------|--------|
| [078](../../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) | `wireguard`: non-zero reserved bytes (WARP) and transport data next to upstream's sniffer, before uTP; name in `sniffer`/`protocol` | D |
| [079](../../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) | `openvpn` (UDP+TCP), `ike` (IKEv2/IKEv1, 500/4500), `sip` (UDP+TCP, Domain from the Request-URI); the disco sniffer of the task is replaced by upstream's `tailscale-disco`; shared doc `docs-lx/lx-sniff.md` | D |

## What we recognize

| Name | Network | `Domain` | `Client` | Task |
|-----|------|----------|----------|--------|
| `wireguard` | UDP | — | — | upstream, 078 |
| `openvpn` | UDP, TCP | — | — | 079 |
| `ike` | UDP | — | — | 079 |
| `tailscale-disco` | UDP | — | `tailscale` | upstream |
| `sip` | UDP, TCP | Request-URI host | — | 079 |

We do not recognize, and will not: RTP/RTCP, L2TP/PPTP, KCP, VNC, any obfuscated
transports (owner's decision 2026-09-05).

## Difference from upstream by default

The feature's sniffers are in the default lists, not enabled by an option. So `sniff` without
`sniffer: [...]` does not work as upstream does, and this also affects a config without lx fields:

- packet: `dns`, `quic`, `stun`, `wireguard`, `tailscale-disco`, `openvpn`, `ike`, `sip`,
  `bittorrent` (uTP, tracker), `dtls`, `ntp`. The fork's sniffers go after `tailscale-disco` and
  before uTP. A WARP handshake initiation gets `wireguard`, not `bittorrent`, and
  `protocol: bittorrent` rules catch less;
- stream: `sip` and `openvpn` after `rdp`. Upstream sniffers stand earlier and
  do not lose their streams; streams that upstream did not recognize get a name;
- `sip` writes the host from the Request-URI into `Domain`, so a SIP stream can be caught
  by domain rules.

There is no separate option that would bring back the upstream order.

## Documentation

`docs-lx/lx-sniff.md` / `.ru.md` — the table of sniffers, the order, the "first packet" limitation, an example for a router; §11 in `lx-config`; a line in the README.

## Watch

- Upstream `common/sniff/bittorrent.go`: the uTP heuristic skips a WireGuard handshake with zero
  reserved bytes and still accepts one with non-zero bytes. If upstream closes that too, P1 is
  still needed (the protocol name in rules).
- Upstream `common/sniff/wireguard.go`: if it starts to accept non-zero reserved bytes and
  transport data, `sniff.WireGuardLx` is removed.
- The order of default sniffers on an upstream merge: `sniff.WireGuardLx` must
  stand after `sniff.WireGuard` and before `sniff.UTP`.
