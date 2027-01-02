# sing-box-lx — конфигурация фич форка

> 🌐 English version: **[lx-config.md](lx-config.md)**.

> 🧭 **Где что искать.** Документация форка — три уровня, по вопросу читателя:
> [lx-config](lx-config.ru.md) — что есть в форке, все ключи по строке и как включить; у фич со
> своей логикой — отдельный документ с примерами: [lx-urltest](lx-urltest.ru.md),
> [lx-dns-group](lx-dns-group.ru.md), [lx-chain](lx-chain.ru.md), [lx-block](lx-block.ru.md),
> [lx-sniff](lx-sniff.ru.md), [lx-energy](lx-energy.ru.md), [lx-observability](lx-observability.ru.md), [lx-impair](lx-impair.ru.md);
> как соединение проходит через ядро — два прохода правил, сниффинг, `lx.fast_fail` — в [lx-connection-path](lx-connection-path.ru.md);
> [protocols-transports](protocols-transports.ru.md) — каждое поле, тип, дефолт, текст ошибки;
> [xray-protocols-explained](xray-protocols-explained.ru.md), [amneziawg-explained](amneziawg-explained.ru.md) и [masque-explained](masque-explained.ru.md) —
> как устроено, почему, как сделано у нас и чем отличается от ванили.

## Оглавление

