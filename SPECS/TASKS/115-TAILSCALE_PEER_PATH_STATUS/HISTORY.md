# HISTORY: 115 — TAILSCALE_PEER_PATH_STATUS

Как пришли к текущему решению. Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — линия 1.15: источник статуса — `sing-tailscale`

**Было.** Статус собирался из `LocalBackend.Status()` официального клиента: путь — `ipnstate.PeerStatus`
(`CurAddr`, `PeerRelay`, `Relay`, `LastWrite`), который заполнял magicsock; `health` — предупреждения бэкенда. Общий
сборщик потока и запроса назывался `collectTailscaleStatus`.

**Стало.** Официального клиента в ядре нет. Путь и время хендшейка отдаёт `Client.PeerPath`, предупреждения —
`Snapshot.Warnings`; обе функции добавил наш форк `sing-tailscale`. Контракт RPC не менялся. Отличия для потребителя:
`active` теперь означает живую сессию WireGuard, а не «писали пиру в последние секунды»; причины отвергнутого ключа в
`health` нет. На линии 1.14 всё по-прежнему.

## 2026-12-22 — у `api tailscale peers` появился флаг `--endpoint`

**Было.** Спека обещала флаг (§2.5), и при нескольких endpoint'ах Tailscale команда сама советовала
его в тексте ошибки, но флаг не был зарегистрирован: команда работала только с одним endpoint'ом.

**Стало.** Флаг зарегистрирован, как у остальных подкоманд `tailscale`.

**Тест.** `TestAPITailscalePeersEndpointFlag` в `cmd/sing-box/cmd_api_peers_lx_test.go`.
