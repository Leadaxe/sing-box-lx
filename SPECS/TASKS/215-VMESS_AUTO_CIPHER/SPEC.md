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

1. Under TLS and REALITY `auto` and an absent `security` mean a real cipher, picked as Xray's client picks it: `aes-128-gcm` where the processor accelerates AES-GCM, `chacha20-poly1305` where it does not. The signs are AES, PCLMULQDQ, SSE4.1 and SSSE3 on amd64, AES and PMULL on arm64. On the other architectures the choice is that of `sing-vmess`: `aes-128-gcm` on s390x, `chacha20-poly1305` on the rest.
   Without TLS `auto` is as in upstream: `sing-vmess` goes by the architecture alone.
2. `zero` and `none` set in the config are used as they are. An Xray server since v26.7.11 does not accept them; older ones and sing-box do.
3. An explicit `aes-128-gcm` or `chacha20-poly1305` works as before.

A server learns the cipher from the request, so nothing has to be changed on it.

## What else changes for nodes with `auto` and TLS

- `global_padding` and `authenticated_length` take effect: `zero` ignored them.
- The body is encrypted twice, by VMess and by TLS, and that costs speed, most of all on devices without AES in the processor: a Raspberry Pi 4, some routers. The way around it is `security: "zero"`, the former behaviour, if the server takes it: sing-box or Xray older than v26.7.11.

The speed of the VMess layer alone on one core of the server processors in GitHub Actions:

| Cipher | amd64 | arm64 |
|---|---|---|
| `aes-128-gcm`, AES in the processor | 4.7–5.4 GB/s | 3.3–3.5 GB/s |
| `chacha20-poly1305` | 1.9–2.0 GB/s | 0.74–0.76 GB/s |
| `aes-128-gcm` in software | 0.09 GB/s | 0.08 GB/s |

The last line is why the choice goes by the processor. Not measured on a router.

`packet_encoding` and `multiplex` go over the same connection and need no change.

## Code

One upstream file is touched, one line on both lines: in `NewOutbound` (`protocol/vmess/outbound.go`) `"zero"` gave way to `autoSecurityLx()`, marked `// lx: SPEC 215`. It was the only place in the tree that put `zero` in. The choice is in `outbound_security_lx.go`, the signs come from `golang.org/x/sys/cpu`. It reads them on arm64 under Linux, Android, Windows, macOS, iOS and the BSDs; where it does not, the choice is left to `sing-vmess`.

Android on arm64 has one more condition, in `outbound_security_android_lx.go`. Go takes the signs from the auxiliary vector. A library in an app has to read it from `/proc/self/auxv`, and the system may deny that. Then Go's AES-GCM works in software though the processor has AES, while `x/sys/cpu` asks the processor directly and answers yes. So on Android `aes-128-gcm` is taken only when Go itself sees AES and PMULL (`internal/cpu.HWCap`). Xray has no such check.

## Acceptance

1. Servers: Xray v26.12.22 and v26.6.27, sing-box `v1.14.12-lx.63` and `v1.15.0-lx.1-rc.16`. Layers: TLS, REALITY, `ws` and `grpc` with TLS, plain TCP. `auto` and an absent `security` pass everywhere: 16 MB down and up with a checksum, a protocol where the server speaks first, UDP.
2. Explicit `zero` and `none` pass on Xray v26.6.27 and on both sing-box servers.
3. With TLS on all four servers: `aes-128-gcm`, `chacha20-poly1305`, `packet_encoding: "xudp"`, `global_padding`, `authenticated_length`, all three together. On sing-box also `packetaddr` and `multiplex` over `h2mux`, `smux`, `yamux`.
4. The released `v1.14.12-lx.63` and `v1.15.0-lx.1-rc.16` fail on Xray v26.12.22 with `auto` in every layer with TLS.
5. Xray v26.12.22 with TLS and REALITY on a build that sees AES and on the same build with AES switched off (`GODEBUG=cpu.aes=off`): `auto` and an absent `security` pass with either cipher.
6. The package tests `TestOutboundSecurityLx` and `TestAutoSecurityLx` in lx-ci on both lines; the second goes through the platforms and signs by hand.

Not checked: a device without AES and an Android app.

## Removal condition

Upstream stops turning `auto` into `zero` under TLS. On a merge check that `"zero"` has not come back into `NewOutbound`; the test catches it. When Go is updated, check that `internal/cpu.HWCap` is still open for linkname; a build for Android catches it.
