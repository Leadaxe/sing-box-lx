# SPEC: 048 — GVISOR_HANDSHAKE_NIL_CRASH

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — гонка в gvisor, корень доказан крашдампом с устройства и воспроизведён прогоном |
| Статус | C (complete) — корень доказан крашдампом и воспроизведён прогоном; guard в форк-сабмодуле, red/green постоянный. Остаток: стенд и field. Линия 1.15 ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)): gVisor снят апстримом вместе с сабмодулем; класс дефекта в `tun.Go` проверен по коду 2026-11-05 — отсутствует: движок (`goEngine`) обрабатывает входящие сегменты на одной горутине (`postMessage`/`run`), состояние хендшейка — поля `GoConn` (`handshakeImage`, `handshakeDeadline`), не отдельный объект, который можно занулить; `GoConn.Close` только постит сообщение движку; `inputSynSent` защищён проверкой `conn.dead \|\| conn.state != goTCPSynSent`. Переносить нечего |

До фикса TCP-соединение, не дошедшее до established, роняло весь процесс nil-pointer
паникой: `handleConnecting` вызывал `ep.h.processSegments()` на endpoint'е,
у которого `h` уже занулён закрывающей стороной. Гейт метода проверял только
состояние endpoint'а, а состояние в этот момент ещё `connecting`.

Фикс — nil-guard на `ep.h` в `handleConnecting`, по образцу уже стоящей там
проверки состояния. Патч в gvisor, то есть третий форк-сабмодуль.

