# SPEC: 029 — ENDPOINT_DETOUR_START_ORDER

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — WG/AWG-endpoint с `detour` навсегда мёртв, если провайдер detour объявлен в конфиге позже потребителя |
| Статус | C (complete) — первопричина устранена апстримом (`f39ab0e9`, lx.15); держим только fail-fast резолв на старте, red/green e2e-стенд зелёный |
| Владелец | Момент резолва detour у `wireguard`-endpoint (`protocol/wireguard/endpoint.go`). Механизм упорядочивания старта (`startOutbounds` топосорт) — upstream, не трогаем |

## Оглавление

- [0. TL;DR](#0-tldr)
- [1. Симптом (устройство)](#1-симптом-устройство)
- [2. Первопричина (доказана stack-trace repro)](#2-первопричина-доказана-stack-trace-repro)
- [3. Почему это специфично для endpoint](#3-почему-это-специфично-для-endpoint)
- [4. Фикс (актуальное состояние)](#4-фикс-актуальное-состояние)
- [5. Стенд (red/green)](#5-стенд-redgreen)
- [6. Field-план](#6-field-план)
- [7. Инварианты](#7-инварианты)
- [8. Ссылки](#8-ссылки)

## 0. TL;DR

WG/AWG-endpoint с `detour: X` не отправлял ни байта, если провайдер detour (`X`)
объявлен в `endpoints[]` позже потребителя; в логе бесконечно повторялось
`connect to server: outbound detour not found: X`. Причина: endpoint резолвил
detour в конструкторе `NewEndpoint`, в фазе `Create`, до того как построен граф
узлов. Endpoints создаются в порядке массива `endpoints[]` и попадают в реестр
только в конце своего `Create`, поэтому провайдера в момент резолва там ещё нет,
а `DetourDialer` через `sync.Once` кэширует ошибку навсегда.

Смена порядка в конфиге (провайдер раньше потребителя) снимала симптом. Ядро
упорядочивает старт по зависимостям (топосорт `startOutbounds`: узел не
стартует, пока не стартовали все его `Dependencies()`, а `detour` объявлен как
зависимость), но резолв обходил этот барьер: он шёл в фазе `Create`, где порядка
нет.

**Состояние:** преждевременный резолв убрал апстрим (`f39ab0e9`, lx.15):
конструкторный каст удалён. На линии 1.15 пробы нет вовсе: без `detour` endpoint
создаёт собственный `DefaultDialer` и отдаёт его модулю WireGuard как листенер.

В форке остаётся одна правка: явный резолв detour в `Start(StartStateStart)` — за
топосорт-барьером, где провайдер уже стартовал. Она страхует от тихого отказа:
`not found` в этой точке означает опечатку в теге, и ядро возвращает
ошибку старта без ретраев, а не кэширует её в `sync.Once`.
История двухчастного фикса и его растворения в мерже — [HISTORY.md](HISTORY.md).

## 1. Симптом (устройство)

Цепочка `awg2-home` (AWG) с `detour: wg-parnas` (плоский WG), где `awg2-home`
объявлен в `endpoints[]` раньше `wg-parnas`:

```
ERROR endpoint/wireguard[awg2-home]: connect to server: outbound detour not found: wg-parnas
```
— повторяется бесконечно (наблюдалось 216 раз подряд), `awg2-home` мёртв
(delay = −1). При этом `wg-parnas` сам по себе жив (delay идёт). Смена порядка
(`wg-parnas` раньше `awg2-home`) → `awg2-home` встаёт (delay ≈ 200мс),
`outbound detour not found` исчезает (0 раз). Диагностировано по telemetry
debug-API :9269 + core-log.

## 2. Первопричина (доказана stack-trace repro)

Инструментированный двух-endpoint repro поймал стек в точке отказа:

```
DetourDialer.init  detour=wg-parnas loaded=false
  common/dialer/detour.go   (*DetourDialer).Dialer   ← sync.Once fires init
  common/dialer/detour.go   (*DetourDialer).Upstream
  sing/common.Cast[...]                               ← Cast walks Upstream()
  protocol/wireguard/endpoint.go  NewEndpoint         ← common.Cast[dialer.UDPListener](outboundDialer)
  adapter/endpoint/manager.go     Manager.Create
  box.go                          box.New  (Create loop)
```

Триггер — `common.Cast[dialer.UDPListener](outboundDialer)` в `NewEndpoint`
(проба [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) egress-anchor). `common.Cast` рекурсивно идёт по `Upstream()`;
`DetourDialer.Upstream()` вызывает `d.Dialer()` → `initOnce.Do(init)` →
`Outbound("wg-parnas")` немедленно, в конструкторе.

Тайминг из repro (home-first, сломанный порядок): `Create ENTER awg2-home` →
`init detour=wg-parnas loaded=false` → `Create EXIT awg2-home` →
`Create ENTER wg-parnas` (~1мс позже). Провайдер создаётся после резолва.
`sync.Once` замораживает `initErr` на весь жизненный цикл процесса; каждый
`receive()`/`Send()` (`client_bind.go`) читает закэшированную ошибку.

**Почему порядок в конфиге влиял на результат:** инвариант «все `Create()` до
любого `Start`» соблюдался, но резолв шёл не в `Start`, а в середине
`Create`-цикла — до топосорт-барьера, где порядок гарантирован.

## 3. Почему это специфично для endpoint

| Потребитель detour | Защищён от порядка? | Почему |
|---|---|---|
| DNS-транспорты (udp/quic/tls/https/tcp) | Да | Явно зовут `InitializeDetour` на своей фазе Start (после топосорта) |
| Обычные outbounds (vless/trojan/ss) | Да | Резолвят detour лениво, при первом коннекте от роутера — граф давно собран |
| WG/AWG-endpoint | Нет (до lx.15) | Единственный, кто (а) инициирует трафик сам и (б) резолвил detour в конструкторе через egress-anchor-каст |

## 4. Фикс (актуальное состояние)

Первопричину — преждевременный резолв в фазе Create — устранил апстрим
(`f39ab0e9` «Fix wg detour», приехал с мержем `4cc0aec9` в lx.15): конструкторный
каст egress-anchor удалён из [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go)
целиком. Проба переехала в транспортный слой, в фазу Start, за барьер; на линии 1.15 с
2026-12-24 её нет. Симметричной правки
форка (гейт `if options.Detour == ""`) в дереве после этого мержа нет. Разбор — в
[HISTORY.md](HISTORY.md).

Держим одну правку в [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go):

**Ранний резолв за барьером.** В `Endpoint.Start`, ветка
`case adapter.StartStateStart`, до запуска туннеля:
`dialer.InitializeDetour(w.outboundDialer)`, его ошибка возвращается. Endpoint с ленивой
сборкой ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)) делает то же в `startLazy`. Обоснование:
- WG-endpoint объявляет `detour` как `Dependencies()`
  (`adapter/endpoint/adapter.go`), endpoints вливаются в топосорт
  `startOutbounds` (`adapter/outbound/manager.go` — `append(outbounds,
  endpoints...)`), который не стартует потребителя, пока не стартовал
  провайдер. → на этой стадии `wg-parnas` уже в реестре и запущен.
- `StartStateStart`, не `StartStateStarted`: туннель и его сокет
  поднимаются уже в Start/PostStart, `Started` был бы поздно. `StartStateStart`
  — самая ранняя безопасная точка, где топосорт уже отработал.
- `InitializeDetour` для no-detour endpoint'а — дешёвый no-op (возвращает nil
  для не-`DetourDialer`).
- `not found` здесь = провайдера нет в графе вообще (опечатка) → fail-fast,
  ошибка всплывает из `Start`. Ретраев нет: резолв за барьером однозначен.

**Зачем держим после фикса апстрима.** Правка защищает от тихого отказа. При
опечатке в теге `detour` (или удалённом провайдере) ленивый резолв закэшировал бы
промах навсегда: endpoint стартует без ошибки, трафик не идёт, в логе пусто.
Ранний резолв превращает этот случай в ошибку старта с именем тега.

**Условие снятия:** апстрим введёт такой же ранний резолв detour с fail-fast сам.

**Долговечность через [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md):** `DetourDialer` создаётся один раз в
`NewEndpoint`, `sync.Once` переживает suspend/resume/rebuild. `resumeOnDial` не
трогает `outboundDialer`. Одного вызова `InitializeDetour` хватает на весь жизненный цикл.

**`sync.Once` не трогаем** — за барьером первый резолв всегда возвращает верный
ответ, и его можно кэшировать навсегда.

## 5. Стенд (red/green)

[test/wireguard_detour_order_lx_test.go](../../../test/wireguard_detour_order_lx_test.go)
(тег `with_wireguard`, без AWG — баг протокол-независимый; прогоны ниже — линия 1.14). Два
in-process box'а на loopback: клиент объявляет потребителя `wg-inner`
(`detour: wg-outer`) раньше провайдера `wg-outer` в `endpoints[]` — в сломанном
порядке. Сервер: outer-WG hairpin → inner-WG → эхо. TCP+UDP
ping-pong + large-data через двойной туннель.

- **RED** (без фикса): FAIL, ~92с таймаут — трафик не идёт, `connect to server:
  outbound detour not found: wg-outer`.
- **GREEN** (с фиксом): PASS ~2.8с — туннель встаёт независимо от порядка.

Регрессии: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) idle-suspend юниты PASS; [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) AWG-over-AWG стенд PASS
(фикс не сломал nested-туннели).

## 6. Field-план

Debug-API :9269. Повторить сломанный порядок на устройстве: `awg2-home`
(`detour: wg-parnas`) объявить раньше `wg-parnas`. До фикса — бесконечный
`outbound detour not found: wg-parnas`, нода мёртва. После — встаёт независимо
от порядка. Проверить также AWG-over-AWG (`WARP AWG 1.5` через `awg2-home`).

## 7. Инварианты

- No-detour endpoint: поведение не изменено — ранний резолв для него дешёвый
  no-op: его дайлер — не `DetourDialer`.
- Прочие протоколы (DNS-транспорты, обычные outbounds): не затронуты.
- Механизм упорядочивания старта (топосорт) не изменён: он работал и до фикса,
  резолв его обходил.
- `not found` для несуществующего detour — ошибка, fail-fast в Start.
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) suspend/resume: резолв долговечен, не пере-резолвится.

## 8. Ссылки

- [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) — вложенные туннели (тот же класс конфигов; DF-фикс не пересекается)
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) — idle-suspend (suspend/resume и пересборка, durability фикса)
- [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.ru.md) — снятый guard AWG-over-WG (без него вложение не стартовало вовсе)
