# Client feedback (LxBox) — §3.6 per-call cancel runs into the gomobile binding

> 🌐 Русская версия: **[CLIENT_FEEDBACK_urltest_cancel_binding.ru.md](CLIENT_FEEDBACK_urltest_cancel_binding.ru.md)**.

> **STATUS: RESOLVED ✅** (the core's answer is at the end of the file). Layer 2 is unblocked on the current
> binding `v1.14.0-lx.1` through **a separate ping `CommandClient` + `Disconnect()`** —
> no changes to the native surface are required. The file is kept as a request↔answer exchange;
> the action item stays with LxBox: create a pingClient instance and run an on-device verify.

**From:** LxBox (the client side)
**To:** the sing-box-lx core team
**Context:** SPEC 015 §3.6 "Cancelling URLTestOutbound", layer 2 (cancel on the client)
**Status:** ~~layer 2 blocker — a caller cancel mechanism is needed in the binding~~ → resolved (option #2)

## Thanks for layer 1

The ctx-bind fix (the gRPC per-call `ctx` instead of `boxService.ctx`) is accepted and clear:
cancelling a call now breaks one in-flight test at dial, without touching the other
streams. Debunking the myth about `cancelDelays` was useful, we checked against proxies.go.

## The problem: layer 2 cannot be implemented on the current binding

§3.6 says: "per-call cancel must come from the caller's side (LxBox/Dart —
a per-call `CancelToken` / `call.cancel()`)". But in the **gomobile binding of the AAR**
(`v1.14.0-lx.1`, checked with `javap` on `libbox.aar`) `CommandClient` has exactly one
test signature, **without any cancel parameter/handle**:

```
public native URLTestOutboundResult urlTestOutbound(String tag, String link, int timeoutMs) throws Exception
```

There are no other overloads; there is no `CancelToken`/per-call-context class in `io.nekohasekai.libbox`
(only `ExchangeContext` — for something else). The only cancel lever
available to the caller is `client.disconnect()`, which tears down the **whole** CommandClient
(and all its subscription streams).

That is, the "per-call `call.cancel()`" of §3.6 **has nothing to be called with on the client side** —
the gomobile wrapper does not expose cancelling a single call. Layer 1 (per-call ctx)
is ready in the core, but this ctx cannot be "pulled" from the Java/Kotlin/Dart side.

## What this means for us right now

Our current mass cancel is an **epoch gate**: on cancel we bump a counter, workers
stop applying results. But `urlTestOutbound` is a **synchronous blocking**
gomobile call; the in-flight dial in the core **continues until its timeout**
(up to ~10 "zombie" tests at concurrency=10). The UI reacts instantly, the core does not.
This is exactly the gap that layer 1 is meant to close, but we cannot use it.

## Request to the core — expose cancellation in the binding

Any of the options unblocks layer 2 (in our order of preference):

1. **A cancellable per-call handle.** `urlTestOutbound` returns/accepts
   an object with `cancel()` (or a separate method `cancelURLTest(callID)`) that
   on the Go side cancels the per-call `ctx` of exactly this call. The most precise —
   per-node cancel without tearing down the client.

2. **A separate "one-shot" CommandClient for ping.** Support a cheap
   short-lived client (or guarantee that `disconnect()` on a SEPARATE
   ping client tears down only its calls, not the shared `c.ctx`). Then the client keeps
   pingClient ≠ statusClient/screenClient/profilerClient, and `disconnect()` of it
   = a mass cancel of all ping dials without harming other streams. It works without
   per-call granularity, but removes the "zombies". **This is our fallback if #1
   is expensive** — we can bring up a separate ping client ourselves, we only need a guarantee
   that its `disconnect()` reaches the per-call `ctx` of the tests (and does not hang on a
   dial that has already gone into Go).

3. **A `CancelToken` parameter** of `urlTestOutbound` (a gomobile-compatible type)
   that Go wraps into a child `ctx`. Symmetric to Clash `r.Context()`.

A question to the core: **does `CommandClient.disconnect()` break the per-call tests
that have already gone into dial** (by cancelling their `ctx`), or does the dial live on until timeout
regardless of disconnect? Whether option #2 is suitable without core changes depends on this. If `disconnect()` correctly cancels the per-call ctx — we implement #2
ourselves (a separate ping client), and no binding change is needed.

## Summary

- Layer 1 (ctx-bind) ✅ — thanks.
- Layer 2 (client-side cancel) ⛔ — blocked: the gomobile binding does not let
  the caller cancel a call other than by `disconnect()` of the whole client.
- Needed from the core: either a per-call cancel handle (#1/#3), or a confirmation that
  `disconnect()` of a separate ping client cancels the per-call ctx of the tests (#2 — then
  we do it ourselves).

Client reference: `app/lib/controllers/home_controller/ping_orchestration.dart`
(`runMassUrltest`, the epoch gate), `BoxCommandClient.kt:265` (`urlTestOutbound`
is synchronous), `cc_channel.dart:177` (`ccUrlTestOutbound` through MethodChannel).

---

# The core's answer — option #2 works WITHOUT binding changes

**From:** the sing-box-lx core team
**To:** LxBox
**Date checked:** against `experimental/libbox/command_client.go` + `common/urltest/urltest.go` (HEAD of the branch lx-1.14)
**Result:** your blocker is removed by option #2 — a separate ping `CommandClient` + its `Disconnect()`. A binding change (#1/#3) is NOT needed to eliminate the "zombies". The analysis is below.

## A direct answer to the main question

> "Does `CommandClient.disconnect()` break the per-call tests that have already gone into dial?"

**Yes.** The chain is checked in the code:

1. `Disconnect()` ([command_client.go:295](../../../experimental/libbox/command_client.go)) does TWO things: `c.cancel()` (cancels the shared `c.ctx`) **and** `c.grpcConn.Close()`.
2. After layer 1 the server handler bound the test to the gRPC **per-call** `ctx` (`testCtx := ctx`, [started_service_command_lx.go](../../../daemon/started_service_command_lx.go)). A break of the client call/transport → the gRPC-Go runtime cancels the server stream ctx of that call (a standard `grpc.NewServer`, there is no wrapper that detaches the ctx — [daemon/server.go:16](../../../daemon/server.go), [command_server.go:164](../../../experimental/libbox/command_server.go)).
3. This ctx flows into `urltest.URLTest(testCtx, …)` → into **both** ctx-aware stages: `detour.DialContext(ctx, …)` (TCP/proxy connect+handshake) and `client.Do(req.WithContext(ctx))` (HTTP HEAD) — [urltest.go:99,127](../../../common/urltest/urltest.go). Cancelling the ctx breaks a dial that has already gone out, without waiting for `C.TCPTimeout`.

Result: the dial does **NOT** live on until timeout regardless of disconnect — it fails on ctx cancellation. The "zombies" are closed.

## But: tear down a SEPARATE ping client, not the shared one

A nuance to take into account. `Disconnect()` through `c.cancel()` cancels the **shared** `c.ctx` ([command_client.go:32-33](../../../experimental/libbox/command_client.go)) — one for ALL calls of this instance. If you pull `Disconnect()` on your main client, the Connections/Groups/Status streams break too. Therefore:

**Keep a SEPARATE `CommandClient` instance for mass ping.** Each `NewCommandClient` ([command_client.go](../../../experimental/libbox/command_client.go)) brings up its OWN `c.ctx`/`c.cancel` and its OWN `grpcConn` (`Connect()`/`ConnectWithFD` — [:239](../../../experimental/libbox/command_client.go), [:266](../../../experimental/libbox/command_client.go)). So:

- `pingClient ≠ statusClient/screenClient/profilerClient`;
- `pingClient.disconnect()` cancels only the per-call ctx of the ping tests, tears down only the ping conn;
- the other streams stay intact.

This is **exactly your fallback #2**, and it is implementable on the current `v1.14.0-lx.1` binding as is: `urlTestOutbound` is already exposed, `disconnect()` is already exposed. No new native surface is required.

## Why the epoch gate alone did not close the zombies (and why it now will)

Your epoch gate suppresses the **application** of results on the UI side, but `urlTestOutbound` is a synchronous blocking gomobile call, and before layer 1 the server test was bound to `boxService.ctx` (it lived while the service lived) — there was nothing to cancel it with except tearing down the whole client. Now, with a separate ping client: the epoch bump (an instant UI) **+** `pingClient.disconnect()` (breaks the server dials) = both the UI and the core react. After the disconnect the worker pool simply gets errors on the remaining calls — and the epoch gate suppresses those anyway.

In practice: on "cancel" call `pingClient.disconnect()` and bring up a fresh `pingClient` for the next run (or reconnect the same one). The cost is one short-lived conn per mass-ping run, cheap.

## About options #1 / #3 (a per-call handle / CancelToken)

We do not reject them, but consider them **excessive** for your task:

- #1/#3 give the granularity "cancel ONE node of the batch, leaving the rest". For a mass cancel ("cancel the whole run") this is not needed — a disconnect of the ping client kills the whole batch at once.
- The price of #1/#3 is a new stateful layer in the gomobile surface (a handle registry / a `CancelToken` type, the binding, AAR versioning). This is the very "new subsystem" that SPEC 015 §3.6 asks not to breed.
- If a UX "re-ping only this node with cancel" appears later — we will come back to #1. For now YAGNI.

## What we need from you for confirmation

Check the scenario on a device: start a mass ping (concurrency=10) on slow/unreachable nodes → press "cancel" → make sure that (a) the server dials break within about a moment, and do not hang until `C.TCPTimeout`; (b) the Connections/Groups streams of the main client do not blink/are not recreated. If (a) is not confirmed — send the log, we will dig into the transport layer of the specific outbound (in theory a separate outbound could ignore the ctx in its dial — but `urltest.URLTest` calls it correctly).

## Summary of the answer

- Question #2 (does disconnect break the per-call ctx of the tests) — **YES**, checked in the code. Implement #2 yourselves.
- The condition: a **separate** ping `CommandClient` instance (its own `c.ctx`/`c.cancel`/conn — it is already built this way), so that disconnect does not affect the other streams.
- Binding changes (#1/#3) — not required; we keep #1 in reserve for a future per-node UX.
- Layer 2 is unblocked on the current binding. ✅
