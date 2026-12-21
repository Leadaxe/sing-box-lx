# SPEC: 076 — XHTTP_XMUX_BREAKER (circuit breaker for a reconnect storm)

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bugfix) — client transport (CONSTITUTION §3.6) |
| Status | D (done) — code + tests + build; the reporter of issue #14 confirmed the combination on `lx.35` (2026-09-06, ticket closed 2026-09-08); in the field since `v1.14.0-lx.29` without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Related | [SPEC 059](../059-XHTTP_XMUX/SPEC.md) (the connection pool — the insertion point) · [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (the conn lifecycle, `fail()`) · issue [Leadaxe/sing-box-lx#14](https://github.com/Leadaxe/sing-box-lx/issues/14) |

## Contents

- [1. Problem](#1-problem)
- [2. Contract](#2-contract)
- [3. Implementation](#3-implementation)
- [4. What is not done and why](#4-what-is-not-done-and-why)
- [5. Verification](#5-verification)

## 1. Problem

Before the fix XHTTP `packet-up` through a CDN that cuts HTTP/2 streams with `INTERNAL_ERROR`
during upload pinned both cores of an ARM64 router at 100% (issue #14,
device-verified). Every reset killed the VLESS connection → the application
reopened at once → a new stream → another reset. The dial→reset→dial cycle spun
at the speed of the channel.

The CPU profile: 94% of the time is `ReadFrame` — reading 9-byte frame headers
(a storm of service RST_STREAM/SETTINGS, not data), plus 17% in
`tls.handshakeContext` — recreating connections.

The pool ([SPEC 059](../059-XHTTP_XMUX/SPEC.md)) had no mechanism that damps this cycle (below is the code at that moment):

- `evictCause` considers a connection dead only if we ourselves closed it
  (`IsClosed`). A transport that steadily returns errors on every request stays
  in the pool and is handed to new streams.
- A failed dial is not slowed down in any way: `fail()` releases the pool, the
  next attempt goes right away.

The CDN causes the resets; 100% CPU in response to them is a defect of the core.

The reconnect cycle explains the load during the resets. The load that persists
until the core is restarted is a separate defect (profile with `lx.30`,
2026-09-05): there are no frames from the CDN at that moment, and the x/net
readLoop at the consumer of the outbound's conn spins on the
`http2.StreamError` type that leaked outward. The root and the fix are in
[SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md); the breaker of this spec protects
only against the reconnect cycle.

A side finding from the same logs: on an upload POST at GOAWAY — `cannot retry
err [...] after Request.Body was written; define Request.GetBody to avoid this
error`. The payload already lies in a copy as a `[]byte`, but `GetBody` is not
set, so http2 does not repeat the request on a new connection and the session
fails.

## 2. Contract

The config does not change. The behaviour changes only under failure:

**Breaker (per pooled connection).** Each `xmuxClient` has a counter of
consecutive stream failures. A failure is any of:

- `RoundTrip` returned an error;
- the response came with a status ≠ 200 (all XHTTP endpoints expect exactly 200);
- the body of the download stream died of a remote error (not `io.EOF`, not
  our local Close/deadline).

A success (the counter resets to 0) is data, not headers:

- an upload POST finished with 200 and the body was read to the end (`packetConn.post`);
- the first successful `Read` of the download body on the stream.

The counter reached the threshold (3) → the connection is marked `failing`
→ `evictCause` throws it out at the nearest `get()`, the teardown is deferred
(live streams finish their work, as with any [059](../059-XHTTP_XMUX/SPEC.md) eviction).

**Backoff (per manager).** Every breaker trip doubles the delay before opening a
new transport: 100ms → 200 → 400 → … → a ceiling of 3s (the owner's
decision, issue thread 2026-08-26). The delay applies to every opening of a
transport, whatever is left in the pool; a live connection from the pool is
handed out without waiting. So with `max_connections` (3 by default) a pool
that is short of connections does not grow inside the window: dials ride the
live ones. With `max_concurrency` and every connection at its ceiling the dial
waits. Until the first success each elapsed window opens one transport and
starts the next window. Any success (by the definition above) resets both the
counters and the backoff and wakes the waiting dials at once; opening a new
transport or stream resets nothing. The wait respects the dial's context.

**GetBody (packet-up upload).** `applyUplinkData` in the body placement sets
`request.GetBody`, which returns a fresh reader over the same payload: http2
retries the POST itself after a graceful GOAWAY.

Under a full failure the core opens one bundle of "a transport + up to 3
requests" in ~3 seconds instead of hundreds of cycles per second. When the
server comes back, the first successful stream clears the backoff; the core does
not need a restart.

## 3. Implementation

[transport/v2rayxhttp/xmux.go](../../../transport/v2rayxhttp/xmux.go):

- `xmuxClient`: `consecFails atomic.Int32`, `failing atomic.Bool`, a backlink
  `manager`. `noteFailure()` increments; at the threshold it sets `failing` and
  calls `manager.noteBreakerTrip()`. `noteSuccess()` zeroes the counter and
  clears the manager's backoff (cheap: an atomic gate `backoffArmed`, the mutex
  is taken only when the backoff is armed).
- The classification is centralised in `xmuxClient.roundTrip`: an error or a
  status ≠ 200 → `noteFailure`. The call sites are not touched.
- `evictCause`: a new cause `"failing"`.
- `xmuxManager`: `backoffDelay`/`blockedUntil` under `m.access`;
  `noteBreakerTrip` doubles with a clamp [100ms, 3s]. Every
  opening goes through `openLocked`, the only gate: inside the window it
  returns `(nil, remainder)`, after it — a transport, and the window starts
  anew. `acquireContext(ctx)` is the wait loop, ctx-aware; a reset of the
  backoff wakes it (`backoffOver`).
- Thresholds/timings are package variables (a test seam, like
  `packetUpPostTimeout`): `xmuxBreakerThreshold = 3`,
  `xmuxBackoffInitial = 100ms`, `xmuxBackoffCap = 3s`.

[transport/v2rayxhttp/conn.go](../../../transport/v2rayxhttp/conn.go):

- `connBreaker`, shared by the conns of all modes: a flag `localClosed atomic.Bool` (set
  in `Close()` and on the expiry of the read deadline — BEFORE the reader is
  closed, so that the awakened `Read` already sees it). In `Read`: `err == nil`
  → a one-time `noteSuccess` (a gate field, there is one reader per conn); a
  remote error → `noteFailure`.
- `packetConn.post`: after `drainAndClose` — `noteSuccess`.

[transport/v2rayxhttp/client.go](../../../transport/v2rayxhttp/client.go)
/ `DialContext`: the connection is taken through `c.xmux.getContext(ctx)`.

**A [SPEC 059](../059-XHTTP_XMUX/SPEC.md) bug, independent of the breaker.** `newSplitConn` accepted a
parameter `xmux *xmuxRelease` and did not write it into the struct — the field
stayed nil. So `c.xmux.release()` in `splitConn.Close()` and `splitConn.fail()`
was a nil no-op: stream-up never returned the pooled connection, `openUsage`
only grew, and a connection taken out of rotation was never torn down (the
deferred teardown waits for `openUsage <= 0`). With `max_concurrency` it also
displaced reuse: the pool counted long-dead streams as busy. Fixed by writing
the field; the breaker needs the same field for `noteRead`.

[transport/v2rayxhttp/meta.go](../../../transport/v2rayxhttp/meta.go)
/ `applyUplinkData`: `request.GetBody`.

## 4. What is not done and why

- **Counting a stream that worked and then broke.** The first drained POST or
  the first read of a stream is a success and resets the counter, even if the
  stream is cut a second later. So on a path that cuts every stream in the
  middle of the upload (the CDN of issue #14) the breaker does not trip; it
  catches a path that lets nothing through. Counting such breaks would retire
  healthy connections behind a CDN that cuts long streams by a timer. The CPU
  load of issue #14 was removed by
  [082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md).
- **Telling the failure causes apart** (GOAWAY vs RST vs timeout): the breaker
  does not care — any steadily dying path should fade out the same way.
- **Health check / half-open state**: the first dial after the window is the
  probe; a separate prober is an extra entity.

## 5. Verification

Unit tests (fake transports, as in `xmux_test.go`; timings through variables):

- 3 roundTrip errors in a row → `evictCause() == "failing"`, the connection is
  evicted, `get()` after that gives a new transport.
- A success between errors resets the counter — no trip happens.
- Trip #1/#2/#3 → a window of 100/200/400ms; the 3s ceiling; a success resets.
- `getContext` waits in the backoff window; a ctx cancel returns an error at once.
- The default pool of three: no growth inside the window, one transport per
  elapsed window, growth resumes after a success; at the ceiling of
  `max_concurrency` the dial waits and is woken by a success
  (`breaker_pool_test.go`).
- Read classification: a remote body error = failure; `io.EOF` and a local
  Close/deadline = neutral; the first successful Read = success.
- An upload POST carries `GetBody`, a repeated call returns the same
  payload from offset zero.

Field: the scenario of issue #14 (a CDN cutting upload streams) — the CPU does
not stick at 100%, after the speedtest is closed the load subsides by itself.
The reporter confirmed this on `lx.35` (2026-09-06).
