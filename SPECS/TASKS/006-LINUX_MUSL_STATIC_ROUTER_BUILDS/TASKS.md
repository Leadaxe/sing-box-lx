# TASKS — 006-LINUX_MUSL_STATIC_ROUTER_BUILDS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## CI: musl-linux job
- [x] `lx-release.yml`: new job `build_linux_musl`, matrix amd64/arm64/armv7(GOARM=7)/mipsle(GOMIPS=softfloat)
- [x] Clone cronet-go at `.github/CRONET_GO_VERSION` + submodules; regenerate keyring
- [x] Cache + download the Chromium **musl** toolchain (`cmd/build-naive … --libc=musl`); set env
- [x] Build: `CGO_ENABLED=1`, tags `LX_TAGS` with `with_purego`→`with_musl`, `with_naive_outbound` kept
- [x] Remove the `linux/*` rows from the old `build` job; `release.needs` += `build_linux_musl`

## Naming + notes
- [x] Assets: `linux-amd64`, `linux-arm64`, `linux-armv7`, `linux-mipsle-softfloat` (without the `-musl` suffix)
- [x] `notes.md`: a section about the router musl-static arches + that naive is kept

## Acceptance
- [x] YAML validation (actionlint/syntax)
- [x] `workflow_dispatch` run; green musl builds
- [x] In the logs: `file` → statically linked, `strings|grep libdl.so.2` → 0
- [x] (if possible) run armv7/arm64 under qemu-user — `sing-box version` without a loader error
- [x] mipsle: confirm musl+naive; otherwise fallback `_OTHERS` without naive (record it)

## Closing
- [x] IMPLEMENTATION_REPORT.md, DoD
- [x] `SPECS/README.md` roadmap row → C
- [x] Reply in issue #1 (Dr4tez): armv7+arm64 musl-static with naive, asset names; Win7 naive is impossible
- [x] Production release `v1.13.13-lx.7` (waits for the user's OK) — released
