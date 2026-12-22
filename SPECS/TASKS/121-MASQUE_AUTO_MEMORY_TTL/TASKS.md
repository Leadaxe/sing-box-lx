# TASKS: 121 — MASQUE_AUTO_MEMORY_TTL

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. SPEC/PLAN/TASKS; row 121 in the Roadmap and FEATURE 009
- [x] 2. `outbound.go`: a window by the ladder 1 s → 10 s → 30 s → 5 min → 10 min, reset on read, return to the first rung on an h3 win
- [x] 3. `auto_memory_lx_test.go`; the existing tests [074](../074-MASQUE_VHTTP_AUTO/SPEC.md)/[108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) are green
- [x] 4. [SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md) (the memory rule), FEATURE 009 (limits), lx-config §4, protocols-transports §3.7, changelog
- [x] 5. GL: 16 bring-ups in `auto` against live WARP — after an h3 failure the next bring-up is h3 again
- [x] 6. IMPLEMENTATION_REPORT.md; status I
