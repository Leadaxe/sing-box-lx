# SPEC: 198 — TOOLS_ENDPOINT_START

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|-------|-------|
| Тип | B (баг) — `sing-box tools fetch -o <tag>` и другие команды `tools` не выходят через туннельный endpoint: ответ `endpoint is not ready yet` |
| Статус | I (реализовано) — в релизах с `v1.14.10-lx.60` и `v1.15.0-lx.1-rc.9`. Проверено: тесты форка на обеих линиях (приёмка 1–3; ожидание каждого endpoint, перечисленного в разделе «Поведение», без сети: заканчивается, когда туннель поднят; туннель, который не поднимается, заканчивает его по сроку; на 1.15 `on_demand` возобновляется); бинарь 1.14, `tools fetch -o <wireguard>` с мёртвым пиром: ждёт рукопожатия и заканчивается по таймауту, без «not ready yet». На плате с живым WARP (приёмка 4–6): 1.15 `tools fetch -o <masque-client>` и 1.14 `tools fetch -o <wireguard>` возвращают страницу через туннель за 1–2 с, три прогона из трёх, на 1.15 и по IPv6; сборки без исправления отвечают `endpoint is not ready yet` и `WireGuard is not ready yet`; без `-o` и с `-o direct` запрос уходит напрямую, как раньше. Не проверено: `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` и `tailscale` с живым сервером |
| Источник | [issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102), найдено 2026-12-21 при проверке узла `masque-client` командой `tools fetch`. Команда владельца 2026-12-21: написать спеку, код и прогнать на плате |
| Линии | 1.14 (`lx`) и 1.15 (`lx-1.15`). Ожидание туннеля: `openvpn-client` и `openconnect` — на обеих линиях, `masque-client`, `ikev2-client` и `sstp-client` — только на 1.15: эти endpoint есть только там |

## Оглавление

