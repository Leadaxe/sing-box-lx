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

## Table of contents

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
  - [6.2 The fork validates parameter combinations at load time](#62-the-fork-validates-parameter-combinations-at-load-time)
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

WireGuard is a fast and simple UDP tunnel with exemplary cryptography.
Against a middlebox it has one weakness: recognisability. The protocol was
not designed to be covert, and a classifier identifies it by the very first
packet (§1). AmneziaWG adds obfuscation on top of it in three layers; each
layer includes the previous one:

| Layer | What it adds | Keys |
|---|---|---|
| **AWG 1.x** | Junk packets before the handshake, padding before messages, substituted message types | `jc` `jmin` `jmax`, `s1` `s2`, single `h1`–`h4` |
| **AWG 2.0** | Decoy packets that imitate another protocol; padding of transport packets; message types as ranges | `i1`–`i5`, `s3` `s4`, `h1`–`h4` as `"min-max"`, sugar `id` `ip` `ib` |
| **AWG 3.x** | Cipher on the header of every packet, content padding, random trailers, randomised timings | `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, ranged timings |

No layer touches the WireGuard cryptography (Noise IK, Curve25519,
ChaCha20-Poly1305). AWG does not make the tunnel "stronger"; it makes it
unlike WireGuard.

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

> 🧭 **TL;DR:** AWG is WireGuard with no recognisable trait on the wire:
> no telltale message type, size or rhythm. Inside it is the same WireGuard.
> Client and server must agree byte for byte on every obfuscation
> parameter: these are not negotiated, they are configured.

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
metadata. A classifier that knows them flags the flow from one packet,
without state. So AWG breaks each trait separately: junk and padding break
the sizes, magic headers break the type, AWG3 breaks the rhythm and the
remaining low-entropy fields.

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
(§5). `s3` does not affect the MTU: cookie reply is a rare service message.

## 2.3 Magic headers H1–H4

The message type, a 4-byte word, is replaced by a value from the config:
`h1` instead of `1`, `h2` instead of `2`, and so on. The receiver compares
the first word after the padding with its own `h1`–`h4` and learns the
type that way. In AWG 2.0 each value can be a range `"min-max"`: a
random number from it is chosen for each message, and the receiver checks
that the value falls in the interval. The four intervals must not overlap,
otherwise the type cannot be recovered. The core rejects such a config at
load time.

## 2.4 AWG parameters depend on each other

Padding and header are read from the same buffer: `s1` shifts the position
of the magic word in the packet. This gives a class of edge cases
caught in the fork. With small `s1`–`s4` (0–3 bytes) the magic word lands
on positions that other paths use for service bytes, and is easily
overwritten ([magic word and reserved bytes](../SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)).
`s4` shifted the packet right in a buffer allocated without room for
padding, and the first data packet crashed the process
([padding overrun in the AWG transport](../SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)).

> ⚠️ Obfuscation is symmetric: any parameter mismatch with the server gives
> the same symptom, "the node does not come up", with no diagnostics. A
> special case is an `s4` mismatch. The handshake succeeds because `s1` and
> `s2` matched, but data does not flow in either direction: the receiver
> cuts transport packets by its own `s4`. It looks like a routing problem,
> not an obfuscation problem.

---

# 3. AWG 2.0 adds decoys and ranges

## 3.1 CPS: I1–I5 and the mini-language

Controlled Packet Sequence: up to five packets that the initiator sends
before the handshake in a fixed order. Unlike junk, their content is not
random. It is described by a mini-language string:

| Tag | Produces |
|---|---|
| `<b 0xHEX>` | static bytes |
| `<c>` | counter |
| `<t>` | timestamp |
| `<r N>` | N random bytes |
| `<rc N>` / `<rd N>` | N random characters / digits |

This is how a snapshot of a real protocol goes into `i1`: a STUN Binding
Request, a QUIC Initial, a DNS query. The first meaningful packet of the
flow then looks like someone else's legitimate traffic. The strings are
case-sensitive, and tag order matters. Whichever side initiates the
handshake sends them from its own config; the receiver does not check
them, so the strings need not match.

## 3.2 Decoys go out first, before junk

From the graft code (`device/send.go`, `SendHandshakeInitiation`):

```
i1 → i2 → … → i5        decoys, in order, only those that are set
jc × [jmin..jmax]       junk datagrams
[s1 junk][h1][initiation]
        ◄── [s2 junk][h2][response]
[s4 junk][h4][transport]  …  then every data packet
```

Decoys go before junk, not after: a decoy has to be the first packet the
classifier sees.

## 3.3 Masquerade sugar id / ip / ib

Writing a QUIC Initial by hand with `<b 0x…>` tags is impractical. Besides,
a snapshot of one packet is the same for every user, so it becomes a
signature of its own. So the fork, following WireSock Secure Connect,
accepts a declaration of three keys:

- `ip` is the decoy protocol: `quic`, `dns`, `stun`, `sip`;
- `id` is the domain;
- `ib` is the client profile: `chrome`, `chrome-full`, `firefox`, `curl`.

From these the fork builds `i1` itself, and for `quic` afresh on every
handshake, with a new DCID and layout
([masquerade profiles](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)).

The `quic` profile is a QUIC Initial carrying a whole ClientHello with the
chosen browser's fingerprint. The frames inside are laid out the way that
browser's stack does it:

- `chrome` is Chrome 155 without the post-quantum key share: one 1250-byte
  packet, the ClientHello cut into 2–11 CRYPTO frames with PINGs and PADDING
  scattered between them, as Chrome's `QuicChaosProtector` does;
- `chrome-full` is the same Chrome 155 with X25519MLKEM768: a ~1.9 KB
  ClientHello in one Initial above the MTU, which the IP layer splits into
  two fragments;
- `firefox` and `curl` send one CRYPTO frame plus PADDING.

Frame order does not matter; this was field-tested. What matters is that the
whole ClientHello travels in one QUIC packet. Spread over several Initials,
as a real Chrome with ML-KEM does, it is dropped on the way to WARP. The
`quic` profile is the only one proven against live DPI on a device.

> ⚠️ `id` goes on the wire: as SNI in QUIC, as QNAME in DNS, as host in
> SIP. The domain must be plausible and reachable on that network, not a VPN
> beacon. `id`/`ip`/`ib` are mutually exclusive with an explicit `i1`: a
> config with both is rejected.

## 3.4 Only the quic profile passed live DPI

All four profiles are valid packets of their protocols. On a device in a
live network only `quic` passed; `dns`, `stun` and `sip` hit a timeout.
The cause is not packet quality but a destination anomaly. The
classifier expects DNS, STUN and SIP at their usual addresses, and a query
to a datacenter IP on a non-standard port is suspicious in itself. QUIC to
any address and port is normal, because that is how HTTP/3 behaves.

So the parameter reference recommends, for Cloudflare WARP, `ip=quic`,
`id=<popular domain>`, `ib=chrome`. The other profiles remain for
middleboxes that check only that the shape is correct.

---

# 4. AWG 3.x encrypts the header and randomises timings

AWG2 breaks sizes and types, but the packet header stays low-entropy:
after the padding there is a magic word from a narrow range, a receiver
index, and a counter that grows monotonically. A stateful classifier can
notice this. AWG 3.0 and 3.1 (amneziawg-go v3.0 and v3.1, summer 2026)
close the remainder
([AWG3 header protection and timings](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md)).

## 4.1 Header protection

`header_protection_key` is a 32-byte ChaCha20 key that encrypts the header
of every packet: type, receiver index, counter. The cipher nonce is taken
from the first 12 bytes of the padding of the same message. So each of
`s1`–`s4` must be at least 12, and a config with a key and short padding is
rejected. On the wire only random bytes remain, all the way to the AEAD.

## 4.2 Content padding and random trailers

- `content_padding_addition` adds zeros inside the AEAD of each data
  packet instead of aligning to 16. The addition is encrypted and cannot be
  told apart from data from the outside. Packet size stops correlating with
  payload size.
- `random_trailers` is a random tail of random length after handshake
  messages and, by the same rule, inside data packets.

Both additions are limited by the "UDP window": the largest datagram the
path has already carried. They do not change the MTU budget (§5), and
`mtu` is still kept at the server's value.

## 4.3 Timings and cookies

The five WireGuard timings (`rekey_after_time` 120, `rekey_timeout` 5,
`reject_after_time` 180, `keepalive_timeout` 10, `max_handshake_attempts`
18) and the peer's `persistent_keepalive_interval` are set as ranges and
re-drawn each time the timer is armed. The rhythm stops being a constant.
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

MTU is the most common source of AWG failures, and this failure does not
look like an obfuscation failure.

`s4` adds junk before every transport packet. A data
packet on the wire = IP/UDP (28) + WireGuard (32) + `s4` + payload. If the
payload is sized by the usual WireGuard MTU, the packet becomes longer
than the path. The OS rejects the datagram, and the log shows:

```
peer(…) - received handshake response
peer(…) - failed to send data packets: write udp4 …: sendmsg: message too long
```

The handshake succeeds: its size does not depend on `mtu`. Data does not
flow, and from the outside it looks like "VPN connected, websites do not
open".

The MTU budget against a 1500-byte path:

```
mtu ≤ 1500 − 28 (IP/UDP) − 32 (WireGuard) − s4
```

With `s4 = 60` this is 1380. Amnezia recommends 1280 for the client:
headroom for PPPoE, mobile networks and nested tunnels.

The core does four things by itself:

- If `mtu` is not set and `s4` is, the default is 1280 instead of the usual
  WireGuard 1408.
- If `mtu` is set explicitly and does not fit the budget, the core logs a
  warning at startup. The check uses a conservative 1492 (PPPoE), so it
  can fire a few bytes below the Ethernet ceiling. The tunnel comes up
  anyway: the warning is advisory.
- The outer socket does not force DF ([UDP fragmentation in nested tunnels](../SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)):
  an oversized datagram is IP-fragmented, not dropped. Nested tunnels rely
  on this: AWG via `detour` over another WG or MASQUE, where the outer
  datagram is routinely oversized. An explicit `"udp_fragment": false`
  forces DF, as vanilla sing-box does. A correct `mtu` is still preferable:
  fragmentation is a safety net.
- On a [`chain`](../SPECS/FEATURES/015-CHAIN/FEATURE.md) position the MTU of
  a tunnel is lowered automatically, as under any `detour`.

`jmax` is also kept below the path MTU: a junk packet longer than the MTU
gets fragmented, and narrow paths then drop the fragments.

> 🔀 Vanilla sing-box has none of this, because it has no `s4`: the
> WireGuard endpoint MTU there defaults to 1408 and is not checked, and DF
> is forced on the outer socket. Even if vanilla accepted an AWG config
> moved over mechanically, it would hit `message too long` on the first data
> packet.

> 🧭 **TL;DR:** `s4` noise eats into the MTU on every data packet. The
> handshake passes, data does not. By default the core sets `mtu` to 1280,
> warns when it is exceeded, and allows IP fragmentation for nested tunnels.

---

# 6. How the fork does it

## 6.1 Obfuscation lives in the submodule; sing-box passes parameters through

Obfuscation lives not in sing-box but in a fork of `wireguard-go`
([Leadaxe/wireguard-go-awg2-lx](https://github.com/Leadaxe/wireguard-go-awg2-lx),
submodule `submodules/wireguard-go`, `replace` in `go.mod`). It is a
three-way graft: the `amneziawg-go` obfuscation is ported on top of
`sagernet/wireguard-go`, which sing-box is built on. All the obfuscation
lives in `device/`: new files (magic header generator, CPS chains,
junk, codecs) and changes to existing ones (AWG state in `device.go`, obfuscation
insertion in `send.go`, stripping in `receive.go`, UAPI). In `conn/` the fork
only changes how the UDP socket is opened and bound; `tun/` is taken from
upstream unchanged.

sing-box only passes the parameters through: fields at the endpoint
root (`option/wireguard_awg.go`) are read, validated and sent to the device
over UAPI, like regular WireGuard keys. The `transport/wireguard` ↔ device
contract does not change. A config without a single AWG field is a regular
WireGuard endpoint, byte for byte as in upstream. AWG is built with the
`with_awg` build tag. Without it, an AWG field gives an explicit load error,
not a silent fallback to plain WireGuard: such a fallback would cancel the
obfuscation.

The fork submodule is part of the fork's delta. When the reference implementation
moves, our patches are retired by bumping the submodule version, not by
merging the core
([upstream sync](../SPECS/FEATURES/005-UPSTREAM_SYNC/FEATURE.md)).
The current port is amneziawg-go v3.1 (`b5928ef`, 2026-08-28),
byte-compatible in nonce layout, classification order and padding rules.

The graft invariant is `MessageEncapsulatingTransportSize = 8`: the
headroom before each datagram, as in upstream. Without this headroom
Tailscale, which runs on the same fork, does not come up
([send headroom on the Tailscale direct path](../SPECS/TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md)).

## 6.2 The fork validates parameter combinations at load time

The main class of AWG defects is a parameter that passes parsing but breaks
the runtime at a boundary: zero, maximum, an inverted range, padding
overlapping the header. The reference implementation validates such things
one field at a time. The fork validates combinations, and does so at load
time, not in a background goroutine:

- `jmin > jmax` is a config error, not a generator panic on the first
  handshake ([junk parameter validation](../SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md));
- CPS lengths are bounded: without bounds a negative length goes out of
  slice range and a huge one causes OOM ([padding overrun in the AWG transport](../SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md));
- an `h` range spanning the full `uint32` width: generator overflow and
  panic;
- overlapping `h1`–`h4` ranges: `headers must not overlap`;
- `header_protection_key` with any `s1`–`s4` < 12: rejected with the field
  name, both at load and on a partial UAPI update when the key is already
  set and the padding is being narrowed;
- `id`/`ip`/`ib` together with `i1`, `id` without `ip`, `ib` with anything
  other than `quic`: rejected with a message. The `id` domain passes a
  strict LDH check: it goes into SIP text and into the DNS QNAME, and that
  is an injection boundary.

The verbatim error texts are in the
[parameter reference §2.9](protocols-transports.md#29-validation-errors-verbatim).

## 6.3 Receive looks for a live receiver index first

With `random_trailers` the receiver must use the type word to try, as a
handshake message, any datagram longer than `s1`+148 / `s2`+92 / `s3`+64.
With single `h1`–`h4` a false match happens with probability 2⁻³². With
wide AWG2 ranges it is width/2³² for every data packet. Such a packet then
fails the MAC and is lost. The reference implementation accepts this loss.

The fork classifies differently
([index-first receive classification](../SPECS/TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)):
a datagram whose transport type word is followed by one of our live
receiver indexes is treated as data before any handshake candidates.
Downlink does not lose packets this way. The wire format does not change,
so uplink depends on the server's receiver. Hence the advice: do not
combine `random_trailers` with wide `h1`–`h4` ranges.

## 6.4 The AWG3 wrapper covers every send path

A data packet enters the device by more than one path: a read from TUN,
injection from the core's router (`InputPackets`), a priority message,
keepalive. The reference implementation obfuscates the main path. In the
fork the AWG3 wrapper applies to all of them, including the first batch
after startup that was read before the config was applied. That batch is
re-laid out under the current padding instead of going out in the old
layout.

> 🔀 What the reference amneziawg-go client does not have: combination
> validation at load time (§6.2), classification by receiver index (§6.3),
> obfuscation on all send paths (§6.4), `id`/`ip`/`ib` sugar with a
> fragmented QUIC Initial (§3.3), MTU default and check (§5).
> Everything else is byte-for-byte parity: 16 AWG2 parameters and 9 AWG3
> keys.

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
| `[Interface] PrivateKey`, `Address` | `private_key`, `address` | [`private_key`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#private_key), [`address`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#address) |
| `[Interface] MTU` | `mtu` | [`mtu`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#mtu); budget: §5, [parameter reference §2.6](protocols-transports.md#26-mtu-budget) |
| `Jc`, `Jmin`, `Jmax` | `jc`, `jmin`, `jmax` | [§2.2 Junk](protocols-transports.md#22-junk--signature-fields), §2.1 |
| `S1`–`S4` | `s1`–`s4` | same, §2.2 |
| `H1 = N` | `"h1": N` (number) | [§2.3 Magic](protocols-transports.md#23-magic-headers-h1h4), §2.3 |
| `H1 = N-M` (AWG2 export) | `"h1": "N-M"` (string, verbatim) | same |
| `I1`–`I5` | `i1`–`i5` (verbatim, case-sensitive) | [§2.4 CPS](protocols-transports.md#24-cps-decoys-i1i5-and-the-tag-format), §3.1 |
| — | `id`, `ip`, `ib` | ours only: [§2.5 Sugar](protocols-transports.md#25-masquerade-sugar-id--ip--ib), §3.3; per-profile examples: [masquerade examples](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.md) |
| `HeaderProtectionKey` | `header_protection_key` | [§2.10 AWG3](protocols-transports.md#210-awg-3x-header-protection-padding-trailers-timings), §4.1 |
| `ContentPaddingAddition`, `RandomTrailers`, `DisableCookies` | `content_padding_addition`, `random_trailers`, `disable_cookies` | same, §4.2–§4.3 |
| `RekeyAfterTime` … `MaxHandshakeAttempts` | `rekey_after_time` … `max_handshake_attempts` | same, §4.3 |
| `AdvancedSecurity` | none | a server knob for parsing incoming traffic, not needed by the client |
| `[Peer] PublicKey`, `PresharedKey` | `peers[].public_key`, `pre_shared_key` | [`peers`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#peers) |
| `[Peer] Endpoint host:port` | `peers[].address` + `peers[].port` | [`peers.address`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#peersaddress) |
| `[Peer] AllowedIPs` | `peers[].allowed_ips` | [`peers.allowed_ips`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#peersallowed_ips) |
| `[Peer] PersistentKeepalive = N` or `N-M` | `peers[].persistent_keepalive_interval`: a number or `"N-M"` | [`persistent_keepalive_interval`](https://sing-box.sagernet.org/en/docs/configuration/endpoint/wireguard/#peerspersistent_keepalive_interval) |
| — | `udp_fragment` | §5 |

> ⚠️ If `awg.conf` omits `MTU` or sets the WireGuard default 1420, lower
> `mtu` when porting the config (§5). Everything else ports 1:1
> without renaming, except for case: `Jc` → `jc`, `H1` → `h1`.

> 📖 Normative description of the parameters:
> [AmneziaWG in the Amnezia documentation](https://docs.amnezia.org/documentation/amnezia-wg/).
> Reference code: [amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go)
> (the port in the fork matches [v3.1.20260828](https://github.com/amnezia-vpn/amneziawg-go/releases/tag/v3.1.20260828)).
> Notation of the `id`/`ip`/`ib` sugar: [WireSock Secure Connect](https://www.wiresock.net/).

---

# 8. Upstream declined to support AmneziaWG

SagerNet/sing-box has flatly declined to support AmneziaWG, as it did with
XHTTP ([xray-protocols-explained §4.8](xray-protocols-explained.md#48-upstream-refused-xhttp)).

- Request [SagerNet/sing-box#4045](https://github.com/SagerNet/sing-box/issues/4045)
  (AmneziaWG 2.0, 2026-04-14) was closed by the maintainer as `not planned`
  on 2026-04-30 with a single comment that pointed the author to Hiddify
  and Karing. There are no arguments on the merits.
- The WireGuard endpoint cannot be extended from outside: upstream
  `sagernet/wireguard-go` has no hook points for obfuscation, and sing-box
  pulls it in as a regular dependency. Hence the fork submodule and the
  `replace` in `go.mod`.

AWG is one of the two transport features the fork started with
([CONSTITUTION](../SPECS/CONSTITUTION.md)). There is nowhere to merge them
back, so the fork is permanent.

> 🔀 The fork deliberately does not implement the server half: the server
> is `amneziawg-go` or `amneziawg-linux-kernel-module` from Amnezia, and a
> client fork of sing-box does not compete with it. The server-side
> `AdvancedSecurity` is not needed for the same reason.

---

# 9. Popular misconceptions

- **«AWG encrypts more securely than WireGuard.»** No. The cryptography is
  the same down to the byte: Noise IK, Curve25519, ChaCha20-Poly1305. AWG
  changes only the packet shape on the wire. The AWG3 header cipher
  protects metadata from the classifier; the payload is no harder to break.
- **«Enabling `jc` is enough, the rest is optional.»** Junk and decoys are
  configuration, not negotiation: everything set on the server must be set
  on the client with the same values. Omit `s4` and the handshake passes,
  but data does not.
- **«The MTU is 1420, as in WireGuard.»** `s4` eats into it on every packet. With
  `s4 = 60` the ceiling is 1380, the recommendation is 1280 (§5).
- **«`h1`–`h4` hide everything that needs hiding.»** In AWG2 the header
  stays low-entropy: the receiver index and the counter are readable. Only
  `header_protection_key` in AWG3 hides them (§4.1).
- **«The client needs `AdvancedSecurity`.»** It is a server knob for
  parsing incoming connections. It has no effect on what the client sends.
- **«The `dns` or `stun` profile is safer than `quic`: its packet is more
  plausible.»** Packet quality does not decide; the destination anomaly does
  (§3.4). On a device only `quic` passed.
- **«Without `with_awg` the AWG fields are simply ignored.»** No: in such a
  build a config with an AWG field is rejected with an explicit error. A
  silent fallback to plain WireGuard would mean a tunnel without
  obfuscation posing as an obfuscated one.

---

# 10. Typical failures

| Symptom | Cause | Where to look |
|---|---|---|
| Handshake does not complete, nothing in the log | A parameter shared with the server did not match: `s1`–`s4`, `h1`–`h4`, `header_protection_key` | compare with the server export byte for byte, §4.4 |
| `received handshake response`, then `message too long` | `mtu` above the budget with `s4` set | §5: `mtu ≤ 1500 − 60 − s4`, better 1280 |
| Handshake completes, data does not flow, no errors | `s4` does not match the server; or the upper tunnel's `allowed_ips` does not cover the addresses | §2.4; `allowed_ips: ["0.0.0.0/0", "::/0"]` |
| `headers must not overlap` at load | `h1`–`h4` ranges overlap, or not all four are set | §2.3 |
| `… is too short for header_protection_key` | One of `s1`–`s4` is below 12 | §4.1 |
| `AmneziaWG (awg) support is not included in this build` | Build without `with_awg` | §6.1 |
| Works directly, fails via `detour` | Oversized outer datagram; check whether `udp_fragment: false` is set | §5 |
| Downlink loses packets with `random_trailers` | Wide `h1`–`h4` ranges on a reference-implementation server | §6.3: narrow the ranges |
| `id/ip/ib masquerade conflicts with an explicit i1` | Both the sugar and `i1` are set | §3.3: keep one |

---

# 11. Glossary

| Term | Meaning |
|---|---|
| **Middlebox** | Any equipment between client and server that inspects traffic or interferes with it |
| **Classifier (DPI)** | Equipment that flags a flow by packet shape, without keys |
| **WireGuard signature** | Type in the first byte, sizes 148/92/64, multiples of 16, handshake rhythm |
| **Junk** | Random datagrams before the handshake (`jc`, `jmin`, `jmax`) |
| **Padding S1–S4** | Random bytes before a message; `s4` goes before every data packet |
| **Magic header** | Substituted message type word, single or as a range |
| **CPS** | Controlled Packet Sequence: decoys `i1`–`i5` written in the tag mini-language |
| **Decoy** | A packet shaped like another protocol, sent first |
| **Masquerade sugar** | `id`/`ip`/`ib`: a decoy declaration instead of an `i1` string |
| **Header protection** | ChaCha20 cipher on the header of every packet, nonce from the padding (AWG3) |
| **UDP window** | The largest datagram the path has already carried; limits content padding and trailers |
| **Server parameter** | Must match on both ends, otherwise there is no handshake |
| **MTU budget** | `1500 − 28 − 32 − s4`; recommendation 1280 |
| **Graft** | The amneziawg-go obfuscation ported on top of sagernet/wireguard-go in a fork submodule |
| **UAPI** | The text configuration interface of a WireGuard device, through which sing-box passes parameters |
| **Receiver index** | Session identifier in a data packet; the fork classifies received packets by it |

---

## See also

- **[protocols-transports.md §2](protocols-transports.md#2-amneziawg-203x-awg2-awg3)**:
  every field, default, error; §2.6 MTU budget, §2.9 errors verbatim,
  §2.10 AWG3.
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
