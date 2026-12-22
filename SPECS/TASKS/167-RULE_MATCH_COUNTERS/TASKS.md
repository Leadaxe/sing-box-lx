# TASKS: 167 — RULE_MATCH_COUNTERS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [SPEC](SPEC.md) · [PLAN](PLAN.md)

## Stage 1 — code

- [x] `route/rule_hits_lx.go`, `route/rule_hits_stub_lx.go`
- [x] `dns/rule_hits_lx.go`, `dns/rule_hits_stub_lx.go`
- [x] `// lx: SPEC 167` insertions in `route/router.go`, `route/route.go`, `dns/router.go`
- [x] the `index`/`matchCount` fields in `.proto`, regeneration with `make -f Makefile.lx lx-proto`, gofumpt noise reverted
- [x] `GetRules` in daemon, the `Rule` fields in libbox

## Stage 2 — tests

- [x] daemon on a live box: П1, П3, П4 (legacy), П5, П7 + indexes in `GetRules`
- [x] dns: П4 on the rules pass and the armed rules of the race, П5
- [x] route: 0 allocations, benchmark; the stub build does not count
- [x] mutations: a disabled increment and a removed trace check make the tests fail
- [x] `./route/` in the lx-ci step with `with_lx_command`

## Stage 3 — DoD

- [x] build without tags and with `with_lx_command`
- [x] `go test -race` of the affected packages under the lx-ci tags
- [x] upstream file edits in a separate commit behind markers
- [x] CI `lx-ci` green on push (`239b2aeb9`)

## Stage 4 — documentation

- [x] FEATURE 006, `SPECS/FEATURES/README.md`, Roadmap `SPECS/README.md`
- [x] `docs-lx/lx-observability{,.ru}.md`, `docs-lx/lx-config{,.ru}.md`
- [ ] the Rules screen in LxBox is a separate app task; the core release is `v1.14.4-lx.39`, the pin is in the app

## Stage 5 — final, traffic, queue (owner's decision 2026-11-29)

- [x] the final at the end of each list: counting in route (main matching, П3) and DNS (legacy, rules pass), the `final` record in `GetRules`
- [x] per-rule traffic: sums in the connection tracker, `upload`/`download` in `.proto` and libbox
- [x] the `auto_redirect` queue (П3а): the `PreMatchQueueLx` flag, the router wrapper in `protocol/tun`
- [x] tests: П7 (final of route and DNS, legacy and rules pass), П3а (table and live box), П8 (live and closed connections), the queue wrapper; mutations break each of them
- [x] `./protocol/tun/` in the lx-ci step with `with_lx_command`
- [x] stand of the `auto_redirect` queue on NanoPi: verdicts are counted once; the limits of drop and of the inbound's DNS interception were found (SPEC §6)
- [x] benchmark on NanoPi (Cortex-A55): hit 142 ns, connection close 165 ns, 0 allocations
