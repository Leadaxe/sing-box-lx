# SPEC: 203 — MASQUE_STATUS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — состояние туннеля одного endpoint'а `masque-client` по унарному вызову `GetMasqueStatus(tag)` |
| Статус | I (implemented) — только линия 1.15, выпущено в `v1.15.0-lx.1-rc.10`; проверено на живом WARP на плате NanoPi, в приложении не проверялось |
| Build-tag | RPC и команда CLI — `with_lx_command`; часть в ядре без тега и без вызова ничего не делает |
| Источник | Решение владельца 2026-12-23: «Да, добавляй» на вопрос, показывать ли в следующей сборке 1.15 состояние узла WARP по MASQUE |
| Связано | [114](../114-WG_PEER_STATUS/SPEC.ru.md) (такой же вызов для WireGuard), [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) (сон по простою, строка лога о туннеле), [139](../139-CONNECTION_TEST/SPEC.ru.md) (запись об открытом туннеле) |

## 1. Проблема

Приложение видит неудачную проверку узла WARP по MASQUE и больше ничего: поднят ли
туннель, по какой версии HTTP и почему не удалась последняя попытка — есть только в логе.
У WireGuard для этого `GetWireGuardStatus`, у VPN-клиентов — `SubscribeVPNStatus`.

## 2. Контракт

```proto
rpc GetMasqueStatus(MasqueStatusRequest) returns (MasqueEndpointStatus) {}

message MasqueStatusRequest {
  string tag = 1;
}
```

| Поле `MasqueEndpointStatus` | Тип | Смысл |
|---|---|---|
| `endpointTag` | string | тег из конфига |
| `state` | string | см. §3 |
| `transport` | string | `h3`, `h2` или `h1` — версия HTTP, по которой идёт туннель; пусто, если `state` не `up` |
| `connectedSinceUnix` | int64 | Unix-секунды открытия текущего туннеля; 0, если `state` не `up` |
| `lastError`, `lastErrorUnix` | string, int64 | последняя неудачная попытка или последний обрыв открытого туннеля; пусто и 0, если их не было |
| `http3Error`, `http3ErrorUnix` | string, int64 | почему HTTP/3 в последний раз уступил HTTP/2; пусто и 0, если такого не было |
| `handshakeDetour` | string | тег узла, через который открыт текущий туннель, `handshake.detour` ([204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.ru.md)); пусто без ключа и когда `state` не `up` |
| `handshakeDetourUDP` | string | последнее открытие по UDP этого узла: пусто (не пробовали), `ok` (сервер открыл туннель) или `failed` (не открыл, либо переезд с него не получил ответа и открытие перешло на временный туннель) |
| `handshakeDetourTunnel` | string | последнее открытие через временный туннель по HTTP/2: пусто (не открывали), `failed` (не открылся), `open` (открылся, основной туннель сервер через него не открыл) или `ok` |
| `handshakeDetourMoved` | bool | соединение переехало на прямую линию |
| `handshakeDetourFailure` | string | код причины, по которой последнее открытие не удалось, см. §4; пусто, пока оно идёт, после удачного и без ключа |
| `handshakeDetourStage` | string | шаг открытия, которое идёт сейчас: `udp` (рукопожатие по UDP узла), `tunnel` (открывается временный туннель или идёт рукопожатие через него), `moving` (переезд на прямую линию); пусто, когда открытие не идёт — закончилось удачей или отказом, путь ещё не выбран, ключа нет |

Четыре поля перед `handshakeDetourStage` — о последнем открытии и остаются до следующего. Когда UDP не сработал и сразу за ним открывался
временный туннель, значение есть у обоих. Пока `state` — `connecting`, они говорят только об открытии, которое идёт, и пусты до его
начала: итог прошлого открытия за текущий принять нельзя. `handshakeDetourStage` ставится в начале шага и стирается в конце открытия
при любом исходе; по нему приложение показывает, на каком шаге открытие, а не ждёт молча.

Вызов не открывает и не будит туннель. Он работает только для endpoint'а
`masque-client`:

| Случай | Код gRPC |
|---|---|
| ядро не запущено | `FailedPrecondition` |
| endpoint'а с таким тегом нет | `NotFound` |
| endpoint другого типа | `InvalidArgument` |
| сборка без `with_lx_command` | `Unimplemented` |

В libbox: `CommandClient.GetMasqueStatus(tag) (MasqueEndpointStatus, error)`, объект с полями
`EndpointTag`, `State`, `Transport`, `ConnectedSinceUnix`, `LastError`, `LastErrorUnix`,
`HTTP3Error`, `HTTP3ErrorUnix`, `HandshakeDetour`, `HandshakeDetourUDP`, `HandshakeDetourTunnel`, `HandshakeDetourMoved`,
`HandshakeDetourFailure`, `HandshakeDetourStage`.

В командной строке: `sing-box api masque [тег]`, без тега — все endpoint'ы
`masque-client`.

## 3. Состояние

| `state` | Когда |
|---|---|
| `connecting` | идёт попытка или ядро только что запущено |
| `up` | туннель открыт, адреса есть |
| `down` | последняя попытка не удалась, следующая ждёт своей паузы: 1 секунда, затем каждый раз вдвое дольше, до минуты |
| `asleep` | туннель приостановлен, пока им не пользуются: по `lx.masque.idle_timeout` или как неиспользуемый endpoint с `on_demand`. Следующее обращение его откроет |

