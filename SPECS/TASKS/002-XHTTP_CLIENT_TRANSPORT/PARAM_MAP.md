# XHTTP PARAM_MAP — a map of the Xray XHTTP ("splithttp") parameters

> 🌐 Русская версия: **[PARAM_MAP.ru.md](PARAM_MAP.ru.md)**.

A companion document to [SPEC.md](SPEC.md) (XHTTP_CLIENT_TRANSPORT).
A detailed map of **"which parameter does what in Xray"** across all the extended XHTTP fields,
collected by an audit of the sources of **XTLS/Xray-core** (`transport/internet/splithttp/*`,
branch `main`) and of the fork **shtorm-7/sing-box-extended** (`transport/v2rayxhttp/*` +
`option/v2ray_transport.go`, branch `extended`), with adversarial verification of each card
against the source.

## Contents

- [0. How to read this map](#0-how-to-read-this-map)
- [1. The current sing-box-lx base ↔ the Xray default (important!)](#1-the-current-sing-box-lx-base--the-xray-default-important)
- [2. Group: session / seq placement (core)](#2-group-session--seq-placement-core)
- [3. Group: uplink-data (obfs + tuning)](#3-group-uplink-data-obfs--tuning)
- [4. Group: X-Padding obfs (obfs)](#4-group-x-padding-obfs-obfs)
- [5. Group: server-only (documented, NOT implemented)](#5-group-server-only-documented-not-implemented)
- [6. What of this we implement in sing-box-lx (summary)](#6-what-of-this-we-implement-in-sing-box-lx-summary)

## 0. How to read this map

- **Xray field** — the name in `config.proto` / the generated `config.pb.go` (camelCase) and the Go field.
- **JSON (ours)** — the recommended `snake_case` name in the sing-box-lx config (as in `sing-box-extended`).
- **Client?** — whether the field is consumed by the **client** side. We build a **client-only** transport,
  so this is the main column: server-only fields are documented but **not implemented**.
- **Tier** — `core` (needed for basic compatibility), `obfs` (anti-DPI), `tuning` (packet-up
  performance), `server-only` (cannot be implemented on the client).
- The quotes give a **function/symbol**, not a line number: line numbers in both upstreams drift between
  revisions (the verification confirmed this), while function names are stable.

### Summary table (16 fields from the NekoBox+/sing-box-extended list)

| # | Parameter (camelCase) | JSON (our snake_case) | Client? | Tier | In one line |
|---|----------------------|------------------------|:-------:|-----|----------------|
| 1 | `sessionPlacement`     | `session_placement`      | ✅ | core   | Where to put the session id: path/query/header/cookie |
| 2 | `sessionKey`*          | `session_key`            | ✅ | core   | The key name for the session id (when not path) |
| 3 | `seqPlacement`         | `seq_placement`          | ✅ | core   | Where to put the packet number (packet-up): path/query/header/cookie |
| 4 | `seqKey`               | `seq_key`                | ✅ | core   | The key name for seq (when not path) |
| 5 | `uplinkDataPlacement`  | `uplink_data_placement`  | ✅ | obfs   | Where to put the upload payload (packet-up): body/header/cookie/auto |
| 6 | `uplinkDataKey`        | `uplink_data_key`        | ✅ | obfs   | The base header/cookie name for the chunked payload |
| 7 | `uplinkChunkSize`      | `uplink_chunk_size`      | ✅ | tuning | The chunk size (in base64 characters) for the header/cookie payload |
| 8 | `uplinkHTTPMethod`     | `uplink_http_method`     | ✅ | core   | The HTTP method of upload requests (default POST) |
| 9 | `xPaddingObfsMode`     | `x_padding_obfs_mode`    | ✅ | obfs   | The main switch: legacy (Referer) vs configurable obfs |
| 10 | `xPaddingKey`         | `x_padding_key`          | ✅ | obfs   | The cookie/query parameter name for the padding (obfs mode) |
| 11 | `xPaddingHeader`      | `x_padding_header`       | ✅ | obfs   | The header name for the padding (obfs mode) |
| 12 | `xPaddingPlacement`   | `x_padding_placement`    | ✅ | obfs   | Where to put the padding: cookie/header/query/queryInHeader |
| 13 | `xPaddingMethod`      | `x_padding_method`       | ✅ | obfs   | The padding generation algorithm: repeat-x / tokenish |
| 14 | `serverMaxHeaderBytes`| `server_max_header_bytes`| ❌ | server-only | The header size limit on the **server** |
| 15 | `noSSEHeader`         | `no_sse_header`          | ❌ | server-only | The server does not send `Content-Type: text/event-stream` |
| 16 | `scMaxBufferedPosts`  | `sc_max_buffered_posts`  | ❌ | server-only | The depth of the upload reordering buffer on the server |
| 17 | `scStreamUpServerSecs`| `sc_stream_up_server_secs`| ❌ | server-only | The keepalive-padding interval in the stream-up response (server) |
| 18 | `scMaxConcurrentPosts`| `sc_max_concurrent_posts`| ❌ | legacy/ignore | The legacy limit of parallel upload POSTs; **removed from current Xray** |

\* `sessionKey` was not in the original NekoBox+ list of 16, but it is the paired key of `sessionPlacement`
(just as `seqKey` is paired with `seqPlacement`); without it the query/header/cookie placement for session
is incomplete. We count it as part of the core set.

### Bonus: client upload-tuning fields (outside the list of 16, but the client reads them)

The audit revealed two fields that the **client reads** in packet-up but that are not in the original list:

| Parameter | JSON | Client? | Tier | What it does |
|----------|------|:-------:|-----|------------|
| `scMaxEachPostBytes`   | `sc_max_each_post_bytes`    | ✅ | tuning | The max size of one upload POST (the splitting threshold) |
| `scMinPostsIntervalMs` | `sc_min_posts_interval_ms`  | ✅ | tuning | The min interval between upload POSTs (anti-burst) |

We include them in the implementation for completeness of packet-up (details in §6 of the SPEC).

### HTTP version: `alpn` from `tlsSettings`

This field is not from `xhttpSettings`, but it affects the XHTTP client: Xray picks the HTTP version from it
(`decideHTTPVersion`).

| Xray parameter | JSON (ours) | Client? | Rule |
|---------------|------------|:-------:|---------|
| `tlsSettings.alpn` (in the link — `alpn`) | `tls.alpn` | ✅ | a single element `h3` → HTTP/3 (QUIC/UDP, needs `with_quic`); a single `http/1.1` → HTTP/1.1; otherwise HTTP/2; REALITY → always HTTP/2; without TLS — HTTP/1.1 (formerly h2c). See [SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) §5.1 |

---

## 1. The current sing-box-lx base ↔ the Xray default (important!)

**Our existing implementation (`transport/v2rayxhttp`) is compatible with a default Xray server**
without the new fields, because:

| Aspect | Our current code | Equivalent in terms of these fields |
|--------|------------------|----------------------------------|
| Padding | `x_padding=<zeros>` in the query inside the `Referer` header | `xPaddingObfsMode=false` (the legacy Xray branch) |
| Session id | the path segment `<path>/<sessionId>` | `sessionPlacement=path` |
| Seq | the path segment `<path>/<sessionId>/<seq>` | `seqPlacement=path` |
| Upload payload | the POST body | `uplinkDataPlacement=body` |
| Upload method | `POST` (`GET` for download) | `uplinkHTTPMethod=POST` |

The extension adds alternative modes on top of a working baseline. The defaults of all the new fields
are chosen so that the behavior without the new keys stays byte for byte the same as in v1.

---

## 2. Group: session / seq placement (core)

### `sessionPlacement` + `sessionKey`

- **Xray field:** `Config.SessionIDPlacement` (proto `sessionIDPlacement=20`), `Config.SessionIDKey`
  (`sessionIDKey=21`). ⚠️ In Xray the field is called `sessionID*`, while sing-box-extended exposes the JSON
  as `session_placement`/`session_key` (the normalizer `GetNormalizedSessionPlacement`). **A name
  mismatch** — we account for it in the implementation.
- **Purpose:** where to put the **session id** on every request (both the GET download and the POST upload), so that
  the server can demultiplex logical connections sharing one HTTP origin and stitch the
  upload POSTs to the matching download GET.
- **Values:** `path` | `query` | `header` | `cookie`. (Unlike uplink-data — there is **no** `body`/`auto`.)
  Any other value is rejected: `unsupported session placement: …`.
- **Default:** `path` (empty → `path`).
- **On-wire:**
  - `path` → the first path segment after the base path: `<path>/<sessionId>` (session **before** seq).
  - `query` → `?<sessionKey>=<sessionId>`.
  - `header` → `<sessionKey>: <sessionId>`.
  - `cookie` → `Cookie: <sessionKey>=<sessionId>`.
- **Key (`sessionKey`):** `GetNormalizedSessionKey` — default `X-Session` for header, `x_session` for
  cookie/query, `""` (not used) for path. The case is asymmetric: header — the canonical `X-Session`,
  cookie/query — the lowercase `x_session`. Client and server must match.
- **Id generation:** `GenerateSessionID` — N random characters from `SessionIDTable`/`SessionIDLength`,
  otherwise a UUID string. Our current `newSessionID()` already gives the UUID format → compatible.
- **Server:** `ExtractMetaFromRequest`. An empty sessionId → HTTP 400, **except** in the modes
  `""`/`auto`/`stream-one`/`stream-up` (there a single implicit session is allowed).
- **Source:** Xray `config.go` `GetNormalizedSessionPlacement`/`…Key`/`ApplyMetaToRequest`/
  `ExtractMetaFromRequest`; extended `transport/v2rayxhttp/dialer.go` `ApplyMetaToRequest`,
  `utils.go` `GenerateSessionID`, `option/v2ray_transport.go` validation + normalizers.

### `seqPlacement` + `seqKey`

- **Xray field:** `Config.SeqPlacement` (`seqPlacement=22`), `Config.SeqKey` (`seqKey=23`).
- **Purpose:** where to put the **packet number** (`seqStr`) on every uplink POST in **packet-up**. seq is
  a monotonic `int64` from 0, the format is a decimal ASCII string (`strconv.FormatInt(seq,10)`), one per
  chunk, so that the server reorders POSTs that arrived out of order into a correct stream. **Packet-up only**;
  in stream-up/stream-one seqStr = `""` and is not sent.
- **Values:** `path` | `query` | `header` | `cookie`. Otherwise — `unsupported seq placement: …`.
- **Default:** `path` (empty → `path`).
- **On-wire:**
  - `path` → the **second** path segment: `<path>/<sessionId>/<seq>` (session first, seq second — **the order is
    load-bearing**, the server parses the segments by position).
  - `query` → `?<seqKey>=<seq>`.
  - `header` → `<seqKey>: <seq>`.
  - `cookie` → `Cookie: <seqKey>=<seq>`.
  - The value is always a raw decimal string; the placement only carries it, does not encode it.
- **Key (`seqKey`):** `GetNormalizedSeqKey` — default `X-Seq` (header) / `x_seq` (cookie/query) / `""` (path).
- **Server:** reads it back symmetrically; parses `strconv.ParseUint(seqStr,10,64)`; a parse error →
  HTTP **500**. A GET with a non-empty seq = uplink; a GET with an empty seq = downlink.
- ⚠️ **Verification correction:** the header `Access-Control-Allow-Credentials: true` is **NOT set**
  for cookie/query placement or anywhere else (it is absent from the sources of both upstreams — it was a
  hallucination in the audit draft).
- **Source:** extended `dialer.go` `ApplyMetaToRequest` + `appendToPath` (inserts the `/` separator),
  `client.go` (`var seq int64` / `seqStr := strconv.FormatInt(seq,10)` / `seq += 1`); Xray `config.go`
  methods of the same names; server `hub.go`/`server.go` `strconv.ParseUint`.

---

## 3. Group: uplink-data (obfs + tuning)

### `uplinkDataPlacement`

- **Xray field:** `Config.UplinkDataPlacement` (`uplinkDataPlacement=24`).
- **Purpose:** where to carry the **upload payload** for one packet-up POST/GET request. It affects **only**
  packet-up (stream-up/stream-one always stream the body).
- **Values:** `body` | `auto` | `header` | `cookie`.
  - `body`/`auto` → payload = the raw request body, `Content-Length` is set. (On the **client** `auto` behaves
    as `body`; the `auto` difference exists only on the server, which on `auto` concatenates header+cookie+body.)
  - `header` → the payload is `base64.RawURLEncoding`, cut into chunks, each → the header `<uplinkDataKey>-<i>`
    (i from 0, ascending).
  - `cookie` → the same, but the cookie `<uplinkDataKey>_<i>` (the separator is `_`, not `-`).
- **Default:** after validation — `auto` (empty → `auto`); the pure `GetNormalizedUplinkDataPlacement`
  returns `body` for empty. The pure client default behavior = payload in the body.
- **Mode gate:** `header`/`cookie` are **rejected** if `mode != packet-up`
  (`UplinkDataPlacement can be <x> only in packet-up mode`). ⚠️ This gate lives **only in the
  sing-box-extended** option layer, not in the Xray-core core.
- **Server:** reassembles by iterating the indices `i=0..` while there are keyed headers/cookies, `strings.Join` without
  a separator, then `base64.RawURLEncoding.DecodeString`. Broken base64 → 400; exceeding
  `scMaxEachPostBytes` → 413.
- **Source:** extended `utils.go` `FillPacketRequest` + `GetRequestHeaderWithPayload`/
  `GetRequestCookiesWithPayload`; server `server.go`; Xray `config.go`/`hub.go`.

### `uplinkDataKey`

- **Xray field:** `Config.UplinkDataKey` (`uplinkDataKey=25`).
- **Purpose:** the base **name** of the header/cookie for the chunked payload (header/cookie placement). This is a
  **name/obfuscation key, not a cryptographic one** — the payload is base64url-encoded, not encrypted.
- **On-wire:** header `fmt.Sprintf("%s-%d", key, i)` (`X-Data-0`, `X-Data-1`, …); cookie
  `fmt.Sprintf("%s_%d", key, i)` (`x_data_0`, …).
- **Default:** with placement≠body and an empty key — `X-Data` (header/auto) / `x_data` (cookie). For body —
  empty (not used).
- **Source:** extended `utils.go` of the same functions; the default — `checkV2RayXHTTPBaseOptions`.

### `uplinkChunkSize`

- **Xray field:** `Config.UplinkChunkSize` (`uplinkChunkSize=26`, type `RangeConfig`).
- **Purpose:** a `Range[int]` (From..To) — the size **in base64 characters** of each chunk for the header/cookie
  payload. For each chunk the client takes `min(Range.Rand(), remainder)`. It does not affect the body placement
  (there the size is governed by `scMaxEachPostBytes`).
- **Default (depends on placement):** cookie → `[2048, 3072]`; header → `[3000, 4000]`; otherwise → the value of
  `scMaxEachPostBytes` (default `[1_000_000, 1_000_000]`). Floor: `From < 64` → pulled up to 64.
- **Server:** does **not use** it for reassembly — it iterates the indices blindly and joins. So the chunk size is
  purely a client emission policy; any valid split the server can reassemble works.
- **Source:** extended `option/v2ray_transport.go` `GetNormalizedUplinkChunkSize`; usage in `utils.go`.

### `uplinkHTTPMethod`

- **Xray field:** `Config.UplinkHTTPMethod` (`uplinkHTTPMethod=19`).
- **Purpose:** the HTTP method of client→server **upload** requests (the packet-up POST and the stream-up/stream-one
  upstream request with a body). Download (stream-down) is always `GET` and is not affected. It allows disguising
  the upload as a non-POST verb.
- **On-wire:** the request method (request-line / `:method`). `GET` when body==nil (download), otherwise the configured
  method.
- **Default:** `POST`. ⚠️ The upper-casing of the value is **only** in the sing-box-extended option layer; Xray-core
  `GetNormalizedUplinkHTTPMethod` returns the value as is.
- **Mode gate (lx: soft fallback):** `GET` makes sense **only** with `mode=packet-up`, because stream-up/
  stream-one need a request with a body, and the server treats a GET with a body as stream-down. `GET` outside
  packet-up is replaced with `POST` (the default, valid in all modes) with a `WARN` in the log; in `packet-up` `GET`
  is kept. A hard error here would bring down the whole config because of one bad subscription node
  (observed: `initialize outbound[N] … can be GET only in packet-up mode`). The gate is in extended
  (`normalizeMeta`, `meta.go`). See [SPEC §3](SPEC.md) and the test `TestUplinkGetFallsBackToPostOutsidePacketUp`.
- **Server:** routes by method, not by equality with the configured value: `GET` + a non-empty seq =
  uplink; any non-GET = uplink. There is no explicit check of the configured method.
- **Source:** extended `dialer.go` `OpenStream`/`PostPacket`; `option/v2ray_transport.go`
  `GetNormalizedUplinkHTTPMethod`; Xray `config.go`/`client.go`/`hub.go`.

---

## 4. Group: X-Padding obfs (obfs)

### `xPaddingObfsMode`

- **Xray field:** `Config.XPaddingObfsMode` (bool, `xPaddingObfsMode=14`).
- **Purpose:** the **main switch** of the padding scheme.
  - `false` (default/legacy): the padding is **always** `queryInHeader` in the `Referer` — the request carries
    `Referer: <scheme>://<host><path>?x_padding=<padding>`. The key is hardwired to `x_padding`, the header is hardwired to
    `Referer`, the method is implicitly repeat-x.
  - `true` (obfs): the padding by the configurable `xPaddingKey`/`xPaddingHeader`/`xPaddingPlacement`/
    `xPaddingMethod` — it can be moved to any cookie/header/query/queryInHeader and the algorithm can be chosen.
- **Padding is mandatory in both modes** — `x_padding_bytes` cannot be turned off. Only the form and where the
  server looks for/validates it change.
- **Default:** `false` (JSON `x_padding_obfs_mode`, omitempty).
- **On-wire:**
  - `false` → `Referer: …?x_padding=XXXX…` (our **current** code).
  - `true` → the padding by `xPaddingPlacement` in the header (default `X-Padding`)/cookie/query/queryInHeader.
  - The server response mirrors it: obfs → the same placement; non-obfs → a `header` named `X-Padding`
    (the response default **differs** from the request's Referer default).
- **Server:** `ExtractXPaddingFromRequest(request, obfsMode)` → `IsPaddingValid` against
  `GetNormalizedXPaddingBytes`. Invalid → HTTP **400**. It also gates
  `obfsPaddingAccepted := XPaddingObfsMode && paddingValue != ""`, which (together with `scStreamUpServerSecs.To>0`
  **or** the legacy Referer marker) enables the periodic server keepalive padding.
- ⚠️ **Verification correction:** the server keepalive ticker is gated by
  `(legacyRefererCompatMarker || obfsPaddingAccepted) && scStreamUpServerSecs.To > 0` — `obfsPaddingAccepted`
  is **one of two** conditions, not the only one.
- **Out-of-band:** this bool is **not negotiated on the wire** — the client and server must have the same
  setting in their configs.
- **Source:** Xray `config.go` `FillStreamRequest`/`FillPacketRequest`; `hub.go` `ServeHTTP`;
  extended `utils.go` of the same + `xpadding.go` `ExtractXPaddingFromRequest`.

### `xPaddingKey`

- **Xray field:** `Config.XPaddingKey` (`xPaddingKey=15`).
- **Purpose:** the **name** for carrying the padding in obfs mode — the cookie name (cookie), the query parameter name
  (query), or the query parameter name inside the header URL (queryInHeader). It is **not used** with
  `xPaddingPlacement=header` (there the value = the whole header). This is an **identifier string, not a crypto key**:
  there is no keyed hash/encryption of the padding anywhere.
- **On-wire:** cookie `Cookie: <key>=<pad>; Path=/`; query `?<key>=<pad>`; queryInHeader — the URL
  `<RawURL>?<key>=<pad>` in a header.
- **Default:** empty in the proto; extended turns empty into `x_padding`. In non-obfs mode the literal `x_padding`
  is hardwired regardless of the field.
- **Subtlety:** in queryInHeader Xray assigns `u.RawQuery = key + "=" + paddingValue` **without**
  URL escaping. It is safe because the padding is only `[A-Za-z0-9]` (base62) or `X`.
- **Source:** Xray `xpadding.go` `ExtractXPaddingFromRequest`/`ApplyXPaddingToHeader`/cookie/query;
  the default — extended `checkV2RayXHTTPBaseOptions`.

### `xPaddingHeader`

- **Xray field:** `Config.XPaddingHeader` (`xPaddingHeader=16`).
- **Purpose:** the **header name** for the padding in obfs + header-based placement.
  - `PlacementHeader`: the whole header value = the padding.
  - `PlacementQueryInHeader`: the value = the full URL with `?<key>=<padding>`.
  - Ignored with cookie/query placement.
- **Default:** empty in the proto; extended → `X-Padding`. The non-obfs server response is also hardwired to `X-Padding`.
- **HTTP/2:** the header name on the wire is lowercased (HPACK) — that is fine, matching is case-insensitive.
- **Source:** Xray `xpadding.go` `ApplyXPaddingToHeader`/`ExtractXPaddingFromRequest`; the default — extended.

### `xPaddingPlacement`

- **Xray field:** `Config.XPaddingPlacement` (`xPaddingPlacement=17`).
- **Purpose:** **where** to physically put the padding in obfs mode: `cookie` | `header` | `query` |
  `queryInHeader`. (The constants `path`/`body`/`auto` exist for other fields, but for padding they are
  **invalid** — the extended validator rejects them.) Only with `xPaddingObfsMode=true`; in non-obfs it is forced to
  queryInHeader(Referer) for requests, header(X-Padding) for the response.
- **On-wire:** cookie `Cookie: <key>=<pad>`; header `<XPaddingHeader>: <pad>`; query `?<key>=<pad>`;
  queryInHeader `<XPaddingHeader>: <reqURL>?<key>=<pad>`. `ApplyXPaddingToResponse` handles only
  header/queryInHeader/cookie (there is no query-on-response).
- **Default:** empty → `queryInHeader` (extended).
- ⚠️ **Verification correction:** there is no `Access-Control-Allow-Credentials` for cookie placement
  (it was a hallucination). The CORS logic in `config.go WriteResponseHeader` concerns other headers.
- **Source:** Xray `xpadding.go` `ApplyXPaddingToRequest`/`…ToResponse`/`Extract…`; constants + validation —
  extended `option/v2ray_transport.go`.

### `xPaddingMethod`

- **Xray field:** `Config.XPaddingMethod` (`xPaddingMethod=18`).
- **Purpose:** the **algorithm** for generating the padding bytes:
  - `repeat-x`: N literal `X` characters (the length == the target number of bytes exactly).
  - `tokenish`: a random base62 string (`[0-9A-Za-z]`) whose **HPACK/QPACK-Huffman-encoded** length is
    iteratively tuned to within ±2 bytes of the target, so that after HTTP/2 header compression the size on
    the wire falls in the range. `tokenish` makes the padding look like a random token, not a row of `X`.
- **On-wire:** repeat-x — `strings.Repeat("X", length)`. tokenish — a base62 token via
  `hpack.HuffmanEncodeLength`; `X`/`Z` are taken as filler (they have 8-bit Huffman codes → they do not compress),
  so that the length is stable.
- **Default:** empty → `repeat-x` (extended).
- **Server:** `IsPaddingValid` with the same method. repeat-x → `len(value) ∈ [from,to]`; tokenish →
  `hpack.HuffmanEncodeLength(value) ∈ [from-2, to+2]`. **Client and server must use the same method** —
  a tokenish value checked as repeat-x will compare the raw length, not the Huffman one.
- **tokenish implementation:** vendoring Xray is not needed — `golang.org/x/net/http2/hpack` is needed (already transitively
  in go.mod). A port of `GenerateTokenishPaddingBase62` (~40 lines): `crypto/rand` base62 of length ≈ `ceil(target/0.8)`,
  then tuning `HuffmanEncodeLength` within ±2, alternating the filler `X`/`Z`, with a limit of 150 iterations.
- **HTTP/1.1:** the raw length = the length on the wire → repeat-x and tokenish are equivalent by length.
- **Source:** Xray `xpadding.go` `GeneratePadding`/`GenerateTokenishPaddingBase62`/`IsPaddingValid`;
  extended `xpadding.go` a byte-for-byte mirror.

---

## 5. Group: server-only (documented, NOT implemented)

All 4 fields are **not read by the client** in either Xray-core or sing-box-extended. The **client does not
inspect the response `Content-Type` at all** (`stream-down` → `wrc.Set(resp.Body)`; `stream-up` →
`io.Copy(io.Discard, resp.Body)`), so it works correctly both with the SSE header and without it, without any
code.

| Parameter | What it does (on the server) | Default | Why the client does not need it |
|----------|--------------------------|---------|--------------------------|
| `serverMaxHeaderBytes`  | `http.Server{MaxHeaderBytes}` — the size limit of incoming request headers | `8192` | A client-only transport has no `http.Server` |
| `noSSEHeader`           | The server does not send `Content-Type: text/event-stream` on the stream-down GET | `false` (SSE is sent) | The client does not read Content-Type — it handles both cases without code |
| `scMaxBufferedPosts`    | The capacity of the server's upload-POST reordering queue (packet-up) | `30` | The client does not know the server's buffer depth |
| `scStreamUpServerSecs`  | The interval (sec, Range) of periodic `X`-padding writes into the stream-up response | `{20,80}` | The client silently discards these bytes (`io.Discard`) |

**Implementation decision:** we do not implement them. In the config — `expose-but-ignore` (we accept the fields so that
server-shaped configs do not fail at parsing), marked as inbound-only. The alternative (simply
document-and-skip with no fields in the struct) is also acceptable; the final choice is recorded in SPEC §6.

- **Source:** Xray `config.go` `GetNormalizedServerMaxHeaderBytes`/`…ScMaxBufferedPosts`/
  `…ScStreamUpServerSecs`; `hub.go` `ListenXH`/`ServeHTTP`/`upsertSession`; extended `server.go` mirror.
  `noSSEHeader` — has no normalizer, read as a raw bool.

### `scMaxConcurrentPosts` — legacy, removed from upstream (accept-but-ignore)

- **Status:** the field does **NOT exist** in current Xray-core and sing-box-extended. Confirmed: `grep` is empty,
  GitHub code search `scMaxConcurrentPosts repo:XTLS/Xray-core` → `total: 0`, there is no
  `GetNormalizedScMaxConcurrentPosts`. It is a knob of an **old** Xray release, removed in the redesign of the
  upload path. It occurs in real `vless://` links (in `extra={...}`) as a legacy artifact of the client
  that generated the link.
- **What it was:** it once limited the number of parallel upload POSTs in packet-up.
- **The current Xray mechanism (instead of it):** **not a semaphore**, but (a) a bounded pipe (backpressure) +
  `scMaxBufferedPosts` (the server reorder window, default 30) and (b) serialization on
  `<-wroteRequest.Wait()` for `DefaultDialerClient` — the next POST is not dispatched until the body of the current one
  has been written to the wire. In effect **1 POST body in flight at a time**. Seq is incremented per packet
  synchronously in the writer goroutine; reordering is server-side by seq (`upload_queue.go`, a heap).
- **Our client:** `packetConn.Write` sends upload POSTs **sequentially** (one `sendPacket` at a time) —
  this already matches current Xray behavior (1 body at a time). True bounded concurrency (N in
  flight) would be an **improvement over upstream**, not compatibility.
- **Decision:** the field `sc_max_concurrent_posts` is accepted in the options (so that legacy configs/links do not
  fail at parsing), but **ignored**. Tier — `legacy/ignore`.
- **Source:** Xray `dialer.go` writer loop (no concurrency cap), `upload_queue.go` (a heap by `Seq`);
  the absence of the symbol is confirmed by code search.

---

## 6. What of this we implement in sing-box-lx (summary)

- **We implement (12 client + 2 tuning bonuses):** session/seq placement+key, uplink-data
  placement/key/chunk/method, the full X-Padding obfs (placement/key/header/method, including `tokenish`),
  plus `sc_max_each_post_bytes` / `sc_min_posts_interval_ms` for packet-up.
- **We do not implement (4 server-only):** `server_max_header_bytes`, `no_sse_header`, `sc_max_buffered_posts`,
  `sc_stream_up_server_secs` — accept-but-ignore in the options.
- **We do not implement (1 legacy):** `sc_max_concurrent_posts` — removed from upstream; our sequential
  upload = current Xray; accept-but-ignore.
- **Dependencies:** only `golang.org/x/net/http2/hpack` for tokenish (already present). No vendoring of Xray.
- **Compatibility:** all defaults preserve the current (working, live-verified) behavior byte for byte.

The details of mapping to Go structs, the upstream touch points and the implementation plan are in [SPEC.md](SPEC.md) §5–§7.
