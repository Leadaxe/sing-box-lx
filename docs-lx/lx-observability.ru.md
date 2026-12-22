# sing-box-lx — наблюдаемость: расширения CommandClient

> EN: [lx-observability.md](lx-observability.md) · Фича: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

Это дополнения клиентского API, а не конфига: методы на `CommandClient` libbox (нативный
gRPC-канал управления), их вызывает LxBox. В конфиг-файл sing-box они ничего не добавляют.
Клиентские методы есть в любой сборке libbox; ядро отвечает на них, если собрано с
`with_lx_command`, а без тега вызов возвращает `Unimplemented`. Разбор — в [фиче
OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md).

Методы, которые форк добавляет в `CommandClient`:

- **`URLTestOutbound(tag, link, timeout)`** — синхронно измеряет задержку одного outbound
  или endpoint по требованию, вне периодического теста группы. Результат приходит только в
  ответе: в запись задержки в ядре он не попадает, поэтому живость узла для групп не меняет и в
  потоке групп не появляется ([lx-urltest.ru.md §5](lx-urltest.ru.md#5-как-группа-проверяет-узлы)).
- **`GetRules()`** — отдаёт снимок таблицы маршрутных правил: route-правила и DNS-правила.
  У каждой записи есть `Index` — позиция в `route.rules` или `dns.rules` работающего конфига —
  и `MatchCount` — сколько раз правило сработало с момента старта ядра (нули тоже отдаются;
  перезагрузка конфига начинает счёт заново). У правил маршрутизации есть ещё `Upload` и
  `Download` — байты соединений, которым правило выбрало маршрут, закрытых и открытых. Последняя
  запись каждого списка — финал (`Type = "final"`, `Index` = число правил, `Payload` — outbound или
  DNS-сервер финала): туда считаются соединения и запросы, не совпавшие ни с одним правилом.
  Правило, решившее судьбу потока на раннем матчинге TUN, считается один раз, в том числе
  с очередью `auto_redirect`; проверки соединения не считаются
  ([счётчики срабатываний правил](../SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.ru.md)).
- **`GetGroups()`** — отдаёт снимок outbound-групп; те же данные пушит поток групп. Группа
  `fastest`, у которой узел для UDP отличается от выбранного, отдаёт его в `SelectedUDP`; иначе
  поле пусто. С lx.51 список лёгкий: не более 10 узлов на группу (сначала выбранные, дальше
  порядок конфига) плюс `ItemsTotal` и `PoolSize`; состояние проверки, настройки и штрафы
  узлов в нём не заполняются.
- **`GetGroup(tag)`** — отдаёт одну группу целиком: все узлы в порядке конфига со штрафами,
  состояние проверки и настройки. Пустой тег, неизвестный тег и незапущенное ядро возвращают
  ошибку ([lxd-grpc-api.ru.md](lxd-grpc-api.ru.md)).
- **`GetOutbounds()`** — отдаёт плоский список outbound и endpoint. Он нужен рядом с
  `GetGroups`, потому что отдельно стоящие outbound не входят ни в одну группу. Элемент
  WG/AWG-endpoint'а ещё несёт `EndpointState` (`never_built` / `building` / `up` / `asleep`
  / `torn_down` / `down` / `disabled`) и `IdleSinceSeconds` — время с последнего дайла. У
  прочих outbound оба поля пусты или 0
  ([lx-energy.ru.md §11](lx-energy.ru.md#11-ленивая-сборка-и-бюджет-не-дают-собирать-устройства-впустую)).
  Состояние `disabled` выставляет `SetEndpointEnabled` (ниже;
  [lx-energy.ru.md §12](lx-energy.ru.md#12-ручной-переключатель-выключает-endpoint-без-правки-конфига)).
  Tailscale-endpoint отдаёт `up` / `down` / `disabled` и `failed`, если его старт не удался
  и box работает без него; в его статусе тогда `BackendState` `Failed` и текст ошибки в
  `Health` ([восстановление состояния Tailscale](../SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)).
- **`GetPool(groupTag)`** — отдаёт текущий пул ротации `balancer` группы `urltest`, слот
  за слотом ([lx-urltest.ru.md](lx-urltest.ru.md)). По каждому слоту ещё отдаёт
  `Quarantined`, `Connections` и `ConfirmedFailures`.
- **`GetPoolState(groupTag)`** — отдаёт те же слоты и состояние группы: `ShiftedKeys`,
  `MarkedKeys`, `Frozen` и `FrozenSeconds`
  ([самовосстановление](lx-urltest.ru.md#самовосстановление-пула)).
- **`GetDNSGroups()`** — отдаёт живое состояние каждого DNS-сервера `group`
  ([lx-dns-group.ru.md](lx-dns-group.ru.md)): по каждому участнику `clean` / `liveErrors` /
  `lastErrorAgeMs` / `liveWins` / `current`.
- **`GetRunningConfig()`** — отдаёт канонический JSON options, из которых построен
  работающий box, после override. Результат — объект с аксессором `Content()`: голый
  `string`-возврат ронял бы gomobile на android/arm64.
- **`GetEffectiveConfig()`** — отдаёт конфиг после lx-предобработки в той же каноничной форме, что
  `GetRunningConfig`: хопы цепочек (тип `chain-hop`) добавлены, `detour` узлов на позициях цепочек
  переписан, MTU выровнен, `lx.detour` записан развёрнутым
  ([цепочка как перезапись `detour`](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)). Тот же объект с `Content()`.
- **`GetOutboundConfig(tag)`** — отдаёт один outbound, endpoint, группу или хоп цепочки JSON-объектом
  `{tag, original, effective, changes}`: `original` — как в `GetRunningConfig`, `effective` — как в
  `GetEffectiveConfig`. Каждое изменение — `{field, from, to, by}`: `field` — путь через точку
  (`tls.server_name`), `from` нет, если поля не было, `to` нет, если поле удалено, а `by` называет
  причину — `type` (`chain`, `chain_rewrite`, `lx.detour`, `mtu_align`, `masque_profile`) и, где применимо, `chain`, `position`,
  `node_type`, `mode`, `below`, `overhead`, `reason`. Изменения идут в порядке применения
  (`chain` → `chain_rewrite` → `masque_profile` → `lx.detour` → `mtu_align`); применённые к `original`, они дают `effective`.
  Значения приведены как есть, вместе с ключами и паролями узла, как в `original` и `effective`. У хопа
  есть только `effective`. Неизвестный тег — ошибка (`NotFound` в gRPC).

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
- **Команда `CommandDNS`** в опциях клиента — подписывает на структурный живой
  поток DNS-запросов; события приходят в `WriteDNSQuery` обработчика (в gRPC —
  `SubscribeDNSQueries`). По каждому запросу приходят `domain`, `qtype`, `rcode`, CNAME-цепочка
  и ответы (с опцией `DNSIncludeAnswers`), привязка к процессу, `dnsServer` / `dnsServerType` /
  `outbound`. `rcode` `-1` означает ошибку резолва — это полноправное состояние. Пустой
  `outbound` означает ответ из кеша или DNS-сервер без `detour` — тоже валидное состояние, не баг.
- **`GetChainStatus(tag)`** — отдаёт состояние одного outbound `chain`
  ([lx-chain.ru.md](lx-chain.ru.md)): по позициям тег, группа ли это, узел, в который позиция
  разрешается сейчас, `transparent` (`direct` на позиции ≥ 1, дозвон идёт в хоп ниже), `disabled`
  и ошибки дозвона; плюс счётчики дозвонов и ошибок цепочки.
- **`SetChainPositionEnabled(chain, position, enabled)`** — выключает или включает одну позицию
  цепочки на ходу; возвращает только ошибку.
- **`SetEndpointEnabled(tag, enabled)`** — выключает или включает WG/AWG-endpoint на ходу
  ([lx-energy.ru.md §12](lx-energy.ru.md#12-ручной-переключатель-выключает-endpoint-без-правки-конфига)). Возвращает
  объект `EndpointToggleResult`; его поле `State` — состояние endpoint'а после вызова.
- **`GetWireGuardStatus(tag)`** — отдаёт статус одного WG/AWG-endpoint'а: состояние устройства,
  время простоя, а по каждому пиру — рукопожатие, адрес и трафик. Вызов не собирает и не будит
  устройство.
- **`GetTailscaleStatus(tag)`** — отдаёт статус одного Tailscale-endpoint'а, тот же объект, что
  приходит в `SubscribeTailscaleStatus`, прочитанный в момент вызова: по каждому пиру путь
  (`direct` / `peer_relay` / `derp`) и последнее рукопожатие.
- **`TailscaleLogin(tag, authKey)`** — логинит Tailscale-endpoint с новым ключом без перезапуска
  ядра; пустой ключ начинает интерактивный вход, `AuthURL` приходит в статусе.
- **`GetURLViaOutbound(tag, link, timeout, maxBytes, headers)`** — отправляет HTTP GET через один
  outbound или endpoint и отдаёт код ответа, заголовки, редиректы и тело (по умолчанию 256 КиБ, не
  больше 1 МиБ). Это настоящий трафик, и спящий endpoint он будит
  ([lxd-grpc-api.ru.md](lxd-grpc-api.ru.md)).
- **`StartConnectionTest(request, handler)`** — проверяет соединение по правилам маршрутизации или
  через узел и отдаёт этапы по одному, затем результат
  ([lxd-grpc-api.ru.md](lxd-grpc-api.ru.md)).
- **`StartSTUNTestWithStages(server, tag, handler)`** — это `StartSTUNTest`, который с пустым тегом
  идёт по правилам маршрутизации и ещё отдаёт этапы.
- **`SetImpair` / `ScheduleImpair` / `GetImpairStatus`** — управляют тестовым outbound `impair` на
  ходу ([lx-impair.ru.md](lx-impair.ru.md)).
- **`ClearDNSCache()`** — очищает DNS-кэш работающего ядра, как `/cache/dns/flush` у Clash
  API; FakeIP не трогает. Из командной строки: `sing-box api dns clear-cache`.

Одно дополнение — функция пакета, а не метод `CommandClient`, и работающее ядро ей не нужно:
**`Libbox.InspectRuleSet(path, listLimit)`** читает файл набора правил (`.srs` или исходный
`.json`, различает по содержимому) и отдаёт JSON с точными счётчиками по видам правил,
правилами, в которых каждый список обрезан до `listLimit` (рядом с обрезанным — `<ключ>_total`),
и вердиктом `flat` / `compound`. Память — на уровне обычной загрузки набора.

Поток соединений тоже расширен: отслеживаемое `Connection` несёт отдельное поле **`Detour`**
(`detourList` в gRPC) — хвост transport-detour'а финального outbound. Он отдаётся отдельно от прокси-`chain`, потому
что `chain` не включает detour.

С `CommandClientOptions.IncludeRefused` тот же поток несёт соединения и DNS-запросы, которые
завершило правило `reject`: выставлен `HasRefused`, а в `Refused` — номер правила, метод (`reject`
/ `drop`), число одинаковых попыток и время первой и последней. Их отбирает состояние фильтра
`ConnectionStateRefused`. `RefusedIncluded()` на первых событиях говорит, отдаёт ли ядро отказы;
более старое ядро опцию игнорирует
([отказанные соединения](../SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.ru.md)).

Строки журнала приходят объектами. В `LogEntry` поле `Message` — только текст, без времени,
цветовых кодов и номера соединения; они лежат в `TimeUnixMilli`, `Tag`, `ConnectionID`,
`ConnectionStartUnixMilli` и `SinceStartMilli`
([строка журнала объектом](../SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md)). `TimeUnixMilli`,
равный 0, означает более старое ядро: в `Message` у него готовая цветная строка.

Один апстримный метод меряет иначе: **`StartNetworkQualityTest`** с пустым тегом outbound идёт по
правилам маршрутизации. Апстрим отправляет такой тест через `route.final`; здесь каждое соединение
теста входит в роутер как обычное, и за него решают правила, сниффинг, группы и `detour`. С тегом
тест идёт через этот узел, как в апстриме. У теста по правилам свои условия:

- одновременно идёт один; второй, как и тест при занятых слотах проверок соединения, завершается
  ошибкой `busy`;
- `http3` возвращает ошибку с просьбой указать тег узла;
- отказ роутера (правило `reject`, отсутствующий outbound) приходит ошибкой теста; ядро без
  роутера отвечает `Unavailable`, и на `route.final` тест не откатывается;
- соединения видны в потоке соединений с типом inbound `lx-nq-test`; их трафик идёт в счёт узлов,
  счётчики правил `GetRules` их не считают.

На NanoPi скорость и задержка в покое по правилам совпали с тестом по тегу в пределах 3,4 %;
отзывчивость (RPM) по правилам вышла на 21–38 % ниже, потому что настройка узла попадает во время
TLS. RPM по правилам и RPM по тегу между собой не сравнивают.

Ядро отвечает на эти методы в сборке с тегом:

```sh
make -f Makefile.lx lx-build   # включает with_lx_command (и with_xhttp/with_awg)
```

Из командной строки пул группы показывает `sing-box api group pool`, он работает через тот же
канал:

```sh
sing-box api group pool auto     # слоты, состояние, соединения и отказы пула balancer группы auto
```
