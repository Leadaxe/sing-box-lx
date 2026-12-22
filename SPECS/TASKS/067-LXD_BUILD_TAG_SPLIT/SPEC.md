# SPEC: 067 — LXD_BUILD_TAG_SPLIT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (refactor) — split `with_lx_command` into two tags: the daemon gets its own `with_lxd`, the command RPCs stay behind the old tag |
| Status | C (complete) — in the tree, unit tests green, all four tag combinations built, the Win7 set verified by cross-build |
| Branch | `lx` |
| Base | `35074cd71` |
| Related | [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (the RPCs that stay behind `with_lx_command`), [SPEC 055](../055-LXD_DAEMON_SKELETON/SPEC.md) (the daemon moving to `with_lxd`), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** the `//go:build` lines in 46 files of `lxd/` and two files
`cmd/sing-box/cmd_lxd_lx{,_test}.go`; `LX_TAGS` in
[Makefile.lx](../../../Makefile.lx); the tag sets in
[lx-ci.yml](../../../.github/workflows/lx-ci.yml) and
[lx-release.yml](../../../.github/workflows/lx-release.yml). The logic does not change — only build tags and comments are edited.

## Why

A single tag `with_lx_command` gated two unrelated things:

1. **The libbox command protocol extensions** ([SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)) — `URLTestOutbound`,
   `GetRules`, `GetGroups` in `daemon/` and `experimental/libbox/`. LxBox
   depends on them: the per-node latency test and the rules screen.
2. **The `sing-box lxd` daemon** — the whole `lxd/` package and the subcommand.

While they shared a tag, one could not be built without the other. The owner
needed a build without the daemon but with the RPCs — first of all for Win7, where
the Windows service is not implemented and log rotation is not either, so the subcommand
would exist without what makes it a daemon.

Just removing `with_lx_command` from Win7 breaks LxBox: the RPCs
go to the stub `started_service_command_lx_stub.go` and start answering
`codes.Unimplemented`. The saving is 0.3 MB out of 46.

## Design

### Two tags instead of one

| Tag | What it gates | Where it is needed |
|---|---|---|
| `with_lx_command` | the [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) RPCs in `daemon/`, `experimental/libbox/` | desktop, Win7, **AAR** |
| `with_lxd` | the `lxd/` package + the `sing-box lxd` subcommand | desktop, server builds |

The tags are independent: `with_lxd` does not imply `with_lx_command` and vice versa.
The daemon uses the gRPC service `daemon.StartedService`, but not its
lx extensions — those answer client requests and are not called by the daemon.

### The AAR loses nothing

`gomobile` builds `experimental/libbox`, which `lxd/` does not import —
the daemon was not in the AAR before either. Checked:
`go list -deps ./experimental/libbox | grep sing-box/lxd` gives zero. The tag
`with_lx_command` in `sharedTags`
([cmd/internal/build_libbox/main.go:88](../../../cmd/internal/build_libbox/main.go))
is there for the RPCs and stays untouched.

### Win7: minus the daemon, plus the same RPCs

In `lx-release.yml` the `legacy_win7` branch removes two tags:
`with_naive_outbound` (cronet-go has no build for windows/386) and `with_lxd`.
`with_lx_command` stays — the comment next to it explains why: removing it
along with the others would bring back the mistake the separate `with_lxd` was
introduced to prevent.

### Package stub

`lxd/stub.go` behind `//go:build !with_lxd` keeps the package buildable without the tag —
`go build ./...` must not fail on a package whose files are all under a tag.
The comment in it explains why there are two tags, so the next reader does not
"fix" the divergence back.

## Out of scope

- **Renaming `with_lx_command`.** The tag is named after its content
  (command protocol) and is mentioned in CONSTITUTION §3.6 as the model of RPC gating;
  renaming it would mean editing specs [015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md), [035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md), [037](../037-RUNNING_CONFIG_RPC/SPEC.md) and [058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) with no
  change of behavior.
- **A separate tag for the observability plane** ([SPEC 065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md)) or the client
  directory ([SPEC 066](../066-LXD_CLIENT_IDENTITY/SPEC.md)). These are parts of the daemon, not standalone surfaces;
  splitting further would create combinations nobody builds.
- **A Windows service for the daemon.** Win7 is excluded because of its absence, but implementing the service is a separate task (see the roadmap of
  FEATURE 014).

## Acceptance

- [x] With `with_lxd` the subcommand exists: `sing-box lxd --help` prints the description.
- [x] Without `with_lxd` the subcommand is absent: `unknown command "lxd"`.
- [x] Without `with_lxd` the `lxd/` package is not among the dependencies of the binary
  (`go list -deps ./cmd/sing-box | grep -c sing-box/lxd` = 0; with the tag = 1).
- [x] Without `with_lxd` but with `with_lx_command` the [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) RPCs work: the stub marker
  `rebuild with -tags with_lx_command` is absent from the binary.
- [x] The Win7 set (`LX_TAGS` minus `with_naive_outbound` minus `with_lxd`)
  builds under `GOOS=windows GOARCH=386`, `lxd/` is not in the dependencies,
  `with_lx_command` is in place.
- [x] The `lxd/` package builds with no tags (the stub `lxd/stub.go`).
- [x] Unit tests green under `-race` with the new tag set; `go vet` clean;
  `gofmt` clean.
- [x] AAR: `experimental/libbox` does not pull in `lxd/` (was 0 and stays 0), the tag
  set of the gomobile build is unchanged.
