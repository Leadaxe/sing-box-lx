# TASKS: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. Spec, plan, feature, roadmap and feature index
- [x] 2. `common/sniff/dht_lx.go`: allocation-free KRPC bencode parser
- [x] 3. `constant/protocol.go`: `ProtocolDHT` under `lx:begin sniff-lx`
- [x] 4. `route/route.go`: `sniff.DHT` in the default UDP list after `SIP`, before `UTP`
- [x] 5. `route/rule/rule_action.go`: `dht` name in `sniffer`
- [x] 6. `common/sniff/dht_lx_test.go`: positive/negative/truncation/random/no-alloc tests
- [x] 7. Cross-order tests in `common/sniff` and `route` keep other sniffers intact
- [x] 8. `go test ./common/sniff/ ./route/...`, `go vet ./...`, `gofmt`, `lx-build`, `sing-box check`
- [x] 9. Live run through the binary's `direct` inbound: DHT -> `protocol=dht`, DNS/QUIC not `dht`
- [x] 10. Docs: FEATURE 016, `docs-lx/lx-sniff`, `docs-lx/lx-config`, upstream sniff table, README, changelog
- [x] 11. `make -f Makefile.lx lx-docs-check` clean; implementation report filled
