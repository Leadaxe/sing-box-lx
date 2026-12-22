# SPEC: 104 — XHTTP_HTTP_VERSION_PARITY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — HTTP version selection in the client XHTTP transport by Xray's rules: HTTP/1.1, HTTP/2, HTTP/3 |
| Status | D (done) — released in `v1.14.2-lx.2`; code, package tests and a live h3 stand; the Android run is the owner's ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_xhttp`; the HTTP/3 branch — `with_xhttp && with_quic` |
| Request | [Leadaxe/sing-box-lx#25](https://github.com/Leadaxe/sing-box-lx/issues/25) |
| Related | [059](../059-XHTTP_XMUX/SPEC.md) (the `xmux` pool, the place for `quic.Config.KeepAlivePeriod`), [061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) (dial does not wait for the download response), [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) (dial-ctx contract), [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) (one-shot deadlines), [076](../076-XHTTP_XMUX_BREAKER/SPEC.md) / [094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) (breaker, neutral local cancel), [082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) (error types do not leave the conn) |
| Reference | Xray-core `main` @ [`60e2a0c5`](https://github.com/XTLS/Xray-core/tree/60e2a0c502d3f5f191d71b4343efe09c32338399) (2026-09-24); second source — mihomo `Alpha` @ [`8d57a8c5`](https://github.com/MetaCubeX/mihomo/tree/8d57a8c57c44125f2a59899f0e40efd3557f694f) |

References like `dialer.go:83` below point to `transport/internet/splithttp/` of Xray-core @ `60e2a0c5`, unless stated otherwise.

## Contents

- [1. Problem](#1-problem)
- [2. Goal](#2-goal)
- [3. How Xray does it (@ `60e2a0c5`)](#3-how-xray-does-it--60e2a0c5)
  - [3.1 Version selection](#31-version-selection)
  - [3.2 The client on each version](#32-the-client-on-each-version)
  - [3.3 Modes and `xmux` on different versions](#33-modes-and-xmux-on-different-versions)
  - [3.4 mihomo (second source, @ `8d57a8c5`)](#34-mihomo-second-source--8d57a8c5)
- [4. Decisions](#4-decisions)
- [5. Behavior contract](#5-behavior-contract)
  - [5.1 HTTP version](#51-http-version)
  - [5.2 Modes](#52-modes)
  - [5.3 Dial contracts (preserved on all versions)](#53-dial-contracts-preserved-on-all-versions)
- [6. Errors and warnings](#6-errors-and-warnings)
- [7. Errors at the conn boundary (HTTP/3, HTTP/1.1)](#7-errors-at-the-conn-boundary-http3-http11)
- [8. Out of scope](#8-out-of-scope)
- [9. What to watch on merge](#9-what-to-watch-on-merge)
- [10. Decisions on divergences from Xray](#10-decisions-on-divergences-from-xray)
- [11. Acceptance criteria](#11-acceptance-criteria)

---

## 1. Problem

Our core does not connect to an Xray server with `security: tls`, `tlsSettings.alpn: ["h3"]`: such a server listens for XHTTP only over QUIC/UDP (`hub.go:463` — `isH3`, when ALPN consists of the single element `h3`). mihomo connects to it (issue #25). The reporter's config: VLESS, `tls.alpn: ["h3"]`, `utls.fingerprint: "chrome"`, `certificate_public_key_sha256`, `transport.mode: "stream-up"`.

Cause: `transport/v2rayxhttp/client.go` builds only `http2.Transport` over TCP-TLS. With a non-empty `tls.alpn` the client does not rewrite it, and `h3` goes out in the TCP ClientHello. The server does not answer over TCP on this port, and the dial fails by timeout. The limitation was recorded in [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) (`IMPLEMENTATION_REPORT.md` §"Remaining gaps" item 2, `URL_PARSING.md` §6).

The same gap is wider than `h3`: Xray chooses the HTTP version by `tls.alpn` and REALITY (`dialer.go:83-100`), we have a single version. Nodes with `alpn: ["http/1.1"]` also run over HTTP/2 with us, and a config without TLS goes h2c, where Xray uses HTTP/1.1.

## 2. Goal

Parity with Xray's `decideHTTPVersion`: the client chooses HTTP/1.1, HTTP/2 or HTTP/3 by the same rules, from the same inputs (`tls.alpn`, REALITY, presence of TLS), with the same transport behavior on each version. There are no new config keys.

## 3. How Xray does it (@ `60e2a0c5`)

### 3.1 Version selection

`decideHTTPVersion` (`dialer.go:83-100`), called when the client is built (`dialer.go:106`) and in `Dial` (`dialer.go:298`):

1. REALITY → `"2"` (`dialer.go:84-86`), ALPN is not looked at;
2. no TLS → `"1.1"` (`dialer.go:87-89`);
3. `alpn` does not hold exactly one element (empty, or two or more) → `"2"` (`dialer.go:90-92`);
4. the single element `http/1.1` → `"1.1"` (`dialer.go:93-95`);
5. the single element `h3` → `"3"` (`dialer.go:96-98`);
6. any other single element → `"2"` (`dialer.go:99`).

With `"3"` the destination address is switched to UDP (`dialer.go:107-109`, `299-301`). The server mirrors this: the QUIC listener comes up only when ALPN is the single `h3` (`hub.go:463`), otherwise TCP with HTTP/1.1 and h2c at once (`hub.go:556-564`).

For the ClientHello ALPN Xray takes `tlsSettings.alpn`; an empty list is replaced with `["h2", "http/1.1"]` (`transport/internet/tls/config.go:425-427`). The REALITY client does not take ALPN from the config: the ClientHello is built from the fingerprint (`transport/internet/reality/reality.go:122-137`).

### 3.2 The client on each version

**HTTP/1.1** (`dialer.go:262-275`): `net/http.Transport` with `DisableKeepAlives: true` and `IdleConnTimeout: 300s`; every download GET and every request with a streaming body is a separate TCP(+TLS) connection with `Connection: close`. The `packet-up` upload POSTs bypass `http.Transport`: the request is serialized by `req.Write` and written into a raw connection from a `sync.Pool` (`client.go:122-176`, `h1_conn.go`); the responses are not read (`UnreadedResponsesCount` is never increased, the branch `client.go:149-160` is dead). TLS is the same dial as for HTTP/2: uTLS by `fingerprint` (`dialer.go:135-143`).

**HTTP/2** (`dialer.go:248-261`): `http2.Transport`, `IdleConnTimeout: 300s`, `ReadIdleTimeout` = `xmux.hKeepAlivePeriod`; `0` → 45 s (`ChromeH2KeepAlivePeriod`, `common/net/net.go:20`), negative → off.

**HTTP/3** (`dialer.go:156-247`): `http3.Transport` on the fork `apernet/quic-go` (`go.mod:6`).

- `quic.Config` (`dialer.go:164-190`) without `finalmask.quicParams`: `MaxIdleTimeout` = 300 s (`net.ConnIdleTimeout`); `KeepAlivePeriod` = `xmux.hKeepAlivePeriod`, with `0` — 10 s (`QuicgoH3KeepAlivePeriod`, `common/net/net.go:17`), with a negative value — `0` (off); `MaxIncomingStreams: -1` (the server does not open bidirectional streams); `DisablePathMTUDiscovery` on all OSes except linux/windows/darwin (PMTUD is off on Android); `ChromeParrot: true`.
- `TLSClientConfig` is a standard `crypto/tls` config built from `tlsSettings` (`dialer.go:111-115`, `193-194`). `fingerprint` does not take part in the HTTP/3 branch: uTLS is applied only in the TCP dial (`dialer.go:135-143`). The look of the ClientHello is set by `ChromeParrot` — the QUIC handshake and transport parameters are like Chrome's.
- Dial (`dialer.go:195-246`): a UDP socket, `quic.Transport` with `ZeroLengthConnectionIDGenerator` under `ChromeParrot` (`dialer.go:224-227`), `tr.DialEarly` (`dialer.go:229`), closing the socket by `conn.Context()` (`dialer.go:233`). The default congestion control is BBR (`dialer.go:235-243`, package `transport/internet/hysteria/congestion`).
- `DefaultDialerClient.Close` closes only `http3.Transport` (`client.go:181-188`).

### 3.3 Modes and `xmux` on different versions

- The mode does not depend on the version: `auto` → `stream-one` with REALITY, otherwise `packet-up` (`dialer.go:333-342`); `stream-up` with REALITY and `downloadSettings`. All three modes are valid on HTTP/1.1, HTTP/2 and HTTP/3; the server does not check the version when parsing the mode (`hub.go:154-200`, `ProtoMajor` is read only for the client address in the log, `hub.go:169-174`).
- Headers do not depend on the version: `Content-Type: application/grpc` on requests with a body (`config.go:326-328`), padding and placements are the same.
- `xmux` is the same for all versions: the pool resource is the whole `DefaultDialerClient` (`dialer.go:73-75`, `mux.go`). On HTTP/1.1 it is a logical client: the TCP connection is new for each request anyway, while the limits `max_concurrency`/`h_max_request_times`/`c_max_reuse_times`/`h_max_reusable_secs` are counted per client. The client's `IsClosed()` is a flag set on an error of a download request or an upload POST (`client.go:73-83`, `109-114`); Xray does not use the QUIC connection context for this.
- Xray writes the version into the dial log: `XHTTP is dialing to …, mode …, HTTP version …` (`dialer.go:349`).

### 3.4 mihomo (second source, @ `8d57a8c5`)

`transport/xhttp/client.go:158-229`: `alpn` = `[h3]` → `http3.Transport` (`KeepAlivePeriod` 10 s by default, `MaxIdleTimeout` 300 s, `MaxIncomingStreams: -1`); `alpn` = `[http/1.1]` → `http.Transport` with HTTP/1.1 only (with keep-alive); otherwise HTTP/2 — including without TLS (h2c, differs from Xray). HTTP/3 dial (`adapter/outbound/vless.go:676-713`): `DialEarly` through the proxy's dialer, the TLS config through `ToStdConfig` (client-fingerprint is not applied); without TLS — the error `xhttp HTTP/3 requires TLS`, with REALITY — `xhttp HTTP/3 does not support reality` (Xray silently takes HTTP/2 in this case). `auto` — as in Xray (`transport/xhttp/config.go:77-89`).

## 4. Decisions

1. **The version selection rules are Xray's `decideHTTPVersion` (§3.1); deviations are in §10.** The inputs are presence of TLS, REALITY, `tls.alpn`. For REALITY, `tls.alpn` does not affect the version selection.
2. **HTTP/3 is a separate file under `//go:build with_xhttp && with_quic`.** In upstream, quic-go is behind `with_quic`. Without `with_quic`, a config for which the rule yields HTTP/3 is rejected at load time with an error (§6). All shipped builds (`LX_TAGS` in `Makefile.lx`, `experimental/libbox/ffi.json` for the AAR) contain `with_quic`.
3. **uTLS and HTTP/3 — parity with Xray.** The `utls.fingerprint` fingerprint is not applied on HTTP/3, the config does not fail, and one warning is issued at load time (§6). The QUIC handshake goes with `quic.Config.ChromeParrot: true` (present in `github.com/sagernet/quic-go` v0.61.0-sing-box-mod.7, upstream enables it in hysteria2: `protocol/hysteria2/outbound.go:157`), that is, it looks like Chrome, as in Xray. The feature rule: one broken subscription node does not bring down the whole config.
4. **Where the std config comes from.** `UTLSClientConfig.STDConfig()` answers `unsupported usage for uTLS` (`common/tls/utls_client.go:81-83`). Editing this upstream file is not needed: an lx file under `with_utls` is added to the `common/tls` package with a method that builds a `*crypto/tls.Config` from the inner `*utls.Config` (the fields that `newUTLSClient` fills: `Time`, `RootCAs`, `InsecureSkipVerify`, `VerifyPeerCertificate`, `NextProtos`, `MinVersion`/`MaxVersion`, `CipherSuites`, `Certificates`, `ServerName`; `disable_sni` through `InsecureServerNameToVerify` — in `VerifyConnection`, with the same `verifyConnection` as `STDClientConfig`), and an lx file without a tag with an exported helper that first calls `STDConfig()`, on refusal unwraps kTLS and takes the uTLS config's method. A config with ECH is not converted through this path (§6). Upstream files are not touched.
5. **Fitting the std config to `ChromeParrot`.** With `ChromeParrot`, quic-go rejects `VerifyConnection`, `Certificates`, `GetCertificate` (`internal/handshake/tls_conn_utls.go:56-62`). On a clone of the config in the XHTTP package: `Certificates` (the client certificate) are moved to `GetClientCertificate`; with `VerifyConnection` (`disable_sni`) `ChromeParrot` is turned off for this node with a warning — certificate verification matters more than the look of the handshake. `NextProtos` = `["h3"]`.
6. **The pool: new `xmuxConn` implementations** (`transport/v2rayxhttp/xmux.go:31`) next to `http2XmuxConn`:
   - `http3XmuxConn` — one `http3.Transport`; `IsClosed()` = our `Close()` was called or the `Context()` of the last `*quic.Conn` returned from this transport's `Dial` has finished; `Close()` = `http3.Transport.Close()`.
   - `http1XmuxConn` — one `net/http.Transport` (HTTP/1.1 only: `ForceAttemptHTTP2: false`, empty `TLSNextProto`, `IdleConnTimeout` 300 s). The download GET and requests with a streaming body (`stream-one`, `stream-up`) go with `request.Close = true` — `Connection: close` on the wire and a separate connection, as in Xray with `DisableKeepAlives`. The `packet-up` upload POSTs go over keep-alive connections of the same transport and read the response (a difference from Xray §3.2: raw writes without reading responses are not reproduced — the response is needed by the breaker of [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md), and the Xray server answers every POST). `IsClosed()` is like `http2XmuxConn`'s: only our `Close()`.
   - `xmux` applies to all versions with Xray's semantics (§3.3); the `h_max_request_times` count is per request, as now.
7. **`h_keep_alive_period` on HTTP/3** → `quic.Config.KeepAlivePeriod`: `0` → 10 s, `> 0` → the value, `< 0` → `0` (the place was reserved in [SPEC 059 §6](../059-XHTTP_XMUX/SPEC.md)). It does not apply on HTTP/1.1 (nor in Xray).
8. **The HTTP/3 `quic.Config` is as in Xray with an empty `quicParams`:** `MaxIdleTimeout` 300 s, `KeepAlivePeriod` per item 7, `MaxIncomingStreams: -1`, `DisablePathMTUDiscovery` outside linux/windows/darwin, `ChromeParrot: true`. In quic-go, `ChromeParrot` pins the idle timeout (30 s), the windows, the stream limit and the first packet size (`config.go:109-124` of quic-go) — the same in Xray; the values are set for parity of the record, the ones fixed by quic-go take effect. `HandshakeIdleTimeout` is the quic-go default (Xray does not set it).
9. **HTTP/3 dial goes through the same `N.Dialer`** (detour): `dialer.DialContext(ctx, "udp", serverAddr)` + `quic.DialEarlyConn` — the form of upstream `common/httpclient/http3_transport.go:85-98` (with `ChromeParrot`, `DialEarlyConn` itself sets a zero-length connection ID, quic-go `client.go:131-146`); the UDP conn is closed by `quicConn.Context()`, like `transport/v2rayquic/client.go:69-82`. The address from the `Dial` argument is not used: the dial goes to `serverAddr` (in Xray — `dest`). The context of the QUIC connection is detached from the cancellation of the dial context (quic-go `transport.go:312`, `context.WithoutCancel`); the dial context limits only the handshake.
10. **HTTP/1.1 and HTTP/2 dial does not change:** TCP through `N.Dialer`, TLS through `tls.NewDialer` (uTLS, fragmentation, REALITY work as now). Without TLS — `http1XmuxConn` with `DialContext` on `N.Dialer` instead of h2c (parity with Xray, §10 item 4).
11. **ALPN in the ClientHello:** HTTP/1.1 and HTTP/3 — as in the config (the rule chose them); HTTP/2 with an empty `tls.alpn` — `["h2"]`, as now (the difference from Xray's `["h2","http/1.1"]` is §10 item 2); REALITY — as now, except when `tls.alpn` is set and does not contain `h2`: then ALPN is replaced with `["h2"]` with a warning (otherwise a REALITY node with `alpn: ["h3"]` would not come up over TCP; in Xray the ALPN from the config never reaches REALITY).
12. **Error classification and type hiding use mechanisms shared by all versions** (§7): the breaker of [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)/[094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md), `outboundErr` of [SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md), and the type hiding of [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) is extended to the quic-go/http3 types.
13. **`downloadSettings` is out of scope** (§8).

## 5. Behavior contract

### 5.1 HTTP version

| TLS | REALITY | `tls.alpn` | Version | Transport | ALPN in ClientHello |
|-----|---------|-----------|---------|-----------|---------------------|
| no | — | — | HTTP/1.1 | TCP, `http1XmuxConn` | — |
| yes | yes | any | HTTP/2 | TCP+REALITY, `http2XmuxConn` | as now; without `h2` in the list → `["h2"]` + a warning |
| yes | no | empty | HTTP/2 | TCP+TLS, `http2XmuxConn` | `["h2"]` |
| yes | no | 2+ elements | HTTP/2 | TCP+TLS, `http2XmuxConn` | as in the config |
| yes | no | `["http/1.1"]` | HTTP/1.1 | TCP+TLS, `http1XmuxConn` | `["http/1.1"]` |
| yes | no | `["h3"]` | HTTP/3 | UDP+QUIC, `http3XmuxConn` | `["h3"]` |
| yes | no | any other single element (`["h2"]`, …) | HTTP/2 | TCP+TLS, `http2XmuxConn` | as in the config |

The element comparison is exact, as in Xray (`h3`, `http/1.1`).

### 5.2 Modes

| Mode | HTTP/1.1 | HTTP/2 | HTTP/3 |
|------|----------|--------|--------|
| `packet-up` | download GET — its own connection; upload POSTs — keep-alive | as now | streams of one QUIC connection |
| `stream-up` | GET and streaming POST — each on its own connection | as now | two streams of one QUIC connection |
| `stream-one` | streaming POST on its own connection | as now | one stream |
| `auto` | `packet-up` | REALITY → `stream-one`, otherwise `packet-up` | `packet-up` |

Headers, paths, padding, placements, `Content-Type: application/grpc` are the same on all versions.

### 5.3 Dial contracts (preserved on all versions)

- **[SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md):** `stream-one`/`stream-up` hand out the conn after the HTTP layer's first `Read` of the request body. HTTP/3 reads the body after the handshake (`ClientConn.roundTrip` waits for `HandshakeComplete` for non-0-RTT methods, `http3/client.go`; `sendRequestBody` — after the headers); HTTP/1.1 — in `writeLoop` after the connection is set up and the headers are written. `net/http`'s `probeRequestBody` reads the body before dial only for methods without a body (`GET`, `HEAD`, …), and the streaming modes send `POST` (the `GET` → `POST` replacement outside `packet-up` already exists). 0-RTT does not happen: with `ChromeParrot` session resumption is off (`tls_conn_utls.go:26-30`).
- **[SPEC 061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md):** `packet-up` hands out the conn at once, the download response is not awaited — independent of the version.
- **[SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md):** deadlines break the body pipe from the reading half; HTTP/3 (`sendRequestBody` → `cancelingReader`) and HTTP/1.1 get a body read error and abort the request.
- **A detour without UDP.** An error from `DialContext(…, "udp", …)` is returned from `RoundTrip` at once; `stream-one`/`stream-up` return it from dial, `packet-up` — on the first `Read`. The text is extended with the cause: `v2ray-xhttp: HTTP/3 needs UDP to the server: …`. If UDP to the server is cut on the path, the dial ends by quic-go's `HandshakeIdleTimeout` and does not hang. In some networks UDP/QUIC is cut or limited — then HTTP/2 remains a working option, if the server listens for it.

## 6. Errors and warnings

Warnings are written once when the transport is created, by the `xhttp` logger (like the `xmux` events).

| Situation | Where | Behavior and text |
|-----------|-------|-------------------|
| HTTP/3 by the rule, build without `with_quic` | load | the error `v2ray-xhttp: HTTP/3 (tls.alpn ["h3"]) requires the with_quic build tag` |
| HTTP/3 + uTLS | load | the warning `xhttp: utls fingerprint is not applied over HTTP/3, the QUIC handshake uses the Chrome profile` |
| HTTP/3 + `disable_sni` | load | the warning `xhttp: disable_sni turns off the Chrome QUIC profile for this server`; `ChromeParrot` is off |
| HTTP/3 + ECH | load | the warning `xhttp: ECH is not supported over HTTP/3`; the dial of this node returns an error with the same text, the config loads |
| REALITY + `tls.alpn` without `h2` | load | the warning `xhttp: REALITY uses HTTP/2, tls.alpn replaced with ["h2"]` |
| HTTP/3, detour without UDP | dial | `v2ray-xhttp: HTTP/3 needs UDP to the server: <cause>` |
| version chosen | load | debug: `xhttp: HTTP version 1.1/2/3` (in Xray — info on every dial, `dialer.go:349`) |

## 7. Errors at the conn boundary (HTTP/3, HTTP/1.1)

Types from `github.com/sagernet/quic-go` v0.61.0-sing-box-mod.7:

| Event | What the library returns | Breaker ([SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)/[094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)) | Outward from the conn |
|-------|---------------------------|------------------------|-----------------------|
| the request is cancelled by our `cancel()` / by the caller | `RoundTrip` → `context.Canceled` (`ClientConn.RoundTrip` replaces the error with `req.Context().Err()`; `Transport.doRoundTripOpt` while waiting for dial → `context.Cause`, for us `WithCancel` = `context.Canceled`) | neutral ([SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)) | — (dial/raise) |
| the server reset the stream | `*http3.Error{Remote: true}` (`maybeReplaceError` translates `*quic.StreamError`/`*quic.ApplicationError`, `http3/error.go:41-63`; no `Unwrap`) | failure | hidden type, text kept |
| we closed the body (`Close()`, an expired read deadline) | `*http3.Error{Remote: false, ErrCode: H3_REQUEST_CANCELLED}` (`body.Close` → `CancelRead`, `http3/body.go:74-77`; context cancellation — a goroutine in `ClientConn.roundTrip`) | not a failure (`localClosed`, [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)) | `net.ErrClosed` / `os.ErrDeadlineExceeded` (`outboundErr`, [SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) — gated by a flag, not by text) |
| the connection died of idleness | `*quic.IdleTimeoutError` (`Timeout() = true`, `Temporary() = false`, `Unwrap` → `net.ErrClosed`) | failure | hidden type, without `Timeout()`, `Unwrap` → `net.ErrClosed` |
| stateless reset | `*quic.StatelessResetError` (`Temporary() = true`, `Unwrap` → `net.ErrClosed`) | failure | the same |
| transport / handshake error | `*quic.TransportError` (`Unwrap` → `net.ErrClosed`, the cause), `*quic.HandshakeTimeoutError` (`Timeout() = true`) | failure | the same |
| clean termination | `io.EOF` | — | `io.EOF` |
| HTTP/1.1: reset, abort | `ECONNRESET`, `io.ErrUnexpectedEOF` | failure | as is |
| HTTP/1.1: we closed the body | `http: read on closed response body` | not a failure (`localClosed`) | `net.ErrClosed` ([SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)) |

**The analog of [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md).** The spin described there requires the conn's consumer (the x/net h2 client over `crypto/tls`) to receive an `http2.StreamError` value; the quic-go/http3 types do not fall under `err.(http2.StreamError)`, so this spin does not exist.

The risk is different: `*quic.IdleTimeoutError` and `*quic.HandshakeTimeoutError` answer `Timeout() = true`, `*quic.StatelessResetError` — `Temporary() = true`. The XHTTP conn returns the saved read error on every `Read`, and a consumer that treats `Timeout()` as an expired deadline and reads again (or retries on `Temporary()`) spins without syscalls.

Decision: these types, `*http3.Error` and `*quic.StreamError` do not leave the conn — at the same six points where `badh2.HideStreamError` sits (three `Read`, three `setupReader`), the error is replaced with a type with the same text, without `Timeout()`/`Temporary()`; for connection-level errors (the original has `Unwrap` → `net.ErrClosed`) the `Unwrap` → `net.ErrClosed` is kept so that the relay (`E.IsClosedOrCanceled`) still sees the closing. The `os.ErrDeadlineExceeded` of our read deadline ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)) is not affected: it is born in `outboundErr`, after the hiding. The HTTP/3 hiding function lives in a file under `with_xhttp && with_quic`, the stub without the tag returns the error as is.

## 8. Out of scope

- **`downloadSettings`** — Xray's asymmetric transport (download to another address/version/TLS, `dialer.go:354-397`). The next feature candidate: the version selection for it is already in place, `decideHTTPVersion` is applied to the download side separately (`dialer.go:367`).
- **Xray's `finalmask.quicParams`** (windows, congestion, `brutal`, `disableChromeParrot`, `disableGSO`) — there are no new keys; the values of §4 item 8 apply.
- **BBR congestion control** on HTTP/3 (Xray's default, `dialer.go:235-243`) — §10 item 1.
- **Xray's raw pipelined HTTP/1.1 upload POSTs** without reading responses — §4 item 6.
- **ECH on HTTP/3** — the node loads, dial answers with an error (§6).
- **Xray's browser dialer** (`browser_dialer`), the server side.

## 9. What to watch on merge

The task does not edit upstream files. The seams the implementation depends on:

- `common/tls/utls_client.go` — the fields of `UTLSClientConfig` and which `*utls.Config` fields `newUTLSClient` fills. A new field that affects certificate verification must get into the lx conversion; the guard is a unit test of the conversion in the XHTTP package that compares certificate verification of the std and uTLS clients on one config.
- `common/tls/std_client.go` — `verifyConnection` (the lx conversion of `disable_sni` calls it) and the shape of `STDConfig()`.
- `common/tls/ech.go`, `common/tls/ktls.go` — the wrappers the helper unwraps or rejects.
- `github.com/sagernet/quic-go`: `ChromeParrot`, `ZeroLengthConnectionIDGenerator`, `DialEarlyConn`, `utlsConfigFromStd` (the set of rejected fields), `http3.maybeReplaceError`, `ClientConn.RoundTrip` (the replacement with `ctx.Err()`), the `qerr` types (`Timeout`/`Temporary`/`Unwrap`). A quic-go bump — a run of the XHTTP package tests.
- `common/httpclient/http3_transport.go` — the dial sample; if upstream moves the common HTTP/3 dial into an exported function, switch to it.
- Xray's `decideHTTPVersion` (`dialer.go:83-100`) and `hub.go:463` — if the rules change on the Xray side, the table of §5.1 is edited.

## 10. Decisions on divergences from Xray

1. **Congestion control on HTTP/3 is Cubic (the quic-go default), not BBR.** It does not affect wire compatibility; BBR is a separate task on request.
2. **The HTTP/2 ALPN with an empty `tls.alpn` is `["h2"]`, as now.** The server picks h2 in both cases; the REALITY branch is not touched.
3. **The default HTTP/2 keep-alive does not change.** The divergence from Xray (45 s) and from the wording of [SPEC 059 §3](../059-XHTTP_XMUX/SPEC.md) is outside the task's scope.
4. **Without TLS — HTTP/1.1, as in Xray (not a deviation).** The Xray server on TCP accepts both HTTP/1.1 and h2c (`hub.go:556-559`), so direct configs without TLS that went over h2c keep working. Reverse proxies and CDNs on an unencrypted port usually accept only HTTP/1.1 — such nodes start to work. The price is no multiplexing: every download stream and every streaming request goes over a separate TCP connection, as in Xray. mihomo without TLS sends h2c (`transport/xhttp/client.go:203`) — it diverges from Xray; the contract is set by Xray.

## 11. Acceptance criteria

1. A unit test on version selection: the table of §5.1 row by row, including REALITY with `alpn: ["h3"]` and `["http/1.1"]`, `alpn` of two elements, empty, an unknown single one.
2. A unit test on the lx uTLS → std conversion: for a config with `utls.fingerprint`, `certificate_public_key_sha256`, `server_name`, `alpn: ["h3"]` a std config comes out with `VerifyPeerCertificate`, `ServerName`, `NextProtos` = `["h3"]`; certificate verification rejects a foreign key and accepts its own; `disable_sni` gives `VerifyConnection`; ECH — a refusal.
3. A unit test on `http3XmuxConn`: `IsClosed()` after `Close()` and after the QUIC connection context finishes; `h_keep_alive_period` `0`/`>0`/`<0` → `KeepAlivePeriod` 10 s / the value / `0`.
4. A unit test on classification and hiding (§7): `context.Canceled` from `roundTrip` is neutral; `*http3.Error{Remote: true}` counts as a failure; `*http3.Error`, `*quic.StreamError`, `*quic.IdleTimeoutError`, `*quic.StatelessResetError` do not come out of `Read`; a hidden error has no `Timeout()`/`Temporary()` = `true`; `errors.Is(…, net.ErrClosed)` is kept for connection-level errors; a local close gives `net.ErrClosed`.
5. A unit test on HTTP/1.1: the download GET and streaming requests go with `Connection: close`, the `packet-up` upload POSTs reuse the connection; the server is an HTTP/1.1 `httptest`.
6. The tests of the `transport/v2rayxhttp` package are green under the tags `with_xhttp,with_quic,with_utls` (with `-ldflags "-checklinkname=0"`).
7. **Live stand:** Xray-core (a release not older than `60e2a0c5`) with a VLESS inbound `xhttp`, `security: tls`, `alpn: ["h3"]`, a self-signed certificate, UDP on loopback; the client is our core with the config of reporter #25 (`utls.fingerprint: "chrome"`, `certificate_public_key_sha256`, `alpn: ["h3"]`), one run per mode `packet-up`, `stream-up`, `stream-one`: an HTTP request through the tunnel succeeds, the core log shows version `3`, Xray shows a QUIC connection.
8. A run on an Android device through LxBox with the same node — the owner's, separate from task acceptance.
