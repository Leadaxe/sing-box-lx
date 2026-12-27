# SPEC: 018 — DNS_QUERY_STREAM

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — наблюдаемость DNS через command-мультиплекс |
| Статус | C (complete) — v2 (DNS-стрим в command-мультиплексе) реализован и отгружен |
| Приоритет | Medium — профайлер LxBox: атрибуция DNS-запросов к приложению в реальном времени |
| Файлы ядра | `common/dnstrack/*`, `dns/client.go`, `dns/client_log.go`, `dns/client_log_lx.go`, `daemon/started_service.proto`, `daemon/started_service_command_lx.go`, `experimental/libbox/*` |
| История | [HISTORY.md](HISTORY.md) — v1 standalone-подписка → v2 мультиплекс; баг, отвергнутые пути |
| Связанные | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md) · [SPEC 016](../016-CONNECTIONS_MAP_MUTEX/SPEC.ru.md) · [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.ru.md) |

## Оглавление

- [Что это](#что-это)
- [Архитектура](#архитектура)
- [Контракт события](#контракт-события)
- [Изоляция и merge-зона](#изоляция-и-merge-зона)
- [Критерии готовности](#критерии-готовности)

---

## Что это

Структурный live-поток DNS-резолвов с атрибуцией к процессу, симметричный
connections-стриму. Каждый резолв (успех и провал) даёт событие с доменом, qtype, rcode,
ttl, источником (cache/сеть), процессом-владельцем, DNS-сервером и, опционально,
CNAME-цепочкой. Заменяет текстовый парсинг core-лога, где атрибуции к приложению нет.

**Транспорт: DNS — обычный член command-мультиплекса, устроен идентично
`CommandConnections`.** Клиент подписывается через `addCommand(CommandDNS)`; стрим живёт на
общем `c.ctx` `CommandClient` и авто-восстанавливается вместе со всеми стримами профайлера
при реконнекте (`Connect()` перезапускает `dispatchCommands` по `options.commands`).
Поднимается и опускается вместе с профайлер-клиентом — не отдельная сущность, не вечная
горутина, независимого `Close()` нет (on-demand управляется на стороне клиента через
refcount профайлера).

## Архитектура

Два независимых слоя: источник событий в ядре (эмиссия) и транспорт наружу
(мультиплекс). Источник не знает про транспорт.

### Слой 1 — источник событий (`common/dnstrack`)

```
common/dnstrack/manager.go:
  Manager{ eventSubscriber *observable.Subscriber[QueryEvent] }   // зеркало trafficcontrol
  NewManager() → Subscriber(256) + Observer(64)
  SubscribeEvents() / UnSubscribeEvents() / Emit(QueryEvent)
  HasSubscribers() bool                                            // atomic счётчик подписок

box.go:  service.MustRegisterPtr(ctx, dnstrack.NewManager())       // читается PtrFromContext

dns/client_log_lx.go:  emitQueryEvent / emitFailedQuery
  manager := service.PtrFromContext[dnstrack.Manager](ctx)
  if manager == nil || !manager.HasSubscribers() { return }        // гейт перед построением
  manager.Emit(QueryEvent{ domain, qtype, rcode, ttl, source, processInfo, answers, … })
```

**`HasSubscribers`-гейт обязателен.** Без открытого профайлера DNS-горячий путь не строит
ни событие, ни `answers`, ни теги. Гейт стоит в обеих
эмит-функциях (успех и провал) — они за одним условием, поэтому «нет подписчика» глушит и
успех, и провал согласованно.

**Эмит-точки** (`dns/client.go` `Exchange`): успех — из `log*Response` (`client_log.go`),
провал — из `emitFailedQuery` перед `return nil, err` (timeout/loopback/rejected-cached/
SERVFAIL). ProcessInfo берётся из `adapter.ContextFrom(ctx).ProcessInfo`.

**ProcessInfo на fast-path.** Hijack-нутый DNS (большинство UDP DNS на VPN) уходит в
`hijackDNSStream`/`hijackDNSPacket` (`route/dns.go`) до `matchRule`, где заполняется
`metadata.ProcessInfo`. Поэтому `r.searchProcessInfo(ctx, &metadata)` обязан вызываться
перед обоими fast-path hijack-вызовами (идемпотентен, кэширован по `{network,source,
destination}`), иначе событие доходит до эмита с `ProcessInfo==nil`.

**Когда ломается сам поиск.** На Android и системах Apple на вопрос, какое приложение открыло соединение,
отвечает программа, в которую встроен libbox. Если этот вызов падает, соединения и DNS-запросы остаются без
приложения, и правила по пакету и процессу на них не срабатывают; сама программа может этого не увидеть,
потому что сбой случается и до её кода. Ядро предупреждает на уровне `warn`: о первом сбое сразу, с причиной,
дальше не чаще раза в минуту, с числом сбоев за это время. «Владелец не найден» — обычный ответ, он
предупреждения не даёт. Строка `failed to search process` уровня `info` на каждое соединение остаётся
(`route/process_failure_lx.go`; линия 1.15).

### Слой 2 — транспорт (command-мультиплекс)

Серверный gRPC-стрим и proto — те же, что у любого `Subscribe*`. Клиент вызывает их из
мультиплекса, а не отдельным методом.

```
proto (daemon/started_service.proto):
  rpc SubscribeDNSQueries(SubscribeDNSQueriesRequest) returns (stream DnsQueryEvent) {}

server (daemon/started_service_command_lx.go, за with_lx_command):
  SubscribeDNSQueries: manager := PtrFromContext[dnstrack.Manager]; SubscribeEvents;
    defer UnSubscribeEvents; select-loop { event → server.Send }

libbox client (experimental/libbox/):
  command.go:            CommandDNS  (следующая в iota, как CommandConnections)
  command_client.go:     case CommandDNS: go c.handleDNSStream()   // в общем ряду dispatchCommands
                         CommandClientOptions.DNSIncludeAnswers     // поле, как StatusInterval
                         CommandClientHandler.WriteDNSQuery(*DnsQuery)   // рядом с WriteConnectionEvents
  handleDNSStream():     калька handleConnectionsStream — client.SubscribeDNSQueries(c.ctx, req),
                         for { Recv → WriteDNSQuery | err → Disconnected }

LxBox (BoxCommandClient.kt):
  connectProfilerClient(): options.addCommand(CommandDNS); options.setDNSIncludeAnswers(true)
  ProfilerHandler.writeDNSQuery(query): маппинг → dnsQueriesEmitter (как writeConnectionEvents)
```

**DNS-стрим устроен как connections на всех уровнях:**
константа в общем iota, `case` в общем switch, метод в общем handler-интерфейсе, поле опций
как `StatusInterval`. Реконнект отдельного кода не требует (общий `c.ctx` + `dispatchCommands`); отдельного
`OnError`-пути нет — обрыв идёт через `Disconnected()`.

## Контракт события

**`dnstrack.QueryEvent` (Go):**
```go
type QueryEvent struct {
    Domain        string
    QueryType     uint16
    Rcode         int32                     // dns.Rcode; -1 когда ответа нет (timeout)
    TTL           uint32
    Source        Source                    // exchanged/cached/optimistic/refreshed/rejected/failed
    Failed        bool                      // true на timeout/loopback/rejected-cached/SERVFAIL-reject
    Error         string                    // "timeout"/"loopback"/"rejected"/…; "" на успехе
    ProcessInfo   *adapter.ConnectionOwner
    Answers       []Answer                  // весь response.Answer; nil если includeAnswers=false
    DNSServer     string                    // transport.Tag()
    DNSServerType string                    // transport.Type(): udp/tls/https/quic
    Outbound      []string                  // detour-тег DNS-сервера; пусто на cached/optimistic
}
type Answer struct { Name string; Type uint16; RData string; TTL uint32 }
```

**proto (additive):**
```proto
rpc SubscribeDNSQueries(SubscribeDNSQueriesRequest) returns (stream DnsQueryEvent) {}
message SubscribeDNSQueriesRequest { bool includeAnswers = 1; }
message DnsQueryEvent {
  string domain = 1; uint32 queryType = 2; int32 rcode = 3; uint32 ttl = 4;
  string source = 5; ProcessInfo processInfo = 6;
  bool failed = 7; string error = 8;
  repeated DnsAnswer answers = 9;               // только при includeAnswers
  string dnsServer = 10; string dnsServerType = 11; repeated string outbound = 12;
}
message DnsAnswer { string name = 1; uint32 type = 2; string rdata = 3; uint32 ttl = 4; }
```

**Семантика полей:**

- **`Rcode = -1` при `response == nil`** (timeout): sentinel «нет ответа», отличается от
  `0`=NOERROR. proto `int32` (signed varint) — `-1` на проводе не равен `65535`. Клиент
  маппит `rcode == -1` → «нет ответа» до `.toUInt()`, иначе `-1` станет `4294967295`.
- **`Source` + `Failed`.** `SourceFailed="failed"` на всех провальных путях (плюс
  `Failed=true`). Успех — `exchanged`/`cached`/`optimistic`/`refreshed` (кэш vs сеть —
  сигнал эффективности DNS).
- **`Answers[]` — весь `response.Answer` в исходном порядке** (CNAME-hops и финальные
  A/AAAA, без фильтрации до IP). Профайлеру для `cnameChain` нужны промежуточные CNAME.
  Едет только при `includeAnswers=true` (переменный размер — иначе пустой трафик).
- **`DNSServer`/`DNSServerType`** = `transport.Tag()`/`Type()`, доступны на всех путях
  (успех+провал). `Outbound` = detour-тег транспорта (`OutboundTag()` из
  `DialerOptions.Detour`); ядро кладёт статический тег, сервер разворачивает селектор в
  активный узел через `Now()` при отдаче (как `Connection.Detour` [SPEC 017](../017-CONNECTION_DETOUR_CHAIN/SPEC.ru.md)). Пусто на
  `cached`/`optimistic` (запрос не уходил).

## Изоляция и merge-зона

- **Ядро / сервер / proto — за `with_lx_command`**, как [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) и [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md). `common/dnstrack` —
  новый пакет. `.pb.go` — регенерируемый артефакт (см. §3.3 CONSTITUTION).
- **Апстрим-контакт (3 точки, намеренная цена за однообразие)** — все в
  `experimental/libbox/`, помечены `// lx:begin dns` / `// lx:end dns`:
  1. `command.go` — `CommandDNS` следующей в iota-блоке;
  2. `command_client.go` `dispatchCommands` — `case CommandDNS: go c.handleDNSStream()`;
  3. `command_client.go` `CommandClientHandler` — метод `WriteDNSQuery(*DnsQuery)`;
  плюс поле `DNSIncludeAnswers` в `CommandClientOptions` (холодная зона).
- `handleDNSStream`, `DnsQuery`/`DnsAnswer`, `dnsQueryFromGRPC` — в lx-owned
  `command_client_command_lx.go` (0 merge-риска).
- Merge-конфликт при ре-графе — только когда апстрим сам добавляет команду (редко);
  резолвится тривиально (наши строки съезжают ниже апстримовских, разные hunks).

## Критерии готовности

- Каждый резолв (успех: exchanged/cached/optimistic/refreshed; провал: timeout/SERVFAIL/
  rejected/loopback) эмитит событие с `domain` + `processInfo`; провалы — `failed=true`
  и/или ненулевой rcode + error.
- `qtype/rcode/ttl/source/dnsServer` заполнены; `answers[]` за флагом `includeAnswers`.
- ProcessInfo непуст на cached/optimistic путях, не только exchanged (тест cache-hit
  отдельно — покрывает fast-path searchProcessInfo-фикс).
- DNS-стрим — член мультиплекса: `addCommand(CommandDNS)` поднимает его вместе с
  connections; при обрыве/фоне/Doze авто-восстанавливается через `Connect()` без отдельного
  reconnect-кода на клиенте; гаснет вместе с профайлер-клиентом.
- Старое ядро без `with_lx_command` → `codes.Unimplemented`; proto additive; `go build ./...`
  зелёная; `gofmt -l` чист на lx-файлах.
- **Device-verify:** DNS-поток профайлера (LxBox §180) оживает после ухода в фон и возврата, без Kotlin
  reconnect-хука (доказывает, что мультиплекс-реконнект переподнял DNS); события идут с
  атрибуцией (`processInfo`, `answers[]` CNAME, `outbound`, `rcode`).
