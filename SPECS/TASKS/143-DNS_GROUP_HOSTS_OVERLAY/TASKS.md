# TASKS: 143 — DNS_GROUP_HOSTS_OVERLAY

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [013-DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md) · plan — [PLAN.md](PLAN.md)

- [x] 1. SPEC/PLAN/TASKS; the owner's decision 2026-10-30: the `hosts` key, `servers` is required
- [x] 2. The `hosts_test.go` tests, edits to `group_test.go` / `conntest_lx_test.go` — they fail before the change
- [x] 3. `option/dns.go` (the `Hosts` field), `group.go` (validation, dependencies, the layer call), `hosts.go` (the layer), `conntest_lx.go`; the package tests are green with `-race`
- [x] 4. FEATURE 013, [SPEC 033](../033-DNS_GROUP_SERVER/SPEC.md) §2, lx-config EN/RU §5 (+ anchors in README/README.ru), Roadmap, FEATURES/README, changelog
- [x] 5. DoD: gofmt, vet, `go build ./...`, `sing-box check` with the §3 config of the SPEC
- [x] 6. IMPLEMENTATION_REPORT.md; status I
- [ ] 7. Field check: `wg.home` with IPv4 + IPv6 through the group on a device/router — status D
