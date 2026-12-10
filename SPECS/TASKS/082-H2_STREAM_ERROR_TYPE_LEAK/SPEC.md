# SPEC 082 — Leak of the `http2.StreamError` type from transport conns: a readLoop spin at the consumer

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bugfix) — client transports (CONSTITUTION §3.6) |
| Status | D (done, device-verified) — code + tests + build; commits `9d96cef5e` (XHTTP), item 3 — `v2rayhttp`/`v2raygrpclite`; the issue #14 reporter confirmed on `lx.35` (2026-09-06: no readLoop in `runnable`, CPU normal), ticket closed 2026-09-08. Upstream closed the class in `sing` v0.9.6 (`baderror.WrapH2`, sing-box `18b031701`, sync [095](../051-UPSTREAM_MERGES/HISTORY.md#sync-095)): the wrappers in `v2rayhttp`/`v2raygrpclite` were removed, the files equal upstream; `HideStreamError` in the fork-native `v2rayxhttp` stays |
| Branch | `lx` |
| Related | [[SPECS/TASKS/076-XHTTP_XMUX_BREAKER]] (the previous, incomplete reconstruction of the same ticket) · [[SPECS/TASKS/077-XHTTP_DIAL_CTX_CONTRACT]] · issue [Leadaxe/sing-box-lx#14](https://github.com/Leadaxe/sing-box-lx/issues/14) |

## 1. Problem

Issue #14: XHTTP through a CDN that cuts upload streams with `INTERNAL_ERROR`.
On upload the ARM64 router's CPU goes to 100% and **does not let go until the
core is restarted**. SPEC 076 (breaker + backoff + `GetBody`) and SPEC 077
(the dial-ctx contract) did not remove the symptom — the reporter sent a profile from `lx.30`.

The reconstruction in SPEC 076 §1 ("a storm of service frames, the cycle
dial→reset→dial") turned out to be incomplete: it explained the load *during* the
resets, but not "hangs afterwards until you restart". The profile from `lx.30`
showed that at the moment of "hangs" there are no frames from the CDN at all.

## 2. Mechanism (every step checked against the x/net v0.57.0 and crypto/tls sources)

1. The CDN resets the download stream. `transportResponseBody.Read` returns the
   **value** `http2.StreamError{ID, INTERNAL_ERROR, errFromPeer}`.
   Our `packetConn.Read` / `streamConn.Read` / `splitConn.Read`
   (and `readerErr` from a failed raise), and above them `vless.Conn.Read`,
   returned it **as is**. The line in the reporter's log
   `connection download closed: stream error: stream ID 21; INTERNAL_ERROR;
   received from peer` is exactly this error, having reached the relay.
2. For a relay it is harmless. But if the outbound's conn is read by an **x/net h2 client
   over crypto/tls** — DoH with `detour`, rule-set `download_detour`,
   a chained outbound — the chain is fatal:
   - `crypto/tls.readRecordOrCCS`: a reader error that is not a
     `net.Error` **sticks** in `c.in.err` and is returned on every Read
     before touching the network (`conn.go:637` in go1.25/1.26);
   - `http2.Framer.ReadFrame` passes the reader's error through unchanged;
   - `clientConnReadLoop.run` (`transport.go:1886`): `err.(StreamError)`
     → `streamByID(foreign ID)` → nil → `continue`. The branch is meant for
     errors of the framer's *own* and cannot tell a foreign one.
3. The result is an endless loop with zero syscalls. Nothing stops it:
   `run()` does not check `cc.closed`, closing the underlying conn does not help
   (the stuck error is returned first), `CloseIdleConnections` is irrelevant.

**Evidence from the `lx.30` profile** (cpu 30 s = 191% CPU; goroutines at the peak):
`ReadFrameForHeader` 0.10 s out of 36.58 s in `ReadFrame` — no frame bodies;
`readRecordOrCCS` 1.13 s flat **with no children** — neither `readFromUntil` nor
`decrypt`; two readLoop goroutines in `runnable` at `transport.go:1886`;
the spinning conns are on `crypto/tls`, the live traffic to the CDN is on `utls`.
`runtime._panic.*` in the profile = deferreturn overhead of the fast path of
`handshakeContext` (handshakes are finished), not panics.

The same class of leak is in `v2rayhttp.HTTP2Conn` and `v2raygrpclite.GunConn`:
`baderror.WrapH2` turns only `CANCEL` and local closes into `net.ErrClosed`,
`INTERNAL_ERROR`/`PROTOCOL` pass straight through.

## 3. Contract

The config and the wire do not change. One rule: **the `http2.StreamError` type does not
cross the boundary of a transport conn.**

- `common/badh2.HideStreamError(err)`: `StreamError` (bare or wrapped,
  checked with `errors.As`) → `*RemoteStreamError` with the same text and
  **deliberately without `Unwrap`** — `errors.As` at the consumer must not
  reach it either. `io.EOF`, `nil`, other errors — unchanged.
- Points: XHTTP — three `Read`s (after `noteRead`: the SPEC 076 breaker
  classifies the raw error) and three `setupReader`s (`readerErr`);
  `v2rayhttp.HTTP2Conn` — `Read` (on top of `WrapH2`) and `Setup`;
  `v2raygrpclite.GunConn` — `Read` (on top of `WrapH2`) and `setup`.
- The text in users' logs does not change — complaints stay
  comparable by it.

We do not do: the `Write` path (a write error in x/net does not loop — it goes
into `writeRequest` and aborts the stream); protection on the consumer side (a wrapper of the
raw conn before `aTLS.ClientHandshake` in `common/tls`) — deferred, item 3
covers all producers in the core; a fork/patch of x/net — in v0.58.0 `run()` is
the same, we do not file an upstream issue ([[upstream-banned-no-contributions]]).

## 4. Tests

- `common/badh2`: a unit for the wrapper (text, absence of the type, wrapped
  via `E.Cause`, passthrough of `io.EOF`/`nil`/others).
- `transport/v2rayxhttp/stream_error_test.go` —
  **`TestStreamErrorDoesNotSpinConsumerReadLoop`**: the §2 mechanism in
  miniature — an `http2.Transport` (the consumer) over our `streamConn`,
  whose body returns a `StreamError`. With the fix off: 13 185 319
  body reads in 3 s, `RoundTrip` dies only by the context. With the fix:
  `RoundTrip` fails at once, ≤16 reads. The field spin was reproduced on a Mac.
- `v2rayhttp`/`v2raygrpclite`: a body read and a failed late-setup do not return
  a `StreamError`.

## 5. Field check and remainder

- The criterion on `lx.35`: the same speedtest, at the peak
  `goroutine?debug=2` shows no `clientConnReadLoop).run` in `runnable`.
- The reporter was asked for a config: which consumer went through the XHTTP outbound
  (DoH `detour` / rule-set `download_detour` / chain). Does not block.
- The VerentiX variant (hard-close of `ClientConn` on `INTERNAL_ERROR`) put out the
  spin along the way, on the consumer side; rejected as the wrong layer.

## Files

- `common/badh2/stream_error.go`, `common/badh2/stream_error_test.go`
- `transport/v2rayxhttp/conn.go` (markers `lx: SPEC 082`),
  `transport/v2rayxhttp/stream_error_test.go`
- `transport/v2rayhttp/conn.go`, `transport/v2rayhttp/stream_error_test.go`
- `transport/v2raygrpclite/conn.go`, `transport/v2raygrpclite/stream_error_test.go`
