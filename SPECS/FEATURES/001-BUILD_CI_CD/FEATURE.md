# FEATURE 001 — BUILD_CI_CD — build, pipelines, release

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (fork infrastructure) |
| Layer | `Makefile.lx`, `.github/workflows/lx-*.yml` |
| State | ✅ Works; releases ship |

## Purpose

The feature covers what the fork is built with and how it is released. The fork has its own
infrastructure: a set of build tags, targets for routers on musl, a release pipeline and a mirror
of the build toolchain.

Everything of ours lives in separate files: `Makefile.lx` next to `Makefile`, `lx-*.yml` next to
the upstream workflows. The diff against the upstream infrastructure stays zero, and merges stay
cheap.

## How it works now

### Build tags

`LX_TAGS` in `Makefile.lx` is the upstream default tag set without `with_sstp`,
plus `with_ccm`, `with_ocm`, `with_purego` and our features. The current list is printed by `make -f Makefile.lx lx-print-tags`:

```
with_quic, with_dhcp, with_wireguard, with_utls, with_clash_api,
with_naive_outbound, with_purego, badlinkname, tfogo_checklinkname0, grpcnotrace,
with_xhttp, with_awg, with_lx_command, with_lxd, with_openvpn,
with_openconnect, with_ikev2, with_lx_chain, with_tailscale,
with_netbird, with_trusttunnel, with_acme, with_ccm, with_ocm, with_cloudflared,
with_usbip, with_lx_impair
```

There is no `with_gvisor` tag since upstream 1.15: all tunnels (WireGuard and AWG, Tailscale, OpenVPN,
OpenConnect, IKEv2) run on sing-tun's own TCP/IP stack (`tun.Go`), and the fork submodule
`submodules/gvisor` ([SPEC 048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md)) is removed. Four fork
submodules go into the build: `sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`. The fifth, `wireguard-go`, is
needed by the AmneziaWG tests only.

The mobile library has its own set: `LX_FFI_TAGS_REMOVE` and `LX_FFI_TAGS_ADD` in `Makefile.lx` over
upstream's `experimental/libbox/ffi.json`. It differs on purpose:
`with_clash_api` stays in desktop and CLI builds, where external dashboards use the Clash REST API,
and is absent from the AAR (see [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md));
`with_usbip` is absent from the AAR too: it is server-side USB/IP and does not occur in client configs;
`with_lx_idle_suspend` is only in the mobile library (see [ENERGY](../008-ENERGY/FEATURE.md)).

`with_purego`, `badlinkname` and `tfogo_checklinkname0` require `-checklinkname=0` in
`LX_LDFLAGS`; without it linking fails.

### Go version

The toolchain version is in `go.version` at the root (`go1.27.5`). It is the single source of
truth: the `setup-go` steps in `lx-*.yml` read it, and F-Droid reads it when building the AAR from
source ([SPEC 049](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)). Two legacy targets use their own
patched Go: Windows 7 and macOS 10.13.

> ⚠️ `go.mod` says `1.26.0`: this is the language floor, not the toolchain. An AAR built on Go 1.24
> loses all quic-go outbounds on part of the vendor Android kernels
> ([SPEC 044](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md)). Take the version from
> `go.version`.

`.github/setup_go_for_windows7.sh` does not follow the common pin. It is an upstream file, upstream
bumps the version in it, and the MetaCubeX patches exist only for the branch
`release-branch.go1.26`; the script pins `1.26.12`. When bumping `go.version`, check `VERSION=` in
the script by hand.

### Targets

| Platform | Notes |
|-----------|-------------|
| Windows ×3 | amd64 and arm64 with `libcronet.dll` in the archive (purego; the version is pinned by `go.mod`); 386 for Windows 7, without `naive` |
| macOS ×3 | amd64 and arm64 on a macOS runner with CGO and static `libcronet`: there is no darwin dylib of cronet, so `naive` does not work without CGO. A separate amd64 build for macOS 10.13, without `naive` |
| Linux musl ×6 | amd64, arm64, armv7, mipsle-softfloat, 386 (`GO386=sse2`), riscv64. Static builds for routers (AsusWRT, OpenWrt, Keenetic) with no dependency on `libdl.so.2`, `naive` included |
| Linux mips-softfloat | Big-endian MIPS routers; pure Go, without `naive` |
| UPX copies ×2 | `linux-arm64.upx.tar.gz` and `linux-mipsle-softfloat.upx.tar.gz` on every tag, rc included, for routers with a small overlay and no USB. The step is optional: UPX 5.2.1 checked by sha256, then `version` under qemu-user; a failure gives `::warning::` and does not block the release. `lxd update` keeps the packed variant ([SPEC 129](../../TASKS/129-LXD_UPDATE/SPEC.md)) |
| AAR ×2 | The Android library for LxBox: `libbox` and `libbox-legacy` (minimum SDK 21, without `naive`) |

