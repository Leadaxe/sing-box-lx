# ALGORITHM: 186 — срок простоя полузакрытого TCP-соединения

> 🌐 English version: **[ALGORITHM.md](ALGORITHM.md)**.

Правила, по которым ядро закрывает TCP-соединение, когда одна сторона своё
направление закончила, а другая держит своё открытым и ничего не шлёт. Срок
назначил владелец 13.12.2026 (§3); алгоритм утвердил AI PM
13.12.2026. Контекст — [SPEC.ru.md](SPEC.ru.md).

## 1. Модель

`route.ConnectionManager.NewConnection` ведёт TCP-соединение двумя копировщиками:

- **upload**: `conn` (приложение, вход) → `remoteConn` (выход);
- **download**: `remoteConn` → `conn`.

Каждый копировщик — `bufio.CopyWithIncreateBuffer`, по окончании —
`finishConnectionCopy`. Чистое окончание (EOF источника, `err == nil`) делает
назначению `CloseWrite`, если оно умеет, иначе закрывает его. Ошибка закрывает
обе стороны. `onClose` вызывает тот, кто вторым прошёл `done.Swap(true)`.

Ядро видит:

- момент и исход окончания каждого направления (в `finishConnectionCopy`);
- каждый кусок данных, прошедший копировщиком, — через функции-счётчики
  (`N.CountFunc`), которые копировщик при старте собирает со всех обёрток
  `N.ReadCounter` / `N.WriteCounter` и вызывает на всех путях копирования (§7).

Ядро не видит:

- TCP keepalive и ACK, служебные кадры mux и туннелей (паддинг, keepalive
  WireGuard или QUIC) — это не байты соединения;
- что делает удалённое приложение.

## 2. Аксиомы

- A1. `Close()` соединения будит заблокированные на нём `Read`/`Write` с
  ошибкой. На этом же стоят `CloseAll`, прерывание selector'а и закрытие при ошибке.
- A2. Копировщик собирает счётчики один раз, при старте (и повторно из уже
  развёрнутого источника после `ErrHandshakeCompleted`, со списком). Подставить
  счётчик в момент полузакрытия нельзя: он должен стоять с начала.
- A3. Read-счётчик срабатывает после успешного чтения куска, write-счётчик —
  после успешной записи.
- A4. Обёртку-счётчик копировщик снимает первой, до проверок быстрых путей;
  дальше разворачивание идёт так, как будто обёртки нет.

## 3. Параметры

| Имя | Значение | Где |
|---|---|---|
| `lxHalfCloseIdleTimeout` | `2 * time.Minute` | переменная пакета в `route/conn_halfclose_idle_lx.go`; в конфиге нет; тесты подменяют изнутри пакета |

Срок читается один раз, при взводе, и запоминается в наблюдателе.

## 4. Правила

Состояние наблюдателя одного TCP-соединения: `idle` → `armed` → (`expired`) → `closed`.

- **R1. Наблюдатель на каждом TCP-соединении.** В `NewConnection`, после обоих
  `kickWriteHandshake` (на 1.15 — и после ветки `spliceConnection`), до запуска
  копировщиков `remoteConn` оборачивается в `lxHalfCloseConn`: `net.Conn` +
  `N.ReadCounter` + `N.WriteCounter` + `common.WithUpstream`. Одна функция
  `touch` служит и read-, и write-счётчиком. Состояние `idle`. UDP
  (`NewPacketConnection`) не трогается.
- **R2. Активность.** Активность — любой кусок, прочитанный из `remoteConn`
  (download) или записанный в `remoteConn` (upload); обёртка на `remoteConn`
  видит оба направления. `touch`: если взведено — записать время последней
  активности (`time.Since(armedAt)` в атомарный int64); если нет — одна атомарная
  загрузка и выход.
- **R3. Взвод.** В `finishConnectionCopy`, ветка чистого окончания, после
  `CloseWrite` / `Close` назначения и только если назначение умело half-close
  (`isDuplex`): под мьютексом наблюдателя (тем же, что в R4 и R5) найти
  наблюдателя — `source` или `destination` типа `*lxHalfCloseConn`, это всегда
  внешний слой. Если `idle` → `armed`: `armedAt = now`, `lastActive = 0`,
  `timer = time.AfterFunc(T, expire)`; запомнить `ctx`, вторую сторону (`peer`)
  и какое направление закончилось. В любом другом состоянии — ничего.
