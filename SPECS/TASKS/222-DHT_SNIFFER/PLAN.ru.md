# PLAN: 222 — DHT_SNIFFER

> 🌐 English version: **[PLAN.md](PLAN.md)**.

## Decision

Апстримный `common/sniff/bittorrent.go` не править (P2 FEATURE 016). Добавить отдельный
`common/sniff/dht_lx.go` со строгой проверкой конверта KRPC, который ставит апстримное имя
`bittorrent`, и запускать его рядом с апстримными `UTP` и `UDPTracker`: в дефолтном UDP-списке до
`sniff.UTP` и под явным именем сниффера `bittorrent`. Имя протокола не добавляется; причины — в
[SPEC](SPEC.ru.md#why).

## Parser

Парсер работает по датаграмме на месте и ничего не аллоцирует:

1. Требовать `len >= 2` и `packet[0] == 'd'`.
2. Пройти верхний bencode-словарь: разобрать ключ bytes с ограниченной длиной, проверить и
   пропустить значение (`dhtSkipValue`: int, bytes, list, dict; лимит глубины 16), запомнить
   границы для `t`, `y`, `a`, `q`, `r`, `e` и отвергнуть дубли ключей верхнего уровня.
3. Требовать, чтобы словарь заканчивался ровно на `len(packet)` (без хвостовых байтов).
4. Требовать непустые bytes `t`, и `y` длиной один байт: `q`, `r` или `e`.
5. Для `y=q`: требовать непустые bytes `q` и словарь `a` ровно с одним 20-байтным `id`.
6. Для `y=r`: требовать словарь `r` ровно с одним 20-байтным `id`.
7. Для `y=e`: требовать список ошибки `e` ровно из двух элементов: целого кода и строки-сообщения.

Любая ошибка возвращает `os.ErrInvalid`. Имя метода `q` не ограничено белым списком; 20-байтный
`id` в `a`/`r` отделяет KRPC от другого bencode по UDP вроде ответов трекера, порядок ключей
произвольный.

## Order and collisions

`defaultPacketSniffers`: `DomainNameQuery`, `QUICClientHello`, `STUNMessage`, `WireGuard`,
`TailscaleDisco`, `WireGuardLx`, `OpenVPN`, `IKE`, `SIP`, **`DHT`**, `UTP`, `UDPTracker`,
`DTLSRecord`, `NTP`.

DHT начинается с `'d'` (0x64):

- uTP читает младший ниббл как версию и требует 1 (`0x64 & 0x0F == 4`), поэтому uTP его отвергает;
- UDPTracker требует 8-байтную магию BEP 15, а не bencode-словарь;
- DNS в дефолтном порядке раньше (ID DNS может начинаться с 0x64), QUIC тоже раньше;
- bencode-ответ трекера тоже начинается с `'d'`, но в нём нет `t`/`y`, и DHT его отвергает.

DHT, uTP и UDPTracker ставят одно имя, поэтому их порядок между собой маршрут не меняет.

## Upstream touch points

| Файл | Что | Почему иначе нельзя |
|------|-----|---------------------|
| `route/route.go` | `sniff.DHT` в `defaultPacketSniffers` до `UTP`, внутри `lx:begin sniff-lx` | диспетчер порядка |
| `route/rule/rule_action.go` | `sniff.DHT` в `case C.ProtocolBitTorrent`, одна строка с маркером `// lx:` | диспетчер по имени сниффера |

## Risks

- Валидный bencode-словарь не-DHT по UDP с `t`, `y` и 20-байтным `id` в `a`/`r` получил бы имя
  `bittorrent`; у другого bencode по UDP (ответ трекера) конверта KRPC нет. Проверка намеренно
  строгая к пакету целиком и длине id.
- Конфиг, который отклоняет `bittorrent`, начинает отклонять и DHT. Это задуманный смысл имени, он
  записан в changelog.
- Мерж апстрима может переставить `defaultPacketSniffers` или переписать
  `case C.ProtocolBitTorrent`; оба места держат маркированный блок, помеченная строка и
  `TestSniffActionBitTorrentRunsDHT`.
