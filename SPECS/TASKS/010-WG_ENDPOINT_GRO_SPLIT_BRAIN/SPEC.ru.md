# SPEC: 010 — WG_ENDPOINT_GRO_SPLIT_BRAIN

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) · [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — расследование |
| Статус | D (done) — исправлено и проверено на устройстве; с 1.14 исправление апстримное, наш патч снят; на 1.15 код сокета другой (см. «Решение») |
| Зона | ядро `sing-box-lx` + submodule `wireguard-go` (`conn/`) |

## Оглавление

- [Симптом](#симптом)
- [Развилка путей — `detour` меняет реализацию UDP-bind](#развилка-путей--detour-меняет-реализацию-udp-bind)
- [Корень — build-tag / runtime-GOOS split-brain в `StdNetBind` на Android](#корень--build-tag--runtime-goos-split-brain-в-stdnetbind-на-android)
- [Опровергнутые гипотезы (по коду — не повторять)](#опровергнутые-гипотезы-по-коду--не-повторять)
- [Открытый второй кандидат (если фикс GRO не лечит полностью)](#открытый-второй-кандидат-если-фикс-gro-не-лечит-полностью)
- [План проверки (эксперимент, не релиз)](#план-проверки-эксперимент-не-релиз)
- [Решение](#решение)
- [Критерии приёмки](#критерии-приёмки)
- [Источники (проверено по живому коду)](#источники-проверено-по-живому-коду)

---

## Симптом

До фикса WireGuard-endpoint на Android без `detour` резал download до 0.44 Mbps при живом
upload. Тот же конфиг с `"detour": "direct"` на endpoint'е давал нормальный download.
Асимметрия (download убит, upload жив) указывала на дефект только на приёме (RX).

---

## Развилка путей — `detour` меняет реализацию UDP-bind

`transport/wireguard/endpoint.go:200-215`:

```go
wgListener, isWgListener := common.Cast[dialer.WireGuardListener](e.options.Dialer)
if isWgListener {
    bind = conn.NewStdNetBind(wgListener.WireGuardControl())   // ← NO-DETOUR
} else {
    bind = NewClientBind(..., e.options.Dialer, ...)           // ← DETOUR
}
```

- `WireGuardListener` (`common/dialer/wireguard.go`) реализует только
  `DefaultDialer` (`common/dialer/default.go:374`).
- `common.Cast` рекурсивна по `Upstream()` (`sing/common/upstream.go:13`).
- **No-detour:** dialer оборачивает `DefaultDialer` → каст успешен → `StdNetBind`
  (путь wireguard-go с UDP-offload GSO/GRO).
- **Detour:** dialer = `DetourDialer`; его `Upstream()` (`detour.go:82`) возвращает
  резолвнутый `direct *Outbound`, который не реализует `WireGuardControl()`/
  `Upstream()` → каст проваливается → `ClientBind` (через `direct`, без
  offload, пакет-в-пакет).

`detour: direct` меняет реализацию UDP-bind. Единственная функциональная разница на приёме между `StdNetBind` и
`ClientBind` — GSO/GRO offload.

---

## Корень — build-tag / runtime-GOOS split-brain в `StdNetBind` на Android

На Android `runtime.GOOS == "android"`, не `"linux"`. Отсюда расщепление:

1. **GRO потенциально включается (`rxOffload` зависит от ядра).** Файлы
   `conn/*_linux.go` (`controlfns_linux.go`, `features_linux.go`) компилируются под
   android — имя `*_linux.go` относит их к linux-семейству, куда входит и
   android. В `controlfns_linux.go` android-guard'ы (`runtime.GOOS != "android"`,
   строки 40, 47) есть только вокруг `IP_PKTINFO`/`IPV6_PKTINFO` —
   `setsockopt(IPPROTO_UDP, UDP_GRO, 1)` (`controlfns_linux.go:64`) выполняется
   без android-guard'а. Затем `supportsUDPOffload` (`features_linux.go:32-36`)
   читает `UDP_GRO` назад: `rxOffload = (opt == 1)`. Взведётся ли `rxOffload` —
   рантайм-вопрос к ядру android, а не гарантия кода: если ядро отдаёт
   `opt == 1`, `rxOffload` ставится `true` и ядро начинает коалесить входящие UDP в
   GRO-«суперпакет». PKTINFO-guard'ы в этом же файле показывают, что
   android здесь правили точечно; на `UDP_GRO` guard не распространили.

2. **GRO не разбирается.** Весь приёмный диспетчер в `conn/bind_std.go` гейтится на
   `runtime.GOOS == "linux"` (строки 212, 221, 272, 328, 463) → на android ложно.
   `receiveIP` идёт в else-ветку (`bind_std.go:289`) — одиночный `ReadMsgUDP`,
   `numMsgs=1`; `splitCoalescedMessages` никогда не вызывается. Парсер
   `getGSOSize` (`control_linux.go`) имеет тег `//go:build linux && !android` → на
   android берётся stub из `control_default.go`.

3. **Пакеты теряются.** Склеенный GRO-блоб (несколько WG-транспорт-пакетов в одном
   recv, до ~64 КБ) трактуется как один пакет: `device/receive.go` читает только
   первый заголовок, хвост ломает AEAD → пакет дропается → download деградирует.

`ClientBind` (detour-путь) не вызывает `controlFns`/`supportsUDPOffload`, читает по
одной датаграмме (`BatchSize()=1`) — offload-машинерии нет, поэтому путь
не затронут и `detour: direct` лечит.

**Детерминирована только мёртвая RX-ветка разбора** (split-путь на android никогда
не зовёт `splitCoalescedMessages`). Активация offload не детерминирована: `rxOffload`
взводится, только если ядро android вернуло `UDP_GRO == 1` (см. п.1), и даже при
взведённом `rxOffload` баг проявляется, только когда ядро коалесит в моменте —
нужен плотный входящий поток (download). На редком трафике ядро отдаёт по пакету —
склейки нет — работает. Баг складывается из двух частей: неразбираемый GRO
детерминирован в коде, включение GRO зависит от рантайма и требует
repro или прямого замера `rxOffload` (см. шаг 0).

---

## Опровергнутые гипотезы (по коду — не повторять)

| # | Гипотеза | Почему отвергнута |
|---|----------|-------------------|
| 1 | MTU / фрагментация | Симптом асимметричный (RX-only); при MTU резало бы симметрично. |
| 2 | У no-detour нет network-strategy / умного выбора интерфейса | Endpoint и direct зовут один конструктор `dialer.NewWithOptions → NewDefault`; `networkStrategy` гейтится только на `AutoDetectInterface`/`platformInterface`/`!disableDefaultBind` — одинаково для обоих. На Android оба привязаны к интерфейсу через `ProtectFunc == AutoDetectInterfaceFunc` (`route/network.go:340,368`). Разница не в выборе интерфейса. |
| 3 | Флаг `DirectOutbound` влияет на dialer | `DirectOutbound` — write-only поле; в `NewDefault` не передаётся и нигде не читается. |
| 4 | «Голый `ListenPacket` без стратегии» (`client_bind.go:89`) — корень | Эта ветка — multi-peer / без явного endpoint. Single-peer + валидный endpoint даёт `isConnect=true` (`endpoint.go:208`) → `DialContext`, не `ListenPacket`. А на no-detour `ClientBind` вообще не используется. |

---

## Открытый второй кандидат (если фикс GRO не лечит полностью)

**Тихий хэндовер / смена IP без смены интерфейса.** Re-bind сокета на смене сети идёт
через `onPauseUpdated` → `device.Up()` → `BindUpdate()`. Но событие `NetworkWake`
эмитится только из `notifyInterfaceUpdate`, а мобильный монитор
(`experimental/libbox/monitor.go:95-98`) дедуплицирует по Name+Index, игнорируя
Addresses. Смена source-IP на том же интерфейсе → событие подавляется → сокет не
переоткрывается. Это самостоятельный сетевой кандидат, не связанный с развилкой
`StdNetBind`/`ClientBind`. Фикс GRO вылечил симптом полностью, кандидат не понадобился.

Возражение против GRO-версии, которое снимает repro: если баг чисто в
GOOS-логике, он должен бить download и на стабильной сети, не только на сотовой.
Если на стабильной сети download жив — либо GRO коалесит по-разному на разных
интерфейсах, либо GRO не единственная причина (тогда вес смещается к кандидату №2).

---

## План проверки (эксперимент, не релиз)

Один дискриминирующий замер, изолирующий именно RX:

0. **(Бесплатно, без сборки ядра) Сначала снять факт `rxOffload`.** Залогировать
   фактический возврат `supportsUDPOffload(conn)` → `(txOffload, rxOffload)` на
   целевом Android. Это дискриминирует всю GRO-гипотезу до любого патча:
   - `rxOffload == false` → GRO на этом ядре не активируется, корень №1 мёртв без
     repro; вес немедленно уходит на кандидат №2 (тихий хэндовер).
   - `rxOffload == true` → GRO взведён, переходим к шагу 1 (изолировать именно RX).

1. Запатчить `conn/controlfns_linux.go`: пропускать `setsockopt(UDP_GRO)` при
   `runtime.GOOS == "android"` (TX/GSO не трогать, чтобы `txOffload` оставался
   `true` и эксперимент проверял только RX). Тогда `rxOffload` читается `false` и
   приём идёт обычным путём.
2. Собрать ядро и воспроизвести no-detour WG-endpoint на любом Android
   (эмулятор/устройство — баг детерминирован в коде, оператор не нужен), снять
   download под плотным потоком.
3. Желательно — пакетная проверка: отдаёт ли `recvmsg` датаграммы >MTU на
   этом сокете (подтверждает, что GRO коалесит).

Исходы:
- download починился при живом upload → корень = GRO-на-android подтверждён, и
  минимальный фикс найден тем же шагом;
- не починился → переходим к кандидату №2 (тихий хэндовер).

---

## Решение

Корень подтверждён на железе: probe v2.1 показал `rxoffload=true` и `dispatch=single`.

**Фикс на базе 1.13:** `UDP_GRO`-setsockopt (`controlfns_linux.go`) и чтение `rxOffload`
(`features_linux.go`) гейтятся за `!android`, чтобы `StdNetBind` на android не объявлял
offload, который не умеет разбирать. Это откатывает android на «без offload» — поведение,
идентичное рабочему detour-пути. Download вырос с 0.44 до 20.7 Mbps, вровень с контрольной
нодой. Фикс вмержен в `lx` (submodule `fb8d8d8`).

**С 1.14 патч не нужен.** При миграции на wireguard-go v0.0.3 (re-graft submodule) исправление
стало апстримным: коммит upstream `24ea133 «conn: harmonize GOOS checks between "linux" and "android"»`
добавил `|| runtime.GOOS == "android"` в гейты приёмного пути `conn/bind_std.go` (строки
206/215/267/323/458). Наш guard при миграции снят.

**На линии 1.15 с 2026-12-24** нет ни `StdNetBind`, ни `ClientBind`: сокет открывает `sing-wireguard`, и у linux с
android один файл
([`udp/batch_linux.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/batch_linux.go), имя относит к нему и android).
`newBatchConn` включает `UDP_GRO`, `readPackets` режет пришедшее по размеру сегмента из управляющего сообщения; на
`runtime.GOOS` не смотрит ни та, ни другая, поэтому split-brain этой задачи в таком виде вернуться не может. Если ядро
отказывает в offload на приёме, GRO выключается и чтение продолжается. Сокет, открытый через `detour`, идёт тем же
путём, только если detour вернул голый `*net.UDPConn`; любой другой читается через `sing`, без кода offload.
Проверено по коду, не на устройстве.

> ⚠️ На линии 1.14 GRO на Android включается (`controlfns_linux.go:104`, без android-guard) и разбирается
> upstream-кодом, поэтому ему нужен большой `MaxSegmentSize=65535`
> (`device/queueconstants_android.go`). Откат `MaxSegmentSize` до 2200 ради памяти снова уронит
> скорость download. Нагрев памяти от многих WG-устройств лечить их числом, а не размером буфера.
> На 1.15 чтение с GRO по той же причине берёт буфер 64 КиБ.

Фикс «добавить RX self-disable в linux-ветку» на базе 1.13 был бы no-op: эта ветка на
android — мёртвый код. Корень — split-brain GOOS, а не отсутствие fallback.

---

## Критерии приёмки

- [x] No-detour WG-endpoint на Android даёт download, сопоставимый с `detour: direct`.
- [x] Фикс не ломает offload/производительность на Linux (не-android) —
      гейт за `!android`, а не глобальное отключение.
- [x] Регресс: plain WG и AmneziaWG endpoint; single-peer (`isConnect`) и
      multi-peer (`ListenPacket`) пути.
- [x] Юнит/интеграционный тест на coalesced-receive (его не было, и
      дефект прошёл незамеченным) — не нужен: патч снят при миграции на 1.14, фикс стал апстрим-родным

---

## Источники (проверено по живому коду)

Файлы и строки — базы 1.13, на которой дефект нашли.

- `transport/wireguard/endpoint.go:200-215` — развилка StdNetBind vs ClientBind.
- `common/dialer/wireguard.go`, `default.go:374` — `WireGuardListener` / `WireGuardControl`.
- `common/dialer/detour.go:82` — `DetourDialer.Upstream()` → direct.
- `sing/common/upstream.go:13` — `common.Cast` рекурсия по `Upstream()`.
- `transport/wireguard/client_bind.go:53-99` — `isConnect` Dial vs Listen, кэш `c.conn`.
- `conn/controlfns_linux.go:40,47` — PKTINFO под `runtime.GOOS != "android"` guard;
  `controlfns_linux.go:64` — `setsockopt(UDP_GRO,1)` без android-guard'а.
- `conn/features_linux.go:32-36` — `supportsUDPOffload` читает `UDP_GRO` назад,
  `rxOffload = (opt == 1)` (рантайм-зависимо от ядра).
- `conn/bind_std.go:212,221,272,328,463` — диспетчер offload под `runtime.GOOS=="linux"`.
- `conn/control_linux.go` (`linux && !android`) vs `control_default.go` (stub на android).
- `device/receive.go` — coalesced-блоб трактуется как один пакет.
- `route/network.go:340,368` — `ProtectFunc == AutoDetectInterfaceFunc` на android.
- `experimental/libbox/monitor.go:95-98` — моб. монитор дедупит по Name+Index.
