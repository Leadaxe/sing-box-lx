# SPEC: 079 — VPN_VOIP_PACKET_SNIFFERS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — снифферы `openvpn`, `ike`, `sip`; четвёртый, `tailscale`, на линии 1.15 заменён апстримным `tailscale-disco` |
| Статус | D (done) — решение владельца 2026-09-05 («OpenVPN, IKEv2/IPsec, Tailscale, SIP — делаем; остальное нет»); код, юниты, `lx-build`, `check`, прогон всех четырёх через бинарь; на роутере не гонялось; в поле с `v1.14.0-lx.33` без жалоб, закрыта владельцем 2026-09-24 |
| Ветка | `lx` |
| Base | `3f1e8d710` (v1.14.0-lx.31) + незакоммиченный [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md) |
| Связанные | [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md) (образец и порядок), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) (decoy `ip=sip` получит собственное имя) |

> 🔀 **Линия 1.15:** с синка 2026-12-19 сниффер Tailscale disco апстримный
> (`common/sniff/tailscale.go`), его имя в `sniffer` и `protocol` — `tailscale-disco`. Прежнее имя
> `tailscale` в `sniffer` — ошибка загрузки (`unknown sniffer: tailscale`), а в `protocol` ни с чем не
> совпадает ([155 §5a](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)).

**Touches:** `constant/protocol.go`, `route/route.go` (дефолтные packet- и
stream-списки), `route/rule/rule_action.go` (имена) — под теми же маркерами
`lx:begin sniff-lx`; новые `common/sniff/{openvpn,ike,sip}_lx.go` + тесты;
строки в `docs/configuration/route/sniff{,.zh}.md`; общая страница
`docs-lx/lx-sniff.md` / `.ru.md`. Промисы других фич не затронуты.

## Why

До этой задачи роутер не распознавал VPN-туннели и звонки устройств из LAN: апстримный набор
снифферов рассчитан на web и торренты. Правила по портам их не заменяют:
VPN-клиенты работают на произвольных портах, а bittorrent-правило стоит выше
любого правила по порту. WireGuard закрыла [задача 078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md); эта задача добавляет остальные
протоколы, у которых первый пакет клиента имеет однозначную форму.

Отобрано по критерию «форма детерминирована протоколом, а не эвристикой»:

| Имя | Сеть | Первый пакет клиента | Почему однозначно |
|-----|------|----------------------|-------------------|
| `openvpn` | UDP, TCP | `P_CONTROL_HARD_RESET_CLIENT_V2/V3` | opcode в старших 5 битах (`0x38`/`0x50`), session id 8 б; без tls-auth ровно 14 б с нулевым ack-массивом и packet-id 0; с tls-crypt — replay packet-id `1` и net-time; с tls-auth — HMAC известных длин, за ним packet-id `1` и net-time; net-time — часы клиента, от него требуется только «позже 2010 года», часы нашего устройства не спрашиваются; TCP — то же за 2-байтной длиной |
| `ike` | UDP | ISAKMP `IKE_SA_INIT` (v2) / `Identity Protection`, `Aggressive` (v1) | SPIr = 0, version `0x20`/`0x10`, exchange type 34 / 2 / 4, флаг Initiator, message id 0, поле length == размер пакета; на 4500 впереди 4-байтный non-ESP маркер |
| `tailscale-disco` (апстримный) | UDP | disco ping | магия `TS💬` (6 б), 32 б ключ, 24 б nonce → ≥ 62 б, в том числе внутри peer relay; ставит `client: tailscale`; сам туннель Tailscale = WireGuard, его ловит [SPEC 078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md) |
| `sip` | UDP, TCP | request-line | `METHOD sip:… SIP/2.0\r\n`, метод из RFC 3261/3262/3265/3428/3515/3903; host из Request-URI → `Domain` |

Отвергнуто (решение владельца): RTP/RTCP (слабая форма), L2TP/PPTP (устарели),
обфусцированные транспорты (их распознаёт DPI, нам это не нужно), KCP, VNC
(первым говорит сервер).

## Требования

- R1. Каждый сниффер — отдельный файл `*_lx.go`, апстримные файлы снифферов не
  правятся (P2 фичи).
- R2. Порядок в дефолтных списках: packet — после апстримных
  `WireGuard, TailscaleDisco` и нашего `WireGuardLx`, до `UTP`: `OpenVPN, IKE, SIP`;
  stream — после `RDP`: `SIP, OpenVPN`. Ни
  один новый сниффер не должен перехватывать вектор из апстримных тестов
  (`quic`, `stun`, `dns`, `utp`, `dtls`, `ntp`, `http`, `tls`, `ssh`, `rdp`) и
  наоборот — проверяется тестами перекрёстно. Списки дефолтные и без опции:
  `sniff` без `sniffer: [...]` у любого конфига даёт эти имена и `Domain` от
  `sip` ([FEATURE 016](../../FEATURES/016-SNIFF/FEATURE.ru.md#отличие-от-апстрима-по-умолчанию)).
- R3. `sip` ставит `Domain` = host из Request-URI (без `user@`, порта и
  параметров) — так decoy `ip=sip` ([009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md)) и обычный SIP-звонок маршрутизируются
  доменными правилами одинаково.
- R4. OpenVPN TCP-вариант — stream-сниффер: 2 байта длины, затем та же проверка;
  недобор данных → `ErrNeedMoreData`.
- R5. Имена `openvpn`, `ike`, `sip` и апстримное `tailscale-disco` доступны в `sniffer: [...]` и `protocol:` правил.
- R6. Общая документация: страница `docs-lx/lx-sniff.md` + `.ru.md` — таблица всех
  снифферов форка ([078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md) + 079), что даёт каждый (`protocol`/`domain`/`client`),
  дефолтный порядок, ограничение «первый пакет потока», пример правил для роутера.

## Критерии приёмки

- [x] Юниты: положительные векторы всех форм из таблицы (OpenVPN plain/tls-auth/
  tls-crypt/TCP; IKEv2 на 500 и 4500, IKEv1 main/aggressive; disco; SIP INVITE/
  REGISTER с доменом), отрицательные: чужие векторы + сдвиги размеров/полей.
- [x] Перекрёстный тест: дефолтные списки на всех векторах дают ожидаемое имя.
- [x] `go test ./common/sniff/ ./route/...` + `-race`; `go vet`; `lx-build`;
  `sing-box check` с четырьмя именами в `sniffer` и `protocol`.
- [x] Прогон через `direct`-inbound бинаря `lx-build`: синтетические, но
  валидные по форме пакеты всех четырёх протоколов → `sniffed packet protocol:
  openvpn|ike|tailscale|sip, domain: apteka.ru`, каждый попал в своё правило.
  Против живого OpenVPN/IKE-сервера не гонялось (нет стенда).
- [x] Строки в апстримной доке sniff.md/.zh.md; страница `docs-lx/lx-sniff{,.ru}.md`;
  ссылка из `docs-lx/lx-config.md`.
