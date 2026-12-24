# HISTORY: 152 — TUNNEL_SESSION_INTERNAL_UNDERLAY

Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — линия 1.15: WireGuard и Tailscale на новых библиотеках

Исправление не менялось. Изменились две части разбора.

- **WireGuard/AWG.** Сокет через `detour` дозванивал `ClientBind.connect` из `bindCtx`, срок — `clientBindDialTimeout`.
  Теперь это делает `detourDialer` в `transport/wireguard/link_detour_lx.go`, срок — `detourDialTimeout`. Контекст
  по-прежнему свой у endpoint'а, вывод «проблемы нет» прежний.
- **Tailscale (§4.2).** DERP на 1.15 шёл через `detour`, прямой UDP слушал `systemBinding.listenPacket`. У
  `sing-tailscale` для них свои поля дозвона, `derp_dialer` и `wireguard_dialer`; без них оба идут напрямую. Через
  `detour` остались control и запросы сертификатов.
