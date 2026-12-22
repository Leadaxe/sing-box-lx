# HISTORY — SPEC 120 MTU_ALIGN

Текущее состояние — [SPEC.md](SPEC.md). Здесь — полные тексты задач, из которых она собрана, новые сверху.

До 2026-12-08 каждая правка области шла своей задачей; владелец решил собрать их в одну под номером первой (120). Тексты задач 144 и прежний текст самой 120 перенесены сюда записями с якорем `task-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «144 §3» находят место внутри записи. Шапки записей (тип, статус) — как были на 2026-12-08. Каталогов 144 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.md).

| Запись | Прежнее имя | Статус | Заголовок |
|---|---|---|---|
| [144](#task-144) | `MTU_ALIGN_STREAM_BOUNDARY` | D | MTU_ALIGN_STREAM_BOUNDARY |
| [120](#task-120) | `PATH_MTU_ALIGN` | D | PATH_MTU_ALIGN |

---

## 2026-12-22 — удалён код карты опций

После [165](../073-CHAIN/HISTORY.md#task-165) цепочка своей логики MTU не держит, и `AlignMap` с помощниками (`common/lxmtu/map.go`) и `Decision.ChainReason` (`mode.go`) вызывали только тесты. Спека держала вопрос «убрать или оставить» открытым; 22.12 AI PM решил убрать. Удалены `map.go`, `ChainReason`, `TestAlignMap` и проверки `ChainReason` в `TestDecisionString`. Выравнивание на старте (`Resolver`) не менялось, его тесты прежние. Описания `AlignMap` в записях ниже относятся к коду до этой даты.

---

<a id="task-144"></a>

## 144 — MTU_ALIGN_STREAM_BOUNDARY

Бывшая задача `SPECS/TASKS/144-MTU_ALIGN_STREAM_BOUNDARY`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | B (bug) — `lx.mtu_align` зажимает IP-туннель ниже 1280 через ограничение, которого на пути нет; внутри туннеля пропадает IPv6 |
| Статус | D (done) — код и юниты 2026-10-31 (§7); на устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| Изменено | [165](../073-CHAIN/HISTORY.md#task-165) (2026-11-26): ключ — `lx.detour.mtu_align`, исключения — `lx.detour.except_outbounds`; модель ёмкости этой задачи не меняется |
| Ветка | `lx` |
| Build-tag | — (пакет `common/lxmtu`, как и 120 — всегда в сборке) |
| Источник | Полевой разбор владельца 2026-10-31, CPH2411, LxBox 2.25.18-rc.2, ядро `1.14.3-lx.24-rc.2` |
| Связано | [120](#task-120) (модель ёмкости — меняется §2.1, §2.2), [073](../073-CHAIN/HISTORY.md#task-073) (звенья `chain` выравниваются тем же пакетом), [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) (начало линии: DF у внешнего сокета вложенного туннеля), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) (не эта линия: приём через потоковый `detour`) |

Выравнивание MTU из 120 получает три поправки. Ёмкость наверх несут только IP-туннели и
группы; любой другой узел — граница, что бы ни лежало под его `detour`. IP-туннель с IPv6
внутри не опускается ниже 1280. У AmneziaWG в накладные входит паддинг `s4`. Минимум по
группе (120 §2.5) остаётся как есть.

### §1. Проблема

#### §1.1. Полевой случай

Конфиг: WG-endpoint «🔗 Warp chain» (AWG 1.5 к WARP `162.159.192.181:4500`, `mtu` 1280,
адреса IPv4 + IPv6) с `detour: "Warp relay"`. `Warp relay` — selector примерно на 150 узлов
(vless, trojan, hysteria2, vmess, `direct-out`); выбран `direct-out`. DNS: `strategy: prefer_ipv6`.

URLTest узла на `https://www.gstatic.com/generate_204` даёт `-1` (таймаут 5 с), стабильно.
A/B на устройстве, 4G, один конфиг, меняется только `detour`:

| `detour` | IPv6 `[2606:4700:4700::1111]` | IPv4 `1.1.1.1` | `gstatic` |
|---|---|---|---|
| нет | 111–122 мс | 115–120 мс | 275–346 мс |
| `direct-out` | 258 мс | 96 мс | 299 мс |
| `Warp relay` | `-1` | 99 мс | `-1` |

Лог ядра в третьем случае:

```
lx: mtu_align: 🔗 Warp chain mtu 1280 → 1220 clamped (detour 🏠 Home server[wireguard] mtu 1280 via vpn-2 via 🏴 🇩🇪 Germany, Frankfurt am Main | [BL] via Warp relay − 60 ipv4)
```

#### §1.2. Механизм

1. Один член `Warp relay` — vless + XHTTP — ходит через `detour: vpn-2`, а в `vpn-2` есть WG
   «🏠 Home server» с `mtu` 1280. По 120 §2.1 vless «с `detour`» транзитивно отдаёт ёмкость
   detour'а; группа берёт минимум; получается 1280, и «🔗 Warp chain» зажимается до
   1280 − 60 = 1220.
2. Ограничения на самом деле нет: WG-пакеты WARP идут в vless байтами TCP-потока. TCP поверх
   Home server сам берёт MSS по его 1280 и режет поток на сегменты; на той стороне поток
   собирается обратно. Пакет любого размера доходит целиком.
3. gvisor не поднимает IPv6 на канале с MTU меньше 1280 (`calculateNetworkMTU` →
   `ErrInvalidEndpointState`, [ipv6.go](../../../submodules/gvisor/pkg/tcpip/network/ipv6/ipv6.go)).
   IPv6-соединения внутри «🔗 Warp chain» висят без ошибки, IPv4 работает.
4. `prefer_ipv6` отдаёт домену AAAA первым, WG-endpoint диалит адреса по очереди
   (`N.DialSerial`), первая IPv6-попытка съедает весь таймаут URLTest. Приложения в TUN
   не замечают: у них Happy Eyeballs откатывается на IPv4.

Зажим ниже 1280 хуже, чем отсутствие `lxmtu`: без него внешние пакеты резались бы на
IPv4-фрагменты и проходили, а с ним IPv6 внутри туннеля пропадает целиком.

#### §1.3. Недосчёт `s4`

`TunnelOverhead` считал AmneziaWG как WireGuard: 32 + IP/UDP. В AWG 2.0 перед каждым
транспортным пакетом идёт паддинг `s4` (`send.go` форка), и внешний пакет больше на `s4` байт.
Под датаграммным ограничением верхний туннель получал `mtu` на `s4` больше, чем влезает.
`h1`–`h4` размер не меняют; `jc`/`jmin`/`jmax`, `s1`–`s3`, I1–I5 относятся к хендшейку и в
расчёт данных не входят.

#### §1.4. Почему не перепаковка на входе в туннель

