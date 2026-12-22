# TASKS: 104 — XHTTP_HTTP_VERSION_PARITY

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Order — per [PLAN.md](PLAN.md): spec → docs → implementation → tests and stand.

## 1. Spec

- [x] 1.1 SPEC.md, PLAN.md, TASKS.md; research of Xray @ `60e2a0c5` and mihomo @ `8d57a8c5`
- [x] 1.2 Row 104 in the "Tasks of the feature" table of FEATURE 002, status O
- [x] 1.3 Decisions on SPEC §10 (BBR, default HTTP/2 ALPN, HTTP/2 keep-alive, HTTP/1.1 without TLS) are recorded in the SPEC

## 2. Docs

- [x] 2.1 FEATURE 002: "HTTP version", modes, build, rules and guarantees, boundaries, `h_keep_alive_period`
- [x] 2.2 `docs-lx/protocols-transports.md` and `.ru.md`: the HTTP version subsection, troubleshooting, the `alpn: ["h3"]` example, `h_keep_alive_period`
- [x] 2.3 [Task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md): `URL_PARSING.md` §6, `PARAM_MAP.md` (`alpn`), `IMPLEMENTATION_REPORT.md` item 2

## 3. Implementation

- [x] 3.1 `common/tls/utls_client_std_lx.go` (`with_utls`): `lxSTDConfig()`
- [x] 3.2 `common/tls/std_config_quic_lx.go`: `STDConfigForQUIC` (kTLS, ECH, uTLS)
- [x] 3.3 `transport/v2rayxhttp/http_version.go`: `decideHTTPVersion`, ALPN of a REALITY node
- [x] 3.4 `transport/v2rayxhttp/http1.go`: `http1XmuxConn`
- [x] 3.5 `transport/v2rayxhttp/http3.go` + `http3_stub.go`: `http3XmuxConn`, `newHTTP3Transport`, `hideQUICError`
- [x] 3.6 `client.go`: version branches, warnings, the version debug line
- [x] 3.7 `conn.go`: `request.Close` for HTTP/1.1, `hideTransportError` at six points
- [x] 3.8 Building the package with the tags `with_xhttp,with_quic,with_utls` and without tags

## 4. Tests and stand

- [x] 4.1 Unit tests: `http_version_test.go`, `http1_test.go`, `http3_test.go`, `std_config_quic_test.go`
- [x] 4.2 `go test -tags with_xhttp,with_quic,with_utls -ldflags "-checklinkname=0" ./transport/v2rayxhttp/`
- [x] 4.3 The `lx-test/xhttp_h3/` stand: Xray h3 on loopback, the config of reporter #25; `packet-up`, `stream-up`, `stream-one` — one run each
- [x] 4.4 IMPLEMENTATION_REPORT.md; status I in the SPEC and in FEATURE 002
- [ ] 4.5 A run on Android through LxBox — the owner's
