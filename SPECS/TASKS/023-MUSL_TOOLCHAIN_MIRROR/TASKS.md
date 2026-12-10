# TASKS 023 — Durable mirror of the musl toolchain

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Implementation
- [x] 1. Producer workflow `.github/workflows/lx-musl-toolchain-mirror.yml` (workflow_dispatch, matrix of 4 architectures, download-toolchain → tar.zst → gh release upload to `musl-toolchain-cache`).
- [x] 2. Restore step in `lx-release.yml` between `Cache Chromium toolchain` and `Download Chromium musl toolchain`.
- [x] 3. YAML/syntax of both workflows is valid (actionlint — clean).

## Filling and verification
- [x] 4. Run the producer while snapshot.debian.org is up → 4 assets in the `musl-toolchain-cache` release (amd64/arm64/arm/mipsle, ~222–227 MB).
- [x] 5. Restore verified locally (asset name, `gh release download`, tar structure under `naiveproxy/src`). On a real release run with a cache miss it will be confirmed by the next release.

## Closing
- [x] 6. IMPLEMENTATION_REPORT.md, SPEC status → C, Roadmap in SPECS/README.md.

## Operations note
- On every bump of `.github/CRONET_GO_VERSION`, run `lx-musl-toolchain-mirror` **by hand** (otherwise the mirror goes stale and the release falls back to snapshot.debian.org).
