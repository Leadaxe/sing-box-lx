# IMPLEMENTATION_REPORT 167 — счётчики срабатываний правил

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [SPEC](SPEC.md) · [PLAN](PLAN.md)

## Файлы

| Род | Файлы |
|-----|-------|
| новые | `route/rule_hits_lx.go`, `route/rule_hits_stub_lx.go`, `dns/rule_hits_lx.go`, `dns/rule_hits_stub_lx.go`, `common/trafficcontrol/rule_traffic_lx.go`, `common/trafficcontrol/rule_traffic_stub_lx.go`, `protocol/tun/queue_router_lx.go`, `protocol/tun/queue_router_stub_lx.go`; тесты `route/rule_hits_lx_test.go`, `route/rule_hits_stub_lx_test.go`, `dns/rule_hits_lx_test.go`, `daemon/started_service_rule_hits_lx_test.go`, `common/trafficcontrol/rule_traffic_lx_test.go`, `protocol/tun/queue_router_lx_test.go` |
| `// lx:` в апстримных | `route/router.go` (+2), `route/route.go` (+10 −2), `dns/router.go` (+5, 2 строки SPEC 139 переписаны), `adapter/inbound.go` (+2), `protocol/tun/inbound.go` (+7 −3), `common/trafficcontrol/manager.go` (+2) |
| протокол | `daemon/started_service.proto` (+10 в `message Rule`), `daemon/started_service.pb.go` (регенерация) |
| lx-файлы | `daemon/started_service_command_lx.go`, `experimental/libbox/command_client_command_lx.go` |
| CI | `.github/workflows/lx-ci.yml`: `./route/` и `./protocol/tun/` в шаге с `with_lx_command` |

## Цена на горячем пути

Бенчмарки с `with_lx_command`. Целевой класс железа — NanoPi (FriendlyWrt, 4×Cortex-A55, тестовые
бинарники кросс-собраны под linux/arm64, три прогона, разброс в пределах 3 %); M1 Pro — для сравнения.

| Бенчмарк | NanoPi, ns/op | M1 Pro, ns/op | allocs/op |
|----------|---------------|---------------|-----------|
| `BenchmarkRuleHit_LX` — одно срабатывание правила или финала, контекст глубиной как у соединения | 140–144 | 12.2 | 0 |
| `BenchmarkRuleHitParallel_LX` — все ядра бьют в один счётчик | 42 | 60.1 | 0 |
| `BenchmarkRuleTrafficAdd_LX` — закрытие соединения: байты в сумму правила (П8) | 162–169 | 16.6 | 0 |
| `BenchmarkQueueRouter_LX` — пометка `PreMatch` очереди `auto_redirect` вместе с вызовом тестового роутера (П3а) | 308 | 53 | 0 |

Из 140 нс срабатывания большая часть — поиск трассы проверки соединения в `context` (П5): на
Cortex-A55 проход по цепочке контекстов упирается в кэш; сам инкремент — единицы наносекунд.
Соединение обычно совпадает с одним–тремя правилами (`sniff`, `route-options`, `route`), то есть
меньше полумикросекунды на соединение; при 1000 новых соединений в секунду — около 0,05 % одного
ядра NanoPi. Сложение байтов платится один раз на закрытие соединения, на пакет ничего не
добавляется: байты считает трекер ядра и без SPEC 167. Пометка очереди платится на первый пакет
потока и только с `auto_redirect` на Linux; цифра включает тестовый роутер. В рабочем пути
обёртка уходит в кучу интерфейсом (`-gcflags=-m`): 16 байт на первый пакет потока в очереди, рядом
с переносом `metadata` в кучу, который `PreMatch` делает и без SPEC 167. Счёт срабатывания платится на совпадение правила при установке соединения или DNS-запроса, не на пакет.
Худший параллельный случай (все ядра в одно правило) — 60 нс: это цена гонки за кэш-линию, на
частотах установки соединений клиента она не видна. `TestRuleHits_NoAllocation_LX` проверяет
0 аллокаций. `PreMatch`: `defer` открытый, `-gcflags=-m` — «func literal does not escape», новых
переездов в кучу нет (`metadata` уезжала в кучу и до правки).

## Проверка

- `go build` без тегов и с `with_lx_command`: `./route/ ./dns/ ./daemon/ ./experimental/libbox/
  ./common/trafficcontrol/ ./protocol/tun/`; `go vet` под `GOOS=linux` для `protocol/tun`.
- `go test -race` под тегами шага SPEC 139 lx-ci: `./route/ ./dns/ ./daemon/ ./experimental/libbox/
  ./common/trafficcontrol/ ./protocol/tun/`; без `with_lx_command` — stub-половины тех же пакетов.
- Тесты пакетов route, trafficcontrol, tun прогнаны и на NanoPi (linux/arm64).
- Мутации: инкремент выключен — падают П1, П3, П4; проверка трассы снята — падает П5; счёт финала
  route или DNS снят — падает П7; флаг очереди игнорируется — падает П3а; сложение байтов при
  закрытии снято — падает П8.

## Стенд: очередь `auto_redirect` на NanoPi

FriendlyWrt, aarch64, nftables + nfqueue; ядро — эта ветка, статическая сборка под linux/arm64 с
`with_lx_command`. TUN с `auto_route`, `auto_redirect`, `stack: system`, захват ограничен
`include_uid` пользователя `nobody`, Tailscale и LAN исключены; трафик — зонд от `nobody`, счётчики —
`GetRules` через сервис `api`. Правила: reject TCP, reject UDP, drop, bypass, hijack-dns, route; финал
`direct`.

| Что | Попыток | Счёт | Ожидание |
|-----|---------|------|----------|
| reject TCP (RST из очереди) | 3 | 3 | 3 |
| reject UDP (очередь → TUN) | 3 | 3 | 3 |
| drop TCP, таймаут 2 с | 2 | 4 | 2 — повтор SYN судится заново (SPEC §6) |
| bypass без outbound (мимо TUN) | 2 | 2 | 2 |
| hijack-dns, `dns_mode` по умолчанию | 2 | 0 | DNS забирает сам inbound (SPEC §6) |
| hijack-dns, `dns_mode: disabled` (очередь → TUN) | 2 | 2 | 2 |
| route TCP, curl | 2 | 2, 142 B ↑ / 772 B ↓ | 2, байты > 0 |
| финал, curl | 1 | 1, 71 B ↑ / 386 B ↓ | 1, байты > 0 |

Удвоения на пути очередь → TUN нет. После стенда таблицы nftables и `ip rule` прежние, интерфейс
TUN снят, каталог стенда удалён.

## Зона конфликтов на мерже

`route/route.go` — сигнатура `PreMatch`, строка после совпадения в двух циклах, счёт финала в двух
путях маршрутизации; `route/router.go` — конец структуры `Router` и цикл в `Initialize`;
`dns/router.go` — конец структуры, `Initialize`, две строки SPEC 139, финал в `matchDNS` и в конце
прохода; `protocol/tun/inbound.go` — `JudgeFlow` вынесен в `judgeFlowLx`, `autoRedirectHandler`;
`common/trafficcontrol/manager.go` — поле и вызов в `leave`. Если апстрим перепишет циклы матчинга,
вставки переносятся по смыслу: «после `Match` == true», «там, где выбирается outbound по
умолчанию», «там, где соединение переносится в закрытые».

## Вне скоупа

Экран Rules в LxBox, релиз ядра и бамп пина — по команде владельца. Сброс по команде не сделан
(SPEC §6). Очередь `auto_redirect` проверена и тестами, и живым стендом на NanoPi (раздел выше).
