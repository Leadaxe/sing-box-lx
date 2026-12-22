# SPEC: 016 — CONNECTIONS_MAP_MUTEX

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — долг ядра: data race → fatal |
| Статус | C (complete) — `sync.Mutex` добавлен в `Connections`, race-тест зелёный под `-race` |
| Приоритет | High — приводил к `fatal error` и abort всего процесса при ≥2 подписчиках `CommandConnections` |
| Файл | `experimental/libbox/command_connections.go` |
| Связанные | [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md) |

При двух подписчиках `CommandConnections` на один `*Connections` ядро падало с `fatal error`:
методы класса читали и писали общую map без мьютекса. Мьютекс добавлен. Клиентский обход LxBox §170
(per-client аккумуляторы) остаётся штатной схемой для потребителей разной скорости и фильтра.

## Оглавление

- [Реализация (Fixed)](#реализация-fixed)
- [Симптом](#симптом)
- [Корень](#корень)
- [Почему гонка проявилась](#почему-гонка-проявилась)
- [Клиентский обход (уже сделан, не заменяет фикс ядра)](#клиентский-обход-уже-сделан-не-заменяет-фикс-ядра)
- [Предлагаемый фикс ядра](#предлагаемый-фикс-ядра)
- [Проверка](#проверка)
- [Референс клиентской стороны](#референс-клиентской-стороны)

## Реализация (Fixed)

У `Connections` есть `access sync.Mutex`, вставки — в блоках `// lx:`. Под ним работают все три
метода, которые трогают карту: `ApplyEvents`, `Get`, `Query`. Друг друга они не зовут, а `Get` и
`Query` возвращают копии, поэтому наружу из-под блокировки ничего не уходит.

Проверка: `experimental/libbox/command_connections_race_lx_test.go` —
`go test -race -run TestConnectionsConcurrentAccess`: два писателя `ApplyEvents`, читатели `Get`
и `Query` на одном `*Connections`.

Разделы ниже описывают накопитель линии 1.14, где гонку нашли; как она вернулась в 1.15 —
в [HISTORY.md](HISTORY.md).

## Симптом

При двух одновременных подписчиках на `CommandConnections` (например клиент с
открытым Stats-экраном + клиент-профайлер, оба слушают connections-стрим)
процесс падал:

```
fatal error: concurrent map iteration and map write
goroutine ... [running]:
libbox.(*Connections).ApplyEvents(...)
    experimental/libbox/command_types.go:170
... WriteConnectionEvents → handleConnectionsStream
```

→ `SIGABRT`, весь процесс умирает (на хост-приложении — Android-процесс целиком).

## Корень

`Connections` (command_types.go:115) держит разделяемое изменяемое состояние
без какой-либо синхронизации:

```go
type Connections struct {
    connectionMap map[string]*Connection  // ← map, читается+пишется
    input         []Connection
    filtered      []Connection
    filterState   int32
    filterApplied bool
}
```

Методы, читающие/пишущие это состояние, вызываются из разных горутин (по одной
на gRPC-подписчика `handleConnectionsStream`), но не защищены:

| Метод | Строки | Доступ к connectionMap/input/filtered |
|---|---|---|
| `ApplyEvents` | 129-179 | пишет map (142/157), пересоздаёт (134), удаляет, итерирует map (170) |
| `evictClosedConnections` | 181-190 | итерирует + delete map (182/187) |
| `FilterState` | 192-212 | читает input, пишет filtered |
| `SortByDate/Traffic/TrafficTotal` | 214-252 | сортирует filtered in-place |
| `Iterator` | 254+ | читает filtered |

Когда подписчик A в `ApplyEvents` итерирует `connectionMap` (range на :170),
а подписчик B одновременно пишет в ту же map (:142) — Go-runtime детектит
`concurrent map iteration and map write` и делает `fatal error` (неперехватываемо,
не `recover()`-able).

Каждый CommandClient-подписчик ядра получает свой `WriteConnectionEvents`-колбэк
→ если фасад/хост шарит один `*Connections` между подписчиками, гонка
неизбежна при ≥2 активных потребителях.

## Почему гонка проявилась

До CommandClient-миграции connections-стрим в реальных хостах слушал максимум
один потребитель. С появлением второго (LxBox §168 поднял profilerClient
параллельно screenClient) гонка стала воспроизводимой за ~20с под трафиком
(device CPH2411/Android15).

## Клиентский обход (уже сделан, не заменяет фикс ядра)

LxBox §170 развёл аккумулятор по-клиентно: отдельный `*Connections` на каждого
подписчика (`screenAccumulator` + `profilerAccumulator` в `BoxCommandClient.kt`)
→ две независимые map, горутины не пересекаются. Это убирает краш для двух
известных потребителей, но:
- не чинит сам класс гонки в ядре;
- третий потребитель `CommandConnections` (или любой хост, шарящий один
  `*Connections`) вернёт `fatal error`;
- дублирует состояние (каждый клиент держит свою копию connectionMap).

## Предлагаемый фикс ядра

Добавить `sync.Mutex` (или `RWMutex`) в `Connections` и обернуть им все методы,
трогающие `connectionMap`/`input`/`filtered`/`filterState`:

```go
type Connections struct {
    access        sync.Mutex
    connectionMap map[string]*Connection
    input         []Connection
    filtered      []Connection
    filterState   int32
    filterApplied bool
}

func (c *Connections) ApplyEvents(events *ConnectionEvents) {
    c.access.Lock()
    defer c.access.Unlock()
    // ... существующее тело ...
}
// аналогично: evictClosedConnections (или звать под уже взятым локом из
// ApplyEvents — оно приватное), FilterState, SortBy*, Iterator-snapshot.
```

`Iterator()` отдаёт наружу срез `filtered` — под локом сделать
копию для итератора, чтобы потребитель не держал лок во время обхода и не
читал срез, мутируемый параллельным `ApplyEvents`.

После фикса ядра клиентский обход LxBox §170 можно упростить обратно к одному
shared-аккумулятору (необязательно — текущий per-client тоже корректен).

## Проверка

- Race-detector: `go test -race` с двумя горутинами, гоняющими `ApplyEvents`
  и `Iterator()` на одном `*Connections`.
- Интеграция: два CommandClient-подписчика `CommandConnections` под трафиком
  >60с — нет `fatal error: concurrent map`.

## Референс клиентской стороны

LxBox: `docs/spec/tasks/170-connections-accumulator-per-client-race.md`,
`BoxCommandClient.kt` (screenAccumulator/profilerAccumulator).
