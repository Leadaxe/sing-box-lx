# SPEC: 155 — UPSTREAM_MIGRATION_1_15

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | R (sync) — перевод базы форка с линии 1.14 (`upstream/stable`) на линию 1.15 (`upstream/testing`) |
| Статус | I (implemented) — 2026-11-05: `lx-1.15` содержит `upstream/testing` (alpha.13 + 2), дальше ветка синкается срез за срезом (текущий — строкой ниже, ход — §5a); сборка и тесты зелёные, живой прогон на NanoPi, пререлизы `v1.15.0-lx.1-rc.N`, первый — 2026-11-05; в `lx` не вливается (§5); остаются хвосты §5a и прогон на Android |
| Ветка | `lx-1.15` от `lx` = `ec4b85566` (v1.14.4-lx.31), worktree `../sing-box-lx-1.15` с собственными копиями четырёх форк-сабмодулей (без симлинков) |
| Срез апстрима | `upstream/testing` = `6ce13cc068` (`v1.15.0-beta.8`, 2026-12-31), тринадцатый синк, в ветке `lx-1.15-sync-beta8`; первый проход шёл по `9f1cd1ef7` (alpha.13 + 2, 2026-11-03). Ветка перезаливается force-push'ем: хеши в §2–§4 верны для среза первого прохода |
| Связано | [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.ru.md), [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) (MASQUE), [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) (патч gvisor), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) (снимается), [117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117) (scope уже у нас); миграция 1.14 шла в ветке `lx-1.14` |

Решение владельца 2026-11-05: «сделаем ветку 1.15 и начнём в ней готовиться». Апстрим тогда
был на alpha.13, с 2026-12-12 он в бете. Линия живёт в своей ветке `lx-1.15`, выходит пререлизами
`v1.15.0-lx.1-rc.N` и в `lx` не вливается (§5).

## Оглавление

