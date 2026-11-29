# PLAN 167 — счётчики срабатываний правил

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [SPEC](SPEC.md)

## Устройство

Счётчики — массив `[]atomic.Uint64` на роутере, параллельный списку правил: индекс счётчика равен
индексу правила в `route.rules` / `dns.rules`. Массив выделяется один раз в `Initialize` и дальше
не меняется, поэтому читать и писать его можно без блокировок. Объекты правил не трогаются:
`route/rule` апстримный, а DNS-правила пересоздаются на `Start`.

| Где | Что |
|-----|-----|
| `route/rule_hits_lx.go` (`with_lx_command`) | `initRuleHits`, `countRuleHit` (основной матчинг, пропуск трассы SPEC 139), `countPreMatchHit` (вердикт раннего матчинга), `RuleHits` |
| `route/rule_hits_stub_lx.go` | пустые хуки, `RuleHits` = nil |
| `dns/rule_hits_lx.go` (`with_lx_command`) | `initRuleHits` по `rawRules`, `ruleMatched` = `traceDNSRule` + счёт, `RuleHits` |
| `dns/rule_hits_stub_lx.go` | `ruleMatched` только зовёт `traceDNSRule` |
| `daemon/started_service_command_lx.go` | `GetRules` заполняет `Index`/`MatchCount`; счётчики берутся утверждением типа на `RuleHits()` |
| `experimental/libbox/command_client_command_lx.go` | поля `Index int32`, `MatchCount int64` (в gomobile нет беззнаковых) |

## Вставки в апстримные файлы

- `route/router.go`: поле `ruleHits` в конце `Router`; `r.initRuleHits()` после цикла правил в
  `Initialize`.
- `route/route.go`:
  - `matchRule`: `r.countRuleHit(ctx, currentRuleIndex)` сразу после совпадения;
  - `PreMatch`: именованный результат `lxResult`, `defer` со счётом вердикта, индекс
    совпавшего правила `lxRuleIndex` в цикле и сброс в `-1` перед финальным `preMatchFlow`. `defer`
    открытый (open-coded), замыкание не уходит в кучу — проверено `-gcflags=-m`.
- `dns/router.go`: импорт `sync/atomic`, поле `ruleHits`, `r.initRuleHits()` в `Initialize`; две
  строки `traceDNSRule(...) // lx: SPEC 139` заменены на `r.ruleMatched(...)`: legacy-цикл и
  `logRuleMatch`, через который идут проход по правилам и armed-правила гонки.
- `daemon/started_service.proto`: поля `index = 5`, `matchCount = 6` в `message Rule`;
  `started_service.pb.go` перегенерирован `make -f Makefile.lx lx-proto`.

## Почему так

- **Расширение `GetRules`, а не новый вызов.** LxBox уже читает `GetRules`, правило и его счётчик
  приходят одним снимком и не могут разойтись. Новый RPC добавил бы строку в `service` и
  отдельный тип ради тех же данных.
- **Счёт только под `with_lx_command`.** Без тега читать счётчики нечем, поэтому сборка без
  тегов не платит даже атомарный инкремент.
- **Вердикт раннего матчинга через `defer`.** У `PreMatch` десяток точек выхода; считать в каждой —
  десяток вставок. Именованный результат и один `defer` дают четыре строки, и новые точки выхода
  апстрима учитываются сами.
