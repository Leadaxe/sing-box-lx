# Xray-family protocols: how they work and how sing-box-lx supports them

> 🌐 Русская версия: **[xray-protocols-explained.ru.md](xray-protocols-explained.ru.md)**.

> 🧭 The fork's documentation has three levels, by the reader's question:
> [lx-config](lx-config.md) — what the fork has and how to enable it;
> [protocols-transports](protocols-transports.md) — every field, type, default, error text;
> [xray-protocols-explained](xray-protocols-explained.md) and [amneziawg-explained](amneziawg-explained.md) —
> how it works, why, how the fork does it and how it differs from vanilla.

REALITY, Vision, XHTTP and VLESS `encryption` were invented and are
developed by the Xray project. They are proxy protocols (not VPN): they carry
connections, not IP packets. The servers in subscriptions usually run Xray.
Vanilla sing-box supports this set incompletely: it has no XHTTP and no VLESS
`encryption`, and its REALITY does not connect to every server. `sing-box-lx`
closes this gap on the client side.

For each protocol the document answers three questions:

- **How it works**: why it exists, what it does to the bytes on the wire, and
  why it does it that way.
- **How the fork supports it**: where the code lives and which decisions were
  made.
- **How this differs from vanilla sing-box**: the summary table is in
  [§7](#7-differences-from-vanilla-sing-box). The same section explains why
  the base engine is sing-box and not Xray itself
  ([§7.1](#71-sing-box-is-a-platform-xray-is-a-protocol-core)).

Fields, defaults and error texts are not listed here. They are in
[lx-config.md](lx-config.md) (overview by feature) and
[protocols-transports.md](protocols-transports.md) (parameter
reference). The current state of each area is in the feature specs:
[REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md),
[XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.md),
[VLESS encryption](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md).

Audience: a core or client developer who opens
`common/tls/reality_client.go`, `transport/v2rayxhttp/` or
`protocol/vless/encryption/` for the first time and wants to understand what
they are reading. TLS knowledge at the level of "there is a ClientHello, there
is a certificate" is assumed.

Callouts in the text are marked by type:

- ⚠️ pitfall: something that fails silently and does not explain itself;
- 🔀 differs from vanilla sing-box;
- 🧭 TL;DR: the section's conclusion in a few sentences;
- 📖 normative source.

## Contents

- [A proxy carries connections, a VPN carries IP packets](#a-proxy-carries-connections-a-vpn-carries-ip-packets)
- [0. Each layer guards against its own middlebox](#0-each-layer-guards-against-its-own-middlebox)
- [1. Foundation: TLS, ClientHello and the fingerprint](#1-foundation-tls-clienthello-and-the-fingerprint)
  - [1.1 The ClientHello travels in plaintext](#11-the-clienthello-travels-in-plaintext)
  - [1.2 uTLS builds the ClientHello from a browser preset](#12-utls-builds-the-clienthello-from-a-browser-preset)
  - [1.3 Browsers send a hybrid key share](#13-browsers-send-a-hybrid-key-share)
  - [1.4 Fragmentation cuts the SNI into chunks](#14-fragmentation-cuts-the-sni-into-chunks)
  - [1.5 Example: Xray and sing-box-lx](#15-example-xray-and-sing-box-lx)
- [2. REALITY](#2-reality)
  - [2.1 A certificate on the server gives a middlebox three clues](#21-a-certificate-on-the-server-gives-a-middlebox-three-clues)
  - [2.2 REALITY passes itself off as someone else's site](#22-reality-passes-itself-off-as-someone-elses-site)
  - [2.3 The server recognises its own clients by the session id](#23-the-server-recognises-its-own-clients-by-the-session-id)
  - [2.4 The server silently forwards a rejected handshake to dest](#24-the-server-silently-forwards-a-rejected-handshake-to-dest)
  - [2.5 The client recognises its server by the HMAC in the certificate](#25-the-client-recognises-its-server-by-the-hmac-in-the-certificate)
  - [2.6 The Xray server accepts a ClientHello by five rules](#26-the-xray-server-accepts-a-clienthello-by-five-rules)
  - [2.7 Typical failures](#27-typical-failures)
  - [2.8 Example: Xray and sing-box-lx](#28-example-xray-and-sing-box-lx)
  - [2.9 The fork differs from vanilla REALITY in the client version and two settings](#29-the-fork-differs-from-vanilla-reality-in-the-client-version-and-two-settings)
- [3. Vision](#3-vision)
  - [3.1 TLS inside TLS is recognisable by the shape of its records](#31-tls-inside-tls-is-recognisable-by-the-shape-of-its-records)
  - [3.2 Vision pads the handshake and drops the second encryption layer](#32-vision-pads-the-handshake-and-drops-the-second-encryption-layer)
  - [3.3 Vision works over bare TCP or VLESS encryption](#33-vision-works-over-bare-tcp-or-vless-encryption)
  - [3.4 Example: Xray and sing-box-lx](#34-example-xray-and-sing-box-lx)
- [4. XHTTP](#4-xhttp)
  - [4.1 XHTTP looks like ordinary GET and POST requests](#41-xhttp-looks-like-ordinary-get-and-post-requests)
  - [4.2 Uplink and downlink travel in different HTTP requests](#42-uplink-and-downlink-travel-in-different-http-requests)
  - [4.3 The HTTP version is derived, not set](#43-the-http-version-is-derived-not-set)
  - [4.4 Session, sequence numbers, padding](#44-session-sequence-numbers-padding)
  - [4.5 xmux keeps a connection pool the way a browser does](#45-xmux-keeps-a-connection-pool-the-way-a-browser-does)
  - [4.6 A mismatch with the server shows up as silence, not as an error](#46-a-mismatch-with-the-server-shows-up-as-silence-not-as-an-error)
  - [4.7 Example: Xray and sing-box-lx](#47-example-xray-and-sing-box-lx)
  - [4.8 Upstream refused XHTTP](#48-upstream-refused-xhttp)
- [5. VLESS encryption: the post-quantum layer](#5-vless-encryption-the-post-quantum-layer)
  - [5.1 The threat: record now, decrypt later](#51-the-threat-record-now-decrypt-later)
  - [5.2 ML-KEM is used only in a hybrid with X25519](#52-ml-kem-is-used-only-in-a-hybrid-with-x25519)
  - [5.3 The layer sits between VLESS and the transport](#53-the-layer-sits-between-vless-and-the-transport)
  - [5.4 Handshake: two keys, one secret](#54-handshake-two-keys-one-secret)
  - [5.5 A 0-RTT ticket replaces the PFS exchange on reconnect](#55-a-0-rtt-ticket-replaces-the-pfs-exchange-on-reconnect)
  - [5.6 The string sets the wire appearance and padding](#56-the-string-sets-the-wire-appearance-and-padding)
  - [5.7 Four misconceptions about the `encryption` layer](#57-four-misconceptions-about-the-encryption-layer)
  - [5.8 Example: Xray and sing-box-lx](#58-example-xray-and-sing-box-lx)
- [6. How the layers stack](#6-how-the-layers-stack)
- [7. Differences from vanilla sing-box](#7-differences-from-vanilla-sing-box)
  - [7.1 sing-box is a platform, Xray is a protocol core](#71-sing-box-is-a-platform-xray-is-a-protocol-core)
  - [7.2 The fork delta is isolated by files and build tags](#72-the-fork-delta-is-isolated-by-files-and-build-tags)
  - [7.3 Summary by protocol](#73-summary-by-protocol)
- [8. Glossary](#8-glossary)
- [See also](#see-also)

## A proxy carries connections, a VPN carries IP packets

A VPN carries IP packets, a proxy carries connections. REALITY, Vision, XHTTP
and VLESS are proxy protocols, and this text calls them that, although app
names usually say VPN.

| | VPN | Proxy |
|---|---|---|
| Level | IP packets | connections |
| On the device | a network interface (`tun0`) with an address, routes and MTU | no interface of its own |
| Inside the tunnel | packets as they are, any protocol, ICMP included | a "connect me to `host:port`" command and a byte stream |
| Who assembles TCP from packets | the OS on both ends | the sing-box core on the client, with its own stack |
| Examples | WireGuard, AmneziaWG, OpenVPN, IPsec, MASQUE CONNECT-IP | VLESS, VMess, Trojan, Shadowsocks, SOCKS5, HTTP CONNECT |
| Typical failures | MTU, routes, fragmentation | SNI, fingerprint, HTTP request shape |

In the app both look the same, because `tun0` comes up either way: otherwise
Android would not hand over the traffic. After that the paths diverge. For a
WireGuard node the packets from `tun0` go into the tunnel as they are. For a
VLESS node the core terminates TCP and UDP on the interface itself (the sing-tun stack or
the system stack), turns every flow into a "connect to this address" command
and sends it through the proxy. In that case the core does the OS's job of
assembling connections from packets.

What follows from this:

- **A proxy is easier to disguise.** The connection rides on ordinary TLS,
  HTTP or WebSocket and passes through a CDN. An IP tunnel inside HTTP exists
  too (MASQUE), but it is rare.
- **A VPN is more transparent.** Everything IP can do works, ICMP and
  non-standard protocols included. Through a proxy, `ping` to a remote host
  does not pass. UDP works only because VLESS can pack it separately
  (`packet_encoding`).
- **A proxy costs more CPU**: the core terminates TCP in user space. This is
  why Vision and splice ([§3](#3-vision)) matter for a proxy.
- **The failures differ.** For a VPN it is MTU and routes
  ([amneziawg-explained §5](amneziawg-explained.md#5-s4-eats-into-the-mtu-on-every-data-packet)),
  for a proxy it is SNI, fingerprints and request shapes
  ([§1](#1-foundation-tls-clienthello-and-the-fingerprint), [§4](#4-xhttp)).

---

# 0. Each layer guards against its own middlebox

A single outgoing VLESS connection in the core passes through a stack of
layers. From top to bottom, from application data to the network:

```
application data (most often someone else's TLS to the target site)
        │
        ▼
VLESS ─── flow: xtls-rprx-vision        (§3)  removes double encryption
   └── encryption: mlkem768x25519plus   (§5)  post-quantum payload encryption
        │
        ▼
transport ── tcp (no block) / ws / grpc / httpupgrade / xhttp    (§4)
        │
        ▼
tls ── std / utls (fingerprint) / reality                         (§1, §2)
        │
        ▼
TCP or QUIC → network
```

Each layer answers its own middlebox. There are three middleboxes:

| Middlebox and what it does | Where and when | Which layer answers |
|---|---|---|
| **Passive classifier** (DPI) looks at the shape of the traffic: packet lengths, timing, SNI, the cipher set in the ClientHello, characteristic sequences | Network equipment on the path, in real time | uTLS fingerprint ([§1](#1-foundation-tls-clienthello-and-the-fingerprint)), Vision ([§3](#3-vision)), XHTTP ([§4](#4-xhttp)), padding everywhere |
| **Active server probing** connects to the server itself and looks at what it answers | Against a list of addresses flagged by the classifier | REALITY ([§2](#2-reality)) |
| **Traffic recording for future decryption** by a quantum computer | Any node on the path that stores traffic | VLESS `encryption` ([§5](#5-vless-encryption-the-post-quantum-layer)), hybrid key share in TLS ([§1.3](#13-browsers-send-a-hybrid-key-share)) |

> 🧭 **TL;DR:** REALITY and VLESS `encryption` do not replace each
> other. REALITY makes sure the server accepts the connection at all and that
> a prober finds nothing. `encryption` makes sure recorded traffic cannot be
> opened later. The only thing they share is the mathematical primitive
> ML-KEM-768 + X25519.

---

# 1. Foundation: TLS, ClientHello and the fingerprint

## 1.1 The ClientHello travels in plaintext

TLS 1.3 starts encrypting only after the hello exchange. The client's first
message, the ClientHello, travels in plaintext and carries:

- **SNI**: the name of the server the client wants to connect to;
- the **cipher list** and **extensions** in a specific order;
- **supported_groups**: which curves the client supports for key exchange;
- **key_share**: public halves for one or more of these groups, so that the
  server can answer at once;
- **session id**: 32 bytes that carry no meaning in TLS 1.3 and are filled
  randomly for compatibility with TLS 1.2;
- **random**: 32 random bytes.

Each library has its own set and order of these fields. DPI uses them to
tell Chrome from Firefox, and a Go program from any browser.

## 1.2 uTLS builds the ClientHello from a browser preset

The standard Go `crypto/tls` sends a ClientHello that does not resemble any
browser. The uTLS library builds the ClientHello from a preset: `chrome`,
`firefox`, `safari`, `edge`, `ios` and so on. The `tls.utls.fingerprint` key
selects the preset.

> ⚠️ The core does not substitute the fingerprint: what `fingerprint` says is
> what goes out (rule of the
> [REALITY feature](../SPECS/FEATURES/017-REALITY/FEATURE.md)). A REALITY node
> with a preset without the hybrid key share does not connect to a server on
> Xray ≥ v26.9.8. Choose `chrome`, `firefox` or `safari` ([§1.3](#13-browsers-send-a-hybrid-key-share), [§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules)).

The `chrome` preset is Chrome 133, `firefox` is Firefox 148, `safari` is
Safari 26.3. Our uTLS is the fork submodule `Leadaxe/utls-lx` on top of
`metacubex/utls`. The fork adds the `chrome_155` preset (Chrome 155), which is
enabled only by its explicit name, and frees the handshake memory once the
connection is established.

## 1.3 Browsers send a hybrid key share

Since 2024 browsers send two entries in `key_share`: the classical X25519 and
the hybrid X25519MLKEM768. The hybrid one appends 1184 bytes of an ML-KEM-768
public key to the 32 bytes of X25519 (ML-KEM is covered in [§5.2](#52-ml-kem-is-used-only-in-a-hybrid-with-x25519)).
The goal is post-quantum protection of the key exchange of TLS itself.

For resistance to middleboxes this has two consequences.

1. **A fingerprint without the hybrid does not look like a browser.** The
   presets `edge`, `ios`, `android`, `360`, `qq` carry only X25519. Modern
   browsers do not send such ClientHellos. The hybrid is present in
   `chrome`, `chrome_155`, `firefox`, `safari`, and also in `random` and
   `randomized`.
2. **A ClientHello with the hybrid is three times larger**: 1720 bytes for
   `chrome` instead of 594. It does not fit into one TCP segment and goes out as two.
   There are networks that lose the second segment, and the handshake then
   does not complete.

For REALITY the node key `tls.reality.key_share` selects the form of the
ClientHello
([the `key_share` option](../SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089)):

- an empty value (default) keeps what the fingerprint carries;
- `classical` strips the hybrid, and the ClientHello is single-segment again.
  It suits only servers on Xray before v26.9.8;
- `hybrid` makes the hybrid mandatory: on a preset that lacks it the handshake
  ends with the error `carries no X25519MLKEM768 key share`.

> 🔀 Vanilla sing-box has no `key_share` key: the ClientHello is always what
> the preset carries.

## 1.4 Fragmentation cuts the SNI into chunks

The goal of fragmentation is to keep the classifier from seeing the SNI in
one piece. Equipment that matches plaintext against a pattern usually looks
at each packet separately and does not reassemble the TCP stream. If the
server name is split across packets, the pattern does not match.

In Xray fragmentation is configured by hand: through `settings.fragment` of
the `freedom` outbound or through a `finalmask.tcp` element. The user sets
which packets to split (`packets: "tlshello"` or a range of packet numbers),
the chunk length (`length: "100-200"`), the pause between chunks (`interval` /
`delay: "10-20"` ms) and, if needed, the limit on the number of chunks,
`maxSplit`. Lengths and pauses are picked randomly from the range, without
regard to the content, so with an unlucky range the whole name goes into one
chunk. Tuning for a specific network is trial and error.

sing-box cuts by content. The upstream package `common/tlsfragment` parses the
first packet as a ClientHello and finds the SNI in it. The packet is cut in
two at a random position inside the first label of the server name (for
`www.example.com` that is `www`), so neither chunk contains the whole
name. A label of one letter is passed over: `a.example.com` is cut inside
`example`. There are no manual lengths: the structure of the ClientHello defines the
boundary.

The `tls.fragment` key selects one of three methods:

- **`"segment"`**: the chunks go out as separate TCP segments with
  Nagle's algorithm disabled. After the first segment the core waits for the
  ACK from the server by reading the socket state (`TCP_INFO` on Linux,
  equivalents on Apple and Windows), and only then sends the second one. This
  way the chunks are not merged either in the OS kernel or on the path, and
  the network itself sets the length of the pause. If the ACK arrives within
  20 ms, the target is considered local or a transparent proxy, and the core
  adds the `fragment_fallback_delay` pause (500 ms by default). The same pause
  applies where the socket state cannot be read. The cost is one round
  trip.
- **`"disorder"`**: the segments arrive out of order. One byte at the start of
  the ClientHello goes out with a TTL of 1 and dies on the first hop, the rest
  goes out as usual, and the OS then retransmits the missing byte. The method
  works against a classifier that does not reorder TCP segments. The node needs
  its own TCP socket: under a `detour` the connection fails with `TLS disorder
  requires a direct TCP connection`.
- **`"record"`**: the same cut point as in `segment`, but each chunk gets its own
  TLS record header, and both records go out in a single socket write. There
  are no pauses and no delay. The method works against a classifier that parses
  TLS records one at a time and expects the SNI in the first one. It does not
  work against one that reassembles the stream. Start with this method.

The earlier form still loads with a deprecation warning in the log:
`fragment: true` means `"segment"`, `record_fragment: true` means `"record"`.
Setting both is a load error.

Every method splits only the ClientHello: the first one and, if the server asked
for a repeat, the second. Traffic after the handshake does not change.

> 🔀 In the fork the ACK wait is limited to 10 seconds per connection and ends
> when the connection is closed. In vanilla sing-box, on a network that
> accepted the connection and then stopped answering, it does not end until
> the core stops
> ([`tls.fragment` and a server that does not acknowledge](../SPECS/TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md)).

### Under `detour`, a relay can reroute the connection by SNI

A separate case: a node that dials through a `detour`, a `chain` position, or a
router with a proxy in the local network. The node in between can read the
name out of the ClientHello and send the connection to that name instead of
the node's destination. This is what an Xray inbound with
`sniffing.destOverride` and without `routeOnly` does. While the SNI is the
server's own name, the rerouting leads to the same place. When the SNI is a
disguise (REALITY with someone else's site, WARP with a cover name), the
connection lands on someone else's host. The handshake hangs and after 12–17
seconds dies as `tls handshake: EOF`, or a foreign key arrives. From the
outside the node looks dead.

Xray's TLS sniffer parses only the first TLS record. A ClientHello split into
several records is "not a ClientHello" to it on the first try, and the
connection keeps its original destination. Measured through a relay with
sniffing ([test plan](../SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/TEST_PLAN.md)):

| Mode | Result |
|---|---|
| no split | failure after 12 s |
| `segment` | 0.6 s |
| `record` | 0.1 s |

> 🔀 **In vanilla sing-box** `fragment` is a manual node key. In the fork
> one block turns on protection for nodes behind relays.

In `sing-box-lx` the protection is configured by the root `lx.sniff_guard`
block ([feature `sniff_guard`](../SPECS/FEATURES/019-SNIFF_GUARD/FEATURE.md)). The
overview is in
[lx-config §9](lx-config.md#9-clienthello-under-detour--no-default)
and [lx-block.md](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni). The
minimal block:

```json
"lx": { "sniff_guard": { "tls": { "method": "record_fragment" } } }
```

- **Without the block the core behaves as upstream.** The ClientHello is
  split only where the node sets `fragment`. Under a
  `detour` without a kernel socket below,
  [`lx.detour.strip`](lx-block.md#lxdetourstrip--filters-for-a-node-without-a-kernel-socket)
  drops the node's `segment` and `disorder` by default; `record` stays.
- **The block learns per path.** A path through a relay other than `ssh` and
  `socks` starts with the split, the direct path without it. A node that
  failed without the split and then passed with it turns the split on for its
  path. The reverse pair turns it off.
- **The standard client, uTLS and REALITY are split the same way**
  ([REALITY fragmentation bypass](../SPECS/TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md)).
- **A node's explicit value wins.** A node's `fragment` works as
  upstream, and an explicit `"record_fragment": false` keeps the ClientHello whole. The block overrides
  them only with `"override": true`; how this meets `lx.detour.strip` is in
  [lx-block.md](lx-block.md#node-tls-keys-and-the-block).
- **The block touches only the handshake.** Traffic after it does not change,
  and the tunnel has no permanent overhead.
- **`h3`/QUIC** carries no TLS over TCP. It is guarded by the `quic` section
  of the same block: a one-byte decoy ahead of the first Initial.
- **Chains.** A node on a [`chain`](../SPECS/FEATURES/015-CHAIN/FEATURE.md)
  position dials through the hop below as its `detour`. [MASQUE](../SPECS/FEATURES/009-MASQUE_WARP/FEATURE.md)
  over `h2` through a detour takes the same path.

Whether fragmentation helps in a network that loses the large hybrid first
flight depends on that network. The second lever for such a network is
`key_share: classical` ([§1.3](#13-browsers-send-a-hybrid-key-share)).

## 1.5 Example: Xray and sing-box-lx

Plain VLESS + TLS over bare TCP, without REALITY: a browser fingerprint, ALPN
and ClientHello fragmentation. In Xray fragmentation exists in two forms, and
in our core both reduce to one `tls` block.

Xray, new form (`finalmask`):

```jsonc
{
  "protocol": "vless",
  "settings": {
    "vnext": [{
      "address": "example.com",
      "port": 443,
      "users": [{ "id": "00000000-0000-0000-0000-000000000000", "encryption": "none" }]
    }]
  },
  "streamSettings": {
    "network": "tcp",
    "security": "tls",
    "tlsSettings": {
      "serverName": "example.com",
      "fingerprint": "chrome",
      "alpn": ["h2", "http/1.1"],
      "allowInsecure": false
    },
    "finalmask": {
      "tcp": [{
        "type": "fragment",
        "settings": { "packets": "tlshello", "length": "20-40", "delay": "3-10", "maxSplit": "3-6" }
      }]
    }
  }
}
```

Xray, old form (a helper `freedom` with `fragment`, which the node goes
through via `sockopt.dialerProxy`):

```jsonc
[
  {
    "tag": "proxy",
    "protocol": "vless",
    "settings": { "vnext": [ /* as above */ ] },
    "streamSettings": {
      "network": "tcp",
      "security": "tls",
      "tlsSettings": { "serverName": "example.com", "fingerprint": "chrome" },
      "sockopt": { "dialerProxy": "fragment" }
    }
  },
  {
    "tag": "fragment",
    "protocol": "freedom",
    "settings": { "fragment": { "packets": "tlshello", "length": "100-200", "interval": "10-20" } }
  }
]
```

sing-box-lx, one outbound for both forms:

```jsonc
{
  "type": "vless",
  "tag": "tls-out",
  "server": "example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "example.com",
    "alpn": ["h2", "http/1.1"],
    "insecure": false,
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "fragment": "segment"
  }
}
```

Key mapping:

| Xray | sing-box-lx | Where described |
|---|---|---|
| `security: "tls"` + `tlsSettings` | `tls.enabled: true` | [TLS](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/), [`enabled`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#enabled) |
| `tlsSettings.serverName` | `tls.server_name` | [`server_name`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#server_name), [§1.1](#11-the-clienthello-travels-in-plaintext) |
| empty `serverName` | `tls.disable_sni: true` | [`disable_sni`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#disable_sni); an empty `server_name` in our core does not remove the SNI, it substitutes the address |
| `tlsSettings.fingerprint` | `tls.utls.enabled: true` + `tls.utls.fingerprint` | [`utls`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#utls), [§1.2](#12-utls-builds-the-clienthello-from-a-browser-preset); the hybrid key share is carried by `chrome`, `firefox`, `safari` ([§1.3](#13-browsers-send-a-hybrid-key-share)) |
| `tlsSettings.alpn` | `tls.alpn` | [`alpn`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#alpn); for XHTTP it decides the HTTP version ([§4.3](#43-the-http-version-is-derived-not-set)) |
| `tlsSettings.allowInsecure` | `tls.insecure` | [`insecure`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#insecure); in current Xray the value `true` is a load error, `pinnedPeerCertSha256` replaces it |
| `tlsSettings.pinnedPeerCertSha256` | `tls.certificate_sha256` | hex becomes base64, [below](#certificate-fingerprint-pinnedpeercertsha256) |
| `tlsSettings.minVersion`, `cipherSuites` | `tls.min_version`, `tls.cipher_suites` | [`min_version`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#min_version), [`cipher_suites`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#cipher_suites); in Xray `cipherSuites` is a colon-separated string, in our core an array |
| `tlsSettings.echConfigList` | `tls.ech.enabled: true` + `tls.ech.config` | [ECH Fields](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#ech-fields); incompatible with REALITY ([§6](#6-how-the-layers-stack)) |
| `finalmask.tcp[type=fragment]` with `packets: "tlshello"` | `tls.fragment: "record"` (TLS records), and with a non-zero pause `tls.fragment: "segment"` (TCP segments): Xray gives each chunk its own TLS record header and with a zero pause sends them together; our core takes one method | [`fragment`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment), [§1.4](#14-fragmentation-cuts-the-sni-into-chunks) |
| `freedom` + `settings.fragment` + `sockopt.dialerProxy` | the same `tls.fragment` on the node that goes out directly | [§1.4](#14-fragmentation-cuts-the-sni-into-chunks); the helper `freedom` does not become a separate outbound |
| `length`, `delay` / `interval`, `maxSplit` | none | the core finds boundaries by SNI and pauses by ACK ([§1.4](#14-fragmentation-cuts-the-sni-into-chunks)); the numbers do not carry over |
| n/a | `tls.fragment_fallback_delay` | [`fragment_fallback_delay`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment_fallback_delay): the wait time used when the core cannot compute it itself; 500 ms by default |
| n/a | `lx.sniff_guard`: protection against a relay that reroutes by SNI, learnt per path | [lx-block](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni), [§9](lx-config.md#9-clienthello-under-detour--no-default) |
| n/a | `tls.reality.key_share` | ours only, [§1.3](#13-browsers-send-a-hybrid-key-share); applies to REALITY, example in [§2.8](#28-example-xray-and-sing-box-lx) |
| n/a | `tls.reality.client_version` | ours only: the client version the server compares with its `minClientVer` / `maxClientVer`; unset = `26.3.27`, [lx-config §7](lx-config.md#7-reality-key_share--hybrid-or-classical-clienthello) |

### Certificate fingerprint: `pinnedPeerCertSha256`

Panels put this field into the config when the server has a self-signed certificate, most often for XHTTP and Hysteria2. In our core it is `tls.certificate_sha256`. If the SHA-256 of the server's certificate equals the value, the core accepts the server and does not check the name, the expiry or the certificate authority; `insecure` is not needed. If it does not, the connection does not open. The `naive` outbound checks the certificate inside Chromium's network stack and cannot apply a fingerprint: with `certificate_sha256` or `certificate_public_key_sha256` in it the config does not load.

The number is the same, the notation differs: hex in Xray, sometimes with colons, base64 in our core. To convert:

```bash
echo '9ecc87417e30d9fbc306b61ab75268cdedbb11e989b0176c6b4af5285bc9f8a4' | tr -d ':' | xxd -r -p | base64
# nsyHQX4w2fvDBrYat1Joze27EemJsBdsa0r1KFvJ+KQ=
```

Xray:

```jsonc
"tlsSettings": {
  "serverName": "example.com",
  "pinnedPeerCertSha256": "9ecc87417e30d9fbc306b61ab75268cdedbb11e989b0176c6b4af5285bc9f8a4"
}
```

sing-box-lx:

```jsonc
"tls": {
  "enabled": true,
  "server_name": "example.com",
  "certificate_sha256": "nsyHQX4w2fvDBrYat1Joze27EemJsBdsa0r1KFvJ+KQ="
}
```

- **Several fingerprints.** Xray separates them with commas; in our core it is an array of strings, and a match of any one is enough.
- **Hex left as it is.** 64 hex digits are valid base64 too, so the config loads, but the node does not connect: `unrecognized peer certificate: sha256 …`. The same error comes when the certificate on the server was replaced; the text holds its present fingerprint. With XHTTP over HTTP/3 the log has no such line, the connection just closes.
- **`server_name` exactly as in the subscription.** The core does not compare the name with the certificate, but the server may: an official Hysteria2 server by default drops a connection with a name its certificate does not have.
- **The fingerprint of a certificate authority is not supported.** Xray also takes the hash of a CA certificate from the server's chain, our core compares the server's own certificate only. For such a node take the fingerprint of the server certificate, or put the CA certificate into `tls.certificate`.
- **Not together with `certificate` and `certificate_path`:** such a config does not load.
- **Where the field does not work.** `naive` ignores it and checks the certificate the usual way. With REALITY it is ignored too: there the server is recognised by its REALITY key ([§2.5](#25-the-client-recognises-its-server-by-the-hmac-in-the-certificate)).

> 📖 Normative description of the Xray fields: [TLS in the Project X documentation](https://xtls.github.io/config/transport.html#tlsobject).

---

# 2. REALITY

## 2.1 A certificate on the server gives a middlebox three clues

Classic VLESS + TLS requires a domain and a certificate on the server itself.
This gives a middlebox three clues:

- the certificate shows a fresh domain issued for a cheap VPS;
- the SNI in the ClientHello is matched to the IP address, and the address
  goes onto a list;
- active probing: the middlebox connects by itself, gets the certificate and
  sees an empty placeholder site.

ECH would hide the SNI, but it needs a DNS record and server support. ECH does
not protect against active probing.

## 2.2 REALITY passes itself off as someone else's site

REALITY (RPRX, Xray 1.8, 2023) removes the certificate from the server. The
server pretends to be someone else's large site. In Xray these are `dest` and
`serverNames`, for example `www.microsoft.com`. Anyone who connects without
presenting the secret gets the TLS response of that site itself: the server
forwards the bytes both ways. A prober sees Microsoft's certificate and pages.

A genuine client presents the secret in a way that keeps the ClientHello,
seen from the outside, an ordinary browser ClientHello to that same site.

## 2.3 The server recognises its own clients by the session id

The secret travels in the **session id** field of the ClientHello. These are
32 bytes that are random in TLS 1.3 anyway. The client
(`common/tls/reality_client.go`) builds them like this:

```
bytes  0..2   REALITY client version (ours: 26.3.27 or client_version)
byte   3      reserved
bytes  4..7   unix time, seconds
bytes  8..15  short_id (8 bytes from the config)
bytes 16..31  AES-GCM tag
```

The first 16 bytes are encrypted with AES-GCM. The key is derived as follows:

1. The client takes the ephemeral X25519 pair that uTLS has already
   generated for the `key_share` of this ClientHello. There is no separate
   key: the same public key that goes into `key_share` is used by the server
   both for TLS and for checking the secret.
2. ECDH of this private key with the server's `tls.reality.public_key` gives
   a shared secret.
3. HKDF-SHA256 with salt `random[0..20]` and label `REALITY` turns it into
   `AuthKey`.
4. AES-GCM with key `AuthKey`, nonce `random[20..32]` and the whole raw
   ClientHello as associated data seals 16 bytes into 32.

The encrypted session id looks just as random from the outside. The server
knows its private key and takes the public one from `key_share`. It repeats
steps 2–4, decrypts the block and checks: the version is not below
`minClientVer`, the time is within the `maxTimeDiff` tolerance, the
`short_id` is in the list.

## 2.4 The server silently forwards a rejected handshake to dest

```
ClientHello ──► REALITY server
                   │
         session id decrypted, time and short_id match?
                   │
        ┌── yes ───┴──── no ────┐
        ▼                       ▼
  server finishes          server forwards everything
  TLS itself with a        to dest; the client talks
  temporary cert           to the cover site
  under AuthKey (§2.5)     and gets its
        │                  pages
        ▼                       │
  proxy connection              ▼
                        "reality verification failed"
```

> ⚠️ The server does not report why it rejected the client. A wrong clock, a
> wrong `short_id`, a version below the threshold and an unsuitable
> `key_share` all end the same way: with the error `reality verification
> failed` on the client. Look for the cause in the table in
> [§2.7](#27-typical-failures).

## 2.5 The client recognises its server by the HMAC in the certificate

A genuine server answers with a temporary certificate with an ed25519 public
key. In place of the signature there is `HMAC-SHA512(AuthKey, public key)`. An
ordinary TLS client would reject such a certificate, but it never gets here:
it does not know `AuthKey`.

Our client does two things in `VerifyPeerCertificate` (`realityVerifier`):

1. If the first certificate in the chain is ed25519 and its signature matches
   the HMAC, this is a genuine server, and the connection is marked
   `verified`.
2. Otherwise the chain is verified as usual, against the SNI. A valid chain
   means the client is talking to the cover site itself: the server rejected
   it, or someone sits between them. Proxy data does not go into such a
   connection, and the error surfaces as `reality verification failed`. With
   an invalid chain the handshake ends with an ordinary certificate error.

So that a rejected client does not stand out among browsers, the Xray client
then browses the cover site (spider). Our core, like vanilla sing-box, makes a
single GET of the main page with a cookie of random length. It has no
`spiderX` setting.

## 2.6 The Xray server accepts a ClientHello by five rules

The REALITY server treats a client as its own when all five conditions hold:

| Server rule | What the core sends |
|---|---|
| The ClientHello carries `X25519MLKEM768`, and it comes before `X25519` (Xray ≥ v26.9.8, commit `XTLS/REALITY@8cdf7bf`) | What the preset carries: in `chrome`, `firefox`, `safari` the hybrid comes first ([§1.3](#13-browsers-send-a-hybrid-key-share)) |
| The session id decrypts with `AuthKey` | `AuthKey` from the same key the server will choose: pure X25519 if it is in `key_share`, otherwise the X25519 part of the hybrid |
| The client version is between `minClientVer` and `maxClientVer` | `26.3.27` or the value of `tls.reality.client_version` |
| The client time is within `maxTimeDiff` | The device clock |
| The `short_id` is in the server's list | `tls.reality.short_id` |

A test covers the key order for the three presets: it fails in CI if the
library swaps the keys
([hybrid key share in REALITY](../SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083)).

The core does not switch between `classical` and `hybrid` by itself. A server
rejection cannot be told apart from a network loss without a second attempt,
and after a loss the network drops connections to the same address for about a
minute.

The core does not check the post-quantum signature of the certificate
(`mldsa65Seed` / `mldsa65Verify` in Xray). A node connects to a server with
such a signature by the ordinary check from
[§2.5](#25-the-client-recognises-its-server-by-the-hmac-in-the-certificate).
The core does not accept a config with the `mldsa65Verify` or `spiderX` fields.

## 2.7 Typical failures

| Symptom | Cause |
|---|---|
| `reality verification failed` on all nodes of one subscription | The server was updated to Xray ≥ v26.9.8, and the client sends a ClientHello without the hybrid: preset `edge`, `ios`, `android`, `360`, `qq` or `key_share: classical` |
| The same with the right key, `short_id` and fingerprint | The operator set `minClientVer` / `maxClientVer` that `26.3.27` does not fit. Set `tls.reality.client_version` to a version inside the server's bounds, for example `"0.0.1"` |
| The same on one node, the others work | Wrong `short_id` or `public_key`; the client clock has drifted beyond `maxTimeDiff` |
| The handshake hangs until timeout, no error | The network lost the second segment of the hybrid ClientHello. Fixed with `key_share: classical` (old server) or `fragment: "record"` / `detour` (new one) |
| Works on Wi-Fi, fails on a mobile network | The same segment loss; mobile networks cut it more often |

## 2.8 Example: Xray and sing-box-lx

A client VLESS + Vision + REALITY outbound over bare TCP. First, how it is
written for Xray; then the same node for our core.

Xray (`outbounds[]`):

```jsonc
{
  "protocol": "vless",
  "settings": {
    "vnext": [{
      "address": "203.0.113.10",
      "port": 443,
      "users": [{
        "id": "00000000-0000-0000-0000-000000000000",
        "flow": "xtls-rprx-vision",
        "encryption": "none"
      }]
    }]
  },
  "streamSettings": {
    "network": "tcp",
    "security": "reality",
    "realitySettings": {
      "serverName": "www.microsoft.com",
      "fingerprint": "chrome",
      "publicKey": "<reality-public-key-base64url>",
      "shortId": "0123abcd",
      "spiderX": "/"
    }
  }
}
```

sing-box-lx (`outbounds[]`):

```jsonc
{
  "type": "vless",
  "tag": "reality-out",
  "server": "203.0.113.10",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "flow": "xtls-rprx-vision",
  "tls": {
    "enabled": true,
    "server_name": "www.microsoft.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": {
      "enabled": true,
      "public_key": "<reality-public-key-base64url>",
      "short_id": "0123abcd",
      "key_share": ""
    }
  }
}
```

Key mapping:

| Xray | sing-box-lx | Where described |
|---|---|---|
| `vnext[].address`, `port` | `server`, `server_port` | [vless outbound](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/) |
| `users[].id` | `uuid` | [`uuid`](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/#uuid) |
| `users[].flow` | `flow` | [`flow`](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/#flow), [§3](#3-vision) |
| `users[].encryption: "none"` | field absent | This is a legacy Xray literal, not the post-quantum layer; that one is in [§5.8](#58-example-xray-and-sing-box-lx) |
| `security: "reality"` | `tls.enabled: true` + `tls.reality.enabled: true` | [Reality Fields](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#reality-fields) |
| `realitySettings.serverName` | `tls.server_name` | [`server_name`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#server_name) |
| `realitySettings.fingerprint` | `tls.utls.enabled: true` + `tls.utls.fingerprint` | [`utls`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#utls), [§1.2](#12-utls-builds-the-clienthello-from-a-browser-preset) |
| `realitySettings.publicKey` | `tls.reality.public_key` | [`public_key`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#public_key) |
| `realitySettings.shortId` | `tls.reality.short_id` | [`short_id`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#short_id) |
| `realitySettings.spiderX` | none | [§2.5](#25-the-client-recognises-its-server-by-the-hmac-in-the-certificate), [§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules) |
| `realitySettings.mldsa65Verify` | none | [§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules) |
| n/a | `tls.reality.key_share` | ours only: [lx-config §7](lx-config.md#7-reality-key_share--hybrid-or-classical-clienthello), [§1.3](#13-browsers-send-a-hybrid-key-share) |
| n/a | `tls.reality.client_version` | ours only: [lx-config §7](lx-config.md#7-reality-key_share--hybrid-or-classical-clienthello); only for a server with its own `minClientVer` / `maxClientVer` |
| n/a | `tls.fragment` | [`fragment`](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment); no default under `detour`, protection is configured by `lx.sniff_guard`: [lx-block](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni) |

> 📖 Normative description of the Xray fields: [REALITY in the Project X documentation](https://xtls.github.io/config/transport.html#realityobject).

## 2.9 The fork differs from vanilla REALITY in the client version and two settings

Vanilla sing-box has sent the hybrid key share since v1.14.5
([SagerNet/sing-box#4520](https://github.com/SagerNet/sing-box/issues/4520)),
so both cores pass the key share check of a server on Xray ≥ v26.9.8. The
client version and two node settings remain different:

- **Client version.** Vanilla declares `1.8.2`, the fork `26.3.27`. Xray ≥ v26.7.11
  requires version `26.3.27` or newer unless the operator has set
  `minClientVer`, and a vanilla node on such a server ends up on the cover
  site
  ([REALITY minimum client version](../SPECS/TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md)).
- **`client_version`.** The key changes the declared version for a server with
  other bounds.
- **`key_share`.** In the fork the form of the ClientHello can be set per node
  ([§1.3](#13-browsers-send-a-hybrid-key-share)).

Fragmentation ([§1.4](#14-fragmentation-cuts-the-sni-into-chunks)) applies to
REALITY in both.

> 🧭 The server changes the acceptance rules, and the client learns of them from
> rejections. If all nodes of one subscription stopped connecting at once,
> first find out the Xray version on the server, then check
> [§2.7](#27-typical-failures).

---

# 3. Vision

## 3.1 TLS inside TLS is recognisable by the shape of its records

User traffic is usually already encrypted with TLS. Inside a VLESS tunnel
over TLS or REALITY this gives TLS inside TLS. From the outside it is an
ordinary TLS connection in which the first records after the handshake repeat
the shape of a second handshake: ClientHello, ServerHello with a
certificate, Finished. Their lengths and timing are characteristic, and DPI
recognises them without decrypting anything.

The first generations of XTLS (`xtls-rprx-origin`, `direct`, `splice`) solved
this as follows. Once the inner TLS was established, the outer encryption was
switched off, and the inner records went over the wire as they were. There was
no second encryption layer, but the lengths of the inner records became
visible from the outside, and DPI learned to recognise the scheme. In Xray,
Vision replaced it.

## 3.2 Vision pads the handshake and drops the second encryption layer

Vision (`flow: xtls-rprx-vision`) hides the shape of the inner handshake and
then stops encrypting the data a second time. The implementation is in
`sing-vmess`, an upstream dependency; the fork has no Vision code of its own.

1. **Handshake padding.** Vision pads the first packets of the connection,
   which carry someone else's TLS handshake inside, to a random length. From
   the outside the ClientHello, certificate and Finished of the inner
   connection cannot be told apart.
2. **Direct forwarding after the handshake.** As soon as Vision sees that the
   inner TLS 1.3 is established, it stops re-encrypting its records with a
   second layer. The outer connection stays alive, but the data inside it
   goes straight to the lower layer. For this Vision needs access to the
   "raw" connection under the outer TLS. Hence the restrictions in
   [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption).
3. **Splice on the server.** The server does the same in the reverse
   direction and on Linux hands the copying over to the OS kernel: the data
   does not pass through the process.

## 3.3 Vision works over bare TCP or VLESS encryption

Vision needs a connection it can unwrap down to the raw layer.
`sing-vmess` keeps a registry of such types (`tlsRegistry`):

- standard `tls.Conn`, uTLS and REALITY over bare TCP: yes;
- WebSocket, gRPC, HTTPUpgrade, XHTTP over TLS: no. A transport sits
  between Vision and the raw layer, so there is nowhere to forward to. With
  such nodes `flow` must be empty;
- VLESS `encryption` over any transport: yes ([Vision over VLESS encryption](../SPECS/TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md)). The
  encryption layer (`*encryption.CommonConn`) plays the role of "TLS" for
  Vision: it is registered in the same registry via `go:linkname`. Direct
  forwarding goes into the connection under the encryption. Xray works the
  same way: Vision over `encryption` works with any transport, XHTTP
  included.

Vision is pointless for traffic that is not encrypted itself: such
connections stay entirely under the outer layer.

## 3.4 Example: Xray and sing-box-lx

Vision is a single field, and it has the same name on both sides. The full
outbound with REALITY is in [§2.8](#28-example-xray-and-sing-box-lx); here is only what concerns the flow.

Xray:

```jsonc
"users": [{
  "id": "00000000-0000-0000-0000-000000000000",
  "flow": "xtls-rprx-vision"
}]
```

sing-box-lx:

```jsonc
"uuid": "00000000-0000-0000-0000-000000000000",
"flow": "xtls-rprx-vision",
"packet_encoding": "xudp"
```

| Xray | sing-box-lx | Where described |
|---|---|---|
| `users[].flow: "xtls-rprx-vision"` | `flow: "xtls-rprx-vision"` | [`flow`](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/#flow) |
| `users[].flow` empty or absent | `flow` empty or absent | mandatory for ws / grpc / httpupgrade / xhttp without `encryption`, [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption) |
| `xtls-rprx-vision-udp443` | `flow: "xtls-rprx-vision"` | Xray with plain `xtls-rprx-vision` rejects UDP to port 443, and the suffix lifts this. Our core has no such ban; a routing rule can forbid UDP/443 |
| (xudp is on by default) | `packet_encoding: "xudp"` or no field | [`packet_encoding`](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/#packet_encoding); without the field the core also uses `xudp` |
| `streamSettings.network: "tcp"` | no `transport` block | Vision without `encryption` lives only on bare TCP, [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption) |

> ⚠️ Vision does not work together with sing-box `multiplex`. If `flow` is set,
> turn `multiplex` off.

> 📖 Normative description: [VLESS outbound in the Project X documentation](https://xtls.github.io/config/outbounds/vless.html).

---

# 4. XHTTP

## 4.1 XHTTP looks like ordinary GET and POST requests

XHTTP is a transport that splits a proxy connection into ordinary HTTP
requests. It is needed when the server IP is not directly reachable and the
path to it goes through a middlebox: a CDN or a reverse proxy. The middlebox
understands only HTTP.

WebSocket and gRPC also pass through a middlebox, but they are easier to
recognise. WebSocket is identified by the `Upgrade` header and lives as one long connection. gRPC
requires HTTP/2 along the whole chain and carries characteristic headers.
XHTTP (Xray, late 2024, successor of SplitHTTP) looks like a set of ordinary
GET and POST requests.

Xray defines the transport contract, and our client works against an Xray
server. The implementation is `transport/v2rayxhttp/`, the current state is in
the [XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.md) feature.

> ⚠️ A mismatch with the server in the path, mode or padding often gives no
> error: the request goes through, data does not flow. Carry the fields over
> from the link verbatim; the breakdown by symptom is in
> [§4.6](#46-a-mismatch-with-the-server-shows-up-as-silence-not-as-an-error).

## 4.2 Uplink and downlink travel in different HTTP requests

The downlink is one long server response, the uplink is separate requests. The
mode sets how the uplink works. The default is `auto`: under REALITY it picks
`stream-one`, otherwise `packet-up`. Change it only if the server specifies
another mode.

```
packet-up / stream-up
  client ──GET /path/<session>──────────► server     downlink: a long response,
         ◄── byte stream down ──────────           like an endless download

  client ──POST /path/<session>/<seq>──► server     uplink (packet-up):
         ──POST /path/<session>/<seq+1>►            chunks in order
  or
  client ──POST /path/<session> (stream)► server    uplink (stream-up):
                                                     one body with no end

stream-one
  client ──POST /path ───────────────► server       one connection:
         ◄── response body = downlink ──            request body up,
         ── request body = uplink ───►              response body down
```

| Mode | When | Cost |
|---|---|---|
| `packet-up` | Behind a CDN that buffers request bodies and cannot do a streaming uplink. Works also where the other two modes do not pass | Each chunk is a separate request with headers; higher latency and overhead |
| `stream-up` | The middlebox passes streaming bodies | Two long requests per connection |
| `stream-one` | Directly to the server, usually under REALITY | Does not pass through a middlebox that buffers responses |

The server joins the directions by the session identifier ([§4.4](#44-session-sequence-numbers-padding)). Beyond
getting through, this lets the directions take different paths. In Xray this
is done by `downloadSettings`. Our core does not have this field: the
downlink always goes where the uplink goes.

## 4.3 The HTTP version is derived, not set

There is no separate key. The version is computed from the `tls` block by the
Xray rule (`decideHTTPVersion`, [HTTP version parity with Xray](../SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)):

- without TLS: HTTP/1.1 over TCP;
- REALITY: always HTTP/2. An `alpn` without `h2` is replaced with `["h2"]`
  with a warning, because REALITY over QUIC does not exist;
- TLS with `alpn: ["h3"]`: HTTP/3 over QUIC/UDP;
- TLS with `alpn: ["http/1.1"]`: HTTP/1.1;
- everything else: HTTP/2.

HTTP/3 sometimes gets through where TCP is throttled, and vice versa. This is
the only lever for choosing between TCP and UDP for XHTTP.

## 4.4 Session, sequence numbers, padding

- **Session identifier**: by default, the path segment after `path`.
  In `stream-one` it is absent: the server routes this mode by the absence
  of the segment. `session_placement` moves it to the query, a header or a
  cookie.
- **Packet number** (`seq`) is needed only by `packet-up`: the server
  reassembles the chunks in order, because POSTs through a CDN arrive in any
  order.
- **X-Padding**: a random number of bytes from the `x_padding_bytes` range
  (100–1000 by default), appended to each request. By default it travels in
  the `Referer` header; with `x_padding_obfs_mode`, `x_padding_placement`
  picks the place: the query, a header or a cookie. Without padding, requests
  of the same length would reveal the structure of the tunnel.
- `sc_max_each_post_bytes` and `sc_min_posts_interval_ms` set the chunk size
  and the pause between POSTs; this tunes the timing to a specific CDN.
- **`Content-Type: application/grpc`** is set on requests with a streaming body
  (`stream-one`, `stream-up`), as in Xray: because of it a CDN does not buffer
  the response. `no_grpc_header` removes the header if the middlebox does not
  accept it.

## 4.5 xmux keeps a connection pool the way a browser does

A browser keeps several HTTP/2 connections to a site and opens new ones from
time to time. A single HTTP/2 connection that lives for hours and carries
hundreds of streams does not look like a browser.

`xmux` describes the pool: how many connections to keep (`max_connections`),
how many streams to allow in one (`max_concurrency`), after how many
requests or seconds to close a connection and open a new one
(`h_max_request_times`, `h_max_reusable_secs`, `c_max_reuse_times`), how
often to send keepalive (`h_keep_alive_period`). Limits can be set as a range,
and each connection gets its own random value. `max_connections` and
`max_concurrency` are not set together: such a config does not load.

Without an `xmux` section the pool keeps three connections, and each lives for
600–900 requests or 1800–3000 seconds. If the section sets any field, the
other defaults do not apply.

`h_max_request_times` counts HTTP requests, not streams: in `packet-up` one
stream produces dozens of POSTs ([XHTTP `xmux`](../SPECS/TASKS/059-XHTTP_XMUX/SPEC.md)).
After three failures in a row a connection leaves the pool, and a new one is
opened after a pause of 100 ms to 3 s. So a dead server does not receive
hundreds of requests
([`xmux` breaker](../SPECS/TASKS/076-XHTTP_XMUX_BREAKER/SPEC.md)).

## 4.6 A mismatch with the server shows up as silence, not as an error

All cases below come from field investigations ([`stream-one` path prefix](../SPECS/TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md), [dial and download deadlock](../SPECS/TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md), [a local close is not a failure](../SPECS/TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md), [HTTP version parity with Xray](../SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)). They
share one trait: the HTTP request goes through, there is no error, there is
no data.

- **An extra path segment in `stream-one`**: the server serves the downlink
  with a different protocol, and the connection falls apart without
  diagnostics.
- **A lost trailing slash**: the server normalises the path to the form with
  a slash and serves only that prefix. Without the slash, the result is "not
  found" and a hang until timeout.
- **Explicit `packet-up` or `stream-up` against a REALITY server**: Xray on
  `auto` with REALITY picks `stream-one`, and a server configured for this
  pair does not expect another mode.
- **Waiting for the server response while establishing the connection**: in
  modes with a separate downlink the server holds the GET until the first
  uplink packet. If the client waits for the GET response before sending the
  POST, both sides wait for each other. The connection is handed to the
  caller immediately.
- **A local close is not a failure**: when our own client closes the
  connection, the downlink reader sees `context.Canceled`, and the core must
  not count this as a node failure.

By symptom:

| Symptom | Likely cause |
|---------|--------------|
| Server replies `400` on every request | missing/short `x_padding`: the server enforces the length; check `x_padding_bytes` and that the mode matches the server |
| Server replies `404` | `path` prefix mismatch: in a field `stream-one` failure the root cause was a truncated trailing slash; confirm the exact `path` the server expects |
| `stream-one` dial hangs until timeout, no error | a proxy/CDN buffered the response because the gRPC content type was absent. Leave `no_grpc_header` off ([gRPC content type in `stream-one`](../SPECS/TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md)). If the server instead rejects the gRPC type, turn it on |
| Works intermittently, breaks after a while | Xray client/server version skew: XHTTP's wire format changes between versions; align them |
| Server with `alpn: ["h3"]` does not come up, dial times out or fails with `HTTP/3 needs UDP to the server` | HTTP/3 runs over UDP: the `detour` chain must carry UDP, and the path must not drop QUIC. If the server also listens on TCP, drop `h3` from `tls.alpn` to use HTTP/2 |
| The config does not load with `uplink_data_placement can be … only in packet-up mode` | `uplink_data_placement: header` or `cookie` with another `mode`, `auto` included; set `mode: "packet-up"` |
| The log has `uplink_http_method=GET is only valid in packet-up mode`, the uplink goes as POSTs | `uplink_http_method: GET` with another `mode`, `auto` included: the core warns and uses `POST` |

## 4.7 Example: Xray and sing-box-lx

VLESS + XHTTP `packet-up` + TLS through a CDN with an `xmux` pool. The variant
with REALITY and `stream-one` is in the reference,
[protocols-transports §1.10](protocols-transports.md#110-examples).

Xray:

```jsonc
{
  "protocol": "vless",
  "settings": {
    "vnext": [{
      "address": "cdn.example.com",
      "port": 443,
      "users": [{ "id": "00000000-0000-0000-0000-000000000000", "encryption": "none" }]
    }]
  },
  "streamSettings": {
    "network": "xhttp",
    "security": "tls",
    "tlsSettings": {
      "serverName": "cdn.example.com",
      "fingerprint": "chrome",
      "alpn": ["h2"]
    },
    "xhttpSettings": {
      "host": "cdn.example.com",
      "path": "/xhttp",
      "mode": "packet-up",
      "extra": {
        "xPaddingBytes": "100-1000",
        "scMaxEachPostBytes": 1000000,
        "scMinPostsIntervalMs": 30,
        "xmux": {
          "maxConcurrency": "16-32",
          "maxConnections": 0,
          "cMaxReuseTimes": 0,
          "hMaxRequestTimes": "600-900",
          "hMaxReusableSecs": "1800-3000",
          "hKeepAlivePeriod": 0
        }
      }
    }
  }
}
```

sing-box-lx:

```jsonc
{
  "type": "vless",
  "tag": "xhttp-cdn",
  "server": "cdn.example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "cdn.example.com",
    "alpn": ["h2"],
    "utls": { "enabled": true, "fingerprint": "chrome" }
  },
  "transport": {
    "type": "xhttp",
    "mode": "packet-up",
    "host": "cdn.example.com",
    "path": "/xhttp",
    "x_padding_bytes": "100-1000",
    "sc_max_each_post_bytes": "1000000",
    "sc_min_posts_interval_ms": "30",
    "xmux": {
      "max_concurrency": "16-32",
      "max_connections": 0,
      "c_max_reuse_times": 0,
      "h_max_request_times": "600-900",
      "h_max_reusable_secs": "1800-3000",
      "h_keep_alive_period": 0
    }
  }
}
```

Key mapping. In Xray some fields live in a nested `extra`. In our core
everything is flat inside `transport`, and names are converted to snake_case.

| Xray | sing-box-lx | Where described |
|---|---|---|
| `network: "xhttp"` | `transport.type: "xhttp"` | [transports §1](protocols-transports.md#1-xhttp-transport) |
| `xhttpSettings.mode` | `transport.mode` | [§1.1 Modes](protocols-transports.md#11-modes), [§4.2](#42-uplink-and-downlink-travel-in-different-http-requests) |
| `xhttpSettings.host`, `path` | `transport.host`, `path` | [§1.2 Core fields](protocols-transports.md#12-core-fields-v1) |
| `xhttpSettings.headers` | `transport.headers` | same place |
| `extra.xPaddingBytes` | `x_padding_bytes` | [§1.5 X-Padding](protocols-transports.md#15-x-padding-obfuscation-v2), [§4.4](#44-session-sequence-numbers-padding) |
| `extra.scMaxEachPostBytes`, `scMinPostsIntervalMs` | `sc_max_each_post_bytes`, `sc_min_posts_interval_ms` | [§1.6 Packet-up tuning](protocols-transports.md#16-packet-up-tuning-v2) |
| `extra.noGRPCHeader` | `no_grpc_header` | [§1.2](protocols-transports.md#12-core-fields-v1) |
| `extra.xmux.*` | `xmux.*` (snake_case) | [§1.7 xmux](protocols-transports.md#17-connection-reuse--xmux), [§4.5](#45-xmux-keeps-a-connection-pool-the-way-a-browser-does) |
| `extra.downloadSettings` | none | [§4.2](#42-uplink-and-downlink-travel-in-different-http-requests) |
| `tlsSettings.alpn` | `tls.alpn`, decides the HTTP version | [HTTP version](protocols-transports.md#http-version), [§4.3](#43-the-http-version-is-derived-not-set) |
| `tlsSettings.serverName`, `fingerprint` | `tls.server_name`, `tls.utls.fingerprint` | as in [§2.8](#28-example-xray-and-sing-box-lx) |
| `security: "reality"` + `realitySettings` | `tls.reality` | as in [§2.8](#28-example-xray-and-sing-box-lx); `mode: auto` then gives `stream-one` |
| ranges `"16-32"` | the same strings; a bare number is accepted only in `xmux`, elsewhere write it as a string: `"1000000"` | [§1.9 Range value forms](protocols-transports.md#19-range-value-forms) |

Xray server fields (`scMaxBufferedPosts`, `scStreamUpServerSecs`,
`noSSEHeader`) are accepted and ignored:
[§1.8](protocols-transports.md#18-accepted-but-ignored-fields).

> 📖 Normative description: [XHTTP in the Project X documentation](https://xtls.github.io/config/transports/xhttp.html).

## 4.8 Upstream refused XHTTP

Vanilla sing-box has no XHTTP transport, and upstream closes proposals to add
it. There is no public text with arguments; the position is visible from
actions.

- The maintainer deleted the transport request,
  [SagerNet/sing-box#3550](https://github.com/SagerNet/sing-box/issues/3550):
  the API answers `410 This issue was deleted`.
  The fork's [CONSTITUTION](../SPECS/CONSTITUTION.md) and
  [XHTTP client transport spec](../SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC_v1.md) refer to it as the refusal.
- Ready implementations were submitted twice, and both were closed without
  review. [PR #3879](https://github.com/SagerNet/sing-box/pull/3879) (kindestone,
  XHTTP + KCP + mieru, 92 files) was closed on 2026-03-09, two minutes after
  it was opened. [PR #4326](https://github.com/SagerNet/sing-box/pull/4326)
  (flyzstu, XHTTP only: all modes, XMUX, tests, bilingual documentation,
  28 files) was closed on 2026-07-22, after 46 minutes. Neither got a single
  comment or review.
- Upstream has no extension mechanism: the v2ray transport dispatcher is a
  hard `switch` on type in `transport/v2ray/transport.go`. A transport cannot
  be added without touching the upstream file. That is why the fork has the
  `// lx` seam and the `with_xhttp` build tag.

> 🔀 XHTTP exists only in forks: ours,
> [starifly/sing-box](https://github.com/starifly/sing-box) (the NekoBox+ core)
> and [shtorm-7/sing-box-extended](https://github.com/shtorm-7/sing-box-extended).
> [lx-reference-cores](lx-reference-cores.md) describes them as cross-checks.
> There is nowhere to merge the transport back into, so the fork is
> permanent.

The AmneziaWG request was closed the same way:
[amneziawg-explained §8](amneziawg-explained.md#8-upstream-declined-to-support-amneziawg).

---

# 5. VLESS encryption: the post-quantum layer

## 5.1 The threat: record now, decrypt later

All asymmetric cryptography in TLS rests on two problems: integer
factorisation (RSA) and the discrete logarithm on elliptic curves (X25519,
ECDSA, Ed25519). Shor's algorithm on a large enough quantum computer solves
both. Symmetric ciphers suffer less: Grover's algorithm only halves the
effective strength, and AES-256 stays safe.

Such a computer does not exist yet. But traffic can be recorded today and
opened when it appears. Recording is cheap, while correspondence and documents
stay sensitive for years. This threat is called harvest now, decrypt later.

## 5.2 ML-KEM is used only in a hybrid with X25519

In August 2024 NIST approved post-quantum standards:

- **ML-KEM** (FIPS 203, formerly Kyber): lattice-based key exchange.
  Levels 512, 768, 1024. An ML-KEM-768 public key is 1184 bytes, a
  ciphertext is 1088 bytes. This is *encapsulation*: the sender uses someone
  else's public key to obtain a shared secret and a ciphertext, and the
  recipient recovers the secret with its private key. There is no "key for
  key" exchange as in Diffie-Hellman.
- **ML-DSA** (FIPS 204, formerly Dilithium): lattice-based signatures. It is
  not needed for key exchange. In Xray it signs the REALITY certificate; our
  core does not implement it ([§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules)).

> 📖 NIST standards: [FIPS 203, ML-KEM](https://csrc.nist.gov/pubs/fips/203/final)
> and [FIPS 204, ML-DSA](https://csrc.nist.gov/pubs/fips/204/final).

New algorithms are not fully trusted: their mathematics has not been studied
for long. So everyone uses a hybrid: X25519 and ML-KEM-768 at once, with
the shared secret derived from both. To open a connection, both have to be
broken. This is how X25519MLKEM768 in TLS works ([§1.3](#13-browsers-send-a-hybrid-key-share)), and this is how
`mlkem768x25519plus` works.

## 5.3 The layer sits between VLESS and the transport

```
VLESS client (header, UUID, command, Vision)
        │
        ▼
encryption.CommonConn ── mlkem768x25519plus          ◄── this layer
        │
        ▼
transport: tcp / ws / grpc / xhttp
        │
        ▼
tls: may or may not be present
```

`protocol/vless/outbound.go` wraps the transport connection in
`*encryption.CommonConn` before the VLESS client starts writing. The layer
depends neither on TLS nor on REALITY. Such nodes often come with
`security=none`: they do not need outer TLS, because the encryption is
already inside.

A middlebox strips the outer TLS: a CDN terminates it on its side and sees the
payload in the clear. The inner layer passes through the middlebox untouched
and reaches the server.

The server half (`decryption` in Xray) is intentionally not ported: the fork
is client-side. The client implementation is `protocol/vless/encryption/`,
the string parser is `protocol/vless/lx_encryption.go`.

> 🔀 Vanilla sing-box has no such layer, and a server with `decryption`
> silently drops ordinary VLESS. The transport comes up (WS answers `101`,
> gRPC sends SETTINGS), and then the peer closes the connection without a
> single log line. The fork adds the layer ([VLESS Encryption client](../SPECS/TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md)).

The upstream position is the same as for XHTTP ([§4.8](#48-upstream-refused-xhttp)).
The request [SagerNet/sing-box#4179](https://github.com/SagerNet/sing-box/issues/4179)
was deleted. The question [#3599](https://github.com/SagerNet/sing-box/issues/3599)
was closed as `not planned` on 2026-01-04 with the answer "Not supported"
from a third-party participant. There is no word from the maintainer in
either. The layer was taken from
[starifly/sing-box](https://github.com/starifly/sing-box); that core is
described in [lx-reference-cores](lx-reference-cores.md).

## 5.4 Handshake: two keys, one secret

After the mode, the config string contains the server's public keys:
X25519 (32 bytes) or ML-KEM-768 (1184 bytes), one or several. These are
long-lived keys, called NFS (non-forward-secret). They do not change from
connection to connection, and their future compromise is dangerous. So they
are used only for the first step.

```
client                                            server
  │
  │ 1. for each server NFS key:
  │    X25519  → ECDH with an ephemeral pair → nfsKey
  │    ML-KEM  → encapsulation → nfsKey + ciphertext
  │    (relay = public key or ciphertext)
  │
  │ 2. ephemeral PFS pair for this connection:
  │    ML-KEM-768 (1184 bytes) + X25519 (32 bytes)
  │
  │──── IV · relays · AEAD(nfsKey){PFS public keys} · padding ────────►
  │
  │                               3. the server encapsulates to the PFS keys,
  │                                  replies with its own PFS halves
  │◄─── AEAD(nfsKey){PFS reply} · AEAD(unitedKey){ticket · padding} ───
  │
  │ 4. pfsKey = ML-KEM secret (32) ‖ X25519 secret (32)
  │    unitedKey = pfsKey ‖ nfsKey
  │    AEAD(unitedKey): the working cipher of the connection
  │
  │═══ then the VLESS stream, record by record ═════════════════════════
```

- **The NFS key** protects the first packet and authenticates the server:
  whoever does not hold the private half cannot read the PFS exchange or
  answer it.
- **PFS keys** (perfect forward secrecy) are ephemeral: a new pair for every
  connection, thrown away after it. Recorded traffic cannot be opened even
  by someone who later obtains the server's private NFS key.
- The PFS exchange is always hybrid: ML-KEM-768 and X25519 together. The NFS
  step uses the keys in the string: a node with one ML-KEM-768 key has just
  that one. The working key is made of both PFS secrets and the secret of the
  last NFS key; the other NFS keys each protect the one that follows.
- AEAD is AES-GCM if the CPU has hardware AES, otherwise
  ChaCha20-Poly1305.

## 5.5 A 0-RTT ticket replaces the PFS exchange on reconnect

The `1rtt` mode runs the full handshake above on every connection: one
round trip before the first data.

In `0rtt` mode the handshake is skipped on reconnect. In its reply the server
sends a ticket (16 bytes) and its lifetime in seconds. The client stores
the ticket together with `pfsKey`. The next connection within the lifetime
carries the ticket instead of the PFS exchange, and the server recovers the
same `pfsKey` from the ticket. Data goes right after the first packet. The
ticket is reused until it expires. The NFS step ([§5.4](#54-handshake-two-keys-one-secret), item 1)
still runs again on every connection, so each connection has its own `unitedKey`.
Protection against replay of the first packet is on the server side.

> 🧭 The cost of 0-RTT: several connections share one `pfsKey` while the ticket is alive.
> On the servers seen so far the string has the form `native.0rtt`.

## 5.6 The string sets the wire appearance and padding

The second segment of the string sets how the layer looks from the outside:

- `native`: records are formatted as TLS 1.3 `application_data`. Without
  outer TLS the traffic looks like TLS; over TLS, like TLS inside TLS. Vision
  removes that shape, [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption);
- `xorpub`: the same, but the relays of the first packet are additionally
  masked with a stream cipher keyed by the server's public key. An X25519
  public key and an ML-KEM ciphertext have a recognisable structure, and
  after XOR they look like random bytes;
- `random`: on top of `xorpub`, the whole connection is wrapped in
  `XorConn`. A stream cipher keyed by `unitedKey` is applied to every
  record, and no TLS-like headers remain visible from the outside. The
  stream is fully random.

Padding and pauses add random bytes to the first packet and send them in
chunks, so the handshake has no constant length and timing. The blocks
alternate: length, pause, length. In `100-111-1111.75-0-111` this is a length
of 111 to 1111 bytes with a probability of 100% and a pause of 0 to 111 ms with
a probability of 75%. If the string has no blocks, the core uses
`100-111-1111.75-0-111.50-0-3333`. In `0rtt` mode padding goes out only with a
full handshake: in the first connection and after the ticket has expired.

An unparsed string is an error at `check` that names the segment. The layer
is never silently disabled: otherwise the user would think the traffic is
protected when it is not.

## 5.7 Four misconceptions about the `encryption` layer

- **"This is post-quantum REALITY."** No. REALITY protects the TLS handshake
  and the server's selection of its own clients. `encryption` protects the
  payload. They are enabled together or separately, and neither depends on
  the other.
- **"I have `chrome` with X25519MLKEM768, so the traffic is already post-quantum."**
  The hybrid key share in the ClientHello ([§1.3](#13-browsers-send-a-hybrid-key-share)) protects the key of the
  outer TLS, which a CDN terminates on its side. `encryption` protects the
  key of the inner layer, which reaches the server. The primitive is the
  same, ML-KEM-768, but the keys and layers differ.
- **"With `encryption`, Vision is not needed."** It is needed for the same
  reason as over TLS: someone else's TLS handshake still travels inside the
  tunnel, and its shape is visible. Vision over `encryption` works on any
  transport ([§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption)).
- **"`security=none` in a link means the node is unencrypted."** It only
  means that there is no outer TLS. If the link has `encryption`, the
  encryption lives inside VLESS ([§5.3](#53-the-layer-sits-between-vless-and-the-transport)).

## 5.8 Example: Xray and sing-box-lx

VLESS + `encryption` over WebSocket without outer TLS: a typical subscription
node with `security=none`, because the encryption is already inside.

Xray:

```jsonc
{
  "protocol": "vless",
  "settings": {
    "vnext": [{
      "address": "203.0.113.20",
      "port": 80,
      "users": [{
        "id": "00000000-0000-0000-0000-000000000000",
        "encryption": "mlkem768x25519plus.native.0rtt.<base64url ML-KEM-768 key>"
      }]
    }]
  },
  "streamSettings": {
    "network": "ws",
    "security": "none",
    "wsSettings": { "path": "/ws" }
  }
}
```

sing-box-lx:

```jsonc
{
  "type": "vless",
  "tag": "pq-ws",
  "server": "203.0.113.20",
  "server_port": 80,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64url ML-KEM-768 key>",
  "transport": { "type": "ws", "path": "/ws" }
}
```

| Xray | sing-box-lx | Where described |
|---|---|---|
| `users[].encryption: "mlkem768x25519plus…"` | `encryption`, a flat field next to `uuid` | [lx-config §6](lx-config.md#6-vless-encryption--post-quantum-layer), [§5.4](#54-handshake-two-keys-one-secret)–[§5.6](#56-the-string-sets-the-wire-appearance-and-padding) |
| `users[].encryption: "none"` or empty | field absent, empty or `"none"` | layer off, [§5.6](#56-the-string-sets-the-wire-appearance-and-padding) |
| `security: "none"` | no `tls` block | outer TLS not needed, [§5.3](#53-the-layer-sits-between-vless-and-the-transport) |
| `security: "tls"` / `"reality"` | `tls` as in [§2.8](#28-example-xray-and-sing-box-lx) | two independent layers, [§5.7](#57-four-misconceptions-about-the-encryption-layer) |
| `users[].flow: "xtls-rprx-vision"` | `flow` | works over `encryption` on any transport, [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption) |
| `network: "ws"` + `wsSettings` | `transport.type: "ws"` + `path` | [WebSocket](https://sing-box.sagernet.org/en/docs/configuration/shared/v2ray-transport/#websocket); any transport, `xhttp` included ([§4.7](#47-example-xray-and-sing-box-lx)) |
| server-side `decryption` | none | not ported, [§5.3](#53-the-layer-sits-between-vless-and-the-transport) |

> ⚠️ The `encryption` string is carried over verbatim: the appearance,
> mode and padding segments and the keys are the same in both cores, and no
> names are translated. If a client config builder drops this field, the
> node does not work and leaves no log line.

> 📖 Normative description: [VLESS outbound in the Project X documentation](https://xtls.github.io/config/outbounds/vless.html).

---

# 6. How the layers stack

| Combination | Works | Remark |
|---|---|---|
| VLESS + Vision + REALITY, bare TCP | yes | the inner TLS is not encrypted a second time |
| VLESS + Vision + plain TLS, bare TCP | yes | REALITY is not required for Vision |
| VLESS + Vision + ws / grpc / xhttp | no | a transport sits between Vision and TLS; `flow` must be empty |
| VLESS + XHTTP + REALITY | yes | `auto` → `stream-one`, always HTTP/2 |
| VLESS + XHTTP + TLS through a CDN | yes | `packet-up`, `h3` optional |
| VLESS + `encryption` + any transport, no TLS | yes | `security=none`; the encryption is inside |
| VLESS + `encryption` + Vision + any transport | yes | Vision forwards into the layer under the encryption |
| VLESS + `encryption` + REALITY | yes | two independent layers, two hybrid exchanges |
| sing-box `multiplex` + Vision | no | Vision cannot multiplex |
| sing-box `multiplex` + XHTTP | not needed | XHTTP has its own `xmux` |
| `tls.reality` + `tls.ech` | no | REALITY replaces the handshake entirely |

Typical stacks by the number of layers:

1. **Direct access to the server.** VLESS + Vision + REALITY on `chrome`.
   Against active server probing and TLS-in-TLS. The hybrid key share is
   already in the preset.
2. **Server IP not directly reachable.** VLESS + XHTTP `packet-up` + TLS through a CDN.
   Without Vision (it does not work with this transport), with `xmux`. If the server requires
   `encryption`, it is added, and the outer TLS can then be dropped.
3. **All layers at once.** VLESS + `encryption` + Vision + XHTTP + REALITY.
   Post-quantum protection of the payload and of the outer handshake. Vision
   removes TLS-in-TLS, XHTTP gives the shape of web traffic, REALITY covers
   active probing.

---

# 7. Differences from vanilla sing-box

## 7.1 sing-box is a platform, Xray is a protocol core

Xray defines the protocols, and the fork catches up with it. Xray is not
taken as the base as a whole, because Xray and sing-box are different
classes of software.

Xray is a protocol core: VLESS, REALITY, Vision, XHTTP and everything
described in this document, plus outbounds for VMess, Trojan, Shadowsocks,
WireGuard and Hysteria. It has a TUN inbound, but
[its description](https://github.com/XTLS/Xray-core/tree/main/proxy/tun)
leaves system DNS on Linux and macOS and complex routing to the OS. The app
builds the service
lifecycle, control and statistics itself.

sing-box is a platform. Protocols are one of its parts, along with:

- its own **TUN stack** (sing-tun) with the full interface lifecycle,
  routes, and auto-detection of the default interface;
- a **routing engine** with rules by process, packet and domain, rule-sets
  from remote sources, and protocol sniffing;
- a **DNS engine** with multiple servers, strategies and rules;
- **protocols that Xray does not have**: Tailscale, OpenVPN, OpenConnect,
  IKEv2, MASQUE, TUIC, ShadowTLS, SSH, naive; the fork adds AmneziaWG and the WARP
  profile for MASQUE;
- **`libbox`**: a ready binding for Android and iOS with the service
  lifecycle, CommandClient for statistics and control, and direct integration
  with `VpnService`.

For a client that needs VLESS subscriptions, WireGuard and AmneziaWG, WARP
and Tailscale at the same time, in one process and one TUN, Xray cannot serve as
the base: half of this would have to be written from scratch.

The delta is asymmetric. The client halves of the Xray protocols are a
transport (`transport/v2rayxhttp/`), an encryption layer
(`protocol/vless/encryption/`) and a few seams in the TLS client. These are
dozens of files that fit into the sing-box architecture with its transport
and outbound registries. The reverse port would mean moving the whole platform
into Xray. So the port goes towards sing-box, and Xray remains the reference. The normative
source for each protocol is the Xray source code, not its documentation
([lx-reference-cores.md](lx-reference-cores.md)).

> 🧭 The protocols change on the Xray side, and the fork catches up with every
> new server rule ([§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules)).
> A node that stopped connecting after a server update may be waiting for a new
> core version.

## 7.2 The fork delta is isolated by files and build tags

The fork's code lives either in its own files or in seams of upstream files
marked `// lx`. XHTTP is built with the `with_xhttp` tag; VLESS `encryption` and
the REALITY changes have no tag of their own, config fields turn them on.
In a build without the tags the fork's features are off; its fixes for upstream
bugs always apply. Upstream releases are merged within days.
Hotfixes for upstream bugs have a removal condition (the
[hotfixes](../SPECS/FEATURES/004-HOTFIXES/FEATURE.md) registry). Where an
upstream dependency does not provide what is needed, it is replaced by a fork
submodule. For this document that is `utls-lx` ([§1.2](#12-utls-builds-the-clienthello-from-a-browser-preset)).

## 7.3 Summary by protocol

"Vanilla" means SagerNet/sing-box at the version from `upstream.version`.

| What | Vanilla sing-box | sing-box-lx | Where |
|---|---|---|---|
| **XHTTP** | No transport: only `ws`, `grpc`, `httpupgrade`, `http`, `quic`. A node with `xhttp` does not load | Native `xhttp` transport behind `with_xhttp`: all modes, HTTP version by the Xray rule, `xmux`, padding, session placement | [§4](#4-xhttp), [XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.md) |
| **REALITY: hybrid key share** | Sends what the preset carries | The same | [§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules), [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md) |
| **REALITY: client version** | `1.8.2`; Xray ≥ v26.7.11 without its own `minClientVer` rejects such a node | `26.3.27`; `client_version` per node for a server with other bounds | [§2.9](#29-the-fork-differs-from-vanilla-reality-in-the-client-version-and-two-settings), [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md) |
| **REALITY: `key_share`** | No such field | `classical` / `hybrid` per node, for networks that lose a two-segment ClientHello | [§1.3](#13-browsers-send-a-hybrid-key-share), [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md) |
| **REALITY: fragmentation** | `fragment` applies to REALITY | The same; protection against a relay that reroutes by SNI is configured by `lx.sniff_guard` | [§1.4](#14-fragmentation-cuts-the-sni-into-chunks), [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md) |
| **uTLS fingerprints** | `metacubex/utls`: the hybrid in `chrome` (133), `firefox` (148), `safari` (26.3) | Fork `utls-lx`: the same plus `chrome_155` by its explicit name | [§1.2](#12-utls-builds-the-clienthello-from-a-browser-preset), [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md) |
| **Vision** | Present (`sing-vmess`), only over TLS/REALITY on bare TCP | The same, plus over VLESS `encryption` on any transport | [§3.3](#33-vision-works-over-bare-tcp-or-vless-encryption), [VLESS encryption](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md) |
| **VLESS `encryption`** | None; a config with this field does not load | The client half of `mlkem768x25519plus`: all wire appearances, `0rtt`/`1rtt`, padding | [§5](#5-vless-encryption-the-post-quantum-layer), [VLESS encryption](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md) |
| **VLESS `decryption`** (server) | None | None, intentionally: the fork is client-side | [§5.3](#53-the-layer-sits-between-vless-and-the-transport) |
| **ML-DSA-65 in REALITY**, `spiderX` | None | None, outside the feature | [§2.6](#26-the-xray-server-accepts-a-clienthello-by-five-rules) |
| **XHTTP `downloadSettings`** | No transport | No field: the downlink takes the same path as the uplink | [§4.2](#42-uplink-and-downlink-travel-in-different-http-requests) |

> 🧭 Vanilla sing-box is enough for WS and gRPC through a CDN and for REALITY if
> the server accepts version `1.8.2`. Nodes with XHTTP, with `encryption` or
> with REALITY on a server that requires a newer version (Xray ≥ v26.7.11 by
> default) need the fork.

---

# 8. Glossary

| Term | Meaning |
|---|---|
| **Middlebox** | Any equipment between client and server that looks at traffic or interferes with it: classifier, reverse proxy, CDN |
| **DPI** | Deep packet inspection: equipment that classifies traffic by shape and content without having the keys |
| **Active server probing** | A middlebox connects to a server from its list by itself and looks at the answer |
| **SNI** | Server Name Indication, the server name in the plaintext ClientHello |
| **Fingerprint** | The set and order of ClientHello fields by which a library or browser is recognised |
| **uTLS** | A library that builds the ClientHello from a browser preset |
| **key_share** | A ClientHello extension with the public halves of the key exchange |
| **X25519** | Classical elliptic-curve key exchange; 32-byte keys |
| **ML-KEM-768** | Post-quantum key encapsulation (FIPS 203, formerly Kyber); 1184-byte key, 1088-byte ciphertext |
| **ML-DSA-65** | Post-quantum signature (FIPS 204, formerly Dilithium); not implemented in our core |
| **Hybrid** | Two key exchanges of different nature with one derived secret |
| **PFS** | Perfect forward secrecy: compromise of long-lived keys does not open past traffic |
| **NFS key** | The server's long-lived public key in the `encryption` string |
| **0-RTT / 1-RTT** | How many round trips before the first data: zero with a ticket, one with a full handshake |
| **AuthKey** | The REALITY key derived from ECDH of the client's ephemeral key and the server's public key |
| **short_id** | 8 bytes in the REALITY session id by which the server selects its clients |
| **dest / cover site** | Someone else's site to which the REALITY server forwards rejected clients |
| **TLS-in-TLS** | A nested handshake inside a tunnel, visible to DPI by record lengths |
| **Splice** | Copying between sockets inside the OS kernel without passing through the process |
| **CDN** | A middlebox that terminates TLS and forwards HTTP to the server |
| **xmux** | The XHTTP pool of HTTP connections with reuse limits |

---

## See also

- **[lx-config.md](lx-config.md)**: field overview by feature: [§6](lx-config.md#6-vless-encryption--post-quantum-layer) VLESS
  `encryption`, [§7](lx-config.md#7-reality-key_share--hybrid-or-classical-clienthello) REALITY `key_share`, [§9](lx-config.md#9-clienthello-under-detour--no-default) ClientHello under `detour`, [lx-block.md](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni) `lx.sniff_guard`.
- **[protocols-transports.md](protocols-transports.md)**: [§1](protocols-transports.md#1-xhttp-transport)
  XHTTP: every field, default and error.
- Feature specs: [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md),
  [XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.md),
  [VLESS encryption](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md).
- Tasks with a detailed breakdown: [hybrid key share in REALITY](../SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083),
  [`key_share`](../SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089),
  [encryption layer](../SPECS/TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md),
  [Vision over encryption](../SPECS/TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md),
  [`xmux`](../SPECS/TASKS/059-XHTTP_XMUX/SPEC.md),
  [HTTP version](../SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md).
- Code: `common/tls/reality_client.go`, `common/tls/utls_client.go`,
  `transport/v2rayxhttp/`, `protocol/vless/encryption/`,
  `protocol/vless/lx_encryption.go`.
