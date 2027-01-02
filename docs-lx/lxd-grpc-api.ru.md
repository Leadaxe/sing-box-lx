# gRPC API демона lxd — наблюдаемость для клиентских инструментов

> 🌐 English version: **[lxd-grpc-api.md](lxd-grpc-api.md)**.

Как клиент (лаунчер, профайлер, любой диагностический инструмент) читает живое
состояние демона `sing-box lxd` по gRPC. Контракт — это прото; при расхождении с
документом прав [`daemon/started_service.proto`](../daemon/started_service.proto).
Здесь описано то, чего в прото нет: семантика дельт, какие поля заполнены в каком
событии и что получает клиент, когда ядро перезапускается.

Демон отдаёт `StartedService`, gRPC health и server reflection, поэтому `grpcurl`
работает без файла прото. При `tls: true` клиента опознают по сертификату, секрет он
не шлёт; без TLS секрет идёт в метаданных: `authorization: Bearer <секрет>`. Как
получить сертификат и что есть в admin REST — [lxd-daemon.ru.md](lxd-daemon.ru.md).
Область целиком — [фича наблюдаемости](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md). Те же вызовы
из терминала — команды `sing-box api`: [lx-cli.ru.md](lx-cli.ru.md).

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
  - [Апстримные RPC состояния ядра и управления](#апстримные-rpc-состояния-ядра-и-управления)
  - [Справочник полей сообщений](#справочник-полей-сообщений)
- [Что форк меняет в апстримном API](#что-форк-меняет-в-апстримном-api)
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

Расширения форка ([список](#rpc-форка-есть-только-в-сборке-с-with_lx_command))
реализованы один раз в ядре и доступны через оба носителя с одной и той же
семантикой полей. Поэтому таблицы полей ниже описывают Android-AAR так же, как
удалённую lxd-машину. Различаются только обрамление на
проводе и синтаксис вызова метода. Правила, зависящие от транспорта, отмечены
отдельно. Так, без тега libbox получает тот же `codes.Unimplemented`, но
приложение видит его как обычную ошибку с текстом вида `get rules: rpc error:
code = Unimplemented desc = …`: отдельного кода у неё нет, распознать отказ можно
только по тексту.

## Документ описывает только наблюдаемость

`StartedService` — плоскость данных демона: всё о работающем ядре (статус,
соединения, DNS, группы, правила). Запускают, останавливают и перенастраивают ядро
через admin REST демона.

> 🔀 `ManagedService` (остановка, reload, системный прокси) из
> [`daemon/managed_service.proto`](../daemon/managed_service.proto) обслуживают
> мобильные и десктопные приложения, а не `sing-box lxd`: демон отвечает на него
> `Unimplemented`.

Этот документ описывает часть `StartedService`, отвечающую за наблюдаемость. В том
же сервисе есть RPC протоколов, которые к наблюдению за трафиком не относятся; их
описание — в прото:

- Tailscale: `SubscribeTailscaleStatus`, `StartTailscalePing`,
  `SetTailscaleExitNode`, `TailscaleLogout`, `TailscaleReauthenticate`,
  `GetTailscaleCertificate`, `StartTailscaleSSHSession`;
- Taildrop: `MarkTaildropInboxRead`, `SendTaildropFiles`, `DownloadTaildropFile`,
  `DeleteTaildropFile`, `CancelTaildropReceiving`;
- OpenConnect и OpenVPN: `SubscribeOpenConnectStatus`,
  `SubmitOpenConnectAuthResponse`, `CancelOpenConnectAuthChallenge`,
  `SubscribeOpenVPNStatus`, `SubmitOpenVPNChallengeResponse`,
  `CancelOpenVPNChallenge`;
- общие VPN (IKEv2, SSTP): `SubscribeVPNStatus`, `SubmitVPNAuthResponse`,
  `CancelVPNAuthChallenge`;
- USB/IP: `ProvideUSBDevices`, `SubscribeUSBIPServerStatus`;
- NetBird: `SubscribeNetBirdStatus`, `StartNetBirdPing`, `SetNetBirdExitNode`,
  `SetNetBirdNetworks`, `NetBirdLogin`, `NetBirdLogout`. Им нужен endpoint
  `netbird` в конфиге, без него ответ — `NotFound`.

REST-ручки для профилирования самого процесса демона (память, pprof, его
собственный лог) — отдельная плоскость на admin-порту: `/admin/memory`,
`/admin/stats`, `/admin/logs`, `/admin/pprof/*` и телеметрия хоста
в `/admin/host`. Они описаны в [lxd-daemon.ru.md](lxd-daemon.ru.md).

## RPC форка есть только в сборке с `with_lx_command`

Восемнадцать RPC наблюдаемости живут внутри блока `lx:begin lx_command` … `lx:end lx_command`
и существуют только в сборке с `with_lx_command`:

`URLTestOutbound`, `GetRules`, `GetGroups`, `GetGroup`, `GetOutbounds`, `SubscribeDNSQueries`,
`GetPool`, `GetDNSGroups`, `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`,
`GetURLViaOutbound`, `GetChainStatus`, `GetWireGuardStatus`, `GetTailscaleStatus`,
`GetMasqueStatus`, `StartConnectionTest`, `MatchRoute`.

В том же блоке лежат управляющие RPC, которые этот документ не описывает:

- `SetChainPositionEnabled` — включение и выключение позиций цепочки `chain`
  на лету ([фича CHAIN](../SPECS/FEATURES/015-CHAIN/FEATURE.ru.md));
- `SetEndpointEnabled` — ручное включение и выключение WG/AWG- и
  Tailscale-endpoint'а, см. [lx-energy.ru.md §12](lx-energy.ru.md#12-ручной-переключатель-выключает-endpoint-без-правки-конфига);
- `TailscaleLogin` — вход Tailscale-endpoint'а с новым auth key без перезапуска box;
- `SetImpair`, `ScheduleImpair`, `GetImpairStatus` — управление тестовым outbound'ом `impair` на
  лету, см. [lx-impair.ru.md](lx-impair.ru.md#управление-на-лету);
- `ClearDNSCache` — очищает DNS-кеш работающего ядра, как `/cache/dns/flush` у Clash API;
  FakeIP не трогает.

Против сборки без тега они возвращают `codes.Unimplemented`. Сгенерированные
клиентские заглушки методы всё равно содержат: проверка стоит на сервере, поэтому
ошибка возникает во время выполнения, а не при компиляции. Клиенту, зависящему от
DNS-плоскости, стоит один раз проверить это на старте (дешевле всего — `GetRules`)
и явно деградировать, а не получать `Unimplemented` на каждом вызове.

Всё остальное в этом документе — `SubscribeConnections`, `SubscribeStatus`,
`CloseConnection`, `GetStartedAt` — от тега не зависит и есть в любой сборке.

## Правила, общие для всех стримов

**`interval` — в наносекундах.** `SubscribeStatusRequest.interval` и
`SubscribeConnectionsRequest.interval` — это счёт `time.Duration`, по конвенции
sing-box/libbox. Значения ниже пола в 200 мс прижимаются к нему, положительные — с
предупреждением в логе; `0` молча даёт 200 мс (`minSubscribeInterval` /
`clampSubscribeInterval` в [daemon/started_service.go](../daemon/started_service.go)).

> ⚠️ Клиент, который шлёт `1000` в расчёте на миллисекунды, получает 200 мс, а не
> секунду: сервер читает значение как 1 мкс и поднимает его до пола. Шлите
> `int64(time.Second)`, а не голое число.

**Стримы ждут только стартующее ядро.** Подписка, сделанная в состоянии `STARTING`,
блокируется, пока ядро не поднимется. Если ядро остановлено, вызов сразу возвращает
`Unknown` с текстом `invalid argument`. Если старт не удался, до вызова или во время
ожидания, вызов возвращает ошибку ядра с кодом `FailedPrecondition`, а
`SubscribeConnections` — с `Unknown`. `SubscribeGroups` и `SubscribeOutbounds` остаются
открытыми при остановке и перезапуске и шлют пустой список, пока ядро не работает.
`SubscribeServiceStatus`, `SubscribeStatus` и `SubscribeLog` не ждут и работают и без
ядра: следите за `SubscribeServiceStatus` и открывайте остальные по `STARTED`.

**Перезапуск ядра закрывает два стрима.** Apply, остановка и запуск заменяют инстанс
ядра, и `SubscribeConnections` и `SubscribeDNSQueries` прежнего инстанса
заканчиваются без ошибки (`io.EOF`). Подпишитесь заново после `STARTED`. Остальные
стримы продолжаются.

**У `Unimplemented` две причины.** Первая — сборка без тега. Вторая — ядро без учёта
соединений или DNS-запросов, с текстом `connection tracking not available` или
`DNS query tracking not available`. Различайте их по тексту.

**Обрыв стрима означает, что ваше состояние устарело.** Когда `Recv` закончился, ни
одно запомненное соединение больше не подтверждено, и таблицу нужно сбросить. Если её
оставить, давно закрытые соединения будут показаны живыми.

## Плоскость соединений

### `SubscribeConnections(SubscribeConnectionsRequest) → stream ConnectionEvents`

**Это протокол дельт, а не повторяющийся снимок.** Каждый `ConnectionEvents`
несёт то, что изменилось, а не текущий список соединений.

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
| `uplinkDelta` / `downlinkDelta` | int64 | байты с прошлого тика (не скорость), на `UPDATE` и на повторном `NEW` |
| `closedAt` | int64 | Unix-миллисекунды, только на `CLOSED` |
| `ConnectionEvents.reset` | bool | этот кадр заменяет всю вашу таблицу |
| `ConnectionEvents.refusedIncluded` | bool | **lx**: в первом кадре — ядро отдаёт отказы в этот стрим |

**Первый кадр несёт `reset = true`** и содержит всё текущее состояние пачкой
`NEW`-событий: каждое активное соединение и недавно закрытые (уже с `closedAt`, до
1000 штук). Очищайте таблицу до применения событий из этого кадра. В следующих кадрах
того же стрима `reset` не бывает. Когда ядро останавливается или перезапускается, стрим
заканчивается; подпишитесь заново, и первый кадр нового стрима придёт с `reset` и
состоянием нового ядра.

Дальнейшие кадры приходят по двум расписаниям. Когда ядро открывает или
закрывает соединение, кадр уходит немедленно; такие события сливаются пачкой,
поэтому в одном кадре их может быть много. Дельты трафика приходят по тику
интервала.

### Набор полей зависит от типа события

| Тип события | `connection` | `uplinkDelta` / `downlinkDelta` | `closedAt` |
|---|---|---|---|
| `NEW` | полный объект | пусто; на повторном `NEW` — дельта с прошлого тика, уже учтённая в итогах объекта | — |
| `UPDATE` | всегда `nil` | дельта с прошлого тика | — |
| `CLOSED` | обычно полный, может быть `nil` | — | заполнен |

**`UPDATE` никогда не несёт объект соединения.** В нём только `id` и две дельты.
Клиент, который читает `ev.GetConnection()` и пропускает событие при `nil`,
покажет соединения, у которых трафик никогда не набегает. Счётчики трафика
клиент обязан вести сам: прибавлять дельты к итогам из события `NEW`.

**`NEW` может прийти повторно для уже известного соединения.** Группа в режиме
`balancer` выбирает узел уже после объявления соединения. Тогда сервер шлёт соединение
ещё раз, с выбранным узлом в `outbound` и `chainList`. Замените строку целиком и не
прибавляйте дельты этого события: в итогах объекта они уже есть.

**У `CLOSED` соединение может быть `nil`**, когда метаданные уже недоступны.
`id` и `closedAt` есть всегда, поэтому удаляйте по `id`, а не по вложенному
объекту.

**Событие закрытия может прийти позже самого закрытия.** Если соединение исчезло из
активного набора без события подписки, сервер шлёт `CLOSED` на следующем тике. Для
соединения из последних 1000 закрытых в нём время закрытия и полный объект. Для
остальных `closedAt` — текущий момент, а `connection` — `nil`.

**`UPDATE` с нулевой дельтой осмыслен.** Он помечает соединение, которое
передавало данные и перестало. По этому фронту клиент опускает скорость строки в
ноль, а не оставляет навсегда последнее ненулевое значение. Простаивающие
соединения, которые вообще не двигались, событий не порождают.

**Отрицательная дельта не приходит.** Когда счётчик уменьшился, сервер берёт новое
значение за базу и шлёт нулевой `UPDATE`, если соединение передавало данные, а если
нет — ничего. `id` — это UUID одного соединения, повторно он не используется.

### `Connection`

| Поле | Тип | Смысл |
|---|---|---|
| `id` | string | UUID; ключ для `CloseConnection` и для вашей таблицы |
| `inbound`, `inboundType` | string | какой inbound принял соединение |
| `network` | string | `tcp` / `udp`; у отказа ещё `icmp` / `dns` |
| `ipVersion` | int32 | 4 или 6; `0`, когда назначение — имя хоста |
| `source`, `destination` | string | `host:port`; назначением может быть и IP, и имя хоста |
| `domain` | string | сниффнутый домен; пусто, если сниффинг не сработал |
| `protocol` | string | сниффнутый прикладной протокол (`http`, `tls`, `quic`, …) |
| `user` | string | пользователь inbound-авторизации, если она есть |
| `createdAt`, `closedAt` | int64 | Unix-миллисекунды; `closedAt` = 0, пока открыто |
| `uplink`, `downlink` | int64 | байты с прошлого тика, заполнены только в повторном `NEW`, иначе `0`; скорость считайте по дельтам |
| `uplinkTotal`, `downlinkTotal` | int64 | байты, накопленные этим соединением |
| `rule` | string | сработавшее правило, отрисованное строкой; структура — в `GetRules` |
| `outbound`, `outboundType` | string | итоговый outbound |
| `chainList` | repeated string | сначала итоговый outbound, затем группы, которые к нему привели, от внутренней к внешней |
| `detourList` | repeated string | **lx**: хвост транспортного detour'а итогового outbound'а |
| `processInfo` | `ProcessInfo` | `processId` (uint32), `userId` (int32), `userName`, `processPath`, `packageNames` (repeated) |
| `fromOutbound` | string | выставлен, когда соединение породил сам outbound |
| `refused` | `ConnectionRefusal` | **lx**: заполнен только у [отказа](#отказанные-соединения-и-dns-запросы) |

**`chainList` не содержит detour**: форк отдаёт его в `detourList`. Порядок: итоговый outbound → наружу. Для outbound'ов без detour
поле пустое. Профайлеру, который показывает весь путь, нужны оба списка, склеенные.

**`domain` и `destination`.** Клиенту, которому нужно знать хост, следует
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

У запроса одно поле: `includeAnswers` (bool). Поставьте `true`, чтобы получать записи
ответа в `answers`.

| Поле | Тип | Смысл |
|---|---|---|
| `domain` | string | запрошенное имя |
| `queryType` | uint32 | код типа DNS-вопроса (1 = A, 28 = AAAA, 65 = HTTPS, …) |
| `rcode` | int32 | код ответа; `-1`, когда ответа не было вовсе |
| `ttl` | uint32 | TTL ответа, секунды |
| `source` | string | глагол резолвера: `exchanged` / `cached` / `optimistic` / `refreshed` / `failed` |
| `failed` | bool | true на таймаут / SERVFAIL / отказ; неудачный запрос приходит таким же событием, как остальные |
| `error` | string | детали ошибки, когда `failed` |
| `answers` | repeated `DnsAnswer` | `{name, type (uint32), rdata, ttl (uint32)}` в проводном порядке; только при `includeAnswers` |
| `dnsServer` | string | какой транспорт (тег DNS-сервера) разрешил запрос |
| `dnsServerType` | string | тип этого сервера |
| `outbound` | repeated string | `detour` этого сервера, у группы следом её текущий узел; пусто на cached/optimistic и у сервера без `detour` |
| `processInfo` | `ProcessInfo` | привязка к приложению — пакет / uid |
| `dnsGroupPath` | repeated string | вложенность групп, изнутри наружу; пусто = группа не участвовала |
| `attempts` | repeated `DnsGroupAttempt` | хронология проб на момент ответа: `{server, serverType, outcome, rttMs (uint32)}` |
| `fanned` | bool | запрос ушёл нескольким участникам сразу (rescue / election / parallel) |
| `survival` | bool | ответ дал сервер с наименьшим числом ошибок, когда серверов без ошибок не было |

Словарь `DnsGroupAttempt.outcome`: `answered` \| `timeout` \| `network_error` \|
`servfail`. `answered` включает NXDOMAIN и пустые ответы: это валидные ответы,
а не ошибки.

**CNAME-цепочки берутся из `answers`.** Записи ответа идут в проводном порядке:
сначала CNAME-переходы, затем A/AAAA. Пройдите их по порядку, и цепочка
восстановится. Отдельного поля CNAME нет, и оно не нужно. Лаунчер делает это в
`core/services/dns_query.go` (см. `dnsTypeCNAME`).

**Пустой `outbound` — это состояние, а не баг.** Либо запрос не
покидал устройство, потому что ответ взят из кеша или оптимистичный, либо у DNS-сервера
нет `detour`; что именно, видно по `source`. Пустой `dnsGroupPath` так же означает, что
запрос не шёл через DNS-группу.

**`attempts` — снимок на момент ответа.** В нём нет участников, которые ответили уже
после возврата ответа. Полная картина — в `GetDNSGroups`.

## Вспомогательные RPC

| RPC | Зачем |
|---|---|
| `SubscribeStatus(interval) → stream Status` | память, горутины, `connectionsIn`/`connectionsOut`, трафик за тик и итоги — шапка профайлера |
| `GetStartedAt → StartedAt` | время старта ядра, для uptime; отрицательное, пока ядро не работает |
| `GetRules → RuleList` | **lx**: структурные правила со счётчиками срабатываний — раскрывает `Connection.rule` |
| `GetGroups → Groups` / `SubscribeGroups` | **lx** (`GetGroups`) / апстрим (стрим) — список групп: не больше 10 узлов на группу, без состояния проверки, штрафов и настроек |
| `GetGroup(tag) → Group` | **lx**: одна группа целиком — все узлы со штрафами, состояние проверки, настройки; пустой тег — `InvalidArgument`, неизвестный — `NotFound` |
| `GetOutbounds → OutboundList` | **lx**: теги outbound'ов, чтобы раскрывать элементы цепочки; состояние WG/AWG (`endpointState`); у Tailscale `up`/`down`/`disabled`/`failed` |
| `GetWireGuardStatus(tag) → WireGuardEndpointStatus` | **lx**: один WG/AWG-endpoint — состояние устройства и по каждому пиру последнее рукопожатие, адрес, трафик |
| `GetTailscaleStatus(endpointTag) → TailscaleEndpointStatus` | **lx**: один Tailscale-endpoint, свежий снимок: путь к каждому пиру (direct / peer relay / DERP), рукопожатие, предупреждения бэкенда |
| `GetMasqueStatus(tag) → MasqueEndpointStatus` | **lx**: один endpoint `masque-client` — поднят ли туннель, по какой версии HTTP и с какого времени, последние ошибки |
| `SubscribeTaildropInbox(endpointTag) → stream TaildropInbox` | апстрим; **lx**: у полученного файла `senderID` — stable node ID отправителя, пустой для файлов, лежавших до перезапуска ядра |
| `GetPool(GetPoolRequest) → PoolList` | **lx**: состояние ротации и self-heal балансируемой urltest-группы |
| `GetDNSGroups → DnsGroupList` | **lx**: полное состояние DNS-групп |
| `GetRunningConfig → RunningConfig` | **lx**: конфиг, на котором работает ядро |
| `GetEffectiveConfig → RunningConfig` | **lx**: тот же конфиг после lx-предобработки — хопы цепочек, переписанный `detour`, выровненный MTU, развёрнутый `lx.detour` |
| `GetOutboundConfig(tag) → OutboundConfig` | **lx**: один узел JSON-объектом `{tag, original, effective, changes}`; неизвестный тег — `NotFound` |
| `URLTestOutbound → delay` | **lx**: проба одного узла; результат не попадает в запись задержки в ядре |
| `GetURLViaOutbound → body` | **lx**: проба с возвратом тела ответа, заголовков и редиректов — какой exit-IP даёт этот узел |
| `StartConnectionTest(ConnectionTestRequest) → stream ConnectionTestProgress` | **lx**: проходит путь соединения по стадиям — DNS, правило, группа, узел, туннель, HTTP — через роутер или через один узел и называет стадию, на которой он оборвался |
| `MatchRoute(MatchRouteRequest) → MatchRouteResponse` | **lx**: какое правило маршрутизации сработает для описанного соединения, по какому набору и в какой узел оно уйдёт; соединения нет |
| `GetChainStatus(tag) → ChainState` | **lx**: состояние одного outbound'а `chain` — по позициям разрешённый узел, `transparent`, `disabled`, ошибки; счётчики дозвонов и ошибок |
| `SubscribeLog → stream Log` | лог ядра, не демона; лог демона отдаёт admin REST ([lxd-daemon.ru.md](lxd-daemon.ru.md)); **lx**: каждая строка приходит отдельными значениями, см. `Log.Message` ниже |

`Status.trafficAvailable` отличает «нулевой трафик» от «учёт трафика
недоступен». Когда там `false`, нули рисовать не нужно.

### Апстримные RPC состояния ядра и управления

Эти RPC пришли из апстрима и работают в любой сборке:

| RPC | Зачем |
|---|---|
| `GetVersion → Version` | версия ядра и API |
| `SubscribeServiceStatus → stream ServiceStatus` | состояние ядра и его смены; стрим переживает apply |
| `GetDefaultLogLevel`, `ClearLogs` | уровень лога из конфига; очистка строк, которые хранятся для новых подписчиков `SubscribeLog` |
| `GetClashModeStatus`, `SubscribeClashMode`, `SetClashMode` | список режимов Clash и текущий, его смены, переключение |
| `URLTest`, `SelectOutbound`, `SetGroupExpand` | запустить проверку группы, выбрать узел в селекторе, запомнить разворот группы в UI |
| `SubscribeOutbounds → stream OutboundList` | список outbound'ов и endpoint'ов с последней задержкой; состояния endpoint'ов в нём нет, его отдаёт только `GetOutbounds` |
| `StartNetworkQualityTest`, `StartSTUNTest` | скорость, задержка в покое и RPM; внешний адрес и тип NAT. В сборке с `with_lx_command` пустой `outboundTag` ведёт тест по правилам маршрутизации, а STUN-тест отдаёт свои этапы ([lx-observability.ru.md](lx-observability.ru.md#тесты)) |
| `GetDeprecatedWarnings`, `SubscribeNotifications` | предупреждения об устаревших опциях конфига, уведомления ядра |

### Справочник полей сообщений

Формы ответов вспомогательных RPC.

**`Log`** (`SubscribeLog`): `messages` (repeated `Log.Message`), `reset` (bool: убрать
показанные до этого строки) и `defaultLevel` (уровень, заданный в конфиге; заполнен в
первом кадре, вместе с `reset` и при смене уровня).

**`Log.Message`** (`SubscribeLog`) — одна строка лога отдельными значениями
([строка лога объектом](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md#как-подключиться),
там же примеры кода):

| Поле | Тип | Смысл |
|---|---|---|
| `level` | enum | уровень |
| `message` | string | только текст, без цветов и префиксов |
| `timeUnixMilli` | int64 | когда строка записана, мс |
| `tag` | string | часть ядра, которая её записала (`dns`, `outbound/vless[proxy-1]`); бывает пустой |
| `connectionID` | uint32 | номер соединения; 0 = строка не о соединении |
| `connectionStartUnixMilli` | int64 | когда это соединение началось, мс; 0, если его нет |
| `sinceStartMilli` | int64 | от старта ядра до строки, мс; 0 у строки, которая пришла не через лог ядра |

Ядро старее заполняет только `level` и `message`, и в `message` тогда вся строка
с кодами цвета терминала: `timeUnixMilli` равно 0, показывайте её как одну строку.
На линии 1.14 поля приходят только на запрос с `structured` = 100; 1.15 этот
признак пропускает.

**`Status`** (`SubscribeStatus`) — шапка профайлера:

| Поле | Тип | Смысл |
|---|---|---|
| `memory` | uint64 | резидентная память процесса ядра, байты |
| `memoryRuntime` | uint64 | **lx**: память, которую держит рантайм Go, байты; её ограничивает лимит памяти Go |
| `goroutines` | int32 | число живых горутин |
| `connectionsIn` / `connectionsOut` | int32 | активные in / out соединения |
| `trafficAvailable` | bool | false = учёт выключен; байтовые поля нулями не рисовать |
| `uplink` / `downlink` | int64 | байты с прошлого кадра; равны байт/с только при интервале 1 с. В кадре после остановки или перезапуска ядра отрицательные, потому что итоги считаются заново: показывайте `0` |
| `uplinkTotal` / `downlinkTotal` | int64 | байты с момента старта ядра |

**`ServiceStatus`** (`SubscribeServiceStatus`): enum `status`
`IDLE|STARTING|STARTED|STOPPING|FATAL` плюс `errorMessage` (заполнен на `FATAL`).
**`Version`** (`GetVersion`): `version` (string), `apiVersion` (int32).
**`StartedAt`** (`GetStartedAt`): `startedAt` (int64, Unix мс).

**`Rule`** (`GetRules` → `RuleList.rules`) — **lx**. Сначала идут route-правила, затем
DNS-правила; последняя запись каждого списка — его финал:

| Поле | Тип | Смысл |
|---|---|---|
| `type` | string | `default`, `logical` или `final` у последней записи |
| `payload` | string | условия текстом; у `final` — тег outbound'а или DNS-сервера |
| `action` | string | что делает правило |
| `isDNS` | bool | `false` — `route.rules`, `true` — `dns.rules` |
| `index` | int32 | позиция в этом списке работающего конфига; у `final` — число правил |
| `matchCount` | uint64 | срабатывания с момента старта ядра |
| `upload` / `download` | int64 | байты соединений, которым правило выбрало маршрут, закрытых и открытых; `0` у DNS-правил |

**`Group`** / **`GroupItem`** (`GetGroups` / `SubscribeGroups` / `GetGroup`):

`GetGroups` и каждый кадр `SubscribeGroups` несут список: в группе не больше 10
узлов (сначала `selected`, затем `selected_udp`, если он другой, затем остальные по
порядку конфига), `items_total` и `pool_size`. Поля с пометкой *только GetGroup* там
пустые. `GetGroup(tag)` отдаёт тот же `Group` со всеми узлами по порядку конфига и
всеми полями; клиент опрашивает его, пока открыты свойства группы. Лимит действует
и на селекторы. С `v1.14.8-lx.51` и `v1.15.0-lx.1-rc.2`.

| Поле | Тип | Смысл |
|---|---|---|
| `Group.tag`, `Group.type` | string | тег группы и её вид (`selector` / `urltest`) |
| `Group.selectable` | bool | применим ли `SelectOutbound` |
| `Group.selected` | string | текущий узел; для `balancer` — только подсказка, ротацию читайте в `GetPool` |
| `Group.isExpand` | bool | состояние разворота в UI |
| `Group.mode` | string | **lx**: `fastest` / `balancer` / `failover`; пусто для не-urltest групп |
| `Group.selected_udp` | string | **lx** (`with_lx_command`): узел для UDP; заполняется только в `fastest` и только когда отличается от `selected` |
| `Group.tolerance` | int32 | **lx** (`with_lx_command`), *только GetGroup*: порог переключения в мс; `0` вне `fastest` и при удержании узла |
| `Group.hold` | bool | **lx** (`with_lx_command`), *только GetGroup*: группа удерживает узел (`fastest` с `tolerance: false`) |
| `Group.interval_seconds` | int64 | **lx** (`with_lx_command`), *только GetGroup*: период проверки; за него же штрафы делятся пополам |
| `Group.check_running` | bool | **lx** (`with_lx_command`), *только GetGroup*: проверка группы идёт сейчас |
| `Group.check_forced` | bool | **lx** (`with_lx_command`), *только GetGroup*: идущая проверка — принудительная |
| `Group.check_urgent` | bool | **lx** (`with_lx_command`), *только GetGroup*: в идущей проверке было срочное переключение с узла без записи задержки |
| `Group.last_check_time` | int64 | **lx** (`with_lx_command`), *только GetGroup*: конец последней проверки, Unix-секунды; `0` — ещё не было. В `fastest` — проверки всех узлов; в удержании — её же или плановой проверки удерживаемых узлов, что кончилось позже (с `lx.52` и `v1.15.0-lx.1-rc.2`; раньше только проверки всех узлов); в `failover` и балансере — их плановой или принудительной проверки (с `v1.14.8-lx.51` и `v1.15.0-lx.1-rc.2`; раньше только принудительной) |
| `Group.items` | repeated `GroupItem` | узлы-участники; в списке не больше 10 |
| `Group.items_total` | int32 | **lx** (`with_lx_command`): сколько узлов в группе |
| `Group.pool_size` | int32 | **lx** (`with_lx_command`): `balancer` — сколько узлов сейчас в пуле ротации (состав — `GetPool`); `0` в остальных режимах |
| `GroupItem.tag`, `GroupItem.type` | string | тег и тип узла |
| `GroupItem.urlTestTime` | int64 | Unix-секунды последней пробы |
| `GroupItem.urlTestDelay` | int32 | задержка последней пробы в мс; `0` = мёртв / не измерен |
| `GroupItem.penalties` | int32 | **lx** (`with_lx_command`), *только GetGroup*: штрафы узла в этой группе с учётом половинения; `0` вне `fastest`. С `3` узел плохой и стоит ниже хороших ([lx-urltest.ru.md §2](lx-urltest.ru.md#ошибки-соединений-и-штрафы)) |
| `GroupItem.endpointState` | string | **lx**, только `GetOutbounds`: WG/AWG — `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled`; Tailscale — `up`, `down`, `disabled`, `failed`; у остальных типов, включая `masque-client`, пусто |
| `GroupItem.idleSinceSeconds` | int64 | **lx**, только `GetOutbounds`: секунды с последнего дозвона через endpoint |

**`PoolSlot`** (`GetPool` → `PoolList.slots`) — **lx**:

| Поле | Тип | Смысл |
|---|---|---|
| `slot` | uint32 | фиксированный индекс слота в ротации |
| `tag` | string | узел, сейчас стоящий в этом слоте |
| `delay` | uint32 | результат последнего теста в мс; `0` = мёртв / не измерен (живой узел сервер прижимает к ≥ 1) |
| `quarantined` | bool | узел выведен из ротации, потому что отказывает чаще соседей; до следующей плановой или ручной проверки либо смены сети |
| `connections`, `confirmedFailures` | uint32 | соединения и подтверждённые отказы узла в этом слоте; оба делятся пополам, когда `connections` доходит до 256 |

`PoolList` несёт и состояние группы: `shiftedKeys` — ключи, сдвинутые со своего
слота, `markedKeys` — ключи с пометкой «проблема адреса», `frozen` и `frozenSeconds` —
самовосстановление пока не делает выводов после пробуждения или смены сети
([самовосстановление пула](lx-urltest.ru.md#самовосстановление-пула)).

Не-`balancer` группа и неизвестный тег возвращают пустой список `slots`: «пула тут
нет», а не ошибка.

**`WireGuardEndpointStatus`** (`GetWireGuardStatus`) — **lx**: `endpointTag`,
`endpointState` и `idleSinceSeconds`, как в `GroupItem`, и `peers` в порядке конфига;
список пуст, пока устройства нет. Вызов не собирает и не будит устройство.
Неизвестный тег — `NotFound`, endpoint другого типа — `InvalidArgument`.

| Поле `PeerStatus` | Тип | Смысл |
|---|---|---|
| `publicKey` | string | base64, как `public_key` в конфиге |
| `endpoint` | string | последний известный `ip:port` пира; пусто, пока неизвестен |
| `lastHandshakeUnix` | int64 | Unix-секунды последнего рукопожатия; `0` = ещё не было или endpoint проспал срок сессии (180 с) |
| `rxBytes`, `txBytes` | int64 | байты с момента сборки устройства, со служебным трафиком |
| `sessionRxBytes`, `sessionTxBytes` | int64 | байты с начала текущей сессии: сборки, пробуждения или включения |

**`MasqueEndpointStatus`** (`GetMasqueStatus`) — **lx**: туннель одного endpoint'а
`masque-client`, в том числе WARP. Вызов не открывает и не будит туннель. Неизвестный тег —
`NotFound`, endpoint другого типа — `InvalidArgument`, ядро не запущено — `FailedPrecondition`.

| Поле | Тип | Смысл |
|---|---|---|
| `endpointTag` | string | тег из конфига |
| `state` | string | `connecting` — идёт попытка; `up` — туннель открыт; `down` — последняя попытка не удалась или открытый туннель оборвался, следующая ждёт паузы (от 1 секунды до минуты); `asleep` — приостановлен, пока им не пользуются, следующее обращение его откроет |
| `transport` | string | `h3`, `h2` или `h1`: версия HTTP, по которой идёт туннель; пусто, если не `up` |
| `connectedSinceUnix` | int64 | Unix-секунды открытия текущего туннеля; `0`, если не `up` |
| `lastError`, `lastErrorUnix` | string, int64 | последняя неудачная попытка или обрыв открытого туннеля; пусто и `0` = не было |
| `http3Error`, `http3ErrorUnix` | string, int64 | почему HTTP/3 в последний раз уступил HTTP/2; пусто и `0` = не уступал |
| `handshakeDetour` | string | тег узла, через который открыт текущий туннель ([`handshake.detour`](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour)); пусто без ключа и вне `up` |
| `handshakeDetourUDP` | string | последнее открытие по UDP этого узла: пусто — не пробовали, `ok` — сервер открыл туннель, `failed` — не вышло: сервер туннель не открыл, либо после перехода на прямую линию не было ответа и узел пошёл через временный туннель |
| `handshakeDetourTunnel` | string | последнее открытие через временный туннель по HTTP/2: пусто — не открывали, `failed` — не открылся он сам, `open` — открылся, но сервер через него туннель не открыл, `ok` — открыл |
| `handshakeDetourMoved` | bool | соединение перешло на прямую линию |
| `handshakeDetourFailure` | string | код причины, по которой последнее открытие не удалось (ниже); пусто, пока оно идёт, после удачного и без ключа |
| `handshakeDetourStage` | string | шаг открытия, которое идёт сейчас (ниже); пусто, когда открытие не идёт |

| `handshakeDetourStage` | Что происходит |
|---|---|
| `udp` | рукопожатие с сервером по UDP узла из `handshake.detour` |
| `tunnel` | открывается временный туннель по HTTP/2 или идёт рукопожатие через него |
| `moving` | соединение переходит на прямую линию и проверяет её; без ответа этот шаг длится 5 с |
| пусто | открытие не идёт: оно закончилось удачей или ошибкой, путь ещё не выбран, ключа нет |

Открытие, которое перешло с UDP на временный туннель, проходит `udp`, `moving`, `tunnel` и снова `moving`; `state` всё это время —
`connecting`.

Четыре поля перед `handshakeDetourStage` держатся до следующего открытия. Пока `state` — `connecting`, они относятся только к открытию,
которое идёт, и пусты до его начала. `failed` в `handshakeDetourUDP` рядом с `ok` в
`handshakeDetourTunnel` значит, что UDP не сработал и туннель поднялся запасным путём.

| `handshakeDetourFailure` | Что случилось |
|---|---|
| `helper` | через узел из `handshake.detour` не открылось ничего: скорее всего, он недоступен |
| `no_udp` | `handshake.mode` — `h3`, а узел UDP не переносит или его UDP не сработал |
| `server_no_http2` | на все попытки временного туннеля ответил другой сервер: адрес, возможно, не принимает WARP по HTTP/2 |
| `server_no_http3` | временный туннель открылся, но внутри него сервер не ответил или ответил другой: адрес, возможно, не принимает WARP по HTTP/3 |
| `handshake` | сервер не открыл туннель по другой причине, например отказал в регистрации |
| `direct_line` | соединение не перешло на прямую линию: чаще всего она не пропускает UDP до сервера. Текст с `over UDP: no answer; temporary tunnel: no answer` значит, что ответа не было после обоих путей |

Успешная попытка ошибки не стирает: ошибка старше `connectedSinceUnix` уже в прошлом. Если
туннель поднялся по HTTP/2, потому что HTTP/3 не прошёл, причина лежит в `http3Error`, а не
в `lastError`. `up` говорит, что туннель открыт, но не что по нему идёт трафик: на это
отвечает `URLTestOutbound`. Счётчиков трафика нет.

Переподключение после смены сети и сон ошибкой не считаются: `lastError` они не меняют. Если
HTTP/3 промолчал 3 секунды и туннель поднялся по HTTP/2, в `http3Error` стоит
`HTTP/3 unavailable: no answer in 3s`. Если WARP не принял регистрацию, `lastError` начинается с
`WARP refused the registration` (с `handshake.detour` — после тега jump-сервера):
[что делать](masque-explained.ru.md#9-типовые-сбои).

Потока у вызова нет. Спрашивайте его, когда открыта карточка узла и когда замер узла не удался:
при `connecting` туннель ещё поднимается, и замер стоит повторить, при `down` причина уже в
`lastError`.

**`TailscaleEndpointStatus`** (`GetTailscaleStatus`) — апстримное сообщение из
`SubscribeTailscaleStatus`; форк добавляет `health` — сообщения сервера
управления, непригодный exit node, непройденная или невозможная проверка Tailnet Lock; пусто, когда всё в порядке, —
и поля `TailscalePeer`. Отвергнутый auth key виден в `health` строкой `auth key rejected: …`, состояние — `NeedsLogin`.

| Поле | Тип | Смысл |
|---|---|---|
| `path` | enum | путь к пиру сейчас: `NONE`, `DIRECT`, `PEER_RELAY`, `DERP` (с префиксом `TAILSCALE_PEER_PATH_`) |
| `endpoint` | string | `ip:port` прямого пути; иначе пусто |
| `peerRelay` | string | `ip:port:vni` peer relay; иначе пусто |
| `derpRegionCode` | string | домашний DERP-регион пира, заполнен и при прямом пути |
| `lastHandshake` | int64 | Unix-секунды последнего рукопожатия WireGuard; `0` = ещё не было |

**`ChainState`** (`GetChainStatus`) — **lx**: `tag`, `dials` и `errors` всей цепочки и
`positions` в порядке прохождения пакета: `tag`, `isGroup`, `now` (узел, в который
позиция разрешается), `transparent` (`direct`, который передаёт дозвон хопу ниже),
`disabled`, `errors`.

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

**`URLTestOutbound`** (**lx**) — запрос `{outboundTag, link, timeout}`, ответ
`{delay (uint32, мс), error}`. `timeout` — в миллисекундах; `0` = без
дополнительного дедлайна (ограничено только вызовом). Судите об исходе по `error`: при
пустом `error` задержка `0` — это успех быстрее 1 мс. Неизвестный тег тоже приходит в
`error`. Проба не
пишет и не стирает запись задержки в ядре: задержка приходит только в этом ответе, в
`SubscribeGroups` и `SubscribeOutbounds` она не появляется, а неудачная проба не меняет живость
узла для групп.

`URLTestOutbound` и `GetURLViaOutbound` будят узел, который спит по `on_demand`, и ждут туннель, который
ещё не поднят, — и у самого узла, и у узлов в его `detour`; после вызова узел снова засыпает. Ожидание не входит
в `delay` и `elapsedMs`, но входит в `timeout`; при `timeout` `0` оно не дольше 15 секунд. Если туннель
не поднялся, в `error` придёт `endpoint is not ready yet: <причина>`. Узел, который выключен, получил
окончательный отказ или ждёт входа, отвечает сразу. Так же, не дольше 15 секунд, до своего начала ждут
`URLTest` с тегом узла, `StartNetworkQualityTest` и `StartSTUNTest` с тегом.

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
| `remoteAddr` | string | адрес, на который ушёл последний запрос, как его набрал узел; пусто, если узел его не сообщает. Это не exit-IP узла, его называет тело ответа |
| `elapsedMs` | uint32 | весь обмен, вместе с редиректами и телом |
| `error` | string | заполнен, когда запрос не завершился (неизвестный тег, сбой дозвона или TLS, таймаут); код вроде 403 — результат, а не ошибка |
| `responseHeaders` | repeated `{key, value}` | заголовки итогового ответа |
| `headersTruncated` | bool | заголовки не поместились в 16 KiB, бюджет один на все ответы; первыми отбрасываются заголовки редиректов |
| `redirects` | repeated `GetURLRedirect` | редиректы до итогового ответа: `link`, `httpStatus`, `location`, `remoteAddr`, `responseHeaders`; не больше 10 |

Метод запроса всегда `GET`.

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

**`MatchRoute`** (**lx**) — какое правило маршрутизации запущенное ядро применит к
соединению, которое вы описали. Само соединение не открывается
([MatchRoute: какое правило сработает](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md#37-matchroute-какое-правило-сработает)).

| Поле запроса | Тип | Смысл |
|---|---|---|
| `target` | string | единственное обязательное: домен, адрес, `host:port` или URL; национальные буквы переводятся |
| `network`, `port` | string, uint32 | `tcp` (по умолчанию) / `udp`; `0` — порт из `target`, иначе 443 |
| `appDNS` | bool | сначала спросить DNS, как приложение, и подобрать правило для полученного адреса |
| `domain` | string | имя соединения, когда `target` — адрес |
| `protocol`, `client` | string | то, что нашёл бы сниффер: `quic`, `chromium`; сниффер тогда не работает. Известны с первого правила, а настоящее соединение узнаёт их на правиле `sniff`: задавайте, только когда нужно. Чтобы проверить сайт по QUIC, задайте `network` = `udp` и `protocol` = `quic` |
| `source` | `ConnectionTestSource` | как в `StartConnectionTest` |
| `sourcePort`, `sourceHostname`, `user` | uint32, string, string | порт источника, имя устройства, системный пользователь программы |

> [!IMPORTANT]
> Для программ за TUN ставьте `appDNS = true`: они подключаются к адресу, и к ним применяются правила
> и наборы по адресам. Без него ответ верен для соединения, которое приходит с доменом: через
> прокси-inbound или с fakeip.

Откуда каждое условие правила берёт значение:

| Условие правила | Откуда берётся |
|---|---|
| `domain`, `domain_suffix`, `domain_keyword`, `domain_regex` | `target`; `domain`, если цель — адрес |
| `ip_cidr`, `ip_is_private`, `ip_version` | адрес из `target` либо найденный через `appDNS` или правилом `resolve` |
| `port`, `port_range` | `port`, иначе порт из `target`, иначе 443 |
| `network` | `network` |
| `protocol`, `client` | `protocol`, `client`; без них — сниффер, если сработало правило `sniff` |
| `inbound`, `auth_user` | `source.inbound`, `source.authUser` |
| `source_ip_cidr`, `source_ip_is_private` | `source.sourceIP`, иначе 127.0.0.1 |
| `source_port`, `source_port_range` | `sourcePort`, иначе случайный |
| `source_mac_address`, `source_hostname` | `source.sourceMAC`, `sourceHostname`, иначе таблица соседей по адресу источника |
| `process_name`, `process_path`, `process_path_regex` | `source.processPath` |
| `package_name`, `package_name_regex` | `source.packageName` |
| `user_id`, `user` | `source.uid` (на Android — и по пакету), `user`; `user` = `root` — это и `user_id` 0 |
| `rule_set` | те же значения, по условиям внутри набора |
| `clash_mode`, `network_type`, `network_is_expensive`, `network_is_constrained`, `wifi_ssid`, `wifi_bssid`, `gateway_mac_address`, `interface_address`, `network_interface_address`, `default_interface_address`, `dns_server_address`, `dns_search_domain`, `preferred_by` | состояние ядра и устройства в эту минуту; задать нельзя |

| Поле ответа | Тип | Смысл |
|---|---|---|
| `error` | string | неверный запрос или отказ до первого правила, например адрес fakeip без записи (`ruleIndex` равен -1, `rule` пуст), либо причина, по которой ядро отказало бы соединению на правиле `rule`. `reject` — не ошибка |
| `ruleIndex`, `rule` | int32, string | место в `route.rules` с нуля, как `Rule.index`, и текст правила; -1 и `final`, если ни одно не сработало |
| `action` | string | `route`, `bypass`, `reject`, `hijack-dns` |
| `outbound`, `chain` | string, repeated string | что назвало правило и путь от него через группы до текущего узла |
| `ruleSet` | string | набор, по которому сработало правило; пусто, если оно сработало по собственному условию |
| `ruleSets` | repeated string | все наборы конфига, где лежит цель. Набор, который не использует ни одно правило, ядро выгружает, в списке его не бывает |
| `addresses` | repeated string | что вернул DNS, для `appDNS` или правила `resolve` |
| `dnsServer`, `dnsRule`, `dnsError` | string | запрос `appDNS`: кто ответил, по какому правилу DNS, почему нет адреса |
| `notEvaluated` | repeated `{ruleIndex, rule, reason}` | правила до сработавшего включительно, исход которых зависит от неизвестного, например от адреса домена |

Ответ на `video.test` (`ruleIndex`, равный 0, не печатается):

```json
{
  "rule": "rule_set=[ads video]",
  "action": "route",
  "outbound": "proxy",
  "chain": ["proxy", "inner", "node"],
  "ruleSet": "video",
  "ruleSets": ["video", "wide", "dns-only"]
}
```

Проверка не попадает в счётчики правил и ничего не меняет в группах. `appDNS` и правило
`resolve` спрашивают DNS на самом деле.

**`RunningConfig`** (`GetRunningConfig`, **lx**): единственное поле `content`
(string) — каноническая сериализация опций, из которых ядро собралось
(post-override). Она не совпадает байт-в-байт с текстом профиля, который прислал
клиент: отличаются порядок полей, `omitempty`, `[]`→`null`. Сравнивайте
семантически, а не текстово. `GetEffectiveConfig` отдаёт то же сообщение с
конфигом после lx-предобработки, в той же каноничной форме.

**`OutboundConfig`** (`GetOutboundConfig`, **lx**): единственное поле `content`
(string) — JSON-объект `{tag, original, effective, changes}`. `original` — узел
как в `GetRunningConfig`, `effective` — как в `GetEffectiveConfig`; у хопа цепочки
есть только `effective`. `changes` — список `{field, from, to, by}` в порядке
применения, применённый к `original`, он даёт `effective`; поля — в
[lx-observability.ru.md](lx-observability.ru.md).

## Что форк меняет в апстримном API

Отличия этой плоскости от апстримного sing-box: добавленные RPC, добавленные поля и
изменённое поведение.

### Добавлено

Восемнадцать RPC наблюдаемости за `with_lx_command`, в апстриме их нет:

| RPC | Зачем |
|---|---|
| `SubscribeDNSQueries` | структурный DNS-стрим вместе с ошибками; заменяет разбор лога |
| `GetRules` | таблица правил, чтобы раскрывать `Connection.rule` |
| `GetGroups`, `GetOutbounds` | разовое чтение там, где апстрим даёт только стримы |
| `GetGroup` | одна группа целиком, для её свойств: то, чего нет в списке |
| `GetWireGuardStatus`, `GetTailscaleStatus`, `GetMasqueStatus` | статус одного endpoint'а по запросу; `GetOutbounds` остаётся списком узлов |
| `GetPool` | состояние ротации балансируемой urltest-группы |
| `GetDNSGroups` | состояние DNS-групп |
| `GetRunningConfig` | действующий конфиг |
| `GetEffectiveConfig`, `GetOutboundConfig` | конфиг как собран после lx-предобработки и что изменилось в каждом узле |
| `URLTestOutbound` | проба одного узла с возвратом задержки |
| `GetURLViaOutbound` | проба одного узла с возвратом тела ответа |
| `StartConnectionTest` | путь соединения по стадиям и стадия, на которой он оборвался |
| `MatchRoute` | правило и набор для сайта, ответ запущенного ядра |
| `GetChainStatus` | состояние одного outbound'а `chain` по тегу |

### Расширено

Апстримные сообщения, в которые форк добавляет поля. Эти поля — обычные
proto-дополнения: апстримные клиенты их игнорируют, форковые получают больше.

| Сообщение | Поле | Зачем |
|---|---|---|
| `Connection` | `detourList` | хвост транспортного detour'а, которого нет в `chainList` |
| `Status` | `memoryRuntime` | память рантайма Go отдельно от резидентной памяти процесса |
| `Log.Message` | `timeUnixMilli`, `tag`, `connectionID`, `connectionStartUnixMilli`, `sinceStartMilli` | строка лога отдельными значениями |
| `SubscribeConnectionsRequest`, `ConnectionEvents`, `Connection` | `includeRefused`, `refusedIncluded`, `refused` | отказанные соединения и DNS-запросы, по запросу клиента; сборка с `with_lx_command` |
| `GroupItem` | `endpointState`, `idleSinceSeconds` | состояние WG/AWG- или Tailscale-endpoint'а в `GetOutbounds` |
| `TailscaleEndpointStatus`, `TailscalePeer` | `health`; `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake` | предупреждения бэкенда и путь к каждому пиру |
| `TaildropFile` | `senderID` | stable node ID отправителя |
| `STUNTestProgress` | `stage`, `routed`, `rootCause`, `stagesTruncated` | этапы STUN-теста, который идёт по правилам; сборка с `with_lx_command` |
| `Group` | `mode` | `fastest` / `balancer` / `failover`; для не-urltest групп пусто, поэтому поле заодно показывает, балансируется ли группа, без вызова `GetPool`, который есть не в каждой сборке |
| `Group` | `selected_udp` | узел для UDP группы `fastest`, когда он отличается от `selected`; иначе и вне `fastest` пусто; сборка с `with_lx_command` |
| `Group` | `tolerance`, `hold`, `interval_seconds` | настройки группы, которые нужны интерфейсу, чтобы объяснить выбор: порог, удержание, период проверки; сборка с `with_lx_command` |
| `Group` | `check_running`, `check_forced`, `check_urgent`, `last_check_time` | состояние проверки группы: идёт ли, принудительная ли, было ли срочное переключение, когда кончилась последняя проверка; сборка с `with_lx_command`. С `v1.14.8-lx.51` и `v1.15.0-lx.1-rc.2` только в `GetGroup` |
| `Group` | `items_total`, `pool_size` | сколько узлов в группе, раз список несёт не больше 10; размер пула ротации балансера; сборка с `with_lx_command` |
| `GroupItem` | `penalties` | штрафы узла в группе `fastest` с учётом половинения; `0` вне `fastest`; сборка с `with_lx_command`. С `v1.14.8-lx.51` и `v1.15.0-lx.1-rc.2` только в `GetGroup` |

### Изменено

Тот же проводной контракт, другое поведение.

| Что | Изменение |
|---|---|
| `interval` у `SubscribeStatus` и `SubscribeConnections` | прижимается к полу в 200 мс, положительное значение — с предупреждением, в котором названа единица; апстрим берёт любое значение |
| `SubscribeLog` | в `message` только текст; апстрим шлёт готовую строку с кодами цвета |
| `Group.selected` | при `mode: balancer` единственного текущего узла нет. Поле несёт последний узел, который выбрал балансировщик; считайте это подсказкой, а состояние ротации читайте в `GetPool` |
| `GetGroups` / `SubscribeGroups` | с `v1.14.8-lx.51` и `v1.15.0-lx.1-rc.2` не больше 10 узлов на группу, выбранный первым; `tolerance`, `hold`, `interval_seconds`, состояние проверки и штрафы не заполняются, их читают из `GetGroup`. Только в сборке с `with_lx_command`: без неё `GetGroup` нет и список остаётся полным. Группы без узлов тоже отдаются; апстрим их пропускает |

## Удалённую машину профилируют только через gRPC

Удалённая lxd-машина отдаёт наружу только эту gRPC-плоскость. Её Clash API
недостижим, а `sing-box.log` лежит на файловой системе, к которой у вас нет
доступа. Вызовы ниже заменяют и то, и другое.

```
один раз после STARTED:
  GetRules            → таблица правил, чтобы раскрывать Connection.rule
  GetOutbounds        → таблица тегов, чтобы раскрывать цепочки
  GetStartedAt        → база отсчёта uptime

стримы, держатся открытыми:
  SubscribeServiceStatus{}                             → состояние ядра: когда переоткрыть остальные
  SubscribeConnections{interval: int64(time.Second)}   → таблица соединений
  SubscribeDNSQueries{includeAnswers: true}            → DNS + CNAME-цепочки
  SubscribeStatus{interval: int64(time.Second)}        → итоги, горутины, память

по требованию:
  CloseConnection{id}                                  → убить одно соединение
  GetURLViaOutbound{outboundTag, link}                 → что видит этот узел
```

Четыре правила клиента:

1. Держите таблицу по ключу `id`. `NEW` вставляет или заменяет строку, `UPDATE`
   прибавляет дельты к накопленным итогам (объекта соединения в событии нет),
   `CLOSED` удаляет.
2. По `reset` и по любому завершению стрима очищайте таблицу.
3. Отличайте «данных ещё нет» от «соединений нет». Пустая таблица до первого
   кадра не означает пустую машину. Если рисовать её нулём, график падает в ноль
   на каждом переподключении. Лаунчер отслеживает это флагом `live` в `ConnTracker`.
4. Шлите интервалы как `int64(time.Second)`, а не `1000`.

Рабочий клиент такой формы есть в лаунчере:
`internal/traffic/grpc_tracker.go` (таблица),
`core/services/lxd_remote_transport.go` (удалённый стрим),
`core/services/dns_query.go` (разбор DNS).

## Источники

- [`daemon/started_service.proto`](../daemon/started_service.proto) — контракт
- [`daemon/started_service.go`](../daemon/started_service.go) — построение дельт:
  `SubscribeConnections`, `applyConnectionEvent`, `buildTrafficUpdates`
- [lxd-daemon.ru.md](lxd-daemon.ru.md) — транспорт, mTLS, admin REST
- [наблюдаемость lxd](../SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.ru.md) — профилирование
  самого процесса демона (REST, не gRPC)
