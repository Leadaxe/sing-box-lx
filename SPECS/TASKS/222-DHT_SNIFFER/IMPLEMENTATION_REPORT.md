# IMPLEMENTATION_REPORT: 222 — DHT_SNIFFER

## Что сделано

Добавлен UDP-сниффер `dht` для Mainline DHT KRPC (BEP 5) в `common/sniff/dht_lx.go`:

- разбирается только верхний уровень bencode-словаря, без аллокаций и регулярок, с проверкой
  каждого length-prefix по границам пакета и лимитом глубины 16;
- обязательны непустой `t`, `y` ровно `q`/`r`/`e`; для `q` — непустой метод `q` и словарь `a`
  с 20-байтным `id`; для `r` — словарь `r` с 20-байтным `id`; для `e` — список ошибки `e` ровно из двух элементов (целое число — код и строка — сообщение);
- порядок ключей произвольный, неизвестные ключи пропускаются; хвостовые байты, обрезка,
  дубли ключей, некорректные длины и не-dict дают `os.ErrInvalid`.

Протокол и порядок зарегистрированы в маркированных блоках `lx:begin sniff-lx`:
`constant/protocol.go`, `route/rule/rule_action.go`, `route/route.go`. В дефолтном UDP-списке
`sniff.DHT` стоит после `sniff.SIP` и перед `sniff.UTP`; апстримные снифферы, включая
`common/sniff/bittorrent.go`, не менялись.

## Файлы

**Новые:**

- `common/sniff/dht_lx.go` — сниффер и bencode-парсер.
- `common/sniff/dht_lx_test.go` — позитивы (ping, find_node, get_peers, announce_peer, ответы с
  token/values/nodes, error, произвольный порядок ключей), негативы (bencode трекера, случайный
  `d`, обрезка каждого префикса, плохие длины, хвосты, не-dict, глубина), случайные пакеты,
  проверка нулевых аллокаций.
- `SPECS/TASKS/222-DHT_SNIFFER/{SPEC,PLAN,TASKS}.md`, их `.ru.md` и этот отчёт.

**Правки апстримных файлов (только маркированные вставки):**

- `constant/protocol.go` — `ProtocolDHT` внутри `lx:begin sniff-lx`.
- `route/rule/rule_action.go` — `case C.ProtocolDHT` внутри `lx:begin sniff-lx`.
- `route/route.go` — `sniff.DHT` в `defaultPacketSniffers` внутри `lx:begin sniff-lx`.
- `docs/configuration/route/sniff.md`, `docs/configuration/route/sniff.zh.md` — строка `dht`.

**Документация и Spec Kit:**

- `SPECS/FEATURES/016-SNIFF/FEATURE{,.ru}.md` — таблица, отличие от апстрима, гарантия P5,
  задача 222, заметка сопровождения.
- `SPECS/FEATURES/README{,.ru}.md`, `SPECS/README{,.ru}.md` — индекс и роадмап.
- `docs-lx/lx-sniff{,.ru}.md`, `docs-lx/lx-config{,.ru}.md`, `README{,.ru}.md`,
  `docs-lx/lx-changelog.md` (раздел `v1.15.0-lx.1-rc.19`).
- `common/sniff/lx_sniffers_test.go`, `route/sniff_order_lx_test.go` — перекрёстные тесты
  дефолтного порядка с DHT и контрольными векторами WireGuard/uTP/UDPTracker/DNS.

## Проверки

| Проверка | Результат |
|---|---|
| `go test ./common/sniff/ ./route/... -count=1` | зелёный (`common/sniff`, `route`, `route/rule`) |
| `go test -race ./common/sniff/ -run 'TestSniffDHT|TestSniffNotDHT|TestDefaultPacketOrderLX'` | зелёный |
| `go vet ./common/sniff/ ./route/...` | чисто, exit 0 |
| `go vet ./...` | два прежних замечания `unsafe.Pointer` вне затронутых файлов: `daemon/managed_service.go:75`, `experimental/libbox/debug.go:13` |
| `gofmt -l <изменённые файлы>` | пусто |
| `make -f Makefile.lx lx-build` | успешно, собран `sing-box` (`1.15.0-lx.1`) |
| `./sing-box check -c /tmp/dht-check.json` (с `sniffer: ["dht"]` и `protocol: "dht"`) | exit 0 |
| `make -f Makefile.lx lx-check` | все примеры `lx-test/config/*.json` прошли |
| `make -f Makefile.lx lx-docs-check` | `0 finding(s) in 907 file(s)` |

