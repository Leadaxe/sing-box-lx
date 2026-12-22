# HISTORY: 016 — CONNECTIONS_MAP_MUTEX

Как пришли к текущему решению. Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-22 — блокировка вернулась в накопитель линии 1.15

**Было.** С переходом libbox на sing-ffi (задача [155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)) апстрим
заменил тип `Connections` своим: одна карта и методы `ApplyEvents`, `Get`, `Query`. Наш мьютекс из
линии 1.14 ушёл вместе со старым типом. Два подписчика на один накопитель роняли процесс с
«concurrent map writes».

**Стало.** Мьютекс возвращён блоками `// lx:` в `experimental/libbox/command_connections.go`. В
линии 1.14 всё прежнее: там он на месте.

**Тест.** `TestConnectionsConcurrentAccess` в `command_connections_race_lx_test.go`, под `-race`:
без блокировки падает. Нашла сверка документов линии с кодом, жалоб из поля не было.
