# sing-box-lx — наблюдаемость: расширения CommandClient

> 🌐 English version: **[lx-observability.md](lx-observability.md)** · Фича: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

Это справочник методов, которые форк добавляет в `CommandClient` из libbox — нативный gRPC-канал
управления для приложений. Через них приложение читает состояние работающего ядра: группы, правила,
DNS-запросы, endpoint'ы, конфиг. Их вызывает LxBox. Ключей в конфиге sing-box у них нет.

Методы работают в сборке с `with_lx_command`; этот тег есть в десктопных бинарях и в AAR. Ядро без него
отвечает `Unimplemented`, апстримный набор команд при этом работает как обычно.

> 📖 Те же вызовы через gRPC, с каждым полем сообщений, — в
> [lxd-grpc-api.ru.md](lxd-grpc-api.ru.md).

## Оглавление

- [Узлы и группы](#узлы-и-группы)
- [Правила и DNS](#правила-и-dns)
- [Конфиг работающего ядра](#конфиг-работающего-ядра)
- [Endpoint'ы и цепочки](#endpointы-и-цепочки)
- [Тесты](#тесты)
- [Потоки событий](#потоки-событий)
- [Функции вне `CommandClient`](#функции-вне-commandclient)
- [Из командной строки](#из-командной-строки)

---

## Узлы и группы

- **`URLTestOutbound(tag, link, timeout)`** — измеряет задержку одного outbound или endpoint'а по
  требованию, вне плановой проверки группы. Результат приходит только в ответе: в запись задержки в
  ядре он не попадает, живость узла для групп не меняет и в потоке групп не появляется
  ([lx-urltest.ru.md §5](lx-urltest.ru.md#5-как-группа-проверяет-узлы)). Узел, чей туннель ещё поднимается,
  сразу отвечает ошибкой `endpoint is not ready yet`: замер туннель не ждёт.
- **`GetURLViaOutbound(tag, link, timeout, maxBytes, headers)`** — отправляет HTTP GET через один узел
  и отдаёт ответ: статус, заголовки, редиректы, тело. Так видно, какой выходной IP или страну даёт
  узел. Тело обрезается по `maxBytes`: `0` — это 256 КиБ, потолок — 1 МиБ
  ([HTTP-запрос через узел](../SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.ru.md)).
- **`GetGroups()`** — отдаёт снимок outbound-групп; те же данные пушит поток групп. Список лёгкий: не
  больше 10 узлов на группу, сначала выбранные, дальше порядок конфига, плюс `ItemsTotal` и `PoolSize`.
  Группа `fastest`, у которой узел для UDP отличается от выбранного, отдаёт его в `SelectedUDP`; иначе
  поле пусто. Состояния проверки, настроек и штрафов в этом списке нет: их поля пусты у любой группы, а
  не только у группы без штрафов. За ними идут в `GetGroup`.
- **`GetGroup(tag)`** — отдаёт одну группу целиком: все узлы в порядке конфига со штрафами, состояние
  проверки и настройки. Пустой тег, неизвестный тег и незапущенное ядро возвращают ошибку.
- **`GetOutbounds()`** — отдаёт плоский список outbound и endpoint'ов, в том числе тех, что не входят ни
  в одну группу. У endpoint'а ещё есть `EndpointState` и `IdleSinceSeconds`, см.
  [Endpoint'ы и цепочки](#endpointы-и-цепочки).
- **`GetPool(groupTag)`** — отдаёт пул группы `balancer` по слотам: узел, его задержка, `Quarantined`,
  `Connections` и `ConfirmedFailures`. Для другой группы список пуст.
- **`GetPoolState(groupTag)`** — отдаёт те же слоты и состояние группы: `ShiftedKeys`, `MarkedKeys`,
  `Frozen` и `FrozenSeconds` ([самовосстановление пула](lx-urltest.ru.md#самовосстановление-пула)).

## Правила и DNS

**`GetRules()`** отдаёт снимок правил маршрутизации и DNS-правил. В каждой записи есть:

| Поле | Значение |
|---|---|
| `Index` | позиция в `route.rules` или `dns.rules` работающего конфига |
| `MatchCount` | сколько раз правило сработало с момента старта ядра; нули тоже отдаются, перезагрузка конфига начинает счёт заново |
| `Upload`, `Download` | только у правил маршрутизации: байты соединений, которым правило выбрало маршрут, закрытых и открытых |

Последняя запись каждого списка — финал: `Type` равен `final`, `Index` — число правил, `Payload` —
outbound или DNS-сервер финала. Туда считаются соединения и запросы, не совпавшие ни с одним правилом.
Поток, судьбу которого решил ранний матчинг TUN, считается один раз, за решившим правилом, в том числе
с очередью `auto_redirect`. Проверки соединения не считаются
([счётчики срабатываний правил](../SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.ru.md)).

**`GetDNSGroups()`** отдаёт живое состояние каждого DNS-сервера типа `group`
([lx-dns-group.ru.md](lx-dns-group.ru.md)). По каждому участнику: `Clean`, `LiveErrors`,
`LastErrorAgeMs` (`-1` — ошибок нет), `LiveWins`, `Current` и `LastRTTMs`.

**`ClearDNSCache()`** очищает DNS-кеш работающего ядра, как `/cache/dns/flush` у Clash API. FakeIP не
трогает.

## Конфиг работающего ядра

- **`GetRunningConfig()`** — отдаёт JSON options, из которых построено работающее ядро, после override
  приложения. Сравнивайте его со своим профилем по смыслу, а не как текст: порядок полей другой,
  дефолты выброшены.
- **`GetEffectiveConfig()`** — отдаёт тот же конфиг после обработки форка: хопы цепочек (тип
  `chain-hop`) добавлены, `detour` узлов на позициях цепочек переписан, MTU выровнен, `lx.detour`
  записан развёрнутым ([цепочка как перезапись `detour`](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)).
  Он для чтения: короткие записи в нём раскрыты, и обратно он не загружается. Для загрузки берите
  `GetRunningConfig`.
- **`GetOutboundConfig(tag)`** — отдаёт один outbound, endpoint, группу или хоп цепочки JSON-объектом
  `{tag, original, effective, changes}`. Неизвестный тег — ошибка, в gRPC `NotFound`.

Результат всех трёх — объект, JSON лежит в его `Content()`.

В `GetOutboundConfig` поле `original` — узел как в `GetRunningConfig`, `effective` — как в
`GetEffectiveConfig`; у хопа цепочки есть только `effective`. Значения приведены как есть,
вместе с ключами и паролями узла. Изменения идут в порядке применения: `chain`, `chain_rewrite`,
`masque_profile`, `lx.detour`, `mtu_align`; применённые к `original`, они дают `effective`. Каждое
изменение — `{field, from, to, by}`:

| Поле | Значение |
|---|---|
| `field` | путь через точку: `tls.server_name` |
| `from` | прежнее значение; нет, если поля не было |
| `to` | новое значение; нет, если поле удалено |
| `by` | причина: `type` (`chain`, `chain_rewrite`, `lx.detour`, `mtu_align`, `masque_profile`) и, где применимо, `chain`, `position`, `node_type`, `mode`, `below`, `overhead`, `reason` |

```json
{
  "tag": "NL-FREE#114",
  "original":  { "type": "wireguard", "tag": "NL-FREE#114", "detour": "o-ru" },
  "effective": { "type": "wireguard", "tag": "NL-FREE#114", "detour": "c-proton#0" },
  "changes": [
    { "field": "detour", "from": "o-ru", "to": "c-proton#0",
      "by": { "type": "chain", "chain": "c-proton", "position": 1 } }
  ]
}
```

## Endpoint'ы и цепочки

`GetOutbounds` отдаёт состояние endpoint'а в `EndpointState`, а секунды с последнего дозвона — в
`IdleSinceSeconds`. У прочих outbound первое поле пусто, второе равно 0.

| Endpoint | Состояния |
|---|---|
| WireGuard, AmneziaWG | `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled` ([что они значат](lx-energy.ru.md#11-ленивая-сборка-и-бюджет-не-дают-собирать-устройства-впустую)) |
| Tailscale | `up`, `down`, `disabled` и `failed`: старт не удался, ядро работает без него. В статусе такого endpoint'а `BackendState` равен `Failed`, текст ошибки — в `Health` ([восстановление состояния Tailscale](../SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)) |

- **`GetWireGuardStatus(tag)`** — отдаёт состояние одного WG/AWG-endpoint'а и по каждому пиру последнее
  рукопожатие, адрес и трафик. Вызов не собирает и не будит устройство
  ([статус пиров WireGuard](../SPECS/TASKS/114-WG_PEER_STATUS/SPEC.ru.md)).
- **`GetTailscaleStatus(tag)`** — отдаёт свежий статус одного Tailscale-endpoint'а: путь к каждому пиру
  (`direct`, `peer_relay`, `derp`), рукопожатия, предупреждения бэкенда
  ([путь к пиру Tailscale](../SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)).
- **`GetMasqueStatus(tag)`** — отдаёт состояние туннеля одного endpoint'а `masque-client`, в том числе
  WARP: `connecting`, `up`, `down` или `asleep`, версию HTTP (`h3`, `h2`) и время открытия, последнюю
  ошибку, отдельно причину, по которой HTTP/3 уступил HTTP/2, и узел, через который туннель открыт
  (`handshake.detour`). Для такого узла видно и последнее открытие: по UDP того узла или через временный
  туннель, перешло ли соединение на прямую линию и код причины, если открыть не удалось, — а пока открытие идёт, его шаг
  (`handshakeDetourStage`: `udp`, `tunnel`, `moving`). Вызов не открывает и не будит туннель
  ([поля](lxd-grpc-api.ru.md#справочник-полей-сообщений),
  [состояние туннеля MASQUE](../SPECS/TASKS/203-MASQUE_STATUS/SPEC.ru.md)).
- **`TailscaleLogin(tag, authKey)`** — логинит Tailscale-endpoint с новым ключом без перезапуска ядра; с
  пустым ключом начинает интерактивный вход, ссылка приходит в статусе. Узел, который уже вошёл или
  выключен, — ошибка
  ([вход и переключатель Tailscale](../SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md)).
- **`SetEndpointEnabled(tag, enabled)`** — выключает или включает WG/AWG- или Tailscale-endpoint до
  ближайшей перезагрузки конфига
  ([lx-energy.ru.md §12](lx-energy.ru.md#12-ручной-переключатель-выключает-endpoint-без-правки-конфига)).
  Возвращает объект, его `State` — состояние endpoint'а после вызова.
- **`GetChainStatus(tag)`** — отдаёт состояние одного outbound `chain`
  ([lx-chain.ru.md](lx-chain.ru.md)): по позициям тег, группа ли это, узел, в который позиция
  разрешается сейчас, `transparent` (`direct` на позиции ≥ 1, дозвон идёт в хоп ниже), `disabled` и
  ошибки дозвона; плюс счётчики дозвонов и ошибок цепочки.
- **`SetChainPositionEnabled(chain, position, enabled)`** — выключает или включает одну позицию цепочки
  на ходу; возвращает только ошибку.

## Тесты

- **`StartConnectionTest(request, handler)`** — открывает соединение с URL и сообщает о каждом этапе:
  DNS, правило, группа, дозвон, ответ. Без тега идёт по правилам маршрутизации, с тегом — через этот
  узел. В запросе можно назвать приложение, процесс или адрес источника, от имени которых идёт тест.
  Таймаут по умолчанию 15 с, максимум 60 с
  ([проверка соединения](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md)).
- **`MatchRoute(request)`** — говорит, какое правило маршрутизации запущенное ядро применит к
  соединению из запроса, по какому набору, в каких ещё наборах лежит цель и в какой узел она уйдёт.
  Соединения нет. Для приложения за TUN вызывайте `SetAppDNS(true)`: оно подключается к адресу, и к
  нему применяются правила по адресам. Неверный запрос приходит в `ErrorMessage`
  ([поля](lxd-grpc-api.ru.md#справочник-полей-сообщений),
  [MatchRoute: какое правило сработает](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md#37-matchroute-какое-правило-сработает)).
- **`StartSTUNTestWithStages(server, tag, handler)`** — апстримный тест STUN, который сообщает ещё и
  этапы, когда идёт по правилам маршрутизации, то есть с пустым тегом.
- **`SetImpair`**, **`ScheduleImpair`**, **`GetImpairStatus`** — управляют тестовым outbound `impair` на
  лету ([lx-impair.ru.md](lx-impair.ru.md#управление-на-лету)).

Одновременно идут не больше 4 проверок соединения, считая тесты STUN и качества сети по правилам;
следующая завершается ошибкой `busy`.

> 🔀 `StartNetworkQualityTest` и `StartSTUNTest` с пустым тегом outbound идут по правилам
> маршрутизации: за каждое соединение решают правила, сниффинг, группы и `detour`. Апстрим отправляет
> их через `route.final`. С тегом тест идёт через этот узел, как в апстриме.

У теста качества сети по правилам свои условия:

- одновременно идёт один; второй завершается ошибкой `busy`;
- `http3` возвращает ошибку с просьбой указать тег узла;
- отказ роутера (правило `reject`, отсутствующий outbound) приходит ошибкой теста; ядро без
  роутера отвечает `Unavailable`, и на `route.final` тест не откатывается;
- соединения видны в потоке соединений с типом inbound `lx-nq-test`; их трафик идёт в счёт узлов,
  счётчики `GetRules` их не считают.

На NanoPi скорость и задержка в покое по правилам совпали с тестом по тегу в пределах 3,4 %.
Отзывчивость (RPM) по правилам вышла на 21–38 % ниже, потому что настройка узла попадает во время TLS:
не сравнивайте RPM по правилам с RPM по тегу.

## Потоки событий

**DNS-запросы** (в gRPC — `SubscribeDNSQueries`). Добавьте в опции клиента команду `CommandDNS`, и
каждый DNS-запрос придёт в `WriteDNSQuery` обработчика: домен, `QueryType`, `Rcode`, приложение,
которое спросило, DNS-сервер и его тип, `Outbound`, путь через DNS-группы. С опцией
`DNSIncludeAnswers` приходят и ответы, сначала CNAME-цепочка. `Rcode` `-1`
означает, что ответа не было; причина — в `Error`. Пустой `Outbound` означает, что ответ взят из кеша или у DNS-сервера нет `detour`.

**Соединения.** `Detour()` у `Connection` отдаёт хвост transport-detour финального outbound.
`Chain()` его не включает.

С `CommandClientOptions.IncludeRefused` тот же поток несёт соединения и DNS-запросы, которые завершило
правило `reject` ([отказанные соединения](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.ru.md)). У такой
записи выставлен `HasRefused`, а в `Refused` лежат номер правила, метод (`reject` или `drop`), число
одинаковых попыток и время первой и последней. Их отбирает состояние фильтра
`ConnectionStateRefused`. `RefusedIncluded()` на первых событиях говорит, отдаёт ли ядро отказы; более
старое ядро опцию игнорирует.

**Лог.** Строка лога приходит объектом `LogEntry`. В `Message` — только текст, без времени, цветовых
кодов и номера соединения; они лежат в `TimeUnixMilli`, `Tag`, `ConnectionID`,
`ConnectionStartUnixMilli` и `SinceStartMilli`
([строка лога объектом](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md)). `TimeUnixMilli`, равный 0,
означает более старое ядро: в `Message` у него готовая цветная строка.

## Функции вне `CommandClient`

- **`InspectRuleSet(path, listLimit)`** — читает файл набора правил, `.srs` или исходный `.json`, и
  отдаёт JSON: точные счётчики по видам правил, правила, в которых каждый список обрезан до
  `listLimit` (рядом с обрезанным — `<ключ>_total`), и вердикт `flat` / `compound`. Работающее ядро ей
  не нужно.
- **`CommandServer.RebindStaleEndpoints()`** — просит WG/AWG-endpoint'ы с мёртвой сессией открыть новый
  сокет и повторить рукопожатие. Приложение вызывает её при пробуждении устройства. Живые и спящие
  endpoint'ы она не трогает
  ([переподключение сокета WireGuard](../SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)).
- **`SetQuicGSODisabled(disabled)`**, **`SetQuicECNDisabled(disabled)`** — выключают GSO или ECN у
  QUIC-сокетов, открытых после вызова. Нужны для диагностики на телефонах, чьё ядро теряет такие
  пакеты.

## Из командной строки

Через тот же канал работает `sing-box api`:

| Команда | Что показывает или делает |
|---|---|
| `sing-box api group pool <group>` | слоты, состояние, соединения и отказы пула `balancer` |
| `sing-box api group show <group>` | одна группа целиком |
| `sing-box api connection-test <url>` | проверка соединения с этапами |
| `sing-box api peers [tag]` | пиры WG/AWG-endpoint'ов |
| `sing-box api masque [tag]` | туннели endpoint'ов `masque-client` и их последние ошибки |
| `sing-box api tailscale peers` | пиры Tailscale-endpoint'а и путь к каждому |
| `sing-box api dns clear-cache` | очищает DNS-кеш |
| `sing-box api stun` | тест STUN; без `--outbound` идёт по правилам и печатает этапы |
| `sing-box api impair status <tag>`, `set`, `schedule` | состояние outbound'а `impair` и управление им |

Бинарь с этими командами собирает:

```sh
make -f Makefile.lx lx-build   # включает with_lx_command
```
