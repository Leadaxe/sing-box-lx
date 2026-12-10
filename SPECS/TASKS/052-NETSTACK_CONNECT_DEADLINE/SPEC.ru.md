# SPEC: 052 — NETSTACK_CONNECT_DEADLINE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug-class) — хрупкость апстрима (netstack-дайлы без предохранителя), чиним у себя |
| Статус | C (complete) — фикс в дереве, юнит + стендовая верификация пройдены (стенд — на линии 1.14); на `lx-1.15` OpenVPN и OpenConnect не покрыты, см. Design |
| Ветка | `lx` |
| Base | `afedb23aa` (v1.14.0-lx.20) |
| Связанные | Полевой дамп 2026-08-06 (CPH2411): 16 дайлов припаркованы в `DialTCPWithBind` на одном WARP-эндпоинте; исследование природы — [RESEARCH.md](RESEARCH.ru.md) |

**Touches:** реестр HOTFIXES (новая строка). Промисы других фич не затронуты; SPEC 020/041/050 — совместимость разобрана ниже.

## Why

**TCP-дайлы через собственный сетевой стек эндпоинта — единственный класс путей
дайла в ядре без таймаута.** На линии 1.15 такой стек везде один — `tun.Go` из
sing-tun (апстрим убрал gVisor). Пути: WG/AWG-эндпоинт
(`transport/wireguard/device_stack.go`), общий стековый девайс
`transport/device/stack.go` (openvpn, openconnect и наш аутбаунд `masque` через
`protocol/masque/device_lx.go`) и tailscale (`protocol/tailscale/endpoint.go`);
все кончаются вызовом `DialTCP` стека. `C.TCPConnectTimeout` (5s) живёт ровно в
одном месте — в системном `net.Dialer`; стековые пути его обходят структурно, и
ни один слой выше (route, группы, detour, tun-инбаунд) не ставит дедлайн на ctx
пользовательского дайла. Единственная граница — собственное расписание SYN
стека. В sing-tun это первый повтор через 1с, дальше удвоение, 6 попыток
(`goSynRetransmit`/`goSynAttempts` в `submodules/sing-tun/stack_go_dial.go`):
1+2+4+8+16+32 = **~63 секунды** по константам, на стенде не мерилось. На линии
1.14 бэкофф gVisor давал **~127 секунд** (стенд: `2m7.065s`); история — в
[HISTORY.md](HISTORY.md).

Итог для пользователя: любая тихая чёрная дыра (Wi-Fi зарезал UDP к WARP,
мёртвый узел, заснувшее радио) превращается в «всё молча висит» — каждый дайл
стоит минуту и больше без ошибки, группе не на что реагировать, приложения по
своим таймаутам ретраят в тот же мёртвый узел. Домены хуже: `DialSerial` по
адресам — до N раз дольше. Это унаследованный апстрим-дизайн (файл байт-в-байт), не lx-регрессия;
QUIC-аутбаунды спасены случайно (у quic-go свой 5s-дефолт).

## Design

Один одноразовый connect-дедлайн **C.TCPTimeout (15s)** в leaf-шве — TCP-ветка
`stackDevice.DialContext` в
[transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go),
прямо перед `w.stack.DialTCP`:

```go
connectCtx, cancel := connectContextLx(ctx) // lx: SPEC 052 — bound the connect phase
defer cancel()
```

Логика и обоснование — в lx-файле
[transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go)
(`connectContextLx`); в апстримном файле — вставка в 2 строки (громкий конфликт
при мерже вместо тихого склеивания, урок SPEC 051).

Ещё два пути несут тот же одноразовый шов inline
(`context.WithTimeout(ctx, C.TCPTimeout)` + `defer cancel()`, только TCP):
аутбаунд `masque` — `tunnelDevice.DialContext` в
[protocol/masque/device_lx.go](../../../protocol/masque/device_lx.go), обёртка
над общим стековым девайсом `transport/device`; tailscale — TCP-ветка перед
`t.stack.DialTCP` в
[protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go)
(маркер `// lx: SPEC 052`). На каждом сайте ctx используется только самим
вызовом дайла (`GoConn` из sing-tun его не держит: `DialTCP` использует ctx
только в `awaitHandshake`), S1-безопасность идентична основному шву.

**На линии 1.15 не покрыты: openvpn и openconnect.** На 1.14 шов стоял inline
в их собственных стековых файлах; апстрим 1.15 эти файлы удалил, и оба
эндпоинта в режиме стека по умолчанию (`system` выключен) теперь дайлят через `stackDevice.DialContext` из
[transport/device/stack.go](../../../transport/device/stack.go), а тот отдаёт
в `d.stack.DialTCP` ctx вызывающего без дедлайна.
`context.WithTimeout(ctx, C.TCPTimeout)` в их `waitReady` ограничивает только
ожидание готовности эндпоинта и до дайла не доходит. TCP-дайл через них
ограничен лишь расписанием SYN стека (~63с). План переноса
([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) §3) требовал перенести
смысл на новый стек; для этих двух это не сделано. Тем же путём без предела
идут стековые пути, которые появились в 1.15 и шва не имели никогда:
апстримные MASQUE-эндпоинты (`protocol/masque/client.go`,
`protocol/masque/server.go`, голый `device.New`) и аутбаунд tailcat
(`protocol/tailscale/tailcat_outbound.go`, ctx без дедлайна в `DialTCP`).

