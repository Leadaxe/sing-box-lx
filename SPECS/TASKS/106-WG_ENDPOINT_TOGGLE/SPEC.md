# SPEC: 106 — WG_ENDPOINT_TOGGLE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [008-ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — manual enable and disable of a WG/AWG endpoint over gRPC |
| Status | D (done) — released in `v1.14.2-lx.4`; unit tests green, no live run through the launcher; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | core — no tag (the methods behave like upstream when not called); RPC — `with_lx_command` |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (sleep levels, `resumeOnDial`), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) (`IdleState`, build budget), [075](../073-CHAIN/HISTORY.md#task-075) (model for an RPC toggle) |

## 1. Purpose

A client (the launcher through `lxd`) disables a WG/AWG node without editing the config or restarting the core: the tunnel's socket is closed, and dials through the node are rejected until the node is enabled again. The owner's decision.

## 2. Semantics

Disabling reuses the sleep of [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md): an awake node is put to sleep the same way the idle tick does it, and the `disabled` flag keeps a dial from waking it.

| State before | `SetEnabled(false)` | `SetEnabled(true)` |
|---|---|---|
| `up` | `started=false`, `idleAsleep=true`, `sleepSince=now`, `Suspend()` (the socket is closed, established streams stop; the session keys stay), `budget.Notify()` | — (no-op) |
| `asleep` | flag only | flag cleared; `Resume()` immediately; on success → `up` |
| `torn_down` / `never_built` | flag only | flag cleared; the next dial builds the device through the budget |
| `down` (closing) | `os.ErrClosed` | `os.ErrClosed` |
| already in the target state | no-op | no-op |

- An enable while the session is younger than 180 s costs no handshake: the keys survive the pause ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), "The sleep and wake mechanism"). An older session starts a handshake at once.
- A node that upstream's `on_demand` wants asleep is not woken by an enable: it goes back to `asleep` and wakes by a dial or when `on_demand` needs it ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)).
- A `Resume()` error on enable is returned; the flag is already cleared, the node stays asleep, and the next dial repeats the wake-up (the same logic as in `resumeOnDial`).
- All transitions run under `resumeMu`. A disable that arrives during a rebuild waiting for the budget waits for it to finish (up to 15 s).
- A dial through a disabled node (`DialContext`, `ListenPacket`, the L3 forward `WritePackets`) gets `WireGuard endpoint is disabled`; the former `WireGuard is not ready yet` error stays for all other refusals.
- Idle tick: `SuspendIfIdle` exits at once, `TeardownIfSlept` works — a disabled node sleeps and can be released completely (then the keys go too). The budget (`lx.wg.idle.build_max`) may pick a disabled node with a built device as a victim, like any sleeping one.
- `IdleState()` reports `disabled` over any sleep level; only `building` and `down` on close have a higher priority.
- The state is not persisted between boxes: a new box (reload, `/admin/apply`) creates all endpoints enabled.

## 3. RPC

```proto
rpc SetEndpointEnabled(SetEndpointEnabledRequest) returns (SetEndpointEnabledResponse) {}

message SetEndpointEnabledRequest {
  string tag = 1;
  bool enabled = 2;
}
message SetEndpointEnabledResponse {
  string state = 1; // GroupItem.endpointState after the call
}
```

| Code | When |
|---|---|
| `FailedPrecondition` | the service is not in `STARTED`; the endpoint is closing |
| `NotFound` | no endpoint with this tag |
| `InvalidArgument` | the endpoint is not WG/AWG (does not implement `adapter.EndpointToggle`) |
| `Unavailable` | enable: `Resume()` did not bring the device up; the node is enabled but asleep |
| `Unimplemented` | a build without `with_lx_command` |

`GetOutbounds` returns the new state in `GroupItem.endpointState` with no changes in the handler.

## 4. Implementation map

