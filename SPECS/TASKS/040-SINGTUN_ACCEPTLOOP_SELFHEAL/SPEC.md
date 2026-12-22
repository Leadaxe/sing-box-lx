# SPEC: 040 — SINGTUN_ACCEPTLOOP_SELFHEAL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream (sing-tun) fragility, fixed on our side |
| Status | D (done) — shipped in `v1.14.0-lx.17-rc.4`, device-verified (two live recoveries); the resource-exhaustion branch (item 2a, item 3) shipped in `v1.14.7-lx.44`, verified by the fork's tests |
| Branch | `lx` (no separate branch — owner's decision) |
| Base | `311eb0f9f` (v1.14.0-lx.17-rc.3) |
| History | [HISTORY.md](HISTORY.md) |
| Related | LxBox §047 (the client-side symptom, 2026-05-09; the core was then stock libbox 1.13.11 ⇒ the trigger is in the LxBox wrapper, fixed there as a separate task) |

**Touches:** the HOTFIXES register (a new row). Promises of other features are not affected.

## Contents

- [Why](#why)
- [What to build](#what-to-build)
- [Acceptance criteria](#acceptance-criteria)
- [Out of scope](#out-of-scope)

## Why

After a fast VPN restart all new TCP from the TUN could get an instant `ECONNREFUSED` until the
next restart: the sing-tun accept loop exited silently.

In the sing-tun system stack, all new TCP from the TUN goes through a local
TCP listener (`stack_system.go` `start()`: bind to the TUN address, an ephemeral port,
`s.tcpPort`) and NAT rewriting. The accept loop (`stack_system.go:370-384`):

```go
conn, err := listener.Accept()
if err != nil {
	return          // ← any error: the loop silently dies FOREVER
}
```

If the listener is closed "from under" the stack (LxBox and libbox live in one
Android process — a shared fd space; a foreign close of a reused number hits a Go socket), the loop exits without a single log line, while the stack
keeps living: `tunLoop` NAT-rewrites every new SYN to the cached `s.tcpPort` of the dead listener,
the OS kernel answers RST, and the RST is de-NATed back to the application. The result: all new TCP gets an instant `ECONNREFUSED` (~16 ms) until
the VPN is restarted; UDP/QUIC/DNS stay alive (a listener-free path), QUIC applications
mask the failure, the browser is dead on non-QUIC sites.

Data from the device (OnePlus CPH2411, Android 15, core
v1.14.0-lx.17-rc.3, LxBox 2.18.2-dev.13, 2026-07-31):

- goroutine dump of the broken state: `tunLoop`/`TCPNat`/`UDPNat` alive,
  `acceptLoop` absent; after the healing restart — present;
- port scan on the TUN address: no listener socket (closed);
- `ListenOverflows=0, ListenDrops=0` — SYNs do not reach the socket at all;
- the failure coincides with the window of a fast VPN restart (Stopping→Started 600 ms);
- **repro**: a series of fast `reconnect` calls (interval ~4-5 s): 108 restarts →
  3 failures (iterations 8, 8, 22), then 78 clean in a row — the probability
  clusters on a "dirty" process (fd churn/GC), hence the floating
  nature (§047: "each degradation cycle is shorter").

The verified workflow audit of the Go side (14 agents, 2026-07-31):
there is no code that closes the listener inside sing-tun/sing-box/the LX delta;
the daemon restart path (`StartOrReloadService`/`CloseService`) is strictly
sequential and clean. The trigger is at the Java boundary of the AAR (LxBox), the prime
suspect is the protect path (the bare int fd of every outgoing socket goes
into Kotlin `protect()`). Clarification of the mechanics: a bare foreign `close(fd)` does not wake
a goroutine parked in netpoll `Accept` (it would remain visible in the dump) —
since the loop disappeared, `Accept` returned a real error: `ErrNetClosing`
(closing through a Go object with the same poll.FD) or `EBADF`/`ENOTSOCK`
(close/reuse at the moment of an active `accept4`). So the patch's log
must keep the error text — the errno names the kill path.

The core half of the bug: a single external failure turns into a permanent TCP outage with no
line in the log. We fix it here; the trigger is fixed on the LxBox side.

The second workflow audit (the Kotlin side of LxBox, 14 agents, 2026-07-31): all
16 static scenarios of closing a reused fd were refuted
by reading the code — the trigger cannot be proven statically. The catch plan is dynamic,
on the device: `android_fdsan_set_error_level(FATAL)` (abort with the offender's
stack on a foreign close) + logging fd numbers (pfd in `openTun`,
the listener on bind in Go) on the repro series. This patch's warn log (errno) is the core half
of the same instrumentation. The task is in the LxBox repo.

### Live run of the patch on the device (2026-08-01, core rc.4)

Two self-healing firings, both right after a `reload` (`[vpn] reload → ok=true`
in the app log ~1 s before the warn):

```
00:02:20 WARN inbound/tun[tun-in]: system stack: tcp4 listener (port 42813)
         accept failed: accept tcp4 172.16.0.1:42813: accept4: invalid argument
         — recreating listener
00:02:20 WARN inbound/tun[tun-in]: system stack: tcp4 listener recreated
         (port 42813 → 37443, recoveries: 1)
```

After the recovery the listener listens on the new port, the TCP probe is green,
and the user does not notice the failure. The first firing — 23:51:42 (`42557 → 38293`).

The run gives two conclusions about the trigger:

1. errno = `EINVAL` (`accept4: invalid argument`), not `EBADF`/`ENOTSOCK`.
   This refutes the original version "a foreign close of a reused number":
   with it the descriptor would be closed or occupied by a non-socket. `EINVAL` from `accept4`
   means that the fd is alive and still a socket, but stopped being a listening one —
   a typical source of such a state is `shutdown()` on a listening socket.
   The search in LxBox narrows: look not for a stray `close`, but for `shutdown`/loss of
   the listen state in the reload path (`startOrReloadService`).
2. The trigger is `reload`, confirmed in both cases. Not every reload
   kills the listener: 10 in a row gave one firing (`recoveries: 1`) — an
   additional simultaneous operation is needed, hence the "floating nature" of §047.

## What to build

Fork sing-tun as a submodule (`submodules/sing-tun` at the upstream revision
`2d9b8aed5fe2` + `replace` in go.mod, following the wireguard-go pattern) with a patch
that self-heals `acceptLoop`:

1. **A regular close stays quiet**: `System.Close()` sets a flag before
   closing the listeners; the loop, seeing the flag, exits without noise (the current
   behaviour).
2. **An `Accept` error without the stack being closed** (the flag is not set) splits into two classes.

   **2a. Resource shortage** — `EMFILE`, `ENFILE`, `ENOBUFS`, `ENOMEM`,
   `ECONNABORTED` (on Windows `WSAEMFILE`, `WSAENOBUFS`, `WSAECONNABORTED`).
   The listener is intact: the connection stayed in the kernel queue, and the next `Accept`
   immediately returns the same error. The loop waits and repeats `Accept` on the same
   listener: a 5 ms pause, doubled up to 1 s, reset after the first
   accepted connection. The listener is not recreated, the port does not change,
   the recovery counter does not grow. The log gets one warn line per series of
   failures and one when accepting resumed, with the number of failed attempts.

   **2b. Everything else** — the listener is dead:
   - a warn log with the full error text (the errno tells
     `use of closed network connection` / `EBADF` / `ENOTSOCK` / `EINVAL` apart —
     it names the kill path) and the port of the dead listener;
   - recreating the listener on the same address (`inet4Address:0` /
     `inet6Address:0`), updating `tcpPort`/`tcpPort6`; the replacement is safe
     with respect to concurrent reads of the port in `dispatchIPv4/6` and
     NAT rewriting (`tunLoop` is another goroutine);
   - a warn log about the recovery (old and new port, number of failed
     binds); the loop continues with the new listener;
   - a recovery counter (atomic) — telemetry; if it ticks ⇒ the trigger in
     the wrapper is still alive;
   - if the error is returned on the new listener too, before each next
     recreation — the same 5 ms → 1 s pause; it is reset by the first
     accepted connection. The first recreation goes without a pause.
3. **Recreation failure** (bind failed): one error line
   `relisten failed: … — TCP is down, retrying`, then bind retries with the
   same 5 ms → 1 s pause while the stack is alive. The loop exits only on
   `System.Close()`. While there is no listener, new TCP gets RST; as soon as
   bind succeeds, TCP comes back without a restart.

The failure is still visible from outside only in the log: the core status and API do not
show it (see Out of scope).

Existing NAT sessions aimed at the dead port get finished off with RST —
acceptable (a few); new SYNs go to the new port.

## Acceptance criteria

- [x] red/green: a test in the sing-tun fork — bring up a minimal System stack,
      close the listener "from under" the stack (bypassing `System.Close`), a new
      TCP connection through the stack: on the upstream revision `2d9b8aed5fe2` red
      (refused forever), with the patch — green (recovery, the connection
      goes through);
- [x] regular shutdown: `System.Close()` produces no recovery warn/error logs
      (regression — `TestSystemAcceptLoopQuietOnClose`);
- [x] neighbours untouched: the fork's diff against upstream `2d9b8aed5fe2` —
      only the patch files; the core builds with `replace` without other changes;
- [x] verification grade: **device** — confirmed 2026-08-01 on core rc.4
      (OnePlus CPH2411 / Android 15 / LxBox 2.18.2-dev.13): two live
      firings of self-healing on the real trigger (`reload`), both with
      the listener recovered and a green TCP probe right after —
      `42557 → 38293` and `42813 → 37443` (see the data in Why); plus
      series of fast `reconnect` 120/120 and 30/30 without a single red probe;
- [x] descriptor exhaustion (the lex incident 2026-12-01, [HISTORY.md](HISTORY.md)):
      `TestSystemAcceptLoopTransientErrorKeepsListener` — a series of
      `EMFILE`/`ENFILE`/`ENOBUFS` does not recreate the listener, does not change the port and
      goes with pauses; `TestSystemAcceptLoopSurvivesRealDescriptorExhaustion` —
      the process's fds are used up to the limit, `accept` returns a real `EMFILE`,
      after the fds are freed the same listener on the same port accepts
      connections; `TestSystemAcceptLoopRelistenRetriesUntilDescriptorsFree` —
      the listener died while the process's fds were used up to the limit (a real `EMFILE` on
      `socket()`), after the fds are freed the listener comes back up on its own. All three are red
      on the previous patch code, green on the new one; grade: **unit**, run
      on darwin and on Linux (NanoPi, arm64, kernel 6.1, 2026-12-01: the new code 3×
      green, the previous one — three reds). It was not run in a live core with tun. The pause between repeated
      recreations (item 2b) is not covered by a test. The `TestSystemAcceptLoop*` tests
      run in `lx-ci` on a Linux runner (job `lint`); the fork's other tests are
      manual, `go test -race .` in `submodules/sing-tun`;
- [x] a row in the HOTFIXES register (FEATURE 004) with a removal condition: upstream
      makes acceptLoop resilient (or replaces the system stack mechanics) — the row is in the [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register

## Out of scope

- A fix of the trigger (who closes the reused fd) — the LxBox wrapper,
  a separate task in the LxBox repo (the input is the results of the workflow
  audit of the Kotlin side);
- a health RPC outward via lx-command (deferred; the counter is laid down) —
  after the lex incident the question is open again: the launcher showed
  "started" for 9 hours with dead TCP;
- the cause of the fd spike on lex (who took ~3500 descriptors in 5 minutes after
  the reboot) and the `nofile` limit of 4096 in the lxd init script;
- an upstream PR to sagernet/sing-tun (contributions to upstream are not available to the fork);
- a release tag (owner's decision: the release is not in this session).
