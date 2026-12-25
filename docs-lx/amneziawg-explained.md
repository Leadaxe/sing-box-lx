# AmneziaWG: how it works and how sing-box-lx supports it

> 🌐 Русская версия: **[amneziawg-explained.ru.md](amneziawg-explained.ru.md)**.

> 🧭 **Where to look.** The fork's documentation has three levels, by the reader's question:
> [lx-config](lx-config.md) — what the fork has and how to enable it;
> [protocols-transports](protocols-transports.md) — every field, type, default, error text;
> [xray-protocols-explained](xray-protocols-explained.md) and [amneziawg-explained](amneziawg-explained.md) —
> how it works, why, how the fork does it and how it differs from vanilla.

AmneziaWG (AWG) is WireGuard with a changed packet shape on the wire and
fully preserved cryptography. The protocol is defined by the Amnezia
project. The reference implementation is `amneziawg-go`, and the servers
behind `vpn://` and `.conf` exports are theirs too. Vanilla sing-box does
not support AWG and has declined to support it. `sing-box-lx` carries the
client half in a fork submodule of `wireguard-go`.

This document answers three questions:

- **how each AWG layer works**: why it exists and what it does to the bytes;
- **how the fork implements support**: where the code lives and which
  decisions were made;
- **how this differs** from vanilla sing-box and from the reference implementation.

