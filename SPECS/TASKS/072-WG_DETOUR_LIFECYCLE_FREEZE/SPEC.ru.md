# SPEC: 072 — WG_DETOUR_LIFECYCLE_FREEZE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

**Touches:** P11 + P12 — задача владеет обоими обещаниями (остановка стартующего сервиса не должна ронять процесс; один мёртвый detour-узел не должен замораживать сетевую машинерию процесса); P1 — запись реестра несёт условия снятия.

Эта задача — единственный владелец семьи полевых отказов жизненного цикла WG-эндпоинта. Она поглощает SPEC [070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md) (краш по гонке старта и закрытия) и SPEC [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) (дедлок bind-дайла и паузы) — их каталоги стали указателями сюда, а механизмы живут без изменений под прежними маркерами `// lx: SPEC 070` / `// lx: SPEC 071` (сохранены, чтобы не плодить правки в файлах рядом с upstream; все три номера маркеров принадлежат этой задаче) — и добавляет два среза, которых, как показал полевой дамп 2026-08-17, не хватало. Обоснование слияния и история: [HISTORY.md](HISTORY.md).

| Поле | Значение |
|------|----------|
| Тип | B (семья багов) — гонки жизненного цикла демона и неограниченные ожидания вокруг WG-эндпоинта и его detour-транспорта; три полевых дампа, по одному механизму на дамп, каждый закрывает часть семьи |
| Статус | D (done) — все четыре механизма в дереве; новые срезы юнит-тестами красные/зелёные; наборы `-race` зелёные; на машине сообщившего клиента не прогонялось, в поле с `v1.14.0-lx.27-rc.4` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Base | суперпроект `e50030345` ([SPEC 070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md) и [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) выпущены в `v1.14.0-lx.27-rc.2`; срезы 3–4 поверх) |
| Связано | [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) (дедлайны соединений; её страж dial-контекста, на котором строились срезы 3–4, снят задачей [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) — дайл ждёт подъёма), [061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.ru.md) (асинхронное ожидание download, которое эта задача оставляет нетронутым), [059](../059-XHTTP_XMUX/SPEC.ru.md) (пулированные соединения; `fail` освобождает слот), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.ru.md) (тот же класс «мёртвый detour замораживает постороннюю машинерию»), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md) (заходы suspend/rebind умножают подверженность), [030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md)/[047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.ru.md) (соседние окна жизненного цикла) |

**Touches (код):**
- `protocol/wireguard/endpoint.go` (`Start` под `resumeMu` + гейт `closing`) — `// lx: SPEC 070`;
- `transport/wireguard/client_bind.go` (ограниченный дайл) — `// lx: SPEC 071`;
- `transport/v2rayxhttp/conn.go` (разрыв pipe при сбое подъёма, контексты запросов в границах соединения, ограничение packet-up POST) — `// lx: SPEC 072`, нативный для форка пакет;
- тесты `protocol/wireguard/endpoint_start_close_race_lx_test.go`, `lx-test/startclose/`, `transport/wireguard/client_bind_dial_timeout_lx_test.go`, `transport/wireguard/endpoint_pause_dispatch_lx_test.go`, `transport/v2rayxhttp/raise_failure_test.go`.

Зависимость `sing`, сабмодуль wireguard-go и демон не затрагиваются.

## Оглавление

