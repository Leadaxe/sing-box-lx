# SPEC: 113 — TAILSCALE_ALWAYS_DERP_REBIND_LEAK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream tailscale defect, surfaces in lxd as a hung Stop/Apply |
| Status | W (wait) — not planned, owner decision 2026-10-06; analysis recorded, no patch |
| Branch | `lx` |
| Base | `be6558602` (v1.14.2-lx.11 + merge upstream/stable) |
| Related | Issue [#34](https://github.com/Leadaxe/sing-box-lx/issues/34); [SPEC 111](../111-TAILSCALE_CONTROL_NOISE_443/SPEC.md), [112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) (sibling tailscale tasks); `lxd/apply.go` (Stop/Apply) |

> **The defect is not on the 1.15 line since 2026-12-24.** Tailscale there is `sing-tailscale` ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)): no magicsock, no `blockForeverConn`, and the library reads no `TS_*` variables, `TS_DEBUG_ALWAYS_USE_DERP` included. There is no "DERP only" switch there either. Below is the 1.14 line.

**Touches:** nothing. A patch would need a fork of `sagernet/tailscale` (a GOMODCACHE module,
not a submodule) or a new option in `protocol/tailscale`. Both paths are written down below and
deferred.

## Contents

- [Why](#why)
- [What](#what)
- [Test](#test)
- [Documents](#documents)

## Why

With `TS_DEBUG_ALWAYS_USE_DERP=true` in the environment, lxd `Stop` and `Apply` hang forever
once the Tailscale endpoint has gone through at least one magicsock `Rebind()`. Until the first
rebind the stop works, so the defect looks intermittent.

The variable is a tailscale debug knob (force all peer traffic over DERP). It is not part of any
sing-box-lx config or spec; it was set by hand on a test stand for DERP-only checks.

### Cause

`sagernet/tailscale v1.102.1-sing-box-1.14-mod.5`, `wgengine/magicsock/magicsock.go:3773`,
function `bindSocket`:

1. The normal UDP branch closes the previous socket before every bind attempt
   (`ruc.closeLocked()` inside the port loop), then installs the new one via `setConnLocked`.
2. The `debugAlwaysDERP()` branch calls `ruc.setConnLocked(newBlockForeverConn(), ...)`
   without `closeLocked()`. The previous pconn stays open and its reference is lost.
3. `blockForeverConn` is a stub whose reads block until its own `Close()`. The wireguard-go
   receive goroutines `RoutineReceiveIncoming` (udp4 and udp6) sit in `ReadFromUDPAddrPort` of
   the previous stub, and nothing will ever close it.
4. On shutdown `connBind.Close()` and `Conn.Close()` close only the current stub.
5. `device.Close()` in the wireguard-go fork waits in `device.net.stopping.Wait()` — forever.
6. Up the stack: tsnet `lb.Shutdown` → `userspaceEngine.Close` → `Endpoint.Close` →
   `box.Close` → `StartedService.CloseService()`.
7. In lxd `controller.Stop()` holds `applyAccess` across `CloseService`; Apply, Start, Rollback
   and the daemon `shutdown()` queue behind it forever. `Apply` hangs on its own too:
   `StartOrReloadService` closes the previous instance first.

The first bind in `NewConn` leaks nothing (there is no previous pconn). Every later `Rebind()`
leaks: a major link change from netmon (interface IP or default interface change, time jump
after sleep), `InjectEvent` from sing-box `Endpoint.InterfaceUpdated`, a netcheck send error.

Upstream `tailscale/tailscale` main carries the same code as of 2026-10-06 (checked against the
raw `wgengine/magicsock/magicsock.go`).

### Reproduction

A test on the public `magicsock` API, without tsnet, login or a second node: `NewConn` →
`Bind().Open()` → goroutines on the receive funcs → `Rebind()` → `bind.Close()` + `Close()`.

| `TS_DEBUG_ALWAYS_USE_DERP` | `Rebind()` | receive goroutines after Close |
|---|---|---|
| unset | no | all three exit |
| unset | yes | all three exit |
| `true` | no | all three exit |
| `true` | yes | only DERP exits; udp4 and udp6 stay blocked |

Test source is in the Test section below; not added to the repository (foreign package, no
patch).

## What

The task is not implemented. Two paths are recorded in case DERP-only mode becomes a regular
need; the choice is the owner's.

**A. Fork `sagernet/tailscale` with a one-line patch.** In the `debugAlwaysDERP()` branch of
`bindSocket` call `ruc.closeLocked()` (ignoring `net.ErrClosed` and `errNilPConn` the same way
the port loop does) before `setConnLocked`. Fixes the variable itself on every platform. Cost: a
fifth fork submodule (`submodules/tailscale`, `replace` in `go.mod` on the utls/gvisor scheme) and
a patch check on every `sagernet/tailscale` bump.

**B. An endpoint option instead of the variable.** An lx field `force_derp` in
`TailscaleEndpointOptions`: when set, `Endpoint.listenPacket` (`protocol/tailscale/endpoint.go:386`,
the `netns.SetListenPacketFunc` hook) returns an error instead of a socket. `bindSocket` binds no
port and takes the tail branch "failed to bind any ports", where the previous socket was already
closed by the loop — no leak. Without UDP there is no STUN and no own endpoints; the node talks
through DERP. No fork, but: the hook is installed only in the branch without a platform interface
(desktop, lxd; not on Android or Apple), a bind error lands in the log on every rebind, health
marks UDP4 unbound, and it is a new feature under CONSTITUTION §3.1.

### Removal condition

Upstream tailscale closes the previous pconn in the `debugAlwaysDERP()` branch of `bindSocket`
(or drops the branch). Check on every `sagernet/tailscale` bump:
`grep -n -A4 "if debugAlwaysDERP()" wgengine/magicsock/magicsock.go`. Until then: do not set the
variable on a stand that relies on lxd Stop/Apply; for a one-off DERP-only check run the core
separately and kill it.

## Test

If the task is taken up, the acceptance test is the one below (path A: in the fork as
`wgengine/magicsock/*_lx_test.go`; path B: in `protocol/tailscale`), all four table cells green,
plus on an lxd stand: a tailscale endpoint, the variable or the option, an interface IP change,
`Stop` returns, `Apply` of a new config succeeds.

Reference (2026-10-06, green on the UDP cells, red on DERP+Rebind):

```go
func run(t *testing.T, alwaysDERP bool, rebind bool) {
	envknob.Setenv("TS_DEBUG_ALWAYS_USE_DERP", strconv.FormatBool(alwaysDERP))
	bus := eventbus.New()
	defer bus.Close()
	nm, _ := netmon.New(bus, logger.Discard, nil)
	defer nm.Close()
	c, _ := magicsock.NewConn(magicsock.Options{
		EventBus: bus, Logf: t.Logf, NetMon: nm, DisablePortMapper: true,
		Metrics: new(usermetric.Registry), HealthTracker: health.NewTracker(bus),
	})
	bind := c.Bind()
	fns, _, _ := bind.Open(0)
	exited := make(chan int, len(fns))
	for i, fn := range fns {
		go func(i int, fn conn.ReceiveFunc) {
			n := bind.BatchSize()
			bufs := make([][]byte, n)
			for j := range bufs {
				bufs[j] = make([]byte, 65535)
			}
			for {
				if _, err := fn(bufs, make([]int, n), make([]conn.Endpoint, n)); err != nil {
					exited <- i
					return
				}
			}
		}(i, fn)
	}
	time.Sleep(100 * time.Millisecond)
	if rebind {
		c.Rebind()
	}
	bind.Close()
	c.Close()
	for range fns {
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			t.Fatal("receive goroutine still blocked 5s after Close — leaked pconn")
		}
	}
}
```

## Documents

- `SPECS/README.md` (Roadmap), `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` (registry): task row.
- Issue #34: problem description, closed with a link to this spec as "not planned".
