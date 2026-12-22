# SPEC: 146 — MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — `Box.Close` hangs forever behind `masque.Outbound.Close` if an h3 tunnel is being built through a detour at the moment of the stop |
| Status | D (done) — released in `v1.14.4-lx.28`; 2026-11-01: code and red/green units are in the tree; not run on the reporter's device; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | — (the `protocol/masque` core, always built) |
| Source | Two LxBox support packs of 2026-11-01 (core `v1.14.4-lx.26`, Android): the goroutine dump of the stop watchdog §668, the same stack in both |
| Related | [#61](https://github.com/Leadaxe/sing-box-lx/issues/61) (consequence: `initialize cache-file: timeout` at the next start — the second layer [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md)), [#50](https://github.com/Leadaxe/sing-box-lx/issues/50) (the same class of failure, the reporter named WARP endpoints — by the owner's decision counted as the same case), [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) (in `auto` the h3 leg is detached from the caller for this reason — a fixed `vhttp: h3` stayed synchronous), [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) (neighboring waits without a limit), [136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) (the same class: a mutex over a network call on the lifecycle path) |

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). The read deadline from this task is carried over to it: `lxdatagram.ReadDeadlineDialer` wraps the UDP conns of its dialer (`protocol/masque/client.go`). The rest of the spec describes the 1.14 line.