- [Проблема — три полевых дампа, одна семья](#проблема--три-полевых-дампа-одна-семья)
- [Корневые причины (состояние после SPEC 070/071)](#корневые-причины-состояние-после-spec-070071)
- [Исправление — четыре механизма, текущее состояние](#исправление--четыре-механизма-текущее-состояние)
- [Что не сделано и почему](#что-не-сделано-и-почему)
- [Верификация](#верификация)
- [Условия снятия (HOTFIXES P1)](#условия-снятия-hotfixes-p1)

## Проблема — три полевых дампа, одна семья

Профиль, общий для всех трёх сообщивших: WireGuard-эндпоинты поверх `detour`
(VLESS + XHTTP), большие группы аутбаундов, частые start/stop/reload.

1. **2026-08-12** (ядро `lx.25-rc.3`, дамп на 54 минуты): `ClientBind.connect()`
   дайлил detour без дедлайна, держа `connAccess`; дайл упирался в `io.Pipe.Write`,
   который никто не читал; менеджер паузы `sing` вызывал колбэки под собственной
   блокировкой. Один полуживой узел заморозил отправки, закрытия, ребайнды и
   доставку паузы по всему процессу. → механизмы 1–2 (выпущены как
   [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md), вместе с гейтом краша [SPEC 070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md) по отчёту от 2026-08-16).

2. **2026-08-16** (ядро `lx.27-rc.1`, краш): остановка во время медленного старта —
   `CloseService` запускает `Box.Close` параллельно с ещё идущим
   `Box.Start`, а nil-присваивание `closeTunDevice` из [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) сделало это
   детерминированным SIGSEGV. → механизм 1 (выпущен как [SPEC 070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md)).

3. **2026-08-17** (ядро `lx.27-rc.2`, дамп на 38 минут, оба фикса уже в
   бинаре): отказ прошёл через две дыры, которые закрывает эта задача:

   - **Страж снимается и при сбое подъёма.** g275: `connect()` взвёл свой 15-секундный
     `dialCtx`, дайл XHTTP отдал соединение наверх, `vless.WriteRequest` записал
     заголовок протокола в upload-pipe — а пулированное HTTP-соединение
     провалило `RoundTrip`, так и не приняв тело запроса (x/net
     http2 не закрывает `req.Body` при ошибках до принятия). Ветка ошибки
     `dialStreamOne` закрыла `created` через `setupReader(nil, err)`; страж
     [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) снимается по `created` независимо от успеха, так что разорвать pipe
     стало некому, а дедлайну нечего было отменять.
     Write завис на 38 минут, держа `connAccess` и `device.net.RLock`
     (взят `Peer.SendBuffers`, peer.go:167). За ним: g305
     (receive→connect) на `connAccess`; g927 (отсоединённое применение паузы →
     `Device.Down` → `BindClose`) на `device.net.Lock`, держа `pauseOpAccess`
     (дамп снят на линии 1.14; на 1.15 этот мьютекс — апстримный `stateAccess`);
     g934 (`Endpoint.Close`) на `pauseOpAccess`; g52
     (`StartOrReloadService → Box.Close → endpoint.Manager.Close`, прикованный
     к gomobile-потоку), держащий мьютекс менеджера; 11 горутин в
     `Manager.Get` за ним — каждый `DetourDialer.init` в процессе. Старый box
     закрылся наполовину, новый не стартовал: трафика не было совсем, включая `direct`, хотя проба приложения (отдельная сессия) продолжала проходить.
     Отсоединённая рассылка паузы из [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) сработала, и
     менеджер паузы не заблокировался, но цепочка закрытия всё равно встала.

   - **Дедлайн дайла рвёт поднятый поток.** Запросы XHTTP шли на dial-контексте
     (`newRequest(ctx)`), а http2 привязывает всё время жизни потока к
     контексту запроса. Дедлайн [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) поэтому обрывал каждое здоровое
     detour-соединение через 15 с после подключения — хотя по замыслу
     cancel-lifetime после подъёма должен был быть no-op.
     Эндпоинт переподключался в постоянном 15-секундном цикле (застрявший дайл
     в дампе — примерно 4-е поколение, через минуту после старта box), каждый раз
     заново поднимая поток на деградирующем пуле XMUX, пока не сработала дыра стража. У
     packet-up последствия тяжелее: каждый upload POST захватывал dial-контекст — POST умирали
     вместе с ним (цикл WG), или, при неограниченном dial-контексте,
     зависшее пулированное соединение блокировало Write навсегда, а `Close` не мог прервать
     ожидающий RoundTrip скачивания («torn down via the dial context
     instead» — чего неограниченный контекст никогда не вызывает).

## Корневые причины (состояние после SPEC 070/071)

- **(C) Пути сбоя подъёма не разрывали upload-pipe.** Страж 050
  покрывает одно окно — отмену dial-контекста до `created`, — а `created` закрывается и при ошибке. Любой путь, на котором подъём проваливается
  (ошибка RoundTrip, не-200, мёртвое пулированное соединение), оставлял заблокированный или будущий
  Write без возможности прервать. Это прямая причина 38-минутного зависания.
- **(D) Время жизни потока было привязано к dial-контексту.** Верно для
  неограниченного контекста в границах соединения (форма upstream v2rayhttp), неверно в тот
  момент, когда вызывающий законно ограничивает дайл — а именно это [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) заставил делать
  WG bind. 15-секундный цикл появился из-за самого фикса: он дал ~240 заходов в (C) в час на
  эндпоинт.

Оба дефекта — в нашем нативном для форка транспортном пакете; ограничение из [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) сделало один из них частым.

## Исправление — четыре механизма, текущее состояние

1. **Гейт гонки старта и закрытия** (`protocol/wireguard/endpoint.go` —
   `// lx: SPEC 070`): `Start(stage)` — критическая секция под `resumeMu` с
   гейтом `closing`. Вторая половина, атомарный CAS в `Box.Close`, снята:
   апстримный `Scope.Close` отдаёт очистку одному вызывающему. Демон больше не
   закрывает box, который ещё стартует: с апстримного `cfddedb3d` `CloseService`
   прерывает старт и ждёт его конца. Гейт держим ради программ, которые
   встраивают box и сами зовут `Box.Close`, и потому, что падение, от которого он
   защищает, наше: наш `Close` обнуляет tun-устройство
   (`transport/wireguard/endpoint_close_lx.go`), апстримный — нет.

2. **Ограниченный bind-дайл** (`transport/wireguard/client_bind.go` —
   `// lx: SPEC 071`): `connect()` дайлит под
   `WithTimeout(bindCtx, C.TCPTimeout)`, cancel освобождается при смерти поколения.
   Вторая половина, наша отсоединённая рассылка событий паузы, снята: апстрим
   `cc022098f` запускает `updateNetworkPause` в горутине под `stateAccess` и
   применяет текущее состояние паузы, поэтому зависший `Down` больше не держит
   менеджер паузы, а устаревшее событие ничего не меняет. (`pauseOpAccess` из
   дампа выше — этот мьютекс.)

3. **Разрыв pipe при сбое подъёма** (`transport/v2rayxhttp/conn.go` —
   `// lx: SPEC 072`): каждый путь, проваливающий подъём, идёт через
   `fail(err)`, который привязывает ошибку читателя (как раньше) и рвёт
   upload-pipe со стороны читающей половины — заблокированный или будущий Write
   получает причину сбоя вместо зависания (правило «первая ошибка
   побеждает» у io.Pipe сохраняет первопричину видимой). `fail` ещё и отменяет контекст
   соединения и освобождает пулированное соединение: ранние дайлы sing-vmess возвращают соединение
   вместе с ошибкой записи, а вызывающие его выбрасывают, поэтому путь ошибки не может
   полагаться на последующий `Close`. `splitConn.uploadFailed` тоже рвёт со стороны читающей половины (`CloseWithError` пишущей половины отдаёт писателю `ErrClosedPipe`, теряя причину). Покрывает stream-one, stream-up
   (сторона download и upload), packet-up (сторона download; pipe нет — отмена
   контекста соединения проваливает POST мгновенно).

4. **Контексты запросов в границах соединения** (`transport/v2rayxhttp/conn.go` —
   `// lx: SPEC 072`): запросы идут на `WithCancel(transport ctx)`, отменяемом
   `Close`/`fail` — никогда не на dial-контексте. Dial-контекст ограничивает только
   подъём, потому что сам дайл его ждёт: начиная с [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) `DialContext`
   возвращает соединение stream-one/stream-up лишь после того, как HTTP-слой принял
   тело upload (вызвал Read на pipe); подъём, провалившийся до этого,
   проваливает дайл с его причиной, dial-контекст, закончившийся до этого, проваливает
   дайл ошибкой контекста — pipe разорван, контекст соединения отменён (ожидающий
   RoundTrip умирает, а не утекает), слот пула освобождён. После
   возврата dial-контекст на соединение не влияет (контракт `net.Dialer`;
   на нём держится пул DNS-транспорта — [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md)). Packet-up
   не ждёт — у него нет upload-pipe, а ответ download может
   законно прийти только после первого upload ([SPEC 061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.ru.md)/[002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md)), поэтому отменённый дайл закрывается через `Close`. POST packet-up получают
   собственное ограничение на обмен (`packetUpPostTimeout = C.TCPTimeout`) —
   POST не должны умирать вместе с dial-контекстом, но и не должны быть неограниченными,
   иначе зависшее пулированное соединение блокирует путь отправки WG; `packetConn.Close`
   отменяет контекст соединения, прерывая ожидающий RoundTrip download, который
   раньше утекал. (До [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) подъём ограничивался снаружи
   дайла стражем [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) `watchDialContext`, взводимым на dial-контексте
   до `created`; почему эту форму сняли, записано в HISTORY.md.)

Механизм 4 восстанавливает утверждение, на котором держится механизм 2, («при ограниченном
дайле любое ожидание в цепочке ограничено»), которое дыра (C) опровергла, и
убирает 15-секундный цикл, который её питал. Парный комментарий в `client_bind.go`
называет контракт со стороны WG.

## Что не сделано и почему

- **Никакой переделки блокировок в `adapter/endpoint.Manager.Close`** (держит мьютекс карты
  на всё время закрытия компонентов; 11 ожидающих `Manager.Get` из дампа встают в очередь за
  любым закрытием). С ограниченным корневым ожиданием очередь ограничена (≤ границы
  дайла); перестраивать
  upstream-менеджер ради временной задержки — лишний долг на мержах. По той же причине [SPEC 070](../070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md) не трогает
  `daemon/started_service.go`.
- **Никакого форка `sing`, никакой переделки блокировок wireguard-go, `connAccess` по-прежнему
  держится на всём ограниченном дайле** — обоснование [SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) остаётся в силе.
- **Никакого патча дайлов sing-vmess, бросающих соединение при ошибке** (внешний модуль,
  обычный require): нейтрализовано с нашей стороны — `fail()` убирает всё, чем
  владеет брошенное соединение (pipe, контекст, слот пула).
- **Upstream `transport/v2rayhttp` сохраняет свою форму request-ctx.** Его вызывающие
  никогда не передают ему ограниченный, но переживающий дайл контекст;
  наши передают ([SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md)). Расхождение целиком живёт в нашем нативном для форка пакете.

## Верификация

- **Юнит, red/green** (`transport/v2rayxhttp/raise_failure_test.go`; красный прогон
  записан на базе до фикса, каждый падает на своём классе):
  - `TestStreamOneDialFailsOnRoundTripError` / `...OnBadStatus` (записаны
    в форме до 077 `...WriteFreedOn...`) — красный: «Write still blocked
    after the raise failed — upload pipe was not broken» (38-минутный
    полевой механизм). С [SPEC 077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) тот же сбой подъёма завершает
    сам дайл с причиной; тесты проверяют эту форму.
  - `TestStreamUpDialFailsOnDownloadError` (до 077 `...WriteFreedOn...`) —
    красный: то же, режим split.
  - `TestStreamUpDialFailsOnUploadError` (до 077
    `TestStreamUpWriteCarriesUploadError`) — красный: «Write error "io:
    read/write on closed pipe" lost the upload failure».
  - `TestStreamOneConnSurvivesDialContextExpiry` — красный: «Read after dial
    deadline: context deadline exceeded — dial ctx still bounds the live
    stream» (15-секундный цикл; живой h2c echo-сервер).
  - `TestPacketUpPostsSurviveDialContextExpiry` — красный: «Write after dial
    deadline: context deadline exceeded — posts still ride the dial ctx».
  - `TestPacketUpPostBounded` — красный: «Write not bounded: post still blocked
    on a wedged pooled connection».
  - `TestPacketUpCloseAbortsPendingDownload` — красный: «pending download
    RoundTrip not aborted by Close — its context never died».
- **Тесты поглощённых задач остаются зелёными, нетронутыми:** гейт старта и закрытия
  (`endpoint_start_close_race_lx_test.go`, `lx-test/startclose/`), ограничение дайла
  (`client_bind_dial_timeout_lx_test.go` — включая
  `TestConnectDialContextReleasedOnConnClose`, на контракт которого опирается механизм 4),
  рассылка паузы (`endpoint_pause_dispatch_lx_test.go`).
- **Наборы:** `go test ./transport/v2rayxhttp/ -race`,
  `go test ./transport/wireguard/ -race -tags with_gvisor`,
  `go test ./protocol/wireguard/ -race` — зелёные; `gofmt` чист.
- **Не проверено (поле):** сборка на профиле сообщившего от 2026-08-17 — ожидается:
  нет 15-секундного цикла переподключения на здоровых detour-соединениях; мёртвое пулированное
  соединение стоит одного проваленного дайла (ограниченного, ошибка в логе) вместо
  заморозки процесса; остановка/перезагрузка во время сбоя остаётся живой.

## Условия снятия (HOTFIXES P1)

- **Механизм 1** снимается, когда никто не сможет вызвать `Box.Close` во время
  `Box.Start` (демон уже не может, апстрим `cfddedb3d`; встраивающая программа
  может), либо вместе с нашим обнулением tun-устройства в
  `transport/wireguard/endpoint_close_lx.go` ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md), уровень 3).
  Сам флаг `closing` остаётся: он нужен [SPEC 030](../030-FAST_BOX_SHUTDOWN/SPEC.ru.md) и
  [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md).
- **Механизм 2** снимается, когда upstream сам ограничит дайл `ClientBind`
  (следить за `connect()`).
- **Механизмы 3–4** нативны для форка (`transport/v2rayxhttp` существует только в
  этом форке) — снимать нечего; это постоянный контракт пакета.
  Любой рефакторинг пути дайла/подъёма обязан сохранить инварианты, покрытые
  `raise_failure_test.go`: проваленный подъём рвёт upload-pipe; время жизни
  потока никогда не привязывается к dial-контексту; каждый POST packet-up ограничен;
  `Close` прерывает ожидающие RoundTrip.
