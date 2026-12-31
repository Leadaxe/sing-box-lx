# TASKS: 222 — DHT_SNIFFER

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] 1. Спека, план, фича, роадмап и индекс фич
- [x] 2. `common/sniff/dht_lx.go`: парсер bencode KRPC без аллокаций
- [x] 3. `constant/protocol.go`: `ProtocolDHT` под `lx:begin sniff-lx`
- [x] 4. `route/route.go`: `sniff.DHT` в дефолтном UDP-списке после `SIP`, до `UTP`
- [x] 5. `route/rule/rule_action.go`: имя `dht` в `sniffer`
- [x] 6. `common/sniff/dht_lx_test.go`: позитив/негатив/обрезка/случайность/без аллокаций
- [x] 7. Перекрёстные тесты порядка в `common/sniff` и `route` не ломают остальные снифферы
- [x] 8. `go test ./common/sniff/ ./route/...`, `go vet ./...`, `gofmt`, `lx-build`, `sing-box check`
- [x] 9. Живой прогон через `direct` inbound бинаря: DHT -> `protocol=dht`, DNS/QUIC не `dht`
- [x] 10. Доки: FEATURE 016, `docs-lx/lx-sniff`, `docs-lx/lx-config`, таблица sniff, README, changelog
- [x] 11. `make -f Makefile.lx lx-docs-check` чистый; отчёт о реализации заполнен
