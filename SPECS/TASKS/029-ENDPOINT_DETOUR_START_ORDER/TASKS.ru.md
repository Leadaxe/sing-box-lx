# TASKS: 029 — ENDPOINT_DETOUR_START_ORDER

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] Локализация: stack-trace repro → резолв в конструкторе через egress-каст
- [x] Фикс A: обернуть `common.Cast[dialer.UDPListener]` в `if options.Detour == ""`
- [x] Фикс B: `dialer.InitializeDetour(w.outboundDialer)` в `Start(StartStateStart)`
- [x] Red/green стенд: `test/wireguard_detour_order_lx_test.go` (потребитель раньше провайдера)
- [x] Регресс: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) юниты + [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) стенд
- [x] gofmt/vet/build lx-теги
- [x] Changelog `#### v1.14.0-lx.12-rc.2`
- [x] SPECS/README.md: строка 029
- [x] Field-тест на устройстве (сломанный порядок + AWG-over-AWG) — не проводился; в поле с `v1.14.0-lx.13` без жалоб, снят владельцем 2026-09-24
