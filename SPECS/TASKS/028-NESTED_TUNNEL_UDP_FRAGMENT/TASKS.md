# TASKS: 028 — NESTED_TUNNEL_UDP_FRAGMENT

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Fix: `UDPFragmentDefault = true` in `protocol/wireguard/endpoint.go`
      (NewEndpoint + CreateDialer)
- [x] Fix: `UDPFragmentDefault = true` in `protocol/masque/outbound.go`
- [x] Unit tests of the DF flag: `common/dialer/udp_fragment_lx_test.go` +
      per-OS helpers (darwin/linux/other)
- [x] An e2e stand: `test/wireguard_detour_lx_test.go` (AWG-over-AWG, fits +
      fragments) + the submodule replace in `test/go.mod`
- [x] Docs: lx-config §MTU (EN+RU) — a note about the removed DF
- [x] Changelog: `#### v1.14.0-lx.12`
- [x] SPECS/README.md: the 028 row in the Roadmap
- [x] gofmt/go vet/a build with the lx tags
- [x] A field test on CPH2411 — was not run; in the field with `v1.14.0-lx.13` with no complaints, dropped by the owner 2026-09-24
