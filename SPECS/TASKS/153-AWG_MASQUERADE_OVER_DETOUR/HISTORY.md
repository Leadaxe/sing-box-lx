# HISTORY: 153 — AWG_MASQUERADE_OVER_DETOUR

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## Как это было сделано в lx.31 (2026-11-04) и что стало к 2026-12-24

**lx.31–lx.32: хук форка, два ключа, зонд пути.**

- В форке `submodules/wireguard-go` — `device.HandshakeBurstFunc` и `Device.SetHandshakeBurstFunc` (`device.go`).
  `SendHandshakeInitiation` (`send.go`) собирала пачку голыми payload'ами, отдавала фильтру, и только то, что он вернул,
  получало `MessageEncapsulatingTransportSize` байт запаса и вставало перед инициацией; `nil` означал инициацию одну. Юниты —
  `device/lx_handshake_burst_test.go`.
- В ядре — `newHandshakeBurstFilter(masquerade, sniffDecoy, pathIsKernel, logger)`: при `masquerade != all` не на сокете ядра пачка
  снималась целиком, при подходящем режиме `quic_sniff_decoy` впереди вставал байт; когда ни то ни другое не могло изменить пачку,
  фильтр не ставился.
- Путь: `ClientBind.PathIsKernel()` открывал сокет, если его ещё нет, и отвечал по `wireConn.kernel`; у `StdNetBind` путь всегда
  считался прямым. Фильтр ставился в `Start` файла `transport/wireguard/endpoint.go`.
- Настройка — `LXAWGMasquerade` в `option/lx.go`, `SniffDecoyAppliesTo` и `AWGMasqueradeFromContext` в
  `common/lxdatagram/decoy.go`; тест разбора — `TestLXAWGMasquerade`.

**2026-11-07 и 2026-11-13, [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md).** Ключ `lx.awg_masquerade` удалён, пачка идёт на
любом пути; `lx.quic_sniff_decoy` заменён блоком `lx.sniff_guard`, решение берётся по метке пути.

**2026-12-24, линия 1.15 на `sing-wireguard`.** Хука в библиотеке нет: пачку собирает `awgLayer.burst`, фильтр зовёт
`linkPeer.sendInitiation`, путь заранее узнаёт `detourDialer.path`. На линии 1.14 — по-прежнему хук форка и `ClientBind`.
