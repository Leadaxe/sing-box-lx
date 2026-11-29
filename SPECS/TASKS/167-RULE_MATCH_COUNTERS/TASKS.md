# TASKS 167 — счётчики срабатываний правил

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [SPEC](SPEC.md) · [PLAN](PLAN.md)

## Этап 1 — код

- [x] `route/rule_hits_lx.go`, `route/rule_hits_stub_lx.go`
- [x] `dns/rule_hits_lx.go`, `dns/rule_hits_stub_lx.go`
- [x] вставки `// lx: SPEC 167` в `route/router.go`, `route/route.go`, `dns/router.go`
- [x] поля `index`/`matchCount` в `.proto`, регенерация `make -f Makefile.lx lx-proto`, шум gofumpt откачен
- [x] `GetRules` в daemon, поля `Rule` в libbox

## Этап 2 — тесты

- [x] daemon на живом боксе: П1, П3, П4 (legacy), П5, П7 + индексы в `GetRules`
- [x] dns: П4 на проходе по правилам и armed-правилах гонки, П5
- [x] route: 0 аллокаций, бенчмарк; stub-сборка не считает
- [x] мутации: выключенный инкремент и снятая проверка трассы роняют тесты
- [x] `./route/` в шаге lx-ci с `with_lx_command`

## Этап 3 — DoD

- [x] сборка без тегов и с `with_lx_command`
- [x] `go test -race` затронутых пакетов под тегами lx-ci
- [x] правки апстримных файлов отдельным коммитом за маркерами
- [x] CI `lx-ci` зелёный на push (`239b2aeb9`)

## Этап 4 — документация

- [x] FEATURE 006, `SPECS/FEATURES/README.md`, Roadmap `SPECS/README.md`
- [x] `docs-lx/lx-observability{,.ru}.md`, `docs-lx/lx-config{,.ru}.md`
- [ ] экран Rules в LxBox — отдельная задача приложения; релиз ядра и пин — по команде владельца
