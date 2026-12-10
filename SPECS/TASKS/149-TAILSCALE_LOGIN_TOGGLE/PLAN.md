# PLAN: 149 — TAILSCALE_LOGIN_TOGGLE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

Contract — [SPEC.md](SPEC.md).

## Stage 1. The core

1. `adapter/tailscale_login_lx.go`: `TailscaleLoginProvider { TailscaleLogin(ctx, authKey) error }`, `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn`.
2. `protocol/tailscale/toggle_lx.go`: `SetEnabled`/`Enabled` per SPEC §2 (under `toggleAccess`, `EditPrefs` with `WantRunningSet`), `IdleState` per §2, `TailscaleLogin` per §3 (under `toggleAccess`, `State()` → refusals, `Start` with `AuthKey`, `editPrefs`, `StartLoginInteractive` in `NeedsLogin`), `checkEnabled()` for dials.
3. `protocol/tailscale/endpoint.go` (`// lx:`): the fields `disabled atomic.Bool`, `toggleAccess sync.Mutex`; `checkEnabled()` in `DialContext` after the `started` check and at the start of `ListenPacketWithDestination` (before domain resolution); a refusal in `Logout` of a turned-off node.

## Stage 2. RPC

1. `daemon/started_service.proto`: `TailscaleLogin` and `TailscaleLoginRequest` in the `lx_command` block.
2. `make -f Makefile.lx lx-proto`; keep only `daemon/started_service.pb.go` and `daemon/started_service_grpc.pb.go`, roll back the protogen noise and gofumpt over the tree and the submodules.
3. `daemon/started_service_tailscale_lx.go`: the handler per SPEC §5 (`resolveTailscaleEndpoint`, `TailscaleLoginProvider`, codes by errors); the twin in `_stub.go`.
4. `experimental/libbox/command_client_tailscale_lx.go`: `CommandClient.TailscaleLogin`.

## Stage 3. Tests and build

- Units per SPEC §9.
- `go test -ldflags "-checklinkname=0"` of the packages `protocol/tailscale`, `daemon`, `experimental/libbox` with `LX_TAGS`; `daemon` also without `with_lx_command`.
- `go build ./...` without tags; `make -f Makefile.lx lx-build`; the AAR through `build_libbox` and javap of `CommandClient`.
- gofmt of new and touched files; the packages in the lx-ci list.

## Stage 3a. Taildrop (SPEC §4)

1. `option/tailscale.go`: `DisableTaildrop`; `endpoint.go`: the field `taildropDisabled`.
2. `taildrop.go`: the 403 refusal in `handleTaildropRequest` after the endpoint lookup; `senderIDs` paired with every change of `senderNames`.
3. `taildrop_send.go`: the refusal first in `SendTaildropFile`, `false` in `taildropTargets`.
4. `senderID = 5` in `TaildropFile` (the `lx_command` block), regeneration as in stage 2; `taildropError` → `FailedPrecondition`; carrying the field over in daemon and libbox.
5. Units per SPEC §9, `sing-box check` with the key and with a typo in it.

## Stage 4. Docs

FEATURE 006 (the call and the task row), the Roadmap in `SPECS/README.md`, `lxd-grpc-api(.ru).md` (the list of RPCs of the `lx_command` block), `lx-config(.ru).md` (`disable_taildrop`), a changelog section at release.
