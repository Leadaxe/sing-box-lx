# HISTORY — SPEC 051 UPSTREAM_MERGES

Журнал мержей апстрима в `lx`, новые сверху. Текущее состояние — [SPEC.md](SPEC.md).

До 2026-12-08 крупный синк был отдельной задачей со своим номером. Её текст перенесён сюда записью с якорем `sync-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «171 §10» находят место внутри записи. Шапки записей (тип, статус, база) — как были в задаче на момент закрытия. Каталогов `SPECS/TASKS/NNN-…` этих задач больше нет (владелец 2026-12-08): номера 095–171 заняты строками Roadmap, номер 177 отдан другой задаче; 051 — каталог единой спеки.

## Оглавление

Все мержи апстрима в `lx` с 2026-07-30 по `git log --merges`. Точка апстрима — второй родитель мержа, по `git describe`. Мержи без записи делались по раннбуку без отдельной задачи; что они принесли — в changelog того релиза.

| Дата | Мерж | Апстрим | Запись |
|---|---|---|---|
| 2026-12-19 | `f5bd99fde` | `stable` `b66874723` = v1.14.10 | [2026-12-19](#sync-2026-12-19) |
| 2026-12-13 | `3adaf962a` | `stable` `8e0803b53` = v1.14.9 + 34 | [2026-12-13](#sync-2026-12-13) |
| 2026-12-12 | `bc74b2031` | `stable` `36e3f16fb` = v1.14.9 + 4 | [2026-12-12](#sync-2026-12-12) |
| 2026-12-11 | `4ff7b16ad` | `stable` `45705f2fd` = v1.14.9 | [2026-12-11](#sync-2026-12-11) |
| 2026-12-07 | `474f5c2f3` | `stable` `8c1ccdcbf` = v1.14.8 + 5 | [177](#sync-177) |
| 2026-12-01 | `7be691602` | `stable` `36c518d82` = v1.14.7 | [171](#sync-171) |
| 2026-11-30 | `169c60e4a` | `stable` `7359b0432` = v1.14.6 + 6 | [169](#sync-169) |
| 2026-11-26 | `20f43baec` | `stable` `a459df92d` = v1.14.4 + 150 | дополнение к [166](#sync-166) (changelog `v1.14.4-lx.37`) |
| 2026-11-26 | `eee84c384`, в `lx` — `1831b0e29` | `stable` `060f54a9a` = v1.14.4 + 146 | [166](#sync-166) |
| 2026-11-23 | `567655d3f` | `stable` `f0fbf236f` = v1.14.4 + 82 | — |
| 2026-11-14 | `1d596afa1` | `stable` `56bf27b23` = v1.14.4 + 71 | — |
| 2026-11-12 | `7536c99e8` | `stable` `b33a1a5c6` = v1.14.4 + 49 | — |
| 2026-11-05 | `eb1c58d1d` | `stable` `8eb4395a3` = v1.14.4 + 9 | [154](#sync-154) |
| 2026-10-28 | `3ff086951` | `stable` `c005f3530` = v1.14.4 | [140](#sync-140) |
| 2026-10-12 | `a944ddc1f` | `stable` `d630fa94c` = v1.14.3 + 1 | — |
| 2026-10-09 | `88c9b42e1` | `stable` `7054cac51` = v1.14.3 | — |
| 2026-10-07 | `299223f81` | `stable` `3e21554de` = v1.14.2 + 27 | [117](#sync-117) (мерж трёх коммитов после rc.2) |
| 2026-10-07 | `eb4c507c2` | `stable` `b93f56a7a` = v1.14.2 + 24 | [117](#sync-117) |
| 2026-10-01 | `be6558602` | `stable` `777dec2bb` = v1.14.2 + 20 | — |
| 2026-09-29 | `886bc48ec` | `stable` `3ff24dbe5` = v1.14.2 + 20 | — |
| 2026-09-29 | `b785b0957` | `stable` `f43d07faf` = v1.14.2 + 16 | — |
| 2026-09-28 | `741d5ffa1` | `stable` `a781ae655` = v1.14.2 + 15 | [109](#sync-109) |
| 2026-09-24 | `bfb3a73c9` | `stable` `af6e64c3b` = v1.14.2 | [102](#sync-102) |
| 2026-09-24 | `1bcec4bc5` | `stable` `fe401b3f2` = v1.14.1 + 34 | [095](#sync-095) |
| 2026-09-15 | `78237b737` | `stable` `9dddbefb2` = v1.14.1 + 2 | — |
| 2026-09-13 | `de3ac74ff` | `stable` `b7eb49bb8` = v1.14.0 + 33 | — |
| 2026-09-05 | `03e309113` | `stable` `a25ad8ce5` = v1.14.0 + 16 | — |
| 2026-08-22 | `bed9ae49e` | `stable` `b5ebaa1fc` = v1.13.19 | — |
| 2026-08-11 | `4b9124e12` | `stable` `b0491faee` = v1.13.18 + 6 | — |
| 2026-08-07 | `422fa1a18` | `testing` `d27168e5b` = v1.14.0-beta.9 + 1 | — |
| 2026-08-06 | `b725b8989` | `testing` `0c23cdb29` = v1.14.0-beta.8 | [051](#sync-051) (полное закрытие дрейфа) |
| 2026-08-05 | `f56680e0d` | `testing` `d1e283be4` = v1.14.0-beta.7 + 3 | [051](#sync-051) |
| 2026-07-30 | `c52648dee` | `testing` `b7bf9cf2b` | — (мерж 235 коммитов; разбор force-push — в ритуале [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)) |

Последний мерж `upstream/testing` в `lx` — `422fa1a18` (2026-08-07, апстрим вёл 1.14 в `testing`); дальше только `upstream/stable`.

---

<a id="sync-2026-12-19"></a>

## 2026-12-19 — v1.14.10

Мерж `f5bd99fde`, 2026-12-19, в ветке `lx-sync-20261219`. Решение владельца 2026-12-19: «устрани дрейф в обоих» (линии 1.14 и 1.15).

| Поле | Значение |
|------|----------|
| База | до: `8e0803b53` (v1.14.9 + 34); после: `upstream/stable` = `b66874723` = тег `v1.14.10`, дрейф 0. `upstream.version` → `1.14.10` |

**Что принёс апстрим** (19 коммитов):

| Коммит | Суть | Наш слой |
|---|---|---|
| `1d29ca925` | WireGuard: `resumeErr` убран — неудачный подъём после паузы сети больше не отдаётся на дайл и не повторяется на `BindUpdate` | конфликт в `transport/wireguard/endpoint.go` |
| `810351fd0` | Tailscale: срок простоя UDP из tailnet ставит сам endpoint (`canceler.NewPacketConn` с `udp_timeout`), поле `InboundUDPTimeout` и ветка в `route/conn.go` убраны; бамп `sing` до `7151e5119da6` несёт откат сторожа ошибки чтения клиента в HTTP-прокси (`sing` `46dcc7828494`), пришедшего синком 2026-12-13 | автослияние; так было устроено наше снятое исправление 179; откат сторожа — см. хотфиксы (162) |
| `c549feb93` | бамп `sing` до `ed0a126fcbb2`: закрытые соединения не держатся ожидающими таймерами дедлайнов | автослияние |
| `0504d723e` | `route-options` (маршрут и DNS) и `reject` отвергают неизвестные ключи | автослияние; наши ключи в эти действия не входят, `tcp_lookahead` живёт на `sniff` |
| `0a2101b86` | `common/httpclient`: упрощены транспорты, удалены белые тесты | автослияние; нашей дельты в пакете нет, граница рукопожатия SPEC 161 в `protocol/http` и `protocol/socks` не задета |
| `0e281b104` | `tcp_multi_path` действует и на IPv6 | автослияние в `common/dialer/default.go` |
| `3861f71a3` | сервер OpenVPN находит пользователя по адресу источника в туннеле; бамп `sing-openvpn` | автослияние; `fast_fail_lx.go` клиента не задет |
| `671ef45f7` | бамп `sing-openconnect`: формы Fortinet внутри таблиц | автослияние |
| `5bc58e5eb` | cloudflared: обрезанные HTTP-ответы, отмена QUIC-потоков | `with_cloudflared` у нас не собирается |
| `f6a4c4785` | предупреждения об устаревших ключах в отдельном API-сервисе; `deprecated.ContextWithCollector` в `cmd/sing-box` | автослияние в `daemon/instance.go`, `daemon/started_service.go` |
| `dd137b2c1` | Go 1.26.12 в сборках апстрима и в скриптах macOS 10.13 и Windows 7 | `go.version` не трогаем (см. ниже) |
| `b28881c98`, `a5d137cd5`, `c23e2ed67`, `59c2e5a8b`, `275588f69`, `4ccdca6c6` | клиенты (гитлинки `clients/*`), 32-битные десктоп-сборки убраны, интеграционные тесты протоколов убраны из `test.yml`, зависимости модуля `test/` | апстримные workflow у нас не запускаются; `lx-*.yml` не тронуты |
| `a0d29e281` | USB/IP | `with_usbip` у нас не собирается |
| `b66874723` | номер версии | — |

**Сабмодули.** `sing-tun`: ветка `lx-sync-20261219` = мерж `72d5a0b1f096` (3 коммита) → `382ff0b`, без конфликтов; ветка `lx` форка сдвинута на неё (fast-forward). Пришло: таблицы потоков и обратного NAT отдают память после пика соединений; откат «Preserve authenticated users in gVisor flows» (`tun.UserHandler` удалён, в ядре его никто не использовал). Множество «+/−»-строк lx-дельты к апстримному пину до и после мержа совпало построчно (040, 173 на месте). `wireguard-go`, `gvisor`, `utls` апстрим не двигал. `go list -m` — все четыре на `./submodules/*`.

**Конфликты ядра.**

- `transport/wireguard/endpoint.go` — апстрим убрал `resumeErr`. Оставлены наша отвязанная обработка паузы (SPEC 071), стражи сна и завершения (SPEC 020, 030), снимки устройства (issue #75); вместе с `resumeErr` ушло то, что мы добавили вокруг него синком 2026-12-13: запись результата `Up` в `Resume`, сброс в `Teardown`, условный подъём в `BindUpdate`. Удалён `endpoint_resume_err_lx_test.go` — он проверял только эти правки. По телу файл вернулся к состоянию до синка 2026-12-13 плюс апстримная проверка паузы в `BindUpdate`; `pauseOpAccess` по-прежнему стоит вместо `stateAccess`.
- `go.mod`, `go.sum` — версии апстрима; строк `sing-tun` в `go.sum` нет (модуль заменён сабмодулем); наши `lx:`-пины и блоки `replace` на месте, в комментарии `replace` sing-tun — новый пин.

**Аудит автослияния.** У 14 файлов, где правили и мы, и апстрим, множество «+/−»-строк lx-дельты до и после мержа совпало, кроме разобранных выше. Остальные файлы мержа равны `upstream/stable`. Ссылок на `InboundUDPTimeout` и `tun.UserHandler` в нашем коде нет.

**Принятые изменения поведения.** WireGuard после неудачного подъёма при смене сети снова молча теряет пакеты до следующего подъёма, а не отвечает ошибкой на дайл (апстрим сам откатил своё изменение 2026-12-13). HTTP-прокси снова не замечает ошибку чтения из сокета клиента, пока ждёт ответ сайта (апстрим убрал сторож из `sing`). Ключи с опечаткой в действиях `route-options` и `reject` (в правилах маршрута и DNS) теперь ошибка загрузки, а не молча игнорируются. `tcp_multi_path` действует и на IPv6.

**Зависимости (раннбук §2a).** `require` совпадает с апстримом, кроме прежних `lx:`-пинов. Подняты вслед за апстримом: `sing` → `7151e5119da6`, `sing-cloudflared` → `52a3a5dde868`, `sing-openconnect` → `61861c9f342a`, `sing-openvpn` → `541f0c235023`, `sing-tun` → `72d5a0b1f096`, `sing-usbip` → `9b98aa2e5327`. Go: апстрим и скрипты ног macOS 10.13 и Windows 7 — `1.26.12`; `go.version` остаётся `go1.27.5` — самый свежий выпуск (решение владельца 2026-12-12, SPEC 049 §2.4); нога macOS 10.13 в `lx-release.yml` берёт версию из скрипта, Windows 7 — сам скрипт, правок не нужно. `CRONET_GO_VERSION`, NDK, JDK — без изменений.

**Хотфиксы FEATURE 004.**

| Хотфикс | Итог |
|---|---|
| [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) | ждёт 1.15, как было; апстримный сторож ошибки чтения клиента, который закрывал часть случая, из `sing` убран — на 1.14 поведение вернулось к состоянию до синка 2026-12-13; наблюдение за обоими откатами — [188](../188-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.ru.md) |
| [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md), [069](../069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md), [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) | держим: снятие `resumeErr` их не задевает, `wireguard-go` не двигался |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md), [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) | держим: апстрим тронул только таблицы потоков и NAT |
| [185](../185-OPENVPN_INLINE_PEM_CR/SPEC.ru.md) | держим: бамп `sing-openvpn` загрузку материала не трогает (изменены `auth`, `peer_route_registry`, `server_*`) |
| [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md) | держим: `common/httpclient` — клиент HTTP самого ядра, не исходящий HTTP/SOCKS |

Снимать нечего: ни один хотфикс апстрим в этом срезе не закрыл.

**Проверки.** На Mac под Go 1.27.5: сборка `cmd/sing-box` с `LX_TAGS` и `with_lx_idle_suspend`; `sing-box check` всех девяти `lx-test/config/*.json`; конфиг с `lx.fast_fail` и `tcp_lookahead` на `sniff` (форма-объект и `true`) загружается, лишний ключ в `route-options`, `reject` маршрута и DNS — ошибка `json: unknown field`; тесты форка `sing-tun` (`TestSystemAcceptLoop`) и пакетов `option`, `transport/wireguard`, `protocol/wireguard`, `protocol/openvpn`, `protocol/openconnect`, `common/dialer`, `protocol/tailscale` (`TestTailscaleInboundUDP*` — сроки UDP из tailnet на новом устройстве апстрима), `protocol/http`, `common/httpclient` — зелёные. `deprecated.ContextWithCollector` апстрима: наши точки входа (lxd, attached-режим) идут через `daemon.StartedService`, отдельно контекст не строят. lx-ci на push ветки `lx-sync-20261219` (50515789968, на `f5bd99fde`: нативная сборка и `check`, линт и тесты пакетов, Windows) — зелёный; cross, musl и AAR этот прогон не собирает.

**Прогон по раннбуку §1.4.** Не делался: в этом задании сетевые стенды и платы не трогаем. Тронут `sing-tun` (таблицы system-стека) — прогон на плате нужен до тега.

**Что осталось.** Приёмка ветки `lx-sync-20261219` и вливание в `lx`; прогон по §1.4 и dry run релизной матрицы до тега (сменились версии зависимостей и `sing-tun`).

<a id="sync-2026-12-13"></a>

## 2026-12-13 — v1.14.9 + 34

Мерж `3adaf962a`, 2026-12-13, в ветке `lx-sync-2026-12-13`. Решение владельца 2026-12-13: забрать правки и устранить дрейф.

| Поле | Значение |
|------|----------|
| База | до: `36e3f16fb` (v1.14.9 + 4); после: `upstream/stable` = `8e0803b53` (v1.14.9 + 34), дрейф 0. `upstream.version` — `1.14.9` (новых тегов у апстрима нет) |

**Что принёс апстрим** (30 коммитов):

| Коммит | Суть | Наш слой |
|---|---|---|
| `ff7715f07` | сервисы CCM и OCM удалены; типы `ccm`/`ocm` остались заглушкой с ошибкой конфига; из `go.mod` ушли `anthropic-sdk-go`, `openai-go`, `go-keychain`, `tidwall/*` | теги `with_ccm`/`with_ocm` у нас и так не собирались; конфликт в `test/go.mod` |
| `402569b6f` | экземпляр сервиса не ставит свой логгер в общий std-логгер; отладочный HTTP-сервер пишет в логгер box | конфликт в `daemon/instance.go`, см. хотфиксы (184) |
| `4a332308a`, `bd40865db`, `3ed7de139` | WireGuard: ошибка неудачного подъёма после паузы сети хранится в `resumeErr`, дайлы и запись пакетов отдают её сразу, следующий `BindUpdate` повторяет подъём; порт из `listen_port` переживает неудачный bind | конфликт в `transport/wireguard/endpoint.go`; бамп `wireguard-go` — форк слит первым |
| `8468b5a28`, `c02145b36`, `472c4f6f1` | системные интерфейсы OpenVPN, OpenConnect, WireGuard: имя через общий `transport/device.OpenTun`, восстановление после неудачной перенастройки | автослияние |
| `f7e825881`, `9ab15aa20`, `ba8568727`, `fedf2db21`, `bad847626` | бампы `sing-tun`: system-стек закрывает соединения без NAT-сессии и отдаёт память таблицы NAT; L3-форвардинг восстанавливается после исчерпания портов NAT; возврат `rp_filter` добавлен и тут же откачен | форк слит первым |
| `1a4d6eb14`, `c07264ab1` | аутентифицированный пользователь доходит до правил через detour инбаундов и в сервере OpenVPN; `adapter.JudgeFlow` принимает `InboundContext`; бамп `sing-tun` (`tun.UserHandler`) | конфликт в `protocol/tun/inbound.go` (SPEC 167) |
| `4226bb92c` | бамп `sing`: SOCKS5-клиент подставляет адрес сервера вместо неопределённого BND.ADDR; HTTP-прокси закрывает запрос к сайту, если чтение из сокета клиента упало с ошибкой | см. хотфиксы (085, 162) |
| `dcd228151`, `e57ec9b9f` | Tailscale: UDP-сессии из tailnet закрываются по `udp_timeout` (`InboundUDPTimeout`); бамп `tailscale` — `netstack.Impl.Close` закрывает очередь до сброса стека | см. хотфиксы (178, 179) |
| `83a544a40` | сниффер uTP не принимает рукопожатие WireGuard за BitTorrent | тест SPEC 078 переписан |
| `00bebf442` | бамп `sing-openvpn`: интерактивный ввод логина и пароля | автослияние; дефект SPEC 185 бамп не трогает |
| `6e6b3e977`, `2467fc780` | локальный DNS на старых Apple, освобождение запросов mDNSResponder | автослияние |
| `75e0f0d20`, `9ac45583f`, `3d24cbcfe`, `e792a91e3`, `150f5b4bc` | USB/IP | `with_usbip` у нас не собирается |
| `b2dc806b0`, `4c612add7` | IP-адреса в SAN генерируемых сертификатов; polkit-правило для сброса кэша systemd-resolved | автослияние |
| `8e0803b53` | новая форма баг-репорта, `AI_POLICY.md`, `CONTRIBUTING.md` апстрима | `CONTRIBUTING.md` наш; шаблоны баг-репорта наши прежние, `AI_POLICY.md` не взят |

**Сабмодули.** `sing-tun`: ветка `lx-sync-2026-12-13` = мерж `f9322412d883` (8 коммитов) → `475c580`, без конфликтов; lx-дельта к апстриму та же построчно; `conn.Close()` для неизвестной сессии лёг в наш переписанный accept-цикл (SPEC 040); добавленный и откаченный возврат `rp_filter` в сумме ничего не меняет в `redirect_linux.go`. `wireguard-go`: ветка `lx-sync-2026-12-13` = мерж `e688beddfd07` (1 коммит) → `2a1d5c9`, без конфликтов. `requestedPort` не мешает SPEC 041: ядро включает свежий порт (`SetGiveUpRebind(true, ListenPort == 0)`) только без `listen_port`, тогда `requestedPort` = 0 и `cmp.Or` даёт 0. `gvisor` и `utls` апстрим не двигал. `go list -m` — все четыре на `./submodules/*`. Ветки `lx` форков не сдвинуты, гитлинки смотрят на вершины `lx-sync-2026-12-13`.

**Конфликты ядра.**

- `transport/wireguard/endpoint.go` — апстримный `resumeErr` поверх нашей отвязанной обработки паузы (SPEC 071): `upLocked` вызывается из `applyPauseEvent`; `BindUpdate` берёт `pauseOpAccess` вместо апстримного `stateAccess` и не поднимает устройство, которое держит спящим SPEC 020 или гасит SPEC 030; `Resume` записывает результат `Up` в `resumeErr`, `Teardown` его сбрасывает — иначе устаревшая ошибка блокировала бы дайлы после пробуждения по дайлу или пересборки. Тест `endpoint_resume_err_lx_test.go`, красный без этих двух правок.
- `protocol/tun/inbound.go` — новая сигнатура `JudgeFlow`, роутер-параметр SPEC 167 сохранён.
- `daemon/instance.go` — оставлена наша строка SPEC 184 (`stdLoggerLx.set`), апстрим строку `log.SetStdLogger` удалил.
- `go.mod`, `go.sum`, `test/go.mod` — версии апстрима; строк `sing-tun` и `wireguard-go` в `go.sum` нет (модули заменены сабмодулями); `keybase/go-keychain` убран вместе с CCM/OCM; наши `klauspost/compress` v1.20.5 и прочие `lx:`-пины оставлены.
- `CONTRIBUTING.md` — наш (апстрим добавил свой файл в три строки).

**Аудит автослияния.** У 17 файлов, где правили и мы, и апстрим, множество «+/−»-строк lx-дельты до и после мержа совпало, кроме разобранных выше (`go.mod` отличается только комментарием над `replace` sing-tun). Блоки `lx:begin openvpn-inline-cr` в `protocol/openvpn/endpoint.go`, вставки в `protocol/wireguard/endpoint.go`, `protocol/tailscale/endpoint.go`, `route/conn.go`, `box.go` на месте. Остальные файлы мержа равны `upstream/stable`.

**Принятые изменения поведения.** WireGuard после неудачного подъёма отдаёт ошибку на дайл сразу, а не молча теряет пакеты; UDP из tailnet закрывается по `udp_timeout`; трафик WireGuard не распознаётся как BitTorrent. Шаблон баг-репорта апстрима (обязательная отметка об использовании ИИ, удалён китайский шаблон) и `AI_POLICY.md` не взяты: формы трекера остались нашими прежними (решение AI PM 2026-12-13). Хотфиксы, которые апстрим закрыл сам (178, 179, 085, части 1–2 из 184), перед тегом lx.56 не трогаем; снятие — отдельным коммитом после выпуска (решение AI PM 2026-12-13).

**Зависимости (раннбук §2a).** `require` совпадает с апстримом, кроме прежних `lx:`-пинов. Подняты вслед за апстримом: `sing` → `a04fd3e97e84`, `sing-openvpn` → `81b5ce22be5f`, `sing-shadowsocks` → `b7c69cd26154`, `sing-tun` → `f9322412d883`, `sing-usbip` → `20ca06a085d0`, `tailscale` → `c303525bc0f0` (capability version 142, гибридного рукопожатия нет — §1.5 не задет), `wireguard-go` → `e688beddfd07`. Go, `CRONET_GO_VERSION`, NDK, JDK — без изменений.

**Хотфиксы FEATURE 004.** Проверка — красно-зелёным прогоном теста с выключенной lx-правкой через `go test -overlay`, дерево не тронуто. Ничего не снято, решение за владельцем.

| Хотфикс | Итог |
|---|---|
| [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md) | **условие снятия выполнено**: новый `tailscale` закрывает `linkEP` до `ipstack.Close`. `TestTailscaleBoxCloseAboveNetstackQueue_LX` без нашей правки: на старом `tailscale` красный (10 с), на новом зелёный |
| [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) | **условие снятия выполнено**: апстрим ставит `InboundUDPTimeout`, `route/conn.go` берёт меньший из таймаутов — та же семантика. Тесты `TestTailscaleInboundUDP*` без нашей правки зелёные; без нашей и без апстримной — красные |
| [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.ru.md) | **условие снятия выполнено**: страж `TestLxUpstreamSocksClientDialsUnspecifiedBind` упал на бампе `sing`, как задуман; переведён в `t.Skip` до решения. Отличие апстрима: порт 0 в ответе не ошибка |
| [184](../184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md) | части 1–2 (std-логгер, рекордеры отчётов) **стали лишними по устройству**: апстрим больше не ставит логгер экземпляра в std-логгер. Мы строку оставили, поэтому `log.StdLogger()` в процессе libbox по-прежнему пишет в журнал экземпляра; у апстрима — нет. Локального красного теста на эти части нет (`TestStopStartPlatformDoesNotPinInstance` проверяет часть 3 и зелёный при любом варианте логгера). Часть 3 (объекты платформы) держим |
| [185](../185-OPENVPN_INLINE_PEM_CR/SPEC.ru.md) | держим: бамп `sing-openvpn` загрузку материала не трогает (изменены `auth`, `challenge`, `client*`, `control_directives`, `server_data`); `TestJoinInlineMaterial_CRLineEndsLoad` без правки красный |
| [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) | держим: апстрим добавил возврат `rp_filter` (`8d3879e`) и откатил его (`9382563`) без объяснения причины в коммите |
| [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md), [069](../069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md), [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) | держим: апстримный `resumeErr` и `requestedPort` — другие отказы (неудачный подъём после паузы, порт после неудачного bind), give-up-ребинд и Windows-предикат не задеты |
| [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) | ждёт 1.15, как было; апстримный сторож в `sing` закрывает запрос только при ошибке чтения клиента, чистый уход клиента (EOF) не ловит — не проверялось |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) | держим: апстрим добавил в accept-цикл только `conn.Close()` для неизвестной сессии |

**Проверки.** На Mac под Go 1.27.5: `go build ./...` с `LX_TAGS` (darwin, linux), `cmd/sing-box` под linux и windows, libbox под android/arm64 (теги AAR, без `with_purego`); тесты форков `sing-tun` (`TestSystemAcceptLoop|TestRPFilterLog`, `-race`; `TestRPFilterLog` — только linux, гоняет CI) и `wireguard-go/device` (`-race`); тесты пакетов `transport/wireguard`, `protocol/wireguard` (`-race`), `protocol/tailscale`, `protocol/openvpn`, `protocol/socks`, `protocol/tun`, `protocol/http`, `common/sniff`, `daemon`, `route`, `adapter`, `experimental/libbox`, корневой — зелёные. lx-ci на push ветки `lx-sync-2026-12-13` (49157457531, на `6bc4abd9a`: нативная сборка, линт, тесты пакетов и обоих форков, Windows) — зелёный; cross, musl и AAR этот прогон не собирает.

**Прогон по раннбуку §1.4 и dry run (2026-12-14).** Прогон на плате NanoPi (aarch64, статическая сборка из `933bc5595`, стенд локальный на плате): старт и `check`; HTTP через WireGuard и AmneziaWG, 20 из 20; URL-тест группы; 2000 соединений подряд через tun со стеком `system` без ошибок, память 66 → 82 МБ и дальше не растёт, число дескрипторов не меняется; пять сбросов сети (`ResetNetwork`), после каждого `udp bind has been updated` и трафик идёт; полузакрытое соединение закрыто через 2 минуты, открытое в обе стороны и молчавшее 190 с осталось живым; конфиг с `lx.wg.idle` и семью WG-endpoint'ами — одно предупреждение, все подняты сразу; пять циклов старт–стоп без паник. Полная релизная сборка без публикации зелёная (прогон 49162308236, все ноги и AAR). Не проверено: реакция сетевого монитора на настоящую смену интерфейса по умолчанию, пауза и пробуждение сети на телефоне, AAR на устройстве.

**Открытое наблюдение (2026-12-14).** Одиночная строка сервера `report handshake success: connection refused` и отказ пробы `wg-c` на клиенте в раунде сброса не воспроизведены: 1400 сбросов на плате (600 с запросами через WG/AWG; 400 с пробой группы одновременно со сбросом, сдвиги 0/5/20/50 мс до и после; 400 то же с пересозданием dummy-интерфейса), пополам на lx.55 (`a281c2e60`) и на `933bc5595` — 0 отказов проб и 0 строк `refused` на обоих ядрах; оборванных самим сбросом запросов через группу 29/25 (старое) и 31/24 (новое). По коду gVisor отказ в SYN-RCVD означает RST в окне от другой стороны во время рукопожатия. Причина не установлена, код не менялся; решение владельца 2026-12-14 — выпускать с записью наблюдения.

**Что осталось.** Ничего: 178, 179, 085 и части 1–2 184 сняты 2026-12-14 отдельным коммитом после выпуска lx.56.

<a id="sync-2026-12-12"></a>

## 2026-12-12 — v1.14.9 + 4, Go 1.27.5

Мерж `bc74b2031`, 2026-12-12; в `lx` fast-forward до `3eeabb2ec`; выпуск `v1.14.9-lx.55`. Решение владельца 2026-12-12: основная сборка ядра всегда на самом свежем Go, бинари для старых систем — на патченом Go апстрима его скриптами ([SPEC 049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md) §2.4).

| Поле | Значение |
|------|----------|
| База | до: `45705f2fd` = v1.14.9; после: `upstream/stable` = `36e3f16fb` (v1.14.9 + 4), дрейф 0. `upstream.version` — `1.14.9` |

**Что принёс апстрим** (4 коммита):

| Коммит | Суть | Наш слой |
|---|---|---|
| `ce80d4615` | gRPC lite: чтение потока после пустого сообщения | автослияние в `transport/v2raygrpclite/conn.go` |
| `5e867275e` | HTTP/2 под Go 1.27: build-тег `http2legacy` в `release/DEFAULT_BUILD_TAGS*`, тегах libbox, `.golangci.yml`; без тега `x/net/http2` на Go 1.27 оборачивает `net/http` | конфликт в `cmd/internal/build_libbox/main.go`; тег добавлен в `LX_TAGS` и `BASE_TAGS` lx-ci |
| `023ef0c2f` | тесты HTTP-транспортов и сборок CLI на Go 1.26 и 1.27 (`test.yml`, `test/`) | апстримный workflow у нас выключен, `test/` не собирается |
| `36e3f16fb` | правки линта modernize в 20 файлах | автослияние |

**Сабмодули.** Гитлинки форк-сабмодулей апстрим в этих коммитах не трогал; все четыре на прежних пинах.

**Конфликты ядра.** Один — `cmd/internal/build_libbox/main.go`: наш набор тегов AAR (без `with_clash_api`, `with_usbip`, с lx-тегами) оставлен, из апстримной строки взят `http2legacy`.

**Go 1.27.5.** `go.version` → `go1.27.5`. Нога macOS 10.13 в `lx-release.yml` проверяет `VERSION` из `setup_go_for_macos1013.sh` вместо `go.version` (как `b26b29afc` на 1.15); нога Windows 7 к `go.version` не привязана; обе на `1.26.11` апстрима. Что всплыло: `http2legacy` (выше); TrustTunnel объявлял бы MAX_FRAME_SIZE 1 МБ — `MaxReadFrameSize` 16384 задан явно (`fb0899246` с 1.15); gofmt 1.27 переформатировал `lxd/clientinfo_test.go`.

**Проверки.** На Mac под Go 1.27.5: сборка `cmd/sing-box` с `LX_TAGS`, тесты `transport/trusttunnel`, `protocol/trusttunnel`, `transport/v2rayhttp`, `transport/v2raygrpclite`, `transport/v2rayxhttp`, `lxd`, `TestHTTP2Preface` с `http2legacy` и без. lx-ci на push (49006852139) и ручной полный (49008199657: cross, musl, AAR) — зелёные. AAR на устройстве не прогонялся.

<a id="sync-2026-12-11"></a>

## 2026-12-11 — v1.14.9

Мерж `4ff7b16ad`, 2026-12-11; выпуск `v1.14.9-lx.54`. Решение владельца 2026-12-11 — взять в lx.54.

| Поле | Значение |
|------|----------|
| База | до: merge-base `8c1ccdcbf` (v1.14.8 + 5); после: `upstream/stable` = `45705f2fd` = тег `v1.14.9`, дрейф 0. `upstream.version` → `1.14.9` |

**Что принёс апстрим** (4 коммита):

| Коммит | Суть | Наш слой |
|---|---|---|
| `62d6fd375` | iOS/tvOS: `tun.loopback_address` в сборках App Store — ошибка конфига; новый метод `UnderAppStore()` в `adapter.PlatformInterface` | автослияние в `protocol/tun/inbound.go`, `experimental/libbox/*`, `experimental/boxdd/*`; своих реализаций интерфейса у нас нет |
| `61c433762` | утечка горутины при неудачном соединении в v2ray HTTP/2 и gRPC lite | автослияние в `transport/v2raygrpclite/client.go` рядом со швом SPEC 093 (`grpcname`), шов на месте |
| `8bc288a08` | бамп `sing-tun` → `9920e8469dfc`: `auto_route` на macOS не удаляет маршруты других интерфейсов, ставит префикс IPv6 интерфейса | форк слит первым (ниже) |
| `45705f2fd` | номер версии, гитлинки `clients/*`, `docs/changelog.md` | гитлинки `clients/*` взяты апстримные, как в прошлых синках (сабмодули не инициализируются, на сборку не влияют) |

**Сабмодули.** `sing-tun` (`lx`): мерж `9920e84` (2 коммита, только `tun_darwin.go`, `tun_rules.go`) → `cab9bc0`, без конфликтов; наши `stack_system*.go` (SPEC 040) и `redirect_rpfilter_linux.go` (SPEC 173) не задеты. Тесты форка из lx-ci (`TestSystemAcceptLoop|TestRPFilterLog`, `-race`) зелёные; сборка под darwin, linux, windows. `wireguard-go`, `gvisor`, `utls` — пины апстрима не менялись; `go list -m` — все четыре на `./submodules/*`. Комментарий над `replace` sing-tun в `go.mod` указывает новый пин.

**Конфликты ядра.** Один — `go.sum`: апстрим добавил строки нового `sing-tun`, у нас строк `sing-tun` нет (модуль заменён сабмодулем) — оставлено по-нашему.

**Аудит автослияния.** У всех файлов мержа «+/−»-строки дельты к апстриму совпали до и после (`experimental/libbox/config.go`, `protocol/tun/inbound.go`, `transport/v2raygrpclite/client.go`, `go.mod`, `test/go.mod`, `test/go.sum`); остальные файлы мержа равны `upstream/stable` побайтово.

**Зависимости (раннбук §2a).** Go, `CRONET_GO_VERSION`, NDK, JDK, protoc — без изменений, совпадают с апстримом или помечены `lx:`.

**Проверки.** `go build ./...` под `LX_TAGS` (darwin), кросс-сборка `cmd/sing-box` и libbox под linux/arm64, `cmd/sing-box` и `boxdd` под windows; `go test` пакетов `protocol/tun`, `transport/v2rayhttp`, `transport/v2raygrpclite`, `experimental/libbox`, `adapter` — зелёные; lx-ci на ветке `lx-sync-1149`. Dry run релизной матрицы, прогон на роутере, AAR на эмуляторе и живой Mac с `auto_route` — не делались.

---

<a id="sync-177"></a>

## 177 — v1.14.8 + 5

Мерж `474f5c2f3`, 2026-12-07; выпуск `v1.14.8-lx.51`. Бывшая задача `SPECS/TASKS/177-UPSTREAM_SYNC_1_14_8_PLUS_5`, разделы сохранили её нумерацию; номер 177 освобождён (решение владельца 2026-12-08).

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.8 + 5 (17 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `474f5c2f3`; сборка под `LX_TAGS` и тесты затронутых пакетов на Mac зелёные (§8); прогон на NanoPi зелёный (§10); lx-ci, dry run релизной матрицы и AAR на эмуляторе — не сделаны (§9) |
| База | до: `v1.14.7-lx.50`, merge-base `36c518d82` (v1.14.7); после: `upstream/stable` = `8c1ccdcbf` (v1.14.8 + 5, 2026-12-07), дрейф 0 |
| Связано | [171](#sync-171) (предыдущий синк), [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) (шов в `common/tlsfragment/conn.go`), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) и [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) (форк `sing-tun`), [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) и [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (Taildrop), [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md) (сниффинг в роутере) |

### §1. Что принёс апстрим

17 коммитов 2026-12-03…12-07. Двенадцать вошли в тег `v1.14.8` (2026-12-06), пять лежат в `stable` после него без тега. `upstream.version` → `1.14.8`.

| Коммит | Суть | Наш слой |
|---|---|---|
| `9ceabd283` | Taildrop: все операции в папке приёма идут через корень каталога (`os.Root`), симлинк внутри папки наружу не выводит; папка создаётся с правами `0700` | автослияние в `protocol/tailscale/taildrop.go`; вставки SPEC 149 на месте (§4) |
| `36a1609f8` | `unshare` сетевого пространства имён не падает на Linux arm64; код выхода по сигналу | `cmd/sing-box/cmd_run_userns_linux.go`, наших правок нет |
| `b954b3563` | TLS-фрагментация: второй ClientHello после HelloRetryRequest тоже режется; запись, которая не ClientHello, фрагментацию заканчивает | конфликт в `common/tlsfragment/conn.go` (§3) |
| `0bbd796da` | OpenConnect: очистка кеша пароля Fortinet | зависимость `sing-openconnect` |
| `082f7270b` | обёртка ошибок QUIC | зависимость `sing-quic` |
| `598b3d9f5` | клиенты Apple собираются без проверки макросов | CI апстрима |
| `581e45ebc` | локальные rule-set'ы делят один наблюдатель за файлами; пути наблюдения за сертификатами нормализованы | автослияние в `route/router.go`. Следит наблюдатель только за наборами, на которые ссылается правило: это сломало подтверждение замены набора в lxd, исправлено в [SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md), подробности в §5 ниже |
| `66c4fe968` | UDP-inbound уступает планировщику на полной пачке; TProxy пишет ответы пачкой | наших правок нет |
| `b05ff9fed` | документация Android | — |
| `ec4eadbd9` | зависимости: дескрипторы наблюдателя kqueue (`fswatch`), потери пачек в UDP NAT и обход перехвата DNS в auto-redirect при `route_address` (`sing-tun`) | форк слит первым (§2) |
| `b119c4509` | CI апстрима: загрузка тулчейна OpenWrt | наш musl-тулчейн берётся из зеркала SPEC 023, `CRONET_GO_VERSION` не менялся |
| `b5576563d` | номер версии, тег `v1.14.8` | — |
| `74c1391da` | клиент удалённого API не запрашивает gRPC service config (TXT-запросы давали таймауты) | `daemon/client.go`, `experimental/libbox/command_client_remote.go`; команда `sing-box api` и libbox берут клиента оттуда же, исправление действует и на них |
| `e001d60a5` | внешний UI Clash API: распаковка ZIP не выходит за каталог, нет паники на файле в корне | наших правок нет |
| `b56c82600` | TLS inbound: `client_certificate_public_key_sha256` без `client_certificate` теперь включает проверку клиента (раньше не включал); вместе с `client_certificate` — ошибка конфига; REALITY-сервер отвергает опции клиентской аутентификации; гонка при перечитывании сертификата | автослияние в `common/tls/reality_server.go`; демон lxd строит TLS сам, этим кодом не пользуется |
| `08d57c150` | сниффинг UDP/QUIC: не больше 16 буферов и один срок на всё ожидание; TLS-сниффер на `EOF` просит ещё данных (ClientHello из нескольких записей) | автослияние в `route/route.go`; вставки `lx.sniff_guard` на месте (§4) |
| `8c1ccdcbf` | зависимости: обёртка ошибки закрытия QUIC-потока (`sing-quic`), внешний дескриптор TUN на Linux (`sing-tun`), интервал USB/IP на macOS | форк слит первым (§2) |

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `35c4fa5` (5 коммитов: перехват DNS в auto-redirect при `route_address`; UDP NAT не теряет пачки и держит обратное давление; GSO на Linux TUN без `IFF_VNET_HDR`; внешний дескриптор TUN на Linux, два коммита) | `907a5bc` | `stack_system.go`: структура `System`. Взяты поля SPEC 040 (атомарные порты, `closing`, `listenAccess`, `acceptRecoveries`) и новое поле апстрима `udpDelivered` |

`wireguard-go`, `gvisor`, `utls` — пины апстрима не менялись. `go list -m`: все четыре на `./submodules/*`.

### §3. Конфликты ядра

База в графе — прямой `git merge upstream/stable`.

- `common/tlsfragment/conn.go` — апстрим переписал `Write`: резка вынесена в `writeClientHello` и вызывается дважды, для первого ClientHello и для второго после HelloRetryRequest. Взят файл апстрима, поверх него две наши строки SPEC 163: поле `lx` и вызов `writeAndWaitAckLx` на месте `writeAndWaitAck`. Бюджет ожидания ACK считается от первой записи и общий на оба ClientHello; комментарий в `conn_lx.go` и текст SPEC 163 поправлены.
- `go.mod` — требования апстрима, наши `replace` и более новые пины (§6); `go.sum` — объединение и `go mod tidy`.

### §4. Автослияние

Для файлов, тронутых обеими сторонами, множество «+/−» строк lx-дельты до мержа (против `36c518d82`) и после (против `8c1ccdcbf`) сверено: совпали `common/tls/reality_server.go`, `protocol/tailscale/taildrop.go`, `route/route.go`, `route/router.go`. В `common/tlsfragment/conn.go` дельта — две строки из §3.

Taildrop и lxd (SPEC 176 §6а): имена `.partial` и `.deleted` апстрим не менял; `deleteFile` по-прежнему удаляет файл, а на Windows при занятом файле оставляет метку `.deleted`. Запасной путь демона (удаление через `os.Root`, если файл остался после ответа ядра) на это и рассчитан.

### §5. Принятые изменения поведения

- **TLS-фрагментация:** при HelloRetryRequest режется и второй ClientHello. Раньше он уходил целым.
- **Сниффинг UDP/QUIC:** ожидание следующих пакетов ограничено 16 буферами и одним сроком (`timeout` правила или умолчание). Раньше срок начинался заново на каждом пакете.
- **TLS inbound:** `client_certificate_public_key_sha256` без `client_certificate` требует сертификат клиента. Конфиг с обоими ключами не загружается. Наши стендовые конфиги и документы этих ключей вместе не задают.
- **Taildrop:** папка приёма создаётся с правами `0700`; симлинк внутри неё наружу не выводит.
- **Локальные rule-set'ы:** за файлом набора, на который не ссылается ни одно правило, ядро больше не следит. Для lxd это значит: замена такого набора через `PUT /admin/resources/{имя}` под работающим ядром отвечает `pending`, а не `confirmed` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md) §2.3, коммит `2981d9a0e`). Набор, который используется правилом, заменяется как раньше.
- **auto-redirect:** DNS на адрес из `route_address` перехватывается (форк `sing-tun`).
- **Клиент удалённого API:** без запросов gRPC service config.

### §6. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.11` | 1.26.11 |
| `go` в `go.mod` | 1.26.0 | 1.26.0 |
| `require` | наши `x/*`, `grpc`, `genproto`, `go-jose`, `pion/dtls`, `pion/transport` новее (`lx:` в `go.mod`), как до синка | бампы `sing`, `sing-tun`, `sing-quic`, `sing-openconnect`, `sing-usbip`, `fswatch`; косвенные `purego` 0.11.3, `fsnotify` 1.10.1 |
| `CRONET_GO_VERSION` | совпадает | не менялся |
| NDK / JDK / protoc | без изменений | без изменений |
| `upstream.version` | 1.14.8 | `git describe` = v1.14.8 |

Тулчейн не менялся. По раннбуку п. 4a бампы `go.mod` требуют dry run релизной матрицы до тега.

### §7. Хотфиксы FEATURE 004 по итогам синка

| Хотфикс | Итог |
|---|---|
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим добавил в `stack_system.go` поле и уступку планировщику после доставки UDP, accept-цикл не трогал; тесты самолечения зелёные |
| [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) | держим: апстрим правил `redirect_nftables_rules.go` и `redirect_server.go`, возврата `rp_filter` у него нет |
| [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) | держим: шов перенесён в `writeClientHello` (§3) |
| [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) | без изменений: включают фрагментацию снаружи `tf.Conn` |
| [175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md), [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | без изменений: апстрим их файлы не трогал |

### §8. Проверки

Тулчейн — `go1.26.11`, `-ldflags=-checklinkname=0`, теги — `LX_TAGS`.

- `go build ./...` под `LX_TAGS` на darwin — зелёная.
- `go test ./common/tlsfragment/ ./common/sniff/` на darwin — зелёные. В `tlsfragment` это тесты SPEC 163 (только darwin) и апстримные с живым рукопожатием до `1.1.1.1:443` через переписанный `Write`.
- Форк `sing-tun`: сборка под darwin, linux/arm64 и windows; `go vet` под `GOOS=linux`; тесты самолечения SPEC 040 на darwin — зелёные.
- Не гонялось локально: полный прогон тестов, Android, Windows.
- lx-ci на коммите мержа `474f5c2f3` (прогон 47912782953) — красный: `TestReplaceConfirmedByRunningCore` в `lxd` на Linux и Windows. Причина — наблюдатель апстрима из `581e45ebc` (§5). Задача `lint` останавливается на первом упавшем шаге, поэтому остальные тесты в том прогоне не шли.
- lx-ci на исправлении `2981d9a0e` (прогон 47919100157) — зелёный целиком: `go vet` под тремя наборами тегов, gofmt, тесты `lxd` и CLI на Linux с `-race` и на Windows, HTTP outbound, проверка соединения SPEC 139, Tailscale, TrustTunnel, impair, `lx.sniff_guard`, инспекция rule-set, WireGuard, форк `sing-tun` (SPEC 040), сборка и негативная проверка тегов.
- Dry run матрицы на коде мержа до исправления (прогон 47910624083): 12 сборок, оба AAR и darwin/arm64 собрались; darwin/amd64 отменён GitHub без раннера, то есть на слитом дереве не собирался. В AAR есть `getGroup(String)`, `getItemsTotal`, `getPoolSize`.
- Dry run матрицы на исправлении `2981d9a0e` (прогон 47922171862, раннбук п. 4a) — зелёный целиком: 10 сборок Linux и Windows, AAR, darwin/amd64 и darwin/arm64. Ноги macOS GitHub дважды отменял без раннера, собрались с третьего перезапуска (раз в час).
- AAR на эмуляторе Android (2026-12-08, сессия проверки L×Box, Android 36.1 arm64): `libbox.so` из AAR пробной сборки до исправления (sha256 AAR `a0294937…4639db`) подложен в APK L×Box 2.26.3, TUN на system-стеке. Старт ядра, HTTP и HTTPS через TUN, смена узла (MASQUE ↔ direct), три цикла стоп/старт, смена сети Wi-Fi → сотовая → Wi-Fi, DNS через `hijack-dns` — прошли, паник и FATAL нет. Дотест UDP: QUIC через TUN работает (Chrome отдаёт `http/3`, поток соединений ядра показывает UDP на 443 через MASQUE с байтами в обе стороны); при смене узла посреди QUIC-сессии ядро закрывает соединения старого выхода, новые QUIC через новый выход идут, зависших записей нет. Старое QUIC-соединение Chrome после смены выхода сервер не продолжает — на `lx.49` картина та же. Не проверялось: IPv6 (стенд его не даёт), непрерывный UDP-поток, UDP через обычный WG-узел, стеки gvisor и mixed, legacy-AAR, другие ABI, группа больше 10 узлов. После этой сборки в код вошло только исправление `2981d9a0e` (`lxd` и один метод в `route/rule`, который вызывает только `lxd`).
- Тесты `lxd` на macOS после синка не гонялись: Mac был занят, lx-ci гоняет их на Linux и Windows. Замена набора под живым ядром после синка руками не повторялась.

### §9. Осталось

- Тег `v1.14.8-lx.51` — после зелёных проверок.

### §10. Прогон на NanoPi (раннбук §1.4)

2026-12-07, FriendlyWrt 25.12, aarch64. Бинарь `linux-arm64` с `lx` после мержа (`1.14.8-lx.51-dev`, статический, без naive), кросс-сборка на Mac. Стенд как в [171 §10](#sync-171): TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`, клиент в отдельном network namespace за veth с `rp_filter = 1`.

- Три круга: 9 соединений из 9 через TUN в каждом — 6 форвардных (HTTP и HTTPS), 3 локальных. SSH через Tailscale не задет.
- Метки auto-redirect `0x2023`/`0x2024`/`0x2025`, таблица `2022`, nft-таблица `inet sing-box` с redirect — на месте.
- `rp_filter` veth: 1 до старта, 0 при работе, 1 после остановки ([SPEC 173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) на слитом форке работает).
- Пачки UDP: три раза по 40 параллельных DNS-запросов из namespace на `1.0.0.1` — 38, 40 и 40 ответов; HTTPS после пачек проходит. Два потерянных ответа первой пачки — следствие находки ниже, не NAT.
- Апстримные тесты `common/tlsfragment` на плате (`wait_linux.go`, живое рукопожатие до `1.1.1.1:443` через переписанный `Write` и шов SPEC 163): `TestTLSFragment`, `TestTLSRecordFragment`, `TestTLS2Fragment`, `TestIndexTLSServerName` — зелёные.
- После остановки `ip rule`, `ip -6 rule`, маршруты, адреса, порты, sysctl и структура nftables платы — как до запуска. Namespace, veth и каталог стенда убраны.

Находка, не от этого синка: первый запрос A после старта. `nslookup` шлёт A и AAAA с одного порта; AAAA отвечен за 6 мс, обмен A висит 10 с и кончается `context deadline exceeded`. Одинаковые запросы A, пришедшие за это время, ждут его и получают ответ только после таймаута (2,3–4,8 с). В прогоне [171 §10](#sync-171) вывод и строка ошибки те же. Причина не разобрана.

---

<a id="sync-171"></a>

## 171 — v1.14.7

Мерж `7be691602`, 2026-12-01; выпуск `v1.14.7-lx.44`. Бывшая задача `SPECS/TASKS/171-UPSTREAM_SYNC_1_14_7`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.7 (18 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `7be691602` и возврат SPEC 161 `01fec038c` в `lx`, запушены; сборки и тесты затронутых пакетов, dry run релизной матрицы, прогон `auto_redirect` на NanoPi и AAR на эмуляторе — зелёные; тег `v1.14.7-lx.44-rc.2` — по слову владельца |
| База | до: `v1.14.6-lx.44-rc.1`, merge-base `7359b0432` (v1.14.6 + 6); после: `upstream/stable` = `36c518d82` (тег `v1.14.7`, 2026-12-01), дрейф 0 |
| Связано | [169](#sync-169) (предыдущий синк), [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) (таймаут рукопожатия SOCKS/HTTP), [139](../139-CONNECTION_TEST/SPEC.md) (швы в пуле DNS-соединений и REALITY), [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089), [122](../086-UTLS_FORK/HISTORY.md#task-122), [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md), [167](../167-RULE_MATCH_COUNTERS/SPEC.md), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (форк `sing-tun`) |

### §1. Что принёс апстрим

18 коммитов 2026-11-30…12-01, тег `v1.14.7`; `upstream.version` → `1.14.7`.

| Коммит | Суть | Наш слой |
|---|---|---|
| `f7429f398` | `TunOptions.GetDNSMode` в libbox отдаёт действующий режим DNS (с умолчанием), а не пустую строку | автослияние |
| `85a3914d5` | снят перехват DNS в TUN по порту 53 (`dnsHijackByPort`): на TUN-уровне перехватываются только адреса `dns_address`, остальной DNS — правилами маршрутизации (`hijack-dns`); в документации tun метки auto-redirect по умолчанию снова `0x2023`/`0x2024`/`0x2025` | конфликт в `protocol/tun/inbound.go` (§3) |
| `3f5816f6e` | `auto_detect_interface` главнее `route.default_interface` в дайлере; проверка «интерфейс поднят»; поведение сброса сети | автослияние в `common/dialer/default.go`, `route/network.go`, `route/network_environment.go`; страж [SPEC 047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) на месте |
| `cb61eae75` | из route-options убраны неиспользуемые внутренние типы сети (`NetworkType`/`FallbackNetworkType` в `InboundContext` и `ParallelNetworkDialer`); `fallback_delay` принимает число (наносекунды) | автослияние; JSON-полей у этих типов не было |
| `6a12d5af2` | мультиплексированные DNS-соединения (TCP/TLS) договариваются об EDNS0 TCP keepalive; таймер простоя ушёл из `ConnPool` в мультиплексор | конфликт в `dns/transport/conn_pool.go` (§3) |
| `67e6c92cd` | DNS-outbound завершает ленивое рукопожатие; **сняты таймауты рукопожатия клиентов SOCKS и HTTP** | конфликт в `protocol/socks/outbound.go` (§3); ограничение SPEC 161 возвращено (§7) |
| `4286dc615` | fallback REALITY при провале верификации идёт в горутине, ограничен `handshake_timeout`; вызывающие не закрывают соединение на `errRealityVerificationFailed` | конфликт в `common/tls/reality_client.go` (§3) |
| `3fdfb55d1` | в `direct` возвращён таймаут ICMP-потока по умолчанию | автослияние |
| `0d8233546` | SOCKS `LazyConn` завершает рукопожатие на пакетных соединениях; UoT сохраняет векторную запись | зависимость `sing`; тесты SPEC 085 зелёные |
| `124a4f4ce` | ICMP-сокеты без connect общие на семейство адресов; метки auto-redirect и подмена DNS — бамп `sing-tun` | форк слит первым (§2) |
| `c2f00876a` | пейсинг ACK в Hysteria Brutal, отбрасывание слишком больших пакетов Gecko | зависимость `sing-quic` |
| `6566c4250` | брошенные дозвоны multiplex-сессий отменяются, потоки h2mux-сервера ограничены | зависимость `sing-mux` |
| `9c6361ca2` | ShadowTLS, Snell, VMess пишут с запасом под заголовок | зависимости |
| `6dd43e0dc` | клиент Shadowsocks отдаёт ошибки чтения пакетов кроме replay | зависимость |
| `4fc4579bb` | HA-соединения Cloudflared распределяются по регионам и семействам адресов | зависимость |
| `380bcdd4e` | OpenConnect через прокси-дайлеры и SAML-вход | зависимость `sing-openconnect` |
| `ac752224f` | uTLS: при своём ALPN расширение ALPS (старое и новое) оставляет только протоколы из ALPN, без них не шлётся | автослияние в `common/tls/utls_client.go`; тесты отпечатков зелёные |
| `36c518d82` | номер версии | — |

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `dcdf1d3` (5 коммитов: метки auto-redirect по умолчанию и маски; DNS link-local и приоритет наборов адресов в auto-redirect; мониторинг интерфейсов на Darwin, `InterfaceChanged`; weak host send на Windows после закрытия; общие ICMP-сокеты в ping) | `47e46b7` | нет: форк трогает только `stack_system.go` и файлы самолечения SPEC 040, апстрим их не менял |

`wireguard-go`, `gvisor`, `utls` — пины апстрима не менялись. `go list -m`: все четыре на `./submodules/*`.

### §3. Конфликты ядра

База в графе — прямой `git merge upstream/stable`.

- `common/tls/reality_client.go` — у апстрима поле `ctx` в `RealityClientConfig` и асинхронный fallback; у нас поле `keyShare` (SPEC 089), вынесенный `prepareClientHello` (SPEC 088/089), вердикт проверки соединения (SPEC 139) и освобождение состояния рукопожатия (SPEC 122). Взяты оба: `ctx` первым полем, `keyShare` последним, в нашем `ClientHandshake` — `go realityClientFallback(e.ctx, e.HandshakeTimeout(), …)` и `errRealityVerificationFailed`.
- `dns/transport/conn_pool.go` — апстрим заменил `sharedUsers`/`sharedCancel`/таймер простоя на счётчик держателей у каждого соединения (`connPoolEntry`) и `retireShared`. Швы SPEC 139 перенесены: проверка «соединение пробы, держателей не осталось» (`releaseProbeOwnedLx`) идёт после того, как `Release` снял текущего держателя, и смотрит на `entry.users`; `retireShared` снимает метку пробы (`forgetProbeOwnedLx`) так же, как `removeConn`, — иначе собственное соединение пробы с `fresh=true` в режиме `ConnPoolSingle` не отменяло бы свой контекст.
- `protocol/socks/outbound.go` — апстрим убрал `SetHandshakeTimeout`; оставлен наш `newRelayDialer` (SPEC 085).
- `protocol/tun/inbound.go` — апстрим убрал перехват DNS по порту; в `judgeFlowLx` остался параметр `router` (SPEC 167).
- `go.mod` — автослияние; `go.sum` — апстримный плюс `go mod tidy`.

### §4. Автослияние

Для файлов, тронутых обеими сторонами, множество «+/−» строк lx-дельты до мержа (против `7359b0432`) и после (против `36c518d82`) сверено построчно. Совпали `adapter/inbound.go`, `common/dialer/default.go`, `common/dialer/resolve.go`, `common/tls/client.go`, `common/tls/utls_client.go`, `route/conn.go`, `route/network.go`, `route/rule/rule_action.go`, `protocol/tun/inbound.go`, `protocol/socks/outbound.go`. В `reality_client.go` и `conn_pool.go` расходятся ровно строки разрешения из §3.

REALITY-fallback: апстрим перестал закрывать соединение на `errRealityVerificationFailed` в `tls.NewDialer` и в gRPC. Наши пути с REALITY (xhttp, gRPC, проверка соединения SPEC 139) идут через `tls.NewDialer`; trusttunnel и masque REALITY не используют. Обёртка `lx.sniff_guard` и хуки SPEC 139 соединение на ошибке не закрывают.

Список SPEC 165 Д1 (`ignoredUnderDetour`) не меняется: `3f5816f6e` правит приоритет `default_interface` только у недетурного дайлера.

### §5. Принятые изменения поведения

- **REALITY:** при провале верификации ошибка возвращается сразу, маскировочный запрос к dest идёт в фоне (не дольше `handshake_timeout`). Раньше вызывающий ждал его окончания.
- **Пул DNS:** таймер простоя общего соединения теперь в мультиплексоре, вместе с EDNS0 TCP keepalive; описание в [169 §4](#sync-169) про `IdleTimeout` в `ConnPool` устарело.
- **TUN:** DNS на порт 53 по произвольному адресу больше не перехватывается на уровне TUN; его ловят правила `hijack-dns` (у L×Box и лаунчера они есть). Перехват по `dns_address` прежний.
- **auto-redirect:** метки по умолчанию `0x2023`/`0x2024`/`0x2025` (форк `sing-tun`).
- **Дайлер:** при `auto_detect_interface` `route.default_interface` не перекрывает автоопределение.
- **uTLS:** при ALPN без `h2` (например, `http/1.1` у WebSocket) Chrome-отпечаток не шлёт ALPS.

### §6. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.11` | 1.26.11 |
| `go` в `go.mod` | 1.26.0 | 1.26.0 |
| `require` | наши `x/*`, `grpc`, `go-jose`, `pion/dtls` новее (`lx:` в `go.mod`) | бампы `sing`, `sing-tun`, `sing-quic`, `quic-go` mod.16, `sing-mux`, `sing-cloudflared`, `sing-openconnect`, `sing-shadowsocks2`, `sing-shadowtls`, `sing-snell`, `sing-vmess` |
| `CRONET_GO_VERSION` | совпадает | не менялся |
| NDK / JDK / protoc | без изменений | без изменений |
| `upstream.version` | 1.14.7 | `git describe` = v1.14.7 |

Тулчейн не менялся. По раннбуку п. 4a бампы `go.mod` требуют dry run релизной матрицы до тега.

### §7. Хотфиксы FEATURE 004 по итогам синка

| Хотфикс | Итог |
|---|---|
| [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | **возвращён.** Патч сняли синком 166, потому что `sing` сам ограничивал рукопожатие SOCKS и HTTP (`C.TCPTimeout`). В 1.14.7 (`67e6c92cd`) и в новом `sing` ограничения нет. Проверено исполнением: SOCKS-сервер принял TCP и молчит, контекст без дедлайна — `DialContext` висел дольше 20 с. Коммит `01fec038c` вернул код до `790e53bb4`: `protocol/http/handshake_lx.go` со швами, `common/lxhandshake` (без `Guard`) и швы SOCKS; стражи снова зелёные, в том числе под `-race`, `common/lxhandshake` снова в lx-ci. Попутно вернулся перевод отказа назначения SPEC 138 в HTTP-outbound: его вызывал только `handshake_lx.go`, и после синка 166 он не работал (был только в `v1.14.4-lx.37-rc.1`). ShadowTLS v3 и httpupgrade апстрим ограничивает по-прежнему |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим `stack_system.go` не трогал |
| [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | держим: `3f5816f6e` правит `route/network.go`, гейта готовности на ранних RPC не вводит |
| [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | держим: клиент SOCKS по-прежнему берёт `BND.ADDR` как есть; тесты зелёные |
| [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md), [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | без изменений |

### §8. Проверки

Тулчейн — `go1.26.11`, тесты с `-ldflags=-checklinkname=0`, теги — `LX_TAGS`.

- `go build ./...` без тегов и под `LX_TAGS` — зелёные.
- `go test`: `dns/...`, `common/tls/...`, `common/dialer/...`, `route/...`, `protocol/tun/...`, `protocol/group/...`, `protocol/direct/...`, `protocol/dns/...`, `transport/v2raygrpc/...`, `experimental/libbox/...`, `adapter/...`, `option/...` — зелёные; `protocol/http`, `protocol/socks`, `common/lxhandshake` после возврата SPEC 161 — зелёные, в том числе под `-race`. Под `-race`: `dns/transport`, `common/tls`. Без тегов: `dns/transport`, `route`, `protocol/group`. Ещё зелёные: `daemon/...` и `common/stun/...` (швы SPEC 139 §3.5–3.6 и SPEC 170), `protocol/shadowtls`, `transport/v2rayhttpupgrade`, `transport/v2rayxhttp`.
- `go vet` под `LX_TAGS` + `with_lx_idle_suspend` для linux, windows, darwin — замечаний нет (стражи SPEC 161 до возврата не собирались). android/arm64 `experimental/libbox` без `with_purego`/`with_naive_outbound` собирается.
- `make -f Makefile.lx lx-build`, `lx-check` — девять конфигов `lx-test/config` проходят.
- Форк `sing-tun`: `go vet` и компиляция тестов под `GOOS=linux`, тест самолечения SPEC 040 на darwin — зелёные.
- Не гонялось: полный прогон тестов, linux-only код исполнением, Android, Windows.

### §9. Осталось

- Тег — по слову владельца.

### §10. Прогон на NanoPi (раннбук §1.4)

2026-12-01, FriendlyWrt 25.12, aarch64. Бинарь `linux-arm64` с `lx` после мержа и возврата SPEC 161, кросс-сборка на Mac. Стенд как в [169 §8](#sync-169): TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`. Форвардный путь — клиент в отдельном network namespace за veth с `rp_filter = 1`; ядро на старте сбросило его в 0.

- Три круга: 9 соединений из 9 через TUN в каждом — 6 форвардных (HTTP и HTTPS), 3 локальных. SSH через Tailscale не задет.
- Метки auto-redirect — новые умолчания: `ip rule` с `fwmark 0x2024/0x2025` и `0x2023`, таблица `2022`, nft-таблица `inet sing-box` с redirect на порт ядра.
- DNS из namespace (`nslookup example.com 1.0.0.1`, UDP 53 на адрес `route_address`) перехватывается правилом `hijack-dns`, ответ приходит.
- После остановки `ip rule`, `ip -6 rule`, таблицы маршрутов, адреса и порты платы побайтно как до запуска, nftables — та же структура без учёта счётчиков. Namespace, veth и каталог стенда убраны.

Две находки, обе не от этого синка:

- **`rp_filter` не возвращается.** Ядро на старте обнуляет `rp_filter` всех интерфейсов и при остановке его не возвращает. Это поведение апстримного `sing-tun` с `7247a83` (синк 169). На этой плате оно изменило чужой интерфейс другого sing-box: 2 → 0; значение вернули вручную. В 169 этого не увидели — там у всех интерфейсов был 0.
- **Первый DNS-запрос после старта.** `nslookup` шлёт A и AAAA параллельно с одного порта; на холодном старте один из двух остаётся без ответа, и клиент получает ответ только с повтора, через ~5 с. Сравнение по 5 холодных стартов: `v1.14.6-lx.43` — 5 из 5 с повтором, этот синк — 4 из 5. Синк этого не вносил, причина не разобрана.

### §11. Android (эмулятор)

2026-12-01, `libbox-1.14.7-lx.44-rc.2-dryrun.aar` из dry run (sha256 `ed41f279…31de`). APK локально не собирался: `libbox.so` подставлен в CI-сборку L×Box `2.26.1-dev.40` с переподписью тем же ключом. `javap` по всем классам `classes.jar` совпадает с lx.43 побайтно. Эмулятор Android API 36.1, не физическое устройство.

Прошли:
- в `libbox.so` версия `1.14.7-lx.44-rc.2-dryrun`; старт ядра без FATAL и паник;
- http и https, смена узла, три цикла стоп и старт (0,1–0,8 с, как на lx.43);
- смена сети: режим полёта и Wi-Fi off/on;
- DNS: в сгенерированном конфиге `sniff`, затем `hijack-dns` по `dns-in` и по `protocol: dns`. Запросы на 8.8.8.8, 9.9.9.9 и 1.2.3.4 (там DNS-сервера нет) из adb shell получили верные ответы — их перехватило ядро. DoT после 45 и 70 с простоя работает;
- REALITY-узлы;
- priority failover: отказ первого узла — переход за 29 и 61 с, возврат за 25 и 22 с (на lx.41 — 4–59 с и 15–23 с).

Наблюдения:
- после смены сети одна ошибка DNS `use of closed network connection`, как на lx.41;
- в начале прогона, под нагрузкой хоста около 10, четыре цикла стоп/старт шли медленно (до 34 с). При нагрузке около 4 они прошли за 0,1–0,8 с, повторить не удалось;
- задержка первого DNS-запроса из §10 на эмуляторе не попалась.

### §12. Dry run релизной матрицы

`lx-release` 46734220098 на `1bad21a74` (tag `v1.14.7-lx.44-rc.2-dryrun`). 12 сборок и оба AAR зелёные, все на go1.26.11; Win7 — на своём патченном тулчейне; publish пропущен, релиза нет, latest — `v1.14.6-lx.43`. darwin/arm64 взял раннер с третьей попытки. darwin/amd64 за три попытки раннер так и не получил («not acquired by Runner», нехватка macOS-раннеров GitHub). Поэтому нога собрана локально на Mac той же командой, что в CI: CGO, `LX_TAGS` без `with_purego`, go1.26.11. Бинарь Mach-O x86_64 под Rosetta отдаёт версию и проходит `check` с naive-узлом — это шаг Verify из CI.

---

<a id="sync-169"></a>

## 169 — v1.14.6 + 6

Мерж `169c60e4a`, 2026-11-30; выпуск `v1.14.6-lx.41`. Бывшая задача `SPECS/TASKS/169-UPSTREAM_SYNC_1_14_6_PLUS_6`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.6 + 6 (18 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `169c60e4a` в `lx`; сборки и тесты зелёные (§6); dry run релизной матрицы зелёный; выпущен в `v1.14.6-lx.41`; прогон `auto_redirect` на NanoPi зелёный; AAR на Android прошёл в L×Box 2.26.0-dev.141 (эмулятор, 2026-12-01, §8) |
| База | до: v1.14.4-lx.40, merge-base `a459df92d` (v1.14.4 + 150); после: `upstream/stable` = `7359b0432` (2026-11-29), дрейф 0 |
| Связано | [166](#sync-166) (предыдущий синк), [168](../019-URLTEST/HISTORY.md#task-168) (швы в `protocol/group/urltest.go`), [139](../139-CONNECTION_TEST/SPEC.md) (швы в пуле DNS-соединений), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) (`route/network.go`), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (форк `sing-tun`), [049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) (пин тулчейна), [023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) |

### §1. Что принёс апстрим

18 коммитов 2026-11-26…29, теги `v1.14.5` и `v1.14.6`; `upstream.version` → `1.14.6`.

| Коммит | Суть | Наш слой |
|---|---|---|
| `8dbc70bec` Fix naive outbound stalls and OOM on network reset | бамп `cronet-go`, `.github/CRONET_GO_VERSION` → `ccefd177…` | конфликт только в `go.mod`/`go.sum`; зеркало musl ([SPEC 023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)) — вручную после пуша |
| `463c44e7f` Update Go to 1.27.4, `1070f8f50` Update Go to 1.26.11, `4840891bb` Drop Go 1.25 | внутри диапазона апстрим перешёл на 1.27.4 и вернулся на 1.26; на вершине stable — 1.26.11, `go 1.26.0` в `go.mod` | пин `go.version` поднят до `go1.26.11` (§5) |
| `89d4eea09`, `99f20dda8` | `oomprofile` и очистка JSON-кэша oom-killer собираются и на Go 1.27 (файлы по версии Go) | автослияние, SPEC 148 не задет |
| `d016839c0` Update tfo-go to v2.4.2 | зависимость | `go.mod` |
| `593b9b2e6` Fix record type width in badtls writeRecordLocked | тип записи `uint8` вместо `uint16` в `common/badtls`, `common/ktls` | наших правок в этих файлах нет |
| `5c03f548d` Limit HTTP request header size in HTTP and mixed inbounds | `http.NewReader` из нового `sing` вместо `bufio.NewReader` | наших правок нет; к [SPEC 162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) отношения не имеет |
| `59d7b2e52` Fix quadratic duplicate tag check in outbound groups | проверка дублей тегов в `NewSelector`/`NewURLTest` через множество | автослияние, швы [SPEC 168](../019-URLTEST/HISTORY.md#task-168) рядом не стоят (§4) |
| `dbf478091` Fix auto-redirect forwarded packets dropped by rp_filter | бамп `sing-tun` | форк слит первым (§2) |
| `c9bad11f3` Fix TCP and TLS DNS queries stalling on dead reused connections | общее соединение потокового DNS закрывается после 15 с простоя (`IdleTimeout` в `ConnPool`), мультиплексор следит за чтением | автослияние поверх швов [SPEC 139](../139-CONNECTION_TEST/SPEC.md) (§4) |
| `952641bbb` Fix missing DNS exchange failure logs | ошибка exchange по правилам пишется в лог | автослияние рядом со счётчиками [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) |
| `7359b0432` Fix network reset on unrelated default interface changes | при заданном `route.default_interface` сброс сети идёт только по изменению этого интерфейса; при `routing_mark` без `auto_detect_interface` смена интерфейса по умолчанию сброс не запускает; пауза по пропавшему интерфейсу — только при автоопределении | автослияние, страж [SPEC 047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) и блок `chain` на месте |
| `b3724b5b6`, `79eb6de30`, `a6844a780`, `a713aee30` | сборка `generate_completions`, документация tun, номера версий | наших правок нет |

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `7247a83` (2 коммита: auto-redirect не теряет форвардные пакеты на `rp_filter`; sysctl форвардинга остаются включёнными после закрытия) | `3281352` | нет: оба коммита правят только `redirect_linux.go`, которого форк не трогал |

`wireguard-go` (`afd160a`), `gvisor` (снимок `20260727.0`), `utls` (`v1.9.0-alpha.1`) — пины апстрима не менялись, форки их содержат. `go list -m`: все четыре на `./submodules/*`. Форк проверен под `GOOS=linux` (`go vet`, компиляция тестов) и тестом самолечения SPEC 040 на darwin.

### §3. Конфликты ядра

База в графе, force-push не было — прямой `git merge upstream/stable`. Конфликтов два, оба ожидаемые:

- `go.mod` — `require` апстрима, наши `replace` и более новые `x/*`, `grpc` v1.83.2, `go-jose` v4.1.4 (как в [140](#sync-140)/[154](#sync-154)/[166](#sync-166)). Комментарий `// lx:` о директиве `go 1.26.0` сокращён: апстрим сам перешёл на `go 1.26.0`, расхождение осталось только в версиях модулей.
- `go.sum` — апстримный плюс `go mod tidy`.

### §4. Автослияние

Пять файлов тронули обе стороны, все слились без конфликта: `protocol/group/urltest.go`, `protocol/group/selector.go`, `dns/transport/conn_pool.go`, `dns/router.go`, `route/network.go`. Для каждого множество «+/−» строк lx-дельты до мержа (против `a459df92d`) и после (против `7359b0432`) совпало построчно: наши швы не сдвинуты и не потеряны, апстримные правки легли целиком.

- `urltest.go` — апстрим поменял только проверку дублей в `NewURLTest` и убрал импорт `slices`; швы SPEC 168 им не пользуются (`slices` нужен `urltest_balance_lx.go`, там свой импорт).
- `conn_pool.go` — таймер простоя общего соединения взводится в `Release` после нашего шва `releaseProbeOwnedLx`: соединение, которым владеет проба SPEC 139, уходит в `removeConn` раньше и таймер не взводит; собственное соединение пробы (`acquireFreshLx`) общим не становится.

Принятое от апстрима изменение поведения: `ResetNetwork` (закрытие соединений, `InterfaceUpdated` у endpoint'ов, inbound'ов и outbound'ов — в том числе rebind WireGuard и прогон urltest по смене сети, сброс меток `lx.sniff_guard`) больше не запускается сменой интерфейса по умолчанию, если в конфиге стоит `routing_mark` без `auto_detect_interface`, а при заданном `default_interface` запускается только изменением этого интерфейса. Конфиги L×Box и лаунчера с `auto_detect_interface` ведут себя по-прежнему.

### §5. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.11` | 1.26.11 (`build.yml`, оба setup-скрипта) |
| `go` в `go.mod` | 1.26.0 | 1.26.0 |
| `require` | наши `x/*`, `grpc` v1.83.2, `go-jose` v4.1.4 новее (`lx:` в `go.mod`), `blake3` — прямая зависимость | — |
| `CRONET_GO_VERSION` | совпадает после мержа | `ccefd177…` |
| NDK | r28c (`lx:`) | r28 |
| JDK | 17 | 17 |
| protoc-плагины | `protoc-gen-go` v1.36.11, `protoc-gen-go-grpc` v1.5.1 | `protobuf` v1.36.11; `.proto` в диапазоне не менялись |
| `upstream.version` | 1.14.6 | `git describe` = v1.14.6 |
| GitHub Actions | без изменений | апстрим мажоры не менял |

Тулчейн: 1.26.10 → 1.26.11 — патч внутри минора, прогона AAR на устройстве до бампа не требует; Go 1.27 апстрим в stable не оставил, минор не менялся. По раннбуку п. 4a смена тулчейна и `cronet-go` требует dry run релизной матрицы до тега (§8).

### §6. Проверки

Тулчейн прогонов — `go1.26.11` (`GOTOOLCHAIN`), тесты с `-ldflags=-checklinkname=0`.

- `make -f Makefile.lx lx-build` под `LX_TAGS`; `go build ./...` без тегов и с `with_lx_command`; android/arm64 без `with_purego`/`with_naive_outbound` — зелёные.
- `go vet ./...` под `LX_TAGS` + `with_lx_idle_suspend` для darwin, linux, windows — замечаний к коду мержа нет. Остаются прежние `possible misuse of unsafe.Pointer` в апстримных файлах. Попутно vet нашёл, что тесты пакета `route` не собирались при одновременных `with_lx_command` и `with_lx_idle_suspend` (два `stubOutbound`, SPEC 167 и SPEC 020; к мержу отношения не имеет): заглушка SPEC 167 переименована, тесты проходят с обеими парами тегов.
- `go test` под `LX_TAGS`: `protocol/group`, `dns/...`, `route/...`, `common/tls`, `common/dialer`, `service/oomkiller`, `protocol/{http,dns}`, `adapter/...`, `cmd/sing-box` (тест схемы) — зелёные. Под `-race`, по одному: `protocol/group`, `dns/transport/...`, `route`. Без тегов: `protocol/group`, `route`, `dns/transport`.
- Правила SPEC 168: тесты `protocol/group` (режимы `fastest`/`balancer`/`failover`, лесенка, повтор) проходят с тегами, без тегов и под `-race`.
- `make -f Makefile.lx lx-check` — все девять конфигов `lx-test/config` проходят; бинарь собран `go1.26.11`.
- `gofmt -l` по затронутым каталогам — пусто.
- Форк `sing-tun`: `go vet` и компиляция тестов под `GOOS=linux`, тест самолечения на darwin.
- Не гонялось: полный прогон тестов, linux-only код исполнением (`redirect_linux.go`, `ktls_linux.go` — только компиляция и vet), Android, Windows.

### §7. Хотфиксы FEATURE 004 по итогам синка

Условия снятия проверены по всему реестру — этим синком апстрим не закрыл ни одного.

| Хотфикс | Итог |
|---|---|
| [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) | держим: `c9bad11f3` закрывает простаивающее соединение и чинит зависание на мёртвом, но постановка exchange из пакетного цикла по-прежнему блокирующая |
| [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | держим: `7359b0432` правит тот же `route/network.go`, гейта готовности на ранних RPC не вводит |
| [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | без изменений: `5c03f548d` ограничивает размер заголовка, за клиентом во время ожидания ответа не следит |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим `stack_system.go` не трогал |
| [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | держим: бамп `sagernet/sing` (`610c8699` → `db09250e`) меняет только `protocol/http` (ограниченный reader заголовка), клиент SOCKS прежний |
| остальные | апстрим их зон не касался |

### §8. Осталось

- Стабильный `v1.14.6-lx.41` выпущен по слову владельца после прогона на роутере; AAR на Android проверен после выпуска (ниже).

Прогон по раннбуку §1.4 на NanoPi (FriendlyWrt 25.12, aarch64, 2026-11-30), бинарь `linux-arm64` из релиза `v1.14.6-lx.41-rc.1`: TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`, сторож на 300 с. Форвардный путь — клиент в отдельном network namespace за veth-интерфейсом, которому до старта ядра выставлен `rp_filter = 1`; ядро на старте сбросило его в 0 (правка апстрима `7247a83`). Три круга: 9 соединений из 9 прошли через TUN — 6 форвардных из namespace (HTTP и HTTPS), 3 локальных; ошибок в логе нет, SSH через Tailscale не задет. После остановки `ip rule`, `ip -6 rule`, таблицы маршрутов и sysctl платы побайтно как до запуска, nftables — та же структура без учёта счётчиков. На этой плате `rp_filter` и форвардинг и до теста были 0 и 1, поэтому то, что апстрим больше не возвращает sysctl при остановке, здесь состояния не изменило. Namespace, veth и каталог стенда убраны.

Android, 2026-12-01: `libbox-1.14.6-lx.41.aar` в L×Box 2.26.0-dev.141 (пин `f77c70476`), эмулятор Android API 36.1 (не физическое устройство). javap биндинга совпадает с lx.40, sha256 AAR сходится с `SHA256SUMS` релиза, в `libbox.so` версия `1.14.6-lx.41`. Прошли: старт ядра, http и https, смена узла, стоп и старт, смена сети, DNS через `tls`, четыре режима авто-группы; priority failover — A→B 4 с, B→C 14–35 с, возврат 15–23 с. Дефектов ядра нет. Не проверялись: отказ узла под hold, UDP через группу. Замечание: после смены сети одна-две ошибки `use of closed network connection` у DNS `tls`, затем запросы идут.

Сделано до тега: dry run релизной матрицы — `lx-release` 46462873711 на `105e55ab4` (tag `v1.14.6-lx.41-rc.1-dryrun`), 13 сборок и AAR зелёные, все на go1.26.11, Win7 — на своём патченном тулчейне, publish пропущен. Нога `linux-musl/mipsle-softfloat` прошла со второй попытки: `downloads.openwrt.org` отдавал 503, а кэш тулчейна под новый `CRONET_GO_VERSION` был пуст; после прогона зеркала musl (46459574131, шесть арок) она берёт тулчейн из него. Darwin-ноги взяли раннер с третьей и пятой попытки.

<a id="sync-169-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

Контракт — [SPEC.md](#sync-169). Сделано 2026-11-30 по слову владельца «синк с апстримом — после пререлиза», после выпуска `v1.14.4-lx.40`.

#### Что сделано

| Шаг | Коммит | Где |
|-----|--------|-----|
| Форк `sing-tun`: мерж апстримного пина `7247a83ce02d` | `3281352` в `Leadaxe/sing-tun-lx`, ветка `lx` | `redirect_linux.go` (только апстримные правки) |
| Гитлинк `submodules/sing-tun` | `43f39b0f7` | deps |
| Мерж `upstream/stable` `7359b0432` | `169c60e4a` | 41 апстримный файл; конфликты `go.mod`, `go.sum` |
| Пины: `go.version` → `go1.26.11`, `upstream.version` → `1.14.6`, бейджи README | `f5db1730c` | wiring |
| Документы: эта задача, Roadmap, FEATURE 005, черновик changelog | следующий коммит | docs |

Новых файлов и новых швов `// lx:` нет. В апстримных файлах правка одна: комментарий `// lx:` в шапке `go.mod` сокращён (директива `go 1.26.0` теперь совпадает с апстримом) и в блоке `singtun-selfheal` обновлён хеш базы форка.

#### Проверки

Раздел 6 [SPEC.md](#sync-169). Коротко: сборка под `LX_TAGS`, без тегов и с `with_lx_command`; `go vet` для darwin, linux, windows; тесты затронутых пакетов и `-race` для `protocol/group`, `dns/transport`, `route`; `lx-check` по девяти конфигам; тест схемы в `cmd/sing-box`. Всё на `go1.26.11`.

#### Зона конфликтов следующего мержа

Этим синком не расширена: те же `go.mod`/`go.sum` (наши `replace` и более новые `x/*`, `grpc`, `go-jose`) и швы в `protocol/group/urltest.go`, `dns/transport/conn_pool.go`, `dns/router.go`, `route/network.go`, `protocol/group/selector.go`.

#### Вне скоупа и находки

- Тесты пакета `route` не собирались при одновременных тегах `with_lx_command` и `with_lx_idle_suspend`: `stubOutbound` был объявлен в `rule_hits_lx_test.go` (SPEC 167) и в `reachability_lx_test.go` (SPEC 020). Мержем не вызвано. Исправлено по слову владельца: заглушка SPEC 167 переименована в `ruleHitsStubOutbound`.
- Dry run релизной матрицы зелёный (SPEC §8). AAR на Android проверен после выпуска: L×Box 2.26.0-dev.141, эмулятор API 36.1, 2026-12-01, дефектов ядра нет (SPEC §8).
- По слову владельца 2026-11-30 срезан пререлиз `v1.14.6-lx.41-rc.1`.
- Прогон `auto_redirect` на NanoPi на бинаре `rc.1` зелёный (SPEC §8); по слову владельца после него выпущен стабильный `v1.14.6-lx.41`.

---

<a id="sync-166"></a>

## 166 — v1.14.4 + 146

Мерж `eee84c384`, влит в `lx` мержем `1831b0e29`, 2026-11-26; выпуск `v1.14.4-lx.37`. Бывшая задача `SPECS/TASKS/166-UPSTREAM_SYNC_1_14_4_PLUS_146`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.4 + 146 (64 коммита после нашей базы) в `lx`; два форк-сабмодуля |
| Статус | I — мерж `eee84c384` и правки после него в ветке `claude/upstream-sync-stable-979b66`, в `lx` не влит; сборки и тесты зелёные (§6), на устройстве не прогонялось |
| База | до: v1.14.4-lx.37-rc.1, merge-base `f0fbf236f` (v1.14.4 + 82); после: `upstream/stable` = `060f54a9a` (2026-11-26), дрейф 0 |
| Связано | [154](#sync-154) (предыдущий синк такого же вида), [140](#sync-140) (роутер разворачивает группы), [019](../019-URLTEST/HISTORY.md#task-019)/[054](../019-URLTEST/HISTORY.md#task-054)/[139](../139-CONNECTION_TEST/SPEC.md) (urltest), [157](../157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md), [045](../045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md), [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md), [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md), [148](../148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md), [069](../069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md), [130](../130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md), [023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) |

### §1. Что принёс апстрим

64 коммита 2026-11-24…26, нового тега нет, `upstream.version` остаётся `1.14.4`. Почти всё — пачка исправлений одного автора по всему дереву. Значимое для нашего слоя:

| Коммит | Суть | Наш слой |
|---|---|---|
| `37fffa325` Fix URLTest selection and idle connection references | Выбор urltest атомарный (`TypedValue`); прогон копит результаты и пишет историю одним `UpdateURLTestHistory` после батча; ошибка дозвона, кроме закрытия/отмены/таймаута, стирает историю листа (`RealTag`) и сразу переселектит; `performUpdateCheck` переключает и при отсутствии истории; `Referrer.References()` → `(outbounds, dnsServers)`; `ReferenceManager` обходит и провайдеры сертификатов | **конфликт**, §3.1 |
| `4913f787f`, `9e0a6a393`, `4d6bcb1a5` | Порядок старта endpoint'ов внутри сортировки outbound-менеджера; сортировка и проверка ссылок (outbound'ы правил, DNS-серверы, зависимости) переехали из `Start` в `Initialize` при создании box; `adapter.Endpoint` получил `IsEndpoint()` | конфликт в `adapter/outbound/manager.go`; тихие поломки тестовых стендов, §4 |
| `3d071e6e4` Fix concurrent DNS writes corrupting shared connections | Замок записи в `queryMultiplexer` и сериализация ответов потокового DNS | это наш SPEC 157, §3.2 |
| `ef408a1e1` Fix vless and trojan crash when TLS is disabled | nil-гейт TLS-dialer | это наш SPEC 045, §3.2 |
| `8a1ddcebd`, `c7f675a68`, `27c872d81` | Рукопожатия SOCKS/HTTP, ShadowTLS v3 и httpupgrade/websocket ограничены таймаутом и контекстом | это расширение SPEC 161 (`lxhandshake`), §3.3 |
| `e13e6ce67`, `0964977b7` FakeIP | Адреса резервируются диапазоном с синхронной записью метаданных; метаданные больше не стираются при чтении | SPEC 147, §3.4 |
| `d31a43ff3` OOM killer | Состояние больше не «липнет» к triggered; повторный сброс решает `resetDue` по режиму политики | SPEC 148, §4 |
| `fe7d9661e`, `6df127451` WireGuard detour bind | Детур-бинд всегда слушает (`ListenPacket` к адресу пира), connected-ветки нет; сон устройства бинд не держит | конфликт, §3.1 |
| `0cdfc45e2` ECH | Кэш ECH по имени запроса, повтор по `RetryConfigList` | конфликт в `common/tls`, §3.1 |
| `61c94949c`, `eacdf91f1`, `298d6b7e3`, `b64a231dc`, `d553a2943` и др. | DNS: префикс длины, усечение, DHCP, mDNS, обратные записи | автослияние, наших правок нет |
| `88920c9fb` hijack-dns не закрывал TCP | `route/dns.go` | рядом с SPEC 046, тот не задет |
| `060f54a9a` naive / cronet | бамп `cronet-go`, `.github/CRONET_GO_VERSION` → `72c4e6f7…` | зеркало musl (SPEC 023) — вручную после пуша |

`go-chi/chi` и `grpc` апстрим не трогал (chi v5.2.5, grpc v1.79.1 у апстрима; у нас grpc v1.83.2) — Dependabot-алерты этим синком не снимаются.

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `wireguard-go` (`lx-awg2-v007`) | `afd160a` (1 коммит: `Open` сохраняет порт уцелевшего семейства) | `5e0ba64` | `conn/bind_std.go`: взята форма апстрима (`v4port`/`v6port`), наша подстановка порта снята; оставлены предикат семейства для Windows и nil-guard SPEC 069, швы SPEC 158/160 |
| `sing-tun` (`lx`) | `725b9b9` (18 коммитов: system-стек, auto-redirect, монитор интерфейсов) | `53e0731` | `monitor_windows.go`: апстрим удалил наблюдатель реестра вместе с отслеживанием DNS-серверов — патчить SPEC 130 больше нечего, файл апстримный. `stack_system.go`: апстримный `KeepAliveConfig` перенесён в наш `listenTCP` (SPEC 040, его получает и пересоздание слушателя), `NewNat` без UDP-таймаута — и в тесте самолечения, который слился без конфликта и не собирался |

`gvisor`, `utls` — пины не менялись. `go list -m`: все четыре на `./submodules/*`. Оба форка **не запушены** — пушить до суперпроекта.

### §3. Конфликты ядра (22 файла)

База честная (merge-base в графе, force-push не было), поэтому прямой `git merge`; везде — форма апстрима и наши швы поверх.

#### §3.1. Перенесённые швы

- `protocol/group/urltest.go` — собран заново из апстримного файла с однострочными вставками. Выбор атомарный, поэтому `selectedAccess` SPEC 139 снят, `selectedLx`/`setSelected*Lx` — обёртки над `Load`/`Store`, `moveSelection` — `Swap`. Ошибка дозвона: апстримное условие `!E.IsClosedOrCanceled(err)`, внутри наш `deleteHistoryOnDialError` (round_robin и проба историю не трогают) и апстримный переселект — кроме мёртвого пути (`pathDead`), где выбор переносит SPEC 054 без `Interrupt` (§5); лист стирается по `RealTag`, как у апстрима (раньше мы стирали и тег члена, и лист). `URLTest.PerformUpdateCheck` в round_robin ничего не делает: одного выбора там нет (как в `afterTestLx`), а роутер зовёт его на каждом неудачном открытии. `performSelectionUpdate` возвращает «выбрано» и сам не уведомляет, уведомляют вызывающие; `invalidateReachability` (SPEC 020) осталось внутри. Touch/Close — апстримные: флаг `closed` закрывает ту же гонку, ради которой мы переносили замок, `closeLx` только отменяет контекст (050). Хуки батча `probeFailedLx`/`probeAliveLx` стоят на прежних местах, но запись истории теперь в конце батча — §5.
- `adapter/outbound/manager.go` — поля апстрима + блок `chain`.
- `common/dialer/default.go`, `resolve.go` — апстримный `DialParallelNetwork`; швы SPEC 139 на тех же вызовах (в `resolve.go` — по каждому `d.router.Lookup`).
- `common/tls/client.go` (`dialContext` принимает `config`), `ech.go` (новый `loadECHConfigList`) — швы SPEC 139/060.
- `dns/transport/fakeip/store.go` — пул `addressPool` апстрима; `store_lx.go` переведён на новые поля.
- `route/conn.go`, `route/router.go` — апстримная форма, наши SPEC 139/138 и блоки SPEC 020/046. Апстрим `37fffa325` в `ConnectionManager.deleteURLTestHistory` теперь не только стирает историю последнего элемента цепочки, но и зовёт `PerformUpdateCheck` каждой urltest-группы в ней. Наша цепочка кончается на urltest (SPEC 140), и неудачная проба SPEC 139 (она идёт через `RouteConnectionEx`) переизбирала бы группу, которую только наблюдает: три вызова обёрнуты в `deleteURLTestHistoryLx` (`route/conntest_lx.go`), проба группы не трогает.
- `transport/wireguard/client_bind.go`, `endpoint.go` — детур-бинд слушает к адресу пира; таймаут дозвона SPEC 071/072 и путь сокета SPEC 060 перенесены на `ListenPacket`.
- `protocol/shadowtls/outbound.go` — апстримное ограничение + наша строка (§3.3).
- `experimental/cachefile/cache.go` — наш `scope.Add(c.Release)` вместо апстримного замыкания (апстрим лишь добавил проверку `nil`, `Release` её уже имеет).
- `go.mod`/`go.sum` — require апстрима, наши `replace` и прежние более новые версии (§5); `go.sum` — объединение и `go mod tidy`.

#### §3.2. Апстрим закрыл наш хотфикс — взята его форма

- **157** (`3d071e6e4`): `multiplexer.go`, `protocol/dns/outbound.go`, `route/dns.go`, `service/resolved/service.go` — апстримные; `protocol/dns/stream_write_lock_lx.go` (`NewSerialWriteConn`) удалён. Стражи 157 оставлены и проходят на апстримном коде (через настоящий `Outbound.NewConnection`, мультиплексор, `hijackDNSStream`, resolved).
- **045** (`ef408a1e1`): апстрим вносит тот же nil-гейт байт-в-байт; `trojan/outbound.go` равен апстримному, в `vless/outbound.go` остались только другие швы.

#### §3.3. Ограничение рукопожатий (161, расширение)

Все три условия снятия из реестра выполнены апстримом. В **socks** держать оба механизма нельзя: наш `lxhandshake.Context` отменяет контекст раньше апстримного таймаута, клиент `sing` возвращает `ctx.Err()`, и вместо таймаута получается `context.Canceled` — а для SPEC 054 это «клиент ушёл», узел не штрафуется. Поэтому в socks шов снят; `handshake_timeout_lx_test.go` переведён на `client.SetHandshakeTimeout` и проходит целиком на апстримном механизме. В **httpupgrade**, **shadowtls** и **HTTP CONNECT** (основная строка 161) оба механизма давали таймаут; по решению владельца сняты и они: `common/lxhandshake/`, `protocol/{http,shadowtls}/handshake_lx.go` удалены, три файла равны апстримным. Тест HTTP укорачивает приватный `handshakeTimeout` клиента `sing` через reflect, тест httpupgrade ждёт честные `C.TCPTimeout` (константа в `DialContext`), юнит ShadowTLS удалён вместе с обёрткой. Issue об этих таймаутах у апстрима не было; tmmgn завёл [SagerNet/sing-box#4724](https://github.com/SagerNet/sing-box/issues/4724) по SPEC 157 со ссылкой на наш фикс — апстрим починил своим `3d071e6e4`, issue не закрыт и не упомянут.

#### §3.4. FakeIP-половина SPEC 147

Апстрим пишет метаданные FakeIP синхронно при резервировании и не стирает их при чтении; `saveMetadata`, таймер и `FakeIPSaveMetadataAsync` удалены. Наш досыл отложенных метаданных в `Release` и «посев» прочитанных держались ровно за это — сняты вместе со швами в `fakeip.go` и тестом на `FakeIPSaveMetadataAsync`. Перехват `cache.db` внутри процесса (сама суть 147) остаётся; страж «метаданные переживают сессию без выделений» проходит на апстримном коде.

### §4. Тихие поломки, которые мерж пронёс без конфликта

Найдены сборкой и тестами, не по списку конфликтов (правило из памяти `merge-autoresolve-breaks-silently`):

1. `common/dialer/default.go` — `beginConnectLx(ctx, network, address)` в `DialParallelNetwork` ссылался на параметр, переименованный апстримом в `destination`.
2. `service/oomkiller/runtime_limit_lx.go` (SPEC 148) звал старую `nextPressureState(state, …)`; хуже — в апстримном `resetDue` наш режим `runtime_limit` попадал в `default: return false`, то есть после первого сброса второй не случился бы никогда. Добавлены case в `resetDue` и `resetDueRuntimeLimit` по той же формуле для обоих условий режима; ожидание теста про «липкое» triggered исправлено, добавлен тест `resetDue`.
3. `TransportManager.Initialize` и `outbound.Manager.Initialize` теперь сортируют и проверяют, а Go позволяет вызвать их как оператор, выбросив ошибку. Стенды DNS-группы (FEATURE 013) и цепочки (`protocol/chain/chain_test.go`) никогда не звали `Initialize` перед `Start` или звали до добавления узлов — валидация «пропала», узлы не стартовали. Боевой `box.go` зовёт `Initialize` после создания всех узлов; рантайм-создания outbound'ов у нас нет.
4. `route/reference_start_lx_test.go` (SPEC 136) — контекст без `CertificateProviderManager`, nil-паника в новом обходе `update()`.
5. Тесты на старых API: атомики выбора в тестах группы, `NewClientBind` без connected-ветки (`pipeDialer` теперь отдаёт packet-conn с записью носителя), `NewStore` с ошибкой, `HTTP3Transport.tlsConfig` типа `tls.Config`, ECH без `fetchAndHandshake`.

Аудит автослияния: для 43 файлов, которые тронули обе стороны, множество «+/−» строк lx-дельты до мержа (против `f0fbf236f`) и после (против `060f54a9a`) сверено; все расхождения объяснены §3. Файлы без lx-дельты после мержа байт-в-байт равны апстримным. `References()` везде на новой сигнатуре (старая молча перестала бы быть `Referrer`).

### §5. Изменения поведения, принятые от апстрима

- **least_test, отказ дозвона по таймауту.** Апстрим больше не стирает историю узла, если ошибка — закрытие, отмена или таймаут (`E.IsClosedOrCanceled` включает `DeadlineExceeded` и `ECONNRESET`). Штраф, запасной дозвон и перенос выбора SPEC 054 на таймауте работают как раньше (своя классификация `isPathDeadDialError`); остаётся лишь история до следующего прогона. Контроль в `conntest_lx_test.go` переписан под это.
- **Переселект после стирания истории.** Апстрим сам переизбирает узел после ошибки дозвона — частично то, что делает SPEC 054 (перенос выбора); второго дозвона в том же соединении у апстрима по-прежнему нет, поэтому 054 держим. Переизбор идёт с `Interrupt` при смене выбора и через этот код у нас проходит каждое соединение (у апстрима роутер группу обходит). Поэтому на мёртвом пути (`pathDead`: недостижимость, у прокси-узла ещё refused и reset) апстримный переизбор не запускается — выбор переносит 054 через доказавший жизнь запасной узел, без `Interrupt`; отказ назначения на узле, который сам ходит до сайта, — апстримная реакция. Стражи — `urltest_dial_reselect_lx_test.go` через настоящий `DialContext` (красные без гейтов), и `route/conn_probe_urltest_lx_test.go` через `ConnectionManager.NewConnection`.
- **Батч пишет историю в конце.** Заполнение мёртвого слота ответившим узлом во время прогона (SPEC 019) видит слот узла, упавшего в том же батче, живым до конца батча; дыра закрывается раскладкой в конце прогона. Тест `TestRRRun_layoutSkipsNodeStruckDuringRun` ждал сигнала «у e свежая история» посреди батча — переписан: узел `c` мёртв до прогона, ответ `e` ловится по пробе.
- **Переключение без истории.** `performSelectionUpdate` переключает и тогда, когда `Select` вернул узел без истории (апстрим убрал проверку `exists`).
- **Уведомления истории.** До мержа история уведомляла подписчиков на каждую запись и удаление (каждую пробу); теперь пачка пишет молча, а публичный `URLTestOutbounds` уведомляет один раз. Наши прогоны (`testNodes`, тик, failover) зовут публичную функцию — уведомление раз на пачку, всё равно реже, чем было; на приватную `urlTestOutbounds` не переведены, иначе пришлось бы уведомлять вручную в конце каждого прогона round_robin и failover.

### §6. Зависимости (раннбук §2a) и проверки

| | lx | stable |
|---|---|---|
| Go | `go1.26.10` | 1.26.10 (`build.yml`, оба setup-скрипта) |
| `go` в `go.mod` | 1.26.0 (`lx:`) | 1.25.5 |
| `require` | наши `x/*`, `grpc` v1.83.2, `go-jose` v4.1.4 новее (как в 140/154) | — |
| `CRONET_GO_VERSION` | совпадает после мержа | `72c4e6f7…` |
| NDK | r28c (`lx:`) | r28 |
| `upstream.version` | 1.14.4 | `git describe` = v1.14.4 |

- `go build ./...` без тегов и с `with_lx_command`; полный `LX_TAGS` (+ `with_lx_idle_suspend`) под darwin, linux, windows; android/arm64 без `with_purego`/`with_naive_outbound` (им нужен cgo, как и до синка) — зелёные.
- `go vet` под полным набором по `./...` для darwin, linux, windows — чисто, кроме `protocol/impair/bench_test.go` под windows (`syscall.Getrusage`, SPEC 164, мержем не тронут).
- `go test` под `LX_TAGS` (`GOTOOLCHAIN` из `go.version`, `-checklinkname=0`): все пакеты, изменённые мержем, все пакеты списка lx-ci, `./transport/...`, `./common/...`, `./experimental/clashapi/...` — зелёные. Под `-race`: `protocol/group`, `route`, `common/urltest`, `common/dialer`, `common/tls`, `experimental/cachefile`, `dns/...`, `protocol/{dns,socks,chain,http,shadowtls,wireguard}`, `transport/{wireguard,v2rayhttpupgrade}`, `adapter/...`, `service/oomkiller`. Стенд `lx-test/initerr` (тексты ошибок инициализации, SPEC 092) зелёный. Все файлы, добавленные мерж-коммитом, — апстримные. Без тегов — `protocol/group`, `route`, `common/dialer`, `transport/wireguard`, `experimental/cachefile`. Форки: `wireguard-go` `conn`/`device`, `sing-tun` пакет целиком.
- `make -f Makefile.lx lx-check` — все конфиги `lx-test/config` проходят новую проверку `box.New` (DNS-группа, chain, AWG, XHTTP/REALITY).
- `gofmt -l` по изменённым файлам — пусто.
- Прогон по раннбуку §1.4 на NanoPi (FriendlyWrt 25.12, aarch64, 2026-11-26), бинарь ветки под `LX_TAGS` без `with_purego`/`with_naive_outbound` (на musl им нужен glibc-загрузчик). Два процесса ядра: «сервер» с WG- и AWG-endpoint'ами и socks-релеем, клиент с mixed-inbound и узлами WG напрямую, WG через `detour` (socks-релей — путь детур-бинда, который переписал апстрим) и AWG2 под urltest-группой, DNS `udp 1.1.1.1` через туннель. Три круга подряд: соединение через группу — 204, выход виден снаружи; замеры всех трёх узлов и прогон группы — 76–139 мс; DNS через туннель резолвит. Сервер погашен — все три узла `Timeout`; поднят — все три снова меряются, соединение через группу 204. Ошибок, кроме ожидаемых на старте и при выключении сервера, нет. Каталог и процессы убраны.
- Второй круг на NanoPi (бинарь головы с добивкой 161/130): round_robin (`pool: 2`) над теми же тремя узлами — 6 из 6 соединений 204, прогон группы видит все три; TUN-inbound на system-стеке без `auto_route`, в TUN направлен только `1.0.0.1/32` своим маршрутом — TCP через L3-путь в WG три круга подряд, UDP-DNS через TUN резолвит, источник переписывается штатно (серверу адреса TUN не понадобились). Петля на стенде (direct сервера на том же хосте шёл в TUN) снята `bind_interface`; маршрут, TUN, процессы и каталог убраны. Зеркало musl под новый `CRONET_GO_VERSION` прогнано (45725537285).
- Третий круг на NanoPi (с разрешения владельца): TUN с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, сторож на 300 с. Таблица `inet sing-box` и правила 9000–9002 встали, SSH через Tailscale не задет (его правила раньше). TCP к `1.0.0.1` три круга подряд прошёл через WG (сервер принял все три): SYN идёт на суждение через NFQUEUE (`queue to 100`), по метке — в TUN; перехват DNS — DNAT на адрес TUN (новая схема апстрима `7dc9c39a2`). Остальная сеть платы мимо. При выходе ядро само сняло всё: `ip rule`/`ip -6 rule` и таблицы маршрутов побайтно как до запуска, nftables — та же структура (fw4 перезагружен, обнулились только счётчики).
- Не гонялось: Android, Windows без IPv6, linux-only тесты исполнением (только компиляция).

### §7. Хотфиксы FEATURE 004 по итогам синка

| Хотфикс | Итог |
|---|---|
| 045 | снят (апстрим `ef408a1e1`) |
| 157 | снят (апстрим `3d071e6e4`), стражи остаются |
| 161 (HTTP CONNECT и расширение) | снят целиком (socks — на мерже, остальное — по решению владельца 2026-11-26); стражи HTTP, SOCKS, httpupgrade проходят на апстримном механизме |
| 139, гонка выбора | снят: апстрим сделал поля выбора атомиками, `selectedAccess` удалён |
| 147 | FakeIP-половина снята; перехват `cache.db` держим |
| 069 | половина про порт закрыта апстримом в форке; Windows-предикат держим |
| 130 | снят (решение владельца 2026-11-26): наблюдатель реестра удалён апстримом, патчить нечего |
| 054, 125 | держим: второй дозвон и пауза тика апстримом не закрыты; строка 054 реестра поправлена — апстрим теперь переизбирает сам (§5) |
| 029, 046, 050, 085, 099, 136, 140, 163 | держим: апстрим этого не трогал; страж 085 зелёный — BND.ADDR апстрим не нормализует |

### §8. Осталось

- Форки запушены в релизные ветки по слову владельца (fast-forward): `wireguard-go` `lx-awg2-v007` → `5e0ba64`, `sing-tun` `lx` → `53e0731`; суперпроект — в `lx-sync-stable-20261126`, lx-ci 45723785661 зелёный. В `lx` вливает рецензент SPEC 138 первым, поверх — SPEC 165.
- ~~Dry run релизной матрицы~~ — lx-release 45727871619 на `768b1ceaa` (tag `v1.14.4-lx.37-rc.2-dryrun`): 13 сборок зелёные, AAR `libbox.aar`; все на go1.26.10, Win7 (`windows/386`) — на своём патченном тулчейне; publish пропущен, релиза и тега нет, Latest — `v1.14.4-lx.36`. Зеркало musl прогнано.
- Раннбук §1.4, остаток: Android, Windows без IPv6.
- Будущее влитие SPEC 165 (цепочка): этот мерж правил `protocol/chain/chain_test.go` (стенд зовёт `Initialize` в `start()`), `adapter/outbound/manager.go`, `protocol/group/selector.go` (апстримный `References()`), `route/conn.go`.
- `ALGORITHM.md` SPEC 138 получил фразу о записи истории в конце пачки (факт апстрима) — на глаза владельцу.
- Строка об апстримной базе в changelog-секции следующего тега.

---

<a id="sync-154"></a>

## 154 — v1.14.4 + 9

Мерж `eb1c58d1d`, 2026-11-05; выпуск `v1.14.4-lx.31`. Бывшая задача `SPECS/TASKS/154-UPSTREAM_SYNC_1_14_4_PLUS_9`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.4 + 9 коммитов без тега в `lx`; один форк-сабмодуль |
| Статус | D (done) — 2026-11-05: влит в `lx` (`eb1c58d1d`), выпущен в stable `v1.14.4-lx.31` (`c406c61c4`, lx-release 41917254577: 14 джоб зелёные, оба AAR); сборка и тесты зелёные, на устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| База | до: v1.14.4-lx.30 + 7, merge-base `c005f3530` (v1.14.4); после: `upstream/stable` = `8eb4395a3` (2026-11-03), дрейф 0 |
| Связано | [140](#sync-140) (предыдущий синк), [052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) (таймаут connect-фазы в gVisor-стеках), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) (DNS-hijack и пакетный цикл), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)/[130](../130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) (патчи форка `sing-tun`), [023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) (зеркало musl при бампе cronet) |

### §1. Что принёс апстрим

9 коммитов от `c005f3530` (v1.14.4) до `8eb4395a3`, все от 2026-11-03; нового тега апстрима нет, `upstream.version` остаётся `1.14.4`.

| Коммит | Суть | Наш слой |
|---|---|---|
| `04b42a812` Fix DNS connection setup blocking TUN packet processing | `dns/transport/multiplexer.go`: `exchangeAsync` уходит в горутину — установка соединения DNS-транспорта больше не держит пакетный цикл TUN | автослияние; наших правок в файле нет. Родственно SPEC 046 (там чинился блокирующий `ExchangeAsync` в hijack-пути `route`), апстримный фикс ниже — в мультиплексоре транспорта |
| `a0bd90942` Fix concurrent DNS request packing mutating shared message | `exMessage := message.Copy()` вместо `*message` в https/h3/tcp/udp и libbox: параллельная упаковка одного запроса портила общее сообщение | автослияние; наши маркеры `// lx:` в `https.go` и `quic/http3.go` (SPEC 018, 139) не задеты |
| `a9c21da53` Close UDP sockets when endpoint addresses change | gVisor-стеки OpenVPN и OpenConnect: `bindAddressLocked` под `stateAccess`, UDP-соединения в `interrupt.Group`, закрываются при смене адресов туннеля | **конфликт**, §3 |
| `2d662a310` Fix strict route without kernel IPv6 support, `9474fb05f` Fix TUN default route with RAS connections on Windows | бамп `sing-tun` → `620991cbdec9` | форк, §2 |
| `447cb47a3`, `a62f8f1f5`, `606ec5f06` | GPST reauth на HTTP 200, AnyConnect CSD, парсинг опций F5 — бамп `sing-openconnect` | — |
| `8eb4395a3` Update naiveproxy to v154.0.8037.49-2 | бамп `cronet-go`, `.github/CRONET_GO_VERSION` → `095cb9e0…` | зеркало musl-тулчейна перезапускается вручную (SPEC 023) |

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `620991c` (2 коммита: strict route без IPv6 в ядре, маршрут по умолчанию при RAS на Windows; `tun_bind_windows.go` → `tun_interface_windows.go`) | `94280f6` | нет; дельта форка после мержа — `monitor_windows.go` (SPEC 130), `stack_system.go` + тест (SPEC 040), как и была |

`wireguard-go`, `gvisor`, `utls` — пины не менялись. `go list -m`: все четыре модуля на `./submodules/*`.

### §3. Ядро: конфликт в gVisor-стеках OpenVPN/OpenConnect

`transport/openvpn/device_stack.go` и `transport/openconnect/device_stack.go`, одинаковая пара мест:

- блок импортов — наш `C "…/constant"` (SPEC 052) против апстримного `"…/common/interrupt"`: оставлены оба;
- ветка `case N.NetworkTCP` в `DialContext` — апстрим заменил расчёт `bind`/`networkProtocol` в теле на `bindAddressLocked(destination)` под `stateAccess.RLock()` и диалит с голым `ctx`; у нас в тех же строках `connectCtx` с `C.TCPTimeout` (иначе ~127 с SYN-бэкоффа gVisor). Взята форма апстрима, поверх неё наш `connectCtx` вместо `ctx` в `gonet.DialTCPWithBind`; маркер `// lx: SPEC 052` на месте.

UDP-ветка (`interrupt.Group`) — чисто апстримная, наших правок там не было. `go.sum` — объединение обеих сторон + `go mod tidy`; `go.mod` слился сам.

### §4. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.10` (`go.version`) | 1.26.10 |
| `go`/`toolchain` в `go.mod` | 1.26.0 (`lx:`, под `x/net` v0.62.0) | 1.25.5 |
| `require` | наши `x/{net,crypto,sys,…}`, `grpc` v1.83.2, `go-jose` v4.1.4 новее (как в SPEC 140 §4) | — |
| `CRONET_GO_VERSION` | совпадает после мержа | `095cb9e0…` |
| NDK | r28c (`lx:` в `lx-release.yml`) | r28 |
| `upstream.version` | 1.14.4 | `git describe` = v1.14.4 |

### §5. Проверки

- `go build` с полным `LX_TAGS` (`Makefile.lx lx-print-tags`), darwin/arm64 — зелёный.
- `go test` с `LX_TAGS`: `dns/...`, `dns/transport/...` (включая fresh-тесты lx у https/h3), `common/tls` (страж `replace` utls), `route`, `transport/{openvpn,openconnect}` (без тестов) — зелёные. `gofmt -l` по lx-файлам раннбука и обоим device_stack — пусто.
- Полный релизный dry-run не гонялся: тулчейн и наши пины не менялись; бамп cronet проверит зеркало SPEC 023.

### §6. Осталось

- ~~Запустить `lx-musl-toolchain-mirror.yml` вручную после пуша (SPEC 023)~~ — прогон 41916601121 зелёный до среза тега.
- Раннбук §1.4: прогон на устройстве после смены сабмодуля — TUN поднимается, DNS резолвит, urltest меряет; OpenVPN/OpenConnect через смену сети (новая логика закрытия UDP-сокетов апстрима).
- ~~Строка об апстримной базе в changelog-секции следующего тега~~ — секция `#### v1.14.4-lx.31` и `docs-lx/releases/v1.14.4-lx.31.md`.

---

<a id="sync-140"></a>

## 140 — v1.14.4

Мерж `3ff086951`, 2026-10-28; выпуск `v1.14.4-lx.24-rc.3`. Бывшая задача `SPECS/TASKS/140-UPSTREAM_SYNC_1_14_4`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` до `v1.14.4` (66 коммитов) в `lx`; два форк-сабмодуля, Go 1.26.10 |
| Статус | D (done) — 2026-10-28: влит в `lx` (`3ff086951`), выпуск в v1.14.4-lx.24-rc.3; сборка и тесты зелёные, на устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| База | до: v1.14.3-lx.24-rc.2, merge-base `d630fa94c` (v1.14.3); после: `upstream/stable` = `c005f3530` (v1.14.4), дрейф 0 |
| Связано | [117](#sync-117) (предыдущий синк), [019](../019-URLTEST/HISTORY.md#task-019)/[054](../019-URLTEST/HISTORY.md#task-054)/[116](../019-URLTEST/HISTORY.md#task-116) (выбор urltest на соединение), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md)/[084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) (прерывания групп), [017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md) (detour-хвост), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) (пауза WG), [130](../130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) (реестр Windows 7), [139](../139-CONNECTION_TEST/SPEC.md) (проверка соединения) |

Синк откладывался на rc.1 и rc.2 линии lx.24 (записано в changelog); перед стабильным lx.24 закрыт.

### §1. Что принёс апстрим

66 коммитов от `v1.14.3` до `v1.14.4`. Значимые для нашего слоя:

| Коммит | Суть |
|---|---|
| `03335338a` Fix outbound group resolution and interruption for nested groups | Роутер сам разворачивает цепочку групп: `resolveOutbound` по `Selected(network)`, цепочка в `metadata.OutboundChain`, соединение отдаётся конечному узлу. Каждой группе цепочки соединение прикрепляется для прерываний (`AttachConnection`). У `OutboundGroup` удалён `Now()`, добавлены `Selected(network)` и `AttachConnection`; у `Selector`/`URLTest` удалены `NewConnection`/`NewPacketConnection`; `RealTag(detour, network)`; трекер строит `Chain` из `OutboundChain`, у менеджера трафика нет ссылки на менеджер outbound'ов |
| `5372a195b` Fix URL test failover for routed connections | `ConnectionManager` при ошибке dial удаляет историю urltest для последнего звена цепочки |
| `cc022098f` Fix WireGuard pause and sleep handling | пауза WG применяется асинхронно по текущему состоянию (`IsNetworkPaused`), не по событию |
| `db4e5da71` Check DNS address filter rules on cache hit | ответ из кэша проверяется `responseChecker`, отказ — `ErrResponseRejectedCached` |
| `2ca6ab970` Update Go to 1.26.10 | тулчейн |
| `760f1edce`, `2054998ce`, `9c1efcc18`, `85157f4c2` и др. | direct и fallback delay, порядок адресов в параллельном dial, длина reserved WG, усечённый IPv6-адрес отправки WG |

Модули: `sing`, `sing-tun`, `wireguard-go`, `quic-go` mod.12, `sing-quic`, `sing-vmess`, `sing-openvpn`, `sing-cloudflared`, `gliderssh`, `tailscale`.

### §2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `wireguard-go` (`lx-awg2-v007`) | `e4d85ef` (3 коммита: сон в возрасте ключей и хендшейков, пауза вне замков таймеров, усечённый IPv6-адрес отправки) | `7188e15` | 9 строк в `device/{device,receive,send}.go`: апстрим заменил `time.Since`/`Add().Before` на `sinceIncludingSleep`, у нас в тех же строках таймауты AWG 3.x (`keychainExpireTime`, `keyRefreshTimeout*`, `rekeyMinTimeout`). Взяты обе правки: `sinceIncludingSleep` с нашими таймаутами |
| `sing-tun` (`lx`) | `040db71` (11 коммитов) | `1cb218d` | `stack_system.go`: наш `tcpPort` атомарный (SPEC 040) + новый аргумент `LookupBack(port, flags)` апстрима |

`sing-tun`, SPEC 130: апстрим `fe26f6a` убрал `REG_NOTIFY_THREAD_AGNOSTIC` из фильтра на всех версиях Windows. Наш повтор без флага на Windows 7 стал мёртвым и снят; регистрация всех уведомлений на закреплённом потоке цикла осталась (без флага уведомление отменяется вместе с регистрирующим потоком, апстрим этого не учитывает). `gvisor` и `utls` пины не меняли. `go list -m`: все четыре модуля на `./submodules/*`.

### §3. Ядро: группы на новом пути маршрутизации

Главный риск синка — молчаливый. После `03335338a` роутер больше не зовёт `DialContext` группы для маршрутизируемого соединения, а наш urltest выбирает узел именно там — во всех режимах:

- least_test: штрафы и переход на другой узел в том же соединении при ошибке dial (SPEC 054);
- `round_robin` и sticky: слот и ключ на соединение (SPEC 019, 138);
- `failover` (SPEC 116);
- стадия `group` проверки соединения (SPEC 139).

Сборка и тесты этого не видят. Решение:

| Место | Что сделано |
|---|---|
| `route/group_resolve_lx.go` | `resolveOutboundLx` — обёртка над апстримным `resolveOutbound` для `routeConnection`/`routePacketConnection`: цепочка обрезается после первой группы с маркером `SelectsPerConnectionLx()` (urltest), соединение уходит в её `DialContext`, как до синка. Группы до обрезки получают `AttachConnection`. Проверка сети остаётся на узле, который группа выбрала бы сейчас. Pre-match flow (`preMatchFlow`) идёт через апстримный `resolveOutbound` — он и раньше проходил группы насквозь через `Now()`. Вставка в `route.go` — 2 изменённые строки |
| `protocol/group/selector.go` | форма апстрима. Наша регистрация входящего соединения в `Selector.NewConnection` (SPEC 064) снята: роутер прикрепляет соединение к каждой группе цепочки сам. Тесты 064 и 084 (ABBA-дедлок вложенных селекторов) переведены на тот же путь (`routeLikeRouter` в тесте) и зелёные |
| `protocol/group/urltest.go` | `Selected(network)`: в сбалансированных режимах — последний выбор (`lastSelected`), иначе `selectedLx()` (хотфикс гонки) с фолбэком на `Select`; `AttachConnection` — апстрима; `Now()` удалён |
| `adapter/group_lx.go` | `GroupNow(group)` — выбор для TCP, иначе для UDP: одна сетенезависимая точка для lx-читателей (reachability SPEC 020, chain SPEC 073, статус-RPC, трасса SPEC 139) вместо удалённого `Now()` |
| `common/trafficcontrol` | `tracker.go` строит `Chain` из `OutboundChain` (апстрим) через `displayChainLx`: группа, на которой роутер остановился, спускается до текущего выбора для отображения, как это делал `Now()`; иначе LxBox и Clash API показывали бы группу вместо узла. Обход detour-хвоста (SPEC 017) вынесен в `tracker_lx.go`; ссылку на менеджер outbound'ов менеджеру трафика даёт `box.go` (`SetOutboundManagerLx`) |
| `route/conntest_lx.go` | `dial` первого хопа берёт пройденные группы (`via_group`) из `OutboundChain` |
| `protocol/group/conntest_lx.go` | `deleteHistoryOnDialError`: ошибка dial в least_test и failover стирает history члена и его листа (`RealTag`). Апстрим `5372a195b` стирает history последнего звена цепочки, то есть листа, а у нас цепочка кончается на группе, и `ConnectionManager` стирает тег группы. Без этой правки член-селектор оставлял лист «живым» до следующего прогона. `route/conn.go` не тронут. Хронология — [HISTORY.md](#sync-140) |

Обрезка цепочки на urltest-группе действует и на конфиг без lx-опций. Отличия от апстрима, которые она даёт:

- **`direct` в urltest теряет сетевые опции маршрута.** Если адрес назначения уже IP или разрезолвлен, роутер дайлит через `DialSerialNetwork`/`ListenSerialNetworkPacket` и передаёт `network_strategy`, `network_type`, `fallback_network_type` и `fallback_delay` из правила. Принимает их только `ParallelNetworkDialer`, то есть `direct`. Группа им не является, поэтому опции правила до `direct` не доходят, а адреса перебираются по одному через `DialContext` вместо параллельного дайла. Собственные опции дайла у `direct` действуют. С прокси-листом разницы нет. Так же было у апстрима до `03335338a`.
- **В power report цепочка кончается на группе.** `attribution.Chain` (`common/dialer/default.go`) строится из `OutboundChain` без `displayChainLx`, листа в ней нет. Clash API и демон лист показывают.

Остальные разрешения:

| Файл | Разрешение |
|---|---|
| `transport/wireguard/endpoint.go` | структура SPEC 071 (асинхронное применение, побеждает последний штамп, `pauseOpAccess`) сохранена, тело применяет текущее состояние паузы (`IsNetworkPaused`) по апстриму; страж SPEC 020 для усыплённого устройства остался; апстримный `stateAccess` не нужен |
| `dns/client.go` | форма апстрима (проверка ответа из кэша) + наши аргументы `transport` в логе (SPEC 018), `cache_age` (SPEC 139); отказ ответа из кэша шлёт `emitFailedQuery` «rejected (cached)», как ветка rdrc — иначе он пропадал бы из потока DNS и трассы |
| `common/dialer/default.go` | апстрим убрал помощник `listenSerialInterfacePacket`; стадия `udp` (SPEC 139) обёрнута вокруг новых трёх строк |
| `daemon/started_service.go` | `Selected(N.NetworkTCP)` апстрима + наш `Mode` |
| `protocol/wireguard/endpoint.go` | обе стороны (наш idle-suspend + апстримный `MultiplexEnabled`) |
| `protocol/chain/chain.go` | `ContextWithIsExternalConnection(ctx, true)` — новая сигнатура |

Автослияние: в каждом конфликтном файле все добавленные апстримом строки есть в результате, кроме заменённых нами намеренно (сверка по строкам `+` диффа `d630fa94c..upstream/stable`).

### §4. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.10` (`go.version`) | 1.26.10 |
| `go`/`toolchain` | 1.25.5 | 1.25.5 |
| `require` | наши `grpc` v1.83.1, `go-jose` v4.1.4, `genproto` | v1.79.1, v4.1.3 |
| `CRONET_GO_VERSION` | совпадает | |
| NDK | r28c (`lx:` в `lx-release.yml`) | r28 |
| `upstream.version` | 1.14.4 | v1.14.4 |

Алерты Dependabot (`grpc` < 1.83.2 — падение xDS-сервера; `chi` < 5.4.0 — `ClientIPFromXFF`) не закрыты: ни xDS, ни `ClientIPFromXFF` в коде не используются, а оба бампа тянут `golang.org/x/{net,crypto,text,mod}` новее апстрима — `x/net` лежит под http2 всех транспортов. Ждём бампа в апстриме.

### §5. Проверки

- `go build ./...` без тегов; `LX_TAGS` — darwin, `GOOS=linux`, `GOOS=windows`; `GOOS=android` libbox с тегами AAR (`with_lx_idle_suspend`, без naive/purego/clash_api).
- `go test -race` с `LX_TAGS`: `protocol/group/...`, `route/...`, `common/{trafficcontrol,interrupt,dialer,lxtrace}`, `dns/...`, `transport/wireguard`, `protocol/{wireguard,chain}`, `daemon`, `experimental/{clashapi,libbox}`, `adapter/...`, `transport/v2rayxhttp`; с тегами шагов lx-ci (`with_lx_idle_suspend`): `transport/wireguard`, `protocol/wireguard`, `route`, `adapter/endpoint`, `common/lxclosewatch`, `lxd`, `cmd/sing-box`.
- Стенды `lx-test/{conntest,chain,startclose}`; `make -f Makefile.lx lx-check`.
- Новый тест `route/group_resolve_lx_test.go`: маршрутизируемое соединение останавливается на urltest-группе и проходит селектор насквозь.
- Тестовые заглушки групп в `route`, `protocol/chain`, `common/lxtrace` переведены на `Selected`/`AttachConnection`: со старым `Now()` они перестали быть группами, и тесты `route` проходили случайно.

### §6. Осталось

- Прогон на устройстве по раннбуку §1.4: urltest во всех режимах через роутер (выбор, переход при ошибке dial, round_robin), переключение вложенных селекторов с `interrupt_exist_connections`, соединения в LxBox показывают узел, а не группу; сон и пробуждение WG, смена сети.

<a id="sync-140-history"></a>

### Дополнения после синка (бывший HISTORY.md задачи)

Хронология изменений [SPEC 140](#sync-140), убранных из актуального состояния.

#### 2026-11-26 — ошибка dial снова стирает history листа (аудит отличий от апстрима)

Апстрим `5372a195b` при ошибке dial маршрутизируемого соединения стирает history последнего звена
цепочки, то есть листа. После синка роутер обрезает цепочку на urltest-группе, и `ConnectionManager`
стирал history тега самой группы, который ничего не значит. Группа стирала тег своего члена. Если
член — селектор, history ведётся по его листу (`RealTag`), и лист оставался «живым»: least_test и
failover выбирали мёртвый узел до следующего прогона, как до апстримного фикса. С членами-узлами и
вложенными urltest расхождения не было. Теперь группа стирает и history листа члена, апстримный
`route/conn.go` не тронут.

#### 2026-11-26 — записаны побочные эффекты обрезки цепочки (аудит отличий от апстрима)

Аудит нашёл два отличия от апстрима у конфига без lx-опций, которых не было в §3: `direct` внутри
urltest не получает сетевые опции маршрута, а цепочка в power report кончается на группе. Оба есть с
самого синка. Записаны как ограничения, код не менялся.

---

<a id="sync-117"></a>

## 117 — v1.14.2 + 26, жизненный цикл на `adapter.Scope`

Мерж `eb4c507c2`, после rc.2 — `299223f81`, 2026-10-07; выпуск `v1.14.2-lx.12-rc.3`. Бывшая задача `SPECS/TASKS/117-UPSTREAM_SYNC_SCOPED_LIFECYCLE`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` (v1.14.2 + 26, без нового тега) в `lx`: апстрим перевёл жизненный цикл компонентов на `adapter.Scope`; перепрививка форка `sing-tun` |
| Статус | D (done) — 2026-10-07: влит в `lx`, выпуск в v1.14.2-lx.12-rc.3; сборка (darwin, linux, windows, android libbox), тесты, стенд жизненного цикла зелёные; на устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| Ветка | `lx-sync-stable-2026-10` → `lx` (fast-forward) |
| База | до: `aecb87441` (v1.14.2-lx.12-rc.1, merge-base `4537a1ac0`), затем влит `9a89ddaff` (rc.2); после: `upstream/stable` = `3e21554de` |
| Связано | [109](#sync-109) (предыдущий синк), [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) (быстрая остановка), [070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.md) (Close во время Start), [073](../073-CHAIN/HISTORY.md#task-073) (chain), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)/[106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) (сон и сборка WG) |

Решение владельца 2026-10-07: rc.1 линии lx.12 срезан без синка (дрейф записан в changelog), синк сразу после тега. Пока синк шёл в ветке, параллельная сессия срезала rc.2 (SPEC 114 → `GetWireGuardStatus`, 115 Tailscale, 116 failover) — rc.2 влит в ветку синка, затем взяты ещё три коммита апстрима.

### §1. Что принёс апстрим

После мержа lx.11 апстрим снова переписал историю `stable`: merge-base отстал на 23 коммита, из них новых по subject — 4.

| Коммит | Суть |
|---|---|
| `813ddfa98` Refactor lifecycle to scoped cleanup | `adapter.Lifecycle` = `Start(stage, scope *adapter.Scope)`. У компонентов и менеджеров больше нет `Close()`: очистка регистрируется `scope.Add(...)`, `Scope.Close` выполняет её в обратном порядке. `Box.Close` = `s.scope.Close()`. Удалены `adapter.LegacyStart`, `PostStart()`, логгер в `outbound/endpoint/dns.NewTransportManager` |
| `16c898a82` Remove unimplemented hot reload from managers | У менеджеров удалены `Remove`, повторный `Create` по тегу — ошибка `duplicate ... tag` |
| `9593bc106` Fix usage and cache files overwritten when loading fails | `service/{ccm,ocm,ssmapi}` |
| `b93f56a7a` Move auto-redirect and bridge index allocation out of constructors | `protocol/{bridge,tun}` |
| `097059908` Add roothide package to iOS jailbreak release | сборка iOS |
| `8ac2c613d` tailscale: Fix SSH auth banners never sent | `protocol/tailscale` — дельты нет |
| `3e21554de` tun: Fix inconsistent DNS mode behavior without auto_route | бамп `sing-tun` → `0e9e4a586ece` |

Модули: `sing-quic` → `75c3ac4fa12b`, `sing-cloudflared` → `c1255ae368f2`, `sing-tun` → `0e9e4a586ece`.

**Сабмодуль `sing-tun`** (раннбук §1, до мержа ядра): от нашего пина `0bdadeb` до `0e9e4a5` в sagernet/sing-tun один коммит «Disable DNS mode by default without auto route» (`tun.go`, `tun_linux.go`, `tun_windows.go`). Влит в форк мерж-коммитом `29219b8` поверх `6f56eca` (та же схема, что lx.11); дельта форка к `0e9e4a5` — по-прежнему только `stack_system.go` и его тест (SPEC 040). `go test ./...` в сабмодуле зелёный. Остальные три форка без изменений.

### §2. Разрешение

Мерж четырёх коммитов дал 29 конфликтов. Рецепт прошлых синков: файл без нашей дельты (`HEAD:f == be6558602^2:f`, чистая апстримная база прошлого мержа) берётся у апстрима (15 файлов); остальные — `git merge-file` с этой базой. Честных конфликтов осталось 7.

| Файл | Разрешение |
|---|---|
| `adapter/endpoint/manager.go` | форма апстрима + поля chain (073). **SPEC 030 перенесён**: каждый endpoint стартует в собственном scope (`manager_close_lx.go`), а в scope менеджера одна очистка закрывает их параллельно (`task.Group`, 8 одновременно). Без этого апстримный scope закрывал бы endpoint'ы по одному. `NewManager` сохраняет параметр логгера (`box.go`, строка `lx:`) |
| `adapter/outbound/manager.go` | форма апстрима + поля и `Outbound()`-ветка chain; `Remove` удалён вслед за апстримом (наш код его не зовёт) |
| `box.go` | `Close` = однократный `router.QuiesceForShutdown()` (SPEC 030) + `scope.Close()`. CAS SPEC 070 против двойного `close(done)` больше не нужен: `Scope.Close` под мьютексом отдаёт очистку ровно одному вызывающему |
| `dns/router.go` | `Rules()` (SPEC 014) + новая сигнатура `Start` |
| `protocol/group/urltest.go` | `Start(stage, scope)` апстрима; наши поля группы (019/020) — в ветке `StartStateStart` |
| `protocol/wireguard/endpoint.go` | наш `Close()` (020/030/070/097/106) сохранён и регистрируется `scope.Add(w.Close)` на `Initialize` до ленивой ветки; апстримные `scope.Add(endpoint.Close)` и сброс `started` не нужны — `Close` делает то и другое |
| `route/router.go` | форма апстрима; остановка idle-тика (020) — `scope.Add` на `PostStart` перед `startIdleSuspend` |
| `go.sum` | наш + строки двух новых модулей |

**Автослияние.** У 11 файлов, где правили и мы, и апстрим, число строк нашей дельты к апстриму до и после мержа совпало; правок, опирающихся на `Close`/`Start`, среди них нет. Файлы без нашей дельты, которые git слил сам, сверены с `upstream/stable`; `service/ccm/service.go` (задвоенный метод `References`) и `service/usbip/client.go` приведены к апстримным.

**Мерж rc.2** (`8a0eefcb5`): один содержательный конфликт — `protocol/group/urltest.go`, где rc.2 заменил `passiveCheck` на `failover` (SPEC 116) в старой форме `Start()`; взята форма `Start(stage, scope)`, поле — `failover`. Поиск типов на старом жизненном цикле по коду rc.2 новых случаев не дал.

**Мерж трёх коммитов** (`299223f81`): конфликт только в `go.sum` (строк замещённого `sing-tun` у нас нет — `go mod tidy`); `go list -m` — все четыре модуля на `./submodules/*`.

### §3. lx-код на новом жизненном цикле

Компилятор ловит только сигнатуры. Вторая, тихая часть: апстримные менеджеры стартуют и закрывают **только** `adapter.Lifecycle` — outbound со старым `Start() error` или одним `Close()` больше не стартовал бы и не закрывался. Поиск по типам с `DialContext` и `Close` без новой `Start` нашёл два таких outbound'а.

| Компонент | Было | Стало |
|---|---|---|
| `protocol/chain.Chain` | `Start()`, `Close()` (через `LegacyStart`) | `Start(stage, scope)`: `Initialize` → `scope.Add(c.Close)`, `Start` → прежний `start()` |
| `protocol/masque.Outbound` | только `Close()` | `Start(stage, scope)` регистрирует `Close` |
| звено chain (`clone.go`) | `LegacyStart` по стадиям + `common.Close` | собственный `adapter.Scope` на звено: старт через `scope.Start`, закрытие — `scope.Close`; узел без `Lifecycle` закрывается напрямую |
| `common/dnstrack.Manager` | `Start(stage)` + `Close` | `scope.Add(m.Close)` на `Initialize` |
| `dns/transport/group.Transport` | `Start(stage)` | новая сигнатура, `Close` — no-op |
| `GetURLViaOutbound` (daemon) | `certificate.Store.Close` | шаблон libbox `NewHTTPClient`: `store.Start(Initialize, scope)` + `scope.Close` |

Тесты переведены на `Start(stage, scope)`; стенд chain стартует менеджеры через `adapter.Scope`.

### §4. Найдено, не чинится

- **Апстрим: `close service/api[0]: use of closed network connection`** при каждой остановке с `services: [{type: api}]` — `service/api` регистрирует в scope и `httpServer.Close` (закрывает listener), и `listener.Close`. Воспроизводится на чистом `upstream/stable`. Одна ERROR-строка при остановке, на работу не влияет. `service/api` у нас без дельты — не трогаем.

### §5. Проверки

- `go build ./...` без тегов; полный `LX_TAGS` и `LX_TAGS`+`with_lx_idle_suspend` — darwin; `GOOS=linux`, `GOOS=windows` (`cmd/sing-box` + libbox); `GOOS=android` libbox (теги без naive/purego/clash_api).
- `go vet` с полными тегами и без — чисто (кроме старых `unsafe.Pointer`).
- `go test` с `LX_TAGS`+`with_lx_idle_suspend`: `.`, `adapter/...`, `route/...`, `dns/...`, `protocol/...`, `transport/...`, `common/...`, `daemon`, `experimental/...`, `lxd/...`, `cmd/sing-box`; `-race` — `.`, `adapter/...`, `route`, `protocol/{wireguard,group,chain}`, `transport/wireguard`, `daemon`, `dns/transport/group`.
- Стенды `lx-test/{chain,initerr,startclose,zombie}`; `sing-box check` по 9 конфигам `lx-test/config`.
- Живой прогон: серверный AWG-конфиг (SPEC 114) + клиент, `api peers` показывает хендшейк, оба процесса останавливаются по SIGTERM за 0,03 с.
- `make -f Makefile.lx lx-check` — релизный бинарь, 9 конфигов.
- Стенд жизненного цикла на бинаре с `with_lx_idle_suspend` (AWG-сервер на три пира; клиент: три ленивых WG-узла, urltest, selector, `lx.wg` с `idle_suspend 10s`, `idle_teardown 20s`, `build_max 2`): `never_built` → сборка пробой urltest → `asleep` → `torn_down` → пробуждение и пересборка дайлом, переключение selector на несобранный узел, три цикла старт/стоп (0,1–0,33 с). `lx idle`-строки — в ожидаемом порядке, ошибок, кроме §4, нет.
- `TestGroupStateSnapshotV3` (`dns/transport/group`) однажды упал в полном прогоне. Тест гонкой сравнивает участников с задержкой 1 мс и 8 мс; под нагрузкой процессора падает 10/200 на `lx` до мержа и 7/200 после — нестабильность теста, не регрессия синка.
- Повтор после мержа rc.2 и трёх коммитов (`299223f81`): сборка darwin/linux/windows/android-libbox, `go test` с `LX_TAGS`, с `LX_TAGS`+`with_lx_idle_suspend` и без тегов, `-race` (+`protocol/tailscale`), `lx-check`, стенд жизненного цикла (остановки 0,03–0,05 с) — зелёные. Одно падение `TestPostDeathFanSuccessMintsNoWin` (`dns/transport/group`) в полном прогоне: тест ждёт ответ 60-мс участника `time.Sleep(60ms)`; под нагрузкой 200/200 на обоих деревьях — редкая нестабильность того же класса, что `8e501e0fd` закрыл для тестов выбора, к синку не относится.

### §6. Осталось

- Прогон на устройстве по раннбуку §1.4 (старт/стоп ×3, сон и пробуждение WG, смена сети): жизненный цикл — то, что юниты покрывают хуже всего.

---

<a id="sync-109"></a>

## 109 — v1.14.2 + 15

Мерж `741d5ffa1`, 2026-09-28; выпуск `v1.14.2-lx.8`. Бывшая задача `SPECS/TASKS/109-UPSTREAM_SYNC_1_14_2_PLUS_15`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` (v1.14.2 + 15 коммитов, без нового тега) в `lx` по раннбуку |
| Статус | D (done) — 2026-09-28: мерж `741d5ffa1` в дереве, дрейф 0; сборка без тегов, с `with_lx_command` и с полным `LX_TAGS`+`with_lx_idle_suspend`, тесты затронутых пакетов, стенды `lx-test`, `lx-check` (9 конфигов); dry run `lx-release.yml` перед тегом; выпуск в v1.14.2-lx.8; на устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| База | до: `4a2eb44ee` (v1.14.2-lx.7, merge-base `af6e64c3b` = v1.14.2); после: `upstream/stable` = `a781ae655` = v1.14.2 + 15 |
| Связано | [102](#sync-102) (предыдущий синк), [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) (снят), [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) (семантика флага изменилась), [019](../019-URLTEST/HISTORY.md#task-019) (пул `round_robin`), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) |

Решение владельца 2026-09-28, после среза lx.7: «делай синк 15 коммитов stable и всех вложенных
пакетов». Синк откладывался в lx.5, lx.6 и lx.7.

### §1. Что принёс апстрим

| Коммит | Суть | Наши файлы |
|---|---|---|
| `a8fbf4b07`, `7086db1ad` | Управление простаивающими соединениями. Новая служба `route.ReferenceManager` обходит правила, DNS-правила, endpoint'ы, inbound'ы, службы и выбранные узлы групп; outbound'ам и DNS-транспортам, на которые никто не ссылается, ставит `SetKeepIdleConnections(false)`, DNS-транспорты без этого интерфейса сбрасывает. Интерфейсы `adapter.IdleConnectionKeeper`, `adapter.Referrer`, `adapter.V2RayMultiplexClientTransport`; `Box.CloseIdleConnections()` | `box.go`, `adapter/outbound/manager.go`, `daemon/instance.go`, `protocol/group/*`, `protocol/{vless,vmess,trojan,tuic,anytls,tailscale}`, `dns/transport_adapter.go` |
| `07cc8fd1b`, `a781ae655` | libbox: `Pause` на Android и iOS закрывает простаивающие соединения; `Wake` снимает паузу только на Android; на iOS пауза снимается по состоянию экрана через новый `WakeNow`. Вне Android/iOS `Pause` ничего не делает. Новые методы `WakeNow`, `RecordScreenState`, `RecordLockState` | `experimental/libbox/command_server.go` |
| `9f081758e` | `UDPFragmentDefault = true` теперь ставит сокет-опцию явно (`IP_PMTUDISC_DONT`, на darwin `IP_DONTFRAG = 0`); раньше означал «не ставить ничего». hysteria, hysteria2 и tuic флаг больше не выставляют. `sing` 5f9aad7def20 | `common/dialer/default.go`, `common/listener/listener_udp.go` — дельты нет |
| `0ed951aa0` | `interrupt.Group`: нижележащий `Close` вынесен из-под мьютекса | `common/interrupt/*` — тот же фикс, что наш 084 |
| `cbab5e92d` | GSO на TUN включается по `PreMatchFlow`, а не по списку сетей endpoint'а | `protocol/tun/inbound.go` — дельты нет |
| `4537a1ac0` | Системный TUN openvpn/openconnect не останавливает чтение на ошибке записи | дельты нет |
| `5bc47e648` | Локальный DNS учитывает глобальные серверы systemd-resolved | дельты нет |
| `7a9b35fb6`, `ad7d13845`, `8c525aa56`, `53165d3c2`, `ae303df43` | Power-отчёты, метаданные платформы, дамп heap и горутин, лог сетевого пути | `daemon/started_service.go`, `experimental/libbox/{log,report}.go`, `transport/wireguard/endpoint.go` |
| `a23d5f9ef` | Документация | — |

Модули: `sing` → 5f9aad7def20, `sing-mux` → v0.3.9-0.20260927144857, `sing-quic` → 8601a428f4db,
`sing-snell` → bc5a12ac736f.

### §2. Сабмодули

Пины `upstream/stable` для всех четырёх форков не менялись: `wireguard-go` v0.0.7, `sing-tun`
ddaa4ca25e3b, `gvisor` 20260727.0-sing-box-mod.1, `utls` v1.8.7. Наши ветки пины содержат, дельта
`sing-tun` — два файла SPEC 040, `utls` — три коммита поверх тега. Работы в сабмодулях нет.
Новые коммиты в `sagernet/dev` форков `wireguard-go` и `sing-tun` относятся к линии 1.15 и не
берутся.

### §3. Ритуал

1. **Ядро**: `git merge upstream/stable` → 4 конфликта.

   | Файл | Разрешение |
   |---|---|
   | `common/interrupt/group.go` | форма апстрима; вместе с `conn.go` файл побайтно равен апстримному. `NewSingPacketConn` и `SingPacketConn` — действующий хотфикс 064 — вынесены в `sing_packet_conn_lx.go` |
   | `dns/transport_adapter.go` | оба поля: `references` апстрима и наш `outboundTag` (SPEC 018) |
   | `protocol/group/urltest.go` | обе стороны: `References` и `NotifyUpdated` апстрима; наши `Pool`, `Mode`, выбор с учётом штрафов (SPEC 054), сброс достижимости (SPEC 020) |
   | `go.sum` | сторона апстрима + `go mod tidy` (ушли 8 строк модулей под `replace`) |

2. **Сверка `go list -m`**: четыре модуля резолвятся в `./submodules/<name>`.
3. **Сверка автослияния**: для 19 файлов, которые правил апстрим и в которых есть наша дельта,
   набор строк нашей дельты до мержа и после совпал (сравнение `git diff` к базе и к `stable` по
   отсортированным «+/−» строкам). Отличие одно — `urltest.go`, правки из п. 1 и §4.
   Счётчик `lx`-маркеров по файлам сошёлся.
4. **Сборка и тесты**: `go build ./...`; `go build -tags with_lx_command ./...`; сборка с полным
   `LX_TAGS`+`with_lx_idle_suspend`; `go test` без тегов (`.`, `route`, `common/{interrupt,dialer,httpclient}`,
   `adapter`, `dns`, `option`, `protocol/{group,wireguard}`, `transport/wireguard`, `daemon`) и с
   полными тегами (те же плюс `protocol/{masque,chain,vless}`, `transport/{masque,v2rayxhttp}`,
   `experimental/libbox`, `common/tls`, `lxd`); стенды `lx-test/{chain,initerr,startclose,zombie}`;
   `make -f Makefile.lx lx-check`; `gofmt -l` пуст.
5. **§2a**: Go 1.26.8, cronet, `upstream.version` = 1.14.2 совпадают со stable; `.github` и
   скрипты тулчейна апстрим не менял. `require` равен stable. Версии четырёх модулей сменились —
   перед тегом прогнан dry run `lx-release.yml` (раннбук §2b).

### §4. Адаптация нашей дельты

| Что | Почему | Где |
|---|---|---|
| Группа `round_robin` отдаёт в `References()` все занятые слоты пула | Апстримный `References()` называет только выбранный узел. В `round_robin` диалится каждый слот, и остальные узлы пула считались бы неиспользуемыми: их простаивающие соединения закрывались бы после каждого использования | `poolReferences` в `urltest_balance_lx.go`, одна строка в `urltest.go` (`bd0b66934`) |
| Хотфикс 084 снят | Апстрим вынес `Close` из-под мьютекса тем же способом; нашего кода от 084 в `group.go` и `conn.go` не осталось | `common/interrupt/` |
| `SingPacketConn` вынесен в свой файл | Это часть хотфикса 064 (регистрация входящего UDP-соединения в `selector`), он действует и используется в `selector.go`. Перенос поведения не меняет; уходит при переходе на 1.15 | `common/interrupt/sing_packet_conn_lx.go` |
| `TestLazyStateTransitions` читает часы сна на тик позже | Упал один раз при прогоне под нагрузкой: `SleepSince` — прошедшее время и в момент усыпления бывает нулём. К мержу отношения не имеет | `1286271a7` |

### §5. За чем следить

- **SPEC 028 на Linux и Android начал действовать.** До этого мержа `UDPFragmentDefault = true` у
  `wireguard`-endpoint и `masque`-outbound на этих ОС не снимал DF: опция не ставилась, а ядро по
  умолчанию (`IP_PMTUDISC_WANT`) выставляет DF само. Теперь фрагментация разрешена явно. Наш юнит
  проверяет только отсутствие `PMTUDISC_DO` и разницы не видел.
- **`masque` по h3 остался с разрешённой фрагментацией**, тогда как апстрим у своих QUIC-протоколов
  (hysteria, hysteria2, tuic) флаг убрал. Оставлено по смыслу SPEC 028 (вложенные туннели).
  Проверить на устройстве: туннель WARP по h3 на мобильной сети и WG/AWG поверх `masque`.
- **XHTTP с `xmux` вне нового учёта.** Транспорт не реализует `IdleConnectionKeeper` и
  `V2RayMultiplexClientTransport`: пул `xmux` живёт по своим правилам, как до мержа. Закрытие
  простаивающих соединений на паузе устройства его не касается.
- **`chain`** отдаёт хопы через `Dependencies()` — обходится `ReferenceManager` как обычный
  outbound. Звенья — рантайм-экземпляры вне менеджера, до них учёт не доходит.
- **Группа DNS** (013) отдаёт участников через `Dependencies()` транспорта — участники считаются
  используемыми, пока используется группа.
- **Аварийный режим SPEC 054** диалит узел мимо кеша выбранного; такой узел в `References()` не
  попадает, его простаивающие соединения закроются после использования. Поведение корректное,
  цена — повторный хендшейк.
- **libbox `Pause`/`Wake`**: на Android семантика прежняя плюс закрытие простаивающих соединений.
  iOS-клиент должен звать `WakeNow` по включению экрана — для LxBox на Android не требуется.
- **`common/interrupt/group.go`, `conn.go`** теперь без нашей дельты: при следующем синке брать
  сторону апстрима.

### §6. Критерии приёмки

| # | Критерий | Результат |
|---|---|---|
| 1 | Дрейф от `upstream/stable` = 0 (merge-base == tip `a781ae655`) | ✅ |
| 2 | `require` в `go.mod` равен stable; четыре `replace` на форк-сабмодули на месте | ✅ |
| 3 | Сборка и тесты по §3 п. 4 | ✅ |
| 4 | Набор строк нашей дельты в автослитых файлах не изменился | ✅ |
| 5 | Пул `round_robin` в `References()` | ✅ `TestPoolReferences` |
| 6 | Прогон на устройстве: смена сети, пауза и пробуждение, вложенные туннели, `masque` h3 | не проводился |
| 7 | Выпуск | v1.14.2-lx.8 |

---

<a id="sync-102"></a>

## 102 — v1.14.2

Мерж `bfb3a73c9`, 2026-09-24; выпуск `v1.14.2-lx.1`. Бывшая задача `SPECS/TASKS/102-UPSTREAM_SYNC_1_14_2`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.2 в `lx` по раннбуку; форк-сабмодуль `sing-tun` синхронизирован первым |
| Статус | D (done) — мерж `bfb3a73c9` в дереве, дрейф 0, `upstream.version` → 1.14.2 (`8d2d71de6`); сборка без тегов и с полным `LX_TAGS`+`with_lx_idle_suspend`, тесты затронутых пакетов и стенды `lx-test`, `lx-check` по всем конфигам; выпуск в `v1.14.2-lx.1`; прогон на устройстве (§1.4) — при перепине LxBox; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| База | до: `1c27561a6` (v1.14.1-lx.13, merge-base `0d91c4547` = v1.14.1 + 34); после: `upstream/stable` = `af6e64c3b` = тег **v1.14.2** |
| Связано | [095](#sync-095) (предыдущий синк, тот же ритуал), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (дельта форка sing-tun), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) (шов в `route/network.go`) |

Решение владельца 2026-09-24 (после среза lx.13): «дрейф устранить». На срезе lx.13 `upstream/stable`
был впереди на 7 коммитов и тег v1.14.2.

### §1. Что принёс апстрим

| Коммит | Суть | Наши файлы |
|---|---|---|
| `4abede8ce`, `111ecb348` | Network reset: сброс сети не на каждом старте, а по фактической смене интерфейса (`networkResetPending`, диспетчер под `interfaceUpdateAccess`); `sing-tun` ddaa4ca25e3b убирает purge TCP-NAT из `ResetNetwork` | `route/network.go` — автослияние, швы SPEC 047 и chain (SPEC 073) на месте |
| `6b6c20a24` | `service/resolved`: `interfaceName` вместо `getLink` в резолв-методах, `mDNS.ReverseAddr`, `Exchange` без inbound-метаданных, `deleteCallback` в `RevertLink` | конфликт ×2 — взята форма апстрима (нашей дельты в пакете нет; наша сторона была testing-формой тех же фиксов из 095) |
| `17c52d03b`, `e6a1a3073` | hysteria2: realm STUN через default domain resolver; port hopping не уходит на другой резолвнутый адрес; `sing-quic` 6a3a24d65b99 | `option/hysteria2.go`, `protocol/hysteria2/*`, `go.mod` |
| `83aec4222` | hijack-dns: `ReportConnHandshakeSuccess` / `ReportPacketConnHandshakeSuccess` до обработки | `route/dns.go` — автослияние, шов SPEC 046 не задет |
| — | `adapter.DNSQueryOptionsFrom` удалён | у нас не используется |
| `af6e64c3b` | Bump version 1.14.2; пины `clients/*` | `upstream.version` → 1.14.2 |

`common/dialer/dialer.go` переписан апстримом (126 строк), нашей дельты там нет — автослияние.
`box.go`: перенос регистрации `ConnectionManager` перед `NetworkManager` у нас уже был (095 взял testing-форму), автослияние пустое.

### §2. Ритуал

1. **Сабмодуль первым** (раннбук §1): `submodules/sing-tun` — merge `ddaa4ca25e3b` (3 коммита: auto route IPv6 rules, default interface monitor, system stack network reset) в ветку `lx` форка → `59bb103`; один конфликт `monitor_shared.go` (`interfaceNetworks`: наша сторона = форма 3e03774, апстрим переписал) — взята форма апстрима. Дельта форка после мержа = только `stack_system.go` + `stack_system_selfheal_test.go` (SPEC 040). `go build`/`go test` сабмодуля зелёные; запушен в fork-remote ДО ядра.
2. **Ядро**: `git merge upstream/stable` → 4 конфликта: `go.mod` (наша сторона + два бампа `require`: `sing-quic`, `sing-tun` = строка пина сабмодуля; четыре `replace` на месте), `go.sum` (сторона апстрима + `go mod tidy`; дифф к нашему — только пара строк `sing-quic`), `service/resolved/resolve1.go`, `transport.go` (форма апстрима).
3. **Сверка `go list -m`**: все четыре модуля резолвятся в `./submodules/<name>`.
4. **Сборка/тесты**: `go build ./...`; `go build -tags LX_TAGS,with_lx_idle_suspend ./...`; `go test` `.`, `route`, `service/resolved`, `protocol/hysteria2`, `common/dialer`, `adapter`, `dns`, `option`, `protocol/wireguard`, `transport/wireguard` без тегов и `.`, `route`, `daemon`, `protocol/wireguard`, `experimental/libbox`, `common/tls` с полными тегами (страж utls-форка зелёный); `make -f Makefile.lx lx-check` (9 конфигов); стенды `lx-test/{chain,initerr,startclose,zombie}`; `gofmt -l` пуст.
5. **§2a**: Go-тулчейн и CI-скрипты апстрим не менял (диффа в `.github`/скриптах нет) → dry run не требуется.

### §3. За чем следить

- `route/network.go`: апстрим перенёс регистрацию колбэка монитора в `StartStateInitialize` и первый диспатч под `interfaceUpdateAccess` в `StartStateStart`; наш `started`-флаг (0df95da5a) и nil-guard SPEC 047 в `InterfaceUpdated`-пути остались. Прогон смены сети на устройстве — при перепине LxBox.
- `service/resolved` — линия «stable бэкпортит то, что в testing» (память): дельты форка в пакете нет, при следующем синке брать сторону апстрима не глядя.

### §4. Критерии приёмки

1. Дрейф от `upstream/stable` = 0 (merge-base == tip). ✅
2. Сборка и тесты по §2 п. 4. ✅
3. `upstream.version` = 1.14.2; линия релизов — `v1.14.2-lx.N` с N=1. ✅
4. Выпущено в `v1.14.2-lx.1` с релиз-нотами; прогон §1.4 на устройстве — за приложениями.

---

<a id="sync-095"></a>

## 095 — v1.14.1 + 34

Мерж `1bcec4bc5`, 2026-09-24; выпуск `v1.14.1-lx.10`. Бывшая задача `SPECS/TASKS/095-UPSTREAM_SYNC_1_14_1_PLUS_34`, разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` в `lx` по раннбуку, с re-graft двух форк-сабмодулей |
| Статус | D (done) — мерж в дереве, конфликты разобраны, сборка в обоих наборах тегов, vet и тесты как в CI; прогон на эмуляторе по раннбуку §1.4 выполнен 2026-09-24 стороной приложений, регрессий нет (§4); выпущено в `v1.14.1-lx.10` (stable, все 12 джоб lx-release зелёные) |
| Ветка | `lx` |
| База | до: `a7aec0ab3` (v1.14.1-lx.9, merge-base `1ac1a339c` = v1.14.1); после: `upstream/stable` = `fe401b3f2` (v1.14.1 + 34) |
| Связано | [051](#sync-051) (прошлый большой синк и его уроки), [082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md), [094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) |

Решение владельца 2026-09-24: дрейф устраняется по протоколу до следующего релиза. На момент среза lx.9 `upstream/stable` был впереди на 34 коммита с бампами `sing` v0.9.6, `sing-mux` v0.3.8, `bbolt`, `asc-go` и двух форк-сабмодулей: `wireguard-go` v0.0.7 и `sing-tun` v0.9.6-0.20260923054523-3e03774a6a62.

---

### §1. Форк-сабмодули (раннбук §1, до мержа ядра)

#### §1.1. wireguard-go → v0.0.7 (re-graft, ветка `lx-awg2-v007`)

До v0.0.7 апстримной ленте от нашей базы (`c6c8a83`) не хватало трёх коммитов; два из них мы уже несли черри-пиками (`8bd032a` I/O activity callbacks — patch-id совпал; `abd9348` darwin reopen — тот же патч в другом контексте), третий — `7aa7121` «Register the endpoint resolver on the device instead of the peer», смена API, которую требует апстримный фикс ядра `96b004bab` («Fix initial WireGuard handshake for domain peers»). Десять lx-коммитов (AWG2/AWG3 обфускация, SPEC 026, 041, 069, 080, 081) перенесены на v0.0.7 целиком, черри-пики отброшены как уже содержащиеся.

Конфликты: `conn/msgx_darwin.go` (v0.0.7 снял `receiveSingle`, на который ложился гейт SPEC 026 — взята сторона апстрима) и `device/peer.go` (снят `Peer.SetEndpointResolver`, наши `sameDestination`/`noteUDPWindow` оставлены). При первом разрешении гейт `hasReserved()` на darwin-батч-пути потерялся, старое дерево его имело — восстановлен отдельным коммитом `d3a0e26`. `go vet` и тесты `conn`/`device` зелёные.

#### §1.2. sing-tun → 3e03774a6a62 (обычный merge)

Пин — осиротевший коммит: апстрим переписал ветку `dev` после того, как sing-box его запинил, в ветках его нет, GitHub отдаёт только по полному SHA. Пять коммитов после v0.9.3, три правят `stack_system.go` (укрепление циклов чтения TUN: `ReadRetry`, выход по неустранимой ошибке, отказ от purge TCP NAT на сбросе сети). Слились без конфликтов, наша дельта к пину — по-прежнему только `stack_system.go` + тест SPEC 040; self-heal-тест зелёный. **Условие снятия SPEC 040 не выполнено**: апстрим укрепил чтение из TUN, а не acceptLoop TCP-форвардера.

gvisor и utls не менялись.

### §2. Мерж ядра: конфликты и как разрешены

| Файл | Апстрим | Наш шов | Решение |
|---|---|---|---|
| `go.mod` / `go.sum` | бампы `asc-go`, `bbolt`, `sing`, `sing-mux`, `sing-tun`, `wireguard-go` | четыре `replace` на форк-сабмодули | `require` апстрима, `replace` наши; `go mod tidy`; `go list -m` по всем четырём → `./submodules/*` |
| `common/interrupt/conn.go` | поле `NetPacketConn`, `Close` по-прежнему под замком (`defer Unlock`) | SPEC 084: снять запись под замком, закрыть после | оставлен SPEC 084, взято переименование поля; регистр HOTFIXES без изменений |
| `dns/client.go` | новая дедупликация: ключ `(cacheKey, timeout)`, `chan`, цикл ожидания, `ExchangeAsync` в режиме ожидания уходит в горутину («Respect DNS query timeouts during deduplication») | наш `exchangePending`/`waitAsync` (асинхронное ожидание) + SPEC 018/035/022 | взят апстримный файл целиком, поверх наложены только аддитивные lx-куски: `transport` в лог-вызовах, `emitFailedQuery` (loopback, rejected, rejected cached, ошибка обмена — в `Exchange` и в `finish` у `ExchangeAsync`), хук группы SPEC 035, fresh-hit в `questionCache` (SPEC 022 #3). Наш `exchangePending` снят: апстримная схема тоже не блокирует вызывающего |
| `experimental/libbox/command_client.go` | обработчики стримов получают `(client, ctx)` («Fix command client cancellation during connection») | `case CommandDNS` (SPEC 018) | `handleDNSStream(client, ctx)` в той же форме |
| `route/network.go` | `startedCtx`/`startedCancel`, колбэк интерфейса регистрируется только в `Start`, `resetRunAccess` («Bind network reset dispatch to manager lifecycle») | `started atomic.Bool` (гонка колбэка до старта) + nil-гейт SPEC 047 в `ResetNetwork` | флаг `started` снят — апстрим убрал причину (колбэка до `Start` больше нет); nil-гейт SPEC 047 и блок SPEC 073 оставлены |

Автослитые файлы со швами проверены счётчиком lx-строк до/после мержа: расхождения только осознанные (см. выше). `transport/wireguard/endpoint.go` получил апстримный `SetEndpointResolverFunc` поверх наших SPEC 020/041/069/070/071 без конфликтов.

### §3. Что апстрим закрыл из нашего

- **SPEC 082, частично.** `sing` v0.9.6 ввёл `baderror.WrapH2`: «stream error:» → непрозрачный `protocolError`, «response body closed» → `net.ErrClosed`; апстрим применяет его в `v2rayhttp/conn.go` и `v2raygrpclite/conn.go` (`18b031701`). Наши `HideStreamError`-обёртки в этих двух апстримных файлах сняты, файлы снова равны апстриму. `protocolError` намеренно оставляет `Unwrap`, но x/net ловит `StreamError` прямым утверждением типа (`err.(StreamError)` в обеих точках `readLoop`), поэтому спина нет; стражи `stream_error_test.go` в обоих пакетах переведены с `errors.As` на проверку конкретного типа и остаются на случай отката апстрима к голой ошибке. В форк-нативном `v2rayxhttp` `HideStreamError` и гейт SPEC 094 остаются: апстрим xhttp не трогает, а наш гейт точнее (таймаут остаётся таймаутом).
- **SPEC 047, часть про гонку.** Флаг `started` больше не нужен; nil-гейт в `ResetNetwork` остаётся (RPC до `Start` по-прежнему возможен).
- **Апстримный аналог SPEC 077** (`9be5fcf4e`, dial-контексты при живых соединениях) касается `httpclient`, `cloudflare`, gRPC-клиентов и `urltest.go`; наш контракт в `v2rayxhttp` он не затрагивает.
- **`96b004bab` Fix initial WireGuard handshake for domain peers** — резолвер теперь регистрируется на устройстве до `IpcSet`; это и есть причина re-graft wireguard-go.

### §4. Проверка

- `go build ./...` без тегов и с полным `LX_TAGS`; `go vet` lx-пакетов и `go test -race` для `lxd`, `cmd/sing-box`, `dns`, `common/interrupt`, `experimental/libbox`, `route`, `transport/v2rayxhttp`, `transport/v2rayhttp`, `transport/v2raygrpclite`, `common/tls` (страж utls), `transport/wireguard`, `protocol/wireguard`, `protocol/group`, `common/dnstrack`; стенды `lx-test`; `lx-build` + `check`.
- Раннбук §1.4: после смены сабмодулей обязателен живой прогон (туннель, DNS, URL-тест, WG/AWG-узлы, несколько раз подряд) — до тега, на эмуляторе стороны приложений. **Выполнено 2026-09-24** (AVD Android 14 arm64, AAR из dry-run `35963586885`, версия в бинаре `lx.10-dryrun`): три цикла по 8 узлам (AWG3.1 и AWG2 с доменными пирами, xhttp REALITY ×2, vless tcp ×2, IP-пир AWG3), `tun0` снимается чисто. Апстримный фикс хендшейка доменных пиров подтверждён: `handshake did not complete after 5 seconds, retrying` у целевых узлов 0 во всех циклах, переключение на доменный пир 1,14 с и urltest 1307 мс против 5,4–5,7 с на lx.8/lx.9. Счётчики SPEC 094 (`response body closed`, `xmux: evicted`, `cause=failing`) — 0 по всем 21 логам. ERROR только стендовые (UDP GSO виртуальной NIC, таймаут Google-push, IPv6 выключен). javap AAR lx.9↔lx.10: одна аддитивная строка `Libbox.hasTunInbound(String)`, удалений нет.

### §5. За чем следить

- `submodules/wireguard-go`: ветка `lx-awg2-v007`; следующий бамп — снова re-graft, не черри-пик (§1.2 раннбука). Гейт `hasReserved()` в `conn/msgx_darwin.go` проверять глазами при каждом переносе.
- `submodules/sing-tun`: пин ядра может снова оказаться осиротевшим коммитом — забирать `git fetch sagernet <полный SHA>`.
- `dns/client.go`: наши вставки только аддитивные; при следующей апстримной перестройке дедупликации переносить их тем же списком из §2.

---

<a id="sync-051"></a>

## 051 — `upstream/testing`, 235 коммитов

Мерж `f56680e0d`, дрейф сабмодулей закрыт `a4da5d10f`, 2026-08-05; выпуск `v1.14.0-lx.20-rc.5`, сабмодули — `rc.6`. Исходный текст этой задачи: до 2026-12-08 она описывала только этот мерж.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — плановая синхронизация с апстримом |
| Статус | D (done) — мерж выполнен (`f56680e0d`); дрейф сабмодулей закрыт перепрививкой на полную апстрим-ленту (`a4da5d10f`, rc.6) после того, как выборочный cherry-pick сломал rc.5; device-прогона (R4) не было; мерж в поле с `v1.14.0-lx.20-rc.5` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Base | `43c3d89f1` (v1.14.0-lx.20-rc.4) |
| Страховка | ветка `backup-pre-merge-235` на `d1c2f3e21` |

### Why

На момент среза `v1.14.0-lx.20-rc.4` дрейф от `upstream/testing` — **235 коммитов**
(merge-base `c9e81856e` против tip `d1e283be4`). Правило форка требует мержить
апстрим перед релизным тегом; здесь это сознательно отложено, потому что пробный
прогон показал масштаб, несовместимый с «правкой перед тегом».

Отложено — не значит отменено: чем дольше копится дрейф, тем дороже каждый
следующий мерж, и тем выше риск, что наш патч тихо разойдётся с новой логикой
апстрима.

### Фактура разведки (пробный `git merge --no-commit`, откачен)

**65 конфликтных файлов.** Категории, по убыванию риска:

| Категория | Файлы | Чем опасно |
|---|---|---|
| Инфраструктура сборки | `go.mod`, `go.sum`, `.gitmodules`, подмодули `clients/android`, `clients/apple`, `clients/desktop` | Ошибка = не собирается ничего |
| Генерённые protobuf | `daemon/*.pb.go` (4), `experimental/boxdd/*.pb.go` (2), `daemon/started_service.proto` | Правятся **не руками**, а `make -f Makefile.lx lx-proto`; ручное слияние молча разойдётся с контрактом SPEC 014/015 |
| Наши SPEC-зоны | `route/dns.go` (046), `route/router.go`, `route/route.go`, `box.go` (030), `experimental/libbox/*` (017/018/037/039), `transport/wireguard/*` + `protocol/wireguard/endpoint.go` (041), `protocol/group/urltest.go` (019/020/050), `option/*` | Здесь живут патчи с условиями снятия — каждый сверять индивидуально по реестру HOTFIXES |
| Прочее | `protocol/tailscale/*`, `protocol/hysteria2/*`, `dns/*`, `service/api/server.go`, доки, схема | Обычное слияние |

**Темы дрейфа** (по префиксам сообщений): platform 14, tailscale 13, dns 10,
boxdd 7, release 6, daemon 4, wg/wireguard 3, windivert 2.

**Зона 050 чиста.** Проверено через merge-base (не через `git diff HEAD upstream` —
он показывает нашу дельту наоборот, см. [[upstream-drift-check-use-merge-base]]):

- `transport/v2rayxhttp/conn.go` — 0 коммитов апстрима;
- `protocol/vless/outbound.go`, `protocol/vless/lx_encryption.go` — 0;
- `protocol/group/urltest.go` — 4 коммита, но все про другое (`InterfaceUpdated`,
  переименование `NewConnectionEx`→`NewConnection`) и все уже влиты к нам.
  `URLTestGroup.Close`, `testNodes`, `batch`, `g.ctx` апстрим не трогал.

Отдельно сверены два коммита с названиями, задевающими нашу тему:
`eaa738d08 Fix inconsistent URLTest results` (5 строк в `adapter/outbound.go`) и
`90bc53e64 daemon: Improve URLTest` (правит `daemon`) — оба про другое,
апстримный `Close()` по-прежнему не отменяет идущий прогон.

### Требования

**R1. Ни один наш патч не теряется молча.** Для каждой записи реестра
[HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) после мержа проверено: патч
на месте либо снят осознанно (апстрим починил то же самое) с отметкой в реестре.

**R2. Protobuf регенерирован, а не слит руками.** `make -f Makefile.lx lx-proto`;
диффы вне SPEC-014/015-контракта отсутствуют.

**R3. Сборка на полном наборе тегов.** `make -f Makefile.lx lx-check` зелёный,
`go test ./...` без тегов зелёный, AAR собирается.

**R4. Device-прогон.** После мержа — проверка на устройстве: туннель
поднимается, DNS ходит, URL-тест меряет, WG/AWG-узлы живы. Мерж такого объёма
без живой проверки не считается завершённым.

### Границы

- Не тянуть в этот мерж новые фичи форка — только синхронизация.
- Подмодули (`gvisor`, `sing-tun`, `wireguard-go`) — отдельная сверка: встречный
  бамп на мерже уводит `replace` и **молча снимает** наш патч (см. запись 048 в
  реестре HOTFIXES).
- Порядок: мерж → сборка → gofmt/lx-check → device → и только потом тег.

### Результат мержа (`f56680e0d`)

Все 65 конфликтов разрешены; `merge-base == tip upstream/testing` — дрейфа
больше нет.

#### Главный урок: опаснее конфликтов оказалось АВТОслияние

Три поломки git сделал **без конфликта**, молча склеив обе стороны. Именно они,
а не 65 явных конфликтов, едва не уехали в релиз:

| Файл | Что сломалось | Симптом |
|---|---|---|
| `adapter/outbound.go` | потерялся импорт `time`, нужный нашему `IdleSuspendable` | не компилируется |
| `dns/client_log.go` | `logRefreshedResponse` задвоился (наша версия с `transport` + апстримовая) | `redeclared in this block` |
| `transport/wireguard/endpoint.go` | после нашего nil-guard остался апстримовый `return e.tunDevice.Close()` | nil-паника в `TestPortAddressesSurviveTeardown` (SPEC 020 level 3) |

Вывод для следующего мержа: список конфликтных файлов — **не** список зон риска.
Проверять надо сборкой и тестами под всеми тегами, а не только глазами по
конфликтам.

#### Вторая ловушка: «нет lx-маркера» ≠ «файл не наш»

27 файлов были отнесены к «безопасно брать апстримовые» по отсутствию маркеров.
Критерий сработал, но проверять его надо **по авторству коммитов**
(`git log --author` от merge-base), а не по маркерам: `adapter/outbound.go`
маркеров не имел, зато нёс наш интерфейс — и был сломан именно там.

#### Адаптация к новым API апстрима

- **quic-go v0.61** убрал `http3.ParseCapsule` в пользу stateful
  `CapsuleParser`: `transport/masque/connectip` (SPEC 021) и его тест переведены
  на `NewCapsuleParser().Next()`. `CapsuleReader` реализует `quicvarint.Reader`,
  поэтому наши `parse*Capsule` не тронуты.
- **`allowedIPs.LookupFromPacket`** — апстрим зовёт метод, которого нет в базе
  нашего AWG-форка `wireguard-go`. С nil-хуком (`peerByIPPacketFunc`) и nil-пакетом
  функция сводится к lookup по dst-адресу, что и делает наш `Lookup(ip []byte)`.
  Помечено `lx:begin awg-lookup`; **пересмотреть при перепрививке сабмодуля**.
  ⚠️ Fast-forward форка на `sagernet/dev` **невозможен**: там ноль наших
  lx-коммитов, обновление уничтожило бы всю AWG-обфускацию и SPEC 041. Нужен
  re-graft по существующей схеме (см. [[wg-1.14-migration-is-submodule-rebase]]).

#### Проверки R1–R3

- **R1** ✅ все 94 файла с lx-маркерами сохранили число блоков; 55 lx-only файлов
  на месте; патчи HOTFIXES 028/029/030/039/045/046/047/050 найдены поимённо.
- **R2** ✅ `*.pb.go` регенерированы через `make -f Makefile.lx lx-proto`, не
  слиты руками; все 8 наших RPC присутствуют. ⚠️ `lx-proto` прогоняет
  `gofumpt -w .`, который пачкает три сабмодуля — откатить перед коммитом.
- **R3** ✅ `go build ./...`, `go test ./...` без тегов, `lx-check` на полном
  наборе тегов, тесты 050 + WireGuard под lx-тегами — зелёные. Сабмодули не
  сдвинуты.
- **R4** ⏳ device-прогон — остаток до релизного тега.

### ✅ Блокер снят (`577fe8789`): tailscale 1.102 требовал API, которого не было в базе AWG-форка

CI после мержа красный (`lx-ci` run 30998205737, шаги lint и build-check):

```
tailscale@v1.102.1/wgengine/wgcfg/device.go:28: undefined: device.PeerLookupFunc
tailscale@v1.102.1/wgengine/wgcfg/device.go:29: undefined: device.NewPeerConfig
```

**Цепочка** (воспроизведена локально, не по догадке):
`experimental/libbox/native_shell_session.go` → `protocol/tailscale/tailssh` →
`tailscale/wgengine/wgcfg` → `wireguard-go/device.PeerLookupFunc`.

**Почему до мержа собиралось:** старый пин `tailscale v1.92.4` этих символов не
требовал — проверено грепом по обеим версиям модуля. Мерж поднял его до
`v1.102.1-sing-box-1.14-mod.1`.

**Почему нельзя обойти тегами:** `protocol/tailscale/*` и `tailssh` гейтятся по
`with_gvisor` (апстримовый дизайн, был и до мержа), а `with_gvisor` мы включаем
всегда. `with_tailscale` тут не помогает — `include/tailscale.go` под ним, но
`native_shell_session.go` тянет `tailssh` напрямую, минуя реестр.

**Почему нельзя обойти адаптацией, как `LookupFromPacket`:** тот вызов был в
НАШЕМ файле (`transport/wireguard/endpoint.go`) — одна строка под
`lx:begin awg-lookup`. Здесь символы требует чужой модуль в своём коде; наш
`replace` на форк-сабмодуль перекрывает апстримовый wireguard-go для всей сборки.

**Что нужно:** перенести на базу форка апстримовый коммит wireguard-go
`f69b247 device: further add, revise API for on-demand configuration of peers`
(5 файлов, ~220 строк: `allowedips.go`, `device.go`, `peer.go`, `receive.go`,
`send.go`). Пробный `cherry-pick -n` дал конфликты в трёх файлах
(`allowedips.go`, `device.go`, `peer.go`) — это горячий путь WireGuard, поверх
которого лежит наша AWG-обфускация, поэтому разрешать его без AWG-стенда
нельзя. Пробный прогон откачен, сабмодуль чист.

⚠️ Fast-forward форка на `sagernet/dev` **невозможен**: там ноль наших
lx-коммитов, обновление снесло бы всю AWG-обфускацию и SPEC 041.

**Статус мержа:** ядро (`go build ./...`, `go test ./...`, `lx-check`) собиралось
и проходило — блокер бил только по пути `libbox` → `tailssh`, то есть по
AAR-сборке.

#### Как закрыт

В форк-сабмодуль (`Leadaxe/wireguard-go-awg2-lx`, ветка `lx-awg2-v005`,
`1255464` → `ce20e73`) перенесены три апстримовых коммита:

| Коммит | Что даёт |
|---|---|
| `e924a91` | базовый API on-demand-конфигурации пиров |
| `f69b247` | `PeerLookupFunc`, `NewPeerConfig`, `SetPeerLookupFunc`, `AllowedIPs.LookupFromPacket` |
| `7c3a736` | `PeerSessionState`, `SetSessionStateFunc` |

Полный re-graft **не понадобился** — хватило трёх cherry-pick'ов.

**Конфликты во всех трёх — одной природы:** невзятый нами коммит `70b09a6`
переименовал `AllowedIPs.mutex` → `mu` и `IPv4`/`IPv6` → `ipv4`/`ipv6`. Взята их
логика целиком (`insertLocked`, `lookupLocked`, `setPeerPrefixes`,
`peerByIPPacketFunc`), имена полей оставлены **наши**: тянуть переименование
через всю AWG-дельту дорого и без выигрыша.

**Единственное содержательное место — `device/timers.go`**, ветка окончательного
провала цикла рукопожатий: там живёт наш SPEC 041 (rebind по give-up).
Сохранены оба вызова, апстримовый `noteSessionHandshakeStopped()` идёт **перед**
нашим `handleHandshakeGiveUp()` — потребитель должен увидеть «handshake stopped»
до пересоздания сокета, а не после.

**Семантика для нас нейтральна:** `lookupFunc` ставится только через
`SetPeerLookupFunc`, который зовёт исключительно tailscale-движок (у нас не
активен). При nil-хуке `LookupPeer` и `LookupFromPacket` ведут себя ровно как
раньше.

Здесь же снят временный shim `lx:begin awg-lookup` в
`transport/wireguard/endpoint.go` — вызов вернулся к апстримовой форме, дельта
форка уменьшилась.

**Проверено:** AWG-обфускация цела (8 тестов, включая reserved-vs-magic SPEC 026
и transport-padding SPEC 025), `go test ./device/` в сабмодуле зелёный; в ядре —
`libbox` собирается, оба шага `vet` из CI проходят, `go test ./...` без тегов и
тесты 050/WireGuard/route под полным lx-набором зелёные. Сабмодуль запушен **до**
суперпроекта (иначе гитлинк уехал бы на несуществующий коммит).


### Поломка rc.5 и настоящее закрытие дрейфа (`a4da5d10f`)

`v1.14.0-lx.20-rc.5` падал на старте туннеля — плавающе, через раз.

**Фактура.** Tombstone с CPH2411: `SIGABRT` в `libbox.so`, поток
`DefaultDispatch`. Стек из отчёта: `transport/wireguard/endpoint.go:312` →
`e.tunDevice.Start()` → `stackDevice.Start()` → `udpForwarder.Start()` →
`f.udpNat.Start()`, nil-разыменование по смещению `0x78`. Смещение вычислено
через reflect по структуре `UDPNat` — это поле `classAccess`, то есть nil был
сам `f.udpNat`.

**Корень — не в найденном коде, а в способе закрытия дрейфа.** В rc.5 из 14
недостающих коммитов `wireguard-go` были взяты 3, отобранные по признаку «на
эти символы ругается компилятор» (`undefined: device.PeerLookupFunc`). Среди 11
пропущенных:

- `15b912c device: fix TOCTOU race during session state update (#77)`
- `2ad9837 device: refactor container locking for lock-order clarity`
- `010dd5c device: fix some lock ordering violations, add a test for a deadlock we hit`

Это исправления гонок и порядка блокировок — они **не дают ошибок компиляции**,
поэтому выборочный cherry-pick их не подхватывает. Собранное состояние у
апстрима никогда не существовало: `go build`, `go test` и `lx-check` зелёные,
падение только на устройстве и только иногда.

**Закрытие.** Форк перепривит на полную ленту: база `f39689a` (ровно то, что
требует `go.mod`), все 14 апстримовых коммитов, поверх — 7 наших. Три прежних
cherry-pick'а выброшены: их API теперь в базе. `sing-tun` — SPEC 040 поверх
апстримового `da24aca`.

**Инспекция перепрививки.** Апстрим вынес тела циклов в
`processInboundContainer`/`processOutboundContainer` и ввёл
`MessageEncapsulatingTransportSize` — резерв под префикс для `conn.Bind.Send()`.
Наш AWG-паддинг (SPEC 025) занимает ровно это место: константа занулена в
`noise-protocol.go`, headroom учтён в `allocLength` обеих функций подготовки
пакета, применение встроено в новый апстримовый метод. Конфликт в `receive.go`
оказался чисто структурным — AWG-строк в нашей стороне блока не было, взята
апстримовая версия. Проверено: 8 AWG-тестов зелёные.

**Процессный вывод** (записан разделом 1 раннбука): сабмодуль сверять машинно —
«содержит ли наша ветка тот коммит, который требует `go.mod`», а ленту брать
целиком. Выборочный cherry-pick по ошибкам компилятора пропускает именно то,
что чинит гонки.
