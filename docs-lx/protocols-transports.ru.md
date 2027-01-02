# Протоколы и транспорты — полный справочник параметров

> 🌐 English version: **[protocols-transports.md](protocols-transports.md)**.

> 🧭 **Где что искать.** Документация форка — три уровня, по вопросу читателя:
> [lx-config](lx-config.ru.md) — что есть в форке и как включить;
> [protocols-transports](protocols-transports.ru.md) — каждое поле, тип, дефолт, текст ошибки;
> [xray-protocols-explained](xray-protocols-explained.ru.md), [amneziawg-explained](amneziawg-explained.ru.md),
> [masque-explained](masque-explained.ru.md) и [trusttunnel-protocols-explained](trusttunnel-protocols-explained.ru.md) —
> как устроено, почему, как сделано у нас и чем отличается от ванили.

Справочник описывает каждое поле downstream-фич протоколов и транспортов `sing-box-lx`: тип,
дефолт, проверку и точный текст ошибки. Дефолты и строки ошибок взяты из option-структур
(`option/v2ray_xhttp.go`, `option/wireguard_awg.go`, `option/masque_client_lx.go`,
`option/trusttunnel.go`) и реализаций протоколов.

Обзор всех фич форка (idle-suspend, DNS-группа, `lxd`, наблюдаемость) с короткими примерами — в
[lx-config.ru.md](lx-config.ru.md).

## Оглавление