### Pipelines

| Workflow | What it does |
|----------|------------|
| `lx-ci.yml` | A cheap gate on every push and pull request to `lx` and the `lx-*` branches: vet and gofmt, tests of the listed packages, a native build with the full `LX_TAGS` and `sing-box check` of the sample configs. Commits that touch only documentation are skipped (`paths-ignore` includes `SPECS/**`) |
| `lx-build.yml` | Artifacts on demand from any branch: AAR, Apple xcframework, linux/amd64 binary, linux-musl |
| `lx-release.yml` | A release by tag: all targets of the table above. Stops at once if the tag points at another commit |
| `lx-musl-toolchain-mirror.yml` | Uploads the Chromium musl toolchain into a release asset |

There is no auto-rebase: the sync is a manual merge of `upstream/stable`, and drift is measured by
the [release runbook](../../../docs-lx/lx-release-runbook.md).

The toolchain mirror keeps releases independent of `snapshot.debian.org`, which periodically returns
503, and of `actions/cache`, which misses because caches are scoped to a tag. The order of sources:
`actions/cache` → our mirror → `snapshot.debian.org`.

> ⚠️ After a bump of `CRONET_GO_VERSION` the mirror has no toolchain for the new version, and the
> release depends on `snapshot.debian.org` again. Run `lx-musl-toolchain-mirror.yml` by hand.

### Release

Release notes come from `docs-lx/releases/v<version>.md`: a bilingual text by the template
`docs-lx/releases/TEMPLATE.md`, mandatory for stable tags. If the file is absent, the pipeline takes
the section `#### v<version>` of `docs-lx/lx-changelog.md`; this is enough for prereleases. The
heading must match exactly, otherwise the page gets only a link to the changelog.

- **Check the notes before the tag.** The skeleton is generated from commits, and work that landed
  after it was assembled is missing from it.
- **Push the branch before the tag**, otherwise the release tag is ahead of the branch.
- **Push with the token from `gh auth token` in the URL**: a plain `git push origin` stops at the
  username prompt.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [001 — FORK_BOOTSTRAP](../../TASKS/001-FORK_BOOTSTRAP/SPEC.md) | Remotes, branch, `Makefile.lx`, the `-lx` version, CI skeleton | C |
| [004 — BUILD_CI_RELEASE](../../TASKS/004-BUILD_CI_RELEASE/SPEC.md) | Tags, cheap CI, release pipeline, libcronet delivery; the auto-rebase workflow, removed on 2026-12-10 | C |
| [006 — LINUX_MUSL_STATIC_ROUTER_BUILDS](../../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md) | Static musl builds for routers | C |
| [023 — MUSL_TOOLCHAIN_MIRROR](../../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) | A mirror of the Chromium musl toolchain in a release asset | C |
| [044 — ANDROID_AAR_GO124_QUIC_DEAD](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) | An AAR on Go 1.24 broke quic-go outbounds (hysteria2, tuic, masque over h3) on part of the Android kernels; Go 1.24 is forbidden for the AAR | D |
| [049 — GO_TOOLCHAIN_PIN_FILE](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) | `go.version` — the single source of the Go toolchain version for CI and F-Droid | C |
| [067 — LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) | The lxd daemon behind its own tag `with_lxd`; command RPCs stay behind `with_lx_command` (shared with [LXD_DAEMON](../014-LXD_DAEMON/FEATURE.md)) | C |

## Documentation

The release ritual step by step — [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md).

## Maintenance notes

- **Run `gofmt -l` on lx files before committing.** The CI linter checks it, `go vet` does not.
- **Check upstream drift before the tag**, see [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).
- **The core release is a task of this repository.** LxBox consumes it through `libbox.version` and
  does not ship core releases of its own.
