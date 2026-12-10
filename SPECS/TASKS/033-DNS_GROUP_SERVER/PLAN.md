# PLAN 033 — TTL model, modes (v2)

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Files

| File | Edit |
|------|--------|
| `dns/transport/group/group.go` | Rewrite: `memberRecord{errors,wins,lastRTT}` instead of `memberState`; target selection by mode; a single flow; the target budget (½ of the remainder); survival; the decision log |
| `dns/transport/group/fan.go` (replaces `race.go`) | The fan under the request ctx: the collector, the first success, the error guard, wins, latecomers; a CAS flag for elections |
| `dns/transport/group/group_test.go`, `fan_test.go` (replaces `race_test.go`), `observability_test.go` | A full rework of the units for §4 of the SPEC |
| `option/dns.go` | Inside the existing lx block: `Mode`, `ErrorTTL`, `WinTTL` (the fields `Interval`/`DownTime` are removed) |
| `test/dns_group_lx_test.go`, `test/dns_group_trace_lx_test.go` | Configs for the v2 modes; negative cases `mode: failover` / `down_time` |
| `constant/dns.go`, `include/registry.go` | No changes |

## Decisions

- Lazy TTL trimming on read; a cap on slice length (for example 64) —
  a count above it is indistinguishable.
- The target's sub-deadline: `remaining := time.Until(deadline)`; target =
  `context.WithTimeout(ctx, remaining/2)`; if the ctx has no deadline — a fallback
  `C.DNSTimeout/2`. The fan runs under the parent ctx, without detaching.
- Guard: a failure of a fan member is recorded only while the parent
  ctx is alive (`ctx.Err() == nil` at the moment the outcome is recorded).
- Randomness: `math/rand/v2` (Intn over the candidate slice).
- Stickiness: a `current` field (the tag) under the mutex; a change is an info log.
- Elections: `electionRunning bool` + gen against Reset (the model of the v1 race).
- Trace (the 035 seam): the target + the fan are written as attempts; the survival path
  is marked in the holder.

## Commit order

1. `lx(dns-group): TTL model core — records, mode selection, unified flow (SPEC 033 v2)` — group.go+fan.go+units, option fields.
2. Observability/proto — per PLAN 035.
3. Live tests and docs.

## Pitfalls

- `-race` is mandatory: the fan writes records from goroutines.
- Time tests — short TTLs (tens of ms) and fakes with controllable
  delays; do not rely on wall-clock precision.
- One mutex for the whole group state: do not call participant.Exchange
  under it.
