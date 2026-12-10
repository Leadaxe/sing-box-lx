# PLAN — 040-SINGTUN_ACCEPTLOOP_SELFHEAL

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Approach

A minimal sing-tun fork: the `submodules/sing-tun` submodule at upstream
`2d9b8aed5fe2` (the revision from the core's go.mod) plus a local-path `replace` — an exact copy
of the wireguard-go scheme. The patch is localised in `stack_system.go` (+ a test file), so
the diff against upstream stays a single file and survives future syncs cheaply.

Patch design:

1. `System` gets:
   - `closing atomic.Bool` — set at the start of `Close()`, before the listeners are closed;
     tells a regular shutdown from a kill;
   - `acceptRecoveries atomic.Uint32` — recovery counter (telemetry);
   - `tcpPort`/`tcpPort6` — atomic read/write (`atomic.Uint32`):
     written from `acceptLoop` (relisten), read concurrently from the
     `tunLoop` path (`dispatchIPv4/6`, NAT rewrite).
2. `acceptLoop(listener, isIPv6)`:
   - `Accept` err while `closing` → quiet return (current behaviour);
   - otherwise: warn log (the full err — the errno names the kill path + port),
     relisten with the same code as in `start()` (3 attempts,
     `retryableListenError`, 1s pause);
   - success → store the new listener/port, warn log
     "recreated (old→new port)", continue the loop;
   - failure → error log, return (the health remainder).

## Decisions

- A health bit/RPC instead of self-healing — rejected: it reports "TCP is dead", but the
  user still needs a VPN restart; self-healing removes the whole class of failure, and the
  warn log gives the same diagnostics (owner's decision, 2026-07-31).
- A detector via a pprof goroutine dump from LxBox — rejected: parsing text
  dumps in production ("this is junk"), and it only catches the failure after the fact.
- Patching a vendor/copy instead of a submodule — rejected: the wireguard-go precedent
  showed that a submodule + replace is cheaper on upstream syncs and more transparent
  for auditing the diff.
- Recreating the listener on the OLD port (bind :port instead of :0) —
  rejected: the port may be taken (including by the very foreign socket that
  inherited the number), and updating `tcpPort` is required anyway
  for correctness — so just use `:0`.

## Touch area

| File | What changes |
|---|---|
| `go.mod` / `go.sum` | `replace github.com/sagernet/sing-tun => ./submodules/sing-tun` |
| `.gitmodules` | new submodule `submodules/sing-tun` |
| `submodules/sing-tun/stack_system.go` | closing flag, atomic ports, acceptLoop self-healing (fork, diff against `2d9b8aed5fe2`) |
| `submodules/sing-tun/stack_system_selfheal_test.go` | new red/green test + a regression test for a regular shutdown |
| `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` | register row (on closing) |
| `docs/lx-changelog.md` | entry for the future tag (on closing; the release is not in this session) |
