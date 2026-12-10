# PLAN: 121 — MASQUE_AUTO_MEMORY_TTL

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `protocol/masque/outbound.go` | `autoMemory{network, window, expires}` instead of `*string`; the ladder `autoH2MemoryLadder` (1 s, 10 s, 30 s, 5 min, 10 min), the field `autoH2Ladder`, the rung `autoH2Rung` (atomic); `effectiveNetwork()` drops expired memory on read with an Info line; `rememberNetwork("h2")` takes the current rung and arms the next one, `rememberNetwork("h3")` returns to the first; the Info line on an h2 win names the window |
| `protocol/masque/auto_memory_lx_test.go` | The §3 criteria of the SPEC: the first h2 win — a short window and h3 on the next bring-up; rungs up to the top; a bring-up from memory does not extend the window; an h3 win returns to the first; without wiring — no window; the ladder |
| `SPECS/TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md` | The rule "Memory per process" → a window by the ladder (a reference to 121) |
| `SPECS/FEATURES/009-MASQUE_WARP/FEATURE.md` | The "Limits" item about `auto`; row 121 |
| `docs-lx/lx-config.*` §4, `docs-lx/protocols-transports.*` §3.7 | The phrase "the winning mode is remembered" → a window by the ladder |
| `docs-lx/lx-changelog.md`, `SPECS/README.md` | An item in the section `v1.14.3-lx.14`; row 121 |

## What does not change

- `connect()`: the order of legs, the wall-clock timer, the drain of a late h3, the report of both errors (074), the memory reset on an h2 failure (108).
- Explicit `vhttp: h3` / `h2` — no memory, as before.
- Zero upstream files.

## Verification

- `gofmt`, `go vet`, `go test -ldflags=-checklinkname=0 -tags with_quic,with_gvisor,with_utls ./protocol/masque/...`.
- GL: `vhttp: auto`, `idle_timeout: 3s`, 16 bring-ups in a row against live WARP — after a `PROTOCOL_VIOLATION` the next bring-up goes over h3 again.
