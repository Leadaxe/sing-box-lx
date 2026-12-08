# SPEC: 177 — UPSTREAM_SYNC_1_14_8_PLUS_5

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.8 + 5 (17 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `474f5c2f3`; сборка под `LX_TAGS` и тесты затронутых пакетов на Mac зелёные (§8); прогон на NanoPi зелёный (§10); lx-ci, dry run релизной матрицы и AAR на эмуляторе — не сделаны (§9) |
| База | до: `v1.14.7-lx.50`, merge-base `36c518d82` (v1.14.7); после: `upstream/stable` = `8c1ccdcbf` (v1.14.8 + 5, 2026-12-07), дрейф 0 |
| Связано | [171](../171-UPSTREAM_SYNC_1_14_7/SPEC.md) (предыдущий синк), [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) (шов в `common/tlsfragment/conn.go`), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) и [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) (форк `sing-tun`), [149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) и [176](../176-LXD_TAILSCALE_STATE_GC/SPEC.md) (Taildrop), [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md) (сниффинг в роутере) |

## 1. Что принёс апстрим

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

## 2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `35c4fa5` (5 коммитов: перехват DNS в auto-redirect при `route_address`; UDP NAT не теряет пачки и держит обратное давление; GSO на Linux TUN без `IFF_VNET_HDR`; внешний дескриптор TUN на Linux, два коммита) | `907a5bc` | `stack_system.go`: структура `System`. Взяты поля SPEC 040 (атомарные порты, `closing`, `listenAccess`, `acceptRecoveries`) и новое поле апстрима `udpDelivered` |

`wireguard-go`, `gvisor`, `utls` — пины апстрима не менялись. `go list -m`: все четыре на `./submodules/*`.

## 3. Конфликты ядра

База в графе — прямой `git merge upstream/stable`.

- `common/tlsfragment/conn.go` — апстрим переписал `Write`: резка вынесена в `writeClientHello` и вызывается дважды, для первого ClientHello и для второго после HelloRetryRequest. Взят файл апстрима, поверх него две наши строки SPEC 163: поле `lx` и вызов `writeAndWaitAckLx` на месте `writeAndWaitAck`. Бюджет ожидания ACK считается от первой записи и общий на оба ClientHello; комментарий в `conn_lx.go` и текст SPEC 163 поправлены.
- `go.mod` — требования апстрима, наши `replace` и более новые пины (§6); `go.sum` — объединение и `go mod tidy`.

## 4. Автослияние

Для файлов, тронутых обеими сторонами, множество «+/−» строк lx-дельты до мержа (против `36c518d82`) и после (против `8c1ccdcbf`) сверено: совпали `common/tls/reality_server.go`, `protocol/tailscale/taildrop.go`, `route/route.go`, `route/router.go`. В `common/tlsfragment/conn.go` дельта — две строки из §3.

Taildrop и lxd (SPEC 176 §6а): имена `.partial` и `.deleted` апстрим не менял; `deleteFile` по-прежнему удаляет файл, а на Windows при занятом файле оставляет метку `.deleted`. Запасной путь демона (удаление через `os.Root`, если файл остался после ответа ядра) на это и рассчитан.

## 5. Принятые изменения поведения

- **TLS-фрагментация:** при HelloRetryRequest режется и второй ClientHello. Раньше он уходил целым.
- **Сниффинг UDP/QUIC:** ожидание следующих пакетов ограничено 16 буферами и одним сроком (`timeout` правила или умолчание). Раньше срок начинался заново на каждом пакете.
- **TLS inbound:** `client_certificate_public_key_sha256` без `client_certificate` требует сертификат клиента. Конфиг с обоими ключами не загружается. Наши стендовые конфиги и документы этих ключей вместе не задают.
- **Taildrop:** папка приёма создаётся с правами `0700`; симлинк внутри неё наружу не выводит.
- **Локальные rule-set'ы:** за файлом набора, на который не ссылается ни одно правило, ядро больше не следит. Для lxd это значит: замена такого набора через `PUT /admin/resources/{имя}` под работающим ядром отвечает `pending`, а не `confirmed` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md) §2.3, коммит `02efe8d4a`). Набор, который используется правилом, заменяется как раньше.
- **auto-redirect:** DNS на адрес из `route_address` перехватывается (форк `sing-tun`).
- **Клиент удалённого API:** без запросов gRPC service config.

