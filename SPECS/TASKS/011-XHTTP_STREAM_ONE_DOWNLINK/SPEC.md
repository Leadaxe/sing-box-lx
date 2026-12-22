# SPEC: 011 — XHTTP_STREAM_ONE_DOWNLINK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a bug in [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) |
| Status | C (complete) |

The XHTTP mode `stream-one` had not worked since the transport appeared ([SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md)). The task fixed it and brought `mode=auto` to Xray's behavior, so that `vless + reality + xhttp + mode:auto` configs come up on our core "as is".

Build tag: `with_xhttp`. Scope: client-only.

---

## 1. Problem / context

The config `vless + reality + xhttp`, `mode:auto`, `path:/` did not work on our core and worked on a third-party core with Xray logic (a complaint of 2026-06-21). This is a typical config from panels/subscriptions.

Two related root causes (both checked line by line against the Xray-core sources `transport/internet/splithttp`, branch `main`, and confirmed by [issue #5635](https://github.com/XTLS/Xray-core/issues/5635) and by the hiddify reference port):

### 1.1 `stream-one` sends `sessionId` in the path — the main bug

In Xray, `stream-one` is one POST to the bare path without a sessionId; the server (`hub.go`) routes the mode by the presence of a sessionId:
- `sessionId == ""` → the bidirectional stream-one branch (one `httpServerConn`: `request.Body` = uplink, `ResponseWriter` = downlink);
- `sessionId != ""` → stream-up / packet-up.

Our `dialStreamOne` ([transport/v2rayxhttp/conn.go:21](../../../transport/v2rayxhttp/conn.go)) builds the URL as `c.requestURL(sessionID)` → `<path>/<sessionId>`. The server parses a non-empty sessionId, goes into the stream-down branch (waits for a paired stream-up POST that does not exist), and non-VLESS bytes arrive in response.Body. The VLESS parser reads the first byte as the version → `unknown version` (often `0x58='X'` from the HTTP framing). Recorded as a "known bug" back in the [002 IMPLEMENTATION_REPORT](../002-XHTTP_CLIENT_TRANSPORT/IMPLEMENTATION_REPORT.md).

### 1.2 `mode=auto` always → packet-up

Xray (`dialer.go`): `auto` → packet-up by default, but if REALITY → stream-one (and if there is also `downloadSettings` → stream-up). Only the presence of REALITY/downloadSettings decides, not h2/h3.

Our `DialContext` ([client.go:155](../../../transport/v2rayxhttp/client.go)) deliberately ties `auto` to packet-up, because stream-one was broken. After fix 1.1, `auto` must resolve as in Xray: REALITY → stream-one, otherwise packet-up. Then the config from the complaint works without changes by the user.

---

## 2. Goal

A `vless/vmess/trojan` outbound with `transport.type=xhttp`, `mode:stream-one` brings up a working connection to an Xray XHTTP server (handshake + DNS + HTTPS + download), including over Reality. `mode:auto` with Reality enabled resolves to `stream-one` (as in Xray). `mode:packet-up`/`stream-up` — no regressions.

---

## 3. Requirements

### 3.1 The `stream-one` fix (the main one)
- `stream-one` sends the request to the bare normalized path (`<path>`), without `sessionId` in the URL (and nowhere else — neither query nor header). The method is `POST` (as now), the body is the uplink pipe, the downlink is the response.Body of the same request (late-binding is already correct — `streamConn.created`).
- `requestURL()` with an empty set of elements must return the bare `<path>` without a trailing slash. Now `requestURL()` with empty elem gives `<path>/` (the trap `strings.Join([], "/")==""` → `c.path + "/"`), which differs from Xray/hiddify (`<path>`).
- The `stream-up` and `packet-up` URLs we do not touch — they legitimately use sessionId (`conn.go:48,52,86,236`).

### 3.2 `mode=auto` as in Xray
- `auto` + Reality enabled → `stream-one`.
- `auto` + Reality disabled → `packet-up` (the current compatible branch; we have no download-settings — we do not pick stream-up in auto).
- The REALITY flag is determined in the constructor (`NewClient`), once, and stored on `Client` (in `DialContext` tlsConfig is out of scope).

### 3.3 Isolation of REALITY detection (build-tag boundary)
- `*tls.RealityClientConfig`/`*tls.KTLSClientConfig` are declared under `//go:build with_utls`, while the `v2rayxhttp` package is under `with_xhttp`. A direct type assertion on with_utls types from v2rayxhttp is forbidden: it would introduce a hard dependency `with_xhttp → with_utls` and break the build with `with_xhttp` without `with_utls` (a violation of CONSTITUTION §3.2 — a feature stays behind its own tag).
- Do REALITY detection without a direct reference to a with_utls type: by the name of the concrete type (`reflect`/`fmt %T`, matching the suffix `RealityClientConfig`) or another way that does not introduce an import link between tags. The method is fixed in the PLAN.

### 3.4 What we do not touch (checked in reconnaissance)
- **ALPN.** Our forcing of `["h2"]` → uTLS adds `http/1.1` → `["h2","http/1.1"]`. Xray `decideHTTPVersion` for a list of length ≠1 → h2; reality is always h2. The forcing is harmless, and h2 is mandatory for bidirectional stream-one. We leave it as is.
- **Padding.** `x_padding` in the query inside `Referer` matches Xray (client request direction). We do not touch it.
- **Submodule, server/inbound** — out of scope.

---

## 4. Acceptance criteria

- `sing-box check -c` accepts `vless + reality + xhttp + mode:stream-one` and `mode:auto` (a test config exists/will exist in `lx-test/config`).
- **Live:** a real Xray XHTTP server (reality node) — `mode:stream-one` brings up the connection (handshake + DNS + HTTPS page + download); `mode:auto` on the same node gives an identical result (resolves to stream-one). packet-up/stream-up — no regressions.
- A build with `with_xhttp` without `with_utls` — compiles (tag isolation is not violated).
- A build without `with_xhttp` = upstream behavior (xhttp is rejected).
- `go vet` (lx tags) and `gofmt -l` on the touched files — clean. `go build ./...` without tags — ok.
- The rebase zone does not grow: changes only in new files of the `v2rayxhttp` package and (possibly) a comment in `option/v2ray_xhttp.go`. Upstream files — we do not touch.

---

## 5. Out of scope

- XHTTP server/inbound, xmux/multiplexing, `downloadSettings`/asymmetric transport.
- Switching the HTTP version (h1/h3) and dropping h2-only — our transport stays h2-only, stream-one requires h2.
- Mapping `type=xhttp` in the launcher (`singbox-launcher`) — a separate repository.
- ALPN refactoring (the current behavior is harmless, see §3.4).

---

## 6. References

- [Xray-core splithttp dialer.go / client.go / hub.go](https://github.com/XTLS/Xray-core/tree/main/transport/internet/splithttp) — the wire contract.
- [Xray issue #5635](https://github.com/XTLS/Xray-core/issues/5635) — "auto+reality → unexpected response version; stream-one works".
- [XHTTP: Beyond REALITY (#4113)](https://github.com/XTLS/Xray-core/discussions/4113) — the semantics of auto.
- [002 SPEC / IMPLEMENTATION_REPORT](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) — the original feature and the recorded stream-one bug.
