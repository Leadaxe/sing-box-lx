# PLAN 023 — Durable mirror of the musl toolchain

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. Architecture: three sources, strict priority

For each architecture in `build_linux_musl`:

```
1. actions/cache@v4   (warm; ref-scoped, evicted)          ── hit → download-toolchain = no-op
2. lx release-mirror  (musl-toolchain-cache/<cronet>)      ── hit → unpacked, download-toolchain = no-op
3. snapshot.debian.org (download-toolchain, retry×5)       ── last fallback (as today)
```

It fails only if **all three** missed. Steps 1 and 3 already exist; the SPEC adds step 2 between them and a **producer** to fill the mirror.

## 2. What is cached (roles of the directories under `~/cronet-go/naiveproxy/src/`)

| Directory | Role | Depends on the architecture? |
|------------|------|------------------|
| `third_party/llvm-build/` | clang (host-arch toolchain) | no (SHARED) |
| `gn/out/` | gn binary | no (SHARED) |
| `chrome/build/pgo_profiles/` | PGO profiles | no (SHARED) |
| `out/sysroot-build/` | Debian sysroot | **yes (PER-ARCH)** |

**Packaging decision:** one tar per architecture, root `naiveproxy/src`, containing all 4 directories. clang is duplicated across the 4 architectures — wasteful in storage, but storage is free and restore is trivial (`tar -C naiveproxy/src -xf`). Compression is **zstd** (clang compresses ~3-4×); the expected asset size is ~0.5–0.9 GB — under the GitHub limit of 2 GB per file. If it grows past the limit — split into `shared` + per-arch `sysroot` (fallback plan, §4).

## 3. Producer — `.github/workflows/lx-musl-toolchain-mirror.yml` (new)

- Trigger: `workflow_dispatch` (run **by hand on a `CRONET_GO_VERSION` bump**).
- Architecture matrix = the same as in the release (amd64/arm64/armv7/mipsle).
- Steps (reuse the release job logic 1:1 so the trees match):
  1. checkout, setup-go.
  2. Clone cronet-go (pin `CRONET_GO_VERSION`).
  3. Regenerate the Debian keyring (retry — as in the release).
  4. `download-toolchain` (retry — as in the release; this is the only point where the producer depends on snapshot.debian.org, once).
  5. `tar --zstd -C ~/cronet-go/naiveproxy/src -cf toolchain-<arch>-<cronet>.tar.zst third_party/llvm-build gn/out chrome/build/pgo_profiles out/sysroot-build`.
  6. Make sure the `musl-toolchain-cache` release exists (`gh release create musl-toolchain-cache --prerelease --notes … || true`), then `gh release upload musl-toolchain-cache <asset> --clobber`.
- `permissions: contents: write` (needed for the upload).
- Concurrency: sequential upload is not required (`--clobber` is idempotent per asset name).

**Asset name:** `toolchain-<arch>-<CRONET_GO_VERSION>.tar.zst` — the version in the name → a cronet bump automatically gives a new asset, the old one is not overwritten (can be cleaned by hand).

## 4. Restore seam in `lx-release.yml` (lx-owned edit)

A new step **between** `Cache Chromium toolchain` (actions/cache) and `Download Chromium musl toolchain`:

```yaml
- name: Restore musl toolchain from lx mirror (fallback for snapshot.debian.org)
  env:
    GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
  run: |
    set -xeuo pipefail
    SRC=~/cronet-go/naiveproxy/src
    # actions/cache hit? then everything is already in place — nothing to do.
    if [ -d "$SRC/out/sysroot-build" ] && [ -d "$SRC/third_party/llvm-build" ]; then
      echo "actions/cache hit — skipping lx mirror"; exit 0
    fi
    CRONET_GO_VERSION="$(cat .github/CRONET_GO_VERSION)"
    ASSET="toolchain-${{ matrix.arch }}-${CRONET_GO_VERSION}.tar.zst"
    if gh release download musl-toolchain-cache --repo "$GITHUB_REPOSITORY" \
         --pattern "$ASSET" --dir /tmp/lxtc 2>/dev/null; then
      tar --zstd -C "$SRC" -xf "/tmp/lxtc/$ASSET"
      echo "restored toolchain from lx mirror ($ASSET)"
    else
      echo "lx mirror miss ($ASSET) — falling back to snapshot.debian.org"
    fi
```

- `gh` and `GITHUB_TOKEN` give read access to the releases of the same repo — the token is enough, no secrets are needed.
- The existing `Download Chromium musl toolchain` is **unchanged** (it stays as the fallback): if restore filled the tree, `build-naive download-toolchain` sees everything in place and does not go to the network; if the mirror missed — it pulls from snapshot as today.

## 5. Chicken-and-egg order

1. Merge the SPEC edits (restore step + producer workflow).
2. Run the producer once **while snapshot.debian.org is up** → the mirror is filled.
3. From then on every release restores from the mirror on a cache miss; snapshot.debian.org no longer blocks releases (only as the 3rd fallback).

## 6. DoD

- `actionlint`/workflow syntax is valid (check locally with `actionlint` if available, otherwise a YAML parse).
- The producer built and uploaded 4 assets to `musl-toolchain-cache`.
- A test release run on a cache miss restored from the mirror (the log shows `restored toolchain from lx mirror`), snapshot.debian.org was not hit.
- IMPLEMENTATION_REPORT.md is filled in; SPEC status → C; Roadmap updated.

## 7. Rebase zone

None. Both workflows are lx-owned; upstream does not contain or touch them.
