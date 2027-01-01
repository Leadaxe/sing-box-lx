# SPEC: 217 — CERTIFICATE_SHA256_114

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — a temporary port of an upstream 1.15 field to the 1.14 line |
| Status | I (implemented) — on the branch `lx-cert-sha256`, not released ([HISTORY.md](HISTORY.md)) |
| Build tag | none: without the field in the config nothing changes, except two error texts (below) |
| Upstream | [`da47aa9483`](https://github.com/SagerNet/sing-box/commit/da47aa9483) «Add full certificate SHA-256 pinning for TLS», 2026-09-22 |

## Problem

Panels put `pinnedPeerCertSha256` into the Xray JSON of XHTTP and hysteria2 servers with a self-signed certificate. In sing-box the same check is `tls.certificate_sha256`, and it is there only since 1.15. On 1.14 a config with it does not load, while the launcher ships 1.14 by default.

## Rule

1. `tls.certificate_sha256` of an outbound is a string or a list: SHA-256 of the server certificate in DER, in base64.
2. If the hash of the certificate the server presented equals one of the values, the server is accepted: its chain, name and expiry are not checked.
3. If none matches, the connection fails: `unrecognized peer certificate: sha256 …, public key sha256 …`. The text holds the values the server really has. XHTTP over h3 does not log it: its QUIC errors read as an ordinary close ([SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)), so it is with every certificate error there.
4. Together with `certificate_public_key_sha256` a match of either is enough.
5. Together with `certificate` or `certificate_path` it is a load error: `certificate_sha256 or certificate_public_key_sha256 is conflict with certificate or certificate_path`.

The name, the format, the behavior and the texts are those of 1.15. The texts of points 3 and 5 are now used for `certificate_public_key_sha256` alone too, as in 1.15.

## Where it applies

| Where | 1.14 | 1.15 |
|---|---|---|
| The Go TLS client and uTLS: trojan, vless, vmess, XHTTP h2 and the rest over TCP | checked | checked |
| QUIC: hysteria2, tuic, XHTTP h3 and the rest | checked | checked |
| `engine: "apple"` and `"windows"`, the Apple HTTP engine | load error | checked |
| `naive` | load error | load error |
| `masque` | load error | this outbound is not there |
| REALITY | ignored: the server is recognised by its REALITY key | the same |

The load errors are a decision of this task: a pin the core does not check must not look as if it worked. `naive` refuses `certificate_public_key_sha256` the same way on both lines: Chromium's network stack checks the certificate there, and neither pin reaches it. The engines are not ported because that takes six more upstream files, two of them in Objective-C.

The server-side `client_certificate_sha256` is not ported.

## Why it passes CONSTITUTION §3.1

- **(a1)** The launcher needs it: subscriptions with `pinnedPeerCertSha256`.
- **(a2)** Upstream gives the field in 1.15, not in `stable`. The port is temporary; the removal condition is below.
- **(a3)** Five upstream files are touched, all by inserts marked `// lx: SPEC 217`: `option/tls.go` (1 line), `common/tls/std_client.go` (3), `common/tls/utls_client.go` (3), `common/tls/system_client.go` (3), `protocol/naive/outbound.go` (6). The function itself is in our file `common/tls/pinned_certificate_lx.go`.

**Removal condition:** `upstream/stable` has `VerifyPinnedCertificate`, that is the move of the base to 1.15. Take upstream's version of the first four files and of `common/tls/pinned_certificate_test.go`, delete `pinned_certificate_lx.go`: until it is deleted the build stops on the double definition. Decide on the line in `naive` then.

## Tests

- `common/tls/pinned_certificate_test.go` — the client half of upstream's file.
- `common/tls/pinned_certificate_lx_test.go` — both clients: a string and a list read from JSON, another name, an expired certificate, a wrong pin, no pin; the load errors.
- `lx-test/initerr/naive_certificate_sha256_lx_test.go`, `protocol/masque/certificate_sha256_lx_test.go` — the load errors of these outbounds.

All of them run in `lx-ci`. The runs against live servers are in [HISTORY.md](HISTORY.md).
