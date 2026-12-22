# HISTORY — SPEC 073 CHAIN

Текущее состояние — [SPEC.md](SPEC.md). Здесь — полные тексты задач, из которых она собрана, новые сверху.

До 2026-12-08 каждая правка области шла своей задачей; владелец решил собрать их в одну под номером первой (073). Тексты задач 075, 165 и прежний текст самой 073 перенесены сюда записями с якорем `task-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «165 §3» находят место внутри записи. Шапки записей (тип, статус) — как были на 2026-12-08. Каталогов 075, 165 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.md).

| Запись | Прежнее имя | Статус | Заголовок |
|---|---|---|---|
| [165](#task-165) | `CHAIN_DETOUR_REWRITE` | D | Цепочка как перезапись `detour`, общий `lx.detour`, итоговый конфиг узла |
| [075](#task-075) | `CHAIN_POSITION_TOGGLE` | D | Chain position toggle: runtime enable/disable of chain hops |
| [073](#task-073) | `CHAIN_OUTBOUND` | D | Outbound `chain`: виртуальная цепочка из групп и узлов |


## 2026-12-22 — путь соединения через хопы и запись выключенных позиций

Находки инспекции кода, обе подтверждены тестом, который падал до правки.

- **Путь соединения для маршрута на узел позиции.** Было: трекер брал у хопа первую зависимость, то
  есть узел позиции, даже когда позиция выключена или на ней `direct`. Соединение показывалось идущим
  через выключенный узел либо выходящим напрямую, хотя шло через хоп ниже. Из вложенной группы
  показывался первый участник, а не выбранный. Стало: хоп сам отвечает, куда ведёт
  (`adapter.ChainHopRouter`), по тому же условию, что и дозвон; группа раскрывается по выбору на любой
  глубине. Трафик шёл верно и раньше, менялся только показ. Тесты — `TestDetourPath*`
  (`protocol/chain/detour_path_lx_test.go`): каждый сверяет показанный путь с настоящим дозвоном.
- **Два одновременных переключения.** Было: `SetPositionEnabled` менял флаг, читал набор и писал его в
  кеш без общего замка; из двух параллельных вызовов в кеше мог остаться набор без одной позиции, и
  после перезапуска она включалась сама. Стало: всё под `toggleAccess`. Это отдельный замок, а не
  `access`: `access` берёт каждый дозвон, а запись идёт на диск. Тест — `TestHopToggleConcurrentPersistence`.
- **Сценарий Т13** в ALGORITHM показывал путь маршрута на группу, а называл его путём цепочки;
  записаны оба.

---

<a id="task-165"></a>

## 165 — Цепочка как перезапись `detour`, общий `lx.detour`, итоговый конфиг узла

Бывшая задача `SPECS/TASKS/165-CHAIN_DETOUR_REWRITE`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (refactor) + B (bug) — переделка механизма цепочки, переезд `strip` и `mtu_align` в общий блок, новые ручки наблюдаемости |
| Статус | D (done) — влита в `lx` 2026-11-26 (мерж `afb5959ce`), в релизах с `v1.14.4-lx.37`; юниты затронутых пакетов, `lx-test/chain` и стенд критерия 1 (`TestChainGroupMeasuresChainPathКритерий1`, живой WireGuard) зелёные; L×Box пишет новые ключи `lx.detour`; полевой проверки в записях нет. Статус поправлен 2026-12-08: шапка отставала от `lx` |
| Ветка | `lx` |
| Build-tag | `with_lx_chain` (цепочка) · `with_lx_command` (ручки конфига) |
| Источник | [LxBox#233](https://github.com/Leadaxe/LxBox/issues/233); обсуждение с владельцем 2026-11-25/26 |
| Ревизия задач | [073](#task-073) (механизм звеньев уходит) · [075](#task-075) (выключение позиции переезжает в хоп, `GetChainCloneConfig` удаляется) · [120](../120-MTU_ALIGN/HISTORY.md#task-120) / [144](../120-MTU_ALIGN/HISTORY.md#task-144) (`lx.mtu_align` переезжает в `lx.detour.mtu_align`) · [037](../037-RUNNING_CONFIG_RPC/SPEC.md) (рядом с `GetRunningConfig` встают две ручки) |

Правила, инварианты и сценарии — в [ALGORITHM.md](ALGORITHM.md), он источник истины.
Здесь — проблема, что меняется и критерии приёмки.

### §1. Проблема

Цепочка на позиции ≥ 1 создаёт копию выбранного узла с `detour` через позицию ниже,
а оригинал остаётся жить со своим `detour`. У узла два экземпляра на двух путях.

В LxBox#233 это сломало WireGuard: группа `o-proton` на позиции 1 цепочки
`c-proton = [o-direct, o-proton]` проверяет своих членов, то есть оригиналы через
`o-ru`. Проверки держат живой сессию оригинала, копия в цепочке с тем же ключом не
проходит handshake, соединения через цепочку падают по таймауту, а группа остаётся
зелёной, потому что меряет не тот путь. Ручная диагностика из UI тоже ходит через
оригинал.

Для stateless-узлов то же раздвоение тише: группа на позиции ранжирует узлы по пути,
по которому трафик не идёт, а штрафы и sticky делятся между двумя ролями узла.

### §2. Что меняется

1. **Цепочка перехватывает `detour`.** Каждому узлу, до которого цепочка доходит на
   позиции ≥ 1 (включая всех членов групп любой вложенности, выбранных и нет), при
   загрузке конфига ставится `detour` на хоп позиции ниже. Собственный `detour` узла
   перекрывается. Копий нет: у узла один экземпляр и один путь.
2. **Хоп — внутренний исходящий `chain-hop`** с тегом `<цепочка>#<i>`. Его вставляет
   перезапись в общий список исходящих. В пользовательском конфиге тип запрещён.
3. **Колец нет.** Кольцо после перезаписи — обычный цикл `detour`; его ловит апстримная
   проверка порядка запуска (`circular outbound dependency`, с тегами хопов). Ядро само
   проверяет только конфликт перезаписи: узел или группа в двух цепочках или на двух
   позициях ≥ 1 одной цепочки, повтор тега (ALGORITHM К1).
4. **`strip` уходит из цепочки в `lx.detour.strip`** и действует на любой узел с
   `detour`: на каждом рукопожатии, если под соединением нет настоящего сокета ядра,
   включённые фильтры не дают узлу применить механизм. Фильтры: разрез ClientHello (в
   туннеле стоит 0,5–1,5 с на рукопожатие), `tls.spoof`, kTLS и движок `apple` (без
   сокета ядра роняют рукопожатие). Решение `sniff_guard` сильнее фильтра. uTLS и оба
   padding из каталога убраны.
5. **`lx.mtu_align` переезжает в `lx.detour.mtu_align`.** Исключения у обоих механизмов
   общие: `lx.detour.except_outbounds`.
6. **Ручки конфига:** `GetRunningConfig` (как есть), новые `GetEffectiveConfig` и
   `GetOutboundConfig(tag)` с `original` / `effective` / `changes`.
   `GetChainCloneConfig` удаляется.

#### §2.1. Блок `lx.detour`

```json
"lx": {
  "detour": {
    "mtu_align": "clamp",
    "strip": {
      "filters": {
        "tls": { "fragment": true, "spoof": true, "kernel": true, "engine": true }
      }
    },
    "except_outbounds": ["foreign-node"]
  }
}
```

По умолчанию — `"detour": true`: ключа нет — то же, что `true`.

| Запись | `mtu_align` | `strip` |
|--------|-------------|---------|
| ключа `detour` нет / `true` | `clamp` | каталог ядра: все четыре фильтра |
| `"detour": false` | `off` | выключен — поведение апстрима |
| объект | что написано; без ключа — `clamp` | что написано; без ключа — каталог ядра |

`strip` и `filters` принимают `true` / `false` / объект. Объект — полное перетирание:
не указанный фильтр выключен. Неизвестный ключ на любом уровне, неизвестный тег в
`except_outbounds` — ошибки при старте с полным путём ключа. `lx.mtu_align`,
`strip_evasion` и `strip` в конфиге цепочки — ошибки при старте с указанием нового
места; `idle_timeout` цепочки — ошибка с текстом, что звеньев больше нет.

#### §2.2. Ручка `GetOutboundConfig(tag)`

```json
{
  "tag": "NL-FREE#114",
  "original":  { "type": "wireguard", "tag": "NL-FREE#114", "detour": "o-ru" },
  "effective": { "type": "wireguard", "tag": "NL-FREE#114", "detour": "c-proton#0" },
  "changes": [
    { "field": "detour", "from": "o-ru", "to": "c-proton#0",
      "by": { "type": "chain", "chain": "c-proton", "position": 1 } }
  ]
}
```

