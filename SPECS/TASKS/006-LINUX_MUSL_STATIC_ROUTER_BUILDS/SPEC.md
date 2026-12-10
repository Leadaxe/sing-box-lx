# SPEC: 006 — LINUX_MUSL_STATIC_ROUTER_BUILDS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | C (complete) |

Publish **static musl binaries** of `sing-box` for router Linux arches, **keeping the NaïveProxy outbound**. Closes [issue #1](https://github.com/Leadaxe/sing-box-lx/issues/1): `linux-armv7` is needed, and the current `linux-arm64` does not run on AsusWRT Merlin (`libdl.so.2: cannot open shared object file`).

---

## 1. Problem / context

- The launcher audience installs the core on routers (AsusWRT Merlin, OpenWrt, Keenetic) — these are **musl** environments.
- The current release `linux-amd64/arm64` are built in `with_purego` mode (`CGO_ENABLED=0`). Through `//go:cgo_import_dynamic … "libdl.so.2"`, `purego` makes the binary **dynamic** and adds a dependency on `libdl.so.2`. On a glibc desktop that is fine; on musl the loader fails before start. Checked empirically: `file` → `dynamically linked`, `strings | grep libdl.so.2` → 1 match.
- `linux-armv7` is **missing** from the release altogether.
- **The NaïveProxy outbound is a standard upstream feature** (`release/DEFAULT_BUILD_TAGS` contains `with_naive_outbound`; `protocol/naive/outbound.go` is upstream code without `lx:` markers). Under the CONSTITUTION (upstream + exactly 2 features, we cut nothing out of upstream) it **must not** be dropped for the sake of static linking.

## 2. Goal

The release publishes static, self-contained (no `libdl`) musl binaries for 4 router arches, **with working naive**:

| Arch | Parameters | Coverage |
|------|------------|----------|
| `linux-amd64` | musl | x86 soft routers, containers, universal |
| `linux-arm64` | musl | modern routers (ASUS AX/AXE, GL.iNet, Xiaomi), the author's arm64 router |
| `linux-armv7` | musl, `GOARM=7` | ASUS on older SoCs — a direct request in the issue |
| `linux-mipsle` | musl, `GOMIPS=softfloat` | classic OpenWrt (MediaTek/Atheros) |

Without `with_awg`/`with_xhttp` behavior does not change — this is a pure build task (CI), **no Go code**.

## 3. Requirements

### 3.1 Mechanism — modeled on upstream `build.yml`
- The musl variant build repeats upstream: clone `cronet-go` at the pin `.github/CRONET_GO_VERSION` (already matches `go.mod`: `2faf34666c2c`), regenerate the Debian keyring, download the Chromium **musl** toolchain via `go run ./cmd/build-naive --target=linux/<arch> --libc=musl download-toolchain`, set the env (`… env >> $GITHUB_ENV`), then `CGO_ENABLED=1 go build` with the tag `with_musl` — `libcronet.a` is linked statically.
- **zig is not used** — the official cronet-go path (the Chromium toolchain) is more reliable and matches upstream.

### 3.2 Tags
- Take `LX_TAGS` (Makefile.lx, the single source of truth), replace `with_purego` → `with_musl`. `with_naive_outbound` **stays**. The other features (`with_xhttp,with_awg,…`) are unchanged.

### 3.3 Artifact naming
- By the upstream scheme of arch suffixes: `armv7` (= `arm` + `v` + `GOARM`), `mipsle-softfloat` (= arch + `GOMIPS`).
- **No `-musl` suffix**: upstream adds it because it builds both glibc and musl per arch; for us musl is the only variant on Linux, so the suffix is redundant and would break script expectations (`linux-arm64`/`linux-armv7`).
- Result: `sing-box-<ver>-linux-amd64.tar.gz`, `…-linux-arm64.tar.gz`, `…-linux-armv7.tar.gz`, `…-linux-mipsle-softfloat.tar.gz`.

### 3.4 Non-Linux platforms — unchanged
- darwin amd64/arm64, windows amd64/arm64 — the current `with_purego` path (libdl is purely a Linux-glibc matter, no problem there).
- Win7-386 — without naive (there is no cronet for windows/386 — a separate physical reason, not linking).
- Android AAR — a separate job, unchanged.

## 4. Acceptance criteria

- Release `linux-{amd64,arm64,armv7,mipsle}` — `file` → **statically linked**, `strings | grep libdl.so.2` → **0**.
- naive is present (the tag `with_naive_outbound` in the build; a functional check if possible).
- armv7/mipsle run on a real/emulated musl router (`sing-box version` without a loader error).
- darwin/windows/win7/android assets did not change in composition.
- **Verification — via CI** (`workflow_dispatch`): the Chromium musl toolchain (gigabytes) is not available locally on macOS, so there is no local musl build — acceptance is by the workflow run.

## 5. Out of scope

- Exotic arches (`386`, `riscv64`, `loong64`, `mips64le`) — added case by case as a matrix row on request; there is no cronet-musl for `mips64le` at all.
- DEB/RPM/Pacman/OpenWrt packages (upstream makes them) — we do not need them, we publish `.tar.gz`.
- naive on Win7 — physically impossible (there is no `cronet-go/lib/windows_386`).

## 6. Links

- [issue #1](https://github.com/Leadaxe/sing-box-lx/issues/1)
- upstream `.github/workflows/build.yml` (v1.13.13) — the reference musl pipeline.
