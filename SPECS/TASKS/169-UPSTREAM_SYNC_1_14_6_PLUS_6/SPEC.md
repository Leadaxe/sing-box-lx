# SPEC: 169 — UPSTREAM_SYNC_1_14_6_PLUS_6

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Поле | Значение |
|------|----------|
| Тип | R (sync) — мерж `upstream/stable` v1.14.6 + 6 (18 коммитов после нашей базы) в `lx`; один форк-сабмодуль |
| Статус | I — мерж `169c60e4a` в `lx`; сборки и тесты зелёные (§6); dry run релизной матрицы зелёный; выпущен в `v1.14.6-lx.41`; прогон `auto_redirect` на NanoPi зелёный; AAR на Android прошёл в L×Box 2.26.0-dev.141 (эмулятор, 2026-12-01, §8) |
| База | до: v1.14.4-lx.40, merge-base `a459df92d` (v1.14.4 + 150); после: `upstream/stable` = `7359b0432` (2026-11-29), дрейф 0 |
| Связано | [166](../166-UPSTREAM_SYNC_1_14_4_PLUS_146/SPEC.md) (предыдущий синк), [168](../168-URLTEST_MODE_POLICIES/SPEC.md) (швы в `protocol/group/urltest.go`), [139](../139-CONNECTION_TEST/SPEC.md) (швы в пуле DNS-соединений), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) (`route/network.go`), [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) (форк `sing-tun`), [049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) (пин тулчейна), [023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) |

## 1. Что принёс апстрим

18 коммитов 2026-11-26…29, теги `v1.14.5` и `v1.14.6`; `upstream.version` → `1.14.6`.

| Коммит | Суть | Наш слой |
|---|---|---|
| `8dbc70bec` Fix naive outbound stalls and OOM on network reset | бамп `cronet-go`, `.github/CRONET_GO_VERSION` → `ccefd177…` | конфликт только в `go.mod`/`go.sum`; зеркало musl ([SPEC 023](../023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)) — вручную после пуша |
| `463c44e7f` Update Go to 1.27.4, `1070f8f50` Update Go to 1.26.11, `4840891bb` Drop Go 1.25 | внутри диапазона апстрим перешёл на 1.27.4 и вернулся на 1.26; на вершине stable — 1.26.11, `go 1.26.0` в `go.mod` | пин `go.version` поднят до `go1.26.11` (§5) |
| `89d4eea09`, `99f20dda8` | `oomprofile` и очистка JSON-кэша oom-killer собираются и на Go 1.27 (файлы по версии Go) | автослияние, SPEC 148 не задет |
| `d016839c0` Update tfo-go to v2.4.2 | зависимость | `go.mod` |
| `593b9b2e6` Fix record type width in badtls writeRecordLocked | тип записи `uint8` вместо `uint16` в `common/badtls`, `common/ktls` | наших правок в этих файлах нет |
| `5c03f548d` Limit HTTP request header size in HTTP and mixed inbounds | `http.NewReader` из нового `sing` вместо `bufio.NewReader` | наших правок нет; к [SPEC 162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) отношения не имеет |
| `59d7b2e52` Fix quadratic duplicate tag check in outbound groups | проверка дублей тегов в `NewSelector`/`NewURLTest` через множество | автослияние, швы [SPEC 168](../168-URLTEST_MODE_POLICIES/SPEC.md) рядом не стоят (§4) |
| `dbf478091` Fix auto-redirect forwarded packets dropped by rp_filter | бамп `sing-tun` | форк слит первым (§2) |
| `c9bad11f3` Fix TCP and TLS DNS queries stalling on dead reused connections | общее соединение потокового DNS закрывается после 15 с простоя (`IdleTimeout` в `ConnPool`), мультиплексор следит за чтением | автослияние поверх швов [SPEC 139](../139-CONNECTION_TEST/SPEC.md) (§4) |
| `952641bbb` Fix missing DNS exchange failure logs | ошибка exchange по правилам пишется в лог | автослияние рядом со счётчиками [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) |
| `7359b0432` Fix network reset on unrelated default interface changes | при заданном `route.default_interface` сброс сети идёт только по изменению этого интерфейса; при `routing_mark` без `auto_detect_interface` смена интерфейса по умолчанию сброс не запускает; пауза по пропавшему интерфейсу — только при автоопределении | автослияние, страж [SPEC 047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) и блок `chain` на месте |
| `b3724b5b6`, `79eb6de30`, `a6844a780`, `a713aee30` | сборка `generate_completions`, документация tun, номера версий | наших правок нет |

