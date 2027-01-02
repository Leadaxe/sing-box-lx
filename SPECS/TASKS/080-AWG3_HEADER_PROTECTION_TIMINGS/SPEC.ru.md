# SPEC: 080 — AWG3_HEADER_PROTECTION_TIMINGS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | D (done) — DEVICE-VERIFIED 2026-09-05: живой AWG 3.1-сервер (standalone) и узел в лаунчере владельца (ядро lx.33 под `lxd`, speedtest 35,67 Мбит/с) |
| Код | [`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go) и [`submodules/sing-wireguard/lx.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/lx.go) (ветка `lx-1.15`); на линии 1.14 — `submodules/wireguard-go`, порт amneziawg-go `v0.2.19 → v3.1.20260828`, HEAD `b5928ef` |
| Связанные | [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) · [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) · [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.ru.md) · [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md) |

Ядро поддерживает AmneziaWG 3.0/3.1: защиту заголовка (`HeaderProtectionKey`),
паддинг содержимого (`ContentPaddingAddition`), случайные хвосты
(`RandomTrailers`), отключение cookie (`DisableCookies`), диапазонные тайминги
(`RekeyAfterTime`, `RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`,
`MaxHandshakeAttempts`) и диапазонный `PersistentKeepalive` пира, байт-совместимо с amneziawg-go v3.1. Защиту
заголовка, добивку содержимого и хвосты делает наш слой вокруг модуля WireGuard; тайминги, `DisableCookies` и диапазон
keepalive — сам модуль, через опции нашего форка `sing-wireguard`.

---

## Оглавление

