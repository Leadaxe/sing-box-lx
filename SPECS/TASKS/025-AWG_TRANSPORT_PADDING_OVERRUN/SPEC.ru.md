# SPEC: 025 — AWG_TRANSPORT_PADDING_OVERRUN

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) |
| Статус | C (complete) |

AmneziaWG-профиль с `s4 > 0` ронял процесс `SIGABRT` на первом же пакете данных:
transport padding (`s4`) писал за границу исходящего буфера. Дефект — в AWG-дельте
форка (merged-форк `wireguard-go` + обфускация AmneziaWG 2.0). Разбор вскрыл ещё
четыре дефекта этой дельты: в трёх значение из конфига или подписки роняет
send- или receive-горутину, в одном удваивается статистика приёма. Исправлены все пять.

Баг в фиче [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) (magic-header
— [005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md), junk — [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md)).
Основной overrun найден на устройстве (CPH2411, AmneziaWG-профиль с `s4=60`):
приложение исчезало через 20–90 с после подключения. Дефекты — в дельте форка и
AWG-проводке, поэтому они в скоупе (CONSTITUTION §3.1). Все они были в том форке,
`submodules/wireguard-go`; линия 1.14 выходит с ним, уже исправленным. На линии 1.15 обфускация — наш слой вокруг
`sing-wireguard`, и чем там исключён каждый дефект, сказано в §3.

## Оглавление

