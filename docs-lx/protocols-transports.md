# Protocols & transports — full parameter reference

> 🌐 Русская версия: **[protocols-transports.ru.md](protocols-transports.ru.md)**.

> 🧭 **Where to look.** The fork's documentation has three levels, by the reader's question:
> [lx-config](lx-config.md) — what the fork has and how to enable it;
> [protocols-transports](protocols-transports.md) — every field, type, default, error text;
> [xray-protocols-explained](xray-protocols-explained.md), [amneziawg-explained](amneziawg-explained.md),
> [masque-explained](masque-explained.md) and [trusttunnel-protocols-explained](trusttunnel-protocols-explained.md) —
> how it works, why, how the fork does it and how it differs from vanilla.

This reference describes every field of the downstream protocol and transport features of
`sing-box-lx`: its type, default, validation and exact error text. Defaults and error strings are
taken from the option structs (`option/v2ray_xhttp.go`, `option/wireguard_awg.go`,
`option/masque_client_lx.go`, `option/trusttunnel.go`) and the protocol implementations.

An overview of every feature of the fork (idle-suspend, DNS group, `lxd`, observability) with short
examples is in [lx-config.md](lx-config.md).

## Contents

- [Features and build tags](#features-and-build-tags)
- [1. XHTTP transport](#1-xhttp-transport)
  - [1.1 Modes](#11-modes)
  - [1.2 Core fields (v1)](#12-core-fields-v1)
  - [1.3 Session / seq placement (v2)](#13-session--seq-placement-v2)
  - [1.4 Uplink-data placement (v2, packet-up)](#14-uplink-data-placement-v2-packet-up)
  - [1.5 X-Padding obfuscation (v2)](#15-x-padding-obfuscation-v2)
  - [1.6 Packet-up tuning (v2)](#16-packet-up-tuning-v2)
  - [1.7 Connection reuse — `xmux`](#17-connection-reuse--xmux)
  - [1.8 Accepted-but-ignored fields](#18-accepted-but-ignored-fields)
  - [1.9 Range value forms](#19-range-value-forms)
  - [1.10 Examples](#110-examples)
  - [1.11 Troubleshooting](#111-troubleshooting)
  - [1.12 Validation errors (verbatim)](#112-validation-errors-verbatim)
- [2. AmneziaWG 2.0/3.x (AWG2, AWG3)](#2-amneziawg-203x-awg2-awg3)
  - [2.1 The model: AWG1 vs AWG2 vs AWG3](#21-the-model-awg1-vs-awg2-vs-awg3)
  - [2.2 Junk & signature fields](#22-junk--signature-fields)
  - [2.3 Magic headers `h1`–`h4`](#23-magic-headers-h1h4)
  - [2.4 CPS decoys `i1`–`i5` and the tag format](#24-cps-decoys-i1i5-and-the-tag-format)
  - [2.5 Masquerade sugar `id` / `ip` / `ib`](#25-masquerade-sugar-id--ip--ib)
  - [2.6 MTU budget](#26-mtu-budget)
  - [2.7 Mapping an `awg.conf` 1:1](#27-mapping-an-awgconf-11)
  - [2.8 Examples](#28-examples)
  - [2.9 Validation errors (verbatim)](#29-validation-errors-verbatim)
  - [2.10 AWG 3.x: header protection, padding, trailers, timings](#210-awg-3x-header-protection-padding-trailers-timings)
- [3. MASQUE (CONNECT-IP / WARP)](#3-masque-connect-ip--warp)
  - [3.1 What it is](#31-what-it-is)
  - [3.2 Fork keys](#32-fork-keys)
  - [3.3 Upstream keys](#33-upstream-keys)
  - [3.4 What the `cloudflare` profile fills in](#34-what-the-cloudflare-profile-fills-in)
  - [3.5 Key material and value formats](#35-key-material-and-value-formats)
  - [3.6 SNI strategy](#36-sni-strategy)
  - [3.7 HTTP version](#37-http-version)
  - [3.8 Sleep and keepalive](#38-sleep-and-keepalive)
  - [3.9 Start-time validation (fail-fast)](#39-start-time-validation-fail-fast)
  - [3.10 Migrating from the `masque` outbound](#310-migrating-from-the-masque-outbound)
  - [3.11 Examples](#311-examples)
  - [3.12 Common pitfalls](#312-common-pitfalls)
  - [3.13 Opening through another node — `handshake.detour`](#313-opening-through-another-node--handshakedetour)
- [4. gRPC transport](#4-grpc-transport)
  - [4.1 `service_name`: the Xray forms](#41-service_name-the-xray-forms)
- [5. REALITY and VLESS `encryption`](#5-reality-and-vless-encryption)
  - [5.1 `tls.reality` fields](#51-tlsreality-fields)
  - [5.2 Fingerprints and the hybrid key share](#52-fingerprints-and-the-hybrid-key-share)
  - [5.3 ClientHello fragmentation](#53-clienthello-fragmentation)
  - [5.4 REALITY validation errors (verbatim)](#54-reality-validation-errors-verbatim)
  - [5.5 The `encryption` field on `vless`](#55-the-encryption-field-on-vless)
  - [5.6 `encryption` validation errors (verbatim)](#56-encryption-validation-errors-verbatim)
  - [5.7 Examples](#57-examples)
- [6. TrustTunnel outbound and inbound](#6-trusttunnel-outbound-and-inbound)
  - [6.1 What it is](#61-what-it-is)
  - [6.2 Outbound fields](#62-outbound-fields)
  - [6.3 Start-time validation (verbatim)](#63-start-time-validation-verbatim)
  - [6.4 Session behaviour](#64-session-behaviour)
  - [6.5 Outbound key mapping](#65-outbound-key-mapping)
  - [6.6 Inbound fields](#66-inbound-fields)
  - [6.7 Inbound behaviour](#67-inbound-behaviour)
  - [6.8 Inbound key mapping](#68-inbound-key-mapping)
  - [6.9 Examples](#69-examples)
- [7. Xray's HTTP header (`headerType=http`)](#7-xrays-http-header-headertypehttp)
  - [7.1 From a link to a config](#71-from-a-link-to-a-config)
  - [7.2 Example](#72-example)
  - [7.3 Troubleshooting](#73-troubleshooting)

---

## Features and build tags

| Feature | Build tag | Where it attaches | Chapter |
|---------|-----------|-------------------|---------|
| **XHTTP** transport (Xray "splithttp"/"xhttp") | `with_xhttp` | `transport` block of a VLESS / VMess / Trojan outbound | [§1](#1-xhttp-transport) |
| **AmneziaWG 2.0/3.x** (AWG2, AWG3) obfuscation | `with_awg` | promoted fields on a `wireguard` endpoint | [§2](#2-amneziawg-203x-awg2-awg3) |
| **MASQUE** (CONNECT-IP / WARP): the WARP profile, smaller TCP segments over IPv6 and sleep for the upstream endpoint | — (HTTP/3 needs `with_quic`, it is in `LX_TAGS`) | `endpoints[].type: "masque-client"` | [§3](#3-masque-connect-ip--warp) |
| **REALITY** client (hybrid key share, `key_share`, fragmentation) and **VLESS `encryption`** | — (REALITY inside `with_utls`) | `tls` block of a TLS-over-TCP outbound; flat `encryption` field on `vless` | [§5](#5-reality-and-vless-encryption) |
| **TrustTunnel** outbound and inbound (AdGuard VPN protocol) | `with_trusttunnel` (+ `with_quic` for HTTP/3); in `LX_TAGS` and in the AAR | `outbounds[].type` / `inbounds[].type: "trusttunnel"` | [§6](#6-trusttunnel-outbound-and-inbound) |

[§4](#4-grpc-transport) covers the upstream gRPC transport: the fork added the
Xray-compatible forms of `service_name` to it.

[§7](#7-xrays-http-header-headertypehttp) covers links with `headerType=http`: which config they turn into and which are not supported.

Keys, UUIDs and addresses in the examples are placeholders.

The desktop/CLI binary carries every feature of the table and is built with one command:

```bash
make -f Makefile.lx lx-build
```

Without the tag the feature is absent, and a config that uses it is rejected with an
error. There is no silent downgrade to a plain transport: it would strip the
obfuscation. The error texts:

- XHTTP without `with_xhttp` → `create client transport: xhttp: unknown transport type: xhttp`
- AWG field without `with_awg` → `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg`
- `trusttunnel` without `with_trusttunnel` →
  `trusttunnel is not included in this build, rebuild with -tags with_trusttunnel`

---

# 1. XHTTP transport

> 🧭 How XHTTP works, why, and how the fork implements it: [xray-protocols-explained §4](xray-protocols-explained.md#4-xhttp); symptom-based troubleshooting is there too, [§4.6](xray-protocols-explained.md#46-a-mismatch-with-the-server-shows-up-as-silence-not-as-an-error). This chapter holds only fields, defaults and errors.

XHTTP (Xray "splithttp"/"xhttp") is a v2ray transport that tunnels the proxy over
plain HTTP requests. It uses HTTP/2 by default, and HTTP/1.1 or HTTP/3 when the TLS
block asks for them ([HTTP version](#http-version)). It attaches to
VLESS / VMess / Trojan through the shared `transport` block and composes with TLS,
including Reality. XTLS-Vision runs over XHTTP only when the VLESS outbound also
sets `encryption`: Vision then sits on the encryption layer, not on the
transport's TLS, as in Xray.

JSON keys are snake_case, as in sing-box-extended and the rest of sing-box. The fields marked v2 in
a section heading are opt-in; without them Xray's defaults apply. Only the client is implemented: an
inbound with the `xhttp` transport does not load.

## 1.1 Modes

`mode` selects how the request/response streams are shaped (Xray-compatible):

| Mode | Shape |
|------|-------|
| `auto` (default) | resolves to `stream-one` on a Reality TLS, otherwise `packet-up` — the same rule Xray applies |
| `packet-up` | a separate GET download stream + sequential POST upload packets |
| `stream-up` | a single streamed POST upload + a separate GET download stream |
| `stream-one` | a single bidirectional HTTP stream (request body up, response body down) — the closest analogue to httpupgrade |

Leave `mode` at `auto`. Set it explicitly if the server is configured for a specific
mode.

### HTTP version

There is no separate key: the HTTP version follows from the outbound's `tls`
block, by the same rule as Xray (`decideHTTPVersion`). Every mode works on every
version.

| TLS | Reality | `tls.alpn` | Version | Wire |
|-----|---------|-----------|---------|------|
| off | — | — | HTTP/1.1 | TCP |
| on | on | any | HTTP/2 | TCP + Reality |
| on | off | empty | HTTP/2 | TCP + TLS, ALPN `h2` |
| on | off | two or more entries | HTTP/2 | TCP + TLS, ALPN as configured |
| on | off | `["http/1.1"]` | HTTP/1.1 | TCP + TLS |
| on | off | `["h3"]` | HTTP/3 | UDP + QUIC |
| on | off | any other single entry | HTTP/2 | TCP + TLS, ALPN as configured |

- The entry is compared exactly (`h3`, `http/1.1`).
- **HTTP/3** needs a build with `with_quic` (all shipped builds have it); without it a config with
  `alpn: ["h3"]` fails to load ([§1.12](#112-validation-errors-verbatim)). The QUIC handshake uses
  the Chrome profile. `utls.fingerprint` does not apply over HTTP/3: loading prints a warning and
  the config still loads, as in Xray. ECH is not supported over HTTP/3: the config loads, dials of that
  server fail. HTTP/3 traffic goes over UDP through the same `detour`.
- **HTTP/1.1**: long requests (the download GET, a streamed POST) each get their
  own connection with `Connection: close`. `packet-up` upload POSTs reuse
  keep-alive connections.
- **Reality is always HTTP/2.** A `tls.alpn` without `h2` is replaced with
  `["h2"]` and a warning: otherwise a Reality server with `alpn: ["h3"]` would not
  come up over TCP.
- **Without TLS the client uses HTTP/1.1, as Xray does.** An Xray server accepts
  both HTTP/1.1 and h2c, so both direct cleartext nodes and nodes behind a reverse
  proxy or CDN that only speaks HTTP/1.1 on a cleartext port work. There is no
  multiplexing: every download stream and every streamed request takes its own
  TCP connection.
- Xray `downloadSettings` and `finalmask.quicParams` are not supported. QUIC runs
  with Xray's defaults; congestion control is Cubic, Xray uses BBR.

## 1.2 Core fields (v1)

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `type` | string | — | selector — must be `"xhttp"` |
| `mode` | string | `auto` | see [§1.1](#11-modes) |
| `host` | string | `Host` from `headers`, else the TLS SNI, else the server address | the HTTP `Host` header |
| `path` | string | `""` (root) | request path prefix; the session id (and, for `packet-up`, the upload sequence number) are appended as path segments when their placement is `path`. Everything after the first `?` is sent as the query string, unchanged |
| `headers` | object | Chrome's set | headers of every XHTTP request. Without a `User-Agent`, or with `User-Agent: chrome`, the client adds the headers of a Chrome `fetch()` (`User-Agent`, `Sec-CH-UA*`, `Sec-Fetch-*`, `Accept` and others) and never overwrites the ones you set. `User-Agent: golang` keeps Go's default; any other value is sent as written, and the Chrome set is not added |
| `x_padding_bytes` | string range | `"100-1000"` | inclusive byte-length range of the padding value. Sets both the legacy Referer `x_padding` length and the obfs-mode padding length |
| `no_grpc_header` | bool | `false` | omit the `Content-Type: application/grpc` header that streamed-body modes (`stream-one`, `stream-up`) send by default; the counterpart of Xray's `NoGRPCHeader`. Reverse proxies and CDNs turn on unbuffered response streaming by the gRPC content type, and without the header a `stream-one` dial can hang until timeout. Leave off unless the server rejects the gRPC content type |

## 1.3 Session / seq placement (v2)

Where the per-request session id and, in `packet-up`, the upload sequence number
are carried. The session id identifies the logical connection across the split
upload and download streams. The seq orders the upload POSTs.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `session_placement` | string | `path` | `path` \| `query` \| `header` \| `cookie` |
| `session_key` | string | `X-Session` (header) / `x_session` (query\|cookie) | name carrying the session id when placement ≠ `path`; unused for `path` |
| `seq_placement` | string | `path` | `path` \| `query` \| `header` \| `cookie`. For `path`, the seq is the second appended segment |
| `seq_key` | string | `X-Seq` (header) / `x_seq` (query\|cookie) | name carrying the seq when placement ≠ `path`; unused for `path` |
| `session_table` | string | unset | alphabet the random session id is drawn from: a predefined name or a literal ASCII set. Client-only |
| `session_length` | string | unset | session id length, `"min-max"` or `"n"`. Only used together with `session_table` |

By default the session id is a dashed UUID (`8f14e45f-ceea-4d31-9d4f-d0b8e5c1a2b7`),
which an unconfigured Xray peer also sends. `session_table` and `session_length`
replace it with a random string of your choosing: `"session_table": "Base62"` with
`"session_length": "16-32"` yields `k7Qm2XpR9vLdA3wZ`. This drops the recognizable
UUID fingerprint from the URL, so pick a shape that matches the service you are
imitating.

Predefined alphabet names are case-sensitive, and the sets are byte-for-byte
Xray's: `hex`, `HEX`, `number`, `alphabet`, `Alphabet`, `ALPHABET`, `base36`,
`BASE36`, `Base62`. Any other value is taken as a literal ASCII alphabet.

Both options must be set together: setting one alone is rejected, with no fallback
to UUIDs. The length floor must be above 0, and the id space (`len(table) ^ min`)
must exceed 2^31. Otherwise two independent clients could draw the same id and get
merged into one server-side session.

The server is never told the shape: it treats the session id as an opaque grouping
key. The knob is client-only: no server change is needed, and an Xray server
accepts either form. Xray calls these `sessionIDTable` / `sessionIDLength`.

> ⚠️ With both the session id and the seq on `path` (the default), the session id
> is appended as the first segment and the seq as the second, and the server splits
> the path in that order. Do not reorder them by hand.

## 1.4 Uplink-data placement (v2, packet-up)

Where the upload payload goes. The `header` and `cookie` values are valid only with an
explicit `mode: packet-up`; in another mode, `auto` included, they are a load-time error.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `uplink_data_placement` | string | `auto` | `body` \| `auto` (== body) \| `header` \| `cookie`. `header`/`cookie` carry the payload as `base64.RawURLEncoding`, chunked into `<key>-<i>` headers / `<key>_<i>` cookies |
| `uplink_data_key` | string | `X-Data` (header/auto) / `x_data` (cookie) | base name for the chunked header/cookie payload; `""` for body |
| `uplink_chunk_size` | string range | cookie `2048-3072`, header `3000-4000`, else `= sc_max_each_post_bytes` | `"min-max"` range (in base64 chars) of each chunk; the min is floored to 64 |
| `uplink_http_method` | string | `POST` | HTTP method for upload requests (download is always GET); upper-cased. `GET` works only with an explicit `mode: packet-up`; in another mode the client logs a warning and uses `POST` |

## 1.5 X-Padding obfuscation (v2)

The obfuscation is active only when `x_padding_obfs_mode` is `true`. Otherwise the
client sends the legacy Referer padding; its format is described in the paragraph
after the examples in [§1.10](#110-examples). The padding length is always set by
`x_padding_bytes` ([§1.2](#12-core-fields-v1)), and the fields below choose where
and how the padding bytes are placed.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `x_padding_obfs_mode` | bool | `false` | master switch. `false` → legacy Referer `x_padding`. `true` → the configurable `x_padding_*` family below |
| `x_padding_placement` | string | `queryInHeader` | `cookie` \| `header` \| `query` \| `queryInHeader` |
| `x_padding_key` | string | `x_padding` | cookie/query param name (unused for `header` placement) |
| `x_padding_header` | string | `X-Padding` | header name (for `header` / `queryInHeader` placement) |
| `x_padding_method` | string | `repeat-x` | `repeat-x` (N literal `X` bytes) \| `tokenish` (base62 token whose HPACK-Huffman length is tuned to ~N) |

## 1.6 Packet-up tuning (v2)

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `sc_max_each_post_bytes` | string range | `"1000000-1000000"` | `"min-max"` range bounding a single upload POST (the split threshold) |
| `sc_min_posts_interval_ms` | string range | `"30-30"` | `"min-max"` anti-burst delay between successive POSTs, in ms |

The next POST does not wait for the answer to the previous one: up to 16 POSTs of one stream may
be unanswered, one on HTTP/1.1.

## 1.7 Connection reuse — `xmux`

Without a pool every XHTTP stream goes through a full TCP + TLS (+ REALITY)
handshake. `xmux` reuses HTTP connections. The client applies an `xmux` section from a
subscription the way Xray does.

The pool is always on, as in Xray-core. The defaults of the table apply only when the
`xmux` section is absent or entirely empty. A section with any field set is taken as
written: an unset range in it means "unlimited".

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `xmux.max_concurrency` | range | unlimited | how many streams may share one HTTP connection. Mutually exclusive with `max_connections` |
| `xmux.max_connections` | range | `3-3` | how many connections the pool holds; below this count a new connection is always opened. Mutually exclusive with `max_concurrency` |
| `xmux.c_max_reuse_times` | range | unlimited | how many times a connection may be handed out for a new stream before it retires |
| `xmux.h_max_request_times` | range | `600-900` | how many HTTP requests may traverse a connection before it retires. Counts requests, not streams — in `packet-up` one stream issues many upload POSTs |
| `xmux.h_max_reusable_secs` | range | `1800-3000` | how long a connection stays reusable, in seconds |
| `xmux.h_keep_alive_period` | int (seconds) | `0` = 45 s on HTTP/2, 10 s on HTTP/3 | Keep-alive period: pings on HTTP/2, QUIC keep-alive on HTTP/3. No effect on HTTP/1.1. Negative disables keep-alive. A plain integer, not a range |

Too large values are reduced to the limit when the node is created
([limits](../SPECS/TASKS/220-OPTION_LIMITS/SPEC.md)). The config loads, the log has one warning per node.

| Field | Limit |
|---|---|
| `x_padding_bytes` | 65535 |
| `session_length` | 1024 |
| `sc_max_each_post_bytes` | 16777216 (16 MiB) |
| `sc_min_posts_interval_ms` | 60000 (a minute) |
| `xmux.max_connections` | 1024 |
| `xmux.max_concurrency`, `xmux.c_max_reuse_times`, `xmux.h_max_request_times`, `xmux.h_max_reusable_secs`, `xmux.h_keep_alive_period` | 2147483647 |

A value is drawn from each range once, not per request: `max_concurrency` and
`max_connections` when the pool is created, the reuse limits when each connection is
opened. A connection at its limit is retired but not torn down
while streams still use it: closing waits until the last one finishes. The `download`
section is not supported.

Three stream failures in a row take a connection out of the pool. If that leaves the pool
empty, the next connection opens after a pause: from 100 ms, doubling up to 3 s; the first
success resets it.

## 1.8 Accepted-but-ignored fields

The client accepts these fields so an inbound-shaped config or a symmetric link
doesn't error, but never acts on them:

| Key | Why it exists |
|-----|---------------|
| `sc_max_concurrent_posts` | legacy Xray knob (removed from current Xray-core); current Xray and our client start the next POST once the body of the previous one is sent |
| `server_max_header_bytes` | server-only (`http.Server.MaxHeaderBytes`) |
| `no_sse_header` | server-only (omit `Content-Type: text/event-stream` on the stream-down response); the client never inspects `Content-Type` |
| `sc_max_buffered_posts` | server-only (upload reorder buffer depth) |
| `sc_stream_up_server_secs` | server-only ("min-max" keepalive-padding interval on the stream-up response). The client does not strip this padding from the stream-up download |

## 1.9 Range value forms

The accepted forms depend on the field:

| Fields | String `"600-900"` | String `"4000"` (= `4000-4000`) | Number `4000` | Array `[600, 900]` |
|---|---|---|---|---|
| `x_padding_bytes`, `session_length`, `uplink_chunk_size`, `sc_max_each_post_bytes`, `sc_min_posts_interval_ms` | yes | yes | no, a load error | no, a load error |
| `xmux.*` except `h_keep_alive_period` | yes | yes | yes | yes |

The array and the number are accepted in `xmux` for configs written for Xray and
sing-box-extended. An empty string means the default from the field's table.

## 1.10 Examples

### VLESS + XHTTP + Reality (`stream-one`)

```jsonc
{
  "type": "vless",
  "tag": "xhttp-out",
  "server": "example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64>", "short_id": "0123abcd" }
  },
  "transport": {
    "type": "xhttp",
    "mode": "stream-one",
    "host": "example.com",
    "path": "/xhttp",
    "x_padding_bytes": "100-1000"
  }
}
```

### packet-up behind a CDN, with an xmux pool

```jsonc
{
  "type": "vless",
  "tag": "xhttp-cdn",
  "server": "cdn.example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": { "enabled": true, "server_name": "cdn.example.com" },
  "transport": {
    "type": "xhttp",
    "mode": "packet-up",
    "path": "/down",
    "sc_max_each_post_bytes": "800000-1000000",
    "sc_min_posts_interval_ms": "10-30",
    "xmux": {
      "max_concurrency": "4-8",
      "h_max_request_times": "600-900",
      "h_max_reusable_secs": "1800-3000",
      "h_keep_alive_period": 45
    }
  }
}
```

### HTTP/3 (`alpn: ["h3"]`)

The server listens for XHTTP over QUIC only (Xray `tlsSettings.alpn: ["h3"]`).

```jsonc
{
  "type": "vless",
  "tag": "xhttp-h3",
  "server": "example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "example.com",
    "alpn": ["h3"],
    "certificate_public_key_sha256": ["<base64-sha256-of-the-server-key>"]
  },
  "transport": {
    "type": "xhttp",
    "mode": "stream-up",
    "path": "/xhttp"
  }
}
```

With `x_padding_obfs_mode` off (the default), padding is carried as
`x_padding=XXX…` inside the `Referer` header, as Xray does by default.
An Xray server validates the `x_padding` length (default 100–1000) and replies `400`
without it. The format is verified against a live Xray server (3x-ui).

## 1.11 Troubleshooting

Symptom-based troubleshooting is in the explanatory document: [xray-protocols-explained §4.6 "A
mismatch with the server shows up as silence, not as an
error"](xray-protocols-explained.md#46-a-mismatch-with-the-server-shows-up-as-silence-not-as-an-error).
A field that is accepted but has no effect is listed in [§1.8](#18-accepted-but-ignored-fields).

## 1.12 Validation errors (verbatim)

The outbound puts `create client transport: xhttp: ` in front of each text.

| Config | Error |
|--------|-------|
| `mode` outside the set | `v2ray-xhttp: unknown mode: X` |
| `session_placement`, `seq_placement`, `uplink_data_placement` or `x_padding_placement` outside the set | `v2ray-xhttp: unsupported session_placement: X` (the field is named) |
| `x_padding_method` outside the set | `v2ray-xhttp: unknown x_padding_method: X` |
| `uplink_data_placement: header` / `cookie` outside `packet-up` | `v2ray-xhttp: uplink_data_placement can be header only in packet-up mode` |
| `session_table` without `session_length` or the reverse | `v2ray-xhttp: session_table and session_length must be set together` |
| `session_table` with non-ASCII characters | `v2ray-xhttp: session_table must be ASCII` |
| the floor of `session_length` is not above 0 | `v2ray-xhttp: session_length floor must be above 0` |
| the session id space is below 2^31 | `v2ray-xhttp: session_table/session_length yield fewer than 2147483648 possible ids (alphabet 16 chars ^ min length 4); widen either to avoid session collisions` |
| `max_connections` together with `max_concurrency` | `v2ray-xhttp: xmux.max_connections cannot be specified together with xmux.max_concurrency` |
| a range that is not made of numbers | `parse x_padding_bytes: …`, `parse x_padding_bytes min: …` / `max: …` (the field is named) |
| `alpn: ["h3"]` in a build without `with_quic` | `v2ray-xhttp: HTTP/3 (tls.alpn ["h3"]) requires the with_quic build tag` |

---

# 2. AmneziaWG 2.0/3.x (AWG2, AWG3)

> 🧭 How AmneziaWG works, the MTU budget, the graft and validation: [amneziawg-explained](amneziawg-explained.md); typical failures are there too, [§10](amneziawg-explained.md#10-typical-failures). This chapter holds only fields, defaults and errors.

AWG is WireGuard with DPI-evasion obfuscation: AWG2 reshapes the packets, AWG3 also
encrypts their headers and randomises sizes and timings
([§2.10](#210-awg-3x-header-protection-padding-trailers-timings)). AWG is
configured as a normal sing-box `wireguard` endpoint with extra promoted fields.
All of them sit at the endpoint root, none on a peer, as in the `[Interface]`
section of an `awg-quick` `.conf`. With `with_awg` the fields are pushed to the
device. A config without any AWG field is a plain WireGuard endpoint,
byte-identical to upstream behavior.

The obfuscation is a layer between the WireGuard module of the core and the UDP socket
([how it works](amneziawg-explained.md#61-obfuscation-is-a-layer-between-wireguard-and-the-socket)).
The core checks every field when the config is loaded, and `sing-box check` shows the same
errors.

## 2.1 The model: AWG1 vs AWG2 vs AWG3

| Layer | Keys |
|-------|------|
| **AWG1** | `jc`, `jmin`, `jmax`, `s1`, `s2`, `h1`–`h4` as single values |
| **AWG2** | AWG1 plus `i1`–`i5`, `s3`/`s4`, `h1`–`h4` as `"min-max"` ranges, the `id`/`ip`/`ib` sugar |
| **AWG3** | AWG2 plus `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, ranged timings and a ranged `persistent_keepalive_interval` ([§2.10](#210-awg-3x-header-protection-padding-trailers-timings)) |

What each layer does to the packets and why: [amneziawg-explained §0–§4](amneziawg-explained.md#0-awg-adds-three-obfuscation-layers-to-wireguard).

`s1`–`s4`, `h1`–`h4` and `header_protection_key` must match on the client and the server: the
receiver parses packets by them, and the peers do not negotiate them. `jc`/`jmin`/`jmax`,
`i1`–`i5` and the client-side AWG3 fields act only on their own side. The simplest way is to take
every value from the same `awg.conf`.

## 2.2 Junk & signature fields

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `jc` | int | `0` (unset) | number of junk packets sent before the handshake |
| `jmin` | int | `0` | minimum size of those junk packets; not above `jmax`, otherwise a load error |
| `jmax` | int | `0` | maximum size of those junk packets. Keep it below the path MTU; the calculation is in [§2.6](#26-mtu-budget) |
| `s1` | int | `0` | junk prepended to the handshake INIT message |
| `s2` | int | `0` | junk prepended to the handshake RESPONSE message |
| `s3` | int | `0` | AWG 2.0 junk-size param; pads only cookie-reply messages and does not affect the MTU |
| `s4` | int | `0` | AWG 2.0 junk-size param; prepended to every transport (data) message, which is why it needs a lower [MTU](#26-mtu-budget) |

## 2.3 Magic headers `h1`–`h4`

`h1`–`h4` override WireGuard's four message-type magic values. Each is either a
single `uint32` or an inclusive `"min-max"` range string.

| Key | Type | Meaning |
|-----|------|---------|
| `h1` | int \| `"min-max"` string | magic for message type 1 (default `1`) |
| `h2` | int \| `"min-max"` string | magic for message type 2 (default `2`) |
| `h3` | int \| `"min-max"` string | magic for message type 3 (default `3`) |
| `h4` | int \| `"min-max"` string | magic for message type 4 (default `4`) |

- A single `uint32` (`1234567890`, AWG 1.x style) fixes the value.
- A range string (`"43613244-384550127"`, AWG 2.0 ranged headers) makes the
  device pick a random value from the range per message.
- `0` or `""` = unset, counted as the WireGuard default `1`/`2`/`3`/`4`. A plain
  number `N` is equivalent to the range `"N-N"`.
- When the core returns the config, a single value is a JSON number and a range is a
  JSON string.

> ⚠️ The four ranges must not overlap; an unset header counts as its WireGuard
> default. Otherwise the config does not load: `amneziawg: h1 and h2 must not overlap`.
> Set all four together, as AWG2 exports do.

## 2.4 CPS decoys `i1`–`i5` and the tag format

`i1`–`i5` are AWG 2.0 Controlled Packet Sequence (CPS) decoy packets, sent in
order before the handshake. They are case-sensitive tag-format strings and map
1:1 to the amneziawg-go `i1`..`i5` keys.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `i1` … `i5` | string | `""` | CPS decoy packets, sent in order. `i1` usually mimics a known protocol (a QUIC or STUN header) and is mutually exclusive with the [`id`/`ip`/`ib`](#25-masquerade-sugar-id--ip--ib) sugar |

Tag format: lowercase names, case and order matter, an unknown tag is an error.

| Tag | Emits |
|-----|-------|
| `<b 0xHEX>` | static bytes (the literal hex) |
| `<t>` | the current time, Unix seconds, 4 bytes |
| `<c>` | the packet counter, 4 bytes, big-endian: a random value at every handshake, plus one with every packet sent from `i1`–`i5`; takes no argument |
| `<r N>` | N random bytes |
| `<rc N>` | N random Latin letters |
| `<rd N>` | N random digits |

Example: `"i1": "<b 0x000100002112a442><r 12>"` — a static 8-byte prefix followed by
12 random bytes.

## 2.5 Masquerade sugar `id` / `ip` / `ib`

Instead of a hand-written `i1` CPS string, a masquerade can be declared with three
keys: domain, protocol and browser. The key names match
[WireSock Secure Connect](https://www.wiresock.net/). The core generates the decoy in
place of `i1` from them.

| Key | Type | Meaning |
|-----|------|---------|
| `id` | string | Masquerade domain: a host that looks normal for your region, e.g. `www.google.com`. Strict LDH hostname. Embedded into the decoy for `ip=quic` (as the ClientHello SNI), `ip=dns` (as the QNAME) and `ip=sip` (as the caller's domain); `ip=stun` has nowhere to carry a hostname and ignores it. Required only for `quic`; for `dns`/`sip` a pseudo name is generated when `id` is absent. A set value is always LDH-validated: values carrying an injection are rejected |
| `ip` | string | Masquerade protocol: `quic` \| `dns` \| `stun` \| `sip` |
| `ib` | string | Masquerade browser: `chrome` \| `chrome-full` \| `firefox` \| `curl`. Only with `ip=quic`. Selects the ClientHello TLS fingerprint and the Initial frame layout (details under `quic` below). For an ordinary node take `chrome`: the `chrome-full` datagram is longer than the MTU |

The decoy is sent before the handshake, like a hand-written `i1`. Each profile is the
request a client of its protocol opens the exchange with:

- **`quic`** — a QUIC Initial ([RFC 9001](https://www.rfc-editor.org/rfc/rfc9001)) carrying a whole ClientHello: your `id` as
  the SNI, the fingerprint of the `ib` browser, frames laid out as that stack does:
  - `chrome` — Chrome 155 without the PQ key share, 1250 bytes, the ClientHello cut
    2–10 times at random points into CRYPTO frames, with 2–10 PINGs and scattered PADDING
    (`QuicChaosProtector`);
  - `chrome-full` — Chrome 155 with `X25519MLKEM768`, one ~2 KB Initial above the
    MTU (two IP fragments);
  - `firefox` and `curl`/empty — one CRYPTO frame plus PADDING.

  The core builds a new Initial for every handshake: the layout, the DCID and the random
  differ each time, so there is no cross-user signature. There is always one Initial: in
  field runs a ClientHello spread over several Initials was dropped on the way to WARP,
  while frame order inside one packet did not matter.
- **`dns`** — a client DNS query (QR=0, QTYPE HTTPS/type 65) with your `id` as the
  QNAME and a plain EDNS OPT record with no options. This is the shape a stub resolver
  sends.
- **`stun`** — a WebRTC/ICE STUN Binding Request (magic cookie + USERNAME +
  ICE-CONTROLLING + PRIORITY + SOFTWARE + MESSAGE-INTEGRITY + FINGERPRINT). This is the
  connectivity check an ICE agent starts with.
- **`sip`** — a body-less SIP INVITE request (`i1`: request-line + Via /
  Max-Forwards / To / From / Call-ID / CSeq / Contact + `Content-Type:
  application/sdp` and `Content-Length: 0`, no SDP body). `id` is the caller's domain in
  `From`, `Via`, `Call-ID` and `Contact`; without `id` the core makes one up. The callee's
  domain and the user names are always generated. The profile does not take `i2`.

Where `id` reaches the wire:

| `ip` | decoy | `id` visible to a middlebox? |
|------|-------|---------------------------|
| `quic` | QUIC Initial, `id` = SNI | yes: a DPI that decrypts the Initial (keys derive from the DCID) can read `id` if it reassembles the frames in order |
| `dns` | EDNS query (QR=0), `id` = QNAME | yes, in the clear |
| `sip` | SIP INVITE, `id` = the caller's domain | yes (when set), in the clear |
| `stun` | STUN Binding Request | no: STUN has no field for a hostname |

Which profile to pick, and why only `quic` passed on a device:
[amneziawg-explained §3.3–§3.4](amneziawg-explained.md#33-masquerade-sugar-id--ip--ib).

### Notes & limitations

- `id`/`ip`/`ib` and an explicit `i1` are mutually exclusive: a config with both is
  rejected.
- The browser ClientHello of `chrome`, `chrome-full` and `firefox` needs a build with
  `with_utls` (the tag is in `LX_TAGS` and in the AAR). Without the tag they send the same
  ClientHello without a browser fingerprint as `curl` and an empty `ib`.
- For Cloudflare WARP take `ip=quic`: on a device on LTE only it passed the DPI, while
  `dns`, `stun` and `sip` timed out.
- If the endpoint goes through a `detour` to a relay that sniffs the SNI, the relay may send
  the whole flow to the domain from `id`. The protection is the `quic` section of
  [`lx.sniff_guard`](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni).

> 📖 [Detailed examples](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.md) —
> full per-profile configs (incl. a Cloudflare WARP one), the generated CPS for each,
> and the exact validation errors.

## 2.6 MTU budget

`s4` prepends junk to every transport (data) message, so an AWG endpoint needs a
lower `mtu` than plain WireGuard. `s3` pads only cookie-reply messages and does not
affect the budget. A too-high `mtu` does not stop the handshake but breaks data
transfer. With DF set on the socket the log has a warning:

```
peer(…): data transmission failed: … message too long
```

Budget against a 1500-byte path:

```
mtu ≤ 1500 − 28 (UDP/IP) − 32 (WireGuard) − S4 junk bytes
```

For `S4 = 60` that is `mtu ≤ 1380`. AmneziaWG recommends a client MTU of 1280,
leaving headroom for PPPoE and nested tunnels.

**What the core does by itself:**

- `mtu` omitted, `s4` set → default `1280` (plain WireGuard uses `1408`).
- `mtu` set explicitly and over budget → a startup warning. The budget is computed
  against a conservative 1492 (PPPoE): `mtu ≤ 1492 − 28 − 32 − S4`. The tunnel still
  loads.
- The outer socket does not force DF: an oversize outer datagram is IP-fragmented, not
  dropped. Nested tunnels (`masque-client`/`wireguard`/AWG through `detour`) rely on this.
  `"udp_fragment": false` turns DF on for a specific endpoint. An `mtu` within the
  budget is better: some paths drop fragments.
- Keep `jmax` below the path MTU: a junk packet longer than the MTU gets
  IP-fragmented, and constrained paths drop the fragments.

Why it is this way and what it looks like to the user:
[amneziawg-explained §5](amneziawg-explained.md#5-s4-eats-into-the-mtu-on-every-data-packet).

## 2.7 Mapping an `awg.conf` 1:1

Lines of an `awg.conf` / awg-quick file map to JSON one to one:

| `awg.conf` line | JSON |
|-----------------|------|
| `[Interface] PrivateKey / Address / MTU` | endpoint root `private_key` / `address` / `mtu` |
| `[Interface] Jc / Jmin / Jmax / S1–S4 / I1–I5` | endpoint root `jc` / `jmin` / `jmax` / `s1`–`s4` / `i1`–`i5` |
| `[Interface] H1 = N` | endpoint root `"h1": N` (JSON number) |
| `[Interface] H1 = N-M` (AWG2 export) | endpoint root `"h1": "N-M"` (JSON string, verbatim) |
| `[Interface] HeaderProtectionKey = <base64>` (AWG3) | endpoint root `"header_protection_key": "<base64>"` (verbatim) |
| `[Interface] ContentPaddingAddition / RekeyAfterTime / RekeyTimeout / RejectAfterTime / KeepaliveTimeout / MaxHandshakeAttempts = N-M` (AWG3) | endpoint root `content_padding_addition` / `rekey_after_time` / `rekey_timeout` / `reject_after_time` / `keepalive_timeout` / `max_handshake_attempts` — `"N-M"` string (or a number `N`) |
| `[Interface] RandomTrailers / DisableCookies = on` (AWG3) | endpoint root `"random_trailers": true` / `"disable_cookies": true` |
| `[Peer] PublicKey / PresharedKey` | `peers[0].public_key` / `pre_shared_key` |
| `[Peer] Endpoint host:port` | `peers[0].address` + `peers[0].port` |
| `[Peer] AllowedIPs = 0.0.0.0/0, ::/0` | not needed: the only peer carries all addresses ([below](#the-key-allowed_ips-is-deprecated)) |
| `[Peer] PersistentKeepalive` | `peers[0].persistent_keepalive_interval` (`N`, or `"N-M"` for an AWG3 range) |

If the `awg.conf` omits `MTU` or sets the WireGuard-default `1420`, lower it for
AWG2 to fit the budget in [§2.6](#26-mtu-budget).

The Amnezia app's `vpn://` export carries the same keys (`awg` → `last_config` →
`config` is the `.conf` text above); `protocol_version: "3.1"` there marks an AWG3
server.

### The key `allowed_ips` is deprecated

Without `allowed_ips` the first peer carries every address, and `route.rules` decide what goes into
the tunnel. The key still works in 1.15 as in WireGuard. The core logs a warning and will drop
the key in 1.17.0:

```
`allowed_ips` in WireGuard peers is deprecated in sing-box 1.15.0 and will be removed in sing-box 1.17.0, checkout documentation for migration: …
```

| Config | What to write |
|---|---|
| One peer, `0.0.0.0/0` and `::/0` | remove the key, nothing changes |
| One peer, some networks only | remove the key, move the networks to `ip_cidr` of `route.rules` |
| Several peers | give every peer a `tag` and name the peer where the endpoint is used: `"outbound": {"tag": "wg", "peer": "office"}`. The tag of the endpoint alone means the first peer |

`allowed_ips` and `tag` do not combine: `peer tag is not supported with allowed_ips`. If one peer has
`allowed_ips`, all of them must: `missing allowed ips for peer 1`.

## 2.8 Examples

### AmneziaWG 2.0 endpoint (hand-written I-packets)

```jsonc
{
  "type": "wireguard",
  "tag": "awg-out",
  "system": false,
  "mtu": 1280,
  "address": ["10.0.0.2/32"],
  "private_key": "<client-private-key-base64>",

  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  // single values (AWG 1.x) — or ranged AWG 2.0 headers, e.g.
  // "h1": "43613244-384550127", "h2": "826869626-2105069164",
  // "h3": "2124774725-2141151992", "h4": "2144594503-2146278491",
  "h1": 1234567890, "h2": 1234567891, "h3": 1234567892, "h4": 1234567893,
  "i1": "<b 0x000100002112a442><r 12>",
  "i2": "<b 0x010100002112a442><r 12>",
  "i3": "<r 24>",

  "peers": [
    {
      "address": "server.example.com",
      "port": 51821,
      "public_key": "<server-public-key-base64>",
      "pre_shared_key": "<preshared-key-base64>",
      "persistent_keepalive_interval": 25
    }
  ]
}
```

### AmneziaWG 3.1 endpoint (`amnezia-awg2` export, `protocol_version` 3.1)

The full parameter set of a live AWG 3.1 server from its `.conf`; the keys and the server address
are replaced. `H1`–`H4` stay at the WireGuard defaults: with header protection the type word is
masked anyway. The config is verified end-to-end against that server.

```jsonc
{
  "type": "wireguard",
  "tag": "awg3-out",
  "system": false,
  "mtu": 1376,
  "address": ["10.8.1.7/32"],
  "private_key": "<client-private-key-base64>",

  "jc": 4, "jmin": 10, "jmax": 50,
  "s1": 55, "s2": 42, "s3": 40, "s4": 12,          // each >= 12: they carry the header-cipher nonce
  "h1": 1, "h2": 2, "h3": 3, "h4": 4,

  "header_protection_key": "<HeaderProtectionKey-base64>",   // server-side: must equal the server's
  "content_padding_addition": "10-100",
  "rekey_after_time": "100-120",
  "rekey_timeout": "3-7",
  "reject_after_time": "150-180",
  "keepalive_timeout": "5-15",
  "max_handshake_attempts": "15-20",
  "random_trailers": true,
  "disable_cookies": true,

  "peers": [
    {
      "address": "203.0.113.30",
      "port": 30565,
      "public_key": "<server-public-key-base64>",
      "pre_shared_key": "<preshared-key-base64>",
      "persistent_keepalive_interval": "25-35"    // AWG3 range; a plain number still works
    }
  ]
}
```

### Masquerade sugar (Cloudflare WARP, QUIC profile)

```jsonc
{
  "type": "wireguard", "tag": "awg-out", "mtu": 1280,
  "address": ["172.16.0.2/32", "2606:4700:110:8000::2/128"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com", "ip": "quic", "ib": "chrome",
  "peers": [ { "address": "engage.cloudflareclient.com", "port": 2408,
    "public_key": "<server-public-key-base64>",
    "persistent_keepalive_interval": 25 } ]
}
```

## 2.9 Validation errors (verbatim)

| Config | Error |
|--------|-------|
| any AWG field, built without `with_awg` | `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg` |
| `jmin` above `jmax` | `amneziawg: jmin (70) must be <= jmax (40)` |
| `h1`–`h4` that overlap, an unset one counts as `1`–`4` | `amneziawg: h1 and h2 must not overlap` |
| an unknown tag in `i1`–`i5` | `amneziawg: parse i2: tag <q>: unknown tag` |
| `<c>` with an argument, `<c 8>` | `amneziawg: parse i2: tag <c>: unexpected argument` |
| broken hex, a length above 65535, an unclosed tag | `amneziawg: parse i1: tag <b>: encoding/hex: invalid byte: …` / `… tag <r>: length 70000 out of range [0, 65535]` / `amneziawg: parse i1: missing enclosing >` |
| a size that fits no datagram | `amneziawg: s4 (70000) must be <= 63487`; the limits of `s1`, `s2`, `s3`, `jc` and `jmax` are near 65535 |
| `i1` together with `id`/`ip`/`ib` | `amneziawg: id/ip/ib masquerade conflicts with an explicit i1; use one or the other` |
| `id`/`ib` set, `ip` missing | `amneziawg: ip (masquerade protocol) is required when id/ib is set; one of quic\|dns\|stun\|sip` |
| `ip` not in the set | `amneziawg: unknown masquerade protocol "ftp"; one of quic\|dns\|stun\|sip` |
| `ip=quic` without `id` | `amneziawg: id (masquerade domain) is required for ip=quic (it becomes the ClientHello SNI)` |
| `ip=dns` / `ip=sip` / `ip=stun` without `id` | not an error: a pseudo name is generated for `dns`/`sip`; `stun` needs none |
| domain with `\r\n` / `;` / `@` / space | `amneziawg: invalid masquerade domain "...": illegal character (only a-z A-Z 0-9 - _ allowed)` |
| `ib` not in the set | `amneziawg: unknown masquerade browser "safari"; one of chrome\|chrome-full\|firefox\|curl` |
| `ib` with `ip≠quic` | `amneziawg: ib (browser) is only meaningful with ip=quic, got ip="dns"` |
| `header_protection_key` with any of `s1`–`s4` below 12 | `amneziawg: s4=8 is too short for header_protection_key: each of s1-s4 must be at least 12 bytes (the padding carries the header cipher nonce)` |
| `header_protection_key` not base64 / not 32 bytes / all zeros | `amneziawg: decode header_protection_key (expected base64, as printed by \`awg genkey\`)` / `… must decode to 32 bytes, got N` / `… is all zeros (the device treats that as "off"); omit the field instead` |
| a ranged field with start > end, or garbage | `invalid range "180-150": range start > end` (the offending key is named: `reject_after_time: …`) |
| `persistent_keepalive_interval` range, built without `with_awg` | `AmneziaWG (awg) support is not included in this build (persistent_keepalive_interval range), rebuild with -tags with_awg` |

The domain passes strict LDH validation, like a WireSock SNI: labels of
`a-z A-Z 0-9 - _`, ≤63 bytes, no leading/trailing hyphen; the whole name ≤253, no
leading dot; one trailing dot allowed. The domain goes into SIP text and a DNS QNAME,
so control bytes and metacharacters are rejected: they would let foreign headers be written
into the packet.

## 2.10 AWG 3.x: header protection, padding, trailers, timings

AmneziaWG 3.0 (amneziawg-go v3.0.0, tools v3.0.20260730) and 3.1 (v3.1.2026081x)
add a second layer on top of the AWG2 shape tricks. All of these fields are set on the
endpoint root like the AWG2 fields and need `with_awg`. Amnezia's `amnezia-awg2`
container with `protocol_version: "3.1"` exports this set.

AmneziaWG splits parameters into server-side and client-side. A server-side parameter
must hold the same value on both ends: on a mismatch the handshake silently fails. A
client-side one sets local behaviour, and the server does not care about it. Only
`header_protection_key` is server-side here; the rest are client-side. Copy the
client-side values from the server anyway: they were tuned together.

| Key | Type | Default | Side | Meaning |
|-----|------|---------|------|---------|
| `header_protection_key` | base64 string (32 bytes, `awg genkey`) | `""` (off) | server | Encrypts the low-entropy header of every packet: for a handshake message the whole message, for a data packet the 16-byte header (type, receiver index, counter). The cipher is ChaCha20 with this key; the per-datagram nonce is the first 12 bytes of the message's random padding, so each of `s1`–`s4` must be ≥ 12. With it on, the `h1`–`h4` magic values become irrelevant (the type word is random on the wire) and AWG3 exports leave them at `1`–`4`. |
| `content_padding_addition` | int \| `"min-max"` | `""` (off) | client | Extra zero bytes appended to the plaintext of every data packet (inside the AEAD, so random on the wire). The count is picked from the range per packet, instead of WireGuard's pad-to-multiple-of-16. The addition is capped so the datagram never exceeds the largest datagram already seen on this peer's path (the "UDP window", starting at 500 B). A full-MTU packet gets no addition. |
| `random_trailers` | bool | `false` | client | A random tail of random length after every handshake message (init/response/cookie). When no `content_padding_addition` is set, the same tail goes inside data packets under the UDP-window rule. As a result no message kind has a fixed size. The receiver accepts handshake datagrams longer than expected and discards the tail. |
| `disable_cookies` | bool | `false` | client | Never send a cookie reply and skip the under-load mac2 gate that would demand one (a cookie exchange has a recognisable shape). |
| `rekey_after_time` | int \| `"min-max"` seconds | `""` (WireGuard 120) | client | When the initiator starts a fresh handshake. Picked from the range at each check. |
| `rekey_timeout` | int \| `"min-max"` seconds | `""` (WireGuard 5) | client | Spacing between handshake retransmits; jitter is added on top. The range minimum is the floor between two initiations. |
| `reject_after_time` | int \| `"min-max"` seconds | `""` (WireGuard 180) | client | After this a keypair is refused. The range maximum is used wherever the protocol must not expire keys early. |
| `keepalive_timeout` | int \| `"min-max"` seconds | `""` (WireGuard 10) | client | Passive keepalive after received data. |
| `max_handshake_attempts` | int \| `"min-max"` | `""` (a cycle lasts 90 s) | client | Retries before giving up on a handshake cycle; the packets that waited for it are dropped then. Re-picked per cycle. |
| `peers[].persistent_keepalive_interval` | int \| `"min-max"` seconds | `0` (off) | client | The WireGuard number, or an AWG3 range re-picked at every arming. |

Notes:

- The header-protection nonce comes from the padding, so on a plain-size handshake
  (`s1`=0) the key cannot be used. Such a config does not load ([§2.9](#29-validation-errors-verbatim)).
- `content_padding_addition` and `random_trailers` grow packets, but the MTU budget of
  [§2.6](#26-mtu-budget) stays the same: the UDP-window cap keeps additions inside
  sizes the path already carried. Keep `mtu` at the server-recommended value (`1376`
  in the Amnezia export).
- `random_trailers` widens the receiver's classification: datagrams longer than
  `s1`+148 / `s2`+92 / `s3`+64 are also tried as a handshake by their type word. Our
  receiver is immune to the false matches, while the server's receiver is the
  reference implementation. So do not combine `random_trailers` with wide `h1`–`h4`
  ranges: the uplink would lose packets. Mechanics:
  [amneziawg-explained §6.3](amneziawg-explained.md#63-receive-looks-for-a-live-receiver-index-first).
- The timing overrides don't need to match the server. Values that contradict each
  other break the tunnel: `rekey_after_time` above `reject_after_time` refuses the keys
  before a new handshake starts. Copy the server's export.
- The wire format matches amneziawg-go v3.1 (commit `b5928ef`, 2026-08-28) byte for byte: the nonce
  and keystream layout, the padding and trailer rules. Verified against a live
  `protocol_version 3.1` server — [AWG3 header protection and
  timings](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

---

# 3. MASQUE (CONNECT-IP / WARP)

> 🧭 How MASQUE works and why the defaults are what they are: [masque-explained](masque-explained.md); typical failures are there too, [§9](masque-explained.md#9-common-failures). This chapter holds only fields, defaults and errors.

## 3.1 What it is

The `masque-client` endpoint carries whole IP packets over HTTP/3 or HTTP/2 using CONNECT-IP
([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)), first of all for Cloudflare WARP. The endpoint itself is upstream (sing-box 1.15), as is the paired `masque-server`; the fork adds four keys to the client for WARP, smaller TCP segments over IPv6 on narrow paths and idle sleep. HTTP/3
needs `with_quic`, which is in the default `LX_TAGS`; a build without it works over HTTP/2 ([§3.7](#37-http-version)). The core takes keys and addresses ready-made from the config:
the client registers the device.

The node is written in `endpoints`. Its tag works in routes, groups and `detour` like the tag of an ordinary node.

> ⚠️ The core has no `masque` outbound: a config with `"type": "masque"` does not load
> (`unknown outbound type: masque`). How to rewrite the node: [§3.10](#310-migrating-from-the-masque-outbound).

## 3.2 Fork keys

| Key | Type | Req. | Default | Meaning |
|-----|------|------|---------|---------|
| `profile` | string | — | none | `cloudflare` fills in the upstream keys that WARP needs ([§3.4](#34-what-the-cloudflare-profile-fills-in)). Without the key the behavior is upstream's. Any other value is a load error |
| `private_key` | string (base64) | with a profile | — | the client EC private key, DER. The client certificate is issued from it at load time |
| `public_key` | string (base64) | with a profile | — | the server PKIX public key, DER, ECDSA. The server is authenticated by it |
| `handshake` | object | — | none | opening the tunnel through another node: the keys `detour`, `mode` and `warmup` below ([§3.13](#313-opening-through-another-node--handshakedetour)) |
| `handshake.detour` | string | — | none | the tag of the node through which the tunnel is opened; the traffic then goes directly, and the exit country is that node's. With `profile: cloudflare` only. Without this key `mode` and `warmup` do nothing |
| `handshake.mode` | `"auto"`, `"h3"` or `"h2"` | `"auto"` | none | the way through that node: `"auto"` is its UDP first, then a temporary tunnel over HTTP/2 if that fails; `"h3"` is UDP only; `"h2"` is the temporary tunnel at once |
| `handshake.warmup` | `"auto"` or bool | `"auto"` | none | before the connection moves to the direct line, the node makes a full handshake with the same server there; after an attempt that has not held the next one goes the other way, without it or with it again; `true` makes it at every opening, `false` never |

`private_key` or `public_key` without `profile: cloudflare` is a load error. Idle sleep and the receive queue are set outside the node:
`lx.masque.idle_timeout` ([§3.8](#38-sleep-and-keepalive)) and `lx.masque.receive_queue` ([§3.7](#37-http-version)).

## 3.3 Upstream keys

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `type` | string | — | always `"masque-client"` |
| `tag` | string | — | node name (for route/groups/`detour`) |
| `server` | string | — | server IP/host |
| `server_port` | uint16 | — | port (usually 443) |
| `address` | prefix or list | assigned by the server | client addresses inside the tunnel. Required with `profile: cloudflare`: WARP does not send addresses |
| `version` | int | `3` | the HTTP version the client starts with: `3`, `2` or `1` ([§3.7](#37-http-version)) |
| `disable_version_fallback` | bool | `false` | forbid falling back to a lower version. With `version: 3` h2 does not start next to a silent h3 either ([§3.7](#37-http-version)) |
| `protocol` | string | `connect-ip` | the protocol token in the CONNECT request |
| `http2_connect_mode` | string | `extended` | `extended` is Extended CONNECT, `plain` is plain CONNECT on HTTP/2 |
| `disable_capsule_context_id` | bool | `false` | leave the context ID out of the capsules on the stream. The former key `capsule_include_context_id` with the opposite meaning is a load error |
| `path` | string | `/.well-known/masque/ip/{target}/{ipproto}/` | request path |
| `headers` | object | — | extra request headers; `Host` sets the authority |
| `username`, `password` | string | — | authorization on your own server |
| `tls` | object | — | the standard TLS block: `enabled`, `server_name`, `insecure`, `disable_sni`, `fragment`, `client_certificate`, `client_key`, `certificate_public_key_sha256` and the rest |
| `mtu` | uint32 | `1300` with `profile: cloudflare`, `1280` without the profile | userspace-stack MTU. Nodes above the endpoint (via `detour`, a group, or on a `chain` position) get a packet size that fits this `mtu` automatically: `mtu` on tunnels, `initial_packet_size` and PMTUD off on hysteria2/tuic/hysteria (at 1300: 1252 for an IPv6 server, 1272 for IPv4; hysteria2 imitating Chrome, its default, has 1230 and 1250; [lx-block.md](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment)). The outer QUIC to the server starts at `mtu + 51`. Over HTTP/3 the tunnel MTU is at most 1408, and so is the size counted for the nodes above unless `version` is `2` or `1` ([§3.7](#37-http-version)) |
| `keep_alive_period` | duration | `10s` | keepalive period; the `cloudflare` profile sets `30s` |
| `on_demand` | bool | `false` | pause the tunnel while nothing in routing refers to the endpoint; a connection does not wake it |
| `advertise_routes` | list of prefixes | — | routes the client announces to the server |
| `udp_timeout` | duration | — | lifetime of a UDP session in the stack |
| `system`, `name` | bool, string | `false`, — | a system interface instead of the userspace stack, and its name |
| `udp_mapping`, `udp_filtering`, `udp_nat_max` | | — | UDP NAT behavior of the stack |

Plus the standard `DialerOptions` for the connection to the server: `detour`, `bind_interface`,
`inet4_bind_address` / `inet6_bind_address`, `routing_mark`, `reuse_addr`, `connect_timeout`,
`tcp_fast_open`, `domain_resolver`, `domain_strategy`, `fallback_delay`, `network_strategy` /
`network_type` / `fallback_network_type`, `udp_fragment`. The full list is in the shared
`DialerOptions`, file `option/outbound.go`.

> ⚠️ `udp_fragment` on `masque-client` **allows** fragmentation of outer datagrams by default, unlike
> ordinary nodes: a nested tunnel normally outgrows the path MTU. An explicit `false`
> brings the ban back.

## 3.4 What the `cloudflare` profile fills in

The profile fills in what is not set explicitly; a key written in the config wins.

| Upstream key | Profile value |
|---|---|
| `protocol` | `cf-connect-ip` |
| `disable_capsule_context_id` | `true`; `false` in the config does not cancel it, the core does not tell it from an absent key |
| `http2_connect_mode` | `plain` |
| `mtu` | `1300`: the first QUIC packet of Chrome needs it over IPv6, and WARP drops split IPv6 packets ([details](masque-explained.md#46-over-ipv6-a-packet-must-pass-through-warp-whole)) |
| `keep_alive_period` | `30s`; on h3 the actual period is at most 15 s, half of the QUIC idle timeout (30 s if `idle_timeout` is not set) |
| `headers` | `Host: cloudflareaccess.com`, `Cf-Connect-Proto: cf-connect-ip`, `Pq-Enabled: false`, each one separately |
| `tls.enabled` | `true`, always |
| `tls.server_name` | `www.cloudflare.com` |
| `tls.client_certificate`, `tls.client_key` | a self-signed certificate from `private_key`, valid for 10 years from load |
| `tls.certificate_public_key_sha256` | SHA-256 of the DER `public_key` |

The profile does not touch `path`, `version` and `on_demand`. The same node can be written with upstream
keys alone, without the profile
([example](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#13-warp-the-short-form-and-the-upstream-keys-lx-115)).

## 3.5 Key material and value formats

**Keys** (`private_key` / `public_key`): base64 of DER. `private_key` =
`x509.MarshalECPrivateKey` (SEC1 EC), `public_key` = `x509.MarshalPKIXPublicKey` of
`*ecdsa.PublicKey` (P-256). WARP registration on the client side gives the keys
in this format, and the core parses them without conversion.

**`address`**: a prefix or a list of prefixes — `"172.16.0.2/32"`,
`["172.16.0.2/32", "2606:…::/128"]`. These are local addresses inside the tunnel (your address in the WARP
network), not the exit IP.

**Duration** (`keep_alive_period`, `connect_timeout`, `udp_timeout`, …): a
Go-duration string — `"30s"`, `"5m"`, `"1h30m"`. Empty = the default.

## 3.6 SNI strategy

With the profile the SNI is `www.cloudflare.com`, not the endpoint name; the endpoint is checked by the key pin from
`public_key`. `tls.server_name` is overridden per node. `tls.disable_sni: true` sends
no name at all; the server key is still checked against `public_key`. Cores before rc.19 and a node with `tls.utls`
need `tls.insecure: true` next to it. Why the name can be changed: [masque-explained §2.1](masque-explained.md#21-sni-is-a-neutral-popular-host).

## 3.7 HTTP version

- no key or `version: 3`: h3 first; if the tunnel did not open over it in 3 s, h2 starts next to
  it, and the first answer opens the tunnel. Both versions together have 15 s.
  The client remembers an h3 failure for 5 s to 5 minutes
  ([masque-explained §3](masque-explained.md#3-http3-or-http2));
- `version: 3` and `disable_version_fallback: true`: h3 only;
- `version: 2`: h2 over TCP:443 at once;
- `version: 1`: HTTP/1.1; with the `cloudflare` profile this is a load error, and in operation a client with the
  profile does not descend to h1.

HTTP/3 is built with the `with_quic` tag; all shipped builds have it. In a build without the tag:

- no `version` key: the node goes over h2 at once, with `disable_version_fallback: true` too;
- `version: 3`: the config does not start, with `disable_version_fallback` or without it:
  `QUIC is not included in this build, rebuild with -tags with_quic`.

The ClientHello on h2 is protected by the node's `tls.fragment` and the `tls` section of the
`lx.sniff_guard` block, the QUIC Initial on h3 by the `quic` section
([lx-block](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni)). In
`nodes.outbound_type` the type is called `masque-client`.

The log names the version of each session: `tunnel established over h3` or
`tunnel established over h2 (h3 failed: <error>)`; the reason `HTTP/3 unavailable: no answer in 3s` means h3 was silent
and h2 answered first. All the lines: [masque-explained §3.4](masque-explained.md#34-what-the-log-shows).

**The MTU over HTTP/3 is at most 1408.** An inner packet travels in one QUIC datagram, which carries
no more. With `mtu` above 1408 the tunnel uses 1408 over h3 and the configured `mtu` over h2; each time
it opens over h3 the log has the WARN `mtu 1440 exceeds the HTTP/3 limit, using 1408`.

**TCP over IPv6 through WARP on a narrow path.** WARP drops a TCP segment that does not fit the path to
the client together with 53 bytes. Over IPv4 it asks the server for smaller segments itself, over IPv6 not
below 1280 bytes, so on a path narrower than 1361 bytes (1381 for a WARP server over IPv6) downloads over
IPv6 would hang. So over h3 the node lowers the MSS to 1087 in every SYN and SYN-ACK over IPv6 that goes into
the tunnel. On an ordinary path the large packets with which WARP measures it arrive about a second after
the tunnel opens; after the second one from 1333 bytes new connections use the full size, and the log has the DEBUG
`path carries full-size packets, new TCP connections over IPv6 use them`. A new QUIC connection, after a network change
or sleep for example, starts with the small size again; open TCP connections keep theirs. There is no key. The
rule applies when `protocol` is `cf-connect-ip`, which `profile: cloudflare` sets. UDP and QUIC inside the tunnel
do not become smaller: on a narrow path they need `version: 2`.

A network change ends the opening of the tunnel that is running and forgets the past h3 failure: a new attempt starts at once, with h3 again.

`lx.masque.receive_queue` (0–1024, one for all `masque-client` endpoints) keeps bursts of packets received over
h3. Not needed since rc.16: there are 1024 places without it. The gain, the cost in memory and the load errors:
[lx-block](lx-block.md#lxmasque--sleep-and-receive-queue-of-masque-client-endpoints).

## 3.8 Sleep and keepalive

- `lx.masque.idle_timeout` is the period without packets and connections after which the tunnel sleeps;
  the next packet or connection wakes it and waits up to 15 s. There is one key for all `masque-client`
  endpoints; the node itself has none. The default is `0`: no sleep. A negative value is a
  load error `lx.masque.idle_timeout must be >= 0`.
- `on_demand` is the upstream pause of a node with no references; it works alongside sleep.
- `keep_alive_period` is the keepalive period: `30s` with the profile, `10s` without it.

The cost of sleep and its relation to keepalive: [masque-explained §5](masque-explained.md#5-idle-and-wake-up).

## 3.9 Start-time validation (fail-fast)

The config is rejected at load time if:

- `outbounds` has a node of the old type → `unknown outbound type: masque`;
- `profile` is not `cloudflare` → `unknown profile: …, expected cloudflare`;
- `private_key` or `public_key` is set without the profile →
  `private_key and public_key require profile: cloudflare`;
- the profile has no key → `profile cloudflare requires private_key` /
  `profile cloudflare requires public_key`;
- a key does not parse → `parse private_key` / `parse public_key`;
- the profile has no `address` → `profile cloudflare requires address: WARP assigns the addresses at
  registration and does not send them`;
- the profile with `version: 1` → `masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2`;
- `private_key` together with `tls.client_certificate` / `tls.client_key` → `private_key conflicts
  with tls.client_certificate and tls.client_key: the client certificate is issued from
  private_key`;
- `public_key` together with `tls.certificate_public_key_sha256` → `public_key conflicts with
  tls.certificate_public_key_sha256: the fingerprint is computed from public_key`;
- the block `handshake` ([§3.13](#313-opening-through-another-node--handshakedetour)):
  - without the profile → `handshake.detour requires profile: cloudflare`;
  - together with `detour` → `handshake.detour conflicts with detour: the traffic of the node goes directly`;
  - with `version: 1` or `2` → `handshake.detour requires HTTP/3: remove version …`;
  - with an IPv6 address in `server` and none in `address` → `handshake.detour with an IPv6 server requires an IPv6 address in address: …`;
  - the tag names nothing → `handshake.detour: unknown outbound/endpoint tag: …`;
  - the tag is the node itself, or the path of the jump server goes through it →
    `handshake.detour is the endpoint itself`, `handshake.detour goes through the endpoint itself: a -> b -> warp`;
  - an unknown value → `handshake.mode: "auto", "h3" or "h2"` or `handshake.warmup: "auto", true or false`.

## 3.10 Migrating from the `masque` outbound

The core does not convert the old entry: whoever generates the config rewrites it.

| In the `masque` outbound | In the `masque-client` endpoint |
|---|---|
| an entry in `outbounds` | an entry in `endpoints` |
| `type: "masque"` | `type: "masque-client"` |
| `profile` not set (meant `cloudflare`) | `profile: "cloudflare"`: write it explicitly |
| `profile: "standard"` | no `profile` key |
| `ip`, `ipv6` | `address: ["<ip>", "<ipv6>"]` |
| `vhttp: "auto"` or no key | no `version` key |
| `vhttp: "h3"` | `version: 3`, `disable_version_fallback: true` |
| `vhttp: "h2"` | `version: 2` |
| `uri` | `headers.Host` for the authority, `path` for the path |
| `idle_timeout` in the node | `lx.masque.idle_timeout`, one for all nodes |
| `network_list` | no replacement: the endpoint carries TCP, UDP and ICMP |
| `private_key`, `public_key`, `server`, `server_port`, `mtu`, `keep_alive_period`, `tls`, `detour`, `udp_fragment` | the same keys |
| flat `sni`, `skip_cert_verify`, `fragment`, `record_fragment` | in the `tls` block: `server_name`, `insecure`, `fragment` with a method ([§5.3](#53-clienthello-fragmentation)) |

## 3.11 Examples

### WARP, short form

```jsonc
{
  "type": "masque-client",
  "tag": "warp",
  "server": "162.159.198.2",
  "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC private key>",
  "public_key":  "<base64 DER PKIX public key>",
  "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
}
```

(h3 with fallback to h2, `tls.server_name`=`www.cloudflare.com`, mtu=1300, no sleep,
keep_alive_period=30s: all defaults.)

### WARP over h2 only, with your own SNI

```jsonc
{
  /* … */
  "version": 2,
  "tls": { "server_name": "www.microsoft.com" }   // any neutral high-traffic host
}
```

### Your own RFC 9484 server

```jsonc
{
  "type": "masque-client",
  "tag": "my-masque",
  "server": "masque.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "tls": { "enabled": true, "server_name": "masque.example.com" }
}
```

## 3.12 Common pitfalls

1. **The node goes in `endpoints`.** A `masque-client` entry in `outbounds` does not load.
2. **Write `profile: cloudflare` explicitly.** Without it the endpoint behaves as upstream and does not
   connect to WARP.
3. **`address` is required with the profile.** WARP does not send addresses; without the key the config does not load.
4. **The exit IP changes** after sleep and reconnect: WARP anycast hands out different
   edge addresses on every new connection. The addresses in `address` are stable.
5. **A connection waits for a tunnel that is coming up**, up to 15 s: after the start, a network change or a drop of a working tunnel. `endpoint is not ready yet` at once is what a connection between two failed attempts and a delay
   measurement get. Other tunnels: [lx-connection-path](lx-connection-path.md#while-a-tunnel-is-coming-up-a-connection-waits).
6. **The connection test shows a single `auth` stage**: the age and HTTP version of a live tunnel, or
   waiting for it to come up. The endpoint's loop opens the tunnel, not the connection, so there are no separate
   handshake stages.
7. **An `mtu` above 1408 is cut to 1408 over HTTP/3.** The WARN line
   `mtu 1440 exceeds the HTTP/3 limit, using 1408` shows it.
8. **The node is connected and pages open, but programs with large UDP packets do not work.** The path does not pass
   large HTTP/3 packets. TCP adapts to it, UDP and QUIC inside the tunnel do not: use `version: 2`.

**📖 Status.** Checked on live WARP over `h3` and `h2` on a router (OpenWrt, arm64): `warp=on`,
sleep and wake-up work, and nested WireGuard and AmneziaWG with `detour` to the endpoint work.

<a id="313-opening-through-another-node--handshake_detour"></a>

## 3.13 Opening through another node — `handshake.detour`

WARP gives an exit in the country the tunnel was opened from and does not review it later. With
`handshake.detour` the node opens its connection through another node, the jump server, and then moves
it to the direct line: the exit country is that of the jump server, and the traffic no longer goes through it.

```jsonc
{
  "outbounds": [
    { "type": "vless", "tag": "de-node", /* … */ }
  ],
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "private_key": "<…>", "public_key": "<…>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"],
      "handshake": { "detour": "de-node" }
    }
  ]
}
```

The former `handshake_detour` and `handshake_detour_warmup` are still accepted with a warning: the WARN line gives the new name of the key. Two
pre-releases after the block has appeared they become a load error. Together with the block `handshake` they are a load error already.

The jump server is any outbound, group or endpoint of the same config. TCP is enough, and with UDP the addresses of WARP that
accept HTTP/3 alone will do too. On every opening the node:

1. opens its own connection over HTTP/3 to the WARP server over the UDP of the jump server and requests the tunnel;
2. if that did not work over UDP, takes the fallback at once: opens a temporary tunnel to the same server over HTTP/2 through the
   jump server, and its own connection over HTTP/3 inside it;
3. waits up to 1 s for the first large packet of WARP, makes a full handshake with the same server on the
   direct line, moves the connection there and waits for the answer to a DNS query for `cloudflare.com` sent to `1.1.1.1` through the tunnel;
4. closes the way through the jump server, waits up to 1 s for a large packet of WARP on the direct line and starts
   carrying traffic.

**When the node goes over to the temporary tunnel.** UDP through the jump server has not opened in 5 s, no answer has come in 2 s
after the first packet, the connection broke, or the server that answered is not WARP. In the status this is not a failure: `state` stays
`connecting`. The node remembers it for an hour or until the network changes, and the openings of that time begin with step 2. If the
temporary tunnel has not opened either, the jump server is down, and the next attempt begins with UDP again. With a jump server that does not
announce UDP the node does not try it.

`handshake.mode` sets the order:

| `mode` | How the tunnel is opened | When it is needed |
|---|---|---|
| `"auto"` or no key | UDP first, the temporary tunnel if that fails | the ordinary case |
| `"h3"` | UDP only; if it does not work, the attempt ends with an error and there is no tunnel | the server address accepts HTTP/3 alone: the temporary tunnel to it would not open anyway |
| `"h2"` | the temporary tunnel at once, UDP is not tried | the UDP of the jump server is known not to work: the first opening does not wait 2–5 s for it |

The log has an INFO line for every opening: `handshake detour <tag>: opening over UDP` or `handshake detour <tag>: opening through a
temporary tunnel over HTTP/2: <reason>`. Going over from one way to the other is the INFO line `handshake detour <tag>: UDP does not work:
<cause>; reopening through the temporary tunnel, remembered for 1h if it opens`.

**What the key costs when the tunnel opens:**

| Line | With the key | Without it |
|---|---|---|
| ordinary | about 1 s (with a jump server in the USA 2–3 s) | 0.3 s |
| does not pass large packets: another VPN under the tunnel, PPPoE, some mobile networks | about 3 s, about 10 s at worst; after every network change and at most once an hour | 0.3 s |
| loses packets, 20% on the stand | about 2 s, in one opening of ten 5 s and more; 8 s at worst | — |

**A line that does not pass large packets.** If the packet of step 4 did not come, the node opens the
tunnel once more, at once and in a narrow mode: without large packets and without the waits. It remembers
the narrow mode for an hour or until the network changes; until then an opening is a single one. The log
has the INFO line `the direct line carries no large datagrams, reopening for a narrow line; remembered for
1h`.

**A tunnel that is open and silent.** After step 3 WARP has to verify the new address of the node. If the packet
of this check is lost, WARP sends almost nothing for 10 seconds and more. The node sees it by the sizes of the
answers, opens the tunnel again at once, at most twice, and starts carrying traffic after that. The log has the
INFO line `the server has not verified the address of the direct line, reopening`.

**A network that cuts connections it has not seen begin.** The connection comes to the direct line already open, and
some networks cut such a flow: the tunnel is up and carries no data. So before the move the node makes a full
QUIC handshake with the same server from the same port, without your certificate, and drops it. On the direct line the
network now sees an ordinary beginning of a connection with the name from `tls.server_name`. It adds one round trip to
WARP to an opening, usually 0.1 s, and 0.4 s at most. If the handshake fails, the connection moves all the same, on the same port. The
log has the INFO line `handshake on the direct line before the move done in … ms` or `… failed after … ms, moving
without it: …`. With ECH there is no such handshake.

**A network that does not let this handshake through.** Other networks know the beginning of a QUIC connection and drop it or send it
elsewhere by the name. There the handshake spoils the port, and the opening ends with `move to the direct line: no answer`. The node
sorts it out by itself: after an attempt that has not held the next one goes the other way, without the handshake, then with it again, and so by turns. An attempt has held
when the tunnel has worked for 30 seconds; the next opening begins the same way, until the network changes, the device sleeps or the core restarts. The log then has the
INFO line `handshake on the direct line before the move skipped: …` with the reason.
`handshake.warmup`: `"auto"`, the same as no key, is these turns. `true` makes the handshake at every opening: for a network where a tunnel
opened without it goes silent after a while. `false` never makes it.

**Cloudflare Zero Trust.** Through a jump server that carries UDP it opens in the ordinary order and with full-size packets.
Through the temporary tunnel the order is different: the server of Zero Trust closes it when a second one is requested from inside it. The node notices that
by itself, opens the tunnel again at once and from then on requests it from the direct line; the exit country is still that of the jump server.
So the first opening through the temporary tunnel after the core has started takes longer, and the log has one INFO line `the server closes the temporary tunnel when a tunnel is
requested inside it, reopening: …`. There is nothing to set.

**If WARP with `handshake.detour` does not work,** go in this order:

1. Remove `handshake.detour` and find a name in `tls.server_name` with which ordinary WARP opens in this network, for
   example `"tls": { "server_name": "2gis.com" }`. The default is `www.cloudflare.com`;
   if the network does not let it through, another one is needed.
2. If you need another country, put `handshake.detour` back and keep the name. The handshake on the direct line turns
   on by itself; `done` in the line above means it got its answer, `failed` that it did not.
3. If the tunnel opens with the jump server only at the second try after every start of the core, every change of the network and every sleep, and the log has the line `… skipped: …`, set
   `"warmup": false` in the block `handshake`: the first try will not be lost.

**A line with losses.** If the large packet of WARP is lost, the node takes an ordinary line for
one that does not pass large packets and works without them for an hour.

**The jump server is needed on every opening**: at the start, after a break, after a network change and every
time the node wakes from sleep. Between them it may be off.

**Without the jump server there is no tunnel.** The node never opens it directly instead: that would be an exit
in your own country without a word. The connection fails, the node tries again after 1 s, doubling up to
1 minute, and a `urltest` group uses its other nodes meanwhile.

| Text in the log and in `lastError` | What happened |
|---|---|
| `handshake detour <tag>: <cause>` | the jump server does not answer or the temporary tunnel did not open |
| `handshake detour <tag>: over UDP: <cause>; temporary tunnel: <cause>` | neither UDP nor the temporary tunnel worked; each way has its own cause |
| `handshake detour <tag>: over UDP: <cause>` | with `mode: "h3"`: UDP through the jump server did not work |
| `handshake detour <tag>: the helper carries no UDP` | with `mode: "h3"`: the jump server carries no UDP. Take another one or remove `mode` |
| `over UDP: no answer in 2s`, `over UDP: UDP did not open in 5s` | causes inside the lines above: nothing came over the UDP of the jump server; it did not answer the opening of UDP itself |
| `over UDP: UDP through the helper broke: …`, `over UDP: the server that answered is not WARP: …` | the same: UDP broke before the server answered; the jump server led to another server |
| `handshake detour <tag>: the server that answered is not WARP, 6 tries: …; the server address may not serve WARP over HTTP/2` | another Cloudflare server answered every try of the temporary tunnel. So do the addresses that accept HTTP/3 alone: take a jump server that carries UDP or another `server`; or the jump server goes by the name of the site instead of the address: turn on `lx.sniff_guard` (below) |
| `handshake detour <tag>: …; the server address is IPv6, the jump server has to support IPv6` | the temporary tunnel to a server on IPv6 did not open: most likely the jump server has no IPv6 |
| `handshake through <tag>: <cause>; the server address may not serve WARP over HTTP/3` | the temporary tunnel is open, but inside it the server has answered nothing, or another server has answered: then the cause begins with `the server that answered is not WARP`. So do the addresses that accept HTTP/2 alone: take another `server` |
| `handshake through <tag>: <cause>` | the jump server has led to WARP, but the server did not open the tunnel, for example refused the registration |
| `move to the direct line: no answer; UDP to the server may be blocked` | the direct line does not pass UDP to the server |
| `move to the direct line: the server went silent after the first answer` | WARP on IPv6 has stopped three times in a row during the move; the node tries again after a pause |
| `move to the direct line: <cause>` | the direct socket did not open or the connection broke during the move |

**A jump server that goes by the name.** Some proxy servers read the name of the site in the first packet of
the connection and go to it instead of the address of WARP. The tunnel then does not open: another server
answers, or the connection ends with `EOF`. [`lx.sniff_guard`](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni)
with a method in its `tls` section hides the name: all the tries of an opening but one split the packet, and once a split
one has passed, the next openings through this server begin with it. Without the block there is no protection. It does not act on the way over
UDP: if the jump server reroutes that too, the node goes over to the temporary tunnel, and with `mode: "h3"` there is no tunnel.

What the key asks for and what it costs:

- `profile: cloudflare`. The same keys written in full, without the profile, do not count.
- No `detour` on the node, no `version: 1` or `2`: the node works over HTTP/3 alone and does not fall
  back to HTTP/2.
- `server` is an IPv4 or IPv6 address or a domain; a domain is resolved to IPv4, and to IPv6 when it has no IPv4 address. For IPv6 take `2606:4700:103::2`, port 443, or `2606:4700:104::2` as a spare; `2606:4700:103::3` and `2606:4700:102::2` do not fit. Both the jump server and your own line have to pass IPv6, and `address` has to hold an IPv6 address. An opening over IPv6 takes 3.1 s from the start of the core on the stand against 2.8 s over IPv4. In 5–25% of the openings WARP goes silent during the move to the direct line; the node then opens the tunnel again by itself, about 2.4 s later, with the INFO line `the server has gone silent on the direct line, reopening`. TCP over IPv6 inside the tunnel uses smaller segments, and UDP packets over IPv6 of 1300 bytes do not pass (1252 do).
- The server has to accept HTTP/3. Only the temporary tunnel needs HTTP/2, that is, a jump server without UDP: `162.159.198.2` accepts both versions, `162.159.198.1` HTTP/3 alone ([measurements of the addresses](warp-servers-2027-01.md#addresses)).
- A jump server that announces UDP and does not carry it adds 2 s to the first opening; one that does not answer the opening of UDP adds 5 s. After that the openings begin with the temporary tunnel for an hour.
- A connection opened over the UDP of a distant jump server may come to a server of WARP the direct line does not reach: there is no answer for 5 s after the move to it. The node opens the tunnel again at once through the temporary tunnel and begins with it for an hour or until the network changes; the log has the INFO line `the move to the direct line got no answer after the opening over UDP; reopening through the temporary tunnel, remembered for 1h unless the move fails there too`. On the stand, with a jump server in the USA and the client in Israel, up to a third of the openings over UDP ended so, with a jump server in Amsterdam none. With `mode: "h3"` there is no such change: it is the error `move to the direct line: no answer; UDP to the server may be blocked`.
- If there is no answer after the temporary tunnel either, the direct line does not pass UDP to the server: the error is `move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked`, the attempt takes about 11 s, and the next one begins with UDP again.
- The jump server must not go through this node: not by `detour`, not in a chain, not as a member of a group.
- A [`chain`](lx-chain.md) leaves such a node out: the node gets no `detour`, and `GetOutboundConfig`
  names the reason.
- TCP over IPv6 starts with smaller segments (12–14% more packets). New connections use the full size
  after two signs: the large packet of WARP came before the move, and one more large packet came to the
  direct line after it; the log then has the same DEBUG line as in [§3.7](#37-http-version). In the
  narrow mode, with Zero Trust through the temporary tunnel, and when the first packet did not come in 1 s, the segments stay small until the connection
  ends, and large UDP packets over IPv6 may not pass.
- Inside Cloudflare the traffic goes to the country of the jump server, so a far one is slower: 10 MB took
  1.5–1.8 s without the key, 1.7–2.0 s with a jump server in Europe and 3.7–4.3 s with one in the USA.
- Cloudflare may change this behaviour. The core does not check the exit country.

**What the status shows.** `GetMasqueStatus` gives the tag of the jump server the tunnel was opened through, `handshakeDetour`, the step of
the opening that runs now, `handshakeDetourStage` (`udp`: the handshake over the UDP of the jump server, `tunnel`: the temporary tunnel,
`moving`: the move to the direct line, empty: no opening runs), and four fields
about the last opening: how the way over UDP ended (`handshakeDetourUDP`), how the temporary tunnel did (`handshakeDetourTunnel`), whether the
connection has moved to the direct line (`handshakeDetourMoved`) and the code of the cause if the opening failed (`handshakeDetourFailure`):
[values and codes](lxd-grpc-api.md#message-field-reference). In a terminal [`sing-box api masque`](lx-cli.md#api-masque) shows the same.

The rules of the opening:
[opening a WARP tunnel through another node](../SPECS/TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md).

---

# 4. gRPC transport

The transport is upstream's, its fields are described in the [upstream V2Ray Transport
docs](https://sing-box.sagernet.org/en/docs/configuration/shared/v2ray-transport/#grpc). Below are only the `service_name`
forms, where the fork differs from upstream.

The gRPC transport (`"transport": { "type": "grpc" }`) needs no build tag: our builds
ship the lite implementation (`v2raygrpclite`). The full `grpc-go` one is built under
`with_grpc` and is not in the desktop/CLI binary.

## 4.1 `service_name`: the Xray forms

`service_name` has two forms, as in Xray. A single character picks the form: a
leading `/`.

- **No leading `/`** — the whole value is one service segment. It is escaped as a
  whole (`/` inside it becomes `%2F`) and the stream name is always `Tun`. This
  form matches upstream byte for byte.
- **Leading `/`** — the value is a custom path in Xray's convention. Every segment
  is escaped separately, so `/` stays a path separator. The last segment is the
  stream name; a `|…` tail on the stream name (Xray's multi-stream name) is dropped.

| `service_name` | Path on the wire | Service / stream | Note |
|---|---|---|---|
| `TunService` | `/TunService/Tun` | `TunService` / `Tun` | no leading `/` |
| `a/b` | `/a%2Fb/Tun` | `a%2Fb` / `Tun` | no leading `/`, = Xray's old form |
| `/a/b/Tun` | `/a/b/Tun` | `a/b` / `Tun` | custom path, = Xray |
| `/a/b/Stream` | `/a/b/Stream` | `a/b` / `Stream` | stream name comes from the config |
| `/a b/Tun` | `/a%20b/Tun` | `a%20b` / `Tun` | per-segment `PathEscape` |
| `/a/b/Tun\|TunMulti` | `/a/b/Tun` | `a/b` / `Tun` | multi tail dropped, as Xray does |

There is no separate option and no validation: the form is chosen by the content of
`service_name`, as in Xray.

1. The `with_grpc` client does not escape the path for the no-leading-`/` form: it
   sends `"/" + name + "/Tun"` raw, so `a/b` goes out as `/a/b/Tun`. That is
   upstream behaviour. The difference only shows up for a name that contains `/`.
2. Our lite server compares the decoded path, so it is more lenient than Xray: a
   server configured with `service_name: "a/b"` accepts both `/a%2Fb/Tun` and
   `/a/b/Tun`. An Xray server compares strictly, so pick the same form on both ends.
3. Symptom of a form mismatch against an Xray server:
   `v2ray-grpc: unexpected status: 404 Not Found`. The dial reached the server, and the server
   rejected it on the path.

---

# 5. REALITY and VLESS `encryption`

> 🧭 How REALITY recognises its clients, what the hybrid key share is, how the `mlkem768x25519plus` layer works and why: [xray-protocols-explained §1–§2](xray-protocols-explained.md#1-foundation-tls-clienthello-and-the-fingerprint) and [§5](xray-protocols-explained.md#5-vless-encryption-the-post-quantum-layer); typical REALITY failures are there too, [§2.7](xray-protocols-explained.md#27-typical-failures). This chapter holds only fields, defaults and errors.

Two independent layers. REALITY lives in the `tls` block of any TLS-over-TCP outbound
(VLESS, trojan, vmess, the XHTTP transport) and needs `with_utls`. `encryption` is a
flat field on a `vless` outbound, beside `uuid`, with no build tag. The upstream `tls`
fields (`server_name`, `alpn`, `insecure`, `ech`, …) are described in the
[upstream TLS docs](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/); below is only what the fork
added or changed.

## 5.1 `tls.reality` fields

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `enabled` | bool | `false` | Use REALITY instead of regular certificate verification. Needs `utls.enabled: true` ([upstream](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#reality-fields)) |
| `public_key` | base64url without `=`, 32 bytes | — | The server's X25519 public key (Xray `publicKey`) |
| `short_id` | hex, up to 8 bytes | — | Client tag (Xray `shortId`) |
| `key_share` | `""` \| `"hybrid"` \| `"classical"` | `""` | Key share form in the ClientHello ([§5.2](#52-fingerprints-and-the-hybrid-key-share)) |
| `client_version` | string `"X.Y.Z"`, each number 0–255 | unset = `26.3.27` | The client version the server compares with its `minClientVer` / `maxClientVer`. Set it only if the server's operator chose other bounds: `"0.0.1"`. Digits only, no leading zeros |

| `key_share` | ClientHello | Works against |
|---|---|---|
| `""` | whatever the fingerprint carries ([§5.2](#52-fingerprints-and-the-hybrid-key-share)) | depends on the fingerprint ([§5.2](#52-fingerprints-and-the-hybrid-key-share)) |
| `"classical"` | `X25519MLKEM768` removed from `key_share` and `supported_groups`; `chrome`: 594 bytes instead of 1720, one TCP segment instead of two | Xray < v26.9.8 only; newer servers reject silently (`reality verification failed`) |
| `"hybrid"` | the hybrid is required; on a fingerprint without it the handshake fails with a message ([§5.4](#54-reality-validation-errors-verbatim)) | as `""` |

There is no automatic fallback between `hybrid` and `classical`. The Xray fields
`spiderX`, `mldsa65Verify` and `realitySettings.password` are not accepted by the core.

## 5.2 Fingerprints and the hybrid key share

`tls.utls.fingerprint` is an upstream key (enum: `chrome`, `chrome_psk`,
`chrome_psk_shuffle`, `chrome_padding_psk_shuffle`, `chrome_pq`, `chrome_pq_psk`,
`firefox`, `edge`, `safari`, `360`, `qq`, `ios`, `android`, `random`, `randomized`;
plus our `chrome_155`). Under REALITY the fingerprint decides whether the server lets
the node in: Xray ≥ v26.9.8 accepts only a ClientHello with the `X25519MLKEM768` hybrid
key share before `X25519`. The core does not substitute the fingerprint.

| `fingerprint` | Key share in the ClientHello | Xray ≥ v26.9.8 | Preset source |
|---|---|---|---|
| `chrome` and the upstream `chrome_*` | GREASE, X25519MLKEM768, X25519 | passes | metacubex/utls, Chrome 133 |
| `chrome_155` | GREASE, X25519MLKEM768, X25519 | passes | utls-lx fork, Chrome 155: opt-in, adds ML-DSA signature schemes and `trust_anchors`; `chrome` stays 133 |
| `firefox` | X25519MLKEM768, X25519 | passes | metacubex/utls, Firefox 148 |
| `safari` | X25519MLKEM768, X25519 | passes | metacubex/utls, Safari 26.3 |
| `edge`, `ios`, `android`, `360`, `qq` | X25519 only | rejected | no presets with the hybrid exist |
| `random` | as the drawn preset: `chrome`, `firefox` or `safari` | passes | pool without `edge`/`ios` |
| `randomized` | X25519MLKEM768, X25519, P-256; ALPN always | passes | `HelloRandomizedALPN` with the hybrid always on; the rest stays random |

`AuthKey` is computed from the key the server will choose: pure X25519 if present in
`key_share`, otherwise the X25519 part of the hybrid. The client version in the session
id is the required minimum, `26.3.27`, unless the node sets `client_version`.

The choice is per node because the core cannot choose between "the server rejects" and "the
network loses": some networks lose the two-segment hybrid hello while the one-segment classical
hello passes (LxBox #142), Xray's own client hits the same (XTLS#6256), and new Xray servers
require the hybrid. `classical` lowers post-quantum protection and fits old servers only.

## 5.3 ClientHello fragmentation

Upstream `tls` keys; they apply to REALITY too.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `fragment` | string | not set | Cut the ClientHello inside the server name: `segment` — into two TCP segments, waiting for the ACK of the first; `disorder` — the same cut, and one byte is sent with TTL 1, so that it arrives after the rest; `record` — into two TLS records in one packet ([upstream](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment)) |
| `fragment_fallback_delay` | duration | `500ms` | The pause used when the ACK wait time cannot be computed ([upstream](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment_fallback_delay)) |

The former keys still load with a deprecation warning: `fragment: true` is `segment`,
`record_fragment: true` is `record`; both at once is a load error. `disorder` needs a direct TCP
connection: over a `detour` through another node the dial fails with
`TLS disorder requires a direct TCP connection`.

There is no default under `detour`: without the `lx.sniff_guard` block the ClientHello is split only
where the node sets `fragment`. Under a `detour` with no kernel socket below,
the [`lx.detour.strip`](lx-block.md#lxdetourstrip--filters-for-a-node-without-a-kernel-socket)
filter drops the node's `segment` and `disorder` by default, while `record` stays. The `lx.sniff_guard`
block configures protection against relays that reroute by SNI
([lx-block](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni)). A node's explicit value,
the former `"record_fragment": false` included, wins over the block unless the block sets `"override": true`.
Only the handshake is fragmented. How the ClientHello is split under `detour` overall: [lx-config
§9](lx-config.md#9-clienthello-under-detour--no-default).

## 5.4 REALITY validation errors (verbatim)

| Config | Error |
|--------|-------|
| `utls` missing or `enabled: false` | `uTLS is required by reality client` |
| `tls.spoof` or `tls.spoof_method` together with REALITY | `spoof is unsupported in reality` |
| `public_key` not base64url | `decode public_key: …` |
| `public_key` not 32 bytes | `invalid public_key` |
| `short_id` longer than 8 bytes | `invalid short_id` |
| `short_id` not hex | `decode short_id: …` |
| `key_share` outside the set | `unknown reality key_share: X (expected "hybrid" or "classical")` |
| `client_version` outside the format, `""` included | `invalid reality client_version: "1.2" (expected three numbers from 0 to 255 separated by dots, without leading zeros, e.g. "26.3.27")` |
| `key_share: "hybrid"` on a fingerprint without the hybrid (at handshake) | `reality key_share "hybrid": fingerprint Edge 85 carries no X25519MLKEM768 key share` |
| the server rejected the client (any reason) | `reality verification failed` — not a config error; the causes are in [xray-protocols-explained §2.7](xray-protocols-explained.md#27-typical-failures) |

## 5.5 The `encryption` field on `vless`

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `encryption` | string | `""` | `""` / `"none"`: layer off, upstream behaviour byte for byte. Otherwise a spec string validated at `check`/start. In Xray this is `users[0].encryption`, carried over verbatim |

Grammar (dot-separated segments):

```
mlkem768x25519plus.<native|xorpub|random>.<0rtt|1rtt>[.<padding>…].<key>[.<key>…]
```

| Segment | Values | Meaning |
|---------|--------|---------|
| method | `mlkem768x25519plus` | the only one; must match the server |
| appearance | `native` \| `xorpub` \| `random` | how the layer looks on the wire: records shaped like TLS 1.3 / plus XOR of the public keys / a fully random stream |
| rtt | `0rtt` \| `1rtt` | a reusable server ticket / a full handshake on every connection |
| padding | `p-min-max` blocks, dot-separated | segments shorter than 20 characters before the first key; even blocks are lengths (probability %, from, to bytes), odd blocks are gaps (probability %, from, to ms); the first block needs `p ≥ 100` and `min`/`max ≥ 35`; the sum of maxima ≤ 65553. Goes out with every full handshake: on each connection in `1rtt`, on the first one and after the ticket expires in `0rtt` |
| key | base64url | the server's public key: X25519 (32 bytes) or ML-KEM-768 (1184 bytes, ~1579 characters); one or several |

Padding default when no blocks are given: lengths `100-111-1111.50-0-3333`, gaps `75-0-111`.
The server half (`decryption`) is not supported.

Verified on a device on a live subscription with the `native.0rtt` form: 10 nodes that did not
connect without `encryption` came up (6 of 8 WS, 4 of 4 gRPC).

## 5.6 `encryption` validation errors (verbatim)

The outbound puts `parse encryption: ` in front of the string-parsing texts and
`initialize encryption: ` in front of the padding errors.

| Config | Error |
|--------|-------|
| a string of spaces only | `empty encryption string` |
| fewer than four segments | `invalid encryption string: expected at least method.appearance.rtt.key, got N segments` |
| method other than `mlkem768x25519plus` | `unsupported encryption method: X (only mlkem768x25519plus exists)` |
| appearance outside the set | `unknown encryption appearance: X (expected native\|xorpub\|random)` |
| rtt outside the set | `unknown encryption RTT mode: X (expected 0rtt\|1rtt)` |
| empty segment (two dots in a row) | `empty segment in encryption string` |
| key not base64url | `invalid encryption key (not base64url): X` |
| key neither 32 nor 1184 bytes | `invalid encryption key length: N (expected 32 or 1184)` |
| no keys at all | `no encryption keys in encryption string` |
| padding block not `p-min-max` | `invalid padding lenth/gap parameter: X` (spelling as in the reference implementation) |
| first padding block below the threshold | `first padding length must not be smaller than 35` |
| sum of padding maxima above the threshold | `total padding length must not be larger than 65553` |

## 5.7 Examples

VLESS + Vision + REALITY over bare TCP:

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
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64url>", "short_id": "0123abcd" }
  }
}
```

VLESS + `encryption` over WebSocket without outer TLS:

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

The mapping to the Xray keys (`realitySettings.*`, `users[0].encryption`) with notes:
[xray-protocols-explained §2.8](xray-protocols-explained.md#28-example-xray-and-sing-box-lx)
and [§5.8](xray-protocols-explained.md#58-example-xray-and-sing-box-lx).

---

# 6. TrustTunnel outbound and inbound

> 🧭 How TrustTunnel works, what an intermediary sees and how the fork differs from the official client: [trusttunnel-protocols-explained](trusttunnel-protocols-explained.md); typical failures are there too, [§6.5](trusttunnel-protocols-explained.md#65-typical-failures). This chapter holds only fields, defaults and errors.

Every release build carries TrustTunnel: the tags `with_trusttunnel` and `with_quic` (needed for
HTTP/3) are in `LX_TAGS` and in the Android AAR. A custom build without `with_trusttunnel` rejects
both types at load time; the error text is in ["Features and build tags"](#features-and-build-tags).

## 6.1 What it is

TrustTunnel is the AdGuard VPN protocol, licensed under Apache-2.0. The wire specification
is [`PROTOCOL.md` v1.0](https://github.com/TrustTunnel/TrustTunnel/blob/master/PROTOCOL.md)
in the official repository `TrustTunnel/TrustTunnel`. The protocol runs HTTP/2 over TLS or
HTTP/3 over QUIC to the server's domain, with a proxy `CONNECT` and Basic auth inside.
Every TCP connection is a `CONNECT host:port` stream, every UDP session a
`CONNECT _udp2` stream carrying framed datagrams; all streams of a node share one
session. The `trusttunnel` outbound talks to the official endpoint
(`trusttunnel_endpoint`) and to our inbound; the `trusttunnel` inbound serves the
official clients and our outbound. Feature: [TrustTunnel](../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.md).

## 6.2 Outbound fields

| Field | Type | Default | Meaning |
|-------|------|---------|---------|
| `server`, `server_port` | string, number | required | Endpoint address. An IP literal requires `tls.server_name` (§6.3) |
| `username`, `password` | string | required | Sent as `proxy-authorization: Basic` (standard base64 with padding) on every `CONNECT` |
| `network` | `tcp` \| `udp` \| list | both | Networks the node carries |
| `quic` | bool | `false` | `false` — HTTP/2 over TLS/TCP, `true` — HTTP/3 over QUIC (needs `with_quic`) |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | Ignored without `quic` |
| `health_check` | bool | `false` | `CONNECT _check` before a dial on a session silent for more than 30 s (deadline 7 s); never on a timer |
| `idle_timeout` | duration | `lx.trusttunnel.idle_timeout`, else `5m` | Close the session locally after this long without activity and without open streams; `"0"` disables teardown |
| `tls` | sing-box `tls` block | required, `enabled: true` | `server_name`, `certificate`, `insecure`, `utls`, `fragment`, `ech`. ALPN: empty → `h2` (`h3` with `quic`) |
| Dial Fields | — | — | `detour`, `bind_interface`, `domain_resolver`, … |

The global default is set in the root `lx` block: absent or `0` means 5 minutes. A node's
own `idle_timeout` wins, including an explicit `"0"`:

```json
{ "lx": { "trusttunnel": { "idle_timeout": "10m" } } }
```

For HTTP/2, uTLS with the Chrome fingerprint is recommended:

```json
"tls": { "enabled": true, "server_name": "vpn.example.com", "utls": { "enabled": true, "fingerprint": "chrome" } }
```

With `quic: true` uTLS is unavailable: start fails with `uTLS is not supported with quic`.
HTTP/3 keeps quic-go's fingerprint: its QUIC Initial, ClientHello and HTTP/3 SETTINGS are
Go's. On HTTP/2 the session's SETTINGS values and connection window are Chrome's
(`HEADER_TABLE_SIZE 65536`, `ENABLE_PUSH 0`, `INITIAL_WINDOW_SIZE 6291456`,
`MAX_HEADER_LIST_SIZE 262144`, `WINDOW_UPDATE 15663105`), with or without uTLS. The
SETTINGS order, an extra `MAX_FRAME_SIZE`, the pseudo-header order and HEADERS without
priority stay Go's, because `x/net/http2` is used without a fork. The protocol has no
padding, so TLS-in-TLS of a proxied HTTPS connection stays visible to traffic analysis.

## 6.3 Start-time validation (verbatim)

| Condition | Error |
|-----------|-------|
| `tls` missing or `enabled: false` | `TLS required` |
| `server` is an IP, `tls.server_name` empty | `tls.server_name is required when server is an IP address: the server routes by SNI and drops a ClientHello without it` |
| empty `username` / `password` | `missing username` / `missing password` |
| `icmp` in `network` | `outbounds[N].network: unknown network: icmp` (config decoding) |
| `quic: true` + `tls.utls.enabled` | `uTLS is not supported with quic` |
| unknown congestion control | `unknown quic_congestion_control: <value>` |
| `tls.alpn` set without `h2` (`h3` with `quic`) | `tls.alpn must contain h2` |
| `quic: true` in a build without `with_quic` | `trusttunnel: HTTP/3 requires the with_quic build tag` |
| `lx.trusttunnel.idle_timeout` < 0 | `lx.trusttunnel.idle_timeout must be >= 0` |

## 6.4 Session behaviour

- **The dial waits for the server's answer.** 200 → a connection; anything else is an error from the
  dial with the code and `X-Warning`:
  `trusttunnel: server responded 502 Bad Gateway: 300 - Connection failed for some reason` or
  `trusttunnel: server responded 407 Proxy Authentication Required`. A 403/404/405/407 also tears
  the session down.
- **No keepalive, no timers while idle.** No HTTP/2 PING, no QUIC keepalive. The HTTP/3
  session's QUIC idle timeout is a fixed 600 s, the endpoint's own
  `client_listener_timeout_secs`; the idle window below applies on top of it. If a session has been silent for longer than
  the idle window, it is treated as stale: the next `CONNECT` on it goes together with a `CONNECT _check`. If
  the server is silent for 3 s, the session is rebuilt and the `CONNECT` repeated once within
  the caller's deadline. If it answers, the session stays, and a slow destination does not
  affect the other connections. With `idle_timeout: "0"` the stale
  window is 5 minutes.
- **One session per node.** At the endpoint's stream limit (1000 on HTTP/2, 4096 on
  HTTP/3) a dial waits for a free stream within its deadline; no second session is opened.
- **Network change** (`InterfaceUpdated`) drops the session, one being opened included; QUIC migration is off on
  the endpoint.
- **DNS asymmetry.** TCP domains go to the endpoint unresolved and are resolved there. UDP
  frames carry IP addresses only, so a UDP destination domain is resolved locally with
  the node's `domain_resolver` (else `route.default_domain_resolver`, else the DNS rules).
  For UDP DNS that does not leak, detour the resolver through the node itself.
- **IPv6 inside `::/96`** (including `::1`) cannot be carried by a UDP frame: 12 zero bytes
  mean IPv4 in the frame format, and the official endpoint decodes them the same way.
- **The node names its platform and core.** A TCP `CONNECT` carries `user-agent: <platform>
  sing-box-lx` (`Mac`, `Windows`, `Linux`, `Android`, `iOS`), every UDP frame the application
  name `sing-box-lx`. The `_udp2` stream has the user agent `<platform> _udp2`, `_check` has
  `<platform> unknown`.

## 6.5 Outbound key mapping

The table puts three sources side by side:

- the official CLI client `trusttunnel_client` 1.1.11 — the `[endpoint]` table of its
  TOML; the endpoint's export, subscription and `tt://` link carry the same keys;
- the fork sing-box-extended 2.7.2 — keys of its
  [`examples/trusttunnel/client.json`](https://github.com/shtorm-7/sing-box-extended/tree/v1.14.1-extended-2.7.2/examples/trusttunnel);
- this fork.

sing-box rejects unknown keys at load time, so an extended config needs the renames below
before it starts here.

| Official client (TOML) | sing-box-extended 2.7.2 | sing-box-lx | Note |
|------------------------|-------------------------|-------------|------|
| `addresses = ["ip:port"]` | `server`, `server_port` | `server`, `server_port` | One node per address. An IP in `server` needs `tls.server_name` |
| `hostname` (`custom_sni` if set) | `tls.server_name` | `tls.server_name` | The endpoint routes by SNI |
| `username`, `password` | `username`, `password` | `username`, `password` | An empty `password` is a start error here |
| — | `network` | `network` | `tcp`, `udp` or both (default) |
| `upstream_protocol = "http2"` / `"http3"` | `quic: false` / `true` | `quic: false` / `true` | The client's `auto` (H2/H3 race) is a `urltest` group of two nodes here |
| — | `congestion_controller` (`bbr`, `bbr_standard`, `bbr2`, `bbr2_variant`, `cubic`, `reno`) | `quic_congestion_control` (`bbr`, `cubic`, `reno`) | Named as on the upstream `naive` outbound; rename the key |
| — | `cwnd` | — | Not supported; drop the key |
| — | `multiplex` (`max_connections`, `min_streams`, `max_streams`) | — | One session per node (§6.4); drop the key |
| — (the client checks on events itself) | `health_check` | `health_check` | Here: `CONNECT _check` on events only, never on a timer |
| — | — | `idle_timeout` (default `5m`, `lx.trusttunnel.idle_timeout`) | This fork only |
| `tls_profile` (`chrome`, `safari`, `firefox`, …) | `tls.utls.fingerprint` | `tls.utls.fingerprint` | HTTP/2 only; recommended `chrome` (§6.2); with `quic: true` a start error |
| `certificate` (PEM) | `tls.certificate` / `certificate_path` | `tls.certificate` / `certificate_path` | The `tt://` link carries a DER chain; the importer converts it to PEM |
| `skip_verification` | `tls.insecure` | `tls.insecure` | |
| `anti_dpi` | `tls.fragment` | `tls.fragment` | The closest built-in equivalent, not the same split |
| `has_ipv6 = false` | `domain_resolver.strategy: "ipv4_only"` | `domain_resolver.strategy: "ipv4_only"` | The endpoint refuses IPv6 destinations |
| `client_random` (export: `client_random_prefix`), `client_random_auth_key` | — | — | Not supported: a server with such rules drops the ClientHello |
| `dns_upstreams`, `vpn_mode`, `exclusions`, `killswitch_*`, `post_quantum_group_enabled`, `[listener.*]`, `name` | `dns`, `route`, `inbounds` | `dns`, `route`, `inbounds` | Not node settings: these are sing-box's DNS, routing and local inbounds |

## 6.6 Inbound fields

| Field | Type | Default | Meaning |
|-------|------|---------|---------|
| Listen Fields | — | — | `listen`, `listen_port`, … |
| `users` | `[{username, password}]` | required | Empty list or an empty field in an entry — start error (`missing users`, `users[N]: missing password`) |
| `network` | `tcp` \| `udp` \| list | both | Which listeners to open, as on the upstream `naive` inbound: `tcp` — HTTP/2 over TLS, `udp` — HTTP/3 over QUIC. `udp` without `with_quic`: start error when alone, a warning (`HTTP/3 disabled: …`) when both. Tunnelled networks are always TCP and UDP; restrict them with route rules |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | Unknown — start error |
| `tls` | sing-box inbound `tls` block | required, `enabled: true` | ALPN is set by the inbound: `h2` is prepended on TCP, `h3` appended on UDP |

Each TCP `CONNECT` reaches the router with `inbound`, `user`, `source` (the client),
`destination` (a domain stays a domain) and `origin_destination` (the listener address).
Each UDP flow of a `_udp2` stream reaches it as a packet connection with the frame's
source. When the client sends a zero source, the session address becomes the source.

## 6.7 Inbound behaviour

- **The answer to `CONNECT` follows the dial.** 200 goes out on the router's first read of
  the connection, a failed dial is 502 + `X-Warning` (`300 - Connection failed for some
  reason`, `301 - …` for an unreachable host, `302 - …` for a timeout), the same way the
  official endpoint answers. With a `sniff` route action the router reads before dialing,
  so the 200 goes out early and a later dial failure is a plain stream close.
- **Refused credentials** → 407 + `proxy-authenticate: Basic realm=Authorization Required`;
  the log line (ERROR) names the source address, without the credentials.
- **UDP flows are capped.** One client session holds at most 1024 flows (address pairs), all
  its `_udp2` streams together; a new one above that replaces the flow idle for longest.
- **Not the AdGuard product.** No rules by `client_random`, no subscription endpoint, no
  ping / speed-test hosts, no reverse proxy, no ICMP (`CONNECT _icmp` → 404). Every
  non-tunnel request (a browser, a scanner) gets 404 with an empty body and no
  `proxy-authenticate`. HTTP/1.1 is not served.
- **A route rule closes private networks.** It replaces the official endpoint's
  `allow_private_network_connections = false`:

```json
{ "route": { "rules": [ { "inbound": "tt-in", "ip_is_private": true, "action": "reject" } ] } }
```

## 6.8 Inbound key mapping

The official endpoint (`trusttunnel_endpoint` 1.1.0: `vpn.toml`, `credentials.toml`,
`hosts.toml`), sing-box-extended 2.7.2 (keys of its
[`examples/trusttunnel/server.json`](https://github.com/shtorm-7/sing-box-extended/tree/v1.14.1-extended-2.7.2/examples/trusttunnel))
and this fork.

| Official endpoint (TOML) | sing-box-extended 2.7.2 | sing-box-lx | Note |
|--------------------------|-------------------------|-------------|------|
| `listen_address = "0.0.0.0:443"` | `listen`, `listen_port` | `listen`, `listen_port` | |
| `[listen_protocols.http2]` / `[listen_protocols.quic]` present | `network: tcp` / `udp` | `network: tcp` / `udp` | Which listeners open; both by default. Tunnelled networks are always TCP and UDP |
| `credentials.toml` `[[client]]` `username`, `password` | `users[].name`, `users[].password` | `users[].username`, `users[].password` | `username`, as on every upstream inbound; rename `name` |
| `hosts.toml` `[[main_hosts]]` `hostname`, `cert_chain_path`, `private_key_path` | `tls.server_name`, `certificate_path`, `key_path` | `tls.server_name`, `certificate_path`, `key_path` | |
| — | `tls.alpn: ["h2", "h3"]` | set by the inbound | `h2` on TCP, `h3` on UDP; an explicit list is kept and completed |
| — | `congestion_controller` | `quic_congestion_control` (`bbr`, `cubic`, `reno`) | Rename the key |
| — | `cwnd` | — | Not supported; drop the key |
| `client_listener_timeout_secs` | — | fixed 600 s | Idle session limit, as the endpoint's default |
| `max_concurrent_streams`, `initial_max_streams_bidi` | — | fixed 1000 (H2) / 4096 (H3) | The endpoint's defaults |
| `allow_private_network_connections = false` | — | route rule `ip_is_private` + `action: reject` | Example in §6.7 |
| `auth_failure_status_code` | — | fixed: 407 on `CONNECT`, 404 otherwise | |
| `ipv6_available = false` | — | route rules / DNS `strategy` | |
| `udp_connections_timeout_secs` | — | sing-box's UDP timeout | `udp_timeout` of a `route-options` rule, 5 min by default |
| `rules_file` (`client_random` rules), `[reverse_proxy]`, `[icmp]`, `[metrics]`, `[subscription]`, ping / speed-test hosts | — | — | Not supported |

## 6.9 Examples

### Outbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-node",
  "server": "vpn.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "network": "",
  "quic": false,
  "quic_congestion_control": "bbr",
  "health_check": false,
  "idle_timeout": "5m",
  "tls": {
    "enabled": true,
    "server_name": "vpn.example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" }
  }
}
```

### Inbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-in",
  "listen": "::",
  "listen_port": 443,
  "users": [
    { "username": "user", "password": "secret" }
  ],
  "network": "",
  "quic_congestion_control": "bbr",
  "tls": {
    "enabled": true,
    "server_name": "vpn.example.com",
    "certificate_path": "/etc/sing-box/fullchain.pem",
    "key_path": "/etc/sing-box/key.pem"
  }
}
```

> 📖 A loopback stand with the official endpoint and client:
> [`lx-test/trusttunnel/`](../lx-test/trusttunnel/README.md).

---

# 7. Xray's HTTP header (`headerType=http`)

A link with `type=tcp` (or `type=raw`) and `headerType=http` belongs to Xray's `tcpSettings.header.type: "http"`: the connection starts with the head of an HTTP/1.1 request and of a response, and then goes as plain TCP. In sing-box this is the upstream transport `"type": "http"` without TLS. No build tag is needed.

**With TLS and REALITY such servers are not supported.** With `tls` the transport `http` speaks HTTP/2, and the server waits for HTTP/1.1; `alpn` does not change that. A link with `headerType=http` and `security=tls` or `security=reality` does not turn into a working node.

## 7.1 From a link to a config

| Link | VMess JSON | Config | If absent |
|---|---|---|---|
| `headerType=http` | `"net": "tcp"`, `"type": "http"` | `transport.type: "http"`, `transport.method: "GET"` | — |
| `host=a.com,b.com` | `"host"` | `transport.host: ["a.com", "b.com"]`; a random one is taken for every connection | `Host` is the server address |
| `path=/a,/b` | `"path"` | `transport.path: "/a"`, the first path of the list | `/` |

An Xray server checks the path only, and it has to match one of its list exactly. `method` may be left out, the server accepts any; `GET` looks like Xray's client.

## 7.2 Example

`vless://…@203.0.113.10:80?type=tcp&security=none&headerType=http&host=example.com&path=/video`:

```json
{
  "type": "vless",
  "tag": "vless-http-header",
  "server": "203.0.113.10",
  "server_port": 80,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "transport": {
    "type": "http",
    "method": "GET",
    "host": ["example.com"],
    "path": "/video"
  }
}
```

For `vmess` and `trojan` the block `transport` is the same.

## 7.3 Troubleshooting

| Log line | Cause |
|---|---|
| `v2ray-http: unexpected status: 404 Not Found` | the path is not in the server's list |
| `v2ray-http: unexpected status: 400 Bad Request` | the server took the header and rejected the protocol inside: a wrong UUID or password |
| `v2ray-http: unexpected status: …` | the server answers with a status of its own; the client accepts `200` only |
| `unknown version: 72` (VLESS) | the server expects the HTTP header, and the node has no `transport` |

---

## See also

- **[lx-config.md](lx-config.md)** — the downstream-features overview these
  chapters expand on (feature table, build tags, plus idle-suspend, DNS group, VLESS
  `encryption`, `lxd`, observability).
- **[lx-energy.md](lx-energy.md)** — the energy model, idle-suspend timelines and the
  recommended mobile configuration (relevant to AWG endpoint suspend).
- **[xray-protocols-explained.md](xray-protocols-explained.md)** — how XHTTP, REALITY, Vision and
  VLESS `encryption` work and how the fork supports them. The same for the other protocols:
  [amneziawg-explained.md](amneziawg-explained.md), [masque-explained.md](masque-explained.md),
  [trusttunnel-protocols-explained.md](trusttunnel-protocols-explained.md).
- Feature specs: [XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.md),
  [AmneziaWG](../SPECS/FEATURES/003-AWG/FEATURE.md), [MASQUE /
  WARP](../SPECS/FEATURES/009-MASQUE_WARP/FEATURE.md),
  [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.md), [VLESS
  `encryption`](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md),
  [TrustTunnel](../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.md).