Masque и WG несут IP-пакет верхнего узла как одну датаграмму; на другом конце — чужой сервер
(WARP, чужой WG), который ждёт один пакет в одной датаграмме. Единственная «перепаковка» —
IP-фрагментация, и она уже делается gvisor'ом: по IPv4 фрагменты проходят (каждый пакет
едет двумя), по IPv6 WARP их теряет (120 §1.1). Источник больших пакетов — quic-go внутри
hysteria2 или стек верхнего WG; обратного сигнала к ним нет (сокет на netstack, ICMP и DF не
действуют), размер задаётся при создании. Отсюда выравнивание заранее — единственный путь.

Полный отказ от `lxmtu` рассматривался и отвергнут (2026-10-31): он откатывает дефолт
«hysteria2 через WARP на IPv6-сервер работает» (issue #37, с lx.14) и контракт звеньев
`chain` из 073 §3.5, а hysteria2 через WARP на IPv6 снова висит без строки в логе.

### §2. Поведение

#### §2.1. Ёмкость узла (заменяет таблицу 120 §2.1)

Одно правило: ёмкость наверх несут только IP-туннели и группы. Любой другой узел — граница
с ёмкостью `∞`, что бы ни лежало под его `detour`. Классификация по протоколам не ведётся:
новый тип из апстрима автоматически граница.

| Класс | Узлы | Ёмкость наверх |
|---|---|---|
| IP-туннели | `wireguard`, `masque`, `tailscale`, `openvpn-client`, `openconnect` | эффективный `mtu` (после выравнивания и пола §2.2) |
| Группы | `selector`, `urltest` | min по членам, рекурсивно (без изменений) |
| `chain` как цель `detour` | — | ∞ + предупреждение (без изменений) |
| Всё остальное | прокси любого типа, `direct` | ∞ |

Чем это оплачено. Потоковые прокси (`vless`, `vmess`, `trojan`, `anytls`, `trusttunnel`,
`tuic` в `quic`, UoT, `multiplex`) доставляют датаграмму верхнего узла целиком, TCP под ними
сам берёт MSS; `hysteria`, `hysteria2`, `tuic` в `native` режут и собирают сами
(`fragUDPMessage` в sing-quic). У них ∞ по существу. `shadowsocks` и `socks` с UDP и
собственным `detour` на туннель пропускают ограничение датаграммами — этот транзит больше
не выравнивается (§5), явный `mtu` у верхнего туннеля остаётся выходом. Предупреждение для
`tuic` native из 120 снято: по коду sing-quic он режет, а не теряет.

Свой собственный размер граница при этом выравнивает по своему `detour`, как сейчас
(QUIC-узлы — 120 §2.2).

#### §2.2. Пол 1280 для IP-туннелей с IPv6

IP-туннель, несущий IPv6 внутри, не опускается ниже 1280, минимального MTU IPv6. Несущий
IPv6: WG-endpoint с IPv6-префиксом в `address`; `masque` всегда (CONNECT-IP выдаёт оба
семейства). Туннель только с IPv4 внутри опускается как раньше: gvisor отказывает только
IPv6-endpoint'у, а фрагменты по IPv4 проходят.

- `limit` ≥ 1280 — поведение 120 без изменений;
- `limit` < 1280 у туннеля с IPv6 — предел поднимается до 1280; значение, которое в итоге
  выше `limit` (дефолт, опущенный до 1280; явное 1280), получает Warn: путь уже, чем нужно
  туннелю, внешние пакеты будут резаться на фрагменты;
- явный `mtu` < 1280 в конфиге не повышается (ни один режим не повышает значения, 120 §2.3)
  и предупреждения не получает: он влезает.

Пол не касается `initial_packet_size` QUIC-узлов: у них свой кламп [1200, 1452] (120 §2.2).

#### §2.3. Накладные AmneziaWG

Для WG-узла с заданным `s4`: накладные = 32 + `s4` + IP/UDP. Без `s4` — как сейчас.

#### §2.4. Наблюдаемость

Причина решения (120 §4) показывает `s4` и пол:

```
lx: mtu_align: wg-exit mtu 1408 → 1328 (default) (detour wg-in[wireguard] mtu 1408 − 80 ipv4 (s4 20))
lx: mtu_align: wg-exit mtu 1408 → 1280 (default) (detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280)
lx: mtu_align: wg-exit mtu 1280 is above the path: detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280 leaves 1220 bytes, below the IPv6 minimum 1280; outer packets will be fragmented
```

Причина зажима через границу в строку не попадает: граница даёт ∞, решения нет.

### §3. Требования

1. Ёмкость считается по таблице §2.1; узел не-туннель и не-группа не передаёт ёмкость
   своего `detour` наверх.
2. IP-туннель с IPv6 внутри не получает эффективный `mtu` ниже 1280 от выравнивания (§2.2).
3. Накладные WG учитывают `s4` (§2.3).
4. Звенья `chain` идут через тот же расчёт и получают те же поправки.
5. Режимы, `except`, минимум по группе, кламп QUIC — без изменений.
6. Апстримные файлы не трогаются.

### §4. Критерии приёмки

1. Юнит: конфиг §1.1 (WG 1280 с IPv4 + IPv6 → selector из vless с `detour` на группу с WG
   1280 и `direct`) — эффективный `mtu` верхнего WG = 1280, решения нет.
2. Юнит: WG 1408 → WG 1408 напрямую — верхний 1348 (поведение 120 сохраняется).
3. Юнит: WG с IPv6-адресом → WG 1280 — верхний 1280, решение с `floor`, Warn; тот же WG
   только с IPv4 — 1220 без Warn; явный 1200 — остаётся, без Warn.
4. Юнит: hysteria2 → vless → masque — hysteria2 не выравнивается, решений нет.
5. Юнит: WG поверх shadowsocks / socks с `detour` на masque — не выравнивается (§5).
6. Юнит: AWG с `s4: 20` поверх WG 1408 — верхний 1408 − 60 − 20 = 1328, причина с `(s4 20)`.
7. Юнит: группа из vless и hysteria2 поверх WG 1280 — ёмкость группы ∞, hysteria2 сам
   выровнен по своему туннелю. Группа из vless и WG 1340 — ёмкость 1340.
8. Юнит: masque 1280 поверх WG 1340 — остаётся 1280 с Warn (пол), hysteria2 над ним 1232.
9. Юнит (`chain`, карта опций): `s4` в накладных; пол по `address`; tuic native без
   предупреждения.
10. Устройство: конфиг §1.1 без правок, сборка с фиксом — URLTest на `gstatic` и на
    `[2606:4700:4700::1111]` через «🔗 Warp chain» с `detour: "Warp relay"` проходит, в логе
    нет строки `clamped` для этого узла. **Не прогнано.**

### §5. Границы

- Транзит ограничения через `shadowsocks` / `socks` с UDP и собственным `detour` на туннель
  не выравнивается (решение владельца 2026-10-31): ради него нужна таблица классов на все
  протоколы с проверкой по коду на каждом синке, а в поле такой конфиг не встречался.
  Выход — явный `mtu` у верхнего туннеля.
- Динамический MTU при переключении селектора не делаем (решение владельца 2026-10-31):
  живые TCP сохраняют MSS, QUIC фиксирует размер при создании клиента, нужен хук на смену
  выбора по всей цепочке. Вернуться при живом случае.
- TUN-инбаунд в расчёт не входит: TCP от приложений ядро открывает заново со своим MSS,
  размер UDP задаёт приложение.
- Зажим WG поверх WG остаётся: в диапазоне от 1280 до дефолта он убирает двойные пакеты
  фрагментов, ниже 1280 его останавливает пол у туннелей с IPv6.

### §6. Риски

- Пол 1280 на реально узком датаграммном пути означает фрагменты. По IPv4 они проходят;
  внешние IPv6-фрагменты к WARP не проверялись.
- Критерий 10 на устройстве не прогнан: подтверждение из поля впереди.

### §7. Реализация

Апстримных файлов ноль.

- `common/lxmtu/graph.go`: `capacityOf` — ветка «любой узел с `detour`» (`detourCapacity`) и
  предупреждение tuic native удалены, всё, что не туннель и не группа, — `Unlimited`;
  `alignOf` — `s4` через `tunnelPadding`, пол через `FloorIPv6` + `carriesIPv6`
  (WG — IPv6-префикс в `address`, masque — всегда), Warn `FloorWarning` при эффективном
  значении выше предела пути.
- `common/lxmtu/table.go`: `IPv6MinimumMTU`, `TunnelOverhead(type, server, padding)`,
  `OverheadText`, `FloorIPv6`, `FloorWarning`.
- `common/lxmtu/map.go` (`chain`): то же по карте опций — `mapPadding`, `mapCarriesIPv6`.
- `protocol/chain/mtu.go`: `leafCapacity` без ветки tuic native.
- Тесты: `common/lxmtu` (`TestResolverProxyBoundary` с полевым случаем §1.1,
  `TestResolverFloor`, `TestResolverAWGPadding`, `TestAlignMap` дополнен), пре-пасс
  `box_lx_mtu_test.go` (транзитивные случаи переписаны под границу), `protocol/chain`
  `TestChainMTU` зелёный без правок.

---

<a id="task-120"></a>

## 120 — PATH_MTU_ALIGN

Бывшая задача `SPECS/TASKS/120-PATH_MTU_ALIGN`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — общий механизм выравнивания MTU и размера QUIC-пакета по пути для `chain` и `detour`; решение владельца 2026-10-09 |
| Статус | D (done) — код, тесты, стенд GL 2026-10-09 ([IMPLEMENTATION_REPORT.md](#task-120-implementation-report)); выпущено в lx.14. **Хвост #37 не закрыт:** репортёр 2026-10-10 на lx.14 — при `mtu: 1280` с выведенным `initial_packet_size → 1232` по-прежнему не работает, `mtu: 1340` работает; комментарий без ответа. Замер 2026-11-02: нисходящий IPv6-пакет 1367 байт при `mtu` 1280 проходит, размер серверных пакетов причиной быть не может; ответ с просьбой о debug-логе дан 2026-11-02 — §9; закрыта владельцем 2026-11-14 |
| Изменено | [165](../073-CHAIN/HISTORY.md#task-165) (2026-11-26): `lx.mtu_align` переехал в `lx.detour.mtu_align`, `except` — в `lx.detour.except_outbounds`; старый ключ — ошибка загрузки. Своей MTU-логики у цепочки больше нет: её узлы выравниваются общим проходом по `detour`, ёмкость хопа — минимум позиции и хопа ниже. Каждое изменённое поле видно в `GetOutboundConfig` |
| Ветка | `lx` |
| Build-tag | нет (расчёт — чистый код над опциями); состояние `chain` в UI — за `with_lx_command`, как раньше |
| Заявка | [Leadaxe/sing-box-lx#37](https://github.com/Leadaxe/sing-box-lx/issues/37) — hysteria2 через `detour` на masque (WARP) не работает на IPv6-цель |
| Связано | [073](../073-CHAIN/HISTORY.md#task-073) §3.5 (MTU звеньев — исходная реализация, переезжает в общий пакет) · [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) (внешний QUIC masque, `InitialPacketSize` 1242) · [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) (DF снят у внешнего сокета masque) · [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) (корневой блок `lx`) · [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) (дефект «ICMP Packet Too Big с фиксированным 1280») · [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (вопрос №8: `InitialPacketSize` 1331 против 1242) · [144](#task-144) (правки модели ёмкости 2026-10-31: §2.1/§2.2 заменены) · [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) (**не эта линия**: приём через потоковый `detour`, `ErrShortBuffer` закрывал транспорт; над IP-туннелями netstack усекает молча, как ядро) |

Узел, стоящий над IP-туннелем (через `detour` или как звено `chain`), получает размер пакета,
который в этот туннель влезает: `mtu` — у туннелей, `initial_packet_size` — у QUIC-прокси.
Считается один раз на старте по конфигу, управляется одним ключом `lx.mtu_align`, явные значения
по умолчанию только понижаются, всё дописанное видно в логе с причиной.

Scope: **client-only** (outbound/endpoint).

---

### §1. Проблема

#### §1.1. Issue #37

hysteria2 с `detour` на masque (WARP, `mtu` 1280 по умолчанию) работает на IPv4-сервер и не
работает на IPv6-сервер. quic-go внутри hysteria2 шлёт пакеты с UDP-payload 1280 байт; по IPv4 это
IP-пакет 1308 байт, по IPv6 — 1328. Оба не влезают в MTU 1280, gvisor режет их на фрагменты.
IPv4-фрагменты WARP пропускает, IPv6-фрагменты теряет.

Замер на чистом канале (GL, Амстердам, 2026-10-09; WARP h3, наш ключ):

| masque `mtu` | UDP по IPv6 через туннель | QUIC Initial по IPv6 (google, facebook) |
|---|---|---|
| 1280 | проходит до 1232 байт payload, с 1240 — 0/3 | 1200, 1232 — OK; 1252, 1280 — TIMEOUT |
| 1340 | проходит до 1280, с 1300 — 0/3 | OK на всех размерах |

UDP по IPv4 проходит на всех размерах до 1350 в обоих случаях (фрагменты пропускаются).
Порог ровно там, где IPv6-пакет перестаёт помещаться в MTU туннеля.

#### §1.2. Та же задача у `chain`, но только у `chain`

`chain` (073 §3.5) уже понижает `mtu` туннельного звена на накладные туннеля под ним. Обычный
`detour` — которым собран конфиг репортёра и большинство многохоповых конфигов — не делает
ничего. QUIC-прокси (hysteria2, tuic, hysteria) не выравниваются ни там, ни там.

#### §1.3. Внешний QUIC masque стартует с 1242

`InitialPacketSize` внешнего QUIC к WARP — константа 1242 (взята у usque). quic-go считает бюджет
датаграммы консервативно: `InitialPacketSize − 37` = 1205 байт, а внутренний пакет 1280 с байтом
context-id требует 1281. Бюджет растёт только по PMTUD: старт после подтверждения хендшейка, первая
проба через 5 RTT (1347 → бюджет 1310). Итог: **окно ≈ 6 RTT после подъёма туннеля**, в котором
каждый внутренний пакет 1205…1280 байт отбивается `DatagramTooLarge` → ICMP «too big» c MTU 1280
(для стека это ничего не меняет, пакет уже ≤ 1280) → молча пропадает. Апстримный masque-client
ставит `mtu + 51`.

ICMP Packet Too Big при этом всегда называет 1280 (`connectip.minMTU`), а не фактический бюджет —
дефект из 107.

### §2. Модель

#### §2.1. Ёмкость узла

`capacity(tag)` — сколько байт IP-пакета пронесёт узел для узла над собой:

| Тип | Ёмкость |
|---|---|
| `masque`, `wireguard` (endpoint и legacy outbound), `openvpn-client`, `openconnect` | его **эффективный** `mtu` (после собственного выравнивания, рекурсивно вниз) |
| `tailscale` endpoint | `system_interface_mtu`, иначе 1280 (дефолт TUN tailscale) |
| `selector`, `urltest` | min по всем достижимым узлам, рекурсивно |
| любой другой узел с `detour` | транзитивно `capacity(detour)` — сам он поверх IP ничего не добавляет |
| `direct`, TCP-прокси, прокси с UDP-релеем (ss, socks, vless, trojan, …) без `detour` | ∞ (уровня IP нет) |
| `tuic` в `udp_relay_mode: native` | ∞ + предупреждение (как в 073) |
| `chain` как цель `detour` | ∞ + предупреждение («цепочка выравнивает себя сама») |
| цикл `detour` | ∞; цикл отвергает штатная проверка зависимостей на старте |

#### §2.2. Потребность узла

`fam` — семейство адреса `server` узла (для WG endpoint — `peers[0].address`, для legacy WG —
`server`); домен или не разобрано → IPv6 (консервативно, как в 073). `ipudp(v4)` = 28,
`ipudp(v6)` = 48.

| Тип верхнего узла | Поле | Предел `limit` | Накладные | Комментарий |
|---|---|---|---|---|
| `wireguard` | `mtu` | `cap − 32 − ipudp` | 60 / 80 | как в 073 |
| `masque` | `mtu` | `cap − 51 − ipudp` | 79 / 99 | вместо оценки 90; 51 = заголовок QUIC + тег AEAD + кадр DATAGRAM + context-id (как `mtu + 51` апстрима) |
| `hysteria2`, `tuic`, `hysteria` | `initial_packet_size` | `cap − ipudp`, кламп [1200, 1452] | — | вместе с полем ставится `disable_path_mtu_discovery: true` (§2.4) |
| `openvpn-client`, `openconnect` | — | — | неизвестны | не трогаются; одно предупреждение, если под ними есть ёмкость |

Для WARP по умолчанию (masque 1280): hysteria2 по IPv6 → 1232, по IPv4 → 1252 — ровно значения,
проверенные в §1.1.

Если `limit < 1200` для QUIC-узла (туннель `mtu` < 1248 под IPv6-сервером), QUIC-минимум не
даёт влезть: ставится 1200 и пишется предупреждение «не поместится, минимум QUIC».

#### §2.3. Режимы `lx.mtu_align`

Один ключ в корневом блоке `lx` (098), общий для `chain` и `detour`:

```jsonc
"lx": { "mtu_align": "clamp" }                      // строка — режим
"lx": { "mtu_align": { "mode": "clamp", "except": ["my-wg"] } }  // объект — режим + исключения
```

| Режим | Поле не задано | Задано явно и **больше** `limit` | Задано явно и влезает |
|---|---|---|---|
| `off` | не трогаем | не трогаем | не трогаем |
| `fill` | дописываем `limit` | не трогаем; предупреждение «не влезет под <tag>» | не трогаем |
| `clamp` **(дефолт)** | дописываем `limit` | **понижаем** до `limit`; в лог: configured → effective, причина | не трогаем |

Ни один режим не повышает значения. `except` — теги, которые не трогаются ни в одном режиме
(без per-node ключей в апстрим-структурах опций). Дефолт `clamp` сохраняет уже выпущенный
контракт `chain` (073: «`mtu` в конфиге = как самостоятельного, цепочка только понижает»).

#### §2.4. PMTUD у QUIC-узла

quic-go не умеет «потолок», только «стартовый размер + поиск вверх до 1452». Под туннелем:
по IPv6 поиск сам упирается (фрагменты теряются, пробы проваливаются); по IPv4 пробы «проходят»
через фрагментацию, и каждый пакет едет двумя. Поэтому вместе с **выведенным**
`initial_packet_size` ставится `disable_path_mtu_discovery: true`. Если `initial_packet_size`
задан явно — узел не трогается целиком, включая PMTUD (bool не отличает «явный false» от
«не задан»).

#### §2.5. Группы и динамика

Берётся min по всем членам группы на старте; при переключении селектора/urltest значение не
меняется (как в 073). Размер QUIC-пакета фиксируется при создании клиента в sing-quic и живёт
до его пересоздания; MTU устройства WG — при создании устройства. Переключение детура не
переезжает живое QUIC-соединение hy2 на новый путь. Min — единственный вариант, при котором узел
работает в любом состоянии группы без пересоздания. Цена на широком члене группы: до 200 байт на
пакет (1452 → 1252) и отсутствие PMTUD. Выход для тех, кому это критично: явное значение в
`fill`, тег в `except`, `off`.

#### §2.6. Внешний QUIC masque

`InitialPacketSize` внешнего QUIC = `mtu + 51`, кламп [1200, 1452]. Берётся уже выровненный
`mtu`, поэтому masque под WG получает согласованное значение автоматически. ICMP Packet Too Big
называет фактический бюджет датаграммы минус context-id (не константу 1280); если бюджет меньше
1280, ICMP всё равно называет 1280 — ниже минимума IPv6 стек не опустится, а честное число
только зациклит повтор.

### §3. Где считается

- **`detour`:** пре-пасс в `box_lx.go` рядом с `applyLXOptions`, **до** создания узлов: обход
  `options.Endpoints` + `options.Outbounds` по тегам, правка типизированных опций на месте
  (`*option.Hysteria2OutboundOptions` и т.д.). Порядок узлов в конфиге не важен; апстрим-файлы
  конструкторов hysteria2/tuic/hysteria не трогаются — они читают `QUICOptions` как есть.
- **`chain`:** тот же пакет расчёта вместо собственного `mtu.go`; звенья-QUIC на позициях ≥ 1
  получают `initial_packet_size`/PMTUD по той же таблице; накладные masque — по семейству.
- **masque:** `InitialPacketSize` и ICMP — внутри outbound'а, от итогового `mtu`.

Общий код — новый пакет без build-tag (`common/lxmtu`): таблицы §2.1–2.2, режимы §2.3,
обход графа, результат `Decision{Tag, Field, Configured, Effective, Reason, Warning}`.

### §4. Наблюдаемость

- На старте — одна Info-строка на изменённое поле:
  `mtu_align: hy2-us initial_packet_size → 1232 (detour warp[masque] mtu 1280 − 48 ipv6; pmtud off)`,
  `mtu_align: wg-exit mtu 1420 → 1200 clamped (limited by warp[masque] mtu 1280 via sel −80 ipv6)`.
  Предупреждения (`fill` с явным значением больше предела, `native` tuic, неизвестные накладные,
  QUIC-минимум) — Warn.
- `chain` сохраняет `mtu_configured/mtu_effective/mtu_reason` в `ChainInfo`; причина получает
  префикс режима (`clamped:` / `filled:` / `kept (explicit, fill)`). Выдача решений по `detour`
  в lx RPC — вне этой задачи (кандидат в OBSERVABILITY).

### §5. Требования

1. hysteria2/tuic/hysteria без явного `initial_packet_size` над IP-туннелем (через `detour`,
   группу под `detour`, транзитивный `detour`, звено `chain`) получают `cap − ipudp(fam)` и
   `disable_path_mtu_discovery: true`.
2. Туннель без явного `mtu` над IP-туннелем получает `cap − overhead(type, fam)`; masque — 79/99.
3. Режимы `off` / `fill` / `clamp` и `except` работают по таблице §2.3 одинаково для `detour`
   и `chain`; дефолт `clamp`; неизвестный режим или тег в `except` — ошибка старта.
4. Явно заданное поле, которое влезает, не меняется ни в одном режиме. Поле, которое не влезает:
   `fill` — предупреждение, `clamp` — понижение с записью configured → effective.
5. Ёмкость считается рекурсивно по §2.1; группа — min; цикл не зацикливает расчёт.
6. Поведение `chain` для `mtu` при дефолтном режиме не меняется (существующие тесты
   `TestChainMTU` и стенд `lx-test/chain` зелёные), кроме накладных masque 90 → 79/99.
7. `InitialPacketSize` внешнего QUIC masque = `mtu + 51` (кламп); ICMP Packet Too Big называет
   фактический бюджет (≥ 1280).
8. Без `lx.mtu_align` в конфиге поведение = `clamp`; `sing-box check` принимает все формы ключа.

### §6. Критерии приёмки

1. Юниты пакета: таблица формул по типам и семействам; selector/urltest под detour → min;
   транзитивный detour; цикл; явные значения в трёх режимах; `except`; QUIC-минимум; tuic native
   и chain как цель → ∞ + предупреждение; openvpn над туннелем → предупреждение.
2. Юниты box-пре-пасса: конфиг репортёра (#37) без правок → у hysteria2 `initial_packet_size`
   1232 (IPv6-сервер) и PMTUD off; тот же конфиг с IPv4-сервером → 1252; с явным 1300 в `clamp`
   → 1232, в `fill` → 1300 + предупреждение.
3. `TestChainMTU` и `lx-test/chain` зелёные; chain-звено hysteria2 над WG получает размер.
4. masque: юнит на `InitialPacketSize` от `mtu` (1280 → 1331, 1420 → 1452 кламп); ICMP-юнит.
5. Стенд GL: конфиг репортёра (с нашим WARP-ключом) против живого hysteria2-сервера — через
   masque по умолчанию; если IPv6-сервера hy2 нет — QUIC-проба к IPv6-хосту через masque с
   выведенным размером (как в §1.1) плюс hy2 по IPv4 на штатность.
6. Замер §1.3 до/после: первый пакет 1280 байт сразу после подъёма туннеля при 1242 теряется,
   при `mtu + 51` проходит.
7. `make -f Makefile.lx lx-build`; `go vet`/`go test` затронутых пакетов (`common/lxmtu`,
   `protocol/chain`, `protocol/masque`, `transport/masque/connectip`, корень `box_lx_test.go`).

### §7. Границы

- Направление «сервер → клиент» не управляется с нашей стороны; на практике оно само
  ограничивается потерей проб (видно в §1.1).
- xhttp по h3 и naive (cronet) не выравниваются: свой QUIC-транспорт, под туннелем редкость.
- Рантайм-адаптация (пересоздание QUIC-клиента по переключению селектора, когда у него нет живых
  соединений) — отдельная версия, не здесь.
- `openvpn`/`openconnect` как верхние узлы: накладные не выводятся, только предупреждение.
- Серверная сторона.
- Выдача решений по `detour` в lx RPC / Clash API — кандидат в OBSERVABILITY.

### §8. Риски

- `clamp` понижает явный `mtu` под обычным `detour`, чего раньше не было: пользователь с
  заведомо нерабочим `mtu: 1420` у WG под masque увидит в логе понижение, а не молчаливую
  поломку. Для тех, кто хотел именно 1420, — `except`/`fill`/`off`.
- Выведенное `disable_path_mtu_discovery: true` у hy2 на широком члене группы — потеря до 14 %
  полезной нагрузки на пакет против 1452. Для brutal CC пропускная способность задана конфигом.
- Поднятый `InitialPacketSize` внешнего QUIC masque (1331 при 1280) паддит Initial-пакеты
  хендшейка до 1331: снаружи 1359 (IPv4) / 1379 (IPv6). С DF, снятым в 028, узкий путь
  дофрагментирует, отказа нет. Вопрос №8 из 110 закрывается замером §6.6.

### §9. Хвост #37: `mtu` 1280 с выведенным 1232 не работает, 1340 работает

Разбор 2026-11-02 по комментарию репортёра от 2026-10-10 (lx.14, без ответа; issue закрыт
2026-10-09). Строки `mtu_align` у него есть, hy2 на IPv6-сервер получил `initial_packet_size
→ 1232`, и всё равно `dial quic: timeout: no recent network activity`; `mtu: 1340` у masque
лечит. Это **не** SPEC 150: над IP-туннелем читатели (сокет ядра, netstack) усекают молча,
потокового `detour` в его конфиге нет.

Что известно по коду:

- Выравнивание действует только на путь клиент → сервер. Сервер hysteria2 стартует с
  `InitialPacketSize = 1280` (apernet/quic-go `a10df75c`, которым собран hysteria core, и
  sagernet/quic-go 0.61 — одна константа) и **не опускает** стартовый размер по
  `max_udp_payload_size` партнёра: параметр задаёт только потолок PMTUD
  (`newMTUDiscoverer(start = config.InitialPacketSize, max = min(1452, peer))`,
  `connection.go`). Сам параметр у quic-go-клиента зашит как 1452 (`MaxPacketBufferSize`),
  конфигом не меняется. Значит с первого Handshake-пакета сервер шлёт по IPv6 пакеты
  **1328 байт**, и фраза §7 «направление сервер → клиент само ограничивается потерей проб»
  для стартового размера неверна: 1280 не проба, ниже сервер не уйдёт.
- На нашей стороне приём не ограничен `mtu`: `connectip.ReadPacket` отдаёт датаграмму целиком,
  `stackDevice.Write` вызывает `DeliverNetworkPacket` без проверки размера, в gvisor проверка
  MTU только на отправке (`ipv6.go`, `packetMustBeFragmented`). Пакет 1328 байт, дошедший до
  нас, стек принял бы.
- Что меняется для Cloudflare при `mtu: 1340`: только размер наших внешних пакетов
  (`InitialPacketSize` 1391 против 1331, §2.6). Гипотеза «edge ограничивает датаграмму к нам
  размером наших пакетов, и при 1331 внутренний 1328 не помещается» **опровергнута замером**
  (ниже).

**Замер 2026-11-02** (Mac владельца за роутером `home`, выход через собственный Xray в NL с
`routeOnly: true`; masque h3 `mtu: 1280` и `mtu: 1340` без detour; DNS по UDP через SOCKS5
UDP-ASSOCIATE к `2001:4860:4860::8888`, EDNS 4096 + DO, стенд `h2t/dns-mtu.json`, `dnsq.py`):

| Запрос | Payload ответа | IPv6-пакет внутри туннеля | `mtu` 1280 | `mtu` 1340 |
|---|---|---|---|---|
| `. DNSKEY` | 1139 | 1187 | 4/5 (первый — таймаут на подъёме туннеля) | туннель не поднялся |
| `org DNSKEY` | 1319 | **1367** | **5/5**, 60–70 мс | туннель не поднялся |
| `cloudflare.com TXT` | 2649 → TC 43 | — | резолвер сам усёк | туннель не поднялся |

Нисходящий внутренний IPv6-пакет 1367 байт, крупнее и 1328 (серверный пакет hy2), и самого
`mtu` 1280, доходит до стека целиком. Значит направление сервер → клиент при `mtu` 1280 через
WARP **не ограничено**, и стартовые 1280-байтные пакеты сервера hysteria2 репортёра должны были
доходить. Причина его отказа при 1280 остаётся неизвестной; кандидаты вне размера пакета:
`detour` на группу `warp-masque-auto` (в его логе рядом с таймаутами hy2 идут `lx penalty:
selection moved` / `failover` между членами masque — QUIC-сокет hy2 живёт на сессии одного
члена, переключение группы его не переносит) и port hopping `server_ports`. Нужен его debug-лог
на актуальном ядре.

При `mtu: 1340` с этого пути внешний QUIC не поднимается (`dial quic: timeout: no recent network
activity`): Initial 1391 + 28 = 1419 байт на проводе, а path MTU с Mac за роутером ≈ 1390
([mac-awg-mtu-behind-home-masque]); фрагменты до WARP не доходят. У репортёра путь шире, у него
1340 работало. Это и есть цена пути 2 ниже.

Пути, рассматривавшиеся до замера (после него путь 1 не нужен — приём и так не ограничен; решения владельца нет):

1. Внешний `InitialPacketSize` masque считать не от `mtu`, а от `max(mtu, 1328) + 51`, чтобы
   стартовые серверные пакеты IPv6 (1280 payload) входили при `mtu` по умолчанию. Цена —
   Initial-пакеты хендшейка 1379 на проводе (IPv4), на узком пути фрагментация (DF снят в 028).
2. Поднимать `mtu` masque до 1340 через `mtu_align`, когда над ним QUIC-прокси с IPv6-сервером
   (WARP принимает внутренние пакеты до ≥ 1328, §1.1). Цена — внешний путь ≈ 1440 байт.
3. Только документация и предупреждение в логе: QUIC-прокси над туннелем `mtu < 1328` с
   IPv6-сервером → Warn с советом `mtu: 1340`.

Итог замера: причина у репортёра не в размере нисходящих пакетов. Ответ дан 2026-11-02
([#37, комментарий](https://github.com/Leadaxe/sing-box-lx/issues/37#issuecomment-6583791451)):
просьба о debug-логе на актуальном ядре с `mtu: 1280` и о прогоне с `detour` на одиночный узел
masque вместо группы; issue переоткроется, когда будет за что зацепиться.

<a id="task-120-plan"></a>

### План (бывший PLAN.md задачи)

#### Этапы и файлы

##### Этап 1 — общий пакет `common/lxmtu` (новый, без build-tag)

| Файл | Что |
|------|-----|
| `common/lxmtu/table.go` | Константы и таблицы §2.1–2.2 SPEC: `IPUDP(fam)`, `TunnelOverhead(type, fam)`, `IsTunnelType`, `TunnelDefaultMTU`, QUIC-кламп |
| `common/lxmtu/mode.go` | `Mode` (`off`/`fill`/`clamp`), `Policy{Mode, Except}`, разбор строки/объекта (`option.LXMTUAlign`), решение `apply(configured, limit)` → `Decision` |
| `common/lxmtu/graph.go` | Обход по опциям: `Resolver` над `[]option.Outbound` + `[]option.Endpoint` (мапа tag → узел), `Capacity(tag)` с мемоизацией и защитой от цикла, `Demand(node)` по типу, `Align()` → `[]Decision` с правкой типизированных опций на месте |
| `common/lxmtu/decision.go` | `Decision{Tag, Field, Configured, Effective, Reason, Warning}`, форматирование строк лога §4 |
| `common/lxmtu/*_test.go` | Критерии §6.1 |

Типизированный доступ к полям по типу узла — через type switch по `*option.XxxOptions`
(hysteria2/tuic/hysteria → `QUICOptions`; wireguard endpoint / legacy; masque; openvpn-client;
openconnect; tailscale; selector/urltest/chain). Для `chain` (работает с `map[string]any` после
strip/rewrite) — второй вход `AlignMap(typeName, m, capacityBelow, fam)` с той же таблицей.

##### Этап 2 — masque

| Файл | Что |
|------|-----|
| `protocol/masque/outbound.go` | `InitialPacketSize: 1242` → `lxmtu.MASQUEOuterInitialPacketSize(mtu)` (= `mtu + 51`, кламп [1200, 1452]) |
| `protocol/masque/initial_packet_size_lx_test.go` | 1280 → 1331, 1420 → 1452, 1100 → 1200 (кламп) |
| `transport/masque/connectip/connectip.go` | ICMP Packet Too Big: `max(minMTU, MaxDatagramPayloadSize − len(contextIDZero))` вместо константы |
| `transport/masque/connectip/icmp_mtu_lx_test.go` | бюджет 1310 → ICMP 1309; бюджет 1205 → ICMP 1280 |

##### Этап 3 — `detour`: пре-пасс и ключ

| Файл | Что |
|------|-----|
| `option/lx.go` | `LXOptions.MTUAlign *LXMTUAlign` (`json:"mtu_align"`), `LXMTUAlign` с `UnmarshalJSON` строка-или-объект (`mode`, `except`), валидация режима; `LXResolved.MTUAlign LXMTUAlignResolved{Mode, Except}`; дефолт `clamp` |
| `option/lx_test.go` | парсинг обеих форм, неизвестный режим — ошибка, пустой блок = `clamp` |
| `box_lx.go` | в `applyLXOptions` после `ResolveLX`: `lxmtu.NewResolver(options, policy).Align()` → Info/Warn по решениям; неизвестный тег в `except` — ошибка |
| `box_lx_test.go` | критерии §6.2 на `option.Options` (без поднятия box): конфиг #37 → 1232/PMTUD off; IPv4 → 1252; явный 1300 в clamp/fill; selector под detour; транзитивный detour; endpoint WG под masque |

##### Этап 4 — `chain`

| Файл | Что |
|------|-----|
| `protocol/chain/mtu.go` | константы/`overheadOf`/`isTunnelType`/`tunnelDefaultMTU`/`mtuFromMap` → вызовы `lxmtu`; `applyMTU` → `lxmtu.AlignMap` с политикой из контекста (`LXResolved.MTUAlign`); для QUIC-звеньев — `initial_packet_size` + `disable_path_mtu_discovery` в `m` |
| `protocol/chain/transform.go` | `cloneInfo`: `mtuReason` с префиксом режима; QUIC-поля в `describe()` |
| `protocol/chain/chain_test.go` | `TestChainMTU` остаётся зелёным (masque 90 → 79/99 правится в ожиданиях, если задето); новый кейс hysteria2-звено над WG |

##### Этап 5 — доки

| Файл | Что |
|------|-----|
| `docs-lx/lx-config.ru.md`, `docs-lx/lx-config.md` | §13: ключ `lx.mtu_align` (строка/объект, режимы, `except`), пример в §0; §4 masque: `InitialPacketSize` = `mtu + 51`; §10 chain: ссылка на общий механизм |
| `docs-lx/protocols-transports.ru.md`, `.md` | masque: таблица выводимых значений под туннелем (hy2 1232/1252); hysteria2/tuic: примечание про `detour` на туннель |
| `SPECS/FEATURES/015-CHAIN/FEATURE.md` | «Правила и гарантии»: MTU-контракт → общий механизм, ссылка на 120; строка 120 в «Задачах фичи» |
| `SPECS/FEATURES/009-MASQUE_WARP/FEATURE.md` | «Границы»: WARP теряет внутренние IPv6-фрагменты; `InitialPacketSize` внешнего QUIC; строка 120 |
| `SPECS/README.md` | строка 120 в Roadmap |
| `docs-lx/lx-changelog.md` | секция следующего тега |

#### Что не меняется

- Апстрим-файлы `protocol/hysteria2/outbound.go`, `protocol/tuic/outbound.go`,
  `protocol/hysteria/outbound.go`: читают `options.InitialPacketSize` /
  `options.DisablePathMTUDiscovery` как раньше — пре-пасс правит опции до них.
- `common/dialer`: детур-диалер не трогается.
- sing-quic / quic-go: без форка и патчей.
- Поведение `chain` при дефолтном режиме для WG-звеньев.

#### Зона касания upstream

`// lx:` блоков в апстрим-файлах **не добавляется**: `box_lx.go`, `option/lx.go`,
`protocol/masque/*`, `transport/masque/*`, `protocol/chain/*`, `common/lxmtu/*` — lx-файлы.
`go.mod` не меняется.

#### Проверка

- `gofmt -l` на тронутых файлах.
- `go vet` + `go test` с `-ldflags=-checklinkname=0`, тулчейн из `go.version`:
  `./common/lxmtu/...`, `./option/...`, `./protocol/chain/...` (`-tags with_lx_chain,with_quic,with_gvisor,with_wireguard`),
  `./protocol/masque/...`, `./transport/masque/...` (`-tags with_quic,with_gvisor`), корень (`box_lx_test.go`).
- `make -f Makefile.lx lx-build`; `sing-box check` конфига #37 (с заглушками ключей) и конфигов
  с тремя формами `lx.mtu_align`.
- `lx-test/chain` стенд.
- GL (Амстердам): §6.5–6.6 SPEC — тестовое ядро в `/tmp`, без TUN, под `timeout`, уборка после.

<a id="task-120-tasks"></a>

### Чеклист (бывший TASKS.md задачи)

#### 1. Спека

- [x] 1.1 SPEC.md, PLAN.md, TASKS.md; замер на GL (§1.1 SPEC), разбор 1242 (§1.3)
- [x] 1.2 Строка 120 в Roadmap `SPECS/README.md`; строки в FEATURE 015 и 009

#### 2. `common/lxmtu`

- [x] 2.1 Таблицы: `IPUDP`, `TunnelOverhead` (WG 60/80, masque 79/99), `IsTunnelType`, `TunnelDefaultMTU`, QUIC-кламп [1200, 1452], `MASQUEOuterInitialPacketSize`
- [x] 2.2 Режимы `off`/`fill`/`clamp` + `except`; `apply(configured, limit)` → `Decision`
- [x] 2.3 Обход графа по опциям: ёмкость (туннели, tailscale, группы min, транзитивный detour, ∞ по умолчанию, tuic native / chain — предупреждение), мемоизация, защита от цикла
- [x] 2.4 Потребность по типу: wireguard (endpoint, legacy), masque, hysteria2/tuic/hysteria (`QUICOptions` + PMTUD off), openvpn-client/openconnect (предупреждение)
- [x] 2.5 `AlignMap` для `chain` (map-форма после strip/rewrite)
- [x] 2.6 Юниты §6.1 SPEC

#### 3. masque

- [x] 3.1 `InitialPacketSize` = `mtu + 51` с клампом; юнит
- [x] 3.2 ICMP Packet Too Big — фактический бюджет (≥ 1280); юнит

#### 4. `detour`

- [x] 4.1 `option/lx.go`: `mtu_align` строка-или-объект, валидация, дефолт `clamp`, `LXResolved.MTUAlign`; юниты
- [x] 4.2 `box_lx.go`: пре-пасс после `ResolveLX`, Info/Warn по решениям, ошибка на неизвестный тег в `except`
- [x] 4.3 `box_lx_test.go`: §6.2 SPEC

#### 5. `chain`

- [x] 5.1 `mtu.go` на `lxmtu`; политика из контекста; QUIC-звенья получают `initial_packet_size`/PMTUD
- [x] 5.2 `cloneInfo`/`describe` с режимом; `TestChainMTU` зелёный; кейс hysteria2 над WG

#### 6. Проверка

- [x] 6.1 `gofmt`, `go vet`, `go test` затронутых пакетов под тегами из PLAN
- [x] 6.2 `make -f Makefile.lx lx-build`; `sing-box check` конфига #37 и трёх форм ключа
- [x] 6.3 `lx-test/chain`
- [x] 6.4 GL: §6.5 (hy2 IPv4 через masque — работает, лог выравнивания 1252; QUIC-проба IPv6 — без изменений), §6.6 (первый пакет 1280 байт: 0/5 при 1242 → 5/6 при `mtu + 51`); сквозной hy2 по IPv6 — нет сервера, за репортёром
- [x] 6.5 IMPLEMENTATION_REPORT.md; статус I

#### 7. Доки и issue

- [x] 7.1 `lx-config.ru.md`/`.md` §13 + §0 + §4 + §10; `protocols-transports.*`
- [x] 7.2 FEATURE 015 (контракт MTU → общий механизм), FEATURE 009 (границы WARP/IPv6-фрагменты)
- [x] 7.3 `lx-changelog.md`
- [ ] 7.4 Ответ в issue #37: причина, обход конфигом, фикс в релизе; предупреждение про опубликованный `private_key` — после коммита, по решению владельца

<a id="task-120-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

#### Что сделано

| Зона | Файлы | Содержимое |
|------|-------|------------|
| Новый пакет | `common/lxmtu/{table,mode,graph,map}.go`, `lxmtu_test.go` | Таблицы §2.1–2.2 (`IPUDP`, `TunnelOverhead` 60/80 и 79/99, `QUICClamp`, `MASQUEOuterInitialPacketSize`); режимы `off`/`fill`/`clamp` + `except` (`Policy.Apply`, никогда не повышает); `Resolver` по типизированным опциям — ёмкость с мемоизацией и защитой от цикла (туннели → эффективный `mtu`, tailscale → `system_interface_mtu` или 1280, группы → min, транзитивный `detour`, tuic native / chain → ∞ + предупреждение), `Align()` правит опции на месте; `AlignMap` — та же логика для map-формы chain |
| lx-файлы | `option/lx.go`, `box_lx.go` | `lx.mtu_align` строка-или-объект, валидация режима, дефолт `clamp`, `LXResolved.MTUAlign`; пре-пасс `alignPathMTU` после `ResolveLX` — Info на изменённое поле, Warn на предупреждение, неизвестный тег в `except` = ошибка старта, `off` — тишина |
| chain | `protocol/chain/{mtu,transform,clone,chain}.go` | Собственные константы и `overheadOf` заменены на `lxmtu`; политика из контекста; QUIC-звенья на позициях ≥ 1 получают `initial_packet_size` + PMTUD off; `mtu_reason` с префиксом режима, `initial_packet_size=…` в `describe()` и `MTUReason` звена |
| masque | `protocol/masque/outbound.go`, `outer_packet_size_lx.go`, `transport/masque/connectip/connectip.go` | `InitialPacketSize = clamp(mtu + 51, 1200, 1452)` (формула в `lxmtu`); ICMP Packet Too Big называет `бюджет − context-id`, не ниже 1280 |
| Тесты | `common/lxmtu/lxmtu_test.go`, `option/lx_test.go`, `box_lx_mtu_test.go`, `protocol/chain/chain_test.go`, `protocol/masque/outer_packet_size_lx_test.go`, `transport/masque/connectip/icmp_mtu_lx_test.go` | §6.1 (формулы, группы, транзитивность, цикл, режимы, `except`, QUIC-минимум, предупреждения), §6.2 (конфиг #37 → 1232/PMTUD off с точной строкой лога; IPv4 → 1252; явный 1300 в clamp/fill; selector/urltest; WG endpoint под masque), `TestChainMTU` + hysteria2-звено над WG, §6.4 |

Апстримных файлов ноль; `go.mod` не менялся. Доки: `lx-config.*` §0/§4/§10/§13, `protocols-transports.*` (строка `mtu` masque), `lx-changelog.md` (секция `v1.14.3-lx.14`, имя рабочее), FEATURE 015 (правило MTU → общий механизм), FEATURE 009 (границы: IPv6-фрагменты WARP, `mtu + 51`).

#### Отклонения от SPEC

- `Policy.Apply` принимает признак `explicit`: туннель без `mtu` несёт дефолт типа (1408/1280) как `Configured`; `fill` понижает не влезающий дефолт (это не явное значение), но не записывает дефолт, который влезает. Строка лога для такого случая: `wg mtu 1408 → 1200 (default) (…)`.
- Legacy outbound `wireguard` в этом дереве — заглушка (`StubOptions`), выравнивается только endpoint-форма.
- Masque-накладные в chain сменились с оценки 90 на 79/99 по семейству; ожидания `TestChainMTU` обновлены.

#### Проверка

- `gofmt -l` чисто; `go build ./...` без тегов — ok; `go vet` затронутых пакетов — ok.
- `go test -ldflags=-checklinkname=0` (go1.26.8): `./common/lxmtu/... ./option/...` — ok; `-tags with_lx_chain,with_quic,with_gvisor,with_wireguard,with_utls ./protocol/chain/...` и корень (`LX|MTU|Align`) — ok; `-tags with_quic,with_gvisor,with_utls ./protocol/masque/... ./transport/masque/...` — ok; `./lx-test/chain/...` — ok.
- `make -f Makefile.lx lx-build` (полный набор тегов) — ok; `sing-box check` конфига #37 — ok.

##### Стенд GL (Амстердам, чистый канал), 2026-10-09

Конфиг по форме #37: masque WARP h3 (`mtu` 1280, IPv4-сервер) + hysteria2 `82.38.64.229:8443` (единственный живой hy2 из наших подписок; hy2 с IPv6 в наших источниках нет) через `detour`.

| Проверка | До (1242, без выравнивания) | После |
|---|---|---|
| Лог старта | — | `lx: mtu_align: hy2-via-warp initial_packet_size → 1252 (detour warp[masque] mtu 1280 − 28 ipv4; pmtud off)` |
| hy2 через WARP, `generate_204` | 204 | 204 |
| hy2 через WARP, 10 МБ down / up | 7.8 МБ/с | 8.7–10.5 МБ/с down, 11.0 МБ/с up |
| Первый пакет 1280 байт сразу после подъёма туннеля (§1.3) | **0/5** (контроль 1178 байт: 4/4) | **5/6** (единственный провал — сбой подъёма туннеля, см. ниже) |
| QUIC Initial по IPv6 через masque 1280 | 1232 OK, 1252/1280 TIMEOUT | без изменений (свойство туннеля; выравнивание даёт QUIC-узлу 1232) |

Сквозной прогон hy2 по IPv6 через masque не сделан — нет IPv6-сервера hy2; полевая проверка остаётся за репортёром #37.

#### Наблюдения

- **Вне SPEC 120.** На GL ~25 % попыток поднять h3-туннель к WARP падают сразу с `dial connect-ip: read response: http3: parsing frame failed: PROTOCOL_VIOLATION (remote)`; повтор через секунды проходит. От `InitialPacketSize` не зависит (A/B по 12 подъёмов: 3 сбоя при 1242 и 3 при 1331). В `vhttp: auto` такой одиночный сбой уводит узел на h2 и запоминает h2 до отказа h2 (`connect()` в `protocol/masque/outbound.go`). Кандидат в отдельную задачу.
- `sing-box check` выравнивание выполняет (ошибка на неизвестный тег в `except` ловится), но Info-строки не печатает.

#### Открыто

- Проверка репортёром #37 на IPv6-сервере hy2.
- Вопрос №8 SPEC 110 закрыт для канала GL (1331 проходит там же, где 1242); мобильная сеть не замерялась.
