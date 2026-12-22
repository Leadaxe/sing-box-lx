# FEATURE 005 — UPSTREAM_SYNC — синхронизация с апстримом

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Процессная фича (постоянная работа форка) |
| Апстрим | [SagerNet/sing-box](https://github.com/SagerNet/sing-box), ветка `stable` (`testing` — следующая минорная линия в альфе, дрейф по ней не меряется) |
| Наша ветка | `lx` (релизная; `lx-1.14` — архивный якорь миграции) |
| Состояние | Живой watchlist; синки — одна задача [051](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) |

Форк живёт поверх чужой базы, и база движется. Эта фича — про то, чтобы
движение апстрима не ломало нас тихо.

Наивная модель («мержим, разрешаем конфликты, поехали») ловит только один
класс проблем — текстовые конфликты. Опаснее второй класс: апстрим **сменил
логику под нашим патчем**, патч по-прежнему накладывается чисто, тесты зелёные,
а поведение уже не то, что задумывалось. Такое не находится мержем — только
явным watchlist'ом.

## Четыре исхода

Для каждой нашей дельты возможны четыре реакции на изменение апстрима:

| Исход | Что случилось | Что делаем |
|-------|---------------|------------|
| **DROP** | Апстрим починил то же самое | Удаляем наш патч |
| **REWORK** | Сменил логику под патчем — накладывается, но семантика другая | Переписываем под новую базу |
| **HOLD** | Не тронул | Держим как есть |
| **CONSTRAINT** | Его изменение накладывает ограничение на нас | Не код, а правило: «не делать X» |

`CONSTRAINT` — самый неочевидный и самый опасный: он не виден ни в диффе,
ни в тестах, и нарушается через полгода тем, кто не знает предыстории.

## Watchlist

| Наше | Что держим | Триггер (за чем следить) | Исход | Действие |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) | — (патч снят) | `conn/bind_std.go` receive-гейты; `device/queueconstants_android.go` | **CONSTRAINT** | **Не откатывать `MaxSegmentSize` 65535 → 2200**: GRO на Android теперь родной и требует большого буфера. Память от multi-WG лечить числом устройств ([ENERGY](../008-ENERGY/FEATURE.ru.md)), не размером буфера |
| [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) | Только тест | `NewPackageNameRegexItem` / `Match` | **DROP** + тест | Impl растворился в базе 1.14 (стал нативным upstream). Тест держим намеренно: апстрим своего не поставляет, это единственное покрытие |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.ru.md) | Фикс порядка старта | `startOutbounds`, `DetourDialer.Upstream()` | **HOLD** | Если апстрим унесёт резолв detour под топосорт-барьер → DROP |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) | `UDPFragmentDefault` у endpoint'ов WireGuard и `masque-client` | `common/dialer` DF-умолчания | **HOLD** | Синк 109: флаг стал ставить опцию явно (`IP_PMTUDISC_DONT`), на Linux/Android фикс начал действовать только с него; у своих QUIC-протоколов апстрим флаг убрал, для `masque-client` по HTTP/3 его ставит форк. Если апстрим сам пометит туннельные outbound'ы → DROP |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) | — (патч снят) | `common/interrupt/group.go`, `conn.go` | **DROP** | Апстрим вынес `Close` из-под мьютекса (`0ed951aa0`), файлы равны апстримным. Стражи 084 остаются: вернёт апстрим закрытие под замок — упадут на мерже |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md) · [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.ru.md) | — (патчи сняты) | `dns/transport/multiplexer.go`, `protocol/dns/handle.go`; `protocol/{trojan,vless}/outbound.go` | **DROP** | Синк [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): апстрим `3d071e6e4` сериализует запись DNS с обеих сторон, `ef408a1e1` вносит nil-гейт TLS-dialer. Стражи 157 остаются: вернёт апстрим запись без замка — упадут на мерже |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) | — (патч снят) | `protocol/group/selector.go`, `common/interrupt` | **DROP** | Апстрим `03335338a` (v1.14.4) убрал `Selector.NewConnection`/`NewPacketConnection` и крепит соединение через `AttachConnection`; вставка ушла с синком, `SingPacketConn` удалён 2026-11-12. Страж — `interrupt_selector_lx_test.go` |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) · [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | Пул `balancer` в `References()` | `route/reference.go`, `URLTest.References`, `adapter.Referrer` | **CONSTRAINT** | Апстрим считает используемым только то, что названо в `References()`/`Dependencies()`; остальным закрывает простаивающие соединения. Любая наша сущность, которая диалит узлы не из этого списка (пул, цепочка, группа DNS), обязана их называть |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) | `QuiesceForShutdown` (роутер → обход `EndpointManager` → `QuiesceForShutdown` WG-endpoint'а) | `box.Close`, `Endpoint.Close`, `resumeMu`, `adapter.ShutdownQuiescer` | **HOLD** | Апстрим введёт свой quiesce-этап → REWORK (не DROP: наш параллельный close останется полезен) |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) · [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) | — (правило) | `transport/wireguard/endpoint.go` `onPauseUpdated` / `applyPauseEvent` | **CONSTRAINT** | Апстрим `6364d9a5f` («Fix WireGuard endpoint stopping on device sleep», у нас с v1.14.0-lx.37) **снял реакцию WG-устройства на `EventDevicePaused`/`EventDeviceWake`**: WG живёт через сон устройства, и SPEC 020 на это рассчитывает. Правило: **ничего не вешать на broadcast `DevicePause()`** как на способ погасить WG-устройство — пре-пасс SPEC 030 полтора месяца был мёртв именно так (lx.37 … v1.14.3-lx.22), не замеченный ни одним тестом. Закрытие сокетов перед остановкой — только явным `QuiesceForShutdown`; `DevicePause()` в `Router.QuiesceForShutdown` остаётся лишь ради остановки pause-тикеров (urltest) |
| [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) | idle-suspend | Сигнатуры `Endpoint`, `outbound.Manager`, `EndpointManager` | **HOLD** | Смена интерфейсов = ребейз-риск; тик обходит `Endpoints()`, регресс-тест стережёт щель |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | Пул и sticky в urltest | `protocol/group/urltest.go`, `metadata.Domain`, `NewURLTestGroup` | **HOLD** | Мерж 2026-07-30 апстрим urltest трогал (`history` → `*urltest.HistoryStorage`, `InterfaceUpdated`), но НЕ дошёл до выбора узла — наш пул/sticky накладываются как есть. Полноценный REWORK всё ещё впереди |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) · [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | — (правило) | `NewURLTestGroup`, `box.go` регистрация `urltest.HistoryStorage` | **CONSTRAINT** | Апстрим сделал history-хранилище **обязательным**: нет в ctx → группа падает с `missing URL test history storage` (раньше молча создавалась). Нас это не ломает — `box.go` безусловно кладёт хранилище в ctx, если его там нет, независимо от `with_clash_api`; **проверено вживую**: конфиг с `round_robin`-группой проходит `check` на AAR-наборе тегов без `with_clash_api`. Правило на будущее: **не убирать эту регистрацию из `box.go`** и не полагаться на ClashServer как её источник — в AAR его нет |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) | Два набора build-тегов | `release/DEFAULT_BUILD_TAGS` | **CONSTRAINT** | `with_clash_api` выключается **только в AAR**; desktop/CLI обязан его сохранять (внешние дашборды) |
| [025](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) · [026](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) | Фиксы в submodule | Тег `wireguard-go` | **HOLD** | Снятие происходит бампом submodule, не мержем ядра — проверять отдельно |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) | Форк-сабмодуль `sing-tun` + `replace` | Апстримные коммиты `Update sing-tun` (бамп `go.mod`) | **HOLD** | ⚠️ **Апстримный бамп брать нельзя вслепую — он может быть СТАРШЕ нашей базы.** Синк 2026-08-01: `Update sing-tun` (`c8f7676`) вёл на ревизию 27.07, наш форк основан на 29.07 (`2d9b8aed5fe2`) — взятие откатило бы sing-tun назад и снесло `replace`. Правило: сверять дату/ревизию бампа с нашей базой; брать только если апстрим **новее**, и тогда перебазировать патч сабмодуля |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) | Форк-сабмодуль `sing-quic` + `replace`: пин линии плюс два коммита (порядок датаграмм в клиентах `hysteria2`, `tuic` и `hysteria`) | Апстримные коммиты с бампом `sing-quic` в `go.mod`; SagerNet/sing-quic#28 | **HOLD** | Бамп — это merge или re-graft двух коммитов на новый пин, до мержа ядра. Начнёт апстрим отдавать принятые датаграммы по порядку во всех трёх клиентах → DROP: снять сабмодуль и `replace` |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md) | Первый `update()` вне стартового пути `ReferenceManager.Start` | `route/reference.go` (`Start`, `loop`); sing-mux `client.go` (`offer`, `CloseIdleConnections`) — бамп `go.mod` | **HOLD** | Апстрим унесёт первый `update()` из `Start` сам → DROP. sing-mux перестанет держать `access` поверх `offerNew()` → DROP (патч станет безвредным, но лишним). Конфликт в `Start` на мерже = `update` остаётся однопоточным, `loop` — единственный второй вызывающий |
| [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | — (правило) | `TransportManager.Initialize`, `outbound.Manager.Initialize`, `adapter.Referrer` | **CONSTRAINT** | С `9e0a6a393`/`4d6bcb1a5` сортировка зависимостей и проверка ссылок — в `Initialize`, `Start` запускает только отсортированное. Правило: стенды и любой код, собирающий менеджеры вручную, зовут `Initialize` после создания всех узлов и проверяют её ошибку (Go молча позволяет её выбросить). Новый lx-узел, который диалит других, называет их в `References()` новой сигнатуры `(outbounds, dnsServers)` |

## Ритуал мержа

1. **Проверить дрейф** апстрима перед любым релизным тегом — и обычно
   смержить до сборки, а не после.
2. ⚠️ **Апстрим переписывает историю force-push'ем** (летом 2026 так
   переписывался `testing`, тогда наша база). Счётчик
   `git rev-list` врёт — но и `<merge>^2` тоже: после переписывания истории второй
   родитель указывает на мёртвую ветку. Единственный надёжный признак «дрейфа нет» —
   `merge-base == tip upstream/stable`. Если merge-base уехала, сверяй **по темам
   коммитов** (`git log --format=%s`), а не по хешам: после force-push у уже влитых
   коммитов другие хеши, и git показывает их как новые. Сработавший приём:
   `comm -23 <(темы upstream) <(темы наши)` — что осталось, то и есть реально
   новое. Так на мерже 2026-07-30 из «210 коммитов впереди» реально новыми
   оказались 5; их взяли `cherry-pick`, а не вторым мержем (второй мерж заново
   поднял бы 49 уже разрешённых конфликтов).
