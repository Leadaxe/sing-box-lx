# SPEC 032 — VLESS Encryption (`mlkem768x25519plus`), client

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [VLESS_ENCRYPTION](../../FEATURES/012-VLESS_ENCRYPTION/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) — implemented and **device-verified** |
| Branch | `lx` |
| Build tag | none new (the VLESS core is always built) |
| Related | [[SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT]] · [[SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION]] · [[SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES]] |

## 1. Problem

A config with the `encryption` field of a VLESS outbound does not work:

```json
{ "type": "vless", "uuid": "…", "flow": "xtls-rprx-vision",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64>",
  "tls": { "enabled": true, "reality": { "enabled": true, "public_key": "…" } } }
```

The gap is on three layers at once:

| Layer | File | What exists | What is missing |
|------|------|----------|----------|
| Config schema | `option/vless.go` | `uuid`, `flow`, `network`, tls, `multiplex`, `transport`, `packet_encoding` | the `encryption` field — the decoder is strict, the config is rejected before start |
| VLESS client | `protocol/vless/outbound.go:89` | `vless.NewClient(uuid, flow, logger)` | a parameter for the encryption layer |
| Protocol | `sing-vmess` (external, `go.mod:58`) | `Request` = `version(0)+uuid+addons+cmd+addr` | the layer itself: neither a handshake nor an AEAD wrapper |

