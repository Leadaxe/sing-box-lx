# SPEC: 002 — XHTTP_CLIENT_TRANSPORT (full)

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) — full client support is implemented and shipped; further transport changes go in separate tasks: [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md), [SPEC 042](../042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md), [SPEC 043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md) |
| Base | upstream v1.14.0-alpha.* (branch `lx-1.14`) |
| Implementation | branch `lx-1.14-xhttp-full` |
| History | v1 (minimal lean-native client, Complete) → see [SPEC_v1.md](SPEC_v1.md) |

Extend the client XHTTP transport (`transport/v2rayxhttp`, build tag `with_xhttp`) to
full client support of the extended Xray XHTTP / sing-box-extended parameters: configurable
session/seq/uplink-data placements, keys, the upload method and a full X-Padding obfs mode
(including `tokenish`/HPACK). Keep the current (live-verified) default behavior byte for byte.

> 📖 [PARAM_MAP.md](PARAM_MAP.md) — the parameter map: what each field does in Xray, whether the client or
> the server reads it, the defaults and the on-wire form. Read it first.

## Contents

- [1. Problem / context](#1-problem--context)
- [2. Goal](#2-goal)
- [3. Audit (basis of the spec)](#3-audit-basis-of-the-spec)
- [4. Requirements](#4-requirements)
- [5. Mapping to Go (implementation points)](#5-mapping-to-go-implementation-points)
- [6. Acceptance criteria](#6-acceptance-criteria)
- [7. Implementation plan (branch `lx-1.14-xhttp-full`)](#7-implementation-plan-branch-lx-114-xhttp-full)
- [8. Out of scope](#8-out-of-scope)
- [9. Bugfix: a trailing slash in the path broke packet-up through a reverse proxy (301)](#9-bugfix-a-trailing-slash-in-the-path-broke-packet-up-through-a-reverse-proxy-301)
- [10. Links](#10-links)

---

## 1. Problem / context

- v1 (see [SPEC_v1.md](SPEC_v1.md)) delivered a working lean-native client with 6 fields (`host`, `path`, `mode`,
  `headers`, `x_padding_bytes`, `no_grpc_header`) and a verified connection to Xray/3x-ui (packet-up/auto).
- The v1 client could not connect to servers configured for the extended Xray modes. Xray and the forks
  (sing-box-extended, NekoBox+) support configurable placements (path/query/header/cookie/body)
  for session id, seq, payload; the X-Padding obfs mode with arbitrary keys/headers and algorithms
  (`repeat-x`/`tokenish`); the upload method; packet-up tuning.
- The goal of the task is to cover the whole client surface, staying client-only and not vendoring Xray internals.

## 2. Goal

A VLESS/VMess/Trojan outbound with `transport.type=xhttp` brings up a working connection to an Xray XHTTP server
in any of the client placement/obfs configurations the server supports, over TLS/Reality.
The defaults are identical to v1 (zero regression). Without `with_xhttp` the `xhttp` type is rejected as before.

## 3. Audit (basis of the spec)

An audit of the sources of XTLS/Xray-core (`transport/internet/splithttp/*`, `main`) and
shtorm-7/sing-box-extended (`transport/v2rayxhttp/*`, `option/v2ray_transport.go`, `extended`),
with adversarial verification of every fact against the source. Full cards are in [PARAM_MAP.md](PARAM_MAP.md).

**Result for the 16 fields from the NekoBox+ list:**

- **12 client** (we implement): `sessionPlacement`(+`sessionKey`), `seqPlacement`(+`seqKey`),
  `uplinkDataPlacement`, `uplinkDataKey`, `uplinkChunkSize`, `uplinkHTTPMethod`, `xPaddingObfsMode`,
  `xPaddingKey`, `xPaddingHeader`, `xPaddingPlacement`, `xPaddingMethod`.
- **4 server-only** (we do not implement, accept-but-ignore): `serverMaxHeaderBytes`, `noSSEHeader`,
  `scMaxBufferedPosts`, `scStreamUpServerSecs`. None is read by the client; the client does not even inspect
  the response `Content-Type`.
- **+2 client tuning fields** outside the list that the client reads in packet-up:
  `scMaxEachPostBytes`, `scMinPostsIntervalMs` — we add them for completeness.

**Compatibility:** the current v1 code = default Xray (obfs off → x_padding in the Referer;
session/seq in the path; payload in the body; method POST). The extension adds alternative modes,
v1 is not rewritten. All new fields have defaults that preserve the current behavior.

**Verification corrections that affect the implementation:**
1. `Access-Control-Allow-Credentials` is not set anywhere (cookie/query placement do not set it).
2. The mode gates (`header`/`cookie` uplink only in packet-up; the `GET` method only in packet-up) live only
   in the extended option layer — we carry them over as our validation. **Exception (lx):** `GET` outside packet-up is not
   an error, but a soft fallback to `POST` + `WARN` (so that one bad subscription node does not bring down the whole config);
   `header`/`cookie` uplink outside packet-up stays a hard error (there is no safe default). See [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).
3. Upper-casing of `uplink_http_method` is only in the extended option layer.
4. The server keepalive padding is gated by `(legacyMarker || obfsAccepted) && scStreamUpServerSecs.To>0` —
   it does not concern us (the client), but it is noted in the map.

## 4. Requirements

### 4.1 Options (`option/v2ray_xhttp.go` — new code, zero upstream touch)

Extend `V2RayXHTTPOptions`, keeping the 6 existing fields. Add (JSON snake_case, as in
sing-box-extended; all `omitempty`):

**Placement / keys (core):**
- `session_placement` (string: `path`|`query`|`header`|`cookie`; default `path`)
- `session_key` (string; default `X-Session`/`x_session` by placement)
- `seq_placement` (string: `path`|`query`|`header`|`cookie`; default `path`)
- `seq_key` (string; default `X-Seq`/`x_seq` by placement)

**Uplink data (obfs/tuning):**
- `uplink_data_placement` (string: `body`|`auto`|`header`|`cookie`; default `auto`≈body)
- `uplink_data_key` (string; default `X-Data`/`x_data` by placement)
- `uplink_chunk_size` (`*badoption.Range[int]`; default depends on placement)
- `uplink_http_method` (string; default `POST`; upper-case)

**X-Padding obfs:**
- `x_padding_obfs_mode` (bool; default false)
- `x_padding_key` (string; default `x_padding`)
- `x_padding_header` (string; default `X-Padding`)
- `x_padding_placement` (string: `cookie`|`header`|`query`|`queryInHeader`; default `queryInHeader`)
- `x_padding_method` (string: `repeat-x`|`tokenish`; default `repeat-x`)

**Packet-up tuning (bonus):**
- `sc_max_each_post_bytes` (`*badoption.Range[int]`; default `[1000000,1000000]`)
- `sc_min_posts_interval_ms` (`*badoption.Range[int]`; default `[30,30]`)

**Server-only (accept-but-ignore — present in the struct, marked `// server-only, ignored by client`):**
- `server_max_header_bytes` (int), `no_sse_header` (bool), `sc_max_buffered_posts` (int64),
  `sc_stream_up_server_secs` (`*badoption.Range[int]`)

Normalization and validation (mode gates, defaults by placement, upper-casing of the method, rejection of unknown
values with clear errors) — we replicate the semantics of extended `checkV2RayXHTTPBaseOptions` +
`GetNormalized*`.

### 4.2 Transport (`transport/v2rayxhttp/*` — new code)

- **placement engine:** a single function `applyMeta(req, sessionID, seqStr)` that lays out the session id and seq
  by the configured placement/key (path/query/header/cookie). The path keeps the order "session first, seq
  second". It replaces the current rigid path logic in `requestURL`.
- **path normalization (trailing slash):** `NewClient` stores `path` as in the config, guaranteeing only
  the leading `/`; the trailing slash is significant and preserved on the wire for all modes except stream-one.
  The only place where the slash is cut is the bare-path branch of `applyMeta` (empty `sessionID`, stream-one):
  the Xray server routes the bidirectional stream-one branch by the exact bare path, so the path
  is trimmed there (`trimBarePathSlash`, the root `/` is not collapsed to empty). See §9 (root cause of the 301).
- **uplink-data:** for packet-up — `body`/`auto` (the body, as now) or header/cookie chunked
  (`base64.RawURLEncoding`, chunks `<key>-<i>`/`<key>_<i>`, size by `uplink_chunk_size`).
- **uplink method:** upload requests use `uplink_http_method` (download is always GET).
- **X-Padding engine (`xpadding.go`, a new file):**
  - non-obfs (default): as now — `x_padding=<pad>` in the query inside the `Referer`.
  - obfs: `applyXPadding(req)` by `x_padding_placement` (cookie/header/query/queryInHeader) with the names
    `x_padding_key`/`x_padding_header`.
  - generator: `repeat-x` (`strings.Repeat`) and `tokenish` (a port of `GenerateTokenishPaddingBase62` on
    `crypto/rand` + `golang.org/x/net/http2/hpack.HuffmanEncodeLength`, ±2 tuning, filler `X`/`Z`, ≤150 iterations).
- **packet-up tuning:** split the upload by `sc_max_each_post_bytes`, throttle by `sc_min_posts_interval_ms`.
- The `NewClient` constructor accepts the extended options, normalizes, validates, and caches the parsed
  placement/method.

### 4.3 Upstream touch zone

Unchanged against v1: exactly `option/v2ray_transport.go` (already passes the whole `XHTTPOptions` through),
`constant/v2ray.go`, `transport/v2ray/transport.go` (a marked block in front of the upstream `switch` that looks the type up in `registry.go`; the `switch` itself is untouched). All new fields and logic are in new files
(`option/v2ray_xhttp.go`, `transport/v2rayxhttp/*`).

### 4.4 TLS/Reality

Unchanged — `tlsConfig` is passed through as before; XHTTP+Reality works. (XHTTP+XTLS-Vision
are incompatible — a protocol limitation.)

## 5. Mapping to Go (implementation points)

| Layer | File | Change |
|------|------|-----------|
| Options | `option/v2ray_xhttp.go` | +20 fields in `V2RayXHTTPOptions`; a new normalization/validation file (can be `option/v2ray_xhttp_normalize.go`) |
| Placement | `transport/v2rayxhttp/meta.go` (new) | `applyMeta` + key/default resolvers |
| Padding | `transport/v2rayxhttp/xpadding.go` (new) | the obfs engine + `repeat-x`/`tokenish` |
| Client | `transport/v2rayxhttp/client.go` | accepting the options, branching newRequest into obfs/non-obfs |
| Conn | `transport/v2rayxhttp/conn.go` | uplink-data placement, packet-up tuning |
| Tests | `transport/v2rayxhttp/*_test.go` | unit tests for every placement/method/generator |

## 6. Acceptance criteria

- `sing-box check -c` accepts VLESS + `transport.type=xhttp` with all the new fields (valid configs
  for each placement/obfs mode in `lx-test/config/`).
- **Zero default regression:** a config without the new fields gives the byte-for-byte same on-wire request as v1
  (a test comparing against a golden sample of Referer/path/body).
- Unit tests are green for each of:
  - session/seq placement (path/query/header/cookie) — correct URLs/headers/cookies;
  - uplink-data (body/header/cookie) — correct assembly of base64 chunks;
  - X-Padding obfs (4 placements × 2 methods) — correct placement and length;
  - `tokenish` — HPACK-Huffman length in [from-2, to+2];
  - validation — rejection of invalid values and mode gates with the right errors.
- A `-tags with_xhttp` build — ok; a build without the tag — `xhttp` is rejected.
- `go test ./transport/v2rayxhttp/`, `go vet` (lx tags), `gofmt -l` — green.
- Rebase check: the upstream touch zone has not widened against v1.
- **Live (if a server is available):** a connection to an Xray server in at least one non-default mode (for example
  `x_padding_obfs_mode=true` + `x_padding_placement=header`) — otherwise it is marked as an open TODO, as in v1.

## 7. Implementation plan (branch `lx-1.14-xhttp-full`)

1. Extend `option/v2ray_xhttp.go` (+ normalization/validation). `gofmt`, compilation.
2. `transport/v2rayxhttp/meta.go` — the placement engine + resolvers. Unit tests.
3. `transport/v2rayxhttp/xpadding.go` — obfs + repeat-x/tokenish. Unit tests (including the HPACK length).
4. Wire into `client.go`/`conn.go`: the obfs/non-obfs branching, uplink-data placement, method, tuning.
5. Configs `lx-test/config/xhttp_*.json` for the new modes; `sing-box check`.
6. The zero default regression test.
7. `go test` + `go vet` + `gofmt` + a build with/without the tag. `make -f Makefile.lx lx-build`.
8. IMPLEMENTATION_REPORT, TASKS, folder status.

## 8. Out of scope

- **XHTTP server/inbound** (a separate task) — server-only fields are only accept-but-ignore.
- **xmux** (connection multiplexing) — a separate optimization, not part of the parameters.
- Mapping `vless://…type=xhttp` in the launcher (its own repository).

## 9. Bugfix: a trailing slash in the path broke packet-up through a reverse proxy (301)

**Symptom (a complaint, 2026-07):** VLESS + XHTTP through a CDN/nginx, `mode: packet-up`,
`session_placement: header`, `path: "/upload/"` — the connection failed immediately with
`v2ray-xhttp: unexpected download status: 301 Moved Permanently`. The same config in
v2rayNG (the Xray core) worked. On the server nginx had `location /upload/ { proxy_pass … 3x-ui }`.

**Root cause.** `NewClient` unconditionally cut the trailing slash off the path
(`path = strings.TrimRight(path, "/")` in `client.go`) for all modes at once.
That solved a narrow stream-one problem (a bare path without a slash is the Xray contract), but
also removed the slash where the proxy needs it for routing. The bug showed up
when two conditions met:

1. `session_placement` ≠ `path` (header/query/cookie) — the session id is not appended
   as a path segment, so the base path goes on the wire as is.
2. The path is set with a slash (`/upload/`), but `TrimRight` turned it into `/upload`.

Result: the download GET went out as `GET /upload` (no slash). nginx with `location /upload/`
answers `301 → /upload/`. The download channel goes through a bare `http2.Transport.RoundTrip`,
which does not follow redirects (redirect following lives in `net/http.Client`, which is not here)
→ the 301 reaches `conn.go` as `StatusCode != 200` → a dial error.
With `session_placement: path` the bug is invisible: the path becomes `/upload/<sessionId>`
(a sub-path, `appendPathSegment` normalizes the slashes itself) and is not redirected under `location /upload/` —
so the default Xray/3x-ui configs are not affected.

**Fix.** Remove the global `TrimRight` from `NewClient` — the path is stored as in the config
(only the leading `/` is guaranteed). The slash cutting is moved locally into the bare-path
branch of `applyMeta` (`sessionID == ""`, stream-one only) through `trimBarePathSlash`,
which does not collapse the root `/` into an empty string. The result by mode:

- packet-up / stream-up + `session_placement: header|query|cookie` → the path `/upload/`
  is preserved → nginx proxies without a 301 (the complaint case is fixed without a workaround);
- any mode + `session_placement: path` → `appendPathSegment("/upload/", sid)` =
  `/upload/sid` (as before, `appendPathSegment` tolerates both slash variants);
- stream-one (empty sessionId) → the path is trimmed to `/upload` → the Xray bare-path
  contract is kept, no regression in [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md).

**Tests.** `TestTrailingSlashPreservedOffPath` (`url_test.go`) fixes: session-in-header
+ `/upload/` keeps the slash on download and upload, while stream-one trims to the bare path;
the old `TestRequestURLPaths` (stream-one bare path) stays green. `sing-box check`
accepts the config from the complaint.

The change was verified by unit tests (`req.URL.Path`, what goes into `RoundTrip`) and `check`.
A live run on an nginx proxy node in front of 3x-ui was not done: there is no such stand. It is an open TODO,
as in v1 and [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md): run it when a node is available.

## 10. Links

- [PARAM_MAP.md](PARAM_MAP.md) — the detailed map of all parameters (the main reference).
- [SPEC_v1.md](SPEC_v1.md) — the original minimal spec (history).
- Xray-core splithttp: https://github.com/XTLS/Xray-core/tree/main/transport/internet/splithttp
- sing-box-extended (branch `extended`): https://github.com/shtorm-7/sing-box-extended
- [V2Ray Transport — sing-box](https://sing-box.sagernet.org/configuration/shared/v2ray-transport/)