3. Пройти watchlist: по каждому триггеру проверить, не сменился ли исход.
4. Собрать, `gofmt -l` по lx-файлам, `lx-check` — и только затем тег.
5. Submodule `wireguard-go`: после `make lx-proto` он может остаться `-dirty`
   из-за `gofumpt` — вернуть `git checkout -- .` внутри submodule.
6. **Записать синк в [051](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md)**: запись в
   `HISTORY.md` сверху (якорь `sync-YYYY-MM-DD`, разделы как у прошлых записей)
   и SPEC.md под новое состояние — база, хвост синка, изменения поведения,
   хотфиксы, зона конфликтов. Новый номер задачи под синк не заводится.

Подробный runbook — [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.ru.md). На линии
1.15 (`lx-1.15` поверх `upstream/testing`) другие база, сабмодули и теги:
[раздел 6 runbook](../../../docs-lx/lx-release-runbook.ru.md#6-линия-115-чем-отличается-порядок).

## Задачи фичи

| Задача | Роль | Статус |
|--------|------|--------|
| [051 — UPSTREAM_MERGES](../../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) | Все мержи `upstream/stable` в `lx`: в SPEC.md — текущая база, хвост последнего синка, действующие изменения поведения, хотфиксы, зона конфликтов; каждый мерж — запись в HISTORY.md | O |
| [013 — PACKAGE_NAME_REGEX_RULE_ITEM](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) | Точечный бэкпорт апстрим-фичи; impl растворился, остался тест | C |
| [155 — UPSTREAM_MIGRATION_1_15](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) | Перевод базы на линию 1.15 (`upstream/testing`, сейчас v1.15.0-beta.4): ветка `lx-1.15`, пре-релизы `v1.15.0-lx.1-rc.N`; gVisor снят апстримом, стек `tun.Go`, группы переписаны | I |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) | На линии 1.15 MASQUE и WARP работают на апстримном endpoint `masque-client`; свой outbound `masque` удалён, форк добавляет короткую форму `profile: cloudflare` (фича [MASQUE_WARP](../009-MASQUE_WARP/FEATURE.ru.md)) | I |