- **R4. Срок.** `expire()` под мьютексом: если состояние не `armed` — выход.
  `idle = time.Since(armedAt) − lastActive`. Если `idle < T` →
  `timer.Reset(T − idle)`, выход. Иначе → `expired`, отпустить мьютекс, одна
  строка уровня **debug** (§8), закрыть обе стороны: `common.Close(наблюдатель, peer)`.
- **R5. Закрытие снимает таймер.** `lxHalfCloseConn.Close()`: под мьютексом
  состояние → `closed`, взять таймер; вне мьютекса `timer.Stop()`, если был
  взведён; затем `Close()` нижнего соединения. Все выходы из
  `finishConnectionCopy` закрывают обе стороны (ошибка, второе окончание, сбой
  `CloseWrite`, назначение без half-close), как и `CloseAll`, поэтому отдельной
  вставки «снять таймер» не нужно.
- **R6. `onClose` ровно один раз** — по-прежнему за `done.Swap(true)` второго
  копировщика. R4 `onClose` не вызывает: закрытие будит оставшийся копировщик
  (A1), тот проходит `finishConnectionCopy` с ошибкой «closed» и вызывает `onClose`.
- **R7. Симметрия.** Неважно, какое направление закончилось первым: обёртка на
  `remoteConn` видит оба (R2), взвод — в общем `finishConnectionCopy` (R3).

## 5. Инварианты и пределы

- I1. Соединение с живыми обоими направлениями этим механизмом не закрывается
  никогда (взвод только по R3).
- I2. Полузакрытое соединение не закрывается раньше, чем через T без единого
  байта. Закрытие — в интервале [T, T + задержка таймера] после последнего байта:
  точный остаток, не «от T до 2T».
- I3. Пока данные идут, соединение живёт без ограничения по времени.
- I4. `onClose` — ровно один раз (R6); debug-строка — не больше одного раза и
  только если закрыл срок (после `closed` R4 выходит молча).
- I5. Наблюдатель горутин не держит: в покое — ноль; полузакрытое — runtime-таймер
  без горутины. `AfterFunc` запускает горутину только при срабатывании; она
  временная, но не обязательно короткая: `Close` протокольного слоя (TLS
  close_notify, mux) может занять секунды.
- I6. После закрытия таймер остановлен (R5); на соединения ссылается только
  наблюдатель, и он уходит в GC вместе с ними.

Цена, прямо:

- каждое TCP-соединение: +1 объект наблюдателя и +1 замыкание `touch`
  (2 аллокации); на каждый скопированный кусок — один косвенный вызов и одна
  атомарная загрузка. Где счётчиков не было вовсе (нет Clash или v2ray API),
  `newTransferHook` перестаёт быть `nil` — тот же вызов на кусок;
- каждое соединение, закончившееся с half-close: `AfterFunc` + `Stop`
  (одна аллокация таймера, вставка и удаление в куче таймеров P) — доли
  микросекунды против миллисекунд на dial;
- полузакрытое с данными: + `time.Now()` на кусок оставшегося направления;
- ни одна быстрая дорожка не отключается (§7).

## 6. Трассы

- T1 (дефект стенда, закончило приложение): upload EOF → `CloseWrite(remote)` →
  R3 взвод → удалённая молчит → через T `expire`: idle ≥ T → debug-строка,
  `Close(remote, conn)` → download-копировщик получает `net.ErrClosed` →
  `finishConnectionCopy(err)` → `done.Swap` = true → `onClose(err)` один раз,
  апстримная trace-строка «connection download closed».
- T2 (зеркально, закончила удалённая сторона): download EOF → `CloseWrite(conn)` →
  взвод → приложение молчит T → закрытие, как в T1.
- T3 (полузакрыто, данные с паузами < T): взвод; кусок каждые T/4 → `touch`
  обновляет `lastActive`; `expire` видит idle < T → `Reset(T − idle)`; соединение
  живёт, пока идут данные; закрытие через T после последнего куска.
- T4 (обычное закрытие): upload EOF → взвод; затем download EOF → второй
  `finishConnectionCopy` → `common.Close(source, destination)` → R5 `closed` +
  `Stop` → `onClose(nil)`. Строки о сроке нет.
- T5 (гонка: срок вышел, когда второе направление получило EOF): `expire` перешёл
  в `expired` и закрывает; одновременно второй копировщик получил EOF → его
  `finishConnectionCopy` → `done.Swap` → `onClose` один раз. Двойной `Close`
  безвреден (апстрим и так закрывает дважды при ошибке). Если первым был `Close`
  (R5), `expire` видит `closed` и выходит молча.
