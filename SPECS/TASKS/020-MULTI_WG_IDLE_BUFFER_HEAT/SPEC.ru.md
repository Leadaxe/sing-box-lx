# SPEC 020 — Idle-suspend простаивающих WireGuard/AmneziaWG эндпоинтов

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | C (complete) — проверено вживую (desktop + Android device) и юнит-тестами |
| Тег сборки | `with_lx_idle_suspend` (mobile-only, в AAR; НЕ в desktop/CLI) |
| Фича-флаг | `lx.wg.idle.suspend: "<duration>"` (отсутствует/`0` = выключена); до SPEC 098 ключи жили в `route` как `lx_idle_*` (алиасы удалены 2026-11-02), затем плоскими в `lx.wg` (до 2026-11-23, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §2.1) — имена `lx_idle_*` ниже исторические: `lx_idle_suspend` = `lx.wg.idle.suspend`, `lx_idle_suspend_reachable` = `lx.wg.idle.suspend_reachable`, `lx_idle_teardown` = `lx.wg.idle.teardown` |

Фича `lx_idle_suspend` выборочно **гасит** (`device.Down()`) WG/AWG-эндпоинт, который одновременно **недостижим** из активного дерева маршрутизации и **простаивает** дольше порога. Пробуждение — лениво, на следующем дайле через эндпоинт (`device.Up()`). Опциональный второй порог `lx_idle_suspend_reachable` гасит и **достижимые** эндпоинты после более длинного окна простоя (см. «Конфигурация»).

Первопричина нагрева и heap A/B — в [RESEARCH.md](RESEARCH.ru.md). Хронология (найденный баг, отвергнутые альтернативы, эволюция путей) — в [HISTORY.md](HISTORY.md).

---

## Что это

На Android ядро греется и пинит CPU: **каждый** живой WG/AWG-эндпоинт работает 24/7 независимо от трафика. При N эндпоинтах все N держат:
- **recv-воркеры** со своими `bufsArrs` (`make([]*[65535]byte, BatchSize)`) — при `BatchSize=128` это ~8 МБ/воркер, 2 воркера/устройство. **Главный держатель GC-scan нагрева** (доказано heap A/B, [RESEARCH.md](RESEARCH.ru.md)).
- **per-peer таймеры** (keepalive, handshake-retransmit) + для AWG junk-machinery — будят радио, жгут CPU/батарею на простое.
- **сетевой стек** в userspace на каждый эндпоинт (`tun.Go` из sing-tun на линии 1.15, gVisor `stack.Stack` на 1.14; размеры ниже измерены на gVisor).

До фичи не было понятия «этот эндпоинт сейчас недостижим из активного маршрута» — только глобальная пауза (экран off, гасит ВСЕ), полный `Close()` и AWG-detour-guard. Выборочного засыпания простаивающих нод не было.

## Архитектура

Три части: (1) **модель достижимости** — кто сейчас достижим; (2) **кэш + инвалидация** — считаем редко; (3) **сторона эндпоинта** — учёт простоя, Down/Up.

### Слой 1 — модель достижимости (reachability)

Эндпоинт **достижим**, если трафик может прямо сейчас на него попасть. На линии 1.15 множество
достижимых считает **апстрим**: `ReferenceManager` (`route/reference.go`, коммит «Improve idle
connection management»). Своего обхода у нас больше нет.

**Сиды апстрима:**
- **final**: `outboundManager.Default()`, если его не перекрывает правило, срабатывающее всегда.
- **Правила**: цели `route`/`bypass`, с учётом clash-режима — правило неактивного режима сида не даёт.
- **DNS**: серверы, на которые ведут DNS-правила, дефолтный сервер, резолверы узлов; их `detour`.
- **Входящие, сервисы, HTTP-клиенты**: всё, что объявляет `References()`.
- **Endpoint без `on_demand`**: сам себе сид — он работает независимо от ссылок.

**Обход вниз:** у группы — `References()` (selector: текущий выбор; urltest: выбранные TCP/UDP и
весь пул `balancer`, SPEC 109), у остальных — `Dependencies()` (цепочка `detour`, позиции chain).

**Наш шов — три строки в `update()`:**

| Шов | Зачем |
|---|---|
| WG/AWG-endpoint под `lx.wg` не становится сидом сам себе (`selfSuspendingLx`) | Иначе каждый такой узел достижим всегда, и порог для недостижимых не срабатывал бы. Достижим он только через дерево. Действует при заданных `idle_suspend`, `lazy_build` или `build_max` |
| Снимок сидов со стороны маршрутизации (`manualSeedsLx`) | Классы рёбер SPEC 097 |
| `publishLx` в конце `update()` | Отдаёт множество и счётчики рёбер роутеру |

**Счётчики рёбер SPEC 097** (`countSelectionRefs` в `route/reference_lx.go`) выводятся из готового
множества одним проходом, без спуска: сид со стороны маршрутизации и выбор селектора — ручное ребро;
ссылки urltest, `detour`, позиция chain — авто. Вес не наследуется. Достижимый тег без единого ребра
(сид от DNS, входящего, сервиса) получает одно авто-ребро.

**Семантика urltest — «дайл будит, idle-тик усыпляет».** Health-check probe идёт через `DialContext`
узла, то есть обычным дайлом, и будит спящий узел под probe. Узел в пуле пробуется каждый `interval`
и не простаивает; выбывший перестаёт пробоваться и засыпает.

**Гейтинг проб по достижимости группы.** После ухода селектора с urltest-группы её тикер продолжал
бы пробы до `idle_timeout`, будя усыплённых членов впустую. `loopCheck` перед пробой спрашивает
`adapter.ReachabilityReporter` (Router) и пропускает цикл, пока группа недостижима.

**Отличия от обхода линии 1.14.** Сидов больше (clash-режим, входящие, сервисы, HTTP-клиенты);
DNS-сервер, на который не ведёт ни одно правило, сидом не считается (раньше считался любой).

### Слой 2 — публикация и события

Пересчёт запускает апстрим: `ReferenceManager` подписан на обновления `urltest.HistoryStorage`, смену
clash-режима, паузу и пробуждение устройства; расчёт идёт в его горутине, не на пути дайла.

| Событие | Кто уведомляет |
|---|---|
| `Selector.SelectOutbound` | апстрим: `history.NotifyUpdated` сразу после атомарного `Swap`, только при реальной смене выбора |
| выбор urltest, включая первый | апстрим |
| перестроение пула `balancer` | `balancer.onChange` → `history.NotifyUpdated` (наш код SPEC 019) |
| перенос выбора штрафом SPEC 054 | `history.NotifyUpdated` (наш код) |
| перезагрузка конфига | новый Box, новый менеджер |

