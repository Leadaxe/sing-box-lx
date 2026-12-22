# PLAN: 104 — XHTTP_HTTP_VERSION_PARITY

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

The contract is [SPEC.md](SPEC.md). The order of work was set by the owner: spec → docs → the whole implementation → tests and stand. Tests are not interleaved with the implementation.

## Stage 1. Spec

`SPEC.md`, this plan, `TASKS.md`; row 104 in the "Tasks of the feature" table of FEATURE 002.

## Stage 2. Docs (before code)

| File | What changes |
|------|--------------|
| `SPECS/FEATURES/002-XHTTP/FEATURE.md` | A new subsection "HTTP version" in "Controlled parameters": the table of SPEC §5.1 (inputs — `tls.alpn`, REALITY, presence of TLS; no new keys). In "Modes": `auto` on HTTP/1.1 and HTTP/3 → `packet-up`. In "Build": HTTP/3 needs `with_quic`, without it a config with `alpn: ["h3"]` is rejected. In "Rules and guarantees": the uTLS fingerprint is not applied on HTTP/3 (a warning), REALITY is always HTTP/2, without TLS — HTTP/1.1 (was h2c), HTTP/3 goes over UDP through the same detour. In "Boundaries": `downloadSettings`, `quicParams`, ECH on HTTP/3. `h_keep_alive_period` in the `xmux` table: applies to HTTP/2 and HTTP/3, defaults by version |
| `docs-lx/protocols-transports.md`, `.ru.md` | §1: a new subsection "HTTP version" with the same table and warnings; a row in "Troubleshooting" (a node with `alpn: ["h3"]` does not come up → the detour has no UDP / UDP is cut on the path); an example of VLESS + XHTTP + TLS `alpn: ["h3"]`; `h_keep_alive_period` in §1.7 |
| `SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/URL_PARSING.md` | §6: the "HTTP/3" item is rewritten — `alpn=h3` is mapped as is and works (build with `with_quic`); `alpn=http/1.1` gives HTTP/1.1 |
| `SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/PARAM_MAP.md` | the `alpn` row (from `tlsSettings`/`extra`) → `tls.alpn`, with the version selection rule and a link to SPEC 104 |
| `SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/IMPLEMENTATION_REPORT.md` | "Remaining gaps" item 2 → a link "closed by SPEC 104" |

## Stage 3. Implementation

### Files

| File | Tag | Contents |
|------|-----|----------|
| `transport/v2rayxhttp/http_version.go` | — | `httpVersion` (`1.1`/`2`/`3`); `decideHTTPVersion(tlsConfig tls.Config, reality bool) httpVersion` per SPEC §3.1 (REALITY — the existing `tlsConfigIsReality`); the ALPN check of a REALITY node (§4 item 11) |
| `transport/v2rayxhttp/client.go` | — | in `NewClient`: version selection; `newTransport` branches for 1.1/2/3 instead of the single h2 branch; for REALITY/HTTP/2 — the old `SetNextProtos(h2)` logic when ALPN is empty; a debug line with the version; the warnings of SPEC §6. The `http`/`https` scheme in the URL — as now (HTTP/3 is always `https`) |
| `transport/v2rayxhttp/http1.go` | — | `http1XmuxConn`: `*http.Transport` (`ForceAttemptHTTP2: false`, empty `TLSNextProto` map, `IdleConnTimeout` 300 s; `DialContext` → `N.Dialer` TCP without TLS, `DialTLSContext` → `tls.NewDialer`); `Close()` → `CloseIdleConnections` + a flag; `IsClosed()` — the flag |
| `transport/v2rayxhttp/conn.go` | — | `request.Close = true` on the download GET and on requests with a streaming body, when the transport is HTTP/1.1 (the marker is a field in `Client`); replacing six calls of `badh2.HideStreamError` with the package-level `hideTransportError` (`badh2` first, then the HTTP/3 hook) |
| `transport/v2rayxhttp/http3.go` | `with_xhttp && with_quic` | `http3XmuxConn` (`*http3.Transport`, the last `*quic.Conn` under `atomic.Pointer`; `IsClosed()` = closed by us or `Context().Done()`); `newHTTP3Transport(ctx, dialer, serverAddr, tlsConfig, keepAlive, logger) (func() xmuxConn, error)`: the std config through a `common/tls` helper (§4 item 4), fitting to `ChromeParrot` (§4 item 5), `quic.Config` per §4 items 7–8, `Dial` = `dialer.DialContext(ctx, "udp", serverAddr)` + `quic.DialEarlyConn` + closing UDP by `Context()`; a UDP dial error is wrapped with `HTTP/3 needs UDP to the server`; ECH → a dial error; `hideQUICError(err)` per SPEC §7 |
| `transport/v2rayxhttp/http3_stub.go` | `!with_xhttp \|\| !with_quic` | `newHTTP3Transport` → the error `requires the with_quic build tag`; `hideQUICError` = identity |
| `common/tls/utls_client_std_lx.go` | `with_utls` | `func (c *UTLSClientConfig) lxSTDConfig() (*STDConfig, error)` — carrying the fields `*utls.Config` → `*tls.Config` (the list is in SPEC §4 item 4), `disable_sni` → `VerifyConnection` through `verifyConnection` |
| `common/tls/std_config_quic_lx.go` | — | `func STDConfigForQUIC(config Config) (std *STDConfig, fromUTLS bool, err error)`: `STDConfig()`; on error — unwrap `*KTLSClientConfig`, `*ECHClientConfig` → the error `ECH is not supported over HTTP/3`, a type with `lxSTDConfig()` → conversion and `fromUTLS = true`; otherwise the original error. The input is cloned, the source config does not change |

