# SPEC: 052 — NETSTACK_CONNECT_DEADLINE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug-class) — хрупкость апстрима (netstack-дайлы без предохранителя), чиним у себя |
| Статус | C (complete) — фикс в дереве, юнит-тесты (бюджет, blackhole-дайл через общий стековый девайс) + стендовая верификация пройдены (стенд — на линии 1.14) |
| Ветка | `lx` |
| Base | `afedb23aa` (v1.14.0-lx.20) |
| Связанные | Полевой дамп 2026-08-06 (CPH2411): 16 дайлов припаркованы в `DialTCPWithBind` на одном WARP-эндпоинте; исследование — [RESEARCH.md](RESEARCH.ru.md) |

**Touches:** реестр HOTFIXES (новая строка). Промисы других фич не затронуты; [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)/[050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) — совместимость разобрана ниже.

## Why

До этой задачи TCP-дайлы через собственный сетевой стек эндпоинта были единственным классом путей
дайла в ядре без таймаута. На линии 1.15 такой стек везде один — `tun.Go` из
sing-tun (апстрим убрал gVisor). Пути: WG/AWG-эндпоинт
(`transport/wireguard/device_stack.go`), общий стековый девайс
`transport/device/stack.go` (openvpn, openconnect, MASQUE-эндпоинты), tailscale
(`protocol/tailscale/endpoint.go`) и аутбаунд tailcat
(`protocol/tailscale/tailcat_outbound.go`); все кончаются вызовом `DialTCP`
стека. `C.TCPConnectTimeout` (5s) живёт в
одном месте — в системном `net.Dialer`; стековые пути через него не идут, и
ни один слой выше (route, группы, detour, tun-инбаунд) не ставит дедлайн на ctx
пользовательского дайла. Единственная граница — собственное расписание SYN
стека. В sing-tun это первый повтор через 1с, дальше удвоение, 6 попыток
(`goSynRetransmit`/`goSynAttempts` в `submodules/sing-tun/stack_go_dial.go`):
1+2+4+8+16+32 = **~63 секунды** по константам, на стенде не мерилось. На линии
1.14 бэкофф gVisor давал **~127 секунд** (стенд: `2m7.065s`); история — в
[HISTORY.md](HISTORY.md).

Для пользователя узел, который молча теряет пакеты (Wi-Fi режет UDP к WARP,
узел мёртв, радио заснуло), выглядит как зависание: каждый дайл длится минуту и больше без
ошибки, группе не на что реагировать, приложения по своим
таймаутам ретраят в тот же мёртвый узел. Для домена с N адресами `DialSerial` ждёт до N раз дольше. Так устроен
апстрим (файл совпадает байт-в-байт), это не lx-регрессия. QUIC-аутбаунды не
затронуты: у quic-go свой 5s-дефолт.

## Design

Один одноразовый connect-дедлайн **C.TCPTimeout (15s)** в leaf-шве — прямо
перед `DialTCP` стека, только в TCP-ветке:

```go
ctx, cancel := ConnectContextLx(ctx) // lx: SPEC 052 — bound the connect phase
defer cancel()
```

Бюджет и обоснование живут в одном месте — в lx-файле
[transport/device/connect_deadline_lx.go](../../../transport/device/connect_deadline_lx.go)
(`ConnectContextLx`). В апстримных файлах шов — вставка в 2 строки (при мерже она даёт явный
конфликт, а не молчаливое автослияние, урок [SPEC 051](../051-UPSTREAM_MERGES/SPEC.ru.md)). Швы:

- **Общий стековый девайс** — TCP-ветка `stackDevice.DialContext` в
  [transport/device/stack.go](../../../transport/device/stack.go). Ею покрыт
  каждый пользователь `device.New` в режиме стека по умолчанию: openvpn,
  openconnect и апстримные MASQUE-эндпоинты (`protocol/masque/client.go`,
  `protocol/masque/server.go`). С включённым `system` TCP идёт через
  системный дайлер, у которого есть свой `C.TCPConnectTimeout`.
- **WireGuard/AWG** — TCP-ветка `stackDevice.DialContext` в
  [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go),
  через пересылку `connectContextLx`
  ([transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go)).
- **Tailscale** — TCP-ветка перед `t.stack.DialTCP` в
  [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go) и
  TCP-ветка `tailcatDialer.DialContext` в
  [protocol/tailscale/tailcat_outbound.go](../../../protocol/tailscale/tailcat_outbound.go)
  (после `acquire`: подъём туннеля в бюджет не входит), через пересылку
  `connectContextLx`
  ([protocol/tailscale/connect_deadline_lx.go](../../../protocol/tailscale/connect_deadline_lx.go)).

Все швы несут маркер `// lx: SPEC 052`. На каждом сайте ctx используется только
самим вызовом дайла (`GoConn` из sing-tun его не держит: `DialTCP` использует
ctx только в `awaitHandshake`), поэтому дедлайн не может пережить connect.

Решения, каждое — ответ на верифицированную ловушку (реестр S1–S6 в
[RESEARCH.md](RESEARCH.ru.md)):