## 6. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.11` | 1.26.11 |
| `go` в `go.mod` | 1.26.0 | 1.26.0 |
| `require` | наши `x/*`, `grpc`, `genproto`, `go-jose`, `pion/dtls`, `pion/transport` новее (`lx:` в `go.mod`), как до синка | бампы `sing`, `sing-tun`, `sing-quic`, `sing-openconnect`, `sing-usbip`, `fswatch`; косвенные `purego` 0.11.3, `fsnotify` 1.10.1 |
| `CRONET_GO_VERSION` | совпадает | не менялся |
| NDK / JDK / protoc | без изменений | без изменений |
| `upstream.version` | 1.14.8 | `git describe` = v1.14.8 |

Тулчейн не менялся. По раннбуку п. 4a бампы `go.mod` требуют dry run релизной матрицы до тега.

## 7. Хотфиксы FEATURE 004 по итогам синка

| Хотфикс | Итог |
|---|---|
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим добавил в `stack_system.go` поле и уступку планировщику после доставки UDP, accept-цикл не трогал; тесты самолечения зелёные |
| [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) | держим: апстрим правил `redirect_nftables_rules.go` и `redirect_server.go`, возврата `rp_filter` у него нет |
| [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) | держим: шов перенесён в `writeClientHello` (§3) |
| [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) | без изменений: включают фрагментацию снаружи `tf.Conn` |
| [175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md), [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | без изменений: апстрим их файлы не трогал |

## 8. Проверки

Тулчейн — `go1.26.11`, `-ldflags=-checklinkname=0`, теги — `LX_TAGS`.

- `go build ./...` под `LX_TAGS` на darwin — зелёная.
- `go test ./common/tlsfragment/ ./common/sniff/` на darwin — зелёные. В `tlsfragment` это тесты SPEC 163 (только darwin) и апстримные с живым рукопожатием до `1.1.1.1:443` через переписанный `Write`.
- Форк `sing-tun`: сборка под darwin, linux/arm64 и windows; `go vet` под `GOOS=linux`; тесты самолечения SPEC 040 на darwin — зелёные.
- Не гонялось локально: полный прогон тестов, Android, Windows.
- lx-ci на коммите мержа `474f5c2f3` (прогон 47912782953) — красный: `TestReplaceConfirmedByRunningCore` в `lxd` на Linux и Windows. Причина — наблюдатель апстрима из `581e45ebc` (§5). Задача `lint` останавливается на первом упавшем шаге, поэтому остальные тесты в том прогоне не шли.
- lx-ci на исправлении `02efe8d4a` (прогон 47919100157) — зелёный целиком: `go vet` под тремя наборами тегов, gofmt, тесты `lxd` и CLI на Linux с `-race` и на Windows, HTTP outbound, проверка соединения SPEC 139, Tailscale, TrustTunnel, impair, `lx.sniff_guard`, инспекция rule-set, WireGuard, форк `sing-tun` (SPEC 040), сборка и негативная проверка тегов.
- Dry run матрицы на `89cf7d0dc` (прогон 47910624083, до исправления): 12 сборок, оба AAR и darwin/arm64 собрались; darwin/amd64 отменён GitHub без раннера, то есть на слитом дереве не собирался. В AAR есть `getGroup(String)`, `getItemsTotal`, `getPoolSize`.
- Dry run матрицы на исправлении `02efe8d4a` (прогон 47922171862, раннбук п. 4a) — зелёный целиком: 10 сборок Linux и Windows, AAR, darwin/amd64 и darwin/arm64. Ноги macOS GitHub дважды отменял без раннера, собрались с третьего перезапуска (раз в час).
- AAR на эмуляторе Android (2026-12-08, сессия проверки L×Box, Android 36.1 arm64): `libbox.so` из AAR пробной сборки на `89cf7d0dc` (sha256 AAR `a0294937…4639db`) подложен в APK L×Box 2.26.3, TUN на system-стеке. Старт ядра, HTTP и HTTPS через TUN, смена узла (MASQUE ↔ direct), три цикла стоп/старт, смена сети Wi-Fi → сотовая → Wi-Fi, DNS через `hijack-dns` — прошли, паник и FATAL нет. Дотест UDP: QUIC через TUN работает (Chrome отдаёт `http/3`, поток соединений ядра показывает UDP на 443 через MASQUE с байтами в обе стороны); при смене узла посреди QUIC-сессии ядро закрывает соединения старого выхода, новые QUIC через новый выход идут, зависших записей нет. Старое QUIC-соединение Chrome после смены выхода сервер не продолжает — на `lx.49` картина та же. Не проверялось: IPv6 (стенд его не даёт), непрерывный UDP-поток, UDP через обычный WG-узел, стеки gvisor и mixed, legacy-AAR, другие ABI, группа больше 10 узлов. После этой сборки в код вошло только исправление `02efe8d4a` (`lxd` и один метод в `route/rule`, который вызывает только `lxd`).
- Тесты `lxd` на macOS после синка не гонялись: Mac был занят, lx-ci гоняет их на Linux и Windows. Замена набора под живым ядром после синка руками не повторялась.

## 9. Осталось

- Тег `v1.14.8-lx.51` — после зелёных проверок.

## 10. Прогон на NanoPi (раннбук §1.4)

2026-12-07, FriendlyWrt 25.12, aarch64. Бинарь `linux-arm64` с `lx` после мержа (`1.14.8-lx.51-dev`, статический, без naive), кросс-сборка на Mac. Стенд как в [171 §10](../171-UPSTREAM_SYNC_1_14_7/SPEC.md): TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`, клиент в отдельном network namespace за veth с `rp_filter = 1`.

- Три круга: 9 соединений из 9 через TUN в каждом — 6 форвардных (HTTP и HTTPS), 3 локальных. SSH через Tailscale не задет.
- Метки auto-redirect `0x2023`/`0x2024`/`0x2025`, таблица `2022`, nft-таблица `inet sing-box` с redirect — на месте.
- `rp_filter` veth: 1 до старта, 0 при работе, 1 после остановки ([SPEC 173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) на слитом форке работает).
- Пачки UDP: три раза по 40 параллельных DNS-запросов из namespace на `1.0.0.1` — 38, 40 и 40 ответов; HTTPS после пачек проходит. Два потерянных ответа первой пачки — следствие находки ниже, не NAT.
- Апстримные тесты `common/tlsfragment` на плате (`wait_linux.go`, живое рукопожатие до `1.1.1.1:443` через переписанный `Write` и шов SPEC 163): `TestTLSFragment`, `TestTLSRecordFragment`, `TestTLS2Fragment`, `TestIndexTLSServerName` — зелёные.
- После остановки `ip rule`, `ip -6 rule`, маршруты, адреса, порты, sysctl и структура nftables платы — как до запуска. Namespace, veth и каталог стенда убраны.

Находка, не от этого синка: первый запрос A после старта. `nslookup` шлёт A и AAAA с одного порта; AAAA отвечен за 6 мс, обмен A висит 10 с и кончается `context deadline exceeded`. Одинаковые запросы A, пришедшие за это время, ждут его и получают ответ только после таймаута (2,3–4,8 с). В прогоне [171 §10](../171-UPSTREAM_SYNC_1_14_7/SPEC.md) вывод и строка ошибки те же. Причина не разобрана.
