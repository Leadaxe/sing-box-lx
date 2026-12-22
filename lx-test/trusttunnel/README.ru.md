# Стенд TrustTunnel

> 🌐 English version: **[README.md](README.md)**.

Стенд проверяет [outbound и inbound `trusttunnel`](../../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md)
на loopback против официальных бинарей TrustTunnel: endpoint (Rust, `TrustTunnel/TrustTunnel`) и
CLI-клиента (`TrustTunnel/TrustTunnelClient`). Сценарии — из раздела 6 спек
[SPEC 133](../../SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md) (outbound) и
[SPEC 134](../../SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md) (inbound).

Всё слушает только `127.0.0.1`. Клиент работает как SOCKS5-прокси: без TUN, маршрутов, kill switch и
смены системного DNS. Релизы подписаны ключом AdGuard `28645AC9776EC4C00BCE2AFC0FE641E7235E2EC6`,
`stand.sh install` проверяет подписи; ему нужны `gh` и `gpg`.

## Оглавление

- [Запуск](#запуск)
- [Параметры](#параметры)
- [Роли](#роли)
- [Вспомогательные скрипты](#вспомогательные-скрипты)
- [Результаты: официальный клиент и endpoint](#результаты-официальный-клиент-и-endpoint)
- [Результаты: наш outbound и inbound](#результаты-наш-outbound-и-inbound)
- [Результаты: длинные и негативные сценарии](#результаты-длинные-и-негативные-сценарии)

---

## Запуск

Официальный клиент против официального endpoint:

```bash
lx-test/trusttunnel/stand.sh install     # скачать и проверить бинари в bin/ (gitignored)
lx-test/trusttunnel/stand.sh gen         # сертификат tt.test + конфиги в .stand/ (gitignored)
lx-test/trusttunnel/stand.sh up          # endpoint 127.0.0.1:24441 (TCP = h2, UDP = h3) + HTTP-origin 24443
lx-test/trusttunnel/stand.sh client-up   # официальный клиент, SOCKS5 на 127.0.0.1:24442
lx-test/trusttunnel/stand.sh check       # curl через клиента: trusttunnel-stand-ok и код 200 от example.com
lx-test/trusttunnel/stand.sh down        # остановить endpoint, origin и клиента
```

Наш sing-box; стенд собирает свой бинарь из рабочего дерева под `LX_TAGS`:

```bash
lx-test/trusttunnel/stand.sh build       # LX_TAGS (с with_trusttunnel) -> bin/sing-box (nice 15, -p 4)
lx-test/trusttunnel/stand.sh sb-out      # наш outbound trusttunnel, mixed на 127.0.0.1:24444
lx-test/trusttunnel/stand.sh check-out   # curl через него: приватный origin и example.com
lx-test/trusttunnel/stand.sh sb-in       # наш inbound trusttunnel 127.0.0.1:24445 (h2 + h3)
                                         # + официальный клиент (client-sb.toml), SOCKS5 на 24446
lx-test/trusttunnel/stand.sh check-in    # curl через официальный клиент в наш inbound
lx-test/trusttunnel/stand.sh sb-down     # остановить sb-out, sb-in и client-sb; down их не трогает
```

`stand.sh status` показывает, какие процессы живы, `stand.sh logs [N]` — хвосты логов.

## Параметры

Задаются переменными окружения.

| Переменная | По умолчанию | Что задаёт |
|---|---|---|
| `TT_PORT` | 24441 | порт официального endpoint |
| `TT_SOCKS_PORT` | 24442 | SOCKS5 официального клиента |
| `TT_HTTP_PORT` | 24443 | HTTP-origin |
| `TT_SNI` | `tt.test` | имя сертификата |
| `TT_USER` / `TT_PASS` | `lx` / `lx-stand-secret` | учётные данные |
| `TT_CLIENT_PROTO` | `http2` | `http2` или `http3` у официального клиента: перед `gen`, для `sb-in` — при запуске |
| `ENDPOINT_VER` / `CLIENT_VER` | `v1.1.0` / `v1.1.11` | версии официальных бинарей |
| `TT_SB_OUT_PORT` | 24444 | `mixed` перед нашим outbound |
| `TT_SB_IN_PORT` | 24445 | наш inbound |
| `TT_SB_SOCKS_PORT` | 24446 | SOCKS5 официального клиента к нашему inbound |
| `TT_OUT_TARGET` | `endpoint` | куда смотрит наш outbound: `endpoint` или `inbound` |
| `TT_OUT_QUIC` | 0 | `1` — наш outbound идёт по HTTP/3 |
| `TT_OUT_PASS` / `TT_CLIENT_PASS` | как `TT_PASS` | неверный пароль для негативных проверок |

Конфиги `sb-out.json`, `sb-in.json`, `client-sb.toml` и логи `sb-out.log`, `sb-in.log`,
`client-sb.log` стенд пишет в `.stand/` заново при каждом запуске.

## Роли

- **Наш outbound**, `sb-out`: `server: 127.0.0.1`, `server_port: 24441` (24445 при
  `TT_OUT_TARGET=inbound`), `tls.server_name: tt.test`, `tls.certificate_path: .stand/cert.pem`. Перед
  ним `mixed` на 24444. В маршруте действие `resolve` (`ipv4_only`), а DNS-сервер — UDP `1.1.1.1` с
  `detour` через сам outbound, поэтому `curl --socks5-hostname` проходит и UDP-путь (`_udp2`).
- **Наш inbound**, `sb-in`: `trusttunnel` на 127.0.0.1:24445, `network` оба (TCP = h2, UDP = h3), тот же
  сертификат и тот же пользователь, выход — `direct`. Официальный клиент к нему — `client-sb.toml`,
  копия `client.toml` с адресом 24445 и SOCKS5 на 24446.
- **Официальный endpoint** запущен с `allow_private_network_connections = true`, иначе loopback-origin
  получит 502 и `X-Warning: 301`.
- **Официальный клиент** открывает `_udp2` только на UDP ASSOCIATE (DNS-запрос через SOCKS5 UDP), а не
  на `curl --socks5-hostname`.

> ⚠️ Официальный клиент в режиме SOCKS5 не туннелирует loopback-назначения: `curl` к
> `127.0.0.1:24443` через него идёт мимо туннеля, и проверка origin в `check` туннель не доказывает.
> Обращайтесь к `http://localhost:24443/` через `--socks5-hostname`: домен уходит в `CONNECT`. Так
> делает `check-in`.

## Вспомогательные скрипты

- `relay.py <порт> <порт цели> [лог]` — счётный релей TCP и UDP на 127.0.0.1. Каждый переданный кусок
  он пишет в лог с временем: замена tcpdump, которому на macOS нужен root. `SIGUSR1` замораживает
  существующие потоки: данные дропаются, сокеты живы, как при истёкшем NAT-маппинге; новые соединения и
  новые UDP-порты ходят. `SIGUSR2` снимает заморозку.
- `udp_assoc.py <socks> <dest> <size> [таймаут]` — SOCKS5 UDP ASSOCIATE: одна датаграмма заданного
  размера и сверка эха. `udp_assoc.py --udp-echo <port>` — UDP-эхо-сервер.

## Результаты: официальный клиент и endpoint

Прогон 2026-10-15, endpoint 1.1.0, клиент 1.1.11.

- Обе проверки проходят по H2 и по H3 (`TT_CLIENT_PROTO=http3`).
- Заголовки официального клиента на macOS: `user-agent: Mac trusttunnel_client` на
  `CONNECT host:port`, `user-agent: Mac unknown` на `CONNECT _check`. Health check уходит сразу вслед
  за первым `CONNECT` соединения (событие «новое соединение», требование R6 в SPEC 133).
- Endpoint с `--logfile` при `-l debug` файл не наполняет; смотреть `client.log`.

## Результаты: наш outbound и inbound

Прогон 2026-10-15, sing-box `1.14.3-lx.1` с `with_trusttunnel`.

- Наш outbound → официальный endpoint, H2 и H3: оба `curl` проходят. DNS-запрос `example.com` уходит
  через `_udp2` (в логе `outbound packet connection to 1.1.1.1:53` у `tt-out`), SOCKS5 UDP ASSOCIATE
  через `mixed` тоже.
- Наш outbound → наш inbound, H2 и H3: то же.
- Официальный клиент → наш inbound, `http2` и `http3`: 200 на `CONNECT _check`, на `CONNECT host:port`
  и на `CONNECT _udp2` при SOCKS5 UDP ASSOCIATE; клиент шлёт в кадре адрес источника.
- Неверный пароль у нашего outbound: `trusttunnel: server responded 407 Proxy Authentication Required`
  как ошибка дозвона, H2 и H3, у endpoint и у нашего inbound.
- Неверный пароль у официального клиента: 407 и `proxy-authenticate`, клиент завершается. Наш inbound
  пишет `process connection from 127.0.0.1:…: authentication failed` без учётных данных.
- `CONNECT` на закрытый порт: endpoint и наш inbound дают `502 Bad Gateway: 300 - Connection failed for
  some reason` из дозвона.
- `curl -k https://127.0.0.1:24445/` получает `HTTP/2 404` с пустым телом и без `proxy-authenticate`;
  с `--http1.1` соединение закрыто.

## Результаты: длинные и негативные сценарии

Прогон 2026-10-16, пункты 4–6 раздела 6 SPEC 133 и пункты 3–7 раздела 6 SPEC 134.

- **Большой UDP-кадр**: эхо 9100 байт туда-обратно по H2 и H3, к endpoint и к нашему inbound, от нашего
  outbound и от официального клиента. Потолок ставит отправитель (`net.inet.udp.maxdgram` 9216 на
  macOS), не туннель.
- **Сессия, закрытая сервером**: второй endpoint с `client_listener_timeout_secs = 5`, пауза 10 с.
  Первый дозвон — 3 мс, сессия пересобрана до CONNECT, ошибок нет (H2 и H3). `urltest` через такой узел —
  `available`.
- **Обрыв NAT**, заморозка в `relay.py`: CONNECT на замороженной сессии упирается в бюджет 3,0 с, затем
  пересборка и 200 (H2 и H3).
- **Простой 600 с у нашего inbound**: outbound с `idle_timeout: "0"`, пауза 640 с. Inbound закрыл
  сессию, следующий дозвон — 7 мс, без ошибки (H2).
- **`detour` и `chain`**: `detour` через `socks` к соседнему sing-box (H2 — TCP, H3 — UDP ASSOCIATE);
  `chain` в обоих порядках, `["socks-hop", "tt-out"]` и `["tt-out", "socks-hop"]`.
- **Простой 2 мин** при живой сессии: релей не видел ни байта в обе стороны, H2 и H3, `health_check`
  включён и выключен. На 5-й минуте простоя сессия закрывается: по H2 — один TLS-alert в каждую
  сторону, по H3 — без пакетов, сокет закрывается без CONNECTION_CLOSE.
- **Молчащий поток по H3**: стенд нашёл дефект — QUIC `MaxIdleTimeout` был равен `idle_timeout`, и
  открытое молчащее TCP-соединение умирало через это окно, по H2 — нет. Исправлено: `MaxIdleTimeout` —
  600 с, окно применяет только `idleWatcher`; тест `IdleTeardown` ядра дополнен эхом после паузы.
- **`sniff` на inbound**: CONNECT на закрытый порт — 200 уже отправлен, дозвон упал, поток закрыт. `curl`
  получает ошибку за миллисекунды (наш outbound по H2 и H3, официальный клиент; клиент после этого
  работает дальше).
- **Официальный клиент с `upstream_protocol = "auto"`** против inbound с `network: tcp`: клиент пингует
  только `tcp://`, выбирает H2, работает.
- **Правило маршрута** `inbound: tt-in` + `ip_is_private: true` → `reject`: приватная цель отбита (наш
  outbound видит `502` / `X-Warning: 300`), интернет через тот же inbound работает.

Стенд не покрывает: живой сервер (пункт 7 раздела 6 SPEC 133), ICMP у клиента (у CLI 1.1.11 такой настройки
нет), простой 600 с по H3.
