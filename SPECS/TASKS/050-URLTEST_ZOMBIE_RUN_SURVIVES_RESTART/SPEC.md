# SPEC: 050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — an uncancellable block in the combination of the XHTTP transport, VLESS encryption and the urltest run |
| Status | D (done) — all levels are in the tree, including cancellability of the `encryption` handshake (criterion 2, `guardHandshake`); the `lx-test/zombie` stand is green, red/green checked by reverting the fix, `-race` clean; criteria 3–5 (a live XHTTP node, device verification by `dumpStacks()`) were not run; the levels have been in the field since `v1.14.0-lx.20-rc.4`, `guardHandshake` since `v1.14.1-lx.2`, no complaints; closed by the owner 2026-09-24 |
| Branch | `lx` |
| Base | `137890db7` (v1.14.0-lx.20-rc.3) |
| Related | The LxBox field dump of 2026-08-04 (Android arm64, core `1.14.0-lx.17-rc.3`, a subscription of 2806 nodes); the code of features [002 XHTTP](../../FEATURES/002-XHTTP/FEATURE.md), [007 URLTEST_BALANCE](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md), [012 VLESS_ENCRYPTION](../../FEATURES/012-VLESS_ENCRYPTION/FEATURE.md) |

**Touches:** the HOTFIXES register (a new row). The promises of features 002/007/012 do not change — their behavior on live nodes stays as it was, only cancellability is added.

## Contents

