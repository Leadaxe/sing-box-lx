# SPEC: 020 — MULTI_WG_IDLE_BUFFER_HEAT

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | D (done) — проверено вживую (desktop + Android device) и юнит-тестами |
| Тег сборки | `with_lx_idle_suspend` (mobile-only, в AAR; не в desktop/CLI) |
| Фича-флаг | `lx.wg.idle.suspend: "<duration>"` (отсутствует/`0` = выключена); до [SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) ключи жили в `route` как `lx_idle_*` (алиасы удалены 2026-11-02), затем плоскими в `lx.wg` (до 2026-11-23, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §2.1) — имена `lx_idle_*` ниже исторические: `lx_idle_suspend` = `lx.wg.idle.suspend`, `lx_idle_suspend_reachable` = `lx.wg.idle.suspend_reachable`, `lx_idle_teardown` = `lx.wg.idle.teardown` |

> **Линия 1.15 с 2026-12-24** (WireGuard — `sing-wireguard`, Tailscale — `sing-tailscale`: [SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)). Уровни 1–2 закрывают сокет и останавливают таймеры; ключи сессии сон теперь переживают, поэтому пробуждение, пока сессия действительна (180 с), обходится без рукопожатия. На Linux и Android открытый сокет с UDP GRO держит один буфер приёма на 64 КиБ, после всплеска до 16 (туннель без `detour` слушает два сокета), и сон их освобождает. Уровень 3, как прежде, освобождает сетевой стек, устройство и ключи. TCP-соединения считает сам endpoint ([`flows_lx.go`](../../../protocol/wireguard/flows_lx.go)), шаги — в [`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go).

На Android простаивающие WG/AWG-эндпоинты греют устройство и держат память. Фича `lx_idle_suspend` гасит (`device.Down()`) эндпоинт, который недостижим из активного дерева маршрутизации и простаивает дольше порога. Пробуждение — лениво, на следующем дайле через эндпоинт (`device.Up()`). Опциональный второй порог `lx_idle_suspend_reachable` гасит и достижимые эндпоинты после более длинного окна простоя (см. «Конфигурация»).

Первопричина нагрева и heap A/B — в [RESEARCH.ru.md](RESEARCH.ru.md). Хронология (найденный баг, отвергнутые альтернативы, эволюция путей) — в [HISTORY.md](HISTORY.md).

## Оглавление

- [Что это](#что-это)
- [Архитектура](#архитектура)
- [Полная модель работы — состояния, гейты, таймлайны](#полная-модель-работы--состояния-гейты-таймлайны)
- [Механизм Down/Up](#механизм-downup)
- [Совместимость с wireguard-go v0.0.5](#совместимость-с-wireguard-go-v005)
- [Конфигурация](#конфигурация)
- [Инвариант: взаимодействие с pause.Manager (screen off / смена сети)](#инвариант-взаимодействие-с-pausemanager-screen-off--смена-сети)
- [Инвариант: остановленный эндпоинт не поднимается](#инвариант-остановленный-эндпоинт-не-поднимается)
- [Файлы](#файлы)
- [Проверено](#проверено)
- [Третий уровень — `lx_idle_teardown` (снос netstack, Tier B)](#третий-уровень--lx_idle_teardown-снос-netstack-tier-b)
- [Отложено (сознательно)](#отложено-сознательно)
- [Замер батареи (batterystats)](#замер-батареи-batterystats)
- [Отвергнут путь A (keys-safe / reduced-bind wake)](#отвергнут-путь-a-keys-safe--reduced-bind-wake)
- [Принятые издержки](#принятые-издержки)

---

## Что это

До фичи ядро на Android грелось и пинило CPU: каждый живой WG/AWG-эндпоинт работал 24/7 независимо от трафика. При N эндпоинтах все N держали:
- **recv-воркеры** со своими `bufsArrs` (`make([]*[65535]byte, BatchSize)`) — при `BatchSize=128` это ~8 МБ/воркер, 2 воркера/устройство. Они дают основную часть GC-scan нагрева (heap A/B, [RESEARCH.ru.md](RESEARCH.ru.md)).
- **per-peer таймеры** (keepalive, handshake-retransmit) + для AWG junk-machinery — будят радио, жгут CPU/батарею на простое.
- **сетевой стек** в userspace на каждый эндпоинт (`tun.Go` из sing-tun на линии 1.15, gVisor `stack.Stack` на 1.14; размеры ниже измерены на gVisor).

До фичи ядро умело только глобальную паузу (экран off, гасит все) и полный `Close()`. Выборочно простаивающие ноды не засыпали.

## Архитектура

Три части: (1) модель достижимости — кто сейчас достижим; (2) публикация и события — пересчёт только при изменении дерева; (3) сторона эндпоинта — учёт простоя, Down/Up.

### Слой 1 — модель достижимости (reachability)

Эндпоинт достижим, если трафик может прямо сейчас на него попасть. На линии 1.15 множество достижимых считает
апстрим: `ReferenceManager` (`route/reference.go`, коммит «Improve idle connection management»). Своего обхода у форка нет.

**Сиды апстрима:**
- **final**: `outboundManager.Default()`, если его не перекрывает правило, срабатывающее всегда.
- **Правила**: цели `route`/`bypass`, с учётом clash-режима — правило неактивного режима сида не даёт.
- **DNS**: серверы, на которые ведут DNS-правила, дефолтный сервер, резолверы узлов; их `detour`.
- **Входящие, сервисы, HTTP-клиенты**: всё, что объявляет `References()`.
- **Endpoint без `on_demand`**: сам себе сид — он работает независимо от ссылок.

**Обход вниз:** у группы — `References()` (selector: текущий выбор; urltest: выбранные TCP/UDP и
весь пул `balancer`, [SPEC 109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109)), у остальных — `Dependencies()` (цепочка `detour`, позиции chain).

**Наш шов — три строки в `update()`:**

| Шов | Зачем |
|---|---|
| WG/AWG-endpoint под `lx.wg` не становится сидом сам себе (`selfSuspendingLx`) | Иначе каждый такой узел достижим всегда, и порог для недостижимых не срабатывал бы. Достижим он только через дерево. Действует при заданных `idle_suspend`, `lazy_build` или `build_max` |
| Снимок сидов со стороны маршрутизации (`manualSeedsLx`) | Классы рёбер [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) |
| `publishLx` в конце `update()` | Отдаёт множество и счётчики рёбер роутеру |

**Счётчики рёбер [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)** (`countSelectionRefs` в `route/reference_lx.go`) выводятся из готового
множества одним проходом, без спуска: сид со стороны маршрутизации и выбор селектора — ручное ребро;
ссылки urltest, `detour`, позиция chain — авто. Вес не наследуется. Достижимый тег без единого ребра
(сид от DNS, входящего, сервиса) получает одно авто-ребро.

**В urltest дайл будит, idle-тик усыпляет.** Health-check probe идёт через `DialContext` узла — то есть обычный дайл. Тот же ленивый `Up()`-на-дайле, что обслуживает трафик, будит спящий узел под probe. Узел в пуле probe'ится каждый `interval` → не простаивает → не усыпляется; выбывший из пула перестаёт probe'иться → простоит > порога → усыпляется тиком. Probe сам узел обратно не гасит — это работа тика по таймауту.

**Гейтинг проб по достижимости группы.** Пробы недостижимой группы тоже имеют цену: после ухода селектора с urltest-группы её тикер продолжал бы пробы до `idle_timeout` (дефолт 30m = 10 циклов по N узлов), каждым probe будя усыплённых членов (handshake) впустую. Поэтому `loopCheck` перед пробой спрашивает `adapter.ReachabilityReporter` (Router, из ctx): недостижимая группа пропускает цикл проб (тикер жив, `idle_timeout` его остановит; вернувшийся трафик через `Touch` — или возвращение достижимости — немедленно возобновляет пробы). С выключенной фичей (`lx_idle_suspend: 0`) или без build-тега reporter отвечает `true` для всего — гейт не вмешивается, поведение бит-в-бит апстримное. Цена: history недостижимой группы стареет, первый выбор после возвращения идёт по устаревшей истории, как и после `idle_timeout`.

**Отличия от обхода линии 1.14.** Сидов больше (clash-режим, входящие, сервисы, HTTP-клиенты);
DNS-сервер, на который не ведёт ни одно правило, сидом не считается (раньше считался любой).

### Слой 2 — публикация и события

Пересчёт запускает апстрим: `ReferenceManager` подписан на обновления `urltest.HistoryStorage`, смену
clash-режима, паузу и пробуждение устройства; расчёт идёт в его горутине, не на пути дайла.

| Событие | Кто уведомляет |
|---|---|
| `Selector.SelectOutbound` | апстрим: `history.NotifyUpdated` сразу после атомарного `Swap`, только при реальной смене выбора |
| выбор urltest, включая первый | апстрим |
| перестроение пула `balancer` | `balancer.onChange` → `history.NotifyUpdated` (наш код [SPEC 019](../019-URLTEST/SPEC.ru.md)) |
| перенос выбора штрафом [SPEC 054](../019-URLTEST/HISTORY.md#task-054) | `history.NotifyUpdated` (наш код) |
| перезагрузка конфига | новый Box, новый менеджер |

Результат — `referenceSnapshotLx` в `Router.referenceLx` (`atomic.Pointer`). Тик читает его и делает
одно сравнение простоя на эндпоинт. До первой публикации (первый `update()` вынесен со старта,
[SPEC 136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md)) тик ничего не усыпляет, а `OutboundReachable` отвечает `true`.

**`on_demand` и наш слой — один владелец устройства.** Апстрим усыпляет `on_demand`-узел сразу,
как пропала ссылка или устройство ушло в паузу (`SetKeepIdleConnections`), и будит подвешенное
устройство из транспорта на путях dial, listen и пакетов. Раньше оба вызова действовали на
`device` мимо нашего учёта. Теперь (`protocol/wireguard/endpoint_ondemand_lx.go`):

| Вызов апстрима | Что происходит |
|---|---|
| `SetKeepIdleConnections(false)` | Узел засыпает без порога, но не под живым трафиком: открытое TCP-соединение, набор в полёте или 4096 байт и больше с прошлого решения откладывают сон, и он пробуется снова каждые 30 с, пока `on_demand` не заберёт просьбу. Сборка откладывает его так же. Сон идёт через наш учёт: `asleep`, часы освобождения, уведомление потолка. Слушающий и выключенный узел не трогается |
| `SetKeepIdleConnections(true)` | Будится только то, что усыпил сам `on_demand`; любое другое пробуждение этот сон закрывает. Узел, уснувший по порогу или несобранный, ждёт трафика; выключенный — выключателя |
| Пробуждение из транспорта (`resume()`) | Идёт через хук `wakeByTrafficLx`: состояние снимается вместе с подъёмом устройства. Выключенный узел не будится, освобождённый собирается только dial'ом через потолок |

Последняя строка закрывает дыру линии 1.15: маршрутизируемый пакет поднимал усыплённое устройство
внутри транспорта, узел работал в состоянии `asleep`, и тик, усыпляющий только на переходе
«бодрствует → спит», больше его не усыплял; так же будился узел, выключенный вручную ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md)).

`on_demand: true` и ключи `lx.wg` сочетаются: `on_demand`-узел засыпает сразу по пропаже ссылки,
остальные — по порогам; освобождение, ленивая сборка и потолок действуют на все.

### Слой 3 — сторона эндпоинта (учёт простоя, Down/Up)

Состояние в [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) (`lx:begin/lx:end idle-suspend`):
- `lastActivity atomic.Int64` (unix-nanos) — штампуется в PostStart (базовая отметка) и на каждом входе в дайл.
- `IdleSince() time.Duration`, `idleAsleep atomic.Bool` (true пока усыплён по простою; у остановленного или закрытого эндпоинта `started=false` без `idleAsleep`), `resumeMu sync.Mutex` (сериализует «усыпить» тика против «разбудить» дайла и против `Close`).
- `listenMode bool` — эндпоинт с `listen_port` (входящие пиры) никогда не усыпляется: у него нет дайл-пути, который бы его разбудил.
- `lastTransferSum uint64` — rx+tx устройства, увиденные предыдущим решением тика (только под `resumeMu`).

**`SuspendIfIdle(reachable, threshold, reachableThreshold)`** — решение тика (целиком под `resumeMu`):
```
если listenMode: выход                          // нет пути пробуждения
eff = threshold
если reachable:
    если reachableThreshold <= 0: выход         // достижимые по умолчанию не трогаем
    eff = reachableThreshold                    // opt-in длинное окно
если IdleSince() < eff: выход
если !started.Load(): выход                     // уже down (спит / не стартовал / закрыт)
если endpoint.ActiveTCPFlows() > 0: выход       // живые TCP-потоки в стеке (без stamp)
delta = endpoint.TransferTotals() - lastTransferSum   // rx+tx из IpcGet, только для кандидатов
lastTransferSum += delta
если delta >= 4096:                             // настоящий (не-TCP) трафик established-потоков
    stampActivity(); выход
idleAsleep.Store(true)
если dialsInFlight > 0 или IdleSince() < eff:   // за это время вошёл дайл
    idleAsleep.Store(false); выход
started.Store(false)
endpoint.Suspend()                              // device.Down()
log INFO "lx idle: suspend <tag>"               // edge-triggered
```

Повторная проверка закрывает гонку с дайлом, который вошёл, пока считались гейты ниже. Дайл поднимает `dialsInFlight` и ставит отметку активности **до** чтения `idleAsleep`, тик поднимает `idleAsleep` **до** чтения их: либо тик видит дайл и отступает, либо дайл видит сон, ждёт `resumeMu` и будит эндпоинт. Переход один на тик, ручное выключение ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md)) и бюджет сборки ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)) — функция `fallAsleepLocked`.

**Live-traffic-гейты** не дают погасить эндпоинт с живым трафиком. Одних дайлов для учёта активности мало: данные established-соединения идут app→conn→netstack→device, не входя в протокольный Endpoint. Без гейтов эндпоинт с живой закачкой, выпавший из активного дерева (селектор ушёл, пул перестроился), гасился бы посреди передачи вопреки `interrupt_exist_connections=false`. Гейтов два, оба вне hot-path (только для кандидатов на suspend):
1. **`ActiveTCPFlows()`** — gauge `TCP.CurrentEstablished` gVisor-стека устройства: точный признак TCP-потоков, набранных через стек (закачки, push-сокеты), иммунный к WG keepalive/rekey. Без stamp'а — как только последний поток закрылся, эндпоинт снова idle. TCP-соединения, которое идёт пакетами (`WritePackets`: до правила маршрута дошли без `sniff` выше), в этом счётчике нет; отметку активности ставит каждый его исходящий пакет, поэтому оно защищено, только пока не молчит в обе стороны дольше порога. Для system-interface устройства (нет стека) gauge = 0. Это линия 1.14. На 1.15 у стека `tun.Go` такого gauge нет, и устройство само считает TCP-соединения, которые кончаются в его стеке (`device_stack_flows_lx.go`): дозвон через него (+1 при успехе, −1 на первый `Close`) и соединение, которое открывает в стек пир (+1, когда стек отдаёт его обработчику, −1, когда обработчик сообщает о закрытии). Соединение, которое дальняя сторона закончила, а владелец ещё не закрыл, продолжает считаться (ошибка в сторону «не усыплять»). Поток TUN, который роутер пересылает в эндпоинт пакетами (pre-match `PreMatchFlow`: до маршрута нет `sniff` или другого правила, которому нужен поток), в стеке не кончается и не считается — на 1.14 тоже; для него работает только гейт 2. Тот же гейт охраняет вытеснение в бюджете сборки ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)).
2. **Порог по дельте счётчиков** (`delta >= 4096` байт между решениями) — для не-TCP-трафика (QUIC/UDP-потоки). Проверки «счётчики сдвинулись» мало: keepalive (32 Б/интервал) и периодический rekey (~240 Б/~2 мин) двигают rx/tx постоянно, и пир с `persistent_keepalive` не засыпал бы никогда, а его keepalive-таймеры продолжали бы будить радио. Этот шум не достигает порога, живой поток превышает его сразу. Цена: молчащий QUIC-поток (редкие ping'и) порога не наберёт и будет усыплён; QUIC переустанавливается или мигрирует, случай принят.

**`resumeOnDial()`** — в начале каждого дайла:
```
stampActivity()                          // всегда, до чтения idleAsleep
если !idleAsleep: вернуть started        // быстрый путь
под resumeMu:
    если endpoint.Resume() вернул ошибку: // device.Up() не поднял bind
        log ERROR "lx idle: wake <tag> failed"
        вернуть false                     // флаги не трогаем → следующий дайл повторит
    started.Store(true); idleAsleep.Store(false)
    log INFO "lx idle: wake <tag> by=dial"; вернуть true
```

**Ошибка `Resume()` обязана оставлять флаги сна нетронутыми.** `device.Up()` первым шагом делает `BindUpdate`, поэтому падает всегда, когда UDP-сокет не открывается (смена сети в момент пробуждения, protect-колбэк отказал в fd). wireguard-go при этом откатывается в `deviceStateDown` — устройство лежит, bind закрыт, пиры остановлены. Если бы слой выше выставил `started=true`, эндпоинт остался бы помечен живым над мёртвым устройством навсегда: быстрый путь возвращает `started` и `Up()` больше не зовётся, `BindUpdate` из `InterfaceUpdated` на down-устройстве только закрывает сокет, а хендшейк-таймеры, на которых держится самолечение [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md), остановлены вместе с пирами. Трафик через такой эндпоинт теряется без ошибки, дайлы висят до таймаута gVisor (~127 с), лечится только рестартом. Сохранение `idleAsleep=true` превращает это в обычный retry: следующий дайл снова пробует `Up()`, и как только bind поднимется — эндпоинт оживает сам. Ветка `torndown` устроена так же (см. «Пробуждение (rebuild-on-dial)»).

Для domain-назначений `DialContext`/`ListenPacket` сначала резолвят через `dnsRouter` и только потом зовут `resumeOnDial` — неудачный DNS-lookup не платит Up+handshake зря (DNS-detour через сам эндпоинт безопасен: он re-enter'ит `DialContext` уже с IP и будит его сам).

`Close()` эндпоинта берёт `resumeMu` и гасит оба флага до `endpoint.Close()`: box закрывает endpoints раньше, чем Router останавливает тик, — без мьютекса решение тика гонялось бы с teardown'ом (`Suspend` по закрытому device).

Логирование edge-triggered — строка только внутри успешного CAS. Пара suspend↔wake в логе = сигнал флапа.

## Полная модель работы — состояния, гейты, таймлайны

> 📖 [docs-lx/lx-energy.ru.md](../../../docs-lx/lx-energy.ru.md) — руководство с рецептами конфигурации. Здесь — модель для разработчика ядра.

### Состояния эндпоинта

У WG/AWG-эндпоинта два флага (`started`, `idleAsleep`) и четыре достижимых состояния:

```mermaid
stateDiagram-v2
    direction LR
    AWAKE: AWAKE (started=true, idleAsleep=false) — device Up, воркеры живы
    IDLE_ASLEEP: IDLE-ASLEEP (started=false, idleAsleep=true) — device Down по простою
    IDLE_TORNDOWN: IDLE-TORNDOWN (idleAsleep=true, torndown=true) — device Closed, netstack освобождён
    CLOSED: CLOSED (started=false, idleAsleep=false)

    [*] --> AWAKE: PostStart (stampActivity)
    AWAKE --> IDLE_ASLEEP: тик - SuspendIfIdle (все гейты пройдены)
    IDLE_ASLEEP --> IDLE_TORNDOWN: тик - спит дольше lx_idle_teardown (Close)
    IDLE_ASLEEP --> AWAKE: дайл - resumeOnDial (device.Up, +1 RTT handshake)
    IDLE_ASLEEP --> IDLE_ASLEEP: дайл - device.Up упал (bind) - флаги held, дайл не проходит
    IDLE_TORNDOWN --> AWAKE: дайл - rebuild (новый Endpoint + Start, ~0.5-1 с)
    AWAKE --> CLOSED: Close (под resumeMu)
    IDLE_ASLEEP --> CLOSED: Close
    IDLE_TORNDOWN --> CLOSED: Close (идемпотентен, device уже nil)
```

Инварианты переходов:
- **IDLE-ASLEEP → AWAKE** делает только дайл. Pause/wake экрана и смена сети видят транспортный флаг `suspended` и эндпоинт не поднимают. Вручную выключенный эндпоинт ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md)) дайл не будит: `resumeOnDial` сначала проверяет `disabled`.
- **Переход в AWAKE совершается только при успешном `device.Up()`.** Упавший `Up()` (bind не открылся) оставляет эндпоинт в IDLE-ASLEEP, а дайл получает «недоступен»; повторяет следующий дайл. Пометить эндпоинт живым над устройством в `deviceStateDown` — необратимо: назад его не вернёт ни один механизм (ни `InterfaceUpdated`, ни самолечение [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)), только рестарт.
- **Остановленный эндпоинт** (`started=false` без `idleAsleep`: не стартовал или закрыт) не поднимается дайлом: `resumeOnDial` возвращает `started` (false) на быстрый путь, тик выходит на `!started`.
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
    ST -- нет --> OUT4([выход: уже down - asleep/closed])
    ST -- да --> TCP{"ActiveTCPFlows() > 0?\n(живые TCP в стеке)"}
    TCP -- да --> OUT5([выход: живые TCP-потоки])
    TCP -- нет --> DELTA{"delta rx+tx >= 4096 Б\nс прошлого решения?"}
    DELTA -- да --> STAMP[stampActivity - сброс часов] --> OUT6([выход: живой UDP/QUIC-трафик])
    DELTA -- нет --> CAS["idleAsleep=true, дайл не вошёл\nstarted=false\ndevice.Down()"]
    CAS --> LOG[лог: lx idle suspend]
```

Пояснения к гейтам:
- Порядок дёшево→дорого: map-lookup и атомики до `IpcGet`/stats. Гейты 5–6 (TCP/delta) выполняются только для реальных кандидатов на suspend — вне hot-path.
- **TCP-гейт без stamp'а**: закрылся последний поток — эндпоинт снова кандидат уже на следующем тике.
- **Порог 4096 Б** отделяет живой поток от keepalive/rekey-шума (32 Б/интервал + ~240 Б/~2 мин): пир с `persistent_keepalive` засыпает (глушение его таймеров — цель фичи), молчащий QUIC-поток засыпает тоже, это принятая цена.

### Ночной таймлайн (канонический сценарий)

Конфиг: balancer pool=3, `interval=15m`, `idle_timeout=30m`, `lx_idle_suspend=30s`, `lx_idle_suspend_reachable=30m`.

```
T=0        последний пользовательский дайл (Touch обновил lastActive группы)
T=0..30m   хвост проб: тикер группы жив (Since(lastActive) <= idle_timeout),
           пробы в T=15m, T=30m дайлят членов пула -> их IdleSince сбрасывается
T~45m      тик loopCheck: Since(lastActive)=45m > 30m -> тикер гаснет (проб больше нет)
T~60m      IdleSince членов пула (от последней пробы T=30m) > reachable(30m)
           -> тик гасит все 3 узла: воркеры выходят, таймеры молчат, радио спит
...ночь... полная тишина: ни проб, ни keepalive, ни recv-воркеров
УТРО       первый дайл: pick -> слот -> resumeOnDial будит один узел (+1 RTT);
           Touch заводит тикер; loopCheck делает немедленный дотест (lastActive стар)
           -> пул/выбор обновлены свежими замерами за секунды
```

Проба не может разбудить засыпающий узел: пробы молкнут в `T = idle_timeout`, сон достижимых наступает не раньше `T = последняя проба + reachable`; при `reachable >= idle_timeout` к моменту сна проб уже нет. Жёсткая валидация — только `reachable >= lx_idle_suspend`; `>= idle_timeout` — рекомендация конфигу (нарушение = 1–2 цикла флапа в хвосте, не поломка).

### Кто кого будит и глушит — сводная матрица

| Событие | Спящий (idle) эндпоинт | Тикер проб группы |
|---|---|---|
| Дайл трафика через эндпоинт | **будит** (`resumeOnDial`) | `Touch` заводит/держит |
| Проба urltest (это дайл) | **будит** — потому пробы гейтятся | — |
| Screen on / смена сети (pause-wake) | не будит (флаг `suspended`) | pause-registered: возобновляется |
| `idle_timeout` группы | — | **гасит насовсем** (до Touch) |
| Группа недостижима (гейт SPEC 020) | — | циклы пропускаются (тикер жив) |
| Ручной тест (force) | будит всех, кого пробует | — |

## Механизм Down/Up

`device.Down()→Up()` — полный реконнект, не переключение таймера (source-verified против сабмодуля).

`Down()` (`downLocked`): зануляет крипто-ключи + handshake (`peer.Stop()`→`ZeroAndFlushAll()`), закрывает UDP-сокет (`BindClose`+барьер `stopping.Wait()` до выхода recv-воркеров), сносит `2·N+1` горутин. recv-воркер выходит только по `net.ErrClosed` → «recv-воркеры → 0» доказывает, что сокет закрыт и `bufsArrs` освобождены.

`Up()` синхронный, не-сетевой (поднимает bind + *инициирует* handshake). Цену платит первый пакет — ждёт ~1 RTT, пока WG доделает handshake (плюс на AWG вся I1-обфускация + junk). Идентично холодному дайлу.

**Что переживает цикл** (это `changeState`, не `Close`): объекты Device/Peer, ClientBind, буферные пулы, очереди шифрования + воркеры, порт. `Down()` не освобождает сетевой стек (~5.9 МБ/устройство) — его освобождает третий уровень (см. § «Третий уровень»).

Компромисс: спящая нода держит ноль recv-памяти ценой одного handshake на пробуждении. На близком сервере это +14–21 мс (≈ 1 handshake, ≈ 3 RTT); на межконтинентальном (RTT ~150 мс) — разовый ~+450 мс на первый пакет (только латентность, throughput не страдает). Keys-safe путь без handshake (`BindUpdate`) отвергнут (см. § «Отвергнут путь A»).

## Совместимость с wireguard-go v0.0.5

Idle-suspend опирается на стабильный device-API вендоренной базы (см. [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)). На текущей базе v0.0.5:
- **`Down()`/`Up()`/`BindUpdate()` присутствуют** ([device.go:237/241/507](../../../submodules/wireguard-go/device/device.go)) — механизм работает без изменений.
- **`bufsArrs`** по-прежнему recv-worker аллокация из фиксированного `messageBuffers`-пула ([receive.go:89](../../../submodules/wireguard-go/device/receive.go)); `Down()` освобождает её выходом воркеров. Held-держатель, ради которого фича сделана, не сдвинулся.
- **`SetSinglePeerMode`** (Darwin-only оптимизация из v0.0.5, ломает роуминг пира) sing-box не вызывает — не пересекается с Suspend/Resume.

## Конфигурация

```jsonc
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",                 // порог простоя недостижимых; "0"/отсутствует = фича выключена
      "suspend_reachable": "5m",        // опционально: порог простоя достижимых; "0"/отсутствует = достижимые не усыпляются
      "teardown": "5m"                  // опционально: сколько спать до полного сноса (Close);
                                        //   дефолт = suspend_reachable; "0" = сноса нет
    }
  }
}
```

- Поля `option.LXWGIdleOptions.Suspend` / `SuspendReachable badoption.Duration` / `Teardown *badoption.Duration` в [`option/lx.go`](../../../option/lx.go) ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md)).
- **`lx_idle_teardown`** — третий уровень (снос netstack), см. §«Третий уровень». Отсчёт от засыпания; дефолт = `lx_idle_suspend_reachable`; требует включённого `lx_idle_suspend`. Поле — указатель (`*badoption.Duration`), потому что явный `"0"` (сноса нет) обязан отличаться от отсутствия (наследовать окно достижимых): у значимого типа оба схлопываются в один ноль, и kill-switch перестаёт существовать. Предусловия (`требует lx_idle_suspend`, отказ в сборке без тега) проверяются по факту присутствия поля, а не по величине окна, — иначе явный `"0"` проскакивал бы мимо них.
- **`lx_idle_suspend_reachable`** — порог для достижимых: без него пул `balancer` жив 24/7 и при нулевом трафике. Достижимый эндпоинт (член пула, выбранный узел, final), простоявший дольше этого окна, тоже гасится и лениво будится следующим дайлом (~1 handshake RTT на первый пакет — потому окно должно быть больше основного порога: цена wake платится на каждом «холодном» заходе). Валидация: требует `lx_idle_suspend`; должен быть `>= lx_idle_suspend`; рекомендация — `>= idle_timeout` всех urltest-групп над эндпоинтами (пробы уже заглохли к моменту сна, иначе probe-флап). Live-traffic-гейты защищают живые соединения через достижимый эндпоинт от гашения.
- **Build-тег `with_lx_idle_suspend` (mobile-only).** Тик компилируется только с тегом; добавлен в mobile AAR (`LX_FFI_TAGS_ADD` в [`Makefile.lx`](../../../Makefile.lx)), не в desktop `LX_TAGS` (фича рассчитана на телефон с десятком простаивающих узлов; буферами работающего туннеля занимается `lx.wg.buffers`, [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) §9–10). Бинарь без тега, получивший конфиг с действующим ключом `lx.wg.idle`, стартует и один раз пишет предупреждение, что блок пропущен ([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §3). Гейт — `startIdleSuspend` ([`route/reachability_lx.go`](../../../route/reachability_lx.go) / stub [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go)). Hot-path дайла (`resumeOnDial`) не расщепляется (без тега `idleAsleep` никогда не true).
- **По умолчанию (отсутствует/`0`) — выключено** (kill-switch): тик не запускается, нулевой оверхед. Ортогонально build-тегу.
- Период тика: `max(порог / idleTickDivisor, idleTickFloor)` = `max(XX/2, 5s)` (константы в [`route/reachability_lx.go`](../../../route/reachability_lx.go)). Период считается от основного порога; reachable-порог ловится с тем же шагом (опоздание не больше половины тика).
- **Тик pause-aware**: тикер регистрируется в `pause.Manager` (`pause.RegisterTicker`, как тикер urltest) — при паузе устройства (screen off / нет сети) тик молчит; pause-callbacks и так гасят все WG-устройства, тикать сквозь паузу нечего. Стоп-канал передаётся в горутину тика параметром (Close закрывает и nil-ит поле; перечитывание поля из лупа было гонкой: nil-канал блокирует навсегда — утечка горутины и тикера).

| `lx_idle_suspend` | период тика |
|---|---|
| `30s` | 15s |
| `60s` | 30s |
| `8s` | 5s (floor) |
| `0` | тик не запущен |

## Инвариант: взаимодействие с pause.Manager (screen off / смена сети)

Апстримный `onPauseUpdated` транспортного эндпоинта делает `device.Down()` на паузе и `device.Up()` на wake. Безусловный `Up()` поднимал suspended-устройства в обход state-machine: протокольные флаги оставались `started=false` (+`idleAsleep=true` для idle-кейса), `SuspendIfIdle` навсегда выходил на `!started`, а недостижимый эндпоинт не получает дайлов — один цикл screen-off/on или wifi↔cellular до рестарта отменял экономию по всем спящим эндпоинтам.

Фикс: транспортный `Endpoint` держит `suspended atomic.Bool` (ставится `Suspend()`, снимается `Resume()`); `onPauseUpdated` на `DeviceWake`/`NetworkWake` пропускает suspended-устройство. Кто усыпил — тот и будит: idle-suspend через `resumeOnDial`.

## Инвариант: остановленный эндпоинт не поднимается

У остановленного эндпоинта `started=false` без `idleAsleep`. idle-suspend его не трогает без отдельного флага:
- `SuspendIfIdle` рано выходит на `!started` → тик не усыпляет и не сносит остановленный эндпоинт.
- `resumeOnDial` без `idleAsleep` возвращает `started` (false) → дайл его не поднимает.

Проверено юнит-тестами `TestSuspendIfIdle_stoppedNotTouched`, `TestTeardownIfSlept_stoppedNotTornDown`, `TestResumeOnDial_stoppedNotWoken`.

Правило появилось ради AWG-detour-guard, который гасил AWG-эндпоинт с detour-цепочкой до WG-узла. Guard удалён из ядра 2026-07-18 вместе с `SuspendAmneziaWG`: причина зависания ушла на новой базе ([SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.ru.md)).

## Файлы

Новые (lx-owned):
- [`route/reference_lx.go`](../../../route/reference_lx.go) — без тега: снимок множества апстрима, счётчики рёбер, условие «не сид сам себе».
- [`route/reachability_lx.go`](../../../route/reachability_lx.go) — `//go:build with_lx_idle_suspend` — idle-тик (pause-registered), `suspendIdleEndpoints`, `startIdleSuspend`/`stopIdleSuspend`, `OutboundReachable`, `SelectionRefs`.
- [`route/idle_suspend_stub_lx.go`](../../../route/idle_suspend_stub_lx.go) — `//go:build !with_lx_idle_suspend` — заглушки (предупреждение и без усыпления, если опция задана, [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) §3; `OutboundReachable`→true).
- [`route/reachability_common_lx.go`](../../../route/reachability_common_lx.go) — без тега: `lxWG`, `QuiesceForShutdown`.
- [`protocol/wireguard/endpoint_ondemand_lx.go`](../../../protocol/wireguard/endpoint_ondemand_lx.go) — апстримные `on_demand` и пробуждение из транспорта через наш учёт.

Изменённые:
- [`route/reference.go`](../../../route/reference.go) — три строки шва в `update()`.
- [`option/lx.go`](../../../option/lx.go) — `LXWGIdleOptions` (`Suspend`, `SuspendReachable`, `Teardown`; перенесены из `option/route.go` задачей [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md)).
- [`route/router.go`](../../../route/router.go) — состояние тика (+pause-callback), `endpoint adapter.EndpointManager` (из ctx), PostStart→`startIdleSuspend()`, стоп в Close.
- [`box.go`](../../../box.go) — регистрация Router как `ReachabilityReporter`.
- [`Makefile.lx`](../../../Makefile.lx) — тег в `LX_FFI_TAGS_ADD` (mobile).
- [`adapter/outbound.go`](../../../adapter/outbound.go) — интерфейсы `IdleSuspendable` (3-арг `SuspendIfIdle`), `ReachabilityReporter` (сейчас в `adapter/idle_suspend_lx.go`).
- [`protocol/wireguard/endpoint.go`](../../../protocol/wireguard/endpoint.go) — состояние (+`listenMode`, `lastTransferSum`), DNS-lookup до wake, `Close` под `resumeMu`, вставка `resumeOnDial` в гейты дайла (без тега — дёшево).
- [`protocol/wireguard/endpoint_idle_lx.go`](../../../protocol/wireguard/endpoint_idle_lx.go) — `SuspendIfIdle`, `TeardownIfSlept`, `resumeOnDial` и часы, по которым они решают.
- [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — `suspended`-флаг (pause-wake гейт).
- [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — `Suspend()`, `Resume()`, `TransferTotals()`, `ActiveTCPFlows()`; [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) — `Teardown()`, `Rebuild()`, `TornDown()`.
- [`transport/device/stack.go`](../../../transport/device/stack.go) — поле `flows` устройства со стеком; [`flows_lx.go`](../../../protocol/wireguard/flows_lx.go) — `CurrentEstablished()` (на 1.14 gauge gVisor, на 1.15 счёт TCP-соединений, которые кончаются в стеке).
- `protocol/group/urltest.go` — probe-гейт по `ReachabilityReporter`, `balancer.onChange` → `history.NotifyUpdated`. В `selector.go` шва SPEC 020 больше нет.

## Проверено

- **Юнит-тесты**: обход (final/detour/selector-Now/urltest-пул/циклы/дедуп/вложенные/DNS-detour-сиды), кэш (recompute-only-when-dirty, lock-free invalidate), интеграционный шов тика (перебор обоих менеджеров), сторона эндпоинта (idle/threshold/CAS-идемпотентность/guard-инвариант/дайл-против-тика гонка/reachable-порог/listenMode/transfer-гейт), pause-wake гейт транспорта, `OutboundReachable` (feature-off→true, чтение кэша), первый-выбор-инвалидация, живой health-check пула (`balancePoolFirstLive`: replace-in-slot, dead-keeps-slot, полный пул не пробует вне пула). Adversarially: слом walk (`Now()`→`All()`) роняет дедуп/dormant; слом тика (только `Outbounds()`) роняет both-managers.
- **Live desktop** (реальные ноды): suspend недостижимых, wake by dial/probe, switch селектора (старый уснул, новый проснулся), матрица достижимости на production-конфиге, guard-инвариант, no-flap, kill-switch. Ресурсы A/B (8 нод усыплены): recv-воркеры 16→0, RSS −31%.
- **Android device** (CPH2411, Android 15): heap A/B на целевой платформе — `bufsArrs` (`PopulatePools.func3`) 223.93→89.89 МБ (−60%, −134 МБ), recv-воркеры 18→2. ~8.4 МБ/воркер, совпадает с оценкой `BatchSize=128` из RESEARCH.md. Артефакты — [ANDROID_RESEARCH](ANDROID_RESEARCH/README.ru.md).
- **Device-verified (2026-07-15, CPH2411, LxBox v2.15.4 + ядро rc.2)**: владелец подтвердил на устройстве работу поведения до ревизии и после неё (suspend/wake/probe-семантика, `lx_idle_suspend_reachable` на дефолте клиента 5m, passive_check). Промоут rc.2 → стабильный v1.14.0-lx.5.
- **Уровень 3 (`lx_idle_teardown`, v1.14.0-lx.7)** — юнит-тесты: окно от засыпания (не от дайла), 0=выкл, awake/guard не сносятся, guard чистит teardown-состояние, шов тика (оба решения + порог), дефолт-резолвер порога; transport: цикл teardown→rebuild на живом gVisor-стеке (+ повторный цикл), PortAddresses на снесённом (кэш, без nil-паники), перенос L3 return-path через rebuild, откат частичного rebuild, идемпотентный Close, ошибка дайла вместо паники.
- **Device-verified уровня 3 (2026-07-15, CPH2411, rc.2)**: цикл suspend(43s)→teardown(slept=5m19s)→rebuild(by=dial) на 3 эндпоинтах, включая AWG с junk; горутины Device 0 после сноса и все вернулись (+2 recv-воркера) после пересборки; нода жива сквозь новый netstack (161–252 мс). Тайминги совпали с моделью. Промоут rc.2 → стабильный v1.14.0-lx.7. Детали и поправка по RAM (глобальный пул `buf` держит 63% кучи и переживает Close by design — выигрыш teardown = netstack, заметен при многих нодах) — [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.ru.md).

Детали прогонов — [TEST_PLAN](TEST_PLAN_idle_suspend.ru.md).

## Третий уровень — `lx_idle_teardown` (снос netstack, Tier B)

`Down()` освобождает не всё: recv-воркеры и их буферы освобождены, таймеры молчат, а сетевой стек (~5.9 МБ/устройство, измерено на gVisor) остаётся жить вместе с объектами Device/Peer. Третий порог освобождает и его.

### Отсчёт и дефолт

`lx_idle_teardown` отсчитывается от момента засыпания (перехода в IDLE-ASLEEP), а не от последнего дайла — так порог не зависит от того, каким из двух окон нода уснула, и означает время сна.

Три различимых состояния:

| Значение | Смысл |
|----------|-------|
| отсутствует | наследует `lx_idle_suspend_reachable` (а если и тот не задан — сноса нет) |
| `"0"` | **снос выключен**: ноды остаются просто усыплёнными, пробуждение стоит ~1 RTT вместо пересборки |
| `"5m"` | снос после 5 минут сна |

Пример на клиентских дефолтах (`30s` / `5m` / teardown по умолчанию `5m`): недостижимая нода засыпает через 30 с простоя, ещё через 5 мин сна — сносится. Достижимая: 5 мин простоя → сон → +5 мин → снос.

### Что происходит при сносе

`Teardown` = `device.Down()` (если ещё не) + `device.Close()` + освобождение объекта: `stack.Close()` + `Abort()` cleanup-эндпоинтов + `stack.Wait()`. Уходит netstack, Device, Peer'ы, bind, очереди шифрования — на спящую-снесённую ноду не остаётся ничего, кроме конфига в памяти.

**Объект одноразовый.** `stackDevice.Close` использует `closeOnce` и закрывает каналы `done`/`events` ([stack.go](../../../transport/device/stack.go)) — повторный `Start` на нём невозможен. Поэтому пробуждение = rebuild: создать новый `wireguard.Endpoint` из сохранённых `EndpointOptions` и пройти обе стадии `Start` (включая резолв peer-домена). Отсюда требование: `protocol/wireguard.Endpoint` хранит свои `wireguard.EndpointOptions` (сегодня они живут только внутри `NewEndpoint`).

### Цена и почему она принята

| | Down (уровни 1–2) | Teardown (уровень 3) |
|---|---|---|
| Освобождается | recv-воркеры + буферы, таймеры | **всё**, включая netstack (~5.9 МБ/нода) |
| Пробуждение | `Up()` + handshake ≈ +1 RTT | rebuild device+netstack + резолв + handshake ≈ 0.5–1 с |
| In-flight соединения | приостановлены (гейты не дают уснуть при живом трафике) | **рвутся** (но гейты те же — при живом трафике сноса не будет) |

Решение владельца (2026-07-15): 0.5–1 с на первый запрос после ≥5 мин сна пользователь не замечает; порванное соединение приложение поднимет заново; фича mobile-only, десктопа/роутера не касается. Выигрыш — не только RAM, но и отдаление от потолка `SetMemoryLimit` (LxBox §271): чем меньше живой кучи держат неиспользуемые ноды, тем реже GC-циклы у активных.

**Масштаб выигрыша (замерено на устройстве, [TEST_PLAN §L3 RESULT](TEST_PLAN_idle_suspend.ru.md)).** Уровень 3 освобождает netstack + объекты Device + горутины (проверено — все Device-горутины уходят в 0). Глобальный пул `sing/common/buf` (`GetOutboundBuffer → buf.Get`, [pools.go:113](../../../submodules/wireguard-go/device/pools.go); на линии 1.15 апстрим перестроил буферы в слэбы `packetBuf`, `device/pools.go`, `GetOutboundBuffer` нет) общий на процесс и переживает `Close` by design — на тестовом конфиге он держал 63% кучи (23.4 МБ), поэтому heap до/после сноса 3 нод изменился на 0.4 МБ (36.7→36.3 МБ). Основную RAM даёт уровень 1 (recv-буферы, −134 МБ при 8 нодах), уровень 3 добирает netstack (~5.9 МБ/нода) и заметен только при многих нодах.

### Гейты и инварианты (те же, что у suspend, плюс два)

Решение о сносе принимается в том же тике и под тем же `resumeMu`, после всех гейтов suspend'а:

```
если lx_idle_teardown <= 0: выход
если !idleAsleep || torndown: выход        // сносим только уже спящих, один раз
если SleepSince() < lx_idle_teardown: выход
если torndown.CAS(false→true):
    endpoint.Teardown()                    // Close: netstack освобождён
    log INFO "lx idle: teardown <tag> slept=<...>"
```

Отдельный live-traffic-гейт здесь не нужен (и его нет в коде): узел с живыми потоками не проходит TCP/delta-гейты suspend'а и потому не бывает `idleAsleep`; проснуться, не сняв `idleAsleep` под `resumeMu`, невозможно — значит `idleAsleep=true` в момент решения уже гарантирует отсутствие трафика.

- **`torndown` — отдельный флаг**, не переиспользует `idleAsleep`: снесённая нода остаётся `idleAsleep=true` (она всё ещё «спит по простою»), но требует rebuild вместо `Up()`. Три состояния сна различимы: AWAKE / IDLE-ASLEEP / IDLE-TORNDOWN.
- **Остановленный эндпоинт не сносится**: снос требует `idleAsleep`, а у него этот флаг снят — иначе rebuild на дайле поднял бы то, что остановлено.
- **listen-mode не сносится** — как и не усыпляется (нет пути пробуждения).
- **pause-wake не воскрешает**: транспортный флаг `suspended` остаётся выставленным, а device вообще nil — `onPauseUpdated` не должен на нём падать (nil-guard обязателен).
- **`Close()` эндпоинта** (teardown box'а) поверх уже снесённой ноды — идемпотентен (device уже nil).

### Пробуждение (rebuild-on-dial)

`resumeOnDial` получает третью ветку перед обычным `Resume()`:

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

Обе ветки обращаются с ошибкой одинаково: логируют, возвращают `false` и не трогают флаги, оставляя эндпоинт в том состоянии сна, из которого он не смог выйти. Разница только в откате — torndown-ветке нужен явный `Teardown()` (см. ниже), Resume-ветке нет: провалившийся `Up()` wireguard-go сам откатывает в `deviceStateDown`.

Rebuild синхронный и держит `resumeMu` — параллельные дайлы ждут один rebuild, а не запускают N. Ошибка любого шага (rebuild/Start/PostStart, например резолв peer-домена) → лог + откат `Teardown()` обратно в чисто-снесённое состояние + `false` («WireGuard is not ready yet»); флаги не сбрасываются, следующий дайл повторяет с нуля. Откат обязателен: у tun-девайса events-канал с буфером 1 (одно `EventUp` уже отправлено) — повторный `Start` поверх полусобранного девайса завис бы на этом канале под `resumeMu`, повесив все дайлы. Транспорт дополнительно: `PortAddresses()` отдаёт кэш (L3-слой может спросить у снесённого — nil-паника недопустима), а `Rebuild()` переносит привязанный L3 return-path в новый wrapper (sing-tun про наш цикл не знает и второй раз не attach'ится).

## Отложено (сознательно)

- **A/B-замер батареи** (абсолютный срез снят, парного прогона нет) — см. §«Замер батареи» ниже.

## Замер батареи (batterystats)

Абсолютный срез на целевом устройстве снят, парный A/B (фича off/on) — нет. Ниже — процедура, baseline и границы применимости.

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

> ⚠️ На зарядке Android статистику не копит, и цифры выходят пустыми или неверными. Перед замером проверить `dumpsys battery` → `AC/USB powered: false`.

### Как читать

`UID u0aXXX: <всего>` включает screen — подсветку экрана, пока открыт UI приложения. К стоимости ядра это отношения не имеет. Цена фонового VPN — поле `fgs:` (foreground-service). Работу механизма сна показывают: `wakelock` (тик и таймеры), `Mobile radio AP wakeups` / `WiFi AP wakeups` (пробуждения радио), `WiFi Sleep time %`.

### Baseline (2026-07-15, CPH2411, LxBox v2.15.7 + ядро v1.14.0-lx.7, дефолты 30s/5m/teardown 5m, 3 WG/AWG-эндпоинта)

Окно ~3ч45м аптайма VPN, обычное использование, не на зарядке:

```
UID u0a574: 74.8 mAh  fg: 4.82  bg: 0.00749  fgs: 17.2  cached: 0.00403
  screen=50.6 (10m экрана)      ← не расход ядра
  cpu=16.4 (из них fgs=10.5)
  mobile_radio=4.48 (24m активного радио, 19 AP wakeups)
  wifi=3.31 (WiFi Sleep time 3h44m = 99.5%)
  wakelock=0.000765 (290 мс за 4 часа)
```

Трактовка: фоновый VPN-сервис ≈ 17.2 mAh / 3ч45м ≈ 4.6 mAh/час ≈ 0.13%/час от батареи 3432 mAh (≈3%/сутки). **`wakelock` 290 мс за 4 часа** подтверждает, что тик pause-aware и таймеры спящих нод заглушены; `bg ≈ 0.007 mAh` — это вся фоновая работа вне сервиса.

### Чего этот замер не доказывает

Это абсолютный срез, а не A/B: он показывает, что расход мал, но не измеряет вклад самой фичи. Для дельты нужен парный прогон в идентичных условиях, по 8+ часов каждый, с `--reset` перед каждым: без `lx.wg.idle.suspend` (kill-switch) против включённой лесенки. Сравнивать `fgs:` и `wakelock`, не полное значение (в него влезает экран).

## Отвергнут путь A (keys-safe / reduced-bind wake)

**Решение 2026-07-15 (владелец): закрыт, не «отложен».** Идея: `Device.BindUpdate()` пересобирает сокеты на живом устройстве, не трогая ключи (source-verified: [device.go:507](../../../submodules/wireguard-go/device/device.go) — `closeBindLocked` + `bind.Open`, крипто-состояние не участвует, в конце чистится кэш source-адресов). Значит спящую ноду можно держать с урезанным bind и будить без handshake — сессия цела, «+1 RTT» исчезает, а достижимые ноды можно было бы усыплять агрессивно (секунды вместо минут).

**Почему закрыт** — три независимых довода:

1. **При наших порогах сессия истекает раньше пробуждения.** Сессия WireGuard живёт `RekeyAfterTime = 120s`, после `RejectAfterTime = 180s` невалидна ([device/constants.go:17,22](../../../submodules/wireguard-go/device/constants.go)). Клиентский дефолт reachable-порога — 5 минут, недостижимых — 30 секунд + реальные паузы трафика. То есть к моменту пробуждения сессия почти всегда мертва и handshake нужен в любом случае: путь A не экономит ничего, но держит ~0.5 МБ на спящую ноду (bind жив) вместо нуля у пути B.
2. **Смена сети (Wi-Fi ↔ LTE) — обычное дело на mobile, и она отменяет выигрыш.** Ключи переживают смену интерфейса, но сервер помнит старый endpoint пира. В лучшем случае roaming спасает: первый дата-пакет с нового адреса расшифровывается, сервер обновляет endpoint — wake без handshake состоялся. В худшем — за время сна протух NAT/CGNAT-маппинг, ответ не приходит, и вместо «+1 RTT» получаем таймаут + retransmit, то есть хуже обычного handshake. Для AWG добавляется непроверенный путь: junk/I1-обфускация завязана на handshake-фазу, переезд со старой сессией в проде не валидировался.
3. **Три ловушки реализации** (две проявились в эксперименте «GRO off + batch 8», см. [HISTORY](HISTORY.md)): `Device.BatchSize()` = `max(bind, tun)` → резать надо согласованно bind и TUN, иначе `msgsPool` из 8 буферов получает срез `[:128]` → паника при старте (bind линии 1.14; на линии 1.15 апстрим перестроил буферы, `msgsPool` нет); GRO при batch<128 обязан быть off; всё это — синхронные правки трёх слоёв сабмодуля. Продолжение идеи малой пачки, уже как настройки конфига, — [SPEC 158, часть 2](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md).

**Что должно измениться, чтобы вернуть вопрос:** пороги сна станут заметно короче `RekeyAfterTime` (агрессивная дремота ~30s), и появится жалоба на латентность первого пакета. Тогда путь A — уже не оптимизация RAM, а UX-фича, и потребует: (а) проверку возраста сессии (моложе 120s → keys-safe wake, иначе сразу handshake), (б) fallback по таймауту на протухший NAT-маппинг. Это +2 состояния к машине сна, цена оправдана только измеренной жалобой.

## Принятые издержки

- **Legacy least_test probe-флап.** Активная least_test-группа пробует всех членов каждый `interval` (апстрим-семантика, не трогаем); каждый probe будит усыплённого недостижимого члена (handshake), тик усыпляет обратно через ~порог. При N членах = N handshake'ов за interval, пока группа активна. Экономия recv-буферов между пробами остаётся; радио-цена растёт с N и частотой. Смягчения конфигом: `interval` 15m вместо дефолтных 3m для WG-групп на mobile (см. ТЗ LxBox) либо пул-режим (`balancer`, пробует только пул). Прежнее смягчение `passive_check` удалено 2026-10-07: конфиг с ним не загружается ([SPEC 019](../019-URLTEST/SPEC.ru.md)).
- **`pool_tolerance > 0` пробует всех.** Отбор «лучших по delay» обязан мерить всех кандидатов каждый interval → будит всех спящих вне пула. На mobile предпочитать `pool_tolerance: 0` (first-live) или длинный `interval`.
- **MASQUE + пробы.** Endpoint `masque-client` засыпает по своему таймеру `lx.masque.idle_timeout` (по умолчанию выключен, [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md)) и не участвует в тике SPEC 020; urltest-проба с `interval` короче этого окна не даёт его туннелю уснуть. На mobile ставить `interval` группы > `lx.masque.idle_timeout`.
