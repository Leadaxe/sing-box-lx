# MTU, IPv6 and QUIC through a tunnel: why sites open with a delay or hang

> 🌐 Русская версия: **[mtu-ipv6-quic.ru.md](mtu-ipv6-quic.ru.md)**.

The tunnel is connected and answers pings, but sites open after several seconds or do not open at all. A common
cause is a narrow network: one that does not pass full-size packets. This document explains how to recognise it and
what to set for WireGuard, AmneziaWG and WARP MASQUE nodes.

## Contents

- [1. In short: the symptom and what to do](#1-in-short-the-symptom-and-what-to-do)
- [2. Why it happens](#2-why-it-happens)
- [3. How to check the width of the network](#3-how-to-check-the-width-of-the-network)
- [4. WireGuard and AmneziaWG: which mtu to set](#4-wireguard-and-amneziawg-which-mtu-to-set)
- [5. WARP MASQUE: the core adapts by itself](#5-warp-masque-the-core-adapts-by-itself)
- [6. QUIC and other UDP](#6-quic-and-other-udp)
- [7. Common mistakes](#7-common-mistakes)

## 1. In short: the symptom and what to do

| What you see | Likely cause | What to do |
|---|---|---|
| WireGuard or AWG is connected, but every page opens after several seconds, and the delay is almost the same each time | large packets are lost, TCP looks for a size on every connection | [measure the network](#3-how-to-check-the-width-of-the-network), lower the node's `mtu` ([§4](#4-wireguard-and-amneziawg-which-mtu-to-set)) |
| The tunnel is up, DNS and ping work, pages and downloads hang | the same | the same |
| Through WARP MASQUE over HTTP/3 only sites with IPv6 hang, the others open | WARP does not make IPv6 packets smaller than 1280 bytes | update the core ([§5](#5-warp-masque-the-core-adapts-by-itself)); until then use HTTP/2 |
| IPv6 disappeared after `mtu` was lowered | `mtu` is below 1280 | this is a rule of IPv6: choose speed or IPv6 ([§4](#4-wireguard-and-amneziawg-which-mtu-to-set)) |
| Sites work, but the first connection to a site takes a moment | the browser tries QUIC first, its packet does not pass, and it moves to TCP | [§6](#6-quic-and-other-udp) |
| Fine on Wi-Fi, bad on mobile data or behind another VPN | that network is narrower | [measure](#3-how-to-check-the-width-of-the-network) in the network where it is bad |
| The time differs every time, and pings are lost too | ordinary loss or a bad server, `mtu` has nothing to do with it | change the node or the server address |

What to ask the person who reports it: the type of the node, its `mtu`, the core version, the network (Wi-Fi, mobile,
behind another VPN), whether all sites hang or only some, and the result of the check in
[§3](#3-how-to-check-the-width-of-the-network).

## 2. Why it happens

**MTU** is the largest packet a network passes whole. An ordinary home network passes 1500 bytes. It is less on PPPoE
(1492), on some mobile networks, and where a tunnel runs through another tunnel: a VPN on the router and one more on
the phone, for example.

A tunnel puts every packet into an envelope of its own, and outside the packet gets larger:

```
packet of a program        1280 bytes
+ WireGuard envelope         60 bytes
= packet in the network    1340 bytes   → does not pass a 1280-byte network whole
```

Then one of two things happens. The system cuts the packet into pieces, and many networks lose the pieces. Or the
packet is dropped at once. Small packets pass in both cases, so the tunnel looks alive.

**TCP and UDP behave differently:**

| | TCP | UDP, QUIC included |
|---|---|---|
| Packet size | the sides agree on it when the connection opens | chosen by the program |
| Can a smaller one be asked for | yes, and a tunnel can do it for the program | no |
| When a large packet is lost | sends it again; after several seconds it may find a smaller size, or hang | the packet is lost |

**IPv6 has a rule of its own:** a network must pass 1280 bytes. A tunnel with `mtu` below 1280 cannot carry IPv6.

## 3. How to check the width of the network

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

The number in the command is 28 bytes less than the packet: 1472 checks a packet of 1500. With no answer, lower the
number until one comes. The largest number with an answer, plus 28, is the width of the network. If there is no answer
at 1000 either, this address does not answer pings; take another one.

## 4. WireGuard and AmneziaWG: which mtu to set

```
mtu = width of the network − 60 − s4      IPv4 address of the server
mtu = width of the network − 80 − s4      IPv6 address of the server
```

`s4` is a parameter of AmneziaWG; without it, count 0.

| Width of the network | `mtu`, IPv4 server, no `s4` | IPv6 inside the tunnel |
|---|---|---|
| 1500 | up to 1440 | works |
| 1400 | up to 1340 | works |
| 1340 | 1280 | works |
| below 1340 | width − 60, for example 1200 for a network of 1280 | **does not work**, `mtu` is below 1280 |

**When the network is narrower than 1340 bytes, you have to choose:**

- **`mtu` below 1280**: IPv4 is fast, there is no IPv6 through this node. Sites open over IPv4: sites with IPv6 only
  hardly exist.
- **`mtu` 1280**: there is IPv6, but large packets are lost and everything opens with a delay.

We recommend the first: a delay on every connection hurts more than IPv6 helps.

If you need both speed and IPv6, a WARP MASQUE node suits such a network.

How `s4` eats into the MTU and what the core writes when `mtu` is too large is in
[amneziawg-explained §5](amneziawg-explained.md#5-s4-eats-into-the-mtu-on-every-data-packet). When one node runs
through another (`detour`, `chain`), the core picks the size itself:
[`lx.detour.mtu_align`](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment).

## 5. WARP MASQUE: the core adapts by itself

WARP makes IPv4 packets fit the network, but IPv6 packets only down to 1280 bytes. Over HTTP/3 they need a network of
1361 bytes (1381 when the server address is IPv6). In a narrower one WARP drops them, and TCP connections over IPv6
hang.

Starting with cores `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9` the WARP node solves this itself:

1. The tunnel opens over HTTP/3. For new TCP connections over IPv6 the node asks the servers for smaller packets: they
   pass wherever HTTP/3 works.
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

- large UDP and QUIC packets inside the tunnel ([§6](#6-quic-and-other-udp));
- connections opened before a move to a narrow network: they have to be opened again;
- a network that became narrower while the tunnel was up and the address of the device stayed the same. A router that
  switched to another VPN, for example. Reconnecting helps.

**HTTP/2 instead of HTTP/3** carries packets of any size, large UDP included. It is the way out for an old core and for
programs that need large UDP in a narrow network: `"version": 2` for `masque-client` (1.15), `"vhttp": "h2"` for
`masque` (1.14).

The details are in [masque-explained §4](masque-explained.md#4-packet-size).

## 6. QUIC and other UDP

QUIC is HTTP/3 over UDP; YouTube, Google and many other sites use it. The first packet of QUIC is large: 1298 bytes for
Chrome over IPv6. If it does not fit the tunnel or the network, the QUIC connection does not open.

- **A browser** usually moves to TCP. The site opens, but after a moment. When TCP does not pass either, the site hangs,
  and TCP is what has to be cured: [§4](#4-wireguard-and-amneziawg-which-mtu-to-set) or
  [§5](#5-warp-masque-the-core-adapts-by-itself).
- **Games, calls and DNS** send mostly small packets; a narrow network does not affect them.
- **Another VPN inside the tunnel** sends large UDP and has nothing to fall back to: lower the `mtu` of the inner VPN or
  take a node that carries any size, such as WARP MASQUE over HTTP/2.

For the first packet of Chrome over IPv6 to pass through WARP whole, the `mtu` of the node has to be at least 1298. That
is why a `masque-client` node with `profile: cloudflare` and no `mtu` key works with 1300.

If the moment of waiting remains, QUIC can be refused at once, and the browser does not wait:

```json
{ "protocol": "quic", "action": "reject" }
```

The rule goes after `{ "action": "sniff" }`. Video and sites then use TCP.

## 7. Common mistakes

- **"A larger `mtu` will be faster."** In a narrow network it is the other way round: large packets are lost.
- **"I will lower `mtu` to 1200 just in case."** IPv6 will be gone. Go below 1280 only after measuring the network.
- **"Ping through the VPN works, so the size is not the problem."** An ordinary ping is small, 84 bytes. Check with a
  large one, outside the tunnel.
- **"I will change the server address."** If it is your network that is narrow, it is just as narrow to another address.
- **"IPv6 does not work, so the server is bad."** Look at the `mtu` of the node first: below 1280 there is no IPv6.
- **Changing everything at once.** Change one parameter, reconnect the node and repeat the same check, for example
  `https://1.1.1.1/cdn-cgi/trace` through this node.
