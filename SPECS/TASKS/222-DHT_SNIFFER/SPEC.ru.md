# SPEC: 222 — DHT_SNIFFER

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — Mainline DHT KRPC (BEP 5) по UDP распознаётся под апстримным именем `bittorrent` |
| Статус | I (реализовано) — в релизах с `v1.15.0-lx.1-rc.19`; код, юнит-тесты и тесты порядка по умолчанию. Живые прогоны (`direct` inbound, VM с Transmission за `tun`) сделаны до того, как сниффер получил имя `bittorrent`, когда он ставил `dht`; на роутере не гонялось |
| Ветка | `lx-1.15` |
| Base | `dae81feb1` |
| Связанные | [016 SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md), [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md), [079](../079-VPN_VOIP_PACKET_SNIFFERS/SPEC.ru.md) |

**Затронутые файлы:** два апстримных файла.

| Файл | Что | Зона мержа |
|------|-----|------------|
| `route/route.go` | `sniff.DHT` в `defaultPacketSniffers` до `UTP` | внутри `lx:begin sniff-lx` |
| `route/rule/rule_action.go` | `sniff.DHT` в апстримном `case C.ProtocolBitTorrent` | одна строка с маркером `// lx:` |

Новые файлы: `common/sniff/dht_lx.go`, `common/sniff/dht_lx_test.go`,
`route/rule/rule_action_sniff_lx_test.go` и эта папка задачи. `constant/protocol.go`,
`common/sniff/bittorrent.go`, остальные апстримные снифферы и апстримная документация не
меняются: нового имени протокола нет. Промисы других фич не затронуты.

## Why

Апстримный сниффер `bittorrent` покрывает TCP-хендшейк, uTP (BEP 29) и UDP-трекер (BEP 15). У
Mainline DHT (KRPC, BEP 5), поиска пиров торрент-клиентов, имени не было: на роутере его пакеты
проходили мимо правила `protocol: bittorrent` и уходили в финальный outbound.

Форк даёт этим пакетам имя `bittorrent`. Отдельное имя `dht` рассмотрено и отвергнуто:

- Узел DHT отдаёт другим пирам адрес, с которого пришёл пакет, как адрес для скачивания. Если DHT
  идёт напрямую, а данные через VPN, пиры получают домашний адрес, поэтому DHT и данные должны
  идти одним маршрутом. Отдельное имя приглашает сделать наоборот.
- Торрент-клиент обычно шлёт DHT и uTP с одного UDP-порта. При `udp_mapping: endpoint_independent`
  по умолчанию inbound `tun` держит всё с одного порта источника одним потоком и выбирает маршрут
  по первому пакету: с двумя именами маршрут зависел бы от того, какой пакет ушёл первым.
- Правило `protocol: bittorrent` из существующего конфига ловит DHT без правки.
- Форк уже расширяет апстримное имя так же: под `wireguard` работают апстримный сниффер и
  `sniff.WireGuardLx`.
- Если апстрим назовёт DHT сам, сниффер форка снимается, а конфиги не меняются.

Цена: правилом нельзя отделить DHT от остального торрент-трафика.

## Requirements

- R1. Новый файл `common/sniff/dht_lx.go` с пакетным сниффером
  `func DHT(ctx context.Context, metadata *adapter.InboundContext, packet []byte) error`,
  ставящим `metadata.Protocol = C.ProtocolBitTorrent`. Константа не добавляется.
- R2. Строгий детект, без паник, аллокаций и регулярок на горячем пути:
  - первый байт `'d'` (bencode-словарь), каждый length-prefix проверяется на границы пакета;
  - разбирается только верхний уровень bencode-словаря, значения int/bytes/list/dict корректно
    пропускаются с лимитом глубины;
  - обязательные ключи: непустые bytes `t`, и `y` ровно `q`/`r`/`e`;
  - для `y=q`: словарь `a` с 20-байтным `id`, и непустая строка/метод `q` (без белого списка);
    для `y=r`: словарь `r` с 20-байтным `id`; для `y=e`: список ошибки `e` ровно из двух элементов — целого кода и строки-сообщения;
  - порядок ключей произвольный, неизвестные ключи верхнего уровня пропускаются как валидный bencode;
  - любое несоответствие, обрезка, мусор или хвостовые байты возвращают `os.ErrInvalid` (UDP-сниффер
    видит первую датаграмму целиком).
- R3. Положительные векторы: ping, find_node, get_peers, announce_peer, ответы с token/values/nodes,
  error. Отрицательные векторы: bencode-ответ трекера (`d8:interval...`), случайные байты с `'d'`,
  обрезанные пакеты, некорректные длины, хвостовые байты, не-dict.
- R4. Сниффер работает в двух местах. По умолчанию: `sniff.DHT` в `defaultPacketSniffers` файла
  `route/route.go`, внутри `lx:begin sniff-lx`, до `UTP`. По имени: `"sniffer": ["bittorrent"]`
  запускает его рядом с апстримными `UTP` и `UDPTracker`, одна помеченная строка в
  `case C.ProtocolBitTorrent` файла `route/rule/rule_action.go`. `"sniffer": ["dht"]` — неизвестный
  сниффер, ошибка загрузки. Коллизии: `'d'` = 0x64 не проходит uTP (`0x64 & 0x0F == 4`, версия
  должна быть 1) и UDPTracker (8-байтная магия).
- R5. Апстримные снифферы не правятся (P2 FEATURE 016).
- R6. Тесты и проверки: `go test ./common/sniff/ ./route/...`, `go vet` затронутых пакетов, `gofmt`,
  `make -f Makefile.lx lx-build`; датаграмма KRPC получает `bittorrent` в порядке по умолчанию и
  через явное имя; не-DHT UDP (bencode трекера, QUIC, DNS) от этого сниффера имени не получает;
  witness и мутация зафиксированы по правилам FEATURE 016.

## Acceptance criteria

- [x] Юнит-позитивы покрывают все формы KRPC; негативы покрывают bencode трекера, случайный `'d'`,
  обрезки, некорректные длины, хвостовые байты и не-dict; случайная проверка и проверка нулевых
  аллокаций проходят.
- [x] Перекрёстные тесты порядка показывают, что дефолтный список называет DHT именем `bittorrent`
  и не ломает WireGuard, uTP, UDPTracker, DNS и остальные снифферы.
- [x] `TestSniffActionBitTorrentRunsDHT`: явное имя `bittorrent` запускает сниффер DHT, имя `dht`
  отвергается.
- [x] `go test ./common/sniff/ ./route/...` зелёный; `go vet ./common/sniff/ ./route/... ./constant/` чистый; `gofmt` чистый.
- [x] FEATURE 016, доки задачи, `docs-lx/lx-sniff.md`, `docs-lx/lx-config.md`, README и changelog
  обновлены; `lx-docs-check` чистый.
- [ ] Живой прогон с именем `bittorrent`: торрент-клиент за роутером, DHT и данные попадают в одно
  правило `protocol: bittorrent`.