### Order inside the stage

1. `common/tls`: two lx files (new files in the upstream package, upstream files are not touched).
2. `http_version.go`, `http1.go`, `http3.go` + `http3_stub.go`.
3. `client.go` — wiring the versions, warnings; `conn.go` — `request.Close` for HTTP/1.1 and `hideTransportError`.
4. Building the package: `go build -tags with_xhttp,with_quic,with_utls ./transport/v2rayxhttp/ ./common/tls/` and without tags `go build ./transport/v2rayxhttp/` (the stub compiles).

### Places that need attention

- **One `http3.Transport` per pool resource.** `http3.Transport` keeps one client per host; the host in the URL is always `serverAddr`, so a resource = one QUIC connection, just as `http2.Transport` = one TCP connection. After the connection dies, `http3.Transport` re-dials on the next request by itself; `IsClosed()` by `Context()` takes such a resource out of the pool earlier.
- **Dial context.** `http3.Transport.getClient` passes the context of the first request into `Dial` — for us that is the conn-scoped context ([SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)/[077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)) without a deadline. The handshake is bounded by quic-go's `HandshakeIdleTimeout`; cancelling the conn that opened the connection interrupts only the handshake, a ready QUIC connection does not depend on it (`context.WithoutCancel` in quic-go).
- **HTTP/1.1 without changing the `conn.go` logic.** All modes already work through `http.RoundTripper`; there is one difference — `request.Close` on long requests.
- **Warnings once** — in `NewClient`, the `xhttp` logger from the context's `log.Factory` (like the `xmux` events).

## Upstream touch zone

Upstream files are not edited. The new lx files in the upstream package `common/tls` (`utls_client_std_lx.go`, `std_config_quic_lx.go`) depend on unexported fields of `UTLSClientConfig` and on the function `verifyConnection` — if they change, on merge the conflict shows as a compile error, and a new certificate-check field shows only through the test of §11 item 2 of the SPEC (see SPEC §9). `go.mod` does not change: `github.com/sagernet/quic-go` and `http3` are already direct dependencies.

## Stage 4. Tests and stand

Only the tests of the `transport/v2rayxhttp` package and one live stand. Full runs, tag matrices and linters are not run.

### Unit tests (in `transport/v2rayxhttp/`)

| File | Tag | Checks (SPEC §11) |
|------|-----|-------------------|
| `http_version_test.go` | — | item 1: the table of §5.1 |
| `http1_test.go` | — | item 5: `httptest` HTTP/1.1, `Connection: close` on GET/stream, keep-alive on the upload POST |
| `http3_test.go` | `with_xhttp && with_quic` | item 3: `IsClosed()`, `KeepAlivePeriod`; item 4: classifying and hiding quic-go/http3 errors |
| `std_config_quic_test.go` | `with_xhttp && with_quic && with_utls` | item 2: the uTLS → std conversion (the config is built by `tls.NewClient` with `utls`), certificate check with our own/a foreign key, `disable_sni`, ECH |

Command:

```sh
go test -tags with_xhttp,with_quic,with_utls -ldflags "-checklinkname=0" ./transport/v2rayxhttp/
```

### Live stand (SPEC §11 item 7)

The directory `lx-test/xhttp_h3/` (not built by `go test`, like the neighboring stands): an Xray config (VLESS inbound `xhttp`, `security: tls`, `alpn: ["h3"]`, a self-signed certificate, `127.0.0.1:<port>` UDP), a core config — the config of reporter #25 with a loopback address, `utls.fingerprint: "chrome"`, `certificate_public_key_sha256` of the stand certificate, a `mixed` inbound. The certificate and the key hash are generated by the stand script. The core binary is `make -f Makefile.lx lx-build`; Xray is a release binary. The run: one each for `packet-up`, `stream-up`, `stream-one` — `curl` through `mixed` to an HTTP server on loopback, the core log shows `HTTP version 3`, Xray shows a QUIC connection.

A run on Android through LxBox is the owner's, outside acceptance.

## Risks

- **`ChromeParrot` and the certificate check.** quic-go converts the std config to uTLS itself (`utlsConfigFromStd`) and rejects fields that do not carry over. Everything that checks the certificate must be in `VerifyPeerCertificate`/`RootCAs`/`InsecureSkipVerify`; `disable_sni` (`VerifyConnection`) goes without `ChromeParrot`.
- **Without TLS — HTTP/1.1 instead of h2c** (SPEC §10 item 4): the wire format changes, the Xray server accepts both forms; the h2c branch in `client.go` is removed.
- **`http3.Transport` retries a request** once on `errConnUnusable`/`H3_REQUEST_REJECTED` (`doRoundTripOpt`); pipe bodies without `GetBody` do not pass a retry and return an error — the behavior is like h2 for streaming bodies.
- **Socket limit.** `max_concurrency: 1` (the `xmux` default) on HTTP/3 = a separate UDP socket and QUIC connection per stream, as in Xray; on HTTP/1.1 — a TCP connection per request, also as in Xray.
