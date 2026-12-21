# FEATURE 001 — BUILD_CI_CD — build, pipelines, release

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (fork infrastructure) |
| Layer | `Makefile.lx`, `.github/workflows/lx-*.yml` |
| State | ✅ Works; releases ship |

What the fork is built with and how it is released. A separate feature, because the fork has
its own infrastructure: its own set of build tags, its own targets (routers on musl),
its own release pipeline and its own dependency sources.

## How it works now

**Principle: zero diff against upstream infrastructure.** Everything of ours lives
in separate files — `Makefile.lx` next to `Makefile`, `lx-*.yml` next to
the upstream workflows. This is the condition for cheap merges.

### Build tags

`LX_TAGS` (`make -f Makefile.lx lx-print-tags` is the source of truth) is the
upstream default tag set plus `with_naive_outbound` with `with_purego` and our
features:

```
with_quic, with_dhcp, with_wireguard, with_utls, with_clash_api,
with_naive_outbound, with_purego, badlinkname, tfogo_checklinkname0,
with_xhttp, with_awg, with_lx_command, with_lxd, with_openvpn,
with_openconnect, with_ikev2, with_lx_chain, with_tailscale,
with_trusttunnel, with_acme, with_ccm, with_ocm, with_cloudflared,
with_usbip, with_lx_impair
```

Since upstream 1.15 there is no `with_gvisor` tag: all tunnels (WireGuard/AWG, Tailscale,
OpenVPN, OpenConnect, IKEv2) run on sing-tun's own TCP/IP stack (`tun.Go`),
the fork submodule `submodules/gvisor` ([048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md))
is removed. There are four fork submodules: `wireguard-go`, `sing-tun`, `utls`, `sing-quic`.

⚠️ **The two tag sets differ on purpose.** `with_clash_api` stays
in desktop/CLI (external dashboards use the Clash REST API) and is removed **only
from the AAR**; `with_usbip` is removed from the AAR as well (server-side USB/IP, it does not occur in client
configs) — see [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md).

⚠️ `with_purego` and `badlinkname` require `-checklinkname=0` in `LX_LDFLAGS`,
otherwise linking fails.

### Go version

⚠️ **The toolchain version is in `go.version` at the root** (`go1.27.5`); it is the single
source of truth: all `setup-go` steps in `lx-*.yml` read it
(see [049](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)). Outside, F-Droid reads
the same file when building the AAR from source.

⚠️ **Do not take the version from `go.mod`** — it has `1.26.0`, the language floor, not the toolchain.
Building the AAR on Go 1.24 kills all quic-go outbounds on vendor
Android kernels — see [044](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md).

⚠️ **`setup_go_for_windows7.sh` lives its own life.** It is an upstream file (upstream bumps the version
in it), and the MetaCubeX patches exist only for the branch
`release-branch.go1.26` — it cannot follow the common pin. Right now the values
match; **when bumping `go.version`, check `VERSION=` in the script by hand.**

ℹ️ The full lx tag set is built on the pinned toolchain from `go.version`. The earlier restriction
"`badlinkname` requires Go 1.24.x" is lifted: after upstream re-gated `badtls`
to `go1.25 && badlinkname`, linking passes (on go1.24 `badtls` is now
a stub, and an AAR on go1.24 is forbidden altogether).

### Targets

| Platform | Notes |
|-----------|-------------|
| Desktop ×6 | Ordinary cross-builds |
| Linux musl ×6 | amd64 / arm64 / armv7 / mipsle-softfloat / 386 (`GO386=sse2`) / riscv64 — **static** for routers (AsusWRT, OpenWrt, Keenetic), with no dependency on `libdl.so.2`, NaïveProxy kept |
| UPX copies ×2 | `linux-arm64.upx.tar.gz`, `linux-mipsle-softfloat.upx.tar.gz` on every tag, rc too — for routers with a small overlay and no USB. An optional step of the musl leg: UPX 5.2.1 by sha256, a `version` smoke test under qemu-user, a failure gives `::warning::` and does not block the release. `lxd update` keeps the compressed variant (SPEC 129) |
| AAR ×2 | The Android library for LxBox |
| Windows | Carries `libcronet.dll` (purego); the extraction is pinned by `go.mod` |

