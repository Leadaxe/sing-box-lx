# SPEC: 153 — AWG_MASQUERADE_OVER_DETOUR

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [003-AWG](../../FEATURES/003-AWG/FEATURE.ru.md) (маскировочная пачка перед хендшейком); затронута [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md) (ключ `lx.quic_sniff_decoy` [задачи 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) расширен на AWG) · [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) + F (feature) — AWG-endpoint с маскировкой через `detour` на сниффящий релей не поднимается; новый ключ `lx.awg_masquerade` |
| Статус | C (complete) — впервые вышло в `v1.14.4-lx.31`; ключ `lx.awg_masquerade` удалён в [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) (владелец 2026-11-07): любое значение — ошибка загрузки, пачка шлётся на любом пути; байт перед пачкой идёт теперь по `lx.sniff_guard` (§0). На закрытие 2026-11-04/05: хук форка, ключ, фильтр пачки, зонд пути, юниты форка и lx-слоя (`c7f24d3f8`); loopback-стенд 2026-11-05 (Xray `v26.10.31`, `destOverride` с `quic`, без `routeOnly`): все восемь строк матрицы как в §4.3 — контроль `all`+`off` 0/3 с подменой назначения в логе Xray, `direct`+`off` (дефолты на ту дату) 3/3 без пачки, `all`+`detour` 3/3 с байтом, прямой путь 3/3 с байтом и без, чистый WG через релей 3/3 (§6); issue #64 закрыт |
| Ветка | `lx`; форк `submodules/wireguard-go` ветка `lx-awg2-v007`; на линии 1.15 код — в `transport/wireguard` |
| Build-tag | — (`option`, `common/lxdatagram`, `transport/wireguard` собираются всегда; `with_awg` нужен, чтобы AWG-поля вообще прошли загрузку) |
| Источник | [Issue #64](https://github.com/Leadaxe/sing-box-lx/issues/64) (владелец, 2026-11-04) по двум независимым полевым отчётам из Telegram LxBox 2026-11-03 |
| Связано | [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) (§5.2 — тот же случай, тогда оставленный конфигу; байт-обманка), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) (per-handshake приманка `ip=quic`, `SetDecoyPacketsFunc`), [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.ru.md) (AWG через WG-detour), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) (проверка «сокет ядра» на conn как надиалено) |

## Оглавление

