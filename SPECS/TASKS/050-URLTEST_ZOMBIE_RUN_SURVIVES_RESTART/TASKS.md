# TASKS: 050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Stand (first — a red test before any fix)

- [x] 1. `transport/v2rayxhttp/deadline_test.go`: `hangingTransport` — RoundTrip enters and does not return, the request body is not read (a model of a half-alive node); the user's nodes are not needed
- [x] 2. The red test reproduced the bug: `SetWriteDeadline` → `invalid argument`, ctx cancellation does not free `Write`

## Level 1 — XHTTP conn deadlines

- [x] 3. `writeDeadline` + `readDeadline` in `conn.go` (`// lx:begin 050 deadline-support`)
- [x] 4. `streamConn`: working `SetDeadline`/`SetWriteDeadline`/`SetReadDeadline`; `Read` waits on `created` and `readDeadline.dead` at the same time (before the reader is bound there is nothing to close)
- [x] 5. `splitConn`: the same; the reader is bound at once, so an expired read deadline simply closes it
- [x] 6. The timers are stopped in `Close()`; `-race` clean
- [x] 7. `NeedAdditionalReadDeadline` reviewed: the consumers (`route/route.go:111`, `dns/transport/udp.go:174`, `common/stun`) wrap the conn into `deadline.NewConn` via `deadline.NeedAdditionalReadDeadline`. Our read deadline is **one-shot** (it breaks the wait, does not restore the conn for the next read), so the flag is left `true` — the wrapper is needed, changing the value would be a claim of semantics that do not exist

## Level 2 — ctx cancellation breaks the handshake

- [x] 8. `watchDialContext` + a guard in `dialStreamOne`; exit on `conn.created` — the guard does not outlive the dial
- [x] 9. `protocol/vless/lx_encryption.go`: `wrapEncryption(ctx, conn)` sets the ctx **write** deadline for the duration of `Handshake` and clears it after (see R1 below — at first it was `SetDeadline`, which turned out to be a regression)
- [x] 10. `protocol/vless/outbound.go`: **two** calls (lines 190 and 237, not one), a marker in the lx file
- [x] 11. Test `TestStreamOneDialCancelUnblocksWrite`: cancelling the dial context frees a hanging `Write`

**Decision on `dialStreamUp`:** the guard is NOT placed. Its download body is already open by the time of the return (the server answered), and the upload `RoundTrip` lives for the whole connection — a guard bound to it would break live streams (a violation of R4). A hanging upload there is covered by the write deadline.

## Level 3 — `Close()` cancels the run

- [x] 12. `URLTestGroup`: a `cancel` field, a child ctx in `NewURLTestGroup`, `g.cancel()` in `Close()` **before** the early return on `ticker == nil`
- [x] 13. `testNodes`: `testCtx` from `batchCtx` instead of `g.ctx` — now both the group cancellation and the caller's context reach the tasks
- [x] 14. Regression `protocol/group/urltest_cancel_lx_test.go`: 3 tests. A `WaitGroup` in `Close` was not needed — cancellation is enough

## Verification

