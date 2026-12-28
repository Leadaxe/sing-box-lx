# SPEC: 058 — GET_URL_VIA_OUTBOUND

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — `GetURLViaOutbound`: HTTP-пробник узла с возвратом тела ответа; расширение libbox command-протокола (CONSTITUTION §3.6) |
| Статус | D (done) — код + тесты + сборки; отгружено в `v1.14.0-lx.25-rc.1`; полевой проверки не было, в поле без жалоб, закрыта владельцем 2026-09-24. Дополнение 2026-11-29 — заголовки ответа и цепочка редиректов (§2.4), решение владельца; в `lx`, живая проверка через WARP пройдена, отгружено в `v1.14.4-lx.39` |
| Ветка | `lx` |
| Связанные | [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md) (`URLTestOutbound` — донор резолва тега и модели отмены) · [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.ru.md) (образец объекта-возврата) · [SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.ru.md) (форма возврата libbox) |

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Контракт](#2-контракт)
- [3. Механизм](#3-механизм)
- [4. Безопасность](#4-безопасность)
- [5. Границы](#5-границы)
- [6. Критерии приёмки](#6-критерии-приёмки)

## 1. Проблема

Без этого вызова вся диагностика узла — одно число. `URLTestOutbound` отвечает
«жив, N мс», а пользователи жалуются на другое: «пинг есть, а сайты
не открываются», «узел работает, но сервисы считают меня другой страной»,
«WARP подключён, а `warp=off`». Это вопросы про содержимое ответа
(exit-IP, гео, заголовки), и из клиента (CC) на них ответить нечем:

- `URLTestOutbound` тело выбрасывает — возвращает только delay/error.
- `libbox.NewHTTPClient()` ходит мимо ядра (обычный `net.Dialer`,
  максимум socks-обход) — узел по тегу им не проверить.
- Снаружи проверка конкретного узла выражается только временным
  переключением активного selector'а на него — это рвёт живые соединения
  пользователя и создаёт гонку при возврате.

У апстрима такого вызова нет, потому что нет сценария «per-node
диагностика из хост-приложения»: официальный GUI показывает только
задержки. У нас сценарий есть, поэтому шов наш.

## 2. Контракт

Синхронный unary RPC — один вызов, один ответ, без стрима.
Отмена — закрытием вызова (модель `URLTestOutbound`).

```proto
// lx:begin lx_command
rpc GetURLViaOutbound(GetURLViaOutboundRequest) returns (GetURLViaOutboundResponse) {}

message HttpHeaderPair {
  string key = 1;
  string value = 2;
}
message GetURLViaOutboundRequest {
  string outboundTag = 1;              // outbound ИЛИ endpoint (WG/AWG/…)
  string link = 2;                     // полный URL, http/https
  uint32 timeout = 3;                  // мс; 0 → ограничен только ctx вызова
  uint32 maxBytes = 4;                 // 0 → дефолт 256 KiB; клампится к потолку 1 MiB
  repeated HttpHeaderPair headers = 5; // опционально; пустой список = без заголовков
}
message GetURLViaOutboundResponse {
  uint32 httpStatus = 1;   // 0 ⇔ error != ""
  bytes body = 2;          // обрезано по maxBytes
  bool truncated = 3;      // тело было длиннее лимита
  string contentType = 4;  // Content-Type ответа as-is
  string remoteAddr = 5;   // адрес соединения изнутри туннеля (см. §2.2)
  uint32 elapsedMs = 6;    // от начала dial до конца чтения тела
  string error = 7;        // Variant B, см. ниже
  repeated HttpHeaderPair responseHeaders = 8; // заголовки ответа, §2.4
  bool headersTruncated = 9;                   // часть заголовков отброшена по лимиту
  repeated GetURLRedirect redirects = 10;      // пройденные редиректы по порядку, §2.4
}
message GetURLRedirect {
  string link = 1;                             // какой адрес запросили на этом шаге
  uint32 httpStatus = 2;                       // 301/302/307/308…
  string location = 3;                         // куда отправил
  string remoteAddr = 4;                       // адрес соединения этого шага
  repeated HttpHeaderPair responseHeaders = 5;
}
// lx:end lx_command
```

### 2.1 Модель ошибок — Variant B (как `URLTestOutbound`)

Каждый прикладной исход — в payload, не в transport-ошибке gRPC;
handler всегда возвращает `(resp, nil)`. Источник правды — поле `error`:

| Исход | Ответ |
|-------|-------|
| Сервер ответил (любым статусом: 200, 403, 500…) | `error == ""`, `httpStatus`/`body`/… заполнены. Не-2xx — результат, а не ошибка: 403 от Cloudflare показывает, кто отказал |
| Тег не найден ни в outbound, ни в endpoint | `error = "outbound or endpoint not found: <tag>"` |
| dial/TLS/таймаут/обрыв чтения | `error = <причина>` |
| Сервис не STARTED | transport-ошибка (`os.ErrInvalid`) — как у `URLTestOutbound` |
| Без `with_lx_command` | `Unimplemented` (stub-двойник) |

### 2.2 Семантика полей

- **`httpStatus`** — код финального ответа. Редиректы следуются
  (лимит Go по умолчанию, 10), каждый хоп — через тот же узел;
  возвращается статус конечной точки.
- **`body`** — `bytes`, не `string`: тело произвольно и не обязано быть
  валидным UTF-8 (proto3-`string` этого требует). Обрезка — по клампнутому
  `maxBytes`, признак — `truncated`.
- **`remoteAddr`** — адрес, с которым установлено соединение изнутри
  туннеля (результат резолва цели через узел). Это не exit-IP
  узла — exit-IP приносит тело (`cdn-cgi/trace`). Поле отвечает на
  «куда резолвился домен через этот узел».
- **`elapsedMs`** — полное время обмена, включая чтение тела; это не
  замер задержки и в историю urltest не пишется (см. §3).
  Время, за которое узел будят и ждут его туннель, сюда не входит
  ([SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md#38-замер-одного-узла-ждёт-его-туннель)).
- **`headers`** запроса: применяются as-is; пара с ключом `Host`
  переопределяет `Host` запроса (в Go это отдельное поле, не заголовок).
  `User-Agent` по умолчанию ядро не подменяет; нужен свой — клиент
  передаёт парой.

### 2.3 Форма в libbox (контракт с клиентом)

```go
type HTTPHeaders struct{ ... }              // минимальный билдер
func NewHTTPHeaders() *HTTPHeaders
func (h *HTTPHeaders) Add(key string, value string)

func (c *CommandClient) GetURLViaOutbound(
    outboundTag string, link string,
    timeout int32, maxBytes int32,
    headers *HTTPHeaders,                   // nil = без заголовков
) (*GetURLResult, error)

func (r *GetURLResult) Status() int32       // 0 при неудаче обмена
func (r *GetURLResult) Content() string     // тело; бинарное → лоссиконверсия UTF-8
func (r *GetURLResult) Truncated() bool
func (r *GetURLResult) ContentType() string
func (r *GetURLResult) RemoteAddr() string
func (r *GetURLResult) ElapsedMs() int32
func (r *GetURLResult) Headers() []HTTPHeader  // §2.4
func (r *GetURLResult) HeadersTruncated() bool
func (r *GetURLResult) Redirects() []GetURLRedirect  // §2.4; у шага —
                                            // Link, Status, Location, RemoteAddr, Headers
```

- **Опциональность `headers`** выражается nullable-объектом: `nil` — легальный вызов.
  Билдер — форма линии 1.14, где мост gomobile не умеет ни variadic, ни коллекций
  кроме `[]byte`; линия 1.15 (sing-ffi) её сохраняет, а списки отдаёт срезами.
- **Возврат — объект с геттерами**, не голая строка: требование биндинга
  ([SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.ru.md)), та же форма,
  что `RunningConfig`.
- `Content()` отдаёт `string`: инструмент рассчитан на текстовые
  диагностические эндпоинты; бинарное тело через мост доедет с потерями
  (см. §5).
- Прикладная неудача (`error != ""` в payload) мапится в Go-`error`
  вызова — симметрично `URLTestOutboundResult`.

### 2.4 Заголовки ответа

Решения владельца 2026-11-29. Заголовки показывают, кто ответил:
заглушка провайдера, CDN или сам сайт (`Server`, `Cf-Ray`, `Via`,
`X-Cache`, `Location`); по статусу и телу это часто не различить.

- **Состав** — все заголовки ответа, на который пришёл `httpStatus`
  (после редиректов — конечного), парами имя → значение.
- **Порядок.** Имена — по алфавиту; повторы одного имени (`Set-Cookie`) —
  отдельными парами в порядке прихода. Порядок прихода разных имён не
  сохраняется: `net/http` хранит заголовки словарём, а в HTTP/2 исходный
  порядок не восстановить. Имена — в каноническом виде Go (`Cf-Ray`).
- **Лимит** — 16 KiB на сумму длин имён и значений, фиксированный, без
  поля в запросе. Пара, которая не помещается, отбрасывается целиком,
  а следующие, если влезают, берутся: один огромный
  `Content-Security-Policy` не прячет `Location` и `Server`; ставится
  `headersTruncated`. Обрезанных
  посреди значения нет.
- **Редиректы — стопкой.** Каждый пройденный редирект — шаг в
  `redirects` по порядку: запрошенный адрес, статус, `Location`, адрес
  соединения и заголовки. По заголовкам шага видно, кто редиректил:
  провайдер, CDN или сайт. Тела промежуточных ответов не отдаются.
  Лимит 16 KiB — общий на заголовки всей цепочки и конечного ответа;
  не хватает места — первыми отбрасываются заголовки промежуточных
  шагов, статус, `Location` и адрес шага остаются всегда.
- **Форма в libbox** — список пар, как атрибуты стадий в тесте
  соединения. Существующие поля и сигнатура вызова не меняются; старый
  клиент новое поле не читает.
- **В лог ядра не пишутся**, как и тело (§4): `Set-Cookie` и прочее
  уходят только вызывающему.

Те же правила — у ответа теста соединения ([SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md) §3.1).

## 3. Механизм

- **Handler** — сосед `URLTestOutbound` в build-tag-паре
  `started_service_command_lx.go` / `_stub.go`. От донора берётся
  дословно: проверка STARTED, резолв тега в обоих менеджерах (outbound → endpoint; endpoint встраивает `adapter.Outbound`, значит
  `N.Dialer` есть у обоих), модель отмены — тест дочерен per-call ctx
  gRPC, `timeout > 0` наслаивает дочерний deadline в мс.
- **HTTP-клиент на вызов**: `http.Transport{DialContext: detour.DialContext}`,
  `ForceAttemptHTTP2`, `TLSHandshakeTimeout = C.TCPTimeout`,
  `DisableKeepAlives` — одноразовый, соединение не кешируется, чтобы
  не держать сокет через узел после ответа.
- **Корни TLS на Android**: системный пул `crypto/x509` в mobile-процессе
  пуст — HTTPS обязан работать тем же механизмом certificate-store,
  которым уже пользуется `libbox.NewHTTPClient` (`C.IsAndroid`-ветка).
  Store создаётся на вызов и закрывается с ним либо переиспользуется
  инстансом — решение за PLAN, требование — «https://1.1.1.1/… работает
  на девайсе без кастомных корней в конфиге».
- **Корни TLS и часы ядра**: если у ядра есть хранилище сертификатов (задана секция
  `certificate`, или Android, где оно у ядра есть всегда), пробник берёт его пул
  из контекста ядра — корню из секции `certificate` он доверяет так же,
  как трафик через узел. Часы NTP ядра он берёт всегда, есть хранилище или нет
  ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96), [HISTORY.md](HISTORY.md)).
  Хранилище Android на вызов выше остаётся запасным путём для ядра без хранилища.
- **Чтение тела**: `io.LimitReader(maxBytes+1)`; прочитано больше лимита →
  усечь до лимита, `truncated = true`. Кламп: `0 → 256 KiB`,
  запрошенное выше потолка `1 MiB` — прижимается к потолку.
- **`remoteAddr`** — `httptrace.GotConn → conn.RemoteAddr()`. Conn без адреса (naive: cronet-go отдаёт nil) → поле пустое, без паники ([SPEC 099](../099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.ru.md)).
- **История urltest не меняется**: фетч — не замер (время включает тело,
  URL произвольный), и запись в `urlTestHistoryStorage` испортила бы показания
  задержек в UI. Этим вызов отличается от донора.
- Регенерация proto — пиненым тулчейном, идемпотентно.

## 4. Безопасность

- **SSRF-поверхность.** Вызов позволяет управляющей стороне ходить по
  произвольным URL через туннели пользователя и читать ответ. Риск ограничен
  контекстом, а не кодом: форк client-focused, libbox линкуется в наше же
  приложение, вызов за `with_lx_command`, канал управления и так владеет
  ядром целиком (включая полную подмену конфига). GET-only и кламп тела —
  границы против превращения пробника в универсальный HTTP-клиент.
- **Тело не логируется.** Ответ идёт только вызывающему; в лог ядра
  попадает только факт или ошибка обмена.
- **Заголовки ответа не логируются** — по той же причине, что тело (§2.4).
- **Секретов в запросе нет** сверх того, что клиент сам положил
  в headers; канал локальный (unix socket / in-process) — новой
  поверхности утечки нет.

## 5. Границы

- Только GET; произвольные методы/тела запроса — вне скоупа
  этого вызова (расширение = отдельный вызов и отдельное решение).
- Ядро не парсит тело — форматы внешних сервисов живут на стороне CC.
- Бинарные тела доезжают с потерями (`Content()` — UTF-8); инструмент —
  для текстовых эндпоинтов.
- Не заменяет проверку «через что я хожу сейчас» — состояние туннеля
  целиком проверяется обычным запросом с устройства.
- Проба тратит трафик и будит спящие WG-узлы: клиент вызывает
  её только по явному действию пользователя, без фоновых обходов.

## 6. Критерии приёмки

- [x] Резолв тега в обоих менеджерах: outbound и endpoint проверяются
  одним и тем же вызовом (`TestGetURLViaOutbound_ResolvesOutboundAndEndpoint_LX`).
- [x] Не-2xx → `error == ""`, статус/тело/Content-Type заполнены
  (`TestGetURLViaOutbound_NonOKIsResult_LX`).
- [x] Кламп `maxBytes`: 0 → дефолт; выше потолка → потолок; тело длиннее
  лимита → усечено ровно по лимиту, `truncated = true`
  (`TestGetURLViaOutbound_ClampsAndTruncates_LX`); тело ровно в лимит
  не помечается обрезанным (`…_ExactLimitIsNotTruncated_LX`).
- [x] Variant B: несуществующий тег / отказ dial / таймаут → ошибка
  в payload, `(resp, nil)` от handler'а (`…_VariantB_LX`); не-STARTED →
  transport-ошибка (`…_NotStarted_LX`).
- [x] Отмена: закрытие вызова обрывает висящий фетч на dial
  (`…_CancelAbortsFetch_LX`).
- [x] История urltest после вызова не изменилась
  (`…_LeavesURLTestHistoryIntact_LX`).
- [x] `Host` из заголовков перекладывается в поле запроса
  (`…_HostHeaderOverridesHost_LX`).
- [x] Stub-эквивалентность: без `with_lx_command` → `Unimplemented`
  (`TestGetURLViaOutboundStub_LX`); обе сборки (`daemon`+`libbox`,
  с тегом и без) компилируются.
- [x] Регенерация proto идемпотентна, non-SPEC-шум отревёрчен
  (чужие `pb.go` и сабмодуль `gvisor` возвращены в исходное состояние).
- [x] Полный бинарь с LX-тегами собирается, `check -c lx-test/config/minimal.json`
  зелёный; прогон пакета чистый под `-race`.
- [x] Полевая проверка с девайса: `https://1.1.1.1/cdn-cgi/trace` через
  WG-endpoint и через vless-outbound возвращает тело с `ip=`/`warp=`;
  HTTPS работает на Android без кастомных корней — не проводилась; в поле с `v1.14.0-lx.25-rc.1` без жалоб, снята владельцем 2026-09-24
- [x] Заголовки ответа (§2.4): порядок имён и повторов, обрезка целыми
  парами по 16 KiB с `headersTruncated`, при редиректе — заголовки
  конечного ответа; libbox-список отдаёт те же пары.
- [x] Редиректы стопкой: цепочка из нескольких 3xx отдаёт шаги по
  порядку со статусом, `Location` и заголовками; при нехватке лимита
  отбрасываются заголовки промежуточных шагов, а не сами шаги.
- [x] Живая проверка: через узел WARP к
  `https://www.cloudflare.com/cdn-cgi/trace` в заголовках есть `Server`
  и `Cf-Ray` (2026-11-29, WARP MASQUE с Mac)