- T6 (ошибка первого направления): `err != nil` → `common.Close` обеих → R3 не
  выполняется; R5 переводит наблюдателя в `closed`.
- T7 (сбой `CloseWrite`): ветка `err == nil` → ошибка `CloseWrite` →
  `common.Close(source, destination)` → наблюдатель `closed` → R3 после этого
  блока видит `closed` и не взводит.
- T8 (назначение без half-close): `isDuplex == false` → полный `Close`
  назначения, R3 не взводит. Второй копировщик сразу получает ошибку на закрытом
  соединении → `Close` обеих → `onClose`. Поведение прежнее.
- T9 (ранний EOF при рукопожатии, `sourceEOF`): `kickWriteHandshake` прочитал
  EOF приложения → `go finishConnectionCopy(conn, remoteConn (обёрнут), nil, …)` →
  взвод, как в T1.
- T10 (`kickWriteHandshake` закрыл соединение): возврат до R1 — обёртки нет,
  R3 наблюдателя не находит.
- T11 (box останавливается): `CloseAll` закрывает соединения → копировщики
  кончаются ошибкой → `Close` обеих → `Stop`.
- T12 (полузакрыто, приложение не читает, удалённая шлёт): копировщик стоит в
  `Write` в `conn`, байты не продвигаются T → закрытие. Следует из решения
  о сроке.
- T12a (законное долгое молчание): клиент сделал `shutdown(WR)` и ждёт ответ
  дольше срока без единого байта (пакетный запрос через `nc`, старый
  HTTP/1.0-бэкенд, долгий расчёт на сервере) — раньше дожидался, теперь
  обрывается по истечении срока. Видно пользователю; следует из решения владельца.
- T13 (mux-поток / цепочка / MASQUE / WireGuard): `remoteConn` — верхний слой
  протокола. `CloseWrite` уходит вниз, если слой его умеет (иначе T8). Активность
  считается в байтах этого соединения; служебные кадры нижних слоёв срок не
  продлевают. Закрытие по сроку — закрытие потока (`Close` вниз по цепочке), как
  у `CloseAll`.
