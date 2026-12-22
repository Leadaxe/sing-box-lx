# PLAN: 167 — RULE_MATCH_COUNTERS

> 🌐 English version: **[PLAN.md](PLAN.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md) · [SPEC](SPEC.ru.md)

## Устройство

Счётчики — массив `[]atomic.Uint64` на роутере, параллельный списку правил: индекс счётчика равен
индексу правила в `route.rules` / `dns.rules`. Массив выделяется один раз в `Initialize` и дальше
не меняется, поэтому читать и писать его можно без блокировок. Объекты правил не трогаются:
`route/rule` апстримный, а DNS-правила пересоздаются на `Start`.

| Где | Что |
|-----|-----|
| `route/rule_hits_lx.go` (`with_lx_command`) | `initRuleHits`, `countRuleHit` (основной матчинг, пропуск трассы [SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md)), `countPreMatchHit` (вердикт раннего матчинга), `RuleHits` |
| `route/rule_hits_stub_lx.go` | пустые хуки, `RuleHits` = nil |
| `dns/rule_hits_lx.go` (`with_lx_command`) | `initRuleHits` по `rawRules`, `ruleMatched` = `traceDNSRule` + счёт, `RuleHits` |
| `dns/rule_hits_stub_lx.go` | `ruleMatched` только зовёт `traceDNSRule` |
| `daemon/started_service_command_lx.go` | `GetRules` заполняет `Index`/`MatchCount`/`Upload`/`Download` и добавляет запись финала в конец каждого списка; счётчики берутся утверждением типа на `RuleHits()` |
| `experimental/libbox/command_client_command_lx.go` | поля `Index int32`, `MatchCount int64` (в gomobile нет беззнаковых), `Upload`, `Download int64` |
| `common/trafficcontrol/rule_traffic_lx.go` (`with_lx_command`) | суммы байтов закрытых соединений по правилу (`add` в `leave`), снимок `RuleTrafficLx` = закрытые + открытые |
| `common/trafficcontrol/rule_traffic_stub_lx.go` | пустой `add` |
| `protocol/tun/queue_router_lx.go` (`with_lx_command`) | обёртка роутера для очереди `auto_redirect`: ставит `PreMatchQueueLx` и передаёт `PreMatch` дальше |
| `protocol/tun/queue_router_stub_lx.go` | без тега очередь судит через сам роутер |

Финал — ячейка счётчика сразу после правил: `len(route.rules)` и `len(dns.rules)`. Так же
адресуется в `GetRules` (`Index` финала = число правил).

## Вставки в апстримные файлы

- `route/router.go`: поле `ruleHits` в конце `Router`; `r.initRuleHits()` после цикла правил в
  `Initialize`.
- `route/route.go`:
  - `matchRule`: `r.countRuleHit(ctx, currentRuleIndex)` сразу после совпадения;
  - `PreMatch`: именованный результат `lxResult`, `defer` со счётом вердикта, индекс
    совпавшего правила `lxRuleIndex` в цикле и индекс финала `len(r.rules)` перед финальным
    `preMatchFlow`; `defer` передаёт `&metadata`, из которой счёт читает флаг очереди и сеть. `defer`
    открытый (open-coded), замыкание не уходит в кучу — проверено `-gcflags=-m`;
  - `RouteConnection` и `RoutePacketConnection`: счёт финала там, где выбирается outbound по
    умолчанию.
- `dns/router.go`: импорт `sync/atomic`, поле `ruleHits`, `r.initRuleHits()` в `Initialize`; две
  строки `traceDNSRule(...) // lx: SPEC 139` заменены на `r.ruleMatched(...)`: legacy-цикл и
  `logRuleMatch`, через который идут проход по правилам и armed-правила гонки; счёт финала в конце
  `matchDNS` (legacy) и рядом с трассой финала прохода по правилам.
- `adapter/inbound.go`: поле `PreMatchQueueLx` в `InboundContext`.
- `protocol/tun/inbound.go`: тело `JudgeFlow` вынесено в `judgeFlowLx` с роутером параметром;
  `autoRedirectHandler.JudgeFlow` судит через `queueRouterLx(t.router)`.
- `common/trafficcontrol/manager.go`: поле `ruleTrafficLx` в `Manager`, вызов `add` в `leave` под
  `closedConnectionsAccess`, после проверки, что соединение ещё не ушло.
- `daemon/started_service.proto`: поля `index = 5`, `matchCount = 6`, `upload = 7`, `download = 8`
  в `message Rule`;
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
- **Трафик из трекера соединений, а не свои счётчики.** Байты каждого соединения трекер ядра уже
  считает на пакет; свои обёртки удвоили бы эту цену. Суммы по правилу складываются при закрытии под
  тем же замком, под которым трекер переносит соединение в закрытые, поэтому снимок не видит одно
  соединение дважды и не теряет его между «открыто» и «закрыто». Правило берётся по идентичности
  объекта: трекер хранит тот же `adapter.Rule`, что и `Router.Rules()`.
- **Флаг очереди в `InboundContext`, а не правка форка sing-tun.** Очередь `auto_redirect` зовёт
  `JudgeFlow` обработчика sing-box (`autoRedirectHandler`), отдельного от обработчика TUN, поэтому
  метка ставится на нашей стороне: обёртка роутера с переопределённым `PreMatch`. Форк sing-tun
  не трогается. Цена — одна аллокация 16 байт на первый пакет потока в очереди: обёртка уходит
  в `adapter.JudgeFlow` интерфейсом (`-gcflags=-m`). `PreMatch` и без того переносит `metadata` в
  кучу на каждый вызов, поэтому держать обёртку в поле `Inbound` ради одной аллокации не стали.
