# SPEC: 064 — SELECTOR_INTERRUPT_DEAD_ON_INBOUND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream defect, as old as the interrupt feature itself (c320be75a, 2023-09-15, v1.10.0) |
| Status | D (done), the patch is removed: the call site in `selector.go` went away with the v1.14.4 sync (upstream `03335338a` — the router unfolds groups and attaches the connection through `AttachConnection`), the `SingPacketConn` wrapper was deleted 2026-11-12. Below is the analysis of the defect and of the solution that was in effect before the sync. History: v1 was field-verified on `rc.7` (2026-08-13), then superseded by v2 (a wrapper of the inbound, covers nested groups too); v2 was not run separately; in the field since `v1.14.0-lx.25-rc.7` without complaints, closed by the owner 2026-09-24. ⚠️ v2 gave nested selectors a second lock-acquisition order of `interrupt.Group` → an ABBA deadlock when switching an inner group (issue #20, since `lx.25`); closed in the primitive — [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) |

`interrupt_exist_connections` of `selector` did not work for user traffic. Switching the node inside a group did not break the active connections — they lived on the old node until their own timeout. Only a full restart of the core helped.

Scope: client + core, all platforms. Build tag: none (the base code of groups).

---

## Contents

- [1. Problem](#1-problem)
- [2. Solution (v2 — a wrapper of the inbound connection)](#2-solution-v2--a-wrapper-of-the-inbound-connection)
- [3. Verification](#3-verification)

## 1. Problem

The complaint (2026-08-13, the desktop launcher and LxBox): when the node was changed inside a group, traffic kept going through the previous node. To make the switch take effect, one had to do Stop/Start.

The option `interrupt_exist_connections: true` was set — both in the template and in the config that reached the core. The setting was right but had no effect.

### 1.1 What the option should do

`Selector.SelectOutbound` on a node change calls the break of the group's accumulated connections:

```go
// protocol/group/selector.go:142
s.interruptGroup.Interrupt(s.interruptExternalConnections)
```

`interrupt.Group` closes what lies in its `connections` list (`common/interrupt/group.go:39`). The flag `interruptExternalConnections` only decides whether to touch connections marked external — that is, user ones. With `true` all of them must be broken.

### 1.2 Root cause: the list that the break goes through is always empty

The list is filled in two places — both in the selector's methods as a dialer:

```go
// selector.go:154 (DialContext)
return s.interruptGroup.NewConn(conn, interrupt.IsExternalConnectionFromContext(ctx)), nil
// selector.go:162 (ListenPacket)
return s.interruptGroup.NewPacketConn(conn, interrupt.IsExternalConnectionFromContext(ctx)), nil
```

There are no other registration points in the code base (checked by grep over all production code: the `interrupt` package is not used in `route/`, `adapter/` or `common/dialer/`).

But traffic from an inbound does not reach `Selector.DialContext`. Having chosen an outbound, the router prefers the `ConnectionHandler` interface if it is implemented:

```go
// route/route.go:175
if outboundHandler, isHandler := selectedOutbound.(adapter.ConnectionHandler); isHandler {
	outboundHandler.NewConnection(ctx, conn, metadata, onClose)
} else {
	r.connection.NewConnection(ctx, selectedOutbound, conn, metadata, onClose)
}
```

`*Selector` implements it (`selector.go:28`), so for a selector the first branch is always taken → `Selector.NewConnection`. There the connection is passed on bypassing the selector itself:

```go
// selector.go:165-173
func (s *Selector) NewConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	ctx = interrupt.ContextWithIsExternalConnection(ctx)
	selected := s.selected.Load()
	if outboundHandler, isHandler := selected.(adapter.ConnectionHandler); isHandler {
		outboundHandler.NewConnection(ctx, conn, metadata, onClose)   // branch A
	} else {
		s.connection.NewConnection(ctx, selected, conn, metadata, onClose)  // branch B ← the root
	}
}
```

In branch B the first argument, the dialer, is `selected`, not `s`. `ConnectionManager` calls dial on the one passed:

```go
// route/conn.go:95, 105
func (m *ConnectionManager) NewConnection(ctx context.Context, this N.Dialer, conn net.Conn, ...) {
	…
	remoteConn, err = this.DialContext(ctx, N.NetworkTCP, metadata.Destination)
```

`this == selected` → `DialContext` of the final node is called, bypassing `Selector.DialContext`. The socket is created, but did not get into the selector's `interruptGroup`.

The list is empty, `Interrupt` has nothing to walk over, no connection is broken.

Symmetrically for UDP: `route.go:309` → `Selector.NewPacketConnection` (`selector.go:181`) with the same passing of `selected`.

### 1.3 Why the same mechanism works in `urltest`

`URLTest.NewConnection` passes itself to the dial, not the selected node:

```go
// protocol/group/urltest.go:320-323
func (s *URLTest) NewConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	ctx = interrupt.ContextWithIsExternalConnection(ctx)
	s.connection.NewConnection(ctx, s, conn, metadata, onClose)   // ← s, not selected
}
```

`this == s` → `URLTest.DialContext` → the registration at `urltest.go:277` took place. That is why an automatic node switch in urltest breaks connections, while a manual switch in a selector does not.

That is why the defect went unnoticed for long: in groups with automatic selection connections are broken as they should be.

### 1.4 Why it was not noticed earlier

The option appeared in `c320be75a` (2023-09-15, included in v1.10.0) and already in that commit contained the bypass:

```go
+	ctx = interrupt.ContextWithIsExternalConnection(ctx)
 	return s.selected.NewConnection(ctx, conn, metadata)
```

Registration in `interruptGroup` for the inbound path never existed. The defect is present in the current `upstream/stable` too — checked by comparison (`git show upstream/stable:protocol/group/selector.go`), the fork did not deviate from upstream here.

Masking factors:
- without a break the connections still gradually move over (keep-alive expires, the application reconnects) — the difference is noticeable only under close observation;
- `urltest` breaks connections as it should, and it is the most common group type;
- clients compensated at their own level: LxBox implemented the break through the connection tracker (`CloseConnection` → `connTracker.Close`, `common/trafficcontrol/tracker.go:180`), and the symptom was hidden from users.

### 1.5 What was not the cause

Checked and rejected:

- **Not a missing flag in the config.** `interrupt_exist_connections: true` was present in all groups, including those that came from a subscription.
- **Not the semantics of `isExternal`.** The hypothesis "external connections are not broken with `false`" is right by the code (`group.go:44`), but is beside the point: the list is empty with any flag value.
- **Not the connection tracker.** The LxBox profiler sees the full chain of nodes, but takes it from `trafficcontrol.Manager` — an independent list filled by the router before handing over to the outbound (`route.go:172`). `Chain` is not recorded there on the way through, it is computed by walking the groups by `Now()` (`tracker.go:106-121`). The presence of nodes in the profiler says nothing about the content of `interruptGroup`.
- **Not group nesting.** It reproduces on a direct selector over ordinary nodes.

---

## 2. Solution (v2 — a wrapper of the inbound connection)

Register in `interruptGroup` not the outbound socket but the inbound connection — before the fork of the branches:

```go
// Selector.NewConnection / NewPacketConnection
conn = s.interruptGroup.NewConn(conn, true)              // TCP
conn = s.interruptGroup.NewSingPacketConn(conn, true)    // UDP (N.PacketConn)
```

Breaking the inbound side brings down the copy loop of `ConnectionManager`, which closes the outbound socket — both sides of the connection are closed. `isExternal=true` is accurate: inbound traffic is a user one by definition, with `interrupt_exist_connections: false` it survives the switch, as the semantics of the option intend.

For the UDP path a `SingPacketConn` wrapper over `N.PacketConn` was ported into `common/interrupt` (the standard `NewPacketConn` accepts only `net.PacketConn`).

**Removed.** Upstream closed the defect itself: `03335338a` (in `stable` since v1.14.4, in the 1.15 line `6231b40d7`) removed `Selector.NewConnection` and `NewPacketConnection`, the router unfolds groups and attaches the inbound connection to each group of the chain through `AttachConnection`. Our insertion in `selector.go` went away with this sync, the file `common/interrupt/sing_packet_conn_lx.go` was deleted 2026-11-12 in both lines. The guards remain: `protocol/group/interrupt_selector_lx_test.go` (breaking a live socket on `SelectOutbound`) and the tests of [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md).

The approach is taken from upstream's [PR #4285](https://github.com/SagerNet/sing-box/pull/4285) (xxspa). The PR itself is stuck upstream: its branch is behind `testing`, the diff is bloated to +69922/−7087 in 300+ files, and it has hung for a month without a reaction. The bug was filed there twice — [#4281](https://github.com/SagerNet/sing-box/issues/4281) (a full analysis with the same root and a minimal repro) and [#2625](https://github.com/SagerNet/sing-box/issues/2625) (since 1.11.3). A contribution from us is impossible.

### 2.1 History: v1 (`selected` → `s`) — superseded

The first fix (`bbbf186df`, went into `rc.7`) passed `s` instead of `selected` in branch B, bringing the outbound socket through `Selector.DialContext` with its registration. It worked, but covered only branch B: in branch A (`selected` is itself a `ConnectionHandler` — a nested `selector`/`urltest`, `protocol/dns`) the connection went to the handler directly and got no registration. Branch A cannot be switched to a dial — `protocol/dns` does not dial at all (`DialContext` → `os.ErrInvalid`, `dns/outbound.go:42`).

v2 puts the wrapper before the fork and covers both branches, and returns branch B to the upstream form (`selected`) — less drift on merges.

**Upstream arrived at v1 itself (2026-09-13, merge of `upstream/stable`).** Commit `515a73e4e` "Fix selector not interrupting routed connections" passes `s` instead of `selected` in branch B — exactly the v1 form. Upstream's branch A is still without registration, so the v2 wrapper stays; on branch B the connection is now registered twice (the inbound by our wrapper, the outbound by upstream's `DialContext`), both list nodes are closed by one `Interrupt`, no harm. The tests of §3 are green on both forms. The form of branch B = upstream's, our marker is only on the wrapper.

---

## 3. Verification

The regression test: `protocol/group/interrupt_selector_lx_test.go`.

The test brings up a `Selector` over mock nodes with a `route.ConnectionManager` in the context (neither is mocked); `interrupt_exist_connections: true`.

| Test | Without the fix | v1 | v2 |
|---|---|---|---|
| `TestLxSelectorInterruptViaNewConnection` — a connection from an inbound, branch B, then `SelectOutbound` | **FAIL** | PASS | PASS |
| `TestLxSelectorInterruptHandlerBranch` — `selected` is itself a `ConnectionHandler` (branch A) | FAIL | **FAIL** | PASS |
| `TestLxSelectorInterruptViaDialContext` — the selector as a dialer (the path was always fine) | PASS | PASS | PASS |
| `TestLxSelectorHandlerPathSanity` — an environment control | PASS | PASS | PASS |

The red-check was run both ways: the handler-branch test fails on v1 and passes on v2 — the test distinguishes the approaches.

### 3.1 Field check

- **v1, `v1.14.0-lx.25-rc.7`, 2026-08-13 — passed.** Switching the node takes effect at once, Stop/Start is not needed.
- **v2 — not run separately.** The break mechanism is different (the inbound side is broken, not the outbound socket). In the field since `v1.14.0-lx.25-rc.7` without complaints, closed by the owner 2026-09-24; the patch has since been removed (see the status), there is nothing to check.

### 3.2 Consequences and the remainder

- **A side effect of v2 — closed.** The inbound wrapper of nested selectors nests
  in the order `B(A(raw))`, while the dial side is `A(B(raw))`; the primitive closed the underlying under
  the group lock, and the two orders gave an ABBA deadlock of `Interrupt(B)` against `Close` of DoH through
  an outer `detour` (issue #20). The fix is in `common/interrupt` — [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md);
  the wrapper itself did not change.
- **LxBox.** The core breaks connections itself, and the client-side break through the tracker
  (`CloseConnection` → `connTracker.Close`) duplicates it. Removing it is a separate
  task on the client side; until then the break happens from both sides.