| File | What |
|---|---|
| `adapter/idle_suspend_lx.go` | `EndpointToggle`, `EndpointStateDisabled = "disabled"` |
| `protocol/wireguard/endpoint_toggle_lx.go` | `SetEnabled`, `Enabled`, `notReadyError` |
| `protocol/wireguard/endpoint_start_lx.go` | the field `disabled` in `lifecycleLx` |
| `protocol/wireguard/endpoint.go`, `protocol/wireguard/peer.go` | the refusal sites → `w.notReadyError()`: five in `endpoint.go`, one for a dial through a selected peer |
| `protocol/wireguard/endpoint_idle_lx.go` | early exit in `SuspendIfIdle`; two checks in `resumeOnDial` (before and under `resumeMu`) |
| `protocol/wireguard/endpoint_lazy_lx.go` | the `disabled` branch in `IdleState()` |
| `protocol/wireguard/tunnel_lx.go` | the steps `Suspend()`, `Resume()`; `Suspended()` — for the tests |
| `daemon/started_service.proto` + regenerated `*.pb.go` | the RPC and two messages in the `lx_command` block; the `GroupItem.endpointState` comment |
| `daemon/started_service_endpoint_lx.go` / `_stub.go` | the handler and the `Unimplemented` twin |
| `experimental/libbox/command_client_endpoint_lx.go` | `CommandClient.SetEndpointEnabled(tag, enabled)` → `*EndpointToggleResult{State}` for LxBox; no tag, like `command_client_chain_lx.go` |

Upstream files: `protocol/wireguard/endpoint.go` (lines inside our `// lx:` zones), `daemon/started_service.proto` (the `lx_command` block), the regenerated `daemon/*.pb.go`. The AAR tag set does not change: `with_lx_command` is already in `LX_FFI_TAGS_ADD` (`Makefile.lx`).

## 5. Boundaries

- The handler is shared by `lxd` and libbox. LxBox calls `CommandClient.SetEndpointEnabled`; the reply is an object, not a bare string ([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)). The client file has no tag: against a build without `with_lx_command` the method gets `Unimplemented` from the server.
- Without `with_lx_idle_suspend` (desktop) there is no tick: a disabled node stays asleep with a built device until it is enabled or closed.
- For groups a disabled node is a dead node (owner's decision 2026-09-26): urltest steers traffic away with a penalty and the failover dial of [SPEC 054](../019-URLTEST/HISTORY.md#task-054); a selector with a disabled node selected returns an error on every dial until the selection is changed or the node is enabled. The core neither warns nor switches; the client checks `GetGroups` itself if it wants to.

## 6. What to watch on merge

- `protocol/wireguard/endpoint.go`: the calls of `resumeOnDial` (the body is in `endpoint_idle_lx.go`), the five `notReadyError()` returns in `WritePackets`/`DialContext`/`ListenPacketWithDestination` (upstream has `E.New("WireGuard is not ready yet")` there on `!w.started.Load()`). If upstream changes the shape of the refusal, move the `notReadyError()` call. The same in `peerStack.prepare` of `peer.go`.
- `protocol/wireguard/tunnel_lx.go`: `Suspend`/`Resume` use upstream's fields `idle`, `active` and the mutex `stateAccess` of `endpoint.go`.
- `daemon/started_service.proto`: the `lx_command` block is carried over by hand, `*.pb.go` only by regeneration.

## 7. Tests

- `protocol/wireguard/endpoint_toggle_lx_test.go`: disable of an awake node (Suspend, `disabled`, dial/listen/L3 refusal with the new error, the tick leaves it alone), of a sleeping and of a torn-down one; enable (Resume, `up`, the idle clock starts at the enable); a Resume error (the node sleeps, the next dial wakes it); idempotence; `SetEnabled` after `Close`; `TeardownIfSlept` on a disabled node; enable of a torn-down and a `never_built` node without a build, build on the next dial; budget victim. `TestLiveTunnel` (`endpoint_live_lx_test.go`): an off and on within the session leaves the handshake time as it was, after a teardown the handshake is new.
- `daemon/started_service_endpoint_lx_test.go`: the codes `NotFound`/`InvalidArgument`/`FailedPrecondition`/`Unavailable`, `state` in the reply; `_stub_lx_test.go`: `Unimplemented`.
- `experimental/libbox/command_client_endpoint_lx_test.go`: the request and `State` through a substituted `StartedServiceClient`, the gRPC error code reaches the caller; the shape of `EndpointToggleResult` (exported scalars only). The [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md) guard `TestCommandClientNoPointerBearingCValueReturns` covers the new method.
