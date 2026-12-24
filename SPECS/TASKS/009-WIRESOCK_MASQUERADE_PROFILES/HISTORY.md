# HISTORY: 009 — WIRESOCK_MASQUERADE_PROFILES

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## Приманка уходит из слоя, а не через хук форка (2026-12-24)

До перехода линии 1.15 на `sing-wireguard` (и сейчас на линии 1.14) путь был такой: `masqueI1` → `awgIpcLines` → ключ `i1=`
в IpcSet → `newObfChain` в `submodules/wireguard-go/device/obf.go`. Генератор `ip=quic` устройство звало через наш хук
форка `SetDecoyPacketsFunc` (`device/device.go`, `device/send.go`). Теперь оба пути сходятся в `awgLayer`: шаблон
разбирает `parsePacketTemplate`, генератор зовёт `burst`. Пакеты на проводе те же.

Прогоны на LTE и против WARP, описанные в §3, сделаны на линии 1.14 с форком `wireguard-go`.
