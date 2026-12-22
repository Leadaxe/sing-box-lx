# SPEC: 027 — UTLS_OVER_QUIC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [RESEARCH](../../FEATURES/011-RESEARCH/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (question/research) |
| Status | C (complete) |

**The symptom (user-facing).** A `hysteria2` or `tuic` outbound with
`tls.utls.enabled: true` passes `NewOutbound` at startup but does not establish a single
connection: the QUIC handshake fails with `unsupported usage for uTLS`. The config is valid
and the error is not fatal, so the validator does not catch it. Such nodes arrive in bulk from
public subscriptions made for Xray, where `fp=chrome` is set on every node, including hy2/tuic.

**The subject of the spec is an audit with no implementation.** It shows why the uTLS
ClientHello fingerprint (`tls.utls.fingerprint`, `fp=chrome`) is unreachable over QUIC
protocols (`hysteria2`, `tuic`) on the fork's dependencies and why the full fix is deferred.

**Dependency versions at the time of the audit** (`go list -m`):

| Module | Version |
|--------|--------|
| `github.com/metacubex/utls` | `v1.8.4` |
| `github.com/sagernet/quic-go` | `v0.59.0-sing-box-mod.4` |
| `github.com/sagernet/sing-quic` | `v0.6.4-0.20260709034545-e23afe1172dc` |

All the anchor lines below were checked line by line against these versions (module cache) and
the fork's sources. The method: manual `grep`+`read` and an independent adversarial
verification by a multi-agent workflow (10 agents); the verdicts agreed.

## Contents

