# IMPLEMENTATION_REPORT 167 — счётчики срабатываний правил

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [SPEC](SPEC.md) · [PLAN](PLAN.md)

## Файлы

| Род | Файлы |
|-----|-------|
| новые | `route/rule_hits_lx.go`, `route/rule_hits_stub_lx.go`, `dns/rule_hits_lx.go`, `dns/rule_hits_stub_lx.go`; тесты `route/rule_hits_lx_test.go`, `route/rule_hits_stub_lx_test.go`, `dns/rule_hits_lx_test.go`, `daemon/started_service_rule_hits_lx_test.go` |
| `// lx:` в апстримных | `route/router.go` (+2), `route/route.go` (+8 −1), `dns/router.go` (+3, 2 строки SPEC 139 переписаны) |
| протокол | `daemon/started_service.proto` (+4 в `message Rule`), `daemon/started_service.pb.go` (регенерация) |
| lx-файлы | `daemon/started_service_command_lx.go`, `experimental/libbox/command_client_command_lx.go` |
| CI | `.github/workflows/lx-ci.yml`: `./route/` в шаге с `with_lx_command` |

## Цена на горячем пути

`go test -bench RuleHit -benchmem ./route/` с `with_lx_command`, Apple M1 Pro:

| Бенчмарк | ns/op | B/op | allocs/op |
|----------|-------|------|-----------|
| `BenchmarkRuleHit_LX` — одно срабатывание, контекст глубиной как у соединения | 12.2 | 0 | 0 |
| `BenchmarkRuleHitParallel_LX` — 8 ядер бьют в один счётчик | 60.1 | 0 | 0 |

Из 12 нс большая часть — поиск трассы проверки соединения в `context` (П5), сам инкремент — пара
наносекунд. Платится на совпадение правила при установке соединения или DNS-запроса, не на пакет.
Худший параллельный случай (все ядра в одно правило) — 60 нс: это цена гонки за кэш-линию, на
частотах установки соединений клиента она не видна. `TestRuleHits_NoAllocation_LX` проверяет
0 аллокаций. `PreMatch`: `defer` открытый, `-gcflags=-m` — «func literal does not escape», новых
переездов в кучу нет (`metadata` уезжала в кучу и до правки).

## Проверка

- `go build` без тегов и с `with_lx_command`: `./route/ ./dns/ ./daemon/ ./experimental/libbox/`.
- `go test -race` под тегами шага SPEC 139 lx-ci: `./route/ ./dns/ ./daemon/ ./experimental/libbox/`;
  `./route/` под тегами шага wireguard/route (stub-половина).
- Мутации: инкремент выключен — падают П1, П3, П4; проверка трассы снята — падает П5.

## Зона конфликтов на мерже

`route/route.go` — сигнатура `PreMatch` и строка после совпадения в двух циклах; `route/router.go` —
конец структуры `Router` и цикл в `Initialize`; `dns/router.go` — конец структуры, `Initialize`, две
строки SPEC 139. Если апстрим перепишет циклы матчинга, вставки переносятся по смыслу: «после
`Match` == true».

## Вне скоупа

Экран Rules в LxBox, релиз ядра и бамп пина — по команде владельца. Счётчик финала и сброс по
команде не сделаны (SPEC §6).
