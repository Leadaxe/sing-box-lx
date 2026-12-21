# sing-box-lx — снифферы протоколов для трафика из LAN

> EN: [lx-sniff.md](lx-sniff.md) · Фича: [SNIFF](../SPECS/FEATURES/016-SNIFF/FEATURE.ru.md)

Ядро сниффит первый пакет каждого соединения, вошедшего через `tun` (или любой
inbound с действием `sniff` в правилах), и вешает на него имя протокола, по
которому работают правила маршрутизации. Апстримный sing-box узнаёт web и торренты
(`http`, `tls`, `quic`, `stun`, `dns`, `bittorrent`, `dtls`, `ssh`, `rdp`, `ntp`), plain
WireGuard (`wireguard`) и служебный обмен Tailscale (`tailscale-disco`). Форк добавляет
снифферы для остального, что домашний роутер видит от устройств в LAN: `openvpn`, `ike` и
`sip`, а также те пакеты `wireguard`, которые апстрим не узнаёт, в том числе Cloudflare WARP.

Где сниффинг стоит на пути соединения, что он меняет и чего не меняет, почему отказ ниже
строки `sniff` приходит программе обрывом и как это исправляет `lx.fast_fail` — в
[lx-connection-path.ru.md](lx-connection-path.ru.md).

## Оглавление

