# HISTORY — 097-LAZY_WG_DEVICE_BUILD

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — сборка на `sing-wireguard`

Линия 1.15, десятый синк с апстримом: WireGuard перешёл с `wireguard-go` на `sing-wireguard` ([SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).

- **Было.** `Rebuild()` + `Start(false)` + `Start(true)` транспортного endpoint'а; узел с момента старта держал ≈17.5 МБ
  стартовых пачек `wireguard-go`.
- **Стало.** `initialize()` + `start()` самого endpoint'а; устройство, стек и соединение публикуются вместе через
  атомарный указатель. Пачек по 128 буферов нет; сколько весит узел теперь, не измерено.