- T14 (round_robin, [SPEC 138](../019-URLTEST/HISTORY.md#task-138)): его наблюдатель лежит ниже нашей обёртки на
  пути записи; `lxClientFinished` проходит нашу обёртку как `N.WriteCounter`.
  Наше закрытие — `Close` сверху, для `rrFirstByteConn` это отмена, не отказ
  узла. Штраф `fastest` реагирует только на ошибки открытия соединения
  (`urltest_penalty_lx.go`), не на закрытие открытого.

## 7. Быстрые пути (проверено чтением кода)

Файлы `sing`; потоковое копирование на обеих линиях одинаково
(`…004712-46da6330808e` на `lx`, `…004715-de294b3b5cc2` на `lx-1.15`
различаются только пакетными путями):

- `common/bufio/copy.go`: `CopyWithIncreateBuffer` первым делом снимает
  `N.UnwrapCountReader/Writer` (наша обёртка уходит, её счётчик — в список), затем
  `CopyWithCounters` → `copyDirect` или `copyExtended` на развёрнутых
  соединениях. `refreshUnwrap` после `ErrHandshakeCompleted` список сохраняет.
- splice (`splice_linux.go`): read-счётчики после каждого splice-чтения,
  write-счётчики после записи — активность видна на `direct`.
- read-waiter (`copy_direct.go` `copyWaitWithPool`, vectorised-вариант) и
  `copyExtendedWithPool`: `session.Transfer(n)` → все счётчики
  (`copy_session.go` `newTransferHook`).
- Windows (`copy_direct_windows.go`, `splice_stub.go`): splice нет, read-waiter →
  `Transfer`.
- cached-чтение в начале `CopyWithIncreateBuffer` вызывает счётчики.
- `N.ReportHandshakeFailure(originSource)` ищет через `common.Cast` → обёртка
  отдаёт `Upstream()`.
- Тот же механизм: `common/trafficcontrol/tracker.go` (Clash API) оборачивает
  соединения `bufio.NewInt64CounterConn`.

Отвергнуто:

- таймер + `SetReadDeadline` на источнике: абсолютный срок не продлевается
  данными без того же счётчика; `SetReadDeadline` у протокольных, mux- и
  туннельных соединений поддержан неравномерно; таймаут всплывает ошибкой чтения
  уровня error. Простой `Close` (A1) проще.
- существующее: `canceler` — только пакетный, с горутиной на соединение и
  неразворачиваемой обёрткой; `trafficcontrol` есть не в каждой сборке (AAR без
  Clash API) и о half-close не знает; `lxtrace` — отладочный зонд под env.
- обёртка со своими `Read`/`Write` (без `N.ReadCounter`) отключила бы splice и
  read-waiter.
- общий обход раз в N секунд вместо `AfterFunc`: глобальный мьютекс на каждое
  закрытие при высоком темпе соединений и неточный срок; `AfterFunc`
  масштабируется по P.

## 8. Журнал

Одна строка уровня **debug**, когда соединение закрыл срок, с контекстом соединения:

- первым закончился upload: `connection upload finished, download idle for <срок>: closing`
- первым закончился download: `connection download finished, upload idle for <срок>: closing`

Следом апстримная trace-строка оставшегося копировщика («connection download
closed»): ошибка — `net.ErrClosed`, `io.ErrClosedPipe` или EOF, все в
`E.IsClosedOrCanceled`. Если протокол на собственном `Close` вернёт ошибку вне
этого списка, будет строка error — так же, как сегодня у `CloseAll` и прерывания
selector'а.

Что получит вход: `onClose` с ошибкой «closed» вместо `nil`. У основных TCP-входов
`onClose` и так `nil` (`common/listener/listener_tcp.go`, tun-стеки system и
gVisor на 1.14); mixed и http передают ошибку наверх, где `IsClosedOrCanceled`
пишется уровнем debug.

## 9. Тесты правил

`route/conn_halfclose_idle_lx_test.go`, на настоящих loopback-TCP парах (на Linux
CI — путь splice, на darwin — read-waiter), срок подменён на 50–300 мс,
`NewConnection` с тестовым dialer'ом:

| Тест | Что проверяет |
|---|---|
| `TestLxHalfCloseR4ClientFinishedSilentRemote` | приложение полузакрыло, сервер молчит → закрыто через T, не раньше; `onClose` один раз |
| `TestLxHalfCloseR7RemoteFinishedSilentClient` | зеркальный случай |
| `TestLxHalfCloseR2DataKeepsAlive` | байт каждые T/4 в течение 4T после полузакрытия → все байты дошли, закрыто через T после последнего |
| `TestLxHalfCloseR5NormalCloseUnchanged` | обе стороны закрываются сами → данные целы, `onClose` один раз, задолго до T |
| `TestLxHalfCloseR6OnCloseOnceRace` | 30 прогонов со вторым EOF около T → `onClose` ровно один раз в каждом |
| `TestLxHalfCloseI5NoLeak` | 20 соединений, половина закрыта сроком → число горутин вернулось к исходному |
| `TestLxHalfCloseR1Transparent` | разворачивание даёт нижнее соединение и один счётчик; наблюдатель [SPEC 138](../019-URLTEST/HISTORY.md#task-138) под обёрткой по-прежнему получает сигнал |
| `TestLxHalfCloseR3ArmAndClose` | без half-close не взводится; до взвода часов нет; `Close` → `closed`, таймер остановлен, повторно не взводится |
| `TestLxHalfCloseT9SourceEOFAtHandshake` | путь `sourceEOF` в `kickWriteHandshake` взводит и закрывает |
| `TestLxHalfCloseT8NoHalfClose` | назначение без `CloseWrite` закрывается сразу, как раньше |
| `BenchmarkLxHalfCloseCopy` | копирование loopback с обёрткой и без |

Без строки взвода R4, R7, R2 и T9 падают; если `touch` не записывает
активность, падает R2 (4 из 16 байт).

## 10. Что проверить в коде

- Обёртка ставится после обоих `kickWriteHandshake` и (1.15) после
  `spliceConnection`; между ней и копировщиками нет прямых приведений типа
  `remoteConn`.
- `UnwrapReader`/`UnwrapWriter` возвращают нижнее соединение и общий
  `[]N.CountFunc{touch}`; `Upstream()` есть; ни `Read`, ни `Write`, ни
  `CreateReadWaiter` обёртка не переопределяет.
- `touch` до взвода — одна атомарная загрузка; никакого `time.Now` до взвода.
- Взвод, срок и `Close` — под одним мьютексом; `timer.Stop` — вне его;
  `expire` после `closed` выходит без журнала.
- lx-код `onClose` не вызывает.
- Срок читается один раз, при взводе.
- Вставки в `conn.go` — по одной строке с `// lx: SPEC 186`, как соседняя строка
  [SPEC 138](../019-URLTEST/HISTORY.md#task-138).
