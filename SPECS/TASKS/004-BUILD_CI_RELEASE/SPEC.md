# SPEC: 004 — BUILD_CI_RELEASE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | C (complete) |

Build a reproducible build/CI/release pipeline for `sing-box-lx`: cross-platform `sing-box` binaries and the Android `libbox.aar` with the client feature set (full upstream minus server/AI tags) + lx features (`with_xhttp`/`with_awg`), version `-lx.N`, and a sync path for new upstream releases (§2.3).

> 📖 Release procedure — [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md).
> Before any tag, upstream drift is checked and usually merged, and only then a release or
> prerelease is cut. Upstream is taken by a manual `git merge upstream/stable` (§2.3).

---

## 1. Problem / context

Every upstream sync can break the lx features, and without a checking pipeline the user is the first to see it. The cost of a downstream is N syncs a year and regular builds for 3 platforms. The pipeline catches the breakage before the release and builds a drop-in binary for the launcher.

## 2. Requirements

### 2.1 Build
- **Desktop binary `sing-box`** (drop-in for the launcher): target `make -f Makefile.lx lx-build`, output `sing-box`.
- **The `LX_TAGS` set** — the upstream feature set (`release/DEFAULT_BUILD_TAGS`) on the 1.15 line with the server tags included: `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` (owner's decision 2026-11-05, [155 §5](../155-UPSTREAM_MIGRATION_1_15/SPEC.md)). There is no `with_gvisor`: upstream removed gVisor. The upstream part = `quic/dhcp/wireguard/utls/clash_api/naive_outbound/openvpn/openconnect/ikev2 + badlinkname/tfogo_checklinkname0` + `with_purego` (CGO-free cross-build of `with_naive_outbound` via prebuilt cronet; the library is loaded at runtime → the archive must carry it, see §2.4) + the lx tags (`with_xhttp`, `with_awg`, `with_lx_command`, `with_lxd`, `with_lx_chain`, `with_trusttunnel`, `with_lx_impair`) + `with_tailscale` (since 2026-09-04, owner's decision: the tailscale endpoint/DNS transport/DERP in desktop and router binaries; pure Go, builds with `CGO_ENABLED=0` on all targets including mips/mipsle softfloat; the cost is size only, ~+13 MB darwin / ~+16 MB mips; it is in the AAR too since lx.38, see the `libbox.aar` bullet below). `Makefile.lx` is the single source of truth (`make -f Makefile.lx lx-print-tags`).
- **`LX_LDFLAGS` must contain `-checklinkname=0`** — otherwise `badlinkname`/`tfogo_checklinkname0` break the link (`common/badtls` uses `go:linkname` into `crypto/tls`, which Go 1.24 blocks). It mirrors upstream `experimental/libbox/ffi.json`.
- **Android `libbox.aar`**: `make -f Makefile.lx lx-libbox` (upstream's sing-ffi, NDK r28c + OpenJDK 17; `LX_FFI_PLATFORM=android` by default, `apple` builds the library for Apple platforms). It gives `libbox.aar` (SDK 24) and `libbox-legacy.aar` (SDK 21, without naive). The target makes a copy of upstream's `experimental/libbox/ffi.json` and applies our tag delta to it; the upstream file is not edited. The AAR tag set = the upstream mobile set, including `with_tailscale` + `ts_omit_*`, minus `LX_FFI_TAGS_REMOVE` (`with_clash_api`, `with_usbip`), plus `LX_FFI_TAGS_ADD` (`with_xhttp`, `with_awg`, `with_lx_command`, `with_lx_chain`, `with_lx_idle_suspend`, `with_trusttunnel`, `with_lx_impair`); both lists are in `Makefile.lx`. An NDK/CGO build, `with_purego` is not needed.
- Version `vX.Y.Z-lx.N` via ldflags (from [SPEC 001](../001-FORK_BOOTSTRAP/SPEC.md)); for the AAR — the same `LX_VERSION`, passed to sing-ffi as `VERSION`.

### 2.2 CI matrix
- **Trigger policy (a cheap run per commit).** Doc-only commits (`**.md`/`docs/**`/`SPECS/**`/LICENSE) do not start CI (`paths-ignore`). Every push/PR runs only the cheap jobs `lint` + `build-check`. The heavy `cross` (6 targets) and `android` (the libbox AAR) run only manually, on `workflow_dispatch` (`gh workflow run lx-ci.yml --ref lx` or the Actions → Run workflow button); they are not on push. A full cross-build plus both AARs on every release tag is guaranteed by `lx-release.yml` anyway. A series of quick pushes cancels stale runs (`concurrency: cancel-in-progress`).
- **`lint`** (push/PR): `go vet` over lx packages with full tags + `gofmt` only over lx files (`v2rayxhttp|_xhttp|_awg`, not the whole upstream tree).
- **`build-check`** (push/PR): one native build with `with_xhttp,with_awg` + `sing-box check` of the XHTTP/AWG configs (must pass); then a tagless baseline binary → `check minimal.json` (passes) + negative check (XHTTP/AWG2 configs without tags are rejected).
- **`cross`** (dispatch): `{linux, darwin, windows} × {amd64, arm64}`, full `LX_TAGS`, CGO=0 — checks that the full set + `with_purego` cross-builds everywhere.
- **`android`** (dispatch): `make -f Makefile.lx lx-libbox` (NDK r28c + JDK 17, sing-ffi) — the libbox AAR builds with the lx features.
- All jobs run with submodules (`submodules: recursive`) and `fetch-depth: 0` (for the `-lx` version via `git describe`).

### 2.3 Synchronization with upstream
- `lx` takes upstream by a manual `git merge upstream/stable`, not a rebase; `lx` is never force-pushed. It is done before every release tag by the ritual of [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md): the fork submodules first, the core second. Drift is measured by merge-base and only against `upstream/stable` ([CONSTITUTION §3.4](../../CONSTITUTION.md#34-synchronization-with-upstream)). Each sync is recorded in [051-UPSTREAM_MERGES](../051-UPSTREAM_MERGES/SPEC.md).
- There is no automatic sync. The auto-rebase workflow of the first design, `.github/workflows/lx-rebase.yml`, was removed on 2026-12-10 (see [HISTORY.md](HISTORY.md)); drift is measured by the runbook (§2, "Check whether upstream moved ahead") before every release tag.

### 2.4 Releases
- Tag `vX.Y.Z-lx.N` → artifacts: desktop archives (`sing-box` × 6 platforms) + `libbox-<ver>.aar` and `libbox-legacy-<ver>.aar`, a common `SHA256SUMS`.
- Release notes are assembled in `lx-release.yml` from a header (version + upstream base via `git describe`), a content block and a service tail:
  - content: `docs-lx/releases/v<version>.md` — hand-written bilingual notes in the LxBox format (TL;DR EN+RU, `<details>` blocks 🇬🇧/🇷🇺 with sections 🆕/🔧/🐛/🧰; template `docs-lx/releases/TEMPLATE.md`), required for a stable tag (otherwise `::warning::`); fallback for prereleases — the `#### v<version>` section of `docs-lx/lx-changelog.md`. Both sources are spliced with `sed r` (not through a heredoc — injection from the docs text);
  - tail: collapsed `<details>` — "📦 Binaries" (platform notes), "🤖 Android AAR", "🏷️ Standing features & build tags" (the full `LX_TAGS` via `lx-print-tags`) — and the "Previous release" footer (the previous `v*-lx*` tag by `creatordate`).

**Shipping libcronet (NaïveProxy / `with_purego`).** A purego binary does not contain cronet: the cronet-go loader looks for `libcronet.dll`/`.so`/`.dylib` in the executable's directory (then PATH / `LD_LIBRARY_PATH` / system paths), and `cronet.NaiveClient` calls `checkLibrary()` when the outbound is created — without the library a config with `naive` fails at startup ("cronet: library not found"). Hence the packaging contract per target:

| Target | naive | Library in the archive |
|--------|-------|------------------------|
| windows amd64/arm64 | ✅ purego | **`libcronet.dll` next to `sing-box.exe`** (the "Extract libcronet.dll" step) |
| darwin amd64/arm64 | ✅ static (CGO) | not needed — job `build_darwin` on `macos-latest`, `CGO_ENABLED=1`, tags without `with_purego` → `libcronet.a` is linked in (upstream `build_darwin` parity; amd64 is cross-built with CGO on the same arm64 runner). A purego variant for darwin is impossible: the dylib does not exist — the `cronet-go/lib/darwin_*` lib modules carry only the static `libcronet.a`, and upstream's `extract-lib` explicitly refuses darwin |
| windows-386 win7 / linux-mips | ❌ tag removed | not needed |
| linux musl ×4 ([SPEC 006](../006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md)) | ✅ static | not needed — `with_musl`, `libcronet.a` is linked in |

- **The extraction mechanism is from the lib module pinned in go.mod**, not upstream's `build-naive extract-lib`: `go mod download -json github.com/sagernet/cronet-go/lib/windows_<arch>@$(go list -m -f '{{.Version}}' …)` → `cp libcronet.dll`. It gives exactly the "purego bindings ↔ library" pair that go.mod resolves, with go.sum verification, without cloning cronet-go. (`extract-lib` resolves the *latest* commit of the cronet-go `go` branch — version skew against the bindings — and requires a clone + `GOSUMDB=off`; our mechanism does not depend on `.github/CRONET_GO_VERSION`, so drift of that file is harmless.)
- The same contract applies in the on-demand `lx-build.yml` job `binary` (linux/amd64 glibc purego): the artifact carries `libcronet.so` next to the binary.
- **The minimum macOS version is 13.0.** The `build_darwin` leg sets `MACOSX_DEPLOYMENT_TARGET=13.0`. Without the variable clang took the target from the runner's SDK, and the binary got a `minos` equal to the SDK version (26.0 in lx.44). 13.0 is the threshold of the static `libcronet.a`: all its object files are built for 13.0, so the target cannot be set lower. The threshold moves together with the `cronet-go` bump: check `otool -l libcronet.a`. The verify step compares the binary's `minos` via `otool`.
- The `build_darwin` verify step runs `sing-box check` with a naive config on the runner (arm64 natively, amd64 via Rosetta) — exactly the point (`box.New` → the naive outbound constructor) where a purego build without the library used to fail.
- **Legacy build for Intel Macs on macOS 10.13–12** — the asset `sing-box-<ver>-darwin-amd64-legacy-macos-10.13.tar.gz`, like upstream's `legacy_osx` leg. Upstream's patched Go (`.github/setup_go_for_macos1013.sh`: stock Go of the version in the script's `VERSION` line, currently `1.26.12`, plus three reverts from SagerNet/go; the toolchain is not rebuilt), `CGO_ENABLED=1`, `MACOSX_DEPLOYMENT_TARGET=10.13`. Tags — `LX_TAGS` minus `with_naive_outbound` and `with_purego`; everything else builds. It is built by additional steps in the amd64 `build_darwin` leg, not by a third leg: the macOS runner is scarce, and `release` waits for all legs. The target is duplicated in `CGO_CFLAGS`/`CGO_LDFLAGS` because `MACOSX_DEPLOYMENT_TARGET` is not part of the Go build cache key, and without this the step would have picked up the cgo objects of the main build for 13.0. Verify: `minos 10.13`, no naive in the tags, `version` and `check` on a config with vless+uTLS (on the runner, via Rosetta). The asset name is baked into the binary at link time (`-X …/lxd.releasePlatformOverride=darwin-amd64-legacy-macos-10.13`): by `goos/goarch` the platform passport would be named `darwin-amd64`, and a client updating the core by the passport would download the regular archive for macOS 13. Verify looks for this string in the binary. We do not build an arm64 legacy. This build does not read `go.version` (currently `go1.27.5`; [SPEC 049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) §2.4): the step checks that the Go in use is the one from the script's `VERSION`. The patches are tied to the Go 1.26 branch; the script gets the move to 1.27 together with upstream.

## 3. Acceptance criteria

- CI is green: on push/PR — the cheap `lint` + `build-check`; the full matrix (`cross` ×6 with the full `LX_TAGS` + `android` AAR) — manually on `workflow_dispatch`. Doc-only commits do not trigger CI; a release tag builds everything via `lx-release.yml`.
- Artifacts build, the binary is named `sing-box`, `version` → `-lx.N`.
- **Windows archives (amd64/arm64) contain `libcronet.dll` next to `sing-box.exe`**; a config with a `naive` outbound on the unpacked archive starts without "cronet: library not found". Darwin binaries carry naive statically (CGO, nothing to put next to them) — the job's verify step runs the naive `check` on the runner. The on-demand artifact of `lx-build.yml`/`binary` carries `libcronet.so`.
- **The libbox AAR is built in CI (job `android`) and published in the Release**; `Libbox.version()` → `-lx.N`; a config with AWG/XHTTP does not fail with "support not built".
- After a sync with upstream the drift is zero: the merge-base of `lx` and `upstream/stable` is the tip of `upstream/stable`, and `go list -m` resolves the four fork submodules to `./submodules/*` (runbook §2 and §3). The base of the 1.15 line (`lx-1.15`) is `upstream/testing`: there the merge-base is taken with `upstream/testing` ([155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md)).

## 4. Out of scope

- Code signing/notarization; publishing the AAR to Maven/jitpack (we ship only a GitHub Release asset).
- Integrating the AAR into the consumer app (LxBox) — a task on the app side.
- Automatic sync with upstream: every merge is made and reviewed by hand.

## 5. Links

- [Build from source — sing-box](https://sing-box.sagernet.org/installation/build-from-source/)
