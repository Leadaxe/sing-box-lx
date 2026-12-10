# SPEC: 178 — TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — closing a `tailscale` endpoint hangs forever inside the netstack of tsnet, and with it the close of the box |
| Status | I (implemented) — approved by the owner 2026-12-10; unit tests on a local netstack; not released, not run on a router |
| Branch | `lx` |
| Build tag | `with_tailscale` (the package); the file itself is `with_gvisor`, like `endpoint.go` — the 1.14 line; on 1.15 the file is absent (§5) |
| Source | A router with lxd, core `v1.14.6-lx.43`, 2026-12-10: a config apply hung, the goroutine dump of the close watchdog |
| Related | [113](../113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md) (another hang in the close of the same endpoint, in `device.Close`), [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) (the close watchdog that gave the dump), [146](../146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) (the same class: a stop of the box that never returns) |

## 1. What the user sees and what they should see

**Now.** A config apply on a router with a `tailscale` endpoint never returns.
The old core has taken down its tun and stands in the close of the
`tailscale` endpoint, the new core does not start, there is no tunnel. The
journal shows `close endpoint/tailscale[…] take too much time to finish!`, then
`close endpoints: still running after 20.00s; not returned yet: [tailscale]`.
Stop, rollback and a repeated apply queue up behind the hung apply. Only a
restart of the service brings the tunnel back; a router reached only through
its own tunnel is cut off until someone restarts the service on site.

**Should be.** Closing a `tailscale` endpoint returns whatever the number of
TCP connections inside its netstack, and the apply finishes with the new core.

The same hang hits any close of the box with such an endpoint: a stop, a
reload, a restart from the app.

## 2. Cause

The endpoint closes its tsnet server; `tsnet.Server.close` calls
`netstack.Impl.Close` (`github.com/sagernet/tailscale`, the pin
`v1.102.1-sing-box-1.14-mod.5.0.20261019070639-79c1732442a9`, files
`wgengine/netstack/netstack.go` and `wgengine/netstack/link_endpoint.go`).

1. The netstack sends its outbound packets through a queue of 512 packets
   (`newLinkEndpoint(512, …)` in `netstack.Create`). It has one reader,
   `Impl.inject`, started by `Impl.Start`. A write into the queue
   (`queue.Write`) waits until there is a free slot or the queue is closed.
2. `Impl.Close` cancels the reader first, then calls `Stack.Close` of gVisor.
   `Stack.Close` (`submodules/gvisor/pkg/tcpip/stack/stack.go` on the `lx` branch) aborts
   every registered endpoint; aborting a connected TCP endpoint
   (`Endpoint.Abort` (`submodules/gvisor/pkg/tcpip/transport/tcp/endpoint.go` on the `lx` branch))
   writes an RST into the queue while holding the lock of that endpoint.
3. The queue is closed only by the next step, `Stack.Wait`, when it removes
   the NICs. Once the RSTs plus the packets already queued exceed 512, the
   next write waits for a slot that nobody frees, and `Impl.Close` never
   returns.

The field dump matches this frame for frame: `queue.Write` ← `sendEmptyRaw`
(RST|ACK) ← `Endpoint.Abort` ← `Stack.Close` ← `Impl.Close` ←
`tsnet.Server.close` ← the endpoint manager close. The reader goroutine is
absent from the dump. How the queue came to be full on the router is not
known: more than 512 TCP connections in the netstack, fewer connections
with the queue already partly full, or a reader that had stopped before the
close (it exits for good on its first send error). The fix does not depend
on which.

The defect is in the code of Tailscale itself: the original
`tailscale.com@v1.102.1` has the same order. The 1.15 line of upstream has
a rewritten tailscale without a gVisor netstack.

