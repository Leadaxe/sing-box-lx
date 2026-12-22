# PLAN: 134 — TRUSTTUNNEL_INBOUND

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [018-TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.md) · contract — [SPEC.md](SPEC.md) · client half and the feature's overall plan — [133](../133-TRUSTTUNNEL_OUTBOUND/PLAN.md)

The `with_trusttunnel` tag is in `LX_TAGS` (`Makefile.lx`) since 2026-10-16, in one step with [task 133](../133-TRUSTTUNNEL_OUTBOUND/SPEC.md)
(the owner's decision): the inbound is in desktop and router binaries; the HTTP/3 half additionally requires `with_quic` (it is in the
set). Questions Q1–Q5 of SPEC §7 were accepted with the v1.14.3-lx.21 release.

## Stages

The same as in [PLAN 133](../133-TRUSTTUNNEL_OUTBOUND/PLAN.md): (1) the core `transport/trusttunnel/`
— here its server half, (2) the sing-box adapter, (3) the stand and documentation.

## Files

| File | Stage | What changes |
|------|-------|--------------|
| `transport/trusttunnel/service.go` | 1 | `Service`, `ServiceOptions`, `Handler`, `Metadata`, `UpdateUsers` (the table in an `atomic.Pointer`). `ServeTCP(listener, tlsConfig)`: its own accept loop → TLS handshake (15 s) → ALPN must be `h2`, otherwise the connection is closed → `http2.Server.ServeConn` (`MaxConcurrentStreams` 1000, `IdleTimeout` 600 s); HTTP/1.1 is not served. `ServeHTTP`: a non-CONNECT → 404 with an empty body and no `proxy-authenticate`; a wrong `proxy-authorization` → 407 + `proxy-authenticate: Basic realm=Authorization Required`; `_check` → 200; `_icmp` → 404; an authority without a port or with port 0 → 400; `host:port` → `ServerConn` and `Handler.NewConnection`, the stream waits for the conn to close. `ServerConn`: the 200 is deferred until the first `Read`/`Write`, `Fail(err)` before the response → 502 + `X-Warning` (`302 - Connection timed out` on a deadline, `301 - Remote host is unreachable` on `EHOSTUNREACH`/`ENETUNREACH`, otherwise `300 - Connection failed for some reason`), `Close` before the response → 502/300; a write after the handler returns is excluded by a mutex and a flag. `Close` closes the listeners and all sessions |
| `transport/trusttunnel/service_udp.go` | 1 | `_udp2` → 200 at once, a frame loop; flows by the frame's 4-tuple, a new tuple → `udpFlow` (`N.PacketConn`) and `Handler.NewPacketConnection` in its own goroutine; a zero source → `Metadata.Source` = the session's address; the reply is framed with the sender as the source and the client's original address as the destination, under the stream's write mutex + flush; a queue of 64 datagrams per flow, beyond that — a drop; `app_name` is checked by length and discarded; the end of the stream closes all flows; a broken frame closes the stream with a log entry |
| `transport/trusttunnel/service_quic.go`, `service_quic_stub.go` | 1 | Under `with_quic`: `qtls.ConfigureHTTP3`, ALPN `h3`, `qtls.ListenEarly` (`MaxIncomingStreams` 4096, `Allow0RTT: false`, `MaxIdleTimeout` 600 s, `DisablePathManager`), `http3.Server` (`IdleTimeout` 600 s, congestion control in `ConnContext`), the same `ServeHTTP`. The stub: `ErrQUICNotIncluded` |
| `transport/trusttunnel/service_test.go`, `service_quic_test.go` | 1 | The end-to-end common with [task 133](../133-TRUSTTUNNEL_OUTBOUND/SPEC.md) (the list is in [TASKS 133](../133-TRUSTTUNNEL_OUTBOUND/TASKS.md) item 6) plus server-side: 404 without `proxy-authenticate` on GET, a client without `h2` in ALPN does not get HTTP/1.1, 1000 simultaneous streams on H2 and 4096 on H3 |
| `option/trusttunnel.go` | 2 | `TrustTunnelInboundOptions`: `ListenOptions`, `users`, `network`, `quic_congestion_control`, `InboundTLSOptionsContainer` (a file shared with 133) |
| `protocol/trusttunnel/inbound.go` | 2 | The §3 validation (an empty `users` or an empty field in an entry, `icmp` in `network`, `tls.enabled: false` → `C.ErrTLSRequired`, an unknown congestion control); `Start(StartStateStart, scope)`: the TLS config, `tcp` → `ServeTCP` on a TCP listener, `udp` → `ServeQUIC` on a UDP listener (`udp` without `with_quic`: a start error if it is the only one, a warning if both); `Handler` → `RouteConnectionEx` with `onClose(err)` → `ServerConn.Fail(err)`, `RoutePacketConnectionEx`; `metadata`: `Inbound`, `InboundType`, `User`, `Source`, `Destination`, `OriginDestination` = the listener's address; `Close` through the scope |
| `protocol/trusttunnel/inbound_quic.go` | 2 | Per SPEC R1 — a hook under `with_quic`. The core already gates HTTP/3 by its own `with_quic` and returns `ErrQUICNotIncluded`, so the file may not be needed; decided at stage 2 by how it is more convenient for the adapter to learn about H3 before opening the UDP listener |
| `include/*`, `constant/proxy.go` | 2 | Shared with 133, already counted in [SPEC 133](../133-TRUSTTUNNEL_OUTBOUND/SPEC.md) §5 |
| `docs-lx/protocols-transports.md`, `.ru.md` | 3 | The inbound section next to the outbound: the §3 config, three limits for the operator (no `client_random` rules, no subscription, non-tunnel paths → 404), the route rule `ip_is_private` with `"action": "reject"` as a replacement for `allow_private_network_connections` |
| `lx-test/trusttunnel/` | 3 | The official client (`stand.sh client-up`) through our inbound: H2, H3, `upstream_protocol: auto` against H2-only, the client's ICMP on; R4 with `sniff`; `curl https://host/` → 404 |

