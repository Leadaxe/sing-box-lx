# SPEC: 171 — UPSTREAM_SYNC_1_14_7

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.7 (18 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `7be691602` и возврат SPEC 161 `01fec038c` в `lx`, запушены; сборки и тесты затронутых пакетов, dry run релизной матрицы, прогон `auto_redirect` на NanoPi и AAR на эмуляторе — зелёные; тег `v1.14.7-lx.44-rc.2` — по слову владельца |
| База | до: `v1.14.6-lx.44-rc.1`, merge-base `7359b0432` (v1.14.6 + 6); после: `upstream/stable` = `36c518d82` (тег `v1.14.7`, 2026-12-01), дрейф 0 |
| Связано | [169](../169-UPSTREAM_SYNC_1_14_6_PLUS_6/SPEC.md) (предыдущий синк), [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) (таймаут рукопожатия SOCKS/HTTP), [139](../139-CONNECTION_TEST/SPEC.md) (швы в пуле DNS-соединений и REALITY), [089](../089-REALITY_KEY_SHARE_OPTION/SPEC.md), [122](../122-UTLS_RELEASE_HANDSHAKE_STATE/SPEC.md), [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md), [167](../167-RULE_MATCH_COUNTERS/SPEC.md), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (форк `sing-tun`) |

## 1. Что принёс апстрим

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

## 2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `dcdf1d3` (5 коммитов: метки auto-redirect по умолчанию и маски; DNS link-local и приоритет наборов адресов в auto-redirect; мониторинг интерфейсов на Darwin, `InterfaceChanged`; weak host send на Windows после закрытия; общие ICMP-сокеты в ping) | `47e46b7` | нет: форк трогает только `stack_system.go` и файлы самолечения SPEC 040, апстрим их не менял |

`wireguard-go`, `gvisor`, `utls` — пины апстрима не менялись. `go list -m`: все четыре на `./submodules/*`.

## 3. Конфликты ядра

База в графе — прямой `git merge upstream/stable`.

- `common/tls/reality_client.go` — у апстрима поле `ctx` в `RealityClientConfig` и асинхронный fallback; у нас поле `keyShare` (SPEC 089), вынесенный `prepareClientHello` (SPEC 088/089), вердикт проверки соединения (SPEC 139) и освобождение состояния рукопожатия (SPEC 122). Взяты оба: `ctx` первым полем, `keyShare` последним, в нашем `ClientHandshake` — `go realityClientFallback(e.ctx, e.HandshakeTimeout(), …)` и `errRealityVerificationFailed`.
- `dns/transport/conn_pool.go` — апстрим заменил `sharedUsers`/`sharedCancel`/таймер простоя на счётчик держателей у каждого соединения (`connPoolEntry`) и `retireShared`. Швы SPEC 139 перенесены: проверка «соединение пробы, держателей не осталось» (`releaseProbeOwnedLx`) идёт после того, как `Release` снял текущего держателя, и смотрит на `entry.users`; `retireShared` снимает метку пробы (`forgetProbeOwnedLx`) так же, как `removeConn`, — иначе собственное соединение пробы с `fresh=true` в режиме `ConnPoolSingle` не отменяло бы свой контекст.
- `protocol/socks/outbound.go` — апстрим убрал `SetHandshakeTimeout`; оставлен наш `newRelayDialer` (SPEC 085).
- `protocol/tun/inbound.go` — апстрим убрал перехват DNS по порту; в `judgeFlowLx` остался параметр `router` (SPEC 167).
- `go.mod` — автослияние; `go.sum` — апстримный плюс `go mod tidy`.

## 4. Автослияние

Для файлов, тронутых обеими сторонами, множество «+/−» строк lx-дельты до мержа (против `7359b0432`) и после (против `36c518d82`) сверено построчно. Совпали `adapter/inbound.go`, `common/dialer/default.go`, `common/dialer/resolve.go`, `common/tls/client.go`, `common/tls/utls_client.go`, `route/conn.go`, `route/network.go`, `route/rule/rule_action.go`, `protocol/tun/inbound.go`, `protocol/socks/outbound.go`. В `reality_client.go` и `conn_pool.go` расходятся ровно строки разрешения из §3.

REALITY-fallback: апстрим перестал закрывать соединение на `errRealityVerificationFailed` в `tls.NewDialer` и в gRPC. Наши пути с REALITY (xhttp, gRPC, проверка соединения SPEC 139) идут через `tls.NewDialer`; trusttunnel и masque REALITY не используют. Обёртка `lx.sniff_guard` и хуки SPEC 139 соединение на ошибке не закрывают.

Список SPEC 165 Д1 (`ignoredUnderDetour`) не меняется: `3f5816f6e` правит приоритет `default_interface` только у недетурного дайлера.

## 5. Принятые изменения поведения

- **REALITY:** при провале верификации ошибка возвращается сразу, маскировочный запрос к dest идёт в фоне (не дольше `handshake_timeout`). Раньше вызывающий ждал его окончания.
- **Пул DNS:** таймер простоя общего соединения теперь в мультиплексоре, вместе с EDNS0 TCP keepalive; описание в [169 §4](../169-UPSTREAM_SYNC_1_14_6_PLUS_6/SPEC.md) про `IdleTimeout` в `ConnPool` устарело.
- **TUN:** DNS на порт 53 по произвольному адресу больше не перехватывается на уровне TUN; его ловят правила `hijack-dns` (у L×Box и лаунчера они есть). Перехват по `dns_address` прежний.
- **auto-redirect:** метки по умолчанию `0x2023`/`0x2024`/`0x2025` (форк `sing-tun`).
- **Дайлер:** при `auto_detect_interface` `route.default_interface` не перекрывает автоопределение.
- **uTLS:** при ALPN без `h2` (например, `http/1.1` у WebSocket) Chrome-отпечаток не шлёт ALPS.

## 6. Зависимости (раннбук §2a)

| | lx | stable |
|---|---|---|
| Go | `go1.26.11` | 1.26.11 |
| `go` в `go.mod` | 1.26.0 | 1.26.0 |
| `require` | наши `x/*`, `grpc`, `go-jose`, `pion/dtls` новее (`lx:` в `go.mod`) | бампы `sing`, `sing-tun`, `sing-quic`, `quic-go` mod.16, `sing-mux`, `sing-cloudflared`, `sing-openconnect`, `sing-shadowsocks2`, `sing-shadowtls`, `sing-snell`, `sing-vmess` |
| `CRONET_GO_VERSION` | совпадает | не менялся |
| NDK / JDK / protoc | без изменений | без изменений |
| `upstream.version` | 1.14.7 | `git describe` = v1.14.7 |

Тулчейн не менялся. По раннбуку п. 4a бампы `go.mod` требуют dry run релизной матрицы до тега.

## 7. Хотфиксы FEATURE 004 по итогам синка

| Хотфикс | Итог |
|---|---|
| [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | **возвращён.** Патч сняли синком 166, потому что `sing` сам ограничивал рукопожатие SOCKS и HTTP (`C.TCPTimeout`). В 1.14.7 (`67e6c92cd`) и в новом `sing` ограничения нет. Проверено исполнением: SOCKS-сервер принял TCP и молчит, контекст без дедлайна — `DialContext` висел дольше 20 с. Коммит `01fec038c` вернул код до `790e53bb4`: `protocol/http/handshake_lx.go` со швами, `common/lxhandshake` (без `Guard`) и швы SOCKS; стражи снова зелёные, в том числе под `-race`, `common/lxhandshake` снова в lx-ci. Попутно вернулся перевод отказа назначения SPEC 138 в HTTP-outbound: его вызывал только `handshake_lx.go`, и после синка 166 он не работал (был только в `v1.14.4-lx.37-rc.1`). ShadowTLS v3 и httpupgrade апстрим ограничивает по-прежнему |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим `stack_system.go` не трогал |
| [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | держим: `3f5816f6e` правит `route/network.go`, гейта готовности на ранних RPC не вводит |
| [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | держим: клиент SOCKS по-прежнему берёт `BND.ADDR` как есть; тесты зелёные |
| [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md), [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | без изменений |

## 8. Проверки

Тулчейн — `go1.26.11`, тесты с `-ldflags=-checklinkname=0`, теги — `LX_TAGS`.

- `go build ./...` без тегов и под `LX_TAGS` — зелёные.
- `go test`: `dns/...`, `common/tls/...`, `common/dialer/...`, `route/...`, `protocol/tun/...`, `protocol/group/...`, `protocol/direct/...`, `protocol/dns/...`, `transport/v2raygrpc/...`, `experimental/libbox/...`, `adapter/...`, `option/...` — зелёные; `protocol/http`, `protocol/socks`, `common/lxhandshake` после возврата SPEC 161 — зелёные, в том числе под `-race`. Под `-race`: `dns/transport`, `common/tls`. Без тегов: `dns/transport`, `route`, `protocol/group`. Ещё зелёные: `daemon/...` и `common/stun/...` (швы SPEC 139 §3.5–3.6 и SPEC 170), `protocol/shadowtls`, `transport/v2rayhttpupgrade`, `transport/v2rayxhttp`.
- `go vet` под `LX_TAGS` + `with_lx_idle_suspend` для linux, windows, darwin — замечаний нет (стражи SPEC 161 до возврата не собирались). android/arm64 `experimental/libbox` без `with_purego`/`with_naive_outbound` собирается.
- `make -f Makefile.lx lx-build`, `lx-check` — девять конфигов `lx-test/config` проходят.
- Форк `sing-tun`: `go vet` и компиляция тестов под `GOOS=linux`, тест самолечения SPEC 040 на darwin — зелёные.
- Не гонялось: полный прогон тестов, linux-only код исполнением, Android, Windows.

## 9. Осталось

- Тег — по слову владельца.

## 10. Прогон на NanoPi (раннбук §1.4)

2026-12-01, FriendlyWrt 25.12, aarch64. Бинарь `linux-arm64` с `lx` после мержа и возврата SPEC 161, кросс-сборка на Mac. Стенд как в [169 §8](../169-UPSTREAM_SYNC_1_14_6_PLUS_6/SPEC.md): TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`. Форвардный путь — клиент в отдельном network namespace за veth с `rp_filter = 1`; ядро на старте сбросило его в 0.

- Три круга: 9 соединений из 9 через TUN в каждом — 6 форвардных (HTTP и HTTPS), 3 локальных. SSH через Tailscale не задет.
- Метки auto-redirect — новые умолчания: `ip rule` с `fwmark 0x2024/0x2025` и `0x2023`, таблица `2022`, nft-таблица `inet sing-box` с redirect на порт ядра.
- DNS из namespace (`nslookup example.com 1.0.0.1`, UDP 53 на адрес `route_address`) перехватывается правилом `hijack-dns`, ответ приходит.
- После остановки `ip rule`, `ip -6 rule`, таблицы маршрутов, адреса и порты платы побайтно как до запуска, nftables — та же структура без учёта счётчиков. Namespace, veth и каталог стенда убраны.

Две находки, обе не от этого синка:

- **`rp_filter` не возвращается.** Ядро на старте обнуляет `rp_filter` всех интерфейсов и при остановке его не возвращает. Это поведение апстримного `sing-tun` с `7247a83` (синк 169). На этой плате оно изменило чужой интерфейс другого sing-box: 2 → 0; значение вернули вручную. В 169 этого не увидели — там у всех интерфейсов был 0.
- **Первый DNS-запрос после старта.** `nslookup` шлёт A и AAAA параллельно с одного порта; на холодном старте один из двух остаётся без ответа, и клиент получает ответ только с повтора, через ~5 с. Сравнение по 5 холодных стартов: `v1.14.6-lx.43` — 5 из 5 с повтором, этот синк — 4 из 5. Синк этого не вносил, причина не разобрана.

## 11. Android (эмулятор)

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

## 12. Dry run релизной матрицы

`lx-release` 46734220098 на `1bad21a74` (tag `v1.14.7-lx.44-rc.2-dryrun`). 12 сборок и оба AAR зелёные, все на go1.26.11; Win7 — на своём патченном тулчейне; publish пропущен, релиза нет, latest — `v1.14.6-lx.43`. darwin/arm64 взял раннер с третьей попытки. darwin/amd64 за три попытки раннер так и не получил («not acquired by Runner», нехватка macOS-раннеров GitHub). Поэтому нога собрана локально на Mac той же командой, что в CI: CGO, `LX_TAGS` без `with_purego`, go1.26.11. Бинарь Mach-O x86_64 под Rosetta отдаёт версию и проходит `check` с naive-узлом — это шаг Verify из CI.

