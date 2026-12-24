# lx release runbook

> 🌐 Русская версия: **[lx-release-runbook.ru.md](lx-release-runbook.ru.md)**.

The procedure for cutting an lx release or pre-release. Before any tag, check whether upstream moved
ahead; by default its changes are taken in before the release. The order of work is in
[section 0](#0-pre-release-gate-every-item-is-green-before-the-tag), a one-line summary is at the
[end](#in-one-line).

Repository context:

- **Upstream** is `https://github.com/SagerNet/sing-box.git`, the remote `upstream`, the branch
  `upstream/stable`. Drift is measured only against it: zero means the tag can be cut.
- **`upstream/testing` is not a baseline.** It is upstream's development line, the next minor version
  in alpha. It is always ahead by tens or hundreds of commits and gets rebuilt on top of stable with a
  force-push, so drift against it never reads zero.
- **Our branch** is `lx`, also the GitHub default. Upstream is integrated with a manual
  `git merge upstream/stable`, not a rebase; see
  [BUILD_CI_CD](../SPECS/FEATURES/001-BUILD_CI_CD/FEATURE.md). There is no automatic sync, drift is
  measured by [section 2](#2-check-whether-upstream-moved-ahead).
- **`lx-1.15`** is the line on top of `upstream/testing`; it publishes pre-releases. What differs there is
  in [section 6](#6-the-115-line-what-differs). `lx-1.14` is the branch of the
  finished 1.14 migration, kept in origin as an anchor: no new work goes there.
- **Prerelease is decided by the tag suffix**, not by the branch: `lx-release.yml` passes `--prerelease`
  for `-rc.N` / `-alpha.N` / `-beta.N`. A tag without a suffix publishes as "Latest". The list of tags:
  `git tag -l 'v*lx*' --sort=-creatordate | head`.
- **Release notes** are assembled by `lx-release.yml` from two sources, in this order of priority:
  1. `docs-lx/releases/v<tag-without-v>.md` — hand-written bilingual notes, rules and skeleton in
     [TEMPLATE.md](releases/TEMPLATE.md). A stable tag requires this file: without it CI warns and ships
     the raw changelog.
  2. The `#### v<tag-without-v>` section of [lx-changelog.md](lx-changelog.md) — the fallback for
     rc/alpha/beta.

  CI adds the upstream base, the collapsed `<details>` about binaries, AAR and build tags, and the link to
  the previous release; do not write them into the files. The changelog is kept for every tag as an
  engineering log and must be correct before the tag.

> ⚠️ The **Sync fork** button on the fork's GitHub page merges `upstream/testing` into `lx`, and on
> conflicts it offers "Discard commits", which resets `lx` to upstream. Do not press it. The banner next
> to it, "N commits behind SagerNet/sing-box:testing", counts from testing and is not drift.

## Contents

- [0. Pre-release gate: every item is green before the tag](#0-pre-release-gate-every-item-is-green-before-the-tag)
- [1. Submodules first, core second](#1-submodules-first-core-second)
  - [1.1 Machine check: the fork's tip against `go.mod`](#11-machine-check-the-forks-tip-against-gomod)
  - [1.2 Take the whole upstream line, not selected commits](#12-take-the-whole-upstream-line-not-selected-commits)
  - [1.3 The second class of drift: API absent from the fork's base](#13-the-second-class-of-drift-api-absent-from-the-forks-base)
  - [1.4 After closing the drift, a device run is mandatory](#14-after-closing-the-drift-a-device-run-is-mandatory)
  - [1.5 The third class: a new wire format the AWG classifier drops](#15-the-third-class-a-new-wire-format-the-awg-classifier-drops)
- [2. Check whether upstream moved ahead](#2-check-whether-upstream-moved-ahead)
- [2a. Check dependency versions, not just commits](#2a-check-dependency-versions-not-just-commits)
- [2b. Full release build without publishing (dry run)](#2b-full-release-build-without-publishing-dry-run)
- [3. Take upstream's changes: merge, then build](#3-take-upstreams-changes-merge-then-build)
- [4. Update the changelog and release notes, then cut the tag](#4-update-the-changelog-and-release-notes-then-cut-the-tag)
- [5. Checks after the release](#5-checks-after-the-release)
- [In one line](#in-one-line)
- [6. The 1.15 line: what differs](#6-the-115-line-what-differs)
  - [6.1 Branch, base, tags and submodules](#61-branch-base-tags-and-submodules)
  - [6.2 Sync with `upstream/testing`](#62-sync-with-upstreamtesting)
  - [6.3 Changes between the lines](#63-changes-between-the-lines)
  - [6.4 CI, dry run and release](#64-ci-dry-run-and-release)

---

## 0. Pre-release gate: every item is green before the tag

- [ ] **1.** Drift in the fork submodules is checked and closed before the core merge
  ([section 1](#1-submodules-first-core-second)).
- [ ] **2.** Upstream drift is checked ([section 2](#2-check-whether-upstream-moved-ahead)).
- [ ] **2a.** `go.version` is the latest Go release; the other dependencies are compared with
  `upstream/stable`: `go.mod`, `CRONET_GO_VERSION`, NDK and JDK, protoc plugins, `upstream.version`, GitHub Actions. Every mismatch is
  fixed, or marked `lx:` with a reason and recorded in the changelog
  ([section 2a](#2a-check-dependency-versions-not-just-commits)).
- [ ] **3.** If upstream is ahead, it is merged and built
  ([section 3](#3-take-upstreams-changes-merge-then-build)), or deferred with a recorded reason.
- [ ] **4.** `go build ./...` and `go build -tags with_lx_command ./...` are green; the full set is
  `make -f Makefile.lx lx-build`.
- [ ] **4a.** If the toolchain or a section 2a dependency changed since the last release, the full release
  build without publishing is green ([section 2b](#2b-full-release-build-without-publishing-dry-run)).
- [ ] **5.** `gofmt -l` over the lx-owned files prints nothing.
- [ ] **6.** `docs-lx/lx-changelog.md` has a `#### v<this-tag>` section with correct content, verified with
  the same awk as in CI ([section 4](#4-update-the-changelog-and-release-notes-then-cut-the-tag)). For a
  stable tag, `docs-lx/releases/v<this-tag>.md` is written per `TEMPLATE.md`, proofread in rendered form
  and stripped of the draft comment.
- [ ] **7.** Branch `lx` goes to origin before the tag or in the same push, first in the list.

> ⚠️ The Go toolchain is pinned in one file, `go.version` at the root; every `setup-go` step in `lx-*.yml`
> reads it. `go-version-file: go.mod` would give the language floor instead of the pin: with a floor of
> 1.24.x the build [produced an AAR on go1.24](../SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) that kills the
> quic-go outbounds on vendor Android kernels. The macOS 10.13 and Win7 legs do not read `go.version`: they
> build with upstream's patched toolchain from its own scripts
> ([Go toolchain pin file](../SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)).

---

## 1. Submodules first, core second

Drift in the child fork repositories is resolved before merging the core, not after.
Our `replace` directives in `go.mod` substitute upstream modules with fork submodules
(`sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`). The fifth submodule, `wireguard-go`, is the peer
of the AmneziaWG tests: it does not get into the binary and is not updated. The 1.14 line has another set of
forks ([section 6.1](#61-branch-base-tags-and-submodules)). Merging the core raises the versions in
`require`, but `replace` keeps substituting our branch. The build runs on code upstream no longer
expects, with no error.

### 1.1 Machine check: the fork's tip against `go.mod`

The question is not whether upstream has new commits, but whether our branch contains the commit
`go.mod` requires. You cannot check this by eye: `go build` passes, the tests pass, and the race
shows up at runtime. The loop expects a `sagernet` remote in each submodule
(`https://github.com/sagernet/<name>`).

> ⚠️ In a submodule directory that is not checked out, `git -C` works on the superproject, and the loop
> reports drift that is not there. Run `git submodule update --init` first.

```bash
for m in sing-wireguard sing-tailscale sing-tun; do
  req=$(grep -E "sagernet/$m v" go.mod | grep -oE "[0-9a-f]{12}$")
  echo "=== $m (go.mod requires: ${req:-snapshot without a hash}) ==="
  [ -z "$req" ] && continue
  git -C submodules/$m fetch sagernet 2>/dev/null
  if ! git -C submodules/$m cat-file -e "$req" 2>/dev/null; then
    echo "  ❌ commit absent from the fork — DRIFT"; continue
  fi
  if git -C submodules/$m merge-base --is-ancestor "$req" HEAD 2>/dev/null; then
    echo "  ✅ contained in our branch"
  else
    echo "  ❌ DRIFT: missing $(git -C submodules/$m rev-list --count HEAD..$req) commits"
    git -C submodules/$m log --oneline HEAD..$req | head -10
  fi
done
```

For `utls` the pin is a `metacubex/utls vX.Y.Z` tag (currently `v1.9.0-alpha.1`), also without a
hash. The fork's `lx` branch must contain that tag and differ from it by five commits:

- the cherry-pick of refraction 6ebdceb — the Chrome 155 preset;
- three of ours around it. Before it: ML-DSA signature scheme codepoints only. After it: the
  dropped ML-DSA handshake test and `HelloChrome_Auto` kept at Chrome 133; Chrome 155 is opt-in
  as `chrome_155`;
- ours on top of all: the new file `u_conn_release_lx.go` with `UConn.ReleaseHandshakeState`
  ([releasing the handshake state](../SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-122)).

Firefox 148 with key share reuse and Safari 26.3 come from metacubex itself since `v1.9.0-alpha.1`.

```bash
req=$(grep -oE 'metacubex/utls v[0-9a-z.-]+' go.mod | head -1 | awk '{print $2}')
git -C submodules/utls fetch metacubex --tags 2>/dev/null
git -C submodules/utls merge-base --is-ancestor "$req" HEAD && echo "✅ lx contains $req" || echo "❌ DRIFT: go.mod requires $req"
git -C submodules/utls diff --stat "$req" HEAD   # only the Chrome 155 / ML-DSA codepoint / trust_anchors files and u_conn_release_lx*.go
```

metacubex rebuilds its history between tags: `v1.9.0-alpha.1` does not descend from `v1.8.7`. So
`git log "$req..HEAD"` also lists the fork's older line and does not work as a check — compare
trees. An upstream `metacubex/utls` bump means re-grafting:

1. a side branch from the new tag;
2. the same commits cherry-picked on top, dropping those the tag already carries;
3. one commit on the fork's `lx` whose tree is that side branch and whose parents are the old
   `lx` and the side branch.

The fork's `lx` is not force-pushed, and old gitlinks stay reachable. metacubex accepts no
external PRs, so the sync is ours alone. The condition for dropping the fork is in
[uTLS fork](../SPECS/TASKS/086-UTLS_FORK/SPEC.md).

`sing-wireguard` and `sing-tailscale` are the pinned upstream commit plus a few commits of ours on the branch
`lx-1.15`; the loop above does the check:

- `sing-wireguard`: what AmneziaWG and WARP cannot do from outside the module: the timings of AWG 3.x, the MACs
  over the type word of the wire, a handshake that keeps the session, a tunnel that listens on one address
  family. The seams are in `lx.go`; every zero value keeps upstream's behaviour.
- `sing-tailscale`: the path and the last handshake of a peer, the health warnings, the login with a new key,
  the hook on a received Taildrop file.

An upstream bump means a merge of the new pin into `lx-1.15` of the fork. If upstream has rebuilt its history, use a
new branch from the pin with the same commits cherry-picked. Then run the tests of the fork and of
`transport/wireguard`: `awg_reference_test.go` holds the AmneziaWG layer against `submodules/wireguard-go`.

### 1.2 Take the whole upstream line, not selected commits

> ⚠️ A cherry-pick of "the commits the compiler complains about" leaves out race fixes and locking
> refactors: they produce no compile errors, but they do produce intermittent runtime failures. An upstream
> line is meant to work as a whole, so take it whole.

That is how `v1.14.0-lx.20-rc.5` broke, when WireGuard was still a fork of `wireguard-go`: of 14 missing `wireguard-go` commits, 3 were taken, picked
by `undefined: device.PeerLookupFunc`. Skipped were `15b912c device: fix TOCTOU race during
session state update` and `2ad9837 device: refactor container locking for lock-order clarity`.
The result was a state that never existed upstream: green build, green unit tests, and on the
device a nil panic in `udpNat.Start()` on every other start of a WireGuard endpoint.

> ⚠️ A fast-forward of a fork to the upstream branch wipes our commits: upstream has none of them. Carry
> them on top of the full upstream line instead of pulling upstream fragments onto our old base.

On the 1.14 line WireGuard is still the fork `wireguard-go`, branch `lx`, and AmneziaWG is inside it. A re-graft
there produces a history unrelated to `lx`, so it lands through a `-s ours --allow-unrelated-histories` merge
made from the new line: the tree is the new line, the old commits stay in history. The old
`lx-awg2-v003`/`v005`/`v007` are an archive; do not commit there.

> ⚠️ After a sync, bump `upstream.version` (at the root, next to `go.version`). It is the base for
> `LX_VERSION` in a local `make -f Makefile.lx lx-build`. Release CI takes the version from the tag name and
> does not read this file, so a forgotten bump shows up only for users who build by the README.

This check is manual: CI has nothing to compare the pin against. The upstream version is not recorded in
the tree: `constant/version.go` is `"unknown"`, and the version comes from ldflags. Upstream tags in the
fork are incomplete: `origin` carries only old pure-upstream ones (≤ `v1.13.11`), while `v1.13.13`
and `v1.14.0-beta.*` exist solely in local clones where someone ran `git fetch upstream --tags`.
A tag-based gate was tried (commit `5c621c089`, reverted in `d7fa017a8`): green locally, red in
CI. CI reported `1.13.11`, the version a user with a clean clone sees. So after a sync, verify
this item by eye.

### 1.3 The second class of drift: API absent from the fork's base

A merge can pull in an external dependency that needs API from a newer submodule. The core builds,
the AAR does not, and you find out from CI.

The case, from the 1.14 line: upstream raised `tailscale` 1.92 → 1.102, which required
`device.PeerLookupFunc`/`NewPeerConfig`/`SetPeerLookupFunc` from a newer `wireguard-go`. The chain:
`libbox/native_shell_session.go` → `protocol/tailscale/tailssh` → `wgengine/wgcfg` →
`wireguard-go/device`. The same may happen on 1.15 between `sing-tailscale`, `sing-wireguard` and
`sing-tun`: upstream moves their pins together, so move our forks together too.

### 1.4 After closing the drift, a device run is mandatory

Builds and unit tests do not catch this class of bug, as `v1.14.0-lx.20-rc.5` showed. If a submodule was
touched, a live run is required before the tag: the tunnel comes up, DNS resolves, URL-test
measures, WG/AWG nodes are alive, a Tailscale node logs in with its old `tailscaled.state`. Repeat the run several times in a row: races do not show every time.

### 1.5 The third class: a new wire format the AWG classifier drops

When upstream changes the size or the type word of WireGuard messages, the build and the plain WireGuard tests
stay green. The AmneziaWG layer (`decode` in `transport/wireguard/awg_layer.go`) knows only the sizes it was written
for, 148, 92 and 64 bytes and data, and drops everything else. The peers never get a session, and nothing in the
log says why.

There has been such a change: post-quantum hybrid handshakes, where the initiation grows from 148 to 1348 bytes and the
response from 92 to 1196. `sing-wireguard` can do them, Tailscale uses them between two peers that both support them. On
the 1.15 line that does not touch AmneziaWG: Tailscale does not pass through its layer. On the 1.14 line both share the
`wireguard-go` fork. When `lx` takes a base with `MessageHybridInitiationSize`, or tailscale with capability
version ≥ 152, carry over the fork's commit `cadd7a2` with its test: without it two nodes on such a core
exchanged no traffic at all, while the disco ping passed.

So after a bump of `sing-wireguard` look at the message sizes in the diff. The §1.4 run includes two Tailscale nodes
on the new core talking to each other: one node against an older peer does not turn the hybrid handshake on.

## 2. Check whether upstream moved ahead

The check runs before every release. The baseline is `upstream/stable`, and only that.
`upstream/testing` is always ahead: on 2026-08-14 stable read ahead=0 while testing read ahead=233 from
its own merge-base; on 2026-09-14, after testing was rebuilt on top of stable, it read 21. A gate on
testing is permanently red and blocks releases for no reason.

```bash
git fetch upstream --tags
# The reliable check: if merge-base == tip of upstream/stable, there is no drift
git merge-base lx upstream/stable
git rev-parse upstream/stable
# what exactly arrived (empty = nothing):
git --no-pager log --oneline $(git merge-base lx upstream/stable)..upstream/stable
# upstream tags on stable that are not in our base yet (empty = none):
git tag --list --no-merged lx --merged upstream/stable 'v*'
```

> ⚠️ Do not measure drift from `<our-merge-commit>^2`. Upstream branches are regularly force-pushed, so
> the second parent of our merge commit points at rewritten history, and
> `git log/diff <merge>^2..upstream/stable` shows our own delta in reverse ("upstream deleted
> `option/platform.go`"). The reliable signal is merge-base.

On release `v1.14.0-lx.16` (2026-07-26) such a measurement showed "8 new upstream commits", although all 8
were already merged and merge-base matched the tip.

If merge-base has moved because a force-push landed after your merge, compare commits by subject: after a
force-push the hashes differ. That happened on 2026-07-30: right after merging 235 commits, drift
reported "210 ahead".

```bash
comm -23 <(git log --format=%s $(git merge-base lx upstream/stable)..upstream/stable | sort) \
         <(git log --format=%s -260 lx | sort)
```

Whatever remains in the output is new. Back then, 5 of the 210 "new" ones remained.
Take such a tail with `cherry-pick`, not with a second merge: a second merge re-raises the
already-resolved conflicts (49 of them in that case) against a stale base.

- **merge-base == tip / 0 commits ahead** → upstream is in sync, move on to build and tag (section 4).
- **>0 commits** → by default, take and merge (section 3). Deferring is allowed only deliberately
  and with a recorded reason: for example, an upstream commit breaks our layer and needs its own
  investigation. Then record it in the release's changelog section so the drift is visibly known.

The longer drift accumulates, the more expensive and risky the merge: conflicts in `.pb.go`, in
the fork submodules, adapter interface changes. So upstream's changes are taken by default: small frequent
merges are cheaper than one big one before a release.

## 2a. Check dependency versions, not just commits

The check runs before every release. Zero drift by merge-base does not yet mean that our dependencies
match upstream's. A merge brings upstream's own files (`build.yml`, `go.mod`,
`.github/CRONET_GO_VERSION`, the toolchain scripts). Our pins stay as they were: `go.version`, NDK and JDK in `lx-*.yml`, the protoc plugins in
`Makefile.lx`. The mismatch gives no error: after the 2026-09-05 stable merge, upstream built with Go
1.26.7 while we stayed on 1.26.6 until 2026-09-14.

The baseline is `upstream/stable`, except for the Go toolchain: `go.version` holds the latest Go release
(owner decision 2026-12-12) and may be ahead of stable. Any other mismatch is either fixed before the tag
or kept deliberately. In that case the reason goes into an `lx:` comment next to the pin (like
`ndk-version: r28c` in `lx-release.yml`) and into a line of the release's changelog section.

| Dependency | Our pin | Compare with |
|---|---|---|
| Language: Go toolchain | `go.version` | the latest release on `go.dev/dl`; not older than `go-version:` in `upstream/stable:.github/workflows/build.yml` |
| Go of the macOS 10.13 and Win7 legs | `VERSION=` in `.github/setup_go_for_macos1013.sh` and `setup_go_for_windows7.sh` | nothing: these are upstream files that arrive with the merge; they may differ from `go.version` ([Go toolchain pin file](../SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md#24-current-value-and-the-legacy-legs)) |
| Language: `go.mod` | `go` / `toolchain` directives | `upstream/stable:go.mod` — identical |
| Go modules | the `require` blocks in `go.mod` | `upstream/stable:go.mod` — the same set; `replace` onto fork submodules — section 1.1 |
| Fork submodules | `submodules/{sing-wireguard,sing-tailscale,sing-tun,utls}` | section 1.1 |
| naive / cronet-go | `.github/CRONET_GO_VERSION` | the same file in `upstream/stable`; after a bump run `lx-musl-toolchain-mirror.yml` by hand ([musl toolchain mirror](../SPECS/TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)) |
| Android | `ndk-version`, OpenJDK in `lx-*.yml` | `ndk-version` / `java-version` in upstream `build.yml` |
| Code generation | `LX_PROTOC_GEN_GO_VERSION`, `LX_PROTOC_GEN_GO_GRPC_VERSION` in `Makefile.lx` | `google.golang.org/protobuf` / `grpc` in `go.mod` and the style of upstream's generated code |
| Version base | `upstream.version` | `git describe --tags --abbrev=0 upstream/stable` |
| GitHub Actions | `uses:` majors in `lx-*.yml` | the same actions in upstream workflows — ours are not older |

```bash
git fetch upstream --tags
S=upstream/stable
modlist() { awk '/^require \($/{r=1;next} r&&/^\)$/{r=0;next} r&&NF>=2&&$1!~/^\/\//{print $1, $2} /^require [^(]/{print $2, $3}'; }
acts() { grep -hoE 'uses: [A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[^ ]+( # v[0-9.]+)?' \
  | sed -E 's/@[0-9a-f]{40} # /@/; s/^uses: //; s/@/ /' | sort -u \
  | awk '{v[$1]=(v[$1]?v[$1]",":"")$2} END{for(k in v)print k, v[k]}' | sort; }
echo "Go:     lx=$(cat go.version)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'go-version: *[0-9.]+' | awk '{print $2}' | sort -u | xargs)  scripts: $(grep -hoE 'VERSION="[0-9.]+"' .github/setup_go_for_*.sh | sort -u | xargs)"
echo "go.mod: lx=$(grep -E '^(go|toolchain) ' go.mod | xargs)  stable=$(git show $S:go.mod | grep -E '^(go|toolchain) ' | xargs)"
diff <(git show $S:go.mod | modlist | sort) <(modlist < go.mod | sort) && echo "require: == stable"
echo "cronet: lx=$(cat .github/CRONET_GO_VERSION)  stable=$(git show $S:.github/CRONET_GO_VERSION)"
echo "NDK:    lx=$(grep -hoE 'ndk-version: *[a-z0-9]+' .github/workflows/lx-*.yml | awk '{print $2}' | sort -u | xargs)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'ndk-version: *[a-z0-9]+' | awk '{print $2}' | sort -u | xargs)"
echo "JDK:    lx=$(grep -hoE 'openjdk-[0-9]+' .github/workflows/lx-*.yml | sort -u | xargs)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'java-version: *[0-9]+' | awk '{print $2}' | sort -u | xargs)"
echo "protoc: $(grep -E '^LX_PROTOC' Makefile.lx | tr -s ' ' | xargs)  go.mod: $(grep -E 'google.golang.org/(protobuf|grpc) ' go.mod | xargs)"
echo "base:   upstream.version=$(cat upstream.version)  stable=$(git describe --tags --abbrev=0 $S)"
join -a2 -e '—' -o 0,1.2,2.2 <(git show $S:.github/workflows/build.yml | acts) <(cat .github/workflows/lx-*.yml | acts) | column -t
# current Go releases — go.version follows the latest one:
curl -s 'https://go.dev/dl/?mode=json' | grep -oE '"version": *"go[0-9.]+"' | grep -oE 'go[0-9.]+' | sort -u
```

- Everything matches, or the mismatch is already marked `lx:` with a reason → move on.
- Upstream raised a version → raise ours before the tag; a toolchain or dependency version change
  requires the full release build (section 2b).
- Go shipped a release → raise `go.version` without waiting for stable, then run the full release build
  (section 2b).
- `require` differs from stable → either an unmerged upstream change (section 3) or a new dependency
  of ours — name it in the changelog.

## 2b. Full release build without publishing (dry run)

Only `lx-release.yml` builds the whole release matrix: windows including Win7 on the patched toolchain,
linux mips, darwin including the macOS 10.13 leg, linux-musl with the UPX copies, `libbox` +
`libbox-legacy`. `lx-ci` on push builds native linux and tests `lxd` on Windows; a manual `lx-ci` run adds
cross, AAR and four musl targets. The `dry_run` flag runs the release matrix without publishing:

```bash
gh workflow run lx-release.yml --ref lx -f tag=v<next-version>-dryrun -f dry_run=true
gh run list --workflow lx-release.yml --limit 1      # run id
gh run watch <id> --exit-status
```

- The `publish release` job is skipped: no GitHub Release is created and no tag appears on origin.
  The AAR job tags only locally inside the runner, for `git describe`. Artifacts stay on the run.
- In a dry run `tag` only stamps the version into the binaries. The `-dryrun` suffix keeps an
  artifact from being mistaken for a release.
- The dry run is mandatory if the toolchain or any section 2a dependency version changed since the
  last release. Otherwise the first full build on the new toolchain is the release itself.
- Check which toolchain built each job. The aggregate `gh run view <id> --log` does not return the
  logs of every job, so go job by job:

  ```bash
  gh run view <id> --json jobs --jq '.jobs[] | select(.conclusion=="success") | "\(.databaseId) \(.name)"' |
    while read -r jid name; do
      echo "$name: $(gh api repos/Leadaxe/sing-box-lx/actions/jobs/$jid/logs | grep -oE 'Successfully set up Go version [0-9.]+|Environment: go[0-9.]+' | sort -u | xargs)"
    done
  ```

  `build windows/386` prints an empty line: that is Win7 on upstream's patched toolchain from the
  cache. Its version is `VERSION=` in `.github/setup_go_for_windows7.sh` (section 2a).
- Make sure nothing was published: `gh release view v<version>-dryrun` → `release not found`, and
  `gh api repos/Leadaxe/sing-box-lx/releases/latest -q .tag_name` still returns the previous tag.

## 3. Take upstream's changes: merge, then build

```bash
git checkout lx
git merge upstream/stable             # a merge, not a rebase
```

The rule for every conflict: keep lx semantics, accept upstream logic. The zones that conflict most
often:

- `daemon/*.pb.go` / `*.proto` — our fields are additive (`Connection.detourList = 23`, the whole
  `DnsQueryEvent` message). If upstream regenerated the descriptors, merge the `.proto` files, keep the lx
  fields and regenerate with `make -f Makefile.lx lx-proto`: it installs the protoc plugins pinned in
  `Makefile.lx`. Do not edit `.pb.go` by hand.
- **The four fork submodules** — `submodules/sing-wireguard`, `submodules/sing-tailscale`,
  `submodules/sing-tun`, `submodules/utls`. Do not accept an upstream bump blindly, including a commit like
  "Update sing-tun" and a `metacubex/utls` bump in `go.mod`. Such a bump moves
  `replace` off the fork and reverts our patches:

  | Submodule | What is lost |
  |---|---|
  | `sing-wireguard` | the timings and handshakes of AmneziaWG, [the handshake after a WARP refusal](../SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md), [listening on one address family](../SPECS/TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md) |
  | `sing-tailscale` | [the path to a peer](../SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md), [login with a new key](../SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md), [the owner of a Taildrop file](../SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) |
  | `sing-tun` | [acceptLoop self-heal](../SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md), [`rp_filter` put back when auto-redirect closes](../SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md), [idle limit of a half-closed splice](../SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md), [the end of the zero window probes](../SPECS/TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md) |
  | `utls` | [Chrome 155 preset, handshake state release](../SPECS/TASKS/086-UTLS_FORK/SPEC.md) |

  `sing-wireguard` and `sing-tailscale` without our commits do not build: the core calls functions that only the
  forks have. For `sing-tun` nothing reports the revert: everything builds, package tests are green, and the bug
  returns in the field. So after any merge that touched `go.mod`, verify all four with `go list -m`:

  ```bash
  go list -m github.com/sagernet/sing-wireguard github.com/sagernet/sing-tailscale github.com/sagernet/sing-tun github.com/metacubex/utls
  # each must resolve to => ./submodules/<name>
  ```

  For `utls` the build guards it as well: with `replace` slid onto bare metacubex, `./common/tls/` does not
  compile with `with_utls`, because `HelloChrome_155` is undefined there. The presets themselves are held
  by `go test -tags with_utls ./common/tls/` (`TestLxFirefox…`, `TestLxRealityFingerprints…`): it fails if
  `HelloFirefox_Auto` stops being Firefox 148 or the hybrid key share leaves
  `chrome`/`firefox`/`safari`.
- `experimental/libbox/ffi.json` — upstream's, without our edits. The AAR tags are `LX_FFI_TAGS_ADD` and
  `LX_FFI_TAGS_REMOVE` in `Makefile.lx`, applied to a copy of the file: if upstream changed its tag lists,
  compare them with these two.
- `common/dialer/dialer.go` / `default.go` — if upstream changed which dial fields `NewWithOptions`
  applies under `detour`, update the lists `ignoredUnderDetour` and `readByProtocol` in
  `box_lx_detour.go` ([chain as a `detour` rewrite](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)). A stale list only misreports `GetOutboundConfig`;
  behaviour stays upstream's.
- `box.go`, `dns/client*.go`, `route/route.go`, `common/trafficcontrol/tracker.go` — these carry lx
  observability on top of upstream logic. On conflict keep upstream resolve and routing behaviour;
  our emit/Detour bits are additive (the purity audit is in commit 3505beb6).

After the merge, build and exercise both paths before tagging:

```bash
go build ./...
go build -tags with_lx_command ./...
gofmt -l box.go common/dnstrack/manager.go dns/client.go dns/client_log.go \
        dns/transport_adapter.go route/route.go common/trafficcontrol/tracker.go \
        daemon/started_service_command_lx.go experimental/libbox/command_client_command_lx.go
make -f Makefile.lx lx-check     # build the lx binary + check every config in lx-test/config
```

If the merge brought noticeable upstream changes, add a line about the upstream base to the
release's changelog section, as in `b8ff5c78`: "rc.6 also carries the upstream alpha.35 merge".

Record every merge in [upstream merges](../SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.md), in the same branch
as the merge. Do not open a new task number for a sync. Add an entry at the top of its
`HISTORY.md` with the anchor `<a id="sync-YYYY-MM-DD"></a>` (the merge commit's date) and a row in
its table of contents; lay the entry out like the previous ones (what upstream brought, submodules,
core conflicts, the auto-merge audit, accepted behaviour changes, dependencies,
[hotfixes](../SPECS/FEATURES/004-HOTFIXES/FEATURE.md), checks, the §1.4 run, what is left). In the same commit rewrite its `SPEC.md` for the new
state: base, the tail of this sync, behaviour changes in force, hotfixes, the conflict zone.
Changelog and release notes link to the entry:
`https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-YYYY-MM-DD`.

## 4. Update the changelog and release notes, then cut the tag

1. Append a section to [docs-lx/lx-changelog.md](lx-changelog.md). The heading must be exactly
   `#### v<tag-without-v>`, e.g. `#### v1.14.0-lx.16`. For rc/alpha/beta `lx-release.yml`
   extracts that section into the release notes via `awk` when the file from step 1b is absent.
   A wrong or missing heading gives a stub or foreign notes, with no error.
   Promoting an rc line to stable needs its own section, not a reuse of the last rc's: tag
   `v1.14.0-lx.16` needs a `#### v1.14.0-lx.16` section summarizing rc.1–rc.N.

   1b. For a stable tag, write `docs-lx/releases/v<tag-without-v>.md` per the rules and skeleton
   in [TEMPLATE.md](releases/TEMPLATE.md): a bilingual TL;DR plus 🇬🇧/🇷🇺 blocks with
   🆕/🔧/🐛/🧰 sections. Item headings are the benefit or the symptom as the user sees it; rc.1–rc.N
   fold into one item per topic. Draft the file along the rc line; before the tag, proofread it
   rendered and remove the draft comment. When the file exists it fully replaces the changelog
   section in the release body, for rc tags too.

   Verify the fallback extraction before tagging, with the same code CI uses:

   ```bash
   VERSION=1.14.0-lx.16   # the tag without the leading v
   awk -v v="#### v${VERSION}" '$0==v {f=1; next} /^#### / {f=0} f' docs-lx/lx-changelog.md
   ```

   Empty output → the notes ship as a stub. Capturing neighbouring `####` → foreign sections land in
   the notes.
2. Commit the branch, then create the tag and push both in one command, the branch first. If the tag goes
   out alone, it points at a commit origin does not have, as happened on rc.1. If git cannot read the
   username over HTTPS, pass the token of `gh`:

   ```bash
   git tag v<tag>
   git push "https://x-access-token:$(gh auth token)@github.com/Leadaxe/sing-box-lx.git" lx v<tag>
   ```

3. CI `lx-release.yml` builds the desktop archives and the AAR (`libbox` + `libbox-legacy`) and publishes
   the release with generated notes. The tag suffix decides prerelease or stable: `-rc./-alpha./-beta.` →
   prerelease, no suffix → stable "Latest". If no run appears after the push, start it by hand on the same
   tag: `gh workflow run lx-release.yml --ref v<tag> -f tag=v<tag>`.
4. Check the run: `gh run list --workflow lx-release.yml`, wait for `completed success`. Then
   confirm the release has the AAR, the notes match their source (the release file, or the
   changelog section for rc), the `<details>` blocks rendered, and the "Previous release" footer
   points at the right tag.

## 5. Checks after the release

- `gh release view v<tag>`: assets in place, the prerelease flag matches the tag suffix, notes
  correct. For a stable tag additionally:
  `gh api repos/Leadaxe/sing-box-lx/releases/latest -q .tag_name` must return this tag.
- "Latest" belongs to the newest line. `lxd update` installs the release GitHub marks as latest.
  After the first stable 1.15, a stable release of the 1.14 line must not take the mark: a host
  on 1.15 would be refused with "installed … is newer than …". For such a release the command
  above must still return the 1.15 tag; if it does not, give the mark back:
  `gh release edit v<tag of 1.15> --latest`.
- Links in the notes point at branch `lx`: `/blob/lx/...` is hardcoded in `lx-release.yml`. If
  `lx` lags behind the released commit, links to new files return 404. At `v1.14.0-lx.16` the
  branch was 28 commits behind, and the links to `SPECS/FEATURES/013-DNS_GROUP` would have been
  broken. To check:

  ```bash
  grep -ohE 'https://github.com/Leadaxe/sing-box-lx/blob/[^)"]+' <(gh release view v<tag> --json body -q .body) \
    | sort -u | while read -r u; do echo "$(curl -s -o /dev/null -w '%{http_code}' -L "$u")  $u"; done
  ```

  Work happens directly on `lx`, so a divergence is only possible if the tag was cut from
  another branch.
- Download one archive, verify its checksum against `SHA256SUMS`, and run the binary.
  `sing-box version` must show the tag's version, the same revision, and the full build-tag set.
  In desktop archives `with_clash_api` must be present: external dashboards drive the binary through the
  Clash API. Only the AAR drops it.
- For observability and attribution features (the DNS stream, Detour) a device verification is
  mandatory. Builds and proto round-trips do not catch registry-key, fast-path-hijack or ctx-timing
  bugs; the cases are in the [DNS query stream history](../SPECS/TASKS/018-DNS_QUERY_STREAM/HISTORY.md).

---

## In one line

`fetch upstream → compare merge-base with tip → check dependency versions against stable → if ahead,
merge it in → entry in upstream merges → build+gofmt+lx-check → toolchain or a dependency changed — lx-release
dry run → changelog (+verify the awk; for stable also docs-lx/releases/v<tag>.md) → push branch lx and the tag →
verify notes/assets/checksums`.

Drift and dependency versions are checked every time, drift only via merge-base. Merging and following
stable's versions are the default; skipping either is a deliberate exception with a recorded reason.

## 6. The 1.15 line: what differs

Two lines are released side by side: 1.14 from `lx` and 1.15 from `lx-1.15`. Sections 0–5 are written
for `lx`. On `lx-1.15` the order is the same (submodules, core, build, changelog, branch, tag);
this section lists what to replace.

### 6.1 Branch, base, tags and submodules

| | 1.14 line | 1.15 line |
|---|---|---|
| Branch | `lx` | `lx-1.15` |
| Upstream base, drift is measured against it | `upstream/stable` | `upstream/testing` |
| Release tags | `v1.14.<patch>-lx.<N>`, stable | `v1.15.0-lx.1-rc.<N>`, pre-releases only; the `lx.<N>` numbering is its own |
| Record of a sync | [upstream merges](../SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.md) | [moving the base to 1.15](../SPECS/TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md), §5a |
| Fork submodules | five: `wireguard-go`, `sing-tun`, `gvisor`, `utls`, `sing-quic` | four: `sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`; plus `wireguard-go` for the tests |
| Fork branches the gitlinks point to | `lx` in each | `lx-1.15` in each but `utls`; `lx` in `utls`, one commit for both lines |
| `LX_TAGS` | with `with_gvisor` and `http2legacy` | without them, with `with_ikev2`, `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` |
| Android AAR | `make lib_android`, gomobile | `make -f Makefile.lx lx-libbox`, sing-ffi |

`lx-1.15` is not merged into `lx`: `lx` stays on the stable line, and 1.15 ships only as pre-releases
from its own branch until upstream moves 1.15 to `stable`.

### 6.2 Sync with `upstream/testing`

The order is that of sections 1 and 3: the fork submodules first, then the merge of `lx` (§6.3), then
`upstream/testing`.

- **Drift.** The check of section 2 with `lx-1.15` and `upstream/testing` in place of `lx` and
  `upstream/stable`: merge-base equal to the tip means no drift.
- **Upstream rebuilds `testing` with a force-push**, and the slice merged last time is usually not in the
  new history. A plain `git merge` then reconciles upstream's commits with their own previous
  versions. So the merge is three-way with an explicit base, the previous slice; its hash is in the
  "Upstream slice" row of the task:

  ```bash
  git fetch upstream
  git merge-tree --merge-base=<previous slice> lx-1.15 upstream/testing
  ```

  The result is committed as a merge with `upstream/testing` as the second parent. Then merge-base
  equals the tip again and the next sync counts from it.
- **Nothing lost in the auto-merge.** For every upstream file the fork touches, the difference from
  upstream before the sync and after it must match, or the change must be explained.
- **Submodules.** The loop of §1.1 works as is: it takes the required commits from this branch's
  `go.mod`. The forks are merged with their upstream the same way, with the previous pin as the base
  when that branch was rebuilt too.
- **Dependency versions** (section 2a): in the script `S=upstream/testing`.

### 6.3 Changes between the lines

- **From `lx` to `lx-1.15` by merging the branch.** A fix needed on both lines is made in `lx` and arrives
  with `git merge lx`. The merge does not carry over the `upstream/stable` sync that `lx` contains:
  upstream's files, `go.mod`, `upstream.version` and the `clients/*` gitlinks stay as on
  `lx-1.15`, and upstream's fixes come with `upstream/testing`. The gitlinks of the forks stay on their
  `lx-1.15` branches.
- **After merging `lx` the branch may not build** until the next `upstream/testing` sync: backports in
  `stable` are written for the 1.14 API.
- **From `lx-1.15` to `lx` nothing is merged.** When the code of the lines differs, the fix is committed to
  each of them separately. Work that exists only on 1.15 (`masque-client`, the stream of refused
  connections) stays on `lx-1.15`.
- **A fix in a fork submodule** of both lines, `sing-tun` or `utls`, is committed to the branch of each line, and each
  line moves its own gitlink. A fix in WireGuard or AmneziaWG is written twice: for `wireguard-go` on 1.14 and for
  `transport/wireguard` or `sing-wireguard` on 1.15.

### 6.4 CI, dry run and release

- `lx-ci` runs on a push to `lx` and to any `lx-*` branch, `lx-1.15` included.
- A build of the 1.15 AAR for a device needs the branch twice: `--ref` picks the workflow with the steps
  of this line, `branch` the sources. Without `--ref` the steps of `lx` run, and they do not fit 1.15:

  ```bash
  gh workflow run lx-build.yml --ref lx-1.15 -f target=android-aar -f branch=lx-1.15
  ```

- The dry run of section 2b:

  ```bash
  gh workflow run lx-release.yml --ref lx-1.15 -f tag=v1.15.0-lx.1-rc.<N>-dryrun -f dry_run=true
  ```

- The changelog section is `#### v1.15.0-lx.1-rc.<N>` in the file of the `lx-1.15` branch; the notes of a
  pre-release are taken from it.
- `lx-release.yml` of this branch writes `lx-1.15` and links to `/blob/lx-1.15/` into the boilerplate of
  the notes. In the section itself, link to `/blob/lx-1.15/` for documents that exist only on this
  line or differ on it.
- Push `lx-1.15`, then the tag. The `-rc.<N>` suffix publishes a pre-release, so "Latest" stays with the
  1.14 line.
- The macOS 10.13 and Windows 7 legs build with upstream's patched Go, and its version differs
  between the lines: `VERSION=` in `.github/setup_go_for_macos1013.sh` and `setup_go_for_windows7.sh`.
- `lx-arch-map.yml` exists only on this line: a push that changes `docs-lx/arch-map/` publishes the
  architecture map to GitHub Pages.
