# PLAN 164 — test outbound `impair`

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [IMPAIR](../../FEATURES/020-IMPAIR/FEATURE.md) · [SPEC](SPEC.md)

## 1. Files

| File | What it contains |
|---|---|
| `constant/impair_lx.go` | `TypeImpair = "impair"` |
| `option/impair_lx.go` | JSON schema: `ImpairOutboundOptions` (embeds `DialerOptions` and `ImpairLinkOptions`), `ImpairLinkOptions`, `ImpairVaryOptions`, `ImpairStallOptions`, `ImpairScheduleEntry`. The types live in `option` so that the stub without the tag registers the type without importing the outbound package |
| `protocol/impair/outbound.go` | adapter: `RegisterOutbound`, `New`, `DialContext`, `ListenPacket`, `Close` |
| `protocol/impair/option.go` | short type aliases from `option`; merging of layers (defaults, profile, top level, `up`/`down`) and of the schedule into `config`; profiles |
| `protocol/impair/units.go` | parsing of rate, duration, percentage, queue size with ranges |
| `protocol/impair/model.go` | line model: queue, transmission time, delay with jitter, loss with bursts, rate jumps, stalls, schedule, counters. Pure logic on injectable clocks |
| `protocol/impair/pump.go` | time-based datagram delivery: heap by deadline, one worker per direction, one reusable timer, batches of 250 µs, buffer pool |
| `protocol/impair/packet.go` | wrappers for `net.PacketConn` and UDP `net.Conn` |
| `protocol/impair/stream.go` | stream wrapper: queue of chunks up to 4 KB, backpressure on `Write`, read stall, stream stalls on loss |
| `protocol/impair/shaper.go` | the instance's shared bottleneck: model, workers, connection registry for `reset`, wait for an outage before dialing |
| `include/lx_impair.go` | `//go:build with_lx_impair`: `registerImpairOutbound` calls `impair.RegisterOutbound` |
| `include/lx_impair_stub.go` | `//go:build !with_lx_impair`: registers the type with the error "rebuild with -tags with_lx_impair" |
| `include/registry.go` | insertion of `registerImpairOutbound(registry)` behind `// lx:begin impair` |

## 2. Tests

- `model_test.go`, `bench_test.go` — internal package, no tag: the model on fake clocks
  (queue, delay, jitter and ordering, loss and bursts, rate jumps, schedule, `first_use`, stalls,
  stream stalls, outage, profiles, validation errors) and benchmarks of the hot path.
- `integration_test.go` — `//go:build with_lx_impair`, external package `impair_test`: brings up full
  sing-box instances through `include.Context` on loopback with real sockets and clocks. The external
  package is needed because `include` under the tag imports `protocol/impair`, and an internal test
  that imports `include` would create an import cycle.
- `export_test.go` — `DownStats` gives the integration test the receive counters.

## 3. Commits

Each commit builds on its own.

1. New files: `constant/impair_lx.go`, `option/impair_lx.go`, package `protocol/impair/`.
2. Tag wiring: `include/lx_impair.go`, `include/lx_impair_stub.go` (new files; the registration
   function is not called yet).
3. Upstream file: insertion into `include/registry.go`.
4. Documentation: `docs-lx/lx-impair{,.ru}.md`, FEATURE 020, task 164, indexes, changelog.
