# SPEC: 149 — TAILSCALE_LOGIN_TOGGLE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [006-OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — вход Tailscale-узла с новым ключом и его выключение/включение без перезапуска ядра; выключатель Taildrop узла и отправитель входящего файла |
| Статус | D (done, device-verified) — пререлиз `v1.14.4-lx.30-rc.1` 2026-11-02; LxBox на arm64 AVD (Android 14) против login.tailscale.com: Logout → `TailscaleLogin` → Running ≈2 с без reload; узел с отвергнутым ключом → `TailscaleLogin` с действующим → Running ≈2 с; выключение → `disabled`/Stopped, включение → `up`/Running. §4 (Taildrop, 2026-11-02) — I (implemented), юниты; на устройстве не проверен |
| Ветка | `lx` |
| Build-tag | ядро — без тега (методы без вызова ведут себя как апстрим); RPC — `with_lx_command` |
| Связано | [106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md) (переключатель WG/AWG, тот же RPC), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md) (статус Tailscale-узла) |

## Оглавление

- [1. Назначение](#1-назначение)
- [2. Выключение и включение](#2-выключение-и-включение)
- [3. Вход](#3-вход)
- [4. Taildrop](#4-taildrop)
- [5. RPC](#5-rpc)
- [6. Карта реализации](#6-карта-реализации)
- [7. Границы](#7-границы)
- [8. За чем следить на мерже](#8-за-чем-следить-на-мерже)
- [9. Тесты](#9-тесты)

## 1. Назначение

Узел на телефоне владельца выпал из tailnet: control отверг ключ («invalid key: API key does not exist»), и узел остался в `NeedsLogin`. Без этой задачи сменить ключ можно только записью `auth_key` в конфиг и перезапуском сервиса, а это рвёт весь трафик. По запросу LxBox (решение владельца 2026-11-02) добавлены два вызова:

1. **Вход** с переданным auth key, без перезапуска box. Пустой ключ = интерактивный вход (AuthURL в статусе).
2. **Выключение/включение** узла, как у WG/AWG в [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md): узел уходит из tailnet с сохранением личности, дайлы через него отвергаются, остальной box работает. Выключение и включение подряд = «перезапустить один зависший узел».

Второй запрос LxBox, решение владельца 2026-11-02 — §4:

3. **Выключатель Taildrop** узла. В апстриме узел принимает файлы от своих устройств всегда, если file sharing включён в админке; клиент не может отказаться от файла, только удалить его после приёма.
4. **Отправитель входящего файла.** Разрешения на служебные файлы у LxBox и лаунчера привязаны к устройству-отправителю, а имя пира можно сменить; нужен stable node ID.

## 2. Выключение и включение

Переиспользует `adapter.EndpointToggle` и RPC `SetEndpointEnabled` из [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md); новых вызовов нет.

| Состояние до | `SetEnabled(false)` | `SetEnabled(true)` |
|---|---|---|
| запущен, включён | флаг `disabled`, затем клиент усыпляется (`Client.SetSuspended`) | no-op |
| запущен, выключен | no-op | клиент будится, затем флаг снят |
| не запущен / закрывается | `os.ErrClosed` | `os.ErrClosed` |

- Выключение усыпляет клиента так же, как апстримный `on_demand`: соединения с сервером управления и DERP и UDP-сокеты закрыты, состояние `Stopped`, в админке узел offline. Личность узла, ключи WireGuard в памяти и state в `state_directory` не трогаются; адреса на интерфейсе остаются, маршруты с него снимаются. Включение продолжает регистрацию, которую клиент держит в памяти, без повторной авторизации, пока ключ узла не истёк.
- Флаг ставится до усыпления при выключении и снимается после пробуждения при включении: на всём переходе дайлы получают отказ. Ни один вызов не ждёт: `SetEnabled(true)` возвращается раньше, чем узел подключился, и дайл сразу после него ждёт подъёма туннеля в сетевом стеке. Ошибка одна — `os.ErrClosed`.
- `on_demand` выключенный узел не будит: пока стоит флаг, приказы апстримного менеджера ссылок (`SetKeepIdleConnections`) пропускаются.
- Дайл по выключенному узлу (`DialContext`, `ListenPacket`) сразу получает `Tailscale endpoint is disabled`, пакеты входящего `tun` (`WritePackets`) — тоже. Без этой проверки дайл ушёл бы в сетевой стек без пиров и ждал бы до `C.TCPTimeout` (TCP) или терялся без ошибки (UDP). Проверка стоит до резолва домена: выключенный узел не делает DNS.
- DNS-транспорт `tailscale`: ответы MagicDNS из последней карты сети отдаются, дайл на полученный адрес отвергается. Запросы к резолверам tailnet на линии 1.15 идут мимо `DialContext` endpoint'а, сразу в его сетевой стек (`Resolver.route` в `submodules/sing-tailscale/dns.go`), поэтому кончаются своим таймаутом, а не мгновенным отказом. На линии 1.14 их отвергает та же проверка.
- Установленные потоки не рвутся: они стоят и либо оживают после включения (те же адреса, ретрансмиты TCP), либо умирают по своим таймаутам. Входящее (пиры к нам, exit node, приём Taildrop) у выключенного узла не работает.
- `IdleState()`: `disabled` у выключенного, `up` у запущенного включённого, `down` у незапущенного, `failed` у того, чей старт не удался ([SPEC 175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)). Состояние бэкенда (`NeedsLogin`, `Running`, `Stopped`) — в `GetTailscaleStatus` ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)).
- Выключение прерывает ожидание интерактивного входа: состояние `Stopped`, AuthURL из статуса уходит. После включения узел начинает вход заново и получает новую ссылку.
- **Не сохраняется.** Флаг отказа живёт только в памяти, в state о выключателе ничего не пишется. Reload и перезапуск сервиса поднимают узел включённым, как в [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md).
- Для групп выключенный узел = мёртвый узел, как в [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md) §5.

## 3. Вход

`TailscaleLogin` зовёт `Client.Login` нашего форка `sing-tailscale` (`submodules/sing-tailscale/lx.go`); клиент не пересоздаётся:

1. Ключ заменяет тот, что клиент держит у себя (`Session.SetAuthKey`), и клиент начинает регистрацию заново, как при старте. С ключом сервер управления регистрирует узел по ключу; без ключа появляется AuthURL, как при старте без `auth_key`. Маршруты, exit node, SSH и relay — опции клиента, они не меняются.
2. Сервер управления отверг ключ — клиент продолжает интерактивным входом: состояние `NeedsLogin`, AuthURL в статусе.

| Условие | Результат |
|---|---|
| узел залогинен: состояние `Running`, `NeedsMachineAuth` или `NeedsTailnetLock`, либо у клиента есть карта сети и входа он не ждёт (`Stopped`, `Starting`) | отказ `Tailscale is already logged in, log out first`; ключ не применяется |
| узел выключен (§2) | отказ `Tailscale endpoint is disabled` |
| endpoint не запущен | `os.ErrClosed` |
| иначе (`NeedsLogin`, `Starting` без карты сети) | вход по §3.1–2 |

- Отказ для залогиненного узла — потому что клиент держится своей регистрации и ключ не применяет: неявный Logout внутри стёр бы личность узла без явного действия. Смена ключа у живого узла = `TailscaleLogout`, затем `TailscaleLogin`.
- Вызов не ждёт регистрации и не сообщает её ошибку. Неверный или истёкший ключ виден по состоянию: `NeedsLogin` с AuthURL вместо `Running`. Причина — только в логе, `WARN` `authenticate with auth key: register node: <текст сервера>…`; в `health` статуса на линии 1.15 её нет. Ошибку вызов возвращает, если клиент закрыт или кончился контекст вызова.
- После входа личность живёт в `state_directory`; при следующем старте `auth_key` из конфига игнорируется, пока узел залогинен. Профиль другого сервера управления не используется: с новым `control_url` узел регистрируется заново, прежний профиль остаётся в файле. Клиенту стоит записать новый ключ и в конфиг — на случай потери state.
- Ключ не пишется в лог и не возвращается ни в каком ответе. `KeyAuth` статуса ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)) отражает только конфиг.
- `Logout` сообщает серверу управления, что ключ узла истёк, стирает профиль узла из state и сразу начинает интерактивный вход. Если сервер не ответил, возвращается ошибка, а узел остаётся залогиненным.
- Апстримные `Logout` и `TailscaleReauthenticate` выключенного узла отвергаются той же ошибкой, что и дайл: начатый им вход поднял бы узел в обход флага. `TailscaleReauthenticate`, как и `TailscaleLogin`, держит выключатель, пока вход не начат.

### Уведомление о входе

Пока узел ждёт интерактивного входа, ядро шлёт уведомление платформы, чтобы человек узнал об этом вне приложения: нажатие открывает страницу входа. Апстрим убрал его в `1914b7044e` (v1.15.0-beta.7), мы оставляем.

| Поле | Значение |
|---|---|
| `Identifier` | `tailscale-authentication/<тег>` — по нему различаются узлы |
| `TypeID`, `TypeName` | `10` у всех узлов, `Tailscale Authentication Notifications` |
| `Title`, `Body` | `Tailscale Authentication`, `Tailscale outbound[<тег>] is waiting for authentication.` |
| `OpenURL` | AuthURL |

- Одно уведомление на ссылку: статус с той же ссылкой ничего не шлёт, новая ссылка уходит под тем же `Identifier`.
- Снимается с теми же `Identifier` и `TypeID`, когда узел больше не ждёт: вошёл, начал вход заново, заснул, выключен, endpoint закрывается. Спящий и выключенный узел уведомлений не шлёт.
- Ссылка берётся из снимков клиента, как и статус: обратного вызова для неё у клиента с `1914b7044e` нет. О других страницах, которые просит открыть сервер управления (`PopBrowserURL`), уведомления нет: клиент их больше не читает.
- Где платформа уведомлений не принимает (`UsePlatformNotification() == false`), ничего не шлётся.

## 4. Taildrop

### 4.1 `disable_taildrop`

```json
{ "type": "tailscale", "tag": "ts", "disable_taildrop": true }
```

Поле отсутствует или `false` — как апстрим. `true`:

| Путь | Результат |
|---|---|
| peer API `/v0/put/` (PUT файла и GET докачки) | на линии 1.15 `404 page not found`: приёмника клиент не регистрирует вовсе; на линии 1.14 — 403 `Taildrop is disabled on this node`. У отправителя — ошибка с этим текстом |
| `SendTaildropFiles` с этого узла | `FailedPrecondition` `Taildrop is disabled on this node`, до проверки состояния узла |
| статус узла (`GetTailscaleStatus`, поток статуса) | `canShareFiles = false`, у всех пиров `canReceiveFiles = false` |
| папка Taildrop | с [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) §5.4 (lx.53): не создаётся на старте и не обходится в поисках старых недокачанных файлов; файл или ссылка на её месте не роняют узел |
| файлы, уже лежащие в `taildrop_directory` | остаются на диске нетронутыми; с [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) §5.4 (lx.53) ядро их не показывает: открытие и удаление отвечают `Taildrop is disabled on this node`, `SubscribeTaildropInbox` на линии 1.15 завершается тем же `FailedPrecondition`, на 1.14 отдаёт пустой список; файлы снова видны, когда флаг снят |

- При выключенном Taildrop узел не смотрит ни права пира, ни capability админки.
- Другие устройства tailnet видят узел получателем: это решает сервер управления, а не узел. Об отказе отправитель узнаёт из ответа.
- Ключ конфига: меняется reload'ом, переключения на лету нет.

### 4.2 `senderID` у полученного файла

`TaildropFile` (адаптер, proto, libbox) получает `senderID` — stable node ID отправителя, тот же, что у `TaildropReceivingFile.senderID` во время приёма.

```proto
message TaildropFile {
  ...
  string senderID = 5; // empty for files received before the core restarted
}
```

- ID хранит сам приёмник рядом с `senderName` (`taildrop/inbox.go` в нашем форке `sing-tailscale`), поэтому он есть уже в первом списке с этим файлом. Файл без `senderName` теряет и ID: удалённый или одноимённый, который положил кто-то другой. После перезапуска ядра у файлов, лежавших на диске, пустые оба поля.
- libbox: `TaildropFile.SenderID` (`getSenderID()` в javap).

## 5. RPC

```proto
rpc TailscaleLogin(TailscaleLoginRequest) returns (google.protobuf.Empty) {}

message TailscaleLoginRequest {
  string endpointTag = 1;
  string authKey = 2; // empty: interactive login, AuthURL in the status
}
```

| Код | Когда |
|---|---|
| `FailedPrecondition` | сервис не в `STARTED`; endpoint не запущен; узел выключен; узел уже залогинен |
| `NotFound` | нет endpoint'а с таким тегом |
| `InvalidArgument` | endpoint не Tailscale |
| `Unavailable` | клиент закрыт или вызов отменён раньше, чем клиент его принял |
| `Unimplemented` | сборка без `with_lx_command` |

`SetEndpointEnabled` с тегом Tailscale-узла работает без изменений в обработчике; в ответе `state` по §2. `GetOutbounds` отдаёт тот же `endpointState` у Tailscale-узлов (до этой задачи поле было пустым).

libbox для LxBox: `CommandClient.TailscaleLogin(endpointTag, authKey string) error` → в javap `public native void tailscaleLogin(java.lang.String, java.lang.String) throws java.lang.Exception`. Выключение — существующий `setEndpointEnabled`.

## 6. Карта реализации

| Файл | Что |
|---|---|
| `adapter/tailscale_login_lx.go` | `TailscaleLoginProvider`, ошибки `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn` |
| `protocol/tailscale/toggle_lx.go` | `SetEnabled`, `Enabled`, `IdleState`, `TailscaleLogin`, `checkEnabled` |
| `protocol/tailscale/endpoint.go`, `port.go` | `// lx:` поля `disabled`, `toggleAccess`; проверка в `DialContext`, `ListenPacketWithDestination` и `WritePackets`; проверка в `Logout` и `SetKeepIdleConnections` |
| `protocol/tailscale/login_notification_lx.go` | уведомление о входе (§3); вызов `// lx:` в `start` файла `endpoint.go` |
| `submodules/sing-tailscale` | `lx.go` `Client.Login`; `internal/controlclient/login_lx.go` `SetAuthKey` |
| `daemon/started_service.proto` + регенерация `*.pb.go` | RPC и сообщение в блоке `lx_command` |
| `daemon/started_service_tailscale_lx.go` / `_stub.go` | обработчик `TailscaleLogin` и близнец `Unimplemented` |
| `experimental/libbox/command_client_tailscale_lx.go` | `CommandClient.TailscaleLogin` |
| `option/tailscale.go` | `// lx:` поле `DisableTaildrop` |
| `protocol/tailscale/endpoint.go` | `// lx:` опция идёт в `taildrop.disabled`; папка не создаётся |
| `protocol/tailscale/taildrop.go` | `// lx:` с флагом нет ни входящих, ни приёмника; отказы `SubscribeTaildropInbox`, `OpenTaildropFile`, `DeleteTaildropFile` |
| `protocol/tailscale/taildrop_lx.go` | `taildropTargetsLx` (`canShareFiles`, `canReceiveFiles`) |
| `protocol/tailscale/taildrop_send.go` | `// lx:` отказ в `SendTaildropFile` |
| `adapter/tailscale.go`, `adapter/tailscale_login_lx.go` | `// lx:` поле `TaildropFile.SenderID`; ошибка `ErrTaildropDisabled` |
| `daemon/started_service.proto`, `started_service_taildrop.go` | `senderID = 5` в блоке `lx_command`; `ErrTaildropDisabled` → `FailedPrecondition`, перенос `SenderID` |
| `experimental/libbox/command_types_taildrop.go` | `// lx:` поле `TaildropFile.SenderID` |

## 7. Границы

- CLI-команды нет: управление — из LxBox и через `lxd` (тот же обработчик).
- Ядро не следит за ключом и не меняет его само; когда звать вход — решает клиент по `GetTailscaleStatus`.
- Режим `system_interface` (системный TUN Tailscale): выключение усыпляет клиента так же; маршруты с интерфейса снимаются, адреса остаются.

## 8. За чем следить на мерже

- `protocol/tailscale/endpoint.go`: проверки в `DialContext` (сразу после `started`) и в начале `ListenPacketWithDestination`; `SetKeepIdleConnections` — приказ не должен будить выключенный узел. Новому апстримному вызову, который начинает вход или будит клиента, проверка тоже нужна, под замком выключателя (`holdSwitchLx`), как у `Reauthenticate`.
- `submodules/sing-tailscale`: `Client.change` и `node.login` — на них стоит `Client.Login`; `Session.Login` — ключ каждый раз берётся из сессии; `node.suspend` — на нём стоит §2. `Snapshot.AuthURL` заполнен, только пока узел ждёт входа, а его смена закрывает `Changed`: на этом стоит уведомление.
- `daemon/started_service.proto`: блок `lx_command` переносится руками, `*.pb.go` — только регенерацией.
- `TaildropFile` в proto — апстримное сообщение: если апстрим займёт номер 5, наш `senderID` уходит на следующий свободный, клиенты пересобираются.
- `protocol/tailscale/taildrop.go`: `handleEvent` — ID отправителя берётся из `EventReceiveFinished` с `SavedName`.

## 9. Тесты

- `protocol/tailscale/toggle_lx_test.go`: отказ дайла и listen у выключенного до резолва домена; `IdleState` по трём состояниям; `SetEnabled` и `TailscaleLogin` у незапущенного → `os.ErrClosed`; вход у выключенного → `ErrTailscaleDisabled`; `Logout` и `Reauthenticate` выключенного отвергаются.
- `protocol/tailscale/login_notification_lx_test.go`: одно уведомление на ссылку, новая ссылка, снятие при входе, засыпании, выключении и закрытии; из двух ждущих узлов уведомление снимается только у вошедшего; без уведомлений платформы — ничего.
- `daemon/started_service_tailscale_lx_test.go`: коды `TailscaleLogin` — `FailedPrecondition` (сервис не запущен, `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn`, `os.ErrClosed`), `NotFound`, `InvalidArgument`, `Unavailable`; ключ доходит до endpoint'а; `_stub_lx_test.go`: `Unimplemented`.
- `experimental/libbox`: запрос через подменённый `StartedServiceClient`, gRPC-код доходит до вызывающего.
- `protocol/tailscale/taildrop_lx_test.go`: при `disable_taildrop` отказ `SendTaildropFile` и входящих и `canShareFiles = false` у запущенного и незапущенного, приёмник не регистрируется, папка не создаётся; ID отправителя — только после конца приёма, у неудачного его нет, с файлом он уходит.
- `daemon/started_service_taildrop_lx_test.go`: `ErrTaildropDisabled` → `FailedPrecondition`; `SenderID` в proto.
- Вход по ключу и выключатель против живого сервера управления юнитами не покрываются: нужен tailnet или Headscale. Taildrop между двумя узлами — тоже. Живая проверка из шапки сделана на линии 1.14; на `sing-tailscale` её не было.
