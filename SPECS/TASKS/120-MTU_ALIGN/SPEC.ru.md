# SPEC: 120 — MTU_ALIGN

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [CHAIN](../../FEATURES/015-CHAIN/FEATURE.ru.md) · [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — выравнивание `mtu` и размера QUIC-пакета узла, который стоит над IP-туннелем, по пути `detour` |
| Статус | D (done) — в релизах: механизм с lx.14, граница потоковых протоколов, пол 1280 и `s4` с lx.26, ключ в блоке `lx.detour` с lx.37. На устройстве не проверен полевой случай [144](HISTORY.md#task-144) (критерий 10); хвост issue #37 ждёт лога репортёра |
| Build-tag | нет: пакет `common/lxmtu` и пре-пасс в `box_lx.go` всегда в сборке; хопы `chain` — за `with_lx_chain` |
| Заявка | [Leadaxe/sing-box-lx#37](https://github.com/Leadaxe/sing-box-lx/issues/37) — hysteria2 через `detour` на masque (WARP) молчит с IPv6-сервером |
| Связано | [FEATURE 015](../../FEATURES/015-CHAIN/FEATURE.ru.md) · [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md) (masque снизу) · [165](../073-CHAIN/HISTORY.md#task-165) (блок `lx.detour`, хопы цепочки, записи изменений) · [073](../073-CHAIN/HISTORY.md#task-073) (первая MTU-логика цепочки) · [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) (внешний QUIC masque) · [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) (DF снят у внешнего сокета) · [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) (корневой блок `lx`) · [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.ru.md) · [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) · [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) (не эта линия: приём через потоковый `detour`) |
| Собрана из | [120](HISTORY.md#task-120) (2026-10) · [144](HISTORY.md#task-144) (2026-10) |

Задача собирает всё, что делалось по выравниванию MTU по пути: общий механизм ([120](HISTORY.md#task-120)) и поправки модели ёмкости ([144](HISTORY.md#task-144)). Новые правки области идут сюда же: новое поведение — правкой этого SPEC.md и записью в [HISTORY.md](HISTORY.md), а не новым номером (решение владельца 2026-12-08).

## Оглавление

- [1. Что делает ядро](#1-что-делает-ядро)
- [2. Ручка конфига](#2-ручка-конфига)
- [3. Ёмкость узла снизу](#3-ёмкость-узла-снизу)
- [4. Что получает узел сверху](#4-что-получает-узел-сверху)
- [5. Группы и динамика](#5-группы-и-динамика)
- [6. masque снизу](#6-masque-снизу)
- [7. Наблюдаемость](#7-наблюдаемость)
- [8. Границы](#8-границы)
- [9. Чем проверено](#9-чем-проверено)
- [10. Открыто](#10-открыто)

## 1. Что делает ядро

Узел может стоять над IP-туннелем: через `detour`, через группу под `detour` или как узел на позиции `chain`, которому цепочка переписала `detour` на свой хоп. Такой узел получает размер пакета, который в этот туннель влезает: туннель — `mtu`, QUIC-прокси — `initial_packet_size` вместе с `disable_path_mtu_discovery: true`. Без этого quic-go внутри hysteria2 шлёт по IPv6 пакеты 1328 байт в туннель с `mtu` 1280, туннель режет их на фрагменты, и WARP их теряет ([120 §1.1](HISTORY.md#task-120)).

Расчёт идёт один раз на старте, по конфигу, до создания узлов. Порядок в `applyLXOptions` (`box_lx.go`): разбор блока `lx`, перезапись `detour` цепочками ([165](../073-CHAIN/HISTORY.md#task-165)), проверка `except_outbounds`, выравнивание (`alignPathMTU`), затем граф `sniff_guard`. Выравнивание правит копии структур опций (`copyAlignable`): апстримные конструкторы hysteria2, tuic, hysteria, wireguard и masque читают уже выровненные значения, а конфиг «как написан» для `GetRunningConfig` остаётся нетронутым. Апстримных файлов механизм не трогает.

Значения только понижаются; единственное исключение — размер пакета hysteria2 с маскировкой под Chrome, его задаёт профиль (§4). Каждое изменённое поле видно в логе старта и в `GetOutboundConfig` (§7).

## 2. Ручка конфига

Ключ живёт в блоке `lx.detour`, общем с фильтрами `strip` ([165](../073-CHAIN/HISTORY.md#task-165); справочник — [lx-block.ru.md](../../../docs-lx/lx-block.ru.md#lxdetourmtu_align--выравнивание-mtu-и-размера-пакета-по-пути)):

```jsonc
"lx": { "detour": { "mtu_align": "clamp", "except_outbounds": ["my-wg"] } }
```

| `lx.detour` | `mtu_align` |
|---|---|
| нет / `true` | `clamp` |
| `false` | `off` |
| объект | что написано; без ключа — `clamp` |

`mtu_align` — строка, один из режимов:

| Режим | Поле не задано | Задано явно и больше предела | Задано явно и влезает |
|---|---|---|---|
| `off` | не трогается | не трогается | не трогается |
| `fill` | дописывается предел | не трогается; Warn «does not fit» | не трогается |
| `clamp` (по умолчанию) | дописывается предел | понижается до предела; в лог — было → стало и причина | не трогается |

Ни один режим не повышает значения ([120 §2.3](HISTORY.md#task-120)). У hysteria2 с маскировкой под Chrome во всех трёх режимах свои правила (§4). Туннель без `mtu` несёт дефолт типа (WG 1408, WG с `s4` 1280, masque 1280, с `profile: cloudflare` 1300) как не явное значение: в `fill` такой дефолт, если не влезает, понижается, а если влезает, в конфиг не дописывается ([отчёт 120, отклонения](HISTORY.md#task-120-implementation-report)).

`except_outbounds` — список тегов (или один тег строкой), которые не выравниваются ни в одном режиме и не фильтруются `strip`.

Ошибки загрузки:

- неизвестный режим — `lx.detour.mtu_align must be "off", "fill" or "clamp"`;
- неизвестный тег в `except_outbounds` — `lx.detour.except_outbounds: unknown outbound/endpoint tag: …`, при любом режиме, `off` тоже;
- корневой `lx.mtu_align` в любой форме — ошибка с указанием нового места. Прежняя объектная форма `{mode, except}` — в записи [120 §2.3](HISTORY.md#task-120).

## 3. Ёмкость узла снизу

Ёмкость — сколько байт IP-пакета узел пронесёт для узла над собой. Ёмкость наверх несут только IP-туннели, группы и хопы цепочек; любой другой узел — граница, что бы ни лежало под его `detour` ([144 §2.1](HISTORY.md#task-144)). Классификации по протоколам нет: новый тип из апстрима автоматически граница.

| Узел снизу | Ёмкость |
|---|---|
| endpoint'ы `wireguard`, `masque-client`, `openvpn-client`, `openconnect` | эффективный `mtu` — после собственного выравнивания, рекурсивно вниз. У `openvpn-client` и `openconnect` без `mtu` — без предела: какое значение они согласуют, неизвестно. `masque-client`, которому доступен HTTP/3 (`version` не задан или 3), несёт не больше 1408 ([196 R7](../196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md)) |
| `tailscale` endpoint | `system_interface_mtu`, иначе 1280 |
| `selector`, `urltest` | минимум по всем членам, рекурсивно (§5) |
| хоп цепочки `<chain>#<i>` | минимум из своей позиции и хопа ниже: позиция может быть выключена или выбрать `direct`, и узел сверху должен влезать в любом состоянии; хоп 0 — его позиция |
| `chain` как цель `detour` | то же, что её верхний хоп |
| всё остальное: `direct`, любой прокси с `detour` или без | без предела |

Почему прокси — граница. Потоковые прокси (`vless`, `vmess`, `trojan`, `anytls`, `trusttunnel`, `tuic` в `quic`, UoT, `multiplex`) доставляют датаграмму верхнего узла целиком, TCP под ними сам берёт MSS; `hysteria`, `hysteria2`, `tuic` в `native` режут и собирают сами. Прежняя модель передавала ёмкость через любой узел с `detour` и зажимала туннель ниже 1280 там, где ограничения нет, — полевой случай [144 §1](HISTORY.md#task-144).

Неизвестный тег и цикл `detour` дают «без предела»: их отвергает штатная проверка зависимостей на старте.

## 4. Что получает узел сверху

`ipudp` = 28 для IPv4-сервера, 48 для IPv6. Семейство берётся из `server`, у WG-endpoint — из `peers[0].address`; домен или неразобранный адрес считаются IPv6.

| Узел сверху | Поле | Предел | Накладные v4 / v6 |
|---|---|---|---|
| `wireguard` endpoint | `mtu` | `ёмкость − 32 − s4 − ipudp` | 60 / 80, плюс `s4` |
| `masque-client` | `mtu` | `ёмкость − 51 − ipudp` | 79 / 99 |
| `tuic`, `hysteria`, `hysteria2` с `disable_chrome_parrot: true` | `initial_packet_size` и `disable_path_mtu_discovery: true` | `ёмкость − ipudp − obfs`, кламп [1200, 1452] | 28 / 48, плюс `obfs` |
| `hysteria2` с маскировкой под Chrome (по умолчанию) | те же | размер профиля: 1250 для IPv4-сервера, 1230 для IPv6 | — |
| `openvpn-client`, `openconnect` | — | не выводится; Warn, если под узлом есть ёмкость | неизвестны |

- **`s4`.** У AmneziaWG 2.0 транспортный паддинг `s4` идёт перед каждым пакетом данных и входит в накладные; `h1`–`h4`, `jc`/`jmin`/`jmax`, `s1`–`s3`, I1–I5 размер пакетов данных не меняют ([144 §1.3, §2.3](HISTORY.md#task-144)). WG-endpoint с `s4` и без `mtu` работает с 1280, и расчёт берёт то же число: одна константа `lxmtu.DefaultAWGMTU` на узел и на выравнивание.
- **`obfs`.** Обфускация ставит перед каждым пакетом свою соль: `salamander` и `gecko` у hysteria2 — 8 байт, `obfs` у hysteria — 16; у TUIC обфускации нет. Соль входит в накладные, и для профиля Chrome тоже. Числа в sing-quic неэкспортируемые; `TestObfsOverheadMatchesLibrary` сверяет наши с тем, что шлёт библиотека.
  - `gecko` ещё режет каждый пакет рукопожатия на 2–8 частей и дополняет каждую до `max_packet_size` (по умолчанию 1200). Это полный размер части без заголовков IP и UDP, а не добавка, и `initial_packet_size` на него не влияет. Если он больше `ёмкость − ipudp`, `fill` и `clamp` пишут Warn; значение остаётся.
  - Самый большой пакет quic-go — 1452 байта; библиотека линии 1.15 вычитает из него соль `salamander` и hysteria (1444 и 1436), и верхняя граница там понижена так же.
- **51 у masque** — заголовок QUIC, тег AEAD, кадр DATAGRAM и context-id; у апстрима то же число (`QUICPacketOverhead` в `transport/masque/session.go`) ([120 §2.2](HISTORY.md#task-120)).
- **Пол IPv6.** Туннель, который несёт IPv6 внутри, не выравнивается ниже 1280: это наименьший MTU для IPv6, и более узкий туннель его ломает: на линии 1.15 sing-tun не пробрасывает в такой туннель IPv6-потоки (`flow_dispatch.go`), на 1.14 gVisor молча не поднимает IPv6-endpoint, — а мёртвый IPv6 внутри туннеля хуже фрагментов ([144 §2.2](HISTORY.md#task-144)). Несёт IPv6 WG-endpoint с IPv6-префиксом в `address` и `masque-client` всегда. Если путь оставляет меньше 1280, туннель получает 1280 и Warn: внешние пакеты будут резаться. Туннель только с IPv4 внутри выравнивается и ниже 1280. Явный `mtu` ниже 1280 никогда не повышается.
- **QUIC-минимум.** Если предел QUIC-узла без маскировки под Chrome ниже 1200 (туннель с `mtu` < 1248 под IPv6-сервером), ставится 1200 и Warn: пакет не влезет, ниже минимума QUIC нельзя.
- **PMTUD.** quic-go умеет только стартовый размер и поиск вверх до 1452. Под туннелем по IPv6 пробы теряются, по IPv4 «проходят» фрагментацией, и каждый пакет едет двумя. Поэтому PMTUD выключается вместе с записанным `initial_packet_size`. Явный `initial_packet_size`, который влезает, не трогается вместе с PMTUD; не влезающий в `clamp` понижается и PMTUD выключается ([120 §2.4, §6.2](HISTORY.md#task-120)).
- **Hysteria2 и маскировка под Chrome.** Пока `disable_chrome_parrot` не задан, quic-go ставит вместо `initial_packet_size` размер профиля Chrome, что бы ни было в конфиге: 1250 для IPv4-сервера, 1230 для IPv6, в обоих случаях 1278 байт в сети, с `salamander` или `gecko` 1286. Явный `initial_packet_size` такого узла не действует, поэтому считается незаданным, в `fill` тоже.
  - Профиль влезает в туннель (ёмкость от 1278, с `obfs` от 1286): действующим записывается размер профиля с причиной `chrome parrot`. Для домена это 1230, и причина добавляет, что будет 1250, если домен разрешится в IPv4.
  - Не влезает: `fill` и `clamp` выключают маскировку (`disable_chrome_parrot: true`) и ставят вычисленный предел или явный размер, если он меньше; в лог идёт Warn. `off` ничего не меняет, только предупреждает. Если предел ниже минимума QUIC, 1200, пакет не влезет и без маскировки: `fill` и `clamp` тоже оставляют узел как есть, с тем же одним Warn. Узел из `except_outbounds` не трогается, Warn по нему нет.
  - PMTUD у такого узла выключается по той же причине, что выше; остаётся включённым, только если предел не меньше самого большого пакета quic-go (1452): дальше поиск не идёт.
  - У TUIC и Hysteria такой маскировки нет ни на одной линии. Числа в quic-go неэкспортируемые; `TestChromeParrotPacketSizeMatchesLibrary` сверяет наши с первым пакетом, который шлёт библиотека.
- Если ёмкость меньше накладных, узел не выравнивается, в лог идёт Warn.

Для WARP по умолчанию (`profile: cloudflare` без `mtu`, 1300) TUIC получает 1252 с IPv6-сервером и 1272 с IPv4; с `mtu` 1280 — 1232 и 1252. У hysteria2 с маскировкой под Chrome — 1230 и 1250.

## 5. Группы и динамика

Под группой берётся минимум по всем членам на старте; при переключении `selector` или `urltest` значение не пересчитывается. Размер QUIC-пакета фиксируется при создании клиента в sing-quic, MTU устройства WG — при создании устройства, живое соединение на новый путь не переезжает. Минимум — единственное значение, при котором узел работает в любом состоянии группы без пересоздания ([120 §2.5](HISTORY.md#task-120)). Цена на широком члене группы — до 200 байт на пакет (1452 → 1252) и выключенный PMTUD. Выход для тех, кому она мешает: явное значение в `fill`, тег в `except_outbounds` или `off`.

## 6. masque снизу

Внешний QUIC masque стартует с `InitialPacketSize` = `mtu + 51` от уже выровненного `mtu` (`protocol/masque/client.go`); `initial_packet_size` в узле сильнее. При прежней константе 1242 бюджет датаграммы quic-go (1205) не вмещал внутренний пакет 1280 с context-id, и первые ≈ 6 RTT после подъёма туннеля такие пакеты молча терялись ([120 §1.3, §2.6](HISTORY.md#task-120)).

ICMP Packet Too Big называет фактический бюджет датаграммы минус context-id (`writePackets` в `transport/masque/session.go`), а по HTTP/3 на пакет больше 1408 — 1408 ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md)). Бюджет ниже 1280 завершает сессию ошибкой: ниже минимума IPv6 стек не опустится.

Так у `masque-client` линии 1.15; outbound `masque` линии 1.14 зажимает стартовый размер в [1200, 1452] и меньше 1280 не называет.

## 7. Наблюдаемость

На старте — одна Info-строка на изменённое поле, предупреждения — Warn. Причина называет туннель снизу, группу, через которую пришёл минимум, накладные, `s4`, `obfs` и пол:

```
mtu_align: tuic initial_packet_size → 1232 (detour warp[masque] mtu 1280 − 48 ipv6; pmtud off)
mtu_align: hy2 initial_packet_size → 1230 (chrome parrot; detour warp[masque] mtu 1280 − 48 ipv6; pmtud off)
mtu_align: hy2 initial_packet_size 1400 → 1242 replaced (detour wg-in[wireguard] mtu 1270 − 28 ipv4; chrome parrot off, 1400 was not in force with it; pmtud off)
mtu_align: hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1270 − 28 ipv4; limit 1242); initial_packet_size 1242
mtu_align: hy2-obfs initial_packet_size → 1244 (detour warp[masque] mtu 1280 − 36 ipv4 (obfs salamander 8); pmtud off)
mtu_align: wg-exit mtu 1420 → 1328 clamped (detour wg-in[wireguard] mtu 1408 − 80 ipv4 (s4 20))
mtu_align: wg-exit mtu 1408 → 1280 (default) (detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280)
mtu_align: wg-exit mtu 1280 is above the path: detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280 leaves 1220 bytes, below the IPv6 minimum 1280; outer packets will be fragmented
```

Явное значение, пониженное в `clamp`, помечается `clamped`; значение, которое не действовало из-за маскировки под Chrome, при её выключении — `replaced`, в `fill` тоже; дописанный дефолт — `(default)`. Через границу (§3) решения нет, строки тоже. В `off` лог молчит, кроме одного Warn на узел: пакет hysteria2 с маскировкой под Chrome не влезает в туннель (`… chrome parrot packet of 1250 bytes does not fit …`).

Каждое изменённое поле — запись в `changes` у `GetOutboundConfig(tag)` с `by.type: mtu_align`, режимом, узлом снизу (`below`), накладными и той же причиной, что в строке лога; у QUIC-узла до трёх записей, по одной на изменённое поле: `initial_packet_size`, `disable_path_mtu_discovery` и, если маскировка выключена, `disable_chrome_parrot`; при явном размере, равном размеру профиля, запись одна — `disable_path_mtu_discovery` ([165](../073-CHAIN/HISTORY.md#task-165)). Узел на позиции цепочки получает сначала запись перезаписи `chain_rewrite`, потом `mtu_align`.

## 8. Границы

- Направление «сервер → клиент» с нашей стороны не управляется; приём не ограничен `mtu` (замер [120 §9](HISTORY.md#task-120): нисходящий IPv6-пакет 1367 байт при `mtu` 1280 доходит).
- Транзит ограничения через `shadowsocks` и `socks` по UDP с собственным `detour` на туннель не выравнивается: они пропускают датаграммы как есть, а таблица классов на все протоколы с проверкой на каждом синке не окупается. Выход — явный `mtu` у верхнего туннеля (решение владельца 2026-10-31, [144 §5](HISTORY.md#task-144)).
- Динамический MTU при переключении группы не делаем (решение владельца 2026-10-31): вернуться при живом случае.
- Не выравниваются: xhttp по h3 и naive (cronet) — свой QUIC-транспорт; `openvpn-client`, `openconnect` и `tailscale` как верхние узлы; legacy outbound `wireguard` (в дереве заглушка, выравнивается только endpoint).
- TUN-инбаунд в расчёт не входит: TCP от приложений ядро открывает заново со своим MSS, размер UDP задаёт приложение.
- Серверная сторона в задачу не входит.

## 9. Чем проверено

- Юниты `common/lxmtu`: формулы и семейства (`TestTable`), режимы (`TestParseMode`, `TestApply`, `TestResolverExplicitModes`), строки лога (`TestDecisionString`), QUIC над туннелем, туннель над туннелем, группы, граница прокси с полевым случаем [144 §1](HISTORY.md#task-144) (`TestResolverProxyBoundary`), пол (`TestResolverFloor`), `s4` (`TestResolverAWGPadding`, `TestResolverAWGDefaultMTU`), маскировка под Chrome (`TestResolverChromeParrot…`, `TestChromeParrotPacketSizeMatchesLibrary`), `obfs` (`TestResolverObfs`, `TestResolverObfsCeiling`, `TestObfsOverheadMatchesLibrary`), цикл, предупреждения, хопы цепочки (`TestResolverМ2ChainHop`).
- Пре-пасс: `box_lx_mtu_test.go` — конфиг #37 (IPv6-сервер → 1230 профиля с PMTUD off и точной строкой лога; без маскировки 1232, IPv4 → 1252, явный 1300 в `clamp`/`fill`), выключение маскировки над туннелем 1270, граф, WG над masque; `box_lx_detour_test.go` — перезапись цепочкой, потом выравнивание, `except_outbounds`, неизвестный тег.
- masque: на линии 1.15 `common/lxmtu/masque_h3_test.go` и `client_mtu_lx_test.go` ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md)); на 1.14 `outer_packet_size_lx_test.go` (1280 → 1331, 1420 → 1452), `icmp_mtu_lx_test.go`.
- Стенд GL (Амстердам) 2026-10-09: hysteria2 через WARP получил 1252, трафик идёт; первый пакет 1280 байт сразу после подъёма туннеля — 0/5 при 1242, 5/6 при `mtu + 51` ([отчёт 120](HISTORY.md#task-120-implementation-report)). Сквозного hysteria2 по IPv6 через masque не было — нет IPv6-сервера.
- Замер 2026-11-02 через WARP при `mtu` 1280: нисходящий IPv6-пакет 1367 байт доходит ([120 §9](HISTORY.md#task-120)).

## 10. Открыто

- **Хвост #37.** У репортёра на lx.14 hysteria2 с IPv6-сервером при `mtu: 1280` и выведенных 1232 не работает, при `mtu: 1340` работает. Размер нисходящих пакетов причиной быть не может (замер 2026-11-02); кандидаты — `detour` на группу masque с переключениями и port hopping. Ждём debug-лог на актуальном ядре ([120 §9](HISTORY.md#task-120)).
- **Полевой случай [144](HISTORY.md#task-144) на устройстве** (критерий 10): конфиг «Warp chain» через `Warp relay` без правок, URLTest на IPv4 и IPv6 — не прогнан.
- **Внешние IPv6-фрагменты к WARP** под полом 1280 на узком пути не проверялись; по IPv4 фрагменты проходят.
- **`InitialPacketSize` 1331 на мобильной сети** не замерялся; вопрос №8 из [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) закрыт только для канала GL.
