# HISTORY: 112 — TAILSCALE_DIRECT_PATH_SEND_HEADROOM

Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — на линии 1.15 снято

**Было.** WireGuard внутри Tailscale собирался из нашего форка `wireguard-go`, и запас перед пакетом
(`MessageEncapsulatingTransportSize`) обязан был равняться 8, иначе magicsock не слал пакеты по прямому пути. Это
сторожил `protocol/tailscale/send_headroom_lx_test.go`.

**Стало.** На 1.15 Tailscale — `sing-tailscale` поверх `sing-wireguard`, наш форк `wireguard-go` остался только соседом
для тестов AmneziaWG. Общей константы нет, тест удалён. На линии 1.14 правка остаётся.
