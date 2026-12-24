# SPEC: 190 — UPSTREAM_1_14_10_REVERTS_WATCH

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | W (наблюдение) — без кода; два исправления апстрима, пришедшие синком 2026-12-13, апстрим откатил в v1.14.10 |
| Статус | O (открыта) — до перехода на линию 1.15 |
| Источник | [синк 2026-12-19](../051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19); команда владельца 2026-12-19: «напиши задачу в хотфиксах отслеживать эти проблемы. до перехода в 1.15» |
| Связано | [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) (случай HTTP, исправлен на 1.15), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (сон WireGuard по простою), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) (обработка паузы) |

## 1. Что откатил апстрим

**WireGuard: неудачный подъём после смены сети.**

- Ввели: [4a332308a](https://github.com/SagerNet/sing-box/commit/4a332308a5f5623822bb304579902429f3262fd0) «Fix WireGuard recovery after a failed resume or rebind» и [bd40865db](https://github.com/SagerNet/sing-box/commit/bd40865dbb3b92e7f19f19fe7d7ebd0e61e9aadc) «Retry failed WireGuard resumes on network changes» (2026-12-13, в `lx` синком 2026-12-13, вышло в `v1.14.9-lx.56`). Endpoint хранил ошибку неудачного `device.Up()` в `resumeErr`; `DialContext`, `ListenPacket` и `WritePackets` сразу отдавали её; следующий `BindUpdate` повторял подъём.
- Убрали: [1d29ca925](https://github.com/SagerNet/sing-box/commit/1d29ca92555ae057a3a05a3b53a0bee62e5172f7) «Remove WireGuard resume failure tracking» (2026-12-15, v1.14.10). Исправление порта из той же пачки ([3ed7de139](https://github.com/SagerNet/sing-box/commit/3ed7de1398c6792c73604995e26a49b3a7db2d63), `requestedPort` в `wireguard-go`) осталось.
- Пользователь: в lx.56 туннель, не поднявшийся после смены сети, сразу отвечал ошибкой на каждое соединение и поднимался на следующей смене сети. После v1.14.10 соединения через него ждут своего таймаута, пакеты теряются молча, и повтора нет до следующей паузы и пробуждения сети или до пробуждения из сна по простою.

**HTTP-прокси: клиент ушёл, пока сайт молчит.**

- Ввели: `sagernet/sing` [1e6af4a416e8](https://github.com/SagerNet/sing/commit/1e6af4a416e8475e072f218e59797a3e03487551) «http: Close upstream connections on client read errors», взят коммитом [4226bb92c](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) (2026-12-13, lx.56). `ReadErrorWatcher` читал сокет клиента, пока прокси ждал ответ, и при ошибке чтения закрывал запрос к сайту. Чистый EOF клиента он не ловил.
- Убрали: `sagernet/sing` [46dcc7828494](https://github.com/SagerNet/sing/commit/46dcc78284949d86fe056f6657c338bf786ccb62) «Revert "http: Close upstream connections on client read errors"» (2026-12-15), взят бампом `sing` в [810351fd0](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) (v1.14.10).
- Пользователь: в lx.56 обычный `http://`-запрос через вход `http` или `mixed` закрывался, когда чтение из сокета клиента падало (сброс). После v1.14.10 соединение через узел висит, пока сайт не ответит или его не оборвёт сеть, как до lx.56 — дефект [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md).

## 2. Состояние линий

- **HTTP, 1.14:** исправления нет (решение владельца 2026-11-25: [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) исправлена только на линии 1.15).
- **HTTP, 1.15:** наше `transport/http/forward_watch_lx.go` с тестом ([162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md)) ловит и EOF, и сброс.
- **WireGuard, пробуждение из сна по простою:** наш `Resume` отдаёт ошибку подъёма на обеих линиях (`device.Up()` на 1.14, `Link.Start` в `protocol/wireguard/tunnel_lx.go` на 1.15); endpoint остаётся спящим, следующее соединение пробует снова.
- **WireGuard, пауза сети, 1.14:** после отката пробуждение вызывает `device.Up()` и игнорирует ошибку; ни запомненной ошибки, ни повтора при соединении или на `BindUpdate`.
- **WireGuard, пауза сети, 1.15:** пробуждение (`updateNetworkPause` в `protocol/wireguard/endpoint.go`) пишет ошибку в лог, `start WireGuard: <ошибка>` на уровне `error`, и не запоминает её. Повтора нет: соединение будит только спящий endpoint, а `Rebind` при смене сети ничего не делает, пока сокет не открыт (`Link.Rebind` в `submodules/sing-wireguard/udp/link.go`). Следующая попытка — следующие пауза и пробуждение сети или пробуждение из сна по простою. Ошибка на соединение не отдаётся.

## 3. Решение

На 1.14 свои версии поверх выкинутого апстримом кода не держим (AI PM 2026-12-19; владелец уведомлён и поручил наблюдать). Задача закрывается переходом на 1.15.

## 4. Что отслеживать

**Признаки в поле.**

- WireGuard: после смены сети в debug-логе 1.14 `Unable to update bind: <ошибка>` от `wireguard-go` и `Interface state was Down, requested Up, now Down`, в логе 1.15 `start WireGuard: <ошибка>`; дальше соединения через узел кончаются таймаутом без рукопожатия, до следующей смены сети или пробуждения из сна. Пользователь видит «туннель умер после переключения Wi-Fi/LTE и потом сам ожил» или «помогает только перезапуск».
- HTTP: в режиме прокси соединения через узел к обычным `http://`-сайтам остаются в списке соединений после того, как программа сдалась; их число растёт, пока молчит узел или сайт.

**На каждом синке `upstream/stable`** проверять, не вернул ли апстрим поведение:

- Файлы линии 1.14: `transport/wireguard/endpoint.go`: `DialContext`, `ListenPacket`, `BindUpdate`, `updateNetworkPause`, хранимая ошибка подъёма; `transport/wireguard/port.go`: `WritePackets`; в `wireguard-go`: `Device.Up`, `changeState`.
- `sagernet/sing` по версии из `go.mod`: `protocol/http/handshake.go` (`handleHTTPConnection`), `common/bufio` (сторож ошибки чтения).

Вернул — записать в запись синка и закрыть эту часть.

**Всё-таки чинить на 1.14** — только по полевой жалобе на один из случаев; тогда решение владельца.

## 5. Не проверено

Живой прогон «смена сети с неудачным подъёмом» на обеих линиях: отказ требует ошибки bind в момент пробуждения, стенды её не создают.