- [Why](#why)
- [Mechanism](#mechanism)
- [Requirements](#requirements)
- [Acceptance criteria](#acceptance-criteria)
- [Post-release findings in the deadline zone (2026-08-24, field analysis of SPEC 074)](#post-release-findings-in-the-deadline-zone-2026-08-24-field-analysis-of-spec-074)
- [Boundaries](#boundaries)

## Why

Before this task a URL test stuck on a half-alive `vless + xhttp + encryption` node never
finished and survived a full stop of the core. The stopped core kept holding
the run goroutines and the whole array of outbounds the test was going over;
each next start added a new generation of zombies.

### Facts

A dump from a device (Android arm64, core `1.14.0-lx.17-rc.3`), taken 40 s after
a successful full Stop → Start cycle:

- two group runs from past sessions are alive — `URLTestGroup.testNodes`,
  blocked on `batch.Wait()` aged 100 and 43 minutes, each over 2806 nodes.
  The config at the time of the dump had 592 nodes: these lists are not in the
  current session, they are left over from the previous subscription;
- they are held by 6 goroutines with the same stack —
  `io.(*pipe).write` ← `v2rayxhttp.(*streamConn).Write` ←
  `vless/encryption.(*ClientInstance).Handshake` ←
  `vless.(*vlessDialer).DialContext` ← `urltest.URLTest`. Age 25–98 minutes.
  Two of them were started by a single `URLTestOutbound` (RPC), four by the
  group `testNodes.func1`;
- three generations of zombies (≈100 min / ≈43 min / current) — each restart
  adds one;
- the same dump has 5 OOM snapshots: memory 396–428 MB, heap inuse 153–168 MB,
  goroutines 285–397;
- the user reports "the ping was lost" — a group whose `batch.Wait()` does not
  return does not publish the measurement results;
- restarting the VPN (a full Stop → Started in the client log) did not remove
  the zombies; only a config rebuild helped.

All six hung handshakes are on VLESS nodes with the `xhttp` transport and the
`encryption` layer (`mlkem768x25519plus`). The group: `type: urltest`,
`interval: 3m`, `balancer.pool_tolerance > 0` — that is, the
`balancePoolTolerant` path, which tests all members of the group.

## Mechanism

The run hangs forever when three independent defects coincide; any one of them
alone is not enough.

### Level 1 — a blocked `Write` cannot be cancelled

`dialStreamOne` returns the conn immediately, and `RoundTrip` goes into a
separate goroutine ([`transport/v2rayxhttp/conn.go:51`](../../../transport/v2rayxhttp/conn.go)).
The request body is an `io.Pipe`: a write into it unblocks only when
`RoundTrip` starts reading the body (that is, when the TCP/TLS/h2 handshake has
passed and the server has started reading), or when the pipe is closed.

If the node is half-alive — TCP accepted but h2 did not come up, or the server
does not read the body — `RoundTrip` hangs, nobody reads from the pipe,
`streamConn.Write` blocks forever. Nothing can interrupt this block: the
conn has no deadlines.

```go
func (c *streamConn) SetDeadline(t time.Time) error      { return os.ErrInvalid }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return os.ErrInvalid }
```
[`transport/v2rayxhttp/conn.go:186`](../../../transport/v2rayxhttp/conn.go)

`splitConn` (stream-up) has the same pattern.

### Level 2 — ctx does not reach the place of the block

Higher up the stack is `ClientInstance.Handshake(conn)`
([`protocol/vless/encryption/client.go`](../../../protocol/vless/encryption/client.go)):
a pure `net.Conn` API without `context.Context`, inside — a loop of
fragmented padding with `conn.Write(clientHello[:l])` and `time.Sleep` between
fragments. Ctx is neither passed there nor checked.

It is called from `vlessDialer.DialContext` through `wrapEncryption(conn)`
([`protocol/vless/lx_encryption.go:25`](../../../protocol/vless/lx_encryption.go)) — already after the conn is created. So `testCtx` with `C.TCPTimeout`
([`protocol/group/urltest.go:599`](../../../protocol/group/urltest.go)) bounds
only the dial phase: by the time of the handshake, ctx cancellation affects
nothing, because nobody closes the conn on `ctx.Done()`.

So a single `URLTestOutbound` also hangs forever, although its ctx is
correct — a per-call gRPC context with an
explicit timeout
([`daemon/started_service_command_lx.go:68`](../../../daemon/started_service_command_lx.go),
a decision of [SPEC 015 §3.6](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)). There is nobody to cancel.

### Level 3 — the group's `Close()` does not touch a run in progress

`URLTestGroup.Close()` ([`protocol/group/urltest.go:409`](../../../protocol/group/urltest.go))
does three things: stops the ticker, removes the pause callback, closes
`g.close`. It does not cancel `g.ctx` and is not tied in any way to the
goroutines of a run in progress. The channel `g.close` is read only by
`loopCheck` — the ticker loop; a run already going inside `CheckOutbounds` →
`balancePoolTolerant` → `testNodes` knows nothing about this channel.

The run goroutine itself is spawned in `PostStart` as `go g.CheckOutbounds(false)`
— with no WaitGroup, no registration, no way to wait for it or interrupt it.
`testNodes` hangs on `b.Wait()`, which waits for all tasks of the batch: one
eternal task = an eternal `Wait`. With `batch.WithConcurrencyNum(10)`, six
zombies out of ten slots mean that a run over 2806 nodes cannot advance.

In the same place the batch is created on `ctx` (the function argument), while
the tasks inside use `g.ctx`. The same change fixes this mismatch.

### How the observed picture forms

| Observation | Level |
|---|---|
| Goroutines hang for 25–98 minutes | 1 — there is nothing to interrupt the block |
| A single RPC test hangs despite a correct ctx | 2 — cancellation does not reach |
| "The ping was lost" in a group | 3 — `testNodes` does not return the result until `Wait` |
| 396–428 MB / zombies hold 2806 outbounds | 3 — the run does not release references |
| Restarting the core does not help, only a config rebuild does | 3 — `Close()` does not cancel the run |
| Three generations of zombies | 3 — each Start breeds a new one, the old does not die |

## Requirements

**R1. XHTTP conn deadlines work.** `streamConn` and `splitConn` implement
`SetDeadline`/`SetWriteDeadline`/`SetReadDeadline` instead of `os.ErrInvalid`:
an expired deadline interrupts a hanging `Write` (and `Read`) with an error
instead of holding the goroutine. Without this no layer above
can bound the block.

**R2. Cancelling the dial context breaks a hanging handshake.** Until
`dialStreamOne` / `dialStreamUp` have handed a working conn up, cancellation of
the dial ctx closes the pipe and frees the goroutine. An `encryption` handshake
going on top of such a conn finishes with an error on cancellation.

*The form of the mechanism was changed by [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)
(2026-09-02):* the `watchDialContext` guard is removed. `DialContext` itself
does not return until the HTTP layer has accepted the request body, and
cancellation of the dial ctx before that finishes **the dial itself** with a
context error (the pipe is torn down, the conn is not handed up, the pool slot
is returned) — the handshake has nothing to hang on. After the return,
the dial context does not affect the conn (the `net.Dialer` contract); a
handshake that hangs after the stream is up is bounded by the R1 deadlines.

**R3. The group's `Close()` cancels a run in progress.** After
`URLTestGroup.Close()` the `testNodes` goroutines of this group finish; they do
not remain in the stack dump of the next session and do not hold the array of
outbounds.

**R4. Live nodes do not degrade.** Deadlines and cancellation do not fire on
normal nodes: a successful `stream-one` / `stream-up` / `packet-up` works as
before, long background connections are not broken by the dial deadline.

## Acceptance criteria

1. **Stand repro (red/green).** A fake XHTTP server that accepts TCP but does
   not read the request body. Before the fix: `urltest.URLTest` on such a node
   hangs indefinitely, the goroutine remains after the box is closed. After: the
   test finishes with an error within the timeout, the goroutine exits. The
   user's nodes are not needed for this.
2. **Cancellation by ctx — CLOSED.** Cancelling the context passed to `URLTest`
   interrupts a test stuck in the `encryption` handshake phase — not only in the
   dial phase. Implementation: `guardHandshake` in
   [`protocol/vless/lx_encryption.go`](../../../protocol/vless/lx_encryption.go)
   bounds the READ side of the handshake by the dial context. Closing the conn
   is the only lever that reaches a blocked `io.ReadFull`, so the guard owns the
   conn until the handshake returns; the claim is atomic in both directions, so
   a handshake that made it at the moment the context died keeps its conn, and a
   guard that fired first does not hand up a conn that merely looks healthy. The
   guard stops before exiting `wrapEncryption` — the [SPEC 077 §2](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) boundary
   (pooling consumers cancel the dial context right on the return of the dial)
   holds. Tests: `protocol/vless/lx_encryption_guard_test.go`; the
   `lx-test/zombie` stand (`TestURLTestZombieDoesNotSurviveRestart`), red on
   lx.36 and on the released `v1.14.0-lx.39`, green after the fix.
3. **The diagnostic criterion from the field** (formulated by the owner of the
   dump): after a Stop → Start cycle `dumpStacks()` has no
   `URLTestGroup.testNodes` goroutines left from the previous session. Before
   the fix there were two, aged 100 and 43 minutes.
4. **Regression on a live node.** `go test ./...` is green; an XHTTP node
   (`stream-one` with REALITY, `packet-up`) passes a URL test and holds traffic
   as before the fix.
5. **Memory.** On a stand with hung nodes, RSS after Stop returns to the
   baseline — the array of outbounds is freed.

## Post-release findings in the deadline zone (2026-08-24, field analysis of SPEC 074)

A QUIC handshake over an xhttp hop whose endpoint does not answer revealed two
layers in `readDeadline` (`transport/v2rayxhttp/conn.go`) — both visible only
when the deadline expiry coincides with an active close from the consumer side
(quic-go calls `SetReadDeadline` from `Transport.Close` on its dial path):

1. **A "callback under a lock" deadlock — FIXED.** `expireLocked` called
   `onExpire` (closing the h2 body) while holding the `access` mutex; the close
   blocked, and `stop()` and `set()` of other consumers stood on the lock — the
   goroutine dump showed three goroutines in mutual waiting, the handshake hung
   for 20–90 s instead of its budget. The fix: `expireLocked` only marks and
   returns a flag, the callback runs outside the lock (`runOnExpire`). The
   `-race` run is clean.

2. **`transportResponseBody.Close` blocks on its own — OPEN.** `x/net/http2`
   finishes `Close` by waiting on `<-cs.donec`, which does not close until the
   write loop of the request body exits — and in stream-one that is our
   endless upload pipe with a blocked Read (upstream has a
   `TODO: Acquiring this mutex can block indefinitely` nearby). The direction of the fix follows from the rule of this SPEC "break the
   pipe from the reading half": on expiry break the connection/writer instead of
   closing the body. That requires re-checking the R1–R3 invariants.
   The consumer (MASQUE `auto`, [SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md)) is decoupled from this
   hang, so this item blocks nobody.

## Boundaries

- **We do not change the error model of `URLTestOutbound`** (Variant B,
  [SPEC 015 §3.6](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)): the timeout stays the `error` field in the response, not a
  transport gRPC error.
- **We do not touch the `encryption` protocol** — the [SPEC 032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) wire stays
  byte for byte; only external cancellability is added on top of it.
- **We do not change the semantics of `pool_tolerance`** and the node
  selection logic (feature 007): the survivability of the run is fixed, not its
  algorithm.
- **We do not introduce a global deadline on all XHTTP connections** — the
  deadline is set on the test/dial phase, long user connections are not limited.
