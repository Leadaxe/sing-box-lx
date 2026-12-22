# SPEC: 001 — FORK_BOOTSTRAP

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) |

Lay down the skeleton of the `sing-box-lx` downstream: remotes, the working branch, build tags, a version with `-lx`, the `// lx:` marker convention and the gating template. After the task the repository is a correct "upstream + zero features", ready to accept XHTTP ([SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md)) and AWG ([SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)).

---

## 1. Problem / context

`Leadaxe/sing-box-lx` is a fork mirror of upstream (the `SagerNet/sing-box` lineage is preserved). Before this task it had no downstream infrastructure that keeps every future change isolated and rebase-friendly (see [CONSTITUTION §3](../../CONSTITUTION.md)).

## 2. Requirements

### 2.1 Git
- `origin = Leadaxe/sing-box-lx`, `upstream = SagerNet/sing-box`. (done)
- The `lx` branch is based on the stable tag `v1.13.13`. (done)
- Default branch on GitHub = `lx`; noisy mirror branches (`dependabot/*`, `dev-*`, `copilot/*`) are out of attention (they may be deleted from origin, not required).

### 2.2 Build tags
- Introduce `with_xhttp` and `with_awg` as recognized project tags (the code itself is in [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) and [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)). Fix the canonical set of lx build tags in one place (see PLAN), reused in the DoD and CI.
- Invariant: without `with_xhttp`/`with_awg` the binary behaves like upstream.

### 2.3 Version
- `sing-box version` must print the suffix `-lx.N` (e.g. `1.13.13-lx.1`).
- The suffix is set at build time (ldflags), not hardcoded in upstream sources (minimal diff).

### 2.4 Conventions
- Document and apply the markers for edits to upstream files: `// lx:begin <feat>` … `// lx:end <feat>`.
- Adopt the gating template `include/<feat>.go` (+ `<feat>_stub.go`), like upstream `include/wireguard.go`.

### 2.5 CI skeleton
- A minimal workflow: build `lx` with the canonical tag set on linux/amd64 + `go vet` + `sing-box check` on a sample config. (The full matrix and auto-rebase are in [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.md).)

## 3. Acceptance criteria

- `go build ./...` (without tags) — OK.
- `go build -tags "<lx canon>" ./cmd/sing-box` — OK (the tags are no-op for now).
- The built binary: `./sing-box version` contains `-lx.`.
- The output file name is `sing-box`.
- The CI skeleton is green on push to `lx`.

## 4. Out of scope

- Any XHTTP/AWG code (that is [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) and [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)).
- The full CI matrix, releases, auto-rebase (that is [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.md)).
