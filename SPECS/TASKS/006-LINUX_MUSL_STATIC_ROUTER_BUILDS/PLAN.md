# PLAN: 006 — LINUX_MUSL_STATIC_ROUTER_BUILDS

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. Architecture

One new job in `lx-release.yml` — `build_linux_musl` — repeating the musl section of upstream `build.yml`, but with our `LX_TAGS`. We do not break the existing desktop path: the `linux/*` rows are removed from the old `build` job, the rest (darwin/windows/win7) stays on `Makefile.lx`/purego.

```
build              (desktop, as now minus linux): darwin×2, windows×2, win7-386
build_linux_musl   (NEW): linux musl-static + naive: amd64, arm64, armv7, mipsle
build_android      (unchanged): libbox.aar ×2
release            (as now): collects the artifacts of all jobs
```

## 2. `build_linux_musl` — steps (mirror of upstream)

Matrix:
```yaml
- { arch: amd64,  asset: linux-amd64 }
- { arch: arm64,  asset: linux-arm64 }
- { arch: arm,    goarm: "7",            asset: linux-armv7 }
- { arch: mipsle, gomips: softfloat,     asset: linux-mipsle-softfloat }
```

Steps:
1. `checkout` (submodules: recursive — `submodules/wireguard-go` is needed for with_awg).
2. `setup-go` (go-version-file: go.mod).
3. **Clone cronet-go**: `CRONET=$(cat .github/CRONET_GO_VERSION)`; `git init ~/cronet-go`; remote `sagernet/cronet-go`; `fetch --depth=1 $CRONET`; checkout; `submodule update --init --recursive --depth=1` (pulls naiveproxy/src — the Chromium toolchain source).
4. **Regenerate Debian keyring**: `…/sysroot_scripts/generate_keyring.sh` (for the sysroot download).
5. **Cache Chromium toolchain** (`actions/cache`): paths `llvm-build/`, `gn/out/`, `pgo_profiles/`, `out/sysroot-build/`; key by arch+`CRONET_GO_VERSION`. Gigabytes — the cache is mandatory.
6. **Download toolchain**: `cd ~/cronet-go && go run ./cmd/build-naive --target=linux/<arch> --libc=musl download-toolchain`.
7. **Set toolchain env**: `… --libc=musl env >> $GITHUB_ENV` (sets `CC`/`CXX`/CGO_*).
8. **Build tags**: `TAGS=$(make -f Makefile.lx -s lx-print-tags)`; `TAGS="${TAGS/with_purego/with_musl}"`.
9. **Build (musl)**: `CGO_ENABLED=1 GOOS=linux GOARCH=<arch> GOARM=<goarm> GOMIPS=<gomips> go build -trimpath -tags "$TAGS" -ldflags "<LX_LDFLAGS>" -o dist/sing-box ./cmd/sing-box`.
10. **Verify static** (acceptance in the logs): `file dist/sing-box` → `statically linked`; `! strings dist/sing-box | grep -q libdl.so.2`.
11. **Package**: `sing-box-<ver>-<asset>.tar.gz` (binary + LICENSE/README), as in the desktop job.
12. `upload-artifact`.

We take `LX_LDFLAGS` from Makefile.lx (`-checklinkname=0 -s -w -buildid=` + Version). The same set as in the desktop build.

## 3. Changed / new files

| File | Type | Change |
|------|------|--------|
| `.github/workflows/lx-release.yml` | lx-own CI | new job `build_linux_musl`; remove the linux rows from `build`; `release.needs` += the new job; notes.md — router arches |
| `SPECS/006/*`, `SPECS/README.md` | docs | spec + roadmap |

**No Go code.** Editing `Makefile.lx` is not required (the tags come from it; the musl logic lives in CI because it needs the Chromium-toolchain env, which cannot be expressed portably in the Makefile).

## 4. Upstream touch zone (for the rebase)

`lx-release.yml` is an **lx-own** file (created in [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.md)), it does not exist in upstream → it causes no conflicts on rebase. The pattern is borrowed from upstream `build.yml`, but as a reference, not as an edit of an upstream file. `.github/CRONET_GO_VERSION` is an upstream file, we **only read** it (the pin already matches go.mod), we do not change it.

## 5. Order of work

1. SPEC/PLAN/TASKS (done).
2. Implement `build_linux_musl` + clean linux out of `build` + `release.needs` + notes.
3. Locally: YAML validation (actionlint/python-yaml). A full musl build cannot be verified locally — the Chromium toolchain exists only in CI.
4. Run `workflow_dispatch` (dev tag) → read the logs, fix toolchain/linking iteratively.
5. On green — verify steps (static/libdl) in the logs; if possible, run armv7 under qemu-user.
6. REPORT, status C, reply in issue #1. The production release — tag `v1.13.13-lx.7`.

## 6. Risks

- **Not verifiable locally** — debugging only through CI; we plan several runs. The toolchain cache is critical for speed.
- **Time/size**: the Chromium toolchain is gigabytes; the musl binary is larger (libcronet is linked in, +a few MB). Acceptable for a tag release (not for every push).
- **mipsle softfloat**: check that the build-naive toolchain supports target `linux/mipsle` + `GOMIPS=softfloat`. If cronet-musl/mipsle does not build — fallback: mipsle via `DEFAULT_BUILD_TAGS_OTHERS` (no naive, `CGO_ENABLED=0`, static) as upstream does for arches without cronet. Record it in the REPORT.
- **keyring/sysroot download** may flap (external Chromium infra) — retries.
