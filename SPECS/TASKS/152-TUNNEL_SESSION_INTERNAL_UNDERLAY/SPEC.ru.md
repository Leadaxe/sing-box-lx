# SPEC: 152 — TUNNEL_SESSION_INTERNAL_UNDERLAY

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) (апстримная асимметрия с mux, держим патч); затронуты [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md) и [TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md).

| Поле | Значение |
|------|----------|
| Тип | B (bug) — туннель с `detour` на селектор остаётся на старом узле после смены выбора, пока жива его сессия |
| Статус | D (done) — выпущено в `v1.14.4-lx.31`; 2026-11-03: хелпер, четыре шва, юниты; на стенде и устройстве не прогонялось; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | — (`common/dialer`, `common/lxdatagram`, `protocol/masque` собираются всегда; шов hysteria2/tuic — строка [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) под апстримным `with_quic`; trusttunnel под `with_trusttunnel`) |
| Источник | Разбор владельца по жалобе LxBox 2026-11-03: «после смены узла в Направлении туннель надо перезапускать руками» |
| Связано | [146](../146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.ru.md), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md), [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) (тот же шов `lxdatagram.Dialer` у hysteria2/tuic), [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) (interrupt-группа селектора), [133](../133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md) (сессия TrustTunnel), [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) (сессия MASQUE) |

## Оглавление

