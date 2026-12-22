# SPEC: 161 — HTTP_CONNECT_OUTAGE_LEAK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — unbounded wait for the proxy node's handshake (HTTP CONNECT, SOCKS, httpupgrade, ShadowTLS v3) when the server accepted TCP and went silent |
| Status | I (implemented) — released in `v1.14.4-lx.36`; HTTP CONNECT and SOCKS are bounded by our code: the seams removed by sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) were returned by sync [171](../051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01): upstream v1.14.7 removed its own SOCKS and HTTP handshake timeouts. Tests on loopback servers are green, including under `-race`; lx-ci runs them. httpupgrade and ShadowTLS v3 are bounded by upstream (`27c872d81`, `c7f675a68`), we have no seams there, the httpupgrade test is a guard test of the upstream limit. The chronology is in [HISTORY.md](HISTORY.md) |
| Branch | `lx` |
| History | [HISTORY.md](HISTORY.md) |
| Source | [issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74), [PR #73](https://github.com/Leadaxe/sing-box-lx/pull/73). Reproduction on the official `v1.14.4-lx.33`. The other handshakes — the stand of [SPEC 138](../019-URLTEST/HISTORY.md#task-138) on the NanoPi: a node's socks server under `kill -STOP` held a connection open without a limit |

## Contents

- [Problem and the limits of the proof](#problem-and-the-limits-of-the-proof)
- [Contract](#contract)
- [Implementation](#implementation)
- [Acceptance](#acceptance)
- [Handshakes of other proxy nodes](#handshakes-of-other-proxy-nodes)
- [Basis for acceptance](#basis-for-acceptance)
- [Removal condition](#removal-condition)

## Problem and the limits of the proof

If an HTTP proxy accepted TCP and CONNECT but does not answer, opening a connection through it
hangs without a limit, and retries accumulate goroutines, sockets, buffers and stacks. Ordinary routed
traffic has no deadline for the CONNECT wait: the TCP timeout ended when the
socket was established, and the urltest timeout applies only to probes. Closing the SOCKS client
does not interrupt the `http.ReadResponse` in which the core waits.

A local stand, three waves of 256 requests with the client closing after 150 ms and
a 20 s wait after each: goroutines 12 → 268 → 524 → 780, fd
10 → 522 → 1034 → 1546; RSS 77,956 → 126,324 KiB. The profile shows
`sing/protocol/http.Client.DialContext` → `http.ReadResponse`.
All stand processes are limited by a 512 MiB cgroup, without swap and without a TUN.

An immediate HTTP 503 is a different case: 16,000 refusals gave no accumulation of resources,
after recovery 200/200 requests succeed. A refusal with an immediate
503 and the absence of a CONNECT response are different modes, their results are counted
separately.

## Contract

- The CONNECT exchange with the proxy, once the connection to it is open, is bounded by
  `constant.TCPTimeout` (15 s): writing the request and reading the response, over HTTP/1.1
  (CONNECT and the upgrade tunnel) and over HTTP/2.
- An earlier cancellation or deadline of the caller still interrupts the exchange.
- Expiry returns the context error (`context.DeadlineExceeded`, `Timeout() == true`).
  Proxy responses and other errors keep their cause.
- On refusal or timeout over HTTP/1.1 the connection to the proxy is closed; over HTTP/2 the stream is
  cancelled and released to the session.
- The bound covers the exchange only. It does not reach the dial of the proxy connection, `detour`
  or an established tunnel: the handshake context is cancelled on return, and an HTTP/2 stream lives
  on its own context.
- No new JSON fields, build tags, dependencies or UI changes.

## Implementation

The logic is in `transport/http/handshake_lx.go`: `handshakeContextLx` derives a context with the
timeout `handshakeTimeoutLx` (`C.TCPTimeout` by default; there is no config key, tests shorten it).
Upstream bounded the exchange itself until 1.15.0-alpha.18 and dropped the bound together with the SOCKS
one (`67e6c92cd`); upstream's bound (`484a6220b`) stood in five places, two of them in `client_h3.go`. Our call
stands in four, each a one-line `// lx: SPEC 161` insertion:

- `connectAndClose` (`client_h2.go`) — HTTP/1.1 CONNECT;
- `openHTTP2` (`client_h2.go`) — HTTP/2 CONNECT, both for a plain dial and for a tunnel; the bound starts once the
  stream is open, the dial and TLS before it are not covered;
- `openTunnelHTTP1AndClose` (`tunnel_client.go`) — the HTTP/1.1 upgrade tunnel;
- `openStream` (`client_h3.go`) — HTTP/3 CONNECT of the `http` outbound with `version: 3`, through
  `handshakeContextH3Lx`; the bound starts once the QUIC connection and the request stream are there.

The proxy's HTTP/2 SETTINGS are awaited inside `http2client.Client.Open`, together with the dial. That wait has a bound
of its own, `Config.SettingsTimeoutLx` (the same 15 s, `transport/http2client/settings_lx.go`), which only the HTTP client
sets; the V2Ray HTTP and gRPC transports wait as upstream does.

The HTTP/3 tunnel open (`OpenTunnel`, `masque-client`, extended CONNECT) is not bounded here: the WARP profile bounds it
with `HTTP3ConnectBudget` (3 s), other profiles wait for the response as upstream does now.

Each place already closes the connection when its context ends and returns `ctx.Err()`; the insertion only
gives that context a deadline. On the 1.14 line the form was different (a watchdog around the `sing` HTTP
client in `protocol/http`), see [HISTORY.md](HISTORY.md).

## Acceptance

`transport/http/handshake_lx_test.go` on loopback TCP, HTTP/1.1, with the threshold shortened to 300 ms:
`TestLXConnectHandshakeBounded` — a proxy that reads the request and never answers; the dial returns an
error within the bound. `TestLXConnectHandshakeBoundLeavesTunnel` — a proxy that answers 200 and echoes;
the tunnel still carries data three thresholds later. `client_h3_lx_test.go` (tag `with_quic`) — the same two cases over HTTP/3 against a `quic-go`
`http3.Server` on loopback, and the dial of the QUIC session gets no deadline of ours. `handshake_outage_lx_test.go` — the cases the 1.14 line covered: a response cut
in the header ends at the bound with `context.DeadlineExceeded`; a 503 comes back at once with its status;
the caller's cancellation and an earlier caller deadline win; bytes that came with the 200 survive the bound;
answers right at the expiry give a working tunnel or the deadline, never a closed tunnel; on a failure
the socket to the proxy is closed; the dial to the proxy gets no deadline of ours. Over HTTP/2 (`net/http` with TLS on loopback): a silent proxy ends at
the bound and the stream is cancelled, a tunnel outlives the bound, a dial slower than the bound is not cut, a proxy that never sends SETTINGS does not hold
the first CONNECT or the next one. lx-ci runs `./transport/http/` under `-race`
with `with_quic`.

## Handshakes of other proxy nodes

The same class of defect exists in every outbound that, after establishing TCP with the node's server,
conducts an exchange synchronously inside `DialContext`: the router dials without a deadline, the client leaving
does not cancel the dial, and a server that accepted the socket and went silent holds the dial forever. For
the self-healing of `balancer` ([SPEC 138](../019-URLTEST/HISTORY.md#task-138)) this is also a lost signal: the open ends neither in
success nor in an error.

The shared package is `common/lxhandshake`, a wrapper around the library client without a copy of its code, for
clients that listen to the context during the exchange (the SOCKS client of `sing`): `Context` + `Dialer`.
The dialer wrapper dials with the caller's original context and after a successful TCP dial
starts a timer that cancels the exchange context. The underlying dial and the `detour` session do not get a new
deadline. A call without this context passes as without the wrapper.

Expiry returns `handshake timeout` with `os.ErrDeadlineExceeded` and `Timeout() == true` — for
[SPEC 054](../019-URLTEST/HISTORY.md#task-054) this means "the path is dead". The threshold is the package variable `lxhandshake.Timeout`, `constant.TCPTimeout` by default;
there is no config key, tests shorten it.

| Protocol | What is bounded | By what | Where |
|----------|----------------|-----|-----|
| `http` | the CONNECT request and response | on the 1.15 line a context limit, 15 s (above) | `transport/http/handshake_lx.go`, four places in `transport/http/client_h2.go`, `tunnel_client.go` and `client_h3.go` |
| `socks` | the SOCKS handshake in `DialContext` and `ListenPacket` (UDP ASSOCIATE) | `lxhandshake.Context` + `NewDialer`: 15 s from establishing TCP with the server, the caller's cancellation | `protocol/socks/outbound.go`: the dialer wrapper in the constructor, blocks in `DialContext` and `ListenPacket` |
| `httpupgrade` (transport of VLESS, VMess, Trojan) | the upgrade request and reading the response | upstream, `C.TCPTimeout` in `DialContext` | no edits of ours |
| `shadowtls` v3 on standard TLS | the TLS handshake | upstream, the TLS config's handshake timeout | no edits of ours |

`protocol/http/destination_refused_lx.go` turns a destination refusal into a [SPEC 138](../019-URLTEST/HISTORY.md#task-138) error
(`lxDestinationRefused`).

**Not touched:**

- **`tor`** — a SOCKS client to a local tor process, not to a node's server; the wait there is
  tor building the circuit itself, with its own timings.
- **VLESS `encryption`** — the handshake is already bounded by the dial deadline on the write and by a watchdog on the
  context ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)); the contract is covered
  by the tests `protocol/vless/lx_encryption_deadline_test.go` and `lx_encryption_guard_test.go`, a second
  watchdog on top would break it.
- **`trusttunnel`** — CONNECT goes as an HTTP/2 or HTTP/3 stream on the caller's context; the session has its own
  timings: the `_check` probe (7 s) after 30 s of silence, CONNECT on a stale session — 3 s.
- **`xhttp`** — the dial does not wait for the upload response ([SPEC 061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md)), the dial context after return — per
  [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md); a failure is seen on read.

**Acceptance.** On a real `NewOutbound` or a transport client against loopback servers: a silent
server — a timeout with `os.ErrDeadlineExceeded` and a closed socket; the caller's cancellation — an immediate
return; an earlier caller deadline wins; a successful exchange keeps the tunnel and the bytes
that came with the response after the threshold expires; a dialer without the `lxhandshake` context is transparent.
Tests: `common/lxhandshake/handshake_test.go`, `protocol/socks/handshake_timeout_lx_test.go`,
`transport/http/handshake_lx_test.go`, `handshake_outage_lx_test.go`, `client_h3_lx_test.go` (§Acceptance); the guard test of the upstream httpupgrade limit —
`transport/v2rayhttpupgrade/handshake_timeout_lx_test.go`;
lx-ci runs these packages under `-race`. The marker in upstream files is `// lx: SPEC 161`.

## Basis for acceptance

The defect was reproduced on a stand with a live server — Squid 6.12 with a suspended
ACL helper. Per CONSTITUTION §3.1 this is a reproduction in real practice.

There is no data from a user installation. The message from the launcher chat that
started issue #74 shows immediate 503 responses — a different mode, without
resource accumulation; this fix may not close the leak on that installation.

For SOCKS, httpupgrade and ShadowTLS v3 the basis is the [SPEC 138](../019-URLTEST/HISTORY.md#task-138) stand on the NanoPi with live sing-box
servers (`kill -STOP` of the node's server), by the same §3.1 rule.

## Removal condition

Each place is removed separately, when the `sagernet/sing` in use or upstream sing-box
bounds this exchange itself, closing the socket on refusal and keeping the lifetime of a successful connection.
Before removing, run the regression tests of that place.

- **HTTP CONNECT** — the four marked places in `transport/http/client_h2.go`, `tunnel_client.go`, `client_h3.go`,
  `transport/http/handshake_lx.go`, and `SettingsTimeoutLx` in `transport/http2client`; plus the Squid stand.
- **SOCKS** — when the `sing` SOCKS client bounds the handshake in time itself: the blocks
  `// lx: SPEC 161` in `protocol/socks/outbound.go` and `common/lxhandshake`.

A removal already had to be undone: sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) removed both places when upstream bounded the handshakes, and sync [171](../051-UPSTREAM_MERGES/HISTORY.md#sync-171) returned them
when upstream removed that limit. Before removing, check that the limit exists both in `sing` and in the
call from sing-box, and that it was not removed in `upstream/testing`.

`common/lxhandshake` is deleted together with its last user.
