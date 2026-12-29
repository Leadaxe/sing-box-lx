# SPEC: 215 — VMESS_AUTO_CIPHER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream's: VMess with TLS does not work with Xray servers since v26.7.11 |
| Status | I (implemented) — on the branches `lx-tcp-http` and `lx-1.15-tcp-http`, not released ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the fix always applies |
| Related | [214](../214-TCP_HTTP_HEADER/SPEC.md) (the stand where it was found) |

## Problem

A `vmess` node with TLS or REALITY and `security: "auto"`, or without `security`, which is the same, does not open a single connection through an Xray server since v26.7.11. The transport does not matter: plain TCP, `ws`, `grpc`. The server closes the connection, there is no clear error on the client.

Under TLS upstream turns `auto` into `zero`, that is no encryption of the VMess body: TLS encrypts already. On 2026-07-07 Xray removed `none` and `zero` from VMess, on the server too ([#6303](https://github.com/XTLS/Xray-core/pull/6303)).

## Rule

1. `auto` and an absent `security` mean the same cipher with TLS and without it. `sing-vmess` picks it by the architecture: `aes-128-gcm` on amd64, arm64 and s390x, `chacha20-poly1305` on the others. Xray's client also keeps `auto` a real cipher under TLS.
2. `zero` and `none` set in the config are used as they are. An Xray server since v26.7.11 does not accept them; older ones and sing-box do.
3. An explicit `aes-128-gcm` or `chacha20-poly1305` works as before.

A server learns the cipher from the request, so nothing has to be changed on it.

## What else changes for nodes with `auto` and TLS

- `global_padding` and `authenticated_length` take effect: `zero` ignored them.
- The body is encrypted twice, by VMess and by TLS. Per 8 KB on server processors in GitHub Actions `aes-128-gcm` of VMess takes 1.8–2.6 µs next to 1.5–2.2 µs of TLS itself, about 3–4.7 GB/s on one core; `chacha20-poly1305` gives 0.7–1.7 GB/s. Not measured on a router. Where every processor cycle counts and the server is sing-box or an older Xray, `security: "zero"` brings the former behaviour back.

`packet_encoding` and `multiplex` go over the same connection and need no change.

## Code

`NewOutbound` in `protocol/vmess/outbound.go`: the substitution of `auto` is removed, the place is marked `// lx:begin SPEC 215`. It is the only place in the tree that puts `zero` in. One upstream file is touched, on both lines.

## Acceptance

1. Servers: Xray v26.12.22 and v26.6.27, sing-box `v1.14.12-lx.63` and `v1.15.0-lx.1-rc.16`. Layers: TLS, REALITY, `ws` and `grpc` with TLS, plain TCP. `auto` and an absent `security` pass everywhere: 16 MB down and up with a checksum, a protocol where the server speaks first, UDP.
2. Explicit `zero` and `none` pass on Xray v26.6.27 and on both sing-box servers.
3. With TLS on all four servers: `aes-128-gcm`, `chacha20-poly1305`, `packet_encoding: "xudp"`, `global_padding`, `authenticated_length`, all three together. On sing-box also `packetaddr` and `multiplex` over `h2mux`, `smux`, `yamux`.
4. The released `v1.14.12-lx.63` and `v1.15.0-lx.1-rc.16` fail on Xray v26.12.22 with `auto` in every layer with TLS.
5. The package test `TestOutboundSecurityLx` in lx-ci on both lines.

## Removal condition

Upstream stops turning `auto` into `zero` under TLS. On a merge check that the substitution has not come back into `NewOutbound`; the test catches it.