- [0. TL;DR](#0-tldr)
- [1. Механизм](#1-механизм)
- [2. Решение](#2-решение)
- [3. Проверка](#3-проверка)
- [4. Исследование — открытые пункты задачи](#4-исследование--открытые-пункты-задачи)
- [5. Условие снятия](#5-условие-снятия)

## 0. TL;DR

После смены узла в селекторе туннель, у которого `detour` ведёт на этот селектор, продолжал
работать через старый узел, пока его сессия не умирала сама.

Причина: селектор при смене узла закрывает сокеты, открытые через него, но внешние —
пришедшие от пользователя через роутер — только при `interrupt_exist_connections: true`
(`common/interrupt/group.go`, `protocol/group/selector.go`). Туннельные outbound'ы
`masque`, `trusttunnel`, `hysteria2`, `tuic` поднимают одну сессию в контексте
первого пользовательского соединения, которому она понадобилась, и обслуживают через
неё все следующие. Роутер помечает этот контекст внешним (`route/route.go`), поэтому
подложка сессии регистрировалась в группе селектора как внешняя и без `interrupt_exist_connections`
переживала смену узла.

Апстрим ту же ошибку у своих мультиплексных клиентов (mux, anytls, ssh, snell,
gRPC/HTTP-транспорты) закрыл через `adapter.ContextForMultiplexSession`: подложка сессии
дайлится во внутреннем контексте. На hysteria2 и tuic это не перенесено, а наши masque и
trusttunnel повторили апстримный паттерн. WireGuard/AWG этой проблемы не имели: link
дайлит сокет из собственного контекста endpoint'а, флага внешнего соединения там нет, сокет рвётся всегда.

Фикс: та же пометка для подложки сессии всех четырёх протоколов. При смене узла селектор
рвёт подложку независимо от `interrupt_exist_connections`, сессия умирает, следующий дайл поднимает её
через новый узел. Соединения внутри старой сессии рвутся — как и у mux, иначе их не
перевести.

## 1. Механизм

| Протокол | Где дайлится подложка | Контекст до фикса |
|---|---|---|
| `masque` | `ensureSession(ctx)` → `connectH3WithBudget`/`connectH2` → `o.dialer.DialContext(ctx, …)` | пользовательский, внешний |
| `trusttunnel` | `getSession(ctx)` → `connectQUIC`/`connectHTTP2` → `c.dialer.DialContext(ctx, …)` | пользовательский, внешний |
| `hysteria2` | sing-quic `offerNew(ctx)` → `c.dialer.ListenPacket(ctx, …)` | пользовательский, внешний |
| `tuic` | sing-quic `offerNew(ctx)` → `c.dialer.ListenPacket(ctx, …)` | пользовательский, внешний |
| `wireguard`/AWG endpoint | `detourDialer` у link (`transport/wireguard/link_detour_lx.go`) из контекста endpoint'а | внутренний — проблемы нет |

`Selector.DialContext`/`ListenPacket` регистрируют conn с флагом
`interrupt.IsExternalConnectionFromContext(ctx)`; `Interrupt(interruptExternalConnections)`
закрывает внешние только при `interrupt_exist_connections: true`, внутренние — всегда.

## 2. Решение

Один хелпер `dialer.NewSessionDialerLx(N.Dialer)` (`common/dialer/session_lx.go`):
оборачивает `DialContext` и `ListenPacket`, применяя `adapter.ContextForMultiplexSession`
— то же, что апстрим делает для mux (флаг внешнего соединения снят, тег DNS-транспорта
сброшен, `InboundContext` новый с одним `Outbound`). Четыре шва:

| Файл | Шов |
|---|---|
| `common/lxdatagram/truncate.go` | `Dialer(...)` оборачивает входной дайлер хелпером — hysteria2 и tuic получают фикс через свою строку [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md), новых правок в апстримных `outbound.go` нет |
| `protocol/masque/outbound.go` | `dialer: dialer.NewSessionDialerLx(outboundDialer)` в конструкторе (линия 1.14; на 1.15 файла нет, `masque-client` получает фикс через `lxdatagram.Dialer`, первая строка) |
| `protocol/trusttunnel/outbound.go` | `Dialer: dialer.NewSessionDialerLx(outboundDialer)` в опциях клиента |

Остальные дайлы этих outbound'ов (DNS-резолв назначения через `dnsRouter`, стримы
внутри сессии) контекст пользователя сохраняют — обёрнут только дайлер подложки.

## 3. Проверка

- `common/dialer`: `TestSessionDialerMarksUnderlayInternal` — после обёртки флаг снят
  на обоих методах, метаданные свежие, `Upstream()` отдаёт исходный дайлер.
- `common/lxdatagram`: `TestDialerMarksSessionUnderlayInternal` — шов hysteria2/tuic.
- Пакеты `protocol/masque`, `protocol/trusttunnel`, `transport/trusttunnel` под `-race`
  зелёные; сборка под `with_quic,with_trusttunnel`.
- Не прогнано: живой стенд «masque/trusttunnel за селектором из двух узлов без `interrupt_exist_connections`,
  смена узла → в логе сессия закрыта и поднята через новый». Ожидаемый лог masque:
  `masque: tunnel died: … closed` сразу после переключения, затем `establishing … tunnel`.

## 4. Исследование — открытые пункты задачи

Три остатка разбора 2026-11-03. Фикс §2 их не закрывает. Решение владельца
2026-11-03: по всем трём не делаем — ни кода, ни отдельных задач; пункты остаются здесь
как запись того, что установлено, и как условия, при которых решение пересматривается.

### 4.1. Гонка «выбор до дайла, регистрация после» в селекторе

**Установлено по коду.** `Selector.DialContext`/`ListenPacket` (апстрим,
`protocol/group/selector.go`) читают `s.selected` до дайла, а регистрируют conn в
interrupt-группе после него. `SelectOutbound`, пришедший в окно дайла, вызывает
`Interrupt` до регистрации — этот conn никто не закрывает, туннель поднимается через
старый узел. Окно = длительность дайла: у WG/AWG до `C.TCPTimeout`
(`detourDialTimeout`), у masque/trusttunnel — дайл подложки плюс хендшейк. Окно
реально именно тогда, когда переключают: старый узел отвечает с перебоями, дайл через него долгий.
То же в `urltest.go` и `chain.go` (тот же паттерн регистрации).

**Что проверить.** Воспроизводится ли в поле: смена узла во время подъёма туннеля через
такой узел, затем проверка `RealTag`/трассы [SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md), через какой узел живёт сессия.

**Варианты, если воспроизводится.** (а) После дайла сверить `s.selected.Load()` с
выбранным до дайла и закрыть conn при расхождении — одна проверка в двух методах,
апстримный файл, `// lx:` блок; тот же блок в `urltest.go` и `chain.go`. (б) Регистрация
до дайла — ломает контракт interrupt-группы (закрытие nil-conn), не вариант. (в) Не
трогать: после §2 такой туннель умрёт при отказе старого узла и переподнимется через
новый. **Решение: (в), не делаем.** Пересмотр — только по воспроизводимому полевому
случаю с трассой [SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md), где сессия после смены узла живёт через старый.

### 4.2. Tailscale: прямой путь мимо `detour`

**Установлено по коду.** На линии 1.15 через `detour` endpoint'а идут соединение с
сервером управления, запросы сертификатов и DERP. Апстрим без своего поля `derp_dialer`
звонил бы на DERP напрямую; наш шов оставляет DERP на полях дозвона endpoint'а
([`derp_detour_lx.go`](../../../protocol/tailscale/derp_detour_lx.go)), а заданный
`derp_dialer` главнее. Прямой UDP идёт мимо `detour`, если `wireguard_dialer` не говорит
другого. На линии 1.14 так же: DERP через `detour`, а прямой UDP-путь — нет: magicsock слушает через `net.ListenConfig` (хук
`netns.SetListenPacketFunc`). DERP и control на обеих линиях переподключаются сами, ручной
перезапуск им не нужен.

**Что проверить.** Что именно ожидает пользователь от `detour` у Tailscale: если
«весь трафик узла через Направление», то один `detour` этого не даёт, и это надо
описать в документации endpoint'а (границы FEATURE), а не чинить; на 1.15 для этого нужен
ещё `detour` в `wireguard_dialer`. Если только control/DERP — после смены узла они переедут сами, проверить
на живом tailnet по логу.

**Решение: не делаем.** Прямой путь мимо `detour` — свойство Tailscale, править нечего;
проверка на tailnet не планируется, пока нет жалобы именно на control/DERP после смены
узла.

### 4.3. Поведение QUIC-туннелей и AWG на обрыве подложки

**Установлено по коду и библиотекам.** Обёртка interrupt закрывает нижележащий conn;
quic-go `Transport.listen` получает ошибку чтения, закрывает транспорт и все его
соединения — до idle-таймаута ждать не придётся (masque h3, trusttunnel h3, hysteria2,
tuic). WG/AWG: смена адреса источника после переподъёма сокета — штатный роуминг ядра
WireGuard, endpoint пира обновляется по любому валидному аутентифицированному пакету,
новое рукопожатие не требуется, магические заголовки AWG на это не влияют.

**Что проверить.** Стенд §3 (два узла, смена без `interrupt_exist_connections`) с замером времени от
переключения до первого ответа через новый узел: для QUIC-туннелей ожидание — секунды,
не `idle_timeout`; для AWG — что жёсткий сервер (AWG 1.5+/3.x с `I1`–`I5`) принимает
пакет с нового адреса без повторного `I1`.

**Решение: не делаем.** Стенд не ставим; поведение следует из кода quic-go и ядра
WireGuard. Пересмотр — по полевому отчёту, где после смены узла QUIC-туннель молчит
до `idle_timeout` или AWG не поднимается без ручного перезапуска.

## 5. Условие снятия

Апстрим применит `ContextForMultiplexSession` (или эквивалент) к подложке hysteria2 и
tuic — тогда шов в `lxdatagram.Dialer` становится двойной пометкой (безвредной) и
снимается; masque и trusttunnel — наш код, их шов остаётся. На мерже сверять
`protocol/hysteria2/outbound.go`, `protocol/tuic/outbound.go` и сам
`adapter.ContextForMultiplexSession`: если его семантика изменится (например, перестанет
снимать флаг внешнего соединения), хелпер должен снимать флаг сам.
