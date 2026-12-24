# HISTORY: 178 — TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG

Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — линия 1.15 ушла с официального клиента

**Было.** Правки SPEC 178 на 1.15 не было, но закрытие сторожил тест `TestCloseWithOpenNetstackConnections_LX`
(`protocol/tailscale/close_open_flows_lx_test.go`): netstack клиента работал на стеке `tun.Go` из sing-tun.

**Стало.** Клиент — `sing-tailscale`, соединения узла живут в `transport/device`. Тест удалён вместе с кодом, на котором
стоял; нового на его место нет.