- [1. The failure mechanism: the TLS selection path for QUIC](#1-the-failure-mechanism-the-tls-selection-path-for-quic)
- [2. Why forking `sing-quic` / the protocols is not enough: `quic-go` is nailed to `crypto/tls`](#2-why-forking-sing-quic--the-protocols-is-not-enough-quic-go-is-nailed-to-cryptotls)
- [3. The second blocker: `metacubex/utls@v1.8.4` cannot do a QUIC fingerprint](#3-the-second-blocker-metacubexutlsv184-cannot-do-a-quic-fingerprint)
- [4. Precedent: Xray-core does not solve this task either](#4-precedent-xray-core-does-not-solve-this-task-either)
- [5. Conclusion and status](#5-conclusion-and-status)
- [Appendix: register of anchor lines](#appendix-register-of-anchor-lines)

---

## 1. The failure mechanism: the TLS selection path for QUIC

**The choice of the client TLS config** is `common/tls/client.go:103-108`
(`NewClientWithOptions`): with `options.UTLS.Enabled` a
`UTLSClientConfig` is created (`newUTLSClient`). uTLS returns a valid config object,
so `NewOutbound` does not fail.

**The TLS construction points in the QUIC protocols** (one occurrence each):

- `protocol/hysteria2/outbound.go:57` — `tls.NewClient(...)` → saved in
  `hysteria2.ClientOptions.TLSConfig` (`:141`).
- `protocol/tuic/outbound.go:47` — `tls.NewClient(...)` → into
  `tuic.ClientOptions.TLSConfig` (`:72`).

Both points only store the config, there is no error here. The connection fails later, at dial.

**The QUIC path in `sing-quic`** — `qtls/quic.go` (the package is declared as `package qtls`,
`quic.go:1`), the functions `Dial`/`DialEarly`/`CreateTransport`. The structure of each:

```go
if quicTLSConfig, isQUICConfig := config.(Config); isQUICConfig {
    // native QUIC path — calls config.Dial / .CreateTransport
    return quicTLSConfig.Dial(...)
}
tlsConfig, err := config.STDConfig()   // fallback
if err != nil { return nil, err }
quic.Dial(ctx, conn, addr, tlsConfig, quicConfig)
```

The cast is written as `config.(Config)` at `sing-quic/quic.go:92` (`Dial`), `:106`
(`DialEarly`), `:121` (`CreateTransport`). `Config` is the interface from
`sing-quic/quic.go:26` with the methods `Dial` / `DialEarly` / `CreateTransport`.

**The `isQUICConfig` branch is dead for all of the fork's client TLS configs.**
The base interface `aTLS.Config` (`sing/common/tls/config.go`) does not contain the methods
`Dial`/`DialEarly`/`CreateTransport`, so its implementers structurally cannot
satisfy `qtls.Config`. A search for a `CreateTransport` method receiver across the whole
module cache — empty. No config in `common/tls/` implements `qtls.Config`:
neither `STDClientConfig`, nor `UTLSClientConfig`, nor `RealityClientConfig`. So QUIC
goes through the `config.STDConfig()` fallback for all of them:

| Config | `STDConfig()` | Result over QUIC |
|--------|---------------|------------------|
| `STDClientConfig` | a valid `*crypto/tls.Config` | works |
| `UTLSClientConfig` | `unsupported usage for uTLS` (`utls_client.go:82`) | fails on dial |
| `RealityClientConfig` | `unsupported usage for reality` (`reality_client.go:127`) | fails on dial |

Plain TLS over QUIC works, uTLS does not. `STDConfig()` returns an error, not a stub: uTLS
replaces the standard ClientHello with a browser one (a browser parrot), while
`http3.Transport` / `quic.DialEarly` accept only a `*crypto/tls.Config`, which cannot
express such a replacement. If a plain `*tls.Config` is handed there, the node connects with
the default Go ClientHello and silently loses the fingerprint — for anti-DPI that is worse
than an explicit failure.

Reality over QUIC does not work in the fork for the same reason: `STDConfig()` returns an
error too. The escape hatch `config.(qtls.Config)` is code without a single implementer.

---

## 2. Why forking `sing-quic` / the protocols is not enough: `quic-go` is nailed to `crypto/tls`

Even if `UTLSClientConfig` implemented `qtls.Config`, each of its methods must
return a `*quic.Conn`, and it is created only by `quic.Dial`/`DialEarly`, which
internally hard-construct the standard TLS:

- `sagernet/quic-go` `internal/handshake/crypto_setup.go:30` —
  `conn *tls.QUICConn` (a concrete `crypto/tls` type, not an interface).
- `crypto_setup.go:95` — `cs.conn = tls.QUICClient(&tls.QUICConfig{...})`,
  the only client constructor (the server `tls.QUICServer` is at `:130`).
- The public quic-go API (`Dial`, `DialEarly`) accepts only a
  `*crypto/tls.Config`; neither `quic.Config` nor `quic.Transport` has a field/hook
  for replacing the ClientHello. A grep over the module for `utls|ClientHelloSpec|fingerprint` —
  zero matches. There is no injection hook.

**The level-2 conclusion:** implementing `qtls.Config` in `common/tls` is necessary but not
sufficient. Masquerading requires a fork of `sagernet/quic-go`:
abstract `conn` behind an interface so that the uTLS
QUIC state machine (`UQUICConn`) can be plugged in. The fork already has a pattern for such a carry —
`replace github.com/sagernet/wireguard-go => ./submodules/wireguard-go`
(`go.mod`, the AmneziaWG discipline).

---

## 3. The second blocker: `metacubex/utls@v1.8.4` cannot do a QUIC fingerprint

A fork of `quic-go` alone does not give a working fix: the second blocker is in uTLS itself.

**Level 3a — any browser fingerprint goes through the preset path, where
the transport parameters are not written.**

- `metacubex/utls` `u_conn.go:109` — a binary fork
  `if uconn.ClientHelloID == HelloGolang`. Everything except `HelloGolang` falls into
  `else` → `applyPresetByID(uconn.ClientHelloID)` (`u_conn.go:129`) → `ApplyPreset`
  → `makeClientHelloForApplyPreset`. Any named fingerprint
  (`chrome`, `firefox`, …) takes the preset path. The only path without a preset is
  `HelloGolang`, i.e. the standard Go hello (the feature is absent).
- In the preset path the injection of the QUIC transport parameters is commented out by the
  utls authors themselves: `u_handshake_client.go:324` — the header
  `// [UTLS] We don't need this, since it is not ready yet`;
  `u_handshake_client.go:333` — `// \thello.quicTransportParameters = p`
  (the assignment under `//`).
- The only active assignment `hello.quicTransportParameters = p` is
  `handshake_client.go:210`, inside `makeClientHello` (`u_conn.go:116`,
  the Golang path; and also `u_conn.go:569` — ECH-inner in `MarshalClientHello`).
  The preset path does not reach it.
- No named preset carries a `QUICTransportParametersExtension`: in
  `u_parrots.go`/`u_common.go` there are zero instances (the type and constructor live
  only in `u_tls_extensions.go`, the application in `u_quic.go:171` is commented out).

**Level 3b — even a manual preset parameter carries a hardcoded SCID.** The machinery
of preset transport params (`u_quic_transport_parameters.go`) builds the parameters from
fixed values (a test vector:
`InitialSourceConnectionID([]byte{0x53,0xf0,0xb2})`). quic-go generates its own SCID
per connection. RFC 9000 §7.3 requires that `initial_source_connection_id` in the
TLS parameters match the SCID from the Initial packet — a mismatch = a fatal
`TRANSPORT_PARAMETER_ERROR`. There is nowhere to feed quic-go's runtime SCID into a preset hello.

**Mandatory by the RFC.** RFC 9001 §8.2: "Endpoints **MUST** send the
`quic_transport_parameters` extension" — the ClientHello is explicitly named as the carrier;
a recipient without the extension MUST close the connection (`missing_extension`).

**The result:** on `metacubex/utls@v1.8.4` there is no path that gives at once
(a) a browser fingerprint and (b) valid per-connection QUIC transport
parameters. A browser-fingerprinted QUIC hello from such a fork would reach the server
without the mandatory extension, and the server would reject it: the outcome is the same as
without the fork.

For this reason `refraction-networking/uquic` forks both utls and the QUIC packet layer: it
rewrites the preset builder to inject live transport params and the Initial packet layer.

---

## 4. Precedent: Xray-core does not solve this task either

Checked against the `XTLS/Xray-core` sources (web + raw sources):

- **TUIC** is absent in Xray-core — it is a sing-box protocol. `fp=chrome` on a
  tuic node in an "xray subscription" is a parameter that Xray itself never executes.
- **Hysteria2** was added natively (early 2026, v26.3.27, PR #5679) — but uTLS is not applied
  to its QUIC handshake (`transport/internet/hysteria/dialer.go`:
  plain `crypto/tls` + `apernet/quic-go`; a grep for `utls|fingerprint|UClient` —
  empty).
- uTLS in Xray (`transport/internet/tls/tls.go` `UClient`) accepts only a
  `net.Conn` (TCP). XHTTP-over-h3 hands quic-go a standard `*tls.Config`;
  the fingerprint branch does not go there. The old separate `quic` transport was removed in
  v24.9.7.
- For censorship circumvention over QUIC Xray has other mechanisms (XHTTP-behind-CDN,
  Hysteria2 Salamander/finalmask); forging a browser ClientHello is not among them. Browser
  masquerading is done by the out-of-process Browser Dialer, and it is TCP-only.

The audit found no proxy core that has forked `quic-go`+`utls` for uTLS-over-QUIC.

---

## 5. Conclusion and status

**A uTLS fingerprint over QUIC is unreachable on the dependencies in the table above.** Three
blockers, each confirmed line by line:

1. No client TLS config of the fork implements `qtls.Config` → QUIC goes
   through `STDConfig()`, and `UTLSClientConfig.STDConfig()` is an error (§1).
2. Even with an implementation of `qtls.Config`, `sagernet/quic-go` is nailed to `crypto/tls`
   with no ClientHello injection hook → a quic-go fork is needed (§2).
3. `metacubex/utls@v1.8.4` does not write the
   `quic_transport_parameters` that RFC 9001 §8.2 requires, on the preset path (= on any browser
   fingerprint) — the authors disabled it as "not ready yet" (§3).

**The full fix** needs a fork of two foreign modules (`quic-go` + `utls`, or a move to
`refraction-networking/uquic`) and work on the Initial packet layer. It changes the set of the
fork's dependencies, and Xray has no such solution either. Deferred, out of the scope of this
spec.

**A recommendation for handling the symptom** (also outside the implementation of this Q spec, as
a separate small task): a near-term fail-fast — replace the opaque dial-time
error with a refusal that names the reason at `NewOutbound` (`hysteria2/outbound.go:57`,
`tuic/outbound.go:47`) for `utls.enabled`/`reality.enabled` over QUIC; on the
LxBox side — stop emitting `fp` for hy2/tuic (such a node never
connects). A silent fallback to std TLS is forbidden: a Go hello instead of the requested
Chrome exposes the client to a traffic classifier, and the user does not learn about it.

---

## Appendix: register of anchor lines

| Fact | File:line | Module |
|------|-------------|--------|
| The HelloGolang / preset fork | `u_conn.go:109` | metacubex/utls v1.8.4 |
| `applyPresetByID` | `u_conn.go:129` | metacubex/utls |
| The commented-out "not ready yet" header | `u_handshake_client.go:324` | metacubex/utls |
| The commented-out TP assignment | `u_handshake_client.go:333` | metacubex/utls |
| The only active TP assignment | `handshake_client.go:210` | metacubex/utls |
| `makeClientHello` calls (Golang + ECH-inner) | `u_conn.go:116`, `:569` | metacubex/utls |
| `QUICTransportParametersExtension` in presets | 0 in `u_parrots.go`/`u_common.go` | metacubex/utls |
| `conn *tls.QUICConn` (a concrete type) | `crypto_setup.go:30` | sagernet/quic-go |
| the `tls.QUICClient(...)` constructor | `crypto_setup.go:95` | sagernet/quic-go |
| `reality` STDConfig error | `reality_client.go:127` | sing-box-lx |
| `uTLS` STDConfig error | `utls_client.go:82` | sing-box-lx |
| the `qtls.Config` cast `config.(Config)` | `quic.go:92,106,121` | sagernet/sing-quic |
| `package qtls` | `quic.go:1` | sagernet/sing-quic |
| `tls.NewClient` hysteria2 | `hysteria2/outbound.go:57` | sing-box-lx |
| `tls.NewClient` tuic | `tuic/outbound.go:47` | sing-box-lx |
| RFC — TPs are mandatory in the ClientHello | RFC 9001 §8.2 (MUST) | — |
