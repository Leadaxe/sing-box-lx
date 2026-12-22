# SPEC: 005 — AWG2_RANGED_MAGIC_HEADERS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | C (complete) |

Поддержать диапазонные magic headers AmneziaWG 2.0 (`H1`–`H4` вида `N-M`) в конфиге sing-box-lx. Только прослойка option → IpcSet; протокольный слой (vendored `Leadaxe/wireguard-go`) уже умеет диапазоны.

---

## 1. Проблема / контекст

- До этой задачи ядро не принимало awg2-экспорты с диапазонными magic headers. Живые конфиги, которые импортирует LxBox, содержат H-поля в формате AWG 2.0 — диапазон вместо числа:
  ```ini
  H1 = 43613244-384550127
  H2 = 826869626-2105069164
  ```
- Vendored merged-форк `submodules/wireguard-go` уже умеет диапазоны: `UintRange.FromString` в `device/noise-types.go` принимает `"N"` и `"N-M"` (uint32, start ≤ end); `device/uapi.go` case `"h1".."h4"` парсит value через неё.
- Прослойка ядра диапазон не пропускала:
  - `option/wireguard_awg.go`: `H1..H4 uint32` — диапазон было не выразить, JSON-строка `"h1": "N-M"` не анмаршалилась;
  - `transport/wireguard/device_awg.go`: `writeUint("h1", o.H1)` — в IpcSet уходило только одиночное число.

## 2. Цель

Конфиг wireguard-endpoint с `"h1": "43613244-384550127"` (и одиночными `"h1": 1234567890` как раньше) парсится, проходит `sing-box check`, и диапазонная spec-строка доезжает до uapi девайса без IpcError.

## 3. Требования

### 3.1 Опции (`option/wireguard_awg.go`)
- `H1..H4` → тип «число-или-диапазон» (`MagicHeader` на базе string):
  - `UnmarshalJSON`: принимает JSON number (обратная совместимость — существующие конфиги с `"h1": 1234567890` читаются без изменений) и JSON string `"N"` / `"N-M"`;
  - валидация: обе части — uint32, start ≤ end; мусор → явная ошибка с именем поля;
  - `MarshalJSON`: одиночное значение → number (type-fidelity как раньше), диапазон → string;
  - тип comparable — `IsSet()` (`o != AmneziaWGOptions{}`) продолжает работать.

### 3.2 Девайс (`transport/wireguard/device_awg.go`)
- `h1..h4` эмитятся как spec-строка (`writeStr`-путь), unset → не эмитить.
- Гарантия «plain WG даёт byte-identical конфиг» сохраняется.

### 3.3 Документация (`docs-lx/lx-config.md`)
- `h1`–`h4`: `int | "min-max"` + пример с диапазоном; обновить таблицу и маппинг awg.conf.

## 4. Критерии приёмки

- Тесты: unmarshal number / string-число / диапазон / ошибки (start > end, > uint32, мусор); ipc-строки с диапазоном (`\nh1=43613244-384550127`); существующие AWG-фикстуры не ломаются.
- `sing-box check` принимает конфиг с ranged H1–H4.
- Лайв-тест против awg2-сервера с ranged-конфигом (инфраструктура lx-test из [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)), либо хотя бы handshake-проверка, что uapi принимает выставленные строки без IpcError.
- Сборка без `with_awg`: поведение upstream, AWG-поля → явная ошибка (как раньше).
- `go vet`, тесты затронутых пакетов — зелёные.

## 5. Вне скоупа

- Vendored `submodules/wireguard-go` — диапазоны уже поддержаны. Один overflow-баг
  в генераторе значения, сейчас `UintRange.PickOne` (полный диапазон `0-4294967295` → `uint32`-wrap →
  `rand.Int(0)` паника) исправлен в [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md);
  остальное в форке не трогаем.
- Перепин `app/android/libbox.version` в лаунчере — задача на стороне LxBox.
- Диапазоны для S1–S4/Jc — в формате AWG 2.0 их нет (только H1–H4).

## 6. Релиз

Тег `v1.13.13-lx.6`, AAR через `lx-release.yml`.
