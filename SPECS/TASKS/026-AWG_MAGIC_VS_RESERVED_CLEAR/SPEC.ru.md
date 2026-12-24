# SPEC: 026 — AWG_MAGIC_VS_RESERVED_CLEAR

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) |
| Статус | C (complete) |

AWG-endpoint с малым padding (`s1`/`s2`/`s4` = 0..3) и ranged `h1..h4` не
поднимался: ядро молча отбрасывало все его пакеты, включая handshake. Причина:
все bind'ы безусловно обнуляли reserved-байты Cloudflare WARP (байты 1–3
датаграммы) на каждом принятом пакете, а AmneziaWG 2.0 при малом padding пишет
в те же байты свой magic-заголовок. Фикс: обнулять reserved, только когда он
сконфигурирован (WARP). На линии 1.15 это и штамп на отправке делает наш слой AmneziaWG (§3).

Баг в фиче [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) /
[005 AWG2_RANGED_MAGIC_HEADERS](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md). Найден по коду
при разборе [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) (у него
другой корень — path-MTU; этот баг у автора issue не проявлялся, см. §1).
Дефект — в дельте форка (reserved-clear — lx-механизм для WARP), поэтому он в
скоупе (CONSTITUTION §3.1).

---

## 1. Проблема / контекст

Код в этом разделе — bind'ы, `DeterminePacketTypeAndPadding` — это форк `wireguard-go`, в котором баг нашли.

**Где живёт magic на приёме.** `submodules/wireguard-go/device/receive.go`
`DeterminePacketTypeAndPadding` читает тип как
`binary.LittleEndian.Uint32(packet[padding:])`, где `padding` = `s1`/`s2`
(handshake init/response) или `s4` (transport). Magic лежит в байтах `[padding .. padding+3]` от начала датаграммы. `UintRange.Contains`
проверяет `start <= val <= end` для сконфигурированного диапазона `h1..h4`.

**Reserved-clear.** Для Cloudflare WARP bind обнуляет «reserved» байты 1–3
входящей датаграммы (WARP их эхо-ит, а ядру нужны нули). Это делалось
безусловно на каждом принятом пакете, во всех receive-путях всех bind'ов.

**Столкновение.** Когда `padding` мал (0–3), диапазон magic `[padding..padding+3]`
пересекает байты 1–3:

| `s`-padding | magic в байтах | пересекает [1..3]? |
|---|---|---|
| 0 | [0..3] | да |
| 1 | [1..4] | да |
| 2 | [2..5] | да |
| 3 | [3..6] | да |
| ≥4 | [≥4..] | нет |

При пересечении обнуление старших байтов оставляет `val ≤ 255`, что выпадает из
любого `h1..h4` из экспортов (сотни млн) → `MessageUnknownType` → пакет
отбрасывается. Рушит и handshake, и transport → нода не поднимается.

**Когда баг проявляется:**

- Обычный WireGuard: тип = 1/2/3/4, байты 1–3 уже нули → обнуление безвредно.
- AWG с `padding ≥ 4` (типичные экспорты задают `s1`/`s2` вместе с `h1..h4`):
  magic смещён за байты 1–3 → обнуление безвредно. Issue #8 (`s1=15`,
  `s4=12`) этого бага не касается: magic там в байтах 12–18.
- Баг проявляется только при `s1`/`s2`/`s4` = 0..3 с заданными ranged `h1..h4`.

**Два пути bind** (выбор делал `bindDevice` в `protocol/wireguard/endpoint.go`):
- Без detour: dialer = `DefaultDialer` (реализует `WireGuardListener`) → форк
  `StdNetBind` (linux `receiveIP`, darwin msgx, windows `WinRingBind`).
- С detour: dialer иной → ядровый `ClientBind` (`transport/wireguard/client_bind.go`).

Обнуление было безусловным в обоих → баг затрагивал и detour, и не-detour.

## 2. Цель

AWG-endpoint с ranged `h1..h4` и малым padding поднимается и держит трафик.
Reserved-байты трогаются только в WARP-режиме (reserved сконфигурирован).
Поведение WARP не меняется; обычный WG не затронут.

## 3. Требования

### 3.1 Гейт по наличию reserved
- Байты 1–3 на приёме обнуляются только у датаграммы, пришедшей от пира с ненулевым `reserved`:
  `linkDevice.Receive` до декодирования спрашивает `reservedPeer`
  ([`link_lx.go`](../../../transport/wireguard/link_lx.go)). Отправитель узнаётся по адресу: тому, с которого пир ответил
  последним, а у пира с доменом, который ещё не отвечал, — любому адресу этого имени с портом пира.
  Адрес IPv4 внутри IPv6 (`::ffff:…`) — тот же адрес.
- Когда `reserved` есть у всех пиров endpoint'а (обычный WARP, один пир), адрес не сверяется: WARP может ответить и с
  другого (`TestReservedInAnswersFromAnotherAddress`, `TestReservedPeer`).