**Consequence for the user:** such configs do not come up either with us or in any
other sing-box-based client (Karing included) — it is not a parsing bug in the app.
Compatible today are Xray-core (the reference) and mihomo. Upstream has not implemented it: the request
[SagerNet/sing-box#4179](https://github.com/SagerNet/sing-box/issues/4179) was deleted,
there is no public commitment. The server-side workaround is a separate inbound with
`"decryption": "none"`.

**Do not confuse with REALITY.** The layer lives **inside** VLESS, under the transport and independent
of TLS. `encryption` and REALITY combine, but they are different mechanisms; the PQ features
of REALITY itself are moved to §7 and are out of scope.

The goal is to accept `encryption` configs on a par with Xray/mihomo.

## 2. Architecture (how it will be built)

### 2.1 The string format and the parser — a new package `common/vlessenc/`

```
mlkem768x25519plus.<appearance>.<0rtt|1rtt>[.<padding>][.<delay>].<key>[.<key>…]
```

| Segment | Values | Meaning |
|---------|----------|-------|
| handshake | `mlkem768x25519plus` (the only one) | must match the server |
| appearance | `native` \| `xorpub` \| `random` | the look on the wire: AEAD headers like TLSv1.3 / XOR by public keys / fully random (only the 5-byte headers are XORed) |
| rtt | `0rtt` \| `1rtt` | ticket reuse vs always a full handshake |
| padding, delay | `100-111-1111.75-0-111.50-0-3333` | blocks `probability-from-to`; **1-RTT only** |
| key | base64 | the server's public parameter (`xray x25519` or `xray mlkem768`) |

`ParseClientSpec(string) (*ClientSpec, error)`; empty or `none` → the layer is off.
A parse error = a config error on `check`/start naming the segment — fail-fast on the
model of [[SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION]], not a runtime crash.

Take the format from the **current** Project X docs: after the merge it changed (padding
moved to `probability-from-to` in v25.8.31), the PR text already diverges from reality.

### 2.2 The handshake — a `net.Conn` wrapper between the transport and `vless.Client`

Five messages; `unitedKey` combines `pfsKey` (forward-secret, ML-KEM-768 +
X25519) and `nfsKey` (from the configuration password):

1. **Client Hello** — the length under `nfsKey`, the PFS public key, padding
2. **Server Hello** — the PFS key under `nfsKey`, the ticket under `unitedKey`
3. **Ticket Hello** — the length/ticket under `nfsKey`, the inner VLESS under `unitedKey`
4. **Server Random** — 16 random bytes + the inner VLESS under `unitedKey`
5. **0-RTT** — steps 1–2 are skipped using a cached ticket

The insertion point is `protocol/vless/outbound.go`: the wrapper goes **above** the transport/TLS
and **below** `vless.Client`, which stays untouched. The ticket cache is per process,
keyed by (server, password), TTL from Server Hello; there is no persistence.

**Crypto primitives — stdlib:** `crypto/mlkem` (Go 1.24) + `crypto/ecdh`. Our `go.mod`
is `go 1.24.7`, no external dependencies are required. With Vision the layer does not re-encrypt an already
encrypted TLSv1.3 payload.

### 2.3 Config schema

`option.VLESSOutboundOptions`: one field `Encryption string json:"encryption,omitempty"`.
Absent → the current behaviour byte for byte.

## 3. Upstream touch zone

- `option/vless.go`, `protocol/vless/outbound.go` — **2 files, +1 field and an insertion
  of the wrapper**; the rest is in the isolated `common/vlessenc/` (lx-owned). So an upstream
  merge of this feature would conflict in two lines, not in the crypto code.
- `sing-vmess` is **not touched** — the layer is outside it.
- The inbound (`decryption`) is out of scope: the fork is client-focused (issue
  [#5](https://github.com/Leadaxe/sing-box-lx/issues/5) closed as not planned).

## 4. Acceptance criteria

1. `check` accepts `encryption: "mlkem768x25519plus.native.0rtt.<key>"`; broken strings
   give an error naming the segment.
2. Parser units on strings from the Project X docs and the mihomo wiki, including negative ones.
3. **A live Xray server** with `decryption: "mlkem768x25519plus.native.600s.<key>"`:
   handshake + DNS + HTTPS + download (the main criterion, on a stand).
4. Both modes: `1rtt` with padding and `0rtt` with a reconnect by ticket.
5. All three appearances: `native`, `xorpub`, `random`.
6. The combination with REALITY + Vision + XHTTP ([[SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT]]) carries traffic.
7. Regression: configs without `encryption` did not change behaviour.
8. `gofmt -l` is clean on the lx files, `lx-check` is green.

## 5. Size estimate

| Layer | Files | Nature | LOC |
|------|-------|----------|-----|
| Config schema | `option/vless.go` | +1 field | ~5 |
| Spec-string parser | `common/vlessenc/spec.go` | segments + validation, mechanical from the docs | ~120–180 |
| **Handshake** | `common/vlessenc/client.go` | **a new mechanism** — 5 messages, HKDF, AEAD, padding, the exact wire format | ~300–450 |
| Ticket cache | `common/vlessenc/ticket.go` | map + TTL | ~40–60 |
| Insertion | `protocol/vless/outbound.go` | a conn wrapper | ~20–30 |
| Tests | `common/vlessenc/*_test.go` | parse + handshake vectors | ~150–250 |

**Total ~650–1000 LOC.** The risk is concentrated in §2.2: a mistake in the HKDF order or in
the padding gives "silently does not connect" with no diagnostics. The parser and config are cheap and
predictable. Hence the order of work: parser+config in one pass, the handshake with a
stand — a separate, main one.

## 6. Open questions — closed

All three were resolved during implementation (2026-08-01):

- **The reference.** There was no need to debug blind: the layer is already implemented in the fork
  `starifly/sing-box` (`protocol/vless/encryption`, 948 LOC for client+server) —
  the very core of NekoBox+ that brings up these nodes in the field. The client part
  was ported from there rather than written from scratch, so the risk of §5 ("a mistake in the order of
  HKDF gives silently does not connect") is practically removed.
- **The licence.** The question fell away with the change of source: `starifly/sing-box` is
  the same GPL-3.0 and the same upstream base as ours. Borrowing within one
  licence; the origin is marked in the headers of the ported files.
- **Priority.** The case is reproducible and not hypothetical: 8 nodes of the owner's working
  subscription require this layer. The symptom — the WS upgrade passes, then the
  server drops the connection; the log is empty. The diagnosis is confirmed by a dump of the
  NekoBox+ configuration (`sager_net.db`), where the same servers have
  `mlkem768x25519plus.native.0rtt.<ML-KEM-768 key>`.

## 7. Out of scope

- The server side (`decryption`).
- Other handshake methods — no others exist yet.
- A persistent ticket cache between runs.
- **The PQ features of REALITY itself** — a separate zone, not needed for this task:
  - `mldsa65Verify` is not in the schema (`option/tls.go:243` — three fields). But a server with
    `mldsa65Seed` is **not rejected** by our client: by Xray's design a client without
    `mldsa65Verify` connects, merely skipping the extra check. Implementation runs into
    the absence of `crypto/mldsa` in the stdlib → an external crypto dependency, the owner's decision.
  - `X25519MLKEM768` is cut from the ClientHello (`common/tls/reality_client.go:148-158`)
    **on purpose**: the REALITY auth key is derived strictly from the classical X25519
    `KeyShareKeys.Ecdhe`, and removing the filter without branching on `ServerHello.ServerShare.Group`
    breaks authentication. The price is a divergence from real Chrome (a fingerprint risk).

  Start a separate spec only if a real case appears.

## 8. Sources

- PR [XTLS/Xray-core#5067](https://github.com/XTLS/Xray-core/pull/5067) — the mechanism,
  wire format, `proxy/vless/encryption/{client,server}.go`; merged 2025-08-28
- [Project X — VLESS outbound](https://xtls.github.io/en/config/outbounds/vless.html) —
  docs of the `encryption` field, `xray vlessenc`/`x25519`/`mlkem768`
- [mihomo — VLESS](https://wiki.metacubex.one/en/config/proxies/vless/) — a second
  independent client, confirms the format
- Xray-core [v25.8.31](https://newreleases.io/project/github/XTLS/Xray-core/release/v25.8.31) —
  padding moved to `probability-from-to`
- PR [XTLS/Xray-core#4915](https://github.com/XTLS/Xray-core/pull/4915) and the
  [REALITY docs](https://xtls.github.io/en/config/transports/reality.html) — §7, ML-DSA-65
