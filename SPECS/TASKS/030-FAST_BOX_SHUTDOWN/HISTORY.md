# HISTORY — 030-FAST_BOX_SHUTDOWN

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — пре-пасс без транспортного endpoint'а

Линия 1.15, десятый синк с апстримом: WireGuard перешёл с `wireguard-go` на `sing-wireguard` ([SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).

- **Было.** `transport/wireguard/endpoint_quiesce_lx.go`: `device.Down()` в горутине под `stateAccess` и флаг `quiescedLx`,
  который не давал сети поднять устройство после квиза.
- **Стало.** `tunnelOpsLx.QuiesceForShutdown` в `protocol/wireguard/tunnel_lx.go`: `Suspend()` в горутине; сеть держит
  закрытой обычный флаг сна `idle`.
- Тесты на живом сокете (`TestDevicePauseLeavesSocketOpen`, `TestQuiesceForShutdownClosesSocket`,
  `TestNetworkWakeAfterQuiesceKeepsSocketClosed`) ушли вместе с файлом, на 1.15 замены им нет.
