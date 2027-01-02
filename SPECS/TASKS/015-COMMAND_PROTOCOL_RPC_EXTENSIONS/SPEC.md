# SPEC: 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — extensions of the libbox command protocol (CONSTITUTION §3.6) |
| Status | C (complete) — all calls shipped: `URLTestOutbound` + `GetRules` in `v1.14.0-lx.1-rc.2`; `GetGroups`/`GetOutbounds` + the `len<2` fix in `v1.14.0-lx.1-rc.4`; the `URLTestOutbound` cancel fix (ctx-bind, §3.6) — in releases from `v1.14.0-lx.1`. Layer 2 (mass cancel) is unblocked on the client without binding changes (a separate ping client + `Disconnect()`); the LxBox feedback is closed. Since `v1.14.4-lx.40` `URLTestOutbound` does not write to the record storage and the group status returns `selected_udp` (owner's decisions 2026-11-30, [SPEC 168](../019-URLTEST/HISTORY.md#task-168)); the behavior before that is in [HISTORY.md](HISTORY.md) |

This spec describes the changes to the native libbox CommandClient (gRPC `StartedService`) without which the LxBox UI does not work after the move from the Clash API. The move itself is [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md).

Five RPC changes, all of one class §3.6 (handlers behind `with_lx_command` after the pattern of `daemon/started_service_usbip{,_stub}.go`, a seam in `.proto` under the `// lx:` marker, logic in `*_lx.go`):

| # | RPC / fix | Purpose | Status |
|---|-----------|---------|--------|
| 1 | `URLTestOutbound` | a per-node delay test (outbound/endpoint), URL + timeout, a synchronous answer | ✅ rc.2 |
| 2 | `GetRules` | a snapshot of the rules table (route + DNS) | ✅ rc.2 |
| 3 | `GetGroups` | a unary pull snapshot of groups (the pull vs push gap) | ✅ rc.4 |
| 4 | `GetOutbounds` | a unary pull snapshot of the flat node list | ✅ rc.4 |
| 5 | the `len<2` fix in `readGroups()` | an upstream bug: groups with 0–1 nodes are silently lost | ✅ rc.4 |

Scope: client/command side only (§3.1 client-only, §3.6 item 1 "a bridge only"). Build tag: `with_lx_command`.

**Which of these are upstream defects (see §7):** #3/#4 (pull getters) and #5 (`len<2`), they do not depend on lx. All five changes stay in our tree: contributions to upstream are not available to the fork.

## Contents

- [1. Problem / context](#1-problem--context)
- [2. Common infrastructure (the §3.6 class)](#2-common-infrastructure-the-36-class)
- [3. RPC](#3-rpc)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. Out of scope](#5-out-of-scope)
- [6. References](#6-references)
- [7. Which of these are upstream defects](#7-which-of-these-are-upstream-defects)

---

## 1. Problem / context

LxBox moved from the Clash API to the native CommandClient ([SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md): `with_clash_api` removed in `v1.14.0-lx.1-rc.1`). Before this task the native CommandClient lacked four things that the Clash API had and the UI needs (below is the state at that moment):

- **Per-node delay test.** The existing `rpc URLTest` ([daemon/started_service.go](../../../daemon/started_service.go)) accepts only a group (a hard type assertion on `adapter.OutboundGroup`, refusal "outbound is not a group"), measures with the hardcoded `https://www.gstatic.com/generate_204`, with no timeout, the result goes only to the stream. Clash `/proxies/{name}/delay?url=&timeout=` ([experimental/clashapi/proxies.go:187](../../../experimental/clashapi/proxies.go)) could do: a single node, an arbitrary URL, a timeout, a synchronous answer.
- **The rules table.** Clash `/rules` ([experimental/clashapi/rules.go:24](../../../experimental/clashapi/rules.go)) returned `router.Rules()` as `{type, payload, proxy}`. CommandClient has no analogue.
- **A pull snapshot of groups/nodes.** Clash was pull: `GET /proxies` — call it at any moment, get a snapshot. CommandClient is push-only: groups arrive only as a stream `SubscribeGroups`/`SubscribeOutbounds`. If the start push did not arrive (the stream did not open because of a race of service phases) — there is nothing to re-request with (see §3.3).
- **The group-loss bug.** `readGroups()` silently drops groups with 0–1 nodes (`len<2`) — it violates Clash parity, hides single-node selectors (see §3.5).

The engine and the storages can already do this: `urltest.URLTest(ctx, link, detour)` accepts a URL and a `ctx` deadline; `adapter.Router.Rules()` is public; `s.readGroups()` exists. All that is missing is passing through gRPC (§3.6 "bridge": passing an existing core capability through, not a new subsystem).

By CONSTITUTION §3.1(a) the feature is legal: (a1) LxBox needs it; (a2) it is unavailable in our channel — it was in upstream only through the cut-out Clash API (or is absent as pull); (a3) our own diff (seams in `.proto`/interfaces + handlers in `_lx.go`) is cheaper than bringing back the whole `with_clash_api` HTTP server.

---

## 2. Common infrastructure (the §3.6 class)

### 2.1 Build tag `with_lx_command` (§3.6 item 3)
- The real handlers are behind `//go:build with_lx_command`; the twin file `*_stub.go` behind `//go:build !with_lx_command` returns `codes.Unimplemented` (the pattern: `daemon/started_service_usbip{,_stub}.go`).
- Without the tag the build is behaviorally equivalent to upstream (the new RPCs are not served). The registration of the RPCs themselves in `service` is always generated from `.proto` — only the handwritten handler is gated.
- The tag in `LX_FFI_TAGS_ADD` ([`Makefile.lx`](../../../Makefile.lx), the target `lx-libbox`) — otherwise the RPC will not get into `libbox.aar`. For desktop — in `LX_TAGS` (`Makefile.lx`).

### 2.2 Deterministic proto regeneration (§3.6 item 5)
The generation was not reproducible: `make proto` ([Makefile](../../../Makefile)) shells out to the system `protoc` from PATH, `proto_install` installs `protoc-gen-go@latest` / `protoc-gen-go-grpc@latest`.
- `lx-proto-install` / `lx-proto` were added to `Makefile.lx` with pinned versions: `protoc-gen-go` = v1.36.11 (= go.mod `google.golang.org/protobuf`), `protoc-gen-go-grpc` = v1.5.1 (for `grpc.SupportPackageIsVersion9`). `protoc` is an external dependency (`brew install protobuf`); the generator `cmd/internal/protogen` drives it and strips the version banner (`NormalizeGeneratedProtoFile`) — the build number of `protoc` does not leak. `gofumpt -w` normalizes imports. The regeneration is idempotent (a repeated run — a zero diff).
- `*.pb.go` / `*_grpc.pb.go` are machine output, not edited by hand, carry no markers; on rebase they are regenerated from the merged `.proto`, not merged as text.
- **The price of the pinned toolchain (audited):** the committed `.pb.go` were historically generated by a toolchain other than the pin. The first regeneration under the pin — besides `daemon/started_service.*` — cosmetically rewrites the neighboring generated files of the same `make proto` set: `daemon/managed_service.{pb,_grpc.pb}.go`, `experimental/v2rayapi/stats.{pb,_grpc.pb}.go`, `transport/v2raygrpc/stream.{pb,_grpc.pb}.go` (`(Enum)(0)`→`Enum(0)`, `status.Error`→`Errorf`, import order). A one-time normalization; afterwards it is reproducible.

### 2.3 CI invariant (§3.6 item 7)
In `lx-ci.yml` — both builds: without `with_lx_command` (it compiles, `*_stub.go` returns `Unimplemented`, behavior = upstream) and with the tag (the RPC is served). The usbip pattern makes the check cheap.

---

## 3. RPC

### 3.1 `URLTestOutbound` ✅ rc.2
The seam in [daemon/started_service.proto](../../../daemon/started_service.proto), under the marker:
```proto
// lx:begin lx_command
rpc URLTestOutbound(URLTestOutboundRequest) returns (URLTestOutboundResponse) {}

message URLTestOutboundRequest {
  string outboundTag = 1;   // the tag of an outbound OR an endpoint (NOT a group)
  string link        = 2;   // empty → https://www.gstatic.com/generate_204
  uint32 timeout     = 3;   // 0 → the core default (no explicit deadline); otherwise milliseconds
}
message URLTestOutboundResponse {
  uint32 delay = 1;         // latency, ms (engine: uint16 → uint32 without loss)
  string error = 2;         // "" = ok; otherwise the reason (not-found / timeout / dial / bad-status)
}
// lx:end lx_command
```
The handler — `daemon/started_service_command_lx.go` (+ `_stub.go`):
- **Resolving the tag in both managers:** first `boxService.outboundManager.Outbound(tag)`, on a miss `boxService.endpointManager.Get(tag)`. `adapter.Endpoint` embeds `Outbound`/`N.Dialer` → an endpoint is passed into `urltest.URLTest` without wrappers. No type assertion on `OutboundGroup`.
- **Timeout and context:** the test takes its values (the certificate store, the NTP clock) from `boxService.ctx` and ends with the gRPC call (§3.6); `timeout == 0` → bounded only by the call; `> 0` → `context.WithTimeout(…, time.Duration(timeout)*time.Millisecond)` + `defer cancel()`.
- **The call:** `delay, err := urltest.URLTest(ctx, req.Link, detour)`.
- **The error model — everything in the payload (Variant B), `status.Error` is not used for application failures:**
  | Situation | `delay` | `error` |
  |-----------|---------|---------|
  | success (including 0 ms) | latency | `""` |
  | node not found | 0 | `"outbound or endpoint not found: <tag>"` |
  | the test failed (timeout/dial/bad-status) | 0 | `err.Error()` |

  The handler always returns `(resp, nil)` — the transport gRPC error stays `nil`.
- **Invariant for the client:** the source of truth is the field `error`. `delay` is valid ⟺ `error == ""`. `delay==0 && error==""` = success of 0 ms, not an error (otherwise the worker would catch a false fail on a fast local node).
- **The record storage is not touched:** the measurement does not write the result to `urlTestHistoryStorage` and does not erase a record on error ([algorithm 168](../019-URLTEST/ALGORITHM.md#46-measurement-from-the-app), W1). The address and the timeout of the measurement are set by the application, while `urltest` groups judge a node's liveness by the records for their own address; an application measurement must not affect this.

**Where the delay goes:** only into the synchronous answer of the call — for any node, outbound or endpoint. The streams `SubscribeOutbounds` and `SubscribeGroups` return in `GroupItem.UrlTestDelay`/`UrlTestTime` the records made by group checks and by the clash-API measurement; a `URLTestOutbound` measurement does not appear in them. For an endpoint outside groups there is a record in the stream only if a group checked it.

The client method — `experimental/libbox/command_client_command_lx.go`:
```go
func (c *CommandClient) URLTestOutbound(outboundTag, link string, timeout int32) (URLTestOutboundResult, error)
type URLTestOutboundResult struct {
	Delay int32  // ms, valid ⟺ Error == ""
	Error string // "" = ok; otherwise the reason
}
```
The return is a struct by value with the fields `Delay` and `Error` (the libbox of the 1.15 line is built by sing-ffi; on the 1.14 line gomobile hands over an object with getters); the parameter is `timeout` (not `timeoutMs`); the types are `int32`. The returned Go `error` is a transport failure only; the application outcome is in `Result.Error` (Variant B). `timeout` in ms (`0` → default).

The worker pool (mass ping of N nodes, concurrency=10) is in the client/LxBox, not in the core: the core measures one node synchronously and statelessly. Cancel — see §3.6: after the ctx fix the test is bound to the gRPC per-call `ctx`, cancelling one call breaks one test (per-node, like Clash); a mass cancel = cancelling N pooled calls on the client.

### 3.2 `GetRules` (route + DNS) ✅ rc.2
The seam under the same `// lx:` marker:
```proto
// lx:begin lx_command
rpc GetRules(google.protobuf.Empty) returns (RuleList) {}

message Rule {
  string type    = 1;   // rule.Type()
  string payload = 2;   // rule.String()
  string action  = 3;   // rule.Action().String()
  bool   isDNS   = 4;   // false = route rule, true = dns rule
}
message RuleList { repeated Rule rules = 1; }
// lx:end lx_command
```
The handler (`started_service_command_lx.go`): a snapshot, unary (rules are static).
- **Route rules:** `boxService.router.Rules()` ([adapter/router.go:21](../../../adapter/router.go), public) → `{type, payload, action, isDNS:false}`. The fields are as in Clash `rules.go`.
- **DNS rules:** through a new getter (see §3.2.1) → `{..., isDNS:true}`. `adapter.DNSRule` embeds `Rule` → the same `Type()/String()/Action()`.

#### 3.2.1 A change to an upstream interface for DNS rules (the price of "route + DNS")
`adapter.Router` does not expose DNS rules; `dns.Router.rules []adapter.DNSRule` is private ([dns/router.go:44](../../../dns/router.go)), `adapter.DNSRouter` ([adapter/dns.go:18](../../../adapter/dns.go)) has no getter. +2 touched upstream files, both behind the `// lx:` marker:
- `adapter/dns.go` — add `Rules() []DNSRule` to `DNSRouter`.
- `dns/router.go` — `func (r *Router) Rules() []adapter.DNSRule { return r.rules }`.

Clash did not return DNS rules, there is no reference to compare with.

The client: `func (c *CommandClient) GetRules() ([]Rule, error)`.

### 3.3 `GetGroups` ✅ rc.4 — closing the pull vs push gap

**The problem (pull vs push).** Clash was pull: `GET /proxies` → a snapshot of groups at any moment. CommandClient is push: groups arrive only as the stream `SubscribeGroups`. The stream sends the initial snapshot as the first `Send` (`readGroups()` before `select`), but only if it opened: `waitForStarted` ([started_service.go](../../../daemon/started_service.go)) rejects a subscription with an error when the service is not `STARTED`/`STARTING` (`IDLE`, `STOPPING`, `FATAL` on restart/reconnect). If the stream did not open or broke — there is nothing to re-read with: the client is forced to recreate the whole `screenClient` (a heavy `refreshScreen` that breaks `SubscribeConnections`). **Confirmed on a device:** the watchdog makes 2 retries through `refreshScreen`, the groups stay empty (`tunnel=connected`, traffic flows, but `groups=[]`, `nodes=0`). Resubscribing ≠ pull.

**The solution.** A unary snapshot on top of the existing `s.readGroups()` ([started_service.go:457](../../../daemon/started_service.go)), reusing the existing message `Groups` (no new messages):
```proto
// lx:begin lx_command
rpc GetGroups(google.protobuf.Empty) returns (Groups) {}
// lx:end lx_command
```
The handler (`started_service_command_lx.go`): under `serviceAccess.RLock` check `serviceStatus == STARTED` (as `GetRules`; for a unary call it is more correct to return an error at once than to have `waitForStarted` wait for a phase change — the client learns the reason immediately), then call `s.readGroups()` and return. The body is a copy of the preparation from `SubscribeGroups`, but a single `readGroups()` + `return` instead of a loop with `Send`. The error when not `STARTED` — `status.Error(codes.FailedPrecondition, ...)` (the unary read convention, as `GetRules`; not Variant B).

The client: `func (c *CommandClient) GetGroups() ([]OutboundGroup, error)` — the same items as in `SubscribeGroups`.

### 3.3a The group fields `mode` and `selected_udp`

In the `lx_command` block of the message `Group` (`GetGroups`, `SubscribeGroups`):

```proto
string mode = 7;          // "fastest" | "balancer" | "failover"; empty for a group not of type urltest
string selected_udp = 8;  // the node for UDP, only when it differs from selected
```

`selected_udp` is filled only for a `urltest` group in the `fastest` mode, where the node for UDP
is selected separately. In `failover` there is one node, `balancer` has no single selection, for a selector the field
is empty. For a client that does not know this field nothing changes. The modes —
[SPEC 019](../019-URLTEST/HISTORY.md#имена-режимов).

### 3.4 `GetOutbounds` ✅ rc.4

The same pull vs push gap for the flat node list. `SubscribeGroups` covers only nodes inside groups; single outbounds and any endpoints (WG/AWG) are visible only through `SubscribeOutbounds` (see the map §3.1). Therefore both `GetOutbounds` and `GetGroups` are needed.
```proto
// lx:begin lx_command
rpc GetOutbounds(google.protobuf.Empty) returns (OutboundList) {}
// lx:end lx_command
```
The handler: there is no `readOutbounds` as a separate function (`SubscribeOutbounds` builds `OutboundList` inline: a walk over `outboundManager.Outbounds()` + `endpointManager.Endpoints()` + `LoadURLTestHistory`). To not touch the upstream `started_service.go` with an extra refactor — duplicate the builder in `_lx.go` and return `OutboundList` (reusing the existing message). `RLock` + the `STARTED` check + `status.Error`, as `GetGroups`.

The client: `func (c *CommandClient) GetOutbounds() ([]OutboundGroupItem, error)`.

### 3.5 The `len<2` fix in `readGroups()` ✅ rc.4 — an upstream bug

`started_service.go:495`:
```go
if len(g.Items) < 2 {
    continue   // ← a group with 0 or 1 nodes is silently dropped
}
```
A group with one node (a frequent case — `proxy → one server`), an empty group, or a group where some nodes did not resolve (`!isLoaded`) and one is left — do not get into `Groups`. An upstream defect (it came with the refactor `5bc0dfa9` "platform: Refactoring libbox to use gRPC-based protocol"). Clash returned `group.All()` without a filter by count → with the move, groups with 1 node disappeared (a visible regression).

`readGroups()` is the only source, it is called by `SubscribeGroups` (the start broadcast) and `GetGroups`. The fix here covers both paths.

**The fix:** remove the condition `len(g.Items) < 2 { continue }` — groups of any size are valid. (If upstream introduced it as anti-noise — there is no rationale in the code; Clash parity requires returning all.)

**Current state.** Upstream itself softened the filter to `len(g.Items) == 0` — it drops only groups without a single loaded node. We have no filter at all, and it is not behind a tag: `GetGroups` and `SubscribeGroups` return empty groups too. This is the only difference from upstream here, and it applies to any config.

### 3.6 Cancelling `URLTestOutbound` (per-node cancel)

**How it was in Clash.** There was no separate "cancel" endpoint (`cancelDelays`) in the Clash API: `experimental/clashapi/proxies.go` exposed only `GET /proxies/{name}/delay` (unary). Cancellation was per-request and implicit: each delay test went as a separate HTTP request, chi bound `r.Context()` to the life of that request, and `getProxyDelay` wrapped it in `context.WithTimeout(r.Context(), …)` and passed it to `urltest.URLTest(ctx, …)`. The client broke/aborted the HTTP request → `r.Context()` was cancelled → `DialContext` failed. "Cancel the whole mass ping" = the client aborted its N requests; there was no single server button.

**What broke with the move.** The first implementation of `URLTestOutbound` (rc.2) bound the test to the long-lived `boxService.ctx`, ignoring the gRPC per-call `ctx` of the handler:
```go
testCtx := boxService.ctx                                  // ← lives while the whole service lives
if request.Timeout > 0 { testCtx, _ = context.WithTimeout(boxService.ctx, …) }
```
Therefore a cancel of the call on the client (gRPC CANCELLED / a stream break) did not reach the dial: the test outlived the call and finished by itself. The only lever left was to tear down the whole connection (it breaks the Connections/Groups streams too).

**The fix (layer 1, done in code).** Bind the test to the gRPC per-call `ctx` — the first argument of the handler, which gRPC cancels automatically when the call is cancelled/the stream breaks:
```go
testCtx, cancel := probeContext(boxService.ctx, ctx)       // ← values of the core, ends with the gRPC call
defer cancel()
if request.Timeout > 0 { testCtx, cancel = context.WithTimeout(testCtx, …); defer cancel() }
```
The values come from the core ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96), 2026-12-21): the call `ctx` alone carries neither the certificate store nor the NTP clock, and an HTTPS test refused a root from the `certificate` section.
This is a word-for-word analogue of Clash (`r.Context()` → `testCtx`): cancelling one call breaks one test at its dial/handshake, without touching the other streams. `boxService` below is still needed (resolving the tag, history). Only `daemon/started_service_command_lx.go` (the handler) + a comment in `experimental/libbox/command_client_command_lx.go` are touched.

**Cancelling a mass ping (layer 2, on the client) — through a separate ping client.** By the LxBox feedback: the libbox binding does not expose a per-call cancel — `urlTestOutbound(tag, link, timeoutMs)` has no cancel parameter/handle, and the Go `CommandClient` keeps one `c.ctx` for all calls of the instance (`getClientForCall` → the shared `c.ctx`, one `c.cancel`). Therefore a "per-call `call.cancel()`" is not implementable on the current binding — the caller's only lever is `Disconnect()`.

A solution without binding changes: keep a separate `CommandClient` instance for mass ping (`pingClient ≠ statusClient/screenClient`). Each `NewCommandClient` brings up its own `c.ctx`/`c.cancel`/`grpcConn`, so `pingClient.Disconnect()` (`c.cancel()` + `grpcConn.Close()`) cancels only the per-call ctx of the ping tests, without touching other streams. The chain is checked: disconnect → gRPC breaks the server stream ctx of this conn → `testCtx` (layer 1) is cancelled → `urltest.URLTest` breaks `DialContext`/`client.Do` before `C.TCPTimeout` (both are ctx-aware). This closes the "zombie" tests (up to ~concurrency in-flight dials) that the epoch gate alone did not suppress (it suppresses applying the result in the UI, not the server dial). On cancel: an epoch bump (UI) + `pingClient.disconnect()` (core) + a fresh pingClient for the next run.

**A server batch `CancelURLTests` (postponed, see §5).** A single server RPC "cancel the whole ping in one call" by token would save N cancels over the network, but requires a stateful registry in the core (`map[token][]CancelFunc` + a mutex + token lifecycle) — the category of a "new subsystem" that §3.6 asks to avoid ("a bridge only"). The gain (microseconds against a stateful layer) does not justify the diff to upstream. Rejected with a condition: come back if a profile shows that N client cancels are expensive. It is not needed for a mass cancel either: `pingClient.Disconnect()` kills the whole batch in one call without server state.

**Layer 2 status.** Unblocked on the current binding (option #2: a separate ping client + `Disconnect()`); no changes to the native surface are required. The LxBox feedback ([CLIENT_FEEDBACK_urltest_cancel_binding.md](CLIENT_FEEDBACK_urltest_cancel_binding.md)) is closed. What remains is the on-device verify on the LxBox side: a mass ping of unreachable nodes → cancel → the server dials break before `C.TCPTimeout`, the other streams are intact (criterion §4.5a). A granular per-node cancel (#1/#3) is in reserve for a future UX.

### 3.7 The lower limit of the interval of `SubscribeStatus` and `SubscribeConnections`

The `Interval` field in the request is a `time.Duration`, that is, nanoseconds. Both streams take the interval through `clampSubscribeInterval` (`daemon/started_service.go`), without a tag and without a marker:

| `Interval` | upstream | ours |
|---|---|---|
| `0` or less (not set) | 1 s | 200 ms |
| from 1 ns to 200 ms | as is | 200 ms and a warn in the daemon log |
| 200 ms and more | as is | as is |

A difference from upstream for any client: one that did not set an interval gets ticks 5 times more often than in upstream. The limit was introduced after a launcher that sent `1000` in milliseconds: the server started a ticker at 1 µs, and `SubscribeConnections` took a whole CPU core (commit `fca1d367e`). The owner refused to return 1 s for an unset interval.

### 3.8 A measurement of one node waits for its tunnel

`URLTestOutbound` and `GetURLViaOutbound` are asked for by a person or an app and answer "does this node work". A tunnel endpoint brings its tunnel up in the background after the start, and an `on_demand` one sleeps while the routing does not refer to it: both refuse a connection at once, and the call called a live node dead (L×Box, 1.15.0-lx.1-rc.16). The rules, line 1.15 only:

- **What is waited for.** The endpoints the node leads to through `detour`, through outbounds too, and its own one, dependencies first, up to a group: its members are not touched. The node of `handshake.detour` counts while the tunnel it opens is not up. The walk is `adapter.EndpointChain`, the same one the `tools` commands use ([SPEC 198](../198-TOOLS_ENDPOINT_START/SPEC.md)).
- **The delay does not include the wait.** The clock starts once every endpoint accepts connections; so does `elapsedMs` of `GetURLViaOutbound`.
- **One deadline for the wait and the measurement:** `timeout` and the call itself. Without `timeout` the wait is not longer than 15 s (`C.TCPTimeout`).
- **The answer of a dead node** comes at the deadline and names the reason the node gave: `endpoint is not ready yet: <error of the last attempt>`. An endpoint below the measured one is named in front: `endpoint/<type>[<tag>]: …`. A failed attempt does not end the wait, the node makes the next one. A WireGuard node has no attempts to report: if a measurement times out and no peer has answered a handshake, the error starts with `no handshake with the peer`. An attempt that is still running has no error yet; then the answer names what the node waits for and for how long: `no answer from 162.159.198.2:443 for 5s`. `masque-client` with a server given by name, `openconnect`, `sstp-client`, `ikev2-client` and `openvpn-client` over UDP say `still connecting to <server>`, `masque-client` with `handshake.detour` — `waiting for the handshake with <server> through <tag>`; with `detour` it adds `through <tag>`. `openvpn-client` over TCP and `netbird` do not know the address: the answer stays without it.
- **At once** answer a node switched off by hand anywhere on the path, a client that has stopped with a final error, a registration WARP refuses, a rejected Tailscale key, a VPN client that waits for a login (`login required`).
- **An `on_demand` node is awake for the time of the call.** The reference manager stays the one owner of its sleep: the call adds the endpoints to what the manager counts as needed (`adapter.EndpointHolder`, `route/reference_hold_lx.go`) and takes them back at the end, on an error and on a cancel. Calls add up. The orders come only from the manager's pass, so a change of the routing or a pause of the device during the call is carried out by the pass after the last release.
- **WireGuard and AWG** are left out of the hold: they wake for the connection of the measurement itself, through the build budget, and fall asleep by their own rules ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)). The wait before it wakes and builds nothing and does not move the idle clock.
- **A Tailscale node without `on_demand`** is ready as soon as it has its network map: it works without the control server.

The calls through one named node:

| Call | Wakes and waits |
|---|---|
| `URLTestOutbound`, `GetURLViaOutbound` | yes |
| `URLTest` with the tag of a node | yes, in the background, 15 s at most; the record is written and erased as before |
| Clash API `GET /proxies/{name}/delay` | yes, within its `timeout`. The answers and the record are upstream's; the reason of the node is added to `message` after upstream's words: `Timeout: endpoint is not ready yet: …`. A client that leaves during the wait ends it, and the record stays; the measurement itself runs on, as before ([SPEC 194](../194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md)) |
| `StartNetworkQualityTest`, `StartSTUNTest` with a tag | yes, before the test starts, 15 s at most |
| `StartConnectionTest` with a tag | the node is only kept awake: the wait for its tunnel is the connection's own and shows in the stages, which is what the test is for |
| the `tools` commands | yes, by themselves ([SPEC 198](../198-TOOLS_ENDPOINT_START/SPEC.md)) |
| any of them with a group; `URLTest` of a group; Clash API `GET /group/{name}/delay` | no |
| the tests through the router (an empty tag), `MatchRoute` | no: no node is named, the rules decide |
| Tailscale and NetBird ping, Taildrop, SSH, certificates | no: these are actions inside the network of the endpoint, not a measurement through it |

A group never waits for a member: its probes do not go through here ([ALGORITHM 019](../019-URLTEST/ALGORITHM.md#47-a-member-that-is-not-ready), K2).

The code is one function for all of them, `lxprobe.Core.Prepare` (`common/lxprobe`); the wait of each endpoint is `adapter.EndpointUpWaiter`, in `probe_ready_lx.go` of its package, or `adapter.EndpointReadyWaiter`. Tests: `daemon/probe_ready_lx_test.go`, `daemon/probe_inputs_lx_test.go`, `daemon/probe_ready_live_lx_test.go` and `daemon/clash_delay_live_lx_test.go` (a started core), `route/reference_hold_lx_test.go`, `protocol/{masque,wireguard}/probe_ready_lx_test.go`.

---

## 4. Acceptance criteria

1. (✅ rc.2) A build with `with_lx_command`: `URLTestOutbound` measures an outbound and an endpoint (AWG/WG); a custom `link`/`timeout` are applied; the `error` field per the table of §3.1; `delay==0 && error==""` = success of 0 ms.
2. (✅ rc.2) `GetRules` returns route and DNS rules with the `isDNS` separation; the route fields match Clash.
3. (✅ rc.4) `GetGroups` returns the same snapshot as the first `Send` of `SubscribeGroups`; it can be called at any moment when `STARTED`, without touching the active streams; when not `STARTED` — a `status.Error` with the reason.
4. (✅ rc.4) `GetOutbounds` returns the same as `SubscribeOutbounds` (all outbounds + endpoints with the delay from history).
5. (✅ rc.4) After the `len<2` fix: groups with 1 node are visible both in the start broadcast of `SubscribeGroups` and in `GetGroups`.
5a. (§3.6) `URLTestOutbound` ends with the gRPC per-call `ctx` and takes its values from `boxService.ctx` (a root from `certificate` is trusted): cancelling a call (gRPC CANCELLED) breaks one in-flight test at the dial, the other streams (Connections/Groups) are alive; the service does not stop. A mass cancel is done by the client (N pooled calls). A server batch RPC is not introduced.
5b. (§3.8) A measurement right after the start, of a sleeping `on_demand` node and of a chain succeeds; the node sleeps again after it. A dead server: the deadline and the reason.
6. A build without `with_lx_command`: compiles, all RPCs → `codes.Unimplemented`, behavior = upstream.
7. The `Makefile.lx` proto target regenerates `*.pb.go` reproducibly; the generated code is gofmt-clean, without `// lx:` markers.
8. CI is green on both builds (§2.3).
9. `with_lx_command` in `LX_FFI_TAGS_ADD` (AAR) and `LX_TAGS` (desktop).
10. The list of touched shared files matches the actual diff:
    - **Seams under `// lx:`:** `daemon/started_service.proto`, `adapter/dns.go`, `dns/router.go`. The §3.5 fix is a change to `daemon/started_service.go` (under `// lx:` or as an upstream bugfix, see §7).
    - **Build/CI:** `Makefile.lx`, `.github/workflows/lx-ci.yml`.
    - **Regeneration of the SPEC proto:** `daemon/started_service.{pb,_grpc.pb}.go`.
    - **Cosmetic regeneration under the pin (one-time, §2.2):** `daemon/managed_service.*`, `experimental/v2rayapi/stats.*`, `transport/v2raygrpc/stream.*`.
    - **Logic — in new files:** `daemon/started_service_command_lx.go` + `_stub.go`, `experimental/libbox/command_client_command_lx.go`. The cancel fix §3.6 changes the first two (handler: `testCtx` from `probeContext`; client: a comment) — the same files, no new ones.

---

## 5. Out of scope
- A separate history RPC (`GetURLTestHistory`) — rejected: the delay is synchronous in the RPC answer, the live history flows in `SubscribeOutbounds`/`SubscribeGroups`.
- A server batch `CancelURLTests` RPC — postponed (§3.6): per-node cancel is already given by the gRPC call ctx (layer 1), a mass cancel is N calls on the client (layer 2); a server stateful token registry contradicts §3.6 "a bridge only". The condition for coming back is profile evidence that N client cancels are expensive.
- `timeout` in microseconds / changing the delay type — rejected: ms, `uint16`→`uint32`.
- A DNS rule-set (headless) snapshot, server/inbound RPC — future SPECs.

---

## 6. References
- CONSTITUTION §3.6 (the class of libbox command extensions), §3.1(a) (the triple test).
- [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) — the move Clash API → CommandClient (the context of this SPEC).
- The semantics reference: `experimental/clashapi/proxies.go` (per-node delay + the list), `rules.go` (rules).
- The gating pattern: `daemon/started_service_usbip{,_stub}.go`.
- The engine/storage: `common/urltest/urltest.go`, `HistoryStorage`; `s.readGroups()` (`daemon/started_service.go:457`).

---

## 7. Which of these are upstream defects

Contributions to upstream are not available to the fork, so the changes live in our tree. On a merge it matters which of them upstream can close itself:

- **Upstream defects, independent of lx:**
  - **#5 `len<2`** — a bug of their own refactor `5bc0dfa9`, breaks Clash parity. The fix is one line; if upstream fixes it, we take its line.
  - **#3/#4 pull getters** (`GetGroups`/`GetOutbounds`) — a structural gap of their protocol (push-only, no unary analogue of `Subscribe*`). Useful to any CommandClient client, not only to us.
- **The form (#1/#2, #3/#4):** all these RPCs live in the lx form — behind `with_lx_command`, under `// lx:` markers, handlers in `_lx.go` (§3.6). A conversion to the upstream form (no build tag and markers, handlers in `started_service.go`) is not needed.

#1/#2 shipped in `rc.2`, #3/#4/#5 in `rc.4`. The section is for syncs: when upstream closes one of the defects itself, our change is removed and the diff to upstream shrinks (CONSTITUTION §2).
