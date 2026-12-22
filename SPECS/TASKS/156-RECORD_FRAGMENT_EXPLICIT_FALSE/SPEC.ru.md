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
([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) на пути со сниффером. Узел, чей ClientHello должен идти целиком, говорит это ключом
`"record_fragment": false`.

На линии 1.15 апстрим свёл разрез в один ключ, `fragment: "segment" | "disorder" | "record"`, а прежний
`record_fragment` читает как обычный `bool`: `true` становится `"record"`, а `false` равен отсутствию
ключа. Просьба узла теряется.

Она важна, когда разрезанный на несколько TLS-записей ClientHello дропает DPI. Как это нашли —
в [HISTORY.md](HISTORY.md).

## 2. Решение

- `OutboundTLSOptions.UnmarshalJSONContext` (`option/tls.go`) читает `record_fragment` в `*bool` и
  ставит признак `RecordFragmentSetLx`, когда ключ есть, в том числе со значением `false`. `true` идёт
  дальше в апстримный `mergeRecordFragment`: `"record"` с предупреждением об устаревании, а вместе с
  `fragment` — ошибка загрузки.
- `FragmentChosenLx()` (`option/tls_lx.go`) — узел сделал выбор: любой метод `fragment` или наличие
  `record_fragment`. Go-движки (`common/tls/std_client.go`, `utls_client.go`; REALITY идёт через второй)
  хранят его в `fragmentChosen`. Без `override` `lx.sniff_guard` такой узел не трогает, и его рукопожатие в
  метку пути не считается; при `override: true` блок решает и за него.
- `RecordFragmentChosenLx()` — выбор касается записей: `fragment: "record"` или наличие
  `record_fragment`. `box_lx.go` передаёт его в `lx.detour`: когда фильтр снимает разрез узла `segment` или
  `disorder`, выбор о записях остаётся.
- `MarshalJSON` (`option/tls_lx.go`) пишет явный `false` обратно: до сборки клиента опции проходят
  запись и чтение, а экспорт running-config и lxd ключ не теряют.
- Своего разреза под `detour` у ядра нет: без блока `lx.sniff_guard` узел режется только по собственным
  ключам.

Отвергнуто: отдельное lx-поле (`detour_fragment`) — дешевле на мержах, но пользователь ожидает выразить
это тем же ключом.

## 3. Тронутые файлы (зона мержа)

| Файл | Что |
|---|---|
| `option/tls.go` | поле `RecordFragmentSetLx`; в `UnmarshalJSONContext` `*bool` вместо апстримного `bool` и две строки рядом, всё с пометкой `// lx: SPEC 156` |
| `common/tls/std_client.go`, `utls_client.go` | `fragmentChosen` (зона [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) |
| lx-файлы | `option/tls_lx.go`, `box_lx.go`, тесты |

На мерже: когда апстрим уберёт устаревший `record_fragment` (объявлено на 1.17), ключ и признак остаются
нашими либо уступают место значению `fragment` со смыслом «целиком».

## 4. Проверка

- `common/tls/record_fragment_lx_test.go`, `TestRecordFragmentJSON`: отсутствие ключа, `false` и `true`
  декодируются различимо и переживают round-trip.
- `common/tls/sniff_guard_lx_test.go`: `TestLxSniffGuardExplicitFalseWins` — блок не трогает узел с
  явным `false`, `TestLxSniffGuardOverride` — `override: true` решает и за него,
  `TestLxSniffGuardNoDetourDefault` — отсутствие ключа не выбор и не разрез.
- Поле: проверки нет; в LxBox#215 ждём ответа репортёра.

## 5. Условие снятия

Вместе с `lx.sniff_guard` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)), либо если у апстрима появится значение «ClientHello целиком».

## 6. Не в scope

- UI LxBox (переключатель «без фрагментации») — на стороне приложения.
- Ретрай «целый ↔ разрезанный» — это `lx.sniff_guard`, [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md).
