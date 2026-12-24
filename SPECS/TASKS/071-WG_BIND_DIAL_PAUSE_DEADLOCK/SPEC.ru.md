# SPEC: 071 — WG_BIND_DIAL_PAUSE_DEADLOCK → поглощена задачей 072

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) |
| Статус | C (complete) — выпущено в `v1.14.0-lx.27-rc.2`; 2026-08-18 задача слита в [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md), дальнейшие правки идут там |

> **Линия 1.15 с 2026-12-24** (WireGuard — `sing-wireguard`, Tailscale — `sing-tailscale`: [SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)). Открытие сокета через detour ограничено `C.TCPTimeout` в [`link_detour_lx.go`](../../../transport/wireguard/link_detour_lx.go).

Эта задача слита в [072-WG_DETOUR_LIFECYCLE_FREEZE](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) —
единого владельца семьи полевых отказов жизненного цикла WG-эндпоинта
(решение владельца 2026-08-18, см. [HISTORY](../072-WG_DETOUR_LIFECYCLE_FREEZE/HISTORY.md)).

Ограниченный dial в `ClientBind.connect()`
(`transport/wireguard/client_bind.go`, маркер `// lx: SPEC 071`) действует. Отвязанный диспатч
pause-событий снят: апстрим `cc022098f` сам запускает обработчик в горутине. Полевой дамп 2026-08-17 показал две дыры, из-за которых ограничение
dial не спасало (снятие сторожа [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) по провалу raise без разбития пайпа;
15-секундный дедлайн, рвущий живой стрим через ctx запроса) — они закрыты
механизмами 3–4 [задачи 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md). Актуальное состояние, верификация и условия
снятия — в SPEC [задачи 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md). Полный исходный текст — в git-истории этого
файла.