- [Ядро узнаёт VPN-туннели и звонки](#ядро-узнаёт-vpn-туннели-и-звонки)
- [Снифферы форка стоят перед bittorrent](#снифферы-форка-стоят-перед-bittorrent)
- [Сниффер видит только первый пакет потока](#сниффер-видит-только-первый-пакет-потока)
- [Пример для роутера](#пример-для-роутера)
- [Обфусцированные транспорты и RTP не распознаются](#обфусцированные-транспорты-и-rtp-не-распознаются)
- [Диагностика](#диагностика)

---

## Ядро узнаёт VPN-туннели и звонки

| Имя | Сеть | Ставит `domain` | Первый пакет клиента, который совпадает |
|-----|------|-----------------|------------------------------------------|
| `wireguard` | UDP | — | handshake initiation / response / cookie по точному размеру (148 / 92 / 64 б), гибридный handshake Tailscale (1348 / 1196 б), WireGuard внутри Tailscale peer relay. От форка: ненулевые резервные байты, поэтому Cloudflare WARP тоже совпадает, и transport `>= 32 б` с `(len-32) % 16 == 0` |
| `openvpn` | UDP, TCP | — | `P_CONTROL_HARD_RESET_CLIENT_V2/V3`, key id 0: plain (14 б), tls-auth (HMAC известной длины, replay id 1, правдоподобное net-time), tls-crypt / tls-crypt-v2 (replay id 1, net-time, 32-байтный HMAC). TCP: тот же кадр за 2-байтной длиной |
| `ike` | UDP | — | заголовок ISAKMP: SPI инициатора задан, SPI ответчика нулевой, message id 0, поле length равно датаграмме; IKEv2 `IKE_SA_INIT` с флагом Initiator либо IKEv1 Main / Aggressive. На UDP 4500 пропускается non-ESP маркер |
| `tailscale-disco` | UDP | — | disco-пинг: магия `TS💬`, 32-байтный disco-ключ, 24-байтный nonce, box; внутри peer relay тоже. Ставит `client: tailscale`. Сам туннель — WireGuard и виден как `wireguard` |
| `sip` | UDP, TCP | host из Request-URI | request-line `METHOD sip:… SIP/2.0` (INVITE, REGISTER, OPTIONS, …). `sip:user@host` → `domain: host`; IP-литералы и `tel:` домен не ставят |

Все имена работают в обоих местах: в списке `sniffer` действия `sniff` и в
матчере `protocol` правила маршрутизации. `"sniffer": ["tailscale"]` — ошибка загрузки, а
`"protocol": "tailscale"` не совпадёт никогда: имя — `tailscale-disco`. Подробности по каждому снифферу — в
[фиче SNIFF](../SPECS/FEATURES/016-SNIFF/FEATURE.ru.md).

## Снифферы форка стоят перед bittorrent

Пакетные (UDP) снифферы по порядку: `dns`, `quic`, `stun`, `wireguard`,
`tailscale-disco`, `openvpn`, `ike`, `sip`, `bittorrent` (uTP, tracker), `dtls`, `ntp`.
Потоковые (TCP): `tls`, `http`, `dns`, `bittorrent`, `ssh`, `rdp`, `sip`, `openvpn`.

В UDP-списке снифферы форка стоят перед `bittorrent`, потому что апстримная
проверка uTP принимает пакеты от 20 байт с первыми байтами `01 00`, а с тех же
байтов начинается handshake initiation WireGuard. Handshake обычного WireGuard проверка
пропускает, а с ненулевыми резервными байтами — нет. Если бы `bittorrent` шёл первым,
WARP с устройства в LAN уходил бы в торрент-правило.

Апстримные снифферы форк не меняет: каждый сниффер форка — отдельный
`*_lx.go` со своей, более строгой проверкой формы пакета.

## Сниффер видит только первый пакет потока

Роутер смотрит одну датаграмму на поток. Дальше он читает, только чтобы собрать
фрагментированный QUIC ClientHello. Что из этого следует:

- **AmneziaWG с junk (`jc > 0`)** — первая датаграмма это случайный мусор, ничего не
  совпадает, поток остаётся без имени. Идущий следом хендшейк никто не смотрит.
- **AmneziaWG с decoy (`ip=quic` / `dns` / `stun` / `sip`)** — первый пакет и есть
  валидный QUIC Initial / DNS-запрос / STUN-запрос / SIP INVITE, поэтому поток
  получает имя `quic` (с SNI из `id`), `dns`, `stun` или `sip`. В этом смысл decoy,
  и он прячет туннель и от собственного роутера: `.ru`-SNI попадёт под правило
  «российские домены напрямую».
- **Не-дефолтные `h1`–`h4` или `s1`–`s4`** — заголовки WireGuard изменены,
  узнаваемой формы нет, поток не распознаётся.
- **Поток, начатый до рестарта ядра,** виден с середины: transport-пакеты WireGuard
  узнаются по правилу для типа 4, остальные протоколы нет.

Обфусцированные туннели маршрутизируйте по адресу назначения (`ip_cidr` своих
VPN-серверов).

## Пример для роутера

Пример отправляет все туннели из LAN через WARP-outbound, а звонки и торренты —
напрямую. Правило про VPN стоит первым.

```jsonc
{
  "route": {
    "rules": [
      { "inbound": ["tun-in"], "action": "sniff", "timeout": "1s" },
      { "protocol": ["wireguard", "openvpn", "ike", "tailscale-disco"], "outbound": "🔥🎭 WARP (MASQUE)" },
      { "protocol": "sip", "outbound": "direct-out" },
      { "protocol": "bittorrent", "outbound": "direct-out" }
    ]
  }
}
```

Узкое действие `sniff`, когда интересны только туннели:

```jsonc
{ "action": "sniff", "sniffer": ["wireguard", "openvpn", "ike", "tailscale-disco"] }
```

Поскольку `sip` ставит `domain`, доменные правила применяются к звонкам так же, как к
TLS: `{ "protocol": "sip", "domain_suffix": "sip.example.com", "outbound": "…" }`.

## Обфусцированные транспорты и RTP не распознаются

| Протокол | Почему не распознаётся |
|---|---|
| RTP / RTCP | форма слишком слабая, много ложных срабатываний |
| L2TP / PPTP | устарели |
| KCP | заголовок без отличительных признаков |
| VNC | первым говорит сервер, у клиента нечего сниффить |
| Shadowsocks, VMess, MTProto, Hysteria/salamander, AmneziaWG с изменёнными заголовками | транспорт обфусцирован; если его узнает сниффер форка, его узнает и DPI провайдера |

## Диагностика

При `log.level: debug` каждый распознанный поток пишет
`router: sniffed packet protocol: <имя>` (для `sip` — ещё `domain: …`, для `tailscale-disco` — `client: …`), а следом —
правило, в которое он попал. Поток без строки `sniffed` не узнал ни один сниффер;
частые причины — в разделе [Сниффер видит только первый пакет потока](#сниффер-видит-только-первый-пакет-потока).