До 2026-12-08 каждый крупный синк был своей задачей. Их тексты — записи
HISTORY.md задачи 051. Каталогов 095–171 нет, номера заняты строками
Roadmap; номер 177 отдан другой задаче:

| Запись | Что принёс синк |
|--------|-----------------|
| [051 — UPSTREAM_MERGE_235](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-051) | Накопленный дрейф 235 коммитов: влит (`f56680e0d`, 65 конфликтных файлов), форк-сабмодули перепривиты на полную апстрим-ленту (`a4da5d10f`, rc.6) |
| [095 — UPSTREAM_SYNC_1_14_1_PLUS_34](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095) | v1.14.1 + 34 коммита `upstream/stable`; re-graft `wireguard-go` на v0.0.7 (`lx-awg2-v007`) и merge пина `sing-tun` 3e03774a; апстрим закрыл SPEC 082 в двух файлах и гонку из 047; выпущено в v1.14.1-lx.10 |
| [102 — UPSTREAM_SYNC_1_14_2](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102) | v1.14.2 (7 коммитов): `sing-tun` форк слит с пином ddaa4ca25e3b первым, `service/resolved` — форма апстрима (дельты форка нет), швы `route/network.go` целы; `upstream.version` 1.14.2 |
| [109 — UPSTREAM_SYNC_1_14_2_PLUS_15](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | v1.14.2 + 15 коммитов без тега: учёт ссылок и закрытие простаивающих соединений, power-отчёты, `Fix UDP fragmentation`, пауза в libbox; сабмодули без изменений; хотфикс 084 снят, пул `round_robin` добавлен в `References()` |
| [117 — UPSTREAM_SYNC_SCOPED_LIFECYCLE](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117) | v1.14.2 + 23 без тега: жизненный цикл компонентов на `adapter.Scope` (`Start(stage, scope)`, очистка через `scope.Add`, без `Close`/`Remove` у менеджеров); параллельное закрытие endpoint'ов (030) перенесено на per-endpoint scope; chain и masque переведены на `Lifecycle`, иначе молча не стартовали бы и не закрывались |
| [140 — UPSTREAM_SYNC_1_14_4](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140) | v1.14.4 (66 коммитов): роутер сам разворачивает группы (`OutboundChain`, `Selected`, `AttachConnection`, без `Now()`) — urltest оставлен на своём `DialContext` обрезкой цепочки (`resolveOutboundLx`), регистрация SPEC 064 снята в пользу апстримной; форки `wireguard-go` (сон в возрасте ключей) и `sing-tun` (апстрим закрыл Windows 7, SPEC 130 упрощён); Go 1.26.10 |
| [154 — UPSTREAM_SYNC_1_14_4_PLUS_9](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154) | v1.14.4 + 9 коммитов без тега: DNS-транспорт не держит пакетный цикл TUN при установке соединения, упаковка запроса копирует сообщение; gVisor-стеки OpenVPN/OpenConnect закрывают UDP при смене адресов (единственный конфликт — наш таймаут SPEC 052 наложен поверх); форк `sing-tun` на `620991c`; cronet/naiveproxy бамп |
| [166 — UPSTREAM_SYNC_1_14_4_PLUS_146](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | v1.14.4 + 146: urltest апстрима атомарный, история пишется пачкой, ошибка дозвона стирает лист и переселектит (наши хуки перенесены, замок SPEC 139 снят); сортировка и проверка ссылок — в `Initialize`; апстрим закрыл 157, 045, рукопожатие socks и FakeIP-половину 147; форки `wireguard-go` и `sing-tun` слиты первыми |
| [169 — UPSTREAM_SYNC_1_14_6_PLUS_6](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169) | v1.14.6 + 6 (18 коммитов): исправления потокового DNS, сброса сети, auto-redirect, naive; конфликты только в `go.mod`/`go.sum`, швы SPEC 168/139/047 слились без правок; форк `sing-tun` на `7247a83`; Go 1.26.11, `upstream.version` 1.14.6 |
| [177 — UPSTREAM_SYNC_1_14_8_PLUS_5](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177) | v1.14.8 + 5 (17 коммитов): Taildrop принимает файлы через корень каталога, TLS-фрагментация режет второй ClientHello после HelloRetryRequest (шов SPEC 163 перенесён), сниффинг UDP/QUIC ограничен, обход клиентской аутентификации TLS inbound закрыт, распаковка ZIP внешнего UI; форк `sing-tun` на `35c4fa5` (конфликт в `stack_system.go`, SPEC 040 на месте) |
| [171 — UPSTREAM_SYNC_1_14_7](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) | v1.14.7 (18 коммитов): асинхронный fallback REALITY, EDNS0 keepalive в DNS, снят перехват DNS по порту в TUN, метки auto-redirect `0x2023…`; апстрим убрал таймауты рукопожатия SOCKS/HTTP — SPEC 161 возвращён; форк `sing-tun` на `dcdf1d3` |

Записи watchlist ссылаются на задачи других фич — это нормально: у задачи
может быть две роли (что чинили и за чем следить).

## Особенности сопровождения

- **Наполнение реестра — от известного.** Watchlist собран из того, что уже
  зафиксировано в спеках. Полная инвентаризация дельты (314 файлов против
  `upstream/testing` на момент сбора) не проводилась — это отдельная работа масштаба
  аудита ([AUDITS](../010-AUDITS/FEATURE.ru.md)).
- **Инвариант сильнее ревью.** Где можно, страж семантики — дешёвый тест
  (как в 013), а не «посмотреть глазами при мерже».
- **Полная миграция версии — не рядовой мерж.** Переход 1.13 → 1.14 стоил
  переграфта submodule; такие переходы планируются отдельно.
