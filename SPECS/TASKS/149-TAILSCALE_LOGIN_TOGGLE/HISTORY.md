# HISTORY: 149 — TAILSCALE_LOGIN_TOGGLE

Как менялось решение. Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-24 — линия 1.15: выключатель и вход на `sing-tailscale`

**Было.** Ядро управляло бэкендом официального клиента.

- Выключатель: `EditPrefs(WantRunning=false)`, соединение с control и пиры magicsock закрывались; ошибка `EditPrefs`
  возвращалась вызывающему. `WantRunning` попадал в state, но при старте tsnet перекрывал его своим `true`.
- Вход повторял `tsnet.Server.start`: `localBackend.Start` с тем же набором prefs и новым ключом, затем `editPrefs`
  endpoint'а и, если бэкенд остался в `NeedsLogin`, `StartLoginInteractive`. Причина отвергнутого ключа была в `health`.
- `disable_taildrop`: peer API отвечал 403 `Taildrop is disabled on this node`, список входящих был пуст. ID отправителя
  лежал в карте `senderIDs` рядом с апстримной `senderNames`.

**Стало.** Официального клиента в ядре нет. Выключатель усыпляет клиента так же, как `on_demand`, и в state ничего не
пишет. Вход — `Client.Login`, функция нашего форка `sing-tailscale`. Приёмник Taildrop теперь в библиотеке: с
`disable_taildrop` он не создаётся, поэтому отправитель видит 404, а подписка на входящие завершается отказом. ID
отправителя приходит с событием о конце приёма. На линии 1.14 всё по-прежнему.
