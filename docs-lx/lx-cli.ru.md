# sing-box-lx — команды `sing-box api` и `sing-box tools`

> 🌐 English version: **[lx-cli.md](lx-cli.md)** · Фича: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

`sing-box api` обращается к работающему ядру: показывает соединения, группы и узлы, запускает тесты и
меняет часть состояния. `sing-box tools` работающее ядро не нужно: команда сама читает конфиг, поднимает
узлы, делает одно дело и завершается. Команды, которые добавил форк, описаны здесь полностью, апстримные —
сводными таблицами. Настройка самой платформы — в [документации
sing-box](https://sing-box.sagernet.org/).

## Оглавление

- [Как `sing-box api` находит ядро](#как-sing-box-api-находит-ядро)
- [Вывод](#вывод)
- [Команды `api` форка](#команды-api-форка)
  - [`api connection-test`](#api-connection-test)
  - [`api connection refused`](#api-connection-refused)
  - [`api group pool`](#api-group-pool)
  - [`api peers`](#api-peers)
  - [`api masque`](#api-masque)
  - [`api tailscale peers`](#api-tailscale-peers)
  - [`api dns clear-cache`](#api-dns-clear-cache)
  - [`api impair`](#api-impair)
- [Апстримные команды `api`, которые здесь работают иначе](#апстримные-команды-api-которые-здесь-работают-иначе)
- [Апстримные команды `api`](#апстримные-команды-api)
- [`sing-box tools`](#sing-box-tools)
  - [Команды](#команды)
  - [Выход через туннельный endpoint](#выход-через-туннельный-endpoint)

## Как `sing-box api` находит ядро

Команды говорят по gRPC с сервисом `api` ядра ([контракт](lxd-grpc-api.ru.md)). Сервис включается в
конфиге:

```json
"services": [{"type": "api", "listen": "127.0.0.1", "listen_port": 9090, "secret": "change-me"}]
```

| Флаг | Переменная | Что задаёт |
|---|---|---|
| `--url` | `BOX_API_URL` | адрес сервиса |
| `--secret` | `BOX_API_SECRET` | `secret` сервиса |

```sh
export BOX_API_URL=127.0.0.1:9090
export BOX_API_SECRET=change-me
sing-box api status
```

- Флаг сильнее переменной. Адреса по умолчанию нет: без обоих команда завершается с
  `missing API service URL, set --url or BOX_API_URL`. Файл конфига команда не читает.
- Схемы — `http` и `https`; адрес без схемы — `http`. Без порта берётся 80 или 443.
- С `https` сертификат проверяется по системным корням и имени хоста из адреса.
- Без `secret` сервис пускает всех, кто достал до порта; тогда слушать только `127.0.0.1`.

Демон `lxd` отдаёт тот же контракт. При `api.tls: false` его адрес пишется в `BOX_API_URL`, а
`api.secret` — в `BOX_API_SECRET`. При `api.tls: true` демон пускает только клиентов с сертификатом,
полученным при регистрации
([lxd-daemon.ru.md §5](lxd-daemon.ru.md#5-клиент-входит-по-сертификату-оператор--по-секрету)), а
`sing-box api` сертификата не предъявляет: на такой машине в конфиг ядра добавляется сервис `api`.

## Вывод

- В терминале список печатается таблицей с заголовком. В конвейер или файл те же строки идут без
  заголовка, с табуляцией между колонками, поэтому работают `cut -f` и `awk -F'\t'`.
- Пустое значение — `-`. Пояснения вроде `no connections` печатаются, только если stderr — терминал.
- Ошибка идёт в stderr, код выхода — 1. `Unimplemented` означает ядро без этого вызова: старое или
  собранное без `with_lx_command`. В тексте указана версия API самой команды.

## Команды `api` форка

Они есть в сборке с `with_lx_command`, и ядро тоже должно быть собрано с этим тегом. Он есть во всех
релизных сборках.

### `api connection-test`

```
sing-box api connection-test <url> [флаги]
```

Открывает адрес через ядро и печатает путь соединения по стадиям: DNS, правило, группа, узел, туннель,
HTTP. Отвечает, почему сайт не открывается и где оборвался путь. Вызов — `StartConnectionTest`.

| Флаг | Умолчание | Что задаёт |
|---|---|---|
| `-o`, `--outbound` | — | проверить напрямую через этот узел или endpoint; без него тест идёт по правилам маршрутизации |
| `--inbound` | — | тег inbound'а, через который входит соединение |
| `--package`, `--uid`, `--process` | — | программа, от имени которой идёт тест: пакет Android, id пользователя, путь процесса |
| `--source-ip`, `--source-mac` | — | устройство сети, от имени которого идёт тест |
| `--user` | — | пользователь inbound'а |
| `--app-dns` | выкл. | сначала отправить DNS-запросы, которые отправила бы программа |
| `--connect-ip` | — | соединяться с этим адресом вместо ответа DNS |
| `--fresh` | выкл. | не брать кеши и живые соединения |
| `--depth` | `http` | докуда идти: `dns` — только запросы, `route` — до выбора узла, без соединения, `connect` — до открытого туннеля, `http` — до ответа |
| `--network` | `tcp` | `tcp` или `udp`; `udp` работает с `--depth route` и `dns` |
| `--timeout` | `0` = 15 с | предел всего теста в миллисекундах, не больше 60000 |
| `--max-bytes` | `0` = 256 КиБ | предел тела ответа, не больше 1 МиБ |
| `-H`, `--header` | — | заголовок запроса `"Key: Value"`, можно повторять |

```sh
sing-box api connection-test https://example.com
sing-box api connection-test https://example.com --source-ip 192.168.1.20 --app-dns
sing-box api connection-test https://example.com -o vless-nl --depth connect
```

Стадия — одна строка: миллисекунды от начала теста, значок, вид стадии, о чём она, подробности,
длительность. Вложенная стадия сдвинута вправо под свою родительскую; долгая печатается дважды, в начале и
в конце.

```
    0  … dial vless-nl
    2    ✓ lookup nl.example.net  server=dns-remote  22 ms
   24      · proxy_header (no_ack)  0 ms
    0  ✗ dial vless-nl  error: refused  61 ms
```

| Значок | Что значит |
|---|---|
| `…` | стадия началась |
| `✓` | выполнена |
| `✗` | не удалась, причина после `error:` |
| `·` | не успех и не отказ, причина в скобках: `skipped`, `reused` (кеш или живое соединение), `no_ack` (протокол не подтверждает успех), `not_evaluated` |

После стадий идёт итог: `root cause:` — стадия, на которой оборвался путь, или `none, path completed`;
`http:` — статус, тип и размер ответа с заголовками; `elapsed:`; `findings:` — что заметило ядро, каждая
находка с уровнем `info`, `warning` или `problem`.

```
root cause: stage 1 dial vless-nl: refused
```

- Оборванный путь — результат теста, код выхода 0. Код 1 — ошибка самого теста: неверный адрес,
  неизвестный узел, `busy`, когда тестов идёт слишком много сразу.
- По перенаправлению команда не идёт: ответ — статус `3xx` и его `Location`.
- Соединение настоящее, спящий endpoint оно будит.

Стадии, их подробности и коды находок: [тест соединения](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md).

### `api connection refused`

Показывает соединения и DNS-запросы, которые закончило правило `reject`. В `api connection list` их нет.
Вызов — `SubscribeConnections` с `includeRefused`. Флагов нет.

| Колонка | Что в ней |
|---|---|
| `LAST` | время последней попытки |
| `COUNT` | сколько одинаковых попыток в строке |
| `NETWORK` | `tcp`, `udp`, `icmp` или `dns` |
| `SOURCE` | отправитель |
| `DESTINATION` | имя или адрес с портом; у `dns` добавлен тип записи |
| `PROCESS` | путь процесса или пакет Android, если ядро его знает |
| `METHOD` | `reject` — отправлен отказ, `drop` — молчание |
| `RULE` | позиция правила в скобках и само правило: для `dns` — в `dns.rules`, иначе в `route.rules` |

```sh
sing-box api connection refused
```

Ядро хранит последние 1000 разных отказов. Ядро, которое о них не сообщает, даёт ошибку
`the core does not report refused connections`. Что считается отказом:
[lxd-grpc-api.ru.md](lxd-grpc-api.ru.md#отказанные-соединения-и-dns-запросы).

### `api group pool`

```
sing-box api group pool <группа>
```

Показывает пул ротации группы `urltest` в режиме `balancer`. Вызов — `GetPool`. Сначала три строки:
`Shifted keys` — сайты, переехавшие со своего узла, `Address problems` — сайты, которые не открылись ни
через один узел пула, `Frozen` — воздерживается ли группа сейчас от выводов и сколько секунд ещё. Дальше
таблица:

| Колонка | Что в ней |
|---|---|
| `SLOT` | номер слота |
| `TAG` | узел в нём |
| `DELAY` | задержка последней проверки |
| `STATE` | `live`; `dead` — задержки нет; `quarantined` — новые соединения обходят узел; `empty` — узел вычеркнут, а замены ещё нет |
| `CONNECTIONS` | открытые соединения |
| `FAILURES` | подтверждённые отказы |

```sh
sing-box api group pool auto
```

Для неизвестного тега и для группы другого режима команда печатает пояснение в терминал и завершается с
кодом 0. Что значат состояния: [lx-urltest.ru.md](lx-urltest.ru.md#самовосстановление-пула).

### `api peers`

```
sing-box api peers [тег endpoint'а]
```

Показывает пиров endpoint'ов WireGuard и AmneziaWG. Ничего не будит и не строит. Вызов —
`GetWireGuardStatus`, по одному на endpoint; без тега список endpoint'ов WireGuard и AmneziaWG берётся из `GetOutbounds`.

| Колонка | Что в ней |
|---|---|
| `ENDPOINT`, `STATE` | тег и состояние endpoint'а: `up`, `asleep`, `never_built`, `torn_down`, `disabled` и другие ([список](lx-observability.ru.md)) |
| `PEER` | открытый ключ, сокращённый как в логе ядра, `fIrJ…Gmz4` |
| `ADDRESS` | адрес пира |
| `HANDSHAKE` | сколько прошло с последнего рукопожатия, `never` — его не было |
| `RX (TOTAL)`, `TX (TOTAL)` | байты текущей сессии, в скобках — с постройки устройства |

Endpoint без устройства занимает одну строку с `-` вместо пира.

### `api masque`

```
sing-box api masque [тег endpoint'а]
```

Показывает туннели endpoint'ов `masque-client`, в том числе WARP. Ничего не открывает и не будит. Вызов —
`GetMasqueStatus`, по одному на endpoint; без тега список endpoint'ов берётся из `GetOutbounds`.

| Колонка | Что в ней |
|---|---|
| `ENDPOINT`, `STATE` | тег и состояние туннеля: `connecting`, `up`, `down`, `asleep` |
| `TRANSPORT` | версия HTTP, по которой идёт туннель: `h3`, `h2`, `h1` |
| `CONNECTED` | сколько прошло с открытия туннеля |
| `OPENED THROUGH` | узел, через который открыт туннель, если у endpoint'а есть `handshake.detour` |
| `OVER UDP` | последнее открытие по UDP этого узла: `ok`, `failed` или пусто, если не пробовали |
| `OVER HTTP/2` | последнее открытие через временный туннель: `ok`, `open` — открылся он, но не основной туннель, `failed` или пусто, если не открывали |
| `MOVED` | `yes` — соединение перешло на прямую линию |
| `FAILURE` | код причины, по которой последнее открытие через этот узел не удалось ([коды](lxd-grpc-api.ru.md#справочник-полей-сообщений)) |
| `STAGE` | шаг открытия, которое идёт сейчас: `udp` — рукопожатие по UDP этого узла, `tunnel` — временный туннель, `moving` — переход на прямую линию; пусто, когда открытие не идёт |
| `LAST ERROR` | последняя неудачная попытка или обрыв туннеля и сколько с них прошло; остаётся и после нового подъёма |
| `HTTP/3 ERROR` | почему HTTP/3 в последний раз уступил HTTP/2 и сколько с этого прошло |

Что значат поля: [lxd-grpc-api.ru.md](lxd-grpc-api.ru.md#справочник-полей-сообщений).

### `api tailscale peers`

Показывает, каким путём доступен каждый узел tailnet. Вызов — `GetTailscaleStatus`. Если в конфиге
несколько endpoint'ов `tailscale`, нужный выбирает `--endpoint`.

| Колонка | Что в ней |
|---|---|
| `PEER`, `IP`, `ONLINE` | имя, первый адрес, `yes` или `no`; занятый выходной узел помечен `(exit node)` |
| `PATH` | `direct`, `peer relay`, `derp` или `-`, если узлу ещё ничего не отправляли |
| `VIA` | адрес прямого пути с домашним регионом, ретранслятор или регион DERP |
| `HANDSHAKE` | сколько прошло с последнего рукопожатия |
| `RX`, `TX` | байты |

Предупреждения самого Tailscale идут следом в строке `Health:`.

### `api dns clear-cache`

Очищает DNS-кеш ядра; FakeIP не трогает. То же, что `/cache/dns/flush` в Clash API, для ядра без
`clash_api`. Вызов — `ClearDNSCache`. При успехе ничего не печатает.

```sh
sing-box api dns clear-cache
```

### `api impair`

Управляет тестовым outbound'ом [`impair`](lx-impair.ru.md): `set` меняет линию сейчас, `schedule` заменяет
расписание, `status` показывает состояние. Вызовы — `SetImpair`, `ScheduleImpair` и `GetImpairStatus`;
каждая команда отвечает состоянием в JSON. Аргументы, флаги и примеры:
[lx-impair.ru.md](lx-impair.ru.md#управление-на-лету).

## Апстримные команды `api`, которые здесь работают иначе

| Команда | Что меняет форк |
|---|---|
| `api stun`, `api networkquality` без `-o` | тест идёт по правилам маршрутизации, как обычное соединение, а не сразу в outbound по умолчанию; `api stun` ещё печатает стадии, как `api connection-test`. С `-o` — как в апстриме |
| `api networkquality --http3` без `-o` | ошибка, которая просит тег узла |
| `api group show` | читает группу целиком через `GetGroup`: список групп несёт не больше 10 узлов каждой |
| `api logs` | ядро отдаёт лог отдельными значениями, команда собирает из них строку, какую печатает консоль ядра |

Первым трём нужен `with_lx_command` в ядре. Условия теста по правилам:
[lx-observability.ru.md](lx-observability.ru.md).

## Апстримные команды `api`

| Команда | Что делает |
|---|---|
| `api status` | состояние, время работы, память, горутины, соединения, трафик |
| `api version` | версия ядра; предупреждение, если его версия API не та, что у команды |
| `api logs` | лог ядра; `-f` печатает дальше, `--level` и `--search` отбирают |
| `api outbounds` | список outbound'ов и endpoint'ов с задержкой |
| `api group list` | список групп |
| `api group show <группа>` | одна группа: тип, выбор, узлы с задержками |
| `api group select <группа> <outbound>` | выбрать узел в `selector` |
| `api group urltest <группа>` | проверить задержку узлов группы |
| `api connection list` | открытые соединения; `--columns` выбирает колонки, среди них `rule`, `process`, `chain`, `rate` |
| `api connection show <id>` | одно соединение подробно |
| `api connection close <id>` | закрыть соединение; `--all` закрывает все |
| `api mode`, `mode list`, `mode set <режим>` | режим Clash: текущий, список, смена |
| `api stun` | внешний адрес и тип NAT; `--server`, `-o` |
| `api networkquality` | скорость, задержка и отзывчивость; `-o`, `--config-url`, `--serial`, `--max-runtime`, `--http3` |
| `api vpn`, `api openvpn`, `api openconnect` | `status`, `auth` (ответить на запрос входа), `cancel`; `-e` выбирает endpoint; `vpn` охватывает все типы, включая IKEv2 |
| `api tailscale` | `status`, `peer`, `ping`, `ssh`, `exit-node`, `taildrop`, `certificate`, `reauthenticate`, `logout`; `--endpoint` выбирает endpoint |
| `api usbip` | USB-устройства, отданные в сеть: `device list`, `device show`, `share`, `status` |

Флаги печатает `sing-box api <команда> --help`.

## `sing-box tools`

```
sing-box -c config.json tools <команда> [-o <тег>] [флаги]
```

Команда сама читает конфиг, работающее ядро не нужно. Inbound'ы порты не слушают. Без `-c` берётся
`config.json` из текущей папки; если его нет, команда выходит напрямую.

`-o`, `--outbound` называет outbound или endpoint, через который выйти. Без него берётся outbound по
умолчанию из конфига. Правила маршрутизации не действуют.

### Команды

Все пять — апстримные.

| Команда | Что делает |
|---|---|
| `tools fetch <url>…` | шлёт GET и печатает тело; схемы — `http`, `https` и `http3` |
| `tools connect <адрес>` | соединяет stdin и stdout с адресом; `-n udp` — UDP |
| `tools synctime` | спрашивает время у NTP-сервера; `-s` — сервер, `-f` — формат, `-w` ставит системные часы |
| `tools stun` | внешний адрес и тип NAT; `-s` — сервер |
| `tools networkquality` | скорость, задержка и отзывчивость; `--config-url`, `--serial`, `--max-runtime`, `--http3` |

### Выход через туннельный endpoint

```sh
sing-box -c config.json tools fetch -o warp https://example.com
```

Если `-o` называет туннельный endpoint, команда форка сначала поднимает туннель
([`tools` через туннельный endpoint](../SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.ru.md)). Запускаются этот
endpoint и те, через которые он идёт по `detour`; остальные из конфига не поднимаются.

| Endpoint | Что делает команда |
|---|---|
| `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client` | ждёт туннель, не дольше 15 с на каждый endpoint |
| `wireguard` | заранее не ждёт: рукопожатия ждёт само соединение |
| `tailscale` | запускает узел и не ждёт, пока он подключится |

Если туннель не поднялся, команда завершается с
`wait for endpoint/<тип>[<тег>]: context deadline exceeded`; причина — в логе выше.

- Команда поднимает настоящий туннель с ключами из конфига. Рядом с работающим ядром на том же конфиге это
  второй клиент с теми же ключами: сервер WARP или WireGuard переводит сессию на команду и обратно.
- `-o` с группой `selector` или `urltest` туннельных участников не запускает: такой узел отвечает
  `not ready yet`.
- `tailscale` без сохранённого входа отказывает сразу: `missing Tailscale address for <адрес>`.
- `openvpn-client` и `openconnect`, которые просят одноразовый код или вход в браузере, завершаются через
  15 с: команде неоткуда взять ответ.