Результат — `referenceSnapshotLx` в `Router.referenceLx` (`atomic.Pointer`). Тик читает его и делает
одно сравнение простоя на эндпоинт. До первой публикации (первый `update()` вынесен со старта,
SPEC 136) тик ничего не усыпляет, а `OutboundReachable` отвечает `true`.

**`on_demand` и наш слой — один владелец устройства.** Апстрим усыпляет `on_demand`-узел сразу,
как пропала ссылка или устройство ушло в паузу (`SetKeepIdleConnections`), и будит подвешенное
устройство из транспорта на путях dial, listen и пакетов. Раньше оба вызова действовали на
`device` мимо нашего учёта. Теперь (`protocol/wireguard/endpoint_ondemand_lx.go`):

| Вызов апстрима | Что происходит |
|---|---|
| `SetKeepIdleConnections(false)` | Узел засыпает сразу, без порога и без гейтов живого трафика (так задуман `on_demand`), но через наш учёт: `asleep`, часы освобождения, уведомление потолка. Слушающий, выключенный и собираемый узел не трогается |
| `SetKeepIdleConnections(true)` | Будится только то, что усыпил сам `on_demand`. Узел, уснувший по порогу или несобранный, ждёт трафика; выключенный — выключателя |
| Пробуждение из транспорта (`resume()`) | Идёт через хук `wakeByTrafficLx`: состояние снимается вместе с подъёмом устройства. Выключенный узел не будится, освобождённый собирается только dial'ом через потолок |

Последняя строка закрывает дыру линии 1.15: маршрутизируемый пакет поднимал усыплённое устройство
внутри транспорта, узел работал в состоянии `asleep`, и тик, усыпляющий только на переходе
«бодрствует → спит», больше его не усыплял; так же будился узел, выключенный вручную (SPEC 106).

`on_demand: true` и ключи `lx.wg` сочетаются: `on_demand`-узел засыпает сразу по пропаже ссылки,
остальные — по порогам; освобождение, ленивая сборка и потолок действуют на все.

### Слой 3 — сторона эндпоинта (учёт простоя, Down/Up)

Состояние в [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) (`lx:begin/lx:end idle-suspend`):
- `lastActivity atomic.Int64` (unix-nanos) — штампуется в PostStart (базовая отметка) и на каждом входе в дайл.
- `IdleSince() time.Duration`, `idleAsleep atomic.Bool` (true пока усыплён по простою — **отличается** от `started`: guard-suspend ставит `started=false` БЕЗ `idleAsleep`), `resumeMu sync.Mutex` (сериализует «усыпить» тика против «разбудить» дайла и против `Close`).
- `listenMode bool` — эндпоинт с `listen_port` (входящие пиры) **никогда не усыпляется**: у него нет дайл-пути, который бы его разбудил.
- `lastTransferSum uint64` — rx+tx устройства, увиденные предыдущим решением тика (только под `resumeMu`).

**`SuspendIfIdle(reachable, threshold, reachableThreshold)`** — решение тика (целиком под `resumeMu`):
```
если listenMode: выход                          // нет пути пробуждения
eff = threshold
если reachable:
    если reachableThreshold <= 0: выход         // достижимые по умолчанию не трогаем
    eff = reachableThreshold                    // opt-in длинное окно
если IdleSince() < eff: выход
если !started.Load(): выход                     // уже down (guard / awg-chain / закрыт)
если endpoint.ActiveTCPFlows() > 0: выход       // живые TCP-потоки в стеке (без stamp)
delta = endpoint.TransferTotals() - lastTransferSum   // rx+tx из IpcGet, только для кандидатов
lastTransferSum += delta
если delta >= 4096:                             // настоящий (не-TCP) трафик established-потоков
    stampActivity(); выход
если idleAsleep.CAS(false→true):
    started.Store(false)
    endpoint.Suspend()                          // device.Down()
    log INFO "lx idle: suspend <tag>"           // edge-triggered
```

