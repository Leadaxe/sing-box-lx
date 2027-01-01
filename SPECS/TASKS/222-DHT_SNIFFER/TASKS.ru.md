# TASKS: 222 — DHT_SNIFFER

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] 1. Спека, план, фича, роадмап и индекс фич
- [x] 2. `common/sniff/dht_lx.go`: парсер bencode KRPC без аллокаций, ставит `bittorrent`
- [x] 3. `route/route.go`: `sniff.DHT` в дефолтном UDP-списке до `UTP`
- [x] 4. `route/rule/rule_action.go`: `sniff.DHT` под именем сниффера `bittorrent`
- [x] 5. `common/sniff/dht_lx_test.go`: позитив/негатив/обрезка/случайность/без аллокаций
- [x] 6. Перекрёстные тесты порядка в `common/sniff` и `route` не ломают остальные снифферы
- [x] 7. `route/rule/rule_action_sniff_lx_test.go`: явное имя `bittorrent` запускает DHT, `dht` отвергается
- [x] 8. `go test ./common/sniff/ ./route/...`, `go vet`, `gofmt`
- [x] 9. Доки: FEATURE 016, `docs-lx/lx-sniff`, `docs-lx/lx-config`, README, карта архитектуры, changelog
- [x] 10. `make -f Makefile.lx lx-docs-check` чистый; отчёт о реализации заполнен
- [ ] 11. Живой прогон с именем `bittorrent`: торрент-клиент за роутером
