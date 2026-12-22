# FEATURE 002 — XHTTP — the client XHTTP transport

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | `with_xhttp` |
| State | ✅ live-validated against Xray; `stream-one`/`auto`+REALITY device-verified (`v1.14.0-lx.17`). ⚠️ `packet-up`/`stream-up` behind a reverse proxy used to hang on the dial — fixed by task [061](../../TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) — in the field since `v1.14.0-lx.30` with no complaints. The `packet-up` uplink has worked as a pipeline since 2026-10-29 ([141](../../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md), issue #58) — checked 2026-10-30 against a live Xray 26.3.27 (`mode: auto`, REALITY) from a router on lx.25: an A/B on the same server from macOS — lx.24 0.55 MB/s, lx.25 3.7–4.6 MB/s (×7–8), within 20 % of `stream-one`; not yet on a device (AAR). From the audit [142](../../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md), §1 (a live Xray in `stream-one` answers 400 to `packet-up`, the stream is closed in under 0.5 s) and §4 are confirmed in the field |

## Purpose

The XHTTP transport (in Xray — "splithttp"/"xhttp") for VLESS, VMess and Trojan: the tunnel
is carried inside ordinary HTTP requests, so that on the wire it looks
like web traffic and not like a proxy protocol.

The target pair is **an Xray server, our client**. The contract is set by Xray: a mismatch
even in a small thing (an extra path segment, a wrong header) breaks the connection silently —
the request goes through, the data does not flow.

## Controlled parameters

All of them are inside the `xhttp` transport block.

### Basic

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `mode` | `auto` · `packet-up` · `stream-up` · `stream-one` | `auto` | How the uplink and downlink are separated |
| `host` | string | `Host` from `headers`, else TLS SNI or the server address | The value of the Host header |
| `path` | string | empty | The request path prefix; may carry `?query` — it goes into the request query as is |
| `headers` | map | empty | Extra headers on every request; names are case-insensitive. Without `User-Agent` (or with `User-Agent: chrome`) the Chrome fetch() set is substituted, as in Xray — UA, client hints, `Sec-Fetch-*`, `Priority`, `Cache-Control`/`Pragma`, `Accept`; headers set by the user are not overwritten; `User-Agent: golang` keeps the net/http default; any other UA is used as set ([142](../../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md)) |

**Modes:**

| Mode | Uplink | Downlink |
|-------|--------|----------|
| `packet-up` | Sequential POST packets | A separate GET stream |
| `stream-up` | One streaming POST | A separate GET stream |
| `stream-one` | One bidirectional connection (request body up, response body down) | |
| `auto` | With REALITY → `stream-one`, otherwise → `packet-up` (there is no REALITY on HTTP/1.1 and HTTP/3 — always `packet-up`) | |

All modes work on all HTTP versions.

### HTTP version

There is no separate key: the version is derived from the TLS block of the outer protocol
by the Xray rule (`decideHTTPVersion`).

| TLS | REALITY | `tls.alpn` | Version | How the traffic goes |
|-----|---------|-----------|--------|-----------------|
| no | — | — | HTTP/1.1 (h2c before) | TCP |
| yes | yes | any | HTTP/2 | TCP + REALITY |
| yes | no | empty | HTTP/2 | TCP + TLS, ALPN `h2` |
| yes | no | two or more elements | HTTP/2 | TCP + TLS, ALPN as in the config |
| yes | no | `["http/1.1"]` | HTTP/1.1 | TCP + TLS |
| yes | no | `["h3"]` | HTTP/3 | UDP + QUIC |
| yes | no | any other single element | HTTP/2 | TCP + TLS, ALPN as in the config |

The element is compared exactly. On HTTP/1.1 long requests (the download GET,
the streaming POST) each go over their own connection with `Connection: close`,
and the `packet-up` upload POSTs reuse connections.

### Placement of identifiers

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `session_placement` | `path` · `query` · `header` · `cookie` | `path` | Where the session identifier is carried |
| `session_key` | string | `X-Session` / `x_session` | The parameter name when placed outside the path |
| `session_table` | string | none — the identifier is a UUID | The alphabet of a random session identifier: a name (`hex`, `HEX`, `number`, `alphabet`, `Alphabet`, `ALPHABET`, `base36`, `BASE36`, `Base62`) or a string of ASCII characters. Set only together with `session_length` |
| `session_length` | `"min-max"` | none | The length of that identifier in characters, above 0. A table and a length that give fewer than 2³¹ identifiers are a load error |
| `seq_placement` | `path` · `query` · `header` · `cookie` | `path` | Where the packet number is carried (`packet-up` only) |
| `seq_key` | string | `X-Seq` / `x_seq` | The parameter name when placed outside the path |

### Uplink data

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `uplink_data_placement` | `body` · `auto` · `header` · `cookie` | `auto` | Where the payload is carried (non-`body` — `packet-up` only) |
| `uplink_data_key` | string | `X-Data` / `x_data` | The base name when carried in a header/cookie |
| `uplink_chunk_size` | `"min-max"` | depends on the placement | The size of a payload chunk in base64 characters |
| `uplink_http_method` | string | `POST` | The method of uplink requests (`GET` — `packet-up` only) |
| `no_grpc_header` | flag | off | Do not mark streaming requests as gRPC (see the rule below) |

### Padding

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `x_padding_bytes` | `"min-max"` | `100-1000` | The padding length |
| `x_padding_obfs_mode` | flag | off | Off — padding in Referer (as in old Xray); on — the configurable placement below |
| `x_padding_placement` | `cookie` · `header` · `query` · `queryInHeader` | `queryInHeader` | Where the padding is placed in obfs mode |
| `x_padding_key` | string | `x_padding` | The parameter/cookie name |
| `x_padding_header` | string | `X-Padding` | The header name |
| `x_padding_method` | `repeat-x` · `tokenish` | `repeat-x` | How the padding bytes are generated |

### Uplink pace (`packet-up`)

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `sc_max_each_post_bytes` | `"min-max"` | `1000000-1000000` | The size of the write-coalescing buffer and the upper bound of one POST (drawn once per stream) |
| `sc_min_posts_interval_ms` | `"min-max"` | `30-30` | The minimum pause between POSTs (anti-burst); writes made during the pause are coalesced into the next POST |

The `packet-up` uplink is a pipeline ([141](../../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)):
writes accumulate in a buffer, the send loop takes the whole buffer and moves on to
the next POST as soon as the body of the previous one is written to the wire
(`httptrace.WroteRequest`), without waiting for the response; responses are collected in the background,
no more than 16 unfinished per stream. On HTTP/1.1 — one POST at a time
(net/http cannot do pipelining), coalescing applies. A failure of any POST
(an error, non-200, a timeout) kills the stream: `Write` and `Read` return the cause.

### Connection reuse (`xmux`)

The `xmux` section inside the transport block. It acts even when absent: a missing
or fully empty section gets the Xray-core defaults (`18e2839`,
XTLS/Xray-core#6376); a section with at least one field is taken as is, and unset
fields have no limit.

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `max_concurrency` | range | no limit | How many streams share one connection. Mutually exclusive with `max_connections` |
| `max_connections` | range | `3-3` | How many connections the pool holds; while the pool is smaller, a new connection is always opened. Mutually exclusive with `max_concurrency` |
| `c_max_reuse_times` | range | no limit | How many times a connection is handed out for a new stream before leaving the pool |
| `h_max_request_times` | range | `600-900` | How many **requests** pass through a connection before it leaves the pool |
| `h_max_reusable_secs` | range | `1800-3000` | How many seconds a connection stays usable |
| `h_keep_alive_period` | integer (seconds) | the transport default | The period of keep-alive pings; negative — turn off. HTTP/2 — h2 pings (default 45 s, as in Xray), HTTP/3 — QUIC keep-alive (default 10 s), has no effect on HTTP/1.1 |

**Range fields** are written as the string `"min-max"` (`"3000-4000"`) or
as a single number (`"4000"` = `"4000-4000"`); an empty value means the default. In the
`xmux` section the two-element array form is also accepted — this is how configs written for other clients
spell them. **Every range is drawn once**, not on every request: the pool bounds — when it is created,
the reuse limits — when each connection is created.

### Accepted but ignored

For symmetry with Xray configs and links, these are accepted and do not affect
behavior: `sc_max_concurrent_posts`, and also the server-side
`server_max_header_bytes`, `no_sse_header`, `sc_max_buffered_posts`,
`sc_stream_up_server_secs`. A config with them is not rejected.

### Build

| Knob | Value |
|-------|----------|
| `with_xhttp` | Without the tag the `xhttp` transport is rejected at load with an explicit error |
| `with_quic` | Needed for HTTP/3. Without it a config for which the rule gives HTTP/3 (`tls.alpn: ["h3"]`) is rejected at load. The shipped builds contain the tag |

## Inputs

- **The transport config** (above) plus the parameters of the outer protocol
  (VLESS, VMess, Trojan; TLS/REALITY).
- **The data stream** from the proxy protocol that has to be carried.

## Outputs

- **HTTP requests to the server** — with the path, headers, cookies and padding
  per the config.
- **A restored bidirectional stream** back into the proxy protocol.

## Data flow

**`packet-up` (uplink and downlink separately):**

```
uplink      → coalescing buffer (sc_max_each_post_bytes)
            → pause between sends (sc_min_posts_interval_ms)
            → POST: path + session id + packet number + padding
              (the next one — as soon as the body is sent; ≤ 16 responses pending)
                                    │
downlink    ← separate GET stream ──┘
```

**`stream-one` (one connection):** the request is opened once, the request body
carries the uplink, the response body — the downlink.

## Rules and guarantees

- **In `stream-one` the request path does not contain a session identifier.**
  The server routes this mode only when it is absent; an extra segment
  means the downlink arrives over the wrong protocol and the connection falls apart
  without a clear diagnosis.
- **The trailing slash of the path is kept in this case.** The server brings its path
  to the form with a slash (when the session or packet number is placed in the path — this is
  the default) and serves only requests with such a path start. A missing
  slash gives "not found" and a hang until timeout, not an error. What must be empty
  in `stream-one` is the session identifier, not the slash.
- **The query from `path` is sent as the request query** — the Xray contract.
  `path` is split at the first `?`: the left part is the path (the leading
  and trailing slash, the session and packet-number segments are applied to it), the right is
  the query, as is. Placements in the query (session, packet number, padding)
  add their parameters to it and do not replace it; the query is then
  rebuilt with standard encoding, as in Xray. Relays such as a Cloudflare Worker read their
  parameters (`proxyip` and so on) from the query; a `?` encoded into the path they do not see.
- **`auto` with REALITY picks `stream-one`** — this is what Xray does,
  and the opposite choice does not work with a REALITY server.
- **Requests that carry a body are marked as a gRPC stream** — parity with Xray.
  This concerns `stream-one` and `stream-up`; turned off by `no_grpc_header`.
  The working hypothesis "without the mark a reverse proxy buffers the downlink"
  was not confirmed by a live run (the root of the hang turned out to be the path slash);
  the mark is kept as conformance to the reference, not as a cure.
- **The response of the `stream-up` upload request decides the fate of the uplink**, as the response of the
  GET does for the downlink: a non-200 or the end of the response breaks the upload pipe, and `Write`
  returns the cause instead of waiting for the deadline. The Xray server keeps this response
  open for the whole life of the session ([142](../../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md) §1).
- **The slash at the end of the base path follows the Xray rule `GetNormalizedPath`:**
  it is added when session or seq are placed in the path (the server checks the prefix
  `<path>/`), otherwise the path goes as in the config — slash included (a reverse proxy
  with `location /upload/` answers 301 to a bare `/upload`). The path itself is literal:
  `%` in it is not an escape ([142](../../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md) §2, §6).
- **Carrying the payload in a header or cookie is allowed only in `packet-up`** —
  outside it the config is rejected with an error.
- **The `GET` method outside `packet-up` is not rejected but replaced with `POST`
  with a warning.** In the other modes the payload goes in the request body,
  which `GET` does not have; one broken subscription node must not bring down the whole
  config, so it is repaired and does not block loading.
- **Unknown and server-side keys do not break loading** — they are accepted
  and ignored.
- **The connection is handed to the caller not after the server's response, but at once.**
  In modes with a separate downlink the server holds the downstream
  until the first uplink packet; waiting for a response inside connection setup
  closes the circle — both sides wait for each other.
- **The reuse limit is counted in requests, not in streams.**
  In `packet-up` one stream produces many uplink requests, so counting
  by streams would understate connection wear several times over.
- **REALITY always goes over HTTP/2.** A `tls.alpn` without `h2` in the list is replaced
  with `["h2"]` with a warning: otherwise a node with `alpn: ["h3"]` will not
  come up over TCP. In Xray the ALPN from the config does not reach REALITY at all.
- **Without TLS — HTTP/1.1, as in Xray (h2c before).** The Xray server accepts
  both forms, so direct nodes without TLS keep working; nodes behind a
  reverse proxy or CDN on a plaintext port that accepts only
  HTTP/1.1 start working. There is no multiplexing: every downlink stream
  and every streaming request goes over a separate TCP connection.
- **The uTLS fingerprint is not applied on HTTP/3** — parity with Xray. The config
  does not fail, a warning is written at load; the QUIC handshake goes
  with the Chrome profile. With `disable_sni` the Chrome profile is turned off for the node
  (with a warning): certificate verification matters more than the look of the handshake.
- **HTTP/3 goes over UDP through the same `detour`.** If the detour cannot do UDP,
  the dial answers `HTTP/3 needs UDP to the server`; if UDP is cut on the way,
  the dial ends by the QUIC handshake timeout and does not hang.
- **A connection that hit the limit leaves the pool but is not torn down while
  streams live on it** — closing is deferred until the last of them ends.

## Boundaries

- **Client only.** The fork does not implement the server side.
- **Padding outside obfs mode is minimal on purpose** — compatibility with the
  old Xray behavior is kept.
- **Not supported:** Xray's `downloadSettings` (download to another address
  or version), `finalmask.quicParams` (the QUIC parameters are set as in Xray
  by default, congestion control is Cubic, in Xray BBR), ECH on HTTP/3
  (the node loads, the dial answers with an error), raw pipelined upload POSTs
  on HTTP/1.1 without reading the responses (on HTTP/1.1 the `packet-up` POSTs go one at a time,
  the gain of the pipeline [141](../../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) there is only write coalescing).
- **The service padding inserted by the server in `stream-up` is not stripped** —
  if the target server sends it, the behavior has to be checked separately.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [002 — XHTTP_CLIENT_TRANSPORT](../../TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md) | The whole transport: modes, placements, padding, pace | C |
| [011 — XHTTP_STREAM_ONE_DOWNLINK](../../TASKS/011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) | Routing of `stream-one` and the mode choice with REALITY | C |
| [042 — XHTTP_STREAM_GRPC_CONTENT_TYPE](../../TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md) | The content type on streaming requests | C |
| [043 — XHTTP_STREAM_ONE_PATH_PREFIX](../../TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md) | The trailing slash of the path in `stream-one` | C |
| [050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) | Deadlines of streaming conns and dial cancellation by ctx (tracked in [HOTFIXES](../004-HOTFIXES/FEATURE.md)) | D |
| [059 — XHTTP_XMUX](../../TASKS/059-XHTTP_XMUX/SPEC.md) | Reuse of HTTP connections (`xmux`): pool, rotation, compatibility with Xray | D |
| [061 — XHTTP_DIAL_DOWNLOAD_DEADLOCK](../../TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) | The dial does not wait for the download response: a `packet-up`/`stream-up` deadlock behind a reverse proxy | D |
| [077 — XHTTP_DIAL_CTX_CONTRACT](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) | The `stream-one`/`stream-up` dial returns a conn only with the request body accepted; after return the dial context does not affect the conn (the DNS pool through an XHTTP detour; guard 050 removed) | D |
| [076 — XHTTP_XMUX_BREAKER](../../TASKS/076-XHTTP_XMUX_BREAKER/SPEC.md) | A fuse for the `xmux` pool against a reconnect storm (issue #14): a per-connection breaker (3 failures in a row → eviction) + a backoff of opening a new transport of up to 3 s | D |
| [082 — H2_STREAM_ERROR_TYPE_LEAK](../../TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) | A leak of the `http2.StreamError` type from the conns of XHTTP / v2rayhttp / gRPC-lite — the root of the CPU storm in issue #14 (an x/net `readLoop` spin at the conn's consumer); the error is hidden by `common/badh2.HideStreamError` | D |
| [094 — XHTTP_LOCAL_CLOSE_NOT_FAILURE](../../TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) | Our own `Close()` is not counted as a failure: `context.Canceled` is neutral for the xmux breaker (eviction of `failing` and the backoff from the `interrupt_exist_connections` storm), a body closed by us gives the relay `net.ErrClosed`/`os.ErrDeadlineExceeded` instead of `http2: response body closed` at ERROR (LxBox #148; live A/B 2026-09-24: 13/13/15 ERROR → 0/0/0). What to watch: `v2rayhttp`/`v2raygrpclite` read bodies by the same paths, the same symptom in the log is possible there too | D |
| [104 — XHTTP_HTTP_VERSION_PARITY](../../TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) | The HTTP version is chosen by the Xray rules (`decideHTTPVersion`): `tls.alpn` `["h3"]` → HTTP/3 over QUIC (issue #25), `["http/1.1"]` and no TLS → HTTP/1.1 (h2c before), REALITY → HTTP/2; the uTLS fingerprint is not applied on HTTP/3 | D |
| [119 — XHTTP_PATH_QUERY](../../TASKS/119-XHTTP_PATH_QUERY/SPEC.md) | `?query` in `path` goes into the request query and is not encoded into the path — parity with Xray; a Cloudflare relay did not receive `proxyip` (issue #36) | D |
| [141 — XHTTP_PACKET_UP_PIPELINE](../../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) | The `packet-up` uplink pipeline: write coalescing in the `sc_max_each_post_bytes` buffer, the next POST after the previous body is written, responses in the background (≤ 16 pending), a POST failure kills the stream — parity with Xray; before, one stream uploaded one write per RTT (issue #58) | D |
| [142 — XHTTP_CLIENT_AUDIT](../../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md) | An audit against Xray `1b1647cd`: a refusal/end of the `stream-up` upload POST breaks the pipe; the base-path slash by `GetNormalizedPath` for all modes; h2 `IdleConnTimeout` 300 s and pings 45 s by default; Chrome fetch() headers without UA, no `Content-Type` on POST; a literal `path` | D |

The mapping of Xray parameters is `PARAM_MAP.md` in task 002;
link parsing is `URL_PARSING.md` there too.

## Documentation

A primer on the mechanics and the implementation in the fork — `docs-lx/xray-protocols-explained.md` / `.ru.md`: §4 XHTTP (modes, HTTP version, xmux, pitfalls, an Xray ↔ sing-box-lx example, the upstream's position).

## Maintenance notes

- **The contract is set by Xray.** Behavior is checked against its sources
  and tracker, not derived from general considerations.
- **Synthetic tests do not replace a live run.** Twice in a row a green synthetic suite
  hid a `stream-one` that did not work in the field — the live run of 2026-08-01
  exposed two defects at once (the content type and the path slash) and closed this debt;
  the rule stays: accept new mechanics only after the wire.
- **A stand made of a bare server does not reproduce everything.** Part of the contract
  is addressed not to the server but to the reverse proxy in front of it: the server
  accepts such requests the same way, and the proxy does not. Check on a setup
  with a front, otherwise this class of defect is not visible.
- **The mode choice with REALITY is a fragile spot**, closed by a guard test:
  an error here is not diagnosed, it shows up as a non-working downlink.
