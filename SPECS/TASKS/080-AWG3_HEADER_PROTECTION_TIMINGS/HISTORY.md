# HISTORY: 080 — AWG3_HEADER_PROTECTION_TIMINGS

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## С порта в `wireguard-go` на слой и опции модуля (2026-12-24)

Первая реализация (сентябрь 2026 года, линия 1.14 работает на ней и сейчас) — порт диффа amneziawg-go
`v0.2.19 → v3.1.20260828` в `submodules/wireguard-go/device`, под маркерами `lx:` / `lx:begin awg3`:

- `noise-types.go` (`HeaderCipherKey`, `UintRange`, `AtomicUintRange`), `device.go`, `peer.go` (`udpWindow`,
  `maxHandshakeAttempts`), `noise-protocol.go`, `send.go` (раскладка `[headroom][s4][header][sealed]`), `receive.go`,
  `timers.go`, `uapi.go`; ядро писало ключи строками IpcSet (`awgIpcLines`), ключ защиты заголовка — в hex.
- Отличия того порта от референса, которых у слоя нет, потому что нет самой причины. Первый батч после старта: TUN-ридер
  брал `s4` раньше `IpcSet`, поэтому `RoutineEncryption` переносила plaintext под текущий `s4`. Инжекция
  (`InputPacket`/`InputPackets`) считала буфер через `outboundLayout` + `outboundTailroom`. Элементы, выброшенные при
  шифровании, отправитель пропускал. `Timer` оставался нашим. `IpcGet` отдавал `random_trailers` и `disable_cookies`,
  только когда они включены. `maxHandshakeAttempts` = 0 означал дефолт устройства.
- `headerProtection.key` был `atomic.Pointer`; у слоя параметры неизменяемые.

На линии 1.15 `sing-wireguard` об AmneziaWG не знает. Всё, что меняет датаграмму, ушло в `awg_layer.go`; тайминги, cookie и
слово типа под MAC — опции форка модуля. Формат на проводе прежний, его держит `awg_reference_test.go`.
