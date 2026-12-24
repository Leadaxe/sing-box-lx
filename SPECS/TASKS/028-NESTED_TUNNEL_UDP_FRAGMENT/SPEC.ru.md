# SPEC: 028 — NESTED_TUNNEL_UDP_FRAGMENT

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — вложенные туннели (AWG/WG/MASQUE через `detour`) не ходят на устройстве; direct-ноды через тот же detour работают |
| Статус | C (complete) — фикс реализован, стенд зелёный (юнит DF-флага + e2e AWG-over-AWG); field-тест на устройстве снят владельцем 2026-09-24 (в поле с `v1.14.0-lx.13` без жалоб) |
| Владелец конфигурации | Поведение `udp_fragment` по умолчанию для `wireguard`-endpoint и клиента MASQUE: endpoint `masque-client` на линии 1.15, outbound `masque` на 1.14 (протокольный default, само поле — upstream). Взаимодействие «вложенный туннель ↔ detour ↔ MTU» — эта спека |
| Связано | Начало линии «размер пакета на отправке против туннеля ниже»: → [073](../073-CHAIN/HISTORY.md#task-073) §3.5 (MTU звеньев `chain`) → [120](../120-MTU_ALIGN/HISTORY.md#task-120) (`lx.mtu_align` под обычным `detour`, issue #37) → [144](../120-MTU_ALIGN/HISTORY.md#task-144) (границы ёмкости, пол 1280, `s4`). Не та линия: [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) — приём, один оверсайз-пакет через потоковый `detour` закрывал QUIC-транспорт; здесь и далее читатели (ядро ОС, netstack) усекают молча |

## Оглавление

- [0. TL;DR](#0-tldr)
- [1. Симптом (устройство)](#1-симптом-устройство)
- [2. Математика пакетов](#2-математика-пакетов)
- [3. Первопричина и фикс](#3-первопричина-и-фикс)
- [4. Что доказано стендами](#4-что-доказано-стендами)
- [5. Residual (наблюдать в field)](#5-residual-наблюдать-в-field)
- [6. Field-план (CPH2411)](#6-field-план-cph2411)
- [7. Инварианты](#7-инварианты)
- [8. Ссылки](#8-ссылки)

## 0. TL;DR

Вложенный туннель (AWG/WG/MASQUE через `detour`) на устройстве не поднимался или
поднимался и не нёс данные. Нижнее UDP-плечо detour-цепочки — единственное с
реальным сокетом — открывает `common/dialer`, а он по умолчанию запрещает
IP-фрагментацию
([default.go](../../../common/dialer/default.go), `NewDefault`: нет
`UDPFragmentDefault` → `control.DisableUDPFragment()`, т.е.
`IP_MTU_DISCOVER=IP_PMTUDISC_DO` на linux/android, `IP_DONTFRAG` на darwin).
Upstream протоколы, которые заведомо шлют крупные датаграммы
(direct/hysteria/hysteria2/tuic), от этого отказываются
(`options.UDPFragmentDefault = true`), а `wireguard`-endpoint и
`masque`-outbound — не отказывались.

Для плоского WG это незаметно: датаграмма ≤ MTU+60 обычно влезает в путь. Для
вложенных туннелей оверсайз внешней датаграммы — норма (см. математику §2):
инкапсуляция добавляет +60…+120 байт к уже полноразмерному внутреннему пакету.
С DF такая датаграмма молча теряется (локальный `EMSGSIZE: message too
long` либо DF-дроп на маршруте с зарезанным ICMP) — внутренний туннель
«не встаёт» или встаёт и не несёт данные.

**Фикс:** `wireguard`-endpoint и клиент MASQUE (`masque-client` на 1.15, outbound `masque` на 1.14) ставят
`UDPFragmentDefault = true` — внешний сокет остаётся способным фрагментировать
(поведение самого wireguard-go, который DF никогда не форсировал). Явный
`"udp_fragment": false` в конфиге по-прежнему возвращает DF. Остальные
протоколы не затронуты.

Результат: masque/awg/wg смешиваются в detour в любых комбинациях.
Промежуточное плечо (userspace-стек detour-эндпоинта: `tun.Go` на линии 1.15, gVisor на 1.14) фрагментирует оверсайз само
(§4: на 1.14 доказано стендом, на 1.15 — по коду), нижнее — на уровне ОС.

---

## 1. Симптом (устройство)

Конфиг: `awg2-home` (`type: wireguard` + AWG, `mtu: 1280`, `s4: 60`),
MASQUE-ноды `mtu 1280`, вложенные AWG-ноды.

| Конфигурация | Результат |
|---|---|
| MASQUE / AWG напрямую (без detour) | ✅ работает |
| MASQUE (h3/h2) через `detour: awg2-home` | ❌ не встаёт |
| AWG через `detour: awg2-home` (AWG-in-AWG) | ❌ не встаёт / не несёт данные |
| direct-нода через тот же detour | ✅ работает (мелкие датаграммы) |

Документированный локальный вариант того же класса (без detour): AWG с
завышенным `mtu` при `s4>0` — handshake проходит, данные нет:
`failed to send data packets: … sendmsg: message too long` (см.
[lx-config.md §MTU](../../../docs-lx/lx-config.ru.md)). Это тот же DF: с
`IP_PMTUDISC_DO` ядро отвергает датаграмму крупнее MTU вместо фрагментации.

## 2. Математика пакетов

Оверхед на инкапсуляцию: WG data = 16 (header) + 16 (poly1305) с паддингом до
16; AWG добавляет `s4` junk-байт на каждый data-пакет; IPv4/UDP = 28.

Вложение с одинаковым MTU (типовой пользовательский конфиг, 1280/1280):

```
внутренний IP-пакет 1280
→ AWG data: pad(1280)=1280 +32 +s4(60) = 1372  (UDP-payload в detour-стек)
→ 1372 > 1280−28=1252 → стек detour ФРАГМЕНТИРУЕТ на 2 IP-пакета ≤1280
→ каждый фрагмент шифруется внешним туннелем: ≤1280+32(+s4_outer)+28 на провод
```

Нижнее плечо без вложения, но с s4: `1420+32+60+28 = 1540 > 1500` — DF-дроп
даже на чистом Ethernet. С `mtu 1280`: `1280+32+60+28 = 1400` — влезает в
1500, но не влезает в типичные мобильные/PPPoE/CGNAT-пути с path-MTU
меньше 1400. QUIC Initial внутреннего MASQUE (1242+28=1270 ≤ 1280) едет
целиком и даёт внешнюю датаграмму ровно 1400 → на «коротком» пути дропается
каждый handshake-пакет → `dial quic: timeout`.

## 3. Первопричина и фикс

Цепочка: `NewEndpoint` → `dialer.NewWithOptions(options.DialerOptions)` →
без `UDPFragmentDefault` в `NewDefault` ([default.go](../../../common/dialer/default.go))
оба контрола (dialer и listener) получают `DisableUDPFragment()`. Флаг
доезжает до каждого реального сокета endpoint'а:

- **Без detour:** сокет открывает сам `sing-wireguard`, слушающий или соединённый, и в обоих случаях ставит
  `UDPListenerControl()` собственного дайлера endpoint'а
  (`udpDialer` в [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go));
- **Detour, под которым реальный сокет:** `ListenPacket` аутбаунда из detour, с умолчанием протокола этого
  аутбаунда.

На линии 1.14 это были `StdNetBind` и `ClientBind` из `wireguard-go`.

Фикс (по образцу hysteria2/tuic/direct):

| Файл | Что |
|---|---|
| [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go) | `options.UDPFragmentDefault = true` в начале `NewEndpoint` |
| [protocol/masque/client.go](../../../protocol/masque/client.go) | `options.UDPFragmentDefault = true` перед созданием дайлера (QUIC-паритет с hysteria2/tuic; ceiling пакета 1452 > коротких path-MTU); на 1.14 — `protocol/masque/outbound.go` |

Это протокольный default: явный `"udp_fragment": false|true` пользователя
сильнее (`UDPFragment *bool` имеет приоритет).

Detour-плечи фикс не трогает: там нет реального сокета (коннекты userspace-стека — `tun.Go` на 1.15, gVisor `gonet` на 1.14;
socket-контролы не применяются), и оверсайз стек фрагментирует сам.

## 4. Что доказано стендами

### 4.1 Юнит: DF-флаг на реальном сокете

[common/dialer/udp_fragment_lx_test.go](../../../common/dialer/udp_fragment_lx_test.go)
(+ пер-OS `getsockopt`-хелперы darwin/linux) — оба пути (`DialContext` и
`UDPListenerControl`+`ListenConfig`):

- дефолт без опций → DF установлен (пин upstream-поведения);
- `UDPFragmentDefault=true` (это ставят endpoint/masque) → DF снят;
- явный `udp_fragment` бьёт протокольный default в обе стороны.

### 4.2 e2e: AWG внутри AWG через detour

[test/wireguard_detour_lx_test.go](../../../test/wireguard_detour_lx_test.go) —
два in-process box-инстанса на loopback: socks → **awg-inner** (jc/s1/s2/s4=60/
h1..h4) → `detour` → **awg-outer** (свои jc/s1/s2/h1..h4) → реальный UDP-сокет →
сервер-box (оба endpoint'а в listen-режиме, hairpin-роутинг до эхо-сервера).
TCP+UDP ping-pong и large-data в обе стороны:

| Режим | outer/inner MTU | Путь внутренней датаграммы | Результат |
|---|---|---|---|
| fits | 1420/1280 | 1372 ≤ 1392 — целиком | ✅ PASS |
| fragments | 1280/1280 | 1372 > 1252 — IP-фрагментация на detour-стеке + сборка на той стороне, в обе стороны | ✅ PASS |

Результаты сняты на линии 1.14, на `wireguard-go` и gVisor. У тест-модуля свой `go.mod`, строки `replace` главного модуля
он не наследует; на линии 1.15 в `test/go.mod` нет ни одной для наших форков, а `transport/wireguard` требует форк
`sing-wireguard`, поэтому стенд там не соберётся, пока эти строки не добавят. На новой библиотеке он не прогонялся.

### 4.3 Наследованная loopback-матрица (расследование июль 2026)

Проверенные факты предыдущего расследования, на которые опирается эта спека:

- **gVisor-стек detour'а фрагментирует оверсайз-UDP, не дропает**: для локально
  сгенерированного UDP `ErrMessageTooLong` требует DF и
  `IsForwardedPacket`; локальный пакет без DF → `handleFragments`. Порог при
  MTU 1280: payload ≥ 1253. Это линия 1.14. На 1.15 `tun.Go` из sing-tun делает то же, проверено по
  коду: `GoUDPConn.transmit` (`stack_go_udp_socket.go`) отправляет пакет длиннее MTU через
  `goWriteFragmented` фрагментами IPv4 или IPv6; порог при MTU 1280 тот же, payload ≥ 1253 для IPv4.
  На стенде не прогонялось.
- **MASQUE-over-WG-detour на loopback зелёный при всех MTU** {1420, 1280,
  1000}, включая фрагментацию Initial при mtu=1000 → in-process код
  MASQUE/detour исправен. Сам баг loopback не воспроизводит:
  MTU lo = 16384, нижнее плечо там никогда не оверсайз — поэтому отказ
  наблюдался только на реальном пути.
- Стендовая ловушка: inner-dst на loopback дропается gVisor'ом WG-сервера как
  martian — в стендах inner-адреса не-loopback. На линии 1.15 не проверено.

## 5. Residual (наблюдать в field)

- **quic-go DPLPMTUD через detour**: форк объявляет `supportsDF=true` для conn
  без `SyscallConn` (detour отдаёт именно такой), MASQUE не задаёт
  `DisablePathMTUDiscovery` → после handshake зонды растут до 1452. Со снятым
  DF на нижнем плече оверсайз-зонд фрагментируется и доходит, поэтому оценка MTU
  может завышаться, а трафик — идти фрагментированным. Если field покажет
  деградацию — отдельной задачей
  detour-aware `DisablePathMTUDiscovery` (проект был в бэкапе расследования).
- **Перф фрагментации**: 2 датаграммы на пакет на нижнем плече — цена
  работоспособности при неоптимальных MTU. Рекомендация пользователям:
  внутренний `mtu ≤ внешний − 60 − s4_внутр` убирает фрагментацию
  (см. [lx-config.md §MTU](../../../docs-lx/lx-config.ru.md)).

## 6. Field-план (CPH2411)

Не проводился: снят владельцем 2026-09-24; план остаётся как рецепт проверки, если появится жалоба.

Debug API :9269 (`adb forward tcp:9269 tcp:9269`, Bearer-токен у пользователя).
До фикса: MASQUE/AWG через `detour: awg2-home` — `dial quic: timeout` /
туннель без данных; после: сессии встают и несут трафик. Локальный маркер
старого поведения в логе ядра — `sendmsg: message too long` (исчезает).
Проверить обе комбинации: MASQUE-over-AWG и AWG-over-AWG, плюс регресс
плоских нод через тот же detour.

## 7. Инварианты

- Явный `udp_fragment` из конфига всегда сильнее протокольного default.
- Прочие протоколы: дефолты не изменены (hy2/tuic/direct и так true, остальные
  false).
- Detour-плечи (userspace-стек) не затронуты; s4-junk не ослаблен; MTU-эвристики AWG
  (default 1280 при `s4>0`, startup-warning) не изменены.
- MASQUE direct: QUIC сам держит датаграммы ≤1452 — снятие DF меняет только
  судьбу пакетов на путях с MTU < ~1480 (было — дроп, стало — фрагментация).

## 8. Ссылки

- [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.ru.md) — снятый guard AWG-over-WG (без него вложение вообще не стартовало)
- [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) — MASQUE-outbound (владелец masque-конфига)
- [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) / [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) — предыдущие слои AWG-datapath
- [docs-lx/lx-config.md §MTU](../../../docs-lx/lx-config.ru.md) — бюджет MTU и рекомендация 1280
