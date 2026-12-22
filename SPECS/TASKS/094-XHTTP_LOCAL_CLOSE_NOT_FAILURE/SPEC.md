# SPEC: 094 — XHTTP_LOCAL_CLOSE_NOT_FAILURE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — two defects at the xhttp-conn boundary, both ours (the fork-native package `transport/v2rayxhttp`) |
| Status | D (done) — both changes are in the tree, the guard tests in `breaker_test.go` red/green, the package under `-race`, vet and tests as in CI, the `lx-test` stands green, `lx-build` + `check`; a live A/B stand 2026-09-24 (§3.4): ERROR lines 13/13/15 → 0/0/0 with the same connections and all curl 200; the reporter's field confirmation (§3.5) is still ahead; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Base | `4ca8e8974` (v1.14.1-lx.8) |
| Related | [076](../076-XHTTP_XMUX_BREAKER/SPEC.md) (the breaker, which holds defect 1), [082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) (the model for defect 2: do not let h2 specifics out of the conn), [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) (the conn-scoped request context), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) (mass `Close()` through `interrupt_exist_connections`) |

Before this task XHTTP nodes under urltest were evicted from the pool for no reason, and the core log was full of errors on successful requests. The request is [LxBox #148](https://github.com/Leadaxe/LxBox/issues/148) (theyusa, 2026-09-19, core lx.4): "XHTTP nodes under urltest in a selector with `interrupt_exist_connections: true` are cyclically pushed out, the log is full of `connection download closed: http2: response body closed`, WS on the same server is clean". The app side's reconnaissance of 2026-09-24 (a stand on a Mac with two live `vless+xhttp+reality` nodes, a unit probe of the breaker) cleared LxBox and `lx_idle_suspend` of suspicion and found two defects in the core. `transport/v2rayxhttp` did not change between lx.4 and lx.8, so the upgrade alone does not close the complaint.

---

## 1. Defects

### 1.1 The breaker counts our own cancellation as a stream failure

`xmuxClient.roundTrip` (`transport/v2rayxhttp/xmux.go`) calls `noteFailure()` on any `RoundTrip` error. The `stream-up` requests (download GET and upload POST) and the `packet-up` upload POST live on a conn-scoped context ([SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)); the conn's `Close()` sets `localClosed`, closes the reader and at the end calls `cancel()`. A still-live `RoundTrip` returns `context.Canceled`, and the breaker records it as a failure. Three such cancellations in a row — `evictCause = "failing"`: a healthy pooled connection is evicted, and the manager gets a backoff for opening a new one.

`localClosed` protects only the body read path (`connBreaker.noteRead`); `roundTrip` does not know about it. In the field a mass `Close()` comes from `interrupt_exist_connections: true` on the selector and urltest: each change of selection closes a batch of conns ([SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md)). The reporter has six variants of one server under urltest with close latency, so the selection flaps and cancellations come in series.

Xray has no breaker: the `failing` cause and the backoff are our mechanism ([SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)).

### 1.2 Our `Body.Close()` is visible to the relay as an error

`streamConn.Read` / `splitConn.Read` / `packetConn.Read` pass the body read error out as is (after `HideStreamError`). When the body was closed by us (the conn's `Close()`, an expired read deadline), a blocked `Read` wakes up with `http2: response body closed` (h2, `errClosedResponseBody`) or `http: read on closed response body` (h1). `E.IsClosedOrCanceled` from sing does not know these sentinels, and the upstream relay (`route/conn.go`) writes `connection download closed: …` at ERROR. On a live node each successful request (HTTP 204, 6 out of 6 on the stand) gives one such line with zero evictions. With WS the body is closed by a path the relay recognizes, so the reporter sees errors in the log only for XHTTP.

---

## 2. Solution

### 2.1 The breaker predicate

In `xmuxClient.roundTrip` an error with `errors.Is(err, context.Canceled)` is not counted as a stream failure. An error of this kind arises only on our side: the conn-scoped `cancel()` from `Close()` or a cancellation by the caller. A server, a CDN and DPI give `http2.StreamError`, `ECONNRESET`, `io.EOF`, GOAWAY errors — these stay failures. `context.DeadlineExceeded` also stays a failure: a `RoundTrip` that got no headers before the deadline on a pooled h2 connection is the case the breaker catches (a half-alive peer, [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)).

Not done: threading `localClosed` into `roundTrip`. That is four call sites for the same result, and such a check would wrongly count as a failure a cancellation by the caller, which has nothing to do with the health of the pooled connection.

The error shape was checked: `x/net/http2` on `ctx.Done()` returns `cancelRequest(cs, ctx.Err())`, so `context.Canceled` arrives unwrapped; h1 (`net/http`) and h3 (`quic-go/http3`) return `ctx.Err()` under the same contract.

### 2.2 A body closed by us = `net.ErrClosed`

In the three `Read` methods after `noteRead` (the breaker classifies the raw error, the order from [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) is kept) the error goes through `connBreaker.outboundErr`: if `err != nil && localClosed`, `net.ErrClosed` goes out, and when the body was closed by an expired read deadline — `os.ErrDeadlineExceeded` (a timeout must stay a `net.Error` with `Timeout() == true`, [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md); `readDeadline.dead` is closed only on expiry, `stop()` does not touch it, so this is distinguishable). `io.EOF` is not replaced, even under the gate: a clean server finish racing with our `Close()` stays a clean finish. The exception is `packet-up` closed with undelivered uploads: there every `Read` after `Close()` answers `net.ErrClosed` ([SPEC 141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)). The gate is on `localClosed`, not on the sentinel text: `errClosedResponseBody` and `errReadOnClosedResBody` are not exported, and because of this race the flag is set before the reader is closed. A remote error (`StreamError`) does not fall under the gate: `localClosed` is not set for it.

The change is at the conn boundary, not in `route/conn.go`: that file is upstream, a new seam to classify someone else's sentinel contradicts §2 of the constitution, and the [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) precedent already keeps the h2 specifics inside the package. It also closes the variants `dl=h1`/`dl=h3`, which a relay change could not reach uniformly.

`v2rayhttp` and `v2raygrpclite` read bodies through the same paths; the same symptom is possible there, but there is no request — out of scope, noted in FEATURE 002 as "what to watch".

### 2.3 Boundaries

- `option/` does not change: no new keys, no defaults; the wire does not change.
- The breaker, the backoff and the other eviction causes ([SPEC 059](../059-XHTTP_XMUX/SPEC.md)/[076](../076-XHTTP_XMUX_BREAKER/SPEC.md)) do not change.
- `lx_idle_suspend` does not apply to XHTTP and is not touched.
- The LxBox message text "re-syncing tunnel (heartbeat/streams were paused)" is on the app side, the owner's decision.

---

## 3. Acceptance criteria

1. `breaker_test.go`: three `roundTrip` calls with `context.Canceled` in a row do not change `evictCause()` and do not set a backoff; the same scenario with `context.DeadlineExceeded` and with a remote error (`ECONNRESET`, `http2.StreamError`) still gives `failing` (red check: without the change the first test is red).
2. A unit on the `Read` of each of the three conns: a reader whose `Read` after `Close()` returns `errors.New("http2: response body closed")` gives `net.ErrClosed` outward; after an expired read deadline — `os.ErrDeadlineExceeded`; without `Close()` the same error passes as is; `io.EOF` (with and without `Close()`) and `StreamError` are not replaced.
3. `go test -race ./transport/v2rayxhttp/...` and `lx-test` are green; `make -f Makefile.lx lx-build`; CI under all tag sets.
4. The stand from the reconnaissance (two live `vless+xhttp+reality` under urltest in a selector, `interrupt_exist_connections: true`): selector switches on a live stream — zero ERROR lines `connection download closed` on successful requests and zero `evicted … cause=failing` without real failures. Done 2026-09-24 (the app side's stand, the script and the core configs, six runs in a row on the same nodes: `auto` and `stream-up` with four selector switches on a live 60 MB download and six switches with requests; `flap` — four outbounds under urltest with `interval: 10s`, `tolerance: 50`, six ticks):

   | Run | curl | ERROR `response body closed` | `cause=failing` | `opened connection` |
   |---|---|---|---|---|
   | lx.8 auto / stream-up / flap | all 200 | 13 / 13 / 15 | 0 / 0 / 0 | 2 / 2 / 4 |
   | HEAD auto / stream-up / flap | all 200 | 0 / 0 / 0 | 0 / 0 / 0 | 2 / 2 / 4 |

   The core with the fix has zero ERROR lines of any kind; the closures of interrupted streams went to trace. No regression: the same connections, all requests 200, the selector switches on a live download were accepted. Defect 1.1 did not show up live on these nodes either in the base or in the fix (`failing` = 0): the server answers fast, and the upload POST is not caught by `Close()` in flight; its proof stays with the unit `TestRoundTripLocalCancelIsNeutral` (red check). The logs (masked) are in the app side's stand, `issue148/ab_report.md`.
5. The field confirmation by the #148 reporter on the core with the fix (through LxBox after the pin bump) — still ahead; the owner closed the task on 2026-11-14 without it.

## 4. What to watch

- `golang.org/x/net/http2` and `net/http`: returning `ctx.Err()` from `RoundTrip` unwrapped — run `breaker_test.go` on every bump; if a library starts wrapping, the predicate moves to `errors.Is` along the chain (it is `errors.Is` already) — it breaks only if the sentinel is replaced.
- `common/interrupt` and [SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md): a mass `Close()` stays the ordinary path; a new way of closing a conn bypassing `Close()` (for example a direct `reader.Close()`) will bypass `localClosed` and bring defect 1.2 back.
