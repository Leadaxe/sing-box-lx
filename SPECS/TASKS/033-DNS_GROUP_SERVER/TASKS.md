# TASKS 033 (v2)

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Config: mode stable|fastest|parallel, error_ttl, win_ttl; interval/down_time removed
- [x] TTL records: lazy slices, success↔errors / error↔wins, Reset amnesty
- [x] Target selection: stable (stickiness→randomness), fastest (wins→elections), parallel, survival
- [x] A single flow: the target's sub-deadline ½ of the remainder, the fan over the clean ones, error guard, wins/latecomers
- [x] Single-flight elections (CAS + gen)
- [x] Decision log (debug/info/warn)
- [x] Units of SPEC §4 (-race)
- [x] Live box tests: v2 configs, negative ones for the v1 fields
- [x] DoD: build ± tags, vet, gofmt, check ×3 modes
- [x] IMPLEMENTATION_REPORT.md, status C, Roadmap
