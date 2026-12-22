# Parsing `vless://…type=xhttp` → sing-box transport (for the link parser)

> 🌐 Русская версия: **[URL_PARSING.ru.md](URL_PARSING.ru.md)**.

A reference for the **Android client** and **launcher** teams: how to turn a VLESS link
with the XHTTP transport into the `outbound.transport` of a sing-box-lx config (build tag `with_xhttp`).
The source of the fields is [PARAM_MAP.md](PARAM_MAP.md) (in the same spec folder).
Transport version: [SPEC 002](SPEC.md) v2 (full client support).

## Contents

- [0. TL;DR](#0-tldr)
- [1. Parser algorithm (step by step)](#1-parser-algorithm-step-by-step)
- [2. Mapping XHTTP parameters → `transport`](#2-mapping-xhttp-parameters--transport)
- [3. TLS / Reality (from the common VLESS parameters)](#3-tls--reality-from-the-common-vless-parameters)
- [4. Pitfalls (must be taken into account)](#4-pitfalls-must-be-taken-into-account)
- [5. Ready examples (from real subscriptions)](#5-ready-examples-from-real-subscriptions)
- [6. Known client limitations (what NOT to map)](#6-known-client-limitations-what-not-to-map)
- [7. Checklist for the integrator](#7-checklist-for-the-integrator)
- [8. Golden reference (a golden fixture for round-trip / mapping tests)](#8-golden-reference-a-golden-fixture-for-round-trip--mapping-tests)

---

## 0. TL;DR

A link of the form:

```
vless://<uuid>@<host>:<port>?type=xhttp&<params...>[&extra=<urlencoded-json>]#<remark>
```

gives an `outbound`:

```jsonc
{
  "type": "vless",
  "server": "<host>",
  "server_port": <port>,
  "uuid": "<uuid>",
  "flow": "",                       // XHTTP is incompatible with xtls-rprx-vision → flow is always empty
  "tls": { ... },                   // from security/sni/fp/pbk/sid/alpn (see §3)
  "transport": {
    "type": "xhttp",
    ...                             // from the xhttp parameters and extra (see §2)
  }
}
```

**Two sources of XHTTP fields in the URL:**
1. Flat query parameters (`path`, `mode`, `host`, …).
2. The **`extra`** parameter — **URL-encoded JSON** with additional fields (`scMaxEachPostBytes`,
   `xPaddingBytes`, `noGRPCHeader`, …). It must be: `urldecode` → `JSON.parse` → merged into the transport.

---

## 1. Parser algorithm (step by step)

1. Cut off the `vless://` scheme, split off `#remark` (the fragment) — it is only the node's label.
2. `userinfo@host:port` → `uuid` / `server` / `server_port`.
3. Parse the query string into a map. **All values are percent-decoded.**
4. If `type` (it may also arrive as `transport`/`net` in other formats) != `xhttp` — this is not our transport, parse it on another branch.
5. If `extra` is present → `JSON.parse(urldecode(extra))` and merge the keys into the same map (extra wins for its own keys).
6. Build `tls` (§3) and `transport` (§2) by the tables below.
7. Fields that are absent from the URL **are not set** — the transport has correct defaults (see the "default" column).

---

## 2. Mapping XHTTP parameters → `transport`

The sing-box JSON keys are **snake_case**. The source in the URL is camelCase (as in Xray/extended).

### 2.1 Basic (arrive as flat query OR in `extra`)

| URL parameter | → transport JSON | Type | Default | Note |
|--------------|------------------|-----|--------|------------|
| `host`       | `host`           | str | SNI/server | HTTP Host header |
| `path`       | `path`           | str | `/`    | path prefix; **pass it whole, with the `?…` tail** (see §4) |
| `mode`       | `mode`           | str | `auto` | `auto`\|`packet-up`\|`stream-up`\|`stream-one` |
| `xPaddingBytes` | `x_padding_bytes` | str | `100-1000` | format `"min-max"` or a single number |
| `noGRPCHeader` | `no_grpc_header` | bool | `false` | |
| (headers)    | `headers`        | obj | —      | arbitrary extra headers (if the client stores them) |

### 2.2 Placement / keys (extended, v2)

| URL parameter | → transport JSON | Type | Default | Allowed |
|--------------|------------------|-----|--------|------------|
| `sessionPlacement`   | `session_placement`   | str | `path` | path\|query\|header\|cookie |
| `sessionKey`         | `session_key`         | str | `X-Session`/`x_session` | |
| `seqPlacement`       | `seq_placement`       | str | `path` | path\|query\|header\|cookie |
| `seqKey`             | `seq_key`             | str | `X-Seq`/`x_seq` | |
| `uplinkDataPlacement`| `uplink_data_placement` | str | `auto` | body\|auto\|header\|cookie |
| `uplinkDataKey`      | `uplink_data_key`     | str | `X-Data`/`x_data` | |
| `uplinkChunkSize`    | `uplink_chunk_size`   | str | (depends on placement) | `"min-max"` |
| `uplinkHTTPMethod`   | `uplink_http_method`  | str | `POST` | upper-case; `GET` only in packet-up (outside it — an automatic fallback to `POST` + a warning, not an error) |

### 2.3 X-Padding obfs (extended, v2)

| URL parameter | → transport JSON | Type | Default | Allowed |
|--------------|------------------|-----|--------|------------|
| `xPaddingObfsMode`   | `x_padding_obfs_mode` | bool | `false` | |
| `xPaddingKey`        | `x_padding_key`       | str  | `x_padding` | |
| `xPaddingHeader`     | `x_padding_header`    | str  | `X-Padding` | |
| `xPaddingPlacement`  | `x_padding_placement` | str  | `queryInHeader` | cookie\|header\|query\|queryInHeader |
| `xPaddingMethod`     | `x_padding_method`    | str  | `repeat-x` | repeat-x\|tokenish |

### 2.4 Packet-up tuning (usually arrive in `extra`)

| URL parameter (extra) | → transport JSON | Type | Default |
|----------------------|------------------|-----|--------|
| `scMaxEachPostBytes`   | `sc_max_each_post_bytes`   | str (`"min-max"`) | `1000000-1000000` |
| `scMinPostsIntervalMs` | `sc_min_posts_interval_ms` | str (`"min-max"`) | `30-30` |

> ⚠️ In `extra` these values often arrive **as a number** (`"scMaxEachPostBytes":"1000000"`,
> `"scMinPostsIntervalMs":30.0`). The sing-box-lx transport expects a **`"min-max"` string** — turn
> a single number `N` into the string `"N-N"` (or simply `"N"` — the parser accepts both). Drop the
> fractional part of `30.0` → `"30"`.

### 2.5 Ignored / server-side

| URL parameter | Action |
|--------------|----------|
| `scMaxConcurrentPosts` | **Accept-but-ignore.** A legacy field of old Xray (current Xray/extended does not have it — there it is 1 POST body at a time). The sing-box-lx client sends upload POSTs sequentially (= current Xray). It can be merged in as `sc_max_concurrent_posts` (accepted but not used) — or omitted (see §6). |
| `serverMaxHeaderBytes`, `noSSEHeader`, `scMaxBufferedPosts`, `scStreamUpServerSecs` | server-only. They can be merged in as `server_max_header_bytes`/`no_sse_header`/`sc_max_buffered_posts`/`sc_stream_up_server_secs` (the client accepts them but ignores them) — or simply omitted. |
| `fragment`, `fm`, `fragment=...` | TLS fragmentation (Xray-specific). **Not part of XHTTP.** Map to your own TLS-fragment feature if you have one; otherwise omit. |
| `flow` | Always empty for XHTTP (vision is incompatible). |

---

## 3. TLS / Reality (from the common VLESS parameters)

| URL parameter | → JSON | Note |
|--------------|--------|------------|
| `security=tls`     | `tls.enabled=true` | |
| `security=reality` | `tls.enabled=true` + `tls.reality.enabled=true` | |
| `security=none` / absent | no `tls` (HTTP/1.1 without TLS, h2c before [SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)) | rare plain-XHTTP nodes |
| `sni`              | `tls.server_name` | |
| `fp`               | `tls.utls.fingerprint` (+ `tls.utls.enabled=true`) | `chrome`/`firefox`/… |
| `alpn`             | `tls.alpn` (split by `,`) | e.g. `h2,http/1.1` → `["h2","http/1.1"]`; sets the HTTP version (§6) |
| `pbk`              | `tls.reality.public_key` | only with reality |
| `sid`              | `tls.reality.short_id` | only with reality |
| `spx`              | (Xray spiderX) — sing-box has no counterpart, omit | |
| `allowInsecure` / `insecure=1` | `tls.insecure=true` | |

---

## 4. Pitfalls (must be taken into account)

1. **`path` with a query tail.** Real nodes give `path=/GaMeOpTiMiZeR?ed=2048` or `path=/?proxyip=…`.
   The part after `?` is the request query: the core splits `path` at the first `?` and sends the tail as the query,
   like Xray ([SPEC 119](../119-XHTTP_PATH_QUERY/SPEC.md)). The parser passes `path` **whole**, without cutting
   off the tail: relays (a Cloudflare Worker and the like) read their own parameters from it, and without them the node does not work.
2. **`extra` is JSON, not a query.** First `urldecode`, then `JSON.parse`. Do not try to parse it as `&k=v`.
3. **Numbers vs strings in `extra`.** `scMaxEachPostBytes`/`scMinPostsIntervalMs` arrive as numbers →
   convert to the string `"min-max"` (see §2.4).
4. **`mode=auto` resolves itself in the transport** (reality→stream-one, otherwise→packet-up). The parser **does not need**
   to replace `auto` with a concrete mode — pass `auto` as is.
5. **`flow` is always empty** for XHTTP. If the link has `flow=xtls-rprx-vision`, it is a node error for XHTTP;
   set `flow=""`.
6. **camelCase → snake_case** — do not pass camelCase keys into the sing-box JSON, it will not understand them.

---

## 5. Ready examples (from real subscriptions)

### Example A — Reality + auto (the minimal target case)

URL:
```
vless://4b5cdcab-289e-4d9a-8ebd-f70a4f49db6a@sup.le3service.ir:443?mode=auto&path=/&security=reality&encryption=none&pbk=cmPAZWGaEWFOPF92El1peuQFoScxyS6XsGADu8nhjVc&host=sup.le3service.ir&fp=chrome&spx=/w22l0muhE4dqe8u&type=xhttp&sni=varzesh3.com&sid=5f14f1185c#France
```

→ sing-box:
```jsonc
{
  "type": "vless",
  "server": "sup.le3service.ir",
  "server_port": 443,
  "uuid": "4b5cdcab-289e-4d9a-8ebd-f70a4f49db6a",
  "flow": "",
  "tls": {
    "enabled": true,
    "server_name": "varzesh3.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": {
      "enabled": true,
      "public_key": "cmPAZWGaEWFOPF92El1peuQFoScxyS6XsGADu8nhjVc",
      "short_id": "5f14f1185c"
    }
  },
  "transport": {
    "type": "xhttp",
    "host": "sup.le3service.ir",
    "path": "/",
    "mode": "auto"
  }
}
```

### Example B — TLS + packet-up with `extra` (tuning fields)

URL (the fragment with `extra`):
```
vless://c59eb5ed-…@199.232.244.214:443?type=xhttp&mode=packet-up&security=tls&sni=manage.fastly.com&host=oh6.global.ssl.fastly.net&path=%2F&alpn=h3&fp=chrome&encryption=none&extra=%7B%22scMaxEachPostBytes%22%3A%221000000%22%2C%22scMaxConcurrentPosts%22%3A100.0%2C%22scMinPostsIntervalMs%22%3A30.0%2C%22xPaddingBytes%22%3A%22100-1000%22%2C%22noGRPCHeader%22%3Afalse%7D#France
```

`extra` after `urldecode` + `JSON.parse`:
```json
{
  "scMaxEachPostBytes": "1000000",
  "scMaxConcurrentPosts": 100.0,
  "scMinPostsIntervalMs": 30.0,
  "xPaddingBytes": "100-1000",
  "noGRPCHeader": false
}
```

→ sing-box transport (the numbers from extra are turned into `"min-max"` strings; `scMaxConcurrentPosts` is dropped):
```jsonc
{
  "type": "xhttp",
  "host": "oh6.global.ssl.fastly.net",
  "path": "/",
  "mode": "packet-up",
  "x_padding_bytes": "100-1000",
  "sc_max_each_post_bytes": "1000000-1000000",
  "sc_min_posts_interval_ms": "30-30",
  "no_grpc_header": false
}
```
(plus `tls.enabled=true`, `tls.server_name="manage.fastly.com"`, `tls.utls.fingerprint="chrome"`, `tls.alpn=["h3"]`)

### Example C — obfs mode (extended, as anti-DPI nodes are configured)

If the node's server is configured for obfs (the fields arrive in the URL flat or in `extra`):
```
...&type=xhttp&mode=packet-up&xPaddingObfsMode=true&xPaddingPlacement=header&xPaddingMethod=tokenish&sessionPlacement=header&seqPlacement=query&uplinkDataPlacement=header...
```
→
```jsonc
{
  "type": "xhttp",
  "mode": "packet-up",
  "x_padding_obfs_mode": true,
  "x_padding_placement": "header",
  "x_padding_method": "tokenish",
  "session_placement": "header",
  "seq_placement": "query",
  "uplink_data_placement": "header"
}
```

---

## 6. Known client limitations (what NOT to map)

- `scMaxConcurrentPosts` — a legacy field (removed from current Xray-core and sing-box-extended; there the upload is serialized to 1 POST body at a time). Our client also sends sequentially = current Xray. The field is accepted (`sc_max_concurrent_posts`) but ignored.
- `downloadSettings` (an asymmetric download transport) — not supported; `mode=auto`+reality+downloadSettings
  gives stream-one with us anyway, not stream-up.
- `spx` (spiderX), the Xray browser dialer — no counterpart.
- **HTTP version (`alpn`).** `alpn` maps to `tls.alpn` as is; the client picks the version by the Xray rule
  ([SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)): `alpn=h3` (a single element) → HTTP/3 over QUIC/UDP,
  works in builds with `with_quic` (all shipped ones); `alpn=http/1.1` → HTTP/1.1; otherwise, and with REALITY →
  HTTP/2. `fp` does not apply to HTTP/3 (a warning, the node loads). There is no longer a need to mark `h3` nodes
  as non-working.
- `fragment` / `fm` (Xray TLS fragmentation) — not part of XHTTP; map to your own TLS-fragment feature (if you have one)
  or omit.

---

## 7. Checklist for the integrator

- [ ] `type=xhttp` is recognized as the XHTTP transport.
- [ ] `extra` is decoded as URL-encoded JSON and merged into the transport.
- [ ] Numeric `sc*` fields from `extra` → the string `"min-max"`.
- [ ] camelCase → snake_case by the tables in §2.
- [ ] `path` with a `?` tail is passed whole (the tail is the request query).
- [ ] `security=reality` → `tls.reality.{public_key,short_id}` from `pbk`/`sid`.
- [ ] `mode=auto` is passed as is (resolved in the core).
- [ ] `flow=""` for XHTTP.
- [ ] `scMaxConcurrentPosts` and the server-only fields are ignored (or accepted but inactive).
- [ ] The result passes `sing-box check -c`.

---

## 8. Golden reference (a golden fixture for round-trip / mapping tests)

A ready fixture: all **14 new fields** at **non-default** values (so that a test catches mixed-up
names/values, not just a missing key). ✅ **Verified with `sing-box check -c` on the current lx binary
(`with_xhttp`).**

A real counterpart in the repository: [lx-test/config/xhttp_obfs_full.json](../../../lx-test/config/xhttp_obfs_full.json)
(the same fixture + the server-only/legacy fields to cover accept-but-ignore).

### 8.1 The reference `transport` block (sing-box JSON)

```jsonc
{
  "type": "xhttp",
  "host": "www.example.com",
  "path": "/xhttp",
  "mode": "packet-up",
  "headers": { "User-Agent": "Mozilla/5.0" },

  "x_padding_bytes": "100-1000",
  "no_grpc_header": true,

  "session_placement": "header",          // != default "path"
  "session_key": "X-Session",
  "seq_placement": "query",               // != default "path"
  "seq_key": "x_seq",

  "uplink_data_placement": "header",      // != default "auto" (requires mode=packet-up)
  "uplink_data_key": "X-Data",
  "uplink_chunk_size": "3000-4000",
  "uplink_http_method": "POST",

  "x_padding_obfs_mode": true,            // != default false
  "x_padding_key": "x_padding",
  "x_padding_header": "X-Padding",
  "x_padding_placement": "header",        // != default "queryInHeader"
  "x_padding_method": "tokenish",         // != default "repeat-x"

  "sc_max_each_post_bytes": "1000000-1000000",
  "sc_min_posts_interval_ms": "30-30"
}
```

(The full outbound with this block: vless + tls/utls + this transport → passes `sing-box check`.)

### 8.2 The equivalent `vless://` link (flat camelCase — what `toUri()` writes)

The same transport in URL form (for the `parseUri` → `toSingbox` round-trip test):

```
vless://b831381d-6324-4d53-ad4f-8cda48b30811@www.example.com:443?type=xhttp&security=tls&sni=www.example.com&fp=chrome&encryption=none&host=www.example.com&path=%2Fxhttp&mode=packet-up&xPaddingBytes=100-1000&noGRPCHeader=true&sessionPlacement=header&sessionKey=X-Session&seqPlacement=query&seqKey=x_seq&uplinkDataPlacement=header&uplinkDataKey=X-Data&uplinkChunkSize=3000-4000&uplinkHTTPMethod=POST&xPaddingObfsMode=true&xPaddingKey=x_padding&xPaddingHeader=X-Padding&xPaddingPlacement=header&xPaddingMethod=tokenish&scMaxEachPostBytes=1000000&scMinPostsIntervalMs=30#golden
```

(`scMaxEachPostBytes`/`scMinPostsIntervalMs` are given here as a single number `1000000`/`30` — the transport
accepts both `"N"` and `"N-N"`; on the output of `toSingbox` normalize to a string.)

### 8.3 Table of defaults (for omitempty in `toUri()` — do NOT write if == default)

| Field (camelCase) | Default | Write to toUri only if |
|------------------|--------|----------------------------|
| `sessionPlacement`   | `path`         | != path |
| `seqPlacement`       | `path`         | != path |
| `uplinkDataPlacement`| `auto`         | != auto |
| `uplinkHTTPMethod`   | `POST`         | != POST |
| `xPaddingObfsMode`   | `false`        | == true |
| `xPaddingPlacement`  | `queryInHeader`| != queryInHeader |
| `xPaddingMethod`     | `repeat-x`     | != repeat-x |
| `xPaddingBytes`      | `100-1000`     | != 100-1000 |
| `*Key` / `*Header`   | depends on placement (`X-Session`/`x_session`, `X-Seq`/`x_seq`, `X-Data`/`x_data`, `x_padding`/`X-Padding`) | set explicitly != the default |
| `scMaxEachPostBytes`   | `1000000`     | != 1000000 |
| `scMinPostsIntervalMs` | `30`          | != 30 |

By writing only the non-default fields to `toUri()`, you keep the invariant `parseUri(toUri(spec)) ≈ spec`
without bloating the URI: on input, an absent field and a field with the default give the same `spec`.
