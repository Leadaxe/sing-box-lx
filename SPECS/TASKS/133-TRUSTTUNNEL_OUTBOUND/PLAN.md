# PLAN: 133 — TRUSTTUNNEL_OUTBOUND

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [018-TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.md) · contract — [SPEC.md](SPEC.md) · server half — [134](../134-TRUSTTUNNEL_INBOUND/PLAN.md)

Everything is behind the `with_trusttunnel` tag; the tag is in `LX_TAGS` (`Makefile.lx`) since 2026-10-16 (the
owner's decision, R9): desktop and router binaries carry the `trusttunnel` type; the AAR does since v1.14.4-lx.31. Questions
Q7–Q11 of SPEC §7 were accepted with the v1.14.3-lx.21 release.

## Stages

1. **Protocol core** `transport/trusttunnel/` — the client half of this task and the server
   half of [task 134](../134-TRUSTTUNNEL_INBOUND/SPEC.md) in one package: the core tests run the client against its own server. The package does not
   import anything from sing-box (check: `go list -deps ./transport/trusttunnel/ | grep sing-box/`
   prints only the package itself); quic-go and sing-quic — only in files under `with_quic`.
2. **sing-box adapters**: options, `protocol/trusttunnel/outbound.go`, registration, marked lines
   in two upstream files.
3. **Stand and documentation.**

## Files

| File | Stage | What changes |
|------|-------|--------------|
| `transport/trusttunnel/wire.go` | 1 | Constants (`_udp2`, `_check`, `_icmp`, header names); the `_udp2` frame codec of both sides with no allocations on write (`buf.Buffer.ExtendHeader`), reads with a scratch buffer; bounds: `len` ≤ header + 255 + 65535, a frame shorter than the header or truncated is an error, the stream is closed |
| `transport/trusttunnel/auth.go` | 1 | `BasicAuthorization` — standard base64 with padding; the server's user table (134) |
| `transport/trusttunnel/errors.go` | 1 | `StatusError` (code, `X-Warning` code + text, `X-Adguard-Vpn-Error`), `ErrAuthenticationRequired` (407, GOAWAY / H3 `0x1F`), `IsAuthenticationRequired`; for 134 — a dial error → `X-Warning` 300/301/302 |
| `transport/trusttunnel/useragent.go` | 1 | Platform from `GOOS` (`Mac`/`Windows`/`Linux`/`Android`/`iOS`), `<platform> <app>`, `<platform> _udp2`, `<platform> unknown` (R10) |
| `transport/trusttunnel/client.go` | 1 | `Client`: one lazy session under a mutex; `DialContext` returns the conn only after 200; `ListenPacket`; `Check`; `Reset`; `Close`. Idle teardown (ticker idle/4, only without open streams); a stale session (silence longer than the idle window, without `idle_timeout` — 5 min) gets a 3 s budget, then one rebuild and a retry in the caller's `ctx`; event-driven health check (silence > 30 s before a dial, 7 s deadline, a failure tears the session down); 403/404/405/407 tear the session down |
| `transport/trusttunnel/client_http2.go` | 1 | A session on a single `http2.ClientConn` (`Transport.NewClientConn`): ALPN `h2` check, `StrictMaxConcurrentStreams: true`, no PING, no compression; CONNECT with a pipe body |
| `transport/trusttunnel/client_udp.go` | 1 | `PacketConn` (`N.NetPacketConn`, `FrontHeadroom`): a frame per datagram, zero source, a domain in the destination is an error; a broken frame closes the stream |
| `transport/trusttunnel/client_quic.go`, `client_quic_stub.go` | 1 | Under `with_quic`: a UDP socket via `Dialer.DialContext("udp")` + `qtls.Dial`, ALPN `h3`, congestion control (`bbr` / `cubic` / `new_reno`, alias `reno`), no keepalive; `http3.ClientConn` + `OpenRequestStream`. The stub: `ErrQUICNotIncluded` |
| `transport/trusttunnel/service*.go` | 1 | The server half — [PLAN 134](../134-TRUSTTUNNEL_INBOUND/PLAN.md) |
| `transport/trusttunnel/*_test.go` | 1 | Codec, Basic, `StatusError`, user-agent; end-to-end H2 and H3 (`service_quic_test.go` under `with_quic`) |
| `option/trusttunnel.go` | 2 | `TrustTunnelOutboundOptions` (§3: `ServerOptions`, `username`, `password`, `network`, `quic`, `quic_congestion_control`, `health_check`, `idle_timeout` as `*badoption.Duration` — "not set" ≠ `0`, `OutboundTLSOptionsContainer`, `DialerOptions`) and `TrustTunnelInboundOptions` (134) |
| `option/lx.go` | 2 | The global default for `idle_timeout` next to `lx.masque.idle_timeout`, 5 min by default (Q7, accepted) |
| `protocol/trusttunnel/outbound.go` | 2 | The §3 validation (an IP in `server` without `tls.server_name`, an empty `password`, `icmp` in `network`, `quic` + `utls`, ALPN without `h2`/`h3`, an unknown congestion control); `tls.NewClient`; a dialer from dial fields; `trusttunnel.NewClient` with `AppName: "sing-box-lx"` (Q10); TCP → `DialContext`, UDP → resolve the domain via dial fields / the DNS router (R2) and `ListenPacket`; `Start(stage, scope)` / `Close` (R4, [SPEC 117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117)); `InterfaceUpdated` → `Reset` (R5) |
| `protocol/trusttunnel/inbound.go`, `inbound_quic.go` | 2 | The server adapter — [PLAN 134](../134-TRUSTTUNNEL_INBOUND/PLAN.md) |
| `include/trusttunnel.go` (`with_trusttunnel`), `include/trusttunnel_stub.go` | 2 | `registerTrustTunnelInbound` / `registerTrustTunnelOutbound`; the stub registers both types with the error `trusttunnel is not included in this build, rebuild with -tags with_trusttunnel` (R8) |
| `include/registry.go` | 2 | Two calls in `// lx:begin trusttunnel … // lx:end trusttunnel` blocks (6 lines), a separate commit |
| `constant/proxy.go` | 2 | `TypeTrustTunnel` and a `case` in `ProxyDisplayName` → "TrustTunnel" (7 lines), a separate commit |
| `docs-lx/protocols-transports.md`, `.ru.md` | 3 | The outbound + inbound section: config, the TrustTunnel export mapping table (FEATURE 018), the DNS asymmetry (TCP domains are resolved by the server, UDP — by the node), the IPv6 `::/96` limit in frames |
| `lx-test/trusttunnel/` | 3 | A stand with the official endpoint and client already exists (`stand.sh`); add the §6 scenarios for our outbound |
| `docs-lx/lx-changelog.md`, `docs-lx/releases/*.md` | 3 | The lx.21 release note — a TrustTunnel subsection |

## Implementation decisions

- **Waiting for a slot is built in.** No semaphore of our own is needed: an `http2.ClientConn` with
  `StrictMaxConcurrentStreams: true` waits for a free stream on a `cond` until the request context is canceled,
  QUIC `OpenStreamSync(ctx)` waits for the server's `MAX_STREAMS`. Without `Strict` a direct `ClientConn` at the limit
  answers `errClientConnUnusable` — this is how the pool decides to open a second connection; that would break R11.
- **The H3 socket — `Dialer.DialContext("udp")` + `qtls.Dial`**, as in `tuic` and `v2rayquic`: `detour`
  works, QUIC-specific TLS configs (ECH) take their own path.
- **Idle teardown without packets on H3**: the socket is closed before the QUIC connection, `CONNECTION_CLOSE`
  does not go out. On H2 closing the TCP is a FIN, which cannot be avoided.
- **QUIC idle = the idle window.** The client `MaxIdleTimeout` equals the idle window (the node's `idle_timeout`,
  otherwise `lx.trusttunnel.idle_timeout`, otherwise 5 min; with an explicit `0` — 5 min), but no more than 600 s;
  there is no keepalive. The resulting idle is the minimum of the client and the server; an H3 session that died silently in that time
  is seen as dead by the next request and rebuilt at once, without the 3 s budget.
- **"Silence"** for the stale window is the time since the last received data or a response to a request; for the
  health check throttle — the same or the moment of the last sent `_check`.
- **A retry** is for any transport error of a reused session (one rebuild); server responses
  (`StatusError`) and an authorization refusal are not retried.
- **R6 "on wake-up"** is covered by the silence rule: the first dial after sleep sees > 30 s and sends `_check`.
  There is no separate wake-up subscription: a check at the moment of wake-up would wake the radio without a request.
- **An empty `password`** is passed by the core (a library, husi allows it); the refusal is in the adapter (Q2).
- **Conn addresses** are `M.Socksaddr` (the destination domain is kept), not `*net.TCPAddr`; never `nil`.

## What does not change

- `go.mod`, `go.sum` — there are no new modules.
- `include/quic.go`, `include/quic_stub.go`, `protocol/naive/*`, `transport/masque/*`.
- The AAR `sharedTags` (`cmd/internal/build_libbox/main.go`). `Makefile.lx` (`LX_TAGS`) got
  `with_trusttunnel` on 2026-10-16 (R9).
- A build without `with_trusttunnel` and a config without `type: trusttunnel` behave as upstream.

## Verification

- Stage 1: `gofmt -l` and `gofumpt -l transport/trusttunnel/` are empty;
  `nice -n 15 go vet -p 4 [-tags with_quic] ./transport/trusttunnel/`;
  `nice -n 15 go test -p 4 [-race] [-tags with_quic] -ldflags=-checklinkname=0 ./transport/trusttunnel/`;
  the package boundary — `go list [-tags with_quic] -deps ./transport/trusttunnel/ | grep sing-box/`.
- Stage 2: `go build ./cmd/sing-box` without tags; with `-tags "$(make -s -f Makefile.lx lx-print-tags)"` (the tag is already in the set);
  with `with_trusttunnel` without `with_quic`; the AAR unchanged; `go vet` under all sets;
  `sing-box check` on the §3 config and on every validation error.
- Stage 3: the stand per §6 (H2/H3, a wrong password, idle/stale after `client_listener_timeout_secs` and
  after DROP, `detour` and `chain`, no packets while idle).
