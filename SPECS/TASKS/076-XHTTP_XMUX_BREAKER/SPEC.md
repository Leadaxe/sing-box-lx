# SPEC 076 — XHTTP XMUX: circuit breaker for a reconnect storm

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bugfix) — client transport (CONSTITUTION §3.6) |
| Status | D (done) — code + tests + build; the reporter of issue #14 confirmed the combination on `lx.35` (2026-09-06, ticket closed 2026-09-08); in the field with `v1.14.0-lx.29` without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Related | [[SPECS/TASKS/059-XHTTP_XMUX]] (the connection pool — the insertion point) · [[SPECS/TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE]] (the conn lifecycle, `fail()`) · issue [Leadaxe/sing-box-lx#14](https://github.com/Leadaxe/sing-box-lx/issues/14) |

## 1. Problem

The field case (issue #14, device-verified): XHTTP `packet-up` through a CDN
that cuts HTTP/2 streams with `INTERNAL_ERROR` during upload. Every reset kills
the VLESS connection → the application immediately reopens → a new stream →
another reset. The dial→reset→dial cycle spins at the speed of the channel and
pins both cores of an ARM64 router at 100% **until the core is restarted**.

The CPU profile confirmed the reconstruction: 94% of the time is `ReadFrame` —
reading 9-byte frame **headers** (a storm of service RST_STREAM/SETTINGS, not
data), plus 17% in `tls.handshakeContext` — recreating connections.

The pool (SPEC 059) has no mechanism that damps this cycle:

- `evictCause` considers a connection dead only if **we ourselves** closed it
  (`IsClosed`). A transport that steadily returns errors on every request stays
  in the pool and is handed to new streams.
- A failed dial is not slowed down in any way: `fail()` releases the pool, the
  next attempt goes right away.

The errors are the CDN's fault. A never-fading 100% CPU from someone else's
errors is ours.

> **Clarification 2026-09-05 (profile with `lx.30`).** The reconstruction above
> explains the load *during* the resets, but not "hangs until restart". At the
> moment of "hangs" there are no frames from the CDN: the x/net readLoop at the
> *consumer* of the outbound's conn spins on the `http2.StreamError` type that
> leaked outward. The root and the fix are in
> [[SPECS/TASKS/082-H2_STREAM_ERROR_TYPE_LEAK]]; the breaker of this spec stays
> as a protection against the reconnect cycle, but it has nothing to do with
> the spin.

A side finding from the same logs: on an upload POST at GOAWAY —
`cannot retry err [...] after Request.Body was written; define
Request.GetBody to avoid this error`. The payload already lies in a copy as a
`[]byte`, but `GetBody` is not set, and http2 cannot transparently repeat the
request on a new connection — the session fails for nothing.

## 2. Contract

The config does not change. The behaviour changes only under failure:

**Breaker (per pooled connection).** Each `xmuxClient` has a counter of
consecutive stream failures. A failure is any of:

- `RoundTrip` returned an error;
- the response came with a status ≠ 200 (all XHTTP endpoints expect exactly 200);
- the body of the download stream died of a **remote** error (not `io.EOF`, not
  our local Close/deadline).

A success (the counter resets to 0) is real data, not headers:

- an upload POST finished with 200 and the body was read to the end (`sendPacket`);
- the first successful `Read` of the download body on the stream.

The counter reached the threshold (**3**) → the connection is marked `failing`
→ `evictCause` throws it out at the nearest `get()`, the teardown is deferred
(live streams finish their work, as with any 059 eviction).

**Backoff (per manager).** Every breaker trip doubles the delay before opening a
**new** transport: 100ms → 200 → 400 → … → a ceiling of **3s** (the owner's
decision, issue thread 2026-08-26). The delay applies only when the pool is
empty and the dial needs a new transport: a live connection from the pool is
handed out without waiting. Any success (by the definition above) resets both
the counters and the backoff. The wait respects the dial's context.

**GetBody (packet-up upload).** `applyUplinkData` in the body placement sets
`request.GetBody`, which returns a fresh reader over the same payload — http2
silently retries the POST itself after a graceful GOAWAY.

The outcome under a full failure: instead of hundreds of cycles per second —
one bundle of "a transport + up to 3 requests" in ~3 seconds; when the server
comes back, everything recovers on the first successful stream, without
restarting the core.

## 3. Implementation

[transport/v2rayxhttp/xmux.go](../../../transport/v2rayxhttp/xmux.go):

- `xmuxClient`: `consecFails atomic.Int32`, `failing atomic.Bool`, a backlink
  `manager`. `noteFailure()` increments; at the threshold it sets `failing` and
  calls `manager.noteBreakerTrip()`. `noteSuccess()` zeroes the counter and
  clears the manager's backoff (cheap: an atomic gate `backoffArmed`, the mutex
  is taken only when the backoff is really armed).
