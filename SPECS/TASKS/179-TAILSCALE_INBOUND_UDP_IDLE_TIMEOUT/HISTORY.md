# HISTORY: 179 — TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT

Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — на линии 1.15 снят остаток

**Было.** С 2026-12-19 нашей на 1.15 оставалась только обёртка входящего `tailcat`
(`tailcat_inbound_udp_timeout_lx.go`, `withTailcatUDPTimeoutLx`) с тестом: его поток жил до остановки ядра.

**Стало.** Endpoint и `tailcat` создают сетевой стек через `transport/device` и отдают ему срок UDP; молчащий поток
закрывает стек. Обёртка, тестовый шов и тест удалены.
