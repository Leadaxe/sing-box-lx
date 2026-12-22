# SPEC: 094 — XHTTP_LOCAL_CLOSE_NOT_FAILURE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — два дефекта на границе xhttp-conn, оба наши (форк-нативный пакет `transport/v2rayxhttp`) |
| Статус | D (done) — обе правки в дереве, стражи в `breaker_test.go` red/green, пакет под `-race`, vet и тесты как в CI, стенды `lx-test` зелёные, `lx-build` + `check`; живой A/B-стенд 2026-09-24 (§3.4): ERROR-строки 13/13/15 → 0/0/0 при тех же соединениях и всех curl 200; полевое подтверждение репортёра (§3.5) впереди; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| База | `4ca8e8974` (v1.14.1-lx.8) |
| Связано | [076](../076-XHTTP_XMUX_BREAKER/SPEC.ru.md) (брейкер, в котором дефект 1), [082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.ru.md) (образец для дефекта 2: h2-специфику не выпускать из conn), [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) (conn-scoped контекст запросов), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) (массовый `Close()` через `interrupt_exist_connections`) |

До этой задачи XHTTP-узлы под urltest без причины вытеснялись из пула, а лог ядра был полон ошибок при успешных запросах. Заявка — [LxBox #148](https://github.com/Leadaxe/LxBox/issues/148) (theyusa, 2026-09-19, ядро lx.4): «XHTTP-узлы под urltest в selector'е с `interrupt_exist_connections: true` циклически вытесняются, лог полон `connection download closed: http2: response body closed`, WS на том же сервере чист». Разведка стороны приложений 2026-09-24 (стенд на Mac с двумя живыми `vless+xhttp+reality`, юнит-проба брейкера) сняла подозрения с LxBox и `lx_idle_suspend` и нашла два дефекта в ядре. Между lx.4 и lx.8 `transport/v2rayxhttp` не менялся, поэтому апгрейд сам по себе жалобу не закрывает.

---

## 1. Дефекты

### 1.1 Брейкер считает нашу же отмену сбоем стрима

`xmuxClient.roundTrip` (`transport/v2rayxhttp/xmux.go`) отмечает `noteFailure()` на любую ошибку `RoundTrip`. Запросы `stream-up` (download GET и upload POST) и upload-POST `packet-up` живут на conn-scoped контексте ([SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md)); `Close()` conn'а ставит `localClosed`, закрывает reader и в конце вызывает `cancel()`. Ещё живой `RoundTrip` возвращает `context.Canceled`, и брейкер записывает его как сбой. Три таких отмены подряд — `evictCause = "failing"`: здоровое пуловое соединение вытесняется, у менеджера взводится backoff на открытие нового.

`localClosed` защищает только путь чтения тела (`connBreaker.noteRead`); `roundTrip` о нём не знает. Массовый `Close()` в поле даёт `interrupt_exist_connections: true` у selector'а и urltest: каждая смена выбора закрывает пачку conn'ов ([SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md)). У репортёра шесть вариантов одного сервера под urltest с близкой задержкой, поэтому выбор флапает и отмены идут сериями.

У Xray брейкера нет: причина `failing` и backoff — наш механизм ([SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.ru.md)).

### 1.2 Наш `Body.Close()` виден релею как ошибка

`streamConn.Read` / `splitConn.Read` / `packetConn.Read` отдают ошибку чтения тела наружу как есть (после `HideStreamError`). Когда тело закрыли мы (`Close()` conn'а, истёкший read-deadline), заблокированный `Read` просыпается с `http2: response body closed` (h2, `errClosedResponseBody`) или `http: read on closed response body` (h1). `E.IsClosedOrCanceled` из sing этих sentinel'ов не знает, и апстримный релей (`route/conn.go`) пишет `connection download closed: …` на ERROR. На живом узле каждый успешный запрос (HTTP 204, 6 из 6 на стенде) даёт одну такую строку при нуле вытеснений. У WS тело закрывается путём, который релей распознаёт, поэтому репортёр видит в логе ошибки только у XHTTP.

---

## 2. Решение

### 2.1 Предикат брейкера

В `xmuxClient.roundTrip` ошибка `errors.Is(err, context.Canceled)` не считается сбоем стрима. Ошибка этого вида возникает только у нас: conn-scoped `cancel()` из `Close()` или отмена вызывающего. Сервер, CDN и DPI дают `http2.StreamError`, `ECONNRESET`, `io.EOF`, GOAWAY-ошибки — они остаются сбоями. `context.DeadlineExceeded` тоже остаётся сбоем: `RoundTrip`, не получивший заголовков до дедлайна на пуловом h2-соединении, — тот случай, который брейкер ловит (полуживой пир, [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.ru.md)).

Не делается: протаскивание `localClosed` в `roundTrip`. Это четыре call-site ради того же результата, и такая проверка ошибочно считала бы сбоем отмену вызывающего, которая к здоровью пулового соединения не относится.

Форма ошибки проверена: `x/net/http2` при `ctx.Done()` возвращает `cancelRequest(cs, ctx.Err())`, то есть `context.Canceled` доходит без обёртки; h1 (`net/http`) и h3 (`quic-go/http3`) отдают `ctx.Err()` по тому же контракту.

### 2.2 Закрытое нами тело = `net.ErrClosed`

В трёх `Read` после `noteRead` (брейкер классифицирует сырую ошибку, порядок из [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.ru.md) сохраняется) ошибка проходит через `connBreaker.outboundErr`: если `err != nil && localClosed`, наружу уходит `net.ErrClosed`, а когда тело закрыл истёкший read-deadline — `os.ErrDeadlineExceeded` (таймаут обязан остаться `net.Error` с `Timeout() == true`, [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md); `readDeadline.dead` закрывается только при истечении, `stop()` его не трогает, поэтому это различимо). `io.EOF` не подменяется и под гейтом: чистое завершение сервера в гонке с нашим `Close()` остаётся чистым завершением. Исключение — `packet-up`, закрытый с недосланным остатком: там любой `Read` после `Close()` отвечает `net.ErrClosed` ([SPEC 141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.ru.md)). Гейт по `localClosed`, а не по тексту sentinel'а: `errClosedResponseBody` и `errReadOnClosedResBody` не экспортированы, а флаг ради этой гонки ставится до закрытия reader'а. Удалённая ошибка (`StreamError`) под гейт не попадает: при ней `localClosed` не взведён.

Правка на границе conn, не в `route/conn.go`: файл апстримный, новый шов ради классификации чужого sentinel'а противоречит §2 конституции, а прецедент [SPEC 082](../082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.ru.md) уже держит h2-специфику внутри пакета. Заодно закрываются варианты `dl=h1`/`dl=h3`, до которых правка релея не дотянулась бы единообразно.

`v2rayhttp` и `v2raygrpclite` читают тела теми же путями; у них тот же симптом возможен, но заявки нет — вне объёма, отмечено в FEATURE 002 как «за чем следить».

### 2.3 Границы

- `option/` не меняется: ни новых ключей, ни дефолтов; провод не меняется.
- Брейкер, backoff и остальные причины вытеснения ([SPEC 059](../059-XHTTP_XMUX/SPEC.ru.md)/[076](../076-XHTTP_XMUX_BREAKER/SPEC.ru.md)) не меняются.
- `lx_idle_suspend` к XHTTP не применяется и не трогается.
- Текст сообщения LxBox «re-syncing tunnel (heartbeat/streams were paused)» — сторона приложения, решение владельца.

---

## 3. Критерии приёмки

1. `breaker_test.go`: три `roundTrip` с `context.Canceled` подряд не меняют `evictCause()` и не взводят backoff; тот же сценарий с `context.DeadlineExceeded` и с удалённой ошибкой (`ECONNRESET`, `http2.StreamError`) по-прежнему даёт `failing` (red-check: без правки первый тест красный).
2. Юнит на `Read` каждого из трёх conn'ов: reader, чей `Read` после `Close()` возвращает `errors.New("http2: response body closed")`, наружу даёт `net.ErrClosed`; после истёкшего read-deadline — `os.ErrDeadlineExceeded`; без `Close()` та же ошибка проходит как есть; `io.EOF` (с `Close()` и без) и `StreamError` не подменяются.
3. `go test -race ./transport/v2rayxhttp/...` и `lx-test` зелёные; `make -f Makefile.lx lx-build`; CI под всеми наборами тегов.
4. Стенд из разведки (два живых `vless+xhttp+reality` под urltest в selector'е, `interrupt_exist_connections: true`): переключения селектора на живом стриме — ноль строк ERROR `connection download closed` при успешных запросах и ноль `evicted … cause=failing` без реальных сбоев. Выполнено 2026-09-24 (стенд стороны приложений, скрипт и конфиги ядра, шесть последовательных прогонов на одних узлах: `auto` и `stream-up` с четырьмя переключениями selector'а на живом 60-МБ download и шестью переключениями с запросами; `flap` — четыре outbound под urltest с `interval: 10s`, `tolerance: 50`, шесть тиков):

   | Прогон | curl | ERROR `response body closed` | `cause=failing` | `opened connection` |
   |---|---|---|---|---|
   | lx.8 auto / stream-up / flap | все 200 | 13 / 13 / 15 | 0 / 0 / 0 | 2 / 2 / 4 |
   | HEAD auto / stream-up / flap | все 200 | 0 / 0 / 0 | 0 / 0 / 0 | 2 / 2 / 4 |

   У ядра с фиксом ноль строк ERROR любого вида; закрытия прерванных потоков ушли на trace. Регрессии нет: те же соединения, все запросы 200, переключения selector'а на живом download приняты. Дефект 1.1 на этих узлах вживую не проявился ни у базы, ни у фикса (`failing` = 0): сервер отвечает быстро, и upload-POST не застаётся `Close()` в полёте; его доказательство остаётся за юнитом `TestRoundTripLocalCancelIsNeutral` (red-check). Логи (маскированные) — в стенде стороны приложений, `issue148/ab_report.md`.
5. Полевое подтверждение репортёра #148 на ядре с фиксом (через LxBox после бампа пина) — впереди; задача закрыта владельцем 2026-11-14 без него.

## 4. За чем следить

- `golang.org/x/net/http2` и `net/http`: возврат `ctx.Err()` из `RoundTrip` без обёртки — на каждом бампе прогонять `breaker_test.go`; если библиотека начнёт оборачивать, предикат перейти на `errors.Is` по цепочке (он и так `errors.Is`) — ломается только при замене sentinel'а.
- `common/interrupt` и [SPEC 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md): массовый `Close()` остаётся обычным путём; новый способ закрытия conn'а мимо `Close()` (например, прямой `reader.Close()`) обойдёт `localClosed` и вернёт дефект 1.2.
