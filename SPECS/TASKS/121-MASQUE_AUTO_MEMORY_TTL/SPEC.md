# SPEC: 121 — MASQUE_AUTO_MEMORY_TTL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — `vhttp: auto` after a single fast h3 failure parked the node on h2 until a restart or an h2 failure |
| Status | D (done) — 2026-10-09, released in `v1.14.3-lx.14`: code, units, a run against live WARP from GL ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | none (the lx file `protocol/masque/outbound.go`) |
| Source | An observation on the stand of [120](../120-MTU_ALIGN/HISTORY.md#task-120-implementation-report): ~25 % of h3 tunnel bring-ups to WARP fail at once with `PROTOCOL_VIOLATION (remote)`, a retry passes |
| Related | [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) (mode memory), [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) (memory reset on an h2 failure) |

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). This spec describes the 1.14 line.

The h2 memory in `auto` is a window by a ladder: the first h2 win is remembered for 1 s, that is, the
next bring-up tries h3 again; every following h2 win takes the next rung — 10 s, 30 s, 5 min,
10 min (the top one repeats), an h3 win returns to the first. A fast h3 failure and silence follow one rule.

## 1. The problem

A single fast h3 failure moved a node with `vhttp: auto` to TCP until the process restarted or h2 failed.
The mode memory from [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) was designed for a different failure — an endpoint or a TCP-only hop in front of it
silently loses QUIC: there is no error, there are 3 s of silence, and there is no point paying them on
every bring-up. [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) added the way back only for a failure of h2 itself.

Live WARP has another class: the server accepts QUIC, answers SETTINGS and closes the connection on
CONNECT-IP with `PROTOCOL_VIOLATION` without a reason — in ~70 ms, in series of 2–3 bring-ups,
then works again (GL stand, 2026-10-09: 3 of 12 bring-ups, independent of `InitialPacketSize`).
For `auto` this looked like "h3 failed → h2 won → remember h2", and the node stayed on TCP with h3 alive.

## 2. Behavior

| Event | Memory | Window |
|---|---|---|
| h2 won (h3 was silent for 3 s or failed fast — `PROTOCOL_VIOLATION`, `connection refused`, …) | h2 until the window expires | the current rung: 1 s → 10 s → 30 s → 5 min → 10 min (a rung per h2 win, the top one repeats) |
| A bring-up from remembered h2 | the same record | the window is not extended: counted from the fallback, h3 is tried no more than once per window |
| The window expired | reset on read, Info "remembered h2 expired after …; trying h3 first again" | the next bring-up is h3 → h2; if h2 won again, the next rung |
| h3 won (at once or late, after an h2 failure) | h3 without a window | the ladder returns to the first rung: the next h2 win gets 1 s again |
| Failure of remembered h2 | reset immediately ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)) | the rung is not touched |
| Cancellation by the caller | nothing ([074](../074-MASQUE_VHTTP_AUTO/SPEC.md)) | — |

One random h3 failure costs exactly one tunnel on h2 — the next bring-up
is on h3 again. A channel where h3 is closed permanently converges in 4 bring-ups to an h3 probe once per 10 min (the cost of a probe is
3 s of silence on that bring-up). The rungs are few on purpose: with silent h3, every rung shorter than
the tunnel recreation period costs one 3-second probe (with `idle_timeout: 5m` — 4 probes
in ~20 min; with ×2 starting from 0.1 s it would be 12 per hour). With `idle_timeout` off (the default) a tunnel bring-up is
a rare event, and in both cases the cost is unnoticeable.

## 3. Requirements

1. An h2 win is recorded with a window by the ladder `autoH2MemoryLadder` = 1 s, 10 s, 30 s, 5 min,
   10 min: the first win — the first rung, each following one — the next rung, the top one repeats;
   on expiry the memory is reset on read, and the next bring-up starts with h3.
2. A bring-up from remembered h2 does not extend the window.
3. An h3 win is remembered without a window and returns the ladder to the first rung.
4. A failure of remembered h2 ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)), cancellation by the caller ([074](../074-MASQUE_VHTTP_AUTO/SPEC.md)) and the rest of the `auto` behavior do not
   change. An outbound without ladder wiring (units) remembers h2 without a window, as before this task.

## 4. Limits

- **Retrying h3 on a fast failure** in the same attempt (instead of moving to h2) is not done here:
  a separate decision after investigating the cause.
- **The rung is not persistent** between processes and is reset by `Close()`.
- **The cause of `PROTOCOL_VIOLATION`** is not investigated: the hypotheses are different backends behind the anycast
  `162.159.198.2`, 0-RTT (`quic.DialEarly`), our h3 specifics (`0x276`, an empty `User-Agent`).
  The experiment program is in [IMPLEMENTATION_REPORT 120](../120-MTU_ALIGN/HISTORY.md#task-120-implementation-report).
- The `vhttp: h3` mode (a pin) is not affected: a fast failure there stays a dial error.
