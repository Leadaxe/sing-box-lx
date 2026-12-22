# SPEC: 070 — WG_START_CLOSE_RACE_CRASH → поглощена задачей 072

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) |
| Статус | C (complete) — выпущено в `v1.14.0-lx.27-rc.2`; 2026-08-18 задача слита в [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md), дальнейшие правки идут там |

Эта задача слита в [072-WG_DETOUR_LIFECYCLE_FREEZE](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) —
единого владельца семьи полевых отказов жизненного цикла WG-эндпоинта
(решение владельца 2026-08-18, см. [HISTORY](../072-WG_DETOUR_LIFECYCLE_FREEZE/HISTORY.md)).

Механизм действует: `Start(stage)` под `resumeMu` с гейтом `closing`
(`protocol/wireguard/endpoint.go`, маркер `// lx: SPEC 070`). Идемпотентность
`Box.Close` теперь апстримная (`Scope.Close`), нашего CAS в `box.go` нет. Актуальное состояние,
верификация и условия снятия — в SPEC [задачи 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md). Полный исходный текст —
в git-истории этого файла.