Решения, каждое — ответ на верифицированную ловушку (реестр S1–S6 в
[RESEARCH.md](RESEARCH.ru.md)):

- **15s = бюджет проб, не 5s** (S5, S3). Health-check группы дайлит с
  `C.TCPTimeout`; пользовательский дедлайн ниже пробного открывает вилку:
  медленный-но-живой узел проходит пробы, а все пользовательские дайлы через
  него падают — перманентный outage там, где сегодня «медленно, но работает».
  Общая константа держит бюджеты в связке. Замеренный легитимный потолок —
  cold L3 (teardown→rebuild+handshake+SYN) **4.8s при RTT≈0**, в поле с одним
  потерянным initiation (+5s retry) — 8–10s; двойные туннели (vless-over-WARP)
  туда же. 5s резал бы свои же пробуждения, 15s накрывает с запасом.
- **Leaf select — единственный безопасный шов** (S1). Дедлайн привязан к
  connect-фазе через `defer cancel()` и физически не может пережить её в
  возвращённом conn. Ctx-дедлайн любым слоем выше переживает установку и
  убивает долгоживущие стримы — класс SPEC 050 (XHTTP привязывает stream-one
  request к dial-ctx).
- **Per-address бюджет — бесплатно.** Дедлайн на каждый connect ⇒ в
  `DialSerial`-цепочке каждый адрес получает свой бюджет; мёртвый первый AAAA
  не съедает бюджет живого A-фолбэка.
- **UDP не трогаем.** Netstack-«дайл» UDP локален (сети не ждёт) — висеть
  нечему; мёртвость видна только протоколу выше (QUIC/DNS несут свои таймеры);
  без connect-фазы любой дедлайн стал бы дедлайном сессии и резал здоровые
  долгоживущие потоки.
- **Ранний родительский дедлайн побеждает** (`context.WithTimeout` не
  продлевает). Истечение отдаёт `context.DeadlineExceeded` — отличим от
  `context.Canceled` отмены вызывающим, задел под классификацию ошибок.

### Что сознательно НЕ делаем здесь

Реакция группы на ошибки (переселект с мёртвого узла) — **отдельная работа**:
там ловушки S2 (неклассифицированная ошибка → пинг-понг + Interrupt всех
соединений) и S6 (реакция пробингом → wake-storm спящих эндпоинтов, ломает
SPEC 020), плюс перекрытие с авто-спасением LxBox §308. Директива владельца
для неё: временные дельты на demand-пути, не тикающие таймеры. Этот SPEC лишь
гарантирует, что ошибка появляется за 15с — реакции есть на чём работать.

## Верификация

- **Юнит** ([connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go)):
  `TestConnectContextLx_budget` фиксирует бюджет ≈ `C.TCPTimeout` и
  невозможность продления раннего родителя. Blackhole-тест (SYN в никуда,
  рубится ctx) работал на channel-эндпоинте gVisor и ушёл вместе с ним — см.
  [HISTORY.md](HISTORY.md); на линии 1.15 blackhole-теста нет, и у inline-швов
  в masque и tailscale своего теста нет.
- **Стенд** (на линии 1.14, стек gVisor; desktop-бинарь + локальный WG-пир, метод в RESEARCH.md):
  blackhole-дайл (peer → TEST-NET-1) — было `2m7.065s`, стало **`15.050s`**;
  контроль после фикса без регрессий: warm-дайлы 0.007–0.05s, wake из
  idle-suspend работает (`lx idle: wake by=dial`, дайл 0.017s). До-фиксовые
  базовые длительности (warm 0.19–0.55s, cold L2/L3) — в RESEARCH.md §E2.
- **Уточнение бюджета** (адверсариальная проверка): SPEC 020 cold-wake
  (rebuild/Resume в `resumeOnDial`) выполняется ДО leaf-дайла и в 15s-бюджет
  НЕ входит — бюджет покрывает только handshake+SYN, т.е. запас ещё
  консервативнее заявленного. Пробы urltest: внешний probe-дедлайн (тот же
  `C.TCPTimeout`, но взведён раньше) всегда срабатывает первым или вровень —
  двойной отмены нет, поведение проб не изменено.

## Файлы

- [transport/wireguard/connect_deadline_lx.go](../../../transport/wireguard/connect_deadline_lx.go) — логика + обоснование (lx-owned)
- [transport/wireguard/device_stack.go](../../../transport/wireguard/device_stack.go) — 2-строчный шов (апстримный файл)
- [transport/wireguard/connect_deadline_lx_test.go](../../../transport/wireguard/connect_deadline_lx_test.go) — тест бюджета
- [protocol/masque/device_lx.go](../../../protocol/masque/device_lx.go) (lx-файл), [protocol/tailscale/endpoint.go](../../../protocol/tailscale/endpoint.go) (апстримный файл, маркер `// lx: SPEC 052`) — тот же шов inline
- [transport/wireguard/client_bind.go](../../../transport/wireguard/client_bind.go) — не точка вызова: таймаут detour-дайла [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) берёт тот же бюджет `C.TCPTimeout` и ссылается сюда
