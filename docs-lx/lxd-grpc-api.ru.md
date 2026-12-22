# gRPC API демона lxd — наблюдаемость для клиентских инструментов

> 🌐 English version: **[lxd-grpc-api.md](lxd-grpc-api.md)** · Фича: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

Как клиент (лаунчер, профайлер, любой диагностический инструмент) читает живое
состояние демона `sing-box lxd` по gRPC.

Контракт — это прото, документ его объясняет. При расхождении прав
[`daemon/started_service.proto`](../daemon/started_service.proto). Здесь описано
то, чего в прото нет: семантика дельт, какие поля заполнены в каком событии и
ловушки, которые уже приводили к инцидентам в продакшене.

Как подключиться к демону (mTLS, клиентские сертификаты, admin REST) —
[lxd-daemon.ru.md](lxd-daemon.ru.md). Те же вызовы из терминала — команды `sing-box api`:
[lx-cli.ru.md](lx-cli.ru.md).

> ⚠️ Файл прото лежит в `daemon/`, а не в `lxd/`. Демон отдаёт тот же
> `StartedService`, через который работает Android-линия. Поэтому всё, что
> дорабатывается для мобильной наблюдаемости, сразу достаётся серверу, и
> наоборот.

## Оглавление

- [Один контракт доступен через gRPC и libbox](#один-контракт-доступен-через-grpc-и-libbox)
- [Документ описывает только наблюдаемость](#документ-описывает-только-наблюдаемость)
- [RPC форка есть только в сборке с `with_lx_command`](#rpc-форка-есть-только-в-сборке-с-with_lx_command)
- [Правила, общие для всех стримов](#правила-общие-для-всех-стримов)
- [Плоскость соединений](#плоскость-соединений)
  - [`SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`](#subscribeconnectionssubscribeconnectionsrequest--stream-connectionevents)
  - [Набор полей зависит от типа события](#набор-полей-зависит-от-типа-события)
  - [`Connection`](#connection)
  - [Отказанные соединения и DNS-запросы](#отказанные-соединения-и-dns-запросы)
  - [Закрытие соединений](#закрытие-соединений)
- [DNS-плоскость](#dns-плоскость)
  - [`SubscribeDNSQueries(SubscribeDNSQueriesRequest) → stream DnsQueryEvent`](#subscribednsqueriessubscribednsqueriesrequest--stream-dnsqueryevent)
- [Вспомогательные RPC](#вспомогательные-rpc)
  - [Справочник полей сообщений](#справочник-полей-сообщений)
- [observability-api-lx](#observability-api-lx)
  - [Добавлено](#добавлено)
  - [Расширено](#расширено)
  - [Изменено](#изменено)
- [Удалённую машину профилируют только через gRPC](#удалённую-машину-профилируют-только-через-grpc)
- [Источники](#источники)

---

## Один контракт доступен через gRPC и libbox

Эта плоскость наблюдаемости не привязана к lxd. Один и тот же набор RPC и
сообщений выставлен через два носителя:

| Носитель | Где | Точка входа клиента |
|---|---|---|
| **gRPC** (`StartedService`) | демон `sing-box lxd` — десктоп / сервер | `daemon/started_service.proto` |
| **libbox `CommandClient`** | Android / iOS AAR (gRPC через локальный сокет) | `experimental/libbox/command_client_command_lx.go` |

lx-расширения (`SubscribeDNSQueries`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`URLTestOutbound`, `GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`,
`GetTailscaleStatus`, `StartConnectionTest`)
реализованы один раз в ядре и доступны через оба носителя с одной и той же семантикой полей. Поэтому таблицы полей ниже описывают
Android-AAR так же, как удалённую lxd-машину. Различаются только обрамление на
проводе и синтаксис вызова метода. Правила, зависящие от транспорта, отмечены
отдельно. Так, без тега libbox получает тот же `codes.Unimplemented`, но
приложение видит его как обычную ошибку с текстом вида `get rules: rpc error:
code = Unimplemented desc = …`: отдельного кода у неё нет, распознать отказ можно
только по тексту.

## Документ описывает только наблюдаемость

`StartedService` — плоскость данных демона: всё о работающем ядре (статус,
соединения, DNS, группы, правила). `ManagedService` — плоскость управления
(остановка, reload, системный прокси). Она небольшая, её проще читать прямо в
[`daemon/managed_service.proto`](../daemon/managed_service.proto).

Этот документ описывает часть `StartedService`, отвечающую за наблюдаемость.
В `StartedService` есть ещё десятки RPC для Tailscale, OpenVPN, OpenConnect,
USB-IP, общие VPN-RPC (`SubscribeVPNStatus`: IKEv2, SSTP) и уведомления ядра. К наблюдению за трафиком они не относятся, здесь их нет — смотри прото.

REST-ручки для профилирования самого процесса демона (память, pprof, его
собственный лог) — отдельная плоскость на admin-порту: `/admin/memory`,
`/admin/stats`, `/admin/logs`, `/admin/pprof/*` и телеметрия хоста
в `/admin/host`. Они описаны в [lxd-daemon.ru.md](lxd-daemon.ru.md).

## RPC форка есть только в сборке с `with_lx_command`

Шестнадцать RPC живут внутри блока `lx:begin lx_command` … `lx:end lx_command`
и существуют только в сборке с `with_lx_command`:

`URLTestOutbound`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`, `SubscribeDNSQueries`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`, `GetTailscaleStatus`,
`StartConnectionTest`.

В том же блоке лежат управляющие RPC, которые этот документ не описывает:

- `SetChainPositionEnabled` — включение и выключение позиций цепочки `chain`
  на лету ([фича CHAIN](../SPECS/FEATURES/015-CHAIN/FEATURE.ru.md));
- `SetEndpointEnabled` — ручное включение и выключение WG/AWG- и
  Tailscale-endpoint'а, см. [lx-energy.ru.md §12](lx-energy.ru.md#12-ручной-переключатель-выключает-endpoint-без-правки-конфига);
- `TailscaleLogin` — вход Tailscale-endpoint'а с новым auth key без перезапуска box;
- `SetImpair`, `ScheduleImpair`, `GetImpairStatus` — управление тестовым outbound'ом `impair` на
  лету, см. [lx-impair.ru.md](lx-impair.ru.md#управление-на-лету);
- `ClearDNSCache` — очищает DNS-кеш работающего ядра; FakeIP не трогает.

Против сборки без тега они возвращают `codes.Unimplemented`. Сгенерированные
клиентские заглушки методы всё равно содержат: гейт стоит на сервере, поэтому
ошибка возникает во время выполнения, а не при компиляции. Клиенту, зависящему от
DNS-плоскости, стоит один раз проверить это на старте (дешевле всего — `GetRules`)
и явно деградировать, а не получать `Unimplemented` на каждом вызове.

Всё остальное в этом документе — `SubscribeConnections`, `SubscribeStatus`,
`CloseConnection`, `GetStartedAt` — без гейта и есть в любой сборке.

## Правила, общие для всех стримов

**`interval` — в наносекундах.** `SubscribeStatusRequest.interval` и
`SubscribeConnectionsRequest.interval` — это счёт `time.Duration`, по конвенции
sing-box/libbox. Значения ниже пола в 200 мс прижимаются к нему, положительные — с
предупреждением в логе; `0` молча даёт 200 мс (`minSubscribeInterval` /
`clampSubscribeInterval` в [daemon/started_service.go](../daemon/started_service.go)).

> ⚠️ Клиент, который шлёт `1000` в расчёте на миллисекунды, получает 200 мс, а не
> секунду. Без клампа сервер читал такое значение как 1 мкс, и тикер занимал целое
> ядро CPU: так было с лаунчером, кламп добавлен в `fca1d367e`. Слать
> `int64(time.Second)`, никогда не голое число.

**Стримы ждут ядро.** Обработчики зовут `waitForStarted` до всего остального:
подписка во время старта ядра блокируется, а не падает. Клиент может открывать
свои стримы сразу после подключения. Если ядро остановлено, вызов сразу возвращает
`Unknown` с текстом `invalid argument`. Если старт не удался, до вызова или пока вызов
его ждал, приходит ошибка ядра с кодом `FailedPrecondition`, у `SubscribeConnections` —
с кодом `Unknown`. `SubscribeGroups` и
`SubscribeOutbounds` переживают остановку и перезапуск ядра и, пока оно не работает,
присылают пустой список. `SubscribeStatus`, `SubscribeLog` и `SubscribeServiceStatus`
не ждут и работают без ядра.

**Нет ядра — нет учёта соединений.** Если у инстанса нет `trafficManager`,
`SubscribeConnections` вернёт `Unimplemented`. От случая с build-тегом это
отличается только контекстом. Поэтому не трактуй `Unimplemented` как «не та
сборка», пока не проверил, запущено ли ядро вообще.

**Обрыв стрима означает, что твоё состояние протухло.** При ошибке `Recv`
или конце стрима (`EOF`: ядро остановилось или перезапускается) ни одно запомненное соединение больше не подтверждено, и таблицу нужно сбросить.
Если её удержать, давно закрытые соединения будут показаны живыми.

## Плоскость соединений

### `SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`

**Это протокол дельт, а не повторяющийся снимок.** Каждый `ConnectionEvents`
несёт то, что изменилось, а не текущий список соединений. Принять его за список —
самая частая ошибка.

```
SubscribeConnectionsRequest { int64 interval; bool includeRefused; }
ConnectionEvents { repeated ConnectionEvent events; bool reset; bool refusedIncluded; }
ConnectionEvent  { ConnectionEventType type; string id; Connection connection;
                   int64 uplinkDelta; int64 downlinkDelta; int64 closedAt; }
```

| Поле `ConnectionEvent` | Тип | Смысл |
|---|---|---|
| `type` | enum | `CONNECTION_EVENT_NEW` (0) \| `CONNECTION_EVENT_UPDATE` (1) \| `CONNECTION_EVENT_CLOSED` (2); **lx**: `CONNECTION_EVENT_REFUSED` (100) \| `CONNECTION_EVENT_REFUSED_REMOVED` (101), [отказы](#отказанные-соединения-и-dns-запросы) |
| `id` | string | UUID соединения — ключ индексации, есть в каждом событии; у отказа — `refused-<N>` |
| `connection` | `Connection` | полный объект на `NEW`, всегда `nil` на `UPDATE`, может быть `nil` на `CLOSED` ([когда](#набор-полей-зависит-от-типа-события)) |
| `uplinkDelta` / `downlinkDelta` | int64 | байты с прошлого тика (не скорость), на `UPDATE` и на [повторном `NEW`](#набор-полей-зависит-от-типа-события) |
| `closedAt` | int64 | Unix-миллисекунды, только на `CLOSED` |
| `ConnectionEvents.reset` | bool | этот кадр заменяет всю твою таблицу |
| `ConnectionEvents.refusedIncluded` | bool | **lx**: в первом кадре — ядро отдаёт отказы в этот стрим |

**Первый кадр несёт `reset = true`** и содержит всё текущее состояние пачкой
`NEW`-событий: каждое активное соединение и недавно закрытые (уже с `closedAt`).
Очищай таблицу до применения событий из этого кадра. В следующих кадрах того же
стрима `reset` не бывает. Когда ядро останавливается или перезапускается (`apply`,
Start/Stop), стрим заканчивается; подпишись заново, и первый кадр нового стрима
принесёт `reset` и состояние нового ядра.

Дальнейшие кадры приходят по двум расписаниям. Когда ядро открывает или
закрывает соединение, кадр уходит немедленно; такие события сливаются пачкой,
поэтому в одном кадре их может быть много. Дельты трафика приходят по тику
интервала.

### Набор полей зависит от типа события

| Тип события | `connection` | `uplinkDelta` / `downlinkDelta` | `closedAt` |
|---|---|---|---|
| `NEW` | полный объект | — | — |
| `NEW` для известного `id` | полный объект, заменяет запись | дельта с прошлого тика, уже вошла в итоги объекта | — |
| `UPDATE` | всегда `nil` | дельта с прошлого тика | — |
| `CLOSED` | обычно полный, может быть `nil` | — | заполнен |

**`UPDATE` никогда не несёт объект соединения.** В нём только `id` и две дельты.
Клиент, который читает `ev.GetConnection()` и пропускает событие при `nil`,
покажет соединения, у которых трафик никогда не набегает. Счётчики трафика
клиент обязан вести сам: прибавлять дельты к итогам из события `NEW`.

**`NEW` может повториться для известного `id`.** Группа `balancer` выбирает узел уже
после того, как соединение объявлено, поэтому ядро объявляет его ещё раз — с узлом,
через который оно идёт на деле. Объект заменяет запись целиком, вместе с итогами, и
приходит вместо `UPDATE` этого тика: его `uplinkDelta` / `downlinkDelta` к итогам из
объекта не прибавляй.

**У `CLOSED` соединение может быть `nil`**, когда метаданные уже недоступны.
`id` и `closedAt` есть всегда, поэтому удаляй по `id`, а не по вложенному
объекту.

**Соединение может закрыться так, что событие до тебя не дойдёт.** Бывает, что
соединение исчезло из активного набора между тиками и не породило события
подписки. Тогда сервер синтезирует `CLOSED` на следующем тике. `closedAt` в нём
равен текущему моменту, а не реальному времени закрытия. `connection` заполнен,
только если соединение ещё было в кольце закрытых. Считай `closedAt`
приблизительным.

**`UPDATE` с нулевой дельтой осмыслен.** Он помечает соединение, которое
передавало данные и перестало. По этому фронту клиент опускает скорость строки в
ноль, а не оставляет навсегда последнее ненулевое значение. Простаивающие
соединения, которые вообще не двигались, событий не порождают.

**Отрицательной дельты не бывает.** Если счётчик оказался меньше, чем на прошлом
тике, сервер берёт новое значение за базу и шлёт нулевой `UPDATE`. `id` — это UUID
одного соединения, повторно он не используется.

### `Connection`

| Поле | Тип | Смысл |
|---|---|---|
| `id` | string | UUID; ключ для `CloseConnection` и для твоей собственной таблицы |
| `inbound`, `inboundType` | string | какой inbound принял соединение |
| `network` | string | `tcp` / `udp`; у отказа ещё `icmp` / `dns` |
| `ipVersion` | int32 | 4 или 6; `0`, когда назначение — имя хоста |
| `source`, `destination` | string | `host:port`; назначением может быть и IP, и имя хоста |
| `domain` | string | сниффнутый домен; пусто, если сниффинг не сработал |
| `protocol` | string | сниффнутый прикладной протокол (`http`, `tls`, `quic`, …) |
| `user` | string | пользователь inbound-авторизации, если она есть |
| `createdAt`, `closedAt` | int64 | Unix-миллисекунды; `closedAt` = 0, пока открыто |
| `uplink`, `downlink` | int64 | байты с прошлого тика, заполнены только в повторном `NEW`, иначе `0`; скорость считай по дельтам событий |
| `uplinkTotal`, `downlinkTotal` | int64 | байты, накопленные этим соединением |
| `rule` | string | сработавшее правило, отрисованное строкой; структура — в `GetRules` |
| `outbound`, `outboundType` | string | итоговый outbound |
| `chainList` | repeated string | цепочка outbound'ов, изнутри наружу |
| `detourList` | repeated string | **lx**: хвост транспортного detour'а итогового outbound'а |
| `processInfo` | `ProcessInfo` | `processId` (uint32), `userId` (int32), `userName`, `processPath`, `packageNames` (repeated) |
| `fromOutbound` | string | выставлен, когда соединение породил сам outbound |
| `refused` | `ConnectionRefusal` | **lx**: заполнен только у [отказа](#отказанные-соединения-и-dns-запросы) |

**`chainList` не включает detour по замыслу**, поэтому форк добавляет
`detourList`. Порядок: итоговый outbound → наружу. Для outbound'ов без detour
поле пустое. Профайлеру, который показывает весь путь, нужны оба списка, склеенные.

**`domain` против `destination`.** Клиенту, которому нужно знать хост, следует
брать `domain`, а при пустом — хостовую часть `destination`. Так делает лаунчер
в `ProtoConnToClash` (`singbox-launcher/internal/traffic/grpc_tracker.go`).

**Соединения пира туннеля с самим устройством** тоже есть в списке: inbound — это
endpoint, в `source` адрес пира, outbound — `direct`, в том числе когда ни одно
правило не подошло
([правила для соединений от пиров туннеля](../SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.ru.md)).

### Отказанные соединения и DNS-запросы

**lx**, сборка с `with_lx_command`. Соединения и запросы, которым отказало правило
`reject` или `drop`, соединениями не становятся, поэтому в обычном стриме их нет.
Клиент, который выставил `includeRefused` (поле 100), получает их в том же стриме
([отказанные соединения](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.ru.md)); без
этого признака для него ничего не меняется.

- `CONNECTION_EVENT_REFUSED` — отказ записан или повторился. `connection` заменяет
  запись с тем же `id`.
- `CONNECTION_EVENT_REFUSED_REMOVED` — ядро убрало запись, чтобы освободить место;
  заполнен только `id`.
- Первый кадр несёт все записанные отказы, изменения приходят по тику, не чаще раза в
  секунду. Ядро хранит 1000 отказов, отдельно от закрытых соединений.
- `ConnectionEvents.refusedIncluded` равен `false`, когда ядро их не отдаёт (ядро
  старее или сборка без тега).

Одинаковые отказы складываются в одну запись. В её `connection` outbound пустой,
`createdAt` и `closedAt` — первый и последний отказ, `network` бывает `icmp` или `dns`.
`CloseConnection` к ней не применяется. Соединение, которое правило отправило в
outbound `block` или дозвон которого не удался, — обычное соединение. `ConnectionRefusal`:

| Поле | Тип | Смысл |
|---|---|---|
| `ruleIndex` | uint32 | позиция правила в `route.rules`; при `network` = `dns` — в `dns.rules` |
| `method` | string | `reject` / `drop` |
| `count` | int64 | сколько отказов в записи |
| `firstAt`, `lastAt` | int64 | первый и последний отказ, Unix мс |
| `queryType` | uint32 | код типа DNS-запроса, только при `network` = `dns` |

### Закрытие соединений

- `CloseConnection(CloseConnectionRequest{id})` — одно соединение, по UUID.
- `CloseAllConnections(Empty)` — все.

## DNS-плоскость

### `SubscribeDNSQueries(SubscribeDNSQueriesRequest) → stream DnsQueryEvent`

**Удалённому клиенту не нужен текстовый лог ядра ради DNS.** Этот стрим —
структурный эквивалент лога, и он несёт привязку, которой в логе нет. На удалённой
машине файл лога лежит на чужой файловой системе, а Clash API `/connections`
наружу не смотрит.

У запроса одно поле: `includeAnswers` (bool). Ставь `true`, чтобы получать записи
ответа в `answers`.

| Поле | Тип | Смысл |
|---|---|---|
| `domain` | string | запрошенное имя |
| `queryType` | uint32 | код типа DNS-вопроса (1 = A, 28 = AAAA, 65 = HTTPS, …) |
| `rcode` | int32 | код ответа; `-1`, когда ответа не было вовсе |
| `ttl` | uint32 | TTL ответа, секунды |
| `source` | string | глагол резолвера: `exchanged` / `cached` / `optimistic` / `refreshed` / `failed` |
| `failed` | bool | true на таймаут / SERVFAIL / отказ — ошибки полноправны |
| `error` | string | детали ошибки, когда `failed` |
| `answers` | repeated `DnsAnswer` | `{name, type (uint32), rdata, ttl (uint32)}` в проводном порядке; только при `includeAnswers` |
| `dnsServer` | string | какой транспорт (тег DNS-сервера) разрешил запрос |
| `dnsServerType` | string | тип этого сервера |
| `outbound` | repeated string | `detour` этого сервера, у группы следом её текущий узел; пусто на cached/optimistic и у сервера без `detour` |
| `processInfo` | `ProcessInfo` | привязка к приложению — пакет / uid |
| `dnsGroupPath` | repeated string | вложенность групп, изнутри наружу; пусто = группа не участвовала |
| `attempts` | repeated `DnsGroupAttempt` | хронология проб на момент ответа: `{server, serverType, outcome, rttMs (uint32)}` |
| `fanned` | bool | был задействован веер (rescue / election / parallel) |
| `survival` | bool | ответ пришёл от наименее грязного сервера, когда чистых не было |

Словарь `DnsGroupAttempt.outcome`: `answered` \| `timeout` \| `network_error` \|
`servfail`. `answered` включает NXDOMAIN и пустые ответы: это валидные ответы,
а не ошибки.

**CNAME-цепочки берутся из `answers`.** Записи ответа идут в проводном порядке:
сначала CNAME-переходы, затем A/AAAA. Пройди их по порядку, и цепочка
восстановится. Отдельного поля CNAME нет, и оно не нужно. Лаунчер делает это в
`core/services/lxd_remote_transport.go` (см. `dnsTypeCNAME`).

**Пустой `outbound` — это состояние, а не баг.** Либо ответ взят из кеша или
оптимистичный и запрос не покидал устройство, либо у DNS-сервера нет `detour`;
что именно, видно по `source`. Пустой `dnsGroupPath` так же означает, что запрос не шёл через DNS-группу. Прежде чем подозревать ядро,
сверься с семантикой SPEC.

**`attempts` — снимок, а не вся правда.** В нём намеренно нет участников веера,
которые ответили уже после возврата ответа. Полная картина — в `GetDNSGroups`.

## Вспомогательные RPC

| RPC | Зачем |
|---|---|
| `SubscribeStatus(interval) → stream Status` | память, горутины, `connectionsIn`/`connectionsOut`, трафик с прошлого кадра и итоги — шапка профайлера |
| `GetStartedAt → StartedAt` | время старта ядра, для uptime |
| `GetRules → RuleList` | **lx**: структурные правила со счётчиками срабатываний — раскрывает `Connection.rule` |
| `GetGroups → Groups` / `SubscribeGroups` | **lx** (`GetGroups`) / апстрим (стрим) — список групп: не больше 10 узлов на группу, без состояния проверки, штрафов и настроек |
| `GetGroup(tag) → Group` | **lx**: одна группа целиком — все узлы со штрафами, состояние проверки, настройки; пустой тег — `InvalidArgument`, неизвестный — `NotFound` |
| `GetOutbounds → OutboundList` | **lx**: теги outbound'ов, чтобы раскрывать элементы цепочки; состояние WG/AWG (`endpointState`); у Tailscale `up`/`disabled`/`down`/`failed` |
| `SubscribeOutbounds → stream OutboundList` | апстрим: тот же список стримом, без lx-состояний |
| `GetWireGuardStatus(tag) → WireGuardEndpointStatus` | **lx**: один WG/AWG-endpoint — состояние устройства и по каждому пиру последний хендшейк, адрес, трафик |
| `GetTailscaleStatus(endpointTag) → TailscaleEndpointStatus` | **lx**: один Tailscale-endpoint, свежий снимок: путь к каждому пиру (direct / peer relay / DERP), хендшейк, предупреждения бэкенда |
| `SubscribeTaildropInbox(endpointTag) → stream TaildropInbox` | апстрим; **lx**: у полученного файла `senderID` — stable node ID отправителя, пустой для файлов, лежавших до перезапуска ядра |
| `GetPool(GetPoolRequest) → PoolList` | **lx**: состояние ротации и self-heal балансируемой urltest-группы |
| `GetDNSGroups → DnsGroupList` | **lx**: полное состояние DNS-групп |
| `GetRunningConfig → RunningConfig` | **lx**: конфиг, на котором работает ядро |
| `GetEffectiveConfig → RunningConfig` | **lx**: тот же конфиг после lx-предобработки — хопы цепочек, переписанный `detour`, выровненный MTU, развёрнутый `lx.detour` |
| `GetOutboundConfig(tag) → OutboundConfig` | **lx**: один узел JSON-объектом `{tag, original, effective, changes}`; неизвестный тег — `NotFound` |
| `URLTestOutbound → delay` | **lx**: проба одного узла; результат не попадает в запись задержки в ядре |
| `GetURLViaOutbound → body` | **lx**: проба с возвратом тела ответа, заголовков и редиректов — какой exit-IP даёт этот узел |
| `StartConnectionTest(ConnectionTestRequest) → stream ConnectionTestProgress` | **lx**: проходит путь соединения по стадиям — DNS, правило, группа, узел, туннель, HTTP — через роутер или через один узел и называет стадию, на которой он оборвался |
| `StartSTUNTest(server, outboundTag) → stream STUNTestProgress` | апстрим: внешний адрес и тип NAT; **lx**: с пустым `outboundTag` тест идёт через роутер и отдаёт свои стадии |
| `StartNetworkQualityTest → stream NetworkQualityTestProgress` | апстрим: скорость, задержка в покое и RPM; **lx**: с пустым `outboundTag` идёт по правилам маршрутизации ([lx-observability.ru.md](lx-observability.ru.md)) |
| `GetChainStatus(tag) → ChainState` | **lx**: состояние одного outbound'а `chain` — по позициям разрешённый узел, `transparent`, `disabled`, ошибки; счётчики дозвонов и ошибок |
| `SubscribeLog → stream Log` | лог ядра, не демона; лог демона отдаёт admin REST ([lxd-daemon.ru.md](lxd-daemon.ru.md)); **lx**: каждая строка приходит отдельными значениями, см. `Log.Message` ниже |
| `GetDefaultLogLevel` / `ClearLogs` | апстрим: уровень, заданный в конфиге / очищает строки, которые ядро хранит для новых подписчиков |

`Status.trafficAvailable` отличает «нулевой трафик» от «учёт трафика
недоступен». Когда там `false`, нули рисовать не нужно.

### Справочник полей сообщений

Формы ответов вспомогательных RPC.

**`Log`** (`SubscribeLog`): `messages` (repeated `Log.Message`), `reset` (bool: убрать
показанные до этого строки) и `defaultLevel` (уровень, заданный в конфиге; заполнен в
первом кадре, вместе с `reset` и при смене уровня).

**`Log.Message`** (`SubscribeLog`) — одна строка журнала отдельными значениями
([строка журнала объектом](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md#как-подключиться),
там же примеры кода):

| Поле | Тип | Смысл |
|---|---|---|
| `level` | enum | уровень |
| `message` | string | только текст, без цветов и префиксов |
| `timeUnixMilli` | int64 | когда строка записана, мс |
| `tag` | string | часть ядра, которая её записала (`dns`, `outbound/vless[proxy-1]`); бывает пустой |
| `connectionID` | uint32 | номер соединения; 0 = строка не о соединении |
| `connectionStartUnixMilli` | int64 | когда это соединение началось, мс; 0, если его нет |
| `sinceStartMilli` | int64 | от старта ядра до строки, мс; 0 у строки, которая пришла не через журнал ядра |

Ядро старее заполняет только `level` и `message`, и в `message` тогда вся строка
с кодами цвета терминала: `timeUnixMilli` равно 0, показывайте её как одну строку.
На линии 1.14 поля приходят только на запрос с `structured` = 100; 1.15 этот
признак пропускает.

**`Status`** (`SubscribeStatus`) — шапка профайлера:

| Поле | Тип | Смысл |
|---|---|---|
| `memory` | uint64 | резидентная память процесса ядра, байты |
| `memoryRuntime` | uint64 | **lx**: её часть, которую держит рантайм Go |
| `goroutines` | int32 | число живых горутин |
| `connectionsIn` / `connectionsOut` | int32 | активные in / out соединения |
| `trafficAvailable` | bool | false = учёт выключен; байтовые поля нулями не рисовать |
| `uplink` / `downlink` | int64 | байты с прошлого кадра; скорость в байт/с — только при интервале 1 с. В кадре после остановки или перезапуска ядра отрицательные, потому что итоги считаются заново: показывайте `0` |
| `uplinkTotal` / `downlinkTotal` | int64 | байты с момента старта ядра |

**`ServiceStatus`** (`SubscribeServiceStatus`): enum `status`
`IDLE|STARTING|STARTED|STOPPING|FATAL` плюс `errorMessage` (заполнен на `FATAL`).
**`Version`** (`GetVersion`): `version` (string), `apiVersion` (int32).
**`StartedAt`** (`GetStartedAt`): `startedAt` (int64, Unix мс).

**`Group`** / **`GroupItem`** (`GetGroups` / `SubscribeGroups` / `GetGroup`):

`GetGroups` и каждый кадр `SubscribeGroups` несут список: в группе не больше 10
узлов (сначала `selected`, затем `selected_udp`, если он другой, затем остальные по
порядку конфига), `items_total` и `pool_size`. Поля с пометкой *только GetGroup* там
пустые. `GetGroup(tag)` отдаёт тот же `Group` со всеми узлами по порядку конфига и
всеми полями; клиент опрашивает его, пока открыты свойства группы. Лимит действует
и на селекторы. С `v1.14.8-lx.51`.

| Поле | Тип | Смысл |
|---|---|---|
| `Group.tag`, `Group.type` | string | тег группы и её вид (`selector` / `urltest`) |
| `Group.selectable` | bool | применим ли `SelectOutbound` |
| `Group.selected` | string | текущий узел; для `balancer` — только подсказка, ротацию читай в `GetPool` |
| `Group.isExpand` | bool | состояние разворота в UI |
| `Group.mode` | string | **lx**: `fastest` / `balancer` / `failover`; пусто для не-urltest групп |
| `Group.selected_udp` | string | **lx** (`with_lx_command`): узел для UDP; заполняется только в `fastest` и только когда отличается от `selected` |
| `Group.tolerance` | int32 | **lx** (`with_lx_command`), *только GetGroup*: порог переключения в мс; `0` вне `fastest` и при удержании узла |
| `Group.hold` | bool | **lx** (`with_lx_command`), *только GetGroup*: группа удерживает узел (`fastest` с `tolerance: false`) |
| `Group.interval_seconds` | int64 | **lx** (`with_lx_command`), *только GetGroup*: период проверки; за него же штрафы делятся пополам |
| `Group.check_running` | bool | **lx** (`with_lx_command`), *только GetGroup*: проверка группы идёт сейчас |
| `Group.check_forced` | bool | **lx** (`with_lx_command`), *только GetGroup*: идущая проверка — принудительная |
| `Group.check_urgent` | bool | **lx** (`with_lx_command`), *только GetGroup*: в идущей проверке было срочное переключение с узла без записи задержки |
| `Group.last_check_time` | int64 | **lx** (`with_lx_command`), *только GetGroup*: конец последней проверки, Unix-секунды; `0` — ещё не было. В `fastest` — проверки всех узлов; в удержании — её же или плановой проверки удерживаемых узлов, что кончилось позже (с `lx.52`; раньше только проверки всех узлов); в `failover` и балансере — их плановой или принудительной проверки (с `v1.14.8-lx.51`; раньше только принудительной) |
| `Group.items` | repeated `GroupItem` | узлы-участники; в списке не больше 10 |
| `Group.items_total` | int32 | **lx** (`with_lx_command`): сколько узлов в группе |
| `Group.pool_size` | int32 | **lx** (`with_lx_command`): `balancer` — сколько узлов сейчас в пуле ротации (состав — `GetPool`); `0` в остальных режимах |
| `GroupItem.tag`, `GroupItem.type` | string | тег и тип узла |
| `GroupItem.urlTestTime` | int64 | последняя проба, Unix-секунды |
| `GroupItem.urlTestDelay` | int32 | задержка последней пробы в мс; `0` = мёртв / не измерен |
| `GroupItem.penalties` | int32 | **lx** (`with_lx_command`), *только GetGroup*: штрафы узла в этой группе с учётом половинения; `0` вне `fastest`. С `3` узел плохой и стоит ниже хороших ([lx-urltest.ru.md §2](lx-urltest.ru.md#ошибки-соединений-и-штрафы)) |
| `GroupItem.endpointState` | string | **lx** (`with_lx_command`), только `GetOutbounds`: WG/AWG — `never_built` / `building` / `up` / `asleep` / `torn_down` / `down` / `disabled`; Tailscale — `up` / `down` / `disabled` / `failed`; у остальных типов, включая `masque-client`, пусто |
| `GroupItem.idleSinceSeconds` | int64 | **lx** (`with_lx_command`), только `GetOutbounds`: секунды с последнего дозвона через endpoint |

**`Rule`** (`GetRules` → `RuleList.rules`) — **lx**:

| Поле | Тип | Смысл |
|---|---|---|
| `type` | string | `default` / `logical`; `final` у последней записи каждого списка |
| `payload` | string | условия текстом; у `final` — тег outbound'а или DNS-сервера |
| `action` | string | действие текстом |
| `isDNS` | bool | `true` — правило из `dns.rules`, `false` — из `route.rules` |
| `index` | int32 | позиция в этом списке; у `final` — число правил |
| `matchCount` | uint64 | срабатывания с запуска ядра |
| `upload` / `download` | int64 | байты соединений, которым маршрут выбрало это правило; `0` у DNS |

**`WireGuardEndpointStatus`** (`GetWireGuardStatus`) — **lx**: `endpointTag`,
`endpointState`, `idleSinceSeconds` (как в `GroupItem`) и `peers`. Вызов не строит и не
будит устройство. Неизвестный тег — `NotFound`, endpoint другого типа —
`InvalidArgument`. `PeerStatus`:

| Поле | Тип | Смысл |
|---|---|---|
| `publicKey` | string | ключ пира |
| `endpoint` | string | адрес, на который сейчас уходят пакеты пиру |
| `lastHandshakeUnix` | int64 | хендшейк текущей сессии, Unix-секунды; `0` — его нет |
| `rxBytes` / `txBytes` | int64 | байты с постройки устройства |
| `sessionRxBytes` / `sessionTxBytes` | int64 | байты текущей сессии |

**`TailscaleEndpointStatus`** (`GetTailscaleStatus`, `SubscribeTailscaleStatus`) — форк
добавляет `health` (предупреждения бэкенда), а у `TailscalePeer` — `path` (direct / peer
relay / DERP / нет), `endpoint`, `peerRelay`, `derpRegionCode` и `lastHandshake`
(Unix-секунды).

**`PoolSlot`** (`GetPool` → `PoolList.slots`) — **lx**:

| Поле | Тип | Смысл |
|---|---|---|
| `slot` | uint32 | фиксированный индекс слота в ротации |
| `tag` | string | узел, сейчас стоящий в этом слоте |
| `delay` | uint32 | результат последнего теста в мс; `0` = мёртв / не измерен (живой узел сервер прижимает к ≥ 1) |
| `quarantined` | bool | узел выведен из ротации, потому что сбоит чаще соседей, — до следующей плановой или ручной проверки либо смены сети |
| `connections`, `confirmedFailures` | uint32 | счётчики слота с момента, когда узел его занял; оба делятся пополам, когда `connections` доходит до 256 |

`PoolList` несёт и состояние всей группы: `shiftedKeys` (uint32, ключи, сдвинутые со
своего слота), `markedKeys` (uint32, ключи с пометкой «дело в адресе»), `frozen` (bool,
self-heal не делает выводов после пробуждения или смены сети) и `frozenSeconds` (uint32,
сколько это ещё продлится).

Не-`balancer` группа возвращает пустой список `slots`: «пула тут нет», а не
ошибка.

**`DnsGroupState`** / **`DnsGroupMember`** (`GetDNSGroups`) — **lx**:

| Поле | Тип | Смысл |
|---|---|---|
| `DnsGroupState.tag`, `.mode`, `.current` | string | тег группы, режим, sticky-цель |
| `DnsGroupMember.tag`, `.serverType` | string | тег участника и тип сервера |
| `DnsGroupMember.clean` | bool | ноль живых ошибок |
| `DnsGroupMember.liveErrors` | uint32 | текущее число живых ошибок |
| `DnsGroupMember.lastErrorAgeMs` | int64 | возраст свежайшей живой ошибки; `-1` = нет |
| `DnsGroupMember.liveWins` | uint32 | записи живых побед (режим fastest) |
| `DnsGroupMember.current` | bool | это ли sticky-цель группы |
| `DnsGroupMember.lastRttMs` | uint32 | последняя успешная проба; `0` = не измерялась |

**`URLTestOutbound`** (**lx**) — запрос `{outboundTag, link, timeout}`, где тег —
outbound или endpoint; ответ
`{delay (uint32, мс), error}`. `timeout` — в миллисекундах; `0` = без доп.
дедлайна (ограничено только вызовом). При неудаче `delay` не задан, `error` заполнен. Проба не
пишет и не стирает запись задержки в ядре: задержка приходит только в этом ответе, в
`SubscribeGroups` и `SubscribeOutbounds` она не появляется, а неудачная проба не меняет живость
узла для групп.

`URLTestOutbound` и `GetURLViaOutbound` проверяют TLS так же, как ядро: по корневым
сертификатам из секции `certificate` конфига и по часам ядра.

**`GetURLViaOutbound`** (**lx**) — диагностическая HTTP-проба через один узел.
Она возвращает тело ответа и отвечает на вопрос, какой exit-IP, гео или
warp-статус даёт этот узел:

| Поле запроса | Тип | Смысл |
|---|---|---|
| `outboundTag` | string | узел, через который пробить |
| `link` | string | URL для запроса |
| `timeout` | uint32 | мс; `0` = без доп. дедлайна |
| `maxBytes` | uint32 | лимит тела; `0` → дефолт 256 KiB, жёсткий потолок 1 MiB |
| `headers` | repeated `{key, value}` | доп. заголовки запроса |

| Поле ответа | Тип | Смысл |
|---|---|---|
| `httpStatus` | uint32 | HTTP-код |
| `body` | bytes | тело ответа; bytes, а не string, потому что произвольный endpoint не гарантирует UTF-8 |
| `truncated` | bool | тело упёрлось в `maxBytes` и обрезано |
| `contentType` | string | `Content-Type` ответа |
| `remoteAddr` | string | адрес, на который ушёл последний запрос, как его набрал узел; пусто, если узел его не сообщает. Exit-IP — в теле, которое вернул сервис, а не здесь |
| `elapsedMs` | uint32 | весь обмен, вместе с редиректами и телом |
| `responseHeaders` | repeated `{key, value}` | заголовки последнего ответа |
| `headersTruncated` | bool | заголовки не поместились в общий лимит 16 KiB; первыми отбрасываются заголовки редиректов |
| `redirects` | repeated `GetURLRedirect` | пройденные редиректы по порядку, не больше 10: `{link, httpStatus, location, remoteAddr, responseHeaders}` |
| `error` | string | заполнен, когда запрос не завершился (неизвестный тег, dial/TLS-сбой, таймаут) |

HTTP-код не из 2xx — это результат, а не `error`.

**`StartConnectionTest`** (**lx**) — проверка соединения по стадиям
([проверка соединения](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md)):

| Поле запроса | Тип | Смысл |
|---|---|---|
| `link` | string | URL http или https |
| `outboundTag` | string | пусто — через роутер; тег — напрямую через этот узел или endpoint |
| `source` | `ConnectionTestSource` | от чьего имени идёт проверка, для правил: `inbound`, `packageName`, `uid`, `processPath`, `sourceIP`, `sourceMAC`, `authUser` |
| `appDNS` | bool | сначала послать DNS-запросы, которые послало бы приложение |
| `connectIP` | string | подключаться к этому адресу вместо ответа DNS |
| `fresh` | bool | `true` — без кешей и живых соединений |
| `depth` | enum | `DEPTH_HTTP` (0, весь путь) \| `DEPTH_DNS` \| `DEPTH_ROUTE` \| `DEPTH_CONNECT` |
| `network` | string | `tcp` (по умолчанию) / `udp` |
| `timeout` | uint32 | мс; `0` → 15000, потолок 60000 |
| `maxBytes`, `headers` | uint32, repeated `{key, value}` | как в `GetURLViaOutbound` |

Каждый `ConnectionTestProgress` несёт либо `stage` (новая стадия или конец стадии с тем
же `id`), либо `result` — последнее сообщение стрима: `rootCause` — `id` стадии, на
которой оборвался путь (`0` — путь пройден), `findings` — выводы, остальное — HTTP-ответ,
как в `GetURLViaOutbound`.

**`RunningConfig`** (`GetRunningConfig`, **lx**): единственное поле `content`
(string) — каноническая сериализация опций, из которых ядро собралось
(post-override). Она не совпадает байт-в-байт с текстом профиля, который прислал
клиент: отличаются порядок полей, `omitempty`, `[]`→`null`. Сравнивай
семантически, а не текстово. `GetEffectiveConfig` отдаёт то же сообщение с
конфигом после lx-предобработки, в той же каноничной форме.

**`OutboundConfig`** (`GetOutboundConfig`, **lx**): единственное поле `content`
(string) — JSON-объект `{tag, original, effective, changes}`. `original` — узел
как в `GetRunningConfig`, `effective` — как в `GetEffectiveConfig`; у хопа цепочки
есть только `effective`. `changes` — список `{field, from, to, by}` в порядке
применения, применённый к `original`, он даёт `effective`; поля — в
[lx-observability.ru.md](lx-observability.ru.md).

## observability-api-lx

Что форк делает с этой плоскостью относительно апстримного sing-box.

### Добавлено

Шестнадцать RPC за `with_lx_command`, все отсутствуют в апстриме:

| RPC | Зачем |
|---|---|
| `SubscribeDNSQueries` | структурный DNS-стрим; ошибки полноправны; заменяет разбор лога |
| `GetRules` | таблица правил, чтобы раскрывать `Connection.rule` |
| `GetGroups`, `GetOutbounds` | разовое чтение там, где апстрим даёт только стримы |
| `GetGroup` | одна группа целиком, для её свойств: то, чего нет в списке |
| `GetWireGuardStatus`, `GetTailscaleStatus` | статус одного endpoint'а по запросу; `GetOutbounds` остаётся списком узлов |
| `GetPool` | состояние ротации балансируемой urltest-группы |
| `GetDNSGroups` | состояние DNS-групп |
| `GetRunningConfig` | действующий конфиг |
| `GetEffectiveConfig`, `GetOutboundConfig` | конфиг как собран после lx-предобработки и что изменилось в каждом узле |
| `URLTestOutbound` | проба одного узла с возвратом задержки |
| `GetURLViaOutbound` | проба одного узла с возвратом тела ответа |
| `StartConnectionTest` | путь соединения по стадиям и стадия, на которой он оборвался |
| `GetChainStatus` | состояние одного outbound'а `chain` по тегу |

### Расширено

Апстримные сообщения, в которые форк добавляет поля. Эти поля — обычные
proto-дополнения: апстримные клиенты их игнорируют, форковые получают больше.

| Сообщение | Поле | Зачем |
|---|---|---|
| `Connection` | `detourList` | хвост транспортного detour'а, который `chainList` не несёт по замыслу |
| `SubscribeConnectionsRequest`, `ConnectionEvents`, `Connection` | `includeRefused`, `refusedIncluded`, `refused` | отказанные соединения и DNS-запросы, по запросу клиента; сборка с `with_lx_command` |
| `Status` | `memoryRuntime` | сколько памяти процесса держит рантайм Go |
| `Log.Message` | `timeUnixMilli`, `tag`, `connectionID`, `connectionStartUnixMilli`, `sinceStartMilli` | строка журнала отдельными значениями |
| `Group` | `mode` | `fastest` / `balancer` / `failover`; для не-urltest групп пусто, поэтому поле заодно показывает, балансируется ли группа, без вызова гейтованного `GetPool` |
| `Group` | `selected_udp` | узел для UDP группы `fastest`, когда он отличается от `selected`; иначе и вне `fastest` пусто; сборка с `with_lx_command` |
| `Group` | `tolerance`, `hold`, `interval_seconds` | настройки группы, которые нужны интерфейсу, чтобы объяснить выбор: порог, удержание, период проверки; сборка с `with_lx_command` |
| `Group` | `check_running`, `check_forced`, `check_urgent`, `last_check_time` | состояние проверки группы: идёт ли, принудительная ли, было ли срочное переключение, когда кончилась последняя проверка; сборка с `with_lx_command`. С `v1.14.8-lx.51` только в `GetGroup` |
| `Group` | `items_total`, `pool_size` | сколько узлов в группе, раз список несёт не больше 10; размер пула ротации балансера; сборка с `with_lx_command` |
| `GroupItem` | `penalties` | штрафы узла в группе `fastest` с учётом половинения; `0` вне `fastest`; сборка с `with_lx_command`. С `v1.14.8-lx.51` только в `GetGroup` |

| `GroupItem` | `endpointState`, `idleSinceSeconds` | состояние WG/AWG- или Tailscale-endpoint'а в `GetOutbounds`; сборка с `with_lx_command` |
| `TailscaleEndpointStatus`, `TailscalePeer` | `health`; `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake` | предупреждения бэкенда и путь к каждому пиру |
| `TaildropFile` | `senderID` | кто прислал файл |
| `STUNTestProgress` | `stage`, `routed`, `rootCause`, `stagesTruncated` | стадии STUN-теста через роутер; сборка с `with_lx_command` |

### Изменено

Тот же проводной контракт, другое поведение.

| Что | Изменение |
|---|---|
| `interval` у `SubscribeStatus` и `SubscribeConnections` | прижимается к полу в 200 мс, положительное значение — с предупреждением, в котором названа единица. Апстрим брал что дадут, из-за чего клиент мог раскрутить CPU (`fca1d367e`) |
| `SubscribeLog` | в `message` только текст; апстрим шлёт форматированную строку с кодами цвета |
| `Group.selected` | при `mode: balancer` единственного текущего узла нет. Поле несёт последний узел, который случайно выбрал балансировщик; считай это подсказкой, а состояние ротации читай в `GetPool` |
| `GetGroups` / `SubscribeGroups` | с `v1.14.8-lx.51` не больше 10 узлов на группу, выбранный первым; `tolerance`, `hold`, `interval_seconds`, состояние проверки и штрафы не заполняются, их читают из `GetGroup`. Только в сборке с `with_lx_command`: без неё `GetGroup` нет и список остаётся полным. Группы без узлов тоже отдаются; апстрим их пропускает |

## Удалённую машину профилируют только через gRPC

Удалённая lxd-машина отдаёт наружу только эту gRPC-плоскость. Её Clash API
недостижим, а `sing-box.log` лежит на файловой системе, к которой у тебя нет
доступа. Вызовы ниже заменяют и то, и другое.

```
один раз на старте:
  GetRules            → таблица правил, чтобы раскрывать Connection.rule
  GetOutbounds        → таблица тегов, чтобы раскрывать цепочки
  GetStartedAt        → база отсчёта uptime

стримы, держатся открытыми:
  SubscribeConnections{interval: int64(time.Second)}   → таблица соединений
  SubscribeDNSQueries{includeAnswers: true}            → DNS + CNAME-цепочки
  SubscribeStatus{interval: int64(time.Second)}        → итоги, горутины, память

по требованию:
  CloseConnection{id}                                  → убить одно соединение
  GetURLViaOutbound{outboundTag, link}                 → что видит этот узел
```

Четыре инварианта клиента; нарушение каждого уже приводило к ошибкам:

1. Держи таблицу по ключу `id`. `NEW` вставляет или заменяет, `UPDATE` прибавляет дельты
   к накопленным итогам (объекта соединения в событии нет), `CLOSED` удаляет.
2. По `reset`, по любой ошибке стрима и по его концу таблицу очищать.
3. Отличай «данных ещё нет» от «соединений нет». Пустая таблица до первого
   кадра не означает пустую машину. Если рисовать её нулём, график падает в ноль
   на каждом переподключении. Лаунчер отслеживает это флагом `live` в `ConnTracker`.
4. Интервалы слать как `int64(time.Second)`, а не `1000`.

Рабочий клиент такой формы есть в лаунчере:
`internal/traffic/grpc_tracker.go` (таблица),
`core/services/lxd_remote_transport.go` (удалённый стрим и разбор DNS).

## Источники

- [`daemon/started_service.proto`](../daemon/started_service.proto) — контракт
- [`daemon/started_service.go`](../daemon/started_service.go) — построение дельт:
  `SubscribeConnections`, `applyConnectionEvent`, `buildTrafficUpdates`
- [lxd-daemon.ru.md](lxd-daemon.ru.md) — транспорт, mTLS, admin REST
- [наблюдаемость lxd](../SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.ru.md) — профилирование
  самого процесса демона (REST, не gRPC)