Примечание: `go build ./...` без тегов падает на линковке `experimental/libbox/oomprofile`
(`invalid reference to runtime/pprof.parseProcSelfMaps`) — это вне затронутых пакетов; каноническая
сборка `lx-build` с `-checklinkname=0` успешна.

## Живой прогон (бинарь `sing-box`, `direct` inbound, UDP)

Конфиг: `direct` inbound `127.0.0.1:39001` (UDP) с `override_address: 127.0.0.1`,
`override_port: 39000` (локальный UDP echo), `log.level: debug`, правило
`{"inbound":["dht-in"],"action":"sniff","timeout":"1s"}` (дефолтный список снифферов) и
`{"protocol":"dht","outbound":"dht-out"}`, `final: "other-out"`. Каждый сценарий отправлен с
нового UDP-сокета (отдельный поток).

Получено в логе:

```
router: sniffed packet protocol: dht
router: match[1] protocol=dht => route(dht-out)
```

для трёх векторов: KRPC ping, ответ `r` с `id`/`token`/`values` и ошибка `e` — по 3 строки
`sniffed packet protocol: dht` и 3 попадания в `protocol=dht`; все 6 датаграмм дошли до echo.

Не-DHT UDP:

```
router: sniffed packet protocol: dns
router: sniffed packet protocol: quic, domain: www.google.com, client: chromium
```

DNS и QUIC ушли в `other-out`, метки `dht` нет. Bencode-ответ трекера
`d8:intervali1800e5:peers6:abcdef12:tracker id1:xe` остался без имени и ушёл в `other-out`.

**Witness (P5 FEATURE 016):** живой прогон выше + юнит/перекрёстные тесты
`TestSniffDHT`, `TestSniffNotDHT`, `TestDefaultPacketOrderLX`, `TestDefaultPacketSniffersLX`.
**Mutation:** убрать проверку `t`/`y`/20-байтного `id` или принимать хвост — тогда bencode-ответ
трекера или произвольный словарь начнёт матчиться как `dht`.

## Повторная проверка после переноса на актуальный `lx-1.15` (2026-12-31)

Ветка перенесена на `dae81feb1` (было 421 изменение апстрима с `87615c3fa`). Код применился без
конфликтов; конфликт в `SPECS/README{,.ru}.md` разрешён перенумерацией задачи в **222** (номер 212
занят задачей `212-WG_CHAIN_IPV4_FIRST`), ссылки и заголовки обновлены.

| Проверка | Результат |
|---|---|
| `go test ./common/sniff/ ./route/... -count=1` | зелёный (`common/sniff 3.0s`, `route 8.4s`, `route/rule 0.008s`) |
| `go test -race ./common/sniff/ -run "TestSniffDHT\|TestSniffNotDHT\|TestDefaultPacketOrderLX"` | зелёный |
| `go vet ./common/sniff/ ./route/...` | чисто |
| `gofmt` (go1.27.5) по всем `*.go` | чисто |
| `make -f Makefile.lx lx-check` | собрано `sing-box 1.15.0-lx.1` (go1.27.5), все `lx-test/config/*.json` прошли |
| `make -f Makefile.lx lx-docs-check` | `0 finding(s) in 935 file(s)` |
| живой прогон `direct` inbound | 4 KRPC-вектора (ping, ответ с token/values, error, announce_peer) → `sniffed packet protocol: dht` и `protocol=dht => route(dht-out)`; 5-й пакет — bencode-ответ трекера — без имени; echo получил все 5 датаграмм |
| `go build ./...` без тегов | как и до патча, падает на линковке `experimental/libbox/internal/oomprofile` в `experimental/boxdd` (`invalid reference to runtime/pprof.parseProcSelfMaps`); вне затронутых пакетов |

