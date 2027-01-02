# sing-box-lx — configuration of the downstream features

> 🌐 Русская версия: **[lx-config.ru.md](lx-config.ru.md)**.

> 🧭 **Where to look.** The fork's documentation has three levels, by the reader's question:
> [lx-config](lx-config.md) — what the fork has, every key in one line and how to enable it;
> features with their own logic have a separate document with examples: [lx-urltest](lx-urltest.md),
> [lx-dns-group](lx-dns-group.md), [lx-chain](lx-chain.md), [lx-block](lx-block.md),
> [lx-sniff](lx-sniff.md), [lx-energy](lx-energy.md), [lx-observability](lx-observability.md), [lx-impair](lx-impair.md);
> how a connection goes through the core — two rule passes, sniffing, `lx.fast_fail` — is in [lx-connection-path](lx-connection-path.md);
> [protocols-transports](protocols-transports.md) — every field, type, default, error text;
> [xray-protocols-explained](xray-protocols-explained.md), [amneziawg-explained](amneziawg-explained.md) and [masque-explained](masque-explained.md) —
> how it works, why, how the fork does it and how it differs from vanilla.

## Contents

- [Features and build tags](#features-and-build-tags)
- [0. Every field at a glance (exhaustive example)](#0-every-field-at-a-glance-exhaustive-example)
- [1. XHTTP transport](#1-xhttp-transport)
- [2. AmneziaWG 2.0/3.x (AWG2, AWG3)](#2-amneziawg-203x-awg2-awg3)
- [3. urltest node selection modes](#3-urltest-node-selection-modes)
- [4. MASQUE — Cloudflare WARP](#4-masque--cloudflare-warp)
- [5. DNS server group](#5-dns-server-group)
- [6. VLESS `encryption` — post-quantum layer](#6-vless-encryption--post-quantum-layer)
- [7. REALITY `key_share` — hybrid or classical ClientHello](#7-reality-key_share--hybrid-or-classical-clienthello)
- [8. Observability (CommandClient extensions)](#8-observability-commandclient-extensions)
- [9. ClientHello under `detour` — no default](#9-clienthello-under-detour--no-default)
- [10. `chain` outbound — a virtual multi-hop path of groups and nodes](#10-chain-outbound--a-virtual-multi-hop-path-of-groups-and-nodes)
- [11. Protocol sniffers for LAN traffic](#11-protocol-sniffers-for-lan-traffic)
- [12. Validate & build](#12-validate--build)
- [13. The `lx` root block](#13-the-lx-root-block)
- [14. Tailscale: turning Taildrop off](#14-tailscale-turning-taildrop-off)
- [15. `impair` outbound — a degraded link for testing](#15-impair-outbound--a-degraded-link-for-testing)
- [16. Linux: `auto_redirect` and `rp_filter`](#16-linux-auto_redirect-and-rp_filter)

---

## Features and build tags

`sing-box-lx` is upstream [sing-box](https://github.com/SagerNet/sing-box) plus the features in this table. A feature with a build tag exists only in a build with that tag; the rest are in every build:

| Feature | Build tag | Where it lives in config | Included in |
|---------|-----------|--------------------------|-------------|
| **XHTTP** transport (Xray-compatible) | `with_xhttp` | `transport.type: "xhttp"` on a VLESS / VMess / Trojan outbound | desktop + mobile |
| **AmneziaWG 2.0/3.x** (AWG2, AWG3) | `with_awg` | extra fields on a `wireguard` endpoint | desktop + mobile |
| **MASQUE** (CONNECT-IP / WARP): the WARP layer and sleep for the upstream `masque-client` endpoint | — (HTTP/3 needs `with_quic`, it is in `LX_TAGS`) | `endpoints[].type: "masque-client"` + `profile`, `private_key`, `public_key` — [§4](#4-masque--cloudflare-warp) | desktop + mobile |
| **TrustTunnel** outbound and inbound | `with_trusttunnel` (+ `with_quic` for HTTP/3) | `outbounds[].type` / `inbounds[].type: "trusttunnel"`; fields — [protocols-transports.md §6](protocols-transports.md#6-trusttunnel-outbound-and-inbound), the global `lx.trusttunnel.idle_timeout` — [lx-block.md](lx-block.md#lxtrusttunnel--trusttunnel-outbounds) | desktop + mobile |
| **Idle-suspend** | `with_lx_idle_suspend` | `lx.wg.idle.suspend` (+ `suspend_reachable`, `teardown`) | mobile only (AAR) |
| **Root `lx` block** | — (always parsed) | `lx.wg`, `lx.masque`, `lx.trusttunnel`, `lx.detour`, `lx.sniff_guard`, `lx.fast_fail`, `lx.impair_profiles` — the fork's global settings, [lx-block.md](lx-block.md) | desktop + mobile |
| **DNS server group** | — (always built) | `dns.servers[].type: "group"` | desktop + mobile |
| **VLESS `encryption`** | — (always built) | `encryption` on a `vless` outbound | desktop + mobile |
| **`lxd` daemon** | `with_lxd` | not a config key — the `sing-box lxd` subcommand + `<state-dir>/daemon.json`; see [lxd-daemon.md](lxd-daemon.md) | desktop / server (not Win7, not AAR) |
| **`urltest` load balancer**: `balancer`, `failover`, `tolerance: false` | — (always built) | `mode`, `tolerance` and `balancer` on `urltest`: a pool with stickiness and self-heal, a reserve in list order, or holding a node until it fails — [§3](#3-urltest-node-selection-modes) | desktop + mobile |
| **`chain` outbound** | `with_lx_chain` | `outbounds[].type: "chain"` — a multi-hop path of groups and nodes | desktop + mobile |
| **`impair` outbound** | `with_lx_impair` | `outbounds[].type: "impair"` — a link degraded on purpose for testing, [§15](#15-impair-outbound--a-degraded-link-for-testing) | desktop + mobile |
| **REALITY `key_share` and `client_version`** | `with_utls` | `tls.reality` on an outbound, [§7](#7-reality-key_share--hybrid-or-classical-clienthello) | desktop + mobile |
| **LAN protocol sniffers** | — (always built) | the `sniffer` list of the `sniff` action and the `protocol` matcher, [§11](#11-protocol-sniffers-for-lan-traffic) | desktop + mobile |
| **CommandClient extensions** | `with_lx_command` | not a config key — client API methods, [§8](#8-observability-commandclient-extensions) | desktop + mobile |
| **Taildrop off** | `with_tailscale` | `disable_taildrop` on a `tailscale` endpoint, [§14](#14-tailscale-turning-taildrop-off) | desktop + mobile |

`make -f Makefile.lx lx-build` builds the desktop/CLI binary: the output is `sing-box` with version
`…-lx.N`. The build has every tag of the table except `with_lx_idle_suspend`; the full list is
`LX_TAGS` in `Makefile.lx`. Without its tag a feature is absent: an `xhttp` transport, an AWG field
or `"type": "chain"` fails the load with an error that names the reason. The `lx.wg.idle` keys are
the exception: a build without their tag ignores them with a warning.

The `with_lx_idle_suspend` tag goes only into the mobile AAR (`make -f Makefile.lx lx-libbox`), not into
the desktop `LX_TAGS`. It suspends idle WireGuard/AmneziaWG endpoints: their sockets are closed and
their timers stop. The `lx.wg.idle` keys and what a desktop
binary does with them are in [lx-block.md](lx-block.md#lxwg--wireguard--amneziawg-endpoints); the
energy model and the recommended mobile configuration are in [lx-energy.md](lx-energy.md).

Upstream's `on_demand` key (1.15) on a WireGuard endpoint combines with `lx.wg`: such an endpoint
sleeps as soon as nothing in the routing tree references it and no live connection runs through it, the others by the `lx.wg` windows. The
endpoint state (`asleep`, switched off by hand) is one for both mechanisms.

The `stack` key of a `tun` inbound is deprecated upstream and prints a warning. The 1.15 line has no
`with_gvisor` tag, so `stack: "gvisor"` and `stack: "mixed"` load and run on the sing-tun stack, as
without the key.

> ⚠️ The keys and UUIDs below are placeholders: a config with them does not connect. Put in your own, and keep a config with a private or pre-shared key out of any repository.

---

## 0. Every field at a glance (exhaustive example)

One config that carries every field of the fork's features with comments: the default and
the allowed values of each. It is a reference for those who write a config generator, not a
working setup: some fields are mutually exclusive or server-only. The whole example is in
[lx-config-example.md](lx-config-example.md).

---

## 1. XHTTP transport

XHTTP is the Xray transport (`splithttp`/`xhttp`): the proxy goes inside ordinary HTTP requests,
so it passes through a CDN. It attaches to VLESS, VMess and Trojan through the `transport` block
and works with TLS and REALITY; it is incompatible with XTLS-Vision. The HTTP version is set by
`tls.alpn`: HTTP/2 by default, exactly `["h3"]` — HTTP/3, exactly
`["http/1.1"]` — HTTP/1.1. REALITY is always HTTP/2, a node without TLS — HTTP/1.1. The placement and
padding fields are opt-in: without them the client sends the session id and the packet number in
the path and the padding in `Referer`. It needs the `with_xhttp` build tag.

| Key | Default | What it sets |
|-----|---------|--------------|
| `mode` | `auto` | `auto` (`stream-one` on REALITY, `packet-up` otherwise), `packet-up`, `stream-up`, `stream-one` |
| `host` | `Host` from `headers`, else SNI or server address | the `Host` header |
| `path` | `""` | the path prefix; the session id and packet number are appended as segments |
| `headers` | — | extra headers on every request; names are case-insensitive |
| `x_padding_bytes` | `"100-1000"` | padding length in bytes, a string `"min-max"` or `"n"` |
| `no_grpc_header` | `false` | do not send `Content-Type: application/grpc` in `stream-one` and `stream-up` |
| `session_placement` | `path` | where the session id goes: `path`, `query`, `header`, `cookie` |
| `session_key` | `X-Session` / `x_session` | the field name carrying the session id when it is not in the path |
| `seq_placement` | `path` | where the `packet-up` packet number goes: `path`, `query`, `header`, `cookie` |
| `seq_key` | `X-Seq` / `x_seq` | the field name carrying the packet number when it is not in the path |
| `session_table` | — | the alphabet of a random session id; without it the id is a UUID |
| `session_length` | — | the session id length, `"min-max"` or `"n"`; only with `session_table` |
| `uplink_data_placement` | `auto` (= `body`) | where upload data goes: `body`, `header`, `cookie`; the last two are `packet-up` only |
| `uplink_data_key` | `X-Data` / `x_data` | the header or cookie name carrying upload data |
| `uplink_chunk_size` | `"3000-4000"` in `header`, `"2048-3072"` in `cookie` | the upload chunk size in base64 characters, `"min-max"` |
| `uplink_http_method` | `POST` | the upload request method; `GET` is `packet-up` only |
| `x_padding_obfs_mode` | `false` | configurable `x_padding_*` padding instead of the padding in `Referer` |
| `x_padding_placement` | `queryInHeader` | where the padding goes: `cookie`, `header`, `query`, `queryInHeader` |
| `x_padding_key` | `x_padding` | the cookie or parameter name carrying the padding |
| `x_padding_header` | `X-Padding` | the header name carrying the padding |
| `x_padding_method` | `repeat-x` | `repeat-x` (`X` characters) or `tokenish` (base62) |
| `sc_max_each_post_bytes` | `"1000000-1000000"` | the threshold after which an upload POST is split |
| `sc_min_posts_interval_ms` | `"30-30"` | the pause between upload POSTs, ms |
| `xmux` | — | the HTTP connection pool: `max_connections` (`3-3`), `max_concurrency`, `c_max_reuse_times`, `h_max_request_times` (`600-900`), `h_max_reusable_secs` (`1800-3000`), `h_keep_alive_period` |

The `xmux` defaults apply only to an absent or empty block: once any of its keys is set, the ranges
left out are unlimited. `max_connections` and `max_concurrency` exclude each other.

Values above the limit are reduced to it with a warning in the log, and the config loads: `x_padding_bytes` 65535,
`session_length` 1024, `sc_max_each_post_bytes` 16777216, `sc_min_posts_interval_ms` 60000, `max_connections` 1024.

`sc_max_concurrent_posts`, `server_max_header_bytes`, `no_sse_header`, `sc_max_buffered_posts` and
`sc_stream_up_server_secs` are accepted for compatibility with Xray links; the client does not use
them.

```jsonc
{
  "type": "vless", "tag": "xhttp-out", "server": "example.com", "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true, "server_name": "example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64>", "short_id": "0123abcd" }
  },
  "transport": { "type": "xhttp", "mode": "stream-one", "path": "/xhttp" }
}
```

> 📖 Every key, `xmux`, HTTP versions, examples behind a CDN and diagnostics are in
> [protocols-transports.md §1](protocols-transports.md#1-xhttp-transport); how XHTTP works is in
> [xray-protocols-explained.md](xray-protocols-explained.md).

---

## 2. AmneziaWG 2.0/3.x (AWG2, AWG3)

AmneziaWG is WireGuard that hides the shape of its packets from DPI: junk packets before the
handshake, padding, its own headers and decoys that look like another protocol. It is an ordinary
`wireguard` endpoint with extra fields at the endpoint root, as in the `[Interface]` section of an
`awg-quick` file; without them the endpoint works as plain WireGuard. The parameters are not
negotiated: `s1`–`s4`, `h1`–`h4` and `header_protection_key` must match the server, the rest act on
the client only. AWG 3.x is the Amnezia `amnezia-awg2` container
with `protocol_version` 3.x. It needs the `with_awg` build tag.

| Key | Default | What it sets |
|-----|---------|--------------|
| `jc`, `jmin`, `jmax` | `0` | the number of junk packets before the handshake and their size |
| `s1`, `s2` | `0` | junk before the INIT and RESPONSE handshake messages |
| `s3`, `s4` | `0` | AWG 2.0: junk before the cookie reply and before every data packet; with `s4` the default `mtu` is 1280, not 1408 |
| `h1`–`h4` | `1`–`4`, as in WireGuard | magic headers of the four message types: a number or a non-overlapping `"min-max"` range |
| `i1`–`i5` | `""` | decoys before the handshake in tag format: `<b 0x…>`, `<r N>`, `<t>`, `<c>`, `<rc N>`, `<rd N>` |
| `id`, `ip`, `ib` | `""` | sugar instead of a hand-written `i1`: a `quic`, `dns`, `stun` or `sip` decoy with domain `id` and browser `ib` |
| `header_protection_key` | — | AWG 3.x: the header encryption key, set by the server; with it `s1`–`s4` are at least 12 |
| `content_padding_addition` | — | AWG 3.x: extra padding inside data packets, a number or `"min-max"` |
| `rekey_after_time`, `rekey_timeout`, `reject_after_time` | as in WireGuard | AWG 3.x: rekey timings, a number or `"min-max"` seconds |
| `keepalive_timeout`, `max_handshake_attempts` | as in WireGuard | AWG 3.x: the keepalive timeout and the number of handshake attempts, a number or `"min-max"` |
| `random_trailers` | `false` | AWG 3.x: a random-length tail on messages |
| `disable_cookies` | `false` | AWG 3.x: never send or require a cookie reply |
| `peers[].persistent_keepalive_interval` | — | the peer keepalive: seconds, or in AWG 3.x `"min-max"` |

```jsonc
{
  "type": "wireguard", "tag": "awg-out", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  "h1": "43613244-384550127", "h2": "826869626-2105069164",
  "h3": "2124774725-2141151992", "h4": "2144594503-2146278491",
  "id": "www.google.com", "ip": "quic", "ib": "chrome",
  "peers": [{ "address": "server.example.com", "port": 51821,
    "public_key": "<server-public-key-base64>" }]
}
```

### WARP over WireGuard: `profile`

For WARP the endpoint `wireguard` has the key `profile` (line 1.15; it does not need `with_awg`).

| Key | Default | What it sets |
|-----|---------|--------------|
| `profile` | `""` | `cloudflare`: packets in the format of the official WARP client. Any other value is an error of loading |

Ordinary WARP loses its connections when the network changes: the server does not know the client by its new port. The
official client puts a tag into its packets, given by the server, and the session goes on. With `profile` the core does the
same: it takes the tag by itself, there is nothing to write. If the server answers the handshake without a tag, that session goes in the usual format.

```jsonc
{
  "type": "wireguard", "tag": "warp", "mtu": 1280,
  "profile": "cloudflare",
  "address": ["172.16.0.2/32", "2606:4700:110:…/128"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70, "ip": "quic", "id": "www.google.com", "ib": "chrome",   // the masquerade, optional
  "peers": [{ "address": "162.159.192.3", "port": 2408, "reserved": [1, 2, 3],
    "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=" }]
}
```

- **The AmneziaWG masquerade** (`jc`, `i1`–`i5`, `ip`/`id`/`ib`) works together with the key. WARP does not understand changed
  `s1`–`s4` and `h1`–`h4`.
- **`reserved`** is needed by a session in the usual format only; the new format does not use it.
- **Connections survive a change of the network** inside one Cloudflare data centre. If the new network leads to another one,
  in another country or through a VPN, the node makes a new handshake and the exit address changes. After a long loss of the
  link the address may change inside one data centre too: two handshakes in a row without an answer are taken for a sign that
  the old machine of WARP is gone.
- **WARP through WARP**, a WARP node with another WARP node in `detour`: set the key on both. In some cities such a chain does not
  open at all without it, and opens with it: 11 times out of 11 against 0 out of 33, measured in Los Angeles.
- **The key taken out** for a registration that worked with it: for a time WARP answers it now in one format, now in the
  other, and connecting may take 5 seconds longer, seldom 10. A new registration has none of this.

How it works: [the rules of the format](../SPECS/TASKS/211-WARP_PROFILE/ALGORITHM.md). The format was described by the author of
[warp-ram-router](https://github.com/FrgfA4ftfzTdfyyyr5f6tESD3/warp-ram-router), who took the official client apart: thanks for
the work done. Which WARP addresses and ports answer: [measured from three networks](warp-servers-2027-01.md).

> 📖 Every key, the decoy format, the sugar profiles, the MTU budget, `awg.conf` mapping and an
> AWG 3.1 example are in [protocols-transports.md §2](protocols-transports.md#2-amneziawg-203x-awg2-awg3);
> how AmneziaWG works is in [amneziawg-explained.md](amneziawg-explained.md).

---

## 3. urltest node selection modes

Upstream `urltest` always selects the lowest-delay node. The fork adds a way to hold one node, a
pool and a reserve in list order:

| `mode` | Selection | Switches | Checked each `interval` |
|---|---|---|---|
| `fastest` (default) | the fastest node | when another one is faster by `tolerance` or a connection through the current one fails to open | every node |
| `fastest` with `tolerance: false` | the fastest node at selection time | only when the current one fails | only the current node |
| `balancer` | a pool of live nodes | connections are spread over the pool | the pool and a small reserve; every node with `pool_tolerance > 0` |
| `failover` | the first live node in the `outbounds` order | down the list when the current one fails, back up when a node above it answers twice, 2 s apart | the current node and every node above it |

`balancer` keeps a site on its node (stickiness) and recovers from the connections
themselves: a connection that does not open through a dead node opens through the next one, and
the node is replaced with a live one at once. The `url`, `interval`, `idle_timeout` and
`interrupt_exist_connections` fields work as upstream; no build tag is needed.

| Key | Default | What it sets |
|-----|---------|--------------|
| `mode` | `fastest` | `fastest`, `balancer` or `failover`; the former names `least_test` and `round_robin` are accepted with a startup warning |
| `tolerance` | `50` | in `fastest`: the switch threshold in ms, or `false` to hold the node until it fails; `true` is a startup error; not used outside `fastest` (a startup warning) |
| `balancer.pool` | `3` | how many nodes the `balancer` pool holds; the `balancer` block is valid only with `mode: balancer` |
| `balancer.pool_tolerance` | `0` | `0` — a pool of live nodes without comparing delays; `> 0` — the fastest ones, replaced when another wins by more than this many ms |
| `balancer.sticky_hash` | `["process\|source_ip", "base_domain\|process\|dest_ip"]` | what the flow-to-node binding key is built from: `process`, `domain`, `base_domain`, `source_ip`, `dest_ip`, `dest_port`; `\|` joins a chain, the first non-empty one counts; `["none"]` turns it off |

```jsonc
{
  "type": "urltest", "tag": "auto",
  "outbounds": ["proxy-a", "proxy-b", "proxy-c", "proxy-d", "proxy-e"],
  "interval": "15m",
  "mode": "balancer",
  "balancer": { "pool": 3, "pool_tolerance": 0 }
}
```

A reserve: `main-a` and `main-b` first, `reserve` only while both are silent:

```json
{
  "type": "urltest", "tag": "auto",
  "outbounds": ["main-a", "main-b", "reserve"],
  "mode": "failover"
}
```

To hold the fastest node until it fails, use `mode: fastest` with `tolerance: false`: `failover`
goes by list order. Old configs with other mode names — [Former names and
migration](lx-urltest.md#7-former-names-and-migration).

**`balancer` self-heal** works between scheduled checks and has no config keys:

- a connection that does not open through a node is retried once through another slot;
- a node that refuses connections is struck out in under a second; a node that accepts and stays
  silent is skipped by new connections from the 5th second and struck out in 41 s;
- a node is struck out only when it stays silent on its own probe while a control node answers:
  device sleep and network changes leave the pool alone;
- only a node that answered its probe takes an empty slot; the scheduled check keeps a reserve of
  `max(⌈pool/2⌉, 1)` live nodes outside the pool, and they are taken first;
- a site closed to one node moves to the next node of the pool; a node that breaks connections more
  often than the rest or is struck out twice between checks goes to quarantine.

Pool state: `sing-box api group pool <tag>` and `GetPool` (a build with `with_lx_command`,
[§8](#8-observability-commandclient-extensions)).

> 📖 How each mode works — [lx-urltest.md](lx-urltest.md); [pool self-heal](lx-urltest.md#pool-self-heal)
> with failure scenarios and limits; [`failover`](lx-urltest.md#4-failover--first-live-node-in-list-order);
> [`tolerance: false`](lx-urltest.md#holding-a-node-tolerance-false); how a group checks its nodes —
> [lx-urltest.md §5](lx-urltest.md#5-how-a-group-checks-its-nodes); the
> feature — [URLTEST_BALANCE](../SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.md); the self-heal rules —
> [skipping a dead slot in round-robin](../SPECS/TASKS/019-URLTEST/HISTORY.md#task-138).

---

## 4. MASQUE — Cloudflare WARP

The `masque-client` endpoint connects to Cloudflare WARP and other CONNECT-IP ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)) servers:
whole IP packets go over HTTP/3 or HTTP/2, and the core runs its own userspace stack on the tunnel,
like a WireGuard endpoint. The endpoint itself is upstream; the fork adds four keys to it for WARP,
smaller TCP segments over IPv6 on narrow paths and idle sleep. Keys and addresses are taken ready-made from the config: the client registers the device with WARP.
HTTP/3 needs the `with_quic` tag (it is in `LX_TAGS`). A build without it takes the node over HTTP/2, and with
`version: 3` the config does not start ([protocols-transports §3.7](protocols-transports.md#37-http-version)).

The core has no `masque` outbound: a config with `"type": "masque"` does not load
(`unknown outbound type: masque`), and the core does not convert the old entry. How to rewrite the node:
[protocols-transports §3.10](protocols-transports.md#310-migrating-from-the-masque-outbound).

| Key | Without the key | Meaning |
|---|---|---|
| `profile` | no profile, upstream behavior | `cloudflare` fills in the upstream keys that WARP needs (table below). Any other value is a load error |
| `private_key` | — | The WARP registration key, base64 of a DER EC key. At load time the core issues a self-signed client certificate from it |
| `public_key` | — | The WARP server key, base64 of a DER PKIX key: the server is authenticated by it, not by the name in the certificate |
| `handshake.detour` | the tunnel is opened directly | The tag of the node through which the tunnel is opened; the traffic then goes directly, and the exit country is that node's. With the profile only ([how it works and what it asks for](protocols-transports.md#313-opening-through-another-node--handshakedetour)) |
| `handshake.mode` | `"auto"` | The way through that node. `"auto"` is its UDP first, then a temporary tunnel over HTTP/2 if that fails; `"h3"` is UDP only; `"h2"` is the temporary tunnel at once ([when to take which](protocols-transports.md#313-opening-through-another-node--handshakedetour)) |
| `handshake.warmup` | `"auto"` | A full handshake with WARP on the direct line before the connection moves there: without it some networks cut the connection, others let it through only without the handshake. So after an attempt that has not held the next one goes the other way. `true` makes it every time, `false` never ([why](protocols-transports.md#313-opening-through-another-node--handshakedetour)) |

With the profile, `private_key`, `public_key` and the upstream `address` are required: WARP assigns the addresses at
registration and does not send them. `private_key` or `public_key` without the profile is an error.

```jsonc
{
  "type": "masque-client", "tag": "warp",   // in endpoints[]
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC private key>",
  "public_key":  "<base64 DER PKIX public key>",
  "address": ["172.16.0.2/32", "2606:4700:110:…/128"]
}
```

### What the `cloudflare` profile fills in

The profile fills in what is not set explicitly; a key written in the config wins:

| Upstream key | Profile value |
|---|---|
| `protocol` | `cf-connect-ip` |
| `disable_capsule_context_id` | `true`; `false` in the config does not cancel it |
| `http2_connect_mode` | `plain` |
| `mtu` | `1300`: the first QUIC packet of Chrome needs it over IPv6, and WARP drops split IPv6 packets ([details](masque-explained.md#46-over-ipv6-a-packet-must-pass-through-warp-whole)) |
| `keep_alive_period` | `30s`; on h3 the actual period is at most 15 s, half of the QUIC idle timeout (30 s if `idle_timeout` is not set) |
| `headers` | `Host: cloudflareaccess.com`, `Cf-Connect-Proto: cf-connect-ip`, `Pq-Enabled: false`, each one separately |
| `tls.enabled` | `true`, always |
| `tls.server_name` | `www.cloudflare.com`: DPI cuts off the endpoint name, and the endpoint serves the tunnel under any name |
| `tls.client_certificate`, `tls.client_key` | from `private_key`; set in the config together with it is an error |
| `tls.certificate_public_key_sha256` | from `public_key`; set in the config together with it is an error |

The HTTP version is the upstream default; without the profile so are keepalive (10 s) and `mtu` (1280). The same node
can be written with these upstream keys alone, without the profile
([example](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#13-warp-the-short-form-and-the-upstream-keys-lx-115)).
Without the profile the endpoint connects to your own server per RFC 9484, for example `masque-server`.

### Notes

- **`version`**: without the key, h3, and if it is silent for 3 s, h2 starts next to it and the first
  answer opens the tunnel; `2` is h2 at once; `disable_version_fallback`
  turns the fallback off. `1` with the profile is a load error: WARP has no tunnel over HTTP/1.1.
- **`tls.disable_sni`** works with WARP: no name is sent, and the server key is still checked against
  `public_key`. Cores before rc.19 and a node with `tls.utls` need `tls.insecure: true` next to it.
- **The sniffing guard `lx.sniff_guard`** ([§13](#13-the-lx-root-block)) acts on
  `masque-client` as on a node: the `quic` section on h3, the `tls` section on the h2 ClientHello. In
  `nodes.outbound_type` the type is called `masque-client`; a WARP node, short or in full, always counts as
  `sni_mismatch`.
- **A stream-based `detour`** (vless XUDP over ws and the like): the core truncates datagrams that are too long,
  as a socket does, and gives the connection a read deadline that it lacks. Without this
  the tunnel over h3 dropped, and a failed h3 attempt did not return.
- **Outer UDP fragmentation** is allowed by default; `udp_fragment: false` brings the ban back.
- **The packet size of nodes above the endpoint** is fitted to its `mtu` by
  [`lx.detour.mtu_align`](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment).
- **The MTU over HTTP/3** is at most 1408: a larger `mtu` works only over HTTP/2, and the log has the WARN
  `mtu 1440 exceeds the HTTP/3 limit, using 1408`. The packet size of nodes above is counted from no more than
  1408 as well, unless `version` is `2` or `1`.
- **TCP over IPv6 on a narrow path**: over HTTP/3 the node asks servers for smaller segments until
  it knows that the path to WARP carries full-size ones. Otherwise WARP drops them on a path narrower than
  1361 bytes, and downloads hang. There is no key
  ([how it works](protocols-transports.md#37-http-version)).
- **The connection test** shows a single `auth` stage: the age and HTTP version of a live
  tunnel, or waiting for it to come up.
- **Idle sleep**: if `lx.masque.idle_timeout` is set, the tunnel sleeps after
  that long without packets and connections and wakes on the next one. The connection that
  woke it waits for the tunnel up to 15 s. The endpoint has no key of its own; without the shared key the tunnel
  stays up. A `urltest` group that checks nodes more often than this period does not let it
  sleep. Upstream `on_demand` works alongside: it pauses a node that routing does not
  refer to ([sleep rules](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md)).
- **Receive queue**: since rc.16 packets received over HTTP/3 wait in a queue of 1024 with nothing to set. The
  key `lx.masque.receive_queue` is still there and adds one of its own
  ([details](lx-block.md#lxmasque--sleep-and-receive-queue-of-masque-client-endpoints)).
- **The log names the HTTP version** of each session: `tunnel established over h3` or
  `tunnel established over h2 (h3 failed: <error>)` after a fallback
  ([all the lines](masque-explained.md#34-what-the-log-shows)).
- **A connection waits for a tunnel that is coming up**, up to 15 s
  ([who waits and for how long](lx-connection-path.md#while-a-tunnel-is-coming-up-a-connection-waits)).

> 📖 How it works and why, examples behind a relay and typical failures are in
> [masque-explained.md](masque-explained.md); all keys, load errors and migration from the `masque`
> outbound are in [protocols-transports.md §3](protocols-transports.md#3-masque-connect-ip--warp).

---

## 5. DNS server group

The `group` type in `dns.servers[]` puts several DNS servers behind one tag: if one server does
not answer, the query goes to the others. The group remembers servers' errors and wins and picks
among clean ones: `stable` holds the current one, `fastest` takes the one that most often answered
first, `parallel` asks everyone at once. The `hosts` key answers local names before the network is
asked. No build tag is needed.

| Key | Default | What it sets |
|-----|---------|--------------|
| `servers` | required | tags of the group's servers, at least one |
| `mode` | `stable` | `stable`, `fastest` or `parallel` |
| `error_ttl` | `2m` | how long a server's error is remembered |
| `win_ttl` | `5m` | how long a server's win is remembered; `fastest` only |
| `hosts` | — | tags of `hosts`-type servers asked first |

```jsonc
{ "type": "group", "tag": "public", "servers": ["google", "cloudflare"], "mode": "stable" }
```

> 📖 How the group picks a server, `hosts` for the servers' own addresses and examples are in
> [lx-dns-group.md](lx-dns-group.md).

---

## 6. VLESS `encryption` — post-quantum layer

The `encryption` field on a `vless` outbound turns on the `mlkem768x25519plus` handshake inside
VLESS. The layer sits below VLESS and above the transport, independent of REALITY. A server with
`decryption` configured silently drops a connection without this layer right after the transport
comes up. The fork carries only the client half; no build tag is needed.

| Key | Default | What it sets |
|-----|---------|--------------|
| `encryption` | `""` | `""` or `"none"` — the layer is off; otherwise the string `mlkem768x25519plus.<native\|xorpub\|random>.<0rtt\|1rtt>[.<padding>…].<key>` |

```jsonc
{
  "type": "vless", "tag": "pq-node", "server": "example.com", "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64url ML-KEM-768 key>",
  "transport": { "type": "ws", "path": "/ws" }
}
```

> ⚠️ In a subscription the value comes as `settings.vnext[0].users[0].encryption`. A config
> generator must move it to the flat `encryption` field next to `uuid`.

> 📖 The string segments, load errors and the subscription check are in
> [protocols-transports.md §5.5](protocols-transports.md#55-the-encryption-field-on-vless); how the
> layer works is in [xray-protocols-explained.md §5](xray-protocols-explained.md#5-vless-encryption-the-post-quantum-layer).

---

## 7. REALITY `key_share` — hybrid or classical ClientHello

The `chrome`, `firefox` and `safari` browser fingerprints send the hybrid post-quantum
`X25519MLKEM768` key share, and the ClientHello becomes three times longer: two TCP segments
instead of one. New Xray servers (from v26.9.8) require the hybrid, while some networks lose such
a hello. The core does not choose between "the server rejects" and "the network loses", so the
choice is set per node.

| Key | Default | What it sets |
|-----|---------|--------------|
| `tls.reality.key_share` | `""` | `""` — as the fingerprint carries; `"classical"` — strip the hybrid (Xray < v26.9.8 only); `"hybrid"` — require the hybrid, an error at once on a fingerprint without it |
| `tls.reality.client_version` | unset = `26.3.27` | the client version the server checks against its `minClientVer` / `maxClientVer`: three numbers 0–255 separated by dots, for example `"0.0.1"`. Only for a server whose operator set other bounds; a malformed value fails at load |

```json
"reality": { "enabled": true, "public_key": "…", "short_id": "0123abcd", "key_share": "classical" }
```

For a new server on such a network, ClientHello splitting (`"fragment": "record"`) and `detour` remain.

> 📖 Which fingerprint sends what, hello sizes and errors are in
> [protocols-transports.md §5.2](protocols-transports.md#52-fingerprints-and-the-hybrid-key-share);
> how REALITY works is in [xray-protocols-explained.md §2](xray-protocols-explained.md#2-reality).

---

## 8. Observability (CommandClient extensions)

The fork adds methods to libbox's `CommandClient` through which a client sees groups, the pool,
chains, rules, the running config and DNS queries without scraping logs. This is an API, not
config keys: the methods work in a build with `with_lx_command` (part of
`make -f Makefile.lx lx-build`); a core without the tag answers `Unimplemented`.

| Method | What it returns or does |
|--------|-------------------------|
| `URLTestOutbound(tag, link, timeout)` | an on-demand delay test of one node; the delay comes only in the reply and does not change the core's delay record |
| `GetRules()` | the route and DNS rule table and its finals, with a match count and traffic per rule |
| `GetURLViaOutbound(tag, link, timeout, maxBytes, headers)` | an HTTP GET through one node with the response body: the exit IP, for example |
| `StartConnectionTest(request, handler)` | a test of one connection stage by stage: rules, group, DNS, tunnel, TLS |
| `GetGroups()` | outbound groups and their choice; at most 10 nodes per group |
| `GetGroup(tag)` | one group with all its nodes, settings and check state |
| `GetOutbounds()` | a flat list of outbounds and endpoints; for WG/AWG and Tailscale — state, for WG/AWG also idle time |
| `GetPool(groupTag)` | the `balancer` pool slots with state and counters |
| `GetPoolState(groupTag)` | the same plus moved keys, address problems and the freeze |
| `GetDNSGroups()` | the live state of every `group` DNS server |
| `GetRunningConfig()` | the canonical JSON of the running config |
| `GetEffectiveConfig()` | the same config after the lx pre-pass: chain hops added, `detour` of taken-over nodes rewritten, MTU aligned |
| `GetOutboundConfig(tag)` | one node as written, as built, and the list of changes between them |
| the `CommandDNS` command in the client options | a live stream of DNS queries into the handler's `WriteDNSQuery`; `DNSIncludeAnswers` adds the answers (gRPC `SubscribeDNSQueries`) |
| `ClearDNSCache()` | clears the DNS answer cache, the system DNS cache and the reverse mapping; FakeIP is not touched |
| `GetChainStatus(tag)` | the state of one `chain` outbound by position |
| `SetChainPositionEnabled(chainTag, position, enabled)` | turns a chain position off and on at runtime |
| `SetEndpointEnabled(tag, enabled)` | turns a WG/AWG or Tailscale endpoint off and on at runtime |
| `GetWireGuardStatus(tag)`, `GetTailscaleStatus(tag)` | the state of one endpoint and its peers; for WG/AWG also idle time, handshake and traffic per peer |
| `GetMasqueStatus(tag)` | the tunnel of one `masque-client` endpoint: state, HTTP version, time of opening, last errors |
| `TailscaleLogin(tag, authKey)` | starts a Tailscale login without restarting the core |
| `StartSTUNTestWithStages(server, tag, handler)` | a STUN test; with an empty tag it goes through the router and reports its stages |
| `SetImpair`, `ScheduleImpair`, `GetImpairStatus` | change and show the line of an `impair` outbound, [§15](#15-impair-outbound--a-degraded-link-for-testing) |

Connections in the stream carry a `detourList` field — the path through `detour` to the final
outbound.

```sh
sing-box api group pool auto     # the balancer pool of group auto (a build with with_lx_command)
```

> 📖 The fields of the methods and their values are in [lx-observability.md](lx-observability.md), the
> same calls over gRPC in [lxd-grpc-api.md](lxd-grpc-api.md).

---

## 9. ClientHello under `detour` — no default

A relay that reads the SNI from the ClientHello and sends the connection to that name (Xray
`sniffing` with `destOverride` without `routeOnly`) takes a node with a masking SNI (REALITY, WARP)
to someone else's host. Such a relay cannot parse a split ClientHello. Without the
`lx.sniff_guard` block the core splits the ClientHello as upstream — only on nodes with `fragment`;
under a `detour` without a kernel socket below, the node's `segment` or
`disorder` split is dropped by `lx.detour.strip` by default, `"fragment": "record"` stays. The block turns protection on for
paths through relays and learns from connection outcomes; its keys are in [§13](#13-the-lx-root-block).

```json
"lx": { "sniff_guard": { "tls": { "method": "record_fragment" } } }
```

> 📖 The methods, the path labels and the node keys next to the block are in
> [lx-block.md](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni).

---

## 10. `chain` outbound — a virtual multi-hop path of groups and nodes

The `chain` outbound builds a multi-hop path from existing nodes and groups. Each position is chosen
by its own group with all of its logic, and the chain follows the choice. At config load every node
reached on a position ≥ 1, group members included, gets `detour` onto the hop of the position below,
`<tag>#<i−1>`, an internal outbound of type `chain-hop`; the node's own `detour` is overridden. A
node keeps one instance and one path, and a group on a position checks the instances that carry
its traffic. MTU alignment and the strip filters of `lx.detour` act on these nodes as on any node
under `detour`. It needs the `with_lx_chain` build tag (in the desktop `LX_TAGS` and in the AAR).

| Key | Default | What it sets |
|-----|---------|--------------|
| `outbounds` | required | position tags in packet order, from the client to the exit; at least two, all different |
| `rewrite` | `{}` | a merge-patch to the config of taken-over nodes by node type at positions ≥ 1; it cannot touch `detour`, and the server, the credentials and the check of the server stay as in the node |
| `interrupt_exist_connections` | `false` | on a position toggle, also cut the user connections through the chain |

`idle_timeout`, `strip_evasion` and `strip` in a chain fail the load, and the error says what replaced
them.

```jsonc
{
  "type": "chain",
  "tag": "via-three",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],
  "rewrite": { "wireguard": { "mtu": 1200 } }
}
```

> 📖 How the hops work, the load errors, the toggle, observability and limits are in [lx-chain.md](lx-chain.md).

---

## 11. Protocol sniffers for LAN traffic

A router recognises VPN tunnels and calls of LAN devices by their first packet and routes them by
rules. The names below go into the `sniffer` list of the `sniff` action and into the `protocol`
matcher. `wireguard` and `tailscale-disco` are upstream's; the fork adds `openvpn`, `ike` and `sip`
and extends `wireguard` to packets with non-zero reserved bytes (Cloudflare WARP) and to data
packets, and `bittorrent` to Mainline DHT. The fork's sniffers run before the upstream uTP sniffer,
which would otherwise label WireGuard as `bittorrent`. Only the first packet is looked at, so
obfuscated tunnels and RTP are not recognised.

| Name | Network | What it recognises |
|------|---------|--------------------|
| `wireguard` | UDP | WireGuard handshake and data packets by size |
| `openvpn` | UDP, TCP | the first OpenVPN packet: plain, tls-auth, tls-crypt |
| `ike` | UDP | the first IKE (IPsec) packet, IKEv2 and IKEv1 |
| `tailscale-disco` | UDP | the Tailscale disco ping; the tunnel itself shows as `wireguard` |
| `sip` | UDP, TCP | a SIP request; sets `domain` from the Request-URI |
| `bittorrent` | UDP | Mainline DHT (KRPC, BEP 5), the peer search of torrent clients; the TCP handshake, uTP and the UDP tracker are upstream's |

```jsonc
{ "protocol": ["wireguard", "openvpn", "ike", "tailscale-disco"], "outbound": "warp" }
```

On the 1.14 line the disco ping was named `tailscale`. Here that name in `sniffer` is the load error
`unknown sniffer: tailscale`, and in `protocol` it matches nothing: write `tailscale-disco`.

> 📖 The signs of each protocol, sniffer order, a router example and what is not recognised are in
> [lx-sniff.md](lx-sniff.md); where sniffing sits on a connection's path and why a `reject` below `sniff`
> gives a break rather than a refusal is in [lx-connection-path.md](lx-connection-path.md).

---

## 12. Validate & build

`make -f Makefile.lx lx-build` builds the binary, `sing-box check -c <file>` checks a config without
starting it.

```sh
git clone --recurse-submodules <repo>           # the forked submodules are needed for the build
make -f Makefile.lx lx-build                     # builds ./sing-box with every LX_TAGS tag
./sing-box check -c lx-test/config/xhttp_reality.json
./sing-box check -c lx-test/config/awg2_basic.json
./sing-box check -c lx-test/config/awg3_full.json     # AmneziaWG 3.1 field set
./sing-box check -c lx-test/config/lx_block.json      # the root lx block
make -f Makefile.lx lx-check                     # build + check every lx-test/config/*.json

# Android (optional): needs NDK r28c in ANDROID_NDK_HOME, OpenJDK 17 and jq
make -f Makefile.lx lx-libbox                    # → build/ffi/libbox.aar (SDK 24) + libbox-legacy.aar (SDK 21)
```

On a push the CI (`.github/workflows/lx-ci.yml`) builds the binary with the fork's tags and without
them and runs `check` on the sample configs; the build without the tags must reject them. The
cross-platform matrix and the Android `libbox.aar` are built there on a manual run.

Pushing a `v*-lx.*` tag runs `lx-release.yml`, which publishes the GitHub Release assets:

- binaries for macOS, Windows and Linux, the static musl builds for routers included;
- `libbox-<ver>.aar` and `libbox-legacy-<ver>.aar` for Android;
- `sing-box-<ver>-windows-386-legacy-windows-7.zip` for 32-bit Windows 7: a patched Go, without
  `naive` (`cronet-go` has no windows/386 build) and without the `lxd` daemon;
- `sing-box-<ver>-darwin-amd64-legacy-macos-10.13.tar.gz` for Intel Macs on macOS 10.13–12: a
  patched Go, without `naive`.

---

## 13. The `lx` root block

The fork's global settings live in one root `lx` block, by subsystem. Everything that describes a
specific node stays in its object, as upstream. All sub-blocks and keys are optional; an empty
`lx` equals an absent one, and a misspelt key is a load error. `GetRunningConfig` returns the block
without empty sub-blocks.

| Key | Default | What it sets |
|-----|---------|--------------|
| `wg.idle.suspend` | off | idle time after which a WG/AWG endpoint outside the active route sleeps; mobile build only |
| `wg.idle.suspend_reachable` | off | the same for endpoints in the active route; not less than `suspend` |
| `wg.idle.teardown` | = `suspend_reachable` | how long an endpoint sleeps before a full teardown; `"0"` — never |
| `wg.idle.lazy_build` | `false` | build the device on first connection, not at start |
| `wg.idle.build_max` | `0` | at most N built devices at once; `0` — no cap |
| `wg.idle.build_overflow` | `wait` | at the cap: `wait` — wait, `build` — build past the cap |
| `wg.buffers` | — | deprecated: the keys are accepted and do nothing, a warning is logged |
| `wg.connected_socket` | `false` | connect the tunnel socket to the server address; Linux and Android |
| `masque.idle_timeout` | off | the idle time after which the tunnels of all `masque-client` endpoints go to sleep |
| `masque.receive_queue` | `0` — as upstream | 0–1024: how many packets received over HTTP/3 each `masque-client` tunnel may keep on top of the 1024 the QUIC library keeps since rc.16. No longer needed |
| `trusttunnel.idle_timeout` | `5m` | one idle window for `trusttunnel` nodes without their own `idle_timeout` |
| `detour` | `true` | what the core does to a node under `detour`: `true` — MTU alignment `clamp` and every strip filter, `false` — upstream behaviour, or an object |
| `detour.mtu_align` | `clamp` | fitting MTU and packet size of nodes above tunnels: `off`, `fill`, `clamp` |
| `detour.strip` | every filter | filters for a node without a kernel socket below: `true`, `false`, or `{filters: {tls: {fragment, spoof, kernel, engine}}}`; an object of filters replaces the catalog |
| `detour.except_outbounds` | none | tags neither aligned nor filtered |
| `sniff_guard.nodes.sni_mismatch` | `true` | protect only nodes whose SNI differs from `server` |
| `sniff_guard.nodes.outbound_type` | every type | protect only nodes of these types |
| `sniff_guard.detour_type` | `direct`, `ssh`, `socks` — `clean`, others — `suspect` | the starting path label by relay type: `never`, `clean`, `suspect` |
| `sniff_guard.override` | `false` | the block wins over the node's `fragment` |
| `sniff_guard.tls.method` | `off` | TLS protection: `record_fragment`, `fragment`, `delay`, `off` |
| `sniff_guard.quic.method` | `off` | QUIC protection: `decoy_first_byte`, `delay`, `off` |
| `sniff_guard.tls/quic.delay` | `300ms` | the pause of the `delay` method |
| `sniff_guard.tls/quic.persist` | `false` | keep relay labels in `experimental.cache_file` |
| `sniff_guard.tls/quic.detour_type` | the shared map | a separate `detour_type` map for TLS or QUIC |
| `impair_profiles` | none | named link templates for `impair` outbounds, see [§15](#15-impair-outbound--a-degraded-link-for-testing) |
| `fast_fail` | off | refuse the app in the early pass when the outbound cannot deliver the flow: `true` — everything by default, an object — `auto` and `ipv6_probe`, a key not named takes its default |
| `fast_fail.auto` | `true` | the checks by settings, without network: `ip_version`, `allowed_ips`, `network`, each `true` by default |
| `fast_fail.auto.ip_version` | `true` | the outbound has no address of the destination's IP version |
| `fast_fail.auto.allowed_ips` | `true` | the destination is outside the WireGuard peers' `allowed_ips` or the routes of the tailnet |
| `fast_fail.auto.network` | `true` | the outbound does not carry the flow's network, TCP or UDP |
| `fast_fail.ipv6_probe` | `true` | the IPv6 probe through the node; turned off only by `false` |
| `fast_fail.ipv6_probe.exclude` | the four tunnel types | outbound types that are not probed |
| `fast_fail.ipv6_probe.addresses` | Cloudflare, Google and Alibaba DNS, IPv6 and IPv4 | the probe's addresses, port 443 |
| `fast_fail.ipv6_probe.ttl` | `30m` | after this time the mark is aged and traffic starts a new probe |
| `fast_fail.ipv6_probe.timeout` | `5s` | how long the probe waits for answers |

```jsonc
"lx": {
  "wg": { "idle": { "suspend": "30s", "suspend_reachable": "5m" } },
  "masque": {
    "idle_timeout": "5m",
    "receive_queue": 512   // not needed since rc.16: there are 1024 places without it
  },
  "detour": { "mtu_align": "clamp", "strip": true },
  "sniff_guard": {
    "tls":  { "method": "record_fragment" },
    "quic": { "method": "decoy_first_byte" }
  }
}
```

Removed keys (`lx.quic_sniff_decoy`, `lx.awg_masquerade`, the flat `lx.wg` idle keys,
`route.lx_idle_*`) are a load error; what to set instead is in
[lx-block.md](lx-block.md#removed-keys).

The flat form `{"ip_version", "allowed_ips"}` of the 1.14 line is a load error here: the keys live
in `lx.fast_fail.auto`. For TCP behind a `sniff` line, `lx.fast_fail` works together with the
`tcp_lookahead` key on that line: `true` or `{"ip_version": [6]}` takes TCP further down the rules
without a name, to the outbound. The recommended form is `"lx": {"fast_fail": true}` and
`"tcp_lookahead": {"ip_version": [6]}`; forms, the probe, the algorithm and examples are in
[lx-connection-path.md](lx-connection-path.md#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection).

> 📖 Each sub-block with its logic, load errors and examples is in [lx-block.md](lx-block.md); the
> sleep energy model is in [lx-energy.md](lx-energy.md).

---

## 14. Tailscale: turning Taildrop off

| Key | Default | What it sets |
|-----|---------|--------------|
| `disable_taildrop` | `false` | on a `tailscale` endpoint: do not accept or send Taildrop files |

```json
{ "type": "tailscale", "tag": "ts", "disable_taildrop": true }
```

With `true` the node accepts no files: the sender gets a 404. Sending from the node is refused as well, and the status reports `canShareFiles = false`. Files received earlier stay on disk in `taildrop_directory`, but the core does not read the folder: they cannot be listed, opened or deleted through the API until the key is removed. Other devices on the tailnet still see the node as a target: that is set by the Tailscale admin console, not by the node.

---

## 15. `impair` outbound — a degraded link for testing

The `impair` outbound degrades the connections that go through it on purpose: a bottleneck with a
queue, delay and its jitter, bursty loss, rate swings, stalls and outages on a schedule, for all
connections or only some. Use it to test balancing, failover and chains against your own servers
over a bad link. It dials like `direct` or through its own `detour`, degrades both directions from
one end, and needs no root and no netem. The build tag `with_lx_impair` is in the desktop `LX_TAGS`
and in the AAR; until a config declares `"type": "impair"` it does nothing. On start `impair` logs a
warning that the link is degraded on purpose.

Outbound keys besides the dial keys of `direct`:

| Key | Default | What it sets |
|-----|---------|--------------|
| `link_params` | no degradation | the outbound's line: every link key lives here |
| `sublinks` | none | a second stage for matching connections: one site, a port, a share of flows |
| `schedule`, `schedule_repeat` | none | changes of the line and the sublinks over time; the length of a repeating round |
| `start` | `process` | what the schedule counts from: process start or the first traffic (`first_use`) |
| `seed` | random | the seed: the same one gives the same losses and swings |

`link_params` — the same object in the outbound, a sublink, a schedule entry, `impair set` and a
profile:

| Key | Default | What it sets |
|-----|---------|--------------|
| `profile` | none | a template: `dsl`, `lte-walk`, `wifi-lossy` or a name from `lx.impair_profiles`; the other keys tune it |
| `rate`, `queue` | unlimited, `"50ms"` | bottleneck rate (`"10mbit"`) and the queue before it (time or size) |
| `delay`, `jitter` | `0` | added one-way delay and its spread |
| `reorder` | `false` | let datagrams overtake each other because of the spread |
| `loss`, `loss_burst` | `0`, `1` | share of loss (`"0.5%"`) and mean length of a loss run |
| `stream_stall` | max(200ms, 2·`delay` + 4·`jitter`) | how long a stream stops on a loss, 1ms..60s |
| `vary`, `stall` | none | rate swings and random stops of the line; `false` turns them off |
| `outage`, `reset` | `false` | the line silently goes away; `reset` breaks the connections (schedule, `impair set`, sublink only) |
| `up`, `down` | — | the same keys for one direction |

The main placement is under a proxy node: the proxy points at `impair` with its `detour`, and the
road to the proxy server is degraded.

```jsonc
{"type": "vless", "tag": "via-se", "server": "se.example.net", "server_port": 443, "detour": "slow-se" /* … */},
{"type": "impair", "tag": "slow-se", "seed": 1, "link_params": {"rate": "10mbit", "delay": "20ms", "loss": "0.5%"}}
```

The link changes at runtime with `sing-box api impair set|schedule|status` and the matching gRPC
commands.

> 📖 Every key with its range, sublinks, the schedule, profiles, runtime control, how datagrams and
> streams are degraded, the errors and recipes for `balancer` and `failover` tests are in
> [lx-impair.md](lx-impair.md).

---

## 16. Linux: `auto_redirect` and `rp_filter`

`auto_redirect` on a `tun` inbound adds firewall rules to the routes of `auto_route`: TCP connections of the machine and of its LAN clients are redirected into the core by these rules. It exists only on Linux and only together with `auto_route`; without them the config is rejected at load time with `` `auto_redirect` is only supported on Linux `` or `` `auto_route` is required by `auto_redirect` ``. The rules are nftables by default. With the environment variable `DISABLE_NFTABLES=true` they are iptables, and `iptables` must be in `PATH`; without `ip6tables` IPv6 is left out with an error in the log. A TUN with `netns` works only with nftables.

Once the rules are in place, the core changes kernel settings in `/proc/sys`:

| Setting | When | While running | After a clean stop |
|---------|------|---------------|--------------------|
| `net.ipv4.ip_forward` | the TUN has an IPv4 address | `1` | `1` |
| `net.ipv4.conf.<name>.rp_filter` for `all`, `default`, `lo` and every interface | the TUN has an IPv4 address | `0` | the value from before the start, see below |
| `net.ipv6.conf.all.forwarding` | the TUN has an IPv6 address | `1` | `1` |
| `net.ipv6.conf.<name>.accept_ra` that was `1` | the TUN has an IPv6 address and `net.ipv6.conf.all.forwarding` was not `1` yet; set right before forwarding is switched on | `2` | `2` |

`rp_filter` is set to `0` because with the reverse-path check on, the kernel drops the redirected packets of LAN clients on the interface they came in on. A write the kernel refuses goes to the log as a warning `write /proc/sys/…` (for `accept_ra`, a `debug` line `overrule /proc/sys/…`), and the start goes on. Upstream sing-box writes these values and puts none of them back. On Android the core leaves these settings alone.

The fork puts `rp_filter` back:

- Before writing `0`, the core remembers every `rp_filter` value in `/proc/sys/net/ipv4/conf` that is not `0`.
- When the last TUN with `auto_redirect` of this process in that network namespace stops, the remembered values are written back.
- A key that no longer reads `0` at that moment is left as it is: someone changed it while the core was running.
- Keys of interfaces that are gone are skipped. An interface created while the core was running is not in the list and keeps its `0`: Linux gives a new interface the value of `default`.
- A failed write-back goes to the log as a warning.
- A reload of `sing-box run` (SIGHUP) closes the old instance before it starts the new one, so the values come back and are set to `0` again.

Every change of `rp_filter` leaves a line in the log of the inbound (`inbound/tun[<tag>]: …`), level `info`:

| When | Line |
|------|------|
| start, before `0` is written: the keys that change and what they held | `auto_redirect: setting rp_filter to 0 (was: all=1, default=1, eth0=2, tun0=2)` |
| start, every key is `0` already, nothing to remember | `auto_redirect: rp_filter is already 0 everywhere, nothing to restore on stop` |
| clean stop: the values written back | `auto_redirect: rp_filter restored (all=1, default=1, eth0=2, tun0=2)` |
| stop, someone changed some of the keys while the core was running | the same line ends with `; left alone, changed while running: eth0=1` |
| stop, every remembered key was changed | `auto_redirect: rp_filter not restored; left alone, changed while running: all=2` |
| the kernel refuses a write-back (level `warn`) | `auto_redirect: restore rp_filter of eth0 to 2: <error>` |

`tun0` in the example is the TUN itself: when the larger of `all` and its own value is `1`, the core sets the TUN's `rp_filter` to `2` as it brings the interface up, and the key is listed with the rest.

A second TUN with `auto_redirect` of the same process in the same network namespace logs nothing at its start: the zeros in the keys are the first one's. When there was nothing to remember, the stop logs nothing either.

The values stay `0` when the process is killed with SIGKILL, crashes or is killed for memory. They can also stay `0` when `sing-box run` exits with `sing-box did not close!`: it does so if the stop takes longer than 10 s, and the TUN may not have been closed by then.

Two sing-box processes with `auto_redirect` in one network namespace keep separate lists. The second one finds `0` everywhere, remembers nothing and logs `rp_filter is already 0 everywhere`. The first one to stop puts the values back, so the reverse-path check comes back on while the other one still runs.

After a kill or a crash `sysctl net.ipv4.conf.all.rp_filter` shows `0`. The next start finds only zeros and remembers nothing, so its clean stop does not bring the values back either. The log of that start keeps the line `rp_filter is already 0 everywhere, nothing to restore on stop`: it shows that the values were zero before the start. They return with a reboot or with `sysctl -w net.ipv4.conf.<name>.rp_filter=<value>` for each key, with the value the machine had before.

> 📖 The task with its acceptance runs — [rp_filter restore after auto_redirect](../SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md).