Принимает теги исходящих, endpoint'ов, хопов и групп. У хопа нет `original` и `changes`.
Конфиг с комментариями (маркеры лаунчера `/** @ParserSTART */`, `//`) разбирается так же,
как на старте ядра; неразобранный снимок стоит только `original`, вызов не падает.
`by.type` — закрытый список: `chain`, `chain_rewrite`, `lx.detour` (поля, которые апстрим под `detour` не применяет, ALGORITHM Д1), `mtu_align`.

#### §2.3. Фильтры `strip`

| Фильтр | Что не применяется без сокета ядра | Почему |
|--------|------------------------------------|--------|
| `tls.fragment` | разрез ClientHello на пакеты из конфига узла; `record_fragment` не трогается | без сокета ядра разрез не может дождаться подтверждения кусков и спит 500 мс между ними |
| `tls.spoof` | поддельный ClientHello сырым TCP-пакетом | через ws, grpc, xhttp, httpupgrade, mux, QUIC, WireGuard роняет каждое рукопожатие; через vless/trojan поверх TLS вбрасывает обманку в поток релея |
| `tls.kernel` | kTLS (`kernel_tx`, `kernel_rx`) | роняет каждое рукопожатие |
| `tls.engine` | `apple` заменяется на `go`; отпечаток меняется на отпечаток Go | системный TLS macOS/iOS требует сокет и роняет рукопожатие |

На участке от релея до сервера ни у одного из механизмов пользы, которую снимал бы
фильтр, нет: релей пересылает только настоящие байты. В лог — одна строка на снятое.

#### §2.4. Что под `detour` уже работает и не меняется

- **Сетевые опции узла.** Апстрим при заданном `detour` не строит собственный dialer
  узла, поэтому `tcp_fast_open`, `tcp_multi_path`, keepalive, `bind_interface`,
  `routing_mark`, `reuse_addr`, `udp_fragment`, `connect_timeout`, `netns`,
  `protect_path` молча не применяются, а параллельный дозвон по адресам выключен. После
  перехвата это касается и узлов на позициях ≥ 1; `GetOutboundConfig` показывает такие
  поля в `changes` с `by.type: lx.detour` (ALGORITHM Д1). Фиксированный локальный порт — ошибка
  загрузки (К5). Решения владельца 2026-11-26.
- **QUIC поверх туннеля.** `initial_packet_size` и выключение PMTUD для узлов над
  IP-туннелем выставляет выравнивание MTU (`lx.detour.mtu_align`, бывший
  `lx.mtu_align`, задачи 120/144); датаграммы больше, чем пропускает потоковый
  `detour`, усекаются (задача 150). Хопы цепочки входят в тот же граф `detour`.
- **`sniff_guard`.** Защита от сниффинга на релее уже решает по пути соединения
  (сокет ядра или носитель) и сильнее фильтра `strip`: фильтр не отменяет форму
  рукопожатия, выбранную guard'ом. Граф носителей guard строит по `detour` из опций,
  поэтому перезапись цепочек идёт до его сборки.
- **Отклонено при разборе** как не имеющее цены в туннеле или как договор с сервером:
  мусорные пакеты AWG, паузы padding в VLESS-шифровании, `record_fragment`, padding
  anytls и мультиплексора, смена портов hysteria2, keepalive транспортов, `flow`,
  `obfs`, ECH, REALITY, параметры заголовков AWG.

### §3. Что уходит из кода

- механизм звеньев: создание на лету, учёт соединений, вытеснение по `idle_timeout`,
  прогрев позиций, ошибки прогрева;
- своя MTU-логика цепочки (её покрывает общее выравнивание по `detour`);
- подмена выбранного узла его звеном в пяти точках дозвона групп, из них две — lx-вставки
  в апстримном селекторе; запись носителя соединения в этих точках остаётся;
- метка цепочки в контексте дозвона — кроме одного: хоп позиции ≥ 1 кладёт в контекст
  «`direct` = хоп ниже», и точки выбора групп подменяют выбранный `direct` этим хопом
  (ALGORITHM Х8, решение владельца 2026-11-26);
- отдельный обход WG-звеньев в роутере (смена сети, доступность);
- `GetChainCloneConfig` в protobuf, демоне и `libbox`.

### §4. Критерии приёмки

1. Конфиг LxBox#233 на стенде: группа на позиции 1 меряет путь через позицию 0; мёртвый
   по этому пути узел выводится из пула; сессия WG одна.
2. Каждое правило ALGORITHM.md покрыто тестом с номером правила в имени.
3. Для каждого узла каждого тестового конфига `changes`, применённые к `original`,
   дают `effective`.
4. Сборка под `LX_TAGS` и без тегов; тесты затронутых пакетов зелёные; стенд цепочки
   `lx-test/chain` зелёный.
5. FEATURE 015 переписана под новую модель; FEATURE 004 и задачи 073/075/120/144
   ссылаются на эту задачу там, где их поведение изменилось; модель звеньев и причина
   отказа от неё — в HISTORY.md задачи 073.
6. После релиза в LxBox и singbox-launcher заводится по issue на бамп пина с
   инструкцией, что поменялось (§5). Сами клиенты правят генераторы и документацию
   вместе с бампом; ядро в их репозитории не коммитит.

### §5. Что донести клиентам

Текст для issue в LxBox и singbox-launcher после релиза:

- **Ошибки загрузки, которые надо убрать из генераторов:** `strip_evasion`, `strip` и
  `idle_timeout` в конфиге цепочки; `lx.mtu_align` (переехал в `lx.detour.mtu_align`,
  `except` → `lx.detour.except_outbounds`). Лаунчер сейчас пишет `idle_timeout` цепочки
  из редактора цепочки.
- **Поведение по умолчанию:** без ключа `lx.detour` ядро снимает фильтры `strip` с любого
  узла, чьё соединение пришло из туннеля, а не только со звеньев цепочек. Чтобы вернуть
  поведение апстрима — `"detour": false`.
- **Новая ошибка загрузки у узлов на позициях ≥ 1:** фиксированный локальный порт
  (WireGuard `listen_port`, Tailscale `listen_port` / `relay_server_port`, OpenConnect
  `dtls_local_port`). Поля сокета, которые апстрим под `detour` тихо не применяет
  (`bind_interface`, `routing_mark`, `tcp_fast_open` и др., ALGORITHM Д1), ошибкой не
  становятся: у любого узла с `detour` они видны в `changes` с `by.type: lx.detour`.
- **Поведение:** узлы на позициях ≥ 1 цепочки ходят путём цепочки везде, включая прямые
  маршруты и ручную диагностику; собственный `detour` такого узла перекрывается.
- **Колец и конфликтов нет:** клиент не собирает их сам. Ядро отвечает техническими
  ошибками: апстримной `circular outbound dependency` с тегами хопов `<цепочка>#<i>`
  (`[A, Dir{A, X}]` — кольцо) и ошибкой конфликта перезаписи «`<тег>` is needed on chain
  … and on chain …» (узел или Направление в двух цепочках, на двух позициях ≥ 1 одной
  цепочки, повтор тега). Генератор: для верхней позиции — копия Направления без узлов,
  стоящих ниже; узел или Направление в двух цепочках — копии под своими тегами
  (WireGuard — разные ключи).
- **Списки исходящих:** появляются хопы типа `chain-hop` с тегами `<цепочка>#<i>`;
  UI скрывает их по типу.
- **Ручки:** `GetChainCloneConfig` и `GetChains` удалены; новые `GetEffectiveConfig`,
  `GetOutboundConfig(tag)` (JSON-объект `tag` / `original` / `effective` / `changes`) и
  `GetChainStatus(tag)`; в позиции статуса нет полей звеньев (`clone`, `clonesCreated`,
  `clonesEvicted`, `liveClones`). `SetChainPositionEnabled` больше не отдаёт `warmupError`,
  в `libbox` возвращает только ошибку.
- **Документация LxBox:** `docs/KERNEL.md`, FEATURE 006 (обе языковые версии).

<a id="task-165-history"></a>

### Хронология (бывший HISTORY.md задачи)

#### 2026-11-30 — `GetOutboundConfig` и конфиг с комментариями

Поле: лаунчер на удалённой машине, ядро `v1.14.4-lx.39`, конфиг с маркерами
`/** ＠ParserSTART */`. Ответ `GetOutboundConfig` —
`Internal: decode config snapshot: invalid character '/'`.

Причина: снимок `GetRunningConfig` кодируется JSON-кодером sing, а тот переносит
комментарии исходного конфига в вывод. `findConfigNode` разбирал снимок стандартным
`encoding/json`, который комментариев не знает. В L×Box конфиги без комментариев, там
не воспроизводилось.

