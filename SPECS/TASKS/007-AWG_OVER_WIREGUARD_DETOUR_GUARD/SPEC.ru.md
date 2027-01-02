# SPEC: 007 — AWG_OVER_WIREGUARD_DETOUR_GUARD

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) → guard снят |
| Статус | C (complete). Guard удалён 2026-07-18 — первопричина ушла на новом графте. |

## Оглавление

- [0. TL;DR](#0-tldr)
- [1. Чем был guard (историческая проблема)](#1-чем-был-guard-историческая-проблема)
- [2. Почему guard снят (2026-07-18)](#2-почему-guard-снят-2026-07-18)
- [3. Что удалено из ядра](#3-что-удалено-из-ядра)
- [3.1 Что сохранено и почему](#31-что-сохранено-и-почему)
- [4. Синхронный снос гейта в LxBox (app-side §130)](#4-синхронный-снос-гейта-в-lxbox-app-side-130)
- [5. История реализации guard'а (для контекста)](#5-история-реализации-guardа-для-контекста)
- [6. Вне скоупа](#6-вне-скоупа)
- [7. Ссылки](#7-ссылки)

## 0. TL;DR

Эта задача поставила guard против связки «AmneziaWG-нода с `detour` на
WireGuard-туннель»: на старой базе (`v1.13.13`) такая конфигурация вешала
ядро на Android. Guard не поднимал такой узел (вариант B: ядро живёт, узел не
встаёт, ошибка в лог).

**2026-07-18 guard удалён из ядра целиком.** На текущей базе
(`v1.14.0-lx.10`) связка AmneziaWG-over-WireGuard больше не вешает ядро —
поднимается и несёт трафик (проверено e2e). Первопричину вылечили смежные
задачи (см. §2). Осталось — Android field-тест (историческое зависание было
Android-специфичным).

---

## 1. Чем был guard (историческая проблема)

### 1.1 Симптом

Матрица из тестов автора на устройстве (база `v1.13.13`):

| Источник (`detour`-ит) | Цель | Результат (тогда) |
|---|---|---|
| **AWG** | **WG** (плоский WireGuard) | ❌ ядро виснет / handshake не уходит |
| **AWG** | **AWG** | ❌ то же |
| **AWG** | **VLESS** | ✅ работает |
| **WG** (без AWG-полей) | AWG | ✅ работает |

Триггер — источник AWG + цель = любой WireGuard-туннель (AWG внутри WG по
пакетам). По конфигу — «у ноды AWG прописан `detour` на WG/AWG».

### 1.2 Предполагавшаяся механика (статикой не доказана)

Разбор `submodules/wireguard-go`: `SendHandshakeInitiation` (device/send.go)
синхронно генерирует junk и зовёт `SendBuffers` → `bind.Send()` без таймаута
на запись, удерживая `device.net.RLock()`. Когда AWG-трафик заворачивается в
WireGuard-устройство, запись блокируется на нижнем туннеле; на Android (нет
watchdog) — зависание. Первопричину статикой не доказывали: задача была про
guard, не про лечение.

Баг в фиче [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) нашей
дельты (AWG-проводка + merged-форк wireguard-go), не upstream → был в скоупе по
CONSTITUTION §3.1.

### 1.3 Что guard делал (вариант B)

Ядро стартует, прочие узлы работают, AWG-over-WG узел не встаёт, ошибка в лог.
Реализация прошла три итерации (полностью — в
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md), кратко — в §5 ниже):

1. **lx.8 — ленивый guard в `DetourDialer.init()`** (на первом dial). Не
   сработал: зависание синхронно в `Endpoint.Start`, до первого dial. **Откачен.**
2. **lx.9 — Start-guard в `protocol/wireguard.Endpoint.Start`** — статический
   транзитивный обход detour-цепи; device не поднимался. Field-verified на Android.
3. **selector-guard в `protocol/group`** — для случая «селектор/urltest по
   середине» (рантайм-цель, статикой не видна): при переключении группы на
   WireGuard-член гасил AWG-потребителей до коммита выбора.

Итого перед удалением стояли два дополняющих guard'а + pause-wake-гейт, не
воскрешающий погашенный узел.

---

## 2. Почему guard снят (2026-07-18)

### 2.1 Первопричина ушла на новом графте

С момента постановки задачи ядро сменило базу и вылечило детур-путь AWG тремя
смежными задачами:

- **lx.8 — re-graft AmneziaWG 2.0 на `sagernet/wireguard-go` v0.0.5** (новый
  фундамент вместо `v1.13.13`, на котором ставился диагноз §1.2).
- **[SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) — s4 transport-padding
  overrun** (краш `send.go` на каждом data-пакете при `s4>0`).
- **[SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) — reserved-clear gate
  (lx.9)** — исправление самого detour-пути: `ClientBind` (bind detour-пути) всегда
  затирал байты 1-3, разрушая ranged AWG-magic → AWG через любой `detour` не
  поднимался вовсе. После гейта `hasReserved()` детур-путь AWG ожил.

Старый диагноз (§1.2) на новой базе не перепроверялся и статикой не
доказывался. На стенде связка поднимается (§2.2).

### 2.2 Как проверено (mac-стенд, 2026-07-18)

Два процесса `sing-box` CLI на loopback:

- **клиент**: верхний AWG-endpoint (`jc=4, jmin=8, jmax=80, s4=12`, ranged
  `h1..h4`) с `detour` на нижний плоский WireGuard;
- **сервер**: WG-сервер (принимает нижний туннель) + AWG-сервер за
  route-правилом с `override_address`/`override_port` (заворачивает inner-трафик
  верхнего туннеля во второй endpoint).

Результат: handshake верхнего AWG через нижний WG проходит, keepalive идут в
обе стороны, HTTP через socks (сквозь обе оболочки) отвечает `200/301`. Старт
ядра не виснет (~1 c), graceful shutdown чистый. Guard на время эксперимента
обходился временным env-гейтом, затем удалён насовсем.

**Диагностические грабли стенда** (не ядра, полезны на будущее):

- `allowed_ips` верхнего туннеля должен покрывать целевые адреса теста
  (`0.0.0.0/0`); суженный дал ложный след «данные не ходят» —
  `RoutineReadFromTUN` в `wireguard-go`, на котором шёл стенд, молча дропает по `allowedips.Lookup == nil`.
  На линии 1.15 на такой пакет отвечают ICMP «нет маршрута» (`writeUnmatched` в
  `protocol/wireguard/endpoint.go`).
- `s4` клиента и сервера должны совпадать: приёмник парсит transport строго
  по своему `s4`; при живом handshake (s1/s2 нулевые) асимметрия
  s4 глушит данные в обе стороны.

### 2.3 Что осталось (owed)

**Android field-тест.** Историческое зависание было Android-специфичным
симптомом (`Libbox.newService` не возвращал управление; в logcat последняя
строка `defaultNetwork`, затем тишина). Mac-стенд Android не покрывает:
нужна сборка ядра с снятым guard'ом → AAR → APK → прогон связки AWG→WG на
устройстве (CPH2411). App-side гейт §130 в LxBox снят синхронно (см. §4).

Механики, предположенной в §1.2, на линии 1.15 нет: WireGuard там — `sing-wireguard`, пачка и инициация уходят из
горутины таймера пира с отпущенной блокировкой пира (`tick` в
[`timers.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/timers.go)), общей блокировки устройства вокруг отправки нет, а дайл
сокета через detour ограничен 15 секундами ([SPEC 071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md)). Это по коду; на
устройстве связка на 1.15 не прогонялась.

---

## 3. Что удалено из ядра

| Слой | Удалено |
|---|---|
| **Start-guard** — `protocol/wireguard/endpoint.go` | функция `awgDetourChainReachesWireGuard`; поля `awgActive` / `detour` / `awgChainBlocked` и их инициализация; методы `IsAmneziaWG` / `SuspendAmneziaWG`; guard-блок в `Endpoint.Start`; импорт `strconv` |
| **selector-guard** — `protocol/group/` | файл `awg_selector_guard.go` целиком (`chainReachesWireGuard`, `suspendAmneziaWGConsumers*`); вызов в `selector.go` (`SelectOutbound`); два вызова в `urltest.go` (`performUpdateCheck` auto-switch + `balancer.onChange` pool) |
| **adapter-маркеры** — `adapter/` | метод `OutboundManager.ConsumersOf` (интерфейс + реализация `Manager`); интерфейс `AmneziaWGSuspendable` |
| **тесты** | `protocol/wireguard/awg_start_guard_test.go`, `protocol/wireguard/awg_chain_group_lx_test.go`, `protocol/group/awg_selector_guard_test.go`, тест `TestSuspendAmneziaWG_clearsTeardownState` |

Коммит: `5fa3a0a1` (ветка `lx-1.14`), lx-changelog `v1.14.0-lx.11`.

## 3.1 Что сохранено и почему

- **Усыпление и пробуждение туннеля** — их держит [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)
  idle-suspend, а не только снятый guard. На линии 1.15 это `Suspend` / `Resume` в
  [`protocol/wireguard/tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go) и апстримный флаг `idle` у endpoint'а;
  на 1.14 — `transport/wireguard/endpoint.go` с флагом `suspended`.
- **Гейт на паузе** (усыплённый endpoint не поднимается, когда просыпается
  сеть) — тоже [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md): без него pause/wake воскрешал бы
  idle-опущенный узел. Сохранён; на 1.15 это `updateNetworkPause` в `protocol/wireguard/endpoint.go`: сокет
  переоткрывается, только если `idle` не взведён.
- **`groupTag`** в urltest — нужен [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (probe gating), не только guard'у.
  Сохранён; из его комментария убрана ссылка на AWG-guard.
- **`dependByTag`-леджер** в `adapter/outbound/manager.go` — upstream-механизм
  (есть и в `dns/transport_manager.go`); guard читал его через `ConsumersOf`.
  Леджер сохранён, снят только `ConsumersOf`.
- **Инвариант idle-suspend «остановленный endpoint не воскрешать по dial»** —
  действует независимо от guard'а (Close / неудавшийся Start дают
  `started=false && idleAsleep=false`). Три теста, проверявшие его, сохранены,
  переименованы `guardSuspended*` → `stopped*`.

---

## 4. Синхронный снос гейта в LxBox (app-side §130)

Пока стоял ядровой guard, LxBox прятал WireGuard-цели из пикера detour для
AWG-узлов (§130), чтобы пользователь не собрал неработающую связку. Гейт снят одним
коммитом с этим (LxBox `b1ffc66`, ветка `develop`):

- `node_settings_screen.dart` — фильтр `excludeWireguard`, сброс сохранённого
  detour, `_detourTargetIsWireguard` / `_logResetDetour`, инфо-нотка;
- `detour_target_picker.dart` — параметр `excludeWireguard` и два фильтра;
- `build_config.dart` — advisory `_warnAwgDetourViaWgChannels` (его причина
  отпала) и структуры, что строились только под него;
- словарный ключ ru.json + advisory-тест.

`_isAwg` в app оставлен — он ещё нужен для подписи схемы «AmneziaWG
(wireguard)».

---

## 5. История реализации guard'а (для контекста)

Раздел объясняет, что именно снято в §3. Полная история — в
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).

- **lx.8 — ленивый dialer-guard** (`DetourDialer.init()`, на первом dial):
  копировал ядровой запрет «empty direct detour». Field-тест: **не сработал** —
  AWG→WG виснет синхронно в `Endpoint.Start` (резолв peer-домена через detour +
  junk-handshake), до первого dial. Откачен, `common/dialer/*` возвращены к
  upstream.
- **lx.9 — Start-guard** (`Endpoint.Start`, стадия `StartStateStart`): статический
  транзитивный обход detour-цепи через `OutboundManager` + `Dependencies()`;
  группа разрешалась через текущий выбор (`ActiveTags()`/`Now()`, не `All()`).
  При достижении `Type()==wireguard` — device не поднимался (`return nil`,
  вариант B). Field-verified на Android.
- **selector-guard** (`SelectOutbound`, до `s.selected.Store`): при
  переключении группы на WireGuard-член шёл вверх по `ConsumersOf`
  (reverse-deps) и гасил AWG-потребителей (`SuspendAmneziaWG` → `device.Down`).
  Гашение до коммита закрывало гонку.
- **Ревизия 2026-07-15** (аудит [SPEC 019](../019-URLTEST/SPEC.ru.md) и [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)) закрыла три дыры покрытия:
  Start-guard через текущий выбор группы (рестарт с восстановленным WG-выбором),
  urltest-guard (auto-switch + pool rebuild), pause-wake-гейт. Все три механизма
  сняты вместе с guard'ом; pause-wake-гейт сохранён как часть [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (§3.1).

---

## 6. Вне скоупа

- **Лечение первопричины** в библиотеке (таймауты/неблокирующая
  отправка junk) — если Android field-тест выявит остаточную блокировку, это
  отдельная задача. На e2e-стенде отдельное лечение не потребовалось.
- Цепочки AWG-over-WireGuard через route-rule action, а не `detour`.

## 7. Ссылки

- Фича [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)
- Смежные фиксы: [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md),
  [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md)
- Общая машинерия, сохранённая при сносе: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)
- Коммиты сноса: ядро `5fa3a0a1` (`lx-1.14`), LxBox `b1ffc66` (`develop`)
- `submodules/wireguard-go/device/send.go` — junk в `SendHandshakeInitiation`
  (историческая механика §1.2; на линии 1.15 этот форк нужен только тестам)