- AmneziaWG-endpoint без `reserved` не трогается вовсе, поэтому magic-заголовок доходит таким, каким ушёл.
- Обычный WireGuard отдан модулю: он сам обнуляет байты и сам их ставит (`udp/transport.go`, `udp/endpoint.go` в
  `sing-wireguard`), и тоже только при заданном у пира `reserved`.

### 3.2 Все receive-clear
- У AmneziaWG-endpoint'а место одно, `linkDevice.Receive`: через него проходит каждая датаграмма, и из своего сокета, и из
  открытого через `detour`. Модулю о `reserved` такого endpoint'а не говорят (`Link.Endpoint` передаёт нули), поэтому сам
  он ничего не обнуляет и не ставит.

### 3.3 Изоляция
- Правило — в нашем файле `link_lx.go` и в `awgLayer.stampsReserved`.
- В форке `sing-wireguard` наше одно условие: cookie-ответ штампуется, только если есть чем (`source.Reply` в
  `udp/endpoint.go`), иначе он затёр бы байты, которые там поставил слой.

### 3.4 Штамп reserved только на сообщениях WireGuard

- Reserved встаёт в байты 1–3 датаграммы. Для сообщения WireGuard это три нулевых байта после типа; для всего остального — произвольные данные.
- Пачка AmneziaWG перед инициацией — декои по рукопожатию ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md)), статические `i1..i5` и мусор `Jc` — сообщениями WireGuard не являются и уходят дословно. Декой, изображающий другой протокол, иначе теряет смысл: у `i1 = <b 0xc0000000010811…>` байты 1–3 — версия QUIC.
- Механизм: пачка уходит через `linkPeer.sendBurst`, который штампа не ставит; сообщения модуля — через `linkPeer.send`, он штампует закодированную датаграмму.
- Штампуются инициация, ответ, данные и keepalive, а cookie-ответ — тому пиру, у которого задан `reserved` (`linkSource.Reply`).
- Сообщение штампуется, только если у его вида нет паддинга (своё из `S1`–`S4` равно 0) и слово типа стандартное (`stampsReserved`): за паддингом и в слове из `H1..H4` места под три байта нет, штамп испортил бы паддинг или заголовок.
- Пир с `reserved` в endpoint'е с паддингом или `H1..H4`: в таких сообщениях для этих байтов нет места. На отправке они не ставятся, на приёме не обнуляются (`awgLayer.decode`), и узел работает как без ключа; паддинг и слово типа остаются целыми, вместе с nonce защиты заголовка ([SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md)). Тест `TestReservedWithoutPlace`.

## 4. Критерии приёмки

- Диапазонные `h1..h4` без паддинга проходят в обе стороны против форка `wireguard-go`: через свой сокет
  (`TestAWGAgainstReference`, профиль «ranged headers without padding») и через detour
  (`TestLinkOverDetour`).
- §3.4: `TestReservedOnMessagesOnly` — узел с reserved, `i1` в виде длинного заголовка QUIC и `Jc`, сервер — обычный UDP-сокет. `i1` доходит байт в байт, мусор той длины, какой сделан, инициация начинается с типа 1 и reserved; через свой сокет и через detour.
- Ответы WARP несут эти байты и принимаются, от сервера, заданного и адресом, и доменом
  (`TestReservedInAnswers`); cookie-ответ несёт их только этому пиру (`TestReservedInCookieReply`).
- WARP: при заданном reserved обнуление/штамп работают как раньше. Живой сервер WARP на линии 1.15 с 2026-12-24 не прогонялся.
- На линии 1.14, на `StdNetBind` и `ClientBind`: пара Device с `padding=0`, доставка GREEN с фиксом, timeout RED без; без правки §3.4 на проводе `c0a1b2c3…` вместо `c0000000…`. Тесты названы в [HISTORY.md](HISTORY.md).
- Все GOOS (linux/darwin/windows) собираются; `gofmt` чисто.

## 5. Вне скоупа

- Смешанный WARP+AWG в одном endpoint'е ничего сверх этого не требует: гейт смотрит на отправителя, поэтому AWG-пир без
  reserved рядом с WARP-пиром сохраняет и свой magic, и nonce защиты заголовка (`TestReservedOfAnotherPeer`).

## 6. Ссылки

- `transport/wireguard/link_lx.go` — `Link.Endpoint`, `linkPeer.send`, `linkPeer.sendBurst`, `linkSource.Reply`, `linkDevice.Receive`,
  `reservedPeer`; `awg_layer.go` `stampsReserved`
- `submodules/sing-wireguard/udp/{transport,endpoint}.go` — обнуление и штамп для обычного WireGuard
- Первая реализация: `submodules/wireguard-go/device/receive.go` `DeterminePacketTypeAndPadding`
  (magic = `Uint32(packet[padding:])`), `conn/{bind_std,bind_windows}.go`
- [issue #8](https://github.com/Leadaxe/sing-box-lx/issues/8) — где найден (корень
  того тикета иной: path-MTU)
- Смежное: [025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) (тот же графт, крэш-класс)
