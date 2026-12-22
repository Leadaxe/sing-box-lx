# SPEC: 119 — XHTTP_PATH_QUERY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — the client XHTTP diverges from the Xray contract on `path` |
| Status | D (done), field-verified — the reporter of #36 confirmed on 2026-10-09 that the path form without `?` on lx.12 gives `cdn-cgi/trace ip=<proxyip>` and removes the 502; the fix itself (`?query` verbatim) was released in `v1.14.3-lx.14` ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_xhttp` |
| Request | [Leadaxe/sing-box-lx#36](https://github.com/Leadaxe/sing-box-lx/issues/36) |
| Related | [043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md) (the trailing slash of the `stream-one` path), [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) (`URL_PARSING.md` — the rule for link parsers) |

The `path` of the XHTTP transport may carry a query: everything after the first `?` goes on the wire as the request query, not as part of the path. This is what Xray does, and this is how relays that read their parameters from the query understand the config.

Scope: client only.

---

## 1. How it works

The configured `path` is split at the first `?`:

| Part | What happens to it |
|-------|----------------------|
| before `?` | The request path. Normalized as follows: a leading `/` is guaranteed; when the session or seq is placed in the path, `stream-one` gets a trailing `/` ([043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md)), the other modes append `/<sessionId>` and `/<seq>` |
| after `?` | The request query, byte for byte as in the config |

The placements `session_placement: query`, `seq_placement: query` and the padding `x_padding_placement: query` (obfs mode) add their parameters to the configured query and do not replace it. When such a placement fires, the query is rebuilt with standard encoding — parameters are sorted by key, values are re-encoded. Xray does the same (`q.Set` + `q.Encode()`).

Padding in the header (`Referer` by default, `queryInHeader` in obfs mode) carries only the path and `x_padding`, without the configured query — as in Xray.

The rule applies in all modes (`stream-one`, `stream-up`, `packet-up`) and on all HTTP versions: all requests of the transport are built from one base URL.

### 1.1 Example

`path: "/?proxyip=149.56.109.62"`, `mode: stream-one` → on the wire `POST /?proxyip=149.56.109.62`.

`path: "/base?x=1"`, `mode: packet-up`, default placements → upload `POST /base/<sessionId>/<seq>?x=1`, download `GET /base/<sessionId>?x=1`.

## 2. The problem (issue #36)

A node behind a Cloudflare Worker relay (`cmliu/edgetunnel`) with `path: "/?proxyip=…"`: sites hosted at Cloudflare answered through it with a 502 after 20–60 s; the same node worked in Shadowrocket and sing-box-extended.

The client put the whole `path` into the request path, and `?` was encoded: `/%3Fproxyip=149.56.109.62/` went on the wire. The relay reads `proxyip` from the query, got an empty value and could not reach destinations on Cloudflare (a Worker does not open sockets to Cloudflare's own IPs without a proxy IP).

## 3. The Xray contract

`transport/internet/splithttp/config.go` and `dialer.go`:

- `GetNormalizedPath()` — the part before the first `?`; a leading `/` is guaranteed; a trailing `/` is appended if the session or seq is placed in the path.
- `GetNormalizedQuery()` — the part after the first `?`; the dialer sets it in `requestURL.RawQuery`.
- Query placements (`ApplyMetaToRequest`, `ApplyPaddingToQuery`) — `q := URL.Query(); q.Set(…); URL.RawQuery = q.Encode()`.

sing-box-extended does the same (`requestURL.Path = GetNormalizedPath(); requestURL.RawQuery = GetNormalizedQuery()`).

## 4. Requirements

1. The part of `path` after the first `?` is sent as the request query and does not end up in the path.
2. Path normalization (leading `/`, trailing `/` in `stream-one`, the session and seq segments) applies to the part before `?` and does not change.
3. The session, seq and padding placements in the query keep the configured query.
4. A `path` without `?` gives the same request on the wire as before.

## 5. Acceptance criteria

Unit tests of the `transport/v2rayxhttp` package (the client is built through `NewClient`):

1. `path: "/?proxyip=149.56.109.62"`, `stream-one` → `RequestURI() == "/?proxyip=149.56.109.62"`.
2. `path: "/base?x=1"`, `packet-up`, placements in the path → path `/base/<sid>/<seq>`, query `x=1`.
3. `path: "/base?x=1"`, session and seq in the query → path `/base`, query `x=1`, `x_session`, `x_seq`.
4. Padding in the query (obfs) next to the configured query.
5. `path: "/xhttp"` without `?` → path `/xhttp/<sid>/<seq>`, empty query.

Field: the reporter of #36 confirms that Cloudflare sites open through the relay.

## 6. Upstream touch zone

Zero upstream files: the change is in the `transport/v2rayxhttp` package (our package). `go.mod` does not change.

## 7. Limits

- Client only.
- Link parsers (launcher, LxBox) must pass `path` whole, with the query; the rule for them is in `URL_PARSING.md` of [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md).