- [Проблема](#проблема)
- [Поведение](#поведение)
- [Код](#код)
- [Приёмка](#приёмка)
- [Не закрыто](#не-закрыто)
- [Условие снятия](#условие-снятия)

## Проблема

Что видит пользователь: в конфиге есть туннельный endpoint (`wireguard`, `tailscale`,
`masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client`);
команда

```
sing-box -c config.json tools fetch -o <endpoint tag> https://example.com
```

сразу падает:

| Endpoint | Сообщение |
|---|---|
| `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` | `endpoint is not ready yet` |
| `wireguard` | `WireGuard is not ready yet` |
| `tailscale` | `Tailscale is not ready yet` |

Тот же конфиг под `sing-box run` работает. То же с `tools connect`,
`tools synctime`, `tools stun` и `tools networkquality`: все пять берут box из
одного места.

Причина: команды `tools` запускают box не полностью. Они останавливаются после
pre-start: каждый компонент инициализирован, outbound, DNS и роутер прошли
стадию start. Прокси-outbound после этого готов. Туннельный endpoint нет: он
поднимает устройство стадией позже, на post-start, до которой команды `tools`
не доходят.

Дефект апстримный: файлы `tools` в форке не отличаются от апстрима, и
post-start как стадия endpoint тоже апстримный.

## Поведение

| Было | Стало |
|---|---|
| `-o <туннельный endpoint>` сразу падает с «not ready yet» | команда поднимает этот endpoint и выходит через него |

После pre-start команда `tools` с `-o <tag>`:

1. Берёт узел тега — endpoint или outbound. Тег, за которым нет endpoint, или
   отсутствие `-o` ничего не меняют: команда работает как в апстриме.
2. Собирает endpoint, к которым этот узел ведёт через `detour`, включая его
   самого, напрямую или через другие endpoint и outbound. Outbound в этой цепочке
   уже запущены. На группе обход кончается.
3. Проводит каждый собранный endpoint, зависимости первыми, через стадии,
   которые полный старт выполняет после стадии start. Остальные endpoint
   конфига не трогает.
4. Если endpoint умеет сообщить, что туннель поднят, ждёт этого не дольше
   TCP-таймаута ядра (`C.TCPTimeout`, 15 секунд). Это endpoint, у которых
   туннель поднимается в фоне: без ожидания они сразу отказывают в первом
   соединении. Туннель с `on_demand` возобновляется. Таймаут заканчивает команду
   ошибкой с именем endpoint; ошибка, после которой туннель уже не поднимется,
   например отвергнутый логин или сертификат OpenVPN, заканчивает её сразу.

| Endpoint | 1.14 | 1.15 |
|---|---|---|
| `openvpn-client`, `openconnect` | ждёт | ждёт |
| `masque-client`, `ikev2-client`, `sstp-client` | такого endpoint нет | ждёт |
| `wireguard` | ожидание не нужно: рукопожатия ждёт само соединение | так же |
| `openvpn-server`, `ikev2-server`, `sstp-server` | ожидание не нужно: принимают соединение сразу после старта (на 1.14 есть только `openvpn-server`) | так же |
| `tailscale` | не ждёт, см. «Не закрыто» | так же |

Endpoint закрываются вместе с box по окончании команды, как всё остальное.

Что заметит пользователь: команда с `-o <туннельный endpoint>` работает; для
endpoint с ожиданием она сначала поднимает туннель. Если туннель не поднялся,
команда через 15 секунд заканчивается ошибкой
`wait for endpoint/openvpn-client[<tag>]: context deadline exceeded`; причина —
в логе выше.

Опции нет.

### Второй клиент и группы

- Команда поднимает настоящий туннель этого узла. Рядом с работающим ядром на
  том же конфиге это второй клиент с теми же ключами: сервер WARP или WireGuard
  видит, как сессия переходит к команде и обратно; Tailscale берёт тот же
  каталог состояния. Поэтому запускается только названный endpoint и его
  цепочка `detour`, а не все.
- `-o` с группой (`selector`, `urltest`), в которой участники — туннельные
  endpoint, остаётся как было: участники не запускаются.

## Код

- `cmd/sing-box/cmd_tools.go`: одна вставка `// lx: SPEC 198` в
  `createPreStartedClient()` после `PreStart()`: `instance.StartToolsEndpoint(<-o>)`.
- `box_lx_tools_endpoint.go`: `Box.StartToolsEndpoint(tag)`. Собирает
  endpoint цепочки `detour`, в том числе через outbound (зависимости первыми; `adapter.EndpointChain`, общий с
  замером одного узла, [SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md#38-замер-одного-узла-ждёт-его-туннель)), проводит
  каждый через стадии post-start и started менеджером outbound, затем ждёт
  каждый endpoint, который реализует `adapter.EndpointReadyWaiter`, не дольше
  `C.TCPTimeout`. Ошибка закрывает box, как ошибка `PreStart()`.
- `adapter/outbound/endpoint_stage_lx.go`: `Manager.StartEndpointStage(endpoint,
  stage)` выполняет одну стадию одного endpoint через его собственный scope
  ([SPEC 030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md)) — тот же, что у полного старта.
- `adapter/endpoint_ready_lx.go`: необязательный интерфейс
  `adapter.EndpointReadyWaiter` с методом `WaitEndpointReady(ctx)`.
- Только 1.15: `protocol/masque/tools_ready_lx.go`, `ClientEndpoint.WaitEndpointReady`:
  будит уснувший туннель ([SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md)), как это делает dial, возобновляет
  `on_demand`, затем ждёт клиента туннеля. Тест: `protocol/masque/tools_ready_lx_test.go`.
- `protocol/openvpn/tools_ready_lx.go`, `protocol/openconnect/tools_ready_lx.go`,
  `ClientEndpoint.WaitEndpointReady`: ждёт клиента туннеля, затем — пока endpoint
  применит конфигурацию туннеля, она приходит отдельно. На 1.15 туннель с
  `on_demand` сначала возобновляется.
- Только 1.15: `protocol/ikev2/tools_ready_lx.go`, `protocol/sstp/tools_ready_lx.go`:
  возобновляют туннель с `on_demand` и ждут клиента туннеля; он настраивает
  endpoint до того, как сообщает о готовности.
- Тесты этих четырёх: `tools_ready_lx_test.go` рядом с каждым, без сети, на
  поддельных часах.
- Тест: `lx-test/startclose/tools_endpoint_start_lx_test.go`
  (`TestToolsEndpointStart_LX`), три endpoint WireGuard с мёртвым пиром, без
  сети; пакет гоняет `lx-ci`.

## Приёмка

1. Тест: после pre-start dial через туннельный endpoint возвращает «not ready
   yet»; после нового шага — нет.
2. В том же тесте: endpoint, который не назван и не входит в цепочку `detour`,
   остаётся не запущенным.
3. Тег outbound, за которым нет endpoint, и пустой тег ничего не запускают и не
   возвращают ошибку. Outbound, чей `detour` ведёт на endpoint, поднимает этот
   endpoint, endpoint за таким outbound — тоже; группа — нет
   (`TestToolsEndpointStartThroughOutbound_LX`).
4. На плате, 1.15: `tools fetch -o <masque-client>` против живого WARP
   возвращает страницу; было `endpoint is not ready yet`.
5. На плате, 1.14: `tools fetch -o <wireguard>` против живого WARP возвращает
   страницу; было `WireGuard is not ready yet`.
6. На плате: `tools fetch` без `-o` и с прокси-outbound работает как раньше.

## Не закрыто

- Группы с туннельными участниками, см. выше.
- `tailscale`: команда поднимает узел, но не ждёт, пока он подключится. Если
  адрес уже сохранён в каталоге состояния, соединение уходит и ждёт само. Если
  нет (первый вход, пустой каталог состояния), команда сразу падает: `missing
  Tailscale IPv4 address` или `missing Tailscale IPv6 address` на 1.14, `missing
  Tailscale address for <destination>` на 1.15.
- `openvpn-client` и `openconnect`, которым нужен ответ пользователя (одноразовый
  код, вход через браузер): внутри команды ответить некому, она заканчивается
  через 15 секунд.
- `sstp-client` и `sstp-server` не входят в сборки форка (тег `with_sstp`):
  конфиг отклоняется с `SSTP is not included in this build, rebuild with -tags
  with_sstp`.

## Условие снятия

Команды `tools` апстрима сами поднимают endpoint из `-o`, или endpoint
становятся готовыми на стадии start. Тогда вставка в `cmd/sing-box/cmd_tools.go`
и lx-файлы удаляются. На каждом мерже смотреть `createPreStartedClient()` и
стадию, на которой `protocol/wireguard/endpoint.go` и `protocol/masque/client.go`
поднимают устройства.