- [1. Что приносит 1.15](#1-что-приносит-115)
- [2. Зависимости и сабмодули](#2-зависимости-и-сабмодули)
- [3. Пробный мерж (2026-11-05, `--no-commit`, откачен)](#3-пробный-мерж-2026-11-05---no-commit-откачен)
- [4. Работы (порядок)](#4-работы-порядок)
- [5. Решения владельца (2026-11-05)](#5-решения-владельца-2026-11-05)
- [5a. Ход работ](#5a-ход-работ)
- [6. Критерии приёмки](#6-критерии-приёмки)

## 1. Что приносит 1.15

`upstream/stable..upstream/testing` = 44 коммита, 366 файлов, +20,8k/−6,0k. По весу для нас:

| Коммит | Суть | Что задевает у нас |
|---|---|---|
| `2a32d0a5d` Add go TUN stack, `3c5862c6b` Remove dependency on gVisor | Собственный TCP/IP-стек в `sing-tun` (`tun.Go`); gVisor убран из WG, Tailscale, OpenVPN, OpenConnect; тег `with_gvisor` исчез; опция TUN `stack` устарела (удаление в 1.17) | `LX_TAGS`, `lx-ci.yml`, `build_libbox`, форк-сабмодуль `gvisor` (патч 048), ~30 файлов `protocol/tailscale` с constraint `with_gvisor`, 28 lx-файлов в `transport/wireguard` поверх переписанного стека, `masque`-outbound на gVisor-стеке |
| `3ddbc0450` Add MASQUE support, `c14e9c15f` Rewrite HTTP proxy protocol | Endpoint'ы `masque-client`/`masque-server`, общий `transport/http`, CONNECT-UDP | Общие пакеты `protocol/masque`, `transport/masque` с нашим outbound; по символам пакетов столкновений нет (проверено по объявлениям верхнего уровня) — собирается рядом. Перевод на их транспорт — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) |
| `6231b40d7` Fix outbound group resolution and interruption for nested groups | `Selector.NewConnection`/`NewPacketConnection` удалены, `AttachConnection`, `flow_tracker` (позже заменён `adapter/host.go` в `1a55e9ed2`) | Хотфикс 064 и `SingPacketConn` снимаются; наша дельта `protocol/group` (019/054/020/073) ложится на переписанный `RealTag`/`Selected(network)` |
| `298e7af3e` Add tailcat support | Tailcat inbound/outbound, DERP `verify_client_*` | Пакет `protocol/tailscale` — наши 8 lx-файлов (status, toggle, control_https, headroom) |
| `b7eb47b30`, `7350365e7`, `32479aa1b`, `acc4693f7` auto-redirect на Android, bridge | — | Напрямую не задевает; меняет `route/`, `protocol/tun` |
| `bb2f9f454` Rework forward NAT, `a9077d3f7` backpressure, `1a55e9ed2` host flows, `9f1cd1ef7` close UDP on address change | Инфраструктура endpoint'ов: `UpstreamPort`, `WaitWriteInboundBuffers`, `adapter/host.go` | `protocol/wireguard/endpoint.go`, наши 020/097/106/112 |
| `da47aa948` certificate SHA-256 pinning, `b52cbde10` dns_server_address, `4ddc0dafe` Prefixable, `1ad040e34` schema validation | Опции и схема | `option/tls.go`, `option/wireguard.go` (конфликт), `sing-box schema` (наши типы опций) |
| `20fd7be5c` anytls в свою библиотеку, `d541b8cb8` | Зависимость `sing-anytls` | `protocol/anytls/outbound.go` (lx-маркер) |

Остальное (process search, cache file, mmap rule-sets, systemd, Xcode, docs) — без нашей дельты.

Старые 1.15-коммиты из прежних разборов (`Close idle connections`, `power report`, `Start(stage, scope)`,
`Fix UDP fragmentation`, `Fix interrupt group`) уже у нас через stable ([109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109), [117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117), [140](../051-UPSTREAM_MERGES/HISTORY.md#sync-140), [154](../051-UPSTREAM_MERGES/HISTORY.md#sync-154)).

## 2. Зависимости и сабмодули

Пины `testing` отличаются от наших на минуты — это те же снапшоты, снятые для другой ветки:

| Модуль | Наш пин (stable) | `testing` | Разница |
|---|---|---|---|
| `wireguard-go` | `e4d85ef2ed38` | `fdf0ad046586` | +2 коммита (`device: Add blocking per-peer packet injection`, `Apply pre-shared keys to lazily created peers`); нет в форке `lx-awg2-v007` (17 наших поверх merge-base) → merge в форк |
| `sing-tun` | `620991cbdec9` | `7ac0256fa09d` | +8 коммитов (routed port, forward NAT, blocking inbound write, flow judge без блокировки); нет в форке (13 наших) → merge в форк |
| `gvisor` | `20260727.0-sing-box-mod.1` | тот же, только `// indirect` | решение §5.1 |
| `utls` | v1.8.7 | v1.8.7 | без изменений |
| `quic-go` | mod.12 | mod.12 | без изменений |
| `tailscale` | `79c1732442a9` | `670967df7dbf` | не сабмодуль; в форке sagernet переписан netstack под `tun.Go` |
| `sing` | `5dc452e537bf` | `03a6cce64bf7` | рядом |
| `go.mod` `go` | 1.26.0 | **1.25.5** | у `testing` ниже, чем у `stable` — брать нашу; тулчейн 1.26.10 совпадает |

Теги `testing` по умолчанию: `with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_ccm,with_ocm,with_cloudflared,with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0` — без `with_gvisor`, с новыми `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`.

## 3. Пробный мерж (2026-11-05, `--no-commit`, откачен)

348 файлов, +20,1k/−4,7k. **18 конфликтов**: 15 по содержимому, 3 modify/delete.

| Файл | Хунков / строк | Ожидаемое разрешение |
|---|---|---|
| `transport/wireguard/endpoint.go` | 8 / 221 | Самый дорогой: наши 020/041/072/097/106/112 поверх `tun.Go`-стека и `UpstreamPort`/host flows. Руками, с чтением обеих сторон |
| `experimental/cachefile/cache.go` | 3 / 74 | Наш `// lx` (147 перехват cache.db) против буферизованной записи апстрима |
| `cmd/internal/build_libbox/main.go` | 1 / 67 | Наш набор тегов против удаления `with_gvisor` и новых тегов |
| `route/reference.go` | 1 / 34 | Наш `poolReferences` (109) против `OnDemand`/host |
| `option/wireguard.go` | 2 / 32 | Наши AWG-поля против `Prefixable`/валидации |
| `dns/transport/fakeip/store.go` | 1 / 31 | lx-маркер против буферизации |
| `protocol/tailscale/endpoint.go` | 3 / 31 | Наши status/toggle против tailcat и снятия gVisor |
| `experimental/deprecated/constants.go` | 1 / 27 | Наши deprecated-записи рядом с `stack` |
| `protocol/wireguard/endpoint.go` | 3 / 23 | 020/106 против `UpstreamPort`, scope |
| `protocol/http/outbound.go` | 1 / 20 | lx-маркер против переписанного HTTP-прокси |
| `experimental/cachefile/fakeip.go` | 1 / 19 | как `store.go` |
| `option/tailscale.go` | 1 / 8 | наши ключи против tailcat |
| `service/oomkiller/service.go` | 1 / 6 | |
| `transport/v2raygrpclite/server.go` | 1 / 5 | |
| `go.sum` | — | сторона апстрима + `go mod tidy`, `replace` на месте |
| `transport/wireguard/device_stack_gonet.go` | modify/delete | удалён апстримом; наша правка — один маркер; удалить, перенести смысл в новый стек. Сделано: шов [SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md) стоит в `transport/wireguard/device_stack.go` |
| `transport/openvpn/device_stack.go`, `transport/openconnect/device_stack.go` | modify/delete | то же. Сделано 2026-12-10: оба теперь дайлят через `transport/device/stack.go`, шов [SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md) стоит там |

Автослияние прошло ещё в 24 файлах с нашими маркерами (`common/dialer/default.go`, `route/route.go`,
`route/network.go`, `daemon/*`, `protocol/tun/inbound.go`, `transport/wireguard/port.go` …) — проверять
сборкой и сверкой «+/−»-строк по методу [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109) §3 п. 3, конфликтов там не будет.

Сборка после разрешения конфликтов не пройдёт без работ §4: `with_gvisor`-файлы, стек `masque`,
`SingPacketConn`.

## 4. Работы (порядок)

1. **Сабмодули первыми** (раннбук §1): merge `fdf0ad046586` в `wireguard-go` (`lx-awg2-v007`), merge
   `7ac0256fa09d` в `sing-tun` (`lx`), сверить дельту форков (AWG, [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md)), запушить до ядра.
2. **Мерж** `upstream/testing` в `lx-1.15`, 18 конфликтов по §3. `go.mod`: `go 1.26.0` наш.
3. **gVisor**: убрать `with_gvisor` из `LX_TAGS`, `lx-ci.yml`, `build_libbox`; снять constraint
   `with_gvisor` с наших файлов в `protocol/tailscale` и `lx-test`; `include/*_stub.go`. Судьба
   сабмодуля — §5.1.
4. **WireGuard-стек**: перенести 28 lx-файлов `transport/wireguard` на `tun.Go` — что из [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)/[072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md)/[097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)
   (lazy build, suspend, quiesce, connect deadline, peer session) опирается на gVisor-типы, выяснится
   сборкой. Замеры памяти [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) повторить: они сняты на gVisor.
5. **Группы**: снять [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) и `SingPacketConn` (тест [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) остаётся как страж), переложить [019](../019-URLTEST/SPEC.ru.md)/[054](../019-URLTEST/HISTORY.md#task-054)/[020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)/[073](../073-CHAIN/SPEC.ru.md)
   на `Selected(network)`/`RealTag(detour, network)`.
6. **MASQUE**: WARP-слой по [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) поверх апстримного
   `masque-client`; наш outbound `masque` (`protocol/masque/outbound.go`, `transport/masque/{masque,client_h2,profile,request}.go`,
   `connectip/`) жил рядом с ним в тех же пакетах с 2026-11-26 и удалён 2026-12-21 (решение 5.4).
7. **Теги LxBox/лаунчера**: пин `kCoreBuildTagsPin` без `with_gvisor` — задача в их репозиториях.
8. Сборка без тегов, с `LX_TAGS`, тесты затронутых пакетов, стенды `lx-test`, `lx-check`; кросс под
   android/linux/windows; dry run `lx-release.yml`.
9. Пререлизы `v1.15.0-lx.1-rc.N` с ветки `lx-1.15`; промоут в `lx` — решение §5.3.

## 5. Решения владельца (2026-11-05)

| # | Вопрос | Решение |
|---|---|---|
| 5.1 | Форк-сабмодуль `gvisor` (патч 048) | **Снимаем вместе с `with_gvisor`** — идём за апстримом. Дефект 048 (`handleConnecting` на занулённом `h`) проверить в `tun.Go` **по коду**, без стенда; результат — строкой в 048 |
| 5.2 | Релизная линия | **Только пререлизы с `lx-1.15`; в `lx` не вливаем.** `lx` остаётся на stable 1.14.x |
| 5.3 | Момент промоута | **Не раньше беты 1.15.** Бета вышла (`v1.15.0-beta.1`, 2026-12-12), промоута не было: `lx` остаётся на стабильной линии, 1.15 выходит из своей ветки, пока апстрим не переведёт 1.15 в `stable` ([ранбук §6.1](../../../docs-lx/lx-release-runbook.ru.md)) |
| 5.4 | MASQUE | **Апстримный `masque-client` с нашим тонким слоем — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), и рядом наш outbound `masque`** (2026-11-26: «добавь наш masque, чтобы он был рядом с masque-client»; оба типа доступны, `lx.masque.idle_timeout` снова действует для `masque`). Перед швами перепроверить, не появилось ли у апстрима своё под WARP (на `9f1cd1ef7` — нет: токен константой, `ADDRESS_REQUEST` безусловный, профилей нет). **С 2026-12-21 только `masque-client`:** outbound `masque` удалён из линии, `lx.masque.idle_timeout` действует на `masque-client` ([110 §12–13](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md)) |
| 5.5 | Новые теги апстрима `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` | **Брать в `LX_TAGS`** |
| 5.6 | `go.mod` `go` директива | **Свежая (наша 1.26.0)**, не 1.25.5 из `testing` |
| 5.7 | Порядок | Сначала отказ от gVisor (§4.3), потом остальное — иначе сборка не проходит |

## 5a. Ход работ

- 2026-11-05: §4.1 выполнен. Форки: `wireguard-go` ветка `lx-1.15` = `c1d6138` (merge `fdf0ad046586`; конфликт `device/send.go` — AWG-раскладка `outboundLayout` перенесена внутрь апстримного `newInputElement`, `InputPacket` у апстрима удалён, четыре lx-теста переведены на хелпер над `InputPackets`); `sing-tun` ветка `lx-1.15` = `02095c3` (merge `7ac0256fa09d`, 32 коммита; конфликт `stack_system.go` — поля [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) и апстримные `dispatchStage`/`processAccess` вместе). Тесты device/conn/tun и selfheal зелёные; `TestGoKernel*` в sing-tun падают «operation not permitted» и на чистом пине — нужен TUN, не регресс. Обе ветки запушены в форк-remote'ы; гитлинки в `lx-1.15` обновлены.

- 2026-11-05 (ночь): §4.2–4.6 выполнены первым проходом, merge-коммит в `lx-1.15` (сообщение коммита —
  полный перечень). Сборка без тегов, с `LX_TAGS` (+`with_lx_idle_suspend`), кросс linux/amd64,
  linux/arm64, android/arm64; `lx-check` на 9 конфигах; тесты всех пакетов и стенды `lx-test`
  (chain, conntest, initerr, startclose, zombie) зелёные. Снято: [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) (свой штамп очерёдности
  pause-событий — апстрим применяет событие в горутине `go updateNetworkPause()` сам), [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) (gVisor
  ушёл; проверка `tun.Go` по коду — в [SPEC 048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md)). Хотфикс [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) этой миграцией не снимался: его точка
  вызова в `selector.go` ушла ещё с синком v1.14.4 (группы разворачивает роутер), а неиспользуемая
  обёртка `SingPacketConn` удалена 2026-11-12 в обеих линиях. Открытые хвосты первого прохода:
  - ~~`Endpoint.ActiveTCPFlows()` возвращает 0 — у `tun.Go` нет счётчика established-потоков~~ — закрыто
    2026-12-11: стековое устройство считает TCP-соединения, которые в нём кончаются
    (`transport/wireguard/device_stack_flows_lx.go`, [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)).
  - ~~`on_demand` и `lx.wg.idle_suspend` — два механизма усыпления на одном устройстве~~ — закрыто
    2026-11-12: достижимость [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) берётся из апстримного `ReferenceManager`, свой обход и точки
    инвалидации в группах удалены; апстримные `on_demand` и пробуждение из транспорта идут через
    наш учёт состояний, ключи сочетаются (SPEC 020, слои 1–2). На устройстве не проверялось.
  - `lx.masque.idle_timeout`: с 2026-11-13 был ошибкой загрузки, с 2026-11-26 снова действует —
    для вернувшегося outbound `masque`, с 2026-12-19 и для `masque-client`, теперь только для него ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md)).
  - В `TestDevicePauseLeavesSocketOpen` первый bind порта в загруженном прогоне превышал 2 с —
    окно ожидания расширено до 10 с; причина не исследована.
  - AAR: `with_usbip` по-прежнему не включён (решение 5.5 касалось `LX_TAGS`).
  - [SPEC 162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md): уход клиента при обычном `http://`-запросе
    через `http`/`mixed` — чинится на этой линии в `transport/http` (на 1.14 не чиним, 2026-11-25).

- 2026-11-05 (утро): MASQUE переведён на апстримный `masque-client` с WARP-слоем
  ([110 §12](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md)); старый тип `masque` отдаёт
  поясняющую ошибку. Живой прогон на NanoPi (arm64, OpenWrt): WARP MASQUE h3/h2, WG и AWG через
  `detour` на `masque-client`, hysteria2 и vmess+ws+tls из публичной подписки — трафик идёт.
  Прогон нашёл дефект порта: ленивый WG-endpoint не получал `Initialize` и падал на первом dial —
  исправлено, тест проходит все стадии старта. Контрольные замеры на ядре 1.14 на том же хосте:
  прямой WG к WARP (UDP 2408) не проходит на обоих ядрах — сеть стенда; 93 vless-узла публичного
  списка мертвы на обоих ядрах. Не проверено вживую: Tailscale, OpenVPN, OpenConnect (нет стенда),
  idle-suspend (в сценарии узел был достижим и не усыплялся), TUN-inbound, Android.

- 2026-11-05: пререлиз **`v1.15.0-lx.1-rc.1`** срезан с `lx-1.15` (`52e257f44`) после зелёного dry run
  `lx-release.yml` (13 сборок, включая AAR и Win7). Нумерация `lx.N` у линии 1.15 своя, чтобы не
  занимать номера линии 1.14 — решение исполнителя, владелец может переименовать. Полигон для
  приёмки: NanoPi, `/root/lx15-test` (`README.txt`, `./run.sh <сценарий>`).

- 2026-11-12: после пререлиза. Профиль `cloudflare` не спускается на HTTP/1.1 ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), Ш8; перебор
  16 форм запроса на h1 туннеля не дал). В `lx-1.15` влит `lx` до `v1.14.4-lx.33`: объектный
  `lx.quic_sniff_decoy`, снятый `lx.awg_masquerade`, carrier-записи (SPEC [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), [153](../153-AWG_MASQUERADE_OVER_DETOUR/SPEC.ru.md)). Конфликты —
  доки и удалённый `protocol/masque/outbound.go`; его шов приманки заменён обёрткой
  `lxdatagram.Dialer` на UDP-диалере `masque-client`, она же вернула усечение датаграмм [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md),
  которого у `masque-client` в rc.1 не было. Тип в `outbound_type` на этой линии —
  `masque-client`. Доки (`README`, `lx-config` §4) переписаны под [SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md): в rc.1 они ещё
  называли WARP-слой несделанным. NanoPi: h3, h2, WG/AWG через `masque-client`, ленивый WG,
  hysteria2 из подписки — трафик идёт; `version: 1` с профилем отклоняется на старте.
  Хвосты первого прохода выше открыты.
- **2026-11-12, повторный синк после force-push `testing`** (`9f1cd1ef7` → `a13dbe1f7`). Ветка
  переписана: merge-base с ней откатился до `stable` `8eb4395a3`, прямой `git merge` сводил бы 85
  коммитов с их же прежними версиями. Сделано трёхсторонним слиянием с явной базой — прежним срезом
  (`git merge-tree --merge-base=9f1cd1ef7`), коммит записан мержем с вторым родителем `a13dbe1f7`;
  теперь merge-base == tip. Содержательная разница срезов — 29 файлов (+338/−146): зона
  link-local адресов в `common/dialer`, `common/listener`, DNS-роутер, `direct`, tailscale/tailcat,
  порядок закрытия auto-redirect, бампы `sing`, `sing-quic`, `quic-go` mod.13, `sing-tun` и др.
  Конфликтов два: `common/dialer/default.go` (апстримный блок зоны рядом со швом SPEC 139 — оставлены
  оба) и `go.sum`. Проверка на молчаливые потери: у каждого из 29 файлов разница с апстримом после
  мержа совпадает с нашей дельтой до него. Форк `sing-tun` влит тем же приёмом (`dev` тоже
  перезалит, база `7ac0256`, цель `79ed0653fdc6`): один конфликт в полях `System` — наши атомарные
  порты SPEC 040 плюс апстримное `identification`. Сборка darwin, linux arm64/mipsle, windows,
  android; тесты затронутых пакетов зелёные (`TestDevicePauseLeavesSocketOpen` один раз упал в
  общем прогоне на занятом UDP-порту, отдельно проходит). На NanoPi этот срез не гонялся.
- **2026-11-15, влит `lx` до `v1.14.4-lx.35` и третий синк с `testing`** (`a13dbe1f7` → `3dd8aa48d`,
  ветку снова перезалили, база явная). `lx.sniff_guard` (SPEC 060) заменил `lx.quic_sniff_decoy`:
  `masque-client` — узел охраны (h3 — `lxdatagram.Dialer` по тегу узла, h2 — открытие туннеля внутри
  `Node.Dial`), обёртка над outbound'ами получила вариант для HTTP-outbound'а 1.15. Сабмодули:
  `wireguard-go` — влит `lx-awg2-v007` (SPEC 041 по выбору, AWG 3.x без аллокаций), `sing-tun` — пин
  `testing` `40bd6cff5647` (тоже перезалит, база `79ed065`), `utls` — `v1.9.0-alpha.1`, как у `lx`.
  Синк `testing` после мержа `lx` изменил только 5 файлов доков: апстримные правки срезом уже пришли
  через `stable`. Проверка дельты по файлам — ни один не отдалился от апстрима. Сборка с тегами и без,
  кросс linux arm64/mipsle, windows, android; тесты затронутых пакетов зелёные, кроме сетевых
  `tlsfragment` (живой 1.1.1.1) и известного `TestQuiesceForShutdown*`.
- **2026-11-23, влит `lx` до `v1.14.4-lx.36` и четвёртый синк с `testing`** (`3dd8aa48d` → `039d829d2`,
  ветку снова перезалили). Из `lx`: SPEC 157 (замок записи DNS), 158 (буферы очереди WireGuard по
  размеру пакета — через форк; новый стенд-тест форка переведён на хелпер `InputPackets`, апстрим
  1.15 убрал `InputPacket`), 159 (`lxd`), синк `stable` от 2026-11-23. Мерж `lx` сам по себе не
  собирается: бэкпорты `stable` (резолвер для ECH, DNS-хук auto-redirect в `sing-tun`) написаны под
  API 1.14; их форма 1.15 пришла следующим мержем `testing`, после него сборка и тесты зелёные.
  Конфликты синка: ECH-запрос (наш `withoutSniffGuardLx` поверх апстримных query options),
  HTTP-outbound и `masque-client` (резолвер домена в `NewClientWithTLS`). Дельта по файлам: дальше от
  апстрима стал только `service/resolved/service.go` — это шов SPEC 157. `sing-tun` форк — пин
  `4486c14ba472` (перезалит, база `40bd6cf`).

- **2026-11-26, влит `lx` до `v1.14.4-lx.37-rc.2` и пятый синк с `testing`** (`039d829d2` →
  `bce809172`, снова перезалит). Из `lx`: SPEC 138, 163, 164 (`with_lx_impair` в `LX_TAGS` и AAR), 165,
  атомарный selector, исправления аудита, синк `stable` SPEC 166 (хотфиксы 161/130/157/045 сняты, как на
  `lx`). Правило разрешения: апстримный файл без дельты `lx` остаётся версией 1.15 (все 64 коммита
  `stable` из синка 166 по заголовкам есть в `testing`), его правки приносит мерж `testing`. Ловушка:
  швы, появившиеся внутри разрешения мержа `stable` (не отдельным коммитом), это правило по авторству
  не видит — так потерялся случай SPEC 148 в `resetDue`; найден точной сверкой дельты по файлам
  (`stable..lx` против `testing..lx-1.15`) и возвращён. Защита issue #75 переложена на атомарное
  устройство 1.15, gVisor-файлы `device_stack_close_lx.go`/`device_stack_coalesce_lx.go` сняты.
  По решению владельца вернулся outbound `masque` (решение 5.4); `mtu_align`, `sniff_guard` и
  `copyAlignable` SPEC 165 знают оба типа. Сабмодули: `wireguard-go` — влит `lx-awg2` `5e0ba64`
  (пин `testing` `57cdac3` у апстрима уже не найти: `dev` перезалит 11-26; по содержимому это
  `afd160a` плюс два коммита, которые у нас уже есть — предположение); `sing-tun` — пин `testing`
  `2e93ae4`, из нашего остался только SPEC 040 (SPEC 130 снят: апстрим убрал наблюдатель реестра).
  Сборка с тегами и без, кросс linux amd64/arm64 и windows, AAR через gomobile; vet; тесты затронутых
  пакетов и `lx-check`. `masque`: юнит-тест адаптера (UDP в обе стороны, Close во время Read, -race),
  `sing-box check` с `masque` и `masque-client` в одном конфиге; вживую не проверено — петля на
  127.0.0.1 к апстримному `masque-server` не пропускает трафик к адресам той же машины и у
  `masque-client` тоже. `testing` после среза ушёл вперёд (`3e6a65787`: Go 1.26, tailscale v1.106.1,
  quic-go v0.66, новые пины форков) — следующий синк.

- **2026-11-26, шестой синк с `testing` (`bce809172` → `3e6a65787`) и `lx` до `v1.14.4-lx.37-rc.3`.**
  `testing` требует `go 1.26.11` (`go.version` go1.26.11; нога Windows 7 в релизе — Go 1.27.4 по
  скрипту апстрима), quic-go 0.66, tailscale 1.106.1, sing-tun `24464fe` и новый `wireguard-go`
  `5825d80`: апстрим перестроил датаплейн (slab `packetBuf`, малые буферы, очереди, PQ), ядро зовёт
  новый `conn.ReceiveFunc(slab, []ReceivedPacket)`. Форк `lx-1.15` слит с ним по решениям владельца
  от 2026-11-26 (SPEC 158/160): AWG-раскладка — свой буфер на пакет при S4 или хвостах 3.x;
  `send_by_mtu` по умолчанию `false`, `true` — чтение в свой буфер; новый `receive_copy`
  (по умолчанию `memory`); `read_datagram_count` принимается с предупреждением и ничего не делает;
  уборка сообщений SPEC 160 и обнуление reserved — апстримные. Формат на проводе AWG не задет: бит
  повтора ставится только гибридным рукопожатиям, приём AWG читает тип по 32 битам. Проверено:
  тесты форка (в т.ч. пачка TUN в общем slab'е под S4 = 100 и хвостами, красный при мутации), стенд
  старый↔новый на 127.0.0.1 — WG, AWG 2.x с H-заголовками за 2³¹, AWG 3.x, 20 МБ в обе стороны
  (reserved на таком стенде не проверяется ни на одном ядре), lx-ci, AAR и APK LxBox. Не
  проверено: живой AWG/WARP, замер `send_by_mtu` на NanoPi. Тем же пушем — SPEC 162 (issue #84).
- **2026-12-09, влит `lx` до `v1.14.8-lx.52` + 2 (`555240438`) и седьмой синк с `testing`**
  (`3e6a65787` → `bbfdc9d5c`, `1.15.0-alpha.18`; ветку снова перезалили, база явная; 126 файлов,
  +3691/−1842). Из `lx` пришло всё с `lx.37-rc.3` по `lx.52`: режимы `urltest`
  ([019](../019-URLTEST/SPEC.ru.md)) с редакцией `fastest`, счётчики правил
  ([167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md)), STUN через роутер и потолок RTO (139 §3.5,
  [170](../170-STUN_NAT_TYPE_RTO_CAP/SPEC.ru.md)), инспектор rule-set
  ([174](../174-RULE_SET_INSPECT/SPEC.ru.md)), `ClearDNSCache`, лёгкий `GetGroups` и `GetGroup`, `lxd`
  (состояние Tailscale, автоуборка, `update` — [129](../129-LXD_UPDATE/SPEC.ru.md)), повтор DNS по UDP,
  синки `stable` до `v1.14.8` + 5. Порядок прежний: форки, мерж `lx`, синк `testing`; мерж `lx` сам по
  себе не собирается (бэкпорты `stable` под API 1.14), собирается после синка.
  - Форки. `wireguard-go` `lx-1.15` = `79944c3`: приманки и junk AWG без байтов reserved
    ([026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md)) переложены на многосокетный путь отправки 1.15 —
    `SendVerbatim` рядом с апстримным `SendTo`; пин апстрима прежний (`5825d80`). `sing-tun`
    `lx-1.15` = `49887af`: пин `testing` `decb0699c650` (перезалит, база `24464fe`; конфликт в полях
    `System` — наши атомарные поля SPEC 040 и апстримное `udpDelivered`), сверху исчерпание
    дескрипторов (040) и возврат `rp_filter` ([173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md)).
  - Правило разрешения. Апстримный файл без дельты `lx` остаётся версией 1.15; с дельтой, которая в
    диапазоне не менялась, — тоже; с изменившейся — 3-way от «чистой базы» (файл `stable`, слитый с
    базой мержа).
  - SPEC 161 в форме 1.15. Апстрим в `alpha.18` убрал свои ограничения обмена CONNECT, как раньше в
    `stable` (`67e6c92cd`). Обёртка `protocol/http/handshake_lx.go` линии 1.14 стоит над клиентом из
    `sing`, которого HTTP-outbound 1.15 не использует, поэтому не взята. Вместо неё
    `transport/http/handshake_lx.go` (`handshakeContextLx`, `C.TCPTimeout`) в трёх местах, где
    ограничение стояло у апстрима: `connectAndClose`, `roundTripHTTP2`, `openTunnelHTTP1AndClose`.
    Вставки стоят на местах снятых строк апстрима: разница срезов по `client_h2.go` и
    `tunnel_client.go` — только эти три удаления, код, который отвязывает контекст рукопожатия от
    установленного соединения, не менялся. Стражи для CONNECT по HTTP/1:
    `TestLXConnectHandshakeBounded` (молчащий прокси; красный без ограничения) и
    `TestLXConnectHandshakeBoundLeavesTunnel` (туннель работает после срока; красный, если
    соединение остаётся привязано к контексту). h2 и туннель `masque-client` своего теста не имеют.
    SOCKS — швы `lxhandshake`, как на `lx`.
  - Переложено под API 1.15: шов счётчиков SPEC 167 в `protocol/tun/inbound.go` (на
    `adapter.JudgeFlow`); обход IP-наборов инспектора SPEC 174 на `ipset.Set` (`Ranges4`/`Ranges6`);
    `trusttunnel` на новый API `sing-quic`; `daemon/started_service*.pb.go` перегенерированы
    (апстримный `TailscaleReauthenticate`). `protocol/tailscale/start_failure_lx.go`
    ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)) пришёл под тегом `with_gvisor`, которого на
    этой линии нет, и в сборку не попадал — переведён на `with_tailscale`. `pion/dtls`
    3.1.13 выше апстримного пина сохранён.
  - Два теста из `lx` подогнаны под поведение линии. Снимок `FormatConfig`: умолчание
    `send_by_mtu` здесь `false`, канонизация убирает его, а не `true`. Счётчик оборотов пула fakeip
    (SPEC 139): апстрим в `alpha.18` переписал хранилище — адреса резервируются на несколько выдач
    вперёд, и старые записи этих адресов стираются уже при резервации, так что домен теряет адрес
    раньше, чем до него дойдёт указатель пула. Счётчик считает оборот по-прежнему, в момент, когда
    указатель возвращается к началу диапазона.
  - Отличие от 1.14 для потребителя: инспектор rule-set печатает одиночный адрес без маски
    (`1.2.3.4`, на 1.14 — `1.2.3.4/32`), как сам апстрим на этой линии.
  - Сверка дельты (`stable..lx` против `testing..lx-1.15`, numstat по файлам): из 134 апстримных
    файлов с нашей дельтой 125 изменились на обеих линиях одинаково, 9 объяснены — генерация
    `*.pb.go`, `go.mod`/`go.sum` (и в `test/`), другая форма SPEC 161.
  - Проверено: сборка всех пакетов с `LX_TAGS` (+`with_lx_idle_suspend`) и без тегов, `go vet` с
    тестами, gofmt lx-файлов; тесты `common/srs`, `protocol/group`, `common/lxhandshake`,
    `protocol/socks`, `protocol/http`, `transport/http`, selfheal-тесты `sing-tun`, тест SPEC 026
    форка (красный при мутации); `lx-ci` на ветке зелёный целиком
    ([48190706562](https://github.com/Leadaxe/sing-box-lx/actions/runs/48190706562)). Loopback-стенд на 127.0.0.1: бинарь линии как прокси через свои
    `http`- и `socks`-узлы, данные идут по туннелю после 18 с простоя (дольше срока рукопожатия).
  - Для L×Box. AAR: `lx-build` [48188822671](https://github.com/Leadaxe/sing-box-lx/actions/runs/48188822671)
    с коммита `fd6f819ae` (дальше в ветке — только тесты и доки), артефакт
    `android-aar-lx-1.15-sync-20261209`, sha256 `libbox.aar` =
    `2cc4209b68086bd236d4c6d483e37b422a22c01ab04848e7bc306f5fad485faa`. Java-поверхность против AAR
    `v1.14.7-lx.49` из рабочей копии L×Box: ни один класс или метод не убран и не изменён; Go-сторона
    `experimental/libbox` против `lx` (`lx.52`) отличается только добавлениями; приложению
    обязательны два новых метода `PlatformInterface` (`usePlatformAutoRedirect`,
    `createAutoRedirect`), остальное — добавления. `sing-box check` бинарём линии принимает конфиги
    генератора L×Box develop: golden `avd_v0` и `rich_v0` (без локальных rule-set'ов фикстуры), блоки
    `lx.detour.mtu_align`, `lx.sniff_guard`, `lx.masque`, outbound `masque`, режимы `urltest`.
    Предупреждения: `stack` у TUN устарел (`gvisor` и `mixed` без `with_gvisor` молча становятся
    собственным стеком `sing-tun`), `read_datagram_count` ничего не делает.
  - Не проверено: живая сеть, NanoPi, устройство; сборка APK с этим AAR; h2-путь CONNECT и туннель
    под молчащим прокси. `TestQuiesceForShutdownClosesSocket` на macOS падает на предусловии
    (порт) — то же отмечено в записи от 2026-11-15, на прежнем срезе заново не сверялось; в CI на
    Linux проходит.
- **2026-12-10, влит `lx` до `e5501c16f` (`v1.14.8-lx.52` + 36, невыпущенное `lx.53`)**, шесть
  слияний `lx` (`14d080c22` … `233fcd7a0`), без синка с `testing`.
  - Самовосстановление WireGuard под постоянным трафиком ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)):
    `wireguard-go` `lx-1.15` = `fd44b0d` (`79944c3` плюс то же исправление); входящий гитлинк `lx` не принят.
  - Строки лога `auto_redirect` о сохранении и возврате `rp_filter`
    ([173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md)): `sing-tun` `lx-1.15` = `7e38043`.
  - Спеки на английском с русскими копиями `.ru.md` и цель `lx-docs-check`; тексты линии 1.15
    сохранены и переведены.
  - Задача [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md) не перенесена: зависание сидит в
    gVisor-netstack tailscale линии 1.14, которого на этой линии нет. Свой страж на `tun.Go`
    (`close_open_flows_lx_test.go`): 300 TCP-соединений внутри netstack, затем закрытие ядра под пределом 10 с.
  - Задача [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) в форме 1.15: точки входа 1.14 здесь
    нет, поэтому `NewPacketConnectionEx` оборачивает соединение сроком `udp_timeout`; тест стенда без правки красный.
  - Предел времени соединения [052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md) распространён на общий стек
    `transport/device` (openvpn, openconnect, endpoint'ы и outbound masque); `lx-ci` гоняет его тесты.
  - Два неполных переноса кода 1.14, найденные при перечитывании, исправлены, оба красные до правки: пробуждение
    сети начинает новую сессию пиров ([114 §2](../114-WG_PEER_STATUS/SPEC.ru.md), бывшая 145), и пробуждение сети
    после предварительного прохода остановки больше не поднимает устройство ([030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md)).
    Нестабильность тестов quiesce на macOS (см. запись от 2026-12-09) давала собственная проба порта теста: она
    занимала порт, пока устройство его открывало; проба больше не занимает порт.
  - Не проверено: устройство, живой tailnet.
- **2026-12-11, влит `lx` до `4773043b9` (`v1.14.8-lx.52` + 92, невыпущенное `lx.53`)**, одно слияние
  `lx`, без синка с `testing`; гитлинки форк-сабмодулей не сдвинулись.
  - Работа `lxd` из [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.ru.md) (`daemon.json` по секциям, своя папка
    ядра, старый плоский вид переводит сам демон, `lxd update` сохраняет `daemon.json` для отката,
    каталоги узлов `0700`) и [182](../182-LXD_CORE_CLOSE_DEADLINE/SPEC.ru.md)
    (срок на закрытие ядра, procd `respawn 3600 5 0`) вошла как на `lx`: затронутые файлы `lxd/` на этой линии
    не отличались, а опции Tailscale, на которые они опираются (`state_directory`, `taildrop_directory`),
    раскрываются здесь так же. [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) и [183](../183-LXD_FOREIGN_DIRS/SPEC.ru.md),
    FEATURE 022 SECURITY — только документы.
  - Единственная вставка 182 в апстримный файл, `defer s.observeCloseLx()()` первой инструкцией `Box.Close`,
    стоит на том же месте: `Box.Close` линии 1.15 того же вида, а `Start` и `PreStart` при неудачном старте
    зовут `s.Close()`. Тесты `BoxClose` гоняет `lx-ci` фильтром корневого пакета; без строки тесты обычного
    закрытия и закрытия при неудачном старте красные.
  - Правка комментария в `close_netstack_lx.go` (178) не принята: файла на этой линии нет; спека 178 сохраняет
    абзац о линии 1.15 рядом с новым текстом `lx`.
  - Не проверено: роутер, procd, живой tailnet.
- **2026-12-11, влит `lx` до `8456c71f3` (`v1.14.8-lx.52` + 112, невыпущенное `lx.53`)**, одно слияние
  `lx`, без синка с `testing`; гитлинки форк-сабмодулей не сдвинулись.
  - [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) (файлы Taildrop принадлежат `taildrop_owner`) и
    [183](../183-LXD_FOREIGN_DIRS/SPEC.ru.md) (надёжные папки, отказ старта при чужой папке состояния с ожиданием,
    пределы перезапусков procd `respawn 600 5 10` и systemd `StartLimitBurst=10`) вошли как на `lx`: `lxd/`
    побайтно совпадает с `lx`.
  - Хук 181 стоит там же, где на 1.14: в собственном приёмнике Taildrop sing-box сразу после открытия
    недокачанного файла, и при докачке тоже; Tailscale 1.106 в этот путь не входит. Тест владельца был собран под
    `with_gvisor` и здесь не компилировался бы; теперь он `with_tailscale && unix`, без вставки красный. Шаг
    `lx-ci` под root встал рядом с шагом HTTP этой линии.
  - Не проверено: тесты под root (их гоняет `lx-ci`), роутер, живой tailnet.
- **2026-12-11, влит `lx` до `acbcc45ec` (`v1.14.9-lx.54` + 3 коммита документов)**, один мерж `lx`,
  без синка `testing`; гитлинк `sing-tun` сдвинут на `7934284` (ниже), остальные гитлинки форков не двигались.
  - REALITY `client_version` ([053](../053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) §1.5) и срок CONNECT-IP у
    outbound `masque` ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.ru.md) §2.4) пришли как на `lx`: файлы REALITY
    на обеих линиях одинаковы, а outbound `masque` отличается только двумя строками устройства. Endpoint
    апстрима `masque-client` и так ограничивает открытие туннеля сроком 15 с.
  - Синк апстрима `v1.14.9`, пришедший с `lx` (`upstream/stable` `45705f2fd`), не переносится: апстримные
    файлы, `go.mod`, `test/go.*`, `upstream.version`, `docs/changelog.md` и гитлинки `clients/*`
    остаются как в `testing` `bbfdc9d5c`. Из трёх его исправлений `61c433762` (горутина, которую оставлял
    неудачный дозвон транспортов v2ray HTTP/2 и gRPC lite) и `62d6fd375` (`loopback_address` отклоняется в
    сборках App Store) перенесены бэкпортами как есть, отдельными коммитами. Для `8bc288a08` (macOS auto route) его
    коммиты sing-tun `076c8b8` и `9920e84` влиты в ветку `lx-1.15` форка (`7934284`, мерж апстримного
    `9920e8469dfc` без конфликтов); гитлинк указывает туда. `upstream/testing` с тех пор перезалит поверх `v1.14.9` и несёт все три.
  - Не проверено: устройство, живой WARP.
- **2026-12-12, восьмой синк с `testing`** (`bbfdc9d5c` → `f2f39e661`, `v1.15.0-beta.1`, первая бета
  апстрима). Ветку снова перезалили, теперь поверх `v1.14.9`; `bbfdc9d5c` в неё не входит. Мерж
  трёхсторонний с явной базой `bbfdc9d5c` (`git merge-tree --merge-base`), оформлен merge-коммитом со
  вторым родителем `upstream/testing`, так что следующий синк считается от `f2f39e661`. У апстрима 156
  файлов, конфликтов 17, все на швах lx.
  - Форки. `sing-tun` `lx-1.15` = `0aaab12`: влит апстримный `5f062b671157` (пин `go.mod`) с базой
    `decb0699c650`, без конфликтов, дельта lx против апстрима до и после совпадает байт в байт.
    `wireguard-go` и `utls` не двигались.
  - MASQUE ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md)). Апстрим `c0a7b0242` добавил в
    `masque-client` ключи `protocol`, `http2_connect_mode`, `capsule_include_context_id` и `address`.
    Три шва профиля `cloudflare` значат там то же самое: токен `cf-connect-ip`, статические адреса без
    ADDRESS_REQUEST, капсулы DATAGRAM без context ID на потоке. Профиль теперь заполняет эти апстримные ключи,
    если конфиг их не задал; наш собственный ключ `address` снят (у апстрима то же имя, тип и смысл; автослияние
    оставило оба, и внешний затенял наш). Швом остался обычный CONNECT на HTTP/2 с `Cf-Connect-Proto`/`Pq-Enabled`
    и `Capsule-Protocol`: апстримный режим `plain` не шлёт `Capsule-Protocol`, против WARP не проверялся. Срок
    CONNECT на HTTP/3, настройка `0x276` и отказ от HTTP/1.1 не менялись. Апстримный `597cf4e12` (HTTP/3 уходит на
    фоллбэк по таймауту QUIC-рукопожатия) — другое место, чем наш срок (молчание после рукопожатия); остались оба, но
    теперь влияют друг на друга: при разрешённом фоллбэке версий QUIC-дозвон апстрима получает половину оставшегося
    срока, поэтому внутри нашего бюджета 3 с QUIC-рукопожатие профиля `cloudflare` ограничено 1,5 с (раньше рукопожатие
    и ответ CONNECT делили 3 с). Против WARP не проверено; на медленном пути переход на HTTP/2 случится раньше.
  - HTTP/2 на `net/http` (`transport/http2client`). SPEC 161: апстрим по-прежнему не ограничивает обмен CONNECT;
    `handshakeContextLx` стоит в `roundTripHTTP2`, `connectAndClose`, `openTunnelHTTP1AndClose` и в `openStream`
    HTTP/3. v2ray HTTP и gRPC lite: наши правки утечки при неудачном дозвоне поглотил `http2client`; пути SPEC 093
    перенесены на новые клиент и сервер gRPC lite; тесты SPEC 082 сохранили половину про чтение тела, половина про
    отложенную установку ушла вместе с кодом, который проверяла.
  - Перенесено: SPEC 092 на новое место создания поставщиков сертификатов (`89a10bd48`, до endpoint'ов);
    SPEC 175 внутрь новой стадии `Start` поставщика сертификатов Tailscale; поля роутера SPEC 020/046/167 поверх
    апстримных уровней поиска процесса; REALITY сохраняет освобождение SPEC 122 с апстримным обёрнутым conn
    фоллбэка; `file_descriptor` у TUN апстрим убрал, в `protocol/tun/inbound.go` остались только наши швы.
  - `with_ikev2` (новый endpoint апстрима) — в `LX_TAGS`, в базовом наборе `lx-ci` и в AAR, как `with_openvpn`.
  - Сверка дельты: numstat по файлам `bbfdc9d5c..` до против `f2f39e661..` после — 27 расхождений, все
    объяснены (швы выше и апстримный код, который был у нас раньше базы: `UnderAppStore`, `build.yml`).
  - Проверено: сборка с `LX_TAGS` и без тегов; тесты `transport/http`, `http2client`, `transport/masque`,
    `protocol/masque`, `v2raygrpclite`, `v2rayhttp`, `v2rayxhttp`, `trusttunnel` (с `TestHTTP2Preface`),
    `common/tls`, `transport/wireguard`, `protocol/wireguard`, `protocol/group`, `protocol/tailscale`,
    `protocol/tun`, `route`, `option`, `daemon` и корневого пакета; `lx-ci` на ветке зелёный
    ([49006857651](https://github.com/Leadaxe/sing-box-lx/actions/runs/49006857651)).
  - Не проверено: живой WARP, IKEv2 против сервера, устройство, AAR этого среза.
- **2026-12-19, `lx` влит до `61884abf1` (`v1.14.9-lx.56` + 23) и девятый синк с `testing`**
  (`f2f39e661` → `cabe4b238`, `v1.15.0-beta.3` + 7, 190 коммитов поверх `36e3f16fb`). Ветку снова
  перезалили; `f2f39e661` в неё не входит, поэтому трёхсторонний мерж берёт его явной базой и записан со
  вторым родителем `upstream/testing`. Мержи: `be825e366` и `4b803aebf` (`lx`, с `lx.fast_fail` из
  [187](../187-FAST_FAIL/SPEC.ru.md) и снятием хотфиксов 2026-12-14), `a9ed5b201` (`testing`).
  - Форки. `sing-tun` `lx-1.15` = `9bd8573` (апстрим `1f4fbb5fdec8`, без конфликтов), `wireguard-go` `lx-1.15`
    = `3fcd424` (апстрим `1f513125c8ed`: порт сохраняется после неудачного bind); дельта lx у обоих до и после
    одна и та же. `utls` не двигался.
  - libbox на sing-ffi (`f084c7b87`): апстрим убрал gomobile, `cmd/internal/build_libbox` и итераторы. Типы lx
    в `experimental/libbox` переведены в ту же форму — значения с полями-срезами, результаты по значению,
    колбэки хендлеров по значению; Java/Kotlin-API AAR меняется и у апстримных, и у наших типов. AAR
    собирает `make -f Makefile.lx lx-libbox`: копия `ffi.json` с тегами lx (без `with_clash_api`, `with_usbip`,
    плюс `with_xhttp`, `with_awg`, `with_lx_command`, `with_lx_chain`, `with_lx_idle_suspend`,
    `with_trusttunnel`, `with_lx_impair`) и NDK нашего CI; его вызывают `lx-ci`, `lx-build` и `lx-release`.
    Аккумулятор SPEC 016 ушёл вместе с апстримным `Connections`, его мьютекс возвращён в новый тип; от части 3 SPEC 184 остались прокси
    слушателя и освобождение network manager.
  - TLS `fragment` — один метод (`segment`, `disorder`, `record`); `record_fragment` и булево значение
    апстрим объявил устаревшими. SPEC 060/156/163/165 стоят на методе; явный `record_fragment: false`
    хранит `RecordFragmentSetLx` и пишет обратно. REALITY теперь сам оборачивает ClientHello (как SPEC 088) и
    снял фильтр MLKEM (как SPEC 083).
  - Апстримные снифферы WireGuard и Tailscale disco заменили наши; имя протокола — `tailscale-disco`. Формы
    WireGuard, которые апстримный не берёт (reserved-байты WARP, транспортные пакеты), остались в
    `sniff.WireGuardLx` после него.
  - `resolveOutbound` принимает metadata; `lx.fast_fail` резолвит на копии. S1–S20 проходят на 1.15.
  - Endpoint WireGuard на апстримном флаге `idle`; `RebindIfSessionStale` не трогает спящее или
    приостановленное устройство, как апстримный `BindUpdate`. SPEC 161 стоит в `openHTTP2` (собственный
    таймаут открытия HTTP/3 у апстрима остаётся); SPEC 093 — на пути запроса gRPC lite. SPEC 179 снят:
    апстрим сам применяет `udp_timeout`.
  - `pion/dtls` v3.1.16 и `klauspost/compress` v1.20.5 оставлены впереди пинов апстрима.
  - Проверено: сборка с `LX_TAGS`, без тегов, linux/arm64; `go vet` дерева с `LX_TAGS`; тесты `route`,
    `option`, `common/tls`, `common/tlsfragment`, `common/sniff`, `transport/wireguard`, `transport/http`,
    `transport/v2raygrpclite`, `transport/v2rayxhttp`, `protocol/masque`, `protocol/wireguard`,
    `protocol/openvpn`, `protocol/openconnect`, `protocol/tailscale` (UDP), `experimental/libbox`, `daemon`;
    `lx-ci` на ветке.
  - Не проверено: AAR на устройстве и в L×Box, живой WARP, IKEv2 и SSTP против сервера.

- **2026-12-24, десятый синк с `testing`** (`cabe4b238` → `744473e94`, 198 коммитов), в ветке
  `lx-1.15-sync-20261224`. Апстрим вынес WireGuard и Tailscale из `wireguard-go` и форка Tailscale
  в `sing-wireguard` и `sing-tailscale` (`916921c7f`).
  - Форки. Новые: `sing-wireguard` (тайминги AWG 3.x, MAC по слову типа с провода, `RequestHandshake`,
    `SendResponse`, `SendHandshake`, прослушивание прощает отсутствие семейства адресов, сон сначала закрывает сокеты, ответ с cookie не затирает байты за типом) и `sing-tailscale` (путь, последнее
    рукопожатие, Health, вход с новым ключом, `OnCreate` и ID отправителя у Taildrop). `sing-tun` = `eec8477`: `spliceCheckUpload`
    больше нет, наш таймер полузакрытого соединения взводится в `spliceFlushUpload`. `sing-quic` снят
    ([193](../193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md)). `wireguard-go` остался собеседником для тестов AmneziaWG.
  - WireGuard. `transport/wireguard` теперь целиком наш: `awg_layer.go` и `awg_template.go` (AmneziaWG),
    `link_lx.go` (через него идёт каждая датаграмма), `link_heal_lx.go`, `link_refusal_lx.go`, `link_detour_lx.go`.
    `protocol/wireguard/endpoint.go` — апстримный со швами; `tunnel_lx.go` делает туннель заменяемым,
    `flows_lx.go` считает TCP-соединения, `endpoint_start_lx.go` — наши старт и закрытие.
  - Сняты вместе с кодом, который правили: [111](../111-TAILSCALE_CONTROL_NOISE_443/SPEC.ru.md),
    [112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.ru.md), [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md),
    остаток [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md); `lx.wg.buffers` ничего не делает
    ([158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md)).
  - `masque-client`: апстрим переименовал `capsule_include_context_id` в `disable_capsule_context_id` и перевернул
    смысл. Старый ключ — ошибка загрузки с подсказкой, что писать; профиль `cloudflare` ставит новый.
  - Ссылки на outbound теперь несут параметры (`OutboundReference`); наши проходы по конфигу читают теги.
    Автослияние оставило неверные номера потоков в `started_service_grpc.pb.go`; файл перегенерирован.
  - NetBird пришёл с кодом, в наши теги не входит.
  - Проверено: `go vet` и тесты дерева с `LX_TAGS` на darwin; `lx-ci` на ветке; слой AmneziaWG против форка
    (11 профилей, инициатор с обеих сторон, cookie под нагрузкой); два ядра через loopback, это против
    `v1.15.0-lx.1-rc.10` в обе стороны (WireGuard, AWG 1, 2, 3.1).
  - Не проверено: живые серверы WARP, AWG и Tailscale, устройство, AAR, цена на пакет на роутере.

- **2026-12-25, `lx` влит до `18c801bbe` (`v1.14.11-lx.61`)**, в ветке `lx-1.15-rc12-tails`; синка `testing` не было.
  - Правки линии 1.14 после прошлого мержа (2026-12-22) уже перенесены сюда по одной, каждая своим коммитом,
    а три порта lx.61 пришли с этой линии, поэтому мерж не меняет код 1.15, кроме счётчиков трафика пакетного
    чтения в `common/lxdatagram`. Вершина `upstream/stable`, `404d5d746`, пришла вместе с `testing`.
  - Не взято: разделы changelog lx.60 и lx.61 (заметки в `docs-lx/releases/` взяты), форки
    `sing-quic`, `gvisor` и `wireguard-go` линии 1.14, outbound `masque`.
  - После мержа: `protoc-gen-go-grpc` v1.6.2, как у апстрима, версия `gofumpt` запинена; `sing-tun` = `bcbfab1`
    ([205](../205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.ru.md)).
  - Сверка дельты: numstat по файлам против `upstream/testing` до и после мержа — отличаются только названные здесь
    файлы и записи о линии 1.14.

- **2026-12-28, одиннадцатый синк с `testing`** (`744473e94` → `c2884a85c`, около 57 коммитов, 250 файлов; ветка снова
  перезалита, база явная), в ветке `lx-sync-rc16` от `v1.15.0-lx.1-rc.15`.
  - Форки: `sing-wireguard` на `f65efc98dbd8`, `sing-tailscale` на `b7f6094fbc98`, `sing-tun` на `a487cbded42e`, все
    тоже перезалиты. `sing-wireguard`: у линка состояния апстрима, а `RebindFresh` запускает линк, первый bind
    которого не удался, и не сообщает о сокете, которого нет.
  - `on_demand`. У апстрима такой endpoint стартует спящим и, пока спит, отказывает соединению; будит его только
    менеджер ссылок и говорит о решении один раз. WireGuard сохраняет наше пробуждение от соединения
    ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)) и сам возвращает сон. У остальных: участники работающей группы
    `urltest` считаются занятыми (`probedMembersLx`), команды `tools` будят свой endpoint, Tailscale помнит
    последний приказ через свой выключатель ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md)), удержанный
    `masque-client` обращением не будится ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md), R4, R7).
  - MASQUE: апстрим отменяет попытку через её контекст; наша отметка осталась рядом, причины отмены наши, поэтому
    пауза не считается сбоем пути.
  - Tailscale: каталог состояния под замком; испорченное состояние откладывается только под ним
    ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)).
  - `urltest`: апстрим заново взводит таймер после прогона; наше окно свежести осталось, `failover` и `round_robin`
    до апстримной строки не доходят.
  - `wintun.dll` больше не внутри `sing-tun`: она едет в архивах Windows, сверенная с хешем, которого требует
    `sing-tun`, и в наборе файлов службы ([103](../103-LXD_WINDOWS_SERVICE/SPEC.ru.md)).
  - Сверка дельты: у каждого из 46 файлов, которые правят обе стороны, разница с апстримом до и после одна и та же,
    кроме `protocol/tailscale/{endpoint,port}.go`, `protocol/wireguard/{endpoint,peer}.go`, `route/reference.go`,
    `transport/masque/client.go` и швов `common/tls`, подогнанных под новые типы.
  - Проверено: `lx-ci` на ветке.
  - Не проверено: устройство, AAR, живые WARP, AWG и Tailscale, цена на пакет на роутере.

