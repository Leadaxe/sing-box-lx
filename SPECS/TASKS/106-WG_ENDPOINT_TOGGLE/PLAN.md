# PLAN: 106 — WG_ENDPOINT_TOGGLE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

Contract — [SPEC.md](SPEC.md).

## Stage 1. Core

1. `adapter/idle_suspend_lx.go`: the `EndpointToggle` interface, the `EndpointStateDisabled` constant.
2. `protocol/wireguard/endpoint_toggle_lx.go`: `SetEnabled`/`Enabled` per the SPEC §2 table, the `errEndpointDisabled`/`errEndpointNotReady` errors, `notReadyError()`.
3. `protocol/wireguard/endpoint.go` (`// lx:`): the `disabled` field in the idle-suspend block; an early exit in `SuspendIfIdle`; a check in `resumeOnDial` right after `stampActivity` and again under `resumeMu` (a dial that passed the first check before the disable must not wake the node); the five dial refusals go through `notReadyError()`.
4. `protocol/wireguard/endpoint_lazy_lx.go`: `disabled` in `IdleState()` after `building` and `closing`.
5. `transport/wireguard/endpoint_suspended_lx.go`: `Suspended()`.

The budget (`TeardownForBudget`) does not change: a disabled node with a built device is already `idleAsleep && !started && !torndown`, that is, a candidate.

## Stage 2. RPC

1. `daemon/started_service.proto`: the RPC and messages in the `lx_command` block, the `GroupItem.endpointState` comment.
2. `make -f Makefile.lx lx-proto`; keep only `daemon/started_service.pb.go` and `daemon/started_service_grpc.pb.go` from the changes, revert the rest (gofumpt across the tree and submodules).
3. `daemon/started_service_endpoint_lx.go` modeled on `started_service_chain_lx.go`: `endpointManager.Get(tag)`, codes per SPEC §3, `state` from `IdleStateReporter`. A `_stub.go` twin with `Unimplemented`.

## Stage 3. Tests and build

- Unit tests per SPEC §7.
- `go test -ldflags "-checklinkname=0"` of the `protocol/wireguard`, `transport/wireguard`, `daemon`, `adapter`, `route` packages with the tags `LX_TAGS` + `with_lx_idle_suspend`, with `LX_TAGS`, and with no tags; `-race` for `protocol/wireguard`, `transport/wireguard`.
- `go build ./...` with no tags; `LX_TAGS` without `with_lx_command`; `LX_TAGS` + `with_lx_idle_suspend`; `make -f Makefile.lx lx-check`.
- gofmt of new and touched files.

## Stage 4. Docs

FEATURE 008 (state, RPC, task row), the FEATURES index (task number), FEATURE 006 (the call), `lx-energy(.ru).md` (state, the section on the toggle), `lx-config(.ru).md` §8 (state), `lxd-grpc-api(.ru).md` (the list of `lx_command` block RPCs), the Roadmap in `SPECS/README.md`, the changelog section.