Значения `disabled` нет: у endpoint'а `masque-client` нет выключателя. `up` говорит, что
туннель открыт, но не что по нему проходит трафик: на это отвечает проверка узла.

Пока сервер недоступен, состояние чередуется между `connecting` и `down`; причина в обоих
случаях лежит в `lastError`.

## 4. Ошибки

Успешная попытка ошибки не стирает: `lastErrorUnix` раньше `connectedSinceUnix` значит,
что неполадка позади.

- **Ошибкой не считается** пауза неиспользуемого туннеля, переподключение после смены сети
  и остановка ядра.
- **У HTTP/3 своя пара полей.** Без `version` попытка идёт по HTTP/3, а если он не прошёл —
  по HTTP/2. У туннеля, который поднялся по HTTP/2, неудачной попытки не было, `lastError`
  пуст, и причина видна только в `http3Error`. Когда не прошли обе версии, в `http3Error`
  ошибка HTTP/3, в `lastError` — HTTP/2; если у попытки вышел срок, `lastError` называет обе.
- **Попытка, у которой вышел срок,** называет сервер, версию HTTP и шаг:
  `open tunnel to <сервер>: <ошибка HTTP/3>; HTTP/2 <шаг>: context deadline exceeded`.
  Шаг — `TCP connection`, `TLS handshake`, `SETTINGS` или `tunnel request`; после отката на
  HTTP/1.1 в тексте стоит `HTTP/1.1`. У одного HTTP/3 шагов нет:
  `open tunnel to <сервер>: HTTP/3: context deadline exceeded`. Когда версия неизвестна, в
  тексте только сервер.
- **Сервер назван не в каждой ошибке.** Ошибка с собственным текстом, которая не означает
  истёкший срок, например `unexpected status: 403 Forbidden`, остаётся как есть. Ошибки
  `handshake.detour` тоже: они начинаются с тега jump-сервера, а адрес стоит в
  `handshake through <тег>: the server <адрес> did not answer in time`
  ([204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.ru.md)).
- **Код неудачного открытия через `handshake.detour`**, `handshakeDetourFailure`, чтобы приложение не разбирало английский текст:

  | Код | Что случилось |
  |---|---|
  | `helper` | через узел не открылось ничего |
  | `no_udp` | `handshake.mode` — `h3`, а узел UDP не объявляет или его UDP не сработал |
  | `server_no_http2` | на все попытки временного туннеля ответил другой сервер: адрес может не принимать WARP по HTTP/2 |
  | `server_no_http3` | временный туннель открылся, а внутри него от сервера не пришло ничего или ответил другой сервер: адрес может не принимать WARP по HTTP/3 |
  | `handshake` | сервер не открыл туннель по другой причине, в том числе отказал в регистрации |
  | `direct_line` | переезд на прямую линию не удался |
- С `disable_version_fallback` ошибка HTTP/3 и есть ошибка попытки: она в `lastError`,
  `http3Error` пуст.
- Отказ WARP в регистрации — в `lastError`, какая бы версия его ни принесла; пришедший по HTTP/3
  `http3Error` не меняет
  ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md#15-ожидание-готовности-туннеля), G13).

## 5. Счётчиков трафика нет

`rxBytes` и `txBytes` в ответ не вошли. QUIC считает байты сам, но только для HTTP/3 и
вместе со своими накладными расходами и повторами; у туннеля по HTTP/2 счётчика нет.
Одинаковые числа для обоих требуют атомарного сложения на каждый пакет туннеля в каждую
сторону, на пути пакета: по 40 нс на плате NanoPi. Трафик соединений через узел уже есть в потоке соединений.

## 6. Как устроено

- `transport/masque/client_status_lx.go` — снимок и запись отказов. Время открытия и версия
  HTTP берутся из записи SPEC 139.
- `transport/masque/client.go` — две вставки `// lx: SPEC 203`: поле и запись неудачной
  попытки.
- `transport/http/tunnel_version_lx.go` — отказ HTTP/3 помнит своё время.
- `adapter/masque_status_lx.go`, `protocol/masque/status_lx.go`,
  `daemon/started_service_masque_lx.go` с заглушкой,
  `experimental/libbox/command_client_masque_lx.go`, `cmd/sing-box/cmd_api_masque_lx.go`.

Всё выполняется раз на попытку или на вызов, на пути пакета ничего нет.

## 7. Приёмка

1. Поднятый туннель: `up`, версия, время открытия. — тест на loopback; живой WARP.
2. Только что запущенное ядро: `connecting`, ошибок нет. — тест на loopback; живой WARP.
3. Недоступный сервер: `down` с ошибкой и её временем. — тест на loopback; плата.
4. HTTP/3 закрыт: `up` по `h2`, `lastError` пуст, `http3Error` заполнен. — тест на loopback;
   живой WARP. Ответ появляется через 5 секунд: столько ядро ждёт HTTP/3.
5. Пауза и смена сети ошибки не оставляют, обрыв туннеля оставляет. — тест на loopback.
6. Коды ошибок из §2. — тест daemon.
7. Поля `handshake.detour` на каждом исходе открытия, каждый код из §4. — тест на loopback.