- **2027-01-01, тринадцатый синк с `testing`** (`1914b7044e` → `6ce13cc068`, `v1.15.0-beta.8`; 80 файлов, +836/−665;
  ветка снова перезалита, база явная), в ветке `lx-1.15-sync-beta8` от `225b9a080`.
  - Апстрим убрал менеджер endpoint'ов: их создаёт, сортирует, запускает и перечисляет менеджер outbound'ов. Наш слой
    переехал туда: параллельное закрытие со сторожем ([030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md)), отдельная стадия для
    `tools` ([198](../198-TOOLS_ENDPOINT_START/SPEC.ru.md)), узел-заглушка
    ([219](../219-SECURITY_FEATURES/SPEC.ru.md)). Обходы «endpoint'ы, потом outbound'ы» стали одним.
  - Апстрим объявил `detour` у Tailscale и NetBird зависимостью: отсутствующий узел или кольцо останавливает box. У нас
    они задают только порядок старта (`adapter.StartAfterLx`): такой `detour` пропускается с предупреждением.
  - Смена сети доходит до endpoint'ов раньше групп, как до слияния: группа начинает по ней прогон.
  - sing-wireguard: после неудачного переоткрытия устройство работает дальше, и следующая инициация открывает сокет
    ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)); апстрим усыпляет его до следующей смены сети.
  - sing-tailscale: неудачная проверка Tailnet Lock больше не останавливает узел, состояния `NeedsTailnetLock` нет. У нас
    причина остаётся в `health`, апстрим пишет её только в лог.

