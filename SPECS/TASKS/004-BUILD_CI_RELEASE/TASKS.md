# TASKS — 004-BUILD_CI_RELEASE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

> ⚠️ **Superseded.** `with_tailscale` is in `LX_TAGS` since 2026-09-04 (lx.31) and in the Android AAR since lx.38; the lists below that drop it describe the first iteration. Current state: [SPEC.md](SPEC.md) §2.1. Upstream is synced by a manual `git merge upstream/stable`; the `lx-rebase.yml` auto-rebase described below was removed on 2026-12-10, drift is measured by the runbook ([SPEC.md](SPEC.md) §2.3). On the 1.15 line the AAR is built by `make -f Makefile.lx lx-libbox` (sing-ffi) instead of `build_libbox`/gomobile, and `with_gvisor` is gone.

## Build (desktop)
- [x] `Makefile.lx`: `lx-build` (output `sing-box`), `LX_TAGS`, `LX_LDFLAGS`, version `-lx.N`
- [x] `LX_TAGS` → client feature set (`DEFAULT_BUILD_TAGS` minus tailscale/ccm/ocm/acme) + `with_purego` + `with_xhttp,with_awg`
- [x] `LX_LDFLAGS` += `-checklinkname=0` (otherwise the link fails on `badtls`/`crypto/tls`)
- [x] `lx-print-tags` — a single source of truth for CI/release (no duplicated tag string)

## Build (Android libbox AAR)
- [x] `cmd/internal/build_libbox/main.go`: `with_xhttp,with_awg` in `sharedTags` + drop `with_tailscale` (`lx:` markers) → both AAR variants
- [x] CI builds `libbox.aar` + `libbox-legacy.aar` green (NDK r28 + OpenJDK 17 + gomobile) — confirmed in release v1.13.13-lx.3 (job `build android` = success)
- [x] `Libbox.version()` returns `-lx.N`; AARs (libbox-1.13.13-lx.3.aar + legacy) published in the Release

## CI
- [x] `lx-ci.yml` triggers: push/PR (paths-ignore docs) + `workflow_dispatch`; `concurrency: cancel-in-progress`
- [x] **push/PR — cheap:** `lint` (go vet of lx packages + gofmt of lx files) + `build-check` (1 native `full` build + `check`, baseline binary + negative check)
- [x] **`workflow_dispatch` — heavy (manual):** `cross` `{linux,darwin,windows}×{amd64,arm64}` on the full `LX_TAGS` + `android` (`make lib_android`); not run on push
- [x] submodule init (`submodules: recursive`) + `fetch-depth: 0` in all jobs
- [x] Green `lint`+`build-check` run on push (confirmed); `cross` ×6 + `android` AAR — green in the release run of v1.13.13-lx.3 (cronet/naive/purego on all 6)

## Auto-rebase
- [x] `lx-rebase.yml`: fetch upstream tags → pick the newest **stable** one (`^v[0-9]+\.[0-9]+\.[0-9]+$`) → rebase in CI
- [x] Success + build → branch `lx-rebase/<tag>` + PR; conflict/build failure → issue with the diff of `// lx:` zones; up to date → no-op
- [x] No automatic force-push to `lx` (we push only to `lx-rebase/<tag>`); PR/issue; `schedule` (weekly) + `workflow_dispatch`
- [x] Demo `workflow_dispatch` run (tag=v1.13.13 → "up to date", 0 side effects). The PR path needs the "Allow Actions to create PRs" checkbox (otherwise it falls back to an issue)

## Releases
- [x] `lx-release.yml`: on tag `v*-lx.*` → desktop cross-build, zip, checksums, GitHub Release
- [x] job `build_android` → `libbox-<ver>.aar` + `libbox-legacy-<ver>.aar` in the Release
- [x] Release notes: upstream base + `with_xhttp`/`with_awg` + `LX_TAGS` (via `lx-print-tags`) + AAR
- [x] Verify the release end to end — **v1.13.13-lx.3 published** (6 desktop + 2 AAR + SHA256SUMS, all green). Root of the 403: Workflow permissions = Read/write

## Closing
- [x] DoD: green CI matrix (desktop ×6 + AAR) — release v1.13.13-lx.3
- [x] IMPLEMENTATION_REPORT.md
- [x] Status → `C` (SPEC.md header + Roadmap)