- [1. Проблема / контекст](#1-проблема--контекст)
- [2. Цель](#2-цель)
- [3. Что сделано](#3-что-сделано)
- [4. Критерии приёмки — выполнено](#4-критерии-приёмки--выполнено)
- [5. Вне скоупа](#5-вне-скоупа)
- [6. Риски / заметки](#6-риски--заметки)
- [7. Открытые вопросы](#7-открытые-вопросы)
- [8. Источники и формат экспорта](#8-источники-и-формат-экспорта)

## 1. Проблема / контекст

Узел с сервером AmneziaWG 3.1 в ядре до этой задачи не поднимался. Тестовый
сервер владельца — экспорт `vpn://` с контейнером `amnezia-awg2`,
`protocol_version: "3.1"`. В его `.conf`, помимо AWG2-набора (`Jc/Jmin/Jmax`,
`S1–S4`, `H1–H4 = 1..4`, пустые `I1–I5`), стоят:

```ini
HeaderProtectionKey = pBNb…Xgc=
ContentPaddingAddition = 10-100
RekeyAfterTime = 100-120
RekeyTimeout = 3-7
RejectAfterTime = 150-180
KeepaliveTimeout = 5-15
MaxHandshakeAttempts = 15-20
RandomTrailers = on
DisableCookies = on
[Peer] PersistentKeepalive = 25-35
```

Прививка была на AWG 2.0 (база amneziawg-go v0.2.19) и не знала
ни одного из этих ключей: UAPI отвергал `header_protection_key` как «invalid
UAPI device key». Без ключа клиент не отличит handshake response от мусора,
потому что сервер шифрует заголовок каждого пакета.

[SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.ru.md) §3/§3.1 в
2026-07 списала эти ключи как «неизданную разработку master-ветки, не часть
протокола». С тех пор Amnezia выпустила их официально: amneziawg-go `v3.0.0`
(«feat: amneziawg 3.0», 2026-07) … `v3.1.20260828`; amneziawg-tools
`v3.0.20260730` (парсер `.conf` + netlink-атрибуты для ядерного модуля) и
`v3.1.20260812` («feat: add awg 3.1 params»: `RandomTrailers`,
`DisableCookies`). Вывод [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.ru.md) устарел, в ней стоит баннер об этом.

## 2. Цель

Конфиг, перенесённый 1:1 из экспорта AWG 3.1 (`.conf` или `vpn://`), проходит
`sing-box check`, а endpoint делает хендшейк и держит трафик с сервером на
amneziawg-go v3.1. Конфиг без AWG3-полей ведёт себя как раньше (AWG2 / plain WG —
байт-в-байт).

## 3. Что сделано

### 3.1 Протокол AWG 3.x (по исходникам amneziawg-go v3.1)

Сверено по диффу `v0.2.19..HEAD` (`device/{device,peer,noise-types,noise-protocol,
send,receive,timers,uapi}.go`), README и amneziawg-tools `src/config.c`, `src/ipc-uapi.h`.

**Header protection.** Каждая датаграмма: `[S_k случайных байт][сообщение]`.
Keystream = ChaCha20(`header_protection_key`, nonce = первые 12 байт датаграммы, т.е.
паддинга). Отправитель XOR-ит keystream'ом с байта 0: у handshake-сообщений
(init/response/cookie) — всё сообщение целиком (148/92/64 байт), у transport — только
16-байтный заголовок (тип, receiver index, счётчик); AEAD-payload не трогается.
Приёмник снимает keystream[0:4] с типа на каждом кандидатном смещении `S1..S4`
(nonce один — первые 12 байт датаграммы, независимо от вида сообщения), классифицирует
по `H1..H4`, затем XOR-ит остальное. Отсюда требование `S1–S4 ≥ 12`, которое UAPI amneziawg-go
проверяет при каждом `IpcSet` (merge стадии с учётом уже стоящего ключа).

**Content padding addition** — вместо выравнивания plaintext по 16: к plaintext
каждого transport-пакета добавляется `PickOne(min-max)` нулей, но не больше, чем
`udpWindow − размер датаграммы`, где `udpWindow` — самая большая датаграмма, виденная
на этом пире в любую сторону (старт `DefaultUdpWindow = 500`). Нули внутри AEAD, на
проводе случайны.

**Random trailers** — у handshake-сообщений: случайный хвост длиной
`fastrandn(udpWindow − size)` (cookie — по `DefaultUdpWindow`), приёмник принимает
`size > expected` и обрезает. У transport — если `content_padding_addition` не задан,
тот же расчёт даёт добавку внутрь AEAD.

**Disable cookies** — не слать cookie reply и не входить в under-load-ветку
(`!disableCookies && IsUnderLoad()`, фикс `b5928ef`).

**Тайминги** — `UintRange` (uint64: hi<<32|lo) на каждую константу; вычисляются
хелперами: `retransmitHandshakeTimeout`/`sendKeepaliveTimeout` = PickOne;
`newHandshakeTimeout` = keepalive.Hi + rekey.PickOne; `keyRefreshTimeoutReceiving` =
reject.PickOne − keepalive.Lo − rekey.Lo; `keychainExpireTime` = reject.Hi;
`rekeyMinTimeout` = rekey.Lo; `maxHandshakeAttempts` = PickOne на цикл.
`persistent_keepalive_interval` пира — тоже `UintRange`, PickOne при каждом взводе.

**UAPI-ключи amneziawg-go** (device): `header_protection_key=<hex>`, `content_padding_addition`,
`rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` (`N` | `N-M`), `random_trailers`, `disable_cookies`
(`strconv.ParseBool`: `1`/`true`); peer: `persistent_keepalive_interval=N-M`. У `sing-wireguard` UAPI нет, значения
передаются ему структурами Go.

### 3.2 Слой и модуль

| Где | Что |
|------|-----|
| `awg_layer.go` `newAWGLayer` | разбирает и проверяет все ключи; `awgHeaderProtectionKey` — base64, 32 байта, не нули, каждый из `S1–S4 ≥ 12` |
| `awg_layer.go` `encode` | датаграмма: `[паддинг S_k][сообщение][хвост]`, слово типа, keystream поверх заголовка |
| `awg_layer.go` `decode` | снимает keystream со слова типа и receiver index, определяет вид ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.ru.md)), затем снимает с остального; сообщение рукопожатия обрезает до его размера, то есть отбрасывает хвост |
| `awg_layer.go` `padContent` | нули за пакетом до шифрования, у данных (`PrepareOutbound`) и у keepalive (`PrepareKeepalive`); собственное выравнивание модуля по 16 тогда выключено (`apply` ставит его `MTU` в 0) |
| `link_lx.go` `linkPeer.window` | наибольшая датаграмма, виденная на пути в любую сторону, начиная с 500 |
| `sing-wireguard` `lx.go` | `Range`, `Timings`, выбор интервала keepalive; `giveUp` по числу попыток |
| `sing-wireguard` `handshake.go`, `wireguard.go` | `HandshakeType`, `WireType` — MAC считается по слову типа с провода; `DisableCookies` |

Тайминги модуль складывает так же, как в §3.1 (`Timings` в `lx.go`): `silence` = keepalive.Max + выбранный rekey_timeout,
`refreshReceiving` = выбранный reject − keepalive.Min − rekey_timeout.Min, ключ живёт reject.Max, наименьшее время между
двумя инициациями — rekey_timeout.Min, `max_handshake_attempts` выбирается на цикл.

Дополненный keepalive на приёме не требует отдельного признака: длину IP-пакета модуль берёт из его заголовка, а нули —
не IP-пакет (`sourceIP` в `receive.go`).

**Отличия от референса** (на формат на проводе не влияют):

1. **Сброс окна при роуминге** — amneziawg-go сравнивает endpoint как интерфейс по идентичности, а bind отдаёт новый
   указатель на каждую датаграмму, поэтому окно сбрасывается на каждый батч и фактически ≈500. У нас оно возвращается к
   500, только когда сменился адрес пира (`linkPeer.Authenticated`), и растёт до наибольшей датаграммы, которую путь
   пропустил. Добавка всё равно ограничена диапазоном (`10-100`), разница проявляется
   только у пакетов в пределах 100 байт от окна.
2. **Добивка содержимого ограничена ещё и местом, оставленным за пакетом** (`contentRoom`): верхний край
   `content_padding_addition`, но не больше 1024 байт, и 500, когда задан один `random_trailers`.
3. **Junk**: `jmin > jmax` отвергает проверка конфига ([SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md); в
   референсе беззнаковое `max-min` переполняется в многогигабайтный `make`); `jmax` включительный.
4. **Полный диапазон `0..2^32-1`** (`hi-lo+1` = 0 в uint32; референс отдаёт константу `lo`) — `Range.Pick` считает в 64
   битах.
5. **Длина nonce** проверяется: датаграмма короче 12 байт отбрасывается (референс режет `crypt[:12]`
   за `len`).
6. **Порядок на приёме**: первыми — данные с живым receiver index ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.ru.md)).
7. **`max_handshake_attempts` не задан** — цикл рукопожатия кончается по апстримным часам, через 90 секунд, а не через 18
   попыток. Когда задан, счёт как в референсе: уходит предел + 2 инициации.
8. **Задержка повтора** — выбранный `rekey_timeout` плюс апстримные случайные 0–334 мс.

### 3.3 Ядро (`option/`, `transport/wireguard/`)

- `option.AWGRange` (string: `""` | `"N"` | `"N-M"`, uint32, N ≤ M; JSON number или
  string; single → number при marshal) — общий тип для всех «число-или-диапазон»
  полей; `option.MagicHeader = AWGRange` (алиас, старые вызовы компилируются).
- `AmneziaWGOptions`: `header_protection_key` (base64), `content_padding_addition`,
  `rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
  `max_handshake_attempts` (AWGRange), `random_trailers`, `disable_cookies` (bool).
  `IsSet()` учитывает их.
- `option.WireGuardPeer.PersistentKeepaliveInterval`: `uint16 → AWGRange` (lx-маркер в
  upstream-структуре; JSON-число как раньше). `awgKeepalive` в `device_awg.go` превращает его в
  `PeerOptions.PersistentKeepalive` и `PersistentKeepaliveMax` модуля.
- Ошибка в ключе, в диапазоне или `s1–s4 < 12` при ключе называет поле и находится в `sing-box check`.
  `device_stub_awg.go`: без `with_awg` диапазонный keepalive отвергается как
  AWG-поле, число проходит.
- `lx-test/config/awg3_full.json` + строки в `lx-ci.yml` (позитивная и негативная
  проверки).
- Доки: `docs-lx/lx-config{,.ru}.md`, `protocols-transports{,.ru}.md`
  (§2.1, §2.7, §2.8, §2.9, §2.10), FEATURE 003.

## 4. Критерии приёмки — выполнено

**Слой против форка `wireguard-go`** (`go test -tags with_awg ./transport/wireguard/`, настоящий UDP на loopback):

| Тест | Что пинит |
|------|-----------|
| `TestAWGAgainstReference` | трафик в обе стороны, начинает любая сторона; профили «awg 3.0, header protection», «awg 3.0, content padding», «awg 3.1, trailers», «awg 3.1, a live export» со всеми ключами из §1 |
| `TestAWGHeaderMismatch` | другой `h1`, другой `s2`, нет ключа → ничего не доставлено |
| `TestAWGCookies` | рукопожатие под нагрузкой с cookie, защитой заголовка и `H1`–`H4`, нагружена любая из сторон |
| `TestAWGTrailersVary` | длины инициаций разные и не выходят за окно 500 |
| `TestAWGLayerHeaderKeyRequiresPadding`, `TestAWGLayerHeaderKeyFormat`, `TestAWGLayerAWG3InvalidRange`, `TestAwgKeepalive`, `TestAwgKeepaliveStub` | ошибки конфига называют поле |

**Опции** (`go test ./option/`): `TestAWG3OptionsUnmarshal`, `TestPeerKeepaliveNumberCompat`,
`TestAWG3RangeMarshalFidelity`, `TestAWG3FieldsCountAsSet`. **Форк `sing-wireguard`**: `TestTimingsLimitAttempts`,
`TestRangePick`.

**Два ядра через loopback, 2026-12-24**: линия 1.15 на `sing-wireguard` против `v1.15.0-lx.1-rc.10` на форке
`wireguard-go`, в обе стороны, в том числе AWG 3.1 ([SPEC 155, ход работ](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).
Живой сервер AWG 3.1 на `sing-wireguard` не прогонялся.

Всё ниже измерено на линии 1.14, на форке `wireguard-go`. Юнит- и e2e-тесты того порта лежат в
`submodules/wireguard-go/device` (`awg3_e2e_lx_test.go`, `lx_ipcget_awg_test.go`).

**Live, 2026-09-05, сервер 203.0.113.30:30565 (`amnezia-awg2`, `protocol_version 3.1`),
бинарь `make -f Makefile.lx lx-build`, конфиг = экспорт 1:1, `mtu 1376`:**

| Проверка | Результат |
|----------|-----------|
| `sing-box check` (live-конфиг, `awg3_full.json`, `awg2_*.json`) | OK |
| хендшейк | `sending handshake initiation` → `received handshake response` в ту же секунду, с первой попытки |
| `curl -x socks5h://… https://api.ipify.org` | `203.0.113.30` (IP сервера) |
| `http://example.com`, `https://example.com`, `https://1.1.1.1/cdn-cgi/trace` | 200 |
| `https://speed.cloudflare.com/__down?bytes=1000000` | 200, 1 000 000 B, ~217 KB/s — full-MTU пакеты с `s4`+паддингом проходят |
| rekey | повторный хендшейк через 107 с (`rekey_after_time 100-120`; WG-константа дала бы 120), ответ сразу |
| `www.google.com`, `www.gstatic.com` | таймаут через этот сервер при рабочих остальных HTTPS и 1 МБ-загрузке — недоступность на стороне сервера/хостинга, не ядра |

**Loopback-e2e двух экземпляров ядра (замена «device run» раннбука §1.4 для
перекроенных путей send/receive), 2026-09-05:** «сервер» = `wireguard`-endpoint
с `listen_port` и `route.final: direct`, «клиент» = endpoint с `mixed`-inbound и
DNS через туннель, оба на 127.0.0.1 через UDP-сокеты ядра (`StdNetBind`), бинарь
`lx-build`. У клиента без `auto_detect_interface` (привязка к en0 не даёт слать
на loopback — `sendmsg: socket is already connected`).

| Режим | Хендшейк | example.com / 1.1.1.1 / 300 КБ |
|-------|----------|--------------------------------|
| plain WireGuard | ✅ | 200 / 200 / 200 |
| AWG2 (`s1=28 s2=121 s3=25 s4=9`, диапазонные `h1–h4`, `jc=4`, `i1`) | ✅ (junk/i1 на сервере — `unknown type`, так и ожидается) | 200 / 200 / 200 |
| AWG3 (набор live-экспорта, `keepalive "25-35"`) | ✅ | 200 / 200 / 200 |

Скрипт стенда — `e2e.py` в scratchpad сессии (не в репо: ключи генерируются на лету).

**Device-verified в лаунчере владельца, 2026-09-05:** экспорт `vpn://`
импортирован в singbox-launcher (v1.5.5, ядро `1.14.0-lx.33` под `lxd`), узел
`server-17` со всеми полями AWG3; speedtest через узел — 35,67 Мбит/с download
(U1 HOST, Франкфурт). Первая попытка с экспортным `mtu 1376` дала «хендшейк и
keepalive есть, HTTP идёт, HTTPS/крупное нет»: роутер `home` в тот момент гнал
LAN через MASQUE, path MTU с Mac ≈1390 и фрагменты терялись (`ping -b en0 -D -s
1372` → frag needed), датаграммы 1448 байт не проходили. С `mtu 1280`
(переупакованный `vpn://`) — работает. Это не дефект AWG3, а бюджет MTU
вложенных туннелей (§2.6
[доки](../../../docs-lx/protocols-transports.ru.md#26-бюджет-mtu)); импорту в
лаунчер стоит клампить MTU AWG-узлов к 1280.

## 5. Вне скоупа

- **Серверная сторона** (`AdvancedSecurity`) —
  форк client-first ([CONSTITUTION §3.1](../../CONSTITUTION.ru.md#31-объём)).
  Cookie-ответ под нагрузкой шлёт модуль, с `disable_cookies` — не шлёт.
- **Импорт `vpn://` в лаунчере/LxBox** — новые ключи надо маппить при разборе
  экспорта (см. §8). Задача клиентской стороны.

- **AAR/девайс-прогон** — не делался; протокольная часть в чистом Go, платформенных
  правок нет.

## 6. Риски / заметки

- **`random_trailers` × широкие диапазоны `h1–h4`** — приёмник пробует любую
  датаграмму длиннее `S_k + size_k` как handshake по слову типа; при широком
  диапазоне доля ложных совпадений на data-пакетах = ширина/2³² (пакет затем не
  проходит MAC и дропается). Свойство референса, сохранено 1:1; в доках
  предупреждение. AWG3-экспорты держат `h1–h4 = 1..4`. Ловушка на стороне
  приёма, поэтому клиент может закрыть только downlink (свой приёмник):
  проверять кандидата «transport с известным receiver index» до
  handshake-кандидатов (32-битный receiver index — сигнал того же
  порядка, что 2⁻³² у одиночного `h`). Uplink классифицирует приёмник сервера на
  референсе, клиент на него не влияет: полная защита — только конфигом. Downlink
  закрыт в [SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.ru.md)
  (решение владельца 2026-09-05).
- **`chacha20.Cipher` на каждую датаграмму** в обе стороны при
  включённом ключе — как в референсе; цену слоя на пакет на роутере не мерили.
- **Тайминги не валидируются на смысл** (`rekey_after_time` >
  `reject_after_time` ядро примет, и туннель будет рваться) — копировать экспорт
  сервера.
- **`reserved` WARP у того же пира** с защитой заголовка не сочетается: на приёме обнуляются байты 1–3 паддинга, а
  это часть nonce ([SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) §3.4).

## 7. Открытые вопросы

Нет. Формат `vpn://` и маппинг ключей для лаунчера — §8.

## 8. Источники и формат экспорта

- amneziawg-go: `git diff v0.2.19 HEAD` (HEAD `b5928ef`, 2026-08-28): коммиты
  `457d920` (3.0), `1f50ad7` (3.1: trailers/cookies), фиксы `08d68cd` (keepalive с
  паддингом = `packet[0]==0`), `1b86b2a` (cap/len у cookie), `da11c9f` (udpWindow в
  `randomPaddingAddition`), `b5928ef` (under-load при `DisableCookies`).
- Официальная документация: [docs.amnezia.org → AmneziaWG](https://docs.amnezia.org/documentation/amnezia-wg/)
  (разделы Header Protection, Content Padding, Random Trailers, Disabling Cookie Reply,
  Custom Timings — все 9 ключей 3.1; диапазонный `PersistentKeepalive` там не описан) и
  [README amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go/blob/master/README.md)
  (разделы `[AWG 3+]`: Header protection, Content padding, Timings, включая
  `PersistentKeepalive` как `range`; `RandomTrailers`/`DisableCookies` описаны только в
  коммите `1f50ad7` и парсере tools).
- amneziawg-tools: `src/config.c` (`key_match("HeaderProtectionKey")` …
  `("DisableCookies")`), `src/ipc-uapi.h` (`header_protection_key=%s` hex,
  `random_trailers=%u`), `src/uapi/linux/linux/wireguard.h` (netlink).
- Экспорт Amnezia `vpn://`: `base64url(qCompress(json))`, где `qCompress` = 4
  байта big-endian длины + zlib; в JSON `containers[].awg.last_config` — строка
  с JSON, чей ключ `config` — текст `.conf` (`[Interface]` со всеми ключами
  выше, `[Peer]` с `PersistentKeepalive = 25-35`); `protocol_version: "3.1"`;
  `mtu` там же (`1376`). Маппинг в JSON ядра —
  [protocols-transports.ru.md §2.7](../../../docs-lx/protocols-transports.ru.md#27-маппинг-awgconf-11).
