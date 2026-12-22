# SPEC: 156 — RECORD_FRAGMENT_EXPLICIT_FALSE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [019-SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — конфиг не отличал явный `false` от отсутствия ключа, и узел не мог отказаться от разреза, который делает за него ядро ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) |
| Статус | D (done) — выпущено в `v1.14.4-lx.34`; код и юниты 2026-11-12; полевая проверка ждёт ответа в LxBox#215; закрыта владельцем 2026-11-14 |
| Источник | [LxBox#215](https://github.com/Leadaxe/LxBox/issues/215): MASQUE `h2` через `detour` → группа с одним `direct` висит `context deadline exceeded`; без detour и на `h3` работает. Решение владельца 2026-11-12: `*bool` на самом `record_fragment` («более нативно пользователям»), а не отдельное lx-поле |
| Build-tag | — (общий TLS-слой) |

## 1. Проблема

Ядро умеет резать ClientHello узла, который об этом не просил: так делает `lx.sniff_guard`
([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) на пути со сниффером. Узел, чей
ClientHello должен идти целиком, говорит это ключом `"record_fragment": false`, а при обычном `bool`
это то же самое, что отсутствие ключа.

Это нужно, когда разрезанный на несколько TLS-записей ClientHello дропает DPI. Как это нашли —
в [HISTORY.md](HISTORY.md).

## 2. Решение

- `OutboundTLSOptions.RecordFragment` — `*bool` (`option/tls.go`, `// lx: SPEC 156`).
  Ключ отсутствует → `nil` → узел выбора не делал. Явный `false` или `true` → выбор узла.
- Go-движки (`common/tls/std_client.go`, `utls_client.go`; REALITY идёт через второй) хранят выбор
  в `fragmentChosen`: `fragment: true` или `RecordFragment != nil`. Без `override`
  `lx.sniff_guard` такой узел не трогает, и его рукопожатие в метку пути не считается; при
  `override: true` блок решает и за него. Своего разреза под `detour` у ядра нет: без блока
  `lx.sniff_guard` узел режется только по собственным ключам.
- Читателям нужно только итоговое вкл/выкл — они идут через
  `OutboundTLSOptions.RecordFragmentEnabled()` (`option/tls_lx.go`).
- JSON туда-обратно сохраняет явный `false` (`omitempty` на указателе не выкидывает
  `false`) — экспорт running-config и lxd опцию не теряют.

Отвергнуто: отдельное lx-поле (`detour_fragment`) — дешевле на мержах (одна строка в
апстрим-файле), но пользователь ожидает выразить это тем же ключом.

## 3. Тронутые файлы (зона мержа)

| Файл | Что |
|---|---|
| `option/tls.go` | тип поля `bool` → `*bool`, хвостовой `// lx: SPEC 156` (без сдвига выравнивания) |
| `common/tls/std_client.go`, `utls_client.go`, `system_client.go` | чтение через `RecordFragmentEnabled()`; в первых двух ещё `fragmentChosen` (зона [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) |
| `protocol/naive/outbound.go` | то же |
| `common/tls/windows_client_test.go` | `RecordFragment: lxBoolPtr(true)` |
| lx-файлы | `option/tls_lx.go`, `protocol/masque/legacy_options_lx.go`, тесты |

На мерже: апстрим, добавивший нового читателя `options.RecordFragment` как `bool`, сломает
сборку: `*bool` в булевом контексте не компилируется.

## 4. Проверка

- `common/tls/record_fragment_lx_test.go`, `TestRecordFragmentJSON`: `{}` / `false` / `true`
  декодируются различимо и переживают round-trip.
- `common/tls/sniff_guard_lx_test.go`: `TestLxSniffGuardExplicitFalseWins` — блок не трогает узел с
  явным `false`, `TestLxSniffGuardOverride` — `override: true` решает и за него,
  `TestLxSniffGuardNoDetourDefault` — отсутствие ключа не выбор и не разрез.
- `go test` `./common/tls ./protocol/masque ./option` под `LX_TAGS` ✅; `go build ./...` под
  `LX_TAGS` ✅; `GOOS=windows go vet ./common/tls` ✅.
- Поле: проверки нет; в LxBox#215 ждём ответа репортёра.

## 5. Условие снятия

Вместе с `lx.sniff_guard` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)), либо если апстрим сам сделает поле трёхзначным.

## 6. Не в scope

- UI LxBox (переключатель «без фрагментации») — на стороне приложения.
- Ретрай «целый ↔ разрезанный» — это `lx.sniff_guard`, [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md).