- [0. TL;DR](#0-tldr)
- [1. Полевые отчёты (Telegram LxBox, 2026-11-03)](#1-полевые-отчёты-telegram-lxbox-2026-11-03)
- [2. Механизм](#2-механизм)
- [3. Почему через `detour` пачка снимается, а не только прикрывается байтом](#3-почему-через-detour-пачка-снимается-а-не-только-прикрывается-байтом)
- [4. Реализация](#4-реализация)
- [5. Конфиг](#5-конфиг)
- [6. Проверка](#6-проверка)
- [7. Файлы](#7-файлы)

## 0. TL;DR

**Как сейчас.** Ключ `lx.awg_masquerade` удалён в [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) (владелец 2026-11-07), любое
значение — ошибка загрузки `lx.awg_masquerade is removed: the AmneziaWG masquerade burst is sent
on every path`. Маскировочная пачка идёт на любом пути. Случай этой задачи, `detour` на сниффящий релей, закрывает
`lx.sniff_guard`: когда метка `quic` у пути сокета велит защищать методом `decoy_first_byte`, перед пачкой, которая начинается
QUIC-образно, идёт однобайтовая датаграмма. Фильтр — `transport/wireguard/handshake_burst_lx.go` (§4.1–4.2). Ключи, доводы за
снятие пачки, таблица взаимодействия и стенд (§3, §4.3, §5, §6) описаны такими, какими были в lx.31–lx.32; реализация того времени — в
[HISTORY.md](HISTORY.md).

AmneziaWG-endpoint с маскировкой (`ip=quic` или статичный `i1`) через `detour` на VLESS/Xray
не поднимается, тот же endpoint напрямую и чистый WireGuard через тот же `detour` работают.
Приманка — настоящий QUIC Initial с SNI из `id`, и она первая датаграмма UDP-ассоциации;
QUIC-сниффер Xray её разбирает и при `destOverride: ["quic"]` без `routeOnly` переписывает
назначение всей ассоциации на этот SNI — хендшейк AWG за ней уходит на чужой домен.

Сделано было два изменения, оба в lx-слое:

1. `lx.awg_masquerade`: `all` (дефолт) / `direct`. В режиме `direct` через `detour`
   маскировочная пачка (per-handshake приманка, `i1`…`i5`, junk `Jc`) не шлётся вовсе; протокольные поля, которые
   сервер проверяет (`S1`–`S4`, `H1`–`H4`, защита заголовка AWG 3.x, паддинг, хвосты), не тронуты.
2. `lx.quic_sniff_decoy` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)) достаёт до AmneziaWG: когда пачка отправляется и начинается с
   QUIC-образного пакета, а режим выбирает этот путь, перед ней идёт та же однобайтовая датаграмма.

Они были независимы. Дефолты (`all` + `off`) — поведение до задачи: пачка идёт на любом пути
(решение владельца 2026-11-05), и случай с `detour` на сниффящий релей закрывался конфигом —
пунктом 1 (`direct`) или пунктом 2 (пачка остаётся, перед ней байт); кто сидит за домашним роутером со сниффящим
прокси на прямом пути, включал 2 в `direct`/`all`, как для MASQUE.

## 1. Полевые отчёты (Telegram LxBox, 2026-11-03)

- Тестер A: публичные VLESS из нескольких списков как `detour`, WARP AWG и затем собственный
  WireGuard-сервер с AWG-маскировкой как endpoint. Чистый WG через `detour` подключается; AWG через
  тот же `detour` — нет, на всех версиях клиента (включая сборку месячной давности), всех серверах
  и endpoint'ах. Один раз утром поднялся на одном сервере и больше никогда.
- Тестер B: свой платный VLESS, WARP AWG с обфускацией как endpoint: «AWG с обфускацией через
  цепочку тоже не работает», напрямую — «везде».

Матрица июньского issue #2 (AWG с `detour` на WG/AWG вешал ядро): тогда AWG → VLESS работал.
Профили WARP AWG несли только junk (`Jc/Jmin/Jmax`), без `i1`; случайный junk как QUIC не
разбирается. Приманка `ip=quic` появилась позже ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md), per-handshake генерация в lx.13), и
генераторы WARP теперь выдают `i1`. Это сходится с «в июне работало, сейчас мертво на любой версии
клиента»: триггер — содержимое первой датаграммы, а не регресс клиента.

## 2. Механизм

Порядок пачки хендшейка (`awgLayer.burst` и `linkPeer.sendInitiation` на линии 1.15,
`SendHandshakeInitiation` в `submodules/wireguard-go/device/send.go` на 1.14 — порядок один):

1. per-handshake приманка `ip=quic` ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md));
2. шаблоны `i1`…`i5`; профиль `dns`, `stun` или `sip` стоит на месте `i1`;
3. `Jc` случайных junk-датаграмм;
4. сама инициация (`[S1 padding][initiation][trailer]`).

Каждая запись — отдельная датаграмма. С `ip=quic` первая датаграмма, которую вообще видит
detour-conn, — QUIC Initial с ClientHello и SNI из `id`.

Xray сниффит первый payload UDP-сессии (`app/dispatcher`), пробует QUIC-сниффер независимо от
порта назначения, и при `quic` в `destOverride` без `routeOnly` подменяет назначение на SNI.
Дальнейшие датаграммы той же ассоциации идут туда же: хендшейк WireGuard уходит на `<id>:<порт>`
и до сервера не доходит. Если первая датаграмма — инициация, сниффер не узнаёт её, подмены нет,
всё работает. Это объясняет каждую строку отчётов, включая «странный» сервер, где поднялось
(`routeOnly: true` или нет `quic` в `destOverride`). Порт не важен: QUIC-сниффер работает на любом
UDP-порту, поэтому собственный сервер тестера A на не-443 падает так же.

Разбор на loopback-стенде и лог Xray с подменённым назначением — [SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §5.2.

## 3. Почему через `detour` пачка снимается, а не только прикрывается байтом

Маскировка нужна на первой миле. Через `detour` первая миля видит внешний протокол (VLESS, WG,
Hysteria…), а не внутреннюю пачку, так что там она ничего не защищает и стоит:

- трафик: Initial ~1200 байт, до пяти `i`-пакетов и до `Jc` junk-датаграмм до `Jmax` байт на
  каждый хендшейк, повторно на каждом ретрае и rekey; внутри WG-`detour` — под урезанным MTU;
- диагностика: дамп на сервере или лог прокси показывает приманки и резолв подставных SNI вместо
  чистого хендшейка WireGuard;
- надёжность: однобайтовая обманка полагается на то, что прокси смотрит только первую датаграмму;
  снятие пачки не полагается ни на что.

Протокольные поля остаются, потому что их проверяет сервер: паддинг `S1`–`S4`, типы `H1`–`H4`,
`header_protection_key` AWG 3.x, `content_padding_addition`, `random_trailers`, тайминги.
Снимается только то, что сервер игнорирует: приманки, `i`-пакеты, junk.

Байт перед пачкой нужен в двух случаях: `awg_masquerade=all` через `detour` (пользователь хочет пачку
внутри туннеля по своим причинам) и прямой путь за домашним роутером со сниффером — случай
`direct`/`all` [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) для MASQUE. DPI, который классифицирует по самому Initial, на лишнюю
датаграмму не реагирует; сниффер, который смотрит только первую, до Initial не доходит. Свидетельств, что лишний байт сам по себе
сигнатура, нет, поэтому ручка предлагается, не навязывается.

## 4. Реализация

### 4.1 Место фильтра в пачке

`linkPeer.sendInitiation` ([`link_lx.go`](../../../transport/wireguard/link_lx.go)) берёт пачку у `awgLayer.burst` голыми
датаграммами в порядке §2, отдаёт её фильтру (`Link.guard`), отправляет то, что он вернул, каждую датаграмму отдельной
отправкой, а за ними инициацию. Первая неудачная отправка обрывает попытку. Без фильтра пачка идёт как собрана. Слой не знает
ни о путях, ни о ключах, фильтр — о параметрах AmneziaWG: `S1`–`S4`, `H1`–`H4`, защита заголовка и хвосты ложатся на инициацию
после него.

### 4.2 `transport/wireguard` — фильтр и путь

- `handshake_burst_lx.go` — `newHandshakeBurstFilter(node, path, logger)`: `node` — ручка endpoint'а в `lx.sniff_guard`, `nil`,
  если блок его не покрывает, и тогда фильтр не ставится. Пустая пачка, пачка, которая начинается не QUIC-образно (long header
  0x80 + fixed bit 0x40, RFC 9000 §17.2), и ошибка `path` оставляют пачку как есть. Иначе читается метка пути (`Node.Peek`), и
  при методе `decoy_first_byte` впереди встаёт байт.
- Решение берётся один раз на поколение сокета: повтор хендшейка идёт в тот же UDP-поток, и релей уже решил. Исход хендшейка
  меток не двигает. Endpoint без `detour` читает метку на каждом хендшейке.
- `link_detour_lx.go` — `detourDialer.path`: фильтр спрашивает о пути раньше, чем первая датаграмма открыла сокет, поэтому сокет
  открывается заранее и ждёт, а `ListenPacket` отдаёт его транспорту. После неудачной отправки, переоткрытия и усыпления
  следующий вопрос открывает новый.
- Путь — свойство conn, а не конфига (`lxdatagram.GuardPath`): `detour` на `direct` и `detour` на группу
  (selector, urltest, любой вложенности), в которой сейчас выбран `direct`, дают сокет ядра и
  считаются прямым путём; та же группа на прокси — detour, со следующего дайла. Без `detour` путь прямой.
- `common/lxdatagram/kernel.go` — `IsKernelSocket`, `IsKernelPacketConn`: спуск по прозрачным
  обёрткам до `syscall.Conn` — заменяемые ридеры, простые пакетные адаптеры, в которые группа
  заворачивает `ListenPacket`-сокет участника, счётчики power-report дефолтного дайлера.

Тесты: `handshake_burst_lx_test.go` — байт по метке (`TestHandshakeBurstFilterByLabel`), фильтр только у покрытого endpoint'а, одно
решение на поколение сокета, байт только перед QUIC-образной пачкой, ошибка пути, отложенный сокет (`TestDetourPath`);
`TestSniffDecoyAheadOfBurst` в `link_lx_test.go` — по настоящему UDP: байт, `i1`, инициация, один дайл.
`common/lxdatagram/kernel_test.go` — сокет под одним и двумя селекторами и под счётчиками это сокет ядра, conn прокси под теми
же обёртками — detour.

### 4.3 Таблица взаимодействия

Два ключа из lx.31–lx.32, оба с тех пор удалены:

| Путь | `awg_masquerade` | `quic_sniff_decoy` | Первые датаграммы |
|---|---|---|---|
| direct | direct / all | off / detour | приманка, i1…, junk, init |
| direct | direct / all | direct / all | байт, приманка, i1…, junk, init |
| detour | direct | любой | init |
| detour | all | off / direct | приманка, i1…, junk, init (поведение до задачи) |
| detour | all | detour / all | байт, приманка, i1…, junk, init |

Сейчас строк осталось две, на любом пути: с байтом, когда `lx.sniff_guard.quic` велит защищать путь методом
`decoy_first_byte`, и без него.

## 5. Конфиг

Ключ описан таким, каким был в lx.31–lx.32; сейчас он — ошибка загрузки (`option/lx.go`, `LXRemovedAWGMasquerade`), как и
`lx.quic_sniff_decoy`. Байт настраивается в `lx.sniff_guard`, см. [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) и
`docs-lx/lx-config.ru.md`.

Ключ стоял в корневом блоке `lx` ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md)), рядом с `quic_sniff_decoy`, глобальный для всех AWG-endpoint'ов:

| Значение | Пачка отправляется |
|---|---|
| `"all"` / `true` / нет ключа (**дефолт**) | на любом пути, в том числе через `detour` |
| `"direct"` / `false` | только на сокете ядра (без `detour`, `detour` на `direct` или `detour` на группу, в которой сейчас выбран `direct`); через прокси/туннель — одна инициация |

```json
"lx": { "awg_masquerade": "direct" }
```

Разбор был как у `quic_sniff_decoy`: строка-enum, bool принимался для симметрии и писался обратно
режимом; `all` канонизировался в отсутствие ключа; неизвестное значение — ошибка загрузки.
`lx.quic_sniff_decoy` нового ключа не получал: его режимы применялись к AWG-пачке как есть.

## 6. Проверка

Всё в этом разделе прогнано на линии 1.14, на форке `wireguard-go`; стенд с Xray на `sing-wireguard` не повторялся.

Сделано 2026-11-04: юниты форка и lx-слоя, `go vet`, сборка под `LX_TAGS` и без `with_awg`.

Loopback-стенд 2026-11-05 на Mac владельца — стенд [SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §5.2 (генератор, ключи, Xray-релей `v26.10.31` с `destOverride` `http`/`tls`/`quic`, `routeOnly: false`, `finalRules` allow 127/8), сборка рабочего дерева `c7f24d3f8`: sing-box WireGuard-сервер на `127.0.0.1:51153`, клиентский endpoint `jc 4/40/70`, `ip: quic`, `id: nonexistent.invalid`, `ib: chrome`, через vless-релей (XUDP, в одной строке — без упаковки) или напрямую; три HTTP-запроса через туннель к мишени в LAN. Счётчики из trace-лога клиента и лога Xray (`failed to open connection to udp:nonexistent.invalid:51153` = подмена назначения).

| Путь | `awg_masquerade` | `quic_sniff_decoy` | Результат | Пачка снята | Байт | Подмена в Xray |
|---|---|---|---|---|---|---|
| detour | all (дефолт) | off (дефолт; поведение до задачи) | 0/3 | — | — | 8 |
| detour | direct | off (дефолт) | 3/3 | да | — | 0 |
| detour, без упаковки | direct | off | 3/3 | да | — | 0 |
| detour | all | detour | 3/3 | — | да | 0 |
| detour | all | direct | 0/3 | — | — | 8 |
| прямой | direct | direct | 3/3 | — | да | 0 |
| прямой | direct | off | 3/3 | — | — | 0 |
| detour, чистый WG | — | — | 3/3 | — | — | 0 |

Каждая строка — как в таблице §4.3. Устройство не прогонялось; шаги из issue #64 для полевого разбора:

1. Свой VLESS (Xray) с `sniffing: { enabled: true, destOverride: ["quic"] }` без `routeOnly`.
2. AWG-endpoint с `ip=quic`, `ib=chrome`, `Jc=4`, штатные `H1`–`H4`, `S1=S2=0`, пир — свой
   WireGuard-сервер; `detour` = этот VLESS.
3. До изменения: хендшейк не проходит; `tcpdump` на WireGuard-сервере ничего с хоста VLESS;
   хост VLESS резолвит SNI приманки.
4. После, `awg_masquerade=direct`: хендшейк с первой попытки; дамп на сервере — только инициация и транспорт с
   хоста VLESS, ничего из пачки.
5. Дефолты (`awg_masquerade=all`, `quic_sniff_decoy=off`): падает как раньше.
   `awg_masquerade=all`, `quic_sniff_decoy=detour`: поднимается; дамп на входе VLESS — байт,
   Initial, junk, инициация.
6. Прямой путь, `quic_sniff_decoy=direct`: байт перед Initial, хендшейк проходит; прямой путь с
   `off` — побайтово сегодняшняя пачка.
7. Чистый WG через тот же `detour` — без изменений во всех режимах.

## 7. Файлы

- `transport/wireguard/handshake_burst_lx.go`, `handshake_burst_lx_test.go` — фильтр
- `transport/wireguard/link_lx.go` — `sendInitiation`, `sendBurst`, установка в `NewLink`, `burstDestination`
- `transport/wireguard/link_detour_lx.go` — путь и отложенный сокет
- `transport/wireguard/awg_layer.go` — `burst`
- `common/lxdatagram/decoy.go` — `SniffDecoy`, `GuardPath`; `kernel.go`, `kernel_test.go` — `IsKernelSocket`,
  `IsKernelPacketConn`
- `common/lxsniffguard` — метки, `Node.Peek`
- `option/lx.go` — `LXRemovedAWGMasquerade`, `LXRemovedQUICSniffDecoy`: удалённые ключи дают ошибку
- [HISTORY.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) и [SPEC.ru.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) задачи 060 — §5.2 ссылается сюда
- `SPECS/FEATURES/003-AWG/FEATURE.ru.md` — раздел «Маскировочная пачка и `detour`», строка задачи