Build-tag: нет (фикс безусловный). Scope: client-only.

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Доказательство](#2-доказательство)
- [3. Требования](#3-требования)
- [4. Критерии приёмки](#4-критерии-приёмки)
- [5. Границы](#5-границы)
- [6. Форма форка и перенос патча](#6-форма-форка-и-перенос-патча)

---

## 1. Проблема

Жалоба (Telegram, 2026-08-03): падение ядра. Крашбандл с устройства,
ядро `1.14.0-lx.19-rc.3`, `go1.26.5, android/arm64`:

```
panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x6e9a22279c]

goroutine 287 [running]:
tcp.(*handshake).processSegments(0x0)          ← receiver == nil
    gvisor/pkg/tcpip/transport/tcp/connect.go:534
tcp.handleConnecting(0x6d7422c708)             ← endpoint НЕ nil
    gvisor/pkg/tcpip/transport/tcp/dispatcher.go:152
tcp.(*processor).start(0x6e8db4dbd8, 0x0?)
    gvisor/pkg/tcpip/transport/tcp/dispatcher.go:314
```

Receiver у `processSegments` нулевой, аргумент `handleConnecting` — нет. То есть
`ep != nil`, но `ep.h == nil`; паника — на разыменовании `h.ep.segmentQueue`
(`connect.go:534`).

### 1.1 Корень: окно между `ep.h = nil` и захватом мьютекса в `Close`

`listenContext.performHandshake`, ветка неудачного рукопожатия
(`accept.go:317-323`):

```go
ep.mu.Lock()
if !ep.EndpointState().connected() {
    ep.stack.Stats().TCP.FailedConnectionAttempts.Increment()
    ep.stats.FailedConnectionAttempts.Increment()
    ep.h = nil        // ← handshake занулён
    ep.mu.Unlock()    // ← мьютекс отпущен
    ep.Close()        // ← Close берёт LockUser заново
```

Между `ep.mu.Unlock()` и захватом мьютекса внутри `Close()` endpoint остаётся в
`StateSynSent`/`StateSynRecv`, то есть `EndpointState().connecting() == true`.
В это окно приходит очередной сегмент по тому же соединению, dispatcher будит
`handleConnecting` — тот проходит свой гейт (`dispatcher.go:150`):

```go
if !ep.EndpointState().connecting() {
    ep.mu.Unlock()
    return
}
if err := ep.h.processSegments(); err != nil {   // ← h уже nil
```

Гейт проверяет состояние, но не проверяет, что `h` ещё жив. Пока `h` зануляется
до `Close()`, эти условия расходятся.

### 1.2 Обе стороны гонки видны в одном дампе

Горутина 103038 держит тот же endpoint `0x6d7422c708`, что и паникующая:

```
goroutine 103038 [sync.Mutex.Lock]:
tcp.(*Endpoint).LockUser(0x6d7422c708)         endpoint.go:689
tcp.(*Endpoint).Close(0x6d7422c708)            endpoint.go:1054
tcp.(*listenContext).performHandshake(...)     accept.go:323
tcp.(*ForwarderRequest).CreateEndpoint(...)    forwarder.go:161
sing-tun.(*gLazyConn).HandshakeContext(...)    stack_gvisor_lazy.go:57
sing-tun.(*gLazyConn).SetReadDeadline(...)     stack_gvisor_lazy.go:137
sing-box/common/sniff.PeekStream(...)          common/sniff/sniff.go:48
route.(*Router).actionSniff(...)               route/route.go:731
route.(*Router).matchRule(...)                 route/route.go:662
protocol/tun.(*Inbound).NewConnectionEx(...)   protocol/tun/inbound.go:564
created by sing-tun.(*TCPForwarder).Forward    stack_gvisor_tcp.go:95
```

Адрес endpoint'а совпадает с аргументом `handleConnecting` в паникующей
горутине 287: закрывающая сторона стоит на `accept.go:323` (`ep.Close()`, строка
сразу за `ep.h = nil`), пока dispatcher обрабатывает сегмент того же соединения.

### 1.3 Почему гонка срабатывает у нас

Баг апстримный и от нашей дельты не зависит, но наш путь расширяет окно:

- **Lazy-режим sing-tun.** `CreateEndpoint` вызывается не в момент SYN, а
  отложенно — из `gLazyConn.SetReadDeadline` (`stack_gvisor_lazy.go:137`),
  то есть уже из роутинг-пайплайна. `performHandshake` блокируется на
  `<-notifyCh` в горутине сниффера, а не в стековой.
- **Сниффинг.** `actionSniff` → `PeekStream` запускает рукопожатие ради
  дедлайна чтения; путь до `Close()` длиннее на весь стек роутера.
- **Условие срабатывания** — TCP, не доходящий до established (сервер молчит,
  RST, таймаут) при продолжающихся ретрансмитах SYN. Дальше — тайминг.

Обстановка в момент краша по остальному дампу: 336 горутин, 156 в
`chan receive`, активные `LocalDNSTransport.Exchange` и `URLTestGroup.loopCheck`
— шли проверки/переподключения, то есть неудачных дозвонов было много.

### 1.4 Зона поражения

`ep.h` разыменовывается в `dispatcher.go` пять раз:

| Строка | Контекст | Под гейтом состояния |
|---|---|---|
| 105 | `ep.h.listenEP` (`deliverAccepted`) | вызывается из `handleConnecting` после `processSegments` |
| 129 | `ep.h.listenEP.waiterQueue.Notify` | то же |
| 152 | `ep.h.processSegments()` | краш здесь |
| 155 | `lEP := ep.h.listenEP` | ветка ошибки того же вызова |
| 165 | `ep.h.listenEP != nil` | после успешного `processSegments` |

Все пять — внутри одного `handleConnecting`, поэтому единственный ранний guard
закрывает их разом; отдельные проверки на каждую строку не нужны.

## 2. Доказательство

- Крашдамп с устройства (`1.14.0-lx.19-rc.3`): `processSegments` с нулевым
  receiver'ом при ненулевом endpoint'е.
- В том же дампе горутина 103038 стоит на `accept.go:323` с тем же адресом
  endpoint'а — обе стороны гонки одновременно.
- Источник зануления единственный: `grep -n "\.h = " pkg/tcpip/transport/tcp/*.go`
  → `accept.go:321`, `accept.go:346`, `connect.go:175`. Первое — ветка провала
  (без синхронного закрытия окна), второе — успех (после него состояние уже
  `connected`, гейт `connecting()` не пускает), третье — создание.
- Гейт `handleConnecting` (`dispatcher.go:150`) проверяет только состояние;
  проверки `ep.h != nil` в файле нет.

### 2.1 Воспроизведение прогоном

Механизм воспроизведён на самой зависимости
(`sagernet/gvisor v0.0.0-20250811.0-sing-box-mod.1`, пин нашего `go.mod`).
Тест ставит endpoint в состояние окна — `StateSynRecv` при `ep.h == nil`,
то есть то, что оставляет за собой `performHandshake` между `ep.mu.Unlock()`
и сменой состояния внутри `Close()` — и зовёт `handleConnecting`, как это
делает `processor.start` по пришедшему сегменту:

```go
ep := &Endpoint{}
ep.state.Store(uint32(StateSynRecv))
ep.h = nil
// предпосылка: EndpointState().connecting() == true
handleConnecting(ep)
```

Состояние проходит гейт `connecting()` без подмен, и управление доходит до
разыменования. Полученный стек совпадает с крашдампом с устройства
построчно:

```
tcp.(*handshake).processSegments(0x0)      ← nil receiver
    connect.go:534
tcp.handleConnecting(0xc0000b9c08)         ← endpoint не nil
    dispatcher.go:152
```

С guard'ом из §3 (вставка сразу за существующей проверкой состояния) тест
зелёный, `pkg/tcpip/...` собирается, новых замечаний `go vet` нет — оба
имеющихся (`fdbased` под build-constraints на darwin, unkeyed fields в
`sack_scoreboard.go`) есть и в нетронутой копии.

Прогон подтвердил и вывод таблицы 1.4: один ранний guard закрывает все пять
разыменований, отдельные проверки на каждую строку не нужны.

## 3. Требования

- Сегмент, пришедший на endpoint с уже занулённым `h`, — тихий no-op под
  разблокированным мьютексом, не паника.
- Guard стоит до первого разыменования `ep.h` в `handleConnecting` и
  закрывает все пять точек из таблицы 1.4.
- Поведение при живом `h` не меняется: рукопожатие обрабатывается как сейчас.
- Патч оформлен как форк-сабмодуль gvisor по схеме `wireguard-go`/`sing-tun`
  (§3.4 конституции): `replace` в `go.mod`, дельта — один файл, встречный
  upstream-бамп зависимости на мерже не принимается вслепую.
- Форк ведётся снапшотом пина, без истории (см. §6): полная история
  `SagerNet/gvisor` — 1.45 ГБ, она не нужна ни для дельты, ни для переноса,
  а в CI клонируется на каждой джобе.

## 4. Критерии приёмки

- ✅ Юнит: `handleConnecting` на endpoint'е с `h == nil` и состоянием
  `StateSynRecv` не паникует. Red/green пройден (§2.1); тест живёт в форке
  постоянно — `handshake_nil_guard_lx_test.go`, рядом с guard'ом.
- ✅ Guard отпускает `ep.mu`: тест проверяет `TryLock` после возврата, иначе
  фикс превратил бы панику в дедлок с закрывающей стороной, стоящей на
  `LockUser` внутри `Close()`.
- ✅ Сборка суперпроекта с полным набором тегов и патчем в пути сборки;
  `route`/`daemon`/`libbox` зелёные; `go mod verify` чист, `tidy` идемпотентен.
- Гоночный тест под `-race`: forwarder + поток TCP-коннектов на молчащий
  адрес, параллельно закрытие — чисто.
- Стенд: нода-«чёрная дыра» (принимает SYN, не отвечает) + поток коротких
  TCP-коннектов через TUN со включённым сниффингом; до фикса — паника,
  после — соединения отваливаются по таймауту. Схема стенда — как в
  [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.ru.md).
- Field: подтверждение от заявителя на сборке с фиксом.

## 5. Границы

- Причина недостижимости узла (DPI silent-drop, мёртвая нода) вне scope:
  ядро обязано переживать любой неудачный дозвон без паники.
- Lazy-режим sing-tun и порядок сниффинга не меняем — они только расширяют окно,
  а не создают баг. Отключение lazy окно сузит, но не закроет.
- Issue апстриму не обещан — политика фичи 004 (пассивные условия снятия).
  Адресат — google/gvisor, а не SagerNet. `go.mod` тянет
  `github.com/sagernet/gvisor`, но это перепаковка без правок кода: `rename-module.sh`
  переименовывает `gvisor.dev/gvisor`, `remove-unused.sh` вырезает лишнее
  (копирайт в файлах — `The gVisor Authors`, Apache 2.0).
  Гонка проверена прямо в `google/gvisor@master`: `dispatcher.go:148-155` и
  `accept.go:320-326` — код совпадает с нашим построчно.
  Условие снятия: апстрим добавляет nil-guard в `handleConnecting` либо
  закрывает окно на стороне `performHandshake` (зануление `h` под тем же
  удержанием мьютекса, что и перевод состояния).
- Ради патча gvisor подключён форк-сабмодулем `submodules/gvisor`; форма форка и
  цена переноса на новый пин — в §6.

## 6. Форма форка и перенос патча

Зависимость `github.com/sagernet/gvisor` — уже форк SagerNet поверх Google
gvisor, и весит 1.45 ГБ против нескольких мегабайт у наших нынешних
сабмодулей. Полный форк утяжелил бы каждый CI-клон, поэтому форк ведётся
снапшотом: репозиторий [Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx)
(публичный, ветка `lx`) содержит содержимое пина одним коммитом без истории,
поверх — наш патч отдельным коммитом.

Объём апстрима — в истории, а не в дереве: рабочая копия пина —
7.3 МБ / 712 файлов, `.git` снапшота — 4.1 МБ, как у существующих сабмодулей. Дельта патча — 12 строк guard'а + 45 строк теста.

Инварианты снапшота:

- **`module github.com/sagernet/gvisor` в `go.mod` не переименовывается** —
  иначе `replace` не сработает и все импорты придётся править.
- **Коммит пина отделён от коммита патча.** Дельта всегда читается одним
  `git show` и переносится копированием, а не разбором истории.
- **Тест едет вместе с guard'ом** (§2.1) — если при переносе патч потеряется,
  тест покраснеет, а не промолчит.

### 6.1 Перенос на новый пин апстрима

Когда апстрим поднимет `sagernet/gvisor` в своём `go.mod`:

1. Влить содержимое нового пина в форк новым снапшот-коммитом.
2. Наложить патч (одна вставка в одну функцию) поверх.
3. Прогнать перенесённый red/green: красный до guard'а, зелёный после.
4. Сдвинуть гитлинк в суперпроекте.

Главный риск — тихий откат патча: встречный
upstream-бамп зависимости на мерже уводит `replace` с нашего форка, и патча
молча не станет (собирается, тесты пакета зелёные, краш возвращается в поле).
Поэтому §3.4 конституции запрещает принимать такой бамп вслепую; третий сабмодуль
попадает в тот же список наравне с `wireguard-go`/`sing-tun`.

### 6.2 Порядок публикации

**Ветка сабмодуля пушится до гитлинка в суперпроекте.** Суперпроект хранит
только SHA; если коммит есть лишь локально, чекаут в CI падает с
`upload-pack: not our ref` — и падают все джобы разом, при внешне исправном
суперпроекте. Чинится пушем ветки сабмодуля и `gh run rerun`, а не
перевыпуском коммитов.

**Релизный тег режется из суперпроекта**, не из каталога сабмодуля: иначе тег
уедет в репозиторий gvisor и релизный workflow молча не стартует. Проверка:
`git rev-parse <tag>^{}` совпадает с HEAD суперпроекта.

### 6.3 Токен не вшивается в URL сабмодуля

Токен в URL сабмодуля (`https://x-access-token:$(gh auth token)@github.com/...`)
остаётся плейнтекстом в трёх местах после одного вызова, поэтому подставлять его
нельзя. Повод так сделать даёт голый HTTPS к GitHub: в этой среде он периодически
рвётся (`Recv failure: Connection reset by peer`).

| Файл | Как попадает |
|---|---|
| `.gitmodules` | `git submodule add` пишет туда использованный URL, а файл коммитится и уезжает в публичный репозиторий |
| `.git/config` | запись о сабмодуле в суперпроекте |
| `.git/modules/submodules/<name>/config` | git копирует URL во вложенный конфиг сабмодуля |

Первый — утечка секрета в историю. Второй и третий не версионируются, но
токен остаётся на диске в открытом виде и подставляется в каждый fetch/push.
Третий легко пропустить: сабмодули лежат на уровень глубже, чем
`.git/modules/*/config`, поэтому скан по этому шаблону их не видит.

Доступ настраивается один раз, вне URL: credential helper
(`gh auth setup-git`) или SSH-remote. Тогда `git submodule add` получает
чистый `https://github.com/...`, и вычищать потом нечего.

Если inline-токен был использован, вычистить все три места:

```bash
git config -f .gitmodules submodule.submodules/<name>.url https://github.com/<owner>/<repo>
git add .gitmodules   # submodule add успевает застейджить грязную версию раньше правки
git config submodule.submodules/<name>.url https://github.com/<owner>/<repo>.git
git -C submodules/<name> remote set-url origin https://github.com/<owner>/<repo>.git
```

Проверка (шаблон покрывает оба уровня `modules`):

```bash
grep -n "x-access-token\|gho_\|ghp_" .git/config .git/modules/*/config .git/modules/submodules/*/config
```

Попавший в файлы токен считается скомпрометированным и отзывается на стороне
GitHub — чистка файлов этого не заменяет.
