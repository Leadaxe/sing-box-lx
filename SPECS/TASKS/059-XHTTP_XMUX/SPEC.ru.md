# SPEC: 059 — XHTTP_XMUX

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — XHTTP XMUX: переиспользование HTTP-соединений в клиентском транспорте (CONSTITUTION §3.6) |
| Статус | D (done) — код + тесты + сборка; против живого Xray-сервера (§7.8) не прогонялось; в поле с `v1.14.0-lx.25-rc.3` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Связанные | [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) (базовый транспорт, `PARAM_MAP.md` — построчная сверка полей) · [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) (дедлайны XHTTP-conn, `Close()` рвёт пайп) |

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Референс](#2-референс)
- [3. Контракт](#3-контракт)
- [4. Механизм](#4-механизм)
- [5. Взаимодействие с существующим кодом](#5-взаимодействие-с-существующим-кодом)
- [6. Границы](#6-границы)
- [7. Критерии приёмки](#7-критерии-приёмки)
- [8. Открытые вопросы](#8-открытые-вопросы)

## 1. Проблема

До этой задачи каждый XHTTP-dial открывал новое HTTP-соединение к серверу.
Один `*http.Transport` на клиента переиспользовал keep-alive соединения по
своей внутренней политике, но XHTTP этим не управлял и серверу об этом
не сообщал. Последствий два.

**Совместимость (главная цель).** Для Xray-сервера клиент без XMUX отличается по
трафику от эталонного Xray-клиента: другое число
TCP/TLS-соединений на сессию, другое распределение запросов по ним, нет
принудительной ротации. Конфиги, приходящие к пользователям из подписок,
содержат секцию `xmux`, и форк молча её игнорировал: поля не было в
`V2RayXHTTPOptions`, `badjson` его отбрасывал. Транспорт пользователя вёл себя не
так, как задумал владелец сервера.

**Оптимизация (вторая цель).** Без переиспользования каждый новый поток
платит полный TCP+TLS(+REALITY) хендшейк. На мобильной сети это десятки
–сотни мс на открытие и лишний расход батареи; при активном сёрфинге
(много коротких соединений) накладные расходы больше самого трафика.

Issue #4 был закрыт как «XMUX not planned»: воспроизводимого детекта не было.
У этой задачи другая цель: не противодействие
детекту, а совместимость с Xray-серверами и экономия хендшейков.

## 2. Референс

Эталон — **shtorm-7/sing-box-extended**, тег `v1.13.18-extended-2.6.4`:

- [`transport/v2rayxhttp/mux.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/transport/v2rayxhttp/mux.go)
  — `XmuxClient` / `XmuxManager` целиком (146 строк);
- [`transport/v2rayxhttp/client.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/transport/v2rayxhttp/client.go)
  — точки вызова (`getHTTPClient`, `AddOpenUsage(±1)`);
- [`option/v2ray_transport.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/option/v2ray_transport.go)
  — `V2RayXHTTPXmuxOptions`, дефолты (стр. 312–322), `GetNormalized*` (стр. 503–521).

Первоисточник семантики — Xray-core,
[`transport/internet/splithttp/config.go`](https://github.com/XTLS/Xray-core/blob/main/transport/internet/splithttp/config.go)
(`XmuxConfig`: `maxConcurrency`, `maxConnections`, `cMaxReuseTimes`,
`hMaxRequestTimes`, `hMaxReusableSecs` — все `RangeConfig`).

Локальный слепок референса на момент написания спеки лежит рядом:
[`REFERENCE_mux.go.txt`](REFERENCE_mux.go.txt) (расширение `.txt`, чтобы
файл не попадал в сборку). При расхождении первоисточник — ссылки выше.

## 3. Контракт

Новое поле в `V2RayXHTTPOptions` ([option/v2ray_xhttp.go](../../../option/v2ray_xhttp.go)):

```go
// Xmux configures HTTP connection reuse. Nil selects Xray-compatible
// defaults (see below); an explicit object overrides them.
Xmux *V2RayXHTTPXmuxOptions `json:"xmux,omitempty"`

type V2RayXHTTPXmuxOptions struct {
    MaxConcurrency   string `json:"max_concurrency,omitempty"`    // "min-max"
    MaxConnections   string `json:"max_connections,omitempty"`    // "min-max"
    CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`  // "min-max"
    HMaxRequestTimes string `json:"h_max_request_times,omitempty"`// "min-max"
    HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`// "min-max"
    HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`// секунды, НЕ range
}
```

⚠️ `h_keep_alive_period` — единственное не-range поле (в референсе тоже
`int64` без `GetNormalized*`-геттера). Задаёт `ReadIdleTimeout` HTTP/2-транспорта:
`0` → дефолт (Chrome-подобный), отрицательное → keep-alive выключен.

Форма диапазонов — строка `"min-max"`, как у остальных range-полей
нашего XHTTP (`x_padding_bytes`, `sc_*`); см.
[SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md). Референс использует
`badoption.Range[int]` (форма `[min,max]`), Xray — `RangeConfig`;
обе принимают и одиночное число. Решение: принимаем строковую форму
как основную и дополнительно — JSON-массив `[min,max]` и голое число,
чтобы конфиги из подписок (написанные под extended/Xray) не падали.
Семантика при этом не меняется.

### Семантика полей

| Поле | Значение | Дефолт (когда `xmux` отсутствует) |
|------|----------|-----------------------------------|
| `max_concurrency` | сколько одновременно открытых потоков допускает одно HTTP-соединение | `0` (не ограничено) |
| `max_connections` | сколько соединений держать в пуле; при недоборе всегда открывается новое | `3-3` |
| `c_max_reuse_times` | сколько раз соединение может быть выдано под новый поток | `0` (без лимита) |
| `h_max_request_times` | сколько HTTP-запросов проходит через соединение до вывода из пула | `600-900` |
| `h_max_reusable_secs` | срок жизни соединения в пуле, секунды | `1800-3000` |

Дефолты применяются, если секции `xmux` нет или она полностью пустая (все поля — пустые строки, `h_keep_alive_period` = 0): это правило
«всё или ничего» Xray-core (`infra/conf/transport_method.go`,
`if c.Xmux == (XmuxConfig{})` — там `Xmux` поле-значение, и пустой объект
неотличим от отсутствующего; подписки часто шлют полный объект с пустыми
строками — issue #14). Секция хотя бы с одним заполненным полем дефолтов не получает: незаданные поля остаются нулями (= без лимита), как у
Xray-клиента с тем же конфигом. ⚠️ У sing-box-extended пустая-но-присутствующая
секция даёт нули (nil-гейт на указателе); при расхождении следуем Xray-core —
он первоисточник семантики (§2).

Значения дефолтов — текущие Xray-core (`infra/conf/transport_method.go`,
коммит [`18e2839`](https://github.com/XTLS/Xray-core/commit/18e283909ca253d4220136eccca0a27006ea709f),
обсуждение [XTLS/Xray-core#6376](https://github.com/XTLS/Xray-core/issues/6376)):
пул из трёх соединений вместо соединения на каждый поток. Пачку параллельных
TLS-соединений к одному серверу режет классификатор трафика; три — число, которое по полевым
отчётам проходит и на мобильном, и на проводном интернете. Прежний дефолт
`max_concurrency 1-1` пришёл из sing-box-extended 2.6.4 и устарел (issue #32).
При смене дефолтов в Xray сверять эту таблицу.

⚠️ Значение из каждого диапазона выбирается один раз (`rand()`): для менеджера —
при создании (`max_concurrency`, `max_connections`), для соединения — в
момент его появления (`c_max_reuse_times`, `h_max_request_times`,
`h_max_reusable_secs`). На следующих запросах оно не меняется.

### Валидация

`max_connections` и `max_concurrency` взаимоисключающие: если оба
заданы с ненулевым верхом — ошибка конфигурации (текст референса:
`max_connections cannot be specified together with max_concurrency`).
Проверка — в `normalizeXmux` (`transport/v2rayxhttp/xmux.go`), вызывается из
`NewClient` рядом с `normalizeMeta`. Проверено на живом ядре:
`sing-box check` отвергает такой конфиг с этим текстом.

## 4. Механизм

Модель референса переносится один в один; отличия — только в типах
(`intRange` вместо `badoption.Range[int]`) и в том, что у нас клиент
client-only (см. §6).

**`xmuxClient`** — одно HTTP-соединение плюс его счётчики:
`openUsage` (сколько потоков сейчас на нём живёт), `leftUsage` (сколько
раз ещё можно выдать), `leftRequests` (атомарный остаток HTTP-запросов),
`unreusableAt` (дедлайн). Закрытие отложенное: `Close()` при
`openUsage > 0` только помечает `closed`, сам `XmuxConn.Close()`
происходит, когда последний поток отпустит соединение (`AddOpenUsage(-1)`).
Без этого ротация рвала бы живые потоки пользователя.

**`xmuxManager`** — пул под мьютексом. `getXmuxClient()`:

1. **вытеснение** — из пула убираются соединения, у которых:
   закрыт транспорт (`IsClosed()`), исчерпан `leftUsage`, исчерпан
   `leftRequests`, или наступил `unreusableAt`. Вытесненные закрываются
   (отложенно, см. выше);
2. пул пуст → новое соединение;
3. `max_connections > 0` и в пуле меньше — новое соединение;
4. иначе среди пула отбираются те, у кого `openUsage < max_concurrency`
   (при `max_concurrency == 0` — все);
5. если таких нет → новое соединение;
6. иначе — случайный выбор одного из кандидатов, декремент `leftUsage`.
   ⚠️ Реализовано через наш `randIntn` (`math/rand`), а не `crypto/rand`
   референса: выбор соединения из пула не является секретом, а пакет уже
   использует `math/rand` для session-id и паддинга — держим один источник.

**Точки интеграции в нашем клиенте**
([transport/v2rayxhttp/client.go](../../../transport/v2rayxhttp/client.go)):
`Client` получает `xmuxManager`; в `DialContext` соединение берётся из
менеджера, и поток учитывается прямо при выдаче, под замком пула (`acquire`):
иначе параллельный dial превысил бы `max_concurrency` или вытеснил бы
соединение как простаивающее и закрыл его до начала потока. В `Close()` conn'а
счётчик опускается `addOpenUsage(-1)`. Декремент обязан быть идемпотентным
(`sync.Once` на conn), иначе двойной `Close()` — а он у нас возможен, см.
[SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) — уведёт счётчик в минус и
соединение никогда не закроется.

`leftRequests` декрементируется на каждый HTTP-запрос, а не на
каждый поток: в packet-up режиме один поток порождает много POST'ов
(по одному на пачку записей, [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.ru.md)). Поэтому счётчик живёт в слое,
через который проходят все запросы (`newRequest`/`RoundTrip`), иначе
`h_max_request_times` не соблюдается и сервер увидит соединение, живущее
дольше договорённого.

## 5. Взаимодействие с существующим кодом

**Дедлайны и отмена ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md)).** `Close()` XHTTP-conn'а рвёт пайп и освобождает dial, а с XMUX ещё и возвращает
соединение в пул. Порядок обязан быть таким:
сначала завершить свой поток, потом `AddOpenUsage(-1)`. Тест на двойной
`Close()` — обязателен.

**Асинхронный download (`ead099674`).** `dialPacketUp`/`dialStreamUp` отдают conn до получения response-заголовков; download-`RoundTrip`
живёт в горутине. Счётчик `openUsage` обязан подниматься до запуска
горутины и опускаться только когда закрылись обе половины — иначе
соединение вернётся в пул, пока по нему ещё читают.

**REALITY.** При `mode: auto` + REALITY выбирается stream-one
(см. `reality_detect.go`). XMUX ортогонален выбору режима, но
переиспользование REALITY-соединения экономит больше всего (хендшейк дороже обычного TLS).

## 6. Границы

- **Client-only.** Форк клиентский, серверная часть XMUX не реализуется. Поля, влияющие только на сервер,
  не вводятся.
- **`download`-секция референса** (отдельный транспорт/detour для
  скачивания со своим `xmux`) вне объёма: у нас нет `Download`-опций
  в `V2RayXHTTPOptions`. Второй менеджер (`xmuxManager2`) не нужен.
  Если `download` появится — расширять отдельной задачей.
- **`h_keep_alive_period`** — в референсе есть (`option/v2ray_transport.go:500`, `int64`, секунды; без `GetNormalized*`-геттера,
  читается напрямую в `createHTTPClient`). Задаёт `http2.Transport.ReadIdleTimeout`
  (h2) или `quic.Config.KeepAlivePeriod` (h3); `0` → дефолт «как у Chrome»,
  отрицательное → выключить. Вводим: это часть поведения соединения, которое задача приводит к эталонному. Действует на обоих: h2 и h3 ([104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.ru.md)).

## 7. Критерии приёмки

1. Конфиг с секцией `xmux` (в любой из трёх форм записи диапазона)
   принимается без ошибок; конфиг без неё получает Xray-дефолты
   (`max_connections 3-3`, `h_max_request_times 600-900`,
   `h_max_reusable_secs 1800-3000`).
2. `max_connections` вместе с `max_concurrency` → ошибка конфигурации.
3. Юнит-тесты на `xmuxManager`: вытеснение по каждому из четырёх
   критериев; открытие нового при пустом пуле / недоборе
   `max_connections` / заполненном `max_concurrency`; декремент
   `leftUsage`; отложенное закрытие при `openUsage > 0`.
4. Тест на идемпотентность: двойной `Close()` conn'а уменьшает
   `openUsage` ровно на 1.
5. Тест на `h_max_request_times` в packet-up: N POST'ов по одному потоку
   выводят соединение из пула.
6. `debug`-лог: открытие нового соединения и каждое вытеснение с
   указанием причины (`closed` / `reuse` / `requests` / `expired`) —
   это замена метрикам, см. §8.2.
7. `go test ./transport/v2rayxhttp/...` зелёный; `gofmt` чист;
   сборка под lx-тегами проходит.
8. **Живой Xray-сервер**: сессия поднимается, переживает ротацию по
   `h_max_request_times`, не рвёт активные потоки при вытеснении. Прогона
   не было; задача закрыта владельцем 2026-09-24 по полю без жалоб.

## 8. Открытые вопросы

1. ~~**Дефолты при отсутствии `xmux`.**~~ **Решено реализацией: как в референсе.**
   XMUX включён всегда; без секции или с пустой секцией действуют
   Xray-дефолты (`normalizeXmux`, §7 п.1). Вариант «только при явной
   секции» отброшен: он сохранял бы отличие от Xray-клиента.
2. ~~**Метрики в observability.**~~ **Решено 2026-08-11: не делать в этой
   задаче.** Состояние пула детерминировано конфигом (в отличие от urltest
   и DNS, где наблюдаемость появилась из-за зависимости от сети), а
   вопрос отладки — «переиспользовалось ли соединение» — читается
   по времени открытия потоков, а не по числу соединений в пуле. Цена шва
   (proto → регенерация `pb.go` через `lx-proto` → поддержка в LxBox и
   лаунчере) несоразмерна. Вместо этого — `debug`-лог в самом
   транспорте — строка при открытии нового соединения и при вытеснении с
   причиной (`closed` / `reuse` / `requests` / `expired`). Этого хватает
   для полевой проверки §7. Метрики — отдельной задачей в
   [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md), если
   полевой прогон покажет, что нужен взгляд снаружи ядра.
