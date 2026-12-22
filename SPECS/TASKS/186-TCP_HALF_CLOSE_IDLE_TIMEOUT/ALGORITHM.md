# ALGORITHM: 186 — idle limit for a half-closed TCP connection

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

The rules by which the core closes a TCP connection that one side has finished
and the other keeps open without sending anything. The limit was set by the
owner on 2026-12-13 (§3); the algorithm was approved by AI PM on
2026-12-13. Context — [SPEC.md](SPEC.md) ([Russian](SPEC.ru.md)).

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Parameters](#3-parameters)
- [4. Rules](#4-rules)
- [5. Invariants and limits](#5-invariants-and-limits)
- [6. Traces](#6-traces)
- [7. Fast paths (checked by reading the code)](#7-fast-paths-checked-by-reading-the-code)
- [8. Log](#8-log)
- [9. Rule tests](#9-rule-tests)
- [10. What to check in the code](#10-what-to-check-in-the-code)

## 1. Model

`route.ConnectionManager.NewConnection` relays a TCP connection with two copies:

- **upload**: `conn` (the application, inbound) → `remoteConn` (outbound);
- **download**: `remoteConn` → `conn`.

Each copy is `bufio.CopyWithIncreateBuffer` and ends in `finishConnectionCopy`.
A clean end (EOF of the source, `err == nil`) half-closes the destination with
`CloseWrite` if it can, otherwise closes it. An error closes both sides.
`onClose` is called by whoever passes `done.Swap(true)` second.

The core sees:

- the moment each direction ends, and how (in `finishConnectionCopy`);
- every chunk of data that a copy moves, through the count functions
  (`N.CountFunc`) that the copy collects from every `N.ReadCounter` /
  `N.WriteCounter` wrapper when it starts and calls on every copy path (§7).

The core does not see:

- TCP keepalives and ACKs, service frames of mux and tunnel layers (padding,
  WireGuard or QUIC keepalives) — they are not bytes of this connection;
- what the remote application is doing.

## 2. Axioms

- A1. `Close()` of a connection wakes a `Read` or `Write` blocked on it with an
  error. `CloseAll`, the selector interrupt and the close on error rely on the
  same thing.
- A2. A copy collects its count functions once, when it starts (and again from
  the already unwrapped source after `ErrHandshakeCompleted`, keeping the list).
  A counter cannot be added when the half-close happens: it has to be there from
  the start.
- A3. A read counter runs after a successful read of a chunk, a write counter
  after a successful write.
- A4. The copy removes a counter wrapper first, before any check for a fast path;
  after that the unwrapping goes on as if the wrapper were not there.

## 3. Parameters

| Name | Value | Where |
|---|---|---|
| `lxHalfCloseIdleTimeout` | `2 * time.Minute` | package variable in `route/conn_halfclose_idle_lx.go`; not in the config; tests replace it from inside the package |

The limit is read once, when the timer is armed, and kept in the watcher.

## 4. Rules

State of the watcher of one TCP connection: `idle` → `armed` → (`expired`) → `closed`.

- **R1. A watcher on every TCP connection.** In `NewConnection`, after both
  `kickWriteHandshake` calls (on 1.15 also after the `spliceConnection` branch),
  before the copies start, `remoteConn` is wrapped in `lxHalfCloseConn`: `net.Conn`
  + `N.ReadCounter` + `N.WriteCounter` + `common.WithUpstream`. One count function
  (`touch`) serves as both the read and the write counter. State `idle`.
  UDP (`NewPacketConnection`) is not touched.
- **R2. Activity.** Activity is any chunk read from `remoteConn` (download) or
  written to `remoteConn` (upload); a wrapper on `remoteConn` sees both directions.
  `touch`: if armed, store the time of the last activity (`time.Since(armedAt)` in
  an atomic int64); if not armed, one atomic load and return.
- **R3. Arming.** In `finishConnectionCopy`, branch of the clean end, after
  `CloseWrite` / `Close` of the destination, and only if the destination could
  half-close (`isDuplex`): under the watcher's mutex (the same one as in R4 and
  R5), find the watcher — `source` or `destination` is the `*lxHalfCloseConn`, it
  is always the outer layer. If it is `idle` → `armed`: `armedAt = now`,
  `lastActive = 0`, `timer = time.AfterFunc(T, expire)`; remember `ctx`, the other
  side (`peer`) and which direction ended. In any other state — nothing.
- **R4. Expiry.** `expire()` under the mutex: if the state is not `armed` —
  return. `idle = time.Since(armedAt) − lastActive`. If `idle < T` →
  `timer.Reset(T − idle)`, return. Otherwise → `expired`, release the mutex, one
  **debug** line (§8), close both sides: `common.Close(watcher, peer)`.
- **R5. A close stops the timer.** `lxHalfCloseConn.Close()`: under the mutex the
  state becomes `closed` and the timer is taken; outside the mutex `timer.Stop()`
  if it was armed; then `Close()` of the connection below. Every way out of
  `finishConnectionCopy` closes both sides (an error, the second end, a failed
  `CloseWrite`, a destination without half-close), and so does `CloseAll`, so no
  separate "stop the timer" insertion is needed.
- **R6. `onClose` exactly once** stays with `done.Swap(true)` of the second copy.
  R4 does not call `onClose`: the close wakes the remaining copy (A1), which goes
  through `finishConnectionCopy` with a closed error and calls `onClose`.
- **R7. Symmetry.** It does not matter which direction ends first: the wrapper on
  `remoteConn` sees both (R2), and arming is in the shared `finishConnectionCopy` (R3).

## 5. Invariants and limits

- I1. A connection with both directions alive is never closed by this mechanism
  (arming only by R3).
- I2. A half-closed connection is not closed before T without a single byte. It is
  closed within [T, T + timer delay] after the last byte — the exact remainder,
  not "T to 2T".
- I3. While data flows the connection lives without a time limit.
- I4. `onClose` exactly once (R6); the debug line at most once and only when the
  limit closed the connection (after `closed`, R4 returns silently).
- I5. The watcher holds no goroutine: none at rest; a half-closed connection has a
  runtime timer without a goroutine. `AfterFunc` starts a goroutine only when it
  fires; it is temporary but not necessarily short: `Close` of a protocol layer
  (TLS close_notify, mux) may take seconds.
- I6. After the close the timer is stopped (R5); only the watcher refers to the
  connections, and it goes to GC with them.

Cost, stated plainly:

- every TCP connection: +1 watcher object and +1 closure for `touch` (2
  allocations); per copied chunk one indirect call and one atomic load. Where
  there were no counters at all (no Clash or v2ray API), `newTransferHook` stops
  being `nil` — the same call per chunk;
- every connection that ends with a half-close: `AfterFunc` + `Stop` (one timer
  allocation, insert and remove in the timer heap of a P) — a fraction of a
  microsecond against milliseconds of a dial;
- a half-closed connection with data: + `time.Now()` per chunk of the remaining
  direction;
- no fast path is switched off (§7).

## 6. Traces

- T1 (the stand's defect, the application finished): upload EOF →
  `CloseWrite(remote)` → R3 arms → the remote side is silent → after T `expire`:
  idle ≥ T → debug line, `Close(remote, conn)` → the download copy gets
  `net.ErrClosed` → `finishConnectionCopy(err)` → `done.Swap` = true →
  `onClose(err)` once, the upstream trace line "connection download closed".
- T2 (mirror, the remote side finished): download EOF → `CloseWrite(conn)` →
  arming → the application is silent for T → closed as in T1.
- T3 (half-closed, data with pauses < T): arming; a chunk comes every T/4 →
  `touch` updates `lastActive`; `expire` sees idle < T → `Reset(T − idle)`; the
  connection lives as long as data comes; closed T after the last chunk.
- T4 (normal close): upload EOF → arming; then download EOF → the second
  `finishConnectionCopy` → `common.Close(source, destination)` → R5 `closed` +
  `Stop` → `onClose(nil)`. No limit line.
- T5 (race: the limit runs out as the second direction gets EOF): `expire` moved
  to `expired` and closes; at the same time the second copy got EOF → its
  `finishConnectionCopy` → `done.Swap` → `onClose` once. A double `Close` is
  harmless (upstream already closes twice on an error). If `Close` (R5) came
  first, `expire` sees `closed` and returns silently.
- T6 (the first direction fails): `err != nil` → `common.Close` of both → R3 does
  not run; R5 moves the watcher to `closed`.
- T7 (`CloseWrite` fails): branch `err == nil` → `CloseWrite` error →
  `common.Close(source, destination)` → watcher `closed` → R3 after that block
  sees `closed` and does not arm.
- T8 (destination without half-close): `isDuplex == false` → full `Close` of the
  destination, R3 does not arm. The second copy gets an error on the closed
  connection at once → `Close` of both → `onClose`. Behaviour as before.
- T9 (early EOF at the handshake, `sourceEOF`): `kickWriteHandshake` read the
  application's EOF → `go finishConnectionCopy(conn, remoteConn (wrapped), nil, …)`
  → arming as in T1.
- T10 (`kickWriteHandshake` closed the connection): return before R1 — no
  wrapper, R3 finds no watcher.
- T11 (the box stops): `CloseAll` closes the connections → the copies end with
  an error → `Close` of both → `Stop`.
- T12 (half-closed, the application does not read, the remote side sends): the
  copy is blocked in `Write` to `conn`, no byte moves for T → closed. Follows
  from the owner's decision on the limit.
- T12a (a legitimate long silence): a client did `shutdown(WR)` and waits for
  an answer longer than the limit without a single byte (a batch request through
  `nc`, an old HTTP/1.0 backend, a long computation on the server) — it used to
  get the answer, now it is cut when the limit runs out. Visible to the user; follows
  from the owner's decision.
- T13 (mux stream / chain / MASQUE / WireGuard): `remoteConn` is the top protocol
  layer. `CloseWrite` goes down if the layer supports it (otherwise T8). Activity
  is counted in bytes of this connection; service frames of the layers below do
  not extend the limit. The close by the limit is a close of the stream (`Close`
  down the chain), as with `CloseAll`.
- T14 (`balancer`, [SPEC 138](../019-URLTEST/HISTORY.md#task-138)): its watch lies below our wrapper on the
  write path; `lxClientFinished` passes our wrapper as an `N.WriteCounter`. Our
  close is a `Close` from above, which `rrFirstByteConn` takes as a cancel, not a
  node failure. The `fastest` penalty reacts only to errors of opening a
  connection (`urltest_penalty_lx.go`), not to the close of an open one.

## 7. Fast paths (checked by reading the code)

`sing` files; stream copying is the same on both lines (`…004712-46da6330808e` on
`lx`, `…004715-de294b3b5cc2` on `lx-1.15` differ only in packet paths):

- `common/bufio/copy.go`: `CopyWithIncreateBuffer` first removes
  `N.UnwrapCountReader/Writer` (our wrapper goes, its count function joins the
  list), then `CopyWithCounters` → `copyDirect` or `copyExtended` on the
  unwrapped connections. `refreshUnwrap` after `ErrHandshakeCompleted` keeps the list.
- splice (`splice_linux.go`): read counters after every splice read, write
  counters after the write — activity is visible on `direct`.
- read waiter (`copy_direct.go` `copyWaitWithPool`, the vectorised variant) and
  `copyExtendedWithPool`: `session.Transfer(n)` → all counters
  (`copy_session.go` `newTransferHook`).
- Windows (`copy_direct_windows.go`, `splice_stub.go`): no splice, the read
  waiter → `Transfer`.
- the cached read at the start of `CopyWithIncreateBuffer` calls the counters.
- `N.ReportHandshakeFailure(originSource)` looks through `common.Cast` → the
  wrapper gives `Upstream()`.
- The same mechanism: `common/trafficcontrol/tracker.go` (Clash API) wraps
  connections with `bufio.NewInt64CounterConn`.

Rejected:

- a timer + `SetReadDeadline` on the source: an absolute deadline is not
  extended by data without the same counter; `SetReadDeadline` is supported
  unevenly by protocol, mux and tunnel connections; the timeout surfaces as a
  read error and is logged at error level. A plain `Close` (A1) is simpler.
- existing mechanisms: `canceler` is for packets only, with a goroutine per
  connection and a wrapper that is not unwrapped; `trafficcontrol` is not in
  every build (the AAR has no Clash API) and knows nothing of half-close;
  `lxtrace` is a debug probe under an env variable.
- a wrapper with its own `Read`/`Write` (without `N.ReadCounter`) would switch
  off splice and the read waiter.
- a shared sweep every N seconds instead of `AfterFunc`: a global mutex on every
  close at a high connection rate and an inexact limit; `AfterFunc` scales per P.

## 8. Log

One **debug** line when the limit closes a connection, with the connection's context:

- upload ended first: `connection upload finished, download idle for <limit>: closing`
- download ended first: `connection download finished, upload idle for <limit>: closing`

Then the upstream trace line of the remaining copy ("connection download closed"):
the error is `net.ErrClosed`, `io.ErrClosedPipe` or EOF, all inside
`E.IsClosedOrCanceled`. If a protocol returns an error outside that list on its
own `Close`, an error line follows — the same as with `CloseAll` and the
selector interrupt today.

What the inbound gets: `onClose` with a closed error instead of `nil`. The main
TCP inbounds pass `nil` as `onClose` anyway (`common/listener/listener_tcp.go`,
the system and gVisor tun stacks on 1.14); mixed and http pass the error up,
where `IsClosedOrCanceled` is logged at debug level.

## 9. Rule tests

`route/conn_halfclose_idle_lx_test.go`, on real loopback TCP pairs (on Linux CI
the splice path, on darwin the read waiter), the limit replaced with 50–300 ms,
`NewConnection` with a test dialer:

| Test | Checks |
|---|---|
| `TestLxHalfCloseR4ClientFinishedSilentRemote` | the application half-closed, the server is silent → closed after T, not before; `onClose` once |
| `TestLxHalfCloseR7RemoteFinishedSilentClient` | the mirror case |
| `TestLxHalfCloseR2DataKeepsAlive` | a byte every T/4 for 4T after the half-close → all bytes arrive, closed T after the last one |
| `TestLxHalfCloseR5NormalCloseUnchanged` | both sides close by themselves → data intact, `onClose` once, long before T |
| `TestLxHalfCloseR6OnCloseOnceRace` | 30 runs with the second EOF around T → `onClose` exactly once in each |
| `TestLxHalfCloseI5NoLeak` | 20 connections, half closed by the limit → the goroutine count returns to the baseline |
| `TestLxHalfCloseR1Transparent` | unwrapping gives the connection below and one counter; the [SPEC 138](../019-URLTEST/HISTORY.md#task-138) watch under the wrapper is still told |
| `TestLxHalfCloseR3ArmAndClose` | no arming without half-close; no clock before arming; `Close` → `closed`, the timer is stopped, no re-arming |
| `TestLxHalfCloseT9SourceEOFAtHandshake` | the `sourceEOF` path of `kickWriteHandshake` arms and closes |
| `TestLxHalfCloseT8NoHalfClose` | a destination without `CloseWrite` closes at once, as before |
| `BenchmarkLxHalfCloseCopy` | loopback copy with and without the wrapper |

Without the arming line R4, R7, R2 and T9 fail; with `touch` not recording
activity R2 fails (4 of 16 bytes).

## 10. What to check in the code

- The wrapper goes on after both `kickWriteHandshake` calls and (1.15) after
  `spliceConnection`; between it and the copies there are no direct type
  assertions on `remoteConn`.
- `UnwrapReader`/`UnwrapWriter` return the connection below and the shared
  `[]N.CountFunc{touch}`; `Upstream()` is there; the wrapper overrides none of
  `Read`, `Write`, `CreateReadWaiter`.
- `touch` before arming is one atomic load; no `time.Now` before arming.
- Arming, expiry and `Close` are under one mutex; `timer.Stop` is outside it;
  `expire` after `closed` returns without a log line.
- lx code never calls `onClose`.
- The limit is read once, at arming.
- The insertions in `conn.go` are one line each, marked `// lx: SPEC 186`, like
  the neighbouring [SPEC 138](../019-URLTEST/HISTORY.md#task-138) line.

## 11. The splice path of the 1.15 line

Part 2, approved by AI PM 2026-12-13. Code: the sing-tun fork, branch `lx-1.15`,
commit `lx/186` — `stack_go_splice_idle.go` and four insertions in
`stack_go_splice.go`.

### 11.1 Model

`route.spliceConnection` hands a `*tun.GoConn` to `GoConn.Splice` when the
outbound unwraps to a kernel socket (`direct`; trojan and v2ray-http without TLS
after their header). `NewConnection` returns; the single-threaded engine of the
`go` stack moves the data:

- **upload**: segments from the application → `spliceFlushUpload` → socket write,
  `goCount(options.ReadCounters, n)`;
- **download**: socket readable → `spliceReadPeer` → `transmitStore`,
  `goCount(options.WriteCounters, n)`;
- FIN of the application → `acceptFin`; once everything is written,
  `spliceCheckUpload`: `shutdown(SHUT_WR)` of the socket, `uploadClosed`;
- EOF of the socket → `spliceReadPeer`: `downloadClosed`, `finPending` → FIN to the
  application;
- `spliceMaybeFinish` releases the splice only with `uploadClosed &&
  downloadClosed && finSent` → `spliceDetach` → socket closed, `OnClose`.

Before part 2 a silent second direction kept the splice forever: the keepalive of
the stack fires after 2 h 04 min of no segment (pure ACKs count), and its orphaned
FIN_WAIT_2 timeout (60 s) needs a user `Close` a spliced connection never gets.
On the wire a full `close()` and `shutdown(WR)` of the application are the same
FIN; the stack has no sign to tell them apart.

### 11.2 Axioms

- S-A1. Arming, expiry, counters and `spliceDetach` all run on the engine thread;
  no lock is needed.
- S-A2. The engine wheel takes any node, not only the connection timer
  (`delayedAckTickNode`, `readRetryNode`); `park` sleeps until its next deadline.
- S-A3. Every exit of an engaged splice passes `spliceDetach`.
- S-A4. `abortConn` handles a live connection (reset + `detachConn`) and a dead one
  that is still spliced (`spliceDetach` only).

### 11.3 Parameters

| Name | Value | Where |
|---|---|---|
| `SpliceHalfCloseIdleTimeout` | `2 * time.Minute` | package variable of the fork; read once, at arming; `route/conn_halfclose_idle_splice_lx_test.go` keeps it equal to `lxHalfCloseIdleTimeout` |
| `goSpliceIdleSettle` | `1 s` | constant of the fork: the first check after arming, `min(1 s, T/4)` |

### 11.4 Rules

- **S1. Arming.** `spliceIdleArm` runs right after `uploadClosed = true` and after
  `finPending = true` in the EOF branch. If not armed yet: remember `last = now`,
  the application-acknowledged offset `sendUnacked`, which direction finished
  first; schedule the node at `now + min(1 s, T/4)` — the early check (S4): the
  application acknowledges the tail and the FIN just after arming, and without it
  the first check, at `now + T`, would see the offset moved and start the count
  again, closing after 2T.
- **S2. Activity through the socket.** At arming one `touch` (`last = now`) is
  appended to both counter lists — to a copy (`append(list[:len:len], touch)`),
  never into the caller's array. Before arming the data path pays nothing.
- **S3. Activity as delivery.** At expiry, if `sendUnacked` moved since the last
  check, `last = now`.
- **S4. Expiry.** If the splice was released — nothing. S3. If `last + T > now` —
  reschedule at `last + T`. Otherwise, if the application finished first and the
  read from the socket is not stalled, one read of what reached the socket since
  the last read event: data or an EOF there is activity, and the node is
  rescheduled at `now + T`. Otherwise one debug line (11.6) and the close (S5).
  Neither a dead connection nor both directions finished stop it.
- **S5. The close.** The application gets a clean EOF only when it got everything
  the remote sent. If the application finished first, the download is still open,
  the connection is alive and the read from the socket is not stalled (`readStalled`:
  the transmit buffer was full, so the socket may still hold data): `downloadClosed`,
  `finPending`, `maybeSendFin`; if the FIN went out — `spliceMaybeFinish` releases
  the splice (`OnClose(nil)`).
  Otherwise — `abortConn(errGoSpliceHalfCloseIdle)` (`net.ErrClosed` class): a reset
  to the application if the connection is alive, the socket closed.
- **S6. No disarm at the second EOF.** The node stays until `spliceDetach`: with
  both directions finished the FIN to the application can wait behind data it does
  not read (`maybeSendFin` needs everything sent), and persist probes would hold it
  forever. A normal close releases the splice right after the second EOF anyway.
- **S7. Release drops the node.** `spliceDetach` cancels it right after
  `conn.splice = nil`.

### 11.5 Invariants

- S-I1. A connection with both directions open is never closed by this.
- S-I2. Not closed earlier than T after the last byte through the socket, and
  within one wheel tick after that, or within the early check (1 s) when the
  application acknowledged data right after arming; not later than 2T after the
  last delivery when
  only delivery to the application of data already read from the socket was left
  (a snapshot at expiry instead of a record per ACK).
- S-I3. `OnClose` exactly once (through `spliceRelease`); at most one debug line.
- S-I4. No goroutine; +8 bytes per spliced connection before arming, about
  100 bytes and two short slice copies at arming; one engine wake-up per limit.

### 11.6 What the sides get, and the log

- The application finished first (the stand; a client that did `shutdown(WR)`
  and waits): a FIN, a clean EOF — as on the copy path. With data still unsent to
  it, or with the read from the socket stalled on a full buffer: a reset.
- The remote finished first, the application is silent: a reset; its next read or
  write fails with "connection reset". The same as the copy path on the `go`
  stack: `GoConn.Close()` after the limit → `handleCloseRequest` → `armKeepalive`
  finds FIN_WAIT_2 older than 60 s → `expireKeepalive` → `sendReset`
  (`TestGoHalfCloseRouteParity`).
- The remote: the socket is closed — a FIN if it had finished, nothing for now
  after our `shutdown(WR)` (the socket stays a kernel orphan for up to 60 s; the
  process fd is freed at once).
- Log, debug, from the stack logger, without the connection id:
  `go: connection upload finished, download idle for 2m0s: closing <source> => <destination>`
  (or the mirror one); then `route.spliceClose` with the context: debug
  "connection finished" after a FIN, trace "connection closed" after a reset.

### 11.7 Traces

- ST1 (the stand): the application closes → `uploadClosed`, armed → the remote is
  silent T → FIN to the application, socket closed, `OnClose(nil)`.
- ST2 (mirror): EOF of the remote → armed → FIN to the application, it reads to
  EOF and acknowledges within the early check, then stays silent → reset at T
  (at most 1 s more), socket (CLOSE_WAIT) closed → FIN to the remote.
- ST3: data more often than T keeps it; closed T after the last chunk.
- ST4 (normal close): armed at the first EOF, released at the second, node cancelled.
- ST5 (slow reader): the remote sent much and finished; `sendUnacked` grows → S3
  extends; every byte arrives.
- ST6 (FIN stuck): both finished, the application does not read → nothing moves →
  reset after T (S6).
- ST7 (race with the second EOF): one thread; whatever the engine handles first
  decides; a late socket event of a released splice is dropped by the token
  generation.
- ST8 (error or reset after arming, stack stop): `spliceDetach` cancels the node.
- ST9 (dead but spliced: both TUN directions closed, upload still flushing into a
  socket the remote does not read): the expiry does not return on `dead`;
  `abortConn` releases the splice without a reset.
- ST10 (`transport/device`, WireGuard `go` stack): the same `spliceConnection`
  → covered without extra code.
- ST11 (stalled read): the application finished, the remote keeps sending, the
  application stops acknowledging → the transmit buffer is all in flight, the read
  from the socket stalls with more of the answer in it → reset after T, not a FIN
  behind the buffered data (S5). With a 2-minute T this needs an RTO of the
  application side of about 0.47 s or more: at the 300 ms floor the retransmit
  limit of the stack (8 expiries, about 76 s) resets first.

### 11.8 Insertions and tests

`stack_go_splice.go`, one line each: the `idle` field of `goSpliceStream`; the
cancel in `spliceDetach`; the arming in `spliceCheckUpload`; the arming in the
EOF branch of `spliceReadPeer`. The data path (`spliceFlushUpload`,
`spliceReadPeer` for data) is untouched.

`stack_go_splice_idle_test.go` (linux, kernel TUN, root; a step of its own in
`lx-ci` with `-exec sudo`), the limit replaced with 100 ms – 2 s:

| Test | What it checks |
|---|---|
| `TestGoSpliceHalfCloseClientFinishedSilentPeer` | ST1 with `shutdown(WR)`: clean EOF not before T, `OnClose(nil)` |
| `TestGoSpliceHalfCloseClientClosedSilentPeer` | ST1 with a full close |
| `TestGoSpliceHalfClosePeerFinishedSilentClient` | ST2: delivered data read, reset after T and not later than T + T/4 + 0.5 s (T = 2 s; without the early check 2T) |
| `TestGoSpliceHalfCloseDataKeepsAlive` | ST3 |
| `TestGoSpliceHalfCloseSlowReader` | ST5: 4 MB read slower than 2T, every byte arrives |
| `TestGoSpliceHalfCloseBothFinishedStuck` | ST6 |
| `TestGoSpliceHalfCloseNormalClose` | ST4: `OnClose(nil)` once, nothing after T |
| `TestGoSpliceHalfCloseRace` | ST7: 30 rounds, `OnClose` once |
| `TestGoHalfCloseRouteParity` | the reset of the copy path on the `go` stack (11.6) |
| `TestGoSpliceHalfCloseStalledReadResets` | ST11: ACKs of the application dropped by iptables, reset, no clean EOF |

Every splice test passes counter lists with spare capacity and checks that the
spare slots stay empty (S2). Without the arming the first six fail.
