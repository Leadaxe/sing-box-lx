# SPEC: 085 — SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — дефект библиотеки sing (апстрим): клиент SOCKS5 после UDP ASSOCIATE диалит релей по BND.ADDR из ответа как есть; при `0.0.0.0`/`::` датаграммы уходят на локальную систему |
| Статус | C (complete) — выпущено в `v1.14.0-lx.39`. Red/green на записывающем dialer, страж на апстримный `socks.Client`, контракт «релей диалится через переданный dialer», живой round-trip через `NewOutbound`, `-race`. Проверено на узлах репортёра (§3.1): у выбранного им узла BND `0.0.0.0`, фикс к нему применим; остаток жалобы серверный (UDP-релей этого узла не отвечает никому). Путь TUN → socks UDP подтверждён на AVD по STUN. Статус D не ставится: сквозной успех на узле с `0.0.0.0` наблюдать нельзя, релей мёртв. Снято 2026-12-14 ([`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98)): апстрим делает то же сам с синка 2026-12-13, см. §6 |
| Связанные | отчёт Cultsonfire (Telegram, 2026-09-14, LxBox 2.23.1, ядро `lx.34`), передан сессией LxBox вместе с дампом; sing `protocol/socks/client.go:161-167`; Xray `proxy/socks/client.go:97-100` |

До фикса клиент sing после UDP ASSOCIATE диалил UDP-релей ровно по адресу из ответа
сервера. Если сервер отвечал `0.0.0.0:port`/`[::]:port` («тот же хост»), TCP
через узел ходил, а UDP молча нет: для Go неопределённый хост означает локальную
систему, и каждая датаграмма уходила на `127.0.0.1`. Xray в этом случае
подставляет адрес прокси. Фикс — та же подстановка в нашем слое: обёртка
dialer'а, которую sing получает в `socks.NewClient`; ни форка sing, ни копии его
кода.

Жалобу репортёра фикс закрывает не целиком: узел, который у него выбран,
отвечает `0.0.0.0`, но его UDP-релей не отвечает ни на каком адресе ни одному
клиенту, включая Xray-правило. Это сторона сервера (§1.3).

Build-tag: нет (базовый socks outbound). Scope: client + core, все
платформы. Дефект есть во всех выпусках до `lx.39`: в `lx.34` sing v0.9.0, в
`lx.38` v0.9.3 — код клиента идентичен.

---

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Решение](#2-решение)
- [3. Верификация](#3-верификация)
- [4. Границы](#4-границы)
- [5. Условие снятия](#5-условие-снятия)
- [6. Чем закрыто в апстриме](#6-чем-закрыто-в-апстриме)

## 1. Проблема

### 1.1 Симптом

LxBox 2.23.1 на ядре `1.14.0-lx.34`, узлы `socks` (version 5, без
`udp_over_tcp`): TCP-соединения ходят, UDP — нет, ошибок в логе нет. Репортёр
сообщает, что в v2rayNG (Xray) UDP через его прокси работает. В конфиге из дампа
все 12 socks-узлов идут через `detour` на WARP (MASQUE) и собраны в группу
`urltest` → `selector`, которая и выбирает активный узел.

### 1.2 Корень: релей диалится по BND.ADDR как есть

`github.com/sagernet/sing` v0.9.3, `protocol/socks/client.go:151-167`
(Version5-ветка `Client.DialContext`), тот же код в v0.9.0 (ядро `lx.34`) и в
апстримной ветке `dev` (последний коммит по файлу 2026-08-21, «Fix socks client
handshake timeout» — нормализации нет):

```go
response, err = ClientHandshake5(tcpConn, command, address, c.username, c.password)
...
udpConn, err = c.dialer.DialContext(ctx, N.NetworkUDP, response.Bind)   // ← как есть
return NewAssociatePacketConn(udpConn, address, tcpConn), nil
```

`response.Bind` — BND.ADDR/BND.PORT из ответа сервера. По RFC 1928 это адрес
релея, но многие реализации (серверы за NAT, домашние роутеры, публичные прокси)
отдают `0.0.0.0` или `::` в смысле «тот же хост, что и управляющее соединение».
Датаграммы пропадают молча по двум причинам:

- **Go шлёт такое на локальную систему.** Документация `net.Dial`: «if the host
  is empty or a literal unspecified IP address, as in ":80", "0.0.0.0:80" or
  "[::]:80" for TCP and UDP … the local system is assumed». Проверено на Mac
  (Darwin 25.3, go1.25.12): `net.Dial("udp", "0.0.0.0:9")` даёт
  `remote=127.0.0.1:9`, `"[::]:9"` — `remote=[::1]:9`. Дайлер ядра
  (`common/dialer/default.go:276-281`) для UDP по IP вызывает обычный
  `net.Dialer.DialContext(ctx, "udp", address.String())` — то же самое; под
  `detour` адрес `0.0.0.0:port` уезжает в detour-плечо и пропадает там.
- **Ошибки нет.** Хендшейк успешен, UDP-сокет «подключён», `WriteTo` возвращает
  успех, ответ не приходит никогда. Наружу это выглядит как мёртвый UDP при
  живом TCP.

Xray (`proxy/socks/client.go`, `main` на 2026-09-14, строки 97-100 и 117-119)
подставляет адрес прокси явно:

```go
if udpRequest.Address == net.AnyIP || udpRequest.Address == net.AnyIPv6 {
	udpRequest.Address = dest.Address
}
udpConn, err := dialer.Dial(ctx, udpRequest.Destination())
```

Проверки порта 0 у Xray нет. В самом запросе UDP ASSOCIATE Xray пишет
DST `0.0.0.0:0` (`proxy/socks/protocol.go`, `ClientHandshake`) — как sing для
IPv4-целей; sing для доменных целей пишет `[::]:0`.

### 1.3 Узлы репортёра: два слоя

Все 12 socks-узлов из дампа проверены хендшейком UDP ASSOCIATE и UDP-запросами
(DNS 1.1.1.1:53, NTP 216.239.35.0:123, STUN) с двух независимых выходов в
интернет: Mac через физический интерфейс мимо TUN лаунчера (внешний IP для TCP и
UDP один — фильтр «UDP только с IP TCP-клиента» не искажает результат) и AVD.
Адреса узлов в спеке не приводятся — это чужие прокси из пользовательского
дампа.

| Узлы | BND.ADDR в ответе | UDP через релей |
|---|---|---|
| 2 × DigitalOcean | публичный IP сервера | работает (STUN mapped = IP узла) |
| 2 × тайваньские | `0.0.0.0:<port>` | молчит |
| 1 × тайваньский | приватный `192.168.x.x:<port>` | молчит |
| 2 × тайваньские | публичный IP (свой или другой) | молчит |
| 5 × тайваньские | — (TCP сбрасывается / недоступен) | — |

Молчащие релеи проверены тремя формами DST в запросе (`0.0.0.0:0`;
`0.0.0.0:<udp-порт>` по RFC; `<внешний IP>:<udp-порт>`) и тремя кандидатами
адреса (BND как есть; IP сервера + порт из BND; IP:порт самого сервера) — ответа
нет ни в одном варианте. DST `[::]:0` все живые узлы принимают.

В `debug_log` дампа в момент съёма выбран узел с BND `0.0.0.0`. Отсюда два слоя
жалобы:

1. **Клиентский (этот SPEC).** До `lx.39` релей диалился в локальную систему —
   UDP не уходил вовсе. Фикс подставляет адрес сервера, как Xray.
2. **Серверный (вне ядра).** UDP-релей выбранного узла не отвечает никому, в том
   числе по адресу, который подставляет Xray. `urltest` выбирает узел по
   TCP-задержке и UDP не проверяет, поэтому такой узел может стать активным.
   На узлах DigitalOcean UDP работает и до фикса.

## 2. Решение

Правило Xray в нашем слое (`protocol/socks/udp_associate_lx.go`, новый файл),
без копии кода sing: sing сам делает хендшейк и сам диалит релей через
dialer, переданный в `socks.NewClient` — `c.dialer.DialContext(ctx, "udp",
response.Bind)` (`client.go:162`). Единственный UDP-dial через этот dialer —
релей ассоциации, поэтому достаточно обёртки над dialer'ом:

- `relayDialer` (`N.Dialer`): UDP-dial проходит через `relayAddress`, всё
  остальное (TCP к серверу для CONNECT/BIND/UDP ASSOCIATE, `ListenPacket`,
  `Upstream()`) передаётся нижележащему dialer'у как есть. Хендшейк, отмена по
  `ctx`, таймауты остаются в sing и меняются вместе с ним.
- `relayAddress(bind, serverAddr)`:
  - конкретный IP или домен в BND.ADDR — как есть;
  - неопределённый (`0.0.0.0`, `::`) или пустой — адрес сервера из конфига
    (IP или домен) с портом из ответа;
  - порт 0 — ошибка `socks5: udp associate: server replied with relay port 0`;
    релея на порту 0 быть не может, а ошибка хендшейка видна в логе.
- Адрес берётся из конфига, а не из `RemoteAddr()` управляющего соединения:
  под `detour` удалённый адрес — это пир detour-плеча (сервер
  vless/socks/http), а не SOCKS-сервер. Домен из конфига резолвит тот же
  dialer, что поднял управляющее соединение (`dialer.New(ctx, …,
  ServerIsDomain())` оборачивает его в resolve-dialer), а detour-плечо получает
  обычный UDP-dial по домену. Xray делает так же (`dest.Address`).

Шов в апстримном `protocol/socks/outbound.go` — один блок `// lx:begin
socks-udp-bind … // lx:end socks-udp-bind` в `NewOutbound`, +5 строк: для
`Version5` `outboundDialer` заменяется на `newRelayDialer(…)` до создания
`socks.NewClient`; ни одна апстримная строка не меняется. Для `Version4`/`4a`
обёртка не ставится — UDP там отвергает сам sing. `udp_over_tcp` ходит по TCP
через тот же клиент, обёртка его не меняет.

Форк sing не заводится: ради пяти строк он стоил бы синка на каждом бампе базы
всего ядра. Копия ветки клиента отвергнута по той же причине: апстрим правит
хендшейк (2026-08-21: отмена по `ctx`), и копия разошлась бы молча.

## 3. Верификация

**`protocol/socks/udp_associate_lx_test.go`** (пакет `socks` ядра):

- `TestLxRelayAddress` — таблица правил §2 (v4/v6 unspecified → IP-сервер и
  доменный сервер, пустой bind, конкретный IP и домен без изменений, порт 0 —
  ошибка).
- `TestLxUpstreamSocksClientDialsUnspecifiedBind` — страж условия снятия:
  на записывающем dialer апстримный `socks.Client` диалит `0.0.0.0:2000` как
  есть через переданный dialer. Падает, когда sing начнёт нормализовать
  BND.ADDR сам (§5).
- `TestLxRelayDialerNormalisesBind` — контракт с sing: `socks.Client`
  поверх `relayDialer` диалит релей по адресу сервера с портом из ответа
  (IP-сервер, доменный сервер, v4 и v6 unspecified), конкретный и доменный
  BND.ADDR не трогаются, TCP-dial к серверу не изменён, результат —
  `*socks.AssociatePacketConn`. Падает, если sing начнёт диалить релей мимо
  переданного dialer'а — тогда фикс перестал действовать.
- `TestLxRelayDialerRejectsRelayPortZero` — порт 0: ошибка, UDP-dial не
  делается.
- `TestLxNewOutboundUDPThroughUnspecifiedBind` — шов на живом проводе:
  `NewOutbound` ядра, фейковый socks5-сервер на `127.0.0.1` отвечает
  `[::]:port`, `0.0.0.0:port` и своим адресом `127.0.0.1`; датаграмма доходит до
  UDP-релея и ответ возвращается с адресом цели; для `version: 4` обёртка не
  ставится — прежняя ошибка sing `udp unsupported`.

Red/green-дискриминатор — записывающий dialer, а не живой стенд: на macOS и
Linux dial на `0.0.0.0:port` уходит на loopback, и релей на `127.0.0.1`
получил бы датаграмму даже на старом коде. Вариант с `[::]:port` при сервере на
`127.0.0.1` красный и вживую (старый код диалит `[::1]:port`).

`go test -race -count=1 ./protocol/socks/` — зелёный; `go vet` и `go build`
пакета под полным `LX_TAGS`, `gofmt -l` по lx-файлам — чисто; сборка без тегов
(все пакеты, кроме игнорируемого gomobile-каталога `build/`) и
`make -f Makefile.lx lx-build` со всем `LX_TAGS` — чистые; CI `lx-ci` и
`lx-release` для `v1.14.0-lx.39` — зелёные.

### 3.1 Полевая проверка

- **Узлы репортёра** — §1.3: у выбранного узла BND `0.0.0.0`, фикс применим;
  сквозной UDP на нём не наблюдаем, потому что релей сервера мёртв.
- **Узел с публичным IP в BND (DigitalOcean), Mac, мимо TUN лаунчера:** UDP
  работает на сыром проводе, через `socks.Client` (путь до фикса), через
  `NewOutbound` (путь `lx.39`) и через полное ядро `sing-box run` socks-inbound
  → роутер → socks-outbound на `lx.36` и на сборке с фиксом — фикс на рабочих
  узлах ничего не ломает.
- **Тот же узел, AVD, LxBox 2.23.2, через TUN:** UDP из shell эмулятора под VPN
  идёт через узел — STUN к `stun.l.google.com` возвращает mapped-адрес, равный
  IP узла. Путь приложение → TUN → ядро → socks UDP ASSOCIATE → релей и обратно
  исправен; защита сокета от петли через VPN у TCP и UDP общая
  (`common/dialer/default.go`, `ProtectFunc` в Control общего dialer'а).
- **Не проверено:** socks UDP через `detour` на WARP (MASQUE) — у репортёра он
  стоит на всех узлах, в прогонах `detour` не было. Прогоны по чужим узлам из
  дампа остановлены владельцем; проверка возможна на своём socks5-сервере с
  тем же `detour`.

### 3.2 Клиентам

LxBox и лаунчеру делать ничего не нужно: ядровой фикс, конфиг не меняется.
Вопросы репортёру (какой узел стоял в v2rayNG и был ли там WARP-`detour`;
работает ли UDP в LxBox при ручном выборе узла DigitalOcean) переданы через
сессию LxBox.

## 4. Границы

- Только клиент и только `version: 5`. Серверная сторона (inbound) отвечает
  адресом своего UDP-листенера и не трогается.
- `udp_over_tcp` не затронут: UoT ходит по TCP через прежний `socks.Client`.
- Loopback и приватные адреса в BND.ADDR (`127.0.0.1`, `10.x`, `192.168.x`) не
  переписываются — как у Xray. Расширение правила не помогло бы: узел репортёра
  с приватным BND молчит и на своём публичном IP с портом из ответа.
- Мёртвый UDP-релей сервера клиентом не лечится. `urltest` выбирает узлы по
  TCP-задержке и UDP-пригодность не проверяет — поведение апстрима, не этот
  дефект.
- Доменный сервер с несколькими A-записями: TCP и UDP резолвятся одним и тем
  же dialer'ом и в одном порядке, но гарантии «тот же IP» нет — как у Xray.
- Форк sing не заводится; `common/dialer` не трогается.

## 5. Условие снятия

**Выполнено 2026-12-13, снято 2026-12-14** (§6): sing сам нормализует
`response.Bind` в `Client.DialContext`. Шов, `udp_associate_lx.go`, страж
`TestLxUpstreamSocksClientDialsUnspecifiedBind` и
`TestLxRelayDialerNormalisesBind` удалены;
`TestLxNewOutboundUDPThroughUnspecifiedBind` остался и теперь проверяет код
апстрима. Ниже — условие в том виде, в каком его ставили.

Фикс живёт в новом файле и в одном шве `socks-udp-bind` апстримного
`protocol/socks/outbound.go` (файл апстрим трогает редко). Снимается, когда
sing начнёт нормализовать `response.Bind` в `Client.DialContext` сам — тогда
на бампе sing падает страж `TestLxUpstreamSocksClientDialsUnspecifiedBind`;
после этого снять шов, `udp_associate_lx.go` и его тесты целиком.

**За чем следить на каждом бампе sing** — за контрактом, на котором держится
обёртка: релей диалится через dialer, переданный в `socks.NewClient`, с сырым
BND.ADDR (`protocol/socks/client.go:162`). Если sing начнёт диалить релей
иначе (свой `net.Dial`, `ListenPacket` вместо `DialContext`), обёртка перестанет
видеть этот dial и фикс отвалится молча — это ловит
`TestLxRelayDialerNormalisesBind` («ровно один UDP-dial через dialer, по адресу
сервера»). На мерже `outbound.go` проверять, что шов на месте: встречная правка
апстрима в `NewOutbound` вернёт голый dialer молча, а
`TestLxNewOutboundUDPThroughUnspecifiedBind` (вариант `[::]:port`) это поймает.

## 6. Чем закрыто в апстриме

| Что | Коммит | Дата |
|-----|--------|------|
| Наше исправление | [`0a8866cb4`](https://github.com/Leadaxe/sing-box-lx/commit/0a8866cb4e0e30cc36506c235ca4f29be0696422) | 2026-09-14, выпущено в `v1.14.0-lx.39` |
| Исправление апстрима, в библиотеке sing | [`d8ca16fe2`](https://github.com/SagerNet/sing/commit/d8ca16fe28c6f52beed3007e86fa6589af4419f6) SagerNet/sing, «socks: Fix UDP relaying with unspecified bind addresses» | 2026-12-13 |
| Его бамп в sing-box (только `go.mod`) | [`4226bb92c`](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) «Fix SOCKS5 UDP relay addresses and HTTP connection cleanup» | 2026-12-13 |
| Наш страж пропущен после синка | [`6bc4abd9a`](https://github.com/Leadaxe/sing-box-lx/commit/6bc4abd9a25c15ee564c0c89504579c6a16ff986) | 2026-12-13 |
| Наше исправление снято | [`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98) | 2026-12-14 |

**Вердикт: сделано иначе, с тем же эффектом.** Апстрим добавил четыре строки в
`Client.DialContext` в sing: если `response.Bind.Addr` неопределённый, адрес и
домен берутся из адреса сервера клиента — в том месте, которое называл §5. У нас
была обёртка над dialer'ом в sing-box; ни одной её строки в апстриме нет. Само
правило (адрес сервера с портом из ответа) — правило Xray
(`proxy/socks/client.go:97-100`), которому следовали и мы. В коммите апстрима
однострочное сообщение, нет `Co-authored-by`, нет issue и pull request; ничто не
показывает, что взято у нас.

Адрес сервера тот же, что у нас: sing-box отдаёт `socks.NewClient` сервер из
конфига (`options.ServerOptions.Build()`). Отличия:

- порт 0 в ответе больше не ошибка: апстрим диалит релей на порт 0;
- ответ, где в BND.ADDR нет ни IP, ни домена, диалится как есть
  (`IsUnspecified` для пустого адреса — false); мы подставляли туда сервер.
