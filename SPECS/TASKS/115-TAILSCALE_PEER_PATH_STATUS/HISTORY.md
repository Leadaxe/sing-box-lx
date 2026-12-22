# HISTORY: 115 — TAILSCALE_PEER_PATH_STATUS

Как пришли к текущему решению. Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-22 — у `api tailscale peers` появился флаг `--endpoint`

**Было.** Спека обещала флаг (§2.5), и при нескольких endpoint'ах Tailscale команда сама советовала
его в тексте ошибки, но флаг не был зарегистрирован: команда работала только с одним endpoint'ом.

**Стало.** Флаг зарегистрирован, как у остальных подкоманд `tailscale`.

**Тест.** `TestAPITailscalePeersEndpointFlag` в `cmd/sing-box/cmd_api_peers_lx_test.go`.
