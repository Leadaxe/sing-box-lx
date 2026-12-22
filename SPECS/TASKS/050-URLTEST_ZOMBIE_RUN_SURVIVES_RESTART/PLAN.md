# PLAN: 050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

> ⚠️ The plan is partly outdated. The `watchDialContext` guard (level 2a below) was removed by [task 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md); the current design is in [SPEC.md](SPEC.md), requirement R2.

## Contents

- [The order of fixes is set by dependency, not by convenience](#the-order-of-fixes-is-set-by-dependency-not-by-convenience)
- [Level 1 — deadlines on the XHTTP conn (the root)](#level-1--deadlines-on-the-xhttp-conn-the-root)
- [Level 2 — ctx cancellation on dial breaks the handshake](#level-2--ctx-cancellation-on-dial-breaks-the-handshake)
- [Level 3 — the group's `Close()` cancels the run](#level-3--the-groups-close-cancels-the-run)
- [Files changed](#files-changed)
- [Stand](#stand)
- [Risks](#risks)

## The order of fixes is set by dependency, not by convenience

`batch.Wait()` is a plain `wg.Wait()`
(`sing@v0.8.12.../common/batch/batch.go:76`): it **does not listen to ctx
cancellation**. The cancellation of the context that `batch.New` returns
reaches only the tasks that check it themselves.

The conclusion that defines the whole plan: **level 3 alone does not solve the
problem.** Even if we cancel the group ctx in `Close()`, we do not unblock
`Wait()` until the tasks themselves learn to finish on cancellation. And a task
finishes on cancellation only if level 1 or 2 wakes it. So 1 and 2 are
mandatory, 3 is what makes the result observable and closes the diagnostic
criterion.

## Level 1 — deadlines on the XHTTP conn (the root)

`transport/v2rayxhttp/conn.go`. Currently `streamConn` and `splitConn` return
`os.ErrInvalid` on all three `Set*Deadline`. We replace that with a working
implementation.

Mechanics: `io.Pipe` has no deadlines, but `PipeWriter.CloseWithError(err)`
instantly unblocks a hanging `Write` with that error. So a deadline is a timer
that on expiry calls `CloseWithError(os.ErrDeadlineExceeded)`.

```go
type deadlinePipe struct {
	writer *io.PipeWriter
	access sync.Mutex
	timer  *time.Timer
}

// setWriteDeadline (re)arms the timer: an expired deadline breaks a hanging Write
// with os.ErrDeadlineExceeded, a zero time clears the deadline.
func (d *deadlinePipe) setWriteDeadline(t time.Time) error {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if t.IsZero() {
		return nil
	}
	delay := time.Until(t)
	if delay <= 0 {
		d.writer.CloseWithError(os.ErrDeadlineExceeded)
		return nil
	}
	d.timer = time.AfterFunc(delay, func() {
		d.writer.CloseWithError(os.ErrDeadlineExceeded)
	})
	return nil
}
```

The read side: in `streamConn` a read runs into `<-c.created` and then into
`reader.Read`; in `splitConn` straight into `reader.Read`. Both are HTTP
response bodies, interrupted by `reader.Close()`. We implement
`SetReadDeadline` with the same timer closing the reader (for `streamConn` —
taking into account that the reader may not be bound yet: then we close after
`created`, or set a flag that `Read` will check).

`SetDeadline` = both. The timers are stopped in `Close` so they do not leak.

**Why not "just remove `NeedAdditionalReadDeadline`":** this method tells the
upper layers that the conn does not support deadlines and an external wrapper is
needed. After R1 it should be reconsidered, but that is a separate decision — at
the implementation stage check who reads it, and do not change the behavior
blindly.

`packetConn` (packet-up) is already cancellable — it holds `c.ctx` and checks it
in `sendPacket`; no changes are needed there, only verify that `Set*Deadline` do
not interfere (it has no deadlines now — add them on the same pattern for
uniformity, if that does not pull in too much).

## Level 2 — ctx cancellation on dial breaks the handshake

Two points, both ours.

**2a. `transport/v2rayxhttp/conn.go` — a ctx guard in `dialStreamOne`/`dialStreamUp`.**
The conn is handed up before `RoundTrip` has actually brought the stream up.
Until the conn becomes working, cancellation of the dial ctx must close the
pipe:

```go
// lx: 050 — the conn is handed up before RoundTrip is ready; until the stream
// is up, cancelling the dial context must free a hanging Write (otherwise a
// handshake over this conn cannot be interrupted by anything).
go func() {
	select {
	case <-ctx.Done():
		conn.closeWithError(ctx.Err())
	case <-conn.created:
	}
}()
```

The guard must finish on `conn.created` — otherwise it outlives the dial and
will break an already working user connection when the dial context is
cancelled (this is requirement R4).

**2b. `protocol/vless/lx_encryption.go` — a deadline around `Handshake`.**
`ClientInstance.Handshake` does not take a ctx (we do not touch the [SPEC 032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md)
wire), but the conn under it now supports deadlines — so the handshake can be
bounded from outside:

```go
func (h *vlessDialer) wrapEncryption(ctx context.Context, conn net.Conn) (net.Conn, error) {
	if h.encryption == nil {
		return conn, nil
	}
	// lx: 050 — Handshake works with a bare net.Conn and writes to the conn inside
	// without checking ctx; we bound it by the conn deadline and clear the deadline after.
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
		defer conn.SetDeadline(time.Time{})
	}
	...
}
```

The signature of `wrapEncryption` gets `ctx` — the call in
`protocol/vless/outbound.go:190` is changed by one line (the file is
upstream-owned, the touch is minimal, as intended by the [SPEC 032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) split).

## Level 3 — the group's `Close()` cancels the run

`protocol/group/urltest.go`.

1. `URLTestGroup` gets its own child ctx and its `cancel`: in
   `NewURLTestGroup` — `ctx, cancel := context.WithCancel(ctx)`, fields
   `ctx`/`cancel`.
2. `Close()` calls `g.cancel()` (under the same `g.access` where the ticker is
   already stopped). The cancellation reaches the `testNodes` tasks through
   `testCtx`, and they reach the hanging `Write` through levels 1–2.
3. `testNodes`: the batch is created on the `ctx` argument, while `testCtx` is
   from `g.ctx`. The mismatch is removed: `testCtx` is built from the same ctx
   as the batch (`context.WithTimeout(ctx, C.TCPTimeout)` — the ctx returned by
   `batch.New`). Then both the first error in the batch and the group
   cancellation stop the remaining tasks.
4. Check `PostStart`: `go g.CheckOutbounds(false)` stays, but is now
   cancellable — forced registration of the goroutine in a WaitGroup is not
   needed if acceptance criterion No. 3 is met by cancellation. If on the stand
   it turns out not to be met, add a `sync.WaitGroup` and wait on it in `Close`
   with a ceiling.

## Files changed

| File | Zone | What |
|---|---|---|
| `transport/v2rayxhttp/conn.go` | ours (feature 002) | Deadlines of `streamConn`/`splitConn`, a ctx guard in `dialStreamOne`/`dialStreamUp` |
| `protocol/vless/lx_encryption.go` | ours (feature 012) | `wrapEncryption(ctx, conn)` + a handshake deadline |
| `protocol/vless/outbound.go` | upstream | One line of the `wrapEncryption` call |
| `protocol/group/urltest.go` | upstream (feature 007) | child ctx + `cancel` in `Close`, aligning `testCtx` with the batch ctx |
| `transport/v2rayxhttp/*_test.go` | ours | Stand repro: the server accepts TCP and does not read the body |
| `protocol/group/urltest_*_test.go` | ours | Regression: after `Close()` the run goroutines exit |

The upstream touch zone is minimal: one line in `outbound.go` and local
lifecycle edits in `urltest.go`. Both places are marked `// lx: 050`.

## Stand

The user's nodes are not needed and not available. The repro is built locally:

- a `net.Listener` that accepts a TCP connection and **reads nothing** from it
  (for the TLS variant — accepts and stays silent after ClientHello);
- a `vless + xhttp (stream-one) + encryption` node on that listener;
- red: `urltest.URLTest` does not return, the goroutine lives after
  `box.Close()`;
- green: it returns with an error within the timeout, `runtime.NumGoroutine`
  returns to the baseline.

The same stand closes criterion No. 2 (ctx cancellation in the handshake phase)
and No. 5 (memory).

## Risks

- **False breaks of live connections** (R4). The main risk is the ctx guard in
  2a outliving the dial. Mitigation: the guard exits on `conn.created`, plus a
  test on a live local XHTTP server that cancelling the dial context after a
  successful dial does not break the stream.
- **`NeedAdditionalReadDeadline`.** Its value cannot be changed without
  reviewing the consumers — moved into a separate step with a check of calls.
- **A race between a timer and `Close`.** The deadline timers must be stopped in
  `Close` under the same mutex; checked with `-race`.
