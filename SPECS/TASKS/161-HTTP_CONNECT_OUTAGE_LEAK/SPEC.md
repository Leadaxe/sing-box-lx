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

- The wait for HTTP CONNECT after the underlying connection is established is bounded by
  `constant.TCPTimeout` (15 s), including writing the request and reading an incomplete response.
- An earlier cancellation/deadline of the caller still interrupts the request.
- Watchdog expiry returns `CONNECT handshake timeout` with
  `os.ErrDeadlineExceeded`. Proxy responses and caller errors keep their cause.
- On refusal or timeout the socket is closed; on success the watchdog is removed.
- The outcome of an attempt is decided by one atomic transition between the watchdog and the finish of
  CONNECT. The caller gets either a tunnel that the watchdog will no longer close,
  or a timeout without a connection; if the response came when the watchdog was already closing
  the socket, the connection is not returned.
- The new timeout is not passed to `detour` and does not change the lifetime of a successful
  transport, the original context and the `connect_timeout` of the underlying dialer.
- HTTP headers, authorization and the tunnel bytes already read are preserved.
- No new JSON fields, build tags, dependencies or UI changes.

## Implementation

The logic is in `protocol/http/handshake_lx.go`. In the upstream
`protocol/http/outbound.go` there are two marked places (`// lx: SPEC 161`):

- in the constructor — a block before the `Outbound` literal that wraps the
  underlying dialer in `httpHandshakeDialerLx`; the upstream line
  `Dialer: detour` is not edited;
- in `DialContext` — a call to `dialHTTPWithHandshakeTimeoutLx` instead of a direct
  `h.client.DialContext`.

`dialHTTPWithHandshakeTimeoutLx` puts the attempt state into a context value
and calls the HTTP client from `sing`. The client calls the dialer wrapper; it dials
with the underlying dialer and the original context and only after it returns sets
the timer that closes the connection. When the client has returned, the function marks the
attempt finished, stops the timer and zeroes the reference to it: `detour`
may hold the dial context for the whole lifetime of the session, and the socket must not
be kept alive through it. A wrapper called without state in the context
returns the connection as upstream does, without a watchdog.

The threshold is the package variable `httpConnectHandshakeTimeoutLx`, `constant.TCPTimeout` by default;
there is no config key, tests shorten it.

## Acceptance

`TestLxHTTPConnectOutage` on real loopback TCP checks a hung CONNECT,
an incomplete response, an early cancellation and deadline, 503, socket release and a successful
connection through `detour` after the handshake budget.
`TestLxHTTPConnectWatchdogRace` answers parallel CONNECTs within
a few milliseconds around the watchdog expiry and checks the outcome of each
attempt against the contract above. lx-ci runs the package under `-race`. A stand with a real HTTP proxy compares the accumulation of goroutines and fd under a
controlled failure and checks traffic recovery.
Builds are done with the submodules pinned in HEAD, without user
changes to their working copies. A live VPN and the bundle binary are not touched.

## Handshakes of other proxy nodes

The same class of defect exists in every outbound that, after establishing TCP with the node's server,
conducts an exchange synchronously inside `DialContext`: the router dials without a deadline, the client leaving
does not cancel the dial, and a server that accepted the socket and went silent holds the dial forever. For
the self-healing of `round_robin` ([SPEC 138](../019-URLTEST/HISTORY.md#task-138)) this is also a lost signal: the open ends neither in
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
| `http` | the CONNECT request and response | its own watchdog, 15 s (above) | `protocol/http/handshake_lx.go`, two places in `protocol/http/outbound.go` |
| `socks` | the SOCKS handshake in `DialContext` and `ListenPacket` (UDP ASSOCIATE) | `lxhandshake.Context` + `NewDialer`: 15 s from establishing TCP with the server, the caller's cancellation | `protocol/socks/outbound.go`: the dialer wrapper in the constructor, blocks in `DialContext` and `ListenPacket` |
| `httpupgrade` (transport of VLESS, VMess, Trojan) | the upgrade request and reading the response | upstream, `C.TCPTimeout` in `DialContext` | no edits of ours |
| `shadowtls` v3 on standard TLS | the TLS handshake | upstream, the TLS config's handshake timeout | no edits of ours |

`protocol/http/handshake_lx.go` also turns a destination refusal into a [SPEC 138](../019-URLTEST/HISTORY.md#task-138) error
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
`protocol/http/handshake_lx_test.go`; the guard test of the upstream httpupgrade limit —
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

- **HTTP CONNECT** — both marked places in `protocol/http/outbound.go` and
  `protocol/http/handshake_lx.go`; plus the Squid stand.
- **SOCKS** — when the `sing` SOCKS client bounds the handshake in time itself: the blocks
  `// lx: SPEC 161` in `protocol/socks/outbound.go` and `common/lxhandshake`.

A removal already had to be undone: sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) removed both places when upstream bounded the handshakes, and sync [171](../051-UPSTREAM_MERGES/HISTORY.md#sync-171) returned them
when upstream removed that limit. Before removing, check that the limit exists both in `sing` and in the
call from sing-box, and that it was not removed in `upstream/testing`.

`common/lxhandshake` is deleted together with its last user.
