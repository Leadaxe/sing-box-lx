# TASKS: 168 — URLTEST_MODE_POLICIES

## 0. До кода

- [ ] Владелец разобрал предложения П1–П6 ([ALGORITHM.md §10](ALGORITHM.md#10-предложено-при-составлении-ждёт-подтверждения))
- [ ] Владелец утвердил ALGORITHM.md

## 1. Политика без смены поведения

- [ ] Интерфейс политики, реализации `fastest`, удержание, `balancer`
- [ ] Швы `protocol/group/urltest.go` вызывают политику
- [ ] Тесты пакета зелёные без правок ожиданий

## 2. Имена и конфиг

- [ ] `fastest`, `balancer`; `least_test`, `round_robin` — синонимы с предупреждением
- [ ] `tolerance`: число или `false`; `true` — ошибка; живой старт с `false`
- [ ] Удержание под `tolerance: false`; удалён уход по скорости (H4)
- [ ] Тесты: синонимы, `tolerance`, `balancer` вне своего режима

## 3. `failover` по порядку

- [ ] Правила F1–F11, тест на каждое
- [ ] Сценарии 1–14 алгоритма
- [ ] `WARN` при старте про узел без UDP

## 4. Общий слой

- [ ] G1–G4: член-группа и селектор в пакетной пробе
- [ ] R1–R5: присоединение и готовый результат
- [ ] N2: смена сети у недостижимой группы (если П2 принято)
- [ ] Сценарии 15–20

## 5. UDP

- [ ] U1–U3 в `fastest` и `failover`
- [ ] `INFO` на UDP-соединение через узел без UDP
- [ ] Сценарии 13, 14, 23

## 6. API

- [ ] `URLTestOutbound` не пишет в хранилище (W1), сценарий 22
- [ ] `selected_udp`: proto, регенерация, заполнение, libbox
- [ ] `mode` отдаёт новые имена

## 7. Проверка

- [ ] `gofmt` lx-файлов, `go vet` пакета, сборка под `LX_TAGS`
- [ ] Стенд на NanoPi: отказ основного, возврат, счётчик проб резерва, смена сети с вложенной группой
- [ ] IMPLEMENTATION_REPORT.md

## 8. Документация и потребители

- [ ] `docs/configuration/outbound/urltest.md`, `docs-lx/lx-urltest{,.ru}.md`, `docs-lx/lx-config{,.ru}.md`, `docs-lx/lxd-grpc-api{,.ru}.md`, README (оба языка)
- [ ] Реестр [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md): четыре строки изменений поведения без опции ([SPEC.md §7](SPEC.md#7-совместимость-и-потребители))
- [ ] [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md): `selected_udp`
- [ ] Статусы задач [019](../019-URLTEST_MODE_STICKY/SPEC.md), [116](../116-URLTEST_FAILOVER_MODE/SPEC.md), [126](../126-URLTEST_FAILOVER_DEGRADATION/SPEC.md), [054](../054-URLTEST_PENALTY_FAILOVER/SPEC.md), [015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) и Roadmap
- [ ] L×Box: генератор конфига, признак балансера по `mode`, форма `failover`
- [ ] Лаунчер: то же
- [ ] Заметки к релизу: прежний `mode: failover` меняет смысл
