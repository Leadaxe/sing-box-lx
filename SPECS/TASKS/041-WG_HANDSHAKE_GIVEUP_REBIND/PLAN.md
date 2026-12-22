# PLAN — 041-WG_HANDSHAKE_GIVEUP_REBIND

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Approach

The whole mechanism lives in the `wireguard-go` fork (submodule, local-path replace):
one action `selfHealRebind(trigger, peers...)` and three triggers over the shared
device state `giveUpRebind{enabled,freshPort,last}`. The core configures
it with one line and passes the nudge through libbox.

1. **Shared action.** A separate goroutine (we hold neither the timer callback nor
   the nudge caller): with `freshPort`, zero `device.net.port`, then
   the regular `device.BindUpdate()` — it closes the old bind (the recv workers
   exit) and on an **up** device opens a new one; on a down/closed device
   there is no reopen by design (compatibility with [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) sleep is guaranteed
   for free, from the device state machine). After a successful rebind — an immediate
   `SendHandshakeInitiation(false)` to every peer passed in. Debounce — a CAS on
   `last`, a `RekeyAttemptTime` window (90 s), **shared by all triggers**: an early
   rebind suppresses the regular give-up rebind of the same series.
2. **Give-up trigger (v1).** `device/timers.go`, the branch
   "attempts > MaxTimerHandshakes" in `expiredRetransmitHandshake` →
   `handleHandshakeGiveUp(peer)` → `selfHealRebind("giveup", peer)`.
3. **Early trigger (v2).** The retry branch of the same timer →
   `maybeEarlyGiveUpRebind(peer)`: unanswered initiations ≥ 3
   (`earlyGiveUpMinAttempts`) **and** `sessionProvablyDead(peer)` →
   `selfHealRebind("early", peer)`. The retry loop continues as usual.
4. **Stale predicate.** `sessionProvablyDead`: no current keypair **or**
   `lastHandshakeNano` older than `RejectAfterTime` (180 s — the keys are invalid,
   nothing to lose). A live session with temporary packet loss does not
   pass the predicate — for it the retry branch is byte-for-byte upstream.
5. **Nudge trigger (v2).** The public `Device.RebindIfSessionStale() bool`:
   gates enabled+isUp, a walk over the peers under RLock, for the stale ones —
   `selfHealRebind("nudge", stale...)`. Forwarding in the core:
   `transport/wireguard.Endpoint.RebindIfSessionStale()` (nil-safe on
   teardown) → `protocol/wireguard.Endpoint.RebindStale()` (sleep gates under
   `resumeMu`: `closing`/`!started` cut off an idle-asleep, torn-down,
   stopped and closed endpoint) → `adapter.StaleRebindable` →
   `libbox CommandServer.RebindStaleEndpoints()` (a mirror of `ResetNetwork`,
   a direct gomobile method without `.proto`; the endpoint walk runs in one goroutine per
   call — the gomobile thread is released at once).
6. **Core configuration.** `transport/wireguard/endpoint.go`, after
   `device.NewDevice`: `wgDevice.SetGiveUpRebind(true, e.options.ListenPort == 0)`
   — a fresh port only when the user did not pin `listen_port`.

## Decisions

- **An active watchdog (a liveness ticker)** — rejected by the owner: a background cost
  (timers/goroutines/traffic in a healthy state). Give-up/retry give the signal
  for free and only under traffic demand; the nudge is event-driven and paid for
  by the caller.
- **An app-side ladder (LxBox §088) instead of a core nudge** — rejected
  again: the kernel variant covers non-Android builds, works with a killed
  UI process and needs no gate probes; §088 stays frozen, and the nudge
  implements only its entry event.
- **A hook callback from the core (`onHandshakeGiveUp func()`)** — rejected: the core
  has nothing to decide at the moment of the event, and a callback drags a closure with the lifecycle
  context across the submodule boundary. Flags are simpler and survive a submodule
  bump more cheaply.
- **Rebind in `InterfaceUpdated`/wake unconditionally** — rejected: the network-change
  event does not arrive at all on "woke up on the same Wi-Fi", and an unconditional
  wake rebind would fire even without a failure (a cost on every wake from sleep).
  The nudge heals only on evidence (the stale predicate), give-up — on a
  proven failure; there are no false positives.
- **Changing the port unconditionally (ignoring `listen_port`)** — rejected:
  a pinned port is a deliberate user choice (NAT port forwarding, etc.).
  The limitation is documented.
- **Changing `BindUpdate` to "always port 0"** — rejected: it would break the
  upstream semantics of a stable listen port for the other calls.
- **The early threshold = 3 unanswered initiations** — a compromise: an LTE hole of 1-2
  retries does not disturb the socket (and is cut off by the predicate anyway), while the
  ERR window shrinks to ~15-20 s.
- **The nudge via RPC (`.proto`)** — not needed: a direct gomobile method on
  `CommandServer`, like upstream `ResetNetwork()`; no arguments and no
  return values (see [SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) —
  no string returns).
- **The default `enabled=true` in the device** — it was so in v1; dropped because of
  [#66](https://github.com/Leadaxe/sing-box-lx/issues/66): the built-in Tailscale
  builds its device on the same fork, and a rebind left the tailnet without direct UDP.
  Now the mechanism is off until a consumer calls `SetGiveUpRebind`; only the sing-box
  WG/AWG endpoint does ([SPEC](SPEC.md), "Who it is enabled for").

## Touch area

| File | What changes |
|---|---|
| `submodules/wireguard-go/device/lx_giveup_rebind.go` | **new lx file — the whole mechanism**: `SetGiveUpRebind`, `handleHandshakeGiveUp`, `maybeEarlyGiveUpRebind`, `sessionProvablyDead`, `RebindIfSessionStale`, `selfHealRebind` |
| `submodules/wireguard-go/device/device.go` | the field `giveUpRebind{enabled,freshPort,last}`, off by default (v2 moved the methods into the lx file) |
| `submodules/wireguard-go/device/timers.go` | give-up branch: a call to `handleHandshakeGiveUp` (v1); retry branch: the lx block `maybeEarlyGiveUpRebind` (v2) |
| `submodules/wireguard-go/device/lx_giveup_selfheal_test.go` | v1 red/green harness (`gateBind`) + e2e give-up |
| `submodules/wireguard-go/device/lx_giveup_rebind_test.go` | v1 units: fresh/pinned port, debounce, disabled = upstream parity |
| `submodules/wireguard-go/device/lx_early_rebind_test.go` | v2 red/green e2e of the early trigger (no new API — compiles on the v1 base) |
| `submodules/wireguard-go/device/lx_stale_rebind_test.go` | v2 units: nudge (stale/healthy/expired/down/pinned), shared debounce, attempt threshold, fresh session = upstream, nudge races with Close/suspend |
| `transport/wireguard/endpoint.go` | v1: the `SetGiveUpRebind` line after `NewDevice`; v2: the forwarding method `RebindIfSessionStale` (nil-safe) |
| `adapter/endpoint_rebind_lx.go` | **new**: the `StaleRebindable` interface |
| `protocol/wireguard/endpoint_rebind_lx.go` | **new**: `RebindStale()` with sleep gates |
| `protocol/wireguard/endpoint_rebind_lx_test.go` | **new**: nudge sleep gates on the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) harness |
| `experimental/libbox/command_server_rebind_lx.go` | **new**: `CommandServer.RebindStaleEndpoints()` |

Merge cost: two points in foreign submodule files (the `// lx:` style like the
AWG graft), one line + one method in the already lx-modified
`transport/wireguard/endpoint.go`; the rest are separate lx files (0 lines in
shared files). The removal condition is in the SPEC.
