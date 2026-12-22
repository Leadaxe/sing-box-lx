# SPEC 021 — MASQUE outbound (CONNECT-IP over HTTP/3 + HTTP/2), профиль Cloudflare WARP

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — клиентский outbound CONNECT-IP |
| Статус | C (complete) — h3/h2 работают на живом Cloudflare WARP (device-verified 2026-07-02, `warp=on` на обоих); все три lifecycle-режима device-verified. **Ф4 сделана 2026-08-12** (h2-TLS на общий `common/tls` + `fragment`/`record_fragment`), проверена на живом WARP через сломанное detour-плечо — см. [TEST_PLAN.md](TEST_PLAN.ru.md) §Ф4. Авто-включение фрагментации при detour — [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) |
| Ветка | `lx-spec021-masque` |
| Тег типа | `masque` (`C.TypeMASQUE`) |
| Build-tag | `with_quic` (userspace-стеку на линии 1.15 своего тега не нужно) |

> **Линия 1.15:** outbound `masque` там удалён с 2026-12-21, конфиг с `type: masque` не загружается; WARP задаётся на апстримном endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) §13). Эта спека описывает линию 1.14; места про линию 1.15 в ней — об outbound'е, каким он был там с 2026-11-26 до удаления.

Пройден аудит-проход (24 находки): исправлены баги корректности (reconnect, blackhole
на битом пакете, ICMP-снимок, h2-потолки), добавлен idle-suspend с самовосстановлением
туннеля (stateless idle), убраны per-packet аллокации в горячем пути.

---

## Зачем

Нужен outbound, умеющий подключаться к **Cloudflare WARP по MASQUE**. MASQUE у Cloudflare — это
**CONNECT-IP (RFC 9484)**, а НЕ CONNECT-UDP (RFC 9298): туннелируются целые IP-пакеты, не UDP-датаграммы.
Сервер отдаёт нам поток IP-пакетов, поверх которого мы поднимаем userspace-стек (как WireGuard-endpoint)
и раздаём приложениям через `DialContext`/`ListenPacket`.

Референс — реализация mihomo (`transport/masque`, `adapter/outbound/masque.go`, ветка `Alpha`), которая
в свою очередь порт от `Diniboy1123/usque` + `connect-ip-go`. **Портируем логику**, адаптируя импорты на
наш форк (`sagernet/quic-go/http3`, наш userspace-стек — см. §Стек), НЕ тянем чужой WARP-заточенный
`connect-ip-go` в go.mod — вкапываем его в `transport/masque/` как lx-owned код.

