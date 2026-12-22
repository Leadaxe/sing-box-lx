# SPEC: 162 — HTTP_FORWARD_CLIENT_GONE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — the HTTP proxy does not notice the client leaving while it waits for the site's response to a plain `http://` request; the connection through the node hangs without a limit |
| Status | I (implemented) on `lx-1.15` 2026-11-26 (`7ea64e642`): `transport/http/forward_watch_lx.go`, `// lx: SPEC 162` insertions in `forward.go` and `server_h2.go`; released since `v1.15.0-lx.1-rc.2`. The package tests on loopback pass under `-race`, red without the watchdog; the stand of acceptance item 3 has not been run. A hard break of the pipe for HTTP/2 and HTTP/3 is not done — it waits for the owner's decision. Not fixed on the 1.14 line (owner's decision 2026-11-25) |
| Branch | `lx-1.15` (implementation); there is no code on the 1.14 line |
| History | [HISTORY.md](HISTORY.md) — the options for 1.14 and why it was postponed |
| Watch on 1.14 | [190](../190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md): upstream's partial fix (a client read error closes the request, `sing` `1e6af4a416e8`) came in lx.56 and was reverted in v1.14.10 |
| Source | [issue #84](https://github.com/Leadaxe/sing-box-lx/issues/84). The 1.15 line was analyzed on `upstream/testing` at `6c65b2e63` (2026-11-24); `testing` is refilled, the line numbers below are for this commit |

## Problem

An `http` or `mixed` proxy inbound does not notice that the application closed the connection
while it waits for the site's response to a plain `http://` request. The connection through
the node stays open until the site answers or the network cuts it.

The sequence: the proxy opens a connection to the site through the node, sends the request
and waits for the response headers. The site is silent, and the application closes the connection
by its own timeout. While the proxy waits for the site, nobody reads the application's socket,
and the wait is not bounded by anything.

With a hung node such connections pile up. In `balancer` they are removed by the
"node is dead" verdict ([SPEC 138](../019-URLTEST/HISTORY.md#task-138)), in the other modes they stay.

`https://` goes through CONNECT, SOCKS — its own way: in both cases the connection
is handed to the router whole, and the client leaving is seen at once. The TUN inbound is not affected.

## Where the defect is

**The 1.14 line.** The HTTP proxy server lives in the `sing` library
(`protocol/http/handshake.go`, `handleHTTPConnection`): `http.Client.Do` waits for
the response on a context that nobody cancels when the client closes. It can be fixed
only by a workaround or by a `sing` fork; it was decided not to fix
([HISTORY.md](HISTORY.md)).

**The 1.15 line.** Upstream rewrote the HTTP proxy (`147556532` "Rewrite HTTP proxy
protocol"): the `http` and `mixed` inbounds call the server from sing-box's own `transport/http`. The defect moved together with the code, but is fixed
in sing-box files with marked insertions, without a `sing` fork.

| Path on 1.15 | Affected | Why |
|---|---|---|
| HTTP/1.x, a plain request | **yes** | `upstream.readResponse` waits without a deadline (`forward.go:104`), `c.conn` is not read meanwhile. While the body is being sent, a client drop is caught by the request write (`forward.go:94-96`); without a body or after it — nothing |
| HTTP/1.x, Upgrade before the 101 response | **yes** | the same wait; after 101 the client is read by `CopyConn` (`forward.go:226`) |
| HTTP/2, HTTP/3 | no | upstream closes the connection to the node when the request is cancelled (`server_h2.go:192-194`; HTTP/3 goes through the same handler) |
| CONNECT | no | the connection is handed to the router (`server_conn.go:109`) |
| `mixed` | as HTTP/1.x | the same `ServeConnection`, no separate fix is needed |

A remainder common to all paths: closing the connection to the node closes only
the proxy server's side of the internal pipe. The copy in the router gets a clean
end of stream and does only `CloseWrite` (`route/conn.go:318-320`); a site that
does not react to this keeps the connection going. For a real break both ends of the
pipe must be closed.

## Contract

- A plain HTTP/1.x request (with and without a body, including Upgrade before 101): if the
  client closed the connection or sent a reset while the proxy waits for the node's response,
  the connection to the node is closed on both sides of the pipe within a fraction of a second.
- A 502 response is not written into a closed socket. The client leaving is a normal event:
  logged at debug, not ERROR.
- A client that sent the next request after the first one (pipelining) is considered
  alive: its bytes are not lost and are served in order.
- Keep-alive does not change: the next request on the same connection is read as
  before.
- A connection that cannot do read deadlines is served as upstream does,
  without watching.
- HTTP/2, HTTP/3, CONNECT, SOCKS and TUN behave as upstream does.
- No new config keys, build tags or dependencies.

## Limits

- **The 1.14 line — not fixed** (owner's decision 2026-11-25).
- **Only the write is closed.** A client that closed its write side after the request and
  waits for the response will get a break. The Go `net/http` server behaves the same.
- **Pipelining after the first byte.** As soon as the next request has come,
  watching for the current one is removed.
- **A client that vanished without FIN and RST** (a network break) is not seen, as with `net/http`.
- **A soft close in the other `closeUpstream` calls** — out of the task.
- **CONNECT-UDP and the tunnels of `transport/http`** were not analyzed.
- No idle timeout is introduced: it breaks long-poll.

## Acceptance

1. Tests of the `transport/http` package on loopback TCP under `-race`: GET to a silent
   node, the client closed → both sides of the pipe are closed, no 502 written;
   keep-alive of two requests; pipelining without losing the second request; POST
   of 1 MB with the client closing after the body; Upgrade with closing before 101; a client over
   TLS; a connection without deadlines. The package is added to lx-ci.
2. Red/green: without the insertions the test "GET to a silent node" is red.
3. A loopback stand: `mixed` + `direct`, the server accepts a connection and
   stays silent, `curl -x … --max-time 2` → the connection to the server is closed.
4. A build with `LX_TAGS` and without tags on `lx-1.15`.
