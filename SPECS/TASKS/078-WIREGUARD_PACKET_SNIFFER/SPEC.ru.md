# SPEC: 078 — WIREGUARD_PACKET_SNIFFER

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — новый сниффер; попутно закрывает ложное срабатывание апстримного uTP |
| Статус | D (done) — код, юниты, сборка `lx-build`, живой прогон через бинарь; на роутере не гонялось, в поле с `v1.14.0-lx.33` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Base | `3f1e8d710` (v1.14.0-lx.31) |
| Связанные | [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) (найдено при проверке `ip=quic` через роутер 2026-09-05) |

**Touches:** `route/route.go` (дефолтный порядок, маркер `lx:begin sniff-lx`),
`route/rule/rule_action.go` (одна помеченная строка в ветке `wireguard`);
`common/sniff/wireguard_lx.go` + тест. Константа, ветка по имени и строка в
`docs/configuration/route/sniff{,.zh}.md` на линии 1.15 апстримные.
Промисы других фич не затронуты.

## Why

До этой задачи первый пакет WireGuard определялся как `bittorrent`: так его называет апстримный набор снифферов, и поток
уходил по правилу для торрентов. На роутере с нашим ядром (RouteRich, lx.29,
`sniff(1s)` на `tun-in`) plain-WireGuard handshake initiation с Mac к Proton
дала в логе `sniffed packet protocol: bittorrent` и попала в правило
`protocol=bittorrent => direct-out`. Причина — апстримный `sniff.UTP`
(`common/sniff/bittorrent.go`): он принимает любой пакет от 20 байт, у которого
первый байт `0x01` (uTP v1, ST_DATA) и второй `0x00` (без расширений). Handshake
initiation начинается с `01 00 00 00` и длиной 148 байт проходит проверку
всегда. Ответ (`02`) и cookie (`03`) не проходят по версии, transport (`04`)
тоже; ошибка возникает только на первом пакете потока, а по нему сниффер и
решает маршрут.

У пользователя нет и имени, по которому можно маршрутизировать WireGuard
устройства в LAN. Правило по порту 51820 покрывает только стандартный порт и
проигрывает bittorrent-правилу, стоящему выше.

## Что сделано

У апстрима с `986559c54` есть свой сниффер WireGuard (`sniff.WireGuard`, `common/sniff/wireguard.go`):
формы рукопожатия, включая гибридные, у которых первые четыре байта равны типу. Наш
`sniff.WireGuardLx` стоит после него и называет формы, которые апстримный не берёт: типы 1–3 с
ненулевыми резервными байтами (Cloudflare WARP) и transport data. Он судит по типу и размеру
датаграммы (замена — [155 §5a](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md), 2026-12-19):

| тип | сообщение | условие |
|-----|-----------|---------|
| 1 | handshake initiation | `len == 148` |
| 2 | handshake response | `len == 92` |
| 3 | cookie reply | `len == 64` |
| 4 | transport data | `len >= 32 && (len-32) % 16 == 0` |

Правило для типа 4 следует из раскладки: 16-байтный заголовок + payload,
дополненный до кратного 16, + 16-байтный тег Poly1305; keepalive — 32 байта.
Тип 4 нужен, чтобы поток, начатый до рестарта ядра на роутере, всё равно
получил имя. Резервные байты после типа не проверяются: Cloudflare WARP
пишет в них client id, форма однозначна и без них.

- Оба сниффера ставят протокол `wireguard` (`C.ProtocolWireGuard`).
- Дефолтный порядок: `DomainNameQuery, QUICClientHello, STUNMessage, WireGuard,
  TailscaleDisco, WireGuardLx, OpenVPN, IKE, SIP, UTP, …` — раньше uTP, позже
  QUIC/STUN (у тех сильнее проверки). Порядок дефолтный и без опции: у `sniff`
  без `sniffer: [...]` handshake initiation WireGuard получает `wireguard`, а не
  `bittorrent`; отличие от апстрима — формы WARP и transport
  ([FEATURE 016](../../FEATURES/016-SNIFF/FEATURE.ru.md#отличие-от-апстрима-по-умолчанию)).
- `sniffer: ["wireguard"]` в `sniff`-действии включает оба сниффера; `protocol: wireguard` в правилах.
- AmneziaWG с не-дефолтными H1–H4 или S1–S4 не распознаётся. Если первыми идут
  junk или decoy, сниффер проверяет их: junk не совпадает ни с чем, `ip=quic`
  распознаётся как `quic` с SNI из `id`.

## Критерии приёмки

- [x] Юниты: 8 положительных форм (вкл. WARP-резерв), 10 отрицательных
  (uTP SYN/STATE, STUN, сдвиги размеров, чужой тип); тест, документирующий
  ложное срабатывание uTP и его снятие порядком.
- [x] `go test ./common/sniff/ ./route/...` зелёный; `go vet` чистый.
- [x] `make -f Makefile.lx lx-build` собирается; `sing-box check` принимает
  `sniffer: ["wireguard"]` и `protocol: wireguard`.
- [x] Живой прогон: inbound `direct` (udp) → `sniff` → initiation к живому
  WG-серверу: лог `sniffed packet protocol: wireguard`, `match[1]
  protocol=wireguard`, handshake response 92 байта вернулся; uTP SYN тем же
  путём — `bittorrent`.
- [x] Полевой прогон на роутере: поток WG с LAN-устройства попадает в
  правило `protocol: wireguard` — не проводился; в поле с `v1.14.0-lx.33`
  без жалоб, снят владельцем 2026-09-24.

## Фактура (2026-09-05)

Лог роутера при трёх потоках с Mac к `169.150.218.80:51820`:

```
sniffed packet protocol: quic, domain: telemost.yandex.ru → match[19] ru-domains → direct-out
sniffed packet protocol: quic, domain: apteka.ru          → match[19] ru-domains → direct-out
sniffed packet protocol: bittorrent                        → match[6] protocol=bittorrent → direct-out
```

Третья строка — plain-WG initiation. Маршрут не изменился, потому что оба
правила вели в `direct-out`.
