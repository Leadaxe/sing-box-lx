# HISTORY — 069-WG_V6_BIND_FAIL_KILLS_V4

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — опция вместо предиката

Линия 1.15, десятый синк с апстримом: WireGuard перешёл с `wireguard-go` на `sing-wireguard` ([SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).

- **Было.** Предикат `bindFamilyUnavailable` в форке `wireguard-go`: на Windows терпелись `EAFNOSUPPORT`, `WSAEINVAL` и
  `WSAEADDRNOTAVAIL`, со своими тестами (`conn/lx_family_*_test.go`).
- **Стало.** Опция `AllowPartial` в форке `sing-wireguard`, на Windows включена всегда: терпится любая ошибка одного
  семейства. Своего теста нет.