- [Фичи и build-теги](#фичи-и-build-теги)
- [0. Все поля разом (исчерпывающий пример)](#0-все-поля-разом-исчерпывающий-пример)
- [1. XHTTP-транспорт](#1-xhttp-транспорт)
- [2. AmneziaWG 2.0/3.x (AWG2, AWG3)](#2-amneziawg-203x-awg2-awg3)
- [3. Режимы выбора узла в urltest](#3-режимы-выбора-узла-в-urltest)
- [4. MASQUE — Cloudflare WARP](#4-masque--cloudflare-warp)
- [5. Группа DNS-серверов](#5-группа-dns-серверов)
- [6. VLESS `encryption` — постквантовый слой](#6-vless-encryption--постквантовый-слой)
- [7. REALITY `key_share` — гибридный или классический ClientHello](#7-reality-key_share--гибридный-или-классический-clienthello)
- [8. Наблюдаемость (расширения CommandClient)](#8-наблюдаемость-расширения-commandclient)
- [9. ClientHello под `detour` — без дефолта](#9-clienthello-под-detour--без-дефолта)
- [10. Outbound `chain` — виртуальная цепочка хопов из групп и узлов](#10-outbound-chain--виртуальная-цепочка-хопов-из-групп-и-узлов)
- [11. Снифферы протоколов для трафика из LAN](#11-снифферы-протоколов-для-трафика-из-lan)
- [12. Проверка и сборка](#12-проверка-и-сборка)
- [13. Корневой блок `lx`](#13-корневой-блок-lx)
- [14. Tailscale: выключить Taildrop](#14-tailscale-выключить-taildrop)
- [15. Outbound `impair` — ухудшение линии для испытаний](#15-outbound-impair--ухудшение-линии-для-испытаний)
- [16. Linux: `auto_redirect` и `rp_filter`](#16-linux-auto_redirect-и-rp_filter)

---

## Фичи и build-теги

`sing-box-lx` — это upstream [sing-box](https://github.com/SagerNet/sing-box) плюс фичи из этой таблицы. Фича с build-тегом есть только в сборке с этим тегом, остальные — в любой сборке:

| Фича | Build-тег | Где живёт в конфиге | Входит в |
|------|-----------|---------------------|----------|
| **XHTTP** транспорт (совместим с Xray) | `with_xhttp` | `transport.type: "xhttp"` на VLESS / VMess / Trojan outbound | desktop + mobile |
| **AmneziaWG 2.0/3.x** (AWG2, AWG3) | `with_awg` | доп. поля на `wireguard` endpoint | desktop + mobile |
| **MASQUE** (CONNECT-IP / WARP): слой WARP и сон для апстримного endpoint'а `masque-client` | — (для HTTP/3 нужен `with_quic`, он в `LX_TAGS`) | `endpoints[].type: "masque-client"` + `profile`, `private_key`, `public_key` — [§4](#4-masque--cloudflare-warp) | desktop + mobile |
| **TrustTunnel** outbound и inbound | `with_trusttunnel` (+ `with_quic` для HTTP/3) | `outbounds[].type` / `inbounds[].type: "trusttunnel"`; поля — [protocols-transports.ru.md §6](protocols-transports.ru.md#6-trusttunnel-outbound-и-inbound), глобальный `lx.trusttunnel.idle_timeout` — [lx-block.ru.md](lx-block.ru.md#lxtrusttunnel--trusttunnel-outboundы) | desktop + mobile |
| **Idle-suspend** | `with_lx_idle_suspend` | `lx.wg.idle.suspend` (+ `suspend_reachable`, `teardown`) | только mobile (AAR) |
| **Корневой блок `lx`** | — (разбирается всегда) | `lx.wg`, `lx.masque`, `lx.trusttunnel`, `lx.detour`, `lx.sniff_guard`, `lx.fast_fail`, `lx.impair_profiles` — глобальные настройки форка, [lx-block.ru.md](lx-block.ru.md) | desktop + mobile |
| **Группа DNS-серверов** | — (всегда в сборке) | `dns.servers[].type: "group"` | desktop + mobile |
| **VLESS `encryption`** | — (всегда в сборке) | `encryption` на `vless`-outbound | desktop + mobile |
| **Демон `lxd`** | `with_lxd` | не ключ конфига — подкоманда `sing-box lxd` + `<state-dir>/daemon.json`; см. [lxd-daemon.ru.md](lxd-daemon.ru.md) | desktop / сервер (не Win7, не AAR) |
| **Балансировщик `urltest`**: `balancer`, `failover`, `tolerance: false` | — (всегда в сборке) | `mode`, `tolerance` и `balancer` у `urltest`: пул со sticky-привязкой и самовосстановлением, резерв по порядку списка или удержание узла до отказа — [§3](#3-режимы-выбора-узла-в-urltest) | desktop + mobile |
| **Outbound `chain`** | `with_lx_chain` | `outbounds[].type: "chain"` — многохоповый путь из групп и узлов | desktop + mobile |
| **Outbound `impair`** | `with_lx_impair` | `outbounds[].type: "impair"` — намеренно ухудшенная линия для испытаний, [§15](#15-outbound-impair--ухудшение-линии-для-испытаний) | desktop + mobile |
| **REALITY `key_share` и `client_version`** | `with_utls` | `tls.reality` на outbound, [§7](#7-reality-key_share--гибридный-или-классический-clienthello) | desktop + mobile |
| **Снифферы протоколов из LAN** | — (всегда в сборке) | список `sniffer` действия `sniff` и матчер `protocol`, [§11](#11-снифферы-протоколов-для-трафика-из-lan) | desktop + mobile |
| **Расширения CommandClient** | `with_lx_command` | не ключ конфига — методы клиентского API, [§8](#8-наблюдаемость-расширения-commandclient) | desktop + mobile |
| **Выключение Taildrop** | `with_tailscale` | `disable_taildrop` на endpoint'е `tailscale`, [§14](#14-tailscale-выключить-taildrop) | desktop + mobile |

Desktop/CLI-бинарь собирает `make -f Makefile.lx lx-build`: на выходе `sing-box` с версией `…-lx.N`.
В сборке есть все теги из таблицы, кроме `with_lx_idle_suspend`; полный список — `LX_TAGS` в
`Makefile.lx`. Без своего тега фичи нет: транспорт `xhttp`, AWG-поле или `"type": "chain"` не
загружаются, и ошибка называет причину. Исключение — ключи `lx.wg.idle`: сборка без их тега
пропускает их с предупреждением.

Тег `with_lx_idle_suspend` входит только в мобильный AAR (`make -f Makefile.lx lx-libbox`), не в desktop
`LX_TAGS`. Он усыпляет простаивающие WireGuard/AmneziaWG-endpoint'ы: сокеты закрываются, таймеры стоят.
Ключи `lx.wg.idle` и то, что с ними делает
десктопный бинарь, — в [lx-block.ru.md](lx-block.ru.md#lxwg--endpointы-wireguard--amneziawg),
энергомодель и рекомендованный мобильный конфиг — в [lx-energy.ru.md](lx-energy.ru.md).

Апстримный ключ `on_demand` (1.15) у WireGuard-endpoint'а сочетается с `lx.wg`: такой узел засыпает
сразу, как на него пропала ссылка в маршрутизации и по нему не идёт живое соединение, остальные — по порогам `lx.wg`. Состояние узла
(`asleep`, выключен вручную) одно для обоих механизмов.

Ключ `stack` у inbound'а `tun` в апстриме устарел и печатает предупреждение. На линии 1.15 нет тега
`with_gvisor`, поэтому `stack: "gvisor"` и `stack: "mixed"` загружаются и работают на стеке sing-tun,
как без ключа.

> ⚠️ Ключи и UUID ниже — заглушки: конфиг с ними не подключится. Подставьте свои и не коммитьте в репозиторий конфиг с приватным или pre-shared-ключом.

---

## 0. Все поля разом (исчерпывающий пример)

Один конфиг, в котором есть все поля фич форка с комментариями: значение по умолчанию и
допустимые значения у каждого. Это справочник для тех, кто пишет генератор конфига, а не
рабочая настройка: часть полей взаимоисключающие или серверные. Пример целиком —
[lx-config-example.ru.md](lx-config-example.ru.md).

---

## 1. XHTTP-транспорт

XHTTP — транспорт Xray (`splithttp`/`xhttp`): прокси идёт внутри обычных HTTP-запросов, поэтому
проходит через CDN. Он крепится к VLESS, VMess и Trojan блоком `transport` и
сочетается с TLS и REALITY; с XTLS-Vision несовместим. Версию HTTP задаёт `tls.alpn`: по
умолчанию HTTP/2, ровно `["h3"]` — HTTP/3, ровно `["http/1.1"]` — HTTP/1.1. С REALITY — всегда
HTTP/2, без TLS — HTTP/1.1. Поля размещения и
паддинга включаются явно: без них клиент шлёт id сессии и номер пакета в пути, а паддинг — в
`Referer`. Нужен build-тег `with_xhttp`.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `mode` | `auto` | `auto` (`stream-one` на REALITY, иначе `packet-up`), `packet-up`, `stream-up`, `stream-one` |
| `host` | `Host` из `headers`, иначе SNI или адрес сервера | заголовок `Host` |
| `path` | `""` | префикс пути; id сессии и номер пакета дописываются сегментами |
| `headers` | — | дополнительные заголовки на каждом запросе; регистр букв в именах не важен |
| `x_padding_bytes` | `"100-1000"` | длина паддинга в байтах, строка `"min-max"` или `"n"` |
| `no_grpc_header` | `false` | не слать `Content-Type: application/grpc` в `stream-one` и `stream-up` |
| `session_placement` | `path` | где id сессии: `path`, `query`, `header`, `cookie` |
| `session_key` | `X-Session` / `x_session` | имя поля с id сессии, если он не в пути |
| `seq_placement` | `path` | где номер пакета `packet-up`: `path`, `query`, `header`, `cookie` |
| `seq_key` | `X-Seq` / `x_seq` | имя поля с номером пакета, если он не в пути |
| `session_table` | — | алфавит случайного id сессии; без него id — UUID |
| `session_length` | — | длина id сессии, `"min-max"` или `"n"`; только вместе с `session_table` |
| `uplink_data_placement` | `auto` (= `body`) | где данные отдачи: `body`, `header`, `cookie`; последние два — только `packet-up` |
| `uplink_data_key` | `X-Data` / `x_data` | имя заголовка или cookie с данными отдачи |
| `uplink_chunk_size` | `"3000-4000"` в `header`, `"2048-3072"` в `cookie` | размер куска данных отдачи в base64-символах, `"min-max"` |
| `uplink_http_method` | `POST` | метод запросов отдачи; `GET` — только `packet-up` |
| `x_padding_obfs_mode` | `false` | настраиваемый паддинг `x_padding_*` вместо паддинга в `Referer` |
| `x_padding_placement` | `queryInHeader` | где паддинг: `cookie`, `header`, `query`, `queryInHeader` |
| `x_padding_key` | `x_padding` | имя cookie или параметра с паддингом |
| `x_padding_header` | `X-Padding` | имя заголовка с паддингом |
| `x_padding_method` | `repeat-x` | `repeat-x` (символы `X`) или `tokenish` (base62) |
| `sc_max_each_post_bytes` | `"1000000-1000000"` | порог, после которого POST отдачи делится |
| `sc_min_posts_interval_ms` | `"30-30"` | пауза между POST отдачи, мс |
| `xmux` | — | пул HTTP-соединений: `max_connections` (`3-3`), `max_concurrency`, `c_max_reuse_times`, `h_max_request_times` (`600-900`), `h_max_reusable_secs` (`1800-3000`), `h_keep_alive_period` |

Дефолты `xmux` действуют, только когда блока нет или он пуст: если задан хотя бы один ключ,
незаданные диапазоны — без ограничения. `max_connections` и `max_concurrency` исключают друг друга.

Слишком большие значения приводятся к пределу с предупреждением в журнале, конфиг загружается: `x_padding_bytes` 65535,
`session_length` 1024, `sc_max_each_post_bytes` 16777216, `sc_min_posts_interval_ms` 60000, `max_connections` 1024.

`sc_max_concurrent_posts`, `server_max_header_bytes`, `no_sse_header`, `sc_max_buffered_posts` и
`sc_stream_up_server_secs` принимаются для совместимости со ссылками Xray, клиент их не использует.

```jsonc
{
  "type": "vless", "tag": "xhttp-out", "server": "example.com", "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true, "server_name": "example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64>", "short_id": "0123abcd" }
  },
  "transport": { "type": "xhttp", "mode": "stream-one", "path": "/xhttp" }
}
```

> 📖 Каждый ключ, `xmux`, версии HTTP, примеры за CDN и диагностика — в
> [protocols-transports.ru.md §1](protocols-transports.ru.md#1-xhttp-транспорт); как устроен XHTTP —
> в [xray-protocols-explained.ru.md](xray-protocols-explained.ru.md).

---

## 2. AmneziaWG 2.0/3.x (AWG2, AWG3)

AmneziaWG — WireGuard, который прячет форму своих пакетов от DPI: мусорные пакеты перед
рукопожатием, паддинг, свои заголовки и приманки под другой протокол. Это обычный endpoint
`wireguard` с дополнительными полями на корне endpoint, как в секции `[Interface]` файла
`awg-quick`; без них endpoint работает как обычный WireGuard. Параметры не согласуются: `s1`–`s4`,
`h1`–`h4` и `header_protection_key` должны совпадать с сервером, остальные действуют только на
клиенте. AWG 3.x — контейнер Amnezia `amnezia-awg2` с `protocol_version` 3.x.
Нужен build-тег `with_awg`.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `jc`, `jmin`, `jmax` | `0` | число мусорных пакетов перед рукопожатием и их размер |
| `s1`, `s2` | `0` | мусор перед сообщениями рукопожатия INIT и RESPONSE |
| `s3`, `s4` | `0` | AWG 2.0: мусор перед cookie reply и перед каждым data-пакетом; с `s4` значение `mtu` по умолчанию — 1280, а не 1408 |
| `h1`–`h4` | `1`–`4`, как в WireGuard | magic-заголовки четырёх типов сообщений: число или диапазон `"min-max"` без пересечений |
| `i1`–`i5` | `""` | приманки перед рукопожатием в формате тегов: `<b 0x…>`, `<r N>`, `<t>`, `<c>`, `<rc N>`, `<rd N>` |
| `id`, `ip`, `ib` | `""` | сахар вместо ручного `i1`: приманка `quic`, `dns`, `stun` или `sip` с доменом `id` и браузером `ib` |
| `header_protection_key` | — | AWG 3.x: ключ шифрования заголовков, задаёт сервер; при нём `s1`–`s4` не меньше 12 |
| `content_padding_addition` | — | AWG 3.x: добавочный паддинг внутри data-пакетов, число или `"min-max"` |
| `rekey_after_time`, `rekey_timeout`, `reject_after_time` | как в WireGuard | AWG 3.x: тайминги смены ключей, число или `"min-max"` секунд |
| `keepalive_timeout`, `max_handshake_attempts` | как в WireGuard | AWG 3.x: таймаут keepalive и число попыток рукопожатия, число или `"min-max"` |
| `random_trailers` | `false` | AWG 3.x: хвост случайной длины у сообщений |
| `disable_cookies` | `false` | AWG 3.x: не слать и не требовать cookie reply |
| `peers[].persistent_keepalive_interval` | — | keepalive пира: число секунд или, в AWG 3.x, `"min-max"` |

```jsonc
{
  "type": "wireguard", "tag": "awg-out", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  "h1": "43613244-384550127", "h2": "826869626-2105069164",
  "h3": "2124774725-2141151992", "h4": "2144594503-2146278491",
  "id": "www.google.com", "ip": "quic", "ib": "chrome",
  "peers": [{ "address": "server.example.com", "port": 51821,
    "public_key": "<server-public-key-base64>" }]
}
```

### WARP через WireGuard: `profile`

Для WARP у endpoint'а `wireguard` есть ключ `profile` (линия 1.15; `with_awg` ему не нужен).

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `profile` | `""` | `cloudflare`: пакеты в формате официального клиента WARP. Другое значение — ошибка загрузки |

Обычный WARP теряет соединения при смене сети: сервер не узнаёт клиента по новому порту. Официальный клиент
ставит в пакеты метку, которую выдал сервер, и сессия продолжается. С `profile` ядро делает то же: метку оно получает
само, прописывать её не нужно. Если сервер ответил на рукопожатие без метки, эта сессия идёт в обычном формате.

```jsonc
{
  "type": "wireguard", "tag": "warp", "mtu": 1280,
  "profile": "cloudflare",
  "address": ["172.16.0.2/32", "2606:4700:110:…/128"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70, "ip": "quic", "id": "www.google.com", "ib": "chrome",   // маскировка, по желанию
  "peers": [{ "address": "162.159.192.3", "port": 2408, "reserved": [1, 2, 3],
    "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=" }]
}
```

- **Маскировка AmneziaWG** (`jc`, `i1`–`i5`, `ip`/`id`/`ib`) работает вместе с ключом. Изменённых `s1`–`s4` и `h1`–`h4`
  WARP не понимает.
- **`reserved`** нужен только сессии в обычном формате, в новом он не используется.
- **Соединения переживают смену сети** в пределах одного дата-центра Cloudflare. Если новая сеть ведёт в другой,
  например в другой стране или через VPN, узел проводит новое рукопожатие и выходной адрес меняется. После долгой потери
  связи адрес может смениться и в том же дата-центре: два рукопожатия подряд без ответа ядро считает признаком, что
  прежней машины WARP больше нет.
- **WARP через WARP** — узел WARP, у которого в `detour` другой узел WARP: ставьте ключ обоим. В части городов без него такая
  цепочка не открывается вовсе, а с ним открывается: на замере в Лос-Анджелесе 11 раз из 11 против 0 из 33.
- **Убрали ключ** у регистрации, которая с ним работала: WARP какое-то время отвечает ей то в одном формате, то в другом, и
  подключение может занять на 5 секунд дольше, изредка на 10. С новой регистрацией этого нет.

Как это устроено — [правила формата](../SPECS/TASKS/211-WARP_PROFILE/ALGORITHM.ru.md). Формат описал автор
[warp-ram-router](https://github.com/FrgfA4ftfzTdfyyyr5f6tESD3/warp-ram-router), разобравший официальный клиент: спасибо ему
за проделанную работу. Какие адреса и порты WARP отвечают — [замер из трёх сетей](warp-servers-2027-01.ru.md).

> 📖 Каждый ключ, формат приманок, профили сахара, бюджет MTU, перевод `awg.conf` и пример AWG 3.1 —
> в [protocols-transports.ru.md §2](protocols-transports.ru.md#2-amneziawg-203x-awg2-awg3); как
> устроен AmneziaWG — в [amneziawg-explained.ru.md](amneziawg-explained.ru.md).

---

## 3. Режимы выбора узла в urltest

Upstream `urltest` всегда выбирает узел с наименьшей задержкой. Форк добавляет удержание одного
узла, пул и резерв по порядку списка:

| `mode` | Выбор | Переключение | Что проверяется каждый `interval` |
|---|---|---|---|
| `fastest` (по умолчанию) | самый быстрый | когда другой быстрее на `tolerance` или подключение через текущий не удалось | все узлы |
| `fastest` с `tolerance: false` | самый быстрый на момент выбора | только когда текущий отказал | только текущий узел |
| `balancer` | пул живых узлов | соединения раскладываются по пулу | пул и небольшой запас; с `pool_tolerance > 0` — все узлы |
| `failover` | первый живой по порядку `outbounds` | вниз по списку, когда текущий отказал; обратно вверх, когда узел выше ответил дважды с паузой 2 с | текущий узел и все выше него |

`balancer` держит сайт на своём узле (sticky-привязка) и восстанавливается от самих соединений:
соединение, не открывшееся через мёртвый узел, открывается через соседний, а узел сразу меняется на
живой. Поля `url`, `interval`, `idle_timeout` и `interrupt_exist_connections` работают как в
апстриме; build-тег не нужен.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `mode` | `fastest` | `fastest`, `balancer` или `failover`; старые имена `least_test` и `round_robin` принимаются с предупреждением при старте |
| `tolerance` | `50` | в `fastest`: порог переключения в мс или `false` — держаться за узел до отказа; `true` — ошибка старта; вне `fastest` не используется (предупреждение при старте) |
| `balancer.pool` | `3` | сколько узлов в пуле `balancer`; блок `balancer` допустим только при `mode: balancer` |
| `balancer.pool_tolerance` | `0` | `0` — пул из живых узлов без сравнения задержек; `> 0` — самые быстрые, замена при выигрыше больше чем на столько мс |
| `balancer.sticky_hash` | `["process\|source_ip", "base_domain\|process\|dest_ip"]` | из чего ключ привязки потока к узлу: `process`, `domain`, `base_domain`, `source_ip`, `dest_ip`, `dest_port`; `\|` собирает цепочку, берётся первый непустой; `["none"]` отключает |

```jsonc
{
  "type": "urltest", "tag": "auto",
  "outbounds": ["proxy-a", "proxy-b", "proxy-c", "proxy-d", "proxy-e"],
  "interval": "15m",
  "mode": "balancer",
  "balancer": { "pool": 3, "pool_tolerance": 0 }
}
```

Резерв: сначала `main-a` и `main-b`, `reserve` — только пока оба молчат:

```json
{
  "type": "urltest", "tag": "auto",
  "outbounds": ["main-a", "main-b", "reserve"],
  "mode": "failover"
}
```

Чтобы держаться за самый быстрый узел до его отказа, задайте `mode: fastest` с `tolerance: false`:
`failover` идёт по порядку списка. Старые конфиги с другими именами режимов —
[Прежние имена и переход](lx-urltest.ru.md#7-прежние-имена-и-переход).

**Самовосстановление `balancer`** работает между плановыми проверками, ключей конфига у него нет:

- соединение, не открывшееся через узел, один раз повторяется через другой слот;
- узел, отказывающий в подключении, вычёркивается меньше чем за секунду; узел, который принимает
  соединения и молчит, новые соединения обходят с 5-й секунды, а вычёркивается он за 41 с;
- узел вычёркивается, только когда промолчал на своей пробе, а контрольный узел ответил: сон
  устройства и смена сети пул не трогают;
- пустой слот занимает только узел, ответивший на пробу; плановая проверка держит запас
  `max(⌈pool/2⌉, 1)` живых узлов вне пула, и они берутся первыми;
- сайт, закрытый для одного узла, переходит на следующий узел пула; узел, который рвёт соединения
  чаще остальных или вычеркнут дважды между проверками, уходит в карантин.

Состояние пула: `sing-box api group pool <tag>` и `GetPool` (сборка с `with_lx_command`,
[§8](#8-наблюдаемость-расширения-commandclient)).

> 📖 Как работает каждый режим — [lx-urltest.ru.md](lx-urltest.ru.md);
> [самовосстановление пула](lx-urltest.ru.md#самовосстановление-пула) со сценариями сбоев и
> ограничениями; [`failover`](lx-urltest.ru.md#4-failover--первый-живой-узел-по-порядку-списка);
> [`tolerance: false`](lx-urltest.ru.md#удержание-узла-tolerance-false); как группа проверяет узлы —
> [lx-urltest.ru.md §5](lx-urltest.ru.md#5-как-группа-проверяет-узлы); фича —
> [URLTEST_BALANCE](../SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.ru.md); правила самовосстановления —
> [пропуск мёртвого слота в round-robin](../SPECS/TASKS/019-URLTEST/HISTORY.md#task-138).

---

## 4. MASQUE — Cloudflare WARP

Endpoint `masque-client` подключается к Cloudflare WARP и другим серверам CONNECT-IP ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)):
целые IP-пакеты идут поверх HTTP/3 или HTTP/2, а ядро поднимает на туннель свой userspace-стек,
как у WireGuard-endpoint'а. Сам endpoint апстримный; форк добавляет к нему четыре ключа для WARP,
меньшие сегменты TCP по IPv6 на узких путях и сон по простою. Ключи и адреса берутся готовыми из конфига: устройство в WARP регистрирует клиент.
Для HTTP/3 нужен тег `with_quic` (есть в `LX_TAGS`). Сборка без него ведёт узел по HTTP/2, а с
`version: 3` конфиг не стартует ([protocols-transports §3.7](protocols-transports.ru.md#37-версия-http)).

Outbound'а `masque` в ядре нет: конфиг с `"type": "masque"` не загружается
(`unknown outbound type: masque`), старую запись ядро не переводит. Как переписать узел —
[protocols-transports §3.10](protocols-transports.ru.md#310-переход-с-outboundа-masque).

| Ключ | Без ключа | Смысл |
|---|---|---|
| `profile` | профиля нет, поведение апстримное | `cloudflare` подставляет апстримные ключи, нужные WARP (таблица ниже). Любое другое значение — ошибка загрузки |
| `private_key` | — | Ключ регистрации WARP, base64 DER EC-ключа. Ядро при загрузке выпускает из него самоподписанный клиентский сертификат |
| `public_key` | — | Ключ сервера WARP, base64 DER PKIX-ключа: подлинность сервера проверяется по нему, а не по имени в сертификате |
| `handshake.detour` | туннель открывается напрямую | Тег узла, через который открывается туннель; трафик потом идёт напрямую, а страна выхода — страна этого узла. Только с профилем ([как работает и что ему нужно](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour)) |
| `handshake.mode` | `"auto"` | Путь через этот узел. `"auto"` — сначала его UDP, при неудаче временный туннель по HTTP/2; `"h3"` — только UDP; `"h2"` — сразу временный туннель ([когда какой](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour)) |
| `handshake.warmup` | `"auto"` | Полное рукопожатие с WARP на прямой линии перед тем, как на неё перейдёт соединение: без него некоторые сети обрывают соединение, а другие пропускают его только без рукопожатия. Поэтому после неудачной попытки следующая идёт наоборот. `true` — рукопожатие каждый раз, `false` — никогда ([зачем](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour)) |

С профилем обязательны `private_key`, `public_key` и апстримный `address`: адреса WARP выдаёт при
регистрации и не присылает. `private_key` и `public_key` без профиля — ошибка.

```jsonc
{
  "type": "masque-client", "tag": "warp",   // в endpoints[]
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC private key>",
  "public_key":  "<base64 DER PKIX public key>",
  "address": ["172.16.0.2/32", "2606:4700:110:…/128"]
}
```

### Что подставляет профиль `cloudflare`

Профиль подставляет то, что не задано явно; ключ, написанный в конфиге, сильнее:

| Апстримный ключ | Значение профиля |
|---|---|
| `protocol` | `cf-connect-ip` |
| `disable_capsule_context_id` | `true`; `false` в конфиге его не отменяет |
| `http2_connect_mode` | `plain` |
| `mtu` | `1300`: столько нужно первому пакету QUIC от Chrome по IPv6, а разделённые пакеты IPv6 WARP теряет ([подробнее](masque-explained.ru.md#46-по-ipv6-пакет-должен-проходить-через-warp-целиком)) |
| `keep_alive_period` | `30s`; на h3 фактический период — не больше 15 с, половина срока простоя QUIC (30 с, если не задан `idle_timeout`) |
| `headers` | `Host: cloudflareaccess.com`, `Cf-Connect-Proto: cf-connect-ip`, `Pq-Enabled: false` — каждый отдельно |
| `tls.enabled` | `true`, всегда |
| `tls.server_name` | `www.cloudflare.com` — имя endpoint'а режет DPI, endpoint обслуживает туннель под любым именем |
| `tls.client_certificate`, `tls.client_key` | из `private_key`; заданы в конфиге вместе с ним — ошибка |
| `tls.certificate_public_key_sha256` | из `public_key`; задан в конфиге вместе с ним — ошибка |

Версия HTTP — апстримное умолчание; без профиля апстримные и keepalive (10 с), и `mtu` (1280). Тот же узел
можно записать одними этими апстримными ключами, без профиля
([пример](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md#13-warp-короткая-форма-и-апстримные-ключи-lx-115)).
Без профиля endpoint подключается к своему серверу по RFC 9484, например к `masque-server`.

### Особенности

- **`version`**: без ключа — h3, а если он молчит 3 с, рядом стартует h2 и туннель поднимает первый
  ответивший; `2` — сразу h2; `disable_version_fallback`
  отключает откат. `1` с профилем — ошибка загрузки: туннеля поверх HTTP/1.1 у WARP нет.
- **`tls.disable_sni`** работает с WARP: имя не отправляется, а ключ сервера по-прежнему сверяется с
  `public_key`. Ядрам до rc.19 и узлу с `tls.utls` рядом нужен `tls.insecure: true`.
- **Защита от сниффинга `lx.sniff_guard`** ([§13](#13-корневой-блок-lx)) действует на
  `masque-client` как на узел: секция `quic` — на h3, секция `tls` — на ClientHello h2. В
  `nodes.outbound_type` тип называется `masque-client`; узел WARP, короткий или полный, всегда считается
  `sni_mismatch`.
- **Потоковый `detour`** (vless XUDP над ws и подобные): ядро усекает слишком длинные датаграммы,
  как это делает сокет, и добавляет соединению срок на чтение, которого у него нет. Без этого
  туннель по h3 рвался, а неудачная попытка h3 не возвращалась.
- **Фрагментация внешнего UDP** разрешена по умолчанию; `udp_fragment: false` возвращает запрет.
- **Размер пакета узлов над endpoint'ом** подгоняет под его `mtu`
  [`lx.detour.mtu_align`](lx-block.ru.md#lxdetourmtu_align--выравнивание-mtu-и-размера-пакета-по-пути).
- **MTU по HTTP/3** — не больше 1408: больший `mtu` действует только по HTTP/2, а в логе WARN
  `mtu 1440 exceeds the HTTP/3 limit, using 1408`. Размер пакета узлов сверху тоже считается не больше
  чем от 1408, если `version` не `2` и не `1`.
- **TCP по IPv6 на узком пути**: по HTTP/3 узел просит у серверов меньшие сегменты, пока не узнает,
  что путь до WARP несёт полные. Иначе на пути уже 1361 байта WARP их выбрасывает, и загрузки
  виснут. Ключа нет
  ([как работает](protocols-transports.ru.md#37-версия-http)).
- **Тест соединения** показывает одну стадию `auth`: возраст и версию HTTP живого
  туннеля либо ожидание его подъёма.
- **Сон по простою**: если задан `lx.masque.idle_timeout`, туннель засыпает после
  такого срока без пакетов и соединений и просыпается на следующем. Соединение, которое его
  разбудило, ждёт туннель до 15 с. Своего ключа у endpoint'а нет; без общего ключа туннель
  держится поднятым. Группа `urltest`, которая проверяет узлы чаще этого срока, уснуть ему не
  даёт. Апстримный `on_demand` работает рядом: он ставит на паузу узел, на который не ссылается
  маршрутизация, и с rc.16 соединение такой узел не будит ([правила сна](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md)).
- **Очередь приёма**: с rc.16 принятые по HTTP/3 пакеты ждут в очереди на 1024 места без всякой настройки.
  Ключ `lx.masque.receive_queue` остался и добавляет к ней свою
  ([подробнее](lx-block.ru.md#lxmasque--сон-и-очередь-приёма-endpointов-masque-client)).
- **Соединение ждёт туннель, который поднимается**, до 15 с
  ([кто и сколько ждёт](lx-connection-path.ru.md#пока-туннель-поднимается-соединение-ждёт)).
- **Лог называет версию HTTP** каждого сеанса: `tunnel established over h3` либо
  `tunnel established over h2 (h3 failed: <ошибка>)` после отката
  ([все строки](masque-explained.ru.md#34-что-видно-в-журнале)).

> 📖 Как устроено и почему, примеры за релеем и типовые сбои — в
> [masque-explained.ru.md](masque-explained.ru.md); все ключи, ошибки загрузки и переход с outbound'а
> `masque` — в [protocols-transports.ru.md §3](protocols-transports.ru.md#3-masque-connect-ip--warp).

---

## 5. Группа DNS-серверов

Тип `group` в `dns.servers[]` объединяет несколько DNS-серверов под одним тегом: если один сервер
не отвечает, запрос уходит к другим. Группа помнит ошибки и победы серверов и выбирает среди
чистых: `stable` держится за текущий, `fastest` берёт тот, что чаще отвечал первым, `parallel`
спрашивает всех сразу. Ключ `hosts` отвечает на локальные имена до обращения к сети. Build-тег не
нужен.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `servers` | обязательное | теги серверов группы, хотя бы один |
| `mode` | `stable` | `stable`, `fastest` или `parallel` |
| `error_ttl` | `2m` | сколько помнится ошибка сервера |
| `win_ttl` | `5m` | сколько помнится победа сервера; только `fastest` |
| `hosts` | — | теги серверов типа `hosts`, которые спрашиваются первыми |

```jsonc
{ "type": "group", "tag": "public", "servers": ["google", "cloudflare"], "mode": "stable" }
```

> 📖 Как группа выбирает сервер, `hosts` для адресов самих серверов и примеры — в
> [lx-dns-group.ru.md](lx-dns-group.ru.md).

---

## 6. VLESS `encryption` — постквантовый слой

Поле `encryption` на `vless`-outbound включает внутри VLESS рукопожатие `mlkem768x25519plus`. Слой
лежит под VLESS и над транспортом, от REALITY не зависит. Сервер с настроенным `decryption` без
этого слоя молча рвёт соединение сразу после подъёма транспорта. В форке только
клиентская половина, build-тег не нужен.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `encryption` | `""` | `""` или `"none"` — слой выключен; иначе строка `mlkem768x25519plus.<native\|xorpub\|random>.<0rtt\|1rtt>[.<padding>…].<ключ>` |

```jsonc
{
  "type": "vless", "tag": "pq-node", "server": "example.com", "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64url ключ ML-KEM-768>",
  "transport": { "type": "ws", "path": "/ws" }
}
```

> ⚠️ В подписке значение приходит как `settings.vnext[0].users[0].encryption`. Генератор конфига
> должен переносить его в плоское поле `encryption` рядом с `uuid`.

> 📖 Сегменты строки, ошибки загрузки и проверка на подписке — в
> [protocols-transports.ru.md §5.5](protocols-transports.ru.md#55-поле-encryption-у-vless); как
> устроен слой — в [xray-protocols-explained.ru.md §5](xray-protocols-explained.ru.md#5-vless-encryption-постквантовый-слой).

---

## 7. REALITY `key_share` — гибридный или классический ClientHello

Браузерные отпечатки `chrome`, `firefox` и `safari` шлют гибридный постквантовый key share
`X25519MLKEM768`, и ClientHello становится втрое длиннее: два TCP-сегмента вместо одного. Новые
серверы Xray (от v26.9.8) гибрид требуют, а в некоторых сетях такое приветствие теряется. Ядро не
выбирает между «сервер отвергнет» и «сеть потеряет», поэтому выбор задаётся на узле.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `tls.reality.key_share` | `""` | `""` — как несёт отпечаток; `"classical"` — вырезать гибрид (только Xray < v26.9.8); `"hybrid"` — требовать гибрид, на отпечатке без него сразу ошибка |
| `tls.reality.client_version` | не задан = `26.3.27` | версия клиента, которую сервер сверяет со своими `minClientVer` / `maxClientVer`: три числа 0–255 через точку, например `"0.0.1"`. Только для сервера, где оператор задал другие границы; неверное значение — ошибка при загрузке |

```json
"reality": { "enabled": true, "public_key": "…", "short_id": "0123abcd", "key_share": "classical" }
```

Для нового сервера в такой сети остаются разрез ClientHello (`"fragment": "record"`) и `detour`.

> 📖 Какой отпечаток что шлёт, размеры приветствий и ошибки — в
> [protocols-transports.ru.md §5.2](protocols-transports.ru.md#52-отпечатки-и-гибридный-key-share); как
> устроен REALITY — в [xray-protocols-explained.ru.md §2](xray-protocols-explained.ru.md#2-reality).

---

## 8. Наблюдаемость (расширения CommandClient)

Форк добавляет в `CommandClient` libbox методы, через которые клиент видит группы, пул,
цепочки, правила, работающий конфиг и DNS-запросы, не разбирая логи. Это API, а не ключи конфига:
методы работают в сборке с `with_lx_command` (входит в `make -f Makefile.lx lx-build`); ядро без
тега отвечает на них `Unimplemented`.

| Метод | Что отдаёт или делает |
|-------|-----------------------|
| `URLTestOutbound(tag, link, timeout)` | замер задержки одного узла по требованию; задержка приходит только в ответе и запись задержки в ядре не меняет |
| `GetRules()` | таблица route- и DNS-правил и их финалов со счётчиком срабатываний и трафиком |
| `GetURLViaOutbound(tag, link, timeout, maxBytes, headers)` | HTTP GET через один узел с телом ответа: так узнают IP выхода |
| `StartConnectionTest(request, handler)` | проверка одного соединения по этапам: правила, группа, DNS, туннель, TLS |
| `GetGroups()` | группы outbound'ов и их выбор; не больше 10 узлов на группу |
| `GetGroup(tag)` | одна группа со всеми узлами, настройками и состоянием проверки |
| `GetOutbounds()` | плоский список outbound'ов и endpoint'ов; у WG/AWG и Tailscale — состояние, у WG/AWG ещё и время простоя |
| `GetPool(groupTag)` | слоты пула `balancer` с состоянием и счётчиками |
| `GetPoolState(groupTag)` | то же плюс сдвинутые ключи, проблемы в адресе и заморозка |
| `GetDNSGroups()` | живое состояние каждого DNS-сервера `group` |
| `GetRunningConfig()` | канонический JSON работающего конфига |
| `GetEffectiveConfig()` | тот же конфиг после lx-предобработки: хопы цепочек добавлены, `detour` перехваченных узлов переписан, MTU выровнен |
| `GetOutboundConfig(tag)` | один узел как написан, как собран и список изменений между ними |
| команда `CommandDNS` в опциях клиента | живой поток DNS-запросов в `WriteDNSQuery` обработчика; `DNSIncludeAnswers` добавляет ответы (в gRPC — `SubscribeDNSQueries`) |
| `ClearDNSCache()` | очищает кеш DNS-ответов, системный DNS-кеш и обратные соответствия; FakeIP не трогает |
| `GetChainStatus(tag)` | состояние одного outbound `chain` по позициям |
| `SetChainPositionEnabled(chainTag, position, enabled)` | выключает и включает позицию цепочки на ходу |
| `SetEndpointEnabled(tag, enabled)` | выключает и включает WG/AWG- или Tailscale-endpoint на ходу |
| `GetWireGuardStatus(tag)`, `GetTailscaleStatus(tag)` | состояние одного endpoint'а и его пиров; у WG/AWG ещё время простоя, рукопожатие и трафик по пирам |
| `GetMasqueStatus(tag)` | туннель одного endpoint'а `masque-client`: состояние, версия HTTP, время открытия, последние ошибки |
| `TailscaleLogin(tag, authKey)` | начинает вход в Tailscale без перезапуска ядра |
| `StartSTUNTestWithStages(server, tag, handler)` | STUN-тест; с пустым тегом идёт через роутер и сообщает этапы |
| `SetImpair`, `ScheduleImpair`, `GetImpairStatus` | меняют и показывают линию outbound'а `impair`, [§15](#15-outbound-impair--ухудшение-линии-для-испытаний) |

У соединений в потоке есть поле `detourList` — путь через `detour` до финального outbound.

```sh
sing-box api group pool auto     # пул balancer группы auto (сборка с with_lx_command)
```

> 📖 Поля методов и их значения — в [lx-observability.ru.md](lx-observability.ru.md), те же вызовы по
> gRPC — в [lxd-grpc-api.ru.md](lxd-grpc-api.ru.md).

---

## 9. ClientHello под `detour` — без дефолта

Релей, который читает SNI из ClientHello и отправляет соединение на это имя (Xray `sniffing` с
`destOverride` без `routeOnly`), уводит узел с маскировочным SNI (REALITY, WARP) на чужой хост.
Разрезанный ClientHello такой релей не разбирает. Без блока `lx.sniff_guard` ядро режет ClientHello
как апстрим — только у узлов с `fragment`; под `detour` без сокета ядра снизу
разрез `segment` или `disorder` узла по умолчанию снимает `lx.detour.strip`,
`"fragment": "record"` остаётся. Блок включает
защиту для путей через релеи и учится по исходам подключений; его ключи — в [§13](#13-корневой-блок-lx).

```json
"lx": { "sniff_guard": { "tls": { "method": "record_fragment" } } }
```

> 📖 Методы, лейблы путей и узловые ключи рядом с блоком — в
> [lx-block.ru.md](lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni).

---

## 10. Outbound `chain` — виртуальная цепочка хопов из групп и узлов

Outbound `chain` строит многохоповый путь из существующих узлов и групп. Каждую позицию
выбирает своя группа со всей своей логикой, цепочка идёт за выбором. При загрузке конфига каждый
узел, до которого доходит позиция ≥ 1, включая членов групп, получает `detour` на хоп позиции ниже,
`<tag>#<i−1>`, — внутренний исходящий типа `chain-hop`; собственный `detour` узла перекрывается. У
узла один экземпляр и один путь, и группа на позиции проверяет те экземпляры, что несут её трафик.
Выравнивание MTU и фильтры strip из `lx.detour` действуют на эти узлы как на любой узел под
`detour`. Нужен build-тег `with_lx_chain` (есть в десктопных `LX_TAGS` и в AAR).

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `outbounds` | обязательное | теги позиций в порядке пакета, от клиента к выходу; не меньше двух, все разные |
| `rewrite` | `{}` | merge-patch к конфигу перехваченных узлов по типу узла на позициях ≥ 1; `detour` менять нельзя, а сервер, учётные данные и проверка сервера остаются как в узле |
| `interrupt_exist_connections` | `false` | при переключении позиции рвать и пользовательские соединения через цепочку |

С `idle_timeout`, `strip_evasion` или `strip` в цепочке конфиг не загружается, и ошибка говорит, что
пришло им на смену.

```jsonc
{
  "type": "chain",
  "tag": "via-three",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],
  "rewrite": { "wireguard": { "mtu": 1200 } }
}
```

> 📖 Как работают хопы, ошибки загрузки, выключение позиций, наблюдаемость и границы — в [lx-chain.ru.md](lx-chain.ru.md).

---

## 11. Снифферы протоколов для трафика из LAN

Роутер узнаёт по первому пакету VPN-туннели и звонки устройств в LAN и маршрутизирует их правилами.
Имена из таблицы пишутся в список `sniffer` действия `sniff` и в матчер `protocol`. `wireguard` и
`tailscale-disco` — апстримные; форк добавляет `openvpn`, `ike` и `sip` и расширяет `wireguard` на
пакеты с ненулевыми reserved-байтами (Cloudflare WARP) и на data-пакеты, а `bittorrent` — на Mainline DHT. Снифферы форка стоят перед апстримным сниффером uTP, иначе тот помечал бы WireGuard как
`bittorrent`. Смотрится только первый пакет, поэтому обфусцированные туннели и RTP не распознаются.

| Имя | Сеть | Что узнаёт |
|-----|------|------------|
| `wireguard` | UDP | рукопожатие и data-пакеты WireGuard по размеру |
| `openvpn` | UDP, TCP | первый пакет OpenVPN: plain, tls-auth, tls-crypt |
| `ike` | UDP | первый пакет IKE (IPsec), IKEv2 и IKEv1 |
| `tailscale-disco` | UDP | disco-пинг Tailscale; сам туннель виден как `wireguard` |
| `sip` | UDP, TCP | запрос SIP; ставит `domain` из Request-URI |
| `bittorrent` | UDP | Mainline DHT (KRPC, BEP 5), поиск пиров торрент-клиентов; TCP-хендшейк, uTP и UDP-трекер — апстримные |

```jsonc
{ "protocol": ["wireguard", "openvpn", "ike", "tailscale-disco"], "outbound": "warp" }
```

На линии 1.14 disco-пинг назывался `tailscale`. Здесь это имя в `sniffer` — ошибка загрузки
`unknown sniffer: tailscale`, а в `protocol` оно ни с чем не совпадает: пишите `tailscale-disco`.

> 📖 Признаки каждого протокола, порядок снифферов, пример для роутера и что не распознаётся — в
> [lx-sniff.ru.md](lx-sniff.ru.md); где сниффинг стоит на пути соединения и почему `reject` ниже `sniff`
> даёт обрыв, а не отказ, — в [lx-connection-path.ru.md](lx-connection-path.ru.md).

---

## 12. Проверка и сборка

`make -f Makefile.lx lx-build` собирает бинарь, `sing-box check -c <файл>` проверяет конфиг, не
запуская его.

```sh
git clone --recurse-submodules <repo>           # для сборки нужны форки-сабмодули
make -f Makefile.lx lx-build                     # собирает ./sing-box со всеми тегами LX_TAGS
./sing-box check -c lx-test/config/xhttp_reality.json
./sing-box check -c lx-test/config/awg2_basic.json
./sing-box check -c lx-test/config/awg3_full.json     # набор полей AmneziaWG 3.1
./sing-box check -c lx-test/config/lx_block.json      # корневой блок lx
make -f Makefile.lx lx-check                     # сборка + check каждого lx-test/config/*.json

# Android (опционально): нужны NDK r28c в ANDROID_NDK_HOME, OpenJDK 17 и jq
make -f Makefile.lx lx-libbox                    # → build/ffi/libbox.aar (SDK 24) + libbox-legacy.aar (SDK 21)
```

На push CI (`.github/workflows/lx-ci.yml`) собирает бинарь с тегами форка и без них и прогоняет
`check` на примерах конфигов; сборка без тегов должна их отвергнуть. Кросс-платформенная матрица и
Android `libbox.aar` собираются там при ручном запуске.

Push тега `v*-lx.*` запускает `lx-release.yml`, который публикует ассеты GitHub Release:

- бинари для macOS, Windows и Linux, включая статические musl-сборки для роутеров;
- `libbox-<ver>.aar` и `libbox-legacy-<ver>.aar` для Android;
- `sing-box-<ver>-windows-386-legacy-windows-7.zip` для 32-битной Windows 7: патченный Go, без
  `naive` (у `cronet-go` нет сборки под windows/386) и без демона `lxd`;
- `sing-box-<ver>-darwin-amd64-legacy-macos-10.13.tar.gz` для Intel-маков на macOS 10.13–12:
  патченный Go, без `naive`.

---

## 13. Корневой блок `lx`

Глобальные настройки форка лежат в одном корневом блоке `lx`, по подсистемам. Всё, что описывает
конкретный узел, остаётся в его объекте, как в апстриме. Все подблоки и ключи необязательны; пустой
`lx` и отсутствующий равнозначны, опечатка в имени ключа — ошибка загрузки. `GetRunningConfig`
отдаёт блок без пустых подблоков.

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `wg.idle.suspend` | выкл | простой, после которого WG/AWG-endpoint вне активного маршрута засыпает; только мобильная сборка |
| `wg.idle.suspend_reachable` | выкл | то же для endpoint'ов в активном маршруте; не меньше `suspend` |
| `wg.idle.teardown` | = `suspend_reachable` | сколько endpoint спит до полной разборки; `"0"` — не разбирать |
| `wg.idle.lazy_build` | `false` | собирать устройство при первом подключении, а не на старте |
| `wg.idle.build_max` | `0` | не больше N собранных устройств одновременно; `0` — без потолка |
| `wg.idle.build_overflow` | `wait` | при потолке: `wait` — ждать, `build` — собрать сверх потолка |
| `wg.buffers` | — | устарело: ключи принимаются и ничего не делают, в лог идёт предупреждение |
| `wg.connected_socket` | `false` | подключать сокет туннеля к адресу сервера; Linux и Android |
| `masque.idle_timeout` | выкл | срок простоя, после которого засыпают туннели всех endpoint'ов `masque-client` |
| `masque.receive_queue` | `0` — как в апстриме | 0–1024: сколько принятых по HTTP/3 пакетов может держать каждый туннель `masque-client` сверх 1024, которые с rc.16 держит библиотека QUIC. Больше не нужен |
| `trusttunnel.idle_timeout` | `5m` | общее окно простоя для узлов `trusttunnel` без своего `idle_timeout` |
| `detour` | `true` | что ядро делает с узлом под `detour`: `true` — выравнивание MTU `clamp` и все фильтры strip, `false` — поведение апстрима, или объект |
| `detour.mtu_align` | `clamp` | подгонка MTU и размера пакета узлов над туннелями: `off`, `fill`, `clamp` |
| `detour.strip` | все фильтры | фильтры для узла без сокета ядра снизу: `true`, `false` или `{filters: {tls: {fragment, spoof, kernel, engine}}}`; объект фильтров заменяет каталог |
| `detour.except_outbounds` | нет | теги, которые не выравниваются и не фильтруются |
| `sniff_guard.nodes.sni_mismatch` | `true` | защищать только узлы, у которых SNI не совпадает с `server` |
| `sniff_guard.nodes.outbound_type` | все типы | защищать только узлы этих типов |
| `sniff_guard.detour_type` | `direct`, `ssh`, `socks` — `clean`, остальные — `suspect` | стартовый лейбл пути по типу релея: `never`, `clean`, `suspect` |
| `sniff_guard.override` | `false` | блок сильнее узлового `fragment` |
| `sniff_guard.tls.method` | `off` | защита TLS: `record_fragment`, `fragment`, `delay`, `off` |
| `sniff_guard.quic.method` | `off` | защита QUIC: `decoy_first_byte`, `delay`, `off` |
| `sniff_guard.tls/quic.delay` | `300ms` | пауза метода `delay` |
| `sniff_guard.tls/quic.persist` | `false` | хранить лейблы релеев в `experimental.cache_file` |
| `sniff_guard.tls/quic.detour_type` | общая карта | своя карта `detour_type` для TLS или QUIC |
| `impair_profiles` | нет | именованные шаблоны линии для outbound'ов `impair`, см. [§15](#15-outbound-impair--ухудшение-линии-для-испытаний) |
| `fast_fail` | выкл | отказ программе в раннем проходе, если выход не довезёт поток: `true` — всё по умолчанию, объект — `auto` и `ipv6_probe`, не названный ключ берёт умолчание |
| `fast_fail.auto` | `true` | проверки по настройкам, без сети: `ip_version`, `allowed_ips`, `network`, каждая по умолчанию `true` |
| `fast_fail.auto.ip_version` | `true` | у выхода нет адреса версии IP назначения |
| `fast_fail.auto.allowed_ips` | `true` | назначение вне `allowed_ips` пиров WireGuard или вне маршрутов tailnet |
| `fast_fail.auto.network` | `true` | выход не везёт сеть потока, TCP или UDP |
| `fast_fail.ipv6_probe` | `true` | проба IPv6 через узел; выключается только значением `false` |
| `fast_fail.ipv6_probe.exclude` | четыре типа туннелей | типы выходов, которые не пробуются |
| `fast_fail.ipv6_probe.addresses` | DNS Cloudflare, Google и Alibaba, IPv6 и IPv4 | адреса пробы, порт 443 |
| `fast_fail.ipv6_probe.ttl` | `30m` | через это время отметка устаревает, и трафик запускает новую пробу |
| `fast_fail.ipv6_probe.timeout` | `5s` | сколько проба ждёт ответов |

```jsonc
"lx": {
  "wg": { "idle": { "suspend": "30s", "suspend_reachable": "5m" } },
  "masque": {
    "idle_timeout": "5m",
    "receive_queue": 512   // с rc.16 не нужен: 1024 места есть и без него
  },
  "detour": { "mtu_align": "clamp", "strip": true },
  "sniff_guard": {
    "tls":  { "method": "record_fragment" },
    "quic": { "method": "decoy_first_byte" }
  }
}
```

Удалённые ключи (`lx.quic_sniff_decoy`, `lx.awg_masquerade`, плоские ключи сна `lx.wg`,
`route.lx_idle_*`) — ошибка загрузки; что ставить вместо них — в
[lx-block.ru.md](lx-block.ru.md#удалённые-ключи).

Плоская форма `{"ip_version", "allowed_ips"}` линии 1.14 здесь — ошибка загрузки: ключи живут в
`lx.fast_fail.auto`. Для TCP за строкой `sniff` `lx.fast_fail` работает вместе с ключом
`tcp_lookahead` на этой строке: `true` или `{"ip_version": [6]}` ведёт TCP дальше по правилам без
имени, до выхода. Рекомендуемая форма — `"lx": {"fast_fail": true}` и
`"tcp_lookahead": {"ip_version": [6]}`; формы, проба, алгоритм и примеры — в
[lx-connection-path.ru.md](lx-connection-path.ru.md#8-lxfast_fail-отказ-от-выхода-который-не-довезёт-соединение).

> 📖 Каждый подблок с логикой, ошибками загрузки и примерами — в [lx-block.ru.md](lx-block.ru.md);
> энергомодель сна — в [lx-energy.ru.md](lx-energy.ru.md).

---

## 14. Tailscale: выключить Taildrop

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `disable_taildrop` | `false` | на endpoint'е `tailscale`: не принимать и не отправлять файлы Taildrop |

```json
{ "type": "tailscale", "tag": "ts", "disable_taildrop": true }
```

С `true` узел не принимает файлы: отправитель получает ошибку 404. Отправка с узла тоже отвергается, в статусе `canShareFiles = false`. Файлы, полученные до этого, остаются на диске в `taildrop_directory`, но ядро папку не читает: через API их не увидеть, не открыть и не удалить, пока ключ не снят. Другие устройства tailnet всё равно видят узел получателем: это задаёт админка Tailscale, а не узел.

---

## 15. Outbound `impair` — ухудшение линии для испытаний

Outbound `impair` намеренно ухудшает соединения, которые через него идут: узкое место с очередью,
задержка и её разброс, потери сериями, скачки скорости, остановки и обрывы по расписанию — для всех
соединений или только для части. Нужен, чтобы проверять балансировку, failover и цепочки на своих
серверах под плохой линией. Соединяется он как `direct` или через свой `detour`, ухудшает обе
стороны с одного конца, без root и netem. Build-тег `with_lx_impair` есть в десктопных `LX_TAGS` и в
AAR; пока в конфиге нет `"type": "impair"`, он ничего не делает. При старте `impair` пишет в лог
предупреждение, что линия ухудшается намеренно.

Ключи outbound'а кроме ключей соединения `direct`:

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `link_params` | без ухудшения | линия outbound'а: все ключи линии лежат здесь |
| `sublinks` | нет | вторая ступень для подошедших соединений: один сайт, порт, доля потоков |
| `schedule`, `schedule_repeat` | нет | изменения линии и подлиний по времени; длина повторяющегося круга |
| `start` | `process` | от чего отсчитывается расписание: старт процесса или первый трафик (`first_use`) |
| `seed` | случайное | зерно: одинаковое даёт те же потери и скачки |

`link_params` — один и тот же объект у outbound'а, в подлинии, в записи расписания, в `impair set` и
в профиле:

| Ключ | По умолчанию | Что задаёт |
|------|--------------|------------|
| `profile` | нет | шаблон: `dsl`, `lte-walk`, `wifi-lossy` или имя из `lx.impair_profiles`; остальные ключи его подстраивают |
| `rate`, `queue` | без ограничения, `"50ms"` | скорость узкого места (`"10mbit"`) и очередь перед ним (время или размер) |
| `delay`, `jitter` | `0` | добавочная задержка в одну сторону и её разброс |
| `reorder` | `false` | разрешить датаграммам обгонять друг друга из-за разброса |
| `loss`, `loss_burst` | `0`, `1` | доля потерь (`"0.5%"`) и средняя длина серии потерь |
| `stream_stall` | max(200ms, 2·`delay` + 4·`jitter`) | на сколько поток останавливается при потере, 1ms..60s |
| `vary`, `stall` | нет | скачки скорости и случайные остановки линии; `false` выключает их |
| `outage`, `reset` | `false` | линия молча пропадает; `reset` рвёт соединения (только расписание, `impair set`, подлиния) |
| `up`, `down` | — | те же ключи для одного направления |

Основное положение — под прокси-узлом: прокси ссылается на `impair` своим `detour`, и ухудшается
дорога до сервера прокси.

```jsonc
{"type": "vless", "tag": "via-se", "server": "se.example.net", "server_port": 443, "detour": "slow-se" /* … */},
{"type": "impair", "tag": "slow-se", "seed": 1, "link_params": {"rate": "10mbit", "delay": "20ms", "loss": "0.5%"}}
```

Линия меняется на лету командами `sing-box api impair set|schedule|status` и соответствующими
командами gRPC.

> 📖 Все ключи с диапазонами, подлинии, расписание, профили, управление на лету, как ухудшаются
> датаграммы и потоки, ошибки и рецепты для испытаний `balancer` и `failover` — в
> [lx-impair.ru.md](lx-impair.ru.md).

---

## 16. Linux: `auto_redirect` и `rp_filter`

`auto_redirect` на inbound `tun` добавляет к маршрутам `auto_route` правила файрвола: этими правилами TCP-соединения самой машины и её клиентов в LAN перенаправляются в ядро. Он есть только на Linux и только вместе с `auto_route`; без них конфиг отвергается при загрузке с ошибкой `` `auto_redirect` is only supported on Linux `` или `` `auto_route` is required by `auto_redirect` ``. Правила по умолчанию — nftables. С переменной окружения `DISABLE_NFTABLES=true` правила — iptables, и в `PATH` должен быть `iptables`; без `ip6tables` IPv6 не перенаправляется, в логе ошибка. TUN с `netns` работает только с nftables.

После установки правил ядро меняет настройки в `/proc/sys`:

| Настройка | Когда | Во время работы | После штатной остановки |
|-----------|-------|-----------------|-------------------------|
| `net.ipv4.ip_forward` | у TUN есть IPv4-адрес | `1` | `1` |
| `net.ipv4.conf.<имя>.rp_filter` для `all`, `default`, `lo` и каждого интерфейса | у TUN есть IPv4-адрес | `0` | значение до старта, см. ниже |
| `net.ipv6.conf.all.forwarding` | у TUN есть IPv6-адрес | `1` | `1` |
| `net.ipv6.conf.<имя>.accept_ra`, где было `1` | у TUN есть IPv6-адрес и `net.ipv6.conf.all.forwarding` ещё не `1`; ставится прямо перед включением форвардинга | `2` | `2` |

`rp_filter` ставится в `0`, потому что при включённой проверке обратного пути ядро Linux отбрасывает перенаправленные пакеты клиентов LAN на интерфейсе, через который они пришли. Запись, которую ядро Linux отклонило, попадает в лог предупреждением `write /proc/sys/…` (для `accept_ra` — строкой `overrule /proc/sys/…` уровня `debug`), старт продолжается. Апстримный sing-box пишет эти значения и ни одно не возвращает. На Android ядро эти настройки не трогает.

Форк возвращает `rp_filter`:

- Перед записью `0` ядро запоминает все значения `rp_filter` в `/proc/sys/net/ipv4/conf`, кроме `0`.
- Когда в этом network namespace останавливается последний TUN с `auto_redirect` этого процесса, запомненные значения записываются обратно.
- Ключ, в котором к этому моменту уже не `0`, остаётся как есть: его кто-то изменил, пока ядро работало.
- Ключи исчезнувших интерфейсов пропускаются. Интерфейс, созданный во время работы, в список не попал и остаётся с `0`: Linux даёт новому интерфейсу значение `default`.
- Неудачная запись при возврате попадает в лог предупреждением.
- Перечитывание конфига в `sing-box run` (SIGHUP) закрывает старый экземпляр до старта нового, поэтому значения возвращаются и снова ставятся в `0`.

Каждая смена `rp_filter` оставляет строку в логе inbound (`inbound/tun[<тег>]: …`), уровень `info`:

| Когда | Строка |
|-------|--------|
| старт, перед записью `0`: какие ключи меняются и что в них было | `auto_redirect: setting rp_filter to 0 (was: all=1, default=1, eth0=2, tun0=2)` |
| старт, во всех ключах уже `0`, запоминать нечего | `auto_redirect: rp_filter is already 0 everywhere, nothing to restore on stop` |
| штатная остановка: какие значения возвращены | `auto_redirect: rp_filter restored (all=1, default=1, eth0=2, tun0=2)` |
| остановка, часть ключей кто-то изменил за время работы | в конце той же строки `; left alone, changed while running: eth0=1` |
| остановка, изменены все запомненные ключи | `auto_redirect: rp_filter not restored; left alone, changed while running: all=2` |
| возврат значения отклонён ядром Linux (уровень `warn`) | `auto_redirect: restore rp_filter of eth0 to 2: <ошибка>` |

`tun0` в примере — сам TUN: если большее из `all` и его собственного значения равно `1`, ядро при подъёме интерфейса ставит ему `rp_filter` = `2`, и этот ключ попадает в список вместе с остальными.

Второй TUN с `auto_redirect` того же процесса в том же network namespace при старте строку не пишет: нули в ключах поставил первый. Если запомнить было нечего, остановка тоже ничего не пишет.

Значения остаются `0`, если процесс убит SIGKILL, упал или убит по нехватке памяти. Они могут остаться `0` и тогда, когда `sing-box run` завершается с `sing-box did not close!`: так бывает, если остановка идёт дольше 10 с, и TUN к этому моменту может быть ещё не закрыт.

Два процесса sing-box с `auto_redirect` в одном network namespace ведут отдельные списки. Второй находит везде `0`, ничего не запоминает и пишет в лог `rp_filter is already 0 everywhere`. Первый остановившийся возвращает значения, и проверка обратного пути включается, пока второй ещё работает.

После убийства процесса или падения `sysctl net.ipv4.conf.all.rp_filter` показывает `0`. Следующий старт находит одни нули и ничего не запоминает, поэтому и его штатная остановка значения не вернёт. В логе этого старта остаётся строка `rp_filter is already 0 everywhere, nothing to restore on stop`: по ней видно, что значения были нулевыми ещё до запуска. Они возвращаются перезагрузкой или командой `sysctl -w net.ipv4.conf.<имя>.rp_filter=<значение>` для каждого ключа, со значением, которое было на машине до запуска.

> 📖 Задача с прогонами приёмки — [возврат rp_filter после auto_redirect](../SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md).
