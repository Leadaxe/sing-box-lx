# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] NanoPi stand 2026-12-19: "connected, then dropped" behind `sniff` on every stack; a
      `reject` above `sniff` gives a refusal in 3–4 ms.
- [x] The scope from the owner (2026-12-19).
- [x] ALGORITHM.md, SPEC.md, PLAN.md, FEATURE 023 — drafts.
- [x] The owner approves the algorithm, the open points of ALGORITHM §8 included (2026-12-19).
- [x] `option/lx_fast_fail.go`: the forms, the errors, the cross check, the canonical form; tests.
- [x] `route/fast_fail_lx.go`: the judgement, the group resolution, the lookahead, the log line.
- [x] The facts of the outbounds: `wireguard` (and the `allowed_ips` getter in the transport),
      `openvpn` client, `openconnect`.
- [x] The `// lx: SPEC 187` edits: `route/route.go` (3 blocks, 3 lines), `option/rule_action.go`,
      `option/rule.go`, `route/rule/rule_action.go`, `route/router.go` — separate commits.
- [x] Early pass tests S1–S20 with the rule numbers in the names (S9 through an empty first
      datagram, the same return as a two-packet QUIC hello); red with the `route/route.go`
      insertions removed together, not one by one.
- [x] The [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) counters under fast-fail (H1–H4).
- [ ] A `PreMatch` benchmark with and without fast-fail; decide on the `route/router.go` edit.
- [x] `go vet`, `gofmt`, the packages green with `LX_TAGS` and without tags; the openvpn and
      openconnect tests added to lx-ci.
- [ ] NanoPi stand by the matrix of 2026-12-19, after telling the owner.
- [ ] L×Box on the Android emulator, `system` stack: TCP and the ICMP of UDP.
- [ ] `docs-lx/lx-config.md` / `.ru.md`, the changelog line, the FEATURE status, the Roadmap,
      the feature index.
