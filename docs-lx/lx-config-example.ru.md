# sing-box-lx — все поля основных фич в одном конфиге

> 🌐 English version: **[lx-config-example.md](lx-config-example.md)**.

Один конфиг несёт все поля пяти фич: корневой блок `lx`, транспорт XHTTP, VLESS `encryption`,
endpoint AmneziaWG 2.0 / 3.x с ключами маскировки `id`/`ip`/`ib` и режим `balancer` у `urltest`.
В каждом комментарии — значение по умолчанию и допустимые значения. Это справочник для тех, кто
пишет генератор конфига.

> ⚠️ Как есть этот конфиг ядро не загрузит: вместо ключей и адресов стоят заглушки. Ключи
> `id`/`ip`/`ib` закомментированы: с написанным вручную `i1` они взаимоисключающие. Для рабочей
> настройки скопируйте нужный блок и прочитайте его документ.

## Оглавление

- [Где читать о каждом поле](#где-читать-о-каждом-поле)
- [Весь конфиг](#весь-конфиг)

---

## Где читать о каждом поле

У остальных фич свои примеры: [MASQUE](lx-config.ru.md#4-masque--cloudflare-warp),
[группа DNS-серверов](lx-config.ru.md#5-группа-dns-серверов), [`chain`](lx-chain.ru.md), [`impair`](lx-impair.ru.md),
[TrustTunnel](protocols-transports.ru.md#6-trusttunnel-outbound-и-inbound),
[`failover` и `tolerance: false`](lx-urltest.ru.md). Блок `lx` описан в
[lx-block.ru.md](lx-block.ru.md), его ключи сна — в [lx-energy.ru.md](lx-energy.ru.md). Знак § в
комментариях — раздел [lx-config.ru.md](lx-config.ru.md); оттуда ссылки ведут в документы фич с
семантикой, ошибками и ограничениями каждого поля.

## Весь конфиг

```jsonc
{
  // ─────────────────────────────────────────────────────────────────────────
  // Корневой блок `lx` (§13) — глобальные ручки форка по подсистемам.
  // lx.wg.idle действует только с build-тегом with_lx_idle_suspend (мобильный AAR);
  // десктопный бинарь пишет одно предупреждение и игнорирует его. Остальное работает в любой сборке.
  // ─────────────────────────────────────────────────────────────────────────
  "lx": {
    "wg": {
      "idle": {                                 // только сборки с with_lx_idle_suspend
        "suspend": "30s",                       // по умолчанию: выкл. Endpoint вне дерева маршрутизации → Down после простоя
        "suspend_reachable": "5m",              // по умолчанию: выкл. То же для endpoint'ов в дереве; >= suspend, требует его
        "teardown": "10m",                      // по умолчанию: = suspend_reachable. Сон до полной разборки; "0" = никогда
        "lazy_build": true,                     // по умолчанию: false. Сборка устройства при первом дозвоне
        "build_max": 4,                         // по умолчанию: 0 (без потолка). Не больше N собранных устройств
        "build_overflow": "wait"                // по умолчанию: wait. wait | build
      },
      "buffers": {                              // любая сборка, туннель без detour
        "send_by_mtu": false,                   // по умолчанию: false = алгоритм апстрима. true = одиночный пакет читается в буфер по MTU
        "receive_copy": "memory"                // по умолчанию: memory. auto (как в апстриме) | memory | speed
      },
      "connected_socket": true                  // по умолчанию: false. Подключённый сокет туннеля в режиме одного пира; Linux и Android
    },
    "masque": {
      "idle_timeout": "5m",                     // по умолчанию: выкл. Срок простоя, после которого засыпают туннели всех masque-client
      "path_probe": {                           // по умолчанию: пробы нет. После подъёма по HTTP/3 проверяет, проходят ли пакеты полного размера; нет — HTTP/2
        "enabled": true,                        // по умолчанию: true. false = без пробы у узлов без своего path_probe
        "targets": ["172.16.0.1", "2606:4700:4700::1111"] // по умолчанию: нет = пробы нет. До 8 IP-адресов, которые отвечают на пинг через туннель
      }
    },
    "trusttunnel": {
      "idle_timeout": "5m"                      // по умолчанию: 5m. Глобальное окно простоя trusttunnel-узлов без своего ключа; выключается только "0" в узле
    },
    "detour": {                                 // по умолчанию: true (нет ключа = true) = clamp + все фильтры strip; false = поведение апстрима (§13)
      "mtu_align": "clamp",                     // по умолчанию: clamp. off | fill | clamp
      "strip": {                                // по умолчанию: каталог. true | false | {"filters": …}
        "filters": {                            // объект заменяет каталог: не названный фильтр выключен
          "tls": { "fragment": true, "spoof": true, "kernel": true, "engine": true }
        }
      },
      "except_outbounds": []                    // по умолчанию: нет. Теги, которые не выравниваются и не фильтруются; неизвестный тег — ошибка загрузки
    },
    "sniff_guard": {                            // по умолчанию: нет блока = поведение апстрима. Защита рукопожатия от перенаправления по SNI на релее или роутере (§13)
      "nodes": {
        "sni_mismatch": true,                   // по умолчанию: true — только узлы, у которых SNI не совпадает с server. false — фильтра нет
        "outbound_type": ["vless", "masque-client"] // по умолчанию: фильтра нет. Список типов или false; true, [] и неизвестный тип — ошибка загрузки
      },
      "detour_type": {                          // по умолчанию: {"direct": "clean", "ssh": "clean", "socks": "clean", "*": "suspect"}
        "direct": "clean",                      //   тип носителя → never | clean | suspect; "*" — остальные типы; группы ключами нельзя
        "*": "suspect"
      },
      "override": false,                        // по умолчанию: false. true — блок сильнее узлового fragment
      "tls": {
        "method": "record_fragment",            // по умолчанию: off. record_fragment | fragment | delay | off
        "delay": "300ms",                       // по умолчанию: 300ms. Пауза метода delay; > 0
        "persist": true,                        // по умолчанию: false. Лейблы релеев в experimental.cache_file
        "detour_type": { "ssh": "suspect" }     // по умолчанию: общая карта. Перекрытие для TLS
      },
      "quic": {
        "method": "decoy_first_byte",           // по умолчанию: off. decoy_first_byte | delay | off
        "delay": "300ms",                       // по умолчанию: 300ms
        "persist": true,                        // по умолчанию: false
        "detour_type": { "socks": "never" }     // по умолчанию: общая карта. Перекрытие для QUIC
      }
    },
    "impair_profiles": {                        // по умолчанию: нет. Именованные шаблоны линии для outbound'ов impair (§15)
      "metro": { "link_params": { "profile": "lte-walk", "loss": "3%" } }
    },
    "fast_fail": {                              // по умолчанию: выкл. true | false | объект; не названный ключ берёт своё умолчание (§13)
      "auto": { "ip_version": true, "allowed_ips": true, "network": true }, // по умолчанию: true. true | false | объект
      "ipv6_probe": {                           // по умолчанию: true. true | false | объект
        "exclude": ["wireguard", "openvpn-client", "openconnect", "masque-client"], // по умолчанию: эти четыре. Типы узлов, которые не проверяются пробой
        "addresses": ["2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1", "1.1.1.1", "8.8.8.8", "223.5.5.5"], // по умолчанию: эти шесть. Порт 443
        "ttl": "30m",                           // по умолчанию: 30m. Возраст отметки, после которого трафик запускает новую пробу
        "timeout": "5s"                         // по умолчанию: 5s. Сколько проба ждёт ответов
      }
    }
  },

  // sniff_guard.*.persist: true без включённого cache_file — ошибка загрузки.
  "experimental": { "cache_file": { "enabled": true } },

  "endpoints": [
    // ─────────────────────────────────────────────────────────────────────────
    // Endpoint AmneziaWG 2.0 / 3.x (§2) — wireguard endpoint с обфускацией.
    // Требует build-тег with_awg. Все AWG-поля в корне endpoint'а
    // (ни одного на peer), повторяя секцию [Interface] файла awg-quick .conf.
    // ─────────────────────────────────────────────────────────────────────────
    {
      "type": "wireguard",
      "tag": "awg-out",
      "system": false,
      "mtu": 1280,                              // ниже обычного WG из-за s4; ядро ставит 1280 по умолчанию, если задан s4
      "address": ["10.0.0.2/32"],
      "private_key": "<client-private-key-base64>",

      // ── junk-пакеты перед handshake ──
      "jc": 10,                                 // по умолчанию: 0 (не задано). Количество junk-пакетов
      "jmin": 50,                               // по умолчанию: 0. Мин. размер каждого junk-пакета
      "jmax": 100,                              // по умолчанию: 0. Макс. размер каждого junk-пакета, >= jmin; держите ниже path MTU

      // ── junk перед каждым типом сообщения; должен совпадать с сервером ──
      "s1": 20,                                 // по умолчанию: 0. Байт перед первым сообщением рукопожатия
      "s2": 20,                                 // по умолчанию: 0. Байт перед ответом на рукопожатие
      "s3": 60,                                 // по умолчанию: 0. Байт перед cookie reply (AWG 2.0)
      "s4": 60,                                 // по умолчанию: 0. Байт перед каждым data-пакетом (AWG 2.0); уменьшает доступный MTU

      // ── magic headers: одно uint32 (AWG 1.x) ЛИБО диапазон "min-max" (AWG 2.0) ──
      // должны совпадать с сервером; диапазоны не пересекаются; 0 / "" = не задано (считается за 1/2/3/4, как в WireGuard)
      "h1": 1234567890,                         // или "43613244-384550127"   — WG-сообщение тип 1
      "h2": 1234567891,                         // или "826869626-2105069164" — тип 2
      "h3": 1234567892,                         // или "2124774725-2141151992" — тип 3
      "h4": 1234567893,                         // или "2144594503-2146278491" — тип 4

      // ── CPS-приманки i1..i5 (регистрозависимы; шлются по порядку до рукопожатия) ──
      // теги: <b 0xHEX> байты, <t> таймстамп, <r N> случайные байты,
      //       <rc N> случайные символы, <rd N> случайные цифры.
      // i1 и ключи id/ip/ib ниже взаимоисключающие.
      "i1": "<b 0x000100002112a442><r 12>",     // по умолчанию: "". CPS-пакет 1
      "i2": "<b 0x010100002112a442><r 12>",     // по умолчанию: "". CPS-пакет 2
      "i3": "<r 24>",                            // по умолчанию: "". CPS-пакет 3
      "i4": "",                                  // по умолчанию: "". CPS-пакет 4
      "i5": "",                                  // по умолчанию: "". CPS-пакет 5

      // ── ключи маскировки id/ip/ib (§2) — ядро собирает по ним i1.
      //    С явным i1 выше конфиг не загрузится, поэтому здесь они закомментированы. ──
      // "id": "www.google.com",                // по умолчанию: "". Домен маскировки (SNI/QNAME/SIP-host). Обязателен для ip=quic
      // "ip": "quic",                          // по умолчанию: "". quic | dns | stun | sip
      // "ib": "chrome",                        // по умолчанию: "". chrome | chrome-full | firefox | curl. Имеет смысл только с ip=quic

      // ── AmneziaWG 3.x (контейнер amnezia-awg2, protocol_version 3.x) ──
      // header_protection_key обязан совпадать с сервером; при нём
      // каждый s1..s4 должен быть >= 12 (в паддинге лежит nonce шифра заголовка).
      "header_protection_key": "<base64-32-bytes>", // по умолчанию: "" (выкл). Вывод `awg genkey`; маскирует тип/receiver/счётчик каждого пакета
      "content_padding_addition": "10-100",     // по умолчанию: "" (выкл). int | "min-max" доп. паддинг внутри каждого data-пакета
      "rekey_after_time": "100-120",            // по умолчанию: "" (WireGuard 120 с). int | "min-max" секунд
      "rekey_timeout": "3-7",                   // по умолчанию: "" (WireGuard 5 с)
      "reject_after_time": "150-180",           // по умолчанию: "" (WireGuard 180 с)
      "keepalive_timeout": "5-15",              // по умолчанию: "" (WireGuard 10 с)
      "max_handshake_attempts": "15-20",        // по умолчанию: "" (WireGuard 18)
      "random_trailers": true,                  // по умолчанию: false. Хвост случайной длины у каждого handshake-сообщения / внутри data-пакетов
      "disable_cookies": true,                  // по умолчанию: false. Никогда не слать и не требовать cookie reply

      "peers": [
        {
          "address": "server.example.com",
          "port": 51821,
          "public_key": "<server-public-key-base64>",
          "pre_shared_key": "<preshared-key-base64>",
          "allowed_ips": ["0.0.0.0/0", "::/0"],
          "persistent_keepalive_interval": "25-35" // число (WireGuard) или "min-max" секунд (AWG 3.x)
        }
      ]
    }
  ],

  "outbounds": [
    // ─────────────────────────────────────────────────────────────────────────
    // XHTTP-транспорт (§1) — крепится к VLESS / VMess / Trojan outbound.
    // Требует build-тег with_xhttp.
    // ─────────────────────────────────────────────────────────────────────────
    {
      "type": "vless",
      "tag": "xhttp-out",
      "server": "example.com",
      "server_port": 443,
      "uuid": "00000000-0000-0000-0000-000000000000",
      "encryption": "",                         // по умолчанию: "" (выкл). PQ-слой VLESS (§6):
                                                //   "mlkem768x25519plus.<native|xorpub|random>.<0rtt|1rtt>….<ключ>"
      "tls": {
        "enabled": true,
        "server_name": "example.com",
                                                // "alpn" выбирает версию HTTP у XHTTP без Reality: нет ключа = HTTP/2,
                                                //   ["h3"] = HTTP/3, ["http/1.1"] = HTTP/1.1; Reality — всегда HTTP/2
        "utls": { "enabled": true, "fingerprint": "chrome" },
        "reality": {
          "enabled": true, "public_key": "<reality-public-key-base64>", "short_id": "0123abcd",
          "key_share": ""                       // по умолчанию: "" (как несёт отпечаток). §7:
                                                //   "classical" = вырезать X25519MLKEM768 (только Xray < v26.9.8)
                                                //   "hybrid"    = требовать его (ошибка на edge/ios/…)
                                                // "client_version": "0.0.1" — только для сервера с другими
                                                //   границами minClientVer/maxClientVer; без поля = "26.3.27" (§7)
        }
      },
      "transport": {
        "type": "xhttp",                        // селектор — должно быть "xhttp"

        // ── базовые (v1) ──
        "mode": "auto",                         // auto | packet-up | stream-up | stream-one.
                                                //   auto → stream-one на Reality, иначе packet-up
        "host": "example.com",                  // по умолчанию: TLS SNI / сервер. Переопределяет заголовок Host
        "path": "/xhttp",                       // по умолчанию: "" (корень). Session id / seq дописываются сегментами пути
        "headers": { "X-Foo": "bar" },          // по умолчанию: нет. Доп. заголовки на каждый запрос
        "x_padding_bytes": "100-1000",          // по умолчанию: "100-1000". "min-max" или "n" (строка) — длина паддинга
        "no_grpc_header": false,                // по умолчанию: false. Не слать Content-Type: application/grpc в stream-one/stream-up

        // ── переиспользование соединений. Значения по умолчанию действуют, когда блока нет или он пуст;
        //    если задан хоть один ключ, пропущенный диапазон значит «без предела» ──
        "xmux": {
          "max_connections": "3-3",             // по умолчанию: "3-3". Соединений в пуле; несовместим с max_concurrency
          "max_concurrency": "",                // по умолчанию: не задан. Потоков на соединение; несовместим с max_connections
          "c_max_reuse_times": "",              // по умолчанию: без предела. Сколько потоков обслуживает соединение до замены
          "h_max_request_times": "600-900",     // по умолчанию: "600-900". HTTP-запросов на соединение
          "h_max_reusable_secs": "1800-3000",   // по умолчанию: "1800-3000". Сколько секунд соединение переиспользуется
          "h_keep_alive_period": 0              // по умолчанию: 0 (45 с на HTTP/2, 10 с на HTTP/3). Секунд между ping; отрицательное = выкл
        },

        // ── размещение session / seq (v2) ──
        "session_placement": "path",            // по умолчанию: path. path | query | header | cookie
        "session_key": "",                      // по умолчанию: X-Session (header) / x_session (query|cookie); для path не нужен
        "seq_placement": "path",                // по умолчанию: path. path | query | header | cookie (packet-up)
        "seq_key": "",                          // по умолчанию: X-Seq (header) / x_seq (query|cookie); для path не нужен
        "session_table": "",                    // по умолчанию: не задан (id = UUID с дефисами). Имя алфавита или свой ASCII-набор
        "session_length": "",                   // по умолчанию: не задан. "min-max" или "n"; задаётся вместе с session_table

        // ── размещение uplink-данных (v2, packet-up) ──
        "uplink_data_placement": "auto",        // по умолчанию: auto (== body). body | auto | header | cookie.
                                                //   header/cookie допустимы только в packet-up
        "uplink_data_key": "",                  // по умолчанию: X-Data (header) / x_data (cookie); "" для body
        "uplink_chunk_size": "",                // по умолчанию: cookie 2048-3072 / header 3000-4000 / иначе = sc_max_each_post_bytes.
                                                //   "min-max" в base64-символах, min не ниже 64
        "uplink_http_method": "POST",           // по умолчанию: POST. Приводится к верхнему регистру. GET только в packet-up

        // ── обфускация X-Padding (v2) — ключи ниже действуют только с x_padding_obfs_mode: true ──
        "x_padding_obfs_mode": false,           // по умолчанию: false. Главный переключатель. false → legacy x_padding в Referer
        "x_padding_placement": "queryInHeader", // по умолчанию: queryInHeader. cookie | header | query | queryInHeader
        "x_padding_key": "x_padding",           // по умолчанию: x_padding. Имя cookie/query-параметра
        "x_padding_header": "X-Padding",         // по умолчанию: X-Padding. Имя заголовка (placement header / queryInHeader)
        "x_padding_method": "repeat-x",         // по умолчанию: repeat-x. repeat-x ('X'*N) | tokenish (base62, длина под HPACK)

        // ── тюнинг packet-up (v2) ──
        "sc_max_each_post_bytes": "1000000-1000000", // по умолчанию: "1000000-1000000". Порог дробления POST ("min-max")
        "sc_min_posts_interval_ms": "30-30",    // по умолчанию: "30-30". Пауза между POST, мс ("min-max")

        // ── принимаются и клиентом игнорируются, для совместимости со ссылками Xray ──
        "sc_max_concurrent_posts": 0,           // игнорируется — legacy-ключ Xray
        "server_max_header_bytes": 0,           // игнорируется — только сервер (http.Server.MaxHeaderBytes)
        "no_sse_header": false,                 // игнорируется — только сервер (SSE Content-Type на downlink)
        "sc_max_buffered_posts": 0,             // игнорируется — только сервер (глубина буфера переупорядочивания upload)
        "sc_stream_up_server_secs": ""          // игнорируется — только сервер (интервал keepalive на stream-up)
      }
    },

    // ─────────────────────────────────────────────────────────────────────────
    // urltest в режиме balancer (§3). Работает в любой сборке;
    // клиентский метод GetPool требует with_lx_command.
    // ─────────────────────────────────────────────────────────────────────────
    {
      "type": "urltest",
      "tag": "auto",
      "outbounds": ["xhttp-out", "awg-out"],
      "url": "https://www.gstatic.com/generate_204",
      "interval": "15m",
      "mode": "balancer",                       // по умолчанию: fastest. fastest | balancer | failover
      "balancer": {                             // допустим только с mode: balancer
        "pool": 3,                              // по умолчанию: 3. 0/отсутствие → 3; эффективный = min(pool, #outbounds)
        "pool_tolerance": 0,                    // по умолчанию: 0 (мс). 0 = первые живые узлы; > 0 = самые быстрые, узел медленнее этого порога заменяется; <= 15000
        // по умолчанию: значение ниже. Компоненты:
        //   process, domain, base_domain, source_ip, dest_ip, dest_port; A|B = первый непустой.
        //   ["none"] выключает sticky; пустой [] значит «по умолчанию»
        "sticky_hash": ["process|source_ip", "base_domain|process|dest_ip"]
      }
    }
  ]
}
```
