# SPEC: 061 — XHTTP_DIAL_DOWNLOAD_DEADLOCK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a bug in feature 002, in the client dial since its introduction ([002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md)) |
| Status | D (done) — the root cause was reproduced on the wire and removed, the regression test is green; not run on a device, in the field since `v1.14.0-lx.30` without complaints, closed by the owner 2026-09-24 |

The `packet-up` and `stream-up` dial waited for the response to the download request, and the connection did not come up: the server holds the downlink until the first uplink packet, and the client held the first uplink until the downlink. After the fix the dial hands the connection to the caller at once, and the response is parsed in a goroutine.

Build tag: `with_xhttp`. Scope: client-only.

---

## 1. Problem

The complaint (2026-08-11): a VLESS+XHTTP node behind the VK CDN did not come up on our core. The same config on the same device worked in NekoBox+ (100 ms test) and in v2rayN on the desktop.

Observed in LxBox: the node ping is `-1`, the core log says —

```
open connection to … using outbound/vless[⚡ xhttp for CDN VK]:
v2ray-xhttp: unexpected download status: 504 Gateway Timeout
```

The user's traffic path: VK CDN → nginx → Xray (3x-ui). The node config: `mode=packet-up`, `path=/upload/`, the session in the `X-Upload-Token` header, seq in the `chunk_id` query, `tokenish` padding in `queryInHeader`, `uplink_http_method=GET`, ALPN `h2,http/1.1`, uTLS `firefox`.

### 1.1 Root cause: a mutual wait in the dial

In `packet-up` a session consists of two halves: download — a GET whose response is the downlink; upload — separate requests, one per write.

Xray does not answer the download GET at once: until the first uplink packet arrives in the session there is nothing to send down, and the response is held open.

Our `dialPacketUp` did the opposite — it called `RoundTrip` for the download synchronously and checked `StatusCode` before returning the `net.Conn` upward:

```go
downResp, err := c.transport.RoundTrip(downReq)   // wait for the response...
if downResp.StatusCode != http.StatusOK { … }
return &packetConn{reader: downResp.Body, …}, nil // ...and only now can we write
```

The first uplink could not leave until the download response arrived; the download response could not arrive until the first uplink left. Both sides waited. `dialStreamUp` was built the same way and broke the same way.

### 1.2 Where `504` comes from, rather than a hang

The deadlock itself gives no error — the dial would hang until a timeout. `504 Gateway Timeout` was the answer of the reverse proxy in front of Xray: the stuck request ran into its upstream timeout. So the symptom looked like a server refusal, although the server was fine.

On a direct connection to Xray, without a proxy, the same bug looks different: not `504` but a hang until the URLTest timeout. That is why the complaints came about configurations behind a CDN/nginx.

### 1.3 Why the reference client works

`sing-box-extended` (the NekoBox+ core) returns control from `OpenStream` right after the connection is established — by `httptrace.GotConn` — and parses the HTTP response asynchronously in a goroutine; the reader blocks on `WaitReadCloser` until the body appears. The first uplink leaves immediately, the server unblocks, the downlink opens.

Only the dial sequence differed. A comparison of our core's transport configuration (`/config/running` through the LxBox Debug API) with the binary profile of the node in NekoBox+ matched in all fields: path, mode, session and seq placement, padding parameters, uplink method, ranges, ALPN, fingerprint.

### 1.4 What was not the cause

Checked and rejected during the analysis:

- **ALPN.** The server negotiates `h2` when `h2,http/1.1` is offered. Our transport is always HTTP/2, and on this node they matched. (A separate risk remains — see §5.)
- **The uTLS `firefox` fingerprint.** It passes. The early RSTs on the probes were a CDN rate limit on the IP of the test machine: after a pause the same fingerprint connects, and without a pause `chrome` and the others are rejected too.
- **`xmux`.** At the time of the analysis it was not implemented in the fork and did not reach the core config, but it does not affect the dial: in the reference client the multiplexer lives above the transport. Compatibility with `xmux` is a separate task [059](../059-XHTTP_XMUX/SPEC.md).
- **The user's nginx configuration.** Manual probes of `/upload/` give `405` on POST and `400` on GET, but this is a normal reaction to a request that does not look like an xhttp session, not a sign of a non-working `proxy_pass`.

---

## 2. Evidence

The stand: an h2c server that reproduces the Xray contract — the response to the download is held until the first uplink of the same session; the role of the proxy's upstream timeout is played by `504` after the wait expires.

| Mode | Before the fix | After the fix |
|---|---|---|
| `packet-up` | the dial does not return, then `504` | conn is handed over at once; after the first write the downlink arrives |
| `stream-up` | same | same |

The red/green transition is reproducible: `transport/v2rayxhttp/dial_deadlock_test.go`, both modes, with `-race`.

Field confirmation before the fix: on the user's device the node gives `-1` and `504` in the core log, while NekoBox+ on the same config and in the same network gives 100 ms.

---

## 3. Requirements

- The `packet-up` and `stream-up` dial returns a `net.Conn` without waiting for the response to the download request; `RoundTrip` runs in a goroutine.
- The connection's reader is bound late: until it appears, `Read` waits instead of touching `nil`. The download error is delivered to the same `Read` instead of the body.
- `Close` before the response appears does not touch the unbound body and does not drop the client; a repeated `Close` does not close the body twice.
- The read deadline in `packetConn` works (before the fix it was `os.ErrInvalid`): with an unbound reader there is nothing to close, and only a deadline can release a stuck `Read`.
- `stream-one` is not affected: there the request body is streamed anyway, and the response was already parsed asynchronously.

## 4. Acceptance criteria

- A regression test against a server that holds the download until the first uplink: the dial completes, the write goes through, the downlink arrives — in both modes.
- The package tests are green with `-race`.
- A node behind the VK CDN in LxBox with a new AAR: tunnel, URL test, traffic. Not run on a device; in the field since `v1.14.0-lx.30` without complaints, closed by the owner 2026-09-24.

## 5. Boundaries

- Client only; the server side of XHTTP is not implemented in the fork.
- `xmux` is not implemented here — task [059](../059-XHTTP_XMUX/SPEC.md).
- **A known limitation, outside this task:** the transport is always `http2.Transport`, while ALPN goes on the wire from the config. If the server picks `http/1.1`, there will be no dial. It does not show up on this node — the server answers `h2`.