- **15s = бюджет проб, не 5s** (S5, S3). Health-check группы дайлит с
  `C.TCPTimeout`; если пользовательский дедлайн ниже пробного,
  медленный, но живой узел проходит пробы, а все пользовательские дайлы через
  него падают: узел, который работал медленно, не работает совсем.
  Общая константа держит бюджеты в связке. Замеренный легитимный потолок —
  cold L3 (teardown→rebuild+handshake+SYN) **4.8s при RTT≈0**, в поле с одним
  потерянным initiation (+5s retry) — 8–10s; двойные туннели (vless-over-WARP)
  туда же. 5s резал бы свои же пробуждения, 15s накрывает с запасом.
- **Leaf select — единственный безопасный шов** (S1). Дедлайн привязан к
  connect-фазе через `defer cancel()` и не может пережить её в
  возвращённом conn. Ctx-дедлайн любым слоем выше переживает установку и
  убивает долгоживущие стримы — класс [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) (XHTTP привязывает stream-one
  request к dial-ctx).
- **Бюджет на каждый адрес.** Дедлайн стоит на каждом connect, поэтому в
  `DialSerial`-цепочке каждый адрес получает свой бюджет; мёртвый первый AAAA
  не расходует бюджет живого A-фолбэка.
- **UDP не трогаем.** Netstack-«дайл» UDP локален (сети не ждёт) — висеть
  нечему; мёртвый путь виден только протоколу выше (QUIC/DNS несут свои таймеры);
  без connect-фазы любой дедлайн стал бы дедлайном сессии и резал здоровые
  долгоживущие потоки.
- **Ранний родительский дедлайн побеждает** (`context.WithTimeout` не
  продлевает). Истечение отдаёт `context.DeadlineExceeded` — отличим от
  `context.Canceled` отмены вызывающим, задел под классификацию ошибок.

### Чего эта задача не делает

Реакция группы на ошибки (переселект с мёртвого узла) — отдельная работа: там ловушки S2 (неклассифицированная ошибка → пинг-понг + Interrupt всех
соединений) и S6 (реакция пробингом → wake-storm спящих эндпоинтов, ломает
[SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)), плюс перекрытие с авто-спасением LxBox §308. Директива владельца
для неё: временные дельты на demand-пути, не тикающие таймеры. Этот SPEC даёт
такой реакции входные данные: ошибка появляется за 15с.

## Верификация

- **Юнит-тесты** ([connect_deadline_lx_test.go](../../../transport/device/connect_deadline_lx_test.go)):
  `TestConnectContextLx_budget` фиксирует бюджет ≈ `C.TCPTimeout` и
  невозможность продления раннего родителя. `TestStackDeviceDialBlackhole`
  дайлит через общий стековый девайс, исходящие пакеты которого выбрасываются:
  дайл кончается `context.DeadlineExceeded` через ~15с; без шва на 20-й секунде
  он ещё висит. У швов WireGuard и tailscale своего blackhole-теста нет: они
  зовут ту же функцию на том же стеке `tun.Go`.
- **Стенд** (на линии 1.14, стек gVisor; desktop-бинарь + локальный WG-пир, метод в RESEARCH.md):
  blackhole-дайл (peer → TEST-NET-1) — было `2m7.065s`, стало **`15.050s`**;
  контроль после фикса без регрессий: warm-дайлы 0.007–0.05s, wake из
  idle-suspend работает (`lx idle: wake by=dial`, дайл 0.017s). До-фиксовые
  базовые длительности (warm 0.19–0.55s, cold L2/L3) — в RESEARCH.md §E2.
- **Уточнение бюджета** (адверсариальная проверка): [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) cold-wake
  (rebuild/Resume в `resumeOnDial`) выполняется ДО leaf-дайла и в 15s-бюджет
  НЕ входит — бюджет покрывает только handshake+SYN, то есть запас больше
  заявленного. Пробы urltest: внешний probe-дедлайн (тот же
  `C.TCPTimeout`, но взведён раньше) всегда срабатывает первым или вровень —
  двойной отмены нет, поведение проб не изменено.

## Файлы

- [transport/device/connect_deadline_lx.go](../../../transport/device/connect_deadline_lx.go) — бюджет + обоснование (lx-owned)
- [transport/device/connect_deadline_lx_test.go](../../../transport/device/connect_deadline_lx_test.go) — тест бюджета и blackhole-тест
- [transport/device/stack.go](../../../transport/device/stack.go), [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go), [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go), [protocol/tailscale/tailcat_outbound.go](../../../protocol/tailscale/tailcat_outbound.go) — 2-строчные швы (апстримные файлы)
- [transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go), [protocol/tailscale/connect_deadline_lx.go](../../../protocol/tailscale/connect_deadline_lx.go) — пересылки в `ConnectContextLx` (lx-owned)
- [transport/wireguard/client_bind.go](../../../transport/wireguard/client_bind.go) — не точка вызова: таймаут detour-дайла [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) берёт тот же бюджет `C.TCPTimeout` и ссылается сюда
