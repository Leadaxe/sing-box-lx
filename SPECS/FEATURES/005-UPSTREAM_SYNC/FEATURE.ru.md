# FEATURE 005 — UPSTREAM_SYNC — синхронизация с апстримом

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Процессная фича (постоянная работа форка) |
| Апстрим | [SagerNet/sing-box](https://github.com/SagerNet/sing-box), ветка `stable` (`testing` — следующая минорная линия, дрейф по ней не меряется) |
| Наша ветка | `lx` |
| Состояние | Живой watchlist; текущая база и синки — в [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) |

## Назначение

Фича держит форк вровень с апстримом: задаёт порядок мержей и хранит список мест, где движение
апстрима может сломать наши правки без конфликта.

Сам мерж ловит только текстовые конфликты. Второй класс проблем опаснее: апстрим меняет логику под
нашим патчем, патч по-прежнему накладывается чисто, тесты зелёные, а поведение уже не то, что
задумывалось. Для этого класса и ведётся watchlist ниже.

## Четыре исхода

Для каждой нашей дельты возможны четыре реакции на изменение апстрима:

| Исход | Что случилось | Что делаем |
|-------|---------------|------------|
| **DROP** | Апстрим починил то же самое | Удаляем наш патч |
| **REWORK** | Сменил логику под патчем: накладывается, но семантика другая | Переписываем под новую базу |
| **HOLD** | Не тронул | Держим как есть |
| **CONSTRAINT** | Его изменение накладывает ограничение на нас | Записываем правило: «не делать X» |

`CONSTRAINT` не виден ни в диффе, ни в тестах. Его нарушает тот, кто не знает предыстории, поэтому
правило и его причина записаны здесь.

## Watchlist

Строка ссылается на задачу, которой принадлежит правка; задача может относиться к другой фиче.

| Наше | Что держим | Триггер (за чем следить) | Исход | Действие |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) | — (патч снят) | GRO-гейты приёма в `sing-wireguard/udp/batch_linux.go` | **CONSTRAINT** | GRO на Android пришёл из апстрима и требует буфера чтения в 64 КиБ: не урезать его. Память от множества WG-узлов уменьшать числом устройств ([ENERGY](../008-ENERGY/FEATURE.ru.md)), а не размером буфера |
| [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) | Только тест | `NewPackageNameRegexItem` / `Match` | **DROP** + тест | Реализация входит в апстрим с 1.14. Тест держим: своего апстрим не поставляет, это единственное покрытие |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.ru.md) | Фикс порядка старта | `startOutbounds`, `DetourDialer.Upstream()` | **HOLD** | Если апстрим унесёт резолв detour под топосорт-барьер → DROP |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) | `UDPFragmentDefault` у endpoint'ов WireGuard и `masque-client` | `common/dialer`, DF-умолчания | **HOLD** | Флаг ставит опцию явно (`IP_PMTUDISC_DONT`) с синка [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109); без этого фикс на Linux и Android не действует. У своих QUIC-протоколов апстрим флаг убрал, для `masque-client` по HTTP/3 его ставит форк. Если апстрим сам пометит туннельные outbound'ы → DROP |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) | — (патч снят) | `common/interrupt/group.go`, `conn.go` | **DROP** | Апстрим вынес `Close` из-под мьютекса (`0ed951aa0`), файлы равны апстримным. Тесты-стражи [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) остаются: если апстрим вернёт закрытие под замок, они упадут на мерже |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md) · [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.ru.md) | — (патчи сняты) | `dns/transport/multiplexer.go`, `protocol/dns/handle.go`; `protocol/{trojan,vless}/outbound.go` | **DROP** | Синк [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): апстрим `3d071e6e4` сериализует запись DNS с обеих сторон, `ef408a1e1` вносит nil-гейт TLS-dialer'а. Тесты-стражи [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md) остаются: если апстрим вернёт запись без замка, они упадут на мерже |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) | — (патч снят) | `protocol/group/selector.go`, `common/interrupt` | **DROP** | Апстрим `03335338a` (v1.14.4) убрал `Selector.NewConnection` и `NewPacketConnection` и крепит соединение через `AttachConnection`. Тест-страж — `interrupt_selector_lx_test.go` |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) · [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | Пул `balancer` в `References()` | `route/reference.go`, `URLTest.References`, `adapter.Referrer` | **CONSTRAINT** | Апстрим считает используемым только то, что названо в `References()` или `Dependencies()`; остальным закрывает простаивающие соединения. Любая наша сущность, которая диалит узлы (пул, цепочка, группа DNS), обязана их там называть |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) | `QuiesceForShutdown`: роутер обходит endpoint'ы из `outbound.Manager` и зовёт этот метод у каждого WG-endpoint'а | `box.Close`, `Endpoint.Close`, `resumeMu`, `adapter.ShutdownQuiescer` | **HOLD** | Если апстрим введёт свой quiesce-этап → REWORK, а не DROP: наш параллельный close останется полезен |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) · [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) | — (правило) | `protocol/wireguard/endpoint.go` `onPauseUpdated` / `updateNetworkPause` | **CONSTRAINT** | Апстрим `6364d9a5f` снял реакцию WG-устройства на `EventDevicePaused` и `EventDeviceWake`: WG живёт через сон устройства, и [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) на это рассчитывает. Правило: не гасить WG-устройство через broadcast `DevicePause()`. Ни один тест не заметил, что пре-пасс [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) по этой причине перестал работать (lx.37 … v1.14.3-lx.22). Сокеты перед остановкой закрывать только явным `QuiesceForShutdown`; `DevicePause()` в `Router.QuiesceForShutdown` лишь останавливает pause-тикеры urltest |
| [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) | idle-suspend | Сигнатуры `Endpoint`, `outbound.Manager` | **HOLD** | Смена этих интерфейсов ломает патч. Тик обходит `Outbounds()`, с `v1.15.0-beta.8` endpoint'ы там же; это покрыто регресс-тестом |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | Режимы, пул и sticky в urltest | `protocol/group/urltest.go`, `metadata.Domain`, `NewURLTestGroup` | **HOLD** | Файл собран из апстримного с однострочными вставками, наша логика — в `urltest_*_lx.go`. На мерже проверять три шва: атомарный выбор, обработку ошибки дозвона, запись истории пачкой (синк [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166)) |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) · [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | — (правило) | `NewURLTestGroup`, регистрация `urltest.HistoryStorage` в `box.go` | **CONSTRAINT** | Без хранилища истории в контексте группа падает с `missing URL test history storage`. `box.go` кладёт его туда независимо от `with_clash_api`. Не убирать эту регистрацию и не полагаться на ClashServer как на источник: в AAR его нет |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) | Два набора build-тегов | `release/DEFAULT_BUILD_TAGS` | **CONSTRAINT** | `with_clash_api` выключается только в AAR; десктоп и CLI обязаны его сохранять для внешних дашбордов |
| [025](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) · [026](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) | Слой AmneziaWG `transport/wireguard/awg_layer.go` | Швы форка `sing-wireguard` (`lx.go`); размеры сообщений и запасы в буферах модуля | **HOLD** | После бампа прогнать тесты `transport/wireguard`: `awg_reference_test.go` сверяет слой с референсом. Новый размер или слово типа сообщения слой отбрасывает без ошибки |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) | Форк-сабмодуль `sing-tun` и `replace` | Апстримные коммиты `Update sing-tun` (бамп в `go.mod`) | **HOLD** | Апстримный бамп бывает старше нашей базы: 2026-08-01 он вёл на ревизию от 27.07, а форк стоял на 29.07. Сверять ревизию бампа с нашей базой; брать, только если апстрим новее, и тогда перебазировать патч сабмодуля. Взятый вслепую, бамп откатит `sing-tun` и снесёт `replace` |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) | — (форк-сабмодуль снят) | Апстримные коммиты с бампом `sing-quic` в `go.mod` | **DROP** | Апстрим `1a2916e` отдаёт принятые датаграммы по порядку во всех трёх клиентах. Линия 1.14 держит форк, пока правка не дойдёт до `stable` |
| [114](../../TASKS/114-WG_PEER_STATUS/SPEC.ru.md) · [115](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md) · [149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md) · [181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) · [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md) | Форк-сабмодули `sing-wireguard` и `sing-tailscale` и `replace` | Апстримные коммиты с бампом любого из них в `go.mod` | **HOLD** | Апстрим двигает их вместе с `sing-tun`: до мержа ядра перенести наши коммиты на все новые пины ([раннбук §1.1](../../../docs-lx/lx-release-runbook.ru.md#11-машинная-проверка-вершина-форка-против-gomod)). Взятый вслепую, бамп не соберётся: ядро зовёт функции форков |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md) | Первый `update()` вне стартового пути `ReferenceManager.Start` | `route/reference.go` (`Start`, `loop`); sing-mux `client.go` (`offer`, `CloseIdleConnections`) — бамп в `go.mod` | **HOLD** | Если апстрим сам унесёт первый `update()` из `Start` → DROP. Если sing-mux перестанет держать `access` поверх `offerNew()` → DROP: патч станет лишним. При конфликте в `Start` оставить `update` однопоточным: `loop` — единственный второй вызывающий |
| [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | — (правило) | `TransportManager.Initialize`, `outbound.Manager.Initialize`, `adapter.Referrer` | **CONSTRAINT** | Сортировка зависимостей и проверка ссылок — в `Initialize` (`9e0a6a393`, `4d6bcb1a5`), `Start` запускает только отсортированное. Стенды и любой код, собирающий менеджеры вручную, зовут `Initialize` после создания всех узлов и проверяют её ошибку. Новый lx-узел, который диалит других, называет их в `References()`, которая возвращает `(outbounds, dnsServers)` |

## Ритуал мержа

1. **Проверить дрейф апстрима** перед любым релизным тегом и смержить до сборки, а не после. Признак
   «дрейфа нет» — `merge-base == tip upstream/stable`.
2. **Если merge-base уехала, сверять по темам коммитов** (`git log --format=%s`), а не по хешам.
   Апстрим переписывает историю force-push'ем: у влитых коммитов появляются другие хеши,
   `git rev-list` считает их новыми, а `<merge>^2` указывает на мёртвую ветку. Новое показывает
   `comm -23 <(темы upstream) <(темы наши)`. Если осталось несколько коммитов, взять их
   `cherry-pick`: второй мерж заново поднимет уже разрешённые конфликты.
3. **Пройти watchlist**: по каждому триггеру проверить, не сменился ли исход.
4. **Собрать, прогнать `gofmt -l` по lx-файлам и `lx-check`**, и только затем ставить тег.
5. **Вернуть сабмодуль `wireguard-go`**, если после `make -f Makefile.lx lx-proto` он `-dirty`: его
   трогает `gofumpt`. Внутри сабмодуля выполнить `git checkout -- .`.
6. **Записать синк в [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md)**: запись сверху в её
   `HISTORY.md` и новое состояние в SPEC.md. Новый номер задачи под синк не заводится.

## Задачи фичи

| Задача | Роль | Статус |
|--------|------|--------|
| [010 — WG_ENDPOINT_GRO_SPLIT_BRAIN](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) | WG-endpoint и GRO на Android: патч снят, осталось ограничение на размер буфера (общая с [HOTFIXES](../004-HOTFIXES/FEATURE.ru.md)) | D |
| [013 — PACKAGE_NAME_REGEX_RULE_ITEM](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) | Бэкпорт апстримной фичи; реализация пришла с базой, остался тест | C |
| [051 — UPSTREAM_MERGES](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) | Все мержи `upstream/stable` в `lx`: текущая база, хвост последнего синка, действующие изменения поведения, зона конфликтов; каждый мерж — запись в HISTORY.md | O |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) | На линии 1.15 MASQUE и WARP работают на апстримном endpoint `masque-client`; свой outbound `masque` удалён, форк добавляет короткую форму `profile: cloudflare` (общая с [MASQUE_WARP](../009-MASQUE_WARP/FEATURE.ru.md)) | I |
| [155 — UPSTREAM_MIGRATION_1_15](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) | Перевод базы на линию 1.15 (`upstream/testing`, сейчас срез 2026-12-24), ветка `lx-1.15`, пре-релизы `v1.15.0-lx.1-rc.N`; gVisor снят апстримом, стек `tun.Go`, группы переписаны | I |

До 2026-12-08 крупный синк был отдельной задачей. Их тексты — записи
[HISTORY.md](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md) в [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md): [051](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-051), [095](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095), [102](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102), [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109), [117](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117), [140](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140), [154](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154), [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166), [169](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169), [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171), [177](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177).
Каталогов под номера 095–171 нет, номер 177 отдан другой задаче.

## Документация

Ритуал мержа и релиза подробно —
[docs-lx/lx-release-runbook.ru.md](../../../docs-lx/lx-release-runbook.ru.md). На линии 1.15 (`lx-1.15` поверх
`upstream/testing`) другие база, сабмодули и теги:
[раздел 6 runbook](../../../docs-lx/lx-release-runbook.ru.md#6-линия-115-чем-отличается-порядок).

## Особенности сопровождения

- **Watchlist — не полная инвентаризация дельты.** Он собран из того, что уже записано в спеках.
  Полная инвентаризация — отдельная работа масштаба аудита ([AUDITS](../010-AUDITS/FEATURE.ru.md)).
- **Тест стережёт семантику лучше ревью.** Где можно, покрывайте строку watchlist дешёвым тестом,
  как в [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md), а не полагайтесь на взгляд при мерже.
- **Переход на новую минорную линию — не рядовой мерж.** Переход 1.13 → 1.14 стоил переграфта
  сабмодуля; такие переходы планируются отдельно.
