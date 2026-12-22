# SPEC: 084 — INTERRUPT_GROUP_ABBA_DEADLOCK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — our regression on top of [SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2: the inbound-connection wrapper gave nested selectors a second lock acquisition order; the upstream primitive `interrupt.Group` (c320be75a) closes connections under its own mutex and is safe while there is no such nesting, as in upstream |
| Status | D (done), the patch was removed by sync [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109) (upstream `0ed951aa0` took the same fix; `group.go` and `conn.go` equal upstream. The `SingPacketConn` wrapper from [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) was removed on 2026-11-12 together with its case in the unit test, `Conn` and `PacketConn` remain) — red/green on a unit (three kinds of wrappers) and on an e2e stand of nested selectors with `route.ConnectionManager`, `-race`; not run on the issue #20 reporter's config (ticket closed by the owner 2026-09-14 without confirmation); in the field since `v1.14.0-lx.38` with no complaints, closed by the owner 2026-09-24 |
| Related | [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) — the source of the inbound wrapper; issue [#20](https://github.com/Leadaxe/sing-box-lx/issues/20) — a report with goroutine dumps and the correct diagnosis |

Before the fix, switching a nested selector (`global-auto-out → eu-auto-out → node`) while a
connection raised through the outer group was alive (DoH with `detour` to
`global-auto-out`) stopped all proxied traffic until the core restarted. The root
is an ABBA deadlock of two `interrupt.Group`s: the inner group's `Interrupt`
held its own lock and closed the outer group's wrapper, the DoH connection's
`Close` held the outer lock and waited for the inner one. After that every new
connection through either group stood in `NewConn` / `NewSingPacketConn` on the
same lock. The fix is in the primitive: the group's lock is no longer held for
the duration of someone else's `Close`.

Build tag: none (the base group code). Scope: client + core, all platforms.
Releases since `v1.14.0-lx.25` are affected (the v2 wrapper commit e3ebbbaf9, 2026-08-13).

---

## Contents

- [1. Problem](#1-problem)
- [2. Solution](#2-solution)
- [3. Verification](#3-verification)
- [4. Limits](#4-limits)
- [5. Removal condition](#5-removal-condition)

## 1. Problem

### 1.1 Symptom (issue #20)

`v1.14.0-lx.35`, OpenWrt under procd, TUN with `auto_route`/`strict_route`. The chain
`global-auto-out (selector) → eu-auto-out (selector) → eu-auto-out-failsafe
(urltest) → node`; `dns-global` goes through `detour: global-auto-out`. Both
selectors have `interrupt_exist_connections: true`.

Step: in `eu-auto-out` select a specific node, then go back to
`eu-auto-out-failsafe`. Proxied traffic stops flowing and does not
recover; subsequent switches hang too; only a restart
helps. The reporter's goroutine dumps:

| Metric | Before | After |
|---|---:|---:|
| Goroutines | 609 | 981 |
| In `sync.Mutex.Lock` with a stack in `common/interrupt` | 0 | 67 |

Of the 67: 47 in `NewConn`, 11 in `NewSingPacketConn`, 6 in `Conn.Close`, 1 in
`SingPacketConn.Close`, 2 at the entry of `Interrupt`. 58 wait for lock A (the
outer group), 9 — for lock B (the inner group). The stacks of the two goroutines
waiting for each other:

```text
goroutine 3178 [sync.Mutex.Lock, 3 minutes]:            ← holds B, waits for A
interrupt.(*Conn).Close(...)                  conn.go:32
interrupt.(*Group).Interrupt(B, true)         group.go:55
group.(*Selector).SelectOutbound(...)         selector.go:142
clashapi.updateProxy(...)

goroutine 1058 [sync.Mutex.Lock, 3 minutes]:            ← holds A, waits for B
interrupt.(*Conn).Close(...)                  conn.go:32   (inner wrapper)
interrupt.(*Conn).Close(...)                  conn.go:35   (outer wrapper)
crypto/tls.(*Conn).Close(...)
http2.(*ClientConn).closeConn(...)            ← the DoH HTTP/2 client closes the connection
```

### 1.2 Root: two nesting orders of the wrappers

The primitive (`common/interrupt`, before the fix) closed the underlying connection under the
group's mutex — both in `Interrupt` and in the three Close wrappers:

```go
func (g *Group) Interrupt(interruptExternalConnections bool) {
	g.access.Lock()
	defer g.access.Unlock()
	for element := g.connections.Front(); element != nil; element = element.Next() {
		if !element.Value.isExternal || interruptExternalConnections {
			element.Value.conn.Close()          // ← someone else's Close under our lock
			...
func (c *Conn) Close() error {
	c.group.access.Lock()
	defer c.group.access.Unlock()
	c.group.connections.Remove(c.element)
	return c.Conn.Close()                       // ← the same
}
```

While the registered `io.Closer` is a raw socket, this is harmless. But with nested
selectors the registered connection is itself a wrapper of another
group, and in two opposite orders:

- **Inbound from an inbound.** `outer.NewConnection` wraps the raw conn with group
  A ([SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2), then — since `selected` implements `ConnectionHandler` — hands
  it to `inner.NewConnection`, which wraps the already `A(raw)` with group B. The result
  is `B(A(raw))`: `Close` takes B, then A. B's list holds an entry with
  `conn = A(raw)` — which `Interrupt(B)` closes.
- **Outbound through `detour`.** `outer.DialContext → inner.DialContext → node`;
  the wrappers are put on the way back: `A(B(raw))`. `Close` takes A, then B.

Hence the ABBA: `Interrupt(B)` (switching `eu-auto-out` through the Clash API)
holds B and in `A(raw).Close()` waits for A; the DoH HTTP/2 client, closing
`A(B(raw))`, holds A and waits for B. Both stand forever, and behind them — all
`NewConn`/`NewPacketConn`/`NewSingPacketConn` on A and B, i.e. every new
connection through either group. Meanwhile the UI already shows the new tag:
`SelectOutbound` saves the choice before `Interrupt`.

The window exists even without `Interrupt`: an ordinary `Close` of an inbound
(`B→A`) against a `Close` of an outbound (`A→B`) is the same ABBA, only the
window is narrow (two `Close`s at the same moment). `Interrupt` widens the
window: the lock is held for the time of closing dozens of connections in a row.
Symmetrically, `Interrupt(A)` (switching the outer selector, `A→B`) collides
with a natural `Close` of an inbound (`B→A`).

### 1.3 Why this is our regression and not upstream's

In upstream the inbound side is not wrapped at all (that was the [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) defect:
`interrupt_exist_connections` did not reach the traffic from an inbound). Its
only wrapper nesting is the dial side `A(B(raw))`, and all paths take the locks
in one order `A→B`: `Close` of the outer wrapper, `Interrupt(A)`; `Interrupt(B)`
closes only raw sockets. One order → no deadlock, and "Close under the lock"
does not harm upstream. The upstream commit `515a73e4e` (branch B: `s` instead
of `selected`) does not change the picture — the registration there goes through
`DialContext`, i.e. in the same order.

The inbound wrapper from [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2 (e3ebbbaf9, lx.25) added the second order. It
cannot be dropped: without it inbound traffic is not interrupted. The primitive
holds the lock for the duration of someone else's `Close`, and with any wrapper
over a wrapper the lock order does not depend on it. So the fix is in the
primitive, not in the selector.

### 1.4 Blast radius

- **Topology:** a selector whose `selected` is another selector (the handler
  branch), of any depth; "region → auto group → node" is assembled this way.
  `selector → urltest` and `chain` are not affected: they do not wrap the
  inbound, and the order stays single.
- **Trigger:** `Interrupt` of the inner selector (Clash API / `SelectOutbound`
  from LxBox and the launcher) with `interrupt_exist_connections: true` — together with
  closing any connection raised through the outer selector: DoH with `detour`,
  rule-sets' `download_detour`, any outbound with a `detour` to the outer group.
  Plus the narrow "Close against Close" window on any switch even without the option.
- **Consequence:** both locks are taken forever; all new TCP and UDP through
  these groups stands in registration, old connections live until their timeout;
  only a core restart cures it.
- **Workaround before the fix** (the reporter found it):
  `interrupt_exist_connections: false` on the inner selector closes the path
  through `Interrupt` — the inbound's entry is marked `isExternal`, and without
  the flag it is not touched. The narrow "Close against Close" window is not
  closed by the workaround.
- **Releases:** `v1.14.0-lx.25` … `lx.37`.

## 2. Solution

The invariant: the group's lock is never held for the duration of the underlying
`Close`. Then the order of the wrappers does not matter: only list operations
stay under the lock, and they take no other lock.

- `Group.Interrupt`: under the lock walk the list, remove the matching entries and collect
  their `io.Closer`s; release the lock; close what was collected.
- `Conn.Close` / `PacketConn.Close` / `SingPacketConn.Close`: under the lock remove
  the entry; release; close the underlying one.

The marker `// lx: SPEC 084` at all four points (`common/interrupt/group.go`,
`common/interrupt/conn.go`).

What became a race and why that is safe:

- `Interrupt` and the wrapper's `Close` on the same entry can now go at the same
  time. Removal from the list is protected by the lock, and `list.Remove` in
  sing is a no-op for an already removed element (`e.list == l`). The underlying
  one is closed twice — that was so before the fix too (`Interrupt` closed, then
  the wrapper closed again), only after the fix the second `Close` can arrive in
  parallel; the `net.Conn` contract allows simultaneous calls.
- Registration after `Interrupt`: a connection dialed through the old selection
  can get into the list after the removal. That was so before — the dial never
  went under the group's lock; the next `Interrupt` will remove it.

The semantics of `isExternal`, the closing order and the composition of the list did not change.

## 3. Verification

**`common/interrupt/group_lx_test.go`** — the primitive, no selectors:

- `TestLxGroupNestedInterruptCloseNoDeadlock` — two groups, `B(A(raw))` for the
  inbound and `A(B(raw))` for the outbound, for all three wrappers (`Conn`,
  `PacketConn`, `SingPacketConn`). Determinism by a "latch": B's first entry
  blocks its `Close` until a signal, so that `Interrupt(B)` and the outbound's
  `Close` meet in every run. A red check on the pre-fix code: all three subtests
  fail by timeout "`Interrupt(B)` did not finish in 3 s".
- `TestLxGroupInterruptExternalOnlyOnRequest`, `TestLxGroupCloseAfterInterruptIsIdempotent`
  — the `isExternal` semantics and the validity of `Close` after `Interrupt`.

**`protocol/group/interrupt_nested_deadlock_lx_test.go`** — the reporter's
scenario on the core's `Selector`s and `route.ConnectionManager`:
`global-auto-out → eu-auto-out → node`, an inbound through
`outer.NewConnection`, "DoH" through `outer.DialContext`, then
`inner.SelectOutbound` at the same time as `Close` of the DoH connection. Red
check: "`SelectOutbound` did not finish in 3 s". Green: the switch went through,
the node socket, the inbound and DoH are closed, a new dial after the switch
does not hang.

`go test -race` on `common/interrupt`, `protocol/group`, `protocol/chain` —
green; a build with the full `LX_TAGS` is clean.

### 3.1 Field check — not done

The reporter's config (OpenWrt, `lx.35`): under traffic with a live DoH switch
`eu-auto-out` to a node and back to `failsafe` several times in a row. Expectation:
traffic flows, the goroutine dump has zero `sync.Mutex.Lock` entries with a stack in
`common/interrupt`.

### 3.2 Open

- The reporter separately mentions "previously observed direct bootstrap
  timeouts" — these stacks do not explain them; a separate topic if it repeats after
  the fix.
- Clients (LxBox, the launcher) need to do nothing: a core fix, the config
  does not change.

## 4. Limits

- The order of the wrappers in `Selector.NewConnection`/`DialContext` is not touched: [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2
  stays as is, the fix makes the order irrelevant.
- We do not introduce a cap/deadline on the `Close` of underlying connections — `Interrupt`
  is still synchronous and waits for every `Close`; a slow `Close` is a separate
  topic, not of this defect.
- Server paths and `urltest`/`chain` are not touched in code, but use the same
  primitive and get the invariant without edits.

## 5. Removal condition

Met by case (a): the patch was removed by sync [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109). Below is the condition as it was set.

The fix lives in the upstream files `common/interrupt/{group,conn}.go`. It is
removed in two cases: (a) upstream itself moves the underlying `Close` out from
under `access` — then our markers go in favor of the upstream form; (b) the
inbound wrapper of [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2 goes away — then there is no second order and the
original primitive is safe again, but only until the next wrapper over a
wrapper. On every merge check that neither `Interrupt` nor any of the three
`Close`s holds `access` for the duration of the underlying `Close` (a
counter-edit of upstream in these functions would bring the deadlock back
silently — the tests of §3 will catch it).