## 2. Сабмодули (раннбук §1, до ядра)

| Форк | Пин апстрима | Мерж в форк | Конфликты |
|---|---|---|---|
| `sing-tun` (`lx`) | `7247a83` (2 коммита: auto-redirect не теряет форвардные пакеты на `rp_filter`; sysctl форвардинга остаются включёнными после закрытия) | `3281352` | нет: оба коммита правят только `redirect_linux.go`, которого форк не трогал |

`wireguard-go` (`afd160a`), `gvisor` (снимок `20260727.0`), `utls` (`v1.9.0-alpha.1`) — пины апстрима не менялись, форки их содержат. `go list -m`: все четыре на `./submodules/*`. Форк проверен под `GOOS=linux` (`go vet`, компиляция тестов) и тестом самолечения SPEC 040 на darwin.

## 3. Конфликты ядра

База в графе, force-push не было — прямой `git merge upstream/stable`. Конфликтов два, оба ожидаемые:

- `go.mod` — `require` апстрима, наши `replace` и более новые `x/*`, `grpc` v1.83.2, `go-jose` v4.1.4 (как в [140](../140-UPSTREAM_SYNC_1_14_4/SPEC.md)/[154](../154-UPSTREAM_SYNC_1_14_4_PLUS_9/SPEC.md)/[166](../166-UPSTREAM_SYNC_1_14_4_PLUS_146/SPEC.md)). Комментарий `// lx:` о директиве `go 1.26.0` сокращён: апстрим сам перешёл на `go 1.26.0`, расхождение осталось только в версиях модулей.
- `go.sum` — апстримный плюс `go mod tidy`.

## 4. Автослияние

Пять файлов тронули обе стороны, все слились без конфликта: `protocol/group/urltest.go`, `protocol/group/selector.go`, `dns/transport/conn_pool.go`, `dns/router.go`, `route/network.go`. Для каждого множество «+/−» строк lx-дельты до мержа (против `a459df92d`) и после (против `7359b0432`) совпало построчно: наши швы не сдвинуты и не потеряны, апстримные правки легли целиком.

- `urltest.go` — апстрим поменял только проверку дублей в `NewURLTest` и убрал импорт `slices`; швы SPEC 168 им не пользуются (`slices` нужен `urltest_balance_lx.go`, там свой импорт).
- `conn_pool.go` — таймер простоя общего соединения взводится в `Release` после нашего шва `releaseProbeOwnedLx`: соединение, которым владеет проба SPEC 139, уходит в `removeConn` раньше и таймер не взводит; собственное соединение пробы (`acquireFreshLx`) общим не становится.