Это отвечает на давний запрос апстрима — [SagerNet/sing-box#4000](https://github.com/SagerNet/sing-box/issues/4000)
(«MASQUE по образцу WireGuard endpoint»).

## Не путать

- НЕ RFC 9298 (CONNECT-UDP). Здесь **CONNECT-IP** (RFC 9484), IP-пакеты.
- `transport/wireguard/masque_awg.go` — ЭТО ДРУГОЕ (SPEC 009, AWG-обфускация I1 «masquerade»).
  Случайное совпадение имени. К этому спеку отношения не имеет.

---

## Дизайн-решения (закрыты с заказчиком)

1. **Один outbound `type: masque`**, режим переключается полем `profile`, а не отдельными протоколами
   (паттерн `tuic.udp_relay_mode`). Значения: `cloudflare` (дефолт, цель) | `standard` (чистый RFC 9484, задел).
2. **Транспорты в v1: `h3` И `h2` сразу.** `h3` = CONNECT-IP over QUIC (основной путь WARP);
   `h2` = CONNECT-IP over HTTP/2 (для сетей, где режут QUIC/UDP). `h3-l4proxy` — НЕ в scope v1 (см. §Не в scope).
3. **`connect-ip-go` вкопировать** в `transport/masque/` (lx-owned, ~500 строк), не внешней зависимостью.
4. **Регистрация в WARP — вне ядра.** Клиент ПРИНИМАЕТ готовый ключевой материал из конфига
   (`private_key`/`public_key`/`ip`/`ipv6`). Регистрацию устройства (генерация ECDSA, WARP API) делает
   вызывающая сторона (Dart/LxBox). См. §Ключевой материал.
5. **userspace-стек — переиспользуем готовое stack-устройство ядра** (на линии 1.15 апстримный
   `transport/device`, на 1.14 `transport/wireguard.stackDevice`), НЕ тянем `sing-wireguard` как mihomo (см. §Стек).

---

## Конфиг

```jsonc
{
  "type": "masque",
  "tag": "warp",

  "server": "162.159.198.1",       // WARP endpoint IP (или host)
  "server_port": 443,

  "profile": "cloudflare",         // "cloudflare" (дефолт) | "standard"
  "network": "h3",                 // "h3" (дефолт) | "h2"

  // --- ключевой материал (обязателен для cloudflare) ---
  "private_key": "<base64>",       // x509 EC private key (DER), ParseECPrivateKey
  "public_key":  "<base64>",       // PKIX public key (DER) endpoint'а, ParsePKIXPublicKey → *ecdsa.PublicKey
  "ip":   "172.16.0.2/32",         // локальный IPv4 внутри туннеля (/32 если без маски)
  "ipv6": "2606:4700:110:...::/128",

  // --- опционально ---
  "uri": "https://cloudflareaccess.com",   // CONNECT-IP URI-шаблон; дефолт зависит от profile
  "sni": "",                        // дефолт: www.cloudflare.com (см. §SNI эндпоинта режется DPI)
  "mtu": 1280,                      // дефолт 1280 (на h2 макс. 16000)
  "skip_cert_verify": false,        // отключить pinning на public_key (debug)
  "idle_timeout": "5m",             // suspend туннеля после простоя; ""/0/отриц. = выкл (дефолт с lx.31), включает только положительное
  "keep_alive_period": "30s",       // QUIC keepalive (h3); "" = 30s, отрицательное = выкл

  // --- фрагментация ClientHello (h2; см. §TLS-слой) ---
  "record_fragment": false,          // резать TLS-запись ClientHello (лечит PMTU-дыру под detour)
  "fragment": false,                 // packet-split по границам SNI (медленнее record_fragment)
  "fragment_fallback_delay": ""      // пауза между кусками, когда ACK-сигнал недоступен

  // стандартные:
  "network_list": ["tcp","udp"],    // L4-протоколы (НЕ транспорт — это `network`)
  ...DialerOptions
}
```

> ⚠️ **`network` ≠ tcp/udp.** У masque-outbound `network` выбирает **ТРАНСПОРТ** (`h3`/`h2`),
> а список L4-протоколов — это `network_list`. Это обратно всем остальным outbound'ам,
> где `network` = `["tcp","udp"]`. Ошибочный `"network": "tcp"` → fail-fast «invalid network».
>
> Приведение к стандарту (вложенный `tls: {…}`, `transport` вместо `network`, алиасы на
> старые имена) — [SPEC 062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062). Схема здесь
> описывает **текущее** состояние.

### Поля

| Поле | Тип | Дефолт | Профиль | Смысл |
|---|---|---|---|---|
| `profile` | string | `cloudflare` | — | набор поведения (см. §Профили) |
| `network` | string | `h3` | оба | **транспорт**: `h3` = QUIC, `h2` = HTTP/2 |
| `private_key` | string(b64) | — | cloudflare (обяз.) | EC private key, DER → `x509.ParseECPrivateKey` |
| `public_key` | string(b64) | — | cloudflare (обяз.) | endpoint PKIX pubkey, `x509.ParsePKIXPublicKey` |
| `ip` | string(CIDR) | — | обяз. (хотя бы один из ip/ipv6) | локальный IPv4 туннеля |
| `ipv6` | string(CIDR) | — | обяз. (хотя бы один) | локальный IPv6 туннеля |
| `uri` | string | по профилю | оба | CONNECT-IP URI-шаблон |
| `sni` | string | по профилю | оба | TLS SNI (для WARP != endpoint host) |
| `mtu` | int | 1280 | оба | MTU userspace-стека (h2: ≤ 16000) |
| `skip_cert_verify` | bool | false | cloudflare | отключить pubkey-pinning |
| `idle_timeout` | duration | выкл | оба | suspend туннеля после простоя; включает только положительное; ""/0/отриц. = выкл (дефолт с lx.31, ранее 5m) |
| `keep_alive_period` | duration | `30s` | h3 | QUIC keepalive; отриц. = выкл |
| `network_list` | list | оба tcp+udp | оба | L4-протоколы через туннель |
| `record_fragment` | bool | false | h2 | резать TLS-запись ClientHello — лечит PMTU-дыру под detour (§TLS-слой) |
| `fragment` | bool | false | h2 | packet-split по границам SNI (нужен ACK-wait; медленнее) |
| `fragment_fallback_delay` | duration | `C.TLSFragmentFallbackDelay` | h2 | пауза между кусками, когда ACK-сигнал недоступен (случай detour) |

> Имена и семантика — как в `OutboundTLSOptions` (общий TLS-слой), чтобы masque не заводил
> собственный диалект. Дефолт `false`; автоматическое включение под `detour` — предмет
> [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), общий для всех TLS-outbound'ов.

**Валидация fail-fast при старте:**
- `profile == cloudflare`: `private_key`, `public_key` обязательны и парсятся (иначе ошибка конфига).
- Хотя бы одно из `ip`/`ipv6` задано и парсится в CIDR.
- `network ∈ {h3, h2}`.
- `network == h2` → `mtu ≤ 16000` (один IP-пакет = один HTTP/2 DATA-фрейм).
- `network == h2` + `profile == standard` → пока ошибка «not implemented» (h2 в v1 только для cloudflare,
  т.к. capsule-over-h2 завязан на cf-поведение; RFC-h2 — задел). Делать его не будем по решению
  владельца 2026-12-11: HTTP/2 для стандартного CONNECT-IP закроет апстримная реализация MASQUE на линии 1.15.

---

## Профили (что переключает `profile`)

Профиль влияет ТОЛЬКО на 4 точки; всё остальное (QUIC/http3, capsule/datagram, стек, насосы) — общее.

| Точка | `cloudflare` | `standard` (RFC 9484) |
|---|---|---|
| `:protocol` (Extended CONNECT) | `cf-connect-ip` | `connect-ip` |
| Extended CONNECT settings | **игнорировать** отсутствие (`ignoreExtendedConnect=true`) — WARP их не шлёт (нарушает RFC) | требовать `EnableExtendedConnect` |
| Доп. заголовки | h3: `User-Agent: ""`; h2: `cf-connect-proto: cf-connect-ip`, `pq-enabled: false` | нет |
| TLS-проверка | pinning на `public_key` (ECDSA equal), `InsecureSkipVerify` + `VerifyConnection` | обычная цепочка по `sni` |
| дефолт `uri` | `https://cloudflareaccess.com` | нет дефолта (обязателен) |
| дефолт `sni` | `www.cloudflare.com` — **не** имя эндпоинта, оно режется по SNI (§SNI эндпоинта режется DPI) | = server host |

В коде — одна структура `profile` с полями/функциями, выбирается в `NewOutbound` по `options.Profile`.

---

## TLS-слой (h2) и фрагментация ClientHello

### Почему отдельный раздел

MASQUE — **единственный** протокол форка, который ведёт TLS мимо `common/tls`: в
[`connectH2`](https://github.com/Leadaxe/sing-box-lx/blob/lx/protocol/masque/outbound.go) стоит голый `crypto/tls.Client`, потому что
профилю `cloudflare` нужен pinning по ECDSA-ключу endpoint'а, которого в общем слое нет.
Побочный эффект: masque не получает НИЧЕГО из общего TLS-слоя — в том числе
`fragment` / `record_fragment` (`common/tls/std_client.go` применяет их через `tf.NewConn`).

Это не косметика: без фрагментации связка `masque(h2) + detour` не поднимается на части
VLESS-узлов (см. §PMTU black hole).

### PMTU black hole под detour (корневая причина)

Когда masque идёт через `detour`, нижнее плечо (VLESS/trojan/…) пересылает наш ClientHello
**от своего имени**. Если PMTU на участке «detour-сервер → MASQUE-endpoint» ниже размера
ClientHello, а ICMP `Fragmentation Needed` до нас не доходит — пакет теряется молча.
Наружу это выглядит как `tls handshake: EOF` через 12–17 с; причина по сообщению не
восстанавливается.

Измерено на живом WARP-endpoint через реальные VLESS-узлы:

| ClientHello | FI / SE узлы | GB / FR узлы |
|---|---|---|
| 1488 B | OK | OK |
| 1502 B и выше | **висит → EOF** | OK |

Порог ≈1490 B — свойство **пути за чужим сервером**, не протокола и не SNI. Длина `sni`
влияет лишь потому, что сдвигает размер ClientHello через порог.

**Ограничители, которые сюда НЕ достают** (проверено):
- `mtu` masque-outbound — режет IP-пакеты **внутри** уже поднятого туннеля; ClientHello
  происходит ДО существования туннеля.
- `tun.mtu` — ограничивает вход из TUN; ClientHello рождается в outbound после роутинга и
  через TUN не проходит.
- route-action `tls_fragment` — применяется в `route/conn.go` к соединениям, идущим через
  маршрутизатор; внутренний dial masque→detour туда не попадает.

Единственный работающий рычаг на нашей стороне — фрагментация первой TLS-записи.

### Что нужно (и чего НЕ нужно) фрагментировать

Фрагментация нужна **только на хендшейке**. После него masque не создаёт записей выше порога
by design: `h2IpConn.WritePacket` вызывается tx-насосом по ОДНОМУ IP-пакету (каждый ≤ `mtu`,
дефолт 1280) → один `WriteData` → одна TLS-запись ≈1300 B. Подтверждено сквозной загрузкой
5 МБ через `masque + detour` (5000 пакетов, ни одного застревания).

Поэтому поведение `tf.NewConn` — резать только первую запись с SNI — ровно то, что требуется;
постоянного налога на трафик нет.

---

## SNI эндпоинта режется DPI (h3)

### Правило

Имя `consumer-masque.cloudflareclient.com` — собственное имя MASQUE-эндпоинта — **режется
по SNI**. Отправили его в ClientHello → QUIC, mTLS и SETTINGS проходят, а на CONNECT-IP
не приходит ничего: 30 с тишины и idle-таймаут. Любое другое имя работает.

Замерено 2026-08-12, порт 443, один и тот же endpoint и ключи:

| SNI | h3 |
|---|---|
| `yandex.ru`, `www.google.com`, `www.apple.com`, `cdn.jsdelivr.net`, `rutube.ru`, `www.cloudflare.com` | ✅ все `warp=on` |
| **`consumer-masque.cloudflareclient.com`** | ❌ **FAIL** |

Порт роли не играет — матрица 2×2 (порты 443/500 × SNI `yandex.ru`/дефолт) даёт ровно две
рабочие клетки, и обе с подменённым именем.

**Воспроизведено на двух независимых аплинках** — домашний провайдер и мобильный оператор
(другой AS, другой IP). На мобильном канале QUIC полностью исправен (google, cloudflare и
сам WARP-эндпоинт отдают сертификаты, UDP 20/20 ко всем 4 MASQUE-IP) — и всё равно только
это имя не проходит. Значит фильтр по имени, а не блокировка протокола, адреса или порта.

Эндпоинт при этом обслуживает туннель **под любым именем**: аутентификация идёт по
pinning'у публичного ключа (§Профили), SNI в ней не участвует вовсе.

### Почему это долго выглядело как «h3 сломан»

`h2`-узлы в реальных конфигах обычно несут подменённый `sni` (LxBox ротирует пул), а
`h3`-узлы поле часто опускали — и код подставлял `profile.DefaultSNI`, то есть ровно
вырезаемое имя. Наружу это читалось как «h2 работает, h3 нет», хотя различие было
не в транспорте, а в SNI.

### Что сделано

`ProfileCloudflare().DefaultSNI` = **`CloudflareDefaultSNI` (`www.cloudflare.com`)**, а не
имя эндпоинта. Обычное Cloudflare-имя: трафик выглядит как рядовой CDN-запрос, сторонних
доменов не требуется. Константа `CloudflareConnectSNI` сохранена как справочная — она
документирует настоящее имя эндпоинта и служит негативным эталоном в тесте.

Проверено на живом WARP (4 прогона на вариант):

| конфиг | до правки | после |
|---|---|---|
| без `sni` (дефолт профиля) | ❌ FAIL | ✅ **4/4 `warp=on`** |
| `sni: www.cloudflare.com` | ✅ | ✅ 4/4 |
| `sni: yandex.ru` | ✅ | ✅ 4/4 |

Явный `sni` в конфиге по-прежнему сильнее дефолта — LxBox продолжает ротировать свой
`sni_pool`.

### Диагностика: почему сообщение отдельное

Дефолтная обёртка выдавала

```
masque: dial connect-ip: read response: http3: parsing frame failed: timeout: no recent network activity
```

— это читается как ошибка разбора фрейма, хотя фактическая находка в том, что **пир
промолчал**. Поэтому idle-таймаут на этом шаге репортится своим текстом:

```
masque: h3 tunnel to <endpoint> failed: masque: CONNECT-IP timed out: read response: http3: parsing frame failed: timeout: no recent network activity
```

Решения (owner, 2026-08-12):
- текст — `masque: CONNECT-IP timed out`, **без** пояснения в скобках (то, что QUIC уже
  поднялся, следует из самого факта, что дошли до CONNECT-IP: иначе падение было бы
  `dial quic: …`) и **без** подсказки про `network: h2` (ядру не место советовать конфиг —
  это уровень LxBox);
- исходная причина сохраняется через `E.Cause`;
- ловится `errors.As` по `*quic.IdleTimeoutError`, **не подстрокой**. Соседний
  `tls: access denied` матчится строкой вынужденно (TLS-алерт, типа нет — SPEC 022 #22);
  здесь тип есть и экспортирован, и он доживает до места через обе обёртки
  (`http3` c `%w` + `E.Cause`) — проверено тестом.

⚠️ `IdleTimeoutError` — это **любой** idle-таймаут соединения, не только «пир молчит на
CONNECT-IP». Формулировка это выдерживает: соединение действительно истекло по простою на
шаге CONNECT-IP.

---

## Файлы и точки интеграции (как реализовано)

```
constant/proxy.go        + TypeMASQUE = "masque" (рядом с TypeTUIC) + в displayName switch
option/masque_lx.go         type MASQUEOutboundOptions (DialerOptions + ServerOptions + поля §Конфиг)
include/quic.go          masque.RegisterOutbound в registerQUICOutbounds (with_quic) + импорт
include/quic_stub.go     заглушка ErrQUICNotIncluded (без with_quic)

protocol/masque/
  outbound.go            adapter.Outbound: NewOutbound, ensureSession/teardownSession/idleWatcher,
                         pumpToTunnel/pumpFromTunnel, DialContext/ListenPacket/Close, resolve, RegisterOutbound,
                         buildH2TLSClient (Ф4: h2-TLS через common/tls + перенос pinning)
  outbound_test.go       parsePrefixes, EC-ключи
  lifecycle_test.go      generation-guard, идемпотентность teardown, close-guard
  h2_tls_client_lx_test.go  Ф4: pinning переживает общий слой, отвергает чужой ключ,
                         skip_cert_verify снимает pinning, пустой SNI допустим

transport/masque/
  masque.go              ConnectTunnelH3 + IpConn интерфейс + dialCONNECTIP
                         (+ разбор idle-таймаута → «CONNECT-IP timed out», см. §Молчащий endpoint)
  idle_timeout_lx_test.go  errors.As сквозь http3+E.Cause; причина не теряется; чужая ошибка не перехвачена
  request.go             buildConnectIPRequest + advertiseDefaultRoute
  client_h2.go           ручной h2-фреймер: h2RawConn, h2IpConn, sendConnect, readLoop, receiveDatagram
  profile.go             cloudflare/standard, PrepareTLSConfig (pubkey-pinning), generateClientCert
  profile_test.go        профиль-матрица, TLS-pinning
  client_h2_test.go      capsule-reassembly через границы DATA-фреймов
  connectip/             вкопанный connect-ip-go (client subset) на sagernet/quic-go:
    connectip.go         Conn (ReadPacket/WritePacket/AdvertiseRoute), горутины readFromStream/writeToStream
    capsule.go           address/route capsules; iprange.go; checksum.go; icmp.go; *_test.go
```

На линии 1.15 оба пакета общие с собственным MASQUE апстрима (эндпоинты `masque-client`/`masque-server`):
апстримные файлы — `transport/masque/{client,server,session,pool,template,capsule,icmp}.go` и
`protocol/masque/{endpoint,client,server}.go`; перечисленные выше — наши и лежат рядом. `TypeMASQUE` стоит рядом
с `TypeMASQUEClient`. На 1.15 добавились `protocol/masque/device_lx.go` (§Стек) и другие `*_lx.go` поздних задач;
`transport/masque/client_lx.go` относится к эндпоинту `masque-client`, не к этому outbound.

Отличия от первоначального плана: НЕТ `client_h3.go` (h3 в `masque.go`), НЕТ `device.go`
(на линии 1.14 напрямую переиспользуется `wireguard.NewDevice(System:false)`; на 1.15 — `protocol/masque/device_lx.go`, §Стек), НЕТ `const.go` (константы в profile.go),
connectip — подпакет. h2 — ручной Framer (не http.Transport/h2c).

**Фабрика/registry не трогаем** — регистрация через `outbound.Register[MASQUEOutboundOptions]`.

### adapter.Outbound (что реализуем)

`adapter/outbound.go:16` — интерфейс минимален: `Type/Tag/Network/Dependencies` + `N.Dialer`.
Реально пишем:
- `DialContext(ctx, network, dest) (net.Conn, error)` — TCP через userspace-стек
- `ListenPacket(ctx, dest) (net.PacketConn, error)` — UDP через userspace-стек
- `Network() []string` — из `network_list` (tcp/udp)
- `Close()` — рвёт туннель, гасит стек
- lazy `run(ctx)` — поднимает туннель+стек+насосы при первом дайле (как mihomo `run()` с sync.Once-паттерном)

---

## Стек (userspace) — переиспользование

Outbound работает на общем stack-устройстве апстрима `transport/device` (`device.New` без `System`
даёт стек `tun.Go` из sing-tun; то же устройство у `masque-client`) в обёртке
`protocol/masque/device_lx.go` (`tunnelDevice`):
- `newTunnelDevice(wireguard.DeviceOptions{Address: prefixes, MTU})` — стек с локальными IP;
  `wireguard.DeviceOptions` — лишь структура опций, которую outbound уже заполняет
- `Read(bufs, sizes, offset)` — до 64 исходящих IP-пакетов (приложение → сеть) ⇒ пихаем в туннель.
  Стек отдаёт их через `SetPacketWriter`; писатель блокируется, пока насос отстаёт, и стек
  притормаживает, а не теряет пакеты
- `Write(bufs, offset)` — вкидывает входящие IP-пакеты (`WriteInboundBuffers`, сеть → приложение)
- `DialContext` / `ListenPacket` — от `device.Device`, наружу для adapter.Outbound
- `Inet4Address()` / `Inet6Address()` — локальные IP (`PortAddresses`)

Почему не stack-устройство WireGuard: на линии 1.15 оно отдаёт каждый пакет стека своим
WireGuard-пирам и из `Read` не возвращает ни одного, так что свой туннель нести не может. `Read`
сохраняет форму WireGuard-устройства 1.14, под которую написан насос.

На линии 1.14 outbound звал `transport/wireguard.NewDevice(System:false)` напрямую: он экспортирован и
даёт gVisor `stackDevice` (build `with_gvisor`). Развилка, оставленная спекой открытой, — экспортировать
`NewStackDevice` или скопировать тонкий стек в `protocol/masque/device.go`, — не понадобилась.

---

## Жизненный цикл + поток данных (общее)

Туннель — это `*session` (device + ipConn + closer + ctx/cancel + счётчик активности).
Живёт лениво и самовосстанавливается:

```
NewOutbound: разобрать ключи/prefixes/profile; quicConfig{EnableDatagrams,InitialPacketSize:1242,KeepAlive}
             idleTimeout (деф. 0 = выкл, с lx.31; ранее 5m); НИЧЕГО не поднимаем.
ensureSession(ctx) (под runMu, lazy): если sess==nil →
  1. device = newTunnelDevice(prefixes, mtu) (§Стек); device.Start()
  2. connectH3/connectH2 → (closer, ipConn)
  3. s = &session{...}; s.markActivity(now); o.sess = s
  4. go pumpToTunnel(s), go pumpFromTunnel(s), go idleWatcher(s)  (если idleTimeout>0)
насос TX: for { device.Read → markActivity → ipConn.WritePacket [→ icmp? → device.Write] }
насос RX: for { ipConn.ReadPacket → добрать очередь (ReadQueuedPacket, до 64) → markActivity
               → CoalescingWriter.Write(пачка) }   (см. §Оптимизация пути пакета)
DialContext/ListenPacket: s = ensureSession(); резолв домена → s.device.DialContext/ListenPacket
idleWatcher: тик; если простой ≥ idleTimeout → teardownSession(s)
teardownSession(s) (sync.Once + generation-guard): cancel; ipConn.Close (разблокирует парный насос);
  closer.Close; device.Close; если o.sess==s → o.sess=nil (следующий dial пере-поднимет)
Close: o.closed=true; teardown текущей сессии
```

**Самовосстановление (C1):** любой выход насоса (обрыв WARP, GOAWAY, битый пакет) → `teardownSession`
→ `o.sess=nil` → следующий `DialContext` пере-собирает туннель. **Idle-suspend (B1):** после простоя
туннель сносится целиком (netstack + горутины + keepalive), поднимается заново по требованию —
**только при положительном `idle_timeout`**; по умолчанию (с lx.31) выключен: пробуждение = полный
QUIC-хендшейк + CONNECT-IP + новый userspace-стек на первом запросе после тишины, на роутерах/десктопах
это дороже ~6 МБ RSS и одного keepalive в 30 с. Туннель держит `keep_alive_period`.
**Generation-guard (C1/C2):** teardown устаревшей сессии не трогает новую; `ipConn.Close` разблокирует
парный насос, залипший в блокирующем read.

`ConnectTunnelH3`: `tr{EnableDatagrams, AdditionalSettings{0x276:1}, DisableCompression}` →
`NewClientConn(quicConn)` → `OpenRequestStream` → `SendRequestHeader`
(`:method CONNECT`, `:protocol cf-connect-ip`, `Capsule-Protocol: ?1`, `User-Agent:""`) →
`ReadResponse` (2xx) → `connectip.NewProxiedConn` → `AdvertiseRoute(0.0.0.0/0, ::/0)`.
При `ignoreExtendedConnect` НЕ падать, если `settings.EnableExtendedConnect==false`.
`0x276` = legacy SETTINGS_H3_DATAGRAM_00, которого WARP требует (см. §Риски.4).

`ConnectTunnelH2`: сами дайлим TCP+TLS(ALPN h2), затем **ручной фреймер** на `x/net/http2.Framer`+`hpack`
(НЕ высокоуровневый Client — он блокирует extended CONNECT из-за отсутствия peer-SETTINGS): preface +
свои SETTINGS + WINDOW_UPDATE → одна HEADERS-рамка **plain CONNECT** (`:method`+`:authority`+
`cf-connect-proto:cf-connect-ip`+`capsule-protocol:?1`, БЕЗ `:protocol`) → DATA-фреймы несут capsule
DATAGRAM (type 0 + varint len). `payloadLen` ограничен `maxCapsulePayload`. TTL/checksum-декремент —
клиент. Тот же `IpConn` (ReadPacket/WritePacket).

---

## Оптимизация пути пакета (h3)

### Откуда цена

Туннель возит IP-пакеты, поэтому ядро Linux видит только поток UDP-датаграмм, а всё, что у TCP-прокси
делает ядро, sing-box повторяет сам для каждого пакета в 1280 байт: системный вызов на чтение, QUIC,
внутренний TCP-стек, подтверждение назад тем же путём. Профиль загрузки на NanoPi (4×A55, WARP h3,
~46 Мбит/с): quic-go 35 %, gVisor 22 %, системные вызовы 20 %, планировщик 11 %, сборщик мусора 9 %,
шифрование 3–6 %. Цена — около 260 мс процессора на мегабайт против ~45 мс у пути «TCP ядра → TCP ядра».

quic-go умеет читать сокет пачками, но только сокет, которым владеет сам. Сокет MASQUE от него спрятан
за обёртками намеренно: quic-go выставил бы «не фрагментировать», а внешняя датаграмма туннеля должна
оставаться фрагментируемой (FEATURE 009, HOTFIXES 028).

### Что сделано

Три звена приёма работают вместе; по отдельности первое и третье дают проценты.

| Звено | Где | Что делает |
|---|---|---|
| Пачечное чтение сокета | `common/lxdatagram/batch*.go`, `BatchReads` в `connectH3Once` | Один `recvmmsg` наполняет до 32 буферов, `Read` отдаёт их quic-go по одному. Пока идёт поток (прошлое чтение вернуло больше одной датаграммы), перед следующим вызовом пауза 2 мс — за неё набирается ~25 датаграмм. Одиночный пакет не ждёт. |
| Пачечная передача в стек | `pumpFromTunnel`, `connectip.Conn.ReadQueuedPacket` | После блокирующего `ReadPacket` насос добирает всё, что туннель уже принял (до 64), и отдаёт стеку разом. |
| Склейка перед TCP | `transport/wireguard/device_stack_coalesce_lx.go`, `CoalescingWriter` | GRO из gVisor сливает подряд идущие сегменты одного соединения в один; TCP обрабатывает и подтверждает один кусок вместо десяти. На линии 1.15 этого шага нет: у стека нет входа GRO, `device_stack_coalesce_stub_lx.go` держит пустой `CoalescingWriter`, насос пишет пачки в устройство напрямую. |

На отправке убран снимок заголовка каждого пакета (до 1280 байт выделения и копии): TTL/Hop Limit
уменьшается в пакете на месте, а на редкой ветке «датаграмма не влезла» восстанавливается перед сборкой
ICMP-ответа (`restoreHopCount`).

Границы:

- Только сокет ядра на Linux/Android. Под `detour` и на других ОС `BatchReads` возвращает conn как есть.
- Запрет фрагментации не появляется: сокетом по-прежнему владеет outbound.
- Склейка (линия 1.14) включена только для MASQUE: это отдельный писатель, `stackDevice.Write` и путь WireGuard
  остаются как в апстриме.
- Путь h2 не затронут.

На линии 1.14 сброс склейки повторяется на всю ёмкость корзины: `gro.Flush` gVisor за вызов отпускает из корзины
один пакет, и без повтора данные второго соединения той же корзины ждали бы следующей пачки.

### Замер (NanoPi, WARP h3, загрузка 12 с, прототип с переключателями в одном бинаре)

| Режим | мс CPU / МБ | Датаграмм за чтение | Скорость |
|---|---|---|---|
| Без оптимизаций | ~260 | 1 | 80–84 Мбит/с |
| Пачечное чтение, пауза 0 | 253 | 3–4 | 82 |
| Пачечное чтение, пауза 2 мс | ~205 | 25 | 80–84 |
| + склейка, пауза 1 мс | ~195 | 15 | 75–84 |
| + склейка, пауза 2 мс | ~160 | 25 | 84–85 |

Чистовой код, та же методика, чередование со сборкой без оптимизаций (прогоны на полной скорости):

| Сборка | Загрузка, мс CPU / МБ | Скорость | Отдача, мс CPU / МБ |
|---|---|---|---|
| Без оптимизаций | 265–267 | 71–77 Мбит/с | 310–360 (30–35 Мбит/с) |
| С оптимизациями | 153–169 | 63–80 Мбит/с | 350–380 (21–30 Мбит/с) |

Итог — загрузка в 1,6 раза дешевле при той же скорости, отдача не изменилась (приёмная сторона на
отдаче несёт только подтверждения). Сравнимы только прогоны на полной скорости: WARP с домашнего
провайдера часть сессий отдаёт на 1–45 Мбит/с в любом режиме.

Что проверено и не помогло: увеличение буфера сокета до размеров quic-go (потерь на сокете нет),
очередь входящих датаграмм quic-go на 128 штук (ни одного выброса), сборка 1.15 без gVisor (~220 мс/МБ,
−15 %).

### Не сделано

- Замер на двухъядерном роутере.
- Влияние паузы 2 мс на звонки и игры через тот же туннель.
- Отправка пачками (`sendmmsg` из той же обёртки, с паузой и без) — на стенде выигрыша не показала,
  в код не вошла. Крупные сегменты на отдаче (GSO gVisor) — одна сравнимая пара прогонов с выигрышем
  около четверти, остальные на медленных сессиях; в код не вошло, нужен отдельный замер.
- Копия пакета при передаче в gVisor (`buffer.MakeWithData`) и копия датаграммы в quic-go остаются:
  API gVisor не принимает чужую память, вторая — в чужом коде.

---

## Ключевой материал (контракт с Dart/LxBox)

Регистрацию WARP делает вызывающая сторона (воспроизводимо на Dart, ядро не нужно):
1. Сгенерировать **ECDSA P-256** keypair.
2. WARP registration API (`api.cloudflareclient.com`) → назначенные `ip`/`ipv6`, endpoint `public_key`.
3. Сериализовать: `private_key` = base64(DER `x509.MarshalECPrivateKey`),
   `public_key` = base64(DER `x509.MarshalPKIXPublicKey` от `*ecdsa.PublicKey`).

Ядро только парсит (`ParseECPrivateKey` / `ParsePKIXPublicKey`) и пинит. **Формат байт матчить точно** —
несовпадение DER-кодировки = ошибка парсинга при старте. Тест-вектор согласовать с Dart-стороной (§Тест-план).

---

## Совместимость / сборка

- Только под `with_quic` (на линии 1.15 `with_gvisor` нет). В минимальных сборках отсутствует (как tuic/hysteria).
- **LX_TAGS**: `masque` попадает в сборки, где есть `with_quic` (desktop/CLI и AAR). Свериться с [[desktop-keeps-clash-api-aar-drops]] логикой тегов.
- go.mod: **новых внешних зависимостей нет** (connect-ip-go вкопан). Если h2 потребует http-форк — это
  единственная возможная новая зависимость, решить отдельно (см. §Риски).

---

## Тест-план

Юнит (без сети):
- `option/masque_test.go` — парсинг конфига, дефолты по профилю, fail-fast валидация (нет ключей → ошибка;
  плохой CIDR → ошибка; `network` вне множества → ошибка).
- `transport/masque` — парсинг ключей (тест-вектор DER, согласованный с Dart); capsule DATAGRAM
  encode/decode (h2 path); TTL-декремент + IPv4-checksum пересчёт (известные векторы).
- профиль-матрица: cloudflare vs standard дают правильный `:protocol` и набор заголовков.

Интеграция (live, стенд):
- реальный WARP endpoint + реальный ключевой материал (из Dart-регистрации):
  - `network: h3` — TCP (curl ifconfig.me через outbound → видим WARP-IP) + UDP (DNS/QUIC через outbound).
  - `network: h2` — то же, там где h3 режется.
- reachability-матрица как в SPEC 020: dial успех, данные ходят в обе стороны, Close чистый (нет goroutine-leak).
- негатив: неверный `public_key` → login failed (ожидаемая ошибка `tls: access denied`); неверный `ip` → нет данных.

Записать РЕЗУЛЬТАТЫ в `SPECS/TASKS/021-.../TEST_PLAN.md` §RESULTS с указанием endpoint/даты/сборки
(конвенция форка — стендовые замеры в спеке).

---

## Фазы

- **Ф1 (h3, cloudflare):** constant + option + профили + client_h3 + connectip + stackDevice-reuse + outbound +
  регистрация. Цель: живое TCP+UDP через WARP по QUIC. ← основная ценность.
- **Ф2 (h2):** client_h2 + capsule-over-h2 (+ решение по http-форку). Цель: WARP там, где режут QUIC.
- **Ф3 (standard/RFC, задел):** `connect-ip`/строгий Extended CONNECT/обычный TLS. НЕ вылизываем в v1.
- **Ф4 (TLS-слой h2 на общий `common/tls`) — ✅ СДЕЛАНА 2026-08-12.** `connectH2` ходит через
  `tls.ClientHandshake` вместо голого `crypto/tls.Client`; клиент собирается в
  `buildH2TLSClient` (`protocol/masque/outbound.go`). Pinning остался masque-специфичным —
  переносится на `STDConfig()` поверх собранного клиента, общий слой не тронут. h3 не задет
  (`quic.DialEarly` требует `*crypto/tls.Config`). Появились поля `fragment`,
  `record_fragment`, `fragment_fallback_delay`.

> **Авто-включение фрагментации при `detour` — НЕ здесь.** Проблема (PMTU black hole, §TLS-слой)
> общая для всех TLS-over-TCP outbound'ов, а не masque-специфичная: `VLESS detour VLESS` падает
> так же. У остальных протоколов механизм уже есть (`fragment`/`record_fragment` в
> `OutboundTLSOptions`) — вопрос только в дефолте, и менять его надо единообразно, в общем слое.
> Вынесено в [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md).
> Задача 021 закрывает лишь то, что masque **вообще не имел** этих полей.

---

## Что НЕ в scope

- **CONNECT-UDP (RFC 9298)** — здесь только CONNECT-IP. Отдельный спек, если понадобится generic UDP-прокси.
- **h3-l4proxy** (mihomo `network: h3-l4proxy`, L4 CONNECT/TCP-стрим поверх, только TCP) — фаза позже.
- **inbound / MASQUE-сервер** — только клиент-outbound.
- **регистрация устройства в WARP** — вне ядра (Dart/LxBox).
- **PQC** (`pq-enabled: true`) — cf-поле фиксируем в false.
- **IP flow forwarding** (URI-шаблон с переменными host/port) — mihomo его тоже не поддерживает (`Varnames > 0` → ошибка).

---

## Риски / открытые вопросы (итог)

1. **h2 extended-CONNECT gate — ✅ СНЯТ.** Оказалось не про h2c, а про то, что WARP не шлёт
   SETTINGS `ENABLE_CONNECT_PROTOCOL`, и высокоуровневые h2-клиенты (stdlib и `x/net/http2`)
   блокируют запрос. Решение — ручной фреймер на публичном `x/net/http2.Framer` + `hpack`
   (обе уже в go.mod). БЕЗ http-форка. Плюс WARP h2 = **plain CONNECT** + `cf-connect-proto`,
   а НЕ extended CONNECT с `:protocol`. См. TEST_PLAN §RESULTS.
2. **Экспорт `NewStackDevice` — ✅ НЕ понадобился.** `transport/wireguard.NewDevice(System:false)`
   уже экспортирован и даёт gVisor `stackDevice`. Ничего не экспортировали, WG-тесты не тронуты.
   (Линия 1.14; на 1.15 стек — `transport/device`, см. §Стек.)
3. **DER-формат ключей — ✅ СНЯТ.** Реальные WARP-ключи из ClashWARP-конфига (base64 DER
   `ParseECPrivateKey`/`ParsePKIXPublicKey`) парсятся без изменений; формат Dart = наш формат.
4. **Cloudflare non-RFC quirks могут дрейфовать** — открыто. Привязка к поведению mihomo Alpha
   (референс). Зафиксированные quirks: `cf-connect-ip`, игнор Extended-CONNECT settings, h3-legacy
   SETTINGS `0x276`, h2 plain-CONNECT + `cf-connect-proto`, pubkey-pinning вместо цепочки.
5. **h3 под detour PMTU-дырой не задет** — h3 через detour отработал 4/4 на узле, где h2 висел:
   QUIC сам держит `InitialPacketSize` 1242 и делает PLPMTUD. Фрагментация — h2-only.
6. **Сломанное нижнее плечо бьёт не только по masque** — открыто. Связка `VLESS detour VLESS`
   через тот же узел тоже падает (`EOF` на хендшейке верхнего REALITY). Замер не доведён —
   у VLESS нет своего `mtu`, поэтому вопрос «хватает ли фрагментации только на хендшейке»
   для него открыт. **Не в зоне SPEC 021**: если подтвердится, это отдельная задача про
   TLS-фрагментацию у остальных outbound'ов (у них `fragment`/`record_fragment` уже есть в
   `OutboundTLSOptions` — вопрос лишь в дефолте под detour).

## Результаты реализации (что реально легло)

Файлы:
- `transport/masque/connectip/` — вкопанный connect-ip-go (connectip.go, capsule.go, iprange.go,
  checksum.go, icmp.go) на `sagernet/quic-go`. Порт = смена импортов + `min` builtin (выкинут minmax.go),
  без httpsfv/uritemplate (URI парсим `net/url`, capsule-header хардкод `?1`). Отброшены proxy/request/
  client (серверная сторона + RFC-strict Dial). Компилируется без build-тегов.
- `transport/masque/` — `profile.go` (cloudflare/standard + PrepareTLSConfig pinning + генерация client
  cert), `masque.go` (ConnectTunnelH3 + IpConn), `request.go` (Extended CONNECT + advertiseDefaultRoute),
  `client_h2.go` (capsule DATAGRAM поверх ручного HTTP/2 на `x/net/http2` Framer + hpack).
- `protocol/masque/outbound.go` — adapter.Outbound: lazy run(), два насоса, DialContext/ListenPacket/Close.
- `option/masque_lx.go`, `constant/proxy.go` (TypeMASQUE + displayName), `include/quic.go` (+quic_stub.go).
- На линии 1.15 те же файлы стоят в `transport/masque` и `protocol/masque` рядом с MASQUE апстрима (§Файлы).

Отклонения от плана спека:
- **Экспорт `NewStackDevice` НЕ понадобился.** `transport/wireguard.NewDevice(DeviceOptions{Address,MTU})`
  уже экспортирован и при `System:false` даёт gVisor `stackDevice` с Read/Write (raw IP) + DialContext/
  ListenPacket + Start/Close. `SetDevice` — no-op для stackDevice, WG-device не нужен. Риск №2 снят.
  Это линия 1.14; на 1.15 стек — `transport/device` в `protocol/masque/device_lx.go` (§Стек).
- **h2 БЕЗ http-форка.** Риск №1 снят, но не тем способом, что планировался: Extended CONNECT
  (`:protocol`) не выражается ни через stdlib `net/http`, ни через `x/net/http2` `Transport`, поэтому
  HTTP/2-соединение ведётся вручную — публичный `Framer` + `hpack` из `x/net/http2`; capsule DATAGRAM
  (type 0) framing поверх `quicvarint`. НОВЫХ внешних зависимостей нет; `golang.org/x/net`
  (icmp/ipv4/ipv6/http2) и `x/exp` уже в go.mod.
- На линии 1.14 без gvisor `NewDevice(System:false)` вернёт `ErrGVisorNotIncluded` при первом дайле (graceful, не паника).

Проверки: `go build` (with_quic+with_gvisor+with_wireguard и stub-путь без quic), `go vet`, `gofmt -l`
чисто. Юнит-тесты зелёные: profile-матрица, TLS-pinning, EC-ключи round-trip, capsule round-trip
(route/address), IPv4-checksum (вектор 0xb861), parsePrefixes, decode `type:masque` через include-registry.
Живой WARP подтверждён на устройстве (оба транспорта, h3 и h2) — см. шапку и [TEST_PLAN.md](TEST_PLAN.ru.md) §RESULTS.

## Референс

- mihomo `Alpha`: `transport/masque/{masque.go,client_h2.go,l4proxy.go}`, `adapter/outbound/masque.go`
  (порт от `Diniboy1123/usque` + `connect-ip-go`; изучены в разведке).
- RFC 9484 (CONNECT-IP), RFC 9298 (CONNECT-UDP, для контраста), RFC 9297 (HTTP Datagrams).
- Наш форк: `protocol/masque/device_lx.go` поверх `transport/device` (на линии 1.14 `transport/wireguard/device_stack.go`), `sagernet/quic-go/http3`
  (OpenRequestStream/SendDatagram/capsule), `include/quic.go`.
- Апстрим-запрос: SagerNet/sing-box#4000.
