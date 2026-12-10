# SPEC 023 — Durable mirror of the Chromium musl toolchain for release builds

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature — CI/build infrastructure) |
| Status | C (complete — mirror filled, restore verified; see IMPLEMENTATION_REPORT) |

**Files:** `.github/workflows/lx-musl-toolchain-mirror.yml` (new), `.github/workflows/lx-release.yml` (restore seam), `.github/CRONET_GO_VERSION` (exists). Upstream touch zone: **none** — both workflows are entirely lx-owned (absent from upstream), `// lx:` markers are not needed.

---

## 1. Problem

The `build_linux_musl` job in `lx-release.yml` builds static musl binaries with NaïveProxy for routers (OpenWrt/Merlin/Keenetic). To do that it **builds the Chromium sysroot from scratch**: `go run ./cmd/build-naive … download-toolchain` pulls dozens of `.deb` packages (gcc-10, libstdc++, libtsan, libubsan, …) from a **pinned snapshot** `snapshot.debian.org/…/20250129T203412Z/…`, plus clang.

`snapshot.debian.org` **periodically returns `503 "No healthy backends" / "All backends failed"`** — not an instant blip but unavailability windows of minutes to tens of minutes. The existing step-level retry (5 attempts, backoff) does not survive them when the whole mirror is down.

**Observation (2026-07-02, release `v1.14.0-lx.2-rc.1`):** the run failed **twice in a row** while downloading the toolchain; in the second run 3 of the 4 architectures downloaded and `mipsle-softfloat` failed again on a 503. Publishing the release is gated on the success of **all** builds → the release does not ship, although the code and the other architectures are ready.

### 1.1 Why `actions/cache` does not help

`actions/cache@v4` is already in place (key `chromium-toolchain-musl-<arch>-<hash(CRONET_GO_VERSION)>`). It covers the **warm** case, but misses in two real situations:

1. **Ref scoping of the GitHub Actions cache.** The cache is visible only to its own branch plus the default branch. A build of **tag** `v1.14.0-lx.1` (in the morning) does NOT share its cache with a build of **tag** `v1.14.0-lx.2-rc.1` — hence the cache miss although `CRONET_GO_VERSION` did not change. This is what happened.
2. **Eviction** (7 days without access / 10 GB limit per repo).

On a cache miss the **only** source is `snapshot.debian.org`. When it is down, the build is impossible.

## 2. Goal

Our own **durable source** of the built toolchain, independent of both the ref scoping of the Actions cache and the uptime of `snapshot.debian.org`:

- the built toolchain (clang + gn + pgo + per-arch sysroot) is stored as a **release asset** in our repository (tag release `musl-toolchain-cache`), keyed by the cronet-go version;
- on a cache miss `lx-release.yml` **first** pulls our asset, and only if that is missing too does it fall back to `snapshot.debian.org` (as today);
- the assets are **not in git history** → the repository does not bloat; release storage is free.

## 3. Acceptance criteria

1. A new manual workflow (`workflow_dispatch`) builds the toolchain for all 4 architectures (amd64/arm64/armv7/mipsle) and uploads the assets to the `musl-toolchain-cache` release, keyed by `<cronet-version>`.
2. In `lx-release.yml`, before the `Download Chromium musl toolchain` step, a restore step is added: if `actions/cache` missed, we pull the asset from `musl-toolchain-cache` and unpack it into the `naiveproxy/src` tree; on a hit the following `download-toolchain` is a no-op (everything is already in place).
3. Source order: **actions/cache → our release mirror → snapshot.debian.org**. No single source is mandatory; failure is possible only if **all three** missed.
4. No edits to upstream files; both workflows are lx-owned. The `download-toolchain` step with retry stays as the last fallback (it is not removed).
5. The asset does not exceed the GitHub limit of 2 GB per file (zstd compression; if there is a risk of exceeding it — split into shared / per-arch, see PLAN §4).

## 4. Out of scope

- Removing the dependency on `snapshot.debian.org` for the **first** fill of the mirror (chicken and egg: to build the asset the producer still downloads from snapshot once — but while snapshot is up this is done once and is not repeated on every build).
- Ready-made musl `libcronet.a` from other sources — there are none: cronet-go publishes only dynamic glibc `.so` files (checked: `libcronet-linux-*.so`), not our static musl target.
- Automatic re-trigger of the producer on a `CRONET_GO_VERSION` bump — the producer is run by hand on a bump (documented in PLAN).

## 5. Note on the immediate release

`v1.14.0-lx.2-rc.1` is blocked not by code but by an unavailability window of `snapshot.debian.org`. Until the mirror is filled, the release is finished by re-running the failed job while snapshot is up. After the mirror is filled (this SPEC), such windows stop blocking releases.