- [1. Проблема / контекст](#1-проблема--контекст)
- [2. Цель](#2-цель)
- [3. Требования](#3-требования)
- [4. Критерии приёмки](#4-критерии-приёмки)
- [5. Вне скоупа](#5-вне-скоупа)
- [6. Ссылки](#6-ссылки)

---

## 1. Проблема / контекст

Пять дефектов, все под тегом `with_awg`, все в `submodules/wireguard-go/device`. Код в этом разделе —
графт на момент находки; как устроено на линии 1.15 — в §3.

### 1.1 Transport padding overrun (основной, `SIGABRT`)

`RoutineSequentialSender` (`send.go`) при `paddings.transport (s4) > 0`
сдвигает содержимое пакета вправо на `s4` байт внутри `elem.buffer`, чтобы
освободить место под случайный префикс:

```go
for i := len(elem.packet) - 1; i >= 0; i-- {
    elem.buffer[i+padding] = elem.buffer[i]   // ← index out of range
}
```

Но injection-пути `InputPacket` / `InputPackets` (`send.go`) выделяют
`elem.buffer` впритык — `allocLength` включает заголовки, данные,
`PaddingMultiple` (выравнивание WG до 16) и overhead шифрования, но не `s4`.
После шифрования `elem.packet` начинается с `elem.buffer[0]`, так что сдвиг на
`s4` выходит за конец буфера. На устройстве: payload 28 → буфер 76, sealed 64,
`s4=60` → запись в `elem.buffer[63+60] = [123]` при длине 76 →
`panic: runtime error: index out of range [123] with length 76` → `SIGABRT`
всего процесса. Детерминированно, на первом пакете данных. Базовый путь
(`NewOutboundElement`, `send.go:69`) берёт `MaxMessageSize` — там места хватает;
уязвимы только injection-пути.

### 1.2 Двойной учёт rx (коррупция статистики)

`RoutineSequentialReceiver` (`receive.go`) содержал блок
`peer.rxBytes.Add(...)` + timers (`keepKeyFreshReceiving`,
`timersAnyAuthenticatedPacket*`, `timersDataReceived`) дважды подряд —
re-graft AmneziaWG вставил его повторно (апстрим `1adc4c7^` имеет его один раз).
Следствие: каждый принятый батч удваивал `peer.rxBytes` (download в статистике
завышался вдвое) и лишний раз дёргал `keepKeyFreshReceiving`.

### 1.3 `jmax < jmin` → паника handshake

`SendHandshakeInitiation` (`send.go`) генерит размер junk через
`rand.Int(..., big.NewInt(int64(jmax-jmin+1)))`. При `jmax < jmin` аргумент ≤ 0
→ `rand.Int` паникует. UAPI (`uapi.go`) валидирует `jc`/`jmin`/`jmax` только по
отдельности (`> 0`), связь — нет; сырой UAPI-путь мимо `awgIpcLines` (см.
[008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md)) остаётся открыт.

### 1.4 Длины obf-шаблонов `i1`–`i5` без границ

Билдеры `newRandObf` / `newRandCharObf` / `newRandDigitsObf` /
`newDataSizeObf` (`obf_*.go`) парсили длину через `strconv.Atoi` без проверки.
Отрицательная длина → `dst[written:written+obfLen]` с `obfLen < 0` → slice
bounds паника; огромная → `make([]byte, ObfuscatedLen(0))` в
`SendHandshakeInitiation` = многогигабайтный аллок → OOM. Битая подписка ронял
туннель на первом handshake.

### 1.5 magic-header на полный диапазон → нулевой bound

`magicHeader.Generate` (`magic-header.go`) считал `high := int64(h.end - h.start
+ 1)` — арифметика в `uint32` до расширения. Для диапазона
`0-4294967295` (`newMagicHeader` его принимает, `end >= start`) `uint32`
переполняется в 0 → `rand.Int(0)` паникует. Дефект маскирует `mergeWithDevice`:
он отвергает пересекающиеся headers. Защита от паники здесь случайная.

## 2. Цель

AmneziaWG-профиль с обфускацией не роняет процесс:

- `s4 > 0` держит трафик (overrun устранён, буфер с запасом);
- rx-статистика точна (дубликат убран);
- значения из конфига/подписки (`jmin`/`jmax`, `i1`–`i5`, magic-range),
  способные уронить горутину, до неё не доходят: это ошибка при построении endpoint'а.

## 3. Требования

### 3.1 Transport padding (`awg_layer.go`, `encode`)
- Место под `s4` есть перед пакетом с самого начала: `awgLayer.apply` добавляет его в `FrontHeadroom` модуля, и
  паддинг пишется туда после шифрования через `ExtendHeader`. Ничего не сдвигается.
- Буфер, в котором нет этого места спереди или места под хвост сзади, заменяется большим, и сообщение копируется;
  записи за конец нет.
- Добивка содержимого AWG 3.x обрезается по месту, оставшемуся за пакетом (`padContent`).

### 3.2 rx-дубликат (`link_lx.go`)
- Трафик пира считается в одном месте, в `linkPeer.Authenticated`: модуль зовёт её один раз на пачку принятых
  пакетов, и источник, который он называет, несёт байты этой пачки.

### 3.3 Guard'ы значений
- `jmax < jmin` — ошибка `validateSizes` ([008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md)). `burst` на это
  рассчитывает: мимо `newAWGLayer` в слой не попасть.
- `awg_template.go` `parseTemplateTag`: длина в `i1`–`i5` вне 0–65535 — ошибка с именем поля.
- `Range.Pick` форка `sing-wireguard` считает размах в `uint64`, поэтому полный диапазон `0-4294967295` не даёт
  нулевой границы.

### 3.4 Изоляция
- Всё это — в нашем пакете `transport/wireguard`; `Range` — в `lx.go` форка `sing-wireguard`.
- В форке `wireguard-go` те же дефекты исправлены на месте, в `device/`: `outboundLayout` и `RoutineEncryption`
  (`s4`), один блок rx в `receive.go`, `JunkPackets` (меняет границы местами), `parseObfLen`, `UintRange.PickOne`. С
  этим кодом выходит линия 1.14; на 1.15 он нужен только тестам слоя.

## 4. Критерии приёмки

- Пакеты разных размеров от 40 до 1280 байт с `s4` в 3–20 байт проходят в обе стороны против форка:
  `TestAWGAgainstReference` (`transport/wireguard/awg_reference_test.go`).
- `TestPacketTemplateErrors`: отрицательная длина, 70000 и мусор в `i4` дают ошибку с именем `i4`;
  `TestAWGLayerJminGreaterThanJmax`: ошибка и никакой паники; `TestRangePick` в форке `sing-wireguard`: полный
  диапазон не даёт константу.
- Счётчик rx после рукопожатия — ровно 92 байта ответа (`TestPeerStatusSession`).
- На форке: `transport_padding_test.go` красный на `1adc4c7` (та же паника `[123] length
  76`), зелёный с фиксом; покрыты оба injection-пути и tun-путь; guard'ы покрывает `obf_guards_test.go`.
- Device-verified на линии 1.14, на форке `wireguard-go`: AmneziaWG-профиль, падавший под нагрузкой, держит трафик;
  download в статистике не удваивается.

## 5. Вне скоупа

- Сами пределы `jc`/`jmin`/`jmax`, `s1`–`s4` и keepalive —
  [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md).
- Смена параметров у работающего endpoint'а: слой неизменяемый (`awgLayer`), новый конфиг строит новый endpoint.
  В форке `paddings.*`/`headers.*` читались без блокировки, под которой писались, и безопасно это было только потому,
  что единственный `IpcSet` шёл до `Up`.

## 6. Ссылки

- `transport/wireguard/awg_layer.go` — `apply`, `padContent`, `encode`, `burst`; `awg_template.go` `parseTemplateTag`;
  `link_lx.go` `linkPeer.Authenticated`
- `submodules/sing-wireguard/lx.go` — `Range.Pick`
- Первая реализация: `submodules/wireguard-go/device/` — `send.go`, `receive.go`, `noise-protocol.go`
  `JunkPackets`, `obf.go` `parseObfLen`, `noise-types.go` `UintRange.PickOne`; тесты `transport_padding_test.go`,
  `obf_guards_test.go`
- [003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) / [005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md) /
  [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) — фичи, к которым относятся дефекты
- Релиз: `v1.14.0-lx.8-rc.1` (`docs-lx/lx-changelog.md`)