Tailscale fixed it in commit `3c0508fa2` (2026-10-13, "avoid deadlocks on
full outbound queues"), in two parts. `Impl.Close` closes the link endpoint
right after cancelling the reader and before the aborts: the step this task
takes from outside. And a write into a full queue no longer waits: the
packet is dropped with `ErrNoBufferSpace`, because the goroutine that
drains the queue can be the one that writes (the reader hands a packet of
the node to itself back to gVisor, `DeliverLoopback`, and gVisor answers on
the same goroutine). The second part is not reproduced here: it is inside
the tailscale module and needs a fork of it. On the 1.14 line a full queue
can therefore still stop the traffic of the node while the box runs; this
task guarantees only that such a state does not block the close, so an
apply or a restart brings the endpoint back.

## 3. What is done

`protocol/tailscale/close_netstack_lx.go` (new) and one insertion in
[`endpoint.go`](../../../protocol/tailscale/endpoint.go):
`scope.Add(t.server.Close)` in `postStart` becomes
`scope.Add(t.closeServerLx)` (`// lx: SPEC 178`). It is the only place in the
package where the tsnet server is closed: the close after a failed start
([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md)) goes through the same scope, the on/off switch does not close the
server.

`closeServerLx` removes the NIC of the netstack
(`ExportIPStack().RemoveNIC(tun.DefaultNIC)`; `tun.DefaultNIC` = 1 = the
`nicID` of the netstack) and then calls `tsnet.Server.Close`. Removing the
NIC closes the link endpoint, and its queue first closes the channel that
the writes wait on: writes already blocked wake up with an error, new ones
fail at once, and the aborts of `Stack.Close` get an error at once: the
removal disables the outgoing NIC, and `Route.WritePacket` refuses the packet
(`isValidForOutgoing`) before it reaches the queue. This is the same step `Stack.Wait` takes at its end, moved before the aborts.

- `DisableNIC` is not enough: it stops new writes but does not wake a write
  already blocked, which holds the lock of its TCP endpoint; `Stack.Close`
  would then wait on that lock.
- Without a netstack (tsnet has not created it) the step is skipped; a
  second call finds no NIC and is not an error.
- Peers see no difference: the reader is cancelled before the aborts, so the
  RSTs of the close never left the node before either.

Side effect: from the removal of the NIC until `Impl.Close` cancels the
reader, the reader wakes on the closed queue, finds no packet and turns
again, logging `[v2] ReadContext-for-write = ok=false` at trace level each
time. The window is the first steps of `tsnet.Server.close`: closing the
listeners, starting two goroutines, `shutdownCancel`.

## 4. Verification

`protocol/tailscale/close_netstack_lx_test.go` builds the netstack the way
`tsnet.Server.start` does, on a fake tun with no peers and no control
server. Only the close is bounded (10 s); a regression fails the test
instead of hanging it.

| Test | State before the close | Result |
|---|---|---|
| `TestCloseNetstackQueueReaderAlive_LX` | reader alive, 300 connections of the node to itself, 601 endpoints | returns in ~1.3 ms |
| `TestCloseNetstackQueueFullNoReader_LX` | no reader (`Impl.Start` not called), 600 dials to an absent peer: 512 SYNs fill the queue, 88 writes blocked in it; the test checks the blocked writes exist before the close | returns in ~1.6 ms, every dial returns |
| `TestCloseNetstackQueueAbsent_LX` | no netstack; a second and third call on the same netstack | no panic, no error |

With the workaround replaced by a no-op, the first two tests fail by the
10 s limit.

The reader turns of the side effect, 15 runs of the first case each (a
formatting logger, like the one of the endpoint): close right after the
workaround — 0 turns in every run; with the steps of `tsnet.Server.close`
in between — median 0, at most 299; with a 1 ms pause — about 10 700
(≈ 10 per µs). The real logger of the endpoint (logtail plus the sing-box
trace log) is slower per line, so it gives fewer turns per µs.

The real `tsnet.Server.Close` is measured on the stand of
[179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) (a box with a
`tailscale` endpoint, no network, log level `trace`): 0
`ReadContext-for-write` lines in 7 closes, on a node with no connections.

`protocol/tailscale/close_box_lx_test.go` checks the wiring on a real
tsnet: a box with a `tailscale` endpoint and no network, 300 connections of
the node to itself (601 endpoints in the netstack of tsnet against a queue
of 512), `box.Close` bounded by 10 s. The close returns in ~1.5 ms, with 0
`ReadContext-for-write` lines in a `trace` log. With the workaround
replaced by a no-op the close does not return, and the core logs
`close endpoint/tailscale[ts] take too much time to finish!`, the line seen
on the router.

Not checked: a router and a live tailnet (peers, a control server, traffic
through the tailnet at the moment of the close).

## 5. What remains open

- A hard limit on the close of the old core in the daemon (if the close does
  not return in time, the daemon logs it and exits, and the service restarts
  with the last working config) covers every hang of this class, not only
  this one. The owner accepted it on 2026-12-10 as a separate task, which
  starts with a description of the behavior for approval; it is not part of
  this task.
- Which of the three explanations filled the queue on the router.
- Removal: with the move to the 1.15 line (its tailscale has no gVisor
  netstack), or when the fork of the 1.14 line picks up the fix of
  Tailscale itself. Commit `3c0508fa2` of tailscale/tailscale (2026-10-13,
  "avoid deadlocks on full outbound queues") closes the link endpoint in
  `Impl.Close` before the aborts and makes the queue write non-blocking. The
  fork pinned here is based on Tailscale 1.102.1 and does not have it; the
  pin is the one of upstream sing-box 1.14, so upstream has the same hang.
  Check on every bump of `github.com/sagernet/tailscale`.
- The 1.15 line (branch `lx-1.15`) has no change. Its tailscale
  (`v1.106.3-sing-box-1.15-mod.1`) has no gVisor netstack: the netstack runs
  on the `tun.Go` stack of sing-tun, and the `linkEndpoint` queue where the
  close got stuck does not exist there. `endpoint.go` keeps the upstream
  `scope.Add(t.server.Close)`; the files of §6 are not in that branch.
  Its guard is `TestCloseWithOpenNetstackConnections_LX`
  (`protocol/tailscale/close_open_flows_lx_test.go`, a different name so
  that merges of `lx` do not touch it): 300 TCP connections of the node to
  itself inside the netstack of a running endpoint, then the close of the
  box under 10 s; the box closes in about 10 ms. Other causes of a hang in
  the close were not looked for on that line.
- The run-time half of the Tailscale fix (a write into a full queue does not
  wait) — only with a fork of `github.com/sagernet/tailscale`, the fifth
  one. Not planned; to be decided if the traffic of a tailscale endpoint
  stops on a running box in the field.

## 6. Files

- `protocol/tailscale/close_netstack_lx.go` — `closeServerLx`,
  `closeNetstackQueueLx` (new)
- `protocol/tailscale/endpoint.go` — `postStart`, one line `// lx: SPEC 178`
- `protocol/tailscale/close_netstack_lx_test.go` — tests (new)
- `protocol/tailscale/close_box_lx_test.go` — the close of a box with a
  real tsnet (new)
- `lx-test/tsclose/` — the diagnostic stand of the analysis, removed
