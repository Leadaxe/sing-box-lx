# SPEC: 214 — TCP_HTTP_HEADER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [RESEARCH](../../FEATURES/011-RESEARCH/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (research) — parity with Xray: links with `headerType=http` |
| Status | C (closed) — the core is not changed: without TLS the links work, with TLS and REALITY they are not supported ([HISTORY.md](HISTORY.md)) |
| Build tag | none |
| Related | [215](../215-VMESS_AUTO_CIPHER/SPEC.md) (the VMess cipher, found on the same stand) |

## Problem

A VLESS, VMess or Trojan link with `type=tcp&headerType=http` is Xray's `tcpSettings.header.type: "http"`. The client sends the head of an HTTP/1.1 request before its first data, the server answers with the head of a response, and then the bytes go both ways as they are. The server checks the path of the request against its list and nothing else. With TLS or REALITY all of it goes inside the encrypted connection.

The owner asked on 2026-12-29 that such links work as in other clients. No live link without Vision was found.

## Result

| Security in the link | Works | Why |
|---|---|---|
| none | yes | upstream's transport `"type": "http"` sends the same request head and takes off the same response head |
| `tls`, `reality` | no | with TLS that transport speaks HTTP/2, which such a server does not understand |

How a link becomes a config is in [protocols-transports §7](../../../docs-lx/protocols-transports.md#7-xrays-http-header-headertypehttp).

## Differences from Xray without TLS

None of them prevents the link from working.

| What | Xray | The transport `http` |
|---|---|---|
| Several paths in a link | a random one for every connection | one, set in the config; the server accepts any path of its list |
| Headers without a setting | a set of Chrome's headers | `Host` only; the server does not check |
| Status of the response | not checked | anything but `200` closes the connection: `v2ray-http: unexpected status: 404 Not Found` |

## Why not `alpn` for TLS

HTTP/1.1 inside TLS could be switched on by `tls.alpn` of exactly `["http/1.1"]`, without a new field. That pair is taken: a sing-box server with the transport `http` accepts HTTP/2 on such a connection, and nodes with this config work today, with TLS and with REALITY.

- With TLS such nodes would go over to HTTP/1.1 and lose multiplexing.
- With REALITY they would stop working. The ClientHello carries the ALPN of the fingerprint, `h2,http/1.1`, whatever `tls.alpn` says, the server picks `h2` and waits for HTTP/2.

## If a live link with TLS or REALITY appears

An explicit field in the block of the transport `http`: `"http_version": "1.1"`, for TLS and REALITY alike, empty by default, that is as now. The ClientHello and the ALPN need no change: an Xray server with this header does not look at the ALPN.

The cost: two upstream files, `transport/v2rayhttp/client.go` (one marked line) and `option/v2ray_transport.go` (the field), about 40 lines without tests in a file of our own, the same on both lines. The TLS half was written and checked against a live Xray, with Go's TLS and with the `chrome` fingerprint, then taken off the branches.

## Scope test (CONSTITUTION §3.1)

| Criterion | Answer |
|---|---|
| (a1) Needed | The owner's request; there is no live link |
| (a2) Upstream does not provide it | Without TLS it does. With TLS and REALITY it does not |
| (a3) Cheaper than the alternative | Without TLS nothing is kept: 0 upstream files. For TLS and REALITY it would be 2 |
| (b) Isolated | No code |

## Acceptance

A live Xray v26.12.22 without TLS, the released `v1.14.12-lx.63` and `v1.15.0-lx.1-rc.16`: VLESS, VMess and Trojan; `host` and `path` set, not set, several hosts; the default response and a set of its own headers. 16 MB down and up with a checksum, a protocol where the server speaks first, UDP. A wrong path and a status of `403` give a clear error.