- **2026-12-28, двенадцатый синк с `testing`** (`c2884a85c` → `1914b7044e`, `v1.15.0-beta.7`; 70 файлов, +396/−3088;
  ветка снова перезалита, база явная), в ветке `lx-sync-beta7` от `2155ef322`.
  - Апстрим забрал назад часть прошлого среза, и мы идём за ним, своих копий не держим: ключ `congestion_control` у
    туннелей (TCP внутри них всегда на BBR), способ `wrong-ttl` с `spoof_ttl` и `tls_spoof_ttl`, проверки posture у
    NetBird, клиентские ключи в PKCS#11 и TPM. `congestion_control` у `tuic` и
    `quic_congestion_control` у `naive` и `trusttunnel` — другие ключи, они остаются.
  - Апстрим убрал и уведомление о входе Tailscale; у нас оно остаётся, его шлёт наш файл
    ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md), §3).
  - Новое: BBR на QUIC-соединениях транспорта `quic`, DNS-серверов `quic` и `h3`, клиентов HTTP/3. XHTTP по HTTP/3
    остаётся на Cubic ([104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.ru.md), §10).
  - Форки: `sing-tailscale` на `612e413d9fa9`, наша дельта до и после одна и та же; пины остальных не сдвинулись.
  - Конфликты: `go.sum`, `option/wireguard.go`, `protocol/wireguard/endpoint.go`, `route/conn.go`. Шов
    `common/tls/client_hello_lx.go` подогнан под тип `spoof`: это снова строка.
  - Сверка дельты: у каждого из 20 файлов, которые правят обе стороны, разница с апстримом до и после одна и та же,
    кроме строк `sing-tailscale` в `go.sum`, которых мы не держим.
  - Проверено: `lx-ci` на ветке.
  - Не проверено: устройство, AAR, сборка релиза, живые серверы, BBR на QUIC против cubic.

## 6. Критерии приёмки

1. `lx-1.15` содержит `upstream/testing` целиком (merge-base == tip), форк-сабмодули на пинах `testing`
   плюс наша дельта.
2. Сборка без тегов и с `LX_TAGS` (без `with_gvisor`), тесты затронутых пакетов, стенды, `lx-check`.
3. Дельта каждого автослитого lx-файла совпадает до/после (метод [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109)).
4. Прогон на устройстве: WG/AWG, idle-suspend, masque, Tailscale — на новом стеке.
5. Пререлиз с ветки собран `lx-release.yml`.