- [Фичи и build-теги](#фичи-и-build-теги)
- [1. XHTTP транспорт](#1-xhttp-транспорт)
  - [1.1 Режимы](#11-режимы)
  - [1.2 Основные поля (v1)](#12-основные-поля-v1)
  - [1.3 Размещение session / seq (v2)](#13-размещение-session--seq-v2)
  - [1.4 Размещение uplink-данных (v2, packet-up)](#14-размещение-uplink-данных-v2-packet-up)
  - [1.5 X-Padding обфускация (v2)](#15-x-padding-обфускация-v2)
  - [1.6 Тюнинг packet-up (v2)](#16-тюнинг-packet-up-v2)
  - [1.7 Переиспользование соединений — `xmux`](#17-переиспользование-соединений--xmux)
  - [1.8 Принятые-но-игнорируемые поля](#18-принятые-но-игнорируемые-поля)
  - [1.9 Формы записи диапазонов](#19-формы-записи-диапазонов)
  - [1.10 Примеры](#110-примеры)
  - [1.11 Диагностика](#111-диагностика)
  - [1.12 Ошибки валидации (дословно)](#112-ошибки-валидации-дословно)
- [2. AmneziaWG 2.0/3.x (AWG2, AWG3)](#2-amneziawg-203x-awg2-awg3)
  - [2.1 Модель: AWG1 vs AWG2 vs AWG3](#21-модель-awg1-vs-awg2-vs-awg3)
  - [2.2 Junk- и signature-поля](#22-junk--и-signature-поля)
  - [2.3 Magic-заголовки `h1`–`h4`](#23-magic-заголовки-h1h4)
  - [2.4 CPS-декои `i1`–`i5` и формат тегов](#24-cps-декои-i1i5-и-формат-тегов)
  - [2.5 Сахар маскировки `id` / `ip` / `ib`](#25-сахар-маскировки-id--ip--ib)
  - [2.6 Бюджет MTU](#26-бюджет-mtu)
  - [2.7 Маппинг `awg.conf` 1:1](#27-маппинг-awgconf-11)
  - [2.8 Примеры](#28-примеры)
  - [2.9 Ошибки валидации (дословно)](#29-ошибки-валидации-дословно)
  - [2.10 AWG 3.x: защита заголовка, паддинг, хвосты, тайминги](#210-awg-3x-защита-заголовка-паддинг-хвосты-тайминги)
- [3. MASQUE (CONNECT-IP / WARP)](#3-masque-connect-ip--warp)
  - [3.1 Что это](#31-что-это)
  - [3.2 Ключи форка](#32-ключи-форка)
  - [3.3 Апстримные ключи](#33-апстримные-ключи)
  - [3.4 Что подставляет профиль `cloudflare`](#34-что-подставляет-профиль-cloudflare)
  - [3.5 Ключевой материал и форматы значений](#35-ключевой-материал-и-форматы-значений)
  - [3.6 Стратегия SNI](#36-стратегия-sni)
  - [3.7 Версия HTTP](#37-версия-http)
  - [3.8 Сон и keepalive](#38-сон-и-keepalive)
  - [3.9 Валидация при старте (fail-fast)](#39-валидация-при-старте-fail-fast)
  - [3.10 Переход с outbound'а `masque`](#310-переход-с-outboundа-masque)
  - [3.11 Примеры](#311-примеры)
  - [3.12 Частые грабли](#312-частые-грабли)
  - [3.13 Открытие через другой узел — `handshake.detour`](#313-открытие-через-другой-узел--handshakedetour)
- [4. gRPC-транспорт](#4-grpc-транспорт)
  - [4.1 `service_name`: формы Xray](#41-service_name-формы-xray)
- [5. REALITY и VLESS `encryption`](#5-reality-и-vless-encryption)
  - [5.1 Поля `tls.reality`](#51-поля-tlsreality)
  - [5.2 Отпечатки и гибридный key share](#52-отпечатки-и-гибридный-key-share)
  - [5.3 Фрагментация ClientHello](#53-фрагментация-clienthello)
  - [5.4 Ошибки валидации REALITY (дословно)](#54-ошибки-валидации-reality-дословно)
  - [5.5 Поле `encryption` у `vless`](#55-поле-encryption-у-vless)
  - [5.6 Ошибки валидации `encryption` (дословно)](#56-ошибки-валидации-encryption-дословно)
  - [5.7 Примеры](#57-примеры)
- [6. TrustTunnel outbound и inbound](#6-trusttunnel-outbound-и-inbound)
  - [6.1 Что это](#61-что-это)
  - [6.2 Поля outbound](#62-поля-outbound)
  - [6.3 Проверки при старте (дословно)](#63-проверки-при-старте-дословно)
  - [6.4 Поведение сессии](#64-поведение-сессии)
  - [6.5 Соответствие ключей outbound](#65-соответствие-ключей-outbound)
  - [6.6 Поля inbound](#66-поля-inbound)
  - [6.7 Поведение inbound](#67-поведение-inbound)
  - [6.8 Соответствие ключей inbound](#68-соответствие-ключей-inbound)
  - [6.9 Примеры](#69-примеры)
- [7. HTTP-заголовок Xray (`headerType=http`)](#7-http-заголовок-xray-headertypehttp)
  - [7.1 Из ссылки в конфиг](#71-из-ссылки-в-конфиг)
  - [7.2 Пример](#72-пример)
  - [7.3 Диагностика](#73-диагностика)

---

## Фичи и build-теги

| Фича | Build tag | Куда крепится | Глава |
|------|-----------|---------------|-------|
| **XHTTP** транспорт (Xray "splithttp"/"xhttp") | `with_xhttp` | блок `transport` у VLESS / VMess / Trojan outbound | [§1](#1-xhttp-транспорт) |
| **AmneziaWG 2.0/3.x** (AWG2, AWG3) обфускация | `with_awg` | промо-поля на `wireguard` endpoint | [§2](#2-amneziawg-203x-awg2-awg3) |
| **MASQUE** (CONNECT-IP / WARP): профиль WARP, меньшие сегменты TCP по IPv6 и сон для апстримного endpoint'а | — (HTTP/3 требует `with_quic`, он есть в `LX_TAGS`) | `endpoints[].type: "masque-client"` | [§3](#3-masque-connect-ip--warp) |
| **REALITY**-клиент (гибридный key share, `key_share`, фрагментация) и **VLESS `encryption`** | — (REALITY внутри `with_utls`) | блок `tls` у TLS-over-TCP outbound; плоское поле `encryption` у `vless` | [§5](#5-reality-и-vless-encryption) |
| **TrustTunnel** outbound и inbound (протокол AdGuard VPN) | `with_trusttunnel` (+ `with_quic` для HTTP/3); есть в `LX_TAGS` и в AAR | `outbounds[].type` / `inbounds[].type: "trusttunnel"` | [§6](#6-trusttunnel-outbound-и-inbound) |

[§4](#4-grpc-транспорт) описывает апстримный gRPC-транспорт: форк добавил в нём формы
`service_name`, совместимые с Xray.

[§7](#7-http-заголовок-xray-headertypehttp) — о ссылках с `headerType=http`: какой конфиг из них получается и какие не поддержаны.

Ключи, UUID и адреса в примерах — плейсхолдеры.

Desktop/CLI-бинарь несёт все фичи таблицы и собирается одной командой:

```bash
make -f Makefile.lx lx-build
```

Без тега фичи в сборке нет, и конфиг, который её использует, отвергается с ошибкой.
Тихого даунгрейда до простого транспорта нет: он снял бы обфускацию. Тексты ошибок:

- XHTTP без `with_xhttp` → `create client transport: xhttp: unknown transport type: xhttp`
- AWG-поле без `with_awg` → `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg`
- `trusttunnel` без `with_trusttunnel` →
  `trusttunnel is not included in this build, rebuild with -tags with_trusttunnel`

---

# 1. XHTTP транспорт

> 🧭 Как XHTTP устроен, почему так и как сделан в форке — [xray-protocols-explained §4](xray-protocols-explained.ru.md#4-xhttp); диагностика по симптому — там же, [§4.6](xray-protocols-explained.ru.md#46-расхождение-с-сервером-проявляется-тишиной-а-не-ошибкой). Здесь — только поля, дефолты и ошибки.

XHTTP (Xray "splithttp"/"xhttp") — v2ray-транспорт, который туннелирует прокси
поверх обычных HTTP-запросов. По умолчанию это HTTP/2; HTTP/1.1 или HTTP/3 — когда
их запрашивает TLS-блок ([версия HTTP](#версия-http)). Транспорт крепится к
VLESS / VMess / Trojan через общий блок `transport` и сочетается с TLS, включая
Reality. XTLS-Vision поверх XHTTP работает только вместе с `encryption` у
VLESS-outbound'а: тогда Vision опирается на слой шифрования, а не на TLS
транспорта, как в Xray.

JSON-ключи — в snake_case, как в sing-box-extended и остальном sing-box. Поля с пометкой v2 в
заголовке раздела включаются явно; без них действуют дефолты Xray.
Реализован только клиент: inbound с транспортом `xhttp` не загружается.

## 1.1 Режимы

`mode` выбирает, как сформированы потоки запроса/ответа (Xray-совместимо):

| Режим | Форма |
|-------|-------|
| `auto` (дефолт) | резолвится в `stream-one` на Reality TLS, иначе в `packet-up` — то же правило, что применяет Xray |
| `packet-up` | отдельный GET download-поток + последовательные POST upload-пакеты |
| `stream-up` | один стримовый POST upload + отдельный GET download-поток |
| `stream-one` | один двунаправленный HTTP-поток (тело запроса вверх, тело ответа вниз) — ближайший аналог httpupgrade |

Оставляйте `mode` на `auto`. Задавайте явно, если сервер настроен на конкретный режим.

### Версия HTTP

Отдельного ключа нет: версия HTTP выводится из блока `tls` outbound'а по правилу
Xray (`decideHTTPVersion`). Все режимы работают на всех версиях.

| TLS | Reality | `tls.alpn` | Версия | Провод |
|-----|---------|-----------|--------|--------|
| выкл | — | — | HTTP/1.1 | TCP |
| вкл | вкл | любой | HTTP/2 | TCP + Reality |
| вкл | выкл | пусто | HTTP/2 | TCP + TLS, ALPN `h2` |
| вкл | выкл | два и больше элементов | HTTP/2 | TCP + TLS, ALPN как в конфиге |
| вкл | выкл | `["http/1.1"]` | HTTP/1.1 | TCP + TLS |
| вкл | выкл | `["h3"]` | HTTP/3 | UDP + QUIC |
| вкл | выкл | любой другой один элемент | HTTP/2 | TCP + TLS, ALPN как в конфиге |

- Элемент сравнивается точно (`h3`, `http/1.1`).
- **HTTP/3** требует сборки с `with_quic` (у всех поставляемых сборок он есть); без него конфиг с
  `alpn: ["h3"]` не грузится ([§1.12](#112-ошибки-валидации-дословно)). QUIC-рукопожатие идёт с
  профилем Chrome. `utls.fingerprint` на HTTP/3 не применяется: при загрузке выходит предупреждение,
  конфиг грузится, Xray ведёт себя так же. ECH на HTTP/3 не поддержан: конфиг грузится, дозвон узла
  отвечает ошибкой. Трафик HTTP/3 идёт по UDP через тот же `detour`.
- **HTTP/1.1**: долгие запросы (download-GET, потоковый POST) идут каждый по своему
  соединению с `Connection: close`. Upload-POST'ы `packet-up` переиспользуют
  keep-alive-соединения.
- **Reality — всегда HTTP/2.** `tls.alpn` без `h2` заменяется на `["h2"]` с
  предупреждением: иначе Reality-сервер с `alpn: ["h3"]` по TCP не поднимется.
- **Без TLS — HTTP/1.1, как у Xray.** Сервер Xray принимает и HTTP/1.1, и h2c,
  поэтому работают и прямые узлы без TLS, и узлы за обратным прокси или CDN,
  который на незашифрованном порту говорит только HTTP/1.1. Мультиплексирования
  нет: каждый поток даунлинка и каждый потоковый запрос идут отдельным
  TCP-соединением.
- Не поддержаны `downloadSettings` Xray и `finalmask.quicParams`. QUIC работает
  с дефолтами Xray; контроль перегрузки — Cubic, у Xray — BBR.

## 1.2 Основные поля (v1)

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `type` | string | — | селектор — должен быть `"xhttp"` |
| `mode` | string | `auto` | см. [§1.1](#11-режимы) |
| `host` | string | `Host` из `headers`, иначе TLS SNI, иначе адрес сервера | HTTP-заголовок `Host` |
| `path` | string | `""` (корень) | префикс пути запроса; session id (и, для `packet-up`, upload sequence number) добавляются сегментами пути, когда их placement = `path`. Всё после первого `?` уходит строкой запроса без изменений |
| `headers` | object | набор Chrome | заголовки каждого XHTTP-запроса. Без `User-Agent` или с `User-Agent: chrome` клиент добавляет заголовки `fetch()` из Chrome (`User-Agent`, `Sec-CH-UA*`, `Sec-Fetch-*`, `Accept` и другие), заданные тобой не перезаписывает. `User-Agent: golang` оставляет дефолт Go, любой другой уходит как написан, и набор Chrome не добавляется |
| `x_padding_bytes` | string-диапазон | `"100-1000"` | включительный диапазон длины значения паддинга в байтах. Задаёт и длину legacy Referer `x_padding`, и длину паддинга в obfs-режиме |
| `no_grpc_header` | bool | `false` | не слать заголовок `Content-Type: application/grpc`, который стримовые режимы (`stream-one`, `stream-up`) шлют по умолчанию; аналог `NoGRPCHeader` Xray. Reverse-прокси и CDN включают стриминг ответа без буферизации по gRPC-типу, и без этого заголовка дозвон `stream-one` может висеть до таймаута. Не включайте, если сервер не отвергает gRPC-тип |

## 1.3 Размещение session / seq (v2)

Где передаются session id каждого запроса и, в `packet-up`, upload sequence number.
Session id опознаёт логическое соединение между расщеплёнными upload- и
download-потоками. Seq упорядочивает upload-POST-ы.

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `session_placement` | string | `path` | `path` \| `query` \| `header` \| `cookie` |
| `session_key` | string | `X-Session` (header) / `x_session` (query\|cookie) | имя, несущее session id при placement ≠ `path`; не используется для `path` |
| `seq_placement` | string | `path` | `path` \| `query` \| `header` \| `cookie`. Для `path` seq — второй добавленный сегмент |
| `seq_key` | string | `X-Seq` (header) / `x_seq` (query\|cookie) | имя, несущее seq при placement ≠ `path`; не используется для `path` |
| `session_table` | string | не задан | алфавит, из которого набирается случайный session id: имя предопределённого набора или свой ASCII-набор. Только клиент |
| `session_length` | string | не задан | длина session id, `"min-max"` или `"n"`. Действует только вместе с `session_table` |

По умолчанию session id — UUID с дефисами (`8f14e45f-ceea-4d31-9d4f-d0b8e5c1a2b7`),
его же шлёт ненастроенный Xray. `session_table` и `session_length` заменяют его
случайной строкой нужного вида: `"session_table": "Base62"` с
`"session_length": "16-32"` даёт `k7Qm2XpR9vLdA3wZ`. Так из URL уходит узнаваемый
отпечаток UUID, поэтому подбирайте форму под сервис, который имитируете.

Имена предопределённых алфавитов регистрозависимы, наборы байт-в-байт как у Xray:
`hex`, `HEX`, `number`, `alphabet`, `Alphabet`, `ALPHABET`, `base36`, `BASE36`,
`Base62`. Любое другое значение трактуется как свой ASCII-алфавит.

Обе опции задаются только вместе: одна без другой отвергается, отката к UUID нет.
Нижняя граница длины должна быть больше 0, а пространство id (`len(table) ^ min`) —
больше 2^31. Иначе два независимых клиента могут вытянуть одинаковый id и
склеиться в одну сессию на сервере.

Серверу форма не сообщается: для него session id — непрозрачный ключ группировки.
Ручка чисто клиентская: сервер менять не нужно, Xray-сервер принимает любую форму.
В Xray эти поля зовутся `sessionIDTable` / `sessionIDLength`.

> ⚠️ Когда session id и seq оба на `path` (дефолт), session id добавляется первым
> сегментом, а seq вторым, и сервер разбирает путь в этом порядке. Не меняйте их
> местами вручную.

## 1.4 Размещение uplink-данных (v2, packet-up)

Куда идёт upload-payload. Значения `header` и `cookie` допустимы только при явном
`mode: packet-up`; в другом режиме, включая `auto`, они дают ошибку при загрузке.

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `uplink_data_placement` | string | `auto` | `body` \| `auto` (== body) \| `header` \| `cookie`. `header`/`cookie` несут payload как `base64.RawURLEncoding`, нарезанный на заголовки `<key>-<i>` / cookie `<key>_<i>` |
| `uplink_data_key` | string | `X-Data` (header/auto) / `x_data` (cookie) | базовое имя для нарезанного header/cookie-payload; `""` для body |
| `uplink_chunk_size` | string-диапазон | cookie `2048-3072`, header `3000-4000`, иначе `= sc_max_each_post_bytes` | `"min-max"` диапазон (в base64-символах) каждого чанка; минимум прижимается к 64 |
| `uplink_http_method` | string | `POST` | HTTP-метод для upload-запросов (download всегда GET); приводится к верхнему регистру. `GET` действует только при явном `mode: packet-up`; в другом режиме клиент пишет предупреждение и берёт `POST` |

## 1.5 X-Padding обфускация (v2)

Обфускация работает, только когда `x_padding_obfs_mode` = `true`. Иначе клиент
шлёт legacy-паддинг в Referer; его формат описан абзацем после примеров
[§1.10](#110-примеры). Длину паддинга всегда задаёт `x_padding_bytes`
([§1.2](#12-основные-поля-v1)), а поля ниже выбирают, куда и как кладутся байты
паддинга.

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `x_padding_obfs_mode` | bool | `false` | главный переключатель. `false` → legacy Referer `x_padding`. `true` → настраиваемое семейство `x_padding_*` ниже |
| `x_padding_placement` | string | `queryInHeader` | `cookie` \| `header` \| `query` \| `queryInHeader` |
| `x_padding_key` | string | `x_padding` | имя cookie/query-параметра (не используется при placement `header`) |
| `x_padding_header` | string | `X-Padding` | имя заголовка (для placement `header` / `queryInHeader`) |
| `x_padding_method` | string | `repeat-x` | `repeat-x` (N литеральных байт `X`) \| `tokenish` (base62-токен, чья HPACK-Huffman-длина подогнана под ~N) |

## 1.6 Тюнинг packet-up (v2)

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `sc_max_each_post_bytes` | string-диапазон | `"1000000-1000000"` | `"min-max"` диапазон, ограничивающий один upload-POST (порог расщепления) |
| `sc_min_posts_interval_ms` | string-диапазон | `"30-30"` | `"min-max"` anti-burst задержка между последовательными POST-ами, в мс |

Следующий POST не ждёт ответа на предыдущий: без ответа могут быть до 16 POST-ов одного потока,
на HTTP/1.1 — один.

## 1.7 Переиспользование соединений — `xmux`

Без пула каждый XHTTP-поток проходит полное рукопожатие TCP + TLS (+ REALITY). `xmux`
переиспользует HTTP-соединения. Клиент применяет секцию `xmux` из подписки так же, как Xray.

Пул включён всегда, как в Xray-core. Дефолты таблицы действуют, только если секция `xmux`
отсутствует или полностью пуста. Секция хотя бы с одним полем берётся как есть: незаданный
диапазон в ней означает «без ограничения».

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `xmux.max_concurrency` | диапазон | unlimited | сколько потоков могут делить одно HTTP-соединение. Взаимоисключимо с `max_connections` |
| `xmux.max_connections` | диапазон | `3-3` | сколько соединений держит пул; ниже этого числа новое соединение открывается всегда. Взаимоисключимо с `max_concurrency` |
| `xmux.c_max_reuse_times` | диапазон | unlimited | сколько раз соединение может быть выдано под новый поток, прежде чем выйдет в отставку |
| `xmux.h_max_request_times` | диапазон | `600-900` | сколько HTTP-запросов может пройти через соединение до отставки. Считает запросы, не потоки — в `packet-up` один поток шлёт много upload-POST-ов |
| `xmux.h_max_reusable_secs` | диапазон | `1800-3000` | как долго соединение остаётся переиспользуемым, в секундах |
| `xmux.h_keep_alive_period` | int (секунды) | `0` = 45 с на HTTP/2, 10 с на HTTP/3 | Период keep-alive: ping на HTTP/2, QUIC keep-alive на HTTP/3. На HTTP/1.1 не действует. Отрицательное отключает keep-alive. Целое число, не диапазон |

Слишком большие значения приводятся к пределу при создании узла
([пределы](../SPECS/TASKS/220-OPTION_LIMITS/SPEC.ru.md)). Конфиг загружается, в журнале одно предупреждение на узел.

| Поле | Предел |
|---|---|
| `x_padding_bytes` | 65535 |
| `session_length` | 1024 |
| `sc_max_each_post_bytes` | 16777216 (16 МиБ) |
| `sc_min_posts_interval_ms` | 60000 (минута) |
| `xmux.max_connections` | 1024 |
| `xmux.max_concurrency`, `xmux.c_max_reuse_times`, `xmux.h_max_request_times`, `xmux.h_max_reusable_secs`, `xmux.h_keep_alive_period` | 2147483647 |

Значение из диапазона выбирается один раз, а не на каждый запрос: `max_concurrency` и
`max_connections` — при создании пула, лимиты переиспользования — при открытии каждого
соединения. Соединение на пределе выходит в отставку, но не рвётся,
пока его используют потоки: закрытие ждёт завершения последнего. Секция `download` не
поддержана.

Три отказа потока подряд выводят соединение из пула. Если пул после этого пуст, новое
соединение открывается с паузой: от 100 мс, с удвоением до 3 с; первый успех её сбрасывает.

## 1.8 Принятые-но-игнорируемые поля

Клиент принимает эти поля, чтобы конфиг в форме inbound или симметричная ссылка не
давали ошибку, но на них не реагирует:

| Ключ | Зачем существует |
|------|------------------|
| `sc_max_concurrent_posts` | legacy-ручка Xray (убрана из текущего Xray-core); текущий Xray и наш клиент начинают следующий POST, когда отправлено тело предыдущего |
| `server_max_header_bytes` | только сервер (`http.Server.MaxHeaderBytes`) |
| `no_sse_header` | только сервер (опустить `Content-Type: text/event-stream` на stream-down ответе); клиент никогда не смотрит `Content-Type` |
| `sc_max_buffered_posts` | только сервер (глубина буфера переупорядочивания upload) |
| `sc_stream_up_server_secs` | только сервер ("min-max" интервал keepalive-паддинга на stream-up ответе). Клиент не вырезает этот паддинг из stream-up download |

## 1.9 Формы записи диапазонов

Формы зависят от поля:

| Поля | Строка `"600-900"` | Строка `"4000"` (= `4000-4000`) | Число `4000` | Массив `[600, 900]` |
|---|---|---|---|---|
| `x_padding_bytes`, `session_length`, `uplink_chunk_size`, `sc_max_each_post_bytes`, `sc_min_posts_interval_ms` | да | да | нет, ошибка загрузки | нет, ошибка загрузки |
| `xmux.*`, кроме `h_keep_alive_period` | да | да | да | да |

Массив и число у `xmux` приняты ради конфигов, написанных под Xray и sing-box-extended.
Пустая строка означает дефолт из таблицы поля.

## 1.10 Примеры

### VLESS + XHTTP + Reality (`stream-one`)

```jsonc
{
  "type": "vless",
  "tag": "xhttp-out",
  "server": "example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64>", "short_id": "0123abcd" }
  },
  "transport": {
    "type": "xhttp",
    "mode": "stream-one",
    "host": "example.com",
    "path": "/xhttp",
    "x_padding_bytes": "100-1000"
  }
}
```

### packet-up за CDN, с пулом xmux

```jsonc
{
  "type": "vless",
  "tag": "xhttp-cdn",
  "server": "cdn.example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": { "enabled": true, "server_name": "cdn.example.com" },
  "transport": {
    "type": "xhttp",
    "mode": "packet-up",
    "path": "/down",
    "sc_max_each_post_bytes": "800000-1000000",
    "sc_min_posts_interval_ms": "10-30",
    "xmux": {
      "max_concurrency": "4-8",
      "h_max_request_times": "600-900",
      "h_max_reusable_secs": "1800-3000",
      "h_keep_alive_period": 45
    }
  }
}
```

### HTTP/3 (`alpn: ["h3"]`)

Сервер слушает XHTTP только по QUIC (Xray `tlsSettings.alpn: ["h3"]`).

```jsonc
{
  "type": "vless",
  "tag": "xhttp-h3",
  "server": "example.com",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "tls": {
    "enabled": true,
    "server_name": "example.com",
    "alpn": ["h3"],
    "certificate_public_key_sha256": ["<base64-sha256-ключа-сервера>"]
  },
  "transport": {
    "type": "xhttp",
    "mode": "stream-up",
    "path": "/xhttp"
  }
}
```

С выключенным `x_padding_obfs_mode` (дефолт) паддинг идёт как `x_padding=XXX…`
в заголовке `Referer`, как у Xray по умолчанию. Сервер Xray проверяет длину
`x_padding` (дефолт 100–1000) и без неё отвечает `400`. Формат проверен на живом
сервере Xray (3x-ui).

## 1.11 Диагностика

Диагностика по симптому — в объясняющем документе: [xray-protocols-explained §4.6 «Расхождение с
сервером проявляется тишиной, а не
ошибкой»](xray-protocols-explained.ru.md#46-расхождение-с-сервером-проявляется-тишиной-а-не-ошибкой).
Поле, которое принято, но ни на что не влияет, ищи в [§1.8](#18-принятые-но-игнорируемые-поля).

## 1.12 Ошибки валидации (дословно)

Перед каждым текстом outbound добавляет `create client transport: xhttp: `.

| Конфиг | Ошибка |
|--------|--------|
| `mode` не из набора | `v2ray-xhttp: unknown mode: X` |
| `session_placement`, `seq_placement`, `uplink_data_placement` или `x_padding_placement` не из набора | `v2ray-xhttp: unsupported session_placement: X` (называется поле) |
| `x_padding_method` не из набора | `v2ray-xhttp: unknown x_padding_method: X` |
| `uplink_data_placement: header` / `cookie` не в `packet-up` | `v2ray-xhttp: uplink_data_placement can be header only in packet-up mode` |
| `session_table` без `session_length` или наоборот | `v2ray-xhttp: session_table and session_length must be set together` |
| `session_table` с не-ASCII символами | `v2ray-xhttp: session_table must be ASCII` |
| нижняя граница `session_length` не больше 0 | `v2ray-xhttp: session_length floor must be above 0` |
| пространство session id меньше 2^31 | `v2ray-xhttp: session_table/session_length yield fewer than 2147483648 possible ids (alphabet 16 chars ^ min length 4); widen either to avoid session collisions` |
| `max_connections` вместе с `max_concurrency` | `v2ray-xhttp: xmux.max_connections cannot be specified together with xmux.max_concurrency` |
| диапазон не из чисел | `parse x_padding_bytes: …`, `parse x_padding_bytes min: …` / `max: …` (называется поле) |
| `alpn: ["h3"]` в сборке без `with_quic` | `v2ray-xhttp: HTTP/3 (tls.alpn ["h3"]) requires the with_quic build tag` |

---

# 2. AmneziaWG 2.0/3.x (AWG2, AWG3)

> 🧭 Как AmneziaWG устроен, бюджет MTU, графт и валидация — [amneziawg-explained](amneziawg-explained.ru.md); типичные отказы — там же, [§10](amneziawg-explained.ru.md#10-типичные-отказы). Здесь — только поля, дефолты и ошибки.

AWG — это WireGuard с обфускацией против DPI: AWG2 меняет форму пакетов, AWG3
вдобавок шифрует их заголовки и рандомизирует размеры и тайминги
([§2.10](#210-awg-3x-защита-заголовка-паддинг-хвосты-тайминги)). AWG настраивается
как обычный `wireguard` endpoint sing-box с дополнительными промо-полями. Все они
лежат в корне endpoint, ни одно не на peer — как секция `[Interface]` в `.conf`
для `awg-quick`. С `with_awg` поля передаются в device. Конфиг без единого
AWG-поля — обычный WireGuard endpoint, байт-в-байт как в апстриме.

Обфускация — слой между модулем WireGuard в ядре и UDP-сокетом
([как это работает](amneziawg-explained.ru.md#61-обфускация--слой-между-wireguard-и-сокетом)).
Все поля ядро проверяет при загрузке конфига, и `sing-box check` показывает те же ошибки.

## 2.1 Модель: AWG1 vs AWG2 vs AWG3

| Слой | Ключи |
|------|-------|
| **AWG1** | `jc`, `jmin`, `jmax`, `s1`, `s2`, `h1`–`h4` одиночными значениями |
| **AWG2** | AWG1 плюс `i1`–`i5`, `s3`/`s4`, `h1`–`h4` диапазоном `"min-max"`, сахар `id`/`ip`/`ib` |
| **AWG3** | AWG2 плюс `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, диапазонные тайминги и диапазонный `persistent_keepalive_interval` ([§2.10](#210-awg-3x-защита-заголовка-паддинг-хвосты-тайминги)) |

Что каждый слой делает с пакетами и зачем — [amneziawg-explained §0–§4](amneziawg-explained.ru.md#0-awg-добавляет-к-wireguard-три-слоя-обфускации).

На клиенте и сервере должны совпадать `s1`–`s4`, `h1`–`h4` и `header_protection_key`: по ним
приёмник разбирает пакет, а стороны их не согласовывают. `jc`/`jmin`/`jmax`, `i1`–`i5` и
клиентские поля AWG3 действуют только на своей стороне. Проще всего брать все значения из одного
`awg.conf`.

## 2.2 Junk- и signature-поля

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `jc` | int | `0` (не задан) | число junk-пакетов, отправляемых до рукопожатия |
| `jmin` | int | `0` | минимальный размер этих junk-пакетов; не больше `jmax`, иначе ошибка загрузки |
| `jmax` | int | `0` | максимальный размер этих junk-пакетов. Держите ниже path MTU, расчёт — в [§2.6](#26-бюджет-mtu) |
| `s1` | int | `0` | junk перед сообщением рукопожатия INIT |
| `s2` | int | `0` | junk перед сообщением рукопожатия RESPONSE |
| `s3` | int | `0` | параметр размера junk из AWG 2.0; паддит только сообщения cookie-reply и на MTU не влияет |
| `s4` | int | `0` | параметр размера junk из AWG 2.0; добавляется перед каждым transport (data) сообщением, поэтому требует пониженного [MTU](#26-бюджет-mtu) |

## 2.3 Magic-заголовки `h1`–`h4`

`h1`–`h4` переопределяют четыре magic-значения типов сообщений WireGuard. Каждое —
либо одно `uint32`, либо включительная строка-диапазон `"min-max"`.

| Ключ | Тип | Смысл |
|------|-----|-------|
| `h1` | int \| `"min-max"` string | magic для типа сообщения 1 (дефолт `1`) |
| `h2` | int \| `"min-max"` string | magic для типа сообщения 2 (дефолт `2`) |
| `h3` | int \| `"min-max"` string | magic для типа сообщения 3 (дефолт `3`) |
| `h4` | int \| `"min-max"` string | magic для типа сообщения 4 (дефолт `4`) |

- Одно `uint32` (`1234567890`, стиль AWG 1.x) фиксирует значение.
- Строка-диапазон (`"43613244-384550127"`, диапазонные заголовки AWG 2.0)
  заставляет device выбирать случайное значение из диапазона на каждое сообщение.
- `0` или `""` = unset, считается WireGuard-дефолтом `1`/`2`/`3`/`4`. Простое
  число `N` эквивалентно диапазону `"N-N"`.
- Когда ядро отдаёт конфиг обратно, одиночное значение — JSON-число, диапазон —
  JSON-строка.

> ⚠️ Четыре диапазона не должны перекрываться; unset-заголовок считается своим
> WireGuard-дефолтом. Иначе конфиг не загружается: `amneziawg: h1 and h2 must not overlap`.
> Задавайте все четыре вместе, как это делают AWG2-экспорты.

## 2.4 CPS-декои `i1`–`i5` и формат тегов

`i1`–`i5` — пакеты-приманки Controlled Packet Sequence (CPS) из AWG 2.0; они
уходят по порядку до рукопожатия. Это регистрозависимые строки в формате тегов, они
соответствуют 1:1 ключам `i1`..`i5` amneziawg-go.

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `i1` … `i5` | string | `""` | CPS-пакеты-приманки, шлются по порядку. `i1` обычно имитирует известный протокол (заголовок QUIC или STUN) и взаимоисключим с сахаром [`id`/`ip`/`ib`](#25-сахар-маскировки-id--ip--ib) |

Формат тегов: имена строчными, регистр и порядок важны, неизвестный тег — ошибка.

| Тег | Выдаёт |
|-----|--------|
| `<b 0xHEX>` | статические байты (литеральный hex) |
| `<t>` | текущее время, Unix-секунды, 4 байта |
| `<c>` | счётчик пакетов, 4 байта, старший первым: на каждом рукопожатии случайное значение, с каждым отправленным пакетом `i1`–`i5` на единицу больше; аргумента нет |
| `<r N>` | N случайных байт |
| `<rc N>` | N случайных латинских букв |
| `<rd N>` | N случайных цифр |

Пример: `"i1": "<b 0x000100002112a442><r 12>"` — статический 8-байтовый префикс, за
ним 12 случайных байт.

## 2.5 Сахар маскировки `id` / `ip` / `ib`

Вместо CPS-строки `i1`, написанной руками, маскировку можно объявить тремя ключами:
домен, протокол и браузер. Имена ключей те же, что у
[WireSock Secure Connect](https://www.wiresock.net/). Ядро само генерирует из них декой
на месте `i1`.

| Ключ | Тип | Смысл |
|------|-----|-------|
| `id` | string | Домен маскировки: хост, который выглядит обычным для вашего региона, напр. `www.google.com`. Строгий LDH-хост. Вшивается в декой для `ip=quic` (как SNI в ClientHello), `ip=dns` (как QNAME) и `ip=sip` (как домен вызывающего); `ip=stun` некуда нести имя хоста, и он его игнорирует. Обязателен только для `quic`; для `dns`/`sip` без `id` генерируется псевдо-имя. Заданное значение всегда проходит LDH-проверку: значения с инъекцией отвергаются |
| `ip` | string | Протокол маскировки: `quic` \| `dns` \| `stun` \| `sip` |
| `ib` | string | Браузер маскировки: `chrome` \| `chrome-full` \| `firefox` \| `curl`. Только при `ip=quic`. Задаёт TLS-отпечаток ClientHello и раскладку фреймов Initial (подробности — в описании `quic` ниже). Для обычного узла берите `chrome`: датаграмма `chrome-full` длиннее MTU |

Декой уходит до рукопожатия, как написанный руками `i1`. Каждый профиль — запрос, с которого
клиент своего протокола начинает обмен:

- **`quic`** — QUIC Initial ([RFC 9001](https://www.rfc-editor.org/rfc/rfc9001)) с целым ClientHello: SNI — ваш `id`,
  отпечаток — браузера из `ib`, фреймы разложены как у его стека:
  - `chrome` — Chrome 155 без PQ key_share, 1250 байт, ClientHello разрезан
    на CRYPTO-фреймы 2–10 раз в случайных местах, с 2–10 PING и PADDING вразброс (`QuicChaosProtector`);
  - `chrome-full` — Chrome 155 с `X25519MLKEM768`, один Initial ~2 КБ больше MTU
    (два IP-фрагмента);
  - `firefox` и `curl`/пусто — один CRYPTO плюс PADDING.

  Ядро собирает новый Initial на каждое рукопожатие: раскладка, DCID и random всякий раз
  другие, поэтому общей для пользователей сигнатуры нет. Initial всегда один: по полевым
  прогонам ClientHello, размазанный по нескольким Initial, на пути к WARP отбрасывается, а
  порядок фреймов внутри одного пакета значения не имеет.
- **`dns`** — клиентский DNS query (QR=0, QTYPE HTTPS/тип 65) с QNAME = ваш `id` и
  обычной EDNS OPT-записью без опций. Так выглядит запрос stub-резолвера.
- **`stun`** — WebRTC/ICE STUN Binding Request (magic cookie + USERNAME +
  ICE-CONTROLLING + PRIORITY + SOFTWARE + MESSAGE-INTEGRITY + FINGERPRINT). Это
  проверка связности, с которой начинает ICE-агент.
- **`sip`** — SIP INVITE request без тела (`i1`: request-line + Via /
  Max-Forwards / To / From / Call-ID / CSeq / Contact + `Content-Type:
  application/sdp` и `Content-Length: 0`, без SDP-тела). `id` — домен вызывающего в
  `From`, `Via`, `Call-ID` и `Contact`; без `id` ядро его сочиняет. Домен вызываемого и имена
  пользователей всегда сгенерированы. `i2` профиль не занимает.

Куда `id` попадает на провод:

| `ip` | декой | `id` виден посреднику? |
|------|-------|---------------------|
| `quic` | QUIC Initial, `id` = SNI | да: DPI, расшифровывающий Initial (ключи выводятся из DCID), прочтёт `id`, если соберёт фреймы по порядку |
| `dns` | EDNS query (QR=0), `id` = QNAME | да, открытым текстом |
| `sip` | SIP INVITE, `id` = домен вызывающего | да (когда задан), открытым текстом |
| `stun` | STUN Binding Request | нет: в STUN нет поля под имя хоста |

Какой профиль выбирать и почему на устройстве прошёл только `quic` —
[amneziawg-explained §3.3–§3.4](amneziawg-explained.ru.md#33-сахар-маскировки-id--ip--ib).

### Заметки и ограничения

- `id`/`ip`/`ib` и явный `i1` взаимоисключимы: конфиг с обоими отвергается.
- Браузерный ClientHello у `chrome`, `chrome-full` и `firefox` требует сборки с
  `with_utls` (тег есть в `LX_TAGS` и в AAR). Без тега они шлют тот же ClientHello без
  отпечатка браузера, что `curl` и пустой `ib`.
- Для Cloudflare WARP берите `ip=quic`: на устройстве в LTE через DPI прошёл только он, а
  `dns`, `stun` и `sip` упёрлись в таймаут.
- Если endpoint идёт через `detour` на релей, который сниффит SNI, релей может увести весь поток на
  домен из `id`. Защита — секция `quic` блока
  [`lx.sniff_guard`](lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni).

> 📖 [Подробные примеры](../SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.ru.md) —
> полные конфиги по каждому профилю (включая Cloudflare WARP), генерируемый CPS для
> каждого и дословные ошибки валидации.

## 2.6 Бюджет MTU

`s4` добавляет junk перед каждым transport-пакетом, поэтому AWG-endpoint требует
`mtu` ниже, чем обычный WireGuard. `s3` паддит только cookie-reply и на бюджет не
влияет. Слишком большой `mtu` не мешает рукопожатию, но ломает передачу данных. С флагом DF на
сокете в логе предупреждение:

```
peer(…): data transmission failed: … message too long
```

Бюджет против 1500-байтового пути:

```
mtu ≤ 1500 − 28 (UDP/IP) − 32 (WireGuard) − S4 junk-байт
```

Для `S4 = 60` это `mtu ≤ 1380`. AmneziaWG рекомендует клиентский MTU 1280 — с
запасом на PPPoE и вложенные туннели.

**Что ядро делает само:**

- `mtu` не задан, `s4` задан → дефолт `1280` (у plain WireGuard — `1408`).
- `mtu` задан явно и не влезает в бюджет → предупреждение при старте. Бюджет
  считается от консервативных 1492 (PPPoE): `mtu ≤ 1492 − 28 − 32 − S4`. Туннель всё
  равно грузится.
- Внешний сокет не форсит DF: негабаритная внешняя датаграмма IP-фрагментируется, а
  не дропается. На этом работают вложенные туннели (`masque-client`/`wireguard`/AWG через
  `detour`). DF на конкретном endpoint включает `"udp_fragment": false`. `mtu` в пределах
  бюджета лучше: часть путей фрагменты роняет.
- `jmax` держите ниже path MTU: junk-пакет длиннее MTU фрагментируется, и узкие пути
  роняют фрагменты.

Почему так и как это выглядит для пользователя —
[amneziawg-explained §5](amneziawg-explained.ru.md#5-s4-съедает-mtu-на-каждом-пакете-данных).

## 2.7 Маппинг `awg.conf` 1:1

Строки файла `awg.conf` / awg-quick переносятся в JSON один к одному:

| Строка `awg.conf` | JSON |
|-------------------|------|
| `[Interface] PrivateKey / Address / MTU` | корень endpoint `private_key` / `address` / `mtu` |
| `[Interface] Jc / Jmin / Jmax / S1–S4 / I1–I5` | корень endpoint `jc` / `jmin` / `jmax` / `s1`–`s4` / `i1`–`i5` |
| `[Interface] H1 = N` | корень endpoint `"h1": N` (JSON-число) |
| `[Interface] H1 = N-M` (AWG2-экспорт) | корень endpoint `"h1": "N-M"` (JSON-строка, дословно) |
| `[Interface] HeaderProtectionKey = <base64>` (AWG3) | корень endpoint `"header_protection_key": "<base64>"` (дословно) |
| `[Interface] ContentPaddingAddition / RekeyAfterTime / RekeyTimeout / RejectAfterTime / KeepaliveTimeout / MaxHandshakeAttempts = N-M` (AWG3) | корень endpoint `content_padding_addition` / `rekey_after_time` / `rekey_timeout` / `reject_after_time` / `keepalive_timeout` / `max_handshake_attempts` — строка `"N-M"` (или число `N`) |
| `[Interface] RandomTrailers / DisableCookies = on` (AWG3) | корень endpoint `"random_trailers": true` / `"disable_cookies": true` |
| `[Peer] PublicKey / PresharedKey` | `peers[0].public_key` / `pre_shared_key` |
| `[Peer] Endpoint host:port` | `peers[0].address` + `peers[0].port` |
| `[Peer] AllowedIPs = 0.0.0.0/0, ::/0` | не нужен: единственный пир и так несёт все адреса ([ниже](#ключ-allowed_ips-устарел)) |
| `[Peer] PersistentKeepalive` | `peers[0].persistent_keepalive_interval` (`N` или `"N-M"` для AWG3-диапазона) |

Если `awg.conf` опускает `MTU` или ставит WireGuard-дефолт `1420`, понизьте его для AWG2
по бюджету из [§2.6](#26-бюджет-mtu).

Экспорт `vpn://` приложения Amnezia несёт те же ключи (`awg` → `last_config` →
`config` — это текст `.conf` выше); `protocol_version: "3.1"` там означает AWG3-сервер.

### Ключ `allowed_ips` устарел

Без `allowed_ips` первый пир несёт все адреса, а что идёт в туннель, решают `route.rules`. В 1.15 ключ
ещё действует как в WireGuard. Ядро пишет предупреждение и уберёт ключ в 1.17.0:

```
`allowed_ips` in WireGuard peers is deprecated in sing-box 1.15.0 and will be removed in sing-box 1.17.0, checkout documentation for migration: …
```

| Конфиг | Что написать |
|---|---|
| Один пир, `0.0.0.0/0` и `::/0` | убрать ключ, ничего не изменится |
| Один пир, только часть сетей | убрать ключ, сети перенести в `ip_cidr` правил `route.rules` |
| Несколько пиров | дать каждому пиру `tag` и называть пира там, где используется endpoint: `"outbound": {"tag": "wg", "peer": "office"}`. Один тег endpoint'а означает первого пира |

`allowed_ips` и `tag` вместе не работают: `peer tag is not supported with allowed_ips`. Если
`allowed_ips` есть у одного пира, он нужен у всех: `missing allowed ips for peer 1`.

## 2.8 Примеры

### AmneziaWG 2.0 endpoint (I-пакеты руками)

```jsonc
{
  "type": "wireguard",
  "tag": "awg-out",
  "system": false,
  "mtu": 1280,
  "address": ["10.0.0.2/32"],
  "private_key": "<client-private-key-base64>",

  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  // одиночные значения (AWG 1.x) — либо диапазонные заголовки AWG 2.0, напр.
  // "h1": "43613244-384550127", "h2": "826869626-2105069164",
  // "h3": "2124774725-2141151992", "h4": "2144594503-2146278491",
  "h1": 1234567890, "h2": 1234567891, "h3": 1234567892, "h4": 1234567893,
  "i1": "<b 0x000100002112a442><r 12>",
  "i2": "<b 0x010100002112a442><r 12>",
  "i3": "<r 24>",

  "peers": [
    {
      "address": "server.example.com",
      "port": 51821,
      "public_key": "<server-public-key-base64>",
      "pre_shared_key": "<preshared-key-base64>",
      "persistent_keepalive_interval": 25
    }
  ]
}
```

### AmneziaWG 3.1 endpoint (экспорт `amnezia-awg2`, `protocol_version` 3.1)

Полный набор параметров живого AWG 3.1-сервера из его `.conf`; ключи и адрес сервера заменены.
`H1`–`H4` остаются дефолтами WireGuard: при защите заголовка слово типа и так
замаскировано. Конфиг проверен end-to-end против этого сервера.

```jsonc
{
  "type": "wireguard",
  "tag": "awg3-out",
  "system": false,
  "mtu": 1376,
  "address": ["10.8.1.7/32"],
  "private_key": "<client-private-key-base64>",

  "jc": 4, "jmin": 10, "jmax": 50,
  "s1": 55, "s2": 42, "s3": 40, "s4": 12,          // каждый >= 12: в них nonce шифра заголовка
  "h1": 1, "h2": 2, "h3": 3, "h4": 4,

  "header_protection_key": "<HeaderProtectionKey-base64>",   // серверный: обязан совпасть с сервером
  "content_padding_addition": "10-100",
  "rekey_after_time": "100-120",
  "rekey_timeout": "3-7",
  "reject_after_time": "150-180",
  "keepalive_timeout": "5-15",
  "max_handshake_attempts": "15-20",
  "random_trailers": true,
  "disable_cookies": true,

  "peers": [
    {
      "address": "203.0.113.30",
      "port": 30565,
      "public_key": "<server-public-key-base64>",
      "pre_shared_key": "<preshared-key-base64>",
      "persistent_keepalive_interval": "25-35"    // AWG3-диапазон; обычное число тоже работает
    }
  ]
}
```

### Сахар маскировки (Cloudflare WARP, профиль QUIC)

```jsonc
{
  "type": "wireguard", "tag": "awg-out", "mtu": 1280,
  "address": ["172.16.0.2/32", "2606:4700:110:8000::2/128"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com", "ip": "quic", "ib": "chrome",
  "peers": [ { "address": "engage.cloudflareclient.com", "port": 2408,
    "public_key": "<server-public-key-base64>",
    "persistent_keepalive_interval": 25 } ]
}
```

## 2.9 Ошибки валидации (дословно)

| Конфиг | Ошибка |
|--------|--------|
| любое AWG-поле, собрано без `with_awg` | `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg` |
| `jmin` больше `jmax` | `amneziawg: jmin (70) must be <= jmax (40)` |
| `h1`–`h4` пересекаются, незаданный считается за `1`–`4` | `amneziawg: h1 and h2 must not overlap` |
| незнакомый тег в `i1`–`i5` | `amneziawg: parse i2: tag <q>: unknown tag` |
| `<c>` с аргументом, `<c 8>` | `amneziawg: parse i2: tag <c>: unexpected argument` |
| битый hex, длина больше 65535, незакрытый тег | `amneziawg: parse i1: tag <b>: encoding/hex: invalid byte: …` / `… tag <r>: length 70000 out of range [0, 65535]` / `amneziawg: parse i1: missing enclosing >` |
| размер, который не влезает в датаграмму | `amneziawg: s4 (70000) must be <= 63487`; пределы `s1`, `s2`, `s3`, `jc` и `jmax` — около 65535 |
| `i1` вместе с `id`/`ip`/`ib` | `amneziawg: id/ip/ib masquerade conflicts with an explicit i1; use one or the other` |
| `id`/`ib` заданы, `ip` нет | `amneziawg: ip (masquerade protocol) is required when id/ib is set; one of quic\|dns\|stun\|sip` |
| `ip` не из набора | `amneziawg: unknown masquerade protocol "ftp"; one of quic\|dns\|stun\|sip` |
| `ip=quic` без `id` | `amneziawg: id (masquerade domain) is required for ip=quic (it becomes the ClientHello SNI)` |
| `ip=dns` / `ip=sip` / `ip=stun` без `id` | не ошибка: для `dns`/`sip` генерируется псевдо-имя, `stun` имя не нужно |
| домен с `\r\n` / `;` / `@` / пробелом | `amneziawg: invalid masquerade domain "...": illegal character (only a-z A-Z 0-9 - _ allowed)` |
| `ib` не из набора | `amneziawg: unknown masquerade browser "safari"; one of chrome\|chrome-full\|firefox\|curl` |
| `ib` с `ip≠quic` | `amneziawg: ib (browser) is only meaningful with ip=quic, got ip="dns"` |
| `header_protection_key` при любом из `s1`–`s4` меньше 12 | `amneziawg: s4=8 is too short for header_protection_key: each of s1-s4 must be at least 12 bytes (the padding carries the header cipher nonce)` |
| `header_protection_key` не base64 / не 32 байта / все нули | `amneziawg: decode header_protection_key (expected base64, as printed by \`awg genkey\`)` / `… must decode to 32 bytes, got N` / `… is all zeros (the device treats that as "off"); omit the field instead` |
| диапазонное поле с началом > конца или мусор | `invalid range "180-150": range start > end` (ключ называется: `reject_after_time: …`) |
| диапазонный `persistent_keepalive_interval` в сборке без `with_awg` | `AmneziaWG (awg) support is not included in this build (persistent_keepalive_interval range), rebuild with -tags with_awg` |

Домен проходит строгую LDH-проверку, как SNI у WireSock: метки из
`a-z A-Z 0-9 - _`, ≤63 байт, без дефиса по краям; всё имя ≤253, без точки в начале;
одна точка в конце допускается. Домен попадает в текст SIP и в DNS QNAME, поэтому
управляющие байты и метасимволы отвергаются: они позволили бы вписать в пакет чужие заголовки.

## 2.10 AWG 3.x: защита заголовка, паддинг, хвосты, тайминги

AmneziaWG 3.0 (amneziawg-go v3.0.0, tools v3.0.20260730) и 3.1 (v3.1.2026081x)
добавляют второй слой поверх приёмов AWG2 с формой пакетов. Все эти поля задаются на
корне endpoint, как и поля AWG2, и требуют `with_awg`. Контейнер Amnezia
`amnezia-awg2` с `protocol_version: "3.1"` экспортирует этот набор.

AmneziaWG делит параметры на серверные и клиентские. Серверный параметр обязан
совпадать на обоих концах: при расхождении рукопожатие молча не проходит. Клиентский
задаёт локальное поведение, серверу он безразличен. Серверный здесь только
`header_protection_key`, остальные клиентские. Значения клиентских всё равно копируйте
с сервера: они подобраны вместе.

| Ключ | Тип | По умолчанию | Сторона | Смысл |
|------|-----|--------|---------|-------|
| `header_protection_key` | base64-строка (32 байта, `awg genkey`) | `""` (выкл) | сервер | Шифрует низкоэнтропийный заголовок каждого пакета: у сообщения рукопожатия — всё сообщение, у data-пакета — 16-байтный заголовок (тип, receiver index, счётчик). Шифр — ChaCha20 с этим ключом; nonce на датаграмму — первые 12 байт случайного паддинга сообщения, поэтому каждый из `s1`–`s4` должен быть ≥ 12. При включённой защите magic-значения `h1`–`h4` теряют смысл (слово типа на проводе случайно), и AWG3-экспорты оставляют их `1`–`4`. |
| `content_padding_addition` | int \| `"min-max"` | `""` (выкл) | клиент | Дополнительные нулевые байты в plaintext каждого data-пакета (внутри AEAD, на проводе случайны). Число выбирается из диапазона на каждый пакет вместо выравнивания WireGuard по 16. Добавка ограничена так, чтобы датаграмма не превысила самую большую уже виденную на пути этого пира («UDP-окно», старт 500 Б). Пакет на полный MTU добавки не получает. |
| `random_trailers` | bool | `false` | клиент | Хвост случайной длины из случайных байтов после каждого сообщения рукопожатия (init/response/cookie). Если не задан `content_padding_addition`, такой же хвост по правилу UDP-окна идёт внутри data-пакетов. Так ни у одного вида сообщения нет фиксированного размера. Приёмник принимает датаграммы рукопожатия длиннее ожидаемого и отбрасывает хвост. |
| `disable_cookies` | bool | `false` | клиент | Никогда не слать cookie reply и пропускать under-load-гейт mac2, который бы его потребовал (у cookie-обмена узнаваемая форма). |
| `rekey_after_time` | int \| `"min-max"` секунд | `""` (WireGuard 120) | клиент | Когда инициатор начинает новое рукопожатие. Выбирается из диапазона при каждой проверке. |
| `rekey_timeout` | int \| `"min-max"` секунд | `""` (WireGuard 5) | клиент | Интервал между повторами рукопожатия; джиттер к нему добавляется. Минимум диапазона — пол между двумя инициациями. |
| `reject_after_time` | int \| `"min-max"` секунд | `""` (WireGuard 180) | клиент | После этого ключевая пара отвергается. Там, где протокол не должен рано выбрасывать ключи, берётся максимум диапазона. |
| `keepalive_timeout` | int \| `"min-max"` секунд | `""` (WireGuard 10) | клиент | Пассивный keepalive после принятых данных. |
| `max_handshake_attempts` | int \| `"min-max"` | `""` (цикл длится 90 с) | клиент | Повторы до отказа от цикла рукопожатий; пакеты, которые его ждали, тогда отбрасываются. Выбирается заново на каждый цикл. |
| `peers[].persistent_keepalive_interval` | int \| `"min-max"` секунд | `0` (выкл) | клиент | Число WireGuard или AWG3-диапазон, перевыбираемый при каждом взводе. |

Замечания:

- Nonce защиты заголовка берётся из паддинга, поэтому на рукопожатие обычного размера
  (`s1`=0) ключ применить нельзя. Такой конфиг не загружается
  ([§2.9](#29-ошибки-валидации-дословно)).
- `content_padding_addition` и `random_trailers` увеличивают пакеты, но бюджет MTU из
  [§2.6](#26-бюджет-mtu) от этого не меняется: кламп по UDP-окну держит добавки в
  размерах, которые путь уже пропускал. `mtu` держите на значении, рекомендованном
  сервером (`1376` в экспорте Amnezia).
- `random_trailers` расширяет классификацию на приёме: датаграммы длиннее
  `s1`+148 / `s2`+92 / `s3`+64 тоже пробуются как рукопожатие по слову типа. Наш
  приёмник к ложным совпадениям невосприимчив, а приёмник сервера — референсный.
  Поэтому не сочетайте `random_trailers` с широкими диапазонами `h1`–`h4`: uplink будет
  терять пакеты. Механика —
  [amneziawg-explained §6.3](amneziawg-explained.ru.md#63-приём-сначала-ищет-живой-receiver-index).
- Тайминги не обязаны совпадать с сервером. Несогласованные между собой
  значения рвут туннель: `rekey_after_time` выше `reject_after_time` отвергает ключи раньше,
  чем начинается новое рукопожатие. Копируйте экспорт сервера.
- Формат на проводе байт в байт совпадает с amneziawg-go v3.1 (коммит `b5928ef`, 2026-08-28):
  раскладка nonce и keystream, правила паддинга и хвостов. Проверено против живого сервера
  `protocol_version 3.1` — [защита заголовка и тайминги
  AWG3](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md).

---

# 3. MASQUE (CONNECT-IP / WARP)

> 🧭 Как устроен MASQUE и почему значения по умолчанию такие — [masque-explained](masque-explained.ru.md); типичные отказы — там же, [§9](masque-explained.ru.md#9-типовые-сбои). Здесь — только поля, дефолты и ошибки.

## 3.1 Что это

Endpoint `masque-client` переносит целые IP-пакеты поверх HTTP/3 или HTTP/2 через CONNECT-IP
([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)), в первую очередь для Cloudflare WARP. Сам endpoint апстримный (sing-box 1.15), как
и парный `masque-server`; форк добавляет к клиенту четыре ключа для WARP, меньшие сегменты TCP по IPv6 на узких путях и сон по простою. HTTP/3
требует `with_quic`, он есть в дефолтных `LX_TAGS`; сборка без него работает по HTTP/2 ([§3.7](#37-версия-http)). Ключи и адреса ядро берёт готовыми из конфига:
устройство регистрирует клиент.

Узел пишется в `endpoints`. Его тег работает в маршрутах, группах и `detour` как тег обычного узла.

> ⚠️ Outbound'а `masque` в ядре нет: конфиг с `"type": "masque"` не загружается
> (`unknown outbound type: masque`). Как переписать узел — [§3.10](#310-переход-с-outboundа-masque).

## 3.2 Ключи форка

| Ключ | Тип | Обязат. | Дефолт | Смысл |
|------|-----|---------|--------|-------|
| `profile` | string | — | нет | `cloudflare` подставляет апстримные ключи, нужные WARP ([§3.4](#34-что-подставляет-профиль-cloudflare)). Без ключа поведение апстримное. Любое другое значение — ошибка загрузки |
| `private_key` | string (base64) | с профилем | — | клиентский EC private key, DER. Из него при загрузке выпускается клиентский сертификат |
| `public_key` | string (base64) | с профилем | — | PKIX public key сервера, DER, ECDSA. По нему проверяется подлинность сервера |
| `handshake` | object | — | нет | открытие туннеля через другой узел: ключи `detour`, `mode`, `warmup` ниже ([§3.13](#313-открытие-через-другой-узел--handshakedetour)) |
| `handshake.detour` | string | — | нет | тег узла, через который открывается туннель; трафик потом идёт напрямую, а страна выхода — страна этого узла. Только с `profile: cloudflare`. Без этого ключа `mode` и `warmup` ни на что не влияют |
| `handshake.mode` | `"auto"`, `"h3"` или `"h2"` | `"auto"` | нет | путь через этот узел: `"auto"` — сначала его UDP, при неудаче временный туннель по HTTP/2; `"h3"` — только UDP; `"h2"` — сразу временный туннель |
| `handshake.warmup` | `"auto"` или bool | `"auto"` | нет | перед тем как соединение перейдёт на прямую линию, узел проводит там полное рукопожатие с тем же сервером; после неудачной попытки следующая идёт наоборот, без него или снова с ним; `true` — рукопожатие при каждом открытии, `false` — никогда |

`private_key` и `public_key` без `profile: cloudflare` — ошибка загрузки. Сон по простою и очередь приёма задаются вне узла:
`lx.masque.idle_timeout` ([§3.8](#38-сон-и-keepalive)) и `lx.masque.receive_queue` ([§3.7](#37-версия-http)).

## 3.3 Апстримные ключи

| Ключ | Тип | Дефолт | Смысл |
|------|-----|--------|-------|
| `type` | string | — | всегда `"masque-client"` |
| `tag` | string | — | имя узла (для route/групп/`detour`) |
| `server` | string | — | IP/хост сервера |
| `server_port` | uint16 | — | порт (обычно 443) |
| `address` | prefix или список | назначает сервер | адреса клиента внутри туннеля. С `profile: cloudflare` обязателен: WARP адреса не присылает |
| `version` | int | `3` | версия HTTP, с которой клиент начинает: `3`, `2` или `1` ([§3.7](#37-версия-http)) |
| `disable_version_fallback` | bool | `false` | запретить откат на версию ниже. С `version: 3` h2 не стартует и рядом с молчащим h3 ([§3.7](#37-версия-http)) |
| `protocol` | string | `connect-ip` | токен протокола в запросе CONNECT |
| `http2_connect_mode` | string | `extended` | `extended` — Extended CONNECT, `plain` — обычный CONNECT на HTTP/2 |
| `disable_capsule_context_id` | bool | `false` | не класть context ID в капсулы на потоке. Прежний ключ `capsule_include_context_id` с обратным смыслом — ошибка загрузки |
| `path` | string | `/.well-known/masque/ip/{target}/{ipproto}/` | путь запроса |
| `headers` | object | — | дополнительные заголовки запроса; `Host` задаёт authority |
| `username`, `password` | string | — | авторизация на своём сервере |
| `tls` | object | — | стандартный TLS-блок: `enabled`, `server_name`, `insecure`, `disable_sni`, `fragment`, `client_certificate`, `client_key`, `certificate_public_key_sha256` и остальные |
| `mtu` | uint32 | с `profile: cloudflare` — `1300`, без профиля — `1280` | MTU userspace-стека. Узлы над endpoint'ом (через `detour`, группу или на позиции `chain`) получают размер пакета под этот `mtu` автоматически: у туннелей — `mtu`, у hysteria2/tuic/hysteria — `initial_packet_size` и выключенный PMTUD (при 1300: 1252 для IPv6-сервера, 1272 для IPv4; у hysteria2 с маскировкой под Chrome, она включена по умолчанию, — 1230 и 1250; [lx-block.ru.md](lx-block.ru.md#lxdetourmtu_align--выравнивание-mtu-и-размера-пакета-по-пути)). Внешний QUIC к серверу стартует с `mtu + 51`. По HTTP/3 MTU туннеля не больше 1408, и размер для узлов сверху считается не больше чем от 1408, если `version` не `2` и не `1` ([§3.7](#37-версия-http)) |
| `keep_alive_period` | duration | `10s` | период keepalive; профиль `cloudflare` ставит `30s` |
| `on_demand` | bool | `false` | ставить туннель на паузу, пока на endpoint ничего не ссылается в маршрутизации; соединение его не будит |
| `advertise_routes` | список prefix | — | маршруты, которые клиент объявляет серверу |
| `udp_timeout` | duration | — | срок жизни UDP-сессии в стеке |
| `system`, `name` | bool, string | `false`, — | системный интерфейс вместо userspace-стека и его имя |
| `udp_mapping`, `udp_filtering`, `udp_nat_max` | | — | поведение UDP NAT стека |

Плюс стандартные `DialerOptions` для соединения с сервером: `detour`, `bind_interface`,
`inet4_bind_address` / `inet6_bind_address`, `routing_mark`, `reuse_addr`, `connect_timeout`,
`tcp_fast_open`, `domain_resolver`, `domain_strategy`, `fallback_delay`, `network_strategy` /
`network_type` / `fallback_network_type`, `udp_fragment`. Полный перечень — в общем
`DialerOptions`, файл `option/outbound.go`.

> ⚠️ `udp_fragment` у `masque-client` по умолчанию **разрешает** фрагментацию внешних датаграмм, в
> отличие от обычных узлов: вложенный туннель штатно перерастает MTU пути. Явный `false`
> возвращает запрет.

## 3.4 Что подставляет профиль `cloudflare`

Профиль подставляет то, что не задано явно; ключ, написанный в конфиге, сильнее.

| Апстримный ключ | Значение профиля |
|---|---|
| `protocol` | `cf-connect-ip` |
| `disable_capsule_context_id` | `true`; `false` в конфиге его не отменяет, ядро не отличает его от отсутствия ключа |
| `http2_connect_mode` | `plain` |
| `mtu` | `1300`: столько нужно первому пакету QUIC от Chrome по IPv6, а разделённые пакеты IPv6 WARP теряет ([подробнее](masque-explained.ru.md#46-по-ipv6-пакет-должен-проходить-через-warp-целиком)) |
| `keep_alive_period` | `30s`; на h3 фактический период — не больше 15 с, половина срока простоя QUIC (30 с, если не задан `idle_timeout`) |
| `headers` | `Host: cloudflareaccess.com`, `Cf-Connect-Proto: cf-connect-ip`, `Pq-Enabled: false` — каждый отдельно |
| `tls.enabled` | `true`, всегда |
| `tls.server_name` | `www.cloudflare.com` |
| `tls.client_certificate`, `tls.client_key` | самоподписанный сертификат из `private_key`, срок 10 лет от загрузки |
| `tls.certificate_public_key_sha256` | SHA-256 от DER `public_key` |

`path`, `version` и `on_demand` профиль не трогает. Тот же узел можно записать одними
апстримными ключами, без профиля
([пример](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md#13-warp-короткая-форма-и-апстримные-ключи-lx-115)).

## 3.5 Ключевой материал и форматы значений

**Ключи** (`private_key` / `public_key`): base64 от DER. `private_key` =
`x509.MarshalECPrivateKey` (SEC1 EC), `public_key` = `x509.MarshalPKIXPublicKey` от
`*ecdsa.PublicKey` (P-256). В этом формате ключи отдаёт WARP-регистрация на стороне
клиента, и ядро разбирает их без преобразований.

**`address`**: префикс или список префиксов — `"172.16.0.2/32"`,
`["172.16.0.2/32", "2606:…::/128"]`. Это локальные адреса внутри туннеля (твой адрес в сети
WARP), а не выходной IP.

**Duration** (`keep_alive_period`, `connect_timeout`, `udp_timeout`, …): строка
Go-duration — `"30s"`, `"5m"`, `"1h30m"`. Пустая = дефолт.

## 3.6 Стратегия SNI

С профилем SNI — `www.cloudflare.com`, а не имя эндпоинта; эндпоинт проверяется по пину ключа из
`public_key`. `tls.server_name` переопределяется на каждом узле. С `tls.disable_sni: true` имя
не отправляется совсем; ключ сервера по-прежнему сверяется с `public_key`. Ядрам до rc.19 и узлу с `tls.utls` рядом нужен
`tls.insecure: true`. Почему имя можно менять — [masque-explained §2.1](masque-explained.ru.md#21-sni--нейтральный-популярный-хост).

## 3.7 Версия HTTP

- без ключа или `version: 3` — сначала h3; если туннель по нему не открылся за 3 с, рядом
  стартует h2, и туннель поднимает первый ответивший. На обе версии вместе — 15 с.
  Отказ h3 клиент помнит от 5 с до 5 минут
  ([masque-explained §3](masque-explained.ru.md#3-http3-или-http2));
- `version: 3` и `disable_version_fallback: true` — только h3;
- `version: 2` — сразу h2 поверх TCP:443;
- `version: 1` — HTTP/1.1; с профилем `cloudflare` это ошибка загрузки, и в работе клиент с
  профилем на h1 не спускается.

HTTP/3 собирается с тегом `with_quic`, он есть у всех поставляемых сборок. В сборке без тега:

- без ключа `version` узел сразу идёт по h2, в том числе с `disable_version_fallback: true`;
- с `version: 3` конфиг не стартует, с `disable_version_fallback` и без него:
  `QUIC is not included in this build, rebuild with -tags with_quic`.

ClientHello на h2 защищают узловой `tls.fragment` и секция `tls` блока
`lx.sniff_guard`, QUIC Initial на h3 — секция `quic`
([lx-block](lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni)). В
`nodes.outbound_type` тип называется `masque-client`.

Журнал называет версию каждого сеанса: `tunnel established over h3` либо
`tunnel established over h2 (h3 failed: <ошибка>)`; причина `HTTP/3 unavailable: no answer in 3s` — h3 молчал и h2
ответил первым. Все строки — в [masque-explained §3.4](masque-explained.ru.md#34-что-видно-в-журнале).

**MTU по HTTP/3 — не больше 1408.** Внутренний пакет едет в одной датаграмме QUIC, крупнее она не
несёт. При `mtu` больше 1408 туннель по h3 работает с 1408, по h2 — с `mtu` из конфига; при каждом
открытии по h3 в логе WARN `mtu 1440 exceeds the HTTP/3 limit, using 1408`.

**TCP по IPv6 через WARP на узком пути.** WARP выбрасывает сегмент TCP, который вместе с 53 байтами не
помещается в путь до клиента. По IPv4 он сам просит сервер слать сегменты поменьше, по IPv6 — не ниже
1280 байт, поэтому на пути уже 1361 байта (1381, если сервер WARP по IPv6) загрузки по IPv6 висли бы.
Поэтому по h3 узел снижает MSS до 1087 в каждом SYN и SYN-ACK по IPv6, который уходит в туннель. На
обычном пути большие пакеты, которыми WARP его измеряет, приходят примерно через секунду после открытия
туннеля; после второго от 1333 байт новые соединения идут с полным размером, в логе DEBUG
`path carries full-size packets, new TCP connections over IPv6 use them`. Новое соединение QUIC, например
после смены сети или сна, снова начинает с малого размера; открытые соединения TCP остаются со своим.
Ключа нет. Правило действует при `protocol: cf-connect-ip`, его ставит `profile: cloudflare`. UDP и QUIC
внутри туннеля меньше не становятся: на узком пути им нужен `version: 2`.

Смена сети прерывает идущее открытие туннеля и забывает прошлый отказ h3: новая попытка идёт сразу и снова начинает с h3.

`lx.masque.receive_queue` (0–1024, один на все endpoint'ы `masque-client`) сохраняет пачки пакетов, принятых
по h3. С rc.16 он не нужен: 1024 места есть и без него. Выигрыш, цена в памяти и ошибки загрузки —
в [lx-block](lx-block.ru.md#lxmasque--сон-и-очередь-приёма-endpointов-masque-client).

## 3.8 Сон и keepalive

- `lx.masque.idle_timeout` — срок без пакетов и соединений, после которого туннель засыпает;
  следующий пакет или соединение его будит и ждёт до 15 с. Ключ один на все endpoint'ы
  `masque-client`, в самом узле его нет. По умолчанию `0` — сна нет. Отрицательное значение —
  ошибка загрузки `lx.masque.idle_timeout must be >= 0`.
- `on_demand` — апстримная пауза узла без ссылок; работает рядом со сном.
- `keep_alive_period` — период keepalive: `30s` с профилем, `10s` без него.

Цена сна и связь с keepalive — в [masque-explained §5](masque-explained.ru.md#5-простой-и-пробуждение).

## 3.9 Валидация при старте (fail-fast)

Конфиг отвергается при загрузке, если:

- в `outbounds` стоит узел старого типа → `unknown outbound type: masque`;
- `profile` не `cloudflare` → `unknown profile: …, expected cloudflare`;
- `private_key` или `public_key` заданы без профиля →
  `private_key and public_key require profile: cloudflare`;
- профиль без ключа → `profile cloudflare requires private_key` /
  `profile cloudflare requires public_key`;
- ключ не разбирается → `parse private_key` / `parse public_key`;
- профиль без `address` → `profile cloudflare requires address: WARP assigns the addresses at
  registration and does not send them`;
- профиль и `version: 1` → `masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2`;
- `private_key` вместе с `tls.client_certificate` / `tls.client_key` → `private_key conflicts
  with tls.client_certificate and tls.client_key: the client certificate is issued from
  private_key`;
- `public_key` вместе с `tls.certificate_public_key_sha256` → `public_key conflicts with
  tls.certificate_public_key_sha256: the fingerprint is computed from public_key`;
- блок `handshake` ([§3.13](#313-открытие-через-другой-узел--handshakedetour)):
  - без профиля → `handshake.detour requires profile: cloudflare`;
  - вместе с `detour` → `handshake.detour conflicts with detour: the traffic of the node goes directly`;
  - с `version: 1` или `2` → `handshake.detour requires HTTP/3: remove version …`;
  - с адресом IPv6 в `server` и без него в `address` → `handshake.detour with an IPv6 server requires an IPv6 address in address: …`;
  - тег никого не называет → `handshake.detour: unknown outbound/endpoint tag: …`;
  - тег самого узла или jump-сервер, чей путь идёт через этот узел →
    `handshake.detour is the endpoint itself`, `handshake.detour goes through the endpoint itself: a -> b -> warp`;
  - неизвестное значение → `handshake.mode: "auto", "h3" or "h2"` или `handshake.warmup: "auto", true or false`.

## 3.10 Переход с outbound'а `masque`

Ядро старую запись не переводит: её переписывает тот, кто генерирует конфиг.

| Было в outbound'е `masque` | Стало в endpoint'е `masque-client` |
|---|---|
| запись в `outbounds` | запись в `endpoints` |
| `type: "masque"` | `type: "masque-client"` |
| `profile` не задан (значил `cloudflare`) | `profile: "cloudflare"` — писать явно |
| `profile: "standard"` | ключа `profile` нет |
| `ip`, `ipv6` | `address: ["<ip>", "<ipv6>"]` |
| `vhttp: "auto"` или нет ключа | ключа `version` нет |
| `vhttp: "h3"` | `version: 3`, `disable_version_fallback: true` |
| `vhttp: "h2"` | `version: 2` |
| `uri` | `headers.Host` для authority, `path` для пути |
| `idle_timeout` в узле | `lx.masque.idle_timeout`, один на все узлы |
| `network_list` | замены нет: endpoint несёт TCP, UDP и ICMP |
| `private_key`, `public_key`, `server`, `server_port`, `mtu`, `keep_alive_period`, `tls`, `detour`, `udp_fragment` | те же ключи |
| плоские `sni`, `skip_cert_verify`, `fragment`, `record_fragment` | в блоке `tls`: `server_name`, `insecure`, `fragment` с методом ([§5.3](#53-фрагментация-clienthello)) |

## 3.11 Примеры

### WARP, короткая форма

```jsonc
{
  "type": "masque-client",
  "tag": "warp",
  "server": "162.159.198.2",
  "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC private key>",
  "public_key":  "<base64 DER PKIX public key>",
  "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
}
```

(h3 с откатом на h2, `tls.server_name`=`www.cloudflare.com`, mtu=1300, сна нет,
keep_alive_period=30s — всё по умолчанию.)

### WARP только поверх h2, со своим SNI

```jsonc
{
  /* … */
  "version": 2,
  "tls": { "server_name": "www.microsoft.com" }   // любой нейтральный высокотрафиковый хост
}
```

### Свой сервер по RFC 9484

```jsonc
{
  "type": "masque-client",
  "tag": "my-masque",
  "server": "masque.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "tls": { "enabled": true, "server_name": "masque.example.com" }
}
```

## 3.12 Частые грабли

1. **Узел — в `endpoints`.** Запись `masque-client` в `outbounds` не загрузится.
2. **`profile: cloudflare` пишется явно.** Без него endpoint ведёт себя как апстримный и к WARP
   не подключается.
3. **С профилем обязателен `address`.** WARP адреса не присылает; без ключа конфиг не загрузится.
4. **Выходной IP меняется** после сна и переподключения: WARP anycast раздаёт разные
   edge-адреса на каждое новое подключение. Адреса в `address` стабильны.
5. **Соединение ждёт туннель, который поднимается,** до 15 с: после старта, смены сети или обрыва работавшего туннеля.
   Сразу `endpoint is not ready yet` получают соединение между двумя неудачными попытками и замер
   задержки. Другие туннели — в
   [lx-connection-path](lx-connection-path.ru.md#пока-туннель-поднимается-соединение-ждёт).
6. **Тест соединения показывает одну стадию `auth`**: возраст и версию HTTP живого туннеля либо
   ожидание его подъёма. Туннель открывает цикл endpoint'а, а не соединение, поэтому отдельных
   стадий рукопожатия нет.
7. **`mtu` больше 1408 по HTTP/3 урезается до 1408.** Видно по строке WARN
   `mtu 1440 exceeds the HTTP/3 limit, using 1408`.
8. **Узел подключён, страницы открываются, а программы с крупными пакетами UDP не работают.** Путь не
   пропускает крупные пакеты HTTP/3. TCP под него подстраивается, UDP и QUIC внутри туннеля — нет:
   поставьте `version: 2`.

**📖 Статус.** Проверено на живом WARP по `h3` и `h2` на роутере (OpenWrt, arm64): `warp=on`,
сон и пробуждение работают, вложенные WireGuard и AmneziaWG с `detour` на endpoint работают.

<a id="313-открытие-через-другой-узел--handshake_detour"></a>

## 3.13 Открытие через другой узел — `handshake.detour`

WARP даёт выход в той стране, откуда открыт туннель, и потом её не пересматривает. С `handshake.detour`
узел открывает соединение через другой узел, jump-сервер, а затем переводит его на прямую линию: страна
выхода — страна jump-сервера, а трафик через него уже не идёт.

```jsonc
{
  "outbounds": [
    { "type": "vless", "tag": "de-node", /* … */ }
  ],
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "private_key": "<…>", "public_key": "<…>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"],
      "handshake": { "detour": "de-node" }
    }
  ]
}
```

Прежние `handshake_detour` и `handshake_detour_warmup` пока принимаются с предупреждением: строка WARN называет новое имя ключа. Через два
пререлиза после появления блока они станут ошибкой загрузки. Вместе с блоком `handshake` это ошибка загрузки уже сейчас.

Jump-сервер — любой исходящий, группа или endpoint того же конфига. Достаточно TCP, а с UDP подходят и адреса WARP, которые
принимают только HTTP/3. При каждом открытии узел:

1. открывает своё соединение по HTTP/3 до сервера WARP через UDP jump-сервера и запрашивает туннель;
2. если по UDP не вышло, сразу идёт запасным путём: открывает через jump-сервер временный туннель к тому же серверу по HTTP/2, а
   своё соединение по HTTP/3 — внутри него;
3. ждёт до 1 с первый крупный пакет WARP, проводит на прямой линии полное рукопожатие с тем же сервером, переводит
   туда соединение и ждёт там ответ на
   DNS-запрос `cloudflare.com` к `1.1.1.1` (с сервером на IPv6 — к `2606:4700:4700::1111`), отправленный через туннель;
4. закрывает путь через jump-сервер, ждёт до 1 с крупный пакет WARP на прямой линии и начинает нести трафик.

**Когда узел переходит на временный туннель.** UDP через jump-сервер не открылся за 5 с, за 2 с после первого пакета не
пришло ответа, соединение оборвалось или ответил сервер, который не WARP. В статусе это не отказ: `state` остаётся `connecting`. Узел помнит
неудачу час или до смены сети, и открытия за это время начинаются с шага 2. Если не открылся и временный туннель, jump-сервер
лежит, и следующая попытка снова начинает с UDP. У jump-сервера, который UDP не объявляет, узел его и не пробует.

Порядок задаёт `handshake.mode`:

| `mode` | Как открывается туннель | Когда нужен |
|---|---|---|
| `"auto"` или ключа нет | сначала UDP, при неудаче временный туннель | обычный случай |
| `"h3"` | только UDP; если он не работает, попытка кончается ошибкой, и туннеля нет | адрес сервера принимает только HTTP/3: временный туннель к нему всё равно не откроется |
| `"h2"` | сразу временный туннель, UDP не пробуется | известно, что UDP у jump-сервера не работает: первое открытие не ждёт его 2–5 с |

В журнале на каждое открытие есть строка INFO: `handshake detour <тег>: opening over UDP` или `handshake detour <тег>: opening
through a temporary tunnel over HTTP/2: <причина>`. Переход с одного пути на другой — строка INFO `handshake detour <тег>: UDP does not work:
<причина>; reopening through the temporary tunnel, remembered for 1h if it opens`.

**Чего стоит ключ при открытии туннеля:**

| Линия | С ключом | Без ключа |
|---|---|---|
| обычная | около 1 с (с jump-сервером в США 2–3 с) | 0,3 с |
| не пропускает крупные пакеты: другой VPN под туннелем, PPPoE, часть мобильных сетей | около 3 с, в худшем случае около 10 с; после каждой смены сети и не чаще раза в час | 0,3 с |
| теряет пакеты, на стенде 20% | около 2 с, в одном открытии из десяти 5 с и дольше; в худшем случае 8 с | — |

**Линия, которая не пропускает крупные пакеты.** Если пакет из шага 4 не пришёл, узел открывает туннель ещё
раз, сразу и в узком режиме: без крупных пакетов и без ожиданий. Узкий режим он помнит час или до смены
сети; до тех пор открытие одно. В логе появляется строка INFO `the direct line carries no large datagrams,
reopening for a narrow line; remembered for 1h`.

**Туннель открыт, но молчит.** После шага 3 WARP должен подтвердить новый адрес узла. Если пакет этой проверки
потерялся, WARP 10 секунд и дольше почти ничего не присылает. Узел видит это по размерам ответов, сразу
открывает туннель заново, не больше двух раз, и только потом начинает нести трафик. В логе появляется строка INFO
`the server has not verified the address of the direct line, reopening`.

**Сеть, которая обрывает соединения без начала.** На прямую линию соединение приходит уже открытым, и некоторые сети
такой поток обрывают: туннель подключён, а данные не идут. Поэтому перед переездом узел с того же порта проводит
с тем же сервером полное рукопожатие QUIC, без вашего сертификата, и бросает его. На прямой линии сеть теперь видит
обычное начало соединения с именем из `tls.server_name`. К открытию это добавляет один круг до WARP, обычно 0,1 с, не
больше 0,4 с. Если рукопожатие не удалось, соединение всё равно переезжает, на тот же порт. В логе строка INFO `handshake on the
direct line before the move done in … ms` или `… failed after … ms, moving without it: …`. С ECH такого
рукопожатия нет.

**Сеть, которая не пропускает это рукопожатие.** Другие сети узнают начало соединения QUIC и глушат его или по имени отправляют в другое
место. Там рукопожатие портит порт, и открытие кончается ошибкой `move to the direct line: no answer`. Узел разбирается
сам: после неудачной попытки следующая идёт наоборот — без рукопожатия, потом снова с ним, и так через раз. Удачная — та, после
которой туннель проработал 30 секунд; следующее открытие начинается так же, и это помнится до смены сети, сна устройства или перезапуска ядра. В логе тогда строка INFO
`handshake on the direct line before the move skipped: …` с причиной.
`handshake.warmup`: `"auto"`, то же, что без ключа, — это чередование. `true` — рукопожатие при каждом открытии: для сети, где туннель,
открытый без него, через некоторое время замолкает. `false` — никогда.

**Cloudflare Zero Trust.** Через jump-сервер, который переносит UDP, открывается обычным порядком и с полным размером пакетов.
Через временный туннель порядок другой: сервер Zero Trust закрывает его, когда из него запрашивают второй. Узел замечает это сам, сразу открывает
туннель заново и дальше запрашивает его уже с прямой линии; страна выхода остаётся страной jump-сервера. Первое открытие через временный туннель после старта ядра
поэтому дольше, а в логе одна строка INFO `the server closes the temporary tunnel when a tunnel is requested inside it, reopening: …`. Настраивать
ничего не нужно.

**Если WARP с `handshake.detour` не идёт,** действуйте по порядку:

1. Уберите `handshake.detour` и подберите в `tls.server_name` имя, с которым в этой сети открывается обычный WARP,
   например `"tls": { "server_name": "2gis.com" }`. По умолчанию стоит `www.cloudflare.com`;
   если сеть его не пропускает, нужно другое.
2. Если нужна другая страна, верните `handshake.detour`, а имя оставьте. Рукопожатие на прямой линии включится само;
   `done` в строке выше значит, что ответ на него пришёл, `failed` — что нет.
3. Если с jump-сервером туннель после каждого старта ядра, смены сети и сна открывается только со второй попытки, а в логе есть строка `… skipped: …`,
   задайте `"warmup": false` в блоке `handshake`: первая попытка не будет пропадать.

**Линия с потерями.** Если крупный пакет WARP потерялся, узел принимает обычную линию за
ту, что крупные пакеты не пропускает, и час работает без них.

**Jump-сервер нужен при каждом открытии**: при старте, после обрыва, после смены сети и каждый раз, когда
узел просыпается. Между открытиями он может быть выключен.

**Нет jump-сервера — нет туннеля.** Напрямую вместо этого узел не подключается: иначе выход молча оказался бы
в вашей стране. Соединение получает отказ, узел пробует снова через 1 с, пауза удваивается до 1 минуты, а
группа `urltest` тем временем работает на других узлах.

| Текст в логе и в `lastError` | Что случилось |
|---|---|
| `handshake detour <тег>: <причина>` | jump-сервер не отвечает или временный туннель не открылся |
| `handshake detour <тег>: over UDP: <причина>; temporary tunnel: <причина>` | не сработал ни UDP, ни временный туннель; у каждого пути своя причина |
| `handshake detour <тег>: over UDP: <причина>` | с `mode: "h3"`: UDP через jump-сервер не сработал |
| `handshake detour <тег>: the helper carries no UDP` | с `mode: "h3"`: jump-сервер UDP не переносит. Возьмите другой или уберите `mode` |
| `over UDP: no answer in 2s`, `over UDP: UDP did not open in 5s` | причины внутри строк выше: через UDP jump-сервера ничего не пришло; он не ответил на само открытие UDP |
| `over UDP: UDP through the helper broke: …`, `over UDP: the server that answered is not WARP: …` | то же: UDP оборвался до ответа сервера; jump-сервер привёл на другой сервер |
| `handshake detour <тег>: the server that answered is not WARP, 6 tries: …; the server address may not serve WARP over HTTP/2` | на все попытки временного туннеля ответил другой сервер Cloudflare. Так отвечают адреса, которые принимают только HTTP/3: возьмите jump-сервер, который переносит UDP, или другой `server`; либо jump-сервер идёт не по адресу, а по имени сайта: включите `lx.sniff_guard` (ниже) |
| `handshake detour <тег>: …; the server address is IPv6, the jump server has to support IPv6` | временный туннель к серверу на IPv6 не открылся: скорее всего, у jump-сервера нет IPv6 |
| `handshake through <тег>: <причина>; the server address may not serve WARP over HTTP/3` | временный туннель открыт, но внутри него сервер не ответил ничего или ответил другой: тогда причина начинается с `the server that answered is not WARP`. Так бывает с адресами, которые принимают только HTTP/2: возьмите другой `server` |
| `handshake through <тег>: <причина>` | jump-сервер до WARP довёл, но туннель сервер не открыл, например отказал в регистрации |
| `move to the direct line: no answer; UDP to the server may be blocked` | прямая линия не пропускает UDP до сервера |
| `move to the direct line: the server went silent after the first answer` | WARP по IPv6 три раза подряд замолчал при переезде; узел попробует снова после паузы |
| `move to the direct line: <причина>` | прямой сокет не открылся или соединение оборвалось во время переезда |

**Jump-сервер, который идёт по имени.** Некоторые прокси-серверы читают имя сайта в первом пакете соединения и
идут по нему, а не на адрес WARP. Туннель тогда не открывается: отвечает другой сервер или соединение
кончается с `EOF`. [`lx.sniff_guard`](lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni) с методом в
секции `tls` прячет имя: все попытки открытия, кроме одной, разрезают пакет, а когда разрезанный прошёл, следующие
открытия через этот сервер начинают с него. Без блока защиты нет. На пути по UDP защита не действует: если jump-сервер уводит и его, узел
переходит на временный туннель, а с `mode: "h3"` туннеля нет.

Что ключу нужно и чего он стоит:

- `profile: cloudflare`. Те же ключи, записанные полностью, без профиля, не подходят.
- На узле нет `detour`, `version: 1` и `version: 2`: узел работает только по HTTP/3 и на HTTP/2 не
  переходит.
- `server` — адрес IPv4 или IPv6 либо домен; домен разрешается в IPv4, а если адреса IPv4 нет — в IPv6. По IPv6 берите `2606:4700:103::2`, порт 443, запасной — `2606:4700:104::2`; `2606:4700:103::3` и `2606:4700:102::2` не подходят. IPv6 должны пропускать и jump-сервер, и своя линия, а в `address` нужен адрес IPv6. Открытие по IPv6 занимает на стенде 3,1 с от запуска ядра против 2,8 с по IPv4. В 5–25% открытий WARP замолкает при переходе на прямую линию; узел сам открывает туннель заново, это добавляет около 2,4 с, в логе строка INFO `the server has gone silent on the direct line, reopening`. TCP по IPv6 внутри туннеля идёт меньшими сегментами, а пакеты UDP по IPv6 в 1300 байт не проходят (1252 проходят).
- Сервер должен принимать HTTP/3. HTTP/2 нужен только временному туннелю, то есть с jump-сервером без UDP: `162.159.198.2` принимает обе версии, `162.159.198.1` — только HTTP/3 ([замеры адресов](warp-servers-2027-01.ru.md#адреса)).
- Jump-сервер, который объявляет UDP, но не переносит, добавляет первому открытию 2 с; тот, что не отвечает на открытие UDP, — 5 с. Потом час открытия начинаются с временного туннеля.
- Соединение, открытое по UDP далёкого jump-сервера, может попасть на сервер WARP, до которого прямая линия не доходит: после перехода на неё 5 с нет ответа. Узел сразу открывает туннель заново через временный туннель и час или до смены сети начинает с него; в логе строка INFO `the move to the direct line got no answer after the opening over UDP; reopening through the temporary tunnel, remembered for 1h unless the move fails there too`. На стенде с jump-сервером в США при клиенте в Израиле так кончалось до трети открытий по UDP, с jump-сервером в Амстердаме — ни одного. С `mode: "h3"` перехода нет: это ошибка `move to the direct line: no answer; UDP to the server may be blocked`.
- Если ответа нет и после временного туннеля, прямая линия не пропускает UDP до сервера: ошибка `move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked`, попытка занимает около 11 с, следующая снова начинает с UDP.
- Jump-сервер не должен идти через этот же узел: ни по `detour`, ни в цепочке, ни как член группы.
- [`chain`](lx-chain.ru.md) такой узел обходит: `detour` он не получает, причину называет
  `GetOutboundConfig`.
- TCP по IPv6 начинает с меньших сегментов (на 12–14% больше пакетов). Новые соединения переходят на
  полный размер по двум признакам: крупный пакет WARP пришёл до переезда, и ещё один пришёл на прямую
  линию после него; в логе тогда та же строка DEBUG, что в [§3.7](#37-версия-http). В узком режиме, с Zero Trust через временный туннель и когда
  первый пакет не пришёл за 1 с, сегменты остаются меньшими до конца соединения, а крупные пакеты UDP по
  IPv6 могут не пройти.
- Внутри Cloudflare трафик идёт в страну jump-сервера, поэтому далёкий jump-сервер медленнее: 10 МБ без ключа —
  1,5–1,8 с, с jump-сервером в Европе — 1,7–2,0 с, в США — 3,7–4,3 с.
- Cloudflare может изменить это поведение. Страну выхода ядро не проверяет.

**Что видно в статусе.** `GetMasqueStatus` отдаёт тег jump-сервера, через который открыт туннель, `handshakeDetour`, шаг открытия,
которое идёт сейчас, `handshakeDetourStage` (`udp` — рукопожатие по UDP jump-сервера, `tunnel` — временный туннель, `moving` — переход на
прямую линию, пусто — открытие не идёт), и четыре поля о
последнем открытии: чем кончился путь по UDP (`handshakeDetourUDP`), чем — временный туннель (`handshakeDetourTunnel`), перешло ли
соединение на прямую линию (`handshakeDetourMoved`) и код причины, если открытие не удалось (`handshakeDetourFailure`):
[значения и коды](lxd-grpc-api.ru.md#справочник-полей-сообщений). То же в терминале показывает [`sing-box api masque`](lx-cli.ru.md#api-masque).

Правила открытия:
[открытие туннеля WARP через другой узел](../SPECS/TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.ru.md).

---

# 4. gRPC-транспорт

Транспорт апстримный, его поля описаны в [апстримной доке V2Ray
Transport](https://sing-box.sagernet.org/en/docs/configuration/shared/v2ray-transport/#grpc). Ниже — только формы
`service_name`, где поведение форка расходится с апстримом.

gRPC-транспорту (`"transport": { "type": "grpc" }`) build-тег не нужен: в наших
сборках идёт lite-реализация (`v2raygrpclite`). Полная, на `grpc-go`, собирается
под `with_grpc` и в desktop/CLI-бинарь не входит.

## 4.1 `service_name`: формы Xray

У `service_name` две формы, как у Xray. Форму выбирает один символ — ведущий `/`.

- **Без ведущего `/`** — всё значение это один сегмент сервиса. Он экранируется
  целиком (`/` внутри становится `%2F`), имя стрима всегда `Tun`. Эта форма
  совпадает с апстримом байт в байт.
- **С ведущим `/`** — значение это custom path в конвенции Xray. Каждый сегмент
  экранируется по отдельности, и `/` остаётся разделителем пути. Последний
  сегмент — имя стрима; хвост `|…` у имени стрима (имя multi-стрима Xray)
  отбрасывается.

| `service_name` | Путь на проводе | Сервис / стрим | Примечание |
|---|---|---|---|
| `TunService` | `/TunService/Tun` | `TunService` / `Tun` | без ведущего `/` |
| `a/b` | `/a%2Fb/Tun` | `a%2Fb` / `Tun` | без ведущего `/`, = старая форма Xray |
| `/a/b/Tun` | `/a/b/Tun` | `a/b` / `Tun` | custom path, = Xray |
| `/a/b/Stream` | `/a/b/Stream` | `a/b` / `Stream` | имя стрима берётся из конфига |
| `/a b/Tun` | `/a%20b/Tun` | `a%20b` / `Tun` | посегментный `PathEscape` |
| `/a/b/Tun\|TunMulti` | `/a/b/Tun` | `a/b` / `Tun` | хвост multi отброшен, как у Xray |

Отдельной опции и валидации нет: форму задаёт содержимое `service_name`, как у Xray.

1. Клиент под тегом `with_grpc` для формы без ведущего `/` путь не экранирует: шлёт
   `"/" + name + "/Tun"` как есть, и `a/b` уходит как `/a/b/Tun`. Это апстримное
   поведение. Разница видна только для имени, внутри которого есть `/`.
2. Наш lite-сервер сравнивает декодированный путь, поэтому он мягче Xray: сервер с
   `service_name: "a/b"` принимает и `/a%2Fb/Tun`, и `/a/b/Tun`. Xray сравнивает
   строго, поэтому выбирайте одну и ту же форму с обеих сторон.
3. Симптом несовпадения форм с сервером Xray: `v2ray-grpc: unexpected status: 404 Not Found`. Дозвон
   до сервера дошёл, и сервер отверг его по пути.

---

# 5. REALITY и VLESS `encryption`

> 🧭 Как REALITY узнаёт своих, что такое гибридный key share, как устроен слой `mlkem768x25519plus` и почему — [xray-protocols-explained §1–§2](xray-protocols-explained.ru.md#1-фундамент-tls-clienthello-и-отпечаток) и [§5](xray-protocols-explained.ru.md#5-vless-encryption-постквантовый-слой); типичные отказы REALITY — там же, [§2.7](xray-protocols-explained.ru.md#27-типичные-отказы). Здесь — только поля, дефолты и ошибки.

Два независимых слоя. REALITY живёт в блоке `tls` любого TLS-over-TCP outbound
(VLESS, trojan, vmess, XHTTP-транспорт) и требует `with_utls`. `encryption` — плоское
поле у `vless`-outbound, рядом с `uuid`, без build-тега. Апстримные поля блока `tls`
(`server_name`, `alpn`, `insecure`, `ech`, …) описаны в
[апстримной доке TLS](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/); ниже — только то, что
форк добавил или изменил.

## 5.1 Поля `tls.reality`

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `enabled` | bool | `false` | Включить REALITY вместо обычной проверки сертификата. Требует `utls.enabled: true` ([апстрим](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#reality-fields)) |
| `public_key` | base64url без `=`, 32 байта | — | Публичный ключ X25519 сервера (Xray `publicKey`) |
| `short_id` | hex, до 8 байт | — | Метка клиента (Xray `shortId`) |
| `key_share` | `""` \| `"hybrid"` \| `"classical"` | `""` | Форма key share в ClientHello ([§5.2](#52-отпечатки-и-гибридный-key-share)) |
| `client_version` | строка `"X.Y.Z"`, каждое число 0–255 | не задан = `26.3.27` | Версия клиента, которую сервер сравнивает со своими `minClientVer` / `maxClientVer`. Задавайте, только если оператор сервера выбрал другие границы: `"0.0.1"`. Только цифры, без ведущих нулей |

| `key_share` | ClientHello | Работает против |
|---|---|---|
| `""` | как несёт отпечаток ([§5.2](#52-отпечатки-и-гибридный-key-share)) | зависит от отпечатка ([§5.2](#52-отпечатки-и-гибридный-key-share)) |
| `"classical"` | `X25519MLKEM768` вырезан из `key_share` и `supported_groups`; `chrome`: 594 байта вместо 1720, один TCP-сегмент вместо двух | только Xray < v26.9.8; новые серверы отвергают молча (`reality verification failed`) |
| `"hybrid"` | гибрид обязателен; на отпечатке без него — ошибка при рукопожатии с текстом ([§5.4](#54-ошибки-валидации-reality-дословно)) | как `""` |

Автофолбэка между `hybrid` и `classical` нет. Поля Xray `spiderX`, `mldsa65Verify`
и `realitySettings.password` ядро не принимает.

## 5.2 Отпечатки и гибридный key share

`tls.utls.fingerprint` — апстримный ключ (enum: `chrome`, `chrome_psk`,
`chrome_psk_shuffle`, `chrome_padding_psk_shuffle`, `chrome_pq`, `chrome_pq_psk`,
`firefox`, `edge`, `safari`, `360`, `qq`, `ios`, `android`, `random`, `randomized`;
плюс наш `chrome_155`). Под REALITY от отпечатка зависит, пустит ли сервер узел:
Xray ≥ v26.9.8 принимает только ClientHello с гибридным key share `X25519MLKEM768`
перед `X25519`. Ядро отпечаток не подменяет.

| `fingerprint` | Key share в ClientHello | Xray ≥ v26.9.8 | Откуда пресет |
|---|---|---|---|
| `chrome` и апстримные `chrome_*` | GREASE, X25519MLKEM768, X25519 | ходит | metacubex/utls, Chrome 133 |
| `chrome_155` | GREASE, X25519MLKEM768, X25519 | ходит | форк utls-lx, Chrome 155: только явно, добавляет подписи ML-DSA и `trust_anchors`; `chrome` остаётся 133 |
| `firefox` | X25519MLKEM768, X25519 | ходит | metacubex/utls, Firefox 148 |
| `safari` | X25519MLKEM768, X25519 | ходит | metacubex/utls, Safari 26.3 |
| `edge`, `ios`, `android`, `360`, `qq` | только X25519 | отвергается | пресетов с гибридом нет |
| `random` | как у выпавшего: `chrome`, `firefox` или `safari` | ходит | пул без `edge`/`ios` |
| `randomized` | X25519MLKEM768, X25519, P-256; ALPN всегда | ходит | `HelloRandomizedALPN` с гибридом всегда; остальное случайно |

`AuthKey` считается по тому ключу, который выберет сервер: чистый X25519, если он
есть в `key_share`, иначе X25519-часть гибрида. Версия клиента в session id —
требуемый минимум `26.3.27`, если узел не задал `client_version`.

Выбор задаётся на узле, потому что ядро не может выбрать между «сервер отвергнет» и «сеть
потеряет»: в некоторых сетях двухсегментное гибридное приветствие теряется, а односегментное
классическое проходит (LxBox #142), клиент самого Xray упирается в то же (XTLS#6256), а новые
серверы Xray гибрид требуют. `classical` снижает постквантовую защиту и годится только для старых
серверов.

## 5.3 Фрагментация ClientHello

Апстримные ключи блока `tls`; на REALITY они тоже действуют.

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `fragment` | string | не задан | Разрез ClientHello внутри имени сервера: `segment` — на два TCP-сегмента с ожиданием ACK первого; `disorder` — тот же разрез, и один байт уходит с TTL 1, поэтому приходит после остальных; `record` — на две TLS-записи в одном пакете ([апстрим](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment)) |
| `fragment_fallback_delay` | duration | `500ms` | Пауза, когда время ожидания ACK вычислить нельзя ([апстрим](https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#fragment_fallback_delay)) |

Прежние ключи ещё читаются с предупреждением об устаревании: `fragment: true` — это `segment`,
`record_fragment: true` — `record`; оба сразу — ошибка загрузки. `disorder` требует прямого
TCP-соединения: через `detour` на другой узел соединение падает с
`TLS disorder requires a direct TCP connection`.

Дефолта под `detour` нет: без блока `lx.sniff_guard` ClientHello режется только там, где у узла
задан `fragment`. Под `detour`, где снизу нет сокета ядра, `segment` и `disorder` узла по
умолчанию снимает фильтр
[`lx.detour.strip`](lx-block.ru.md#lxdetourstrip--фильтры-для-узла-без-сокета-ядра), а
`record` остаётся. Защиту от релеев, которые перенаправляют по SNI, настраивает блок
`lx.sniff_guard` ([lx-block](lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni)). Явное
значение узла, включая прежний `"record_fragment": false`, сильнее блока, если в блоке не задан
`"override": true`. Фрагментируется только рукопожатие. Как режется ClientHello под `detour` в
целом — [lx-config §9](lx-config.ru.md#9-clienthello-под-detour--без-дефолта).

## 5.4 Ошибки валидации REALITY (дословно)

| Конфиг | Ошибка |
|--------|--------|
| `utls` нет или `enabled: false` | `uTLS is required by reality client` |
| `tls.spoof` или `tls.spoof_method` вместе с REALITY | `spoof is unsupported in reality` |
| `public_key` не base64url | `decode public_key: …` |
| `public_key` не 32 байта | `invalid public_key` |
| `short_id` длиннее 8 байт | `invalid short_id` |
| `short_id` не hex | `decode short_id: …` |
| `key_share` не из набора | `unknown reality key_share: X (expected "hybrid" or "classical")` |
| `client_version` вне формата, включая `""` | `invalid reality client_version: "1.2" (expected three numbers from 0 to 255 separated by dots, without leading zeros, e.g. "26.3.27")` |
| `key_share: "hybrid"` на отпечатке без гибрида (при рукопожатии) | `reality key_share "hybrid": fingerprint Edge 85 carries no X25519MLKEM768 key share` |
| сервер отверг клиента (любая причина) | `reality verification failed` — это не ошибка конфига; разбор причин — [xray-protocols-explained §2.7](xray-protocols-explained.ru.md#27-типичные-отказы) |

## 5.5 Поле `encryption` у `vless`

| Ключ | Тип | По умолчанию | Смысл |
|------|-----|--------|-------|
| `encryption` | string | `""` | `""` / `"none"` — слой выключен, поведение апстрима байт в байт. Иначе — spec-строка, валидируется на `check`/старте. В Xray — `users[0].encryption`, переносится дословно |

Грамматика (сегменты через точку):

```
mlkem768x25519plus.<native|xorpub|random>.<0rtt|1rtt>[.<padding>…].<key>[.<key>…]
```

| Сегмент | Значения | Смысл |
|---------|----------|-------|
| метод | `mlkem768x25519plus` | единственный; должен совпасть с сервером |
| вид | `native` \| `xorpub` \| `random` | как слой выглядит на проводе: записи в форме TLS 1.3 / плюс XOR публичных ключей / полностью случайный поток |
| rtt | `0rtt` \| `1rtt` | билет сервера с повторным использованием / полное рукопожатие на каждом соединении |
| padding | блоки `p-min-max`, через точку | сегменты короче 20 символов до первого ключа; чётные блоки — длины (вероятность %, от, до байт), нечётные — паузы (вероятность %, от, до мс); у первого блока `p ≥ 100`, `min`/`max ≥ 35`; сумма максимумов ≤ 65553. Уходит с каждым полным рукопожатием: в `1rtt` — на каждом соединении, в `0rtt` — на первом и после истечения билета |
| key | base64url | публичный ключ сервера: X25519 (32 байта) или ML-KEM-768 (1184 байта, ~1579 символов); один или несколько |

Дефолт паддинга, если блоки не заданы: длины `100-111-1111.50-0-3333`, паузы `75-0-111`.
Серверная половина (`decryption`) не поддержана.

Проверено на устройстве на живой подписке с формой `native.0rtt`: заработали 10 узлов, которые без
`encryption` не соединялись (6 из 8 WS, 4 из 4 gRPC).

## 5.6 Ошибки валидации `encryption` (дословно)

Перед текстами разбора строки outbound добавляет `parse encryption: `, перед ошибками паддинга —
`initialize encryption: `.

| Конфиг | Ошибка |
|--------|--------|
| строка из одних пробелов | `empty encryption string` |
| меньше четырёх сегментов | `invalid encryption string: expected at least method.appearance.rtt.key, got N segments` |
| метод не `mlkem768x25519plus` | `unsupported encryption method: X (only mlkem768x25519plus exists)` |
| вид не из набора | `unknown encryption appearance: X (expected native\|xorpub\|random)` |
| rtt не из набора | `unknown encryption RTT mode: X (expected 0rtt\|1rtt)` |
| пустой сегмент (две точки подряд) | `empty segment in encryption string` |
| ключ не base64url | `invalid encryption key (not base64url): X` |
| ключ не 32 и не 1184 байта | `invalid encryption key length: N (expected 32 or 1184)` |
| ни одного ключа | `no encryption keys in encryption string` |
| блок паддинга не `p-min-max` | `invalid padding lenth/gap parameter: X` (орфография референса) |
| первый блок паддинга меньше порога | `first padding length must not be smaller than 35` |
| сумма максимумов паддинга больше порога | `total padding length must not be larger than 65553` |

## 5.7 Примеры

VLESS + Vision + REALITY на голом TCP:

```jsonc
{
  "type": "vless",
  "tag": "reality-out",
  "server": "203.0.113.10",
  "server_port": 443,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "flow": "xtls-rprx-vision",
  "tls": {
    "enabled": true,
    "server_name": "www.microsoft.com",
    "utls": { "enabled": true, "fingerprint": "chrome" },
    "reality": { "enabled": true, "public_key": "<reality-public-key-base64url>", "short_id": "0123abcd" }
  }
}
```

VLESS + `encryption` поверх WebSocket без внешнего TLS:

```jsonc
{
  "type": "vless",
  "tag": "pq-ws",
  "server": "203.0.113.20",
  "server_port": 80,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64url ML-KEM-768 key>",
  "transport": { "type": "ws", "path": "/ws" }
}
```

Соответствие ключам Xray (`realitySettings.*`, `users[0].encryption`) с пояснениями —
[xray-protocols-explained §2.8](xray-protocols-explained.ru.md#28-пример-xray-и-sing-box-lx)
и [§5.8](xray-protocols-explained.ru.md#58-пример-xray-и-sing-box-lx).

---

# 6. TrustTunnel outbound и inbound

> 🧭 Как TrustTunnel устроен, что видно посреднику и чем форк отличается от официального клиента — [trusttunnel-protocols-explained](trusttunnel-protocols-explained.ru.md); типичные отказы — там же, [§6.5](trusttunnel-protocols-explained.ru.md#65-типичные-отказы). Здесь — только поля, дефолты и ошибки.

TrustTunnel есть во всех релизных сборках: теги `with_trusttunnel` и `with_quic` (нужен для HTTP/3)
входят в `LX_TAGS` и в Android AAR. Своя сборка без `with_trusttunnel` отвергает оба типа при
загрузке; текст ошибки — в [«Фичи и build-теги»](#фичи-и-build-теги).

## 6.1 Что это

TrustTunnel — протокол AdGuard VPN под лицензией Apache-2.0. Спецификация провода —
[`PROTOCOL.md` v1.0](https://github.com/TrustTunnel/TrustTunnel/blob/master/PROTOCOL.md)
в официальном репозитории `TrustTunnel/TrustTunnel`. Протокол ходит по HTTP/2 поверх TLS
или HTTP/3 поверх QUIC к домену сервера, внутри — прокси-`CONNECT` и Basic-авторизация.
Каждое TCP-соединение — стрим `CONNECT host:port`, каждая UDP-сессия — стрим
`CONNECT _udp2` с кадрами датаграмм; все стримы узла идут в одной сессии. Outbound
`trusttunnel` работает с официальным endpoint (`trusttunnel_endpoint`) и с нашим inbound;
inbound `trusttunnel` обслуживает официальных клиентов и наш outbound. Фича:
[TrustTunnel](../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md).

## 6.2 Поля outbound

| Поле | Тип | По умолчанию | Смысл |
|------|-----|--------------|-------|
| `server`, `server_port` | string, number | обязательно | Адрес endpoint. IP-литерал требует `tls.server_name` (§6.3) |
| `username`, `password` | string | обязательно | Уходят как `proxy-authorization: Basic` (стандартный base64 с паддингом) на каждом `CONNECT` |
| `network` | `tcp` \| `udp` \| список | оба | Какие сети несёт узел |
| `quic` | bool | `false` | `false` — HTTP/2 поверх TLS/TCP, `true` — HTTP/3 поверх QUIC (нужен `with_quic`) |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | Без `quic` игнорируется |
| `health_check` | bool | `false` | `CONNECT _check` перед дозвоном в сессии, молчавшей дольше 30 с (дедлайн 7 с); никогда не по таймеру |
| `idle_timeout` | duration | `lx.trusttunnel.idle_timeout`, иначе `5m` | Локально закрыть сессию после стольких без активности и без открытых стримов; `"0"` отключает закрытие |
| `tls` | блок `tls` sing-box | обязательно, `enabled: true` | `server_name`, `certificate`, `insecure`, `utls`, `fragment`, `ech`. ALPN: пусто → `h2` (`h3` при `quic`) |
| Dial Fields | — | — | `detour`, `bind_interface`, `domain_resolver`, … |

Глобальный дефолт задаётся в корневом блоке `lx`: нет ключа или `0` — 5 минут.
Собственный `idle_timeout` узла сильнее, включая явный `"0"`:

```json
{ "lx": { "trusttunnel": { "idle_timeout": "10m" } } }
```

Для HTTP/2 рекомендуется uTLS с отпечатком Chrome:

```json
"tls": { "enabled": true, "server_name": "vpn.example.com", "utls": { "enabled": true, "fingerprint": "chrome" } }
```

С `quic: true` uTLS недоступен: при старте ошибка `uTLS is not supported with quic`.
HTTP/3 остаётся с отпечатком quic-go: QUIC Initial, ClientHello и SETTINGS HTTP/3 — как в Go.
На HTTP/2 значения SETTINGS сессии и окно соединения — как у Chrome
(`HEADER_TABLE_SIZE 65536`, `ENABLE_PUSH 0`, `INITIAL_WINDOW_SIZE 6291456`,
`MAX_HEADER_LIST_SIZE 262144`, `WINDOW_UPDATE 15663105`), с uTLS и без него. Как в Go
остаются порядок SETTINGS, лишний `MAX_FRAME_SIZE`, порядок псевдозаголовков и HEADERS без
приоритета: `x/net/http2` взят без форка. Паддинга в протоколе нет, поэтому TLS-in-TLS
проксируемого HTTPS остаётся виден анализу трафика.

## 6.3 Проверки при старте (дословно)

| Условие | Ошибка |
|---------|--------|
| `tls` нет или `enabled: false` | `TLS required` |
| `server` — IP, `tls.server_name` пуст | `tls.server_name is required when server is an IP address: the server routes by SNI and drops a ClientHello without it` |
| пустой `username` / `password` | `missing username` / `missing password` |
| `icmp` в `network` | `outbounds[N].network: unknown network: icmp` (разбор конфига) |
| `quic: true` + `tls.utls.enabled` | `uTLS is not supported with quic` |
| неизвестный congestion control | `unknown quic_congestion_control: <значение>` |
| `tls.alpn` задан без `h2` (`h3` при `quic`) | `tls.alpn must contain h2` |
| `quic: true` в сборке без `with_quic` | `trusttunnel: HTTP/3 requires the with_quic build tag` |
| `lx.trusttunnel.idle_timeout` < 0 | `lx.trusttunnel.idle_timeout must be >= 0` |

## 6.4 Поведение сессии

- **Дозвон ждёт ответа сервера.** 200 — соединение; всё остальное — ошибка дозвона с кодом и `X-Warning`:
  `trusttunnel: server responded 502 Bad Gateway: 300 - Connection failed for some reason` или
  `trusttunnel: server responded 407 Proxy Authentication Required`. 403/404/405/407 вдобавок рвут
  сессию.
- **Ни keepalive, ни таймеров в простое.** Нет HTTP/2 PING, нет QUIC keepalive. QUIC
  idle timeout HTTP/3-сессии фиксирован: 600 с, это `client_listener_timeout_secs`
  endpoint; idle-окно ниже действует поверх него. Если сессия молчала дольше idle-окна,
  она считается устаревшей: вместе со следующим `CONNECT` в ней уходит `CONNECT _check`.
  Если сервер молчит 3 с, сессия пересобирается и `CONNECT` повторяется один раз в пределах
  дедлайна вызывающего. Если он ответил, сессия остаётся, и медленный адресат не задевает
  остальные соединения. При
  `idle_timeout: "0"` окно устаревания — 5 минут.
- **Одна сессия на узел.** На пределе стримов endpoint (1000 на HTTP/2, 4096 на HTTP/3)
  дозвон ждёт свободный стрим в пределах своего дедлайна; вторая сессия не открывается.
- **Смена сети** (`InterfaceUpdated`) сбрасывает сессию, в том числе ту, что ещё открывается: миграция QUIC на endpoint
  выключена.
- **Асимметрия DNS.** TCP-домены уходят на endpoint без резолва и резолвятся там. UDP-кадры
  несут только IP, поэтому домен UDP-назначения резолвится локально `domain_resolver` узла
  (иначе `route.default_domain_resolver`, иначе DNS-правилами). Чтобы UDP-DNS не утекал,
  пустите резолвер через сам узел (`detour`).
- **IPv6 внутри `::/96`** (включая `::1`) в UDP-кадре не передаётся: 12 нулевых байт в
  формате кадра означают IPv4, официальный endpoint декодирует так же.
- **Узел называет платформу и ядро.** TCP-`CONNECT` несёт `user-agent: <platform> sing-box-lx`
  (`Mac`, `Windows`, `Linux`, `Android`, `iOS`), каждый UDP-кадр — имя приложения `sing-box-lx`.
  У стрима `_udp2` user-agent — `<platform> _udp2`, у `_check` — `<platform> unknown`.

## 6.5 Соответствие ключей outbound

Таблица сводит рядом три источника:

- официальный CLI-клиент `trusttunnel_client` 1.1.11 — таблица `[endpoint]` его TOML;
  экспорт endpoint, подписка и ссылка `tt://` несут те же ключи;
- форк sing-box-extended 2.7.2 — ключи его
  [`examples/trusttunnel/client.json`](https://github.com/shtorm-7/sing-box-extended/tree/v1.14.1-extended-2.7.2/examples/trusttunnel);
- этот форк.

sing-box отвергает незнакомые ключи при загрузке, поэтому конфиг extended перед стартом
здесь нужно переименовать по таблице.

| Официальный клиент (TOML) | sing-box-extended 2.7.2 | sing-box-lx | Примечание |
|---------------------------|-------------------------|-------------|------------|
| `addresses = ["ip:port"]` | `server`, `server_port` | `server`, `server_port` | Узел на адрес. IP в `server` требует `tls.server_name` |
| `hostname` (`custom_sni`, если задан) | `tls.server_name` | `tls.server_name` | Endpoint маршрутизирует по SNI |
| `username`, `password` | `username`, `password` | `username`, `password` | Пустой `password` здесь — ошибка старта |
| — | `network` | `network` | `tcp`, `udp` или обе (по умолчанию) |
| `upstream_protocol = "http2"` / `"http3"` | `quic: false` / `true` | `quic: false` / `true` | `auto` клиента (гонка H2/H3) здесь — `urltest`-группа из двух узлов |
| — | `congestion_controller` (`bbr`, `bbr_standard`, `bbr2`, `bbr2_variant`, `cubic`, `reno`) | `quic_congestion_control` (`bbr`, `cubic`, `reno`) | Имя как у апстримного outbound `naive`; ключ переименовать |
| — | `cwnd` | — | Не поддерживается; ключ убрать |
| — | `multiplex` (`max_connections`, `min_streams`, `max_streams`) | — | Одна сессия на узел (§6.4); ключ убрать |
| — (клиент проверяет по событиям сам) | `health_check` | `health_check` | Здесь: `CONNECT _check` только по событиям, никогда по таймеру |
| — | — | `idle_timeout` (по умолчанию `5m`, `lx.trusttunnel.idle_timeout`) | Только в этом форке |
| `tls_profile` (`chrome`, `safari`, `firefox`, …) | `tls.utls.fingerprint` | `tls.utls.fingerprint` | Только HTTP/2; рекомендуется `chrome` (§6.2); с `quic: true` — ошибка старта |
| `certificate` (PEM) | `tls.certificate` / `certificate_path` | `tls.certificate` / `certificate_path` | Ссылка `tt://` несёт DER-цепочку; импортёр конвертирует в PEM |
| `skip_verification` | `tls.insecure` | `tls.insecure` | |
| `anti_dpi` | `tls.fragment` | `tls.fragment` | Ближайший встроенный аналог, не та же нарезка |
| `has_ipv6 = false` | `domain_resolver.strategy: "ipv4_only"` | `domain_resolver.strategy: "ipv4_only"` | Endpoint отказывает IPv6-адресатам |
| `client_random` (в экспорте: `client_random_prefix`), `client_random_auth_key` | — | — | Не поддерживается: сервер с такими правилами роняет ClientHello |
| `dns_upstreams`, `vpn_mode`, `exclusions`, `killswitch_*`, `post_quantum_group_enabled`, `[listener.*]`, `name` | `dns`, `route`, `inbounds` | `dns`, `route`, `inbounds` | Не настройки узла: это DNS, маршрутизация и локальные inbound'ы sing-box |

## 6.6 Поля inbound

| Поле | Тип | По умолчанию | Смысл |
|------|-----|--------------|-------|
| Listen Fields | — | — | `listen`, `listen_port`, … |
| `users` | `[{username, password}]` | обязательно | Пустой список или пустое поле в записи — ошибка старта (`missing users`, `users[N]: missing password`) |
| `network` | `tcp` \| `udp` \| список | оба | Какие слушатели открыть, как у апстримного `naive` inbound: `tcp` — HTTP/2 поверх TLS, `udp` — HTTP/3 поверх QUIC. `udp` без `with_quic`: ошибка старта, если он один, предупреждение (`HTTP/3 disabled: …`), если оба. Туннелируемые сети — всегда TCP и UDP; ограничивать — route-правилами |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | Неизвестный — ошибка старта |
| `tls` | inbound-блок `tls` sing-box | обязательно, `enabled: true` | ALPN ставит inbound: `h2` впереди на TCP, `h3` в конце на UDP |

Каждый TCP `CONNECT` приходит в роутер с `inbound`, `user`, `source` (клиент),
`destination` (домен остаётся доменом) и `origin_destination` (адрес слушателя). Каждый
UDP-поток стрима `_udp2` приходит packet-соединением с источником из кадра. Если клиент
шлёт нулевой источник, источником становится адрес сессии.

## 6.7 Поведение inbound

- **Ответ на `CONNECT` идёт после дозвона.** 200 уходит на первом чтении соединения роутером,
  провал дозвона — 502 + `X-Warning` (`300 - Connection failed for some reason`, `301 - …` на
  недоступный хост, `302 - …` на таймаут), так же, как отвечает официальный endpoint. С
  route-действием `sniff` роутер читает до дозвона: 200 уходит раньше, и поздний провал дозвона
  выглядит как обычное закрытие стрима.
- **Неверные учётные данные** → 407 + `proxy-authenticate: Basic realm=Authorization Required`;
  в лог (ERROR) пишется адрес источника, без учётных данных.
- **Число UDP-потоков ограничено.** В одной сессии клиента не больше 1024 потоков (пар
  адресов), все её стримы `_udp2` вместе; новый сверх предела занимает место того, который
  дольше всех простаивает.
- **Это не продукт AdGuard.** Нет правил по `client_random`, нет подписки, нет
  ping/speed-test-хостов, нет reverse proxy, нет ICMP (`CONNECT _icmp` → 404). Любой
  не-туннельный запрос (браузер, сканер) получает 404 с пустым телом и без
  `proxy-authenticate`. HTTP/1.1 не обслуживается.
- **Приватную сеть закрывает route-правило.** Оно заменяет
  `allow_private_network_connections = false` официального endpoint:

```json
{ "route": { "rules": [ { "inbound": "tt-in", "ip_is_private": true, "action": "reject" } ] } }
```

## 6.8 Соответствие ключей inbound

Официальный endpoint (`trusttunnel_endpoint` 1.1.0: `vpn.toml`, `credentials.toml`,
`hosts.toml`), sing-box-extended 2.7.2 (ключи его
[`examples/trusttunnel/server.json`](https://github.com/shtorm-7/sing-box-extended/tree/v1.14.1-extended-2.7.2/examples/trusttunnel))
и этот форк.

| Официальный endpoint (TOML) | sing-box-extended 2.7.2 | sing-box-lx | Примечание |
|-----------------------------|-------------------------|-------------|------------|
| `listen_address = "0.0.0.0:443"` | `listen`, `listen_port` | `listen`, `listen_port` | |
| есть `[listen_protocols.http2]` / `[listen_protocols.quic]` | `network: tcp` / `udp` | `network: tcp` / `udp` | Какие слушатели открыть; по умолчанию оба. Туннелируемые сети — всегда TCP и UDP |
| `credentials.toml` `[[client]]` `username`, `password` | `users[].name`, `users[].password` | `users[].username`, `users[].password` | `username`, как у всех апстримных inbound'ов; `name` переименовать |
| `hosts.toml` `[[main_hosts]]` `hostname`, `cert_chain_path`, `private_key_path` | `tls.server_name`, `certificate_path`, `key_path` | `tls.server_name`, `certificate_path`, `key_path` | |
| — | `tls.alpn: ["h2", "h3"]` | ставит inbound | `h2` на TCP, `h3` на UDP; явный список сохраняется и дополняется |
| — | `congestion_controller` | `quic_congestion_control` (`bbr`, `cubic`, `reno`) | Ключ переименовать |
| — | `cwnd` | — | Не поддерживается; ключ убрать |
| `client_listener_timeout_secs` | — | фиксировано 600 с | Предел простоя сессии, как дефолт endpoint |
| `max_concurrent_streams`, `initial_max_streams_bidi` | — | фиксировано 1000 (H2) / 4096 (H3) | Дефолты endpoint |
| `allow_private_network_connections = false` | — | route-правило `ip_is_private` + `action: reject` | Пример в §6.7 |
| `auth_failure_status_code` | — | фиксировано: 407 на `CONNECT`, 404 на остальное | |
| `ipv6_available = false` | — | route-правила / `strategy` DNS | |
| `udp_connections_timeout_secs` | — | UDP-таймаут sing-box | `udp_timeout` правила `route-options`, по умолчанию 5 мин |
| `rules_file` (правила `client_random`), `[reverse_proxy]`, `[icmp]`, `[metrics]`, `[subscription]`, хосты ping / speed-test | — | — | Не поддерживается |

## 6.9 Примеры

### Outbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-node",
  "server": "vpn.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "network": "",
  "quic": false,
  "quic_congestion_control": "bbr",
  "health_check": false,
  "idle_timeout": "5m",
  "tls": {
    "enabled": true,
    "server_name": "vpn.example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" }
  }
}
```

### Inbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-in",
  "listen": "::",
  "listen_port": 443,
  "users": [
    { "username": "user", "password": "secret" }
  ],
  "network": "",
  "quic_congestion_control": "bbr",
  "tls": {
    "enabled": true,
    "server_name": "vpn.example.com",
    "certificate_path": "/etc/sing-box/fullchain.pem",
    "key_path": "/etc/sing-box/key.pem"
  }
}
```

> 📖 Loopback-стенд с официальными endpoint и клиентом —
> [`lx-test/trusttunnel/`](../lx-test/trusttunnel/README.ru.md).

---

# 7. HTTP-заголовок Xray (`headerType=http`)

Ссылка с `type=tcp` (или `type=raw`) и `headerType=http` — это `tcpSettings.header.type: "http"` в Xray: соединение начинается с заголовков запроса и ответа HTTP/1.1, а дальше идёт как обычный TCP. В sing-box это апстримный транспорт `"type": "http"` без TLS. Build-тег не нужен.

**С TLS и REALITY такие серверы не поддерживаются.** С `tls` транспорт `http` говорит по HTTP/2, а сервер ждёт HTTP/1.1; `alpn` этого не меняет. Ссылка с `headerType=http` и `security=tls` или `security=reality` в рабочий узел не переводится.

## 7.1 Из ссылки в конфиг

| Ссылка | JSON VMess | Конфиг | Если нет |
|---|---|---|---|
| `headerType=http` | `"net": "tcp"`, `"type": "http"` | `transport.type: "http"`, `transport.method: "GET"` | — |
| `host=a.com,b.com` | `"host"` | `transport.host: ["a.com", "b.com"]`; на каждое соединение берётся случайный | в `Host` адрес сервера |
| `path=/a,/b` | `"path"` | `transport.path: "/a"`, первый путь из списка | `/` |

Сервер Xray проверяет только путь, и он должен точно совпасть с одним из его списка. `method` можно не указывать, сервер принимает любой; с `GET` запрос похож на клиент Xray.

## 7.2 Пример

`vless://…@203.0.113.10:80?type=tcp&security=none&headerType=http&host=example.com&path=/video`:

```json
{
  "type": "vless",
  "tag": "vless-http-header",
  "server": "203.0.113.10",
  "server_port": 80,
  "uuid": "00000000-0000-0000-0000-000000000000",
  "transport": {
    "type": "http",
    "method": "GET",
    "host": ["example.com"],
    "path": "/video"
  }
}
```

Для `vmess` и `trojan` блок `transport` такой же.

## 7.3 Диагностика

| Строка журнала | Причина |
|---|---|
| `v2ray-http: unexpected status: 404 Not Found` | пути нет в списке сервера |
| `v2ray-http: unexpected status: 400 Bad Request` | сервер принял заголовок и отклонил протокол внутри: неверный UUID или пароль |
| `v2ray-http: unexpected status: …` | сервер отвечает своим статусом; клиент принимает только `200` |
| `unknown version: 72` (VLESS) | сервер ждёт HTTP-заголовок, а у узла нет `transport` |

---

## См. также

- **[lx-config.ru.md](lx-config.ru.md)** — обзор downstream-фич, который эти главы
  разворачивают (таблица фич, build-теги, плюс idle-suspend, DNS-группа, VLESS
  `encryption`, `lxd`, наблюдаемость).
- **[lx-energy.ru.md](lx-energy.ru.md)** — энергомодель, тайминги idle-suspend и
  рекомендованная мобильная конфигурация (актуально для suspend AWG-endpoint).
- **[xray-protocols-explained.ru.md](xray-protocols-explained.ru.md)** — как устроены XHTTP,
  REALITY, Vision и VLESS `encryption` и как они поддержаны в форке. То же для других протоколов:
  [amneziawg-explained.ru.md](amneziawg-explained.ru.md),
  [masque-explained.ru.md](masque-explained.ru.md),
  [trusttunnel-protocols-explained.ru.md](trusttunnel-protocols-explained.ru.md).
- Спеки фич: [XHTTP](../SPECS/FEATURES/002-XHTTP/FEATURE.ru.md),
  [AmneziaWG](../SPECS/FEATURES/003-AWG/FEATURE.ru.md), [MASQUE / WARP](../SPECS/FEATURES/009-MASQUE_WARP/FEATURE.ru.md),
  [REALITY](../SPECS/FEATURES/017-REALITY/FEATURE.ru.md), [VLESS `encryption`](../SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.ru.md),
  [TrustTunnel](../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md).
