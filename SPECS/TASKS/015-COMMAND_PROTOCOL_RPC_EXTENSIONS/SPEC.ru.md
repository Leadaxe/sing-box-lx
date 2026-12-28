# SPEC: 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — расширения libbox command-протокола (CONSTITUTION §3.6) |
| Статус | C (complete) — все вызовы отгружены: `URLTestOutbound` + `GetRules` в `v1.14.0-lx.1-rc.2`; `GetGroups`/`GetOutbounds` + фикс `len<2` в `v1.14.0-lx.1-rc.4`; `URLTestOutbound` cancel-fix (ctx-bind, §3.6) — в релизах с `v1.14.0-lx.1`. Слой 2 (масс-отмена) разблокирован на клиенте без правок биндинга (отдельный ping-client + `Disconnect()`); LxBox-фидбэк закрыт. С `v1.14.4-lx.40` `URLTestOutbound` не пишет в хранилище записей, а статус группы отдаёт `selected_udp` (решения владельца 2026-11-30, [SPEC 168](../019-URLTEST/HISTORY.md#task-168)); поведение до этого — в [HISTORY.md](HISTORY.md) |

Спека описывает доработки нативного libbox CommandClient (gRPC `StartedService`), без которых UI LxBox не работает после переезда с Clash API. Сам переезд — [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md).

Пять RPC-доработок, все одного класса §3.6 (handler'ы за `with_lx_command` по образцу `daemon/started_service_usbip{,_stub}.go`, шов в `.proto` под `// lx:`-маркером, логика в `*_lx.go`):

| # | RPC / фикс | Назначение | Статус |
|---|-----------|-----------|--------|
| 1 | `URLTestOutbound` | per-node delay-тест (outbound/endpoint), URL + timeout, синхронный ответ | ✅ rc.2 |
| 2 | `GetRules` | снапшот таблицы правил (route + DNS) | ✅ rc.2 |
| 3 | `GetGroups` | unary pull-снапшот групп (дыра pull vs push) | ✅ rc.4 |
| 4 | `GetOutbounds` | unary pull-снапшот плоского списка узлов | ✅ rc.4 |
| 5 | фикс `len<2` в `readGroups()` | upstream-баг: группы с 0–1 узлом молча теряются | ✅ rc.4 |

Scope: client/command-сторона only (§3.1 client-only, §3.6 п.1 «только мост»). Build-tag: `with_lx_command`.

**Что из этого — дефекты апстрима (см. §7):** #3/#4 (pull-геттеры) и #5 (`len<2`), от lx они не зависят. Все пять доработок остаются в нашем дереве: контрибуции в апстрим форку недоступны.

## Оглавление

- [1. Проблема / контекст](#1-проблема--контекст)
- [2. Общая инфраструктура (§3.6 класс)](#2-общая-инфраструктура-36-класс)
- [3. RPC](#3-rpc)
- [4. Критерии приёмки](#4-критерии-приёмки)
- [5. Вне скоупа](#5-вне-скоупа)
- [6. Ссылки](#6-ссылки)
- [7. Что из этого — дефекты апстрима](#7-что-из-этого--дефекты-апстрима)

---

## 1. Проблема / контекст

LxBox переехал с Clash API на нативный CommandClient ([SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md): `with_clash_api` удалён в `v1.14.0-lx.1-rc.1`). До этой задачи нативный CommandClient не давал четырёх вещей, которые были в Clash API и нужны UI (ниже — состояние на тот момент):

- **Per-node delay-тест.** Существующий `rpc URLTest` ([daemon/started_service.go](../../../daemon/started_service.go)) принимает только группу (hard type-assert на `adapter.OutboundGroup`, отказ «outbound is not a group»), меряет захардкоженным `https://www.gstatic.com/generate_204`, без таймаута, результат уходит только в стрим. Clash `/proxies/{name}/delay?url=&timeout=` ([experimental/clashapi/proxies.go:187](../../../experimental/clashapi/proxies.go)) умел: одиночный узел, произвольный URL, таймаут, синхронный ответ.
- **Таблица правил.** Clash `/rules` ([experimental/clashapi/rules.go:24](../../../experimental/clashapi/rules.go)) отдавал `router.Rules()` как `{type, payload, proxy}`. В CommandClient аналога нет.
- **Pull-снапшот групп/узлов.** Clash был pull: `GET /proxies` — дёрнул в любой момент, получил снапшот. CommandClient — push-only: группы приходят лишь стримом `SubscribeGroups`/`SubscribeOutbounds`. Если стартовый push не доехал (стрим не открылся из-за гонки фаз сервиса) — перезапросить нечем (см. §3.3).
- **Баг потери групп.** `readGroups()` молча выбрасывает группы с 0–1 узлом (`len<2`) — нарушает Clash-паритет, прячет одно-узловые селекторы (см. §3.5).

Движок и хранилища это уже умеют: `urltest.URLTest(ctx, link, detour)` принимает URL и `ctx`-deadline; `adapter.Router.Rules()` публичен; `s.readGroups()` существует. Не хватает только проброса через gRPC (§3.6 «мост»: проброс существующей возможности ядра, не новая подсистема).

По CONSTITUTION §3.1(а) фича легальна: (а1) нужна LxBox; (а2) недоступна в нашем канале — была в upstream лишь через вырезанный Clash API (либо отсутствует как pull); (а3) свой дифф (швы в `.proto`/интерфейсы + handler'ы в `_lx.go`) дешевле, чем вернуть весь HTTP-сервер `with_clash_api`.

---

## 2. Общая инфраструктура (§3.6 класс)

### 2.1 Build-tag `with_lx_command` (§3.6 п.3)
- Реальные handler'ы — за `//go:build with_lx_command`; файл-близнец `*_stub.go` за `//go:build !with_lx_command` возвращает `codes.Unimplemented` (образец: `daemon/started_service_usbip{,_stub}.go`).
- Без тега сборка поведенчески эквивалентна upstream (новые RPC не обслуживаются). Регистрация самих RPC в `service` сгенерирована из `.proto` всегда — гейтится только рукописный handler.
- Тег в `LX_FFI_TAGS_ADD` ([`Makefile.lx`](../../../Makefile.lx), цель `lx-libbox`) — иначе RPC не попадёт в `libbox.aar`. Для десктопа — в `LX_TAGS` (`Makefile.lx`).

### 2.2 Детерминированная регенерация proto (§3.6 п.5)
Генерация была невоспроизводима: `make proto` ([Makefile](../../../Makefile)) шеллит системный `protoc` из PATH, `proto_install` ставит `protoc-gen-go@latest` / `protoc-gen-go-grpc@latest`.
- В `Makefile.lx` добавлены `lx-proto-install` / `lx-proto` с зафиксированными версиями: `protoc-gen-go` = v1.36.11 (= go.mod `google.golang.org/protobuf`), `protoc-gen-go-grpc` = v1.5.1 (под `grpc.SupportPackageIsVersion9`). `protoc` — внешняя зависимость (`brew install protobuf`); генератор `cmd/internal/protogen` его драйвит и срезает version-баннер (`NormalizeGeneratedProtoFile`) — номер сборки `protoc` не течёт. `gofumpt -w` нормализует импорты. Регенерация идемпотентна (повторный прогон — нулевой дифф).
- `*.pb.go` / `*_grpc.pb.go` — машинный вывод, руками не правятся, маркеров не несут; на ребейзе регенерируются из смерженного `.proto`, не мёржатся текстом.
- **Цена pinned-тулчейна (audited):** committed `.pb.go` исторически сгенерированы иным тулчейном, чем пин. Первая регенерация под пином — помимо `daemon/started_service.*` — косметически переписывает соседние generated-файлы того же `make proto`-набора: `daemon/managed_service.{pb,_grpc.pb}.go`, `experimental/v2rayapi/stats.{pb,_grpc.pb}.go`, `transport/v2raygrpc/stream.{pb,_grpc.pb}.go` (`(Enum)(0)`→`Enum(0)`, `status.Error`→`Errorf`, import-order). Разовая нормализация; дальше воспроизводимо.

### 2.3 CI-инвариант (§3.6 п.7)
В `lx-ci.yml` — обе сборки: без `with_lx_command` (компилируется, `*_stub.go` отдаёт `Unimplemented`, поведение = upstream) и с тегом (RPC обслуживается). Usbip-паттерн делает проверку дешёвой.

---

## 3. RPC

### 3.1 `URLTestOutbound` ✅ rc.2
Шов в [daemon/started_service.proto](../../../daemon/started_service.proto), под маркером:
```proto
// lx:begin lx_command
rpc URLTestOutbound(URLTestOutboundRequest) returns (URLTestOutboundResponse) {}

message URLTestOutboundRequest {
  string outboundTag = 1;   // тег outbound ИЛИ endpoint (НЕ группы)
  string link        = 2;   // пусто → https://www.gstatic.com/generate_204
  uint32 timeout     = 3;   // 0 → дефолт ядра (без явного deadline); иначе миллисекунды
}
message URLTestOutboundResponse {
  uint32 delay = 1;         // латентность, мс (движок: uint16 → uint32 без потерь)
  string error = 2;         // "" = ок; иначе причина (not-found / timeout / dial / bad-status)
}
// lx:end lx_command
```
Handler — `daemon/started_service_command_lx.go` (+ `_stub.go`):
- **Резолв тега в обоих менеджерах:** сначала `boxService.outboundManager.Outbound(tag)`, при промахе `boxService.endpointManager.Get(tag)`. `adapter.Endpoint` встраивает `Outbound`/`N.Dialer` → endpoint передаётся в `urltest.URLTest` без обёрток. Никакого type-assert на `OutboundGroup`.
- **Таймаут и контекст:** значения (хранилище сертификатов, часы NTP) тест берёт из `boxService.ctx`, а кончается вместе с gRPC-вызовом (§3.6); `timeout == 0` → ограничен только вызовом; `> 0` → `context.WithTimeout(…, time.Duration(timeout)*time.Millisecond)` + `defer cancel()`.
- **Вызов:** `delay, err := urltest.URLTest(ctx, req.Link, detour)`.
- **Модель ошибок — всё в payload (Вариант B), `status.Error` не используется для прикладных сбоев:**
  | Ситуация | `delay` | `error` |
  |----------|---------|---------|
  | успех (в т.ч. 0 мс) | latency | `""` |
  | узел не найден | 0 | `"outbound or endpoint not found: <tag>"` |
  | тест провален (timeout/dial/bad-status) | 0 | `err.Error()` |

  Handler всегда возвращает `(resp, nil)` — транспортный gRPC-error остаётся `nil`.
- **Инвариант для клиента:** источник истины — поле `error`. `delay` валиден ⟺ `error == ""`. `delay==0 && error==""` = успех 0 мс, не ошибка (иначе воркер словит ложный фейл на быстром локальном узле).
- **Хранилище записей не трогается:** замер не пишет результат в `urlTestHistoryStorage` и не стирает запись при ошибке ([алгоритм 168](../019-URLTEST/ALGORITHM.ru.md#46-замер-из-приложения), W1). Адрес и таймаут замера задаёт приложение, а по записям группы `urltest` судят о живости узла по своему адресу; замер приложения на это влиять не должен.

**Куда попадает delay:** только в синхронный ответ вызова — для любого узла, outbound или endpoint. Потоки `SubscribeOutbounds` и `SubscribeGroups` отдают в `GroupItem.UrlTestDelay`/`UrlTestTime` записи, сделанные проверками групп и замером clash-API; замер `URLTestOutbound` в них не появляется. У endpoint вне групп запись в потоке есть, только если его проверяла группа.

Клиентский метод — `experimental/libbox/command_client_command_lx.go`:
```go
func (c *CommandClient) URLTestOutbound(outboundTag, link string, timeout int32) (URLTestOutboundResult, error)
type URLTestOutboundResult struct {
	Delay int32  // мс, валиден ⟺ Error == ""
	Error string // "" = ок; иначе причина
}
```
Возврат — структура по значению с полями `Delay` и `Error` (libbox линии 1.15 собирает sing-ffi; на линии 1.14 gomobile отдаёт объект с геттерами); параметр `timeout` (не `timeoutMs`); типы `int32`. Возвращаемый Go-`error` — только транспортный сбой; прикладной исход — в `Result.Error` (Вариант B). `timeout` в мс (`0` → дефолт).

Worker-pool (масс-пинг N узлов, concurrency=10) — в клиенте/LxBox, не в ядре: ядро меряет один узел синхронно и stateless. Отмена — см. **§3.6**: после ctx-b'a тест привязан к gRPC per-call `ctx`, отмена одного вызова рвёт один тест (per-node, как Clash); масс-отмена = отмена N pooled-вызовов на клиенте.

### 3.2 `GetRules` (route + DNS) ✅ rc.2
Шов под тем же `// lx:`-маркером:
```proto
// lx:begin lx_command
rpc GetRules(google.protobuf.Empty) returns (RuleList) {}

message Rule {
  string type    = 1;   // rule.Type()
  string payload = 2;   // rule.String()
  string action  = 3;   // rule.Action().String()
  bool   isDNS   = 4;   // false = route-rule, true = dns-rule
}
message RuleList { repeated Rule rules = 1; }
// lx:end lx_command
```
Handler (`started_service_command_lx.go`): снапшот, unary (правила статичны).
- **Route-rules:** `boxService.router.Rules()` ([adapter/router.go:21](../../../adapter/router.go), публичный) → `{type, payload, action, isDNS:false}`. Поля — как Clash `rules.go`.
- **DNS-rules:** через новый геттер (см. §3.2.1) → `{..., isDNS:true}`. `adapter.DNSRule` встраивает `Rule` → те же `Type()/String()/Action()`.

#### 3.2.1 Правка апстрим-интерфейса для DNS-rules (цена «route + DNS»)
`adapter.Router` не выставляет DNS-правила; `dns.Router.rules []adapter.DNSRule` приватно ([dns/router.go:44](../../../dns/router.go)), `adapter.DNSRouter` ([adapter/dns.go:18](../../../adapter/dns.go)) геттера не имеет. +2 тронутых апстрим-файла, оба за `// lx:`-маркером:
- `adapter/dns.go` — в `DNSRouter` добавить `Rules() []DNSRule`.
- `dns/router.go` — `func (r *Router) Rules() []adapter.DNSRule { return r.rules }`.

Clash DNS-правила не отдавал, эталона для сверки нет.

Клиент: `func (c *CommandClient) GetRules() ([]Rule, error)`.

### 3.3 `GetGroups` ✅ rc.4 — закрытие дыры pull vs push

**Проблема (pull vs push).** Clash был pull: `GET /proxies` → снапшот групп в любой момент. CommandClient — push: группы приходят только потоком `SubscribeGroups`. Стрим шлёт начальный снапшот первым `Send` (`readGroups()` до `select`), но только если открылся: `waitForStarted` ([started_service.go](../../../daemon/started_service.go)) отклоняет подписку с ошибкой, когда сервис не `STARTED`/`STARTING` (`IDLE`, `STOPPING`, `FATAL` при рестарте/реконнекте). Если стрим не открылся или порвался — перечитать нечем: клиент вынужден пересоздавать весь `screenClient` (тяжёлый `refreshScreen`, рвущий `SubscribeConnections`). **На устройстве подтверждено:** watchdog делает 2 ретрая через `refreshScreen`, группы остаются пустыми (`tunnel=connected`, трафик идёт, но `groups=[]`, `nodes=0`). Переподписка ≠ pull.

**Решение.** Unary-снапшот поверх существующего `s.readGroups()` ([started_service.go:457](../../../daemon/started_service.go)), переиспользуя существующий message `Groups` (новых message нет):
```proto
// lx:begin lx_command
rpc GetGroups(google.protobuf.Empty) returns (Groups) {}
// lx:end lx_command
```
Handler (`started_service_command_lx.go`): под `serviceAccess.RLock` проверить `serviceStatus == STARTED` (как `GetRules`; для unary правильнее вернуть ошибку сразу, чем `waitForStarted` ждать перехода фазы — клиент узнаёт причину немедленно), затем вызвать `s.readGroups()` и вернуть. Тело — калька подготовки из `SubscribeGroups`, но один `readGroups()` + `return` вместо цикла с `Send`. Ошибка при не-`STARTED` — `status.Error(codes.FailedPrecondition, ...)` (unary read-конвенция, как `GetRules`; не Вариант-B).

Клиент: `func (c *CommandClient) GetGroups() ([]OutboundGroup, error)` — те же элементы, что в `SubscribeGroups`.

### 3.3а Поля группы `mode` и `selected_udp`

В блоке `lx_command` сообщения `Group` (`GetGroups`, `SubscribeGroups`):

```proto
string mode = 7;          // "fastest" | "balancer" | "failover"; пусто у группы не типа urltest
string selected_udp = 8;  // узел для UDP, только когда он отличается от selected
```

`selected_udp` заполняется только у `urltest`-группы в режиме `fastest`, где узел для UDP
выбирается отдельно. В `failover` узел один, у `balancer` единого выбора нет, у селектора поле
пустое. Для клиента, который не знает этого поля, ничего не меняется. Режимы —
[SPEC 019](../019-URLTEST/HISTORY.md#имена-режимов).

### 3.4 `GetOutbounds` ✅ rc.4

Та же дыра pull vs push для плоского списка узлов. `SubscribeGroups` покрывает лишь узлы внутри групп; одиночные outbound и любые endpoint'ы (WG/AWG) видны только через `SubscribeOutbounds` (см. карту §3.1). Поэтому нужен и `GetOutbounds`, не только `GetGroups`.
```proto
// lx:begin lx_command
rpc GetOutbounds(google.protobuf.Empty) returns (OutboundList) {}
// lx:end lx_command
```
Handler: `readOutbounds` как отдельной функции нет (`SubscribeOutbounds` строит `OutboundList` инлайн: обход `outboundManager.Outbounds()` + `endpointManager.Endpoints()` + `LoadURLTestHistory`). Чтобы не трогать апстрим-`started_service.go` лишним рефактором — продублировать построитель в `_lx.go` и вернуть `OutboundList` (переиспользуя существующий message). `RLock` + проверка `STARTED` + `status.Error`, как `GetGroups`.

Клиент: `func (c *CommandClient) GetOutbounds() ([]OutboundGroupItem, error)`.

### 3.5 Фикс `len<2` в `readGroups()` ✅ rc.4 — upstream-баг

`started_service.go:495`:
```go
if len(g.Items) < 2 {
    continue   // ← группа с 0 или 1 узлом молча выбрасывается
}
```
Группа с одной нодой (частый кейс — `proxy → один сервер`), пустая группа, или группа, где часть нод не зарезолвилась (`!isLoaded`) и осталась одна — не попадают в `Groups`. Upstream-дефект (пришёл с рефактором `5bc0dfa9` «platform: Refactoring libbox to use gRPC-based protocol»). Clash отдавал `group.All()` без фильтра по количеству → при переезде группы с 1 узлом исчезли (видимая регрессия).

`readGroups()` — единственный источник, его зовут `SubscribeGroups` (стартовый бродкаст) и `GetGroups`. Фикс здесь покрывает оба пути.

**Фикс:** убрать условие `len(g.Items) < 2 { continue }` — группы любого размера валидны. (Если апстрим вводил его как анти-шум — обоснования в коде нет; Clash-паритет требует отдавать все.)

**Текущее состояние.** Апстрим сам смягчил фильтр до `len(g.Items) == 0` — выкидывает только группы без единого загруженного узла. У нас фильтра нет совсем, и это не за тегом: `GetGroups` и `SubscribeGroups` отдают и пустые группы. Это единственное отличие от апстрима здесь, и оно действует на любой конфиг.

### 3.6 Отмена `URLTestOutbound` (per-node cancel)

**Как было в Clash.** Отдельного «cancel»-эндпоинта (`cancelDelays`) в Clash API не было: `experimental/clashapi/proxies.go` выставлял только `GET /proxies/{name}/delay` (unary). Отмена была per-request и неявная: каждый delay-тест шёл отдельным HTTP-запросом, chi привязывал `r.Context()` к жизни этого запроса, а `getProxyDelay` оборачивал его в `context.WithTimeout(r.Context(), …)` и передавал в `urltest.URLTest(ctx, …)`. Клиент рвал/абортил HTTP-запрос → `r.Context()` отменялся → `DialContext` падал. «Отменить весь масс-пинг» = клиент абортил свои N запросов; единой серверной кнопки не существовало.

**Что сломалось при переезде.** Первая реализация `URLTestOutbound` (rc.2) привязывала тест к долгоживущему `boxService.ctx`, игнорируя gRPC per-call `ctx` хэндлера:
```go
testCtx := boxService.ctx                                  // ← живёт, пока жив весь сервис
if request.Timeout > 0 { testCtx, _ = context.WithTimeout(boxService.ctx, …) }
```
Поэтому отмена вызова на клиенте (gRPC CANCELLED / разрыв стрима) не доходила до dial: тест переживал вызов и дотухал сам. Единственным рычагом оставалось снести всё соединение (рвёт и Connections/Groups-стримы).

**Фикс (слой 1, сделано в коде).** Привязать тест к gRPC per-call `ctx` — первому аргументу хэндлера, который gRPC отменяет автоматически при отмене вызова/разрыве стрима:
```go
testCtx, cancel := probeContext(boxService.ctx, ctx)       // ← значения ядра, кончается с gRPC-вызовом
defer cancel()
if request.Timeout > 0 { testCtx, cancel = context.WithTimeout(testCtx, …); defer cancel() }
```
Значения берутся из ядра ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96), 2026-12-21): в одном `ctx` вызова нет ни хранилища сертификатов, ни часов NTP, и HTTPS-тест отказывал корню из секции `certificate`.
Это дословный аналог Clash (`r.Context()` → `testCtx`): отмена одного вызова обрывает один тест на его dial/handshake, не трогая остальные стримы. `boxService` ниже всё ещё нужен (резолв тега, история). Тронуты только `daemon/started_service_command_lx.go` (handler) + комментарий в `experimental/libbox/command_client_command_lx.go`.

**Отмена масс-пинга (слой 2, на клиенте) — через отдельный ping-client.** По фидбэку LxBox: биндинг libbox не экспонирует per-call cancel — у `urlTestOutbound(tag, link, timeoutMs)` нет cancel-параметра/handle, а Go-`CommandClient` держит один `c.ctx` на все вызовы инстанса (`getClientForCall` → общий `c.ctx`, один `c.cancel`). Поэтому «per-call `call.cancel()`» нереализуемо на текущем биндинге — единственный рычаг caller'а — `Disconnect()`.

Решение без правок биндинга: держать отдельный `CommandClient`-инстанс под масс-пинг (`pingClient ≠ statusClient/screenClient`). Каждый `NewCommandClient` поднимает свой `c.ctx`/`c.cancel`/`grpcConn`, поэтому `pingClient.Disconnect()` (`c.cancel()` + `grpcConn.Close()`) отменяет только per-call ctx ping-тестов, не трогая другие стримы. Цепочка проверена: disconnect → gRPC рвёт серверные stream-ctx этого conn → `testCtx` (слой 1) отменяется → `urltest.URLTest` обрывает `DialContext`/`client.Do` до `C.TCPTimeout` (оба ctx-aware). Это закрывает «зомби»-тесты (до ~concurrency in-flight dial'ов), которые epoch-гейт сам по себе не гасил (он гасит применение результата в UI, не серверный dial). При отмене: epoch-бамп (UI) + `pingClient.disconnect()` (ядро) + свежий pingClient под следующий прогон.

**Серверный batch-`CancelURLTests` (отложено, см. §5).** Единый серверный RPC «отменить весь пинг одним вызовом» по токену сэкономил бы N cancel'ов по сети, но требует stateful-реестра в ядре (`map[token][]CancelFunc` + мьютекс + жизненный цикл токенов) — категория «новой подсистемы», которую §3.6 просит избегать («только мост»). Выгода (микросекунды против stateful-слоя) не оправдывает дифф к upstream. Отклонено с условием: вернуться, если профайл покажет, что N клиентских cancel'ов дороги. Не нужен и для масс-отмены: `pingClient.Disconnect()` гасит весь батч одним вызовом без серверного состояния.

**Статус слоя 2.** Разблокирован на текущем биндинге (вариант #2: отдельный ping-client + `Disconnect()`); правок нативной поверхности не требуется. LxBox-фидбэк ([CLIENT_FEEDBACK_urltest_cancel_binding.ru.md](CLIENT_FEEDBACK_urltest_cancel_binding.ru.md)) закрыт. Остаётся on-device verify на стороне LxBox: масс-пинг недоступных узлов → отмена → серверные dial'ы рвутся до `C.TCPTimeout`, прочие стримы целы (критерий §4.5a). Гранулярный per-node cancel (#1/#3) — в запасе под будущий UX.

### 3.7 Нижний предел интервала `SubscribeStatus` и `SubscribeConnections`

Поле `Interval` в запросе — `time.Duration`, то есть наносекунды. Оба стрима берут интервал через `clampSubscribeInterval` (`daemon/started_service.go`), без тега и без маркера:

| `Interval` | апстрим | у нас |
|---|---|---|
| `0` или меньше (не задан) | 1 с | 200 мс |
| от 1 нс до 200 мс | как есть | 200 мс и warn в лог демона |
| 200 мс и больше | как есть | как есть |

Отличие от апстрима для любого клиента: не задавший интервал получает тики в 5 раз чаще, чем у апстрима. Предел ввели после лаунчера, который слал `1000` в миллисекундах: сервер заводил тикер на 1 мкс, и `SubscribeConnections` занимал целое ядро CPU (коммит `fca1d367e`). Отдавать 1 с при незаданном интервале владелец отказался.

### 3.8 Замер одного узла ждёт его туннель

`URLTestOutbound` и `GetURLViaOutbound` вызывает человек или приложение, и отвечают они на вопрос «работает ли этот узел». Endpoint-туннель после старта поднимает туннель в фоне, а узел с `on_demand` спит, пока на него не ссылается маршрутизация: оба сразу отказывают соединению, и вызов объявлял живой узел мёртвым (L×Box, 1.15.0-lx.1-rc.16). Правила, только линия 1.15:

- **Чего ждём.** Endpoint'ы, к которым узел ведёт через `detour`, в том числе через outbound'ы, и его самого; зависимости первыми, до группы: её участников вызов не трогает. Узел из `handshake_detour` считается, пока туннель, который через него открывают, не поднят. Обход — `adapter.EndpointChain`, тот же, что у команд `tools` ([SPEC 198](../198-TOOLS_ENDPOINT_START/SPEC.ru.md)).
- **Ожидание в задержку не входит.** Отсчёт начинается, когда все endpoint'ы принимают соединения; так же считается `elapsedMs` у `GetURLViaOutbound`.
- **Срок у ожидания и замера общий:** `timeout` и сам вызов. Без `timeout` ожидание не дольше 15 с (`C.TCPTimeout`).
- **Ответ мёртвого узла** приходит по сроку и называет причину, которую дал узел: `endpoint is not ready yet: <ошибка последней попытки>`. Endpoint ниже измеряемого назван впереди: `endpoint/<тип>[<тег>]: …`. Неудачная попытка ожидание не кончает, узел делает следующую. Узлу WireGuard о попытках сообщить нечего: если замер вышел по сроку, а ни один пир не ответил на рукопожатие, ошибка начинается с `no handshake with the peer`. У попытки, которая ещё идёт, ошибки нет; тогда ответ называет, чего узел ждёт и сколько: `no answer from 162.159.198.2:443 for 5s`. `masque-client`, у которого сервер задан именем, `openconnect`, `sstp-client`, `ikev2-client` и `openvpn-client` по UDP пишут `still connecting to <сервер>`, `masque-client` с `handshake_detour` — `waiting for the handshake with <сервер> through <тег>`; с `detour` он добавляет `through <тег>`. `openvpn-client` по TCP и `netbird` адреса не знают: ответ остаётся без него.
- **Сразу** отвечают узел, выключенный вручную, на любом месте пути, клиент, который остановился с окончательной ошибкой, регистрация, в которой отказал WARP, отвергнутый ключ Tailscale и VPN-клиент, который ждёт входа (`login required`).
- **Узел с `on_demand` не спит, пока идёт вызов.** Хозяин его сна по-прежнему один — менеджер ссылок: вызов добавляет endpoint'ы к тем, которые менеджер считает нужными (`adapter.EndpointHolder`, `route/reference_hold_lx.go`), и снимает их по окончании, при ошибке и при отмене. Вызовы складываются. Приказы отдаёт только проход менеджера, поэтому смену маршрутизации или паузу устройства, пришедшую во время вызова, выполняет проход после последнего снятия.
- **WireGuard и AWG** в это удержание не входят: их будит само соединение замера, через бюджет сборки, и засыпают они по своим правилам ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)). Ожидание перед ним ничего не будит и не собирает и часы простоя не двигает.
- **Узел Tailscale без `on_demand`** готов, как только получил карту сети: без сервера управления он работает.

Вызовы через один названный узел:

| Вызов | Будит и ждёт |
|---|---|
| `URLTestOutbound`, `GetURLViaOutbound` | да |
| `URLTest` с тегом узла | да, в фоне, не дольше 15 с; запись пишется и стирается как раньше |
| Clash API `GET /proxies/{name}/delay` | да, в пределах своего `timeout`. Ответы и запись — апстримные; причина узла добавлена в `message` после слов апстрима: `Timeout: endpoint is not ready yet: …`. Клиент, который ушёл во время ожидания, его кончает, и запись остаётся; сам замер идёт дальше, как раньше ([SPEC 194](../194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.ru.md)) |
| `StartNetworkQualityTest`, `StartSTUNTest` с тегом | да, до начала теста, не дольше 15 с |
| `StartConnectionTest` с тегом | узел только не спит: ждёт туннель само соединение, и это видно в этапах — ради них тест и нужен |
| команды `tools` | да, сами ([SPEC 198](../198-TOOLS_ENDPOINT_START/SPEC.ru.md)) |
| любой из них с группой; `URLTest` группы; Clash API `GET /group/{name}/delay` | нет |
| тесты через роутер (пустой тег), `MatchRoute` | нет: узел не назван, решают правила |
| пинг Tailscale и NetBird, Taildrop, SSH, сертификаты | нет: это действия внутри сети endpoint'а, а не замер через него |

Группа участника не ждёт никогда: её пробы здесь не проходят ([ALGORITHM 019](../019-URLTEST/ALGORITHM.ru.md#47-член-который-не-готов), K2).

Код — одна функция на всех, `lxprobe.Core.Prepare` (`common/lxprobe`); ожидание каждого endpoint'а — `adapter.EndpointUpWaiter`, в `probe_ready_lx.go` его пакета, или `adapter.EndpointReadyWaiter`. Тесты: `daemon/probe_ready_lx_test.go`, `daemon/probe_inputs_lx_test.go`, `daemon/probe_ready_live_lx_test.go` и `daemon/clash_delay_live_lx_test.go` (запущенное ядро), `route/reference_hold_lx_test.go`, `protocol/{masque,wireguard}/probe_ready_lx_test.go`.

---

## 4. Критерии приёмки

1. (✅ rc.2) Сборка с `with_lx_command`: `URLTestOutbound` меряет outbound и endpoint (AWG/WG); кастомный `link`/`timeout` применяются; `error`-поле по таблице §3.1; `delay==0 && error==""` = успех 0 мс.
2. (✅ rc.2) `GetRules` возвращает route- и DNS-правила с `isDNS`-разделением; route-поля совпадают с Clash.
3. (✅ rc.4) `GetGroups` возвращает тот же снапшот, что первый `Send` `SubscribeGroups`; вызываем в любой момент при `STARTED`, не трогая активные стримы; при не-`STARTED` — `status.Error` с причиной.
4. (✅ rc.4) `GetOutbounds` возвращает то же, что `SubscribeOutbounds` (все outbound'ы + endpoint'ы с delay из истории).
5. (✅ rc.4) После фикса `len<2`: группы с 1 узлом видны и в стартовом бродкасте `SubscribeGroups`, и в `GetGroups`.
5a. (§3.6) `URLTestOutbound` кончается вместе с gRPC per-call `ctx`, а значения берёт из `boxService.ctx` (корню из `certificate` доверяет): отмена вызова (gRPC CANCELLED) обрывает один in-flight тест на dial, прочие стримы (Connections/Groups) живы; сервис не останавливается. Масс-отмену делает клиент (N pooled-вызовов). Серверный batch-RPC не вводится.
5b. (§3.8) Замер сразу после старта, замер спящего узла с `on_demand` и замер цепочки проходят; после замера узел снова спит. Мёртвый сервер: срок и причина.
6. Сборка без `with_lx_command`: компилируется, все RPC → `codes.Unimplemented`, поведение = upstream.
7. `Makefile.lx` proto-таргет регенерирует `*.pb.go` воспроизводимо; сгенерированный код gofmt-чист, без `// lx:`-маркеров.
8. CI зелёный на обеих сборках (§2.3).
9. `with_lx_command` в `LX_FFI_TAGS_ADD` (AAR) и `LX_TAGS` (desktop).
10. Перечень тронутых общих файлов совпадает с фактическим диффом:
    - **Швы под `// lx:`:** `daemon/started_service.proto`, `adapter/dns.go`, `dns/router.go`. Фикс §3.5 — правка `daemon/started_service.go` (под `// lx:` или как upstream-багфикс, см. §7).
    - **Сборка/CI:** `Makefile.lx`, `.github/workflows/lx-ci.yml`.
    - **Регенерация SPEC-proto:** `daemon/started_service.{pb,_grpc.pb}.go`.
    - **Косметическая регенерация под пин (разовая, §2.2):** `daemon/managed_service.*`, `experimental/v2rayapi/stats.*`, `transport/v2raygrpc/stream.*`.
    - **Логика — в новых файлах:** `daemon/started_service_command_lx.go` + `_stub.go`, `experimental/libbox/command_client_command_lx.go`. Cancel-fix §3.6 правит первые два (handler: `testCtx` из `probeContext`; client: комментарий) — те же файлы, без новых.

---

## 5. Вне скоупа
- Отдельный history-RPC (`GetURLTestHistory`) — отклонён: delay синхронен в ответе RPC, живая история течёт в `SubscribeOutbounds`/`SubscribeGroups`.
- Серверный batch-`CancelURLTests` RPC — отложен (§3.6): per-node cancel уже даёт gRPC call ctx (слой 1), масс-отмена — N вызовов на клиенте (слой 2); серверный stateful-реестр токенов противоречит §3.6 «только мост». Условие возврата — профайл-доказательство, что N клиентских cancel'ов дороги.
- `timeout` в микросекундах / смена типа delay — отклонены: мс, `uint16`→`uint32`.
- DNS rule-set (headless) snapshot, server/inbound RPC — будущие SPEC.

---

## 6. Ссылки
- CONSTITUTION §3.6 (класс libbox command-расширений), §3.1(а) (тройной тест).
- [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) — переезд Clash API → CommandClient (контекст этого SPEC).
- Эталон семантики: `experimental/clashapi/proxies.go` (per-node delay + список), `rules.go` (правила).
- Образец гейтинга: `daemon/started_service_usbip{,_stub}.go`.
- Движок/хранилище: `common/urltest/urltest.go`, `HistoryStorage`; `s.readGroups()` (`daemon/started_service.go:457`).

---

## 7. Что из этого — дефекты апстрима

Контрибуции в апстрим форку недоступны, поэтому изменения живут у нас. На мерже важно, какие из них апстрим может закрыть сам:

- **Upstream-дефекты, независимые от lx:**
  - **#5 `len<2`** — баг их же рефактора `5bc0dfa9`, ломает Clash-паритет. Фикс однострочный; исправит апстрим — берём его строку.
  - **#3/#4 pull-геттеры** (`GetGroups`/`GetOutbounds`) — структурная дыра их протокола (push-only, нет unary-аналога `Subscribe*`). Полезны любому клиенту CommandClient, не только нам.
- **Форма (#1/#2, #3/#4):** все эти RPC живут в lx-форме — за `with_lx_command`, под `// lx:`-маркерами, handler'ы в `_lx.go` (§3.6). Конвертация в upstream-форму (без build-tag и маркеров, handler'ы в `started_service.go`) не нужна.

#1/#2 отгружены в `rc.2`, #3/#4/#5 — в `rc.4`. Раздел нужен на синке: когда апстрим закроет один из дефектов сам, наша правка снимается и дифф к апстриму уменьшается (CONSTITUTION §2).