Исправление (Н3): снимок разбирается декодером sing, как конфиг на старте; ошибка
разбора `original` больше не роняет вызов. Тем же классом молча не срабатывало
определение мультиплексных узлов в тесте соединения (SPEC 139) — разбор там переведён
на тот же декодер. Тесты: `daemon/outbound_config_comments_lx_test.go`, красные на
старом коде с ошибкой поля.

---

<a id="task-075"></a>

## 075 — Chain position toggle: runtime enable/disable of chain hops

Бывшая задача `SPECS/TASKS/075-CHAIN_POSITION_TOGGLE`; разделы сохранили её нумерацию.

| Field | Value |
|-------|-------|
| Type | F (feature) — runtime control surface over the `chain` outbound (SPEC 073), owner request 2026-08-25 |
| Status | D (done) — core + RPC + libbox + unit tests green; no field run, in the field since `v1.14.0-lx.28-rc.4` with no reports, closed by the owner on 2026-09-24 |
| Changed | [165](#task-165) (2026-11-26): there are no links to warm up — `warmupError` is gone from the response, `GetChainCloneConfig` is removed (`GetOutboundConfig(tag)` replaces it), the toggle lives in the hops and also cuts the sockets the nodes above keep through them |
| Branch | `lx` |
| Build-tag | `with_lx_chain` (core) · `with_lx_command` (RPC surface) |
| Related | [[SPECS/TASKS/073-CHAIN_OUTBOUND]] (the chain itself; hop-tag contract untouched) · [[SPECS/TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION]] / [[SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS]] (the gRPC plane the new methods live on) · [[SPECS/TASKS/037-RUNNING_CONFIG_RPC]] (serialization model reused by the clone-config snapshot) |

### §0. TL;DR

Every chain position gets an independent runtime on/off switch, controlled over
the lx gRPC plane (`SetChainPositionEnabled`). A disabled position ≥ 1 becomes a
passthrough to the previous hop (the mechanism `direct` transparency already
uses); a disabled position 0 makes hop 0 dial the real network through a plain
direct dialer. Any combination is valid — with everything disabled the chain
degenerates into `direct`. The disabled set persists in the cache-file (keyed by
position tags, like a selector's `selected`). Existing connections are
interrupted on every toggle following the selector model: a new
`interrupt_exist_connections` chain option gates whether external (user)
connections are ripped too. Enabling a position actively warms its link (clone)
when the position's choice is deterministic; a warm-up failure does NOT roll the
flag back — it is reported in the RPC response (`warmupError`) and in
`GetChains`. Diagnostics: `ChainPosition.disabled` in `GetChains` (positions are
always listed, disabled ones included), and a new `GetChainCloneConfig` RPC
returns the effective post-transform JSON of a live link (strip/rewrite/MTU/
detour applied) — snapshotted at clone creation, RunningConfig-style.

### §1. Problem

SPEC 073 shipped the chain as a static packet-order list of positions. The only
runtime path control is switching a selector inside a position; turning a hop
*off* requires either a config edit + reload or a `[node, direct]` selector
wrapper around every position. The owner wants first-class toggles: any hop —
including the entry — can be excluded from the path at runtime from the UI,
with the state surviving restarts and with full visibility of what is disabled.

### §2. Semantics

1. **Positions toggle independently.** `SetChainPositionEnabled(chain, index,
   enabled)`; index is packet order, `0` = entry.
2. **Disabled position ≥ 1** — dials go straight to hop `i−1`. The group at the
   position is not consulted; no clone is created or picked.
3. **Disabled position 0** — hop 0 dials the destination over the real network
   via a default direct dialer (interface binding / routing marks apply, like
   the `direct` outbound with empty dial options). Clones above keep their
   `detour` on the *hop tag*, so nothing is rebuilt.
4. **Any combination is valid.** All positions disabled = the chain behaves as
   `direct`. There is no "at least one enabled" invariant.
5. **Persistence** — the set of disabled position *tags* is stored in the
   cache-file per chain tag (lx bucket `chain_disabled_lx`). Tags, not indices:
   a config edit that reorders positions keeps the right hops disabled; a
   stored tag that left the chain is ignored. No cache-file service in the
   config → the toggle state is ephemeral, mirroring selector `selected`.
6. **Existing connections** — every effective toggle (both directions) calls
   `interruptGroup.Interrupt(interrupt_exist_connections)` on the chain's
   top-level connections, exactly like a selector switch. With the flag unset
   (default), external/user connections survive on the old path; the retired
   clone is picked up by the normal idle eviction once its connections drain.
   Clones are never force-closed by the toggle.
7. **Warm-up on enable** — for a position ≥ 1 whose choice is deterministic
   (leaf, or selector chain via `Now()`), the link is created immediately,
   reusing the SPEC 073 preload logic. urltest positions and
   `direct`/`block` leaves stay lazy. Warm-up failure does not roll back the
   flag: the toggle expresses user intent, node health is reported separately —
   in the RPC response (`warmupError`) and via hop `errors`/`lastError` in
   `GetChains`.
8. **Startup** — the disabled set is loaded and applied after position resolve
   and before preload; preload skips disabled positions.
9. **Observability** — `ChainStatus.Positions[i].Disabled`; `ChainPath()` skips
   disabled positions (an all-disabled chain yields an empty path); Clash API
   `chain` object inherits the field via JSON.

### §3. Config contract

```json
{
  "type": "chain",
  "tag": "chain-2",
  "outbounds": ["entry", "middle", "exit"],
  "interrupt_exist_connections": false
}
```

One new option: `interrupt_exist_connections` (default `false`), selector
semantics — internal connections are always interrupted on a toggle, external
ones only when the flag is set.

### §4. RPC contract (`daemon.StartedService`, lx block)

```proto
rpc SetChainPositionEnabled(SetChainPositionEnabledRequest) returns (SetChainPositionEnabledResponse) {}
rpc GetChainCloneConfig(GetChainCloneConfigRequest) returns (RunningConfig) {}

message SetChainPositionEnabledRequest {
  string chainTag = 1;
  int32 position = 2;   // packet order, 0 = entry
  bool enabled = 3;
}
message SetChainPositionEnabledResponse {
  string warmupError = 1;  // "" = ok or warm-up not applicable
}
message GetChainCloneConfigRequest {
  string chainTag = 1;
  int32 position = 2;
}
// ChainPosition (SPEC 073) gains:
//   bool disabled = 7;
```

Status errors are reserved for genuine call failures: `NotFound` (no such
chain / no live clone at the position), `InvalidArgument` (index out of range),
`FailedPrecondition` (service not started), `Unimplemented` (stub build). A
warm-up failure is data, not a status error — the flag HAS been applied.

`GetChainCloneConfig.content` is the effective options JSON of the live link at
the position's currently resolved leaf: `{type, tag, …options}` after
strip → rewrite → MTU → detour. Snapshotted once at clone creation
(RunningConfig model, SPEC 037): a re-marshal of the parsed struct, compare
semantically, not textually. Secrets appear as-is — this mTLS plane already
serves the full config via `GetRunningConfig`.

### §5. Implementation map

- `adapter/chain_lx.go` — `ChainController` (toggle + clone-config accessors),
  `ChainDisabledStore` (cache-file extension contract),
  `ChainPositionStatus.Disabled`.
- `option/chain_lx.go` — `interrupt_exist_connections`.
- `experimental/cachefile/chain_lx.go` — `chain_disabled_lx` bucket (JSON array
  of tags per chain tag); bucket registered in `bucketNameList`.
- `protocol/chain/chain.go` — disabled flags, interrupt group + connection
  handlers (external-connection marking, selector model), direct fallback
  dialer for hop 0, `SetPositionEnabled` (persist → interrupt → warm-up),
  `CloneConfigJSON`, load-at-start, preload/ChainPath/ChainStatus awareness.
- `protocol/chain/hop.go` — disabled short-circuits in `DialContext` /
  `ListenPacket` / `ResolveLeaf`.
- `protocol/chain/clone.go` — effective-config snapshot at creation.
- `daemon/started_service.proto` + regenerated pb — messages/RPCs above.
- `daemon/started_service_chain_lx.go` (+ `_stub.go`) — handlers.
- `experimental/libbox/command_client_chain_lx.go` — `ChainPosition.Disabled`,
  `SetChainPositionEnabled` (object result — SPEC 037 gomobile rule),
  `GetChainCloneConfig`.

### §6. Invariants

- The `<chain>#<i>` hop-tag contract (SPEC 073) is untouched. Probing a hop
  whose position is disabled measures the path *without* it — clients must
  render the disabled state alongside probe results.
- The toggle never mutates config, never rebuilds clones of other positions,
  and never force-closes a clone; resource release rides the existing eviction.
- MTU of clones above a disabled tunnel hop stays computed for the full chain —
  conservative, correct, slightly suboptimal until the clone is next rebuilt.

### §7. Testing

Unit (`protocol/chain`, fake nodes, no network): disable middle / entry / all
(direct degeneration), re-enable with warm-up, disabled position skipped by
preload and `ChainPath`, persistence round-trip through a fake
`ChainDisabledStore`, interrupt on toggle honoring the external flag,
`ChainStatus.Disabled`, `CloneConfigJSON` content. Acceptance: existing
`lx-test/chain` stand still green; field run on live WG links — pending.

---

<a id="task-073"></a>

## 073 — Outbound `chain`: виртуальная цепочка из групп и узлов

Бывшая задача `SPECS/TASKS/073-CHAIN_OUTBOUND`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — клиентский outbound (CONSTITUTION §3.1 а1–а3: запрос владельца; в нашем канале многохоп только ручным `detour` без групп; своя реализация дешевле, чем тащить чужую — см. §8 ребейз-цены) |
| Статус | D (done) — код, юниты (`protocol/chain`) и приёмочный стенд на живых shadowsocks-хопах (`lx-test/chain`) зелёные 2026-08-22; WG-звенья на устройстве не гонялись; в поле с `v1.14.0-lx.27-rc.5` без жалоб, закрыта владельцем 2026-09-24 |
| Изменено | [165](#task-165) (2026-11-26): механизм звеньев заменён перезаписью `detour` при загрузке конфига; `idle_timeout`, `strip_evasion`, `strip` — ошибки загрузки, снятие приёмов — `lx.detour.strip`. Модель звеньев и причина отказа — [HISTORY.md](#task-073-history). Разделы ниже описывают прежнюю модель |
| Ветка | `lx` |
| Build-tag | `with_lx_chain` (ядро) · `with_lx_command` (выдача состояния в UI, §3.6) |
| Связанные | [[SPECS/TASKS/017-CONNECTION_DETOUR]] (`detourList` — сюда ложится путь цепочки) · [[SPECS/TASKS/019-URLTEST]] / [[SPECS/TASKS/019-URLTEST]] (логика групп, которую цепочка НЕ дублирует; точка хука — в том числе fallback-дайл) · [[SPECS/TASKS/020-MULTI_WG_IDLE_SUSPEND]] (звенья-endpoint'ы обязаны спать и закрываться вместе со всеми) · [[SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT]] (вложенные туннели через `detour` — звенья наследуют) · [[SPECS/TASKS/029-ENDPOINT_DETOUR_START_ORDER]] (резолв `detour` звена за барьером старта) · [[SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR]] (`record_fragment` под `detour` — звенья его получают, `strip` не снимает) · [[SPECS/TASKS/030-FAST_BOX_SHUTDOWN]] (пауза/закрытие endpoint'ов — звенья в том же обходе) · [[SPECS/TASKS/120-MTU_ALIGN]] / [[SPECS/TASKS/120-MTU_ALIGN]] (правило MTU §3.5 переехало в общий пакет `common/lxmtu`; линия от [[SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT]]; не путать с [[SPECS/TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM]] — приём через потоковый `detour`) |

### §0. TL;DR

Новый outbound `chain` с упорядоченным списком позиций `outbounds` (порядок
пакета: `[0]` — вход, последний — выход). Любая позиция — узел, endpoint или
группа. Группы **не копируются**: цепочка зовёт `DialContext` оригинальной
группы, а в пяти точках, где группа дозванивается до выбранного узла, один хук
подменяет узел на его **звено** — рантайм-экземпляр «узел через предыдущую
позицию», созданный штатным реестром из копии опций узла с `detour` на
внутренний тег предыдущей позиции. Звенья ленивые (по факту выбора, плюс прогрев
детерминированных позиций), с одним тегом с оригиналом, удаляются по простою
при нуле соединений. `direct` на позиции ≥ 1 прозрачен (выключатель хопа),
`block` терминален. Звено = оригинал − `strip` + `rewrite`, MTU понижен на
точные накладные IP-туннелей под ним. Путь соединения — в `detourList`;
состояние цепочки — в lx RPC и Clash API; задержка по слоям — URLTest по
внутренним тегам `<tag>#i`.

---

### §1. Проблема

1. **Многохоп без дублирования конфига.** Сегодня `exit.detour = entry` зашивает
   связь в узел: тот же узел в другой комбинации = вторая копия в конфиге.
2. **Группа не может быть звеном.** `detour` на `selector` переадресует один
   узел; «узел X через *выбираемый* вход» или «выбираемый выход через X» —
   невозможно без копии каждого участника группы с нужным `detour`.
3. **Управление путём на лету.** Хочется переключать любой хоп (в том числе
   выключать его) из UI, не трогая конфиг и не перезапуская ядро.
4. **Stateful-транспорты.** WG-endpoint, hy2/tuic, mux, grpc/xhttp держат
   **одно** соединение к серверу на весь экземпляр. «Через какой путь поднят
   туннель» — свойство экземпляра, не вызова: один `warp-exit` не может
   одновременно ездить через `node1` для цепочки и напрямую для обычного
   маршрута. Отсюда — рантайм-экземпляр на пару (узел, позиция) как
   семантическая необходимость, а не способ обойти ограничение.

### §2. Контракт конфига

```json
{
  "type": "chain",
  "tag": "virtualisation",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],
  "idle_timeout": "5m",
  "strip_evasion": true,
  "strip": { "multiplex.padding": false, "tls.utls": true },
  "rewrite": { "wireguard": { "mtu": 1200 }, "vless": { "tls": { "fragment": false } } }
}
```

| Ключ | Тип | Дефолт | Семантика |
|------|-----|--------|-----------|
| `outbounds` | `[]string`, ≥ 2, теги различны | обязательное | Позиции в порядке пакета. Любая — узел / endpoint / группа любой вложенности. Позиция 0: любой тип, в т.ч. другой `chain`; позиции ≥ 1: узел с dial-полями, `direct`, `block`, группа из таких. Повтор тега — ошибка конструктора (`duplicate outbound in chain`); один узел на нескольких позициях объявляется отдельным тегом на каждую (учётные данные могут совпадать), звено ключуется парой (позиция, узел) |
| `idle_timeout` | `Duration` | `5m` | Простой, после которого звено без соединений удаляется; `0` — жить до `Close` |
| `strip_evasion` | `bool` | `true` | Применять каталог `strip` по умолчанию к звеньям (позиции ≥ 1) |
| `strip` | `map[string]bool` | `{}` | Патч каталога: `false` — оставить, `true` — снимать дополнительно. Неизвестный ключ — ошибка старта |
| `rewrite` | `map[type]json` | `{}` | Merge-patch (RFC 7396) поверх опций узла данного типа; звенья позиций ≥ 1 |

Три формы, которые обязаны работать одинаково (и любой длины ≥ 2):

```
["selector-in", "selector-mid", "selector-exit"]   // все группы
["node-in",     "node-mid",     "node-exit"]       // все узлы
["node-in",     "selector-mid", "node-exit"]       // смешанно
```

### §3. Семантика

#### §3.1. Термины и инварианты

- **Позиция i** — `outbounds[i]`; **цель позиции** — оригинальный outbound по
  тегу (узел, endpoint или группа).
- **Хоп i** — внутренняя обёртка позиции с тегом `<chain>#<i>`; существует для
  каждой позиции. Хоп — единственная сущность, адресуемая по тегу (как цель
  `detour` звеньев и как цель URLTest-по-префиксу).
- **Звено (clone)** — рантайм-экземпляр узла L для позиции i ≥ 1, созданный
  штатным реестром из преобразованной копии опций L с `detour = <chain>#(i−1)`.
  Ключ `(i, tag L)`. `Tag()` звена = тег оригинала. Звено **не** регистрируется
  в менеджере (недоступно по тегу, приватно цепочке).
- **Позиция 0 никогда не имеет звена** — цель используется как есть.
- **Инвариант пути:** трафик через хоп i идёт к серверу выбранного узла
  позиции i **только** через хоп i−1 — это гарантирует `detour` звена, а не
  поведение вызывающего кода.
- **Группы не копируются** ни в какой форме.

#### §3.2. Дозвон

`Chain.DialContext/ListenPacket → хоп n−1`. Хоп i:

```
i == 0             → цель.DialContext(ctx БЕЗ привязки, …)          // реальная сеть, как есть
цель — узел        → звено(i, узел).DialContext(ctx, …)
цель — группа      → цель.DialContext(ctx + привязка{хоп i}, …)
```

Привязка — значение в `ctx` («этот дозвон принадлежит хопу i»). Хоп
**всегда перезаписывает** привязку, хоп 0 — стирает: в хоп приходят и с
пользовательским ctx, и из фонового реконнекта звена (WG-bind, QUIC), и через
штатный `DetourDialer` от звена сверху — путь не должен зависеть от того, что
принёс вызывающий.

**Хук в группах** — одна функция `ResolveChainLeaf(ctx, picked)` в каждой
точке, где группа дозванивается до выбранного участника (selector: dial и
listen-packet; urltest: dial, listen-packet и **fallback-дайл штрафного режима**
SPEC 054 — пропустить его значит молча увести соединение мимо цепочки).
Без привязки или если `picked` — группа (вложенность) — no-op; иначе —
звено для `(хоп из привязки, picked)`. Вся логика групп (ручной выбор,
`pickForDial`, sticky, штрафы/fallback, `interruptGroup`, passive-check)
остаётся нетронутой: звено несёт тег оригинала, ключи истории/штрафов совпадают.

#### §3.3. Прозрачный `direct`, терминальный `block`

- Узел типа `direct` на позиции ≥ 1 → **passthrough**: хоп i зовёт хоп i−1
  напрямую. Путь укорачивается; `direct` участником селектора — выключатель
  позиции на лету. Звена и прогрева нет. Dial-поля такого `direct`
  игнорируются (как у всех не-входных позиций). Все-`direct` позиции ≥ 1 ⇒
  цепочка эквивалентна позиции 0.
- На позиции 0 `direct` — настоящий (его dial-поля действуют).
- `block` на любой позиции — соединение отвергается его поведением; звена нет.
- Прочие типы без dial-полей (`dns`, вложенный `chain` на позиции ≥ 1) —
  отказ на старте.

#### §3.4. Жизненный цикл звеньев

- **Создание** — лениво при первом выборе узла (singleflight по ключу):
  опции узла из менеджера → поверхностная копия → `strip` → `rewrite` → MTU →
  `detour = <chain>#(i−1)` → реестр (outbound или endpoint по месту тега) →
  стадии старта → в карту. Ошибка создания = ошибка дозвона (группа
  обрабатывает её как падение узла).
- **Прогрев на `Start`** — звенья позиций, чей выбор детерминирован: узлы и
  селекторы любой вложенности, **пока на пути выбора нет urltest** (у него на
  старте нет замеров; `Now()` — случайный первый участник). Ошибка прогрева =
  ошибка старта. Прогретое звено получает `lastPicked = время старта`.
- **Удаление по простою** — тикер цепочки: `activeConns == 0 && now −
  lastPicked > idle_timeout` → закрыть, удалить из карты. Живые соединения
  считаются счётной обёрткой над conn, выданными звеном. Переключение
  группы само по себе звено **не** удаляет: без `interrupt_exist_connections`
  старые потоки доживают через старое звено.
- **Сон** — уснувший WG-туннель звена подчиняется ENERGY (SPEC 020): цепочка
  отдаёт свои endpoint-звенья в тот же обход, что idle-тик, пауза при
  переключении сети и quiesce при закрытии (SPEC 030). Без этого отсидевший
  WG-клон держал бы горячий стек бесконечно (§208).
- **Закрытие** — от старшего индекса к младшему (верхние держат соединения
  через нижние); затем снятие внутренних тегов.
- **Interrupt** — соединения цепочки прошли через `DialContext` группы и
  обёрнуты её `interruptGroup`; переключение с флагом рвёт их, включая
  WG-bind звена выше, который переподнимается через новый выбор.

#### §3.5. MTU звеньев-туннелей

Только у IP-туннелей (WG, MASQUE, openvpn/openconnect) есть MTU; прокси-звенья
не трогаются. Для туннельного звена на позиции i:

```
capacity(i−1) = узел i−1: IP-туннель → его (уже подогнанный) MTU;
                          поток (TCP-прокси, UoT, mux) / direct / датаграммный прокси → ∞
                группа i−1: min по всем достижимым узлам (рекурсивно)
clone.mtu     = min(orig.mtu_effective, capacity(i−1) − overhead(тип звена))
overhead: WG внутри IP-туннеля = 60 (v4) / 80 (v6; домен → 80); MASQUE ≈ 90
```

Смотрим только на непосредственно нижний узел — глубже учтено в его MTU или
сброшено потоком. Min по группе — чтобы не пересоздавать звено при
переключении группы ниже (MTU WG фиксируется при создании). Контракт: `mtu`
в конфиге узла = «как самостоятельного», цепочка только понижает. Над
датаграммными прокси — без изменений (как при обычном `detour`); над
`tuic` в `native` — предупреждение в лог и состояние.

#### §3.6. `strip` и `rewrite`

- Каталог `strip` и его дефолты — в FEATURE (`tls.fragment`,
  `multiplex.padding`, `xhttp.padding` снимаются; `tls.utls` доступен;
  `record_fragment` — вне каталога, это защита пути SPEC 060).
- `effective = (strip_evasion ? каталог_по_умолчанию : ∅) ⊕ strip`.
- `rewrite` — JSON merge-patch поверх сериализованных опций узла данного типа;
  декодируется обратно в типизированные опции (валидация типов и неизвестных
  полей — от декодера).
- Порядок: `strip` → `rewrite` → MTU. Оба применяются только к звеньям
  (позиции ≥ 1). `strip` реализуется как предопределённые патчи того же
  механизма.
- **Сухой прогон на старте:** преобразование прогоняется для каждого узла,
  достижимого на позициях ≥ 1 (без создания экземпляров) — ошибки `rewrite`
  и `strip` (`tls.utls` при `reality`) — ошибки старта.

#### §3.7. Внутренние теги и валидация

- Хопы регистрируются как **внутренние** outbound'ы: видны `Outbound(tag)`
  (для `DetourDialer` и URLTest-по-тегу), не входят в `Outbounds()`, не
  стартуются/закрываются менеджером — владелец цепочка.
- На старте: ≥ 2 позиции; теги существуют; типы достижимых узлов позиций ≥ 1
  допустимы; ни один пользовательский тег не совпадает с `<chain>#<i>`;
  `Dependencies()` = теги позиций → штатный lint ловит цикл «группа содержит
  цепочку».

### §4. Наблюдаемость

| Поверхность | Что |
|-------------|-----|
| `detourList` (SPEC 017) | Для финального outbound-цепочки — разрешённый путь по позициям (прозрачные пропущены) в порядке «финальный → наружу» (реверс пути); снимок на момент создания соединения, как у групп |
| `ChainInfo` (lx RPC `GetOutbounds/SubscribeOutbounds`, Clash API `/proxies/<tag>`) | по позициям: `tag`, `isGroup`, `now` (узел / `direct` / `block`), состояние звена `none·starting·active·suspended·idle`, `activeConns`, `lastPicked`, `createdAt`, `mtu_configured/mtu_effective/mtu_reason`, `stripped[]`, `rewritten` (применённый патч), последняя ошибка; счётчики: дозвоны, ошибки по позициям, создания/удаления звеньев, живые звенья |
| Ошибки | каждая ошибка дозвона обёрнута позицией и парой «через что»: `chain[tag] #2 (warp-exit) via #1 (node-m): …` |
| Логи | префикс логгера звена `chain[tag]#i/<leaf>` (иначе неотличим от оригинала с тем же тегом); info: создание/удаление звена, смена разрешённого пути; debug: путь на каждый дозвон |
| Задержка по слоям | `URLTestOutbound("<tag>#0")`, `#1`, … — префиксы пути; разности = цена хопов при текущих выборах |
| Профилирование | старт звена под pprof-метками `lx.chain=<tag> lx.pos=<i> lx.leaf=<tag>` — горутины стека/QUIC/mux наследуют, goroutine/CPU-профиль группируется по цепочке и позиции |
| conn-trace (SPEC 012) | применим к звеньям как к тем же пакетам протоколов |

### §5. Критерии приёмки

1. Три формы из §2 (длины 3 и 5) поднимаются и несут TCP+UDP через стенд из
   локальных серверов; `Path()`/`detourList` совпадают с фактическим путём.
2. Переключение селектора на позиции ≥ 1: новое звено создаётся на первом
   дозвоне; старое живёт при живом потоке и удаляется через `idle_timeout`
   при нуле; с `interrupt_exist_connections` — поток рвётся, WG-звено выше
   переподнимается через новый выбор.
3. `direct` в селекторе на позиции ≥ 1 укорачивает путь; все-`direct` ⇒
   эквивалентно позиции 0; `block` отвергает.
4. Fallback-дайл urltest (SPEC 054) идёт в звено, не в оригинал (тест с
   подменой).
5. Прогрев: узлы и селекторы подняты на старте, urltest-позиции — нет;
   ошибка прогрева валит старт.
6. MTU: WG над WG получает `−60/−80`; WG над vless-TCP — без изменений;
   WG над селектором {vless, WG} — под WG; `rewrite` mtu учитывается до
   понижения.
7. `strip`: у звена vless с `fragment: true` фрагментация снята, а
   `record_fragment` SPEC 060 активен; `strip: {"tls.fragment": false}`
   возвращает; `tls.utls: true` при `reality` — ошибка старта; неизвестный
   ключ — ошибка старта.
8. `rewrite` с неизвестным полем для типа — ошибка старта (сухой прогон);
   валидный — применён и виден в `ChainInfo.rewritten`.
9. Endpoint-звенья участвуют в idle-suspend (SPEC 020) и quiesce (SPEC 030):
   после простоя WG-звено спит; `box.Close` с живыми звеньями — доли секунды.
10. URLTest по `<tag>#i` работает; `<tag>#i` отсутствуют в `Outbounds()`.
11. Ошибка UDP-над-TCP содержит обе позиции.
12. Без `with_lx_chain` сборка поведенчески равна upstream (`type: chain`
    отвергается на чтении конфига; хук в группах — no-op); с тегом —
    `go vet`, gofmt lx-файлов, сборки `lx-build` зелёные.
13. Документация: `docs-lx/lx-config.md` §10 (поля, порядок, три формы,
    каталог `strip`, MTU-контракт, оговорка про DPI между хопами); секция в
    changelog релиза.

### §6. Намеренно не делаем

- Замер групп «через цепочку» (ранжирование остаётся прямым; слои — через
  `<tag>#i`).
- Статическая проверка UDP-способности хопа.
- Вложенный `chain` на позициях ≥ 1.
- Per-позиционные переопределения вне `rewrite`-по-типу; лимит звеньев;
  собственная проверка здоровья цепочки (она участник внешнего urltest).
- Серверная сторона.

### §7. Риски и открытые точки

- **Приписывание фидбека** (passive-check, штрафы SPEC 054) тегу узла, общему
  для прямой и цепочечной роли. Гейтить фидбек при наличии привязки —
  одно условие; решение — по результатам стенда, по умолчанию не гейтим.
- **Синхронное создание WG-звена** на первом дозвоне — задержка пользователя;
  смягчено прогревом детерминированных позиций.
- **Min-по-группе MTU** консервативен: селектор {vless, WG} под WG даёт
  WG-MTU даже при выбранном vless. Цена — пропускная способность, не
  корректность.

### §8. Ребейз-цена (тронутые upstream-файлы)

| Файл | Правка | Маркер |
|------|--------|--------|
| `adapter/outbound.go`, `adapter/endpoint.go` | методы `AddInternal/RemoveInternal`, `OptionsOf` в интерфейсах менеджеров | `lx:begin chain` |
| `adapter/outbound/manager.go`, `adapter/endpoint/manager.go` | хранение `{type, options}` по тегу при `Create`; внутренний реестр; `Outbound(tag)` падает в него | `lx:begin chain` |
| `protocol/group/selector.go` (2 строки), `protocol/group/urltest.go` (2 строки) | хук `ResolveChainLeaf` перед дозвоном выбранного | `lx:begin chain` |
| `common/trafficcontrol/tracker.go` | ветка `PathProvider` в обходе `detourList` — внутри уже существующей lx-зоны SPEC 017 | расширение существующего маркера |
| `daemon/started_service.proto` | поле `ChainInfo` в `OutboundInfo` (§3.6) + регенерация `.pb.go` | `lx:begin lx_command` |
| `Makefile.lx`, `cmd/internal/build_libbox/main.go` | тег `with_lx_chain` | lx-блоки |
| `constant/proxy.go` (2 строки) | `case TypeChain` в `ProxyDisplayName` → «Chain» (Clash API `type`, `Libbox.ProxyDisplayType`; без него — «Unknown»), решение владельца 2026-10-15 | `lx:begin chain` |

Всё остальное — новые файлы: `protocol/group/chain*.go` (или пакет
`protocol/chain`), `adapter/chain_lx.go` (привязка, `ResolveChainLeaf`,
`PathProvider`), `option/chain_lx.go`, `constant/chain_lx.go`,
`include/lx_chain{,_stub}.go`, `daemon/*_chain_lx.go`, `lx-test/chain/`.
`protocol/group/urltest_penalty_lx.go` — lx-файл, правка без маркера.

<a id="task-073-history"></a>

### Хронология (бывший HISTORY.md задачи)

Хронология задачи; актуальное устройство цепочки — [FEATURE 015](../../FEATURES/015-CHAIN/FEATURE.md)
и [SPEC 165](#task-165).

#### 2026-08-22 — модель звеньев (реализация 073)

Цепочка не трогала конфиг. На каждую позицию был внутренний хоп `<цепочка>#<i>`, который менеджер
исходящих видел по тегу, но не стартовал и не показывал в списках. Узел позиции `i ≥ 1` в момент
первого выбора получал **звено** — второй экземпляр, собранный штатным реестром из копии его
опций: снятые односторонние приёмы (`strip_evasion`, `strip`), `rewrite` по типу, MTU, пониженный
на накладные туннелей ниже, и `detour` на хоп `i−1`. Группы не копировались: хоп звал группу с
меткой в контексте, и пять точек дозвона групп (две — вставки в апстримном селекторе) подменяли
выбранный узел его звеном. Звено жило, пока на нём были соединения или его выбирали в пределах
`idle_timeout`; позиции с детерминированным выбором прогревались на старте; WG-звенья, которых не
было в менеджере endpoint'ов, роутер обходил отдельно при смене сети и для усыпления.

#### 2026-11-25 — почему отказались (LxBox#233)

У узла было два экземпляра на двух путях: оригинал со своим `detour` и звено через цепочку. Для
WireGuard это ломалось: группа `o-proton` на позиции 1 цепочки `c-proton = [o-direct, o-proton]`
проверяла своих членов, то есть оригиналы через `o-ru`. Проверки держали живой сессию оригинала,
звено с тем же ключом не проходило handshake (одна сессия на ключ на сервере), соединения через
цепочку падали по таймауту, а группа оставалась зелёной — она мерила не тот путь. Ручная
диагностика из UI ходила через оригинал. Для stateless-узлов раздвоение было тише: группа
ранжировала узлы по пути, по которому трафик не шёл, штрафы и sticky делились между двумя ролями.

Лечить раздвоение внутри модели звеньев — значит учить группу мерить через звено, а оригинал
прятать; это та же перезапись `detour`, только размазанная по рантайму. Решение владельца
2026-11-25/26: цепочка перехватывает `detour` при загрузке конфига, копий нет, у узла один
экземпляр и один путь ([SPEC 165](#task-165)). Вместе со звеньями ушли
их учёт, вытеснение и прогрев, своя MTU-логика цепочки, подмена узла в группах, обход звеньев в
роутере, память опций в менеджерах и `GetChainCloneConfig`; `strip` переехал в `lx.detour`.

<a id="task-073-plan"></a>

### План (бывший PLAN.md задачи)

Спека: [SPEC.md](#task-073). Здесь — файлы, типы, швы, порядок этапов.

#### 1. Новые файлы

| Файл | Содержимое |
|------|------------|
| `option/chain_lx.go` | `ChainOutboundOptions{Outbounds []string \`json:"outbounds" reference:"outbound"\`; IdleTimeout badoption.Duration; StripEvasion *bool; Strip map[string]bool; Rewrite map[string]json.RawMessage}` |
| `constant/chain_lx.go` | `TypeChain = "chain"` |
| `include/lx_chain.go` / `lx_chain_stub.go` | регистрация `group.RegisterChain(registry)` под `with_lx_chain`; стаб отдаёт понятную ошибку на `type: chain` |
| `adapter/chain_lx.go` | ctx-ключ привязки; `ChainLeafResolver{ResolveLeaf(ctx, leaf) (adapter.Outbound, error)}`; `ResolveChainLeaf(ctx, picked)` (no-op без привязки / для групп); `PathProvider{Path() []string}`; `EndpointCloneHolder{CloneEndpoints() []adapter.Endpoint}` |
| `protocol/group/chain.go` | `Chain` (Adapter, hops, clones, eviction ticker, `Path()`, `Close`), `RegisterChain`, валидация старта, прогрев |
| `protocol/group/chain_hop.go` | `chainHop` (Outbound с тегом `<chain>#i`; DialContext/ListenPacket по §3.2; `ResolveLeaf`; passthrough для `direct`) |
| `protocol/group/chain_clone.go` | фабрика звеньев: опции из менеджера → копия → strip → rewrite → mtu → detour → реестр → стадии; singleflight; счётная обёртка conn; ключи |
| `protocol/group/chain_transform_lx.go` | каталог `strip` как предопределённые merge-patch'и по типу; применение `rewrite`; сухой прогон; проверка `tls.utls`×`reality` |
| `protocol/group/chain_mtu_lx.go` | `capacity(i−1)`, накладные по типу звена, min-по-группе |
| `protocol/group/chain_test.go`, `chain_transform_lx_test.go`, `chain_mtu_lx_test.go` | юниты |
| `lx-test/chain/` | стенд: 3 локальных ss-сервера + WG-пара (если доступна) — три формы, длина 5, interrupt, eviction, SPEC 054 fallback, UDP-over-TCP ошибка |
| `daemon/started_service_chain_lx.go` (+ `_stub.go`) | заполнение `ChainInfo` в `OutboundInfo` (§3.6) |
| `experimental/clashapi/chain_lx.go` | поля `/proxies/<tag>` для типа `chain` |
| `docs-lx/lx-config.md` §10 | пользовательская дока |

#### 2. Правки upstream-файлов (все за маркером `lx:begin chain … lx:end chain`)

1. `adapter/outbound.go` — в `OutboundManager`: `AddInternal(Outbound) error`, `RemoveInternal(tag string)`, `OptionsOf(tag string) (typ string, options any, ok bool)`.
2. `adapter/endpoint.go` — в `EndpointManager`: `OptionsOf(tag)`.
3. `adapter/outbound/manager.go` — `optionsByTag`, `internalByTag`; `Create` сохраняет `{typ, options}`; `Outbound(tag)`: `outboundByTag` → `internalByTag` → `endpoint.Get`.
4. `adapter/endpoint/manager.go` — `optionsByTag`, `Create` сохраняет.
5. `protocol/group/selector.go:150,158` — `picked, err := adapter.ResolveChainLeaf(ctx, s.selected.Load())`.
6. `protocol/group/urltest.go:267,308` — то же для `outbound`.
7. `protocol/group/urltest_penalty_lx.go:232` — то же для `fallback` (lx-файл).
8. `common/trafficcontrol/tracker.go` — в обходе detour-хвоста: если `finalOutbound` реализует `PathProvider` → `detourChain = reverse(Path())`, обход по `Dependencies()` не делается.
9. `daemon/started_service.proto` — `message ChainInfo {...}` + поле в `OutboundInfo`, маркер `lx_command`; регенерация по фиксированному proto-таргету `Makefile.lx`.
10. `Makefile.lx` (`LX_TAGS` += `with_lx_chain`), `cmd/internal/build_libbox/main.go` (`sharedTags`).

Отдельные атомарные коммиты на каждую зону (IMPLEMENTATION_PROMPT).

#### 3. Решения реализации

- **Звено создаётся без контекстных трюков**: `detour` — штатное поле опций
  (`option.DialerOptionsWrapper.TakeDialerOptions/ReplaceDialerOptions`),
  резолв тега — штатный `dialer.DetourDialer` через `OutboundManager.Outbound`.
  Именно поэтому хопы должны быть видны `Outbound(tag)` → внутренний реестр.
- **Копия опций**: `reflect.New(elem).Elem().Set(*orig)` (поверхностно;
  `DialerOptions` встроена по значению). `strip`/`rewrite` — через JSON
  round-trip (marshal → merge-patch → unmarshal в `registry.CreateOptions(type)`),
  так валидация типов/неизвестных полей достаётся от декодера.
- **TLS-контейнер**: `option.OutboundTLSOptionsContainer`
  (`TakeOutboundTLSOptions/ReplaceOutboundTLSOptions`) — для проверки
  `reality`×`utls`; сами патчи — JSON.
- **Endpoint-звенья**: реестр endpoint'ов (`EndpointRegistry.Create`),
  стадии `adapter.ListStartStages` через `LegacyStart`; `InitializeDetour`
  в `Start` (SPEC 029) резолвит `<chain>#(i−1)` — хоп зарегистрирован
  раньше, в `Chain.Start` до прогрева.
- **Обход ENERGY/закрытия**: места, где идёт `r.endpoint.Endpoints()`
  (idle-тик `route/reachability_lx.go`, пауза `route/network.go`, quiesce
  SPEC 030) дополняются `CloneEndpoints()` всех outbound'ов-`EndpointCloneHolder`.
  Это lx-файлы/зоны — без новых маркеров, кроме `network.go`, если там
  маркера нет.
- **Счётчик соединений**: обёртка над `net.Conn`/`net.PacketConn` со
  `sync/atomic`, `Close` декрементит; `lastPicked` — atomic time.
- **Эвикшн**: один тикер на цепочку (период = `idle_timeout/4`, min 15s);
  под мьютексом карты: `active==0 && idle` → `Close` вне мьютекса после
  удаления из карты; singleflight ключа исключает гонку с созданием.
- **Прогрев**: `RealTag`-подобный обход с остановкой на `URLTest` (тип) —
  «детерминирован» = на пути только `Selector`/узлы.
- **Ошибки**: `E.Cause(err, "chain[", tag, "] #", i, " (", leaf, ") via #", i−1, " (", lowerLeaf, ")")` в хопе.
- **pprof-метки**: `pprof.Do(ctx, pprof.Labels(...), func(ctx){ стадии старта })`.
- **Логгер звена**: `logger.With("chain[" + tag + "]#" + i + "/" + leaf)` — по
  доступному API лог-фабрики.

#### 4. Этапы

| # | Этап | Выход |
|---|------|-------|
| 1 | Опции, константа, include-гейт, `Chain`/`chainHop` без групп: формы «все узлы» | `[node,node,node]` несёт трафик; юнит + стенд |
| 2 | Менеджер: `OptionsOf`, внутренний реестр; фабрика звеньев через реестр с `detour` | звенья создаются легально; тег-коллизии отвергаются |
| 3 | Привязка + хук в 5 точках; формы с группами и вложенностью | три формы; SPEC 054 fallback в звено (тест) |
| 4 | `direct` passthrough, `block`, валидация типов | укорачивание пути, все-direct ≡ позиция 0 |
| 5 | Счётчик/эвикшн, прогрев, `EndpointCloneHolder` в обходах ENERGY/quiesce | критерии 2, 5, 9 |
| 6 | MTU | критерий 6 |
| 7 | `strip`/`rewrite` + сухой прогон | критерии 7, 8 |
| 8 | Наблюдаемость: `PathProvider`+tracker, `ChainInfo` (proto §3.6), Clash API, ошибки/логи/pprof | критерии 1, 10, 11 |
| 9 | Стенд `lx-test/chain`, дока §10, changelog, DoD | статус I |

#### 5. Тесты

- Юниты: копия опций не мутирует оригинал; ключи звеньев; singleflight;
  каталог `strip` и карта; `rewrite` сухой прогон (ошибка на неизвестном
  поле); MTU-таблица (WG/WG v4/v6, WG/vless, WG/селектор, MASQUE/WG);
  прогрев-детерминизм (селектор да, urltest нет); эвикшн (fake clock);
  passthrough; валидация типов/тегов; хук no-op без привязки и для групп.
- Стенд: три формы × TCP/UDP; длина 5; interrupt через группу в середине;
  SPEC 054 fallback; ошибка UDP-над-TCP с позициями; URLTest по `#i`;
  `detourList` = путь; без тега `type: chain` отвергается.
- CI: обе сборки (с тегом и без) — `lx-ci`.

#### 6. Риски реализации

- `Manager.Create` из `Start` другого outbound не используется — хопы идут
  через `AddInternal`, без стадий менеджера: исключает двойной PostStart.
- Обход `Endpoints()` в upstream-`route/network.go` — проверить наличие
  lx-зоны; если нет — маркер `chain`.
- Регенерация `.pb.go` — только через фиксированный proto-таргет `Makefile.lx`
  (§3.6 п.5); шум protogen по другим файлам откатывать
  ([[lx-proto-regen-network-and-noise]]).

<a id="task-073-tasks"></a>

### Чеклист (бывший TASKS.md задачи)

Этапы по [PLAN.md](#task-073-plan) §4; критерии — [SPEC.md](#task-073) §5.

#### Этап 1 — каркас, форма «все узлы»
- [x] `option/chain_lx.go`, `constant/chain_lx.go`, `include/lx_chain{,_stub}.go`, тег в `Makefile.lx` и `build_libbox`
- [x] `Chain` + `chainHop`: порядок пакета, `DialContext/ListenPacket → хоп n−1`, хоп 0 как есть
- [x] юнит: `[node,node,node]` строит путь; стенд: трафик TCP+UDP

#### Этап 2 — звенья через реестр
- [x] `OptionsOf` в обоих менеджерах (маркер `chain`), внутренний реестр `AddInternal/RemoveInternal`, `Outbound(tag)` падает в него
- [x] фабрика: копия опций → `detour=<chain>#(i−1)` → реестр (outbound/endpoint) → стадии; singleflight; `Tag()` = оригинал; логгер с префиксом
- [x] валидация: ≥2, теги, коллизия `<tag>#i`, типы позиций ≥1
- [x] закрытие от старшего к младшему; снятие внутренних тегов

#### Этап 3 — группы
- [x] `adapter/chain_lx.go`: привязка, `ResolveChainLeaf`, `ChainLeafResolver`
- [x] хук в `selector.go` ×2, `urltest.go` ×2 (маркеры), `urltest_penalty_lx.go` ×1
- [x] тесты: три формы, вложенные группы, fallback SPEC 054 уходит в звено, хук no-op без привязки

#### Этап 4 — direct/block
- [x] passthrough для `direct` на позициях ≥1; все-direct ≡ позиция 0; `block` терминален
- [x] отказ на `dns`/вложенный `chain` на позициях ≥1

#### Этап 5 — жизненный цикл
- [x] счётная обёртка conn, `lastPicked`, тикер эвикшна, `idle_timeout=0`
- [x] прогрев детерминированных позиций (селекторы да, urltest нет); ошибка прогрева = ошибка старта
- [x] `EndpointCloneHolder` в idle-тике, паузе сети, quiesce (SPEC 020/030)
- [x] тесты: удержание при живом потоке, удаление при нуле+T, interrupt через группу

#### Этап 6 — MTU
- [x] `capacity/overhead`, min-по-группе, применение к WG/MASQUE звеньям; предупреждение tuic-native
- [x] юниты таблицы; ~~стенд WG над WG~~ — WG-пары на стенде нет, MTU-правила покрыты юнитами на настоящих `WireGuardEndpointOptions`

#### Этап 7 — strip/rewrite
- [x] каталог как merge-patch'и; карта `strip`; `rewrite` по типу; порядок strip→rewrite→MTU
- [x] сухой прогон на старте; `tls.utls`×`reality` — ошибка; неизвестный ключ — ошибка
- [x] проверка: `fragment` снят, `record_fragment` SPEC 060 активен

#### Этап 8 — наблюдаемость
- [x] `PathProvider` + ветка в tracker (`detourList`)
- [x] `ChainInfo`: proto (маркер `lx_command`), регенерация фикс-таргетом, handler `_lx.go` + stub, Clash API поля
- [x] ошибки с позициями; логи create/evict/path-changed; pprof-метки при старте звена
- [x] URLTest по `<tag>#i` (проверить, что `#i` не в `Outbounds()`)

#### Этап 9 — приёмка
- [x] стенд `lx-test/chain/` по матрице SPEC §5
- [x] `go vet`, gofmt lx-файлов, `make -f Makefile.lx lx-build`, сборка без тега
- [x] `docs-lx/lx-config.md` §9 (+ `.ru.md`); changelog; IMPLEMENTATION_REPORT.md; статус → I

<a id="task-073-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

Дата: 2026-08-22. Статус: **I** — код, юниты и приёмочный стенд зелёные; полевой проверки
WG-звеньев на устройстве не было.

#### Что сделано (по этапам PLAN)

| # | Этап | Результат |
|---|------|-----------|
| 1 | Опции, константа, include-гейт, `Chain`/hop | `option/chain_lx.go`, `constant/chain_lx.go`, `include/lx_chain{,_stub}.go`, `protocol/chain/{chain,hop}.go`; тег `with_lx_chain` в `Makefile.lx` и `build_libbox` |
| 2 | Звенья через реестр | менеджеры помнят опции (`OptionsOf`), внутренний реестр хопов (`AddInternal/RemoveInternal`, видим `Outbound(tag)`, не в `Outbounds()`); фабрика `protocol/chain/clone.go`: копия опций → strip → rewrite → MTU → `detour=<tag>#(i−1)` → реестр → стадии, singleflight, счётные обёртки conn, логгер `chain[tag]#i/<leaf>`, pprof-метки |
| 3 | Группы | `adapter/chain_lx.go` (привязка, `ResolveChainLeaf`); хук в `selector.go` ×2, `urltest.go` ×2, `urltest_penalty_lx.go` ×1 |
| 4 | direct/block | passthrough для `direct` на позициях ≥ 1, `block` терминален, `dns`/вложенный `chain` отвергаются |
| 5 | Жизненный цикл | прогрев детерминированных позиций (селекторы да, urltest нет), эвикшн по `idle_timeout` при нуле соединений, `CloneEndpoints()` в idle-тике (`route/reachability_lx.go`) и смене сети (`route/network.go`), закрытие от выхода ко входу |
| 6 | MTU | `protocol/chain/mtu.go`: WG −60/−80 по семейству адреса пира, MASQUE ≈ −90, min по группе ниже, потоковые/датаграммные — ∞, предупреждение tuic-native |
| 7 | strip/rewrite | `protocol/chain/transform.go`: каталог как патчи JSON-карты, карта `strip`, merge-patch RFC 7396 по типу, сухой прогон на старте, `tls.utls`×`reality` — отказ |
| 8 | Наблюдаемость | `ChainPath()` → `detourList` (tracker), `ChainStatus()` → RPC `GetChains` (proto §3.6 + handler/stub + libbox-клиент) и Clash API `/proxies/<tag>`.`chain`, ошибки с позициями, логи create/evict |
| 9 | Приёмка | юниты `protocol/chain/chain_test.go` (фейковые узлы, 13 тестов с подтестами, `-race` зелёный), стенд `lx-test/chain` на живых shadowsocks-хопах (три слоя + direct в середине на лету), `sing-box check lx-test/config/chain_basic.json`, `make -f Makefile.lx lx-build`, дока §9 EN/RU, changelog |

#### Отклонения от SPEC/PLAN

- Хопы регистрируются как **внутренние** outbound'ы (`AddInternal`), а не через
  `Manager.Create` — без стадий менеджера и без попадания в списки (как и планировалось
  в «ключевых решениях»).
- `OptionsOf`/`AddInternal` — не в upstream-интерфейсах `OutboundManager`/`EndpointManager`,
  а отдельные lx-интерфейсы в `adapter/chain_lx.go`, обнаруживаемые type-assertion'ом:
  меньше маркеров в upstream-файлах (интерфейсы в `adapter/outbound.go`/`endpoint.go` не
  тронуты).
- `ChainInfo` — отдельный RPC `GetChains`, а не поле в `OutboundInfo`: `SubscribeOutbounds`
  собирается в upstream-файле, расширять его shape не хотелось; дока отражает.
- Лог «path changed» не реализован (требовал бы опроса); путь виден в `ChainPath()`/RPC.
- WG-over-WG на живом стенде не гонялся (нет пары); MTU-правила покрыты юнитами на
  настоящих `WireGuardEndpointOptions`.

#### Ребейз-цена (факт)

Upstream-файлы с маркером `lx:begin chain`: `adapter/outbound/manager.go` (+21),
`adapter/endpoint/manager.go` (+8), `protocol/group/selector.go` (2 хука),
`protocol/group/urltest.go` (2 хука), `common/trafficcontrol/tracker.go` (ветка в lx-зоне
SPEC 017), `route/network.go` (обход звеньев), `experimental/clashapi/proxies.go` (поле),
`include/registry.go` (регистрация), `cmd/internal/build_libbox/main.go` (тег),
`Makefile.lx` (тег), `daemon/started_service.proto` (rpc + 4 message под `lx_command`) +
регенерированные `started_service{,_grpc}.pb.go`. lx-файлы: `route/reachability_lx.go`,
`protocol/group/urltest_penalty_lx.go` — без маркеров.

#### Проверки

- `go test -race ./protocol/chain/` — ok; `go test ./protocol/group/ ./adapter/... ./route/` — ok;
  `go test -tags with_lx_command,… ./daemon/ ./experimental/libbox/` — ok.
- `go test -tags with_lx_chain,… ./lx-test/chain/` — ok (e2e через три ss-хопа + direct в середине).
- `make -f Makefile.lx lx-build` — ok; `./sing-box check -c lx-test/config/chain_basic.json` — ok.
- Сборка без `with_lx_chain`: `include`/`protocol`/`route`/`daemon` — ok (стаб отвергает `type: chain`).

#### Остаток

- Полевая проверка: WG-звено над реальным хопом (хендшейк через `detour=<tag>#i`, MTU), поведение
  при переключении селектора с `interrupt_exist_connections` под WG-звеном, idle-suspend звена.
- UI (LxBox/лаунчер): потребление `GetChains` и `detourList` цепочки.