## Implementation decisions

- **Its own accept loop instead of `http.Server` + `http2.ConfigureServer`.** `aTLS.NewListener` gives
  `*aTLS.LazyConn`, not `*tls.Conn`, so `TLSNextProto` of `http.Server` never fires
  (`naive` works around this via `h2c`). The loop checks ALPN after the handshake and hands the connection
  to `http2.Server.ServeConn` — HTTP/1.1 is not served by construction.
- **The service API is `ServeTCP` / `ServeQUIC` / `Close`**, not `Start(tcpListener, packetConn,
  tlsConfig)` from SPEC R9: each transport blocks in its own `Serve*`, like `http.Server.Serve`, and
  the adapter starts only the needed ones by `network`. The listeners are opened and closed by the adapter.
- **A deferred 200 and `Close`.** If the router closed the conn without reading anything, the client gets
  502/300, not a 200 with an empty body (the HTTP server's default when a handler returns without a response).
- **`Metadata.Source`** is taken from the request's `RemoteAddr`; `X-Forwarded-For` is not taken into account — it is
  supplied by the client.

## What does not change

- `include/quic.go`, `include/quic_stub.go`, `protocol/naive/*` — `naive` stays the model.
- `go.mod`, `go.sum`. `Makefile.lx` (`LX_TAGS`) — one edit, shared with 133 (2026-10-16).

## Verification

- Stage 1 — shared with 133 (see [PLAN 133](../133-TRUSTTUNNEL_OUTBOUND/PLAN.md) "Verification").
- Stage 2: builds without the tag, with `with_trusttunnel` without `with_quic` (H2 only), with both; the AAR;
  `go vet` under all sets; `sing-box check` on the §3 config and on validation errors.
- Stage 3: SPEC §6 — the official client and our outbound through the inbound, R4 on a closed port
  (`X-Warning 300`) and with `sniff`, R7, idle 600 s, route rules on `inbound: tt-in`.
