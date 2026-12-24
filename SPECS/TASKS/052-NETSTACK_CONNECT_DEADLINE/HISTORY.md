# HISTORY — SPEC 052 NETSTACK_CONNECT_DEADLINE

Хронология. Актуальное состояние — в [SPEC.md](SPEC.md).

---

## Устройство на линии 1.14 и перенос на 1.15 (записано 2026-12-10)

На линии 1.14 все стековые пути работали на gVisor. Шов стоял в
`DialTCPWithBind` файла `transport/wireguard/device_stack_gonet.go` (его же
стековый девайс делили per-conn-дайлы MASQUE). openvpn, openconnect и tailscale
звали сабмодульный `gonet.DialTCPWithBind`, и им тот же одноразовый шов
`context.WithTimeout(ctx, C.TCPTimeout)` был вставлен inline: в
`transport/openvpn/device_stack.go`, `transport/openconnect/device_stack.go` и
`protocol/tailscale/endpoint.go`. Безопасность inline-швов проверяли по пину
gVisor: `gonet.TCPConn` ctx не удерживает (поля
`{deadlineTimer, wq, ep, readMu, read}`).

Граница без фикса — SYN-бэкофф gVisor: 6 ретрансмитов,
1+2+4+8+16+32+64 = ~127 с до `ErrTimeout`, на стенде `2m7.065s`. Ручка
`TCPSynRetriesOption` в нашем пине gVisor была мёртвой: значение хранилось, но
не читалось. Юнит-тест, кроме бюджета, гонял blackhole-connect на
channel-эндпоинте gVisor: SYN в никуда рубился ctx за ~0.3 с с
`context.DeadlineExceeded`. Стендовые цифры в SPEC (`2m7.065s` → `15.050s`) —
с этой линии.

Апстрим 1.15 убрал gVisor (коммиты `2a32d0a5d`, `3c5862c6b`) и перевёл
WireGuard, Tailscale, OpenVPN и OpenConnect на стек `tun.Go` из sing-tun. Файлы
`device_stack_gonet.go` и стековые файлы openvpn/openconnect удалены; план
переноса ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md) §3) требовал
перенести смысл шва на новый стек. Что получилось:

- WireGuard/AWG: шов переехал в `transport/wireguard/device_stack.go`
  (`connectContextLx` перед `w.stack.DialTCP`).
- Tailscale: inline-шов остался в `protocol/tailscale/endpoint.go`.
- Аутбаунд `masque`: теперь работает на общем стековом девайсе
  `transport/device`; шов поставлен в обёртку `tunnelDevice.DialContext`
  (`protocol/masque/device_lx.go`, коммит `73feb6bdb`).
- openvpn и openconnect: дайлят через `transport/device/stack.go` без шва;
  на 2026-12-10 в дереве `lx-1.15` они не покрыты.
- Blackhole-тест ушёл вместе с gVisor; в тесте остался только бюджет.

## 2026-12-10: шов возвращён на общий стековый девайс

Коммит `a5ab1a9b4`. Шов поставлен в TCP-ветку `stackDevice.DialContext` файла
`transport/device/stack.go`: им покрыты openvpn, openconnect, апстримные
MASQUE-эндпоинты (`protocol/masque/client.go`, `server.go`) и аутбаунд
`masque`. Тот же шов добавлен в аутбаунд tailcat
(`protocol/tailscale/tailcat_outbound.go`, после `acquire`).

Функция бюджета переехала в `transport/device/connect_deadline_lx.go`
(`ConnectContextLx`). Импорт `transport/wireguard` из `transport/device`
цикла не давал, но втянул бы wireguard-go и AWG в openvpn, openconnect и
MASQUE; поэтому функция живёт в нижнем пакете, а WireGuard и tailscale зовут её
через пересылки `connectContextLx` в своих lx-файлах. `device_stack.go`
WireGuard не менялся; в `protocol/tailscale/endpoint.go` inline
`context.WithTimeout(ctx, C.TCPTimeout)` заменён вызовом пересылки.

Обёртка `tunnelDevice.DialContext` в `protocol/masque/device_lx.go` (коммит
`73feb6bdb`) удалена: аутбаунд всегда собирает стековый девайс, и обёртка
ставила тот же дедлайн второй раз.

Вернулся blackhole-тест, теперь на общем стековом девайсе
(`TestStackDeviceDialBlackhole`): исходящие пакеты выбрасываются, дайл к
192.0.2.1:443 кончается `context.DeadlineExceeded` через 15.00 с. Без шва в
рабочем дереве тест падал: дайл висел и на 20-й секунде.

## 2026-12-24: шов остался один

С десятым синком линии 1.15 апстрим перевёл WireGuard, Tailscale и tailcat на общий стековый девайс `transport/device/stack.go`. Отдельные швы в `transport/wireguard/device_stack.go`, `protocol/tailscale/endpoint.go` и `tailcat_outbound.go` и пересылки `connectContextLx` ушли вместе с тем кодом; `ConnectContextLx` зовётся из одного места.
