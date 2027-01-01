# SPEC: 051 — UPSTREAM_MERGES

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | R (sync) — постоянная задача: все мержи `upstream/stable` в `lx`. Каждый мерж — запись в [HISTORY.md](HISTORY.md) |
| Статус | O (open) — живая; закрывается только вместе с форком |
| База | `upstream/stable` = `e154af25a` (v1.14.13, 2027-01-01), мерж `09123b438`, дрейф 0 на момент мержа |
| Связано | [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md) (watchlist DROP / REWORK / HOLD / CONSTRAINT), [раннбук](../../../docs-lx/lx-release-runbook.ru.md) (ритуал), [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) (реестр хотфиксов), [155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) (переход на линию 1.15 — отдельно) |

С 2026-12-08 синки не получают своих номеров; все они ведутся здесь, под номером первой задачи синка (решение владельца). До этого крупный мерж был отдельной задачей: 051, 095, 102, 109, 117, 140, 154, 166, 169, 171, 177. Их тексты целиком лежат в [HISTORY.md](HISTORY.md): собственный текст 051 (мерж 235 коммитов `upstream/testing`) — запись [051](HISTORY.md#sync-051); каталогов 095–171 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.ru.md) (решение владельца 2026-12-08); номер 177 отдан другой задаче. Каталог переименован из `051-UPSTREAM_MERGE_235` в `051-UPSTREAM_MERGES` (владелец 2026-12-08).

## 1. Как вести

- **Мерж — запись в HISTORY.md, сверху.** Заголовок `## YYYY-MM-DD — v<X.Y.Z> + N`, перед ним якорь `<a id="sync-YYYY-MM-DD"></a>` (дата коммита мержа). Строка в оглавлении HISTORY.md — тоже сверху. Разделы записи — по образцу последних синков: что принёс апстрим (таблица коммитов), сабмодули, конфликты ядра, автослияние, принятые изменения поведения, зависимости, хотфиксы FEATURE 004, проверки, прогон по раннбуку §1.4, что осталось.
- **SPEC.md переписывается под новое состояние** тем же коммитом: база (§2), последний синк и его хвост (§3), действующие изменения поведения (§4), хотфиксы (§5), зона конфликтов (§6). Устаревшее остаётся только в истории.
- **Ограничения, которые переживают синки** (исходы DROP / REWORK / HOLD / CONSTRAINT), ведутся в watchlist [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md); запись синка ссылается на строку watchlist, а не копирует её.
- **Отдельная задача** нужна только переходу на новую минорную линию апстрима (как [155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)) или работе, которую синк вызвал, но которая живёт дольше него (хотфикс, переделка фичи). Изменение старого поведения из-за синка правится в задаче-владельце этого поведения.
- Ссылки снаружи (changelog, заметки к релизам, issue) ведут на запись: `https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-YYYY-MM-DD`.

## 2. Текущая база

| | Значение |
|---|---|
| `upstream/stable` в `lx` | `e154af25a` — v1.14.13, мерж `09123b438` (2027-01-01). Дрейф мерить раннбуком §2 перед каждым тегом |
| `upstream.version` | `1.14.13` |
| Go | `go.version` = `go1.27.5`, самый свежий выпуск (решение владельца 2026-12-12); у апстрима и в ногах macOS 10.13 и Windows 7 — `1.26.12`; `go` в `go.mod` — `1.26.0` |
| `go.mod` | пять `replace` на форк-сабмодули; `x/*`, `grpc`, `genproto`, `go-jose`, `klauspost/compress`, `pion/dtls`, `pion/transport` новее апстрима, помечены `lx:` |
| `CRONET_GO_VERSION`, NDK, JDK, protoc | совпадают с апстримом или помечены `lx:` (NDK r28c) |

Форк-сабмодули (гитлинки на 2027-01-01):

| Сабмодуль | Гитлинк | Что держим поверх апстрима (в том числе) |
|---|---|---|
| `sing-tun` | `643e4a7` — мерж апстримного пина `f1802ed` | [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) самолечение accept-цикла, [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) возврат `rp_filter` |
| `wireguard-go` | `d170f79` — мерж апстримного пина `fe59096` плюс наши коммиты | AWG, [025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md), [026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md), [195](../195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md), [207](../207-AWG_CHECK_AT_BUILD/SPEC.ru.md), [209](../209-AWG_COUNTER_TAG/SPEC.ru.md) |
| `gvisor` | `117243a` | [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) |
| `utls` | `5b1d579` | [086](../086-UTLS_FORK/HISTORY.md#task-086), [087](../086-UTLS_FORK/HISTORY.md#task-087), [118](../086-UTLS_FORK/HISTORY.md#task-118), [122](../086-UTLS_FORK/HISTORY.md#task-122) |
| `sing-quic` | `1419bc1` — мерж апстримного пина `f9ebbd4`; апстрим уже несёт ту же правку, форк добавляет только тесты | [193](../193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) |

## 3. Последний синк и что по нему осталось

v1.14.13 (18 коммитов, мерж `09123b438`, 2027-01-01) — запись [2027-01-01](HISTORY.md#sync-2027-01-01). Проверено прогоном lx-ci, без устройства.

Предыдущий: v1.14.12 (мерж `842e1400d`, 2026-12-28) — запись [2026-12-28](HISTORY.md#sync-2026-12-28).

Осталось:

- после вливания в `lx`: сдвинуть ветки `lx` форков `sing-tun` на `643e4a7`, `sing-quic` на `1419bc1`, `wireguard-go` на `d170f79`;
- dry run релизной матрицы (сменились версии зависимостей) и прогон на устройстве по раннбуку §1.4 — до тега;
- TUN на живой Windows: скачивание на большой скорости, запуск и перезапуск, ping по IPv6;
- решить, снимать ли форк `sing-quic` на этой линии ([193](../193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md)).

## 4. Действующие изменения поведения от апстрима

Эти изменения апстрима мы приняли без своей правки. Подробности и проверки — в записях истории.

- **Порядок запуска:** endpoint'ы стоят в одном списке с outbound'ами; WireGuard, Tailscale и сервер OpenVPN поднимаются на `PostStart`; `detour` у Tailscale входит в порядок запуска; **WireGuard** без сети при старте ждёт её; **`disable_sni`** с пином сертификата или ключа проверяет только пин; **UDP:** пустая датаграмма сохраняется, не поместившаяся в буфер — ошибка (1.14.13; [2027-01-01](HISTORY.md#sync-2027-01-01)).
- **Правила по домену** сравнивают имя без точки на конце; **DNS-правило** с `rule_set_ip_cidr_match_source` и набором из одних адресов загружается; **TUN на Windows** с `auto_route` без `route_address` и `route_exclude_address` ставит ещё маршруты `/1` (1.14.12; [2026-12-28](HISTORY.md#sync-2026-12-28)).
- **urltest:** проверка, которая прошла не по расписанию (ручная или при старте), отодвигает следующую плановую на полный `interval` (1.14.12; [2026-12-28](HISTORY.md#sync-2026-12-28)).
- **WebSocket-транспорт** без заголовка `Host` ставит в него имя сервера TLS; **`process_name` и `process_path`** на Windows и macOS не различают регистр; **API и Clash API** отказывают WebSocket с источника вне `access_control_allow_origin` (по умолчанию разрешены все) (1.14.11; [2026-12-24](HISTORY.md#sync-2026-12-24)).
- **DNS:** FakeIP отвечает на HTTPS и SVCB пустым успехом; подсказки адресов из HTTPS-записей не попадают в обратную карту; имя из ECH ClientHello снова заменяет домен, найденный по карте (1.14.11; [2026-12-24](HISTORY.md#sync-2026-12-24)).
- **TLS-фрагментация** режет и второй ClientHello после HelloRetryRequest (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **Сниффинг UDP/QUIC** ждёт не больше 16 буферов и один общий срок (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **TLS inbound:** `client_certificate_public_key_sha256` без `client_certificate` требует сертификат клиента, оба ключа вместе — ошибка конфига (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **Taildrop:** папка приёма с правами `0700`, симлинк наружу не выводит (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **Локальные rule-set'ы:** за набором, на который не ссылается правило, ядро не следит; замена такого набора в lxd отвечает `pending` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md) §2.3; [177 §5](HISTORY.md#sync-177)).
- **auto-redirect:** DNS на адрес из `route_address` перехватывается; метки по умолчанию `0x2023`/`0x2024`/`0x2025` (1.14.7–1.14.8; [171 §5](HISTORY.md#sync-171), [177 §5](HISTORY.md#sync-177)).
- **Клиент удалённого API** не запрашивает gRPC service config (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **`auto_route` на macOS** не удаляет маршруты других интерфейсов и ставит префикс IPv6 интерфейса; **сборки App Store для iOS/tvOS** отвергают `tun.loopback_address` (1.14.9; [2026-12-11](HISTORY.md#sync-2026-12-11)).
- **Действия правил:** неизвестный ключ в `route-options` (маршрут и DNS) и `reject` — ошибка загрузки; **`tcp_multi_path`** действует и на IPv6; **WireGuard:** ошибка неудачного подъёма после паузы сети на дайл больше не отдаётся (апстрим откатил своё изменение 1.14.9 + 34); **HTTP-прокси:** сторож ошибки чтения клиента из `sing` убран (1.14.10; [2026-12-19](HISTORY.md#sync-2026-12-19)).
- **Tailscale:** UDP из tailnet закрывается по `udp_timeout`, срок ставит сам endpoint; **сниффер uTP** не принимает рукопожатие WireGuard (1.14.9 + 34 и 1.14.10; [2026-12-13](HISTORY.md#sync-2026-12-13)).
- **REALITY:** при провале верификации ошибка сразу, маскировочный запрос к dest — в фоне ([171 §5](HISTORY.md#sync-171)).
- **Пул DNS:** таймер простоя общего соединения — в мультиплексоре, вместе с EDNS0 TCP keepalive ([171 §5](HISTORY.md#sync-171)); с 1.14.11 срока по умолчанию (10 с) нет, действует только названный сервером.
- **TUN:** DNS на порт 53 по произвольному адресу на уровне TUN не перехватывается, его ловят правила `hijack-dns` ([171 §5](HISTORY.md#sync-171)).
- **Дайлер:** при `auto_detect_interface` `route.default_interface` не перекрывает автоопределение ([171 §5](HISTORY.md#sync-171)).
- **uTLS:** при ALPN без `h2` Chrome-отпечаток не шлёт ALPS ([171 §5](HISTORY.md#sync-171)).
- **`ResetNetwork`** не запускается сменой интерфейса по умолчанию при `routing_mark` без `auto_detect_interface`; при `default_interface` — только его изменением ([169 §4](HISTORY.md#sync-169)).
- **urltest:** выбор атомарный, история пишется пачкой в конце прогона и уведомляет раз на пачку; таймаут дозвона историю узла не стирает; после стирания истории апстрим сам переизбирает узел, на мёртвом пути выбор переносит наш [054](../019-URLTEST/HISTORY.md#task-054) ([166 §5](HISTORY.md#sync-166)).
- **Менеджеры:** сортировка зависимостей и проверка ссылок — в `Initialize`; правило для стендов — в watchlist FEATURE 005 ([166 §4](HISTORY.md#sync-166)).
- **Жизненный цикл** компонентов — `Start(stage, scope)` с очисткой через `scope.Add`, без `Close`/`Remove` у менеджеров ([117](HISTORY.md#sync-117)).
- **Роутер сам разворачивает группы** (`OutboundChain`, `AttachConnection`); urltest оставлен на своём `DialContext` ([140 §3](HISTORY.md#sync-140)).

## 5. Хотфиксы FEATURE 004 после последнего синка

Сводка итогов по хотфиксам из записей [166 §7](HISTORY.md#sync-166), [169 §7](HISTORY.md#sync-169), [171 §7](HISTORY.md#sync-171), [177 §7](HISTORY.md#sync-177), [2026-12-13](HISTORY.md#sync-2026-12-13), [2026-12-19](HISTORY.md#sync-2026-12-19), [2026-12-24](HISTORY.md#sync-2026-12-24), [2026-12-28](HISTORY.md#sync-2026-12-28) и [2027-01-01](HISTORY.md#sync-2027-01-01). Источник правды и условия снятия — реестр [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.ru.md).

| Хотфикс | Состояние |
|---|---|
| [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md), [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md), [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.ru.md), части 1–2 [184](../184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md) | сняты 2026-12-14 (`d5b7200f0`): апстрим закрыл их синком 2026-12-13. Часть 3 184 держим |
| [193](../193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) | условие снятия выполнено синком 2026-12-24: пин `sing-quic` несёт ту же правку; форк держим до отдельного решения |
| [185](../185-OPENVPN_INLINE_PEM_CR/SPEC.ru.md) | держим: бамп `sing-openvpn` загрузку материала не трогал |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) | держим: апстрим добавил в accept-цикл только `conn.Close()` для неизвестной сессии |
| [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) | держим: апстрим добавил возврат `rp_filter` и откатил его в той же пачке |
| [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.ru.md) | держим: шов перенесён в `writeClientHello` |
| [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md) | держим: снят синком 166, возвращён синком 171 — апстрим убрал ограничение рукопожатия SOCKS/HTTP ([171 §7](HISTORY.md#sync-171)) |
| [029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.ru.md), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.ru.md), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.ru.md), [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md), [054](../019-URLTEST/HISTORY.md#task-054), [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md), [125](../019-URLTEST/HISTORY.md#task-125), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md), [099](../099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.ru.md), [136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md), [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md), [175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md) | держим, апстрим их зон в последних синках не закрыл |
| [069](../069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md), [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.ru.md) | держим частично: у 069 — `WSAEADDRNOTAVAIL` и проверки на nil (остальное закрыл апстрим синком 2027-01-01), у 147 — перехват `cache.db` |
| [045](../045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.ru.md), [157](../157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md), [130](../130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.ru.md), гонка выбора из [139](../139-CONNECTION_TEST/SPEC.ru.md), FakeIP-половина [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.ru.md) | сняты синком 166 ([166 §7](HISTORY.md#sync-166)) |
| [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) | снят синком 140 |
| [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) | снят синком 109, стражи остаются |

## 6. Зона конфликтов следующего мержа

Файлы, где наша дельта лежит внутри апстримного кода. Аудит автослияния (множество «+/−» строк lx-дельты до и после мержа) — по каждому, который тронет апстрим.

- `go.mod`, `go.sum` — наши `replace` и более новые пины.
- `common/tlsfragment/conn.go` — шов [SPEC 163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.ru.md) в `writeClientHello`.
- `protocol/group/urltest.go`, `protocol/group/selector.go` — режимы [SPEC 168](../019-URLTEST/HISTORY.md#task-168), перенос выбора [SPEC 054](../019-URLTEST/HISTORY.md#task-054), `References()`.
- `adapter/outbound/manager.go`, `box.go` — запуск и закрытие endpoint'ов ([030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md)), порядок запуска ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)).
- `dns/transport/conn_pool.go`, `dns/router.go` — швы [SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md).
- `route/network.go` — гейт [SPEC 047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.ru.md) и порядок сброса: endpoint'ы раньше групп; `route/route.go` — `lx.sniff_guard`; `route/router.go` — наблюдатель rule-set'ов ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md)).
- `protocol/tailscale/taildrop.go` — вставки [SPEC 149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md).
- `common/tls/reality_server.go`, `common/tls` клиенты — REALITY и uTLS-швы.
- `transport/wireguard/endpoint.go` — обработка паузы апстрима (`BindUpdate`, `updateNetworkPause`) и подъём устройства (`endpoint_up_lx.go`) поверх [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md), [030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md) и issue #75.
- `daemon/instance.go` — std-логгер [SPEC 184](../184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md).
- Форк `sing-tun`: `stack_system.go` ([SPEC 040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md)), `redirect_*` ([SPEC 173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md)).
- Остальные зоны и правила их разрешения — [раннбук §3](../../../docs-lx/lx-release-runbook.ru.md).
