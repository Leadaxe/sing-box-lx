# TASKS — 001-FORK_BOOTSTRAP

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Git / GitHub
- [x] `origin` = Leadaxe/sing-box-lx, `upstream` = SagerNet/sing-box
- [x] Branch `lx` from tag `v1.13.13`
- [x] Default branch on GitHub → `lx`, push `lx`
- [x] Commits converted to the GitHub noreply email (email privacy)
- [ ] (optional, deferred) Delete noisy mirror branches from origin (`dependabot/*`, `copilot/*`, `dev-*`)

## Build / Version
- [x] Studied the upstream version mechanism: `constant/version.go` = `var Version = "unknown"`, stamped via `-ldflags -X …constant.Version`
- [x] **`Makefile.lx`** (a new file, zero edits to the upstream Makefile): `LX_TAGS`, `LX_LDFLAGS`, target `lx-build` (output `sing-box`)
- [x] The version prints `-lx.N` via ldflags (`1.13.13-lx.1`); `constant/version.go` is **untouched**

## Conventions
- [x] The `// lx:begin/end` markers are fixed in CONSTITUTION § 3.3
- [x] The `include/<feat>.go` + `<feat>_stub.go` template is confirmed on upstream `include/wireguard.go`

## CI skeleton
- [x] `.github/workflows/lx-ci.yml`: build(lx tags) + version + vet + `sing-box check`
- [x] `lx-test/config/minimal.json` (a valid config without features)

## Closing
- [x] DoD: `lx-build` OK, `version` → `-lx.1`, `check` OK, `go vet` OK; binary name `sing-box`
- [x] IMPLEMENTATION_REPORT.md
- [x] Folder → status `C`
