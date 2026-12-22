# PLAN: 004 — BUILD_CI_RELEASE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

> ⚠️ **Superseded.** `with_tailscale` is in the desktop `LX_TAGS` since 2026-09-04 (lx.31), so "minus `tailscale`" below no longer holds. Current state: [SPEC.md](SPEC.md) §2.1. Upstream is synced by a manual `git merge upstream/stable`; the `lx-rebase.yml` auto-rebase described below was removed on 2026-12-10, drift is measured by the runbook ([SPEC.md](SPEC.md) §2.3). On the 1.15 line the AAR is built by `make -f Makefile.lx lx-libbox` (sing-ffi) instead of `build_libbox`/gomobile, and `with_gvisor` is gone.

## 1. Files

| File | Type | Changes |
|------|------|---------|
| `Makefile.lx` | addition (from 001) | `lx-build` + new `lx-print-tags`; `LX_TAGS` = client feature set (upstream minus `tailscale`/`ccm`/`ocm`/`acme`) + `with_purego` + our 2; `LX_LDFLAGS` += `-checklinkname=0` |
| `cmd/internal/build_libbox/main.go` | upstream edit (`lx:` marker, §3.3) | `with_xhttp,with_awg` in `sharedTags` → included in `libbox.aar` (SDK23) and `libbox-legacy.aar` (SDK21) |
| `.github/workflows/lx-ci.yml` | extension (from 001) | full-tag OS×ARCH matrix (CGO=0) + feature toggle + `go vet` + job **`android`** (`make lib_android`) |
| `.github/workflows/lx-rebase.yml` | **new** | schedule/dispatch: fetch upstream tags → rebase → build → PR/issue |
| `.github/workflows/lx-release.yml` | extension | on tag `v*-lx.*`: desktop cross-build (via `Makefile.lx`, no tag duplication) + job **`build_android`** (AAR) → zip/checksums/GitHub Release |
| `lx-test/config/xhttp_reality.json`, `awg2_basic.json` | from 002/003 | Used in CI `check` |

## 2. Version / ldflags

`LX_LDFLAGS = -X github.com/sagernet/sing-box/constant.Version=<upstream>-lx.<N> -checklinkname=0 -s -w -buildid=`. `<N>` is the counter of lx releases on top of the upstream tag. **`-checklinkname=0` is required** for the full tag set (`badlinkname` → `go:linkname` into `crypto/tls` via `common/badtls`; Go 1.24 blocks it without the flag). The AAR is versioned separately: `build_libbox` takes `git describe`, so both workflows create/update a tag before building the AAR.

**Tag sets (two different ones, by build type):**
- Desktop (cross, `CGO_ENABLED=0`): `release/DEFAULT_BUILD_TAGS` **minus `tailscale`/`ccm`/`ocm`/`acme`** + `with_purego` + `with_xhttp,with_awg` → `Makefile.lx` `LX_TAGS`.
- AAR (gomobile, NDK/CGO): upstream `build_libbox` mobile set **with `with_tailscale` + `ts_omit_*`** (`// lx:tailscale`, since lx.38; before that — minus, `lx:no-tailscale`) + `with_xhttp,with_awg`. We do not add `with_purego`/`with_acme` — those are desktop/server tags.

## 3. Auto-rebase (lx-rebase.yml) — logic

```
fetch upstream --tags
latest = max(stable tags)
if base(lx) == latest: exit "up to date"
git checkout -b lx-rebase/$latest lx
git rebase $latest        # conflicts → collect the diff of // lx: zones, open an issue, stop
make lx-build && go vet && sing-box check ...   # failed → issue
push origin lx-rebase/$latest ; gh pr create
```

## 4. Order of work

1. `Makefile.lx`: full `LX_TAGS` + `-checklinkname=0` + `lx-print-tags`; `build_libbox` — feature tags in the AAR.
2. `lx-ci.yml`: full-tag OS×ARCH matrix + feature toggle + job `android`.
3. `lx-release.yml`: desktop cross-build (via `Makefile.lx`) + job `build_android` → publish desktop archives + AAR.
4. `lx-rebase.yml` (first `workflow_dispatch`, then cron).
5. Demo run of the rebase workflow on the current tag.

## 5. Risks

- **`-checklinkname=0`** (RESOLVED): without it the full set does not link (`badtls`/`crypto/tls`). Confirmed locally for linux/amd64 and windows/arm64; the other 4 targets are verified by the CI matrix.
- **`with_naive_outbound` via cronet** pulls the prebuilt `cronet-go/lib/<os>_<arch>` — if a target has no prebuilt, naive will not build there → drop naive on that platform (or from the set entirely). The CI matrix checks this.
- **AAR build**: requires NDK r28 + OpenJDK 17 + gomobile (`make lib_install`); `build_libbox.checkJavaVersion()` expects strictly `openjdk 17`. The AAR version is `git describe`, so the tag must exist in the checkout.
- Auto-rebase onto **alpha/beta** tags is undesirable — filter stable only (`vX.Y.Z` without suffixes).
- `git submodule` in CI — do not forget `--init --recursive` and the pin (needed both for `with_awg` and for the AAR).
