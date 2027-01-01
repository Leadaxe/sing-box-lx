# TASKS: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. Spec, plan, feature, roadmap and feature index
- [x] 2. `common/sniff/dht_lx.go`: allocation-free bencode KRPC parser, sets `bittorrent`
- [x] 3. `route/route.go`: `sniff.DHT` in the default UDP list before `UTP`
- [x] 4. `route/rule/rule_action.go`: `sniff.DHT` under the sniffer name `bittorrent`
- [x] 5. `common/sniff/dht_lx_test.go`: positive/negative/truncation/random/no-alloc
- [x] 6. Cross-order tests in `common/sniff` and `route` keep the other sniffers intact
- [x] 7. `route/rule/rule_action_sniff_lx_test.go`: the explicit name `bittorrent` runs DHT, `dht` is refused
- [x] 8. `go test ./common/sniff/ ./route/...`, `go vet`, `gofmt`
- [x] 9. Docs: FEATURE 016, `docs-lx/lx-sniff`, `docs-lx/lx-config`, README, architecture map, changelog
- [x] 10. `make -f Makefile.lx lx-docs-check` clean; implementation report filled
- [ ] 11. Live run with the name `bittorrent`: a torrent client behind a router