⚠️ **`naive` on darwin is dead without a CGO job**: there is no darwin dylib for cronet,
so the macOS build runs on a macOS runner with static CGO.

### Pipelines

| Workflow | What it does |
|----------|------------|
| `lx-ci.yml` | A cheap gate on every push to `lx` and any `lx-*` branch (including the release line and experimental ones): lint + build check. Doc-only commits are skipped (`paths-ignore` includes `SPECS/**`) |
| `lx-build.yml` | Artifacts on demand, including the Apple xcframework |
| `lx-release.yml` | Release by tag: cross ×6 + musl ×6 (+2 UPX copies) + AAR |
| `lx-musl-toolchain-mirror.yml` | Producer: uploads the Chromium musl toolchain into a release asset |
| `lx-rebase.yml` | Removed on 2026-12-10: the auto-rebase onto stable upstream tags conflicted on every tag, since `lx` lives by merges. The sync is a manual merge of `upstream/stable`, drift is measured by the [release runbook](../../../docs-lx/lx-release-runbook.md) |

**The toolchain mirror** is not a convenience but a necessity: `snapshot.debian.org`
periodically returns 503 and blocks the release, and `actions/cache` misses
because of ref scoping of tags. Source order: `actions/cache` → our mirror →
`snapshot.debian.org`. When bumping `CRONET_GO_VERSION` the producer must be run
by hand, otherwise the release fails.

### Release

⚠️ **The source of release notes is `docs-lx/releases/v<version>.md`**, if the file exists:
a bilingual text in the LxBox format (template — `docs-lx/releases/TEMPLATE.md`),
**mandatory for stable tags**. The fallback for prereleases is
the section `#### v<tag-without-v>` from `docs-lx/lx-changelog.md`; the heading must be exactly
that, otherwise the notes come out empty **automatically**.

⚠️ **The notes skeleton is generated from commits — check it is complete before tagging.**
On `v1.14.0-lx.20-rc.3` the file was assembled before SPEC 049 appeared, and the section about it
had to be added by hand.

⚠️ **Push the branch before the tag** (otherwise the release comes out with the tag ahead of the branch).
Push through `gh auth token` in an embedded URL — a plain `git push origin`
fails on the username prompt.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [001 — FORK_BOOTSTRAP](../../TASKS/001-FORK_BOOTSTRAP/SPEC.md) | Remotes, branch, `Makefile.lx`, the `-lx` version, CI skeleton | C |
| [004 — BUILD_CI_RELEASE](../../TASKS/004-BUILD_CI_RELEASE/SPEC.md) | Tags, cheap CI, release pipeline, libcronet delivery, auto-rebase | C |
| [006 — LINUX_MUSL_STATIC_ROUTER_BUILDS](../../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md) | Static musl builds for routers (4 architectures) | C |
| [023 — MUSL_TOOLCHAIN_MIRROR](../../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) | A durable mirror of the Chromium musl toolchain | C |
| [044 — ANDROID_AAR_GO124_QUIC_DEAD](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) | An AAR on go1.24 killed quic-go outbounds (hysteria2, tuic, masque-h3) on some Android kernels — an explicit Go ≥ 1.25 pin in the AAR jobs, go1.24 is forbidden for the AAR | C |
| [049 — GO_TOOLCHAIN_PIN_FILE](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) | `go.version` — the single source of the Go toolchain version for CI and F-Droid | C |
| [067 — LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) | Split of build tags: the lxd daemon behind its own `with_lxd`, command RPCs stay behind `with_lx_command` (the main feature is [LXD_DAEMON](../014-LXD_DAEMON/FEATURE.md)) | C |

The full release runbook is [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md).

## Maintenance notes

- **`gofmt -l` before committing** on lx files: the CI linter checks this,
  and `go vet` does not (once it went red into a release).
- **Check upstream drift before the tag**, not after —
  see [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).
- **The core release is a task of this repository.** LxBox consumes it through
  `libbox.version` and does not ship core releases of its own.
