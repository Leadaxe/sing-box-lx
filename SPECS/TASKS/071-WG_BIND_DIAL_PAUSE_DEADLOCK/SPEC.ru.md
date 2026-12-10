# SPEC: 071 — WG_BIND_DIAL_PAUSE_DEADLOCK → поглощена задачей 072

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

Эта задача слита в [072-WG_DETOUR_LIFECYCLE_FREEZE](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) —
единого владельца семьи полевых отказов жизненного цикла WG-эндпоинта
(решение владельца 2026-08-18, см. [HISTORY](../072-WG_DETOUR_LIFECYCLE_FREEZE/HISTORY.md)).

Оба механизма живы и не менялись: ограниченный dial в `ClientBind.connect()`
(`transport/wireguard/client_bind.go`) и отвязанный latest-wins диспатч
pause-событий (`transport/wireguard/endpoint.go`), маркеры `// lx: SPEC 071`
сохранены. Полевой дамп 2026-08-17 показал две дыры, из-за которых ограничение
dial не спасало (снятие сторожа SPEC 050 по провалу raise без разбития пайпа;
15-секундный дедлайн, рвущий живой стрим через ctx запроса) — они закрыты
механизмами 3–4 задачи 072. Актуальное состояние, верификация и условия
снятия — в SPEC.md задачи 072. Полный исходный текст — в git-истории этого
файла.
