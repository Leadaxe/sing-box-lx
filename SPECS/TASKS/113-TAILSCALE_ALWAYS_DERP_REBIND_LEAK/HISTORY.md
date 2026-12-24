# HISTORY: 113 — TAILSCALE_ALWAYS_DERP_REBIND_LEAK

Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — на линии 1.15 дефекта нет

**Было.** Утечка чтения в `bindSocket` из magicsock была и на 1.15: код официального клиента один. Путь B для неё лежал в
`protocol/tailscale/system_binding.go`, `systemBinding.listenPacket`.

**Стало.** На 1.15 клиент — `sing-tailscale`: ни magicsock, ни переменной `TS_DEBUG_ALWAYS_USE_DERP` в нём нет, файла
`system_binding.go` тоже. На линии 1.14 дефект остаётся, решение «не планируется» прежнее.
