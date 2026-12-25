# SPEC: 049 — GO_TOOLCHAIN_PIN_FILE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | T (task) — build infrastructure, does not touch fork code |
| Status | C (complete) — in `v1.14.0-lx.20-rc.3`, see [IMPLEMENTATION_REPORT](IMPLEMENTATION_REPORT.md) |
| Reason | Publishing LxBox to F-Droid ([fdroiddata!44731](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/44731)): their builder compiles the core from source and has to learn the toolchain version from somewhere |

The Go toolchain version is recorded as a single value in `go.version` at the
repository root; every `setup-go` step in our `lx-*.yml` and external builders
(F-Droid) read it. `go.mod` is not suitable for this — it holds the language floor
(currently `1.26.0`), not the toolchain; when the floor was `1.24.7`, building on it reproduced
[SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) (dead quic-go outbounds
on vendor Android kernels).

Before this task there was no single value: the version was recorded in our
workflows in five spellings, and two files took it from `go.mod`. Details are
in the [IMPLEMENTATION_REPORT](IMPLEMENTATION_REPORT.md).

---

## 1. Why

**External consumer.** F-Droid builds `libbox.aar` itself, from source, in its
sandbox. The maintainer ([licaon-kter](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/44731))
requires that toolchain versions are not duplicated in their metadata but read
from the source repository:

> we pin these to `@stable` here, then in `prebuild:` we do grep/sed/whatever
> to extract exact version from your sourcode… because you should pin these
> libs versions in YOUR source code anyway

Before this task there was nothing to read: `go.mod` gave `1.24.7` — the
version on which [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) proved the failure of hysteria2/tuic/masque-h3 on
CPH2411.

**Internal reason.** A pin in seven places with four different spellings will
not survive every CI edit. `1.25.x` and `^1.25.4` are also floating: yesterday's
build cannot be reproduced from a commit.

## 2. What to do

### 2.1. The file

`go.version` at the repository root, one line:

```
go1.27.5
```

The format is that of the `golang/go` tags (`go1.27.5`, with the `go` prefix),
so the value works both for `git checkout` in a toolchain clone and for
`actions/setup-go` after the prefix is cut off.

Where the value comes from is in §2.4. The first one was `go1.25.12`: the latest patch
of the 1.25 branch at the time of the task, the one upstream's `build.yml`,
`linux.yml`, `docker.yml` had.

### 2.2. CI reads the file

The jobs of our `lx-*.yml` read the version from the file, they have no literal
`go-version:`. Template:

```yaml
- name: Go version pin
  id: go_pin
  run: echo "version=$(tr -d '[:space:]' < go.version | sed 's/^go//')" >> "$GITHUB_OUTPUT"

- uses: actions/setup-go@v5
  with:
    go-version: ${{ steps.go_pin.outputs.version }}
```

Affected files: `lx-build.yml`, `lx-ci.yml`, `lx-release.yml`,
`lx-musl-toolchain-mirror.yml`. The upstream workflows (`build.yml`, `linux.yml`,
`docker.yml`, `lint.yml`) keep their own literal: we leave them alone for cheap merges.

> ⚠️ `go-version-file: go.mod` installs the language floor from `go.mod` (currently `1.26.0`), not the pin.
> With the floor at `1.24.7` this caused the
> [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) regression. Read the version only
> from `go.version`.

### 2.3. What not to touch

- The `go` line in `go.mod` is the language floor, not the toolchain; this task did not change it
  (`1.24.7` then, `1.26.0` now). Raising it is a separate decision with an eye on upstream parity.
- Matrix jobs with `${{ matrix.go }}` — there the version is set deliberately.
- `badlinkname` and its Go 1.24.x requirement
  ([FEATURE 001](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)) — a limit of the
  desktop build, not related to the Android AAR: in the AAR this tag goes with
  `-checklinkname=0`, and [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) is device-verified on 1.25.

### 2.4. Current value and the legacy legs

Owner decision 2026-12-12: the main build of the core is always on the latest
Go release. On the 1.14 line (`lx`) `go.version` is `go1.27.5`; on the 1.15
line (`lx-1.15`) as well. All desktop and router assets and both AARs are
built with it.

The binaries for old systems are built the way upstream builds them: the
macOS 10.13–12 leg (`darwin-amd64-legacy-macos-10.13`) and the Windows 7 leg
run on upstream's patched Go, installed by its own
`.github/setup_go_for_macos1013.sh` and `.github/setup_go_for_windows7.sh`
(on `upstream/stable` both pin `1.26.12`). These legs do not read
`go.version`; the macOS 10.13 step checks that the Go in use is the
`VERSION` from upstream's script.

On Go 1.27 the 1.14 code needs the `http2legacy` build tag (upstream
`5e867275e`, `release/DEFAULT_BUILD_TAGS`): without it `x/net/http2` wraps
`net/http` and HTTP/2 connection reuse and reset break. The tag is in
`LX_TAGS`, in the lx-ci `BASE_TAGS` and in the AAR tags; on Go before 1.27
it changes nothing.

### 2.5. The Kotlin compiler: `kotlin.version`

Since 1.15 the AAR carries classes compiled by `kotlinc`, which `sing-ffi` takes from
the environment. The GitHub runner image has a compiler of its own and changes it
without notice; another compiler gives another `classes.jar`, and F-Droid compares the
APK with ours byte for byte. So the version is pinned the same way: `kotlin.version` at
the repository root, one line, `2.5.0` (the `JetBrains/kotlin` tag without the `v`).

`make -f Makefile.lx lx-kotlinc` downloads that compiler from the JetBrains release into
`build/kotlin/kotlinc` and checks it against `LX_KOTLIN_SHA256`. The AAR jobs of
`lx-release.yml` and `lx-build.yml` run it, put it first in `PATH` and `KOTLIN_HOME`, and
fail if `kotlinc -version` differs. A bump changes `kotlin.version` and the sum in one commit.

## 3. How to verify

1. `cat go.version` → the value from §2.4.
2. In the log of any `lx-*.yml` job that installs Go by `go.version` — this version, not `1.24.x`.
3. `grep -n "go-version:" .github/workflows/lx-*.yml` — no literal pins.
4. Changing the value in `go.version` changes the version in all these jobs at once.

## 4. Who consumes this externally

After a tag is cut, the F-Droid metadata will do roughly this:

```yaml
- export GO_VERSION=$(tr -d '[:space:]' < go.version)
- '[[ $GO_VERSION ]]'
- git -C $$go$$ checkout -q $GO_VERSION
```

The value must match the tag name in `golang/go`, so the format has the `go`
prefix.

## 5. Definition of Done

- [x] `go.version` at the root (`go1.25.12` at the time of the task)
- [x] All non-matrix `go-version:` in `lx-*.yml` read this file
- [x] `go.mod` is unchanged
- [x] CI is green, the version from the file is visible in the setup-go log (1.25.12 at the time of the task)
- [x] The value lands in the next release tag (LxBox needs it for F-Droid)
