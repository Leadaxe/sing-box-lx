# SPEC: 108 — MASQUE_UNBOUNDED_WAITS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — three unbounded waits in the masque outbound: the node hangs with no error |
| Status | D (done) — 2026-09-28: code and unit tests in the tree, released in v1.14.2-lx.7; not run against live WARP; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Source | Findings N3, N5, N6 of research [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) |
| Related | [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) (`vhttp: auto`), [022](../022-LX_DEEP_AUDIT/SPEC.md) (the same class: CONNECT on h2 without a context) |

## 1. Behavior

| Situation | Behavior |
|---|---|
| `vhttp: auto`, h2 remembered, h2 stopped coming up | The memory is reset, h3 is tried in the same attempt. If h3 comes up, h3 is remembered. If both fail, the error carries both causes, and the next dial starts with h3 |
| The same, the dial is canceled by the caller | h3 is not tried, the memory is kept: a cancellation is not a verdict on the leg |
| `vhttp: h2` set explicitly | h3 is never tried |
| Closing an h2 tunnel with a stuck write | `Close()` returns at once: the socket is closed, the stuck write gets an error |
| Closing an h2 tunnel with no stuck write | `RST_STREAM` is sent before closing, the write is limited to one second |
| The server accepted the QUIC connection and did not answer CONNECT-IP | The wait for the answer is aborted by the dial context; in `auto` the abandoned h3 leg ends together with its connection |
| The CONNECT-IP answer was received, the dial context is canceled later | The tunnel is unaffected |

## 2. Defects

### 2.1 An h2 win in `auto` was irreversible

`auto` remembers the leg on which the tunnel came up, so that the h3 timeout is paid once.
The branch for a remembered h2 returned an error on failure and did not touch the memory: after
a network change to one where TCP is closed and UDP is open, the node failed every dial until
the process restarted. The reverse situation (h3 remembered, it failed) worked: the common `auto`
path goes h3 → h2.

Fix: a failure of the remembered h2 not caused by a caller cancellation resets the memory and
hands control to the common `auto` path, which does not retry h2 in this attempt.
The wall-clock fallback timer is switched off here — there is nowhere left to fall to, and a slow
h3 is waited for until it answers or the dial is canceled; the leg's own handshake budget stays in force.

### 2.2 `Close()` on h2 waited for the writer

A packet write holds the write mutex for the whole `Write`, which has no deadline.
`Close()` took the same mutex to send `RST_STREAM`, and only then closed the
socket. On a path that stopped accepting data, `Close()` queued behind the
stuck write until the kernel's TCP timeout; behind it stood the session teardown and
`Outbound.Close()`, and dials got a dead session.

Fix: `Close()` sets a write deadline and takes the mutex only if it is free
(`TryLock`). `RST_STREAM` on a connection with a single stream is a courtesy: a busy
mutex means a write is in progress, and closing the socket releases it.

### 2.3 `ReadResponse` on h3 without a context

`http3.RequestStream.ReadResponse` does not take a context. If the endpoint completed
the QUIC handshake, answers keepalive and stays silent on CONNECT, the wait lasted as long as the
connection was alive. With `vhttp: h3` this held the tunnel assembly mutex — all dials of the node waited.
In `auto` the fallback fired on the timer, but the abandoned h3 leg stayed hanging together
with its QUIC connection.

Fix: while the response is being read, stream cancellation (`CancelRead`
and `CancelWrite`) is bound to the context; once the response is received the binding is removed.

## 3. Touch zone

| File | What |
|---|---|
| `protocol/masque/outbound.go` | `connect`: the remembered-h2 branch, timer switch-off, `forgetNetwork`; inside the `lx:begin masque-auto` block |
| `transport/masque/client_h2.go` | `Close`, the `h2CloseGrace` constant |
| `transport/masque/masque.go` | `readResponse`, the `responseStream` interface |
| `protocol/masque/auto_h2_recover_lx_test.go` | new, 5 tests |
| `transport/masque/hang_lx_test.go` | new, 4 tests |

Upstream files are untouched: all three are ours. On the move to 1.15 the task goes away together
with the transport if option A from [107 §8](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) is chosen;
the behavior from §1 must then be kept — in the upstream client silence after
CONNECT does not start the fallback.

## 4. Boundaries

- A packet write on h2 is still without a deadline: a stuck write is released by
  closing the tunnel, not on its own. Detecting a dead path on h2 (PING, read deadline,
  window accounting) is finding N4, not here.
- `CloseWithError` for the QUIC connection is finding N8, not here.
- A network change as an event is not handled (N11): the `auto` memory is reset when
  a leg fails.

## 5. Acceptance criteria

| # | Criterion | Check | Result |
|---|---|---|---|
| 1 | A failure of the remembered h2 leads to an h3 attempt in the same dial, order `h2,h3`, each leg once | `TestAutoRememberedH2FailureTriesH3` | green; red on the code before the fix |
| 2 | When both legs fail the error carries both causes, the memory is reset | `TestAutoRememberedH2FailureForgetsOnTotalFailure` | green; red before the fix |
| 3 | A slow h3 after an h2 failure is not cut off by the fallback timer | `TestAutoRememberedH2FailureWaitsForSlowH3` | green; red before the fix |
| 4 | A dial cancellation does not start h3 and does not reset the memory | `TestAutoRememberedH2KeptOnCallerCancellation` | green |
| 5 | An explicit `h2` does not turn into h3 | `TestFixedH2NeverTriesH3` | green |
| 6 | `Close()` returns with a stuck write, the write gets an error | `TestH2CloseDoesNotWaitForStuckWriter` | green |
| 7 | With no stuck write `RST_STREAM` goes to the peer | `TestH2CloseSendsResetWhenIdle` | green |
| 8 | Reading the response is aborted by the context with its error | `TestReadResponseHonoursContext` | green |
| 9 | Canceling the context after the response does not touch the stream | `TestReadResponseReleasesStreamOnSuccess` | green |
| 10 | Existing tests of `protocol/masque`, `transport/masque` | `go test` with `with_quic,with_gvisor`, including `-race` on the new ones | green |
| 11 | Live WARP: the tunnel comes up on h3 and h2, a network change with h2 remembered | a run through the launcher or LxBox | not done |

A red check of criteria 6–9 on the code before the fix was not done: the tests reference
new symbols and do not build on the old code.
