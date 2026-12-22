# TASKS: 058 — GET_URL_VIA_OUTBOUND

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Stage 1 — wire

- [x] `started_service.proto`: `rpc GetURLViaOutbound` + three messages inside `lx:begin/end lx_command`
- [x] `make -f Makefile.lx lx-proto`, check idempotence and revert the non-SPEC noise
- [x] Check that the `wireguard-go` submodule is not polluted by gofumpt (see memory)

## Stage 2 — core

- [x] Handler `GetURLViaOutbound` in `started_service_command_lx.go`:
      tag resolution (outbound → endpoint), maxBytes clamp, a client per call,
      certificate store under `C.IsAndroid`, httptrace for remoteAddr,
      LimitReader+truncated, Variant B
- [x] Stub in `started_service_command_lx_stub.go`

## Stage 3 — libbox

- [x] `HTTPHeaders` (builder) + `GetURLResult` (getters) + `GetURLViaOutbound`
- [x] Check that no method returns a bare string/slice ([SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md))

## Stage 4 — tests

- [x] Resolution in both managers (outbound and endpoint)
- [x] Non-2xx → `error == ""`, status/body/Content-Type filled
- [x] maxBytes clamp: 0 → default; > ceiling → ceiling; body > limit → truncated
- [x] Variant B: unknown tag / dial refusal / timeout → payload error, `(resp, nil)`
- [x] Not STARTED → transport error
- [x] Call cancellation aborts a hanging fetch
- [x] The urltest history did not change after the call
- [x] Stub test: `Unimplemented` without the tag

## Stage 5 — builds

- [x] `go build ./daemon/... ./experimental/libbox/...` with the tag and without it
- [x] `go vet` + `gofmt` on the changed files
- [x] The full binary with LX tags, `check -c lx-test/config/minimal.json`

## Stage 6 — release

- [x] Changelog section
- [x] Bilingual release notes in `docs-lx/releases/`
- [x] Update the status in SPEC/FEATURE/Roadmap
- [x] Upstream drift checked against the merge-base (the only subject
      `Fix oomkiller service stub build` is already absorbed — not taken)
- [x] Push the branch → tag `v1.14.0-lx.25-rc.1` → check `gh run list` — the tag is released

## Field check (after the AAR)

- [x] `https://1.1.1.1/cdn-cgi/trace` through a vless outbound and through a WG endpoint — not checked, dropped by the owner 2026-09-24
- [x] HTTPS on Android without custom roots in the config — not checked, dropped by the owner 2026-09-24

## Addition 2026-11-29 — response headers and redirects (§2.4)

- [x] proto: `responseHeaders`, `headersTruncated`, `redirects` (`GetURLRedirect`) in the response
- [x] daemon: headers of the final response and of the steps, a shared budget of 16 KiB (the final response first, a pair that does not fit is skipped whole)
- [x] libbox: `Headers()`, `HeadersTruncated()`, `Redirects()`; types `HTTPHeader`, `GetURLRedirect`
- [x] Units of daemon and libbox, `-race`; build with tags and without
- [x] Live check through WARP: `cdn-cgi/trace`, redirects `http://github.com`, `http://google.com`
- [x] Release — `v1.14.4-lx.39`
