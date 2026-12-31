# SPEC: 222 — DHT_SNIFFER

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — новый UDP-сниффер `dht` для Mainline DHT KRPC (BEP 5) |
| Статус | I (implemented) — код, юнит-тесты, `lx-build`, `sing-box check` и живой прогон через `direct` inbound бинаря; на роутере не гонялось |
| Ветка | `lx-1.15` |
| Base | `dae81feb1` |
| Связанные | [016 SNIFF](../../FEATURES/016-SNIFF/FEATURE.ru.md), [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md), [079](../079-VPN_VOIP_PACKET_SNIFFERS/SPEC.ru.md) |

**Затронутые файлы:** только маркированные блоки `// lx:begin sniff-lx` в апстримных файлах и
апстримная таблица снифферов:

| Файл | Что | Зона мержа |
|------|-----|------------|
| `constant/protocol.go` | добавить `ProtocolDHT = "dht"` | внутри `lx:begin sniff-lx` |
| `route/rule/rule_action.go` | добавить `case C.ProtocolDHT` с `sniff.DHT` | внутри `lx:begin sniff-lx` |
| `route/route.go` | добавить `sniff.DHT` в `defaultPacketSniffers` после `SIP` и до `UTP` | внутри `lx:begin sniff-lx` |
| `docs/configuration/route/sniff.md` | строка таблицы `dht` | одна строка рядом со снифферами форка |
| `docs/configuration/route/sniff.zh.md` | строка таблицы `dht` | одна строка рядом со снифферами форка |

Только новые файлы: `common/sniff/dht_lx.go`, `common/sniff/dht_lx_test.go`, эта папка задачи и
обновления документации. `common/sniff/bittorrent.go` и остальные апстримные снифферы не меняются.
Промисы других фич не затронуты.

## Why

Апстримный сниффер `bittorrent` покрывает только TCP-хендшейк, uTP (BEP 29) и UDP tracker
(BEP 15). У Mainline DHT (KRPC, BEP 5) нет имени: это bencode поверх UDP, и на роутере такие
пакеты уходили в финальный outbound вместо правила `protocol: dht` (например, direct). Форку
нужно отдельное имя протокола `dht`, чтобы правило `{"protocol": "dht"}` могло отправлять DHT
напрямую, не ловя другой bencode по UDP, например ответы трекеров.

## Requirements

- R1. Новый файл `common/sniff/dht_lx.go` с сигнатурой пакетного сниффера
  `func DHT(ctx context.Context, metadata *adapter.InboundContext, packet []byte) error`,
  ставящий `metadata.Protocol = C.ProtocolDHT` (`ProtocolDHT = "dht"`).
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
- R4. Регистрация имени и порядка по правилам форка: `constant/protocol.go`,
  `route/rule/rule_action.go`, `route/route.go` внутри `lx:begin sniff-lx`. DHT стоит после
  сильных снифферов (`dns`, `quic`, `stun`, `wireguard`, `tailscale-disco`, `openvpn`, `ike`,
  `sip`) и до `bittorrent`/`UTP`; коллизии: `'d'` = 0x64 не проходит uTP (`0x64 & 0x0F == 4`,
  версия должна быть 1) и UDPTracker (8-байтная магия).
- R5. Апстримные снифферы не правятся (P2 FEATURE 016); DHT не подмешивается в `bittorrent`,
  а имеет собственное имя `dht`.
- R6. Тесты и проверки: `go test ./common/sniff/ ./route/...`, `go vet ./...`, `gofmt`,
  `make -f Makefile.lx lx-build`, `sing-box check` принимает `{"action":"sniff","sniffer":["dht"]}`
  и `{"protocol":"dht",...}`; живой UDP KRPC-пакет через inbound даёт debug-строку
  `sniffed packet protocol: dht` и попадает в правило `protocol=dht`; не-DHT UDP (QUIC/DNS) не
  получает метку `dht`; witness и мутация зафиксированы по правилам FEATURE 016.

## Acceptance criteria

- [x] Юнит-позитивы покрывают все формы KRPC; негативы покрывают bencode трекера, случайный `'d'`,
  обрезки, некорректные длины, хвостовые байты и не-dict; случайная проверка и проверка нулевых
  аллокаций проходят.
- [x] Перекрёстные тесты порядка показывают, что дефолтный список называет DHT и не ломает
  WireGuard, uTP, UDPTracker, DNS и остальные снифферы.
- [x] `go test ./common/sniff/ ./route/...` зелёный; `go vet ./common/sniff/ ./route/...` чистый (`go vet ./...` даёт только два прежних замечания `unsafe.Pointer` вне затронутых пакетов); `gofmt` чистый.
- [x] `make -f Makefile.lx lx-build` собирается; `sing-box check` принимает явный сниффер `dht`
  и правило `protocol: dht`.
- [x] Живой прогон через `direct` inbound: KRPC ping даёт в логе `sniffed packet protocol: dht`
  и попадает в `protocol=dht`; DNS и QUIC датаграммы не получают метку `dht`.
- [x] FEATURE 016, доки задачи, `docs-lx/lx-sniff.md`, `docs/configuration/route/sniff.md`,
  `docs-lx/lx-config.md`, README и changelog обновлены; `lx-docs-check` чистый.
