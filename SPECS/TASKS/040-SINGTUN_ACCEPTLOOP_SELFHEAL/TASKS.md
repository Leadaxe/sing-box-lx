# TASKS — 040-SINGTUN_ACCEPTLOOP_SELFHEAL

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Submodule `submodules/sing-tun` at upstream `2d9b8aed5fe2` + `replace` in go.mod; the core builds without edits — identical (sanity)
- [x] Patch `stack_system.go`: closing flag, atomic `tcpPort`/`tcpPort6`, `acceptLoop` self-healing (warn + relisten + counter)
- [x] Red/green test: killing the listener bypassing `System.Close` → recovery; red on the upstream code confirmed by a run (FAIL 5s timeout)
- [x] Regression: a regular `System.Close()` — no warn/recoveries (`TestSystemAcceptLoopQuietOnClose`)
- [x] `go build ./...` of the core with replace; `gofmt -l` clean; `go test -race -count=5` green; the fork's full test suite green
- [x] Adjust per the results of the LxBox workflow audit: all 16 static scenarios refuted → the plan to catch the trigger = fdsan FATAL on the device (a task in the LxBox repo, chip created)
- [x] Docs: HOTFIXES register row + changelog section v1.14.0-lx.17-rc.4 (the tag was not cut)
- [x] Device run (AAR + LxBox) — SPEC §4 criterion: confirmed by live recoveries on the device (see the SPEC header)
- [x] 2026-12-01, lex incident: `EMFILE` and related `Accept` errors — wait with a pause on the same listener; relisten repeats while the stack is alive (`stack_system.go`, `stack_system_selfheal_{nonwindows,windows}.go`)
- [x] Tests `stack_system_selfheal_unix_test.go`: red on the previous patch code, green on the new one (`go test -race -count=3`); `go vet` under linux, build under windows
- [x] Pause between repeated listener recreations without accepted connections (not covered by a test)
- [x] Bump of the `submodules/sing-tun` gitlink in the superproject (`92e253b`, not pushed)
- [x] `lx-ci` step: the fork's `TestSystemAcceptLoop*` tests on a Linux runner under `-race`
- [ ] Push the submodule, then the superproject; a line in the next release's changelog
- [x] Fork tests on Linux: NanoPi (arm64, kernel 6.1), a test binary without tun — the new code is green, the previous one is red
- [ ] Live run of the core on the router: tun + `ulimit -n` below the working connection count, TCP comes back without a restart