Fields, defaults and error texts are listed in the parameter reference
[protocols-transports §2](protocols-transports.md#2-amneziawg-203x-awg2-awg3)
and in the overview [lx-config §2](lx-config.md#2-amneziawg-203x-awg2-awg3).
The current state of the area is in the feature spec
[AmneziaWG](../SPECS/FEATURES/003-AWG/FEATURE.md).

Audience: a core or client developer who opens
`submodules/wireguard-go/device/` or `option/wireguard_awg.go` and wants to
understand what they are reading. WireGuard knowledge at the level of "there
is a handshake, there are transport packets" is assumed.

Callouts in the text are marked by type:

- ⚠️ pitfall: something that fails silently and does not explain itself;
- 🔀 differs from vanilla sing-box or from the reference implementation;
- 🧭 TL;DR: the section's conclusion in a few sentences;
- 📖 normative source.

## Contents

- [0. AWG adds three obfuscation layers to WireGuard](#0-awg-adds-three-obfuscation-layers-to-wireguard)
- [1. WireGuard is recognisable by packet shape](#1-wireguard-is-recognisable-by-packet-shape)
- [2. AWG 1.x hides sizes and message types](#2-awg-1x-hides-sizes-and-message-types)
  - [2.1 Junk packets before the handshake](#21-junk-packets-before-the-handshake)
  - [2.2 Padding S1–S4](#22-padding-s1s4)
  - [2.3 Magic headers H1–H4](#23-magic-headers-h1h4)
  - [2.4 AWG parameters depend on each other](#24-awg-parameters-depend-on-each-other)
- [3. AWG 2.0 adds decoys and ranges](#3-awg-20-adds-decoys-and-ranges)
  - [3.1 CPS: I1–I5 and the mini-language](#31-cps-i1i5-and-the-mini-language)
  - [3.2 Decoys go out first, before junk](#32-decoys-go-out-first-before-junk)
  - [3.3 Masquerade sugar id / ip / ib](#33-masquerade-sugar-id--ip--ib)
  - [3.4 Only the quic profile passed live DPI](#34-only-the-quic-profile-passed-live-dpi)
- [4. AWG 3.x encrypts the header and randomises timings](#4-awg-3x-encrypts-the-header-and-randomises-timings)
  - [4.1 Header protection](#41-header-protection)
  - [4.2 Content padding and random trailers](#42-content-padding-and-random-trailers)
  - [4.3 Timings and cookies](#43-timings-and-cookies)
  - [4.4 AWG3 has one server parameter: header_protection_key](#44-awg3-has-one-server-parameter-header_protection_key)
- [5. s4 eats into the MTU on every data packet](#5-s4-eats-into-the-mtu-on-every-data-packet)
- [6. How the fork does it](#6-how-the-fork-does-it)
  - [6.1 Obfuscation lives in the submodule; sing-box passes parameters through](#61-obfuscation-lives-in-the-submodule-sing-box-passes-parameters-through)
  - [6.2 The fork validates parameter combinations before the first packet](#62-the-fork-validates-parameter-combinations-before-the-first-packet)
  - [6.3 Receive looks for a live receiver index first](#63-receive-looks-for-a-live-receiver-index-first)
  - [6.4 The AWG3 wrapper covers every send path](#64-the-awg3-wrapper-covers-every-send-path)
- [7. Example: awg.conf and sing-box-lx](#7-example-awgconf-and-sing-box-lx)
- [8. Upstream declined to support AmneziaWG](#8-upstream-declined-to-support-amneziawg)
- [9. Popular misconceptions](#9-popular-misconceptions)
- [10. Typical failures](#10-typical-failures)
- [11. Glossary](#11-glossary)
- [See also](#see-also)

---

# 0. AWG adds three obfuscation layers to WireGuard

WireGuard is a UDP tunnel recognisable by its packet shape. The protocol was
not designed to be covert, and a traffic classifier identifies it by the
first packet ([§1](#1-wireguard-is-recognisable-by-packet-shape)). AmneziaWG adds obfuscation on top of it in three layers; each
layer includes the previous one:

| Layer | What it adds | Keys |
|---|---|---|
| **AWG 1.x** | Junk packets before the handshake, padding before messages, substituted message types | `jc` `jmin` `jmax`, `s1` `s2`, single `h1`–`h4` |
| **AWG 2.0** | Decoy packets that imitate another protocol; padding of transport packets; message types as ranges | `i1`–`i5`, `s3` `s4`, `h1`–`h4` as `"min-max"`, sugar `id` `ip` `ib` |
| **AWG 3.x** | Cipher on the header of every packet, content padding, random trailers, randomised timings | `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, ranged timings |

No layer touches the WireGuard cryptography (Noise IK, Curve25519,
ChaCha20-Poly1305). AWG does not change the strength of the tunnel; only the
look of the packets changes.

The layer stack in the core, top to bottom:

```
application traffic
        │
        ▼
endpoint wireguard ── regular fields: keys, address, mtu, peers
   └── AWG fields at the endpoint root
        │
        ▼
wireguard-go fork device ── obfuscation on send, stripping on receive
        │
        ▼
UDP → network  (or another outbound via detour)
```

> 🧭 **TL;DR:** AWG is the same WireGuard with different message types, sizes
> and rhythm on the wire. The peers do not negotiate the obfuscation
> parameters: the config sets them. `s1`–`s4`, `h1`–`h4` and
> `header_protection_key` must match the server ([§4.4](#44-awg3-has-one-server-parameter-header_protection_key)).

---

# 1. WireGuard is recognisable by packet shape

A classifier does not need to break the cipher. The shape is enough:

- **The first byte** of every packet is the message type: `1` for handshake
  initiation, `2` for response, `3` for cookie reply, `4` for transport.
  Three zero bytes follow. The whole protocol has four such words.
- **Handshake sizes** are fixed: initiation is 148 bytes, response is 92,
  cookie is 64. A pair of UDP datagrams 148 → 92 to a new address is a
  signature by itself.
- **Transport packets** are aligned to 16 bytes, keepalive is exactly 32.
- **Rhythm**: a new handshake every 120 seconds, a retry after 5, keepalive
  on a timer.

All four traits sit in the cleartext part of the packet or in its
metadata. The first two are enough for a classifier to flag the flow from
one packet. So AWG breaks each trait separately: junk and padding break the
sizes, magic headers break the type, AWG3 breaks the rhythm and the header
fields that were still readable.

---

# 2. AWG 1.x hides sizes and message types

## 2.1 Junk packets before the handshake

`jc` random datagrams of `jmin` to `jmax` bytes go to the server address
before the handshake initiation. Their content is random, and the server
drops them silently. Junk makes sure the first packet of the flow is not
the 148-byte initiation. A classifier that builds state from the first N
packets sees noise.

## 2.2 Padding S1–S4

Random bytes are inserted before a message: `s1` before initiation, `s2`
before response, `s3` before cookie reply, `s4` before every transport
packet. The receiver knows the padding size from its own config and skips
it. Message sizes stop being 148/92/64, and transport stops
being a multiple of 16.

`s4` stands apart: it is paid on every data packet and eats into the MTU
([§5](#5-s4-eats-into-the-mtu-on-every-data-packet)). `s3` does not affect the MTU: cookie reply is a rare service message.

## 2.3 Magic headers H1–H4

The message type, a 4-byte word, is replaced by a value from the config:
`h1` instead of `1`, `h2` instead of `2`, and so on. The receiver compares
the first word after the padding with its own `h1`–`h4` and learns the
type that way. In AWG 2.0 each value can be a range `"min-max"`: a
random number from it is chosen for each message, and the receiver checks
that the value falls in the interval. The four intervals must not overlap,
otherwise the type cannot be recovered. A config with an overlap does not load:
`sing-box check` shows the error `headers must not overlap: h1 and h4`.

## 2.4 AWG parameters depend on each other

Padding and header sit in the same buffer: `s1` shifts the position of the
magic word in the packet. This gives two edge cases that the fork handles
separately:

- With `s1`–`s4` of 0 to 3 bytes the magic word occupies bytes 1–3 of the
  datagram. Cloudflare WARP puts its reserved bytes there too, and the core
  zeroes them on receive. The fork does so only when the config sets
  `reserved`
  ([magic word and reserved bytes](../SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)).
- `s4` shifts every data packet to the right, so the packet buffer is
  allocated with room for the padding
  ([padding overrun in the AWG transport](../SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)).

> ⚠️ A mismatch with the server in `s1`, `s2`, `h1` or `h2` leaves no cause in
> the log: the handshake does not complete. A mismatch in `s4` or `h4` alone
> looks like a routing problem: the handshake succeeds, but data flows in
> neither direction, because the receiver does not recognise the packet type.
> Compare these fields with the server export.

---

# 3. AWG 2.0 adds decoys and ranges

## 3.1 CPS: I1–I5 and the mini-language

Controlled Packet Sequence (CPS) is up to five packets that the initiator
sends before the handshake in a fixed order. Unlike junk, their content is
described by a mini-language string:

| Tag | Produces |
|---|---|
| `<b 0xHEX>` | static bytes |
| `<t>` | timestamp: 4 bytes, Unix seconds |
| `<c>` | packet counter: 4 bytes; random at every handshake, plus one with every packet of `i1`–`i5` |
| `<r N>` | N random bytes |
| `<rc N>` / `<rd N>` | N random Latin letters / digits |

The string `<b 0x000100002112a442><r 12>` gives a STUN Binding Request
header: eight constant bytes and 12 random ones. A config with an
unknown tag does not load: `unknown tag <…>`, `sing-box check` shows it too. The counter `<c>` of AmneziaWG 1.5 is
understood, although amneziawg-go dropped it: old configs and subscriptions have it
([the counter `<c>`](../SPECS/TASKS/209-AWG_COUNTER_TAG/SPEC.md)).

This is how a snapshot of a real protocol goes into `i1`: a STUN Binding
Request, a QUIC Initial, a DNS query. The first meaningful packet of the
flow then looks like someone else's legitimate traffic. The strings are
case-sensitive, and tag order matters. Whichever side initiates the
handshake sends them from its own config; the receiver does not check
them, so the strings need not match.

## 3.2 Decoys go out first, before junk

`SendHandshakeInitiation` in `device/send.go` sets the sending order:

```
ip=quic decoy           built afresh for every handshake (§3.3)
i1 → i2 → … → i5        decoys, in order, only those that are set
jc × [jmin..jmax]       junk datagrams
[s1 junk][h1][initiation]
        ◄── [s2 junk][h2][response]
[s4 junk][h4][transport]  …  then every data packet
```

A decoy has to be the first packet the classifier sees, so it goes before
junk.

The burst goes out on any path, including under `detour`. A relay that
parses QUIC itself can take the `quic` decoy for the start of a connection
and send the whole flow to the name from `id`; the handshake then never
reaches the server. The `quic` section of the
[`lx.sniff_guard`](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni)
block guards against this: a one-byte datagram goes ahead of the burst.

## 3.3 Masquerade sugar id / ip / ib

Writing a QUIC Initial by hand with `<b 0x…>` tags is impractical. Besides,
a snapshot of one packet is the same for every user, so it becomes a
signature of its own. So the fork, following WireSock Secure Connect,
accepts a declaration of three keys:

- `ip` is the decoy protocol: `quic`, `dns`, `stun`, `sip`;
- `id` is the domain;
- `ib` is the client profile, only for `ip=quic`: `chrome`, `chrome-full`,
  `firefox`, `curl`.

For `dns`, `stun` and `sip` the fork builds the `i1` string from these once;
for `quic` it builds a new packet for every handshake, with a fresh DCID and
layout
([masquerade profiles](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)).
These keys are incompatible with an explicit `i1`: a config with both is
rejected.

The `quic` profile is a QUIC Initial carrying a whole ClientHello. `ib`
selects the fingerprint and the frame layout:

- `chrome` is Chrome 155 without the post-quantum key share: one 1250-byte
  packet. The ClientHello is cut into CRYPTO frames at random points, with
  PINGs and PADDING scattered between them, as Chrome's `QuicChaosProtector`
  does;
- `chrome-full` is the same Chrome 155 with X25519MLKEM768: an Initial of
  1.9–2.1 KB is above the MTU, and the IP layer splits it into two fragments.
  The profile is meant for test stands, and apps do not offer it;
- `firefox` is Firefox 148: one CRYPTO frame, the rest of the datagram is
  filled with zeros;
- `curl` or an empty `ib` is a short ClientHello without a browser
  fingerprint, one CRYPTO frame and PADDING.

uTLS builds the browser fingerprints. In a build without `with_utls` the
`chrome` and `firefox` profiles send the same ClientHello as `curl`.

One thing decides whether the decoy passes: the whole ClientHello travels in
one QUIC packet. Spread over several Initials, as Chrome with ML-KEM does
itself, it is dropped on the way to WARP. The order of frames inside the
packet does not affect this.

> ⚠️ A middlebox sees `id`: it is the SNI in QUIC, the QNAME in DNS and the
> host in SIP; only `stun` does not carry it. The name of your own VPN server
> in `id` gives the node away. Use a popular site that opens on that network.

## 3.4 Only the quic profile passed live DPI

For Cloudflare WARP use `ip=quic`, `id=<popular domain>`, `ib=chrome`. On a
mobile network with active DPI only `quic` reached WARP, with `ib=firefox`
and `ib=curl` as well; `dns`, `stun` and `sip` ended in a timeout
([field runs](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)).

All four profiles are valid packets of their protocols. The likely reason for
the difference is the destination: the classifier expects DNS, STUN and SIP at
the addresses of resolvers, STUN and SIP servers, not at a datacenter IP on
port 2408. QUIC goes to any address: HTTP/3 runs over it.

The `dns`, `stun` and `sip` profiles suit networks where the classifier
checks only the packet shape.

---

# 4. AWG 3.x encrypts the header and randomises timings

AWG2 changes sizes and types, but the packet header stays predictable:
after the padding there is a magic word from the configured range, a receiver
index that is the same for the whole session, and a counter that grows by one
with every packet. A classifier that keeps flow state can notice this.
AWG 3.0 and 3.1 (amneziawg-go v3.0 and v3.1, summer 2026) cover this too
([AWG3 header protection and timings](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md)).

## 4.1 Header protection

`header_protection_key` is a 32-byte ChaCha20 key. It encrypts the header of
every data packet (type, receiver index, counter) and handshake messages as a
whole. The cipher nonce is taken from the first 12 bytes of the padding of the
same message. So each of `s1`–`s4` must be at least 12: a config with a key
and short padding is rejected at load. In such a flow every byte of a packet
looks random, and `h1`–`h4` can stay at `1`–`4`.

## 4.2 Content padding and random trailers

- `content_padding_addition` adds zeros inside the AEAD of each data
  packet instead of aligning to 16. The addition is encrypted and cannot be
  told apart from data from the outside. The packet size no longer gives away
  the payload size.
- `random_trailers` is a tail of random length made of random bytes after
  handshake messages. If `content_padding_addition` is not set, a tail of the
  same length is also added inside data packets.

Both additions are limited by the "UDP window", the largest datagram that has
already passed between client and server in either direction. The window
starts at 500 bytes and resets when the peer's address changes. The additions
do not change the MTU budget ([§5](#5-s4-eats-into-the-mtu-on-every-data-packet)): keep `mtu` as in the server export.

## 4.3 Timings and cookies

WireGuard constants become ranges, and the value is picked anew at every use:
`"rekey_after_time": "100-120"` instead of a constant 120 seconds. The rhythm
stops repeating. An empty field keeps the WireGuard value:

| Key | Without it |
|---|---|
| `rekey_after_time` | 120 s |
| `rekey_timeout` | 5 s |
| `reject_after_time` | 180 s |
| `keepalive_timeout` | 10 s |
| `max_handshake_attempts` | 18 attempts |
| `persistent_keepalive_interval` (on the peer) | off |

`disable_cookies` removes the cookie exchange under load: it has a
recognisable shape, and the client does not need it.

## 4.4 AWG3 has one server parameter: header_protection_key

AmneziaWG distinguishes server parameters from client parameters. A server
parameter has the same value on both ends, otherwise there is no handshake.
A client parameter sets local behaviour, and the server does not care about
it. In AWG3 only `header_protection_key` is a server parameter. The rest are
client parameters, but they are still worth copying from the server export:
they are chosen together. A meaningless pair such as `rekey_after_time`
above `reject_after_time` makes the tunnel flap.

> 🧭 **TL;DR:** AWG1 hides sizes and types, AWG2 adds a decoy and ranges,
> AWG3 encrypts everything that was still readable and randomises timing.
> `s1`–`s4`, `h1`–`h4` and `header_protection_key` must match the server;
> `jc`/`jmin`/`jmax` and `i1`–`i5` act only on the side that sends them.

---

# 5. s4 eats into the MTU on every data packet

The packet-size rule common to every node type and a table of `mtu` by the width of the network are in
[Packet size in a tunnel](mtu-ipv6-quic.md).

A too-high `mtu` on AWG does not stop the handshake, but data does not flow
or flows in fragments. From the outside it looks like "VPN connected, websites
do not open".

`s4` adds random bytes before every transport packet. A data packet on the
wire = IP/UDP (28 over IPv4, 48 over IPv6) + WireGuard (32) + `s4` + payload.
If the payload is sized by the usual WireGuard MTU, the datagram becomes
longer than the path. The handshake size does not depend on `mtu`, so the
handshake passes.

The MTU budget against a 1500-byte IPv4 path:

```
mtu ≤ 1500 − 28 (IP/UDP) − 32 (WireGuard) − s4
```

With `s4 = 60` this is 1380. Amnezia recommends 1280 for the client:
headroom for PPPoE, mobile networks and nested tunnels.

What happens to a datagram longer than the path depends on the DF flag of the
outer socket:

- **DF clear** (the fork's default): the OS cuts the datagram into IP
  fragments. Data flows as long as the path does not lose fragments.
- **DF set** (`"udp_fragment": false`; in vanilla sing-box, always unless
  configured otherwise): the OS rejects the datagram, and the log shows:

```
peer(…) - Received handshake response
peer(…) - Failed to send data packets: write udp4 …: sendmsg: message too long
```

The core does four things by itself:

- If `mtu` is not set and `s4` is, the default is 1280 instead of the usual
  WireGuard 1408.
- If `mtu` is set explicitly and does not fit the budget, the core logs a
  warning at startup, and the tunnel comes up anyway. The budget here is
  counted from 1492 bytes (PPPoE), so the warning fires 8 bytes before the
  Ethernet ceiling.
- DF on the outer socket is clear ([UDP fragmentation in nested tunnels](../SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)).
  Nested tunnels need this: with AWG via `detour` over another WG or MASQUE
  the outer datagram is usually longer than the path. Fragmentation costs a
  second datagram per packet, so a fitted `mtu` is better.
- On a [`chain`](../SPECS/FEATURES/015-CHAIN/FEATURE.md) position the MTU of
  a tunnel is lowered automatically, as under any `detour`.

`jmax` is also kept below the path MTU: a junk packet longer than the MTU
gets fragmented, and narrow paths then drop the fragments.

> 🔀 In vanilla sing-box the WireGuard endpoint MTU defaults to 1408 and is
> not checked, and DF is set on the outer socket.

> 🧭 **TL;DR:** take `mtu` from the server export. If it is not there, leave
> the field out: with a non-zero `s4` the core sets 1280. Keep your own value
> at or below `1440 − s4`.

---

# 6. How the fork does it

## 6.1 Obfuscation lives in the submodule; sing-box passes parameters through

Obfuscation lives in a fork of `wireguard-go`
([Leadaxe/wireguard-go-awg2-lx](https://github.com/Leadaxe/wireguard-go-awg2-lx),
submodule `submodules/wireguard-go`, `replace` in `go.mod`). It is a
three-way graft: the `amneziawg-go` obfuscation is ported on top of
`sagernet/wireguard-go`, which sing-box is built on. All obfuscation is
confined to `device/`:

| File | What it holds |
|---|---|
| `obf*.go` | CPS chains and the mini-language tags |
| `noise-types.go` | magic word ranges, the header protection key |
| `noise-protocol.go` | junk packets, the header cipher |
| `device.go` | AWG state |
| `send.go` / `receive.go` | inserting the obfuscation / stripping it |
| `uapi.go` | accepting the parameters and checking their combinations |

The fork's changes in `conn/` concern sockets, and `tun/` is taken from
upstream unchanged.

sing-box passes the parameters through: fields at the endpoint root
(`option/wireguard_awg.go`) are read, checked and sent to the device over
UAPI, like regular WireGuard keys. The exception is the `ip=quic` decoy:
`transport/wireguard` builds a packet for every handshake, and the device
takes it through `SetDecoyPacketsFunc`. A config without a single AWG field is
a regular WireGuard endpoint: the same lines go to UAPI as in upstream.

AWG is built with the `with_awg` build tag. Without it, an AWG field gives a
load error. A silent fallback to plain WireGuard would leave the user without
the obfuscation they asked for.

A new version of the reference implementation arrives by bumping the
submodule, not by merging the core
([upstream sync](../SPECS/FEATURES/005-UPSTREAM_SYNC/FEATURE.md)).
The current port is amneziawg-go v3.1 (`b5928ef`, 2026-08-28),
byte-compatible in nonce layout, classification order and padding rules.

The graft keeps 8 bytes of headroom before each datagram
(`MessageEncapsulatingTransportSize`), as in upstream. Without this headroom
Tailscale, which is built on the same fork, passes no traffic over the direct
path
([send headroom on the Tailscale direct path](../SPECS/TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md)).

## 6.2 The fork validates parameter combinations before the first packet

An AWG parameter can pass parsing and break the tunnel at a boundary: zero,
maximum, an inverted range, padding shorter than the nonce. The fork catches
such combinations at config load, so `sing-box check` shows the error too:

- `jmin > jmax`. The reference implementation checks these fields only
  separately, and an inverted pair breaks the junk generator on the first
  handshake
  ([junk parameter validation](../SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md));
- `header_protection_key` with any `s1`–`s4` < 12: the error names the field;
- `id`/`ip`/`ib` together with `i1`, `id` without `ip`, `ib` with anything
  other than `quic`;
- `id` with characters outside `a-z A-Z 0-9 - _`: the domain goes into SIP
  text and into the DNS QNAME, and a foreign character would insert extra
  headers there;
- an unknown tag in `i1`–`i5`, a missing bracket, a bad argument of a tag
  ([the check when the node is built](../SPECS/TASKS/207-AWG_CHECK_AT_BUILD/SPEC.md));
- a length in a CPS tag below zero or above the maximum message size
  ([padding overrun in the AWG transport](../SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md));
- overlapping `h1`–`h4` ranges: `headers must not overlap`. An unset header
  counts with its WireGuard value, `1`–`4`.

The verbatim error texts are in the
[parameter reference §2.9](protocols-transports.md#29-validation-errors-verbatim).

## 6.3 Receive looks for a live receiver index first

The receiver recognises a handshake message by its size and type word.
Without `random_trailers` the check covers datagrams of exactly `s1`+148 /
`s2`+92 / `s3`+64 bytes; with it, all longer ones as well. A data packet can
match by chance: with probability 2⁻³² for single `h1`–`h4`, width/2³² for
ranges. Such a packet fails the MAC and is lost. The reference implementation
accepts this loss.

The fork classifies differently
([index-first receive classification](../SPECS/TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)):
a datagram whose transport type word is followed by one of our live
receiver indexes is treated as data before any handshake candidates.
Downlink does not lose packets this way. The wire format does not change,
so uplink depends on the server's receiver. Hence the advice: do not
combine `random_trailers` with wide `h1`–`h4` ranges.

## 6.4 The AWG3 wrapper covers every send path

Four send paths lead into the device: a read from TUN, keepalive, injection
from the gVisor stack (`InputPacket`) and a priority message. The last two
exist only in `sagernet/wireguard-go`; the reference implementation does not
know them. The AWG3 wrapper applies to all four, including the first batch
after startup, which is read before the config is applied: the fork moves it
under the current padding, and the server accepts it.

The fork's client differs from the reference `amneziawg-go` in five things:

- `jmin`/`jmax` and masquerade parameters are checked at load ([§6.2](#62-the-fork-validates-parameter-combinations-before-the-first-packet));
- received packets are classified by receiver index ([§6.3](#63-receive-looks-for-a-live-receiver-index-first));
- the send paths that the reference does not have are obfuscated;
- the `id`/`ip`/`ib` sugar ([§3.3](#33-masquerade-sugar-id--ip--ib));
- the MTU default and check ([§5](#5-s4-eats-into-the-mtu-on-every-data-packet)).

> 🔀 The wire format matches the reference byte for byte: 16 AWG2 parameters
> and 9 AWG3 keys. Vanilla sing-box knows none of them.

---

# 7. Example: awg.conf and sing-box-lx

An Amnezia export (a `.conf` from the app, or `awg` → `last_config` →
`config` inside `vpn://`). First, an AWG 3.1 server as served by the
`amnezia-awg2` container with `protocol_version: "3.1"`. Then the same node
for our core. All keys are placeholders.

`awg.conf`:

```ini
[Interface]
PrivateKey = <client-private-key-base64>
Address = 10.8.1.7/32
MTU = 1376
Jc = 4
Jmin = 10
Jmax = 50
S1 = 55
S2 = 42
S3 = 40
S4 = 12
H1 = 1
H2 = 2
H3 = 3
H4 = 4
HeaderProtectionKey = <HeaderProtectionKey-base64>
ContentPaddingAddition = 10-100
RekeyAfterTime = 100-120
RekeyTimeout = 3-7
RejectAfterTime = 150-180
KeepaliveTimeout = 5-15
MaxHandshakeAttempts = 15-20
RandomTrailers = on
DisableCookies = on

[Peer]
PublicKey = <server-public-key-base64>
PresharedKey = <preshared-key-base64>
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = 203.0.113.30:30565
PersistentKeepalive = 25-35
```

sing-box-lx (`endpoints[]`):

```jsonc
{
  "type": "wireguard",
  "tag": "awg3-out",
  "system": false,
  "mtu": 1376,
  "address": ["10.8.1.7/32"],
  "private_key": "<client-private-key-base64>",

  "jc": 4, "jmin": 10, "jmax": 50,
  "s1": 55, "s2": 42, "s3": 40, "s4": 12,
  "h1": 1, "h2": 2, "h3": 3, "h4": 4,

  "header_protection_key": "<HeaderProtectionKey-base64>",
  "content_padding_addition": "10-100",
  "rekey_after_time": "100-120",
  "rekey_timeout": "3-7",
  "reject_after_time": "150-180",
  "keepalive_timeout": "5-15",
  "max_handshake_attempts": "15-20",
  "random_trailers": true,
  "disable_cookies": true,

  "peers": [{
    "address": "203.0.113.30",
    "port": 30565,
    "public_key": "<server-public-key-base64>",
    "pre_shared_key": "<preshared-key-base64>",
    "allowed_ips": ["0.0.0.0/0", "::/0"],
    "persistent_keepalive_interval": "25-35"
  }]
}
```

The same server on AWG 2.0 would differ in ranged `H1`–`H4` of the form
`43613244-384550127` (a string in JSON, verbatim) and non-empty `I1`–`I5`.
There would be no AWG3 keys. A variant with masquerade sugar for
Cloudflare WARP is in the
[parameter reference §2.8](protocols-transports.md#28-examples).

Key mapping:

| `awg.conf` | sing-box-lx | Where it is described |
|---|---|---|
| `[Interface] PrivateKey`, `Address` | `private_key`, `address` | [`private_key`](../docs/configuration/endpoint/wireguard.md#private_key), [`address`](../docs/configuration/endpoint/wireguard.md#address) |
| `[Interface] MTU` | `mtu` | [`mtu`](../docs/configuration/endpoint/wireguard.md#mtu); budget: [§5](#5-s4-eats-into-the-mtu-on-every-data-packet), [parameter reference §2.6](protocols-transports.md#26-mtu-budget) |
| `Jc`, `Jmin`, `Jmax` | `jc`, `jmin`, `jmax` | [§2.2 Junk](protocols-transports.md#22-junk--signature-fields), [§2.1](#21-junk-packets-before-the-handshake) |
| `S1`–`S4` | `s1`–`s4` | same, [§2.2](#22-padding-s1s4) |
| `H1 = N` | `"h1": N` (number) | [§2.3 Magic](protocols-transports.md#23-magic-headers-h1h4), [§2.3](#23-magic-headers-h1h4) |
| `H1 = N-M` (AWG2 export) | `"h1": "N-M"` (string, verbatim) | same |
| `I1`–`I5` | `i1`–`i5` (verbatim, case-sensitive) | [§2.4 CPS](protocols-transports.md#24-cps-decoys-i1i5-and-the-tag-format), [§3.1](#31-cps-i1i5-and-the-mini-language) |
| — | `id`, `ip`, `ib` | ours only: [§2.5 Sugar](protocols-transports.md#25-masquerade-sugar-id--ip--ib), [§3.3](#33-masquerade-sugar-id--ip--ib); per-profile examples: [masquerade examples](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.md) |
| `HeaderProtectionKey` | `header_protection_key` | [§2.10 AWG3](protocols-transports.md#210-awg-3x-header-protection-padding-trailers-timings), [§4.1](#41-header-protection) |
| `ContentPaddingAddition`, `RandomTrailers`, `DisableCookies` | `content_padding_addition`, `random_trailers`, `disable_cookies` | same, [§4.2](#42-content-padding-and-random-trailers)–[§4.3](#43-timings-and-cookies) |
| `RekeyAfterTime` … `MaxHandshakeAttempts` | `rekey_after_time` … `max_handshake_attempts` | same, [§4.3](#43-timings-and-cookies) |
| `AdvancedSecurity` | none | a server knob for parsing incoming traffic, not needed by the client |
| `[Peer] PublicKey`, `PresharedKey` | `peers[].public_key`, `pre_shared_key` | [`peers`](../docs/configuration/endpoint/wireguard.md#peers) |
| `[Peer] Endpoint host:port` | `peers[].address` + `peers[].port` | [`peers.address`](../docs/configuration/endpoint/wireguard.md#peersaddress) |
| `[Peer] AllowedIPs` | `peers[].allowed_ips` | [`peers.allowed_ips`](../docs/configuration/endpoint/wireguard.md#peersallowed_ips) |
| `[Peer] PersistentKeepalive = N` or `N-M` | `peers[].persistent_keepalive_interval`: a number or `"N-M"` | [`persistent_keepalive_interval`](../docs/configuration/endpoint/wireguard.md#peerspersistent_keepalive_interval) |
| — | `udp_fragment` | [§5](#5-s4-eats-into-the-mtu-on-every-data-packet) |

Values carry over verbatim, names become snake_case: `Jc` → `jc`,
`HeaderProtectionKey` → `header_protection_key`.

> ⚠️ `MTU = 1420` from `awg.conf` does not fit the budget when `s4` is above
> 20: data will go in fragments. Lower `mtu` ([§5](#5-s4-eats-into-the-mtu-on-every-data-packet)).

> 📖 Normative description of the parameters:
> [AmneziaWG in the Amnezia documentation](https://docs.amnezia.org/documentation/amnezia-wg/).
> Reference code: [amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go)
> (the port in the fork matches [v3.1.20260828](https://github.com/amnezia-vpn/amneziawg-go/releases/tag/v3.1.20260828)).
> Notation of the `id`/`ip`/`ib` sugar: [WireSock Secure Connect](https://www.wiresock.net/).

---

# 8. Upstream declined to support AmneziaWG

SagerNet/sing-box has declined to support AmneziaWG, as it did with
XHTTP ([xray-protocols-explained §4.8](xray-protocols-explained.md#48-upstream-refused-xhttp)).

- Request [SagerNet/sing-box#4045](https://github.com/SagerNet/sing-box/issues/4045)
  (AmneziaWG 2.0, 2026-04-14) was closed by the maintainer as `not planned`
  on 2026-04-30. The only comment points the author to Hiddify and Karing and
  gives no reason for the refusal.
- The WireGuard endpoint cannot be extended from outside: upstream
  `sagernet/wireguard-go` has no hook points for obfuscation, and sing-box
  pulls it in as a regular dependency. Hence the fork submodule and the
  `replace` in `go.mod`.

AWG is one of the two transport features the fork started with
([CONSTITUTION](../SPECS/CONSTITUTION.md)). There is nowhere to merge them
back, so the fork is permanent.

The fork does not implement the server half. `amneziawg-go` or
`amneziawg-linux-kernel-module` from Amnezia serve as the server. For the same
reason the fork does not accept the server-side `AdvancedSecurity`.

---

# 9. Popular misconceptions

- **"AWG encrypts more securely than WireGuard."** No. The cryptography is
  the same down to the byte: Noise IK, Curve25519, ChaCha20-Poly1305. AWG
  changes only the packet shape on the wire. The AWG3 header cipher
  protects metadata from the classifier; the payload is no harder to break.
- **"Enabling `jc` is enough, the rest is optional."** The other way round: the
  server does not check `jc`, while `s1`–`s4`, `h1`–`h4` and
  `header_protection_key` must match it. Omit `s4` and the handshake passes,
  but data does not.
- **"The MTU is 1420, as in WireGuard."** `s4` eats into it on every packet. With
  `s4 = 60` the ceiling is 1380, the recommendation is 1280 ([§5](#5-s4-eats-into-the-mtu-on-every-data-packet)).
- **"`h1`–`h4` hide everything that needs hiding."** In AWG2 the header
  stays predictable: the receiver index and the counter are readable. Only
  `header_protection_key` in AWG3 hides them ([§4.1](#41-header-protection)).
- **"The client needs `AdvancedSecurity`."** It is a server knob for
  parsing incoming connections. It has no effect on what the client sends.
- **"The `dns` or `stun` profile is safer than `quic`: its packet is more
  plausible."** All four packets are valid, but on a mobile network only
  `quic` reached WARP ([§3.4](#34-only-the-quic-profile-passed-live-dpi)).
- **"Without `with_awg` the AWG fields are ignored."** No: in such a build a
  config with an AWG field is rejected with an error ([§6.1](#61-obfuscation-lives-in-the-submodule-sing-box-passes-parameters-through)).

---

# 10. Typical failures

| Symptom | Cause | Where to look |
|---|---|---|
| Handshake does not complete, nothing in the log | A parameter shared with the server did not match: `s1`–`s4`, `h1`–`h4`, `header_protection_key` | compare with the server export byte for byte, [§4.4](#44-awg3-has-one-server-parameter-header_protection_key) |
| `Received handshake response`, then `message too long` | `mtu` above the budget, and `udp_fragment: false` has set DF | [§5](#5-s4-eats-into-the-mtu-on-every-data-packet): `mtu ≤ 1440 − s4`, better 1280 |
| Handshake completes, websites open only now and then | `mtu` above the budget, the path loses IP fragments | [§5](#5-s4-eats-into-the-mtu-on-every-data-packet): lower `mtu` |
| Handshake completes, data does not flow, no errors | `s4` or `h4` does not match the server; or the upper tunnel's `allowed_ips` does not cover the addresses | [§2.4](#24-awg-parameters-depend-on-each-other); `allowed_ips: ["0.0.0.0/0", "::/0"]` |
| `headers must not overlap` at load | `h1`–`h4` ranges overlap, or not all four are set | [§2.3](#23-magic-headers-h1h4) |
| `… is too short for header_protection_key` | One of `s1`–`s4` is below 12 | [§4.1](#41-header-protection) |
| `AmneziaWG (awg) support is not included in this build` | Build without `with_awg` | [§6.1](#61-obfuscation-lives-in-the-submodule-sing-box-passes-parameters-through) |
| Works directly, fails via `detour` | Oversized outer datagram; check whether `udp_fragment: false` is set | [§5](#5-s4-eats-into-the-mtu-on-every-data-packet) |
| Uplink loses packets with `random_trailers` | Wide `h1`–`h4` ranges: the receiver of a reference-implementation server takes part of the data for a handshake | [§6.3](#63-receive-looks-for-a-live-receiver-index-first): narrow the ranges |
| `id/ip/ib masquerade conflicts with an explicit i1` | Both the sugar and `i1` are set | [§3.3](#33-masquerade-sugar-id--ip--ib): keep one |

---

# 11. Glossary

| Term | Meaning |
|---|---|
| **Middlebox** | Any equipment between client and server that inspects traffic or interferes with it |
| **Classifier (DPI)** | Equipment that flags a flow by packet shape, without keys |
| **WireGuard signature** | The traits the protocol is recognised by: type in the first byte, sizes 148/92/64, multiples of 16, handshake rhythm |
| **Junk** | Random datagrams before the handshake (`jc`, `jmin`, `jmax`) |
| **Padding S1–S4** | Random bytes before a message; `s4` goes before every data packet |
| **Magic header** | Substituted message type word, single or as a range |
| **CPS** | Controlled Packet Sequence: decoys `i1`–`i5` written in the tag mini-language |
| **Decoy** | A packet shaped like another protocol, sent first |
| **Masquerade sugar** | `id`/`ip`/`ib`: a decoy declaration instead of an `i1` string |
| **Header protection** | ChaCha20 cipher on the header of every packet, nonce from the padding (AWG3) |
| **UDP window** | The largest datagram that has already passed between client and peer; limits content padding and trailers |
| **Server parameter** | Must match on both ends, otherwise there is no handshake |
| **MTU budget** | `1500 − 28 − 32 − s4` over IPv4; recommendation 1280 |
| **Graft** | The amneziawg-go obfuscation ported on top of sagernet/wireguard-go in a fork submodule |
| **UAPI** | The text configuration interface of a WireGuard device, through which sing-box passes parameters |
| **Receiver index** | Session identifier in a data packet; the fork classifies received packets by it |

---

## See also

- **[protocols-transports.md §2](protocols-transports.md#2-amneziawg-203x-awg2-awg3)**:
  every field, default, error; [§2.6](protocols-transports.md#26-mtu-budget) MTU budget,
  [§2.9](protocols-transports.md#29-validation-errors-verbatim) errors verbatim,
  [§2.10](protocols-transports.md#210-awg-3x-header-protection-padding-trailers-timings) AWG3.
- **[lx-config.md §2](lx-config.md#2-amneziawg-203x-awg2-awg3)**: overview.
- **[xray-protocols-explained.md](xray-protocols-explained.md)**: the same
  format for REALITY, Vision, XHTTP and VLESS encryption.
- Feature spec: [AmneziaWG](../SPECS/FEATURES/003-AWG/FEATURE.md); tasks:
  [AWG2 endpoint](../SPECS/TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md),
  [ranged `h`](../SPECS/TASKS/005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md),
  [junk parameter validation](../SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md),
  [masquerade sugar](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md),
  [padding overrun](../SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md),
  [magic word and reserved bytes](../SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md),
  [DF and nested tunnels](../SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md),
  [parity audit](../SPECS/TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md),
  [AWG3 header protection](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md),
  [receive classification](../SPECS/TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md),
  [datagram headroom](../SPECS/TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md).
- Code: `submodules/wireguard-go/device/` (graft), `option/wireguard_awg.go`
  (fields and validation), `transport/wireguard/` (pass-through to device).
