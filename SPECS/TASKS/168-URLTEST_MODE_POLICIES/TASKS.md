# TASKS: 168 — URLTEST_MODE_POLICIES

## 0. До кода

- [x] Владелец разобрал предложения П1–П6 ([ALGORITHM.md §10](ALGORITHM.md#10-предложено-при-составлении)): принял в целом 2026-11-30, П1 пересмотрел (повтор соединения, лесенка)
- [x] Владелец принял ALGORITHM.md в целом (2026-11-30)

## 1. Политика без смены поведения

- [x] Интерфейс политики, реализации `fastest`, удержание, `balancer`
- [x] Швы `protocol/group/urltest.go` вызывают политику
- [x] Тесты пакета зелёные без правок ожиданий

## 2. Имена и конфиг

- [x] `fastest`, `balancer`; `least_test`, `round_robin` — синонимы с предупреждением
- [x] `tolerance`: число или `false`; `true` — ошибка; живой старт с `false`
- [x] Удержание под `tolerance: false`; удалён уход по скорости (H4)
- [x] Тесты: синонимы, `tolerance`, `balancer` вне своего режима

## 3. `failover` по порядку

- [x] Правила F1–F11, включая лесенку F6 и повтор F8, тесты с номером правила в имени
- [x] Сценарии 1–14 алгоритма
- [x] `WARN` при старте про узел без UDP — код есть, юнит-теста нет, проверено стендом

## 4. Общий слой

- [x] G1–G3: член-группа и селектор в пакетной пробе
- [x] R1–R5: присоединение и готовый результат
- [x] N2: смена сети у недостижимой группы — код есть, юнит-теста нет
- [x] Сценарии 16–20; сценарий 15 — только сторона родителя

## 5. UDP

- [x] U1–U3 в `fastest` и `failover`
- [x] UDP через узел без UDP: поток через роутер отбивает роутер (`ERROR`, как у апстрима), вызов мимо роутера — группа (`INFO`)
- [x] Сценарии 13, 14, 23

## 6. API

- [x] `URLTestOutbound` не пишет в хранилище (W1), сценарий 22
- [x] `selected_udp`: proto, регенерация, заполнение, libbox — юнит-теста на заполнение нет
- [x] `mode` отдаёт новые имена

## 7. Проверка

- [x] `gofmt` lx-файлов, `go vet` пакета, сборка под `LX_TAGS` и без lx-тегов, `-race` пакетов `protocol/group`, `daemon`, `route`
- [x] Стенд на loopback с собранным ядром ([отчёт](IMPLEMENTATION_REPORT.md))
- [x] Стенд на NanoPi на loopback с собранным ядром ([отчёт](IMPLEMENTATION_REPORT.md))
- [ ] Стенд с живыми узлами и сменой сети с вложенной группой
- [ ] Прогон на устройстве (L×Box, лаунчер)
- [x] IMPLEMENTATION_REPORT.md

## 8. Документация и потребители

- [x] `docs/configuration/outbound/urltest.md`, `docs-lx/lx-urltest{,.ru}.md`, `docs-lx/lx-config{,.ru}.md`, `docs-lx/lxd-grpc-api{,.ru}.md`, README (оба языка)
- [x] Реестр [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md): строка изменений поведения без опции ([SPEC.md §7](SPEC.md#7-совместимость-и-потребители))
- [x] [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md): `selected_udp`
- [x] Статусы задач [019](../019-URLTEST_MODE_STICKY/SPEC.md), [116](../116-URLTEST_FAILOVER_MODE/SPEC.md), [126](../126-URLTEST_FAILOVER_DEGRADATION/SPEC.md), [054](../054-URLTEST_PENALTY_FAILOVER/SPEC.md), [015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) и Roadmap
- [ ] L×Box: генератор конфига, форма `failover`, показ `selected_udp`
- [ ] Лаунчер: то же
- [x] Заметки к релизу: прежний `mode: failover` меняет смысл
