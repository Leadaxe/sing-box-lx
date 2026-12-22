# EXAMPLES — WireSock-style маскировка `id` / `ip` / `ib`

> 🌐 English version: **[EXAMPLES.md](EXAMPLES.md)**.

Практический how-to по полям маскировки ([SPEC 009](SPEC.ru.md)). Это обёртка над AmneziaWG `i1`:
вместо ручной CPS-строки `i1=<b 0x...>` пишешь домен/протокол/браузер, а движок
сам собирает пакет-приманку нужного протокола и шлёт его как `i1` перед handshake.

Требуется сборка с `with_awg`. Без тега любой `id`/`ip`/`ib` отвергается:
`AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg`.

## Оглавление

- [1. Три поля](#1-три-поля)
- [2. Примеры по профилям](#2-примеры-по-профилям)
- [3. Что выбрать](#3-что-выбрать)
- [4. Проверка](#4-проверка)
- [5. Частые ошибки (дословные сообщения)](#5-частые-ошибки-дословные-сообщения)
- [6. Ограничения](#6-ограничения)

---

## 1. Три поля

| Поле | Имя | Значения | Обязательно |
|------|-----|----------|-------------|
| `id` | домен | LDH-хост (`www.google.com`, `ozon.ru`, `_dmarc.example.com`) | **обязателен только для `quic`** (SNI); опционален для `dns` (QNAME или псевдо-домен), `sip` (host или псевдо-host) и `stun` (игнорируется) |
| `ip` | протокол | `quic` \| `dns` \| `stun` \| `sip` | да |
| `ib` | браузер | `chrome` \| `firefox` \| `curl`; `chrome-full` — только для стендов, не для клиентов | нет (только при `ip=quic`) |

Минимум: `ip` всегда; плюс `id` — для `quic`. Для `dns`/`sip`/`stun` хватает одного `ip`
(`id` опционален: для `sip` без него генерируется псевдо-host, для `stun` он не идёт в пакет).
Если `id` задан — он всегда валидируется (LDH).

### Куда `id` попадает на провод

| `ip` | пакет-приманка | `id` виден на проводе? |
|------|----------------|---------------------|
| `dns` | EDNS OPT query (QR=0), `id` = **QNAME** | **да**, открытым текстом |
| `sip` | SIP INVITE request, `id` = **host** в URI (или псевдо-host) | **да** (если задан), открытым текстом |
| `quic` | фрагментированный QUIC Initial, `id` = **SNI** в ClientHello | **да** — DPI выводит ключи из DCID и читает SNI (если соберёт фрагменты по порядку) |
| `stun` | STUN Binding Success Response | **нет** — в STUN нет поля под домен |

**Вывод:** `ip=dns`/`ip=sip`/`ip=quic` несут домен на провод (`id` как QNAME /
SIP-host / SNI соответственно). `stun` даёт приманку без домена (маскировка по
*форме* протокола, а не по имени хоста).

---

## 2. Примеры по профилям

Во всех примерах опущены `log`/`outbounds`/`route` — оставлены только поля
endpoint'а. Подставь свои `private_key` / `peers` / `address`.

### 2.1 QUIC (под Cloudflare WARP)

```jsonc
{
  "type": "wireguard",
  "tag": "warp",
  "mtu": 1280,
  "address": ["172.16.0.2/32", "2606:4700:110:8000::2/128"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com",
  "ip": "quic",
  "ib": "chrome",
  "peers": [
    {
      "address": "engage.cloudflareclient.com",
      "port": 2408,
      "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
      "allowed_ips": ["0.0.0.0/0", "::/0"],
      "persistent_keepalive_interval": 25
    }
  ]
}
```

Генерирует **QUIC Initial** (RFC 9001) с целым ClientHello, где `id` (`www.google.com`) —
это **SNI**. `ib` задаёт отпечаток и раскладку: `chrome` — Chrome 155 без PQ key_share,
один пакет 1250 байт, ClientHello порезан на 2–11 CRYPTO-фреймов с PING и PADDING
вразброс, как у `QuicChaosProtector` в Chrome; `chrome-full` — Chrome 155 с
`X25519MLKEM768`, один Initial ~2 КБ больше MTU (IP-фрагментация); `firefox` / `curl` /
пусто — один CRYPTO-фрейм плюс PADDING. Генератор — `quic_initial_awg.go`,
`quic_clienthello_awg.go`, `quic_clienthello_utls_awg.go`, `quic_crypto_awg.go`.

`id` для `quic` **обязателен** (он становится SNI в ClientHello). Минимальный
вариант — `"id": "<домен>", "ip": "quic"` (плюс опциональный `"ib"`):

```jsonc
{ /* ...endpoint... */ "jc": 4, "jmin": 40, "jmax": 70, "id": "www.google.com", "ip": "quic", "ib": "chrome" }
```

### 2.2 DNS (домен виден на проводе)

```jsonc
{
  "type": "wireguard",
  "tag": "awg-dns",
  "mtu": 1280,
  "address": ["10.0.0.2/32"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com",
  "ip": "dns",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Генерирует клиентский DNS **query** (~43 байта): DNS-заголовок (QR=0, RD=1), вопрос с
QNAME = `www.google.com` и QTYPE HTTPS (тип 65), OPT RR (TYPE 41, UDP-size 1232) без опций —
форма запроса stub-резолвера. Парсится как один валидный DNS-запрос без хвоста. **`id` тут —
QNAME, виден DPI.**

**Не подтверждён на WARP-DPI.** На тестовом LTE/WARP DPI `ip=dns` — Timeout (как `stun`):
DPI режет DNS/STUN к WARP-edge `:2408` как класс протокола (raw DNS живёт на :53, а не на
дата-центровом IP). Для WARP используй `ip=quic`. `ip=dns` оставлен для других провайдеров,
чей DPI проверяет только корректность пакета.

### 2.3 STUN

```jsonc
{
  "type": "wireguard", "tag": "awg-stun", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "stun.l.google.com",
  "ip": "stun",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Генерирует STUN Binding Success Response (52 байта): type `0x0101`, magic cookie
`0x2112A442`, случайный transaction ID, XOR-MAPPED-ADDRESS + SOFTWARE. **`id`
валидируется, но в STUN-пакет не попадает** (поля под домен нет).

### 2.4 SIP (домен виден на проводе)

```jsonc
{
  "type": "wireguard", "tag": "awg-sip", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "pbx.example.com",
  "ip": "sip",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Генерирует первый пакет SIP-звонка: **i1 — полный INVITE**
(`INVITE sip:<user>@pbx.example.com SIP/2.0`, Via(branch)/To/From(tag)/Call-ID/CSeq:N INVITE/
Max-Forwards:70/Contact, `Content-Length: 0`, без SDP), одна валидная датаграмма; `i2` пуст
(`100 Trying` — ответ сервера, клиент его не шлёт). Имена пользователей — произносимые
псевдо-строки (не захардкожены, не RFC-маяк alice/bob).
**`id` — host в URI, виден DPI.** `id` для sip **опционален**: без него генерируется
правдоподобный псевдо-host.

**Нужен `junk`.** Профиль рассчитан на `jc/jmin/jmax > 0` (в примере выше заданы) — SIP-декои
уходят вместе с junk-пакетами в одном пред-handshake-залпе.

**Статус на WARP-DPI: не работает** (LTE, 09.10.2026, один INVITE, свой WARP-ключ на узел) —
как и `dns`. К WARP проходит только `ip=quic`; `sip`/`dns` — для серверов, отвечающих на такой
decoy (WireSock `amneziawg-proxy`).

---

## 3. Что выбрать

- **Коннект к WARP под реальным DPI** → `ip=quic`, `id=<популярный домен>`,
  `ib=chrome`. Один QUIC Initial с Chrome-155-ClientHello и `id` как SNI; device-verified
  против реального LTE-DPI (09.10.2026, rc.1-форма). `ib=chrome-full` — только для стендов, в клиентах не реализуется: то же с ML-KEM key_share
  ценой IP-фрагментации; на LTE не проходит.
- **Нужно, чтобы DPI увидел «разрешённый» домен** → `ip=quic`/`ip=dns`/`ip=sip` с
  региональным популярным `id` (SNI / QNAME / SIP-host).
- **STUN** — нишево (выглядит как ответ STUN-сервера); домен не несёт.

---

## 4. Проверка

```sh
# сборка со всеми нужными тегами
go build -tags "with_wireguard with_gvisor with_awg" -o ./sing-box ./cmd/sing-box

# проверка конфига
./sing-box check -c config.json      # пусто = ок
```

Соответствие `awg.conf` (WireSock/awg-quick): поля `id`/`ip`/`ib` — это аналог
`I1` из `[Interface]`, только в декларативной форме. Нельзя задавать `i1` и
`id`/`ip`/`ib` одновременно.

---

## 5. Частые ошибки (дословные сообщения)

| Конфиг | Ошибка |
|--------|--------|
| `i1` **и** `id`/`ip`/`ib` вместе | `amneziawg: id/ip/ib masquerade conflicts with an explicit i1; use one or the other` |
| `id` есть, `ip` нет | `amneziawg: ip (masquerade protocol) is required when id/ib is set; one of quic\|dns\|stun\|sip` |
| `ip` не из набора | `amneziawg: unknown masquerade protocol "ftp"; one of quic\|dns\|stun\|sip` |
| `ip=quic` без `id` | `amneziawg: id (masquerade domain) is required for ip=quic (it becomes the ClientHello SNI)` |
| `ip=dns` без `id` | **не ошибка** — генерится псевдо-домен (QNAME) |
| `ip=sip` без `id` | **не ошибка** — `id` опционален, генерируется псевдо-host |
| `ip=stun` без `id` | **не ошибка** — `id` опционален, decoy без домена |
| домен с `\r\n`/`;`/`@`/пробелом | `amneziawg: invalid masquerade domain "...": illegal character (only a-z A-Z 0-9 - _ allowed)` |
| `ib` не из набора | `amneziawg: unknown masquerade browser "safari"; one of chrome\|chrome-full\|firefox\|curl` |
| `ib` с `ip≠quic` | `amneziawg: ib (browser) is only meaningful with ip=quic, got ip="dns"` |
| без `with_awg` | `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg` |

Домен проходит **строгую LDH-валидацию** (как SNI у WireSock): метки из
`a-z A-Z 0-9 - _`, ≤63 байта, без дефиса по краям; всё имя ≤253, без точки в начале;
одна точка в конце допускается. Это security-граница — домен идёт в текст SIP и в
DNS QNAME, поэтому control-байты и метасимволы отвергаются (защита от инъекции).

---

## 6. Ограничения

- Это **decoy перед handshake**, не полноценная протокол-сессия. Один пакет нужной
  формы, дальше — обычный AWG-трафик.
- **`id` должен роутиться туда же, куда WG-endpoint.** Любой домен-роутинг на пути (наше же ядро
  на роутере со сниффером QUIC, LxBox/лаунчер с правилами по домену) классифицирует UDP-поток по
  первому пакету — то есть по SNI decoy — и уводит весь 5-tuple вместе с WG-хендшейком на маршрут
  этого домена. Проверено 09.10.2026: за роутером с правилом «`.ru` через ру-провайдера» decoy с
  `wartune.mail.ru`/`mail.com`/Amazon ломал туннель к WARP, с `login.microsoftonline.com` —
  работал, чистый WG — работал. Это свойство маршрутизации, не decoy.
- **QUIC раскрывает SNI**: `id` идёт на провод как SNI в ClientHello. `stun` домен не
  несёт (см. §1). Проход держится на самом валидном Initial впереди потока с целым
  ClientHello, не на сокрытии SNI и не на порядке фреймов (полевые прогоны §617/§618).
- **`ib` задаёт отпечаток и раскладку** (с тегом `with_utls`): `chrome`/`chrome-full` —
  Chrome 155 JA3/JA4 и chaos-раскладка фреймов, `firefox` — Firefox 148 (по захвату 149) и плоская,
  `curl`/пусто — generic ClientHello и плоская.
- Байт-в-байт replay именно WireSock-трафика **не** делается: энтропия наша
  (криптослучайная `<r>`, для QUIC — свежие DCID/random/x25519 на вызов), а не
  payload-seeded PRNG (это standalone I1, а не серверный S1–S4 padding).
- Полевая проверка: `ip=quic` (фрагментированный Initial) **device-proven против
  реального LTE-DPI**. Для `dns`/`stun`/`sip` систематическая полевая A/B-проверка
  против конкретного DPI не проводилась — подтверждены приём движком, структурная
  валидность и `sing-box check`.

См. также: [SPEC.ru.md](SPEC.ru.md),
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md),
краткая версия — `docs-lx/lx-config.md` (секция «Masquerade id/ip/ib»).
