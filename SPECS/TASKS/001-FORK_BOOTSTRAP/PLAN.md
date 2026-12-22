# PLAN: 001 — FORK_BOOTSTRAP

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. The canonical set of lx build tags

The single source of truth (use it in the Makefile, CI, DoD):

```
with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_xhttp,with_awg
```

Keep it in the `Makefile` (variable `LX_TAGS`) and duplicate it in `SPECS/CONSTITUTION.md` when it changes.

The set was updated in [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.md): extended to the full upstream feature set (`release/DEFAULT_BUILD_TAGS`) + `with_purego` + our two features, with a mandatory `-checklinkname=0` in `LX_LDFLAGS`. The current source of truth is `Makefile.lx` (`make -f Makefile.lx lx-print-tags`) and SPEC 004.

## 2. Changed / new files

| File | Type | Changes |
|------|-----|-----------|
| `Makefile` | new (or addition) | Target `lx-build`: `go build -tags "$(LX_TAGS)" -ldflags "$(LX_LDFLAGS)" -o sing-box ./cmd/sing-box`; variables `LX_TAGS`, `VERSION=…-lx.$(LX_BUILD)` |
| `.github/workflows/lx-ci.yml` | new | Skeleton: checkout → setup-go → `make lx-build` → `go vet` → `./sing-box check -c lx-test/config/xhttp_smoke.json` (the stub appears in 002) |
| `lx-test/config/*.json` | new | Sample configs for `sing-box check` (a minimal valid one, without features — for 001) |
| `SPECS/TASKS/001-.../IMPLEMENTATION_REPORT.md` | new | The report |

Version: upstream keeps the version string in `constant/version.go` (or it is set via ldflags in `cmd/sing-box`). Check the actual mechanism and **set the `-lx` suffix via `-ldflags -X`**, without editing `constant/version.go` directly (otherwise there is an extra `// lx:` diff on every rebase). If upstream does not support an ldflags override, make a minimal `// lx:` edit in `constant/version.go`.

## 3. Upstream touch zone

- Ideally **zero** edits to upstream files (everything via new files + ldflags).
- Acceptable minimum: one `// lx:` line in `constant/version.go`, if an ldflags override is impossible.

## 4. Order of work

1. Check the upstream version mechanism (`constant/version.go`, `cmd/sing-box`).
2. `Makefile` with `LX_TAGS`/`LX_LDFLAGS`/`lx-build`.
3. Sample config + CI skeleton.
4. Run the DoD, fill in the report.

## 5. Risks

- The upstream version mechanism may not accept an ldflags override — fall back to a `// lx:` edit.
- `with_xhttp`/`with_awg` as nonexistent tags do not break the build (Go ignores unknown build tags) — but there are no files with these tags yet, and that is fine.
