# TASKS — 008-B-AWG_JUNK_PARAM_VALIDATION

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Code
- [x] `device_awg.go`: `validateJunk(o)` — the only rule `jmin <= jmax`
- [x] Call `validateJunk` at the start of `awgIpcLines` (after IsSet)

## Test
- [x] `device_awg_test.go`: jmin>jmax → error + `require.NotPanics`; a valid triple `jc4/jmin40/jmax70` is ok; junk-off (header only) is ok
- [x] The existing `TestAwgIpcLinesUnsetHeadersOmitted` (`jc=4` without sizes) is not broken

## Acceptance (DoD)
- [x] `go build ./...` without tags — ok
- [x] `go build -tags "...,with_awg" ./cmd/sing-box` — ok
- [x] `go test -tags with_awg ./transport/wireguard/...` — green (7 ipc tests)
- [x] `gofmt -l` of the changed lx files — empty

## Closing
- [x] IMPLEMENTATION_REPORT.md, DoD
- [x] `SPECS/README.md` roadmap row 008
- [x] Commit (with a link), then a GH issue + a comment with the commit link + close — commit `2adaac46`, issue #3 closed with a comment linking to it
- [x] Folder `008-B-O-…` → `008-B-C-…` — done differently: the convention of a status in the folder name was cancelled