Принятое от апстрима изменение поведения: `ResetNetwork` (закрытие соединений, `InterfaceUpdated` у endpoint'ов, inbound'ов и outbound'ов — в том числе rebind WireGuard и прогон urltest по смене сети, сброс меток `lx.sniff_guard`) больше не запускается сменой интерфейса по умолчанию, если в конфиге стоит `routing_mark` без `auto_detect_interface`, а при заданном `default_interface` запускается только изменением этого интерфейса. Конфиги L×Box и лаунчера с `auto_detect_interface` ведут себя по-прежнему.

## 5. Зависимости (раннбук §2a)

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

## 6. Проверки

Тулчейн прогонов — `go1.26.11` (`GOTOOLCHAIN`), тесты с `-ldflags=-checklinkname=0`.

- `make -f Makefile.lx lx-build` под `LX_TAGS`; `go build ./...` без тегов и с `with_lx_command`; android/arm64 без `with_purego`/`with_naive_outbound` — зелёные.
- `go vet ./...` под `LX_TAGS` + `with_lx_idle_suspend` для darwin, linux, windows — замечаний к коду мержа нет. Остаются прежние `possible misuse of unsafe.Pointer` в апстримных файлах. Попутно vet нашёл, что тесты пакета `route` не собирались при одновременных `with_lx_command` и `with_lx_idle_suspend` (два `stubOutbound`, SPEC 167 и SPEC 020; к мержу отношения не имеет): заглушка SPEC 167 переименована, тесты проходят с обеими парами тегов.
- `go test` под `LX_TAGS`: `protocol/group`, `dns/...`, `route/...`, `common/tls`, `common/dialer`, `service/oomkiller`, `protocol/{http,dns}`, `adapter/...`, `cmd/sing-box` (тест схемы) — зелёные. Под `-race`, по одному: `protocol/group`, `dns/transport/...`, `route`. Без тегов: `protocol/group`, `route`, `dns/transport`.
- Правила SPEC 168: тесты `protocol/group` (режимы `fastest`/`balancer`/`failover`, лесенка, повтор) проходят с тегами, без тегов и под `-race`.
- `make -f Makefile.lx lx-check` — все девять конфигов `lx-test/config` проходят; бинарь собран `go1.26.11`.
- `gofmt -l` по затронутым каталогам — пусто.
- Форк `sing-tun`: `go vet` и компиляция тестов под `GOOS=linux`, тест самолечения на darwin.
- Не гонялось: полный прогон тестов, linux-only код исполнением (`redirect_linux.go`, `ktls_linux.go` — только компиляция и vet), Android, Windows.

## 7. Хотфиксы FEATURE 004 по итогам синка

Условия снятия проверены по всему реестру — этим синком апстрим не закрыл ни одного.

| Хотфикс | Итог |
|---|---|
| [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) | держим: `c9bad11f3` закрывает простаивающее соединение и чинит зависание на мёртвом, но постановка exchange из пакетного цикла по-прежнему блокирующая |
| [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | держим: `7359b0432` правит тот же `route/network.go`, гейта готовности на ранних RPC не вводит |
| [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | без изменений: `5c03f548d` ограничивает размер заголовка, за клиентом во время ожидания ответа не следит |
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | держим: апстрим `stack_system.go` не трогал |
| [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | держим: бамп `sagernet/sing` (`610c8699` → `db09250e`) меняет только `protocol/http` (ограниченный reader заголовка), клиент SOCKS прежний |
| остальные | апстрим их зон не касался |

## 8. Осталось

- Стабильный `v1.14.6-lx.41` выпущен по слову владельца после прогона на роутере; AAR на Android проверен после выпуска (ниже).

Прогон по раннбуку §1.4 на NanoPi (FriendlyWrt 25.12, aarch64, 2026-11-30), бинарь `linux-arm64` из релиза `v1.14.6-lx.41-rc.1`: TUN на system-стеке с `auto_route` + `auto_redirect`, `route_address` — только `1.0.0.1/32`, outbound `direct` с `bind_interface`, сторож на 300 с. Форвардный путь — клиент в отдельном network namespace за veth-интерфейсом, которому до старта ядра выставлен `rp_filter = 1`; ядро на старте сбросило его в 0 (правка апстрима `7247a83`). Три круга: 9 соединений из 9 прошли через TUN — 6 форвардных из namespace (HTTP и HTTPS), 3 локальных; ошибок в логе нет, SSH через Tailscale не задет. После остановки `ip rule`, `ip -6 rule`, таблицы маршрутов и sysctl платы побайтно как до запуска, nftables — та же структура без учёта счётчиков. На этой плате `rp_filter` и форвардинг и до теста были 0 и 1, поэтому то, что апстрим больше не возвращает sysctl при остановке, здесь состояния не изменило. Namespace, veth и каталог стенда убраны.

Android, 2026-12-01: `libbox-1.14.6-lx.41.aar` в L×Box 2.26.0-dev.141 (пин `f77c70476`), эмулятор Android API 36.1 (не физическое устройство). javap биндинга совпадает с lx.40, sha256 AAR сходится с `SHA256SUMS` релиза, в `libbox.so` версия `1.14.6-lx.41`. Прошли: старт ядра, http и https, смена узла, стоп и старт, смена сети, DNS через `tls`, четыре режима авто-группы; priority failover — A→B 4 с, B→C 14–35 с, возврат 15–23 с. Дефектов ядра нет. Не проверялись: отказ узла под hold, UDP через группу. Замечание: после смены сети одна-две ошибки `use of closed network connection` у DNS `tls`, затем запросы идут.

Сделано до тега: dry run релизной матрицы — `lx-release` 46462873711 на `105e55ab4` (tag `v1.14.6-lx.41-rc.1-dryrun`), 13 сборок и AAR зелёные, все на go1.26.11, Win7 — на своём патченном тулчейне, publish пропущен. Нога `linux-musl/mipsle-softfloat` прошла со второй попытки: `downloads.openwrt.org` отдавал 503, а кэш тулчейна под новый `CRONET_GO_VERSION` был пуст; после прогона зеркала musl (46459574131, шесть арок) она берёт тулчейн из него. Darwin-ноги взяли раннер с третьей и пятой попытки.
