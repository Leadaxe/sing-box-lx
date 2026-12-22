# PLAN: 162 — HTTP_FORWARD_CLIENT_GONE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

The implementation is on `lx-1.15` after the move. Before starting, check the line numbers
below against the current `upstream/testing`: the branch is refilled, `forward.go` is young
(two commits).

## Algorithm

The technique of the `net/http` server (`connReader.startBackgroundRead`) on top of the client's already
existing buffer `c.reader`. A watchdog object is created for each `serveForward`.

1. **Start.** Only when the write of the request to the node returned without an error
   (the goroutine `forward.go:93-99`): the body is read, nobody reads `c.reader` any more,
   there is no race with `bufio.Reader`. The same for requests with and without a body.
2. **Deadline check.** Before starting, `c.conn.SetReadDeadline(time.Time{})`;
   an error — the connection has no deadlines (a pipe, part of `detour`), do not watch.
3. **The goroutine** does `c.reader.Peek(1)`:
   - a byte is there — the next request came, the client is alive; exit, the byte stays
     in the buffer;
   - a timeout — this is our stop or the upstream deadline (`forward.go:183`);
     exit quietly;
   - end of stream or reset — mark "client gone" and close both ends of the
     pipe to the node. The goroutine does not touch the `c.upstream` field.
4. **Stop.** A `defer` in `serveForward` and explicitly before `relayUpgrade`:
   `SetReadDeadline` into the past, wait for the goroutine, reset the deadline.
   `bufio.Reader` returns the timeout error once and stays usable. If the
   goroutine did not exit within 1 s (the connection accepts the deadline but does not enforce it),
   close `c.conn`.
5. **Client gone.** In the error branch of `readResponse` (`forward.go:105`): if
   marked — `closeUpstream()` and `return requestClose, net.ErrClosed`.
   No 502 is written, `finishConnection` logs at debug (`server.go:144`).
6. **1xx responses** — the watchdog lives through the whole read cycle and through streaming of the response
   body, it does not intersect with writes to `c.conn`.
7. **Hard break.** So that the connection through the node is closed and does not just
   get `CloseWrite`, `upstreamConn` keeps the server side of the pipe
   (`server_h2.go:260`), and closing goes through both.

## Placement

The logic is a new `transport/http/forward_watch_lx.go` (~70 lines), without a
build tag. `// lx: SPEC 162` insertions into upstream files:

| Insertion | Place | Lines |
|---|---|---|
| a field for the server side of the pipe in `upstreamConn` | `forward.go:20-29` | 1 |
| filling the field in `newUpstreamConn` | `server_h2.go:262-269` | 1 |
| creating the watchdog and `defer stop()` | after `forward.go:91` | 2 |
| `watch.start()` on a successful request write | the goroutine `forward.go:93-99` | 1–3 |
| the "client gone" check | `forward.go:105` | 3 |
| `watch.stop()` before `relayUpgrade` | before `forward.go:138` | 1 |
| a hard break in HTTP/2 and HTTP/3 (by the owner's decision) | `server_h2.go:193` | 1 |

The `protocol/http` and `protocol/mixed` inbounds are not touched.

Conflict zone on sync: `transport/http/forward.go` and `server_h2.go`.
The insertions are one-liners; on an upstream refactoring the compilation breaks, not
the behavior.

## Tests

Upstream has no tests in the package, the `test/` module does not build for us — a new
`transport/http/forward_watch_lx_test.go`: loopback TCP and a fake `Handler`
that holds the server side of the pipe and stays silent.

- GET, the client closed → a read of the server side returned an error within ≤200 ms,
  no 502 written. Red without the insertions.
- Keep-alive: two requests in a row, the second is served.
- Pipelining: the second request is sent before the response to the first and is not lost.
- POST of 1 MB: closing the client after the body → a break.
- Upgrade: closing before 101 → a break.
- A client over TLS (`tls.Server` on top of loopback).
- A connection without deadlines: the watchdog does not start, the request passes.
- Everything under `-race`; the package — as a line in `.github/workflows/lx-ci.yml`.

A loopback stand (the Mac's traffic path is not touched): the server accepts a
connection and ignores FIN; the core with `mixed` + `direct`;
`curl -x … --max-time 2 http://…`; the connection to the server is closed.

## Documents

The register `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` (status and promise), the Roadmap
in `SPECS/README.md`, `docs-lx/lx-changelog.md` of the 1.15 line,
`IMPLEMENTATION_REPORT.md`, a reply in issue #84 with a link to the commit.
