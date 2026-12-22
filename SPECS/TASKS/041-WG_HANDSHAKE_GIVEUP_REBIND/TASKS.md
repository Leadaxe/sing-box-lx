# TASKS — 041-WG_HANDSHAKE_GIVEUP_REBIND

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## v1 (give-up rebind, rc.4)

- [x] submodule: the `giveUpRebind` state + `SetGiveUpRebind` + `handleHandshakeGiveUp` (device.go)
- [x] submodule: the hook call in the give-up branch of `expiredRetransmitHandshake` (timers.go)
- [x] submodule: tests `lx_giveup_selfheal_test.go` (harness + red/green) and `lx_giveup_rebind_test.go` (fresh/pinned port; debounce; disable = upstream parity)
- [x] core: `SetGiveUpRebind(true, ListenPort==0)` in `transport/wireguard/endpoint.go`
- [x] red run of the behaviour test on the base (submodule `d892107`, the fix stashed): timeout 20 s — RED
- [x] tests: `go test ./device/` (submodule) green; `go test -tags with_gvisor,with_awg ./transport/wireguard/ ./protocol/wireguard/` green
- [x] `gofmt -l` clean, `go vet` green, the full build with lx tags green
- [x] docs: Roadmap (SPECS/README) + HOTFIXES register (FEATURE.md, row 041 with a removal condition)
- [x] UPHOLD pass (a fresh judge, 5/5, betrayed 0, check-uphold OK), status C
- [x] field confirmation of v1: live `BindUpdate` in the dump `lxbox-dump-2026-08-01T18-49-34` (5/5 devices recreated, inbound flows) — but the 0–90 s window remained a complaint → v2

## v2 (early rebind + wake nudge)

- [x] submodule: the mechanism moved to `device/lx_giveup_rebind.go` (`selfHealRebind` with a trigger label in the log, `sessionProvablyDead`, `maybeEarlyGiveUpRebind`, the public `RebindIfSessionStale`)
- [x] submodule: the lx block of the early trigger in the retry branch of `expiredRetransmitHandshake` (timers.go)
- [x] red run of `TestEarlyRebindSelfHeal` on the v1 base (f007282, before the edits): timeout 20 s — RED; GREEN after the fix
- [x] submodule: units `lx_stale_rebind_test.go` — nudge stale/healthy/expired/down/pinned, shared debounce (a sliding window), threshold ≥3 attempts, fresh session = upstream parity, nudge races with Close/Down-Up under `-race`
- [x] core: forwarding of `RebindIfSessionStale` in `transport/wireguard/endpoint.go` (nil-safe)
- [x] core: `adapter.StaleRebindable` + `protocol/wireguard/endpoint_rebind_lx.go` (`RebindStale` with sleep gates) + gate tests on the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) harness
- [x] libbox: `CommandServer.RebindStaleEndpoints()` (`command_server_rebind_lx.go`, a mirror of `ResetNetwork`, a goroutine — does not block the caller)
- [x] tests: the full `go test ./device/` (submodule) + `go test -tags with_gvisor,with_awg ./transport/wireguard/ ./protocol/wireguard/ -race` green
- [x] `gofmt -l` clean on the lx files, `go vet` green (the warning in `debug.go` is upstream, it was there before the edits), the full build `-tags with_gvisor,with_awg,with_lx_command,with_lx_idle_suspend ./...` green (go1.25.5 darwin)
- [x] docs: SPEC checkboxes, PLAN v2, IMPLEMENTATION_REPORT v2; changelog debt for the release
- [x] UPHOLD pass v2 (a fresh judge, 6/6 with evidence, betrayed 0, 6 candidates refuted, check-uphold OK), status C
- [x] commit of the core + submodule (768398e12 + 1255464; push the submodule before the superproject)
- [x] field confirmation of the nudge on the complaint stand (CPH2411: sleep → unlock → ping green in the first seconds) — not performed; in the field with `v1.14.0-lx.17-rc.4` without complaints, lifted by the owner 2026-09-24
