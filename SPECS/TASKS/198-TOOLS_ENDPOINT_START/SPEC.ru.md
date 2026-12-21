# SPEC: 198 — TOOLS_ENDPOINT_START

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|-------|-------|
| Тип | B (баг) — `sing-box tools fetch -o <tag>` и другие команды `tools` не выходят через туннельный endpoint: ответ `endpoint is not ready yet` |
| Статус | I (реализовано) — в `lx` и `lx-1.15`, не выпущено. Проверено: тесты форка на обеих линиях (приёмка 1–3; на 1.15 ещё ожидание `masque-client` с сервером в памяти: ожидание заканчивается, когда туннель поднят, `on_demand` будится, туннель, который не поднимается, заканчивает ожидание по сроку); бинарь 1.14, `tools fetch -o <wireguard>` с мёртвым пиром: ждёт рукопожатия и заканчивается по таймауту, без «not ready yet». Не проверено: плата (приёмка 4–6) |
| Источник | [issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102), найдено 2026-12-21 при проверке узла `masque-client` командой `tools fetch`. Команда владельца 2026-12-21: написать спеку, код и прогнать на плате |
| Линии | 1.14 (`lx`) и 1.15 (`lx-1.15`). Ожидание туннеля `masque-client` — только на 1.15: endpoint есть только там |

## Проблема

Что видит пользователь: в конфиге есть туннельный endpoint (`wireguard`, `tailscale`,
`masque-client`, `openvpn`, `openconnect`, `ikev2`, `sstp`); команда

```
sing-box -c config.json tools fetch -o <endpoint tag> https://example.com
```

сразу падает:

| Endpoint | Сообщение |
|---|---|
| `masque-client` | `endpoint is not ready yet` |
| `wireguard` | `WireGuard is not ready yet` |
| `tailscale` | `Tailscale is not ready yet` |

Тот же конфиг под `sing-box run` работает. То же с `tools connect`,
`tools synctime`, `tools stun` и `tools networkquality`: все пять берут box из
одного места.

Почему. Команды `tools` запускают box не полностью. Они останавливаются после
pre-start: каждый компонент инициализирован, outbound, DNS и роутер прошли
стадию start. Прокси-outbound после этого готов. Туннельный endpoint нет: он
поднимает устройство стадией позже, на post-start, до которой команды `tools`
не доходят.

Причина апстримная: файлы `tools` в форке не отличаются от апстрима, и
post-start как стадия endpoint тоже апстримный.

## Поведение

| Было | Стало |
|---|---|
| `-o <туннельный endpoint>` сразу падает с «not ready yet» | команда поднимает этот endpoint и выходит через него |

После pre-start команда `tools` с `-o <tag>`:

1. Ищет тег среди endpoint. Тег outbound или отсутствие `-o` ничего не меняют:
   команда работает как в апстриме.
2. Собирает endpoint, от которых названный зависит через `detour`, напрямую или
   через другие endpoint. Outbound в этой цепочке уже запущены.
3. Проводит каждый собранный endpoint, зависимости первыми, через стадии,
   которые полный старт выполняет после стадии start. Остальные endpoint
   конфига не трогает.
4. Если endpoint умеет сообщить, что туннель поднят, ждёт этого не дольше
   TCP-таймаута ядра (`C.TCPTimeout`). На 1.15 так умеет `masque-client`; без
   ожидания он сразу отказывает в первом соединении, потому что туннель
   поднимается в фоне. Таймаут заканчивает команду ошибкой с именем endpoint.

Endpoint закрываются вместе с box по окончании команды, как всё остальное.

Что заметит пользователь: команда с `-o <туннельный endpoint>` работает; для
узла `masque-client` она сначала ждёт туннель, обычно меньше секунды.

Опции нет.

### Что стоит знать пользователю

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
- `box_lx_tools_endpoint.go`: `Box.StartToolsEndpoint(tag)`. Собирает endpoint и
  его endpoint-зависимости через `detour` (зависимости первыми), проводит
  каждый через стадии post-start и started менеджером endpoint, затем ждёт
  каждый endpoint, который реализует `adapter.EndpointReadyWaiter`, не дольше
  `C.TCPTimeout`. Ошибка закрывает box, как ошибка `PreStart()`.
- `adapter/endpoint/manager_stage_lx.go`: `Manager.StartEndpointStage(endpoint,
  stage)` выполняет одну стадию одного endpoint через его собственный scope
  (SPEC 030) — тот же, что у полного старта.
- `adapter/endpoint_ready_lx.go`: необязательный интерфейс
  `adapter.EndpointReadyWaiter` с методом `WaitEndpointReady(ctx)`.
- Только 1.15: `protocol/masque/tools_ready_lx.go`, `ClientEndpoint.WaitEndpointReady`:
  будит уснувший туннель (SPEC 110), как это делает dial, возобновляет
  `on_demand`, затем ждёт клиента туннеля. Тест: `protocol/masque/tools_ready_lx_test.go`.
- Тест: `lx-test/startclose/tools_endpoint_start_lx_test.go`
  (`TestToolsEndpointStart_LX`), три endpoint WireGuard с мёртвым пиром, без
  сети; пакет гоняет `lx-ci`.

## Приёмка

1. Тест: после pre-start dial через туннельный endpoint возвращает «not ready
   yet»; после нового шага — нет.
2. В том же тесте: endpoint, который не назван и не входит в цепочку `detour`,
   остаётся не запущенным.
3. Тег outbound и пустой тег ничего не запускают и не возвращают ошибку.
4. На плате, 1.15: `tools fetch -o <masque-client>` против живого WARP
   возвращает страницу; было `endpoint is not ready yet`.
5. На плате, 1.14: `tools fetch -o <wireguard>` против живого WARP возвращает
   страницу; было `WireGuard is not ready yet`.
6. На плате: `tools fetch` без `-o` и с прокси-outbound работает как раньше.

## Не закрыто

- Группы с туннельными участниками, см. выше.
- `tailscale`, `openvpn`, `openconnect`, `ikev2`, `sstp`: проходят тот же шаг,
  но живой сервер для них не использовался.

## Условие удаления

Команды `tools` апстрима сами поднимают endpoint из `-o`, или endpoint
становятся готовыми на стадии start. Тогда вставка в `cmd/sing-box/cmd_tools.go`
и lx-файлы удаляются. На каждом мерже смотреть `createPreStartedClient()` и
стадию, на которой `protocol/wireguard/endpoint.go` и `protocol/masque/client.go`
поднимают устройства.