- [x] 15. Green on the stand: all 4 XHTTP tests + 3 group tests pass
- [x] 16. `go build ./...` clean; `go test -race` on `transport/v2rayxhttp`, `protocol/group`, `protocol/vless` — ok
- [x] 17. `gofmt -l` on all touched files — empty
- [x] 18. **Red/green checked by reverting**: with `g.cancel()` removed, the tests fail with "run survived Close() — this is the zombie that outlives box shutdown"; the fix was put back
- [x] 19. R4 closed by the test `TestStreamOneCancelAfterStreamUpKeepsConnAlive`: ctx cancellation after the stream is up does not break a live connection
- [x] 20. **Criterion No. 3 closed locally** — `lx-test/zombie`: a full `box.New` → `Start` → `Close` with a real `vless + xhttp(stream-one) + encryption` node on a silent listener, two Stop → Start cycles. Red/green on a live core: without the fix "cycle 1: 2 test goroutine(s) survived box.Close", with the fix 0 at once
- [x] 21. Device verification on the field subscription — was not done, dropped by the owner 2026-09-24 (the emulator is not needed for this — the mechanism is reproduced in the core; what remains is a confirmation on the incident's config)

**A stand pitfall (it cost the first false green):** you must not cancel the parent ctx after `box.Close()`. On a device Stop → Start is `Close()` plus a new box, and the process context lives on; cancelling the parent removes the goroutines by a path the device does not take, and the stand passes **against** the bug. Checked: with the fix reverted, the variant with `cancel()` gives green, the variant without it gives red.

- [~] 22. Regression on real XHTTP nodes. From the LxBox backup (14 subscriptions, 4273 vless URIs) 141 unique XHTTP nodes were extracted — 118 REALITY (`auto`→stream-one), 22 `packet-up`, 9 `stream-up`, 2 explicit `stream-one`, 1 with mlkem encryption; after dropping broken keys 137 are in the config, `check` passes. A/B binaries (with the fix / with it reverted) were built and run through the Clash API. **The measurement did not happen, not because of the fix:** all 137 nodes answer on TCP, but the URL test passes on none — REALITY nodes give `tls: internal error` (the subscription is from 2026-08-02, the keys went stale), 0/137 live on **both** binaries equally. That is, there is no A/B difference, but also no positive signal. Remaining: a run on a fresh subscription with live nodes
- [x] 23. A row in the register `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` + a review of the entry + cross-links from features 002/007/012
- [x] 24. Release rc: `v1.14.0-lx.20-rc.4` — a section in `docs-lx/lx-changelog.md` + user notes `docs-lx/releases/v1.14.0-lx.20-rc.4.md`; the branch is pushed before the tag

**Upstream drift at the moment of the cut:** 235 commits (merge-base `c9e81856e` against tip `d1e283be4`). The merge is **deliberately postponed** — a trial run gave 65 conflicting files (`go.mod`, `.gitmodules`, three `clients/*` submodules, five generated `*.pb.go`, plus almost all our SPEC zones: 014/015/017/018/019/020/030/037/041/046/047). This is a separate task at the level of [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md), not an edit before the tag.

With 050 their work **does not conflict** — checked via the merge-base (not via `git diff HEAD upstream`, which shows our delta the other way round): `transport/v2rayxhttp/conn.go` — 0 upstream commits, `protocol/vless/outbound.go` and `lx_encryption.go` — 0, `protocol/group/urltest.go` — 4, but all about other things (`InterfaceUpdated`, renaming `NewConnectionEx`→`NewConnection`) and all already merged. `URLTestGroup.Close`, `testNodes`, `batch`, `g.ctx` were not touched by upstream. Two commits with suspicious names were checked separately — `eaa738d08 Fix inconsistent URLTest results` (5 lines in `adapter/outbound.go`) and `90bc53e64 daemon: Improve URLTest` (touches `daemon`): both are about other things, the upstream `Close()` still does not cancel the run. The safety branch before the trial merge is `backup-pre-merge-235`.

## R1 — a regression found by an adversarial audit of the fix (fixed)

**Symptom:** a connection that looks alive fails on the first read.

**Mechanism.** The XHTTP conn deadlines are **one-shot**: an expired read deadline closes
the late-bound download body (`readDeadline.expired` is set once,
`dead` is closed forever), and `set(time.Time{})` only stops the timer — it cannot
bring the body back. Meanwhile `wrapEncryption` called `conn.SetDeadline`, which arms
**both** directions. The result: a handshake that went past the dial deadline but still
finished handed up a conn with an already dead download side.

**Why this matters and is not theory:** the dial deadline is carried by urltest (`C.TCPTimeout`),
and `Handshake` is by nature long — fragmented padding with a `sleep`
between fragments. Ordinary proxied traffic would not suffer (there is no deadline on the
dial there), but nodes would be marked dead out of the blue.

**The fix:** narrow it to `SetWriteDeadline`. The hang for the sake of which everything was done
is a block on **writing** into an unread body; the read deadline gave nothing and
carried all the risk. The residual behavior for a handshake that went over is correct:
`i/o timeout` is an ordinary timeout error, the node is rightly considered dead.

**The guard:** `protocol/vless/lx_encryption_deadline_test.go` — checks `wrapEncryption`
itself (that write is touched and read/both are NOT touched). The first version of the test
checked a property of the conn, not the call, and did **not** catch the regression — checked
by restoring `SetDeadline`: the test stayed green. A real guard test
fails on the regressive code.

**A note on the run:** `go test ./...` makes `transport/wireguard` fail with "gVisor is not included in this build" — the failure is pre-existing (reproduces on a tree without the 050 edits), fixed by `-tags with_gvisor`, with which the package is green.
