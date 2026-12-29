# SPEC: 142 — XHTTP_CLIENT_AUDIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — six divergences of the XHTTP client from the Xray reference, found by inspecting the package on 2026-10-29 |
| Status | D (done) — released in `v1.14.4-lx.25`; 2026-10-29: fixes in our package `transport/v2rayxhttp` (upstream files are not touched), a test for every finding in `audit_test.go`, the package under `with_xhttp,with_quic` and `-race` green; confirmed in the field 2026-10-30: §1 (live Xray `stream-one` answers 400, stream closed in <0.5 s) and §4 (45 s pings do not disturb live `stream-one`), §5 only against REALITY without a CDN; §2, §3, §6 not checked in the field (§7); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_xhttp` |
| Source | Inspection of `transport/v2rayxhttp` against Xray-core `1b1647cd` (`transport/internet/splithttp/`), carried out in parallel with [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md); the owner's decision to fix — 2026-10-29 |
| Related | [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) §9 (slash and 301), [043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md) (stream-one slash), [059](../059-XHTTP_XMUX/SPEC.md) (pool), [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) (stream-up raise), [094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) (our Close is neutral), [104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) (HTTP versions), [139](../139-CONNECTION_TEST/SPEC.md) (fresh probes) |

The numbering §1–§6 matches the tests in `audit_test.go`. The seventh finding
of the inspection — rotating the connection inside a `packet-up` stream — is
not done and is recorded as a boundary in [141 §4](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md).

## Contents

- [1. stream-up: refusal or end of the upload POST did not break the pipe](#1-stream-up-refusal-or-end-of-the-upload-post-did-not-break-the-pipe)
- [2. Path slash with session not in the path and seq in the path](#2-path-slash-with-session-not-in-the-path-and-seq-in-the-path)
- [3. HTTP/2: no `IdleConnTimeout`, an evicted connection might not close](#3-http2-no-idleconntimeout-an-evicted-connection-might-not-close)
- [4. `h_keep_alive_period` 0 on HTTP/2 = no pings](#4-h_keep_alive_period-0-on-http2--no-pings)
- [5. Default headers and `Content-Type` on POST](#5-default-headers-and-content-type-on-post)
- [6. `%` in `path` was unescaped](#6--in-path-was-unescaped)
- [7. Verification](#7-verification)
- [8. Boundaries](#8-boundaries)

## 1. stream-up: refusal or end of the upload POST did not break the pipe

**Was.** The upload-POST goroutine in `dialStreamUp` drained the response
after `roundTrip` without looking at the status and without reacting to its
end. The Xray server in `packet-up` mode answers `400` to a POST without seq
(`hub.go`, "stream-up mode is not allowed"), and `409` to a repeated one; the
dial still passed ([SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md): x/net accepts the body right after the
headers), and every next `Write` hung on the pipe until the deadline. The
same happened when a long POST was cut behind a CDN.

**Now.** The response of the upload POST decides the fate of the uplink the
same way the GET response decides the downlink: non-200 →
`uploadFailed(unexpected upload status)` (and into the raise channel, if the
dial is still waiting), end of the response → `uploadFailed(upload stream
ended by server)`, if the closing is not ours (`localClosed`, [SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)). In
Xray the client closes the body in both cases (`client.go` `OpenStream`,
`uploadOnly`). The Xray server keeps the response open for the whole life of
the session (`hub.go` waits for `request.Context().Done()` or for the queue
to close), the periodic padding `sc_stream_up_server_secs` goes inside this
response and does not end it. `Write` returns the end of the response and `409` after the
download has been read ([216](../216-XHTTP_UPLOAD_409/SPEC.md)).

## 2. Path slash with session not in the path and seq in the path

**Was.** The Xray rule `GetNormalizedPath` (a trailing slash if session OR
seq are placed in the path) was applied only to the bare stream-one path
(`barePathForStreamOne`, [SPEC 043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md)). With `session_placement`
header/query/cookie and `seq_placement: path` (the default) and `path: "/up"`
the download GET went to `/up`, the upload to `/up/7`; the Xray server
checks `HasPrefix(path, "/up/")` → `404` on every dial. With session in the
path the slash came from `appendPathSegment`, so default configs were not
affected.

**Now.** `normalizedBasePath` is applied in `applyMeta` to all requests.
Placements outside the path leave the path as in the config, slash
included ([SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) §9: nginx `location /upload/` answers 301 to a bare
`/upload`, and the download RoundTrip does not follow redirects).

## 3. HTTP/2: no `IdleConnTimeout`, an evicted connection might not close

**Was.** `http2.Transport` without `IdleConnTimeout`;
`http2XmuxConn.Close` calls only `CloseIdleConnections`. If the last
`release` of a transport removed from the pool (or `fresh`, [SPEC 139](../139-CONNECTION_TEST/SPEC.md)) came
while a request was unfinished on it, the ClientConn was not idle, did not
close and stayed open forever: there is no idle timer and no references
to the transport. The cases: `Close` of packet-up during a POST on a
connection evicted by reuse/requests/expired/failing; a fresh probe to a
node that does not answer the GET — one connection per probe.

**Now.** `IdleConnTimeout: 300 s` (Xray `net.ConnIdleTimeout`): such a
connection is closed as soon as the request finishes and the connection
stays idle. The transport is assembled in `http2.go` (`newHTTP2Transport`).

## 4. `h_keep_alive_period` 0 on HTTP/2 = no pings

**Was.** Zero was passed to `ReadIdleTimeout` as is — in x/net that means "no
health check", so the default behaved like a negative value: a connection
NAT had already forgotten was handed to streams until the TCP timeout. The
FEATURE described pings as enabled.

**Now.** 0 → 45 s (Xray `net.ChromeH2KeepAlivePeriod`), negative → 0, as
already done for HTTP/3 (`http3KeepAlivePeriod`, 10 s).

## 5. Default headers and `Content-Type` on POST

**Was.** Without `User-Agent` in `headers`, `Go-http-client/2.0` went on the
wire (on HTTP/1.1 — `/1.1`), and a packet-up POST got
`Content-Type: application/octet-stream`. Without a UA Xray substitutes
Chrome and a fetch() set (`TryDefaultHeadersWith(header, "fetch")`), and
does not set `Content-Type` on POST (`FillPacketRequest`). The Xray server
was not broken by this; it is a signature for DPI and WAFs on a CDN.

**Now.** `applyDefaultHeaders` in `NewClient` (`headers.go`): without a UA or
with UA `chrome` — the Chrome fetch() set: `User-Agent`, `Sec-CH-UA`,
`Sec-CH-UA-Mobile`, `Sec-CH-UA-Platform`, `DNT`, `Accept-Language`,
`Sec-Fetch-Mode: cors`, `Sec-Fetch-Dest: empty`, `Sec-Fetch-Site:
same-origin`, `Priority: u=1, i`, `Cache-Control`/`Pragma: no-cache`,
`Accept: */*`; a header set by the user is not overwritten; UA `golang`
leaves the net/http default; any other UA — as given (the Xray values
`firefox`/`safari`/`edge`/`curl` are not mapped). The Chrome version is
computed from the date (144 from 2026-01-13, +1 per 35 days, lagging by one
cycle) so that the build does not freeze at the Chrome of the release day.
`Content-Type` is removed from the packet-up POST.

Names in `headers` are case-insensitive: `configuredHeaders` (`headers.go`)
puts them under their canonical names, as Xray's `GetRequestHeader` does, so a
configured value replaces the Chrome one and goes out once. `Host` in `headers`
is used when the `host` field is empty, ahead of the SNI and the server address.
The headers of the protocol itself — `Content-Type: application/grpc` on
streamed bodies (off with `no_grpc_header`), the padding, the session and the
sequence number — replace a configured value of the same name, as in Xray.

## 6. `%` in `path` was unescaped

**Was.** `baseURL` set the path through `sHTTP.URLSetPath`: `/a%2Fb/` went
out as `/a/b/` (the server expects the prefix `/a%2Fb/` → 404), `/100%/`
gave `parse path: invalid URL escape` on every dial. In Xray the path is
literal (`requestURL.Path = GetNormalizedPath()`).

**Now.** `u.Path = c.path` literally; escaping on the wire is the standard
one of `url.URL`, as in Xray.

## 7. Verification

`audit_test.go`: `TestStreamUpRefusedUploadFailsWrite` and
`TestStreamUpEndedUploadFailsWrite` (live h2c: 400 on POST / a response
finished after the first bytes — `Write` returns the cause within budget;
before the fix it hung), `TestBasePathSlashFollowsSeqPlacement` (eight
layouts, including "both outside the path — as in the config" and the root),
`TestHTTP2TransportParity`, `TestDefaultHeadersChromeFetch` (the set,
verbatim, `chrome`, `golang`, the version from the date, a `NewClient`
request without `Content-Type`), `TestPathIsLiteral`;
`headers_case_lx_test.go`: `TestHeaderNamesCaseInsensitive` (each name once on
the HTTP/1.1 and HTTP/2 wire, before the fix twice).
`TestSessionPlacement/query` was switched to the slash per §2. The package
under `with_xhttp,with_quic` is green, `-race` ×2 is clean, the build under
`LX_TAGS` and without tags passes.

In the field 2026-10-30 (`v1.14.4-lx.25`, the owner's nodes, Liberty Xray
servers):

- §1 — against a live `stream-one` server (`Турция-БС-3`, REALITY): a copy of
  the node with `mode: packet-up` got `400 Bad Request` on the upload, the
  stream closed with `unexpected upload status: 400 Bad Request` in 0.1–0.5
  s (standalone lx.25 on macOS, two dials in a row). Before the fix `Write`
  would have hung until the deadline.
- §4 — `stream-one` + REALITY + xmux with `h_keep_alive_period: 0` (45 s
  pings) on the router lx.25: URL test 359/398 ms, `StartNetworkQualityTest`
  through the node — uplink 2.45 Mbit/s, downlink 2.76 Mbit/s (the node is
  slow by itself), idle latency 968 ms, no errors; the owner's Xray
  `stream-one` + REALITY on the same router — 24.6 Mbit/s uplink ([141 §3](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)).
- §5 — the Chrome fetch() headers and the `packet-up` POST without
  `Content-Type` reached only servers with REALITY directly (Liberty and the
  owner's Xray 26.3.27) and were accepted; behind a CDN not checked: the
  only such node is dead ([141 §3](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)).
- §2, §3, §6 — not checked in the field.

## 8. Boundaries

- Closing h2 connections captured through `DialTLSContext` when the
  transport is `Close`d with live streams is not done — `IdleConnTimeout`
  closes them on idle, as in Xray.
- Mapping the UAs `firefox`/`safari`/`edge`/`curl` to the Xray sets is not
  done: the TLS fingerprint of the node is set by `utls`, and the UA is not
  coordinated with it in Xray either.
- Rotating the connection inside a `packet-up` stream — the boundary of [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) §4.
