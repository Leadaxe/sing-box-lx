# Packet size in a tunnel: MTU, IPv6 and QUIC

> 🌐 Русская версия: **[mtu-ipv6-quic.ru.md](mtu-ipv6-quic.ru.md)**.

The node is connected and answers pings, but sites open after several seconds or do not open at all. A common cause
is that a packet of the node does not fit the network. This document gives one rule for every type of node and shows
what the core adjusts by itself and what is left to set by hand. To find the cause of a report quickly, start with
the [index of symptoms](#7-index-of-symptoms).

## Contents

- [1. Three numbers](#1-three-numbers)
- [2. Two floors: IPv6 and QUIC](#2-two-floors-ipv6-and-quic)
- [3. Two classes of nodes](#3-two-classes-of-nodes)
- [4. Nodes by type](#4-nodes-by-type)
- [5. A node through a node](#5-a-node-through-a-node)
- [6. How to measure the network](#6-how-to-measure-the-network)
- [7. Index of symptoms](#7-index-of-symptoms)
- [8. Common mistakes](#8-common-mistakes)

## 1. Three numbers

Everything in this document follows from three numbers.

- **The width of the network** (path MTU) is the largest packet the network passes whole to the server. A home
  network usually passes 1500 bytes. It is less on PPPoE (1492), on some mobile networks, and where one VPN runs
  through another: a VPN on the router and one more on the phone, for example.
- **The overhead of the node** is how many bytes the node adds to every packet: its own header and the IP and UDP
  headers. Every type of node has its own number ([§4](#4-nodes-by-type)).
- **The `mtu` of the node** is the largest packet the node takes inside.

There is one rule:

```
mtu of the node + overhead ≤ width of the network
```

An example for WireGuard with an IPv4 server address:

```
packet of a program        1280 bytes   (mtu of the node)
+ WireGuard overhead         60 bytes
= packet in the network    1340 bytes   → does not pass a 1280-byte network whole
```

**When the rule is broken.** The system cuts the packet into pieces, and many networks lose the pieces. Or the packet
is dropped at once. Small packets pass in both cases, so the node looks alive: the handshake, ping and DNS work, and
pages and downloads do not.

**TCP and UDP suffer differently:**

| | TCP | UDP, QUIC included |
|---|---|---|
| Who chooses the packet size | the sides agree on it when the connection opens | the program |
| Does the core adjust it | yes: a connection through the node opens with a size that fits its `mtu` | no |
| When a large packet is lost | it is sent again; after several seconds the connection finds a smaller size, or hangs | the packet is lost |

So with the right `mtu` TCP always works, and UDP works as long as the program sends no packets larger than `mtu`.

## 2. Two floors: IPv6 and QUIC

`mtu` cannot be lowered without limit. Two floors stand below it.

**1280 bytes: IPv6.** By the rules of IPv6 a network must pass packets of 1280 bytes. A node with `mtu` below 1280
cannot carry IPv6, and the core does not bring IPv6 up in it. A consequence: when the network is narrower than 1280
plus the overhead of the node, you choose between IPv6 and working without loss. For WireGuard with an IPv4 server
that boundary is 1340 bytes.

**The first packet of QUIC.** QUIC is HTTP/3 over UDP; YouTube, Google and many other sites use it. A connection
starts with a large packet, and it cannot be made smaller:

| | Over IPv4 | Over IPv6 |
|---|---|---|
| The smallest the QUIC standard allows | 1228 | 1248 |
| Chrome | 1278 | 1298 |

If the `mtu` of the node is smaller, a QUIC connection through it does not open. The browser then moves to TCP: the
site opens, but after a pause before the first load. The pause goes away if QUIC is rejected at once:

```json
{ "protocol": "quic", "action": "reject" }
```

The rule goes after `{ "action": "sniff" }`. Video and sites then use TCP.

Other UDP hardly meets the floors. Games, calls and DNS send small packets. The exception is another VPN inside the
node: it sends large UDP and has nothing to fall back to ([§5](#5-a-node-through-a-node)).

## 3. Two classes of nodes

The rule from [§1](#1-three-numbers) does not touch every node the same way.

**Packet tunnels** carry IP packets as they are: `wireguard` (AmneziaWG included), `masque` (`masque-client` on the 1.15 core), `openvpn-client`,
`openconnect`, `tailscale`. They have an `mtu`, and the rule applies to every packet.

**Proxies** do not carry packets. They open a connection of their own to the server and send data over it: `vless`,
`vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `naive`, `hysteria2`, `tuic`. They have no `mtu` key. Only the
connection to the server has a packet size:

- a proxy over TCP: the system picks the size, there is nothing to set;
- a proxy over QUIC (`hysteria2`, `tuic`, `hysteria`): it has a packet size of its own, and in a narrow network that
  size has to be lowered ([§4.4](#44-hysteria2-and-tuic)).

A proxy delivers the UDP of a program whole: as a stream or cut into pieces of its own.

## 4. Nodes by type

| Node | Overhead, IPv4 / IPv6 server | Default `mtu` | What the core does itself | What a person sets |
|---|---|---|---|---|
| `wireguard` | 60 / 80 | 1408 | sizes TCP to `mtu` | `mtu` by the width of the network |
| `wireguard` with AmneziaWG | 60 + `s4` / 80 + `s4` | 1280 when `s4` is set | the same; a warning at start when `mtu` is too large | `mtu` by the width of the network |
| WARP MASQUE over HTTP/3 | about 80 / 100 | 1280; 1300 on the 1.15 core | the same; in a narrow network makes TCP over IPv6 smaller | nothing |
| WARP MASQUE over HTTP/2 | no limit | the same | carries a packet of any size | nothing |
| `openvpn-client`, `openconnect` | depend on the server | — | — | `mtu` |
| `tailscale` | — | 1280 | — | `system_interface_mtu` |
| `hysteria2` | 28 / 48, with `obfs` 36 / 56 | no `mtu`; the QUIC packet starts at the size Chrome has, 1250 / 1230 | the search for a larger size | in a narrow network `disable_chrome_parrot: true` and `initial_packet_size` |
| `tuic`, `hysteria` | 28 / 48; `hysteria` with `obfs` 44 / 64 | no `mtu`; the QUIC packet size is searched for | the search for the size | `initial_packet_size` in a narrow network |
| a proxy over TCP | — | no `mtu` | — | nothing |

### 4.1 WireGuard and AmneziaWG

```
mtu = width of the network − 60 − s4      IPv4 server address
mtu = width of the network − 80 − s4      IPv6 server address
```

`s4` is an AmneziaWG parameter; for plain WireGuard it is 0.

| Width of the network | `mtu`, IPv4 server, no `s4` | IPv6 inside the tunnel |
|---|---|---|
| 1500 | up to 1440 | works |
| 1400 | up to 1340 | works |
| 1340 | 1280 | works |
| below 1340 | width − 60, for example 1220 for a 1280 network | **does not work**, `mtu` is below 1280 |

When the network is narrower than 1340 bytes, the IPv6 floor from [§2](#2-two-floors-ipv6-and-quic) applies, and
there is a choice to make:

- **`mtu` below 1280**: IPv4 works without delays, IPv6 through this node does not. Sites open over IPv4: sites with
  IPv6 only hardly exist.
- **`mtu` 1280**: IPv6 is there, but large packets are lost, and everything opens with a delay.

We recommend the first: a delay on every connection hurts more than IPv6 helps. If you need both speed and IPv6, a
WARP MASQUE node suits such a network.

How `s4` eats into the MTU and what the core logs when `mtu` is too large is in
[amneziawg-explained §5](amneziawg-explained.md#5-s4-eats-into-the-mtu-on-every-data-packet).

### 4.2 WARP MASQUE

**Over HTTP/3** WARP makes IPv4 packets fit the network, but IPv6 packets only down to 1280 bytes. They need a
network of 1361 bytes (1381 when the server address is IPv6). In a narrower one WARP drops them, and TCP connections
over IPv6 hang.

Starting with cores `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9` the node solves this itself:

1. The tunnel opens. For new TCP connections over IPv6 the node asks the servers for smaller packets: they pass
   wherever HTTP/3 works.
2. WARP measures the network itself and sends the node large packets. If they arrive, the network is wide, and new
   connections use the full size. In an ordinary network this takes about a second.
3. If they do not arrive, the smaller size stays: nothing hangs, there are just slightly more packets.

There is nothing to configure and no key for it. **Do not lower the `mtu` of such a node below 1280:** IPv6 will be
gone.

What the node decided is in the log at the `debug` level. If the line is there, the network is wide:

| Core | Line |
|---|---|
| 1.14 | `masque: the path carries datagrams from 1333 bytes, new TCP connections over IPv6 use full-size segments` |
| 1.15 | `path carries full-size packets, new TCP connections over IPv6 use them` |

If it is not, the node keeps the smaller size.

What this does not cure:

- large UDP and QUIC packets inside the tunnel;
- connections opened before a move to a narrow network: they have to be opened again;
- a network that became narrower while the tunnel was up and the address of the device stayed the same. A router that
  switched to another VPN, for example. Reconnecting helps.

**The QUIC floor.** For the first packet of Chrome over IPv6 to pass whole, the `mtu` of the node has to be at least
1298 ([§2](#2-two-floors-ipv6-and-quic)). That is why a `masque-client` node with `profile: cloudflare` on the 1.15
core works with 1300 when it has no `mtu` key.

**Over HTTP/2** the node carries packets of any size, large UDP included: the width of the network does not limit it.
It is the way out for an old core and for programs that need large UDP in a narrow network: `"version": 2` for
`masque-client` (1.15), `"vhttp": "h2"` for `masque` (1.14).

The details are in [masque-explained §4](masque-explained.md#4-packet-size).

### 4.3 OpenVPN, OpenConnect and Tailscale

The overhead of `openvpn-client` and `openconnect` depends on the settings of the server, so the core does not derive
their `mtu`. Set it by hand by the rule from [§1](#1-three-numbers).

`tailscale` works with `mtu` 1280. `system_interface_mtu` sets another value.

### 4.4 Hysteria2 and TUIC

These are proxies over QUIC. TUIC starts its packet at 1280 bytes of data: in the network that is 1308 bytes over
IPv4 and 1328 over IPv6. Hysteria2 imitates Chrome and takes its size: 1250 bytes of data over IPv4 and 1230 over
IPv6, 1278 in the network. After that the size is searched for, but only upwards. If the network is narrower, set the
size by hand; for Hysteria2 together with `disable_chrome_parrot: true`, otherwise the size of Chrome stays:

```
initial_packet_size = width of the network − 28      IPv4 server address
initial_packet_size = width of the network − 48      IPv6 server address
```

With `obfs` subtract its bytes too: 8 for Hysteria2 (`salamander`, `gecko`), 16 for Hysteria.

It cannot be set below 1200: that is the floor of QUIC.

### 4.5 Proxies over TCP

`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`: the system picks the packet size, and there is nothing to
set in the node. If such a node works with delays, the cause is usually not the packet size.

## 5. A node through a node

When one node runs through another (`detour`, a group under `detour`, a position of a [`chain`](lx-chain.md)), the
overheads add up: the upper node has to fit the `mtu` of the lower one.

The core works this out itself at start: the `mtu` of an upper tunnel and the `initial_packet_size` of an upper QUIC
proxy are lowered to what fits the lower node. Every change is in the log:

```
mtu_align: wg-exit mtu 1420 → 1220 clamped (detour warp[masque-client] mtu 1300 via sel − 80 ipv6)
mtu_align: tuic initial_packet_size → 1252 (detour warp[masque-client] mtu 1300 − 48 ipv6; pmtud off)
mtu_align: hy2 initial_packet_size → 1230 (chrome parrot; detour warp[masque-client] mtu 1300 − 48 ipv6; pmtud off)
```

What to know:

- **The IPv6 floor applies here too.** The core does not lower a tunnel with IPv6 inside below 1280: it sets 1280 and
  logs a warning that the outer packets will be fragmented.
- **Hysteria2 keeps the size of Chrome** while the lower node carries 1278 bytes, 1286 with `obfs`. In a narrower one the core turns the
  imitation off for this node and logs a warning: with it the node would be silent.
  If not even the 1200 bytes of the QUIC floor fit, there is only the warning, and the node stays silent.
- **Under a group** the smallest value over all its nodes is taken. It is not recalculated when the group switches.
- **By hand** `mtu` is set for `openvpn-client` and `openconnect` nodes and for a tunnel over `shadowsocks` or `socks`
  UDP.
- **Another VPN inside the node,** run by a program and not by the core, is invisible to the core. Lower the `mtu` in
  that VPN or take a node that carries any size: WARP MASQUE over HTTP/2.

The modes, the exceptions and the full table are in
[`lx.detour.mtu_align`](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment).

## 6. How to measure the network

Measure the path outside the tunnel, to the address of the server, in the network where it is bad.

- **L×Box (Android):** the `direct-out` node → **Diagnostics** → **Path MTU** → **Run**. It works with the VPN on too.
- **A computer:** turn the VPN off first. Otherwise the ping goes into the tunnel and shows the size of the tunnel, not
  of the network.

macOS:

```bash
ping -D -c 2 -s 1472 162.159.198.2
```

Linux:

```bash
ping -M do -c 2 -s 1472 162.159.198.2
```

Windows:

```bash
ping -f -n 2 -l 1472 162.159.198.2
```

The number in the command is 28 bytes less than the packet size: 1472 checks a 1500 packet. No answer: lower the
number until an answer comes. The largest number with an answer plus 28 is the width of the network. If there is no
answer at 1000 either, this address does not answer pings; take another one.

## 7. Index of symptoms

| What you see | Likely cause | Where to look |
|---|---|---|
| WireGuard or AWG is connected, but every page opens after several seconds, and the delay is almost the same each time | `mtu` plus the overhead is more than the width of the network; TCP looks for a size on every connection | [measure the network](#6-how-to-measure-the-network), lower `mtu` ([§4.1](#41-wireguard-and-amneziawg)) |
| The node is connected, DNS and ping work, pages and downloads hang | the same | the same |
| Through WARP MASQUE over HTTP/3 only sites with IPv6 hang, the others open | WARP does not make IPv6 packets smaller than 1280 bytes | update the core ([§4.2](#42-warp-masque)); until then use HTTP/2 |
| IPv6 disappeared after `mtu` was lowered | `mtu` is below 1280 | the IPv6 floor ([§2](#2-two-floors-ipv6-and-quic)); the choice is in [§4.1](#41-wireguard-and-amneziawg) |
| Sites work, but the first connection to a site opens after a pause | the first packet of QUIC does not fit, the browser moves to TCP | the QUIC floor ([§2](#2-two-floors-ipv6-and-quic)) |
| Hysteria2 or TUIC does not connect in a narrow network, and other nodes work | the QUIC packet of the node itself is larger than the width of the network | `initial_packet_size`, for Hysteria2 with `disable_chrome_parrot: true` ([§4.4](#44-hysteria2-and-tuic)) |
| A node through another node works over IPv4 and is silent over IPv6 | the upper node does not fit the lower one | the start log, the `mtu_align` lines ([§5](#5-a-node-through-a-node)) |
| Fine on Wi-Fi, bad on mobile data or behind another VPN | that network is narrower | [measure](#6-how-to-measure-the-network) in the network where it is bad |
| The time differs every time, and pings are lost too | ordinary loss or a bad server, the packet size has nothing to do with it | change the node or the server address |

A pause and a delay are different symptoms. A pause before a site opens for the first time comes from QUIC: the
browser waits and moves to TCP. A delay on every connection comes from TCP and is cured through `mtu`.

What to ask the person who reports it: the type of the node, its `mtu`, the core version, the network (Wi-Fi, mobile,
behind another VPN), whether all sites hang or only some, and the result of the check in
[§6](#6-how-to-measure-the-network).

## 8. Common mistakes

- **"A larger `mtu` will be faster."** In a narrow network it is the other way round: large packets are lost.
- **"I will lower `mtu` to 1200 just in case."** IPv6 will be gone. Go below 1280 only after measuring the network.
- **"Ping through the VPN works, so the size is not the problem."** An ordinary ping is small, 84 bytes. Check with a
  large one, outside the tunnel.
- **"I will change the server address."** If it is your network that is narrow, it is just as narrow to another address.
- **"IPv6 does not work, so the server is bad."** Look at the `mtu` of the node first: below 1280 there is no IPv6.
- **"VLESS needs an `mtu` picked too."** A proxy over TCP has none ([§3](#3-two-classes-of-nodes)).
- **Changing everything at once.** Change one parameter, reconnect the node and repeat the same check, for example
  `https://1.1.1.1/cdn-cgi/trace` through this node.