- The classification is centralised in `xmuxClient.roundTrip`: an error or a
  status ≠ 200 → `noteFailure`. The call sites are not touched.
- `evictCause`: a new cause `"failing"`.
- `xmuxManager`: `backoffDelay`/`blockedUntil` under `m.access`;
  `noteBreakerTrip` doubles with a clamp [100ms, 3s]. `get()` returns
  `(client, wait)`: the pool is empty and the backoff window is open →
  `(nil, remainder)`. `getContext(ctx)` is the wait loop, ctx-aware.
- Thresholds/timings are package variables (a test seam, like
  `packetUpPostTimeout`): `xmuxBreakerThreshold = 3`,
  `xmuxBackoffInitial = 100ms`, `xmuxBackoffCap = 3s`.

[transport/v2rayxhttp/conn.go](../../../transport/v2rayxhttp/conn.go):

- `streamConn`/`splitConn`/`packetConn`: a flag `localClosed atomic.Bool` (set
  in `Close()` and on the expiry of the read deadline — BEFORE the reader is
  closed, so that the awakened `Read` already sees it). In `Read`: `err == nil`
  → a one-time `noteSuccess` (a gate field, there is one reader per conn); a
  remote error → `noteFailure`.
- `sendPacket`: after `drainAndClose` — `noteSuccess`.

[transport/v2rayxhttp/client.go](../../../transport/v2rayxhttp/client.go)
/ `DialContext`: `c.xmux.get()` → `c.xmux.getContext(ctx)`.

**A finding along the way (a SPEC 059 bug, independent of the breaker).**
`newSplitConn` accepted a parameter `xmux *xmuxRelease` and **did not write it
into the struct** — the field stayed nil. So `c.xmux.release()` in
`splitConn.Close()` and `splitConn.fail()` was a nil no-op: stream-up **never**
returned the pooled connection, `openUsage` only grew, and a connection taken
out of rotation was never torn down (the deferred teardown waits for
`openUsage <= 0`). With `max_concurrency` it also displaced reuse: the pool
counted long-dead streams as busy. Fixed by writing the field; the breaker
needs the same field for `noteRead`, which is why the finding surfaced here.

[transport/v2rayxhttp/meta.go](../../../transport/v2rayxhttp/meta.go)
/ `applyUplinkData`: `request.GetBody`.

## 4. Deliberately not done

- **Backoff on opening additional connections while the pool is non-empty**
  (the `max_connections` branch, the all-at-the-concurrency-ceiling branch): in
  a storm the pool is empty — these branches do not take part; blocking them
  would stall healthy dials because of the tail errors of dying streams.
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
- Read classification: a remote body error = failure; `io.EOF` and a local
  Close/deadline = neutral; the first successful Read = success.
- A `sendPacket` request carries `GetBody`, a repeated call returns the same
  payload from offset zero.

Field: the scenario of issue #14 (a CDN cutting upload streams) — the CPU does
not stick at 100%, after the speedtest is closed the load subsides by itself.
Waits for a run by the reporter.
