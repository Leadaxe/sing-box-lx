# TASKS 164 — test outbound `impair`

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [IMPAIR](../../FEATURES/020-IMPAIR/FEATURE.md) · [SPEC](SPEC.md) · [PLAN](PLAN.md)

## Stage 1 — code

- [x] `constant/impair_lx.go`, `option/impair_lx.go`: the type and the JSON schema
- [x] package `protocol/impair/`: model, datagram delivery, streams, shared bottleneck, adapter, `RegisterOutbound`
- [x] `include/lx_impair.go` / `include/lx_impair_stub.go` under `with_lx_impair`
- [x] insertion into `include/registry.go` behind `// lx:begin impair`

## Stage 2 — tests

- [x] model units and benchmarks without the tag
- [x] integration tests in an external package under the tag, counters through `export_test.go`
- [x] `go vet` with and without the tag

## Stage 3 — DoD

- [x] `go build ./...` without tags; `type: impair` is rejected with an error about the tag
- [x] `go build -tags with_lx_impair ./...`; `sing-box check` on a config with `impair`
- [x] validation error on a wrong unit
- [x] the upstream file edit in a separate commit behind the marker

## Stage 4 — documentation

- [x] `docs-lx/lx-impair.md` and `lx-impair.ru.md`
- [x] FEATURE 020, a row in `SPECS/FEATURES/README.md`, a row in the Roadmap of `SPECS/README.md`
- [x] a section in `README.md` / `README.ru.md`, a link in `docs-lx/lx-config{,.ru}.md`, an entry in `lx-changelog.md`

## Not done

- [ ] field run of the tagged build on a router