**Live-traffic-гейты** закрывают blackhole: активность считалась только по дайлам, а данные established-соединения идут app→conn→netstack→device, не входя в протокольный Endpoint — эндпоинт с живой закачкой, выпавший из активного дерева (селектор ушёл, пул перестроился), гасился посреди передачи, ломая обещание `interrupt_exist_connections=false`. Два гейта, оба вне hot-path (только для кандидатов на suspend):
1. **`ActiveTCPFlows()`** — gauge `TCP.CurrentEstablished` gVisor-стека устройства: точный признак живых TCP-потоков (закачки, push-сокеты), **иммунный к WG keepalive/rekey**. Без stamp'а — как только последний поток закрылся, эндпоинт снова idle. Для system-interface устройства (нет стека) gauge = 0. Это линия 1.14. На 1.15 у стека `tun.Go` такого gauge нет, и устройство само считает TCP-соединения, которые кончаются в его стеке (`device_stack_flows_lx.go`): дозвон через него (+1 при успехе, −1 на первый `Close`) и соединение, которое открывает в стек пир (+1, когда стек отдаёт его обработчику, −1, когда обработчик сообщает о закрытии). Соединение, которое дальняя сторона закончила, а владелец ещё не закрыл, продолжает считаться (ошибка в сторону «не усыплять»). Поток TUN, который роутер пересылает в эндпоинт пакетами (pre-match `PreMatchFlow`: до маршрута нет `sniff` или другого правила, которому нужен поток), в стеке не кончается и не считается — на 1.14 тоже; для него работает только гейт 2. Тот же гейт охраняет вытеснение в бюджете сборки ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)).
2. **Порог по дельте счётчиков** (`delta >= 4096` байт между решениями) — для не-TCP-трафика (QUIC/UDP-потоки). Именно **порог**, не «счётчики сдвинулись»: keepalive (32 Б/интервал) и периодический rekey (~240 Б/~2 мин) двигают rx/tx постоянно — голая проверка «изменилось» никогда бы не усыпила пир с `persistent_keepalive`, похоронив главную экономию (глушение keepalive-таймеров). Шум остаётся сильно ниже порога; живой поток пробивает его мгновенно. Согласованная цена: **молчащий** QUIC-поток (редкие ping'и) порога не наберёт и будет усыплён — QUIC переустанавливается/мигрирует, кейс принят.

**`resumeOnDial()`** — в начале каждого дайла:
```
stampActivity()                          // всегда, закрывает гонку с тиком
если !idleAsleep: вернуть started        // быстрый путь
под resumeMu:
    если endpoint.Resume() вернул ошибку: // device.Up() не поднял bind
        log ERROR "lx idle: wake <tag> failed"
        вернуть false                     // флаги НЕ трогаем → следующий дайл повторит
    started.Store(true); idleAsleep.Store(false)
    log INFO "lx idle: wake <tag> by=dial"; вернуть true
```

**Ошибка `Resume()` обязана оставлять флаги сна нетронутыми.** `device.Up()` первым шагом делает `BindUpdate`, поэтому падает всегда, когда UDP-сокет не открывается (смена сети в момент пробуждения, protect-колбэк отказал в fd). wireguard-go при этом откатывается в `deviceStateDown` — устройство лежит, bind закрыт, пиры остановлены. Если бы слой выше выставил `started=true`, эндпоинт остался бы помечен живым над мёртвым устройством **навсегда**: быстрый путь возвращает `started` и `Up()` больше не зовётся, `BindUpdate` из `InterfaceUpdated` на down-устройстве только закрывает сокет, а хендшейк-таймеры, на которых держится самолечение SPEC 041, остановлены вместе с пирами. Весь трафик через такой эндпоинт молча уходит в никуда, дайлы висят до таймаута gVisor (~127 с), лечится только рестартом. Сохранение `idleAsleep=true` превращает это в обычный retry: следующий дайл снова пробует `Up()`, и как только bind поднимется — эндпоинт оживает сам. Ветка `torndown` рядом устроена так же (см. §13.4).

Для domain-назначений `DialContext`/`ListenPacket` сначала резолвят через `dnsRouter` и только потом зовут `resumeOnDial` — неудачный DNS-lookup не платит Up+handshake зря (DNS-detour через сам эндпоинт безопасен: он re-enter'ит `DialContext` уже с IP и будит его сам).

`Close()` эндпоинта берёт `resumeMu` и гасит оба флага до `endpoint.Close()`: box закрывает endpoints **раньше**, чем Router останавливает тик, — без мьютекса решение тика гонялось бы с teardown'ом (`Suspend` по закрытому device).

Логирование **edge-triggered** — строка только внутри успешного CAS. Пара suspend↔wake в логе = сигнал флапа.

## Полная модель работы — состояния, гейты, таймлайны

> Развёрнутый гайд с рецептами конфигурации (RU/EN) — [docs-lx/lx-energy.ru.md](../../../docs-lx/lx-energy.ru.md) / [lx-energy.md](../../../docs-lx/lx-energy.ru.md). Здесь — каноническая модель для разработчика ядра.

### Состояния эндпоинта

У WG/AWG-эндпоинта два флага (`started`, `idleAsleep`) и четыре достижимых состояния:

```mermaid
stateDiagram-v2
    direction LR
    AWAKE: AWAKE (started=true, idleAsleep=false) — device Up, воркеры живы
    IDLE_ASLEEP: IDLE-ASLEEP (started=false, idleAsleep=true) — device Down по простою
    IDLE_TORNDOWN: IDLE-TORNDOWN (idleAsleep=true, torndown=true) — device Closed, netstack освобождён
    GUARD_DOWN: GUARD-DOWN (started=false, idleAsleep=false) — AWG-guard / awg-chain-blocked
    CLOSED: CLOSED (started=false, idleAsleep=false)

    [*] --> AWAKE: PostStart (stampActivity)
    AWAKE --> IDLE_ASLEEP: тик - SuspendIfIdle (все гейты пройдены)
    IDLE_ASLEEP --> IDLE_TORNDOWN: тик - спит дольше lx_idle_teardown (Close)
    IDLE_ASLEEP --> AWAKE: дайл - resumeOnDial (device.Up, +1 RTT handshake)
    IDLE_ASLEEP --> IDLE_ASLEEP: дайл - device.Up упал (bind) - флаги held, дайл не проходит
    IDLE_TORNDOWN --> AWAKE: дайл - rebuild (новый Endpoint + Start, ~0.5-1 с)
    AWAKE --> GUARD_DOWN: SuspendAmneziaWG (guard, чистит idleAsleep)
    IDLE_ASLEEP --> GUARD_DOWN: SuspendAmneziaWG
    GUARD_DOWN --> [*]: только Close (guard one-way, by design)
    AWAKE --> CLOSED: Close (под resumeMu)
    IDLE_ASLEEP --> CLOSED: Close
    IDLE_TORNDOWN --> CLOSED: Close (идемпотентен, device уже nil)
```

Инварианты переходов:
- **IDLE-ASLEEP → AWAKE** делает ТОЛЬКО настоящий дайл. Pause/wake экрана и смена сети видят транспортный флаг `suspended` и эндпоинт не поднимают; guard-состояние не воскрешается ничем.
- **Переход в AWAKE совершается только при УСПЕШНОМ `device.Up()`.** Упавший `Up()` (bind не открылся) оставляет эндпоинт в IDLE-ASLEEP, а дайл получает «недоступен»; повторяет следующий дайл. Пометить эндпоинт живым над устройством в `deviceStateDown` — необратимо: назад его не вернёт ни один механизм (ни `InterfaceUpdated`, ни самолечение SPEC 041), только рестарт.
- **GUARD-DOWN терминально** до Close — `resumeOnDial` возвращает `started` (false) на быстрый путь, тик выходит на `!started`.
- Все переходы, трогающие device (`Suspend`/`Resume`/`Close`), сериализованы `resumeMu`.

### Решение тика — цепочка гейтов `SuspendIfIdle`

```mermaid
flowchart TD
    T[тик: каждые max её порога/2, 5s\npause-aware] --> R{"reachable[tag]?\n(кэш достижимости)"}
    R -- нет --> W1[окно = lx_idle_suspend]
    R -- да --> RT{lx_idle_suspend_reachable > 0?}
    RT -- нет --> OUT1([выход: достижимый не гасится])
    RT -- да --> W2[окно = lx_idle_suspend_reachable]
    W1 --> LM{listen_port-эндпоинт?}
    W2 --> LM
    LM -- да --> OUT2([выход: некому будить])
    LM -- нет --> IDLE{"IdleSince() >= окна?\n(часы = последний дайл)"}
    IDLE -- нет --> OUT3([выход: рано])
    IDLE -- да --> ST{started?}
    ST -- нет --> OUT4([выход: уже down - guard/closed])
    ST -- да --> TCP{"ActiveTCPFlows() > 0?\n(CurrentEstablished)"}
    TCP -- да --> OUT5([выход: живые TCP-потоки])
    TCP -- нет --> DELTA{"delta rx+tx >= 4096 Б\nс прошлого решения?"}
    DELTA -- да --> STAMP[stampActivity - сброс часов] --> OUT6([выход: живой UDP/QUIC-трафик])
    DELTA -- нет --> CAS["idleAsleep.CAS(false→true)\nstarted=false\ndevice.Down()"]
    CAS --> LOG[лог: lx idle suspend]
```

Пояснения к гейтам:
- Порядок дёшево→дорого: map-lookup и атомики до `IpcGet`/stats. Гейты 5–6 (TCP/delta) выполняются только для реальных кандидатов на suspend — вне hot-path.
- **TCP-гейт без stamp'а**: закрылся последний поток — эндпоинт снова кандидат уже на следующем тике.
- **Порог 4096 Б** отделяет живой поток от keepalive/rekey-шума (32 Б/интервал + ~240 Б/~2 мин): пир с `persistent_keepalive` ЗАСЫПАЕТ (глушение его таймеров — цель фичи), молчащий QUIC-поток — согласованная жертва.

### Ночной таймлайн (канонический сценарий)

Конфиг: balancer pool=3, `interval=15m`, `idle_timeout=30m`, `lx_idle_suspend=30s`, `lx_idle_suspend_reachable=30m`.

```
T=0        последний пользовательский дайл (Touch обновил lastActive группы)
T=0..30m   ХВОСТ ПРОБ: тикер группы жив (Since(lastActive) <= idle_timeout),
           пробы в T=15m, T=30m дайлят членов пула -> их IdleSince сбрасывается
T~45m      тик loopCheck: Since(lastActive)=45m > 30m -> ТИКЕР ГАСНЕТ (проб больше нет)
T~60m      IdleSince членов пула (от последней пробы T=30m) > reachable(30m)
           -> тик гасит все 3 узла: воркеры выходят, таймеры молчат, радио спит
...ночь... полная тишина: ни проб, ни keepalive, ни recv-воркеров
УТРО       первый дайл: pick -> слот -> resumeOnDial будит ОДИН узел (+1 RTT);
           Touch заводит тикер; loopCheck делает НЕМЕДЛЕННЫЙ дотест (lastActive стар)
           -> пул/выбор обновлены свежими замерами за секунды
```

Гарантия отсутствия гонки «проба будит засыпающего»: пробы молкнут в `T = idle_timeout`, сон достижимых наступает не раньше `T = последняя проба + reachable`; при `reachable >= idle_timeout` будильника к моменту сна физически не существует. Жёсткая валидация — только `reachable >= lx_idle_suspend`; `>= idle_timeout` — рекомендация конфигу (нарушение = 1–2 цикла флапа в хвосте, не поломка).

### Кто кого будит и глушит — сводная матрица

| Событие | Спящий (idle) эндпоинт | Guard-down AWG | Тикер проб группы |
|---|---|---|---|
| Дайл трафика через эндпоинт | **будит** (`resumeOnDial`) | не будит («not ready») | `Touch` заводит/держит |
| Проба urltest (это дайл) | **будит** — потому пробы гейтятся | не будит | — |
| Screen on / смена сети (pause-wake) | не будит (флаг `suspended`) | не будит | pause-registered: возобновляется |
| `idle_timeout` группы | — | — | **гасит насовсем** (до Touch) |
| Группа недостижима (гейт SPEC 020) | — | — | циклы **пропускаются** (тикер жив) |
| `passive_check`: выбранный жив | — | — | циклы **пропускаются** |
| Ручной тест (force) | будит всех, кого пробует | не будит | — |

## Механизм Down/Up

`device.Down()→Up()` — **полный реконнект**, не переключение таймера (source-verified против сабмодуля).

`Down()` (`downLocked`): зануляет крипто-ключи + handshake (`peer.Stop()`→`ZeroAndFlushAll()`), закрывает UDP-сокет (`BindClose`+барьер `stopping.Wait()` до выхода recv-воркеров), сносит `2·N+1` горутин. recv-воркер выходит только по `net.ErrClosed` → «recv-воркеры → 0» = **детерминированное доказательство**, что сокет закрыт и `bufsArrs` освобождены.

`Up()` синхронный, не-сетевой (поднимает bind + *инициирует* handshake). Цену платит **первый пакет** — ждёт ~1 RTT, пока WG доделает handshake (плюс на AWG вся I1-обфускация + junk). Идентично холодному дайлу.

**Что переживает цикл** (это `changeState`, не `Close`): объекты Device/Peer, ClientBind, буферные пулы, очереди шифрования + воркеры, порт. **`Down()` НЕ освобождает сетевой стек** (~5.9 МБ/устройство) — Tier B, не реализовано (см. § «Отложено»).

Компромисс: спящая нода держит **ноль** recv-памяти ценой одного handshake на пробуждении. На близком сервере это +14–21 мс (≈ 1 handshake, ≈ 3 RTT); на межконтинентальном (RTT ~150 мс) — разовый ~+450 мс на первый пакет (только латентность, throughput не страдает). Keys-safe путь без handshake (`BindUpdate`) отложен.

## Совместимость с wireguard-go v0.0.5

Idle-suspend опирается на стабильный device-API вендоренной базы (см. [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)). На текущей базе v0.0.5:
- **`Down()`/`Up()`/`BindUpdate()` присутствуют** ([device.go:237/241/507](../../../submodules/wireguard-go/device/device.go)) — механизм работает без изменений.
- **`bufsArrs`** по-прежнему recv-worker аллокация из фиксированного `messageBuffers`-пула ([receive.go:89](../../../submodules/wireguard-go/device/receive.go)); `Down()` освобождает её выходом воркеров. Held-держатель, ради которого фича сделана, не сдвинулся.
- **`SetSinglePeerMode`** (Darwin-only оптимизация из v0.0.5, ломает роуминг пира) sing-box **не вызывает** — не пересекается с Suspend/Resume.

## Конфигурация

```jsonc
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",                 // порог простоя НЕдостижимых; "0"/отсутствует = фича выключена
      "suspend_reachable": "5m",        // опционально: порог простоя ДОСТИЖИМЫХ; "0"/отсутствует = достижимые не усыпляются
      "teardown": "5m"                  // опционально: сколько СПАТЬ до полного сноса (Close);
                                        //   дефолт = suspend_reachable; "0" = сноса нет
    }
  }
}
```

- Поля `option.LXWGIdleOptions.Suspend` / `SuspendReachable badoption.Duration` / `Teardown *badoption.Duration` в [`option/lx.go`](../../../option/lx.go) (SPEC 098).
- **`lx_idle_teardown`** — третий уровень (снос netstack), см. §«Третий уровень». Отсчёт от засыпания; дефолт = `lx_idle_suspend_reachable`; требует включённого `lx_idle_suspend`. Поле — указатель (`*badoption.Duration`), потому что явный `"0"` (сноса нет) обязан отличаться от отсутствия (наследовать окно достижимых): у значимого типа оба схлопываются в один ноль, и kill-switch перестаёт существовать. Предусловия (`требует lx_idle_suspend`, отказ в сборке без тега) проверяются по факту присутствия поля, а не по величине окна, — иначе явный `"0"` проскакивал бы мимо них.
- **`lx_idle_suspend_reachable`** — ответ на «пул balancer жив 24/7 при нулевом трафике»: достижимый эндпоинт (член пула, выбранный узел, final), простоявший дольше этого окна, тоже гасится и лениво будится следующим дайлом (~1 handshake RTT на первый пакет — потому окно ДОЛЖНО быть заметно больше основного порога: цена wake платится на каждом «холодном» заходе). Валидация: требует `lx_idle_suspend`; должен быть `>= lx_idle_suspend`; **рекомендация** — `>= idle_timeout` всех urltest-групп над эндпоинтами (пробы уже заглохли к моменту сна, иначе probe-флап; с `passive_check` у группы, SPEC 019, требование мягче — пробы при живом трафике и так не ходят). Live-traffic-гейты защищают живые соединения через достижимый эндпоинт от гашения.
- **Build-тег `with_lx_idle_suspend` (mobile-only).** Тик компилируется только с тегом; добавлен в mobile AAR (`LX_FFI_TAGS_ADD` в [`Makefile.lx`](../../../Makefile.lx)), НЕ в desktop `LX_TAGS` (фича рассчитана на телефон с десятком простаивающих узлов; буферами работающего туннеля занимается `lx.wg.buffers`, [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) §9–10). Бинарь без тега, получивший конфиг с действующим ключом `lx.wg.idle`, **стартует и один раз пишет предупреждение**, что блок пропущен ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §3) — никакого молчаливого no-op. Гейт — `startIdleSuspend` ([`route/reachability_lx.go`](../../../route/reachability_lx.go) / stub [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go)). Hot-path дайла (`resumeOnDial`) НЕ расщепляется (без тега `idleAsleep` никогда не true).
- **По умолчанию (отсутствует/`0`) — выключено** (kill-switch): тик не запускается, нулевой оверхед. Ортогонально build-тегу.
- Период тика: `max(порог / idleTickDivisor, idleTickFloor)` = `max(XX/2, 5s)` (константы в [`route/reachability_lx.go`](../../../route/reachability_lx.go)). Период считается от **основного** порога; reachable-порог ловится с тем же шагом (опоздание пол-тика на многоминутном окне несущественно).
- **Тик pause-aware**: тикер регистрируется в `pause.Manager` (`pause.RegisterTicker`, как тикер urltest) — при паузе устройства (screen off / нет сети) тик молчит; pause-callbacks и так гасят все WG-устройства, тикать сквозь паузу нечего. Стоп-канал передаётся в горутину тика **параметром** (Close закрывает и nil-ит поле; перечитывание поля из лупа было гонкой: nil-канал блокирует навсегда — утечка горутины и тикера).

| `lx_idle_suspend` | период тика |
|---|---|
| `30s` | 15s |
| `60s` | 30s |
| `8s` | 5s (floor) |
| `0` | тик не запущен |

## Инвариант: взаимодействие с pause.Manager (screen off / смена сети)

Апстримный `onPauseUpdated` транспортного эндпоинта делает `device.Down()` на паузе и `device.Up()` на wake. Безусловный `Up()` **воскрешал** suspended-устройства за спиной state-machine: протокольные флаги оставались `started=false` (+`idleAsleep=true` для idle-кейса), `SuspendIfIdle` навсегда выходил на `!started`, а недостижимый эндпоинт не получает дайлов — один цикл screen-off/on или wifi↔cellular **необратимо** (до рестарта) отменял всю экономию по всем спящим эндпоинтам. Для guard-suspended AWG это ещё и re-handshake в WG-цепь мимо guard'а (SPEC 007 §3.3(d)).

Фикс: транспортный `Endpoint` держит `suspended atomic.Bool` (ставится `Suspend()`, снимается `Resume()`); `onPauseUpdated` на `DeviceWake`/`NetworkWake` **пропускает** suspended-устройство. Кто усыпил — тот и будит: idle-suspend через `resumeOnDial`, guard — никогда.

## Инвариант: взаимодействие с AWG-detour-guard

AWG-detour-guard ([awg-detour-guard-must-be-at-start]) гасит `device.Down()` AWG-эндпоинт, чья detour-цепочка достигает WG-узла (AWG-over-WG вешает ядро Android). Он ставит `started=false` БЕЗ `idleAsleep`. idle-suspend это уважает **без отдельного флага**:
- `SuspendIfIdle` рано выходит на `!started` → guard-усыплённый эндпоинт тик не трогает.
- `resumeOnDial` идёт ПОСЛЕ существующего `!started`-гейта дайла (который уже обрывает дайл) → guard-усыплённый эндпоинт idle-логикой не воскрешается. AWG-over-WG hang остаётся предотвращённым.

Проверено юнит-тестами `TestSuspendIfIdle_guardSuspendedNotTouched`, `TestResumeOnDial_guardSuspendedNotWoken` и вживую.

## Файлы

Новые (lx-owned):
- [`route/reference_lx.go`](../../../route/reference_lx.go) — без тега: снимок множества апстрима, счётчики рёбер, условие «не сид сам себе».
- [`route/reachability_lx.go`](../../../route/reachability_lx.go) — `//go:build with_lx_idle_suspend` — idle-тик (pause-registered), `suspendIdleEndpoints`, `startIdleSuspend`/`stopIdleSuspend`, `OutboundReachable`, `SelectionRefs`.
- [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go) — `//go:build !with_lx_idle_suspend` — заглушки (предупреждение и без усыпления, если опция задана, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §3; `OutboundReachable`→true).
- [`route/reachability_common_lx.go`](../../../route/reachability_common_lx.go) — без тега: `lxWG`, `QuiesceForShutdown`.
- [`protocol/wireguard/endpoint_ondemand_lx.go`](../../../protocol/wireguard/endpoint_ondemand_lx.go) — апстримные `on_demand` и пробуждение из транспорта через наш учёт.
- [`transport/wireguard/endpoint_suspended_lx.go`](../../../transport/wireguard/endpoint_suspended_lx.go) — хук пробуждения; шов в `resume()` — три строки.

Изменённые:
- [`route/reference.go`](../../../route/reference.go) — три строки шва в `update()`.
- [`option/lx.go`](../../../option/lx.go) — `LXWGIdleOptions` (`Suspend`, `SuspendReachable`, `Teardown`; перенесены из `option/route.go` задачей [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md)).
- [`route/router.go`](../../../route/router.go) — состояние тика (+pause-callback), `endpoint adapter.EndpointManager` (из ctx), PostStart→`startIdleSuspend()`, стоп в Close.
- [`box.go`](../../../box.go) — регистрация Router как `ReachabilityReporter`.
- [`Makefile.lx`](../../../Makefile.lx) — тег в `LX_FFI_TAGS_ADD` (mobile).
- [`adapter/outbound.go`](../../../adapter/outbound.go) — интерфейсы `IdleSuspendable` (3-арг `SuspendIfIdle`), `ReachabilityReporter` (сейчас в `adapter/idle_suspend_lx.go`).
- [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) — состояние (+`listenMode`, `lastTransferSum`) + `SuspendIfIdle`/`resumeOnDial`, DNS-lookup до wake, `Close` под `resumeMu`, вставка `resumeOnDial` в гейты дайла (без тега — дёшево).
- [`transport/wireguard/endpoint.go`](../../../transport/wireguard/endpoint.go) — `suspended`-флаг (pause-wake гейт), `TransferTotals()`, `ActiveTCPFlows()`.
- [`transport/wireguard/device_stack.go`](../../../transport/wireguard/device_stack.go) — поле `flows` устройства со стеком; [`device_stack_flows_lx.go`](../../../transport/wireguard/device_stack_flows_lx.go) — `CurrentEstablished()` (на 1.14 gauge gVisor, на 1.15 счёт TCP-соединений, которые кончаются в стеке).
- `protocol/group/urltest.go` — probe-гейт по `ReachabilityReporter`, `balancer.onChange` → `history.NotifyUpdated`. В `selector.go` шва SPEC 020 больше нет.

## Проверено

- **Юнит-тесты**: обход (final/detour/selector-Now/urltest-пул/циклы/дедуп/вложенные/DNS-detour-сиды), кэш (recompute-only-when-dirty, lock-free invalidate), интеграционный шов тика (перебор обоих менеджеров), сторона эндпоинта (idle/threshold/CAS-идемпотентность/guard-инвариант/дайл-против-тика гонка/reachable-порог/listenMode/transfer-гейт), pause-wake гейт транспорта, `OutboundReachable` (feature-off→true, чтение кэша), первый-выбор-инвалидация, живой health-check пула (`balancePoolFirstLive`: replace-in-slot, dead-keeps-slot, полный пул не пробует вне пула). Adversarially: слом walk (`Now()`→`All()`) роняет дедуп/dormant; слом тика (только `Outbounds()`) роняет both-managers.
- **Live desktop** (реальные ноды): suspend недостижимых, wake by dial/probe, switch селектора (старый уснул, новый проснулся), матрица достижимости на production-конфиге, guard-инвариант, no-flap, kill-switch. Ресурсы A/B (8 нод усыплены): recv-воркеры 16→0, RSS −31%.
- **Android device** (CPH2411, Android 15): heap A/B на целевой платформе — `bufsArrs` (`PopulatePools.func3`) **223.93→89.89 МБ (−60%, −134 МБ)**, recv-воркеры 18→2. ~8.4 МБ/воркер, совпадает с оценкой `BatchSize=128` из RESEARCH.md. Артефакты — [ANDROID_RESEARCH](ANDROID_RESEARCH/README.ru.md).
- **Device-verified (2026-07-15, CPH2411, LxBox v2.15.4 + ядро rc.2)**: владелец подтвердил вживую работу прежнего поведения и ревизии (suspend/wake/probe-семантика, `lx_idle_suspend_reachable` на дефолте клиента 5m, passive_check). Промоут rc.2 → стабильный v1.14.0-lx.5.
- **Уровень 3 (`lx_idle_teardown`, v1.14.0-lx.7)** — юнит-тесты: окно от засыпания (не от дайла), 0=выкл, awake/guard не сносятся, guard чистит teardown-состояние, шов тика (оба решения + порог), дефолт-резолвер порога; transport: РЕАЛЬНЫЙ цикл teardown→rebuild на живом gVisor-стеке (+ повторный цикл), PortAddresses на снесённом (кэш, без nil-паники), перенос L3 return-path через rebuild, откат частичного rebuild, идемпотентный Close, ошибка дайла вместо паники.
- **Device-verified уровня 3 (2026-07-15, CPH2411, rc.2)**: цикл suspend(43s)→teardown(slept=5m19s)→rebuild(by=dial) на 3 эндпоинтах, включая AWG с junk; горутины Device 0 после сноса и все вернулись (+2 recv-воркера) после пересборки; нода жива сквозь новый netstack (161–252 мс). Тайминги совпали с моделью. Промоут rc.2 → стабильный v1.14.0-lx.7. Детали и **поправка по RAM** (глобальный пул `buf` держит 63% кучи и переживает Close by design — выигрыш teardown = netstack, заметен при многих нодах) — [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.ru.md).

Детали прогонов — [TEST_PLAN](TEST_PLAN_idle_suspend.ru.md).

## Третий уровень — `lx_idle_teardown` (снос netstack, Tier B)

`Down()` — заморозка: recv-воркеры и их буферы освобождены, таймеры молчат, но **сетевой стек (~5.9 МБ/устройство, измерено на gVisor) остаётся жить** вместе с объектами Device/Peer. Третий порог добивает и его.

### Отсчёт и дефолт

`lx_idle_teardown` отсчитывается **от момента засыпания** (перехода в IDLE-ASLEEP), а НЕ от последнего дайла — так порог не зависит от того, каким из двух окон нода уснула, и означает ровно «сколько она уже спит».

Три различимых состояния:

| Значение | Смысл |
|----------|-------|
| отсутствует | наследует `lx_idle_suspend_reachable` (а если и тот не задан — сноса нет) |
| `"0"` | **снос выключен**: ноды остаются просто усыплёнными, пробуждение стоит ~1 RTT вместо пересборки |
| `"5m"` | снос после 5 минут сна |

Пример на клиентских дефолтах (`30s` / `5m` / teardown по умолчанию `5m`): недостижимая нода засыпает через 30 с простоя, ещё через 5 мин сна — сносится. Достижимая: 5 мин простоя → сон → +5 мин → снос.

### Что происходит при сносе

`Teardown` = `device.Down()` (если ещё не) + `device.Close()` + освобождение объекта: `stack.Close()` + `Abort()` cleanup-эндпоинтов + `stack.Wait()`. Уходит netstack, Device, Peer'ы, bind, очереди шифрования — на спящую-снесённую ноду не остаётся **ничего**, кроме конфига в памяти.

**Объект одноразовый.** `stackDevice.Close` использует `closeOnce` и закрывает каналы `done`/`events` ([device_stack.go](../../../transport/wireguard/device_stack.go)) — повторный `Start` на нём невозможен. Поэтому пробуждение = **rebuild**: создать новый `wireguard.Endpoint` из сохранённых `EndpointOptions` и пройти обе стадии `Start` (включая резолв peer-домена). Отсюда требование: `protocol/wireguard.Endpoint` **хранит свои `wireguard.EndpointOptions`** (сегодня они живут только внутри `NewEndpoint`).

### Цена и почему она принята

| | Down (уровни 1–2) | Teardown (уровень 3) |
|---|---|---|
| Освобождается | recv-воркеры + буферы, таймеры | **всё**, включая netstack (~5.9 МБ/нода) |
| Пробуждение | `Up()` + handshake ≈ **+1 RTT** | rebuild device+netstack + резолв + handshake ≈ **0.5–1 с** |
| In-flight соединения | приостановлены (гейты не дают уснуть при живом трафике) | **рвутся** (но гейты те же — при живом трафике сноса не будет) |

Решение владельца (2026-07-15): 0.5–1 с на первый запрос после ≥5 мин сна пользователь не замечает; порванное соединение приложение поднимет заново; фича mobile-only, десктопа/роутера не касается. Выигрыш — не только RAM, но и **отдаление от потолка `SetMemoryLimit`** (§271): чем меньше живой кучи держат неиспользуемые ноды, тем реже GC-циклы у активных.

**Масштаб выигрыша (замерено на устройстве, [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.ru.md)).** Уровень 3 освобождает ровно своё: netstack + объекты Device + горутины (проверено — все Device-горутины уходят в 0). Но **глобальный пул `sing/common/buf`** (`GetOutboundBuffer → buf.Get`, [pools.go:113](../../../submodules/wireguard-go/device/pools.go); на линии 1.15 апстрим перестроил буферы в слэбы `packetBuf`, `device/pools.go`, `GetOutboundBuffer` нет) общий на процесс и переживает `Close` by design — на тестовом конфиге он держал 63% кучи (23.4 МБ), поэтому heap до/после сноса 3 нод почти не двинулся (36.7→36.3 МБ). Вывод: **основную RAM даёт уровень 1** (recv-буферы, −134 МБ при 8 нодах), уровень 3 добирает netstack (~5.9 МБ/нода) и заметен при МНОГИХ нодах. Не ждать от него чуда на конфиге из трёх эндпоинтов.

### Гейты и инварианты (те же, что у suspend, плюс два)

Решение о сносе принимается в том же тике и под тем же `resumeMu`, после всех гейтов suspend'а:

```
если lx_idle_teardown <= 0: выход
если !idleAsleep || torndown: выход        // сносим только УЖЕ спящих, один раз
если SleepSince() < lx_idle_teardown: выход
если torndown.CAS(false→true):
    endpoint.Teardown()                    // Close: netstack освобождён
    log INFO "lx idle: teardown <tag> slept=<...>"
```

Отдельный live-traffic-гейт здесь **не нужен** (и его нет в коде): узел с живыми потоками не проходит TCP/delta-гейты suspend'а и потому не бывает `idleAsleep`; проснуться, не сняв `idleAsleep` под `resumeMu`, невозможно — значит `idleAsleep=true` в момент решения уже гарантирует отсутствие трафика.

- **`torndown` — отдельный флаг**, не переиспользует `idleAsleep`: снесённая нода остаётся `idleAsleep=true` (она всё ещё «спит по простою»), но требует rebuild вместо `Up()`. Три состояния сна различимы: AWAKE / IDLE-ASLEEP / IDLE-TORNDOWN.
- **Guard-суспенд неприкосновенен.** `!started` гейт стоит раньше (см. §SuspendIfIdle), поэтому guard-опущенный AWG не сносится — иначе rebuild на дайле воскресил бы AWG-over-WG.
- **listen-mode не сносится** — как и не усыпляется (нет пути пробуждения).
- **pause-wake не воскрешает**: транспортный флаг `suspended` остаётся выставленным, а device вообще nil — `onPauseUpdated` не должен на нём падать (nil-guard обязателен).
- **`Close()` эндпоинта** (teardown box'а) поверх уже снесённой ноды — идемпотентен (device уже nil).

### Пробуждение (rebuild-on-dial)

`resumeOnDial` получает третью ветку ПЕРЕД обычным `Resume()`:

```
под resumeMu:
    если torndown:
        endpoint = wireguard.NewEndpoint(сохранённые options)   // новый объект
        endpoint.Start(false); endpoint.Start(true)             // резолв + поднятие
        torndown=false; idleAsleep=false; started=true
        log INFO "lx idle: rebuild <tag> by=dial"
        вернуть true
    иначе если idleAsleep: ... (существующий Resume-путь)
```

Обе ветки обращаются с ошибкой одинаково: логируют, возвращают `false` и **не трогают флаги**, оставляя эндпоинт в том состоянии сна, из которого он не смог выйти. Разница только в откате — torndown-ветке нужен явный `Teardown()` (см. ниже), Resume-ветке нет: провалившийся `Up()` wireguard-go сам откатывает в `deviceStateDown`.

Rebuild синхронный и держит `resumeMu` — параллельные дайлы ждут один rebuild, а не запускают N. Ошибка любого шага (rebuild/Start/PostStart, например резолв peer-домена) → лог + **откат `Teardown()`** обратно в чисто-снесённое состояние + `false` («WireGuard is not ready yet»); флаги не сбрасываются, следующий дайл повторяет с нуля. Откат обязателен: у tun-девайса events-канал с буфером 1 (одно `EventUp` уже отправлено) — повторный `Start` поверх полусобранного девайса завис бы на этом канале под `resumeMu`, повесив все дайлы. Транспорт дополнительно: `PortAddresses()` отдаёт кэш (L3-слой может спросить у снесённого — nil-паника недопустима), а `Rebuild()` переносит привязанный L3 return-path в новый wrapper (sing-tun про наш цикл не знает и второй раз не attach'ится).

## Отложено (сознательно)

- **A/B-замер батареи** (абсолютный срез снят, парного прогона нет) — см. §«Замер батареи» ниже.

## Замер батареи (batterystats)

Процедура, baseline и границы применимости. Раздел заменяет прежний пункт «Отложено: замер батареи» — абсолютный срез на целевом устройстве **снят**, парный A/B (фича off/on) остаётся.

### Процедура

```bash
D=<serial|ip:port>
# uid приложения: в batterystats он пишется u0aXXX, где XXX = uid − 10000
adb -s $D shell "pm list packages -U | grep <package>"    # напр. uid:10574 → u0a574

adb -s $D shell dumpsys batterystats --reset              # обнулить перед окном
# ... наблюдаемое окно (VPN поднят, телефон в обычном использовании) ...
adb -s $D shell dumpsys batterystats | grep "UID u0aXXX:"  # оценка mAh
adb -s $D shell dumpsys batterystats | grep -A 22 "^  u0aXXX:"  # радио/wifi/wakelock детально
```

⚠️ **Обязательное условие**: телефон **не на зарядке** — на кабеле Android статистику не копит (`dumpsys battery` → `AC/USB powered: false`). Это первое, что надо проверить, иначе цифры пустые или врут.

### Как читать (важно)

`UID u0aXXX: <всего>` включает **screen** — подсветку экрана, пока открыт UI приложения. К стоимости ядра это отношения не имеет. Реальная цена фонового VPN — поле **`fgs:`** (foreground-service). Ключевые индикаторы механизма сна: **`wakelock`** (тик и таймеры), `Mobile radio AP wakeups` / `WiFi AP wakeups` (пробуждения радио), `WiFi Sleep time %`.

### Baseline (2026-07-15, CPH2411, LxBox v2.15.7 + ядро v1.14.0-lx.7, дефолты 30s/5m/teardown 5m, 3 WG/AWG-эндпоинта)

Окно ~3ч45м аптайма VPN, обычное использование, не на зарядке:

```
UID u0a574: 74.8 mAh  fg: 4.82  bg: 0.00749  fgs: 17.2  cached: 0.00403
  screen=50.6 (10m экрана)      ← НЕ расход ядра
  cpu=16.4 (из них fgs=10.5)
  mobile_radio=4.48 (24m активного радио, 19 AP wakeups)
  wifi=3.31 (WiFi Sleep time 3h44m = 99.5%)
  wakelock=0.000765 (290 мс за 4 часа)
```

Трактовка: фоновый VPN-сервис ≈ **17.2 mAh / 3ч45м ≈ 4.6 mAh/час ≈ 0.13%/час** от батареи 3432 mAh (≈3%/сутки). **`wakelock` 290 мс за 4 часа** — прямое подтверждение, что тик pause-aware и таймеры спящих нод заглушены; `bg ≈ 0.007 mAh` — фоновой работы вне сервиса практически нет.

### Чего этот замер НЕ доказывает

Это **абсолютный срез, а не A/B**: он показывает, что расход мал, но не измеряет вклад самой фичи. Для дельты нужен парный прогон в идентичных условиях, по 8+ часов каждый, с `--reset` перед каждым: без `lx.wg.idle.suspend` (kill-switch) против включённой лесенки. Сравнивать `fgs:` и `wakelock`, не полное значение (в него влезает экран).

## ОТВЕРГНУТО: путь A (keys-safe / reduced-bind wake)

**Решение 2026-07-15 (владелец): закрыт, не «отложен».** Идея: `Device.BindUpdate()` пересобирает сокеты на ЖИВОМ устройстве, НЕ трогая ключи (source-verified: [device.go:507](../../../submodules/wireguard-go/device/device.go) — `closeBindLocked` + `bind.Open`, крипто-состояние не участвует, в конце чистится кэш source-адресов). Значит спящую ноду можно держать с урезанным bind и будить БЕЗ handshake — сессия цела, «+1 RTT» исчезает, а достижимые ноды можно было бы усыплять агрессивно (секунды вместо минут).

**Почему закрыт — три независимых довода, каждый достаточен:**

1. **Rekey-окно убивает выигрыш при наших порогах.** Сессия WireGuard живёт `RekeyAfterTime = 120s`, после `RejectAfterTime = 180s` невалидна ([device/constants.go:17,22](../../../submodules/wireguard-go/device/constants.go)). Клиентский дефолт reachable-порога — **5 минут**, недостижимых — 30 секунд + реальные паузы трафика. То есть к моменту пробуждения сессия почти всегда мертва и handshake происходит В ЛЮБОМ случае: путь A не экономит ничего, но платит ~0.5 МБ на спящую ноду (bind жив) вместо нуля у пути B. **Чистый проигрыш.**
2. **Смена сети (Wi-Fi ↔ LTE) — норма на mobile, и она бьёт в точку продажи.** Ключи переживают смену интерфейса, но сервер помнит СТАРЫЙ endpoint пира. В лучшем случае roaming спасает: первый дата-пакет с нового адреса расшифровывается, сервер обновляет endpoint — wake без handshake состоялся. В худшем — за время сна протух NAT/CGNAT-маппинг, ответ не приходит, и вместо «+1 RTT» получаем **таймаут + retransmit**, то есть хуже обычного handshake. Для AWG добавляется непроверенный путь: junk/I1-обфускация завязана на handshake-фазу, переезд со старой сессией в проде не валидировался.
3. **Три ловушки реализации** (две обожгли нас в эксперименте «GRO off + batch 8», см. [HISTORY](HISTORY.md)): `Device.BatchSize()` = `max(bind, tun)` → резать надо СОГЛАСОВАННО bind и TUN, иначе `msgsPool` из 8 буферов получает срез `[:128]` → **паника при старте** (bind линии 1.14; на линии 1.15 апстрим перестроил буферы, `msgsPool` нет); GRO при batch<128 обязан быть off; всё это — синхронные правки трёх слоёв сабмодуля. Продолжение идеи малой пачки, уже как настройки конфига, — [SPEC 158, часть 2](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md).

**Что должно измениться, чтобы вернуть вопрос:** пороги сна станут заметно короче `RekeyAfterTime` (агрессивная дремота ~30s), и появится жалоба на латентность первого пакета. Тогда путь A — уже не оптимизация RAM, а UX-фича, и потребует ОБЯЗАТЕЛЬНО: (а) проверку возраста сессии (моложе 120s → keys-safe wake, иначе сразу handshake), (б) fallback по таймауту на протухший NAT-маппинг. Это +2 состояния к машине сна — цена, оправданная только измеренной жалобой. См. [wg-bindupdate-keys-safe].

## Известные согласованные издержки (документировано, не баги)

- **Legacy least_test probe-флап.** Активная least_test-группа пробует ВСЕХ членов каждый `interval` (апстрим-семантика, не трогаем); каждый probe будит усыплённого недостижимого члена (handshake), тик усыпляет обратно через ~порог. При N членах = N handshake'ов за interval, пока группа активна. Экономия recv-буферов между пробами остаётся; радио-цена растёт с N и частотой. Смягчения конфигом: **`passive_check: true`** (SPEC 019 — пока выбранный узел пассивно жив, циклы проб пропускаются целиком: probe-флап при здоровом трафике исчезает), `interval` 15m вместо дефолтных 3m для WG-групп на mobile (см. ТЗ LxBox), либо пул-режим (`balancer`, пробует только пул).
- **`pool_tolerance > 0` пробует всех.** Отбор «лучших по delay» обязан мерить всех кандидатов каждый interval → будит всех спящих вне пула. Это цена самого режима; на mobile предпочитать `pool_tolerance: 0` (first-live) или длинный `interval`.
- **MASQUE + пробы.** Endpoint `masque-client` засыпает по своему таймеру `lx.masque.idle_timeout` (по умолчанию выключен, [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md)) и не участвует в тике SPEC 020; urltest-проба чаще этого окна не даёт его туннелю уснуть. На mobile ставить `interval` группы > `lx.masque.idle_timeout`.
