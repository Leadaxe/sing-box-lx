# FEATURE 018 — TRUSTTUNNEL — протокол TrustTunnel (AdGuard): клиент и сервер

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Продуктовая фича |
| Build-tag | `with_trusttunnel` |
| Состояние | ✅ Отгружено: десктопные бинари и бинари для роутеров с `v1.14.3-lx.21`, Android AAR с `v1.14.4-lx.31`. Проверено владельцем на живой связке 2026-10-29. Обсуждение — [#46](https://github.com/Leadaxe/sing-box-lx/issues/46) |

## Оглавление

- [Назначение](#назначение)
- [Контролируемые параметры](#контролируемые-параметры)
  - [Outbound](#outbound)
  - [Соответствие экспорту TrustTunnel](#соответствие-экспорту-trusttunnel)
  - [Inbound](#inbound)
  - [Сборка](#сборка)
- [Входы](#входы)
- [Выходы](#выходы)
- [Data flow](#data-flow)
- [Правила и гарантии](#правила-и-гарантии)
- [Границы](#границы)
- [Задачи фичи](#задачи-фичи)
- [Документация](#документация)
- [Особенности сопровождения](#особенности-сопровождения)

## Назначение

Фича добавляет outbound `trusttunnel` и inbound `trusttunnel`. Outbound — это узел TrustTunnel,
который несёт TCP и UDP и работает в группах, под `detour` и в цепочках. С inbound'ом экземпляр
sing-box становится endpoint'ом для официальных клиентов и для этого outbound'а.

TrustTunnel — протокол AdGuard VPN, открытый в ноябре 2025 (Apache-2.0, спецификация `PROTOCOL.md`
v1.0). Снаружи это обычный HTTPS к реальному домену: HTTP/2 поверх TLS или HTTP/3 поверх QUIC, внутри
— прокси-`CONNECT` с Basic auth. Его поддерживают mihomo, husi, Shadowrocket и Surge. В апстриме
sing-box его нет: запрос
[SagerNet/sing-box#3723](https://github.com/SagerNet/sing-box/issues/3723) открыт с января 2026.

Протокол, клиент и сервер, — отдельный пакет со своим API, `transport/trusttunnel/`. Он не
импортирует ничего из sing-box; рукопожатие через общий слой TLS передаёт ему адаптер. Адаптеры над ним (`option/trusttunnel.go`,
`protocol/trusttunnel/`, `include/trusttunnel.go`) лежат в апстримной форме, без форкового суффикса
`_lx`, чтобы протокол можно было предложить апстриму
([133 §5](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md)).

## Контролируемые параметры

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
  },

  ... // Dial Fields
}
```

| Ключ | Тип | Дефолт | Смысл |
|------|-----|--------|-------|
| `server`, `server_port` | строка, число | обязательны | Адрес endpoint'а. IP-литерал в `server` требует `tls.server_name`: endpoint маршрутизирует только по SNI |
| `username`, `password` | строка | обязательны | Учётные данные; идут в `proxy-authorization: Basic` каждого `CONNECT` |
| `network` | `tcp` \| `udp` \| пусто | пусто = оба | Какие сети узел обслуживает |
| `quic` | bool | `false` | `false` — HTTP/2 поверх TLS/TCP, `true` — HTTP/3 поверх QUIC |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | Контроль перегрузки для QUIC; без `quic` игнорируется |
| `health_check` | bool | `false` | `CONNECT _check` перед dial по молчавшей сессии, с троттлингом; никогда не таймер. См. [Правила и гарантии](#правила-и-гарантии) |
| `idle_timeout` | длительность | `lx.trusttunnel.idle_timeout`, без него 5 минут | Закрыть сессию локально после такого простоя без запросов; `0` — держать. |
| `tls` | блок `tls` sing-box | обязателен, `enabled: true` | Общий слой TLS: `server_name`, `certificate`, `insecure`, `utls`, `fragment`, `ech` |
| Dial Fields | — | — | Как у любого outbound: `detour`, `bind_interface`, `domain_resolver`, … |

Имена ключей совпадают с уже сложившейся sing-box-схемой TrustTunnel в husi
и в клиентах на его основе: конфиг, выгруженный из них, читается без
переименований (`idle_timeout` — единственный добавленный здесь ключ; husi ещё
принимает пустой `password`, эта фича — нет).

### Соответствие экспорту TrustTunnel

Экспорт endpoint'а (`trusttunnel_endpoint … -c`,
подписка, ссылка `tt://`) соответствует ключам выше так:

| TrustTunnel | sing-box |
|-------------|----------|
| `hostname`, `custom_sni` | `tls.server_name` (`custom_sni`, если задан) |
| `addresses[]` | `server` / `server_port` (по узлу на адрес) |
| `username`, `password` | `username`, `password` |
| `certificate` | `tls.certificate` (deep link несёт DER-цепочку, TOML-экспорт — PEM; sing-box берёт PEM, конвертирует импортёр) |
| `skip_verification` | `tls.insecure` |
| `upstream_protocol` `http2` / `http3` | `quic: false` / `true` |
| `anti_dpi` | `tls.fragment` (см. [Границы](#границы)) |
| `tls_profile` клиента | `tls.utls.fingerprint`, только HTTP/2. Рекомендуемая форма для H2 при любом профиле: `"utls": { "enabled": true, "fingerprint": "chrome" }`. С `quic: true` uTLS недоступен (ошибка старта), H3 остаётся с отпечатком quic-go |
| `client_random_prefix`, `client_random_auth_key` | нет (см. [Границы](#границы)) |
| `has_ipv6: false` | `domain_resolver: { strategy: "ipv4_only" }` на узле (endpoint отказывает IPv6-адресатам) |
| `dns_upstreams`, `name` | вне ядра — забота клиента-приложения |

### Inbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-in",
  "listen": "::",
  "listen_port": 443,
  "users": [ { "username": "user", "password": "secret" } ],
  "network": "",
  "quic_congestion_control": "bbr",
  "tls": { "enabled": true, "certificate_path": "…", "key_path": "…" }
}
```

Inbound ([134](../../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md)) обслуживает то, что шлют официальные клиенты: TCP-`CONNECT`, `CONNECT _udp2`
с кадрами протокола, `CONNECT _check`, Basic auth с 407 + `proxy-authenticate` при
отказе. `network` выбирает слушателей: `tcp` — HTTP/2, `udp` — HTTP/3 (нужен `with_quic`),
пусто — оба. Маршрутизация, правила
доступа и фильтрация адресов — это route-правила sing-box, а не настройки endpoint'а.
Что официальный endpoint даёт сверх туннеля — правила по `client_random`, подписка,
ping- и speedtest-хосты, reverse proxy, ICMP, SOCKS5-форвардинг — вне фичи.

### Сборка

Тег `with_trusttunnel` входит в `LX_TAGS` (десктопные бинари и бинари для роутеров) и в Android AAR,
основной и legacy. Без тега `type: trusttunnel` отвергается при чтении конфига с ошибкой, которая
называет тег, а остальное ядро ведёт себя как апстрим. В UI
(Clash API `type`, libbox) узел подписан «TrustTunnel».

## Входы

- Конфиг узла.
- Соединения от роутера: TCP-потоки и UDP-сессии с адресом назначения
  (доменом или IP).
- События смены сети от монитора интерфейсов.

## Выходы

- На проводе — одно HTTP/2- или HTTP/3-соединение к endpoint'у, внутри которого
  каждое TCP-соединение — отдельный `CONNECT host:port`, каждая UDP-сессия —
  отдельный `CONNECT _udp2` с кадрированными датаграммами.
- Ошибки дайла несут ответ сервера: код статуса и предупреждение `X-Warning`
  (connect failed, host unreachable, timeout, DNS non-routable / loopback с именем
  хоста) — в тексте ошибки, а не голое «EOF».
- Узел представляется endpoint'у как `user-agent: <платформа> <приложение>`
  (платформа из ОС, `приложение` — фиксированная строка) и повторяет ту же строку в
  каждом UDP-кадре; имя процесса-источника не передаётся никогда. Endpoint логирует
  user agent и может передать его своему SOCKS5-апстриму.
- Наблюдаемость — штатная для outbound: `detourList`, URLTest, Clash API.

## Data flow

```
TCP-соединение ─► outbound trusttunnel
   │  CONNECT host:port, proxy-authorization: Basic, user-agent
   ▼
общая сессия к endpoint'у (одна на узел; поднимается по первому запросу)
   │  HTTP/2: TLS через общий слой (STD | uTLS), ALPN h2
   │  HTTP/3: QUIC v1, ALPN h3
   ▼
200 ─► поток = сырой двунаправленный байтовый канал
≠200 ─► ошибка дайла с кодом и X-Warning

UDP-сессия ─► резолв домена назначения (dial-поля узла / domain_resolver)
   ▼
CONNECT _udp2 ─► кадры: длина | src | dst | имя приложения | payload
   ▼  ответные кадры: длина | src | dst | payload

смена сети ─► сессия сбрасывается, следующие запросы поднимают новую
простой > idle_timeout ─► сессия закрывается локально (H3: без пакетов, H2: close_notify + FIN)
протухшая сессия (закрыта endpoint'ом, истёк NAT, устройство спало)
   ─► dial, заставший её, пересобирает сессию и повторяет CONNECT один раз
```

## Правила и гарантии

- **TLS обязателен.** `tls.enabled: false` — ошибка старта. **SNI обязателен**: при
  IP-литерале в `server` без `tls.server_name` конфиг отвергается на старте, потому что
  на незнакомый или отсутствующий SNI endpoint отвечает TLS-обрывом и ничем больше.
- **Учётные данные обязательны.** Пустой `username` или `password` — ошибка старта.
  Отказ (407 или настроенный на endpoint'е код) — ошибка дайла и закрытие сессии,
  как требует протокол; GOAWAY с протокольным кодом «authentication required»
  сообщается как таковой.
- **Сеть открывается на старте, а не в конструкторе.** Конструктор только
  проверяет конфиг; первое соединение к серверу — по первому запросу.
- **Ответ сервера ждётся до возврата дайла.** Неудачный `CONNECT` даёт ошибку
  из `DialContext`, а не отложенную ошибку первого чтения — иначе группы
  (`urltest`, `failover`) не видят отказ узла.
- **UDP идёт только на IP.** Протокол переносит в кадре 16-байтный адрес;
  домен назначения резолвится до записи через dial-поля узла. TCP-домены, напротив,
  уходят на endpoint нерезолвленными и резолвятся там: две сети могут видеть разные
  DNS-ответы, а `domain_resolver`, сам не задетуренный через узел, резолвит
  UDP-адресатов вне туннеля.
- **HTTP/3 — только со стандартным TLS.** uTLS-отпечаток с `quic: true` —
  ошибка старта: QUIC-рукопожатие строится на STD-конфиге.
- **Простой не будит радио** ([ENERGY](../008-ENERGY/FEATURE.ru.md)). Нет HTTP/2 PING,
  нет QUIC keepalive, нет таймеров, пока узел простаивает, при любом конфиге. После
  `idle_timeout` сессия закрывается локально: на HTTP/3 без единого пакета, на HTTP/2 уходят
  TLS `close_notify` и TCP FIN. `health_check` по умолчанию выключен; включённый шлётся
  перед dial, которому предшествовало молчание, с троттлингом, никогда по расписанию. Официальный клиент держит
  HTTP/3-сессию живой пакетом каждые 30 с; эта фича — нет.
- **Протухшую сессию узел меняет сам.** Endpoint закрывает сессию
  после 10 мин без запросов, NAT роняет простаивающий TCP, устройство спит. Dial,
  заставший сессию мёртвой или протухшей, пересобирает её и повторяет `CONNECT` один
  раз в том же дедлайне; `urltest` и `failover` никогда не видят «мёртвый узел»,
  который был лишь мёртвой сессией. Мертва ли молчавшая сессия, решает отдельный `_check`
  (3 с), который уходит вместе с `CONNECT`: медленный адресат или отклонённый `CONNECT`
  никогда не закрывают сессию с остальными соединениями.
- **У узла одна сессия.** Endpoint ограничивает число потоков на сессию (1000 на
  HTTP/2 по умолчанию). Узел не открывает вторую сессию в обход лимита; dial сверх лимита
  ждёт свободный поток в пределах своего дедлайна.
- **Смена сети сбрасывает сессию**, в том числе ту, что ещё открывается, иначе она висит до idle-таймаута QUIC
  или TCP; миграция QUIC на endpoint'е по умолчанию выключена.
- **Сервер не признаётся, что он прокси.** Официальный endpoint на любой не-`CONNECT`
  запрос по умолчанию отвечает 407 с `proxy-authenticate`, то есть сам сообщает активному
  зонду, что здесь прокси (оператор может переключить на 403/404/405 или поставить перед
  ним reverse proxy с обычным сайтом). Наш inbound на любой не-`CONNECT` запрос и на
  `CONNECT _icmp` отвечает 404 с пустым телом без `proxy-authenticate`; 407 уходит только
  на `CONNECT` с неверными учётными данными. Зонд видит пустой веб-сервер. Другие
  признаки протокол оставляет на проводе: потоки `CONNECT`
  несут TLS-в-TLS без паддинга, а у Go-стека HTTP/2 и QUIC свой отпечаток (SETTINGS,
  порядок псевдозаголовков, QUIC Initial); `tls.utls` закрывает только ClientHello HTTP/2.

## Границы

- **Сервер — это endpoint туннеля, а не продукт AdGuard.** Inbound говорит на
  протоколе и отдаёт соединения роутеру; всё, что официальный endpoint делает вокруг
  туннеля (правила, подписка, ping, speedtest, reverse proxy), остаётся у официального
  endpoint'а.
- **ICMP не туннелируется.** Протокол умеет `CONNECT _icmp` (только echo, без
  payload), но в ядре это отдельный путь маршрутизации ICMP; отложено
  до запроса.
- **Нет `upstream_protocol: auto`.** Официальный клиент гоняет H2 и H3
  наперегонки; у нас выбор один на узел (`quic`), «авто» собирается группой
  `urltest` из двух узлов.
- **Нет правил `client_random`.** Сервер может пускать только ClientHello с
  заданным префиксом или ключом в `client_random`. Узлы с такими правилами
  этой фичей не обслуживаются; симптом — TLS-обрыв без сообщения, тот же, что при
  неверном SNI, так что отличить можно только по экспортированному конфигу.
  Поддержка требует управления `client_random` через uTLS-форк и возможна только для
  HTTP/2 (HTTP/3 работает на стандартном стеке TLS); у самого официального клиента она
  есть только на OpenSSL с патчем AdGuard. Отдельная задача при живом запросе.
- **`anti_dpi` не отдельный ключ.** В официальном клиенте это задержка между
  первым байтом ClientHello и остатком; ближайший штатный аналог —
  `tls.fragment`.
- **Ссылки `tt://` и подписка TrustTunnel не разбираются ядром.** Импорт —
  забота лаунчера и LxBox, ядро получает готовый JSON.
- **Нет мультиплексирования сверх одной сессии.** Все потоки узла идут в одно
  HTTP/2- или HTTP/3-соединение; пула и ротации нет.
- **Отпечаток похож на Chrome лишь частично.** На H2 ClientHello — uTLS Chrome при
  `tls.utls`, значения SETTINGS HTTP/2 и окно соединения — как у Chrome; порядок SETTINGS,
  лишний `MAX_FRAME_SIZE`, порядок псевдозаголовков и HEADERS без приоритета остаются как в
  Go (`x/net/http2` без форка, [133](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md) R13). H3 целиком на quic-go. Паддинга в протоколе
  нет, поэтому TLS-in-TLS проксируемого HTTPS остаётся виден.

## Задачи фичи

| Задача | Что сделала | Статус |
|--------|-----|--------|
| [133 — TRUSTTUNNEL_OUTBOUND](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md) | Outbound `trusttunnel`: TCP + UDP поверх HTTP/2 и HTTP/3; пакет-ядро протокола (клиентская половина) | D |
| [134 — TRUSTTUNNEL_INBOUND](../../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md) | Inbound `trusttunnel` на серверной половине пакета-ядра: Basic auth, TCP-`CONNECT`, потоки `_udp2` в роутер, `_check`; HTTP/2 + HTTP/3 | D |
| [152 — TUNNEL_SESSION_INTERNAL_UNDERLAY](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.ru.md) | Подложка сессии дайлится как внутреннее соединение (`dialer.NewSessionDialerLx`, контракт апстримного `ContextForMultiplexSession`): селектор в `detour` рвёт её при каждой смене узла, с `interrupt_exist_connections` или без; общее с `masque-client`, `hysteria2`, `tuic`. Её основная фича — [HOTFIXES](../004-HOTFIXES/FEATURE.ru.md) | D |

## Документация

- [docs-lx/protocols-transports.ru.md](../../../docs-lx/protocols-transports.ru.md) — каждый ключ с
  типом, умолчанием и текстом ошибки.
- [docs-lx/trusttunnel-protocols-explained.ru.md](../../../docs-lx/trusttunnel-protocols-explained.ru.md) —
  как устроен протокол.

## Особенности сопровождения

- Протокол — AdGuard, спецификация в `TrustTunnel/TrustTunnel/PROTOCOL.md`;
  сверка провода — по ней и по официальному клиенту `TrustTunnel/TrustTunnelClient`,
  а не по сторонним реализациям.
- Пакет протокола не импортирует `adapter`, `option` и `log`, и ревью такой импорт отклоняет: без них
  пакет можно вынести в собственный модуль и отдать другим клиентам. При выносе заменить нужно один
  импорт — `common/tls` (`client_http2.go`).
- Тесты: юниты в пакете-ядре (клиент против собственного сервера пакета), стенды в
  `lx-test/` против официального endpoint'а. Апстримные наборы `test/` остаются тому,
  кто понесёт протокол в апстрим (владелец 2026-10-15).
- Авторизация сравнивается сервером побайтно со стандартным base64 **с паддингом**
  от `user:pass`; любое отклонение кодировки — 407 при верных данных.
- Магические `:authority` (`_udp2`, `_check`, `_icmp`) сервер сравнивает
  литерально, без порта. TCP-`CONNECT` без порта в authority — ошибка.
- Дефолты endpoint'а, формирующие клиента: сессия без запросов дольше
  `client_listener_timeout_secs` (600) закрывается; `max_concurrent_streams` 1000 на
  HTTP/2-сессию; `allow_private_network_connections = false` отказывает приватным
  адресатам (стенд с локальными целями должен его включить); активная миграция QUIC
  выключена.
- Числа health check в `PROTOCOL.md` означают разное: 7 с — дедлайн ответа,
  троттлинг — таймаут соединения (30 с), а триггер — события туннеля, не часы.
