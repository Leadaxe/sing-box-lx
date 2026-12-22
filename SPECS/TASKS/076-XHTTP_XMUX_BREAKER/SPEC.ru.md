# SPEC: 076 — XHTTP_XMUX_BREAKER (circuit breaker на шторм переподключений)

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bugfix) — клиентский транспорт (CONSTITUTION §3.6) |
| Статус | D (done) — код + тесты + сборка; репортёр issue #14 подтвердил связку на `lx.35` (2026-09-06, тикет закрыт 2026-09-08); в поле с `v1.14.0-lx.29` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Связанные | [SPEC 059](../059-XHTTP_XMUX/SPEC.ru.md) (пул соединений — точка врезки) · [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) (жизненный цикл conn, `fail()`) · issue [Leadaxe/sing-box-lx#14](https://github.com/Leadaxe/sing-box-lx/issues/14) |

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Контракт](#2-контракт)
- [3. Реализация](#3-реализация)
- [4. Что не сделано и почему](#4-что-не-сделано-и-почему)
- [5. Верификация](#5-верификация)

## 1. Проблема

До фикса XHTTP `packet-up` через CDN, который рубит HTTP/2-стримы `INTERNAL_ERROR` при
выгрузке, занимал оба ядра ARM64-роутера на 100% (issue #14, device-verified).
Каждый сброс убивал VLESS-соединение → приложение сразу переоткрывало → новый
стрим → снова сброс. Цикл dial→reset→dial крутился на скорости канала.

CPU-профиль: 94% времени `ReadFrame` — чтение 9-байтных заголовков кадров (шторм
служебных RST_STREAM/SETTINGS, а не данные), плюс 17% в `tls.handshakeContext` —
пересоздание соединений.

У пула ([SPEC 059](../059-XHTTP_XMUX/SPEC.ru.md)) не было ни одного механизма, гасящего этот цикл (ниже — код на тот момент):

- `evictCause` считает соединение мёртвым только если мы сами его
  закрыли (`IsClosed`). Транспорт, который стабильно отдаёт ошибки на
  каждый запрос, остаётся в пуле и раздаётся новым стримам.
- Провал dial'а ничем не тормозится: `fail()` освобождает пул, следующая
  попытка идёт сразу.

Сбросы вызывает CDN, а 100% CPU в ответ на них — дефект ядра.

Цикл переподключений объясняет нагрузку во время сбросов. Нагрузка, которая
держится до перезапуска ядра, — отдельный дефект (профиль с `lx.30`,
2026-09-05): кадров от CDN в этот момент нет, а readLoop x/net у потребителя
conn'а аутбаунда крутится на утёкшем наружу типе `http2.StreamError`. Корень и
фикс — [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.ru.md); breaker этой спеки
защищает только от цикла переподключений.

Побочная находка из тех же логов: на upload-POST при GOAWAY — `cannot retry err
[...] after Request.Body was written; define Request.GetBody to avoid this
error`. Payload уже лежит копией в `[]byte`, но `GetBody` не выставлен, поэтому
http2 не повторяет запрос на новом соединении и сессия падает.

## 2. Контракт

Конфиг не меняется. Поведение — только под отказом:

**Breaker (per pooled connection).** На каждом `xmuxClient` — счётчик
подряд идущих отказов стрима. Отказ = любое из:

- `RoundTrip` вернул ошибку;
- ответ пришёл со статусом ≠ 200 (все точки XHTTP ждут ровно 200);
- тело download-стрима умерло удалённой ошибкой (не `io.EOF`, не
  наш локальный Close/deadline).

Успех (сброс счётчика в 0) — данные, а не заголовки:

- upload-POST завершился 200 и тело дочитано (`sendPacket`);
- первый успешный `Read` download-тела на стриме.

Счётчик достиг порога (3) → соединение помечается `failing` →
`evictCause` его выкидывает на ближайшем `get()`, teardown отложенный
(живые стримы дорабатывают, как при любой эвикции [059](../059-XHTTP_XMUX/SPEC.ru.md)).

**Backoff (per manager).** Каждый trip брекера удваивает задержку на
открытие нового транспорта: 100мс → 200 → 400 → … → потолок 3с
(решение владельца, issue-тред 2026-08-26). Задержка действует только
когда пул пуст и dial'у нужен новый транспорт: живое соединение из пула
выдаётся без ожидания. Любой успех (по определению выше) сбрасывает и
счётчики, и backoff. Ожидание уважает контекст dial'а.

**GetBody (packet-up upload).** `applyUplinkData` в body-placement выставляет
`request.GetBody`, возвращающий свежий reader над тем же payload: http2 сам
ретраит POST после graceful GOAWAY.

Под полным отказом ядро открывает одну связку «транспорт + до 3 запросов» в ~3
секунды вместо сотен циклов в секунду. Когда сервер оживает, первый же успешный
стрим снимает backoff; перезапуск ядра не нужен.

## 3. Реализация

[transport/v2rayxhttp/xmux.go](../../../transport/v2rayxhttp/xmux.go):

- `xmuxClient`: `consecFails atomic.Int32`, `failing atomic.Bool`, backlink
  `manager`. `noteFailure()` инкрементирует; на пороге ставит `failing` и зовёт
  `manager.noteBreakerTrip()`. `noteSuccess()` обнуляет счётчик и снимает
  backoff менеджера (дёшево: атомарный гейт `backoffArmed`, мьютекс берётся
  только когда backoff взведён).
- Классификация централизована в `xmuxClient.roundTrip`: ошибка или
  статус ≠ 200 → `noteFailure`. Точки вызова не трогаются.
- `evictCause`: новая причина `"failing"`.
- `xmuxManager`: `backoffDelay`/`blockedUntil` под `m.access`;
  `noteBreakerTrip` удваивает с клампом [100мс, 3с]. `get()` возвращает
  `(client, wait)`: пул пуст и окно backoff открыто → `(nil, остаток)`.
  `getContext(ctx)` — цикл ожидания, ctx-aware.
- Пороги/тайминги — переменные пакета (тестовый шов, как
  `packetUpPostTimeout`): `xmuxBreakerThreshold = 3`,
  `xmuxBackoffInitial = 100ms`, `xmuxBackoffCap = 3s`.

[transport/v2rayxhttp/conn.go](../../../transport/v2rayxhttp/conn.go):

- `streamConn`/`splitConn`/`packetConn`: флаг `localClosed atomic.Bool`
  (ставится в `Close()` и в expire read-deadline — ДО закрытия reader'а,
  чтобы разбуженный `Read` уже видел его). В `Read`: `err == nil` →
  разовый `noteSuccess` (гейт-поле, reader один per conn); удалённая
  ошибка → `noteFailure`.
- `sendPacket`: после `drainAndClose` — `noteSuccess`.

[transport/v2rayxhttp/client.go](../../../transport/v2rayxhttp/client.go)
/ `DialContext`: `c.xmux.get()` → `c.xmux.getContext(ctx)`.

**Баг [SPEC 059](../059-XHTTP_XMUX/SPEC.ru.md), независимый от брекера.** `newSplitConn` принимал параметр `xmux
*xmuxRelease` и не записывал его в структуру — поле оставалось nil. Значит
`c.xmux.release()` в `splitConn.Close()` и `splitConn.fail()` был nil-no-op:
stream-up никогда не возвращал pooled-соединение, `openUsage` рос монотонно, и
соединение, снятое с ротации, не сносилось никогда (отложенный teardown ждёт
`openUsage <= 0`). На `max_concurrency` это ещё и вытесняло переиспользование:
пул считал занятыми давно мёртвые стримы. Исправлено записью поля; брекеру то же
поле нужно для `noteRead`.

[transport/v2rayxhttp/meta.go](../../../transport/v2rayxhttp/meta.go)
/ `applyUplinkData`: `request.GetBody`.

## 4. Что не сделано и почему

- **Backoff на открытие дополнительных соединений при непустом пуле**
  (`max_connections`-ветка, все-на-потолке-concurrency-ветка): в шторме
  пул пуст — эти ветки не участвуют; блокировать их значит стопорить
  здоровые dial'ы из-за хвостовых ошибок доживающих стримов.
- **Отличение причин отказа** (GOAWAY vs RST vs timeout): брекеру всё
  равно — любой стабильно умирающий путь должен затухать одинаково.
- **Health-check / полуоткрытое состояние**: первый dial после окна и
  есть проба; отдельный пробник — лишняя сущность.

## 5. Верификация

Юнит (fake-транспорты, как в `xmux_test.go`; тайминги через переменные):

- 3 подряд ошибки roundTrip → `evictCause() == "failing"`, соединение
  эвиктится, `get()` после этого отдаёт новый транспорт.
- Успех между ошибками сбрасывает счётчик — trip не происходит.
- Trip №1/№2/№3 → окно 100/200/400мс; потолок 3с; успех сбрасывает.
- `getContext` в окне backoff ждёт; отмена ctx возвращает ошибку сразу.
- Read-классификация: удалённая ошибка тела = failure; `io.EOF` и
  локальный Close/deadline = нейтрально; первый успешный Read = success.
- `sendPacket`-запрос несёт `GetBody`, повторный вызов отдаёт тот же
  payload с нулевого смещения.

Поле: сценарий issue #14 (CDN, рубящий upload-стримы) — ЦП не залипает на 100%,
после закрытия speedtest нагрузка спадает сама. Репортёр подтвердил это на
`lx.35` (2026-09-06).
