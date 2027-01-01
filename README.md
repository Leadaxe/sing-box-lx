**English** · [Русский](README.ru.md)

# sing-box-lx — sing-box with additional protocols and features

[![Latest release](https://img.shields.io/github/v/release/Leadaxe/sing-box-lx?label=release)](https://github.com/Leadaxe/sing-box-lx/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/Leadaxe/sing-box-lx/total)](https://github.com/Leadaxe/sing-box-lx/releases)
[![Go toolchain](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)](go.version)
[![License: GPL-3.0](https://img.shields.io/github/license/Leadaxe/sing-box-lx)](LICENSE)

A core for VPN clients and routers. It connects to Xray, AmneziaWG, Cloudflare WARP and AdGuard TrustTunnel servers. It is fully compatible with regular sing-box: the same config format, the same program name. [Dozens of clients, panels and router scripts](docs-lx/consumers.md) use it.

Upstream releases are merged into the fork as they come out. The additional features are turned on by build tags and config fields and stay off without them. Fixes for sing-box bugs always apply.

The **[interactive architecture map →](https://leadaxe.github.io/sing-box-lx/)** shows how traffic passes through the core: inbounds, the TUN stack, routing, DNS, the internal NAT, outbounds and the link to an Android app. It has seven step-by-step scenarios, and every step links to the code. The map describes the 1.15 line.

The project is free and developed in spare time. If it is useful to you, **[support it](docs-lx/donate.md)**.

## What the fork adds

- [REALITY](#reality-works-with-current-xray-servers-including-post-quantum-x25519mlkem768) works with current Xray servers. Since v26.7.11 they reject by default a client that declares a version below `26.3.27`, and since v26.9.8 also a client without the post-quantum key `X25519MLKEM768`.
- [AmneziaWG](#amneziawg-20-and-3x-run-on-the-standard-wireguard-endpoint) works on networks that recognise and drop plain WireGuard. It changes how the packets look and can send a browser-like QUIC packet before the handshake.
- [MASQUE](#cloudflare-warp-connects-over-masque-on-http3-or-http2) connects Cloudflare WARP over HTTP/3 and switches to HTTP/2 by itself on networks that filter UDP 443.
- [Tunnel sleep](#idle-wireguard-tunnels-sleep-on-android): on Android, WireGuard nodes that are not in use go to sleep. Their sockets close, and their timers no longer wake the radio or drain the battery.
- [The `lxd` daemon](#the-lxd-daemon-manages-the-core-remotely) manages the core on a router or a server. If the core does not start with a new config, the daemon brings back the last one that worked and stays reachable.
- [The gRPC API](#the-state-of-the-core-is-available-over-grpc) gives an app the state of the core: groups, chains, rules, DNS queries and the path of every connection. There is no need to parse logs.
- [`urltest`](#urltest-balances-across-a-pool-or-holds-one-node-until-it-fails) spreads connections over several servers. If one server fails, the connection opens through another.
- [Bad network simulation](#bad-network-simulation-without-root): the core itself creates loss, delay and outages, so you can see how an app behaves on a poor link. Root is not needed.

## Contents

- [Download and install](#download-and-install)
- [Features](#features)
- [Who uses it](#who-uses-it)
- [For apps and firmware](#for-apps-and-firmware)
- [How the fork follows upstream](#how-the-fork-follows-upstream)
- [Known issues and common questions](#known-issues-and-common-questions)
- [Documentation](#documentation)
- [Repository map](#repository-map)
- [Support the project](#support-the-project)
- [License](#license)

## Download and install

Binaries are on **[GitHub Releases](https://github.com/Leadaxe/sing-box-lx/releases/latest)**; every release carries `SHA256SUMS`. Archives are named `sing-box-<version>-<target>`, with the extension `.zip` on Windows and `.tar.gz` elsewhere.

| Runs on | Target | Notes |
|---|---|---|
| Windows x64 / ARM64 | `windows-amd64`, `windows-arm64` | keep `libcronet.dll` from the archive next to `sing-box.exe` — the `naive` outbound loads it |
| Windows 7, 32-bit | `windows-386-legacy-windows-7` | without `naive` and `lxd` |
| macOS 13 and later, Intel / Apple silicon | `darwin-amd64`, `darwin-arm64` | `naive` is linked in, nothing to place next to the binary |
| macOS 10.13–12, Intel | `darwin-amd64-legacy-macos-10.13` | without `naive` |
| Linux and routers: OpenWrt, Keenetic, AsusWRT Merlin | `linux-amd64`, `linux-arm64`, `linux-armv7`, `linux-mipsle-softfloat`, `linux-386`, `linux-riscv64` | static musl builds, no glibc needed |
| Big-endian MIPS routers (OpenWrt `mips_24kc`) | `linux-mips-softfloat` | without `naive` |
| Routers with a small flash overlay | `linux-arm64.upx`, `linux-mipsle-softfloat.upx` | 17 MB on flash instead of 75–90 MB; the binary unpacks into RAM at every start |
| Android apps | `libbox-<version>.aar` (SDK 24), `libbox-legacy-<version>.aar` (SDK 21) | `libbox` library for an app, not an app itself; the legacy one is without `naive` |

If you need a ready-made app rather than a core, take [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) for desktop or [LxBox](https://github.com/Leadaxe/LxBox) for Android: both ship with this core. On OpenWrt an [installer script](scripts-lx/openwrt/README.md) downloads the binary, verifies its checksum and sets up the daemon.

The release binaries come without SSTP from regular sing-box, the Android library without USB/IP and the Clash API.

SFA (sing-box for Android) with this core is built by a community member in [megapro17/sing-box-lx-clients](https://github.com/megapro17/sing-box-lx-clients/releases); those builds are not made or tested here.

### Build from source

```bash
git clone --recurse-submodules https://github.com/Leadaxe/sing-box-lx
cd sing-box-lx
make -f Makefile.lx lx-build        # → ./sing-box, version like X.Y.Z-lx.N
make -f Makefile.lx lx-check        # build, then check the sample configs in lx-test/config/
```

- **`--recurse-submodules` is required.** `go.mod` replaces four dependencies with fork submodules: `sing-wireguard`, `sing-tailscale`, `sing-tun` and `utls`. The fifth submodule, `wireguard-go`, is needed by the tests only. A clone without the submodules does not compile.
- **Tags.** `make -f Makefile.lx lx-print-tags` prints the set. It has upstream's tags, among them `with_tailscale`, `with_netbird` and the VPN clients `with_openvpn`, `with_openconnect` and `with_ikev2`, and the fork's `with_xhttp`, `with_awg`, `with_lx_command`, `with_lxd`, `with_lx_chain`, `with_trusttunnel`, `with_lx_impair`. `with_sstp` is in the AAR only. There is no `with_gvisor` tag in 1.15: every tunnel runs on the TCP/IP stack of sing-tun. The upstream `Makefile` is untouched.
- **Toolchain.** The Go version is pinned in [`go.version`](go.version) and read by CI and by the release; only the builds for Windows 7 and macOS 10.13–12 use upstream's patched Go. The upstream version the fork is based on is in [`upstream.version`](upstream.version).
- **Android.** `make -f Makefile.lx lx-libbox` builds both AARs with upstream's `sing-ffi` (needs `jq`, a JDK and the Android NDK). The AAR has no `clash_api`, `usbip` or `lxd`: an Android app talks to the core over the native `CommandClient`.

## Features

Every field and default is in [docs-lx/lx-config.md](docs-lx/lx-config.md) ([RU](docs-lx/lx-config.ru.md)), the protocols are described in [docs-lx/protocols-transports.md](docs-lx/protocols-transports.md) ([RU](docs-lx/protocols-transports.ru.md)), and the feature specs are in [SPECS/FEATURES](SPECS/FEATURES/README.md).

### REALITY works with current Xray servers, including post-quantum X25519MLKEM768

Servers on Xray v26.9.8 and later accept only a ClientHello that carries the hybrid key share `X25519MLKEM768` ahead of `X25519`. Without it the connection fails with `reality verification failed`. The core sends the hybrid key on the `chrome`, `firefox` and `safari` fingerprints (Firefox 148 and Safari 26.3 presets). `chrome_155` from the [utls-lx](https://github.com/Leadaxe/utls-lx) fork sends it too, but has to be named explicitly.

Regular sing-box has sent the hybrid key since v1.14.5, but it declares client version `1.8.2`. Xray v26.7.11 and later rejects that version unless `minClientVer` is set on the server. The fork declares `26.3.27`, lets you set `key_share` and `client_version` per node, and can split the ClientHello under REALITY ([more on the differences](docs-lx/xray-protocols-explained.md#29-the-fork-differs-from-vanilla-reality-in-the-client-version-and-two-settings)).

```jsonc
"tls": {
  "enabled": true, "server_name": "www.apple.com",
  "utls": { "enabled": true, "fingerprint": "chrome" },
  "reality": { "enabled": true, "public_key": "<base64url>", "short_id": "0123abcd",
               "key_share": "" }   // "" = as the fingerprint carries it · "classical" · "hybrid"
}
```

Limits:

- The hybrid ClientHello is 1.7 KB and leaves as two TCP segments. If the network loses the second one, set `"fragment": "record"` in the `tls` block or use a `detour`.
- For a server older than v26.9.8 on such a network, `key_share: classical` also works.
- The `edge`, `ios`, `android`, `360` and `qq` fingerprints do not carry the hybrid key, and a current Xray rejects them. Use `chrome`, `firefox` or `safari`.
- Xray's post-quantum REALITY signatures (`pqv` / ML-DSA-65) and `spiderX` are not supported.

No build tag (inside `with_utls`) · verified on a test stand against Xray v26.9.9 and older, `firefox` and `safari` in real use · [feature](SPECS/FEATURES/017-REALITY/FEATURE.md) · [config](docs-lx/lx-config.md#7-reality-key_share--hybrid-or-classical-clienthello) ([RU](docs-lx/lx-config.ru.md#7-reality-key_share--гибридный-или-классический-clienthello))

### XHTTP connects to Xray servers over TLS, REALITY or without TLS

XHTTP ("splithttp") is an Xray transport that carries VLESS traffic in ordinary HTTP requests. The modes `auto`, `packet-up`, `stream-up` and `stream-one` are supported, and `xmux` reuses connections. The HTTP version depends on the node: always HTTP/2 with REALITY, HTTP/1.1 without TLS, HTTP/2 by default with TLS. With TLS, `tls.alpn` set to `["h3"]` or `["http/1.1"]` changes it.

```jsonc
"transport": { "type": "xhttp", "host": "example.com", "path": "/xhttp", "mode": "auto" }
```

Limits: only the client is implemented, and Xray's `downloadSettings` is not supported. If the settings do not match the server, the node does not answer and reports no error. What to check in that case is described in [protocols-transports.md §1.11](docs-lx/protocols-transports.md#111-troubleshooting) ([RU](docs-lx/protocols-transports.ru.md#111-диагностика)).

`with_xhttp` · verified against live Xray servers; `stream-one` under REALITY on a device · [feature](SPECS/FEATURES/002-XHTTP/FEATURE.md)

### VLESS `encryption` adds a post-quantum layer inside VLESS

If `decryption` is set on an Xray server, the node answers only a client with the `encryption` field. The field turns on the `mlkem768x25519plus` encryption layer between VLESS and the transport. It does not depend on TLS or REALITY.

```jsonc
{ "type": "vless", "uuid": "…", "encryption": "mlkem768x25519plus.native.0rtt.<ML-KEM-768 key>" }   // absent or "none" = off
```

Limits: only the client is implemented, the server has to run Xray.

No build tag · verified on a device: subscription nodes that did not answer connected · [feature](SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md) · [config](docs-lx/lx-config.md#6-vless-encryption--post-quantum-layer) ([RU](docs-lx/lx-config.ru.md#6-vless-encryption--постквантовый-слой))

### AmneziaWG 2.0 and 3.x run on the standard WireGuard endpoint

AmneziaWG changes the packet sizes and headers by which a network recognises WireGuard. The `wireguard` endpoint takes every parameter of amneziawg-go v3.1: junk packets, padding, changed header types, decoy packets `i1`–`i5` and AWG 3.x header protection. The fields of `awg.conf` map to it one to one. You do not have to write a decoy by hand: the `id`, `ip` and `ib` keys build it. With `ip: quic` the core sends a QUIC Initial with a whole browser ClientHello before every handshake.

```jsonc
{
  "type": "wireguard",                              // … standard wireguard fields …
  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  "h1": 1, "h2": 2, "h3": "1000-2000", "h4": 4,     // a value or an "N-M" range
  "id": "www.google.com", "ip": "quic", "ib": "chrome"   // or a hand-written "i1"; the two are mutually exclusive
}
```

Limits: `s1`–`s4`, `h1`–`h4` and, on AWG 3.x, `header_protection_key` must match the server exactly, or it does not answer the handshake. Junk packets and decoys are set on the sending side only. Without AWG fields this is a plain WireGuard endpoint.

`with_awg` · verified against live AWG 2.0 and 3.1 servers; with `ip: quic` Cloudflare WARP connected on an LTE network where plain WireGuard did not · [feature](SPECS/FEATURES/003-AWG/FEATURE.md) · [reference](docs-lx/protocols-transports.md#2-amneziawg-203x-awg2-awg3) ([RU](docs-lx/protocols-transports.ru.md#2-amneziawg-203x-awg2-awg3)) · [masquerade examples](SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.md) · [how AmneziaWG works](docs-lx/amneziawg-explained.md) ([RU](docs-lx/amneziawg-explained.ru.md))

### Cloudflare WARP connects over MASQUE on HTTP/3 or HTTP/2

MASQUE connects WARP where its WireGuard endpoint does not answer. The `masque-client` endpoint carries IP packets with CONNECT-IP ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)). It tries HTTP/3 first. If that fails or stays silent for 3 seconds, HTTP/2 starts on TCP 443, and the first to answer opens the tunnel. After a network change HTTP/3 is tried again.

The endpoint itself is upstream's; the fork adds to it:

- A short form for WARP. With `profile: cloudflare` the two registration keys are enough, the core fills in the rest.
- A choice of the exit country (`handshake_detour`). WARP lets traffic out in the country you connected from. With this key the tunnel is opened through your node in another country, and the traffic then goes directly, past that node. The exit country stays that of the node. [How it works and what it needs](docs-lx/masque-explained.md#15-the-exit-country-is-the-one-the-tunnel-was-opened-from).
- Sleep on idle (`lx.masque.idle_timeout`). The tunnel closes and comes up on the next packet.
- Networks with a smaller packet size. Over HTTP/3 the core asks servers for smaller TCP packets over IPv6 until it knows that the path carries full-size ones. Otherwise WARP drops them and pages hang.
- A receive queue. With `"lx": { "masque": { "receive_queue": 512 } }` downloads through `tun` over HTTP/3 are about 15 % faster, for up to 0.7 MB of memory per loaded tunnel. We recommend this setting; without it receiving works as upstream.

```jsonc
{
  "type": "masque-client", "tag": "warp",   // in endpoints[]
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC>", "public_key": "<base64 DER PKIX>",
  "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
  // "version": 2                           — HTTP/2 (TCP 443) at once, no HTTP/3 attempt
}
```

Limits:

- The core does not register a WARP device, so the keys and addresses have to come from a client app or a converter.
- A node with `"type": "masque"` does not load (`unknown outbound type: masque`). Rewrite it by the [migration table](docs-lx/protocols-transports.md#310-migrating-from-the-masque-outbound).
- An HTTP proxy as the `detour` carries TCP only, so the tunnel through it comes up over HTTP/2.
- Sleep breaks open connections: WARP resets them after the wake-up.
- MASQUE is unrelated to the AmneziaWG *masquerade* keys (`id`, `ip`, `ib`).

HTTP/3 needs `with_quic` · verified against live WARP on HTTP/3 and HTTP/2 on a router (OpenWrt arm64) · [feature](SPECS/FEATURES/009-MASQUE_WARP/FEATURE.md) · [config](docs-lx/lx-config.md#4-masque--cloudflare-warp) ([RU](docs-lx/lx-config.ru.md#4-masque--cloudflare-warp)) · [reference](docs-lx/protocols-transports.md#3-masque-connect-ip--warp) ([RU](docs-lx/protocols-transports.ru.md#3-masque-connect-ip--warp)) · [how MASQUE works](docs-lx/masque-explained.md) ([RU](docs-lx/masque-explained.ru.md))

### TrustTunnel works as a client and as a server

The core connects to an AdGuard TrustTunnel server and can be such a server itself; both use `type: trusttunnel` in the config. The protocol carries connections in `CONNECT` with Basic auth over HTTP/2 (TLS, uTLS) or HTTP/3 (QUIC). Each TCP connection takes its own stream, and UDP goes in `_udp2` frames. A node opens one session, which sends nothing while idle. The inbound keeps the limits of the official server and answers probes with 404.

Limits: with `quic: true` uTLS is not available. The fork has no server side for the other protocols; run Xray or AmneziaWG on the server.

`with_trusttunnel` · verified on a test stand with the official server 1.1.0 and client 1.1.11, and on a live connection · [feature](SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.md) · [reference](docs-lx/protocols-transports.md#6-trusttunnel-outbound-and-inbound) ([RU](docs-lx/protocols-transports.ru.md#6-trusttunnel-outbound-и-inbound)) · [how TrustTunnel works](docs-lx/trusttunnel-protocols-explained.md) ([RU](docs-lx/trusttunnel-protocols-explained.ru.md))

### `sniff_guard` protects nodes with a disguise SNI from rerouting

Some routers and relays read the site name from the first packet and send the connection to that site instead of your server. Xray with `sniffing.destOverride` works this way. REALITY and WARP nodes with a disguise SNI do not connect behind such a router or relay. `lx.sniff_guard` keeps the name from being read: it splits the ClientHello, pauses, or sends a decoy byte ahead of the QUIC Initial. The server receives the same handshake. From the outcome of connections the core remembers which paths need the guard.

Limits: the guard is off until the block sets a `method`.

No build tag · verified on loopback stands against the Xray sniffer · [feature](SPECS/FEATURES/019-SNIFF_GUARD/FEATURE.md) · [config](docs-lx/lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni) ([RU](docs-lx/lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni))

### `lx.fast_fail` refuses at once when a node cannot carry a connection

On a refusal the app moves on to the site's next address at once. Without the key, a TCP connection behind a `sniff` rule is accepted before the core learns that the node cannot carry it, and is broken right away. `lx.fast_fail` refuses on the first packet in four cases:

- the node has no address of that IP version;
- the destination is outside the node's `allowed_ips`;
- the node does not carry TCP or UDP;
- a probe has shown that a proxy node's server has no IPv6.

```jsonc
"lx": { "fast_fail": true },
"route": { "rules": [ { "action": "sniff", "tcp_lookahead": { "ip_version": [6] } } ] }   // TCP over IPv6 is judged before sniffing
```

Limits: off by default. The IPv6 probe opens TLS connections through a node to public DNS addresses; `"ipv6_probe": false` turns it off.

No build tag · [feature](SPECS/FEATURES/023-FAST_FAIL/FEATURE.md) · [config](docs-lx/lx-block.md#lxfast_fail--a-refusal-to-the-app-when-an-outbound-cannot-deliver-the-connection) ([RU](docs-lx/lx-block.ru.md#lxfast_fail--отказ-программе-если-выход-не-довезёт-соединение)) · [how a refusal reaches the app](docs-lx/lx-connection-path.md) ([RU](docs-lx/lx-connection-path.ru.md))

### `chain` routes traffic through several servers in a row

Each place in the chain can hold a node, a selector or a `urltest`. When a group picks another node, the path changes with it. At config load the core gives every node after the entry a `detour` to the previous hop, including nodes inside groups. Nodes are not copied, so a group measures delay on the same path its traffic takes. The MTU alignment and strip filters of `lx.detour` apply to these nodes.

```jsonc
{
  "type": "chain", "tag": "via-three",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],   // entry → exit
  "rewrite": { "wireguard": { "mtu": 1200 } }                      // merge-patch per node type, positions ≥ 1 only
}
```

`detourList` and `GetChainStatus` show the path of a connection, `GetOutboundConfig` the changed config of a node. URLTest measures the delay of each hop by the tags `<tag>#0`, `<tag>#1` and so on.

Limits: a node or group on a position ≥ 1 can be in one chain only. A second chain needs a copy under another tag, and a copy of a WireGuard node also needs its own key. A node with a fixed local port (`listen_port`) works only as the entry.

`with_lx_chain` · verified on live stands, including WireGuard inside a chain · [feature](SPECS/FEATURES/015-CHAIN/FEATURE.md) · [config](docs-lx/lx-chain.md) ([RU](docs-lx/lx-chain.ru.md))

### `urltest` balances across a pool or holds one node until it fails

In sing-box, `urltest` always picks the node with the lowest delay. In the fork a group has three modes:

- `mode: fastest` (the default) takes the fastest node. If a connection through it does not open, the core tries another node once. When the second attempt succeeds, the first node gets a penalty; after three penalties the group prefers nodes without problems.
- `mode: balancer` spreads connections over a pool of live nodes. Each site stays on its own node.
- `mode: failover` takes the first live node of the `outbounds` list. When it fails, the group moves to the next one, and returns when the first answers again.

With `tolerance: false` in `fastest`, the group holds one node until it fails and probes only that node.

The mode names `least_test` (`fastest`) and `round_robin` (`balancer`) are accepted too, with a warning at startup.

In `balancer` mode the failure of one server does not interrupt work:

- If a node refuses connections, the connection opens through a neighbour, and the node leaves the pool in under a second.
- If a node accepts connections and stays silent, new connections avoid it from the 5th second. It leaves the pool about 41 s after it went silent.
- A reserve node takes the free place at once. The scheduled check keeps `max(⌈pool/2⌉, 1)` live nodes in reserve.
- If a site is closed to one node, it opens through another node of the pool. The rest of the traffic stays on its nodes.

A sleeping phone, a Wi-Fi change or an ISP outage does not change the pool: a node leaves only if it did not answer its own probe while a control node did. While no node answers, the pause between checks grows: 15, 30, 60, 120 s.

```jsonc
{ "type": "urltest", "tag": "auto", "outbounds": ["node-a", "node-b", "node-c", "node-d"],
  "mode": "balancer", "balancer": { "pool": 3 } }   // one site — one node by default
```

Limits:

- Recovery from failed connections works only in `balancer`.
- Connections that reach a silent node in its first 5 seconds are lost.
- UDP failures do not move a site to another node.
- If the platform does not report a network change (this happens with Modern Standby on Windows), a live node can leave the pool once. It comes back by itself.
- The pool state for a UI (`GetPool`) is only in builds with `with_lx_command`.

What balancing costs per connection is shown in the [measurements](SPECS/TASKS/019-URLTEST/HISTORY.md#task-138-implementation-report).

No build tag · verified on a device with a real multi-node pool · [feature](SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.md) · [guide](docs-lx/lx-urltest.md#pool-self-heal) ([RU](docs-lx/lx-urltest.ru.md#самовосстановление-пула)) · [`failover`](docs-lx/lx-urltest.md#4-failover--first-live-node-in-list-order) ([RU](docs-lx/lx-urltest.ru.md#4-failover--первый-живой-узел-по-порядку-списка))

### A DNS server group works when one of the servers is down

A `dns.servers[]` entry with `type: group` joins several DNS servers into one. The modes `stable`, `fastest` and `parallel` set which of them are queried. The group avoids a server that returned an error for a while. Local names can be set in `hosts`; no query goes to the network for them.

```jsonc
{ "type": "group", "tag": "dns-public", "mode": "stable", "servers": ["dns-cf", "dns-google", "dns-quad9"] }
```

No build tag · [feature](SPECS/FEATURES/013-DNS_GROUP/FEATURE.md) · [guide](docs-lx/lx-dns-group.md) ([RU](docs-lx/lx-dns-group.ru.md))

### Sniffers recognise WireGuard, OpenVPN, IKE, Tailscale and SIP behind a router

A router can send the VPN tunnels and SIP calls of the devices on its network by different rules: tunnels through one outbound, calls direct. For this the `sniff` action and `protocol` rules have the names `wireguard`, `openvpn`, `ike`, `tailscale-disco` and `sip`. The protocol is recognised by the first packet of a flow. These sniffers run before the bittorrent sniffer, so WireGuard is not labelled `bittorrent`.

The fork added the `openvpn`, `ike` and `sip` sniffers; `wireguard` and `tailscale-disco` are in upstream. The fork also recognises WireGuard packets with a non-zero `reserved`, as WARP sends them, and under the name `bittorrent` it recognises Mainline DHT, the peer search of torrent clients.

Limits: obfuscated tunnels (AmneziaWG with changed headers) and RTP are not recognised. Route them by the server's `ip_cidr`.

No build tag · [feature](SPECS/FEATURES/016-SNIFF/FEATURE.md) · [guide](docs-lx/lx-sniff.md) ([RU](docs-lx/lx-sniff.ru.md))

### Idle WireGuard tunnels sleep on Android

sing-box keeps WireGuard and AmneziaWG nodes up with their socket and timers, even when nobody uses them. The fork puts idle ones to sleep. The keys `suspend`, `suspend_reachable` and `teardown` in `lx.wg.idle` set three levels of sleep. From the first two a node wakes with no delay if less than three minutes have passed since the last handshake, and in one round trip after that. After `teardown` it has to be rebuilt. What each level frees is described in [lx-energy.md](docs-lx/lx-energy.md) ([RU](docs-lx/lx-energy.ru.md)).

Limits: sleep is available only in the AAR. A desktop binary ignores the `lx.wg.idle` keys, logs one warning and keeps every endpoint up. An active `fastest` group probes every member and wakes the sleeping ones; with `tolerance: false` it probes only the node in use.

`with_lx_idle_suspend` · verified on a device · [feature](SPECS/FEATURES/008-ENERGY/FEATURE.md)

### The `lxd` daemon manages the core remotely

`sing-box lxd` runs the core inside a daemon. The control port belongs to the daemon, so it is available before the core starts and stays available if a new config does not work.

```bash
sing-box lxd --state-dir ./lxd-state -c config.json
```

- **A config is applied with rollback.** `POST /admin/apply` checks the new config. If the core does not start with it, the daemon returns to the last one that worked.
- **One port serves everything.** State and logs are read over gRPC, control goes through REST `/admin/*`.
- **Clients connect over mTLS.** The daemon issues the certificates itself. It prints a one-time invite for enrolment and then knows the client by its certificate.
- **The daemon shows the state of the machine.** It reports CPU load per core, memory, temperature, disks, interfaces and an IP → device directory.
- **Rule-sets and geo bases are uploaded by name.** `PUT /admin/resources/{name}` refuses a rule-set the core cannot read. The previous copy is kept until the core has started with the new one.
- **One command updates the core on Linux routers and macOS.** `sing-box lxd update` downloads the release archive, verifies it against `SHA256SUMS`, swaps the binary atomically and restarts the service. If the new binary does not start, the previous one comes back. On a router with little flash it switches to a low-space mode.
- **The daemon installs as a service.** On macOS and Windows this is automatic. On Linux (systemd, OpenWrt / procd) the daemon prints ready commands and writes nothing to the disk itself; for OpenWrt there is an [installer script](scripts-lx/openwrt/README.md).

Limits: the daemon is not in the Windows 7 build or the AAR.

`with_lxd` · verified on macOS, the OpenWrt scripts on routers · [feature](SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md) · [operator's guide](docs-lx/lxd-daemon.md) ([RU](docs-lx/lxd-daemon.ru.md)) · [VPN on a dedicated SSID on OpenWrt](docs-lx/openwrt-vpn-ssid.md) ([RU](docs-lx/openwrt-vpn-ssid.ru.md))

## Who uses it

All these products run one core with one config format. Each product translates subscription links into config fields itself.

- **Desktop** — [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) ships with this binary and can run it as `lxd`.
- **Android** — [LxBox](https://github.com/Leadaxe/LxBox) embeds `libbox.aar`; F-Droid builds LxBox from source with sing-box-lx as a source library.
- **Routers** — panels and scripts for Keenetic / Netcraze, OpenWrt and Asus Merlin install the core or embed it as a Go module.
- **Other clients** — independent desktop, Android and Apple clients pin a release or fork the core; Hiddify's core documentation names sing-box-lx and utls-lx as the source of its REALITY `key_share`, DNS group modes and browser TLS fingerprints.
- **Distributions** — the ALT Linux `sing-box` package is built with `with_xhttp` and `with_awg`.

The full list with links is in **[docs-lx/consumers.md](docs-lx/consumers.md)** ([RU](docs-lx/consumers.ru.md)), as of 2026-12-20.

## For apps and firmware

sing-box-lx has what authors of clients and firmware need:

- An app gets the list of connections, DNS queries and the state of nodes [over gRPC](#the-state-of-the-core-is-available-over-grpc).
- The core [simulates loss, delay and outages](#bad-network-simulation-without-root), so an app can be tested without root or a separate lab.
- The `lxd` daemon has an [HTTP API for a router web panel](#a-daemon-api-for-a-router-web-panel-and-firmware-hooks). It runs the firmware's scripts when the core starts and stops.
- [Any branch](#builds-of-any-branch-and-config-checks) can be built on GitHub and put on a device before the release.

### The state of the core is available over gRPC

An app gets the state of the core directly, without parsing logs and without a Clash API port. On a desktop, server or router the `lxd` daemon serves it over gRPC; in the Android and iOS library it is `CommandClient` from libbox. The fields are the same in both, so one UI code base works for a phone and for a remote router.

- **Connections.** The connection table is updated as a stream. Each connection shows its path through groups and chains (`detourList`) and the rule that matched (`GetRules`). Connections and DNS queries refused by a rule come in the same stream if the client asks for them. A connection can be closed.
- **DNS.** Every query with its answers and CNAME chain (`SubscribeDNSQueries`).
- **Groups and nodes.** `GetGroups`, the balancer slots with `live` / `dead` / `quarantined` and the moved sites (`GetPool`), chains (`GetChainStatus`), DNS groups, the state of WireGuard / AmneziaWG and Tailscale endpoints by tag.
- **Probes on demand.** `URLTestOutbound` measures the delay of one node and does not change the groups' records. `GetURLViaOutbound` shows a node's external address. `MatchRoute` says which routing rule and rule set apply to a site, without connecting to it.
- **The core as a whole.** The config as written and as built (`GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`), the core's log, memory, goroutines, traffic.

```text
SubscribeConnections{interval: 1s}       → the connection table with each connection's path
SubscribeDNSQueries{includeAnswers: true} → DNS queries with CNAME chains
GetPool{tag}                             → balancer slots and their state
```

The same calls, except `MatchRoute`, work from a terminal. The fork adds the subcommands `group pool`, `connection-test`, `connection refused`, `peers`, `tailscale peers`, `dns clear-cache` and `impair` to the upstream `sing-box api` command ([command reference](docs-lx/lx-cli.md), [RU](docs-lx/lx-cli.ru.md)).

Limits: without the `with_lx_command` tag the fork's calls answer `Unimplemented`.

`with_lx_command` · consumed by LxBox · [feature](SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md) · [API](docs-lx/lxd-grpc-api.md) ([RU](docs-lx/lxd-grpc-api.ru.md))

### Bad network simulation without root

The `impair` outbound degrades the link inside the core on a desktop, a router or a phone. With it a balancer, failover or a new transport is tested against live servers, with no netem, root or separate lab. The config sets the kinds of impairment and the schedule, and the same `seed` repeats them from run to run. `impair` is placed under a proxy node and degrades the path to the server in both directions:

- a rate limit with a queue, delay, jitter and rate swings;
- datagram loss in bursts (Gilbert model); in TCP a loss stops the stream the way a retransmission does;
- random stalls of the whole link and scheduled outages: once or in a loop, silent or with a connection reset;
- separate impairment for part of the traffic: one site, a port, every N-th connection or a share of UDP flows. To tell sites apart, `impair` is placed over a node;
- ready profiles `dsl`, `lte-walk`, `wifi-lossy` and your own in `lx.impair_profiles`; changing `profile` changes the whole link.

```jsonc
{ "type": "impair", "tag": "line-a", "seed": 1, "start": "first_use", "schedule_repeat": "2m",
  "link_params": { "profile": "lte-walk" },
  "sublinks": [ { "match": { "domain_suffix": "example.org" }, "link_params": { "loss": "30%" } } ],
  "schedule": [ { "at": "60s", "link_params": { "outage": true, "reset": true } },
                { "at": "70s", "link_params": { "outage": false } } ] }
```

The impairment can be changed during a run, without restarting the core or resetting the state of groups. `sing-box api impair set` or the gRPC call `SetImpair` changes the link, `ScheduleImpair` changes the schedule. The same API shows how the pool and connections react:

```bash
sing-box api impair set line-a '{"link_params": {"outage": true, "reset": true}}'   # break the link now
sing-box api group pool auto                                                        # what the balancer did
sing-box api impair set line-a '{"link_params": {"profile": "dsl"}}'                 # a steady line from now on
```

`with_lx_impair` is in the release binaries and the AAR and adds 150 KB to the build. Without `"type": "impair"` in the config it does nothing; with it, the core warns in the log at startup that the link is degraded on purpose.

Limits: incoming traffic is degraded after the real network, so the server sees the round-trip time without the impairment.

[guide with recipes for `balancer` and `failover`](docs-lx/lx-impair.md#recipes-for-balancing-tests) ([RU](docs-lx/lx-impair.ru.md#рецепты-для-испытаний-балансировки)) · [feature](SPECS/FEATURES/020-IMPAIR/FEATURE.md)

### A daemon API for a router web panel, and firmware hooks

A router panel can work through the API of the `lxd` daemon, with no agent of its own on the device. The port and mTLS are the same as for gRPC:

- **Devices on the network.** `GET /admin/clients-info` finds a device's name, MAC, SSID and interface by its LAN address. `PUT /admin/clients-info/labels/{key}` saves the name the operator gave.
- **The state of the machine.** `GET /admin/host` — CPU per core, memory, thermal sensors, disks, file descriptors; `GET /admin/host/interfaces` — counters and rates of every interface; `GET /admin/stats` — the core's traffic and connections.
- **Maintenance commands.** Named commands are set in `daemon.json` (`"update": "/usr/bin/sing-box lxd update"`), and `POST /admin/commands/{name}` runs them by name. A client cannot pass parameters to a command. The output and exit code are read through the same API.
- **Profiling.** `/admin/pprof` serves heap, goroutine, CPU and trace from the remote machine.

With hooks, firmware adds its own firewall rules and routes when the TUN comes up. The daemon runs scripts from `<state-dir>/hooks/` on the events `pre_start`, `post_start`, `post_reload` and `post_stop`. In environment variables it passes the event and reason (`LXD_EVENT`, `LXD_REASON`) and the TUN interface, address and MTU (`LXD_TUN_INTERFACE`, `LXD_TUN_ADDRESS`, `LXD_TUN_MTU`). If `pre_start` fails, the core does not start. The result of each hook's last run is in `/admin/status`.

```sh
#!/bin/sh
# <state-dir>/hooks/post_start
nft add rule inet fw4 forward iifname "$LXD_TUN_INTERFACE" accept
```

Limits: the daemon is not in the AAR or the Windows 7 build. On Windows it does not run hooks and warns about the `hooks` key.

[operator's guide](docs-lx/lxd-daemon.md) ([RU](docs-lx/lxd-daemon.ru.md)) · [hooks](docs-lx/lxd-daemon.md#6a-hooks-the-daemon-runs-the-admins-scripts-when-the-core-changes-state) ([RU](docs-lx/lxd-daemon.ru.md#6a-хуки-демон-вызывает-скрипты-админа-при-смене-состояния-ядра)) · [feature](SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md)

### Builds of any branch and config checks

The `lx-build.yml` workflow builds any branch or tag of this repository: a binary, Linux musl, the Android AAR or the Apple xcframework. This way a fix can go onto a device before the release:

```bash
gh workflow run lx-build.yml -f target=android-aar -f branch=<branch>
make -f Makefile.lx lx-check      # build, then sing-box check every config in lx-test/config/
```

## How the fork follows upstream

```
upstream/stable  ──merge──►  lx  =  upstream  +  // lx edits  +  lx files  +  4 fork submodules
                                     │
                                     └─►  tag vX.Y.Z-lx.N  ──►  lx-release.yml  ──►  GitHub Release
```

- **Every `upstream/stable` release is merged by hand, without rebase.** The `lx` branch is never force-pushed. Drift is measured only against `upstream/stable`. The 1.15 line is in the `lx-1.15` branch on top of `upstream/testing` until upstream moves 1.15 to `stable`.
- **The fork's code is kept apart from upstream code.** New code is in its own files behind build tags. Edits in upstream files are marked `// lx:`, and `grep -rn "// lx:"` lists them. The Go module path stays `github.com/sagernet/sing-box`.
- **Four dependencies are forked, each is upstream plus a few commits:** [sing-wireguard-lx](https://github.com/Leadaxe/sing-wireguard-lx) (changes in WireGuard for AmneziaWG and WARP), [sing-tailscale-lx](https://github.com/Leadaxe/sing-tailscale-lx) (path to a peer, login with a new key), [sing-tun-lx](https://github.com/Leadaxe/sing-tun-lx) (accept loop recovery, `rp_filter` put back when auto-redirect closes, idle limit of a half-closed spliced connection), [utls-lx](https://github.com/Leadaxe/utls-lx) (`chrome_155` preset, handshake state released after the handshake). AmneziaWG itself is implemented in the core; tests compare it with the port of the reference, [wireguard-go-awg2-lx](https://github.com/Leadaxe/wireguard-go-awg2-lx).
- **Fixes to upstream are temporary.** Each is covered by a test and recorded in the [HOTFIXES registry](SPECS/FEATURES/004-HOTFIXES/FEATURE.md) with the condition for removing it.
- **Releases.** Tags `vX.Y.Z-lx.N` are stable, `-rc.N` / `-alpha.N` / `-beta.N` are pre-releases. Procedure — [release runbook](docs-lx/lx-release-runbook.md) ([RU](docs-lx/lx-release-runbook.ru.md)); notes — [`docs-lx/releases/`](docs-lx/releases/); engineering log — [lx-changelog.md](docs-lx/lx-changelog.md).
- **The rules and specs are public.** The general rules are in [CONSTITUTION](SPECS/CONSTITUTION.md), the state of features in [`SPECS/FEATURES`](SPECS/FEATURES/README.md), tasks in [`SPECS/TASKS`](SPECS/README.md). How to propose a feature and prepare a PR is described in [CONTRIBUTING.md](CONTRIBUTING.md).

The fork develops the client side: outbounds and endpoints. The only inbound it adds is `trusttunnel`.

## Known issues and common questions

### Xray Mux.Cool is not sing-box `multiplex`

Xray's `mux` (Mux.Cool) and the `multiplex` block in sing-box are different protocols. `multiplex` uses sing-mux (`smux` / `yamux` / `h2mux`) and works only if the server runs sing-box with multiplex enabled. An Xray server does not understand it, and the node stops passing traffic. So do not translate `mux` from an Xray link or subscription into `multiplex`; drop it. This does not affect UDP: a `vless` outbound packs it as XUDP by default, see `packet_encoding` in the [VLESS outbound](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/) reference.

### REALITY: `reality verification failed` after the server updated Xray

Set the `chrome`, `firefox` or `safari` fingerprint and leave `key_share` empty; more in the [REALITY](#reality-works-with-current-xray-servers-including-post-quantum-x25519mlkem768) section. If the handshake hangs with no error, the network is losing the second segment of the ClientHello: add `"fragment": "record"` to the `tls` block or a `detour`. Symptom table — [xray-protocols-explained.md §2.7](docs-lx/xray-protocols-explained.md#27-typical-failures) ([RU](docs-lx/xray-protocols-explained.ru.md#27-типичные-отказы)).

## Documentation

| Topic | Document |
|---|---|
| Index of the documentation | [docs-lx/README.md](docs-lx/README.md) ([RU](docs-lx/README.ru.md)) — every document of the section and the question it answers |
| Architecture map | [leadaxe.github.io/sing-box-lx](https://leadaxe.github.io/sing-box-lx/) ([RU](https://leadaxe.github.io/sing-box-lx/?lang=ru)) — interactive: the layers of the core, the path of a packet, step-by-step scenarios with links to the code; the 1.15 line |
| Config overview | [docs-lx/lx-config.md](docs-lx/lx-config.md) ([RU](docs-lx/lx-config.ru.md)) — every feature, its keys and defaults, with examples |
| All fields in one config | [docs-lx/lx-config-example.md](docs-lx/lx-config-example.md) ([RU](docs-lx/lx-config-example.ru.md)) — a commented reference for config generators |
| The root `lx` block | [docs-lx/lx-block.md](docs-lx/lx-block.md) ([RU](docs-lx/lx-block.ru.md)) — the fork's global keys: `wg`, `masque`, `trusttunnel`, `detour`, `sniff_guard`, `fast_fail`, `impair_profiles` |
| Groups and chains | [lx-urltest.md](docs-lx/lx-urltest.md) ([RU](docs-lx/lx-urltest.ru.md)) · [lx-chain.md](docs-lx/lx-chain.md) ([RU](docs-lx/lx-chain.ru.md)) · [lx-dns-group.md](docs-lx/lx-dns-group.md) ([RU](docs-lx/lx-dns-group.ru.md)) |
| Protocols & transports | [docs-lx/protocols-transports.md](docs-lx/protocols-transports.md) ([RU](docs-lx/protocols-transports.ru.md)) — XHTTP, AmneziaWG, MASQUE, REALITY, VLESS `encryption`, TrustTunnel in depth |
| How the Xray protocols work | [docs-lx/xray-protocols-explained.md](docs-lx/xray-protocols-explained.md) ([RU](docs-lx/xray-protocols-explained.ru.md)) — REALITY, Vision, XHTTP, VLESS `encryption`: mechanics, Xray ↔ sing-box-lx examples |
| How AmneziaWG works | [docs-lx/amneziawg-explained.md](docs-lx/amneziawg-explained.md) ([RU](docs-lx/amneziawg-explained.ru.md)) — three obfuscation layers, the MTU budget, `awg.conf` ↔ endpoint |
| Packet size in a tunnel | [docs-lx/mtu-ipv6-quic.md](docs-lx/mtu-ipv6-quic.md) ([RU](docs-lx/mtu-ipv6-quic.ru.md)) — MTU, IPv6 and QUIC: one rule for every node type, what the core adjusts itself, an index of symptoms |
| How MASQUE works | [docs-lx/masque-explained.md](docs-lx/masque-explained.md) ([RU](docs-lx/masque-explained.ru.md)) — the path of a packet, HTTP/3 and HTTP/2, the WARP profile, packet size, idle and wake, typical failures |
| Which WARP servers answer | [docs-lx/warp-servers-2027-01.md](docs-lx/warp-servers-2027-01.md) ([RU](docs-lx/warp-servers-2027-01.ru.md)) — addresses and ports for WireGuard, HTTP/3 and HTTP/2, measured from three networks |
| How TrustTunnel works | [docs-lx/trusttunnel-protocols-explained.md](docs-lx/trusttunnel-protocols-explained.md) ([RU](docs-lx/trusttunnel-protocols-explained.ru.md)) — the wire format, the session model, outbound and inbound |
| Energy guide | [docs-lx/lx-energy.md](docs-lx/lx-energy.md) ([RU](docs-lx/lx-energy.ru.md)) — sleep levels, `tolerance: false`, a mobile config |
| Sniffers | [docs-lx/lx-sniff.md](docs-lx/lx-sniff.md) ([RU](docs-lx/lx-sniff.ru.md)) |
| A connection's path through the core | [docs-lx/lx-connection-path.md](docs-lx/lx-connection-path.md) ([RU](docs-lx/lx-connection-path.ru.md)) — two rule passes, sniffing, refusal versus break, `lx.fast_fail` |
| `lxd` operator's guide | [docs-lx/lxd-daemon.md](docs-lx/lxd-daemon.md) ([RU](docs-lx/lxd-daemon.ru.md)) |
| Core state API | [docs-lx/lxd-grpc-api.md](docs-lx/lxd-grpc-api.md) ([RU](docs-lx/lxd-grpc-api.ru.md)) — calls and fields for the daemon and the Android AAR; [lx-observability.md](docs-lx/lx-observability.md) ([RU](docs-lx/lx-observability.ru.md)) — the `CommandClient` methods the fork adds |
| Command line | [docs-lx/lx-cli.md](docs-lx/lx-cli.md) ([RU](docs-lx/lx-cli.ru.md)) — `sing-box api` for a running core and `sing-box tools` |
| Network impairment | [docs-lx/lx-impair.md](docs-lx/lx-impair.md) ([RU](docs-lx/lx-impair.ru.md)) — the keys of `impair`, profiles, schedules, recipes |
| OpenWrt walkthrough | [docs-lx/openwrt-vpn-ssid.md](docs-lx/openwrt-vpn-ssid.md) ([RU](docs-lx/openwrt-vpn-ssid.ru.md)) · [installer scripts](scripts-lx/openwrt/README.md) |
| Who uses the core | [docs-lx/consumers.md](docs-lx/consumers.md) ([RU](docs-lx/consumers.ru.md)) |
| Releases | [release notes](docs-lx/releases/) · [lx-changelog.md](docs-lx/lx-changelog.md) · [release runbook](docs-lx/lx-release-runbook.md) ([RU](docs-lx/lx-release-runbook.ru.md)) |
| Reference cores | [docs-lx/lx-reference-cores.md](docs-lx/lx-reference-cores.md) ([RU](docs-lx/lx-reference-cores.ru.md)) — where to look for wire-protocol answers |
| Spec Kit | [SPECS/FEATURES](SPECS/FEATURES/README.md) · [SPECS/TASKS](SPECS/README.md) · [CONSTITUTION](SPECS/CONSTITUTION.md) · [CONTRIBUTING](CONTRIBUTING.md) |
| sing-box | [SagerNet/sing-box](https://github.com/SagerNet/sing-box) · [documentation](https://sing-box.sagernet.org/) — the platform this core is built on: protocols, routing, the TUN stack, `libbox` |
| Protocol origins | [XTLS/Xray-core](https://github.com/XTLS/Xray-core) (XHTTP, REALITY, VLESS encryption) · [amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) · [Cloudflare WARP / MASQUE](https://developers.cloudflare.com/warp-client/) |

## Repository map

| Path | Purpose |
|------|---------|
| `Makefile.lx` | build with the lx tag set and the `-lx` version: `lx-build`, `lx-check`, `lx-print-tags`, `lx-libbox`, `lx-proto`, `lx-docs-check` |
| `.github/workflows/lx-ci.yml`, `lx-release.yml`, `lx-build.yml` | CI, release on `v*-lx.*` tags, on-demand builder for any branch |
| `SPECS/`, `docs-lx/` | Spec Kit and the fork's documentation (EN + RU) |
| `lx-test/`, `scripts-lx/openwrt/` | sample configs and live stands; the router installer for `lxd` |
| `transport/v2rayxhttp/`, `option/v2ray_xhttp.go` | XHTTP |
| `transport/wireguard/`, `option/wireguard_awg.go`, `submodules/sing-wireguard` | AmneziaWG, self-heal and peer status of WireGuard |
| `protocol/wireguard/*_lx.go` | sleep, lazy build and the manual switch of WireGuard endpoints |
| `protocol/tailscale/*_lx.go`, `submodules/sing-tailscale` | status, login and Taildrop of Tailscale |
| `protocol/masque/` (`*_lx.go`), `transport/masque/` (`*_lx.go`), `option/masque_client_lx.go`, `common/lxmss/` | MASQUE / CONNECT-IP: the WARP profile, sleep and smaller TCP segments over IPv6 of `masque-client` |
| `route/fast_fail*_lx.go` | `lx.fast_fail` |
| `transport/trusttunnel/`, `protocol/trusttunnel/`, `option/trusttunnel.go` | TrustTunnel |
| `protocol/chain/`, `option/chain_lx.go` | `chain` |
| `protocol/impair/`, `option/impair_lx.go` | `impair` |
| `common/tls/` (`*_lx*`), `submodules/utls` | REALITY key share, fragmentation, fingerprint presets |
| `common/sniff/*_lx.go` | sniffers |
| `dns/transport/group/`, `common/dnstrack/` | DNS group and the query trace behind `SubscribeDNSQueries` |
| `experimental/libbox/`, `daemon/` (`lx:` edits), `lxd/` | `CommandClient` extensions and the daemon |
| `submodules/sing-tun` | fork submodule for the TUN stack |

## Support the project

sing-box-lx is free and has no paid features. Ways to help, with and without money — **[docs-lx/donate.md](docs-lx/donate.md)** ([RU](docs-lx/donate.ru.md)).

## License

**GPL-3.0**, inherited from sing-box. The fork's edits are marked `// lx` and distributed under the same license. This is an unofficial fork, not affiliated with SagerNet.