## Полевой прогон в QEMU VM (2026-12-31)

Проверка в изолированной Alpine Linux 3.25.1 VM (QEMU/KVM, kernel 7.3.9-virt, virtio-net) с
бинарями из этой ветки:

- `tun` inbound: `172.19.0.1/30` + `fdfe:dcba:9876::1/126`, `auto_route: true`,
  `route.auto_detect_interface: true`; правила `inbound: [tun-in] -> action: sniff` и
  `protocol: dht -> outbound: dht-out`, `final: other-out`;
- внутри VM установлен и запущен настоящий `transmission-daemon 4.1.5` (DHT включён, peer-port
  51413) с выходом в интернет через QEMU user-net; дополнительно проверены DNS и HTTPS
  (`curl https://example.com`);
- результат в логе sing-box: реальные DHT-пакеты Transmission (включая bootstrap на
  `212.129.33.59:6881` и IPv6-узел) дали `sniffed packet protocol: dht`,
  `protocol=dht => route(dht-out)` и `outbound/direct[dht-out]`; DNS получил `protocol: dns` и
  ушёл в `other-out`; TCP TLS (`ip4.transmissionbt.com`) — `sniffed protocol: tls` и `other-out`;
  ни один не-DHT поток не был помечен как `dht`.

Полевой прогон на физическом роутере с боевым LAN/tun-трафиком всё ещё не делался.

## Ограничения

- UDP-сниффер видит только первую датаграмму потока: поток, начатый не-KRPC пакетом (ответ
  трекера, обрезок, случайный `d`), остаётся без имени.
- Это не router-run и не релиз: задача в статусе `I`; проверено юнитами, сборкой и прогоном через
  `direct` inbound на loopback.
- `id` в `a`/`r` обязателен (валидный KRPC его содержит); имя метода `q` намеренно без белого
  списка.

## Имя `bittorrent` вместо `dht` (2027-01-01)

Всё, что выше, описывает первую редакцию: сниффер ставил отдельное имя `dht`. По решению владельца
проекта отдельное имя не вводится, сниффер ставит апстримное `bittorrent`. Причины — в
[SPEC](SPEC.ru.md#why): DHT и данные торрент-клиента должны идти одним маршрутом, идут с одного
UDP-порта одним потоком, а правило `protocol: bittorrent` из существующих конфигов начинает ловить
DHT без правки.

Что изменилось в коде:

- `common/sniff/dht_lx.go` ставит `C.ProtocolBitTorrent`; разбор пакета не менялся.
- `constant/protocol.go` возвращён к базе: `ProtocolDHT` убран.
- `route/rule/rule_action.go`: своей ветки по имени нет, `sniff.DHT` добавлен одной помеченной
  строкой в апстримный `case C.ProtocolBitTorrent`. `"sniffer": ["dht"]` — ошибка загрузки.
- `route/route.go`: `sniff.DHT` остался в блоке `sniff-lx` до `sniff.UTP`.
- `docs/configuration/route/sniff{,.zh}.md` возвращены к базе: строки `dht` нет.
- Новый тест `route/rule/rule_action_sniff_lx_test.go`: явное имя `bittorrent` запускает сниффер
  DHT, имя `dht` отвергается.

| Проверка | Результат |
|---|---|
| `go test -tags "$LX_TAGS" ./common/sniff/ ./route/... -count=1` на `dae81feb1` с правками | зелёный (`common/sniff`, `route`, `route/rule`) |
| `go vet -tags "$LX_TAGS" ./common/sniff/ ./route/... ./constant/` | чисто |
| `gofmt -l` по изменённым файлам | пусто |
| `make -f Makefile.lx lx-docs-check` | замечаний к изменённым файлам нет (в рабочей копии без сабмодулей остаются только ссылки в `submodules/`) |

Живые прогоны из разделов выше сделаны с именем `dht` и показывают, что сниффер узнаёт пакеты
настоящего клиента. С именем `bittorrent` живого прогона не было: имя проверено юнит-тестами и
тестами порядка. Прогон с торрент-клиентом за роутером остаётся открытым пунктом задачи.