The core stop does not finish: `Box.Close` stands on the `runMu` of the
masque outbound, which is held by a dial that does not return. At
its ceiling the app stops waiting for the stop, the old Box stays in the process,
`cache.db` stays under its lock, and the next start fails (#61).

## 1. The picture from the dump

Config: a `masque` outbound with `vhttp: h3` and a `detour` to a selector,
the selected member being vless + WebSocket. A few seconds before the stop
the user started a ping of this node (`StartedService.URLTestOutbound`), and
the ping was still going when Stop was pressed. The only blocked goroutine
and two accompanying ones:

| Goroutine | Where it stands | What it is |
|---|---|---|
| `Box.Close → Scope.Close → masque.(*Outbound).Close` | `sync.Mutex.Lock` on `runMu` | the core stop |
| `URLTestOutbound → urltest → masque.DialContext → ensureSession → connect → connectH3WithBudget → quic.DialEarly → Transport.doDial` | `select` waiting for the result of `conn.run()` | the holder of `runMu`, the ping |
| `quic-go Transport.doDial.func1 → Transport.Close` | `chan receive` on `t.listening` | the `conn.run()` goroutine has already returned (the handshake failed or was cancelled) and closes the one-shot transport |
| `quic-go Transport.listen → ReadPacket → UnbindPacketConn → XUDPConn → vless.Conn → WebsocketConn.Read → utls → TCP` | `IO wait` | the transport's listener, a live TCP to the relay |

The chain closes like this:

1. `ensureSession` holds `runMu` for the whole network `connect` (by design
   of [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md): one tunnel build per break).
2. With a fixed `vhttp: h3`, `connect` calls `connectH3WithBudget(ctx, 0)`
   synchronously (only the h3 leg of `auto` is detached from the caller, [SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md)).
3. quic-go gets a foreign `PacketConn` (`createdConn == false`) and does not
   close it. When the one-shot transport goes down (`conn.run()` returned
   — the handshake did not pass in the default 5 s or the dial was
   cancelled), `Transport.Close` does `conn.SetReadDeadline(time.Now())` and
   waits for `<-t.listening` until the listener leaves `ReadPacket`.
4. Through a detour the "socket" is a stream:
   `UnbindPacketConn(XUDPConn(vless.Conn(WebsocketConn(utls))))`.
   `WebsocketConn.SetReadDeadline` returns `os.ErrInvalid`, the other layers
   pass the call on as is. The deadline does not reach TCP, the listener
   sleeps on a live socket.
5. `Transport.Close` does not return → `errChan` in `doDial` gets no result →
   `DialEarly` does not return (and cancelling the context does not help:
   after `ctx.Done()` `doDial` still waits for `errChan`) →
   `connectH3WithBudget` does not reach `udpConn.Close()`, which would wake
   the listener → `runMu` is not released → `Outbound.Close` does not finish.

XUDPConn and vless.Conn report `NeedAdditionalReadDeadline() ==
true`; the transports (`v2raywebsocket.Client.upgrade`, gRPC, XHTTP) wrap the
conn in `deadline.NewConn` for themselves by this flag. masque did not check
the flag.

The #50 hypothesis about the `bindAccess` of the WG endpoint was not
confirmed by the dumps: WG does not appear in them.

## 2. The fix

Two edits in `protocol/masque/outbound.go`, both `// lx: SPEC 146`.

### 2.1 A working read deadline on the detour conn

`connectH3WithBudget`: the UDP conn from `o.dialer` is wrapped in
`deadline.NewConn` before being passed to `bufio.NewUnbindPacketConn`, if
`deadline.NeedAdditionalReadDeadline(udpConn)`. `deadline.Reader` always
reads through a background goroutine and wakes up on `pipeDeadline`, so
`SetReadDeadline(now)` from quic-go interrupts a read already in progress:
the listener gets `os.ErrDeadlineExceeded` (temporary), sees `closeErr !=
nil` and exits, `Transport.Close` returns, `doDial` returns the error,
`connectH3WithBudget` closes `udpConn`, and the background reader of the
wrapper finishes on the closed socket. A direct `*net.UDPConn` does not
carry the flag, the hot path without a detour does not change.

### 2.2 `Close` does not wait for the dial

`runMu` stays the serializer of the tunnel build and is held across
the network call. The state (`sess`, `closed`, `connectCancel`) is kept
under a separate `stateMu`, which is not held across I/O:

- `ensureSession` builds `connectCtx` from the caller's context, registers
  its cancel in `connectCancel`, runs `connect` under it and removes the
  registration on exit;
- `Close` under `stateMu` sets `closed`, takes `sess` and `connectCancel`,
  releases the lock, cancels the connect and tears the session down. `runMu`
  is not taken;
- a session that managed to be built after `Close` (a race between the
  success of `connect` and the setting of `closed`) is torn down by
  `ensureSession` itself, the caller gets `errOutboundClosed`;
- `teardownSession` clears `sess` under `stateMu`.

For a dial this means a context cancel on the core stop: the caller gets an
error, not a tunnel, which is what is expected of a closing outbound. In
`auto` a cancel by the caller is not counted as a verdict on the leg
([SPEC 108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)).

We do not touch the cause in quic-go (`Transport.Close` of a one-shot
transport waits for the listener without closing a foreign conn): we do not
edit the pin, we do not propose it to upstream (ban). The upstream hysteria2/
tuic hand a detour conn to quic-go the same way and carry the same latent
defect — out of the fork's scope.

## 3. Verification

- `protocol/masque/close_wedge_lx_test.go`:
  - `TestH3DialReturnsWhenDetourConnLacksReadDeadline` — the production path
    of `connectH3WithBudget` on a conn without deadlines (net.Pipe +
    `NeedAdditionalReadDeadline() == true`), nobody answers, context 300 ms:
    the call must return. Without the §2.1 wrapper — it hangs (red by the
    test timeout).
  - `TestCloseDoesNotWaitForDialInFlight` — the h3 leg is blocked until the
    context is cancelled; `Close()` returns within a second, `ensureSession`
    gets an error, `sess == nil`. With the old `Close` through `runMu` —
    a deadlock (red).
  - `TestSessionBuiltAfterCloseIsTornDown` — a session built after `Close`
    is torn down, the caller gets `errOutboundClosed`.
- `go test -race ./protocol/masque/` under the build tags — green; `go vet`,
  gofmt.
- Device (LxBox): the reporter's config — a ping of the node "WARP (MASQUE)
  h3" with a `detour` through vless+ws, Stop during the ping → `Stopped`
  without `stuck at closeCommandServer` in the log, the next Start
  without `initialize cache-file: timeout`. Left to the reporter.

## 4. Files

- `protocol/masque/outbound.go` — the fields `stateMu`/`connectCancel`,
  `ensureSession`, `teardownSession`, `Close`, `connectH3WithBudget`
  (`// lx: SPEC 146`), `errOutboundClosed`
- `protocol/masque/lifecycle_test.go` — `runMu` → `stateMu` in the state checks
- `protocol/masque/close_wedge_lx_test.go` — regression tests (new)
