# sing-box-lx — protocol sniffers for LAN traffic

> 🌐 Русская версия: **[lx-sniff.ru.md](lx-sniff.ru.md)**.

The fork adds protocol sniffers for what a home router sees from devices on the LAN, VPN tunnels
and voice calls: `openvpn`, `ike`, `sip`, and the `wireguard` packets upstream does not name,
Cloudflare WARP among them. Under the upstream name `bittorrent` it also recognises Mainline DHT,
the peer search of torrent clients. A sniffer runs when a connection matches a rule with the `sniff`
action: it reads the first bytes the client sent and gives the connection a protocol name
that the rules below can match. Without a `sniff` rule nothing is sniffed. Upstream sing-box has
twelve names: `http`, `tls`, `quic`, `stun`, `dns`, `bittorrent`, `dtls`, `ssh`, `rdp`, `ntp`,
`wireguard` for plain WireGuard and `tailscale-disco` for Tailscale discovery.

> 📖 Where sniffing sits on a connection's path, what it changes and what it does not, why a refusal
> below a `sniff` line reaches the app as a break, and how `lx.fast_fail` fixes that — in
> [lx-connection-path.md](lx-connection-path.md).

## Contents

- [The core recognises VPN tunnels and calls](#the-core-recognises-vpn-tunnels-and-calls)
- [Fork sniffers run before bittorrent](#fork-sniffers-run-before-bittorrent)
- [DHT goes under the name bittorrent](#dht-goes-under-the-name-bittorrent)
- [A sniffer sees only the first packet of a flow](#a-sniffer-sees-only-the-first-packet-of-a-flow)
- [Router example](#router-example)
- [Obfuscated transports and RTP are not recognised](#obfuscated-transports-and-rtp-are-not-recognised)
- [Diagnostics](#diagnostics)

---

## The core recognises VPN tunnels and calls

| Name | Network | Sets `domain` | First client packet that is matched |
|------|---------|---------------|-------------------------------------|
| `wireguard` | UDP | — | handshake initiation / response / cookie by exact size (148 / 92 / 64 B), the hybrid handshake of Tailscale (1348 / 1196 B), WireGuard inside a Tailscale peer relay. From the fork: non-zero reserved bytes, so Cloudflare WARP matches too, and transport data `>= 32 B` with `(len-32) % 16 == 0` |
| `openvpn` | UDP, TCP | — | `P_CONTROL_HARD_RESET_CLIENT_V2/V3`, key id 0: plain (14 B), tls-auth (HMAC of a known digest length, replay id 1, plausible net-time), tls-crypt / tls-crypt-v2 (replay id 1, net-time, 32-byte HMAC). TCP: the same frame behind a 2-byte length |
| `ike` | UDP | — | ISAKMP header: initiator SPI set, responder SPI zero, message id 0, length equal to the datagram; IKEv2 `IKE_SA_INIT` with the Initiator flag, or IKEv1 Main / Aggressive mode. On UDP 4500 the non-ESP marker is skipped |
| `tailscale-disco` | UDP | — | disco ping: magic `TS💬`, 32-byte disco key, 24-byte nonce, box; inside a peer relay too. Sets `client: tailscale`. The tunnel itself is WireGuard and shows up as `wireguard` |
| `sip` | UDP, TCP | host of the Request-URI | request-line `METHOD sip:… SIP/2.0` (INVITE, REGISTER, OPTIONS, …). `sip:user@host` → `domain: host`; IP literals and `tel:` URIs set no domain |
| `bittorrent` | UDP | — | From the fork: a Mainline DHT message (KRPC, BEP 5). The whole datagram is one bencode dictionary with a non-empty `t` and `y` = `q` / `r` / `e`; a request has a method name `q` and `a` with a 20-byte `id`, a response has `r` with a 20-byte `id`, an error has a list `e` of an integer code and a message. Upstream's part of the name: the TCP handshake, uTP and the UDP tracker |

All names work in both places: the `sniffer` list of a `sniff` rule action, and the
`protocol` matcher of a routing rule. A rule without `sniffer` runs all of them.
`"sniffer": ["tailscale"]` fails the load, and `"protocol": "tailscale"` never matches: the name is
`tailscale-disco`.

> 📖 Each sniffer in detail — [SNIFF](../SPECS/FEATURES/016-SNIFF/FEATURE.md).

## Fork sniffers run before bittorrent

Packet (UDP) sniffers, in order: `dns`, `quic`, `stun`, `wireguard`, `tailscale-disco`,
`openvpn`, `ike`, `sip`, `bittorrent` (DHT, uTP, tracker), `dtls`, `ntp`.
Stream (TCP): `tls`, `http`, `dns`, `bittorrent`, `ssh`, `rdp`, `sip`, `openvpn`.

In the UDP list the fork's sniffers run before `bittorrent` because upstream's uTP
check accepts packets of 20+ bytes whose first bytes are `01 00`, and a WireGuard
handshake initiation starts with the same bytes. The check skips a plain WireGuard
handshake, but not one with non-zero reserved bytes. If `bittorrent` ran first, WARP from
a LAN device would be routed by the torrent rule.

The fork does not change upstream's sniffers: every fork sniffer is a separate `*_lx.go`
with its own, stricter check of the packet shape.

## DHT goes under the name bittorrent

Mainline DHT is how torrent clients find peers without a tracker. Upstream's `bittorrent` names the
TCP handshake, uTP and the UDP tracker and leaves DHT without a name: on a router these packets
missed the `protocol: bittorrent` rule and went by the default route. The fork gives them the same
name `bittorrent`. There is no separate name `dht`, for two reasons:

- A DHT node remembers the address a packet came from and gives it to other peers as the address
  to download from. If DHT went direct and the data through a VPN, peers would get the home
  address. DHT and the data have to go the same way.
- A torrent client usually sends DHT and uTP from one UDP port. By default
  (`udp_mapping: endpoint_independent`) the `tun` inbound keeps everything from one port as one
  flow and routes it by its first packet. With two names the route would depend on which packet
  came first.

A `protocol: bittorrent` rule that was in a config before now catches DHT too: a rule that sends
torrents direct sends DHT direct, and a rule that rejects torrents rejects DHT.

The check is strict: a bencoded tracker response (`d8:interval…`), random bytes that start with
`d`, a truncated packet, a wrong length prefix or bytes after the dictionary do not get the name.

## A sniffer sees only the first packet of a flow

For UDP the core looks at one datagram per flow and reads further only to reassemble a
fragmented QUIC ClientHello. For TCP it reads the start of the stream until a sniffer decides
or `timeout` runs out. What follows for UDP tunnels:

- **AmneziaWG with junk (`jc > 0`)** — the first datagram is random junk, nothing
  matches, the flow stays unnamed. The handshake that follows is never inspected.
- **AmneziaWG with a decoy (`ip=quic` / `dns` / `stun` / `sip`)** — the first packet
  is a valid QUIC Initial / DNS query / STUN request / SIP INVITE, so the flow is
  labelled `quic` (with the SNI from `id`), `dns`, `stun` or `sip`. The decoy hides the
  tunnel from your own router as well: with a `.ru` SNI the flow matches a "Russian domains
  go direct" rule.
- **Non-default `h1`–`h4` or `s1`–`s4`** — the WireGuard headers are changed, there
  is no recognisable shape, and the flow is not recognised.
- **A flow that started before the core restarted** is seen from its middle: WireGuard
  transport packets are recognised by the type 4 rule, other protocols are not.

For obfuscated tunnels route by destination instead (`ip_cidr` of your VPN servers).

## Router example

The example sends every recognised tunnel from the LAN through the WARP outbound, and calls
and torrents direct.

```jsonc
{
  "route": {
    "rules": [
      { "inbound": ["tun-in"], "action": "sniff", "timeout": "1s" },
      { "protocol": ["wireguard", "openvpn", "ike", "tailscale-disco"], "outbound": "🔥🎭 WARP (MASQUE)" },
      { "protocol": "sip", "outbound": "direct-out" },
      { "protocol": "bittorrent", "outbound": "direct-out" }
    ]
  }
}
```

A narrower `sniff` action, when you only care about tunnels:

```jsonc
{ "action": "sniff", "sniffer": ["wireguard", "openvpn", "ike", "tailscale-disco"] }
```

Because `sip` sets `domain`, domain rules apply to calls the same way they apply to
TLS: `{ "protocol": "sip", "domain_suffix": "sip.example.com", "outbound": "…" }`.

## Obfuscated transports and RTP are not recognised

| Protocol | Why it is not recognised |
|---|---|
| RTP / RTCP | the header is two fixed bits and arbitrary numbers: other traffic would match too |
| L2TP / PPTP | there is no sniffer for these old protocols |
| KCP | the header has no distinguishing features |
| VNC | the server speaks first, the client sends nothing to sniff |
| Shadowsocks, VMess, MTProto, Hysteria/salamander, AmneziaWG with changed headers | the transport is obfuscated; if a fork sniffer could recognise it, so could the ISP's DPI |

## Diagnostics

With `log.level: debug` each recognised flow leaves a line, `router: sniffed packet protocol:
<name>` for UDP and `router: sniffed protocol: <name>` for TCP (plus `domain: …` for `sip`
and `client: …` for `tailscale-disco`), followed by the rule it matched. A flow with no `sniffed` line was not recognised by any sniffer;
the common reasons are in [A sniffer sees only the first packet of a
flow](#a-sniffer-sees-only-the-first-packet-of-a-flow).
