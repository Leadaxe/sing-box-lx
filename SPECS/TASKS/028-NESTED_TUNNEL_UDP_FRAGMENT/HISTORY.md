# HISTORY: 028 — NESTED_TUNNEL_UDP_FRAGMENT

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## Сокет WireGuard открывает `sing-wireguard` (2026-12-24)

До перехода линии 1.15 на `sing-wireguard` флаг доходил до сокета двумя путями: `StdNetBind` брал
`UDPListenerControl()`, `ClientBind` — `DialContext`/`ListenPacket` дайлера. В режиме `system` дайлер с
`UDPFragmentDefault: true` создавался ещё и на каждый интерфейс, в `CreateDialer`; на 1.15 этого вызова нет. На линии 1.14
всё по-прежнему.
