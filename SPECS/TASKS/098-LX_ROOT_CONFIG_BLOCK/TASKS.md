# TASKS: 098 — LX_ROOT_CONFIG_BLOCK

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] 1. PLAN/TASKS; status O in SPEC and Roadmap
- [x] 2. `option/lx.go`: block types, `ResolveLX` (aliases, validation with full paths, canonicalisation), a line in `options.go`, deprecated comments in `route.go`, masque `IdleTimeout` → pointer
- [x] 3. `box_lx.go` + a line in `box.go`: resolve, warnings to the log, `*LXResolved` in the context; `route/router.go` reads the idle fields from the context; tick and stub error texts → `lx.wg.*`, the stub rejects `lazy_build`/`build_max`
- [x] 4. `protocol/masque`: `idleWindow(node, global)` — priority node > `lx.masque.idle_timeout` > off; an explicit node `"0"` turns it off
- [x] 5. `daemon/instance.go`: resolve before `captureRunningConfig` — the canonical block in running-config
- [x] 6. Tests: `option/lx_test.go` (parsing, rules, aliases ×4, canonicalisation, `naive` rejected), router (both inputs give the same tick; stub gate), masque (priority ×3), running-config (canonical `lx`); `lx-test/config/lx_block.json` + `lx-check` over all configs
- [x] 7. `go build` without tags and with `LX_TAGS`; `go test` (with `-ldflags "-checklinkname=0"`) of packages `option`, `route`, `protocol/masque`, `daemon`, `protocol/wireguard`; `gofmt` of lx files; `lx-test` stands
- [x] 8. Docs: `lx-config(.ru).md` (section "The `lx` block", deprecated on the old keys, §0), `lx-energy(.ru).md`, FEATURE 008/009, changelog; IMPLEMENTATION_REPORT
- [x] 9. Status I; review 2026-09-24 (stale masque `idle_timeout` lines in protocols-transports and a build_libbox comment fixed); notify the LxBox/launcher sessions about the move to `lx.*` before the aliases are removed
