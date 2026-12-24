# SPEC: 149 — TAILSCALE_LOGIN_TOGGLE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [006-OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — logging a Tailscale node in with a new key and turning it off/on without restarting the core; the node's Taildrop switch and the sender of an incoming file |
| Status | D (done, device-verified) — prerelease `v1.14.4-lx.30-rc.1` 2026-11-02; LxBox on an arm64 AVD (Android 14) against login.tailscale.com: Logout → `TailscaleLogin` → Running ≈2 s without reload; a node with a rejected key → `TailscaleLogin` with a valid one → Running ≈2 s; turning off → `disabled`/Stopped, turning on → `up`/Running. §4 (Taildrop, 2026-11-02) — I (implemented), units; not checked on a device |
| Branch | `lx` |
| Build tag | the core — no tag (methods without a call behave as upstream); the RPC — `with_lx_command` |
| Related | [106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) (the WG/AWG switch, the same RPC), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) (Tailscale node status) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The switch suspends the client the way `on_demand` does; login with a new key is `Client.Login` of our `sing-tailscale` fork. The sender ID of a received file comes with the event of a finished receive.

## Contents

- [1. Purpose](#1-purpose)
- [2. Turning off and on](#2-turning-off-and-on)
- [3. Login](#3-login)
- [4. Taildrop](#4-taildrop)
- [5. RPC](#5-rpc)
- [6. Implementation map](#6-implementation-map)
- [7. Boundaries](#7-boundaries)
- [8. What to watch on merge](#8-what-to-watch-on-merge)
- [9. Tests](#9-tests)

## 1. Purpose

The node on the owner's phone dropped out of the tailnet: control rejected the key ("invalid key: API key does not exist"), and the node stayed in `NeedsLogin`. Without this task the key can be changed only by writing `auth_key` into the config and restarting the service, and that cuts all traffic. At the request of LxBox (the owner's decision 2026-11-02) two calls are added:

1. **Login** with a passed auth key, without restarting the box. An empty key = interactive login (AuthURL in the status).
2. **Turning off/on** the node, like WG/AWG in [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md): the node leaves the tailnet keeping its identity, dials through it are rejected, the rest of the box works. Turning off and on in a row = "restart one stuck node".

A second LxBox request, the owner's decision 2026-11-02 — §4:

3. **A Taildrop switch** of the node. In upstream the node always accepts files from its own devices if file sharing is on in the admin console; the client cannot refuse a file, only delete it after it is received.
4. **The sender of an incoming file.** The permissions for service files in LxBox and the launcher are bound to the sender device, while a peer name can be changed; a stable node ID is needed.

## 2. Turning off and on

Reuses `adapter.EndpointToggle` and the `SetEndpointEnabled` RPC from [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md); there are no new calls.

| State before | `SetEnabled(false)` | `SetEnabled(true)` |
|---|---|---|
| running, on | the `disabled` flag, then `EditPrefs(WantRunning=false)` | no-op |
| running, off | no-op | `EditPrefs(WantRunning=true)`, then the flag is cleared |
| not running / closing | `os.ErrClosed` | `os.ErrClosed` |

- `WantRunning=false` moves the backend to `Stopped`: the connection to control and the magicsock peers are closed, in the admin console the node is offline. The keys and state in `state_directory` are not touched. Turning on is an ordinary reconnect without re-authorization, as long as the node key has not expired.
- The flag is set before `EditPrefs` when turning off and cleared after it when turning on: during the whole transition dials get a refusal. The `EditPrefs` error is returned; the flag stays off in both cases (the node does not work, dials do not wait).
- A dial through a turned-off node (`DialContext`, `ListenPacket`) at once gets `Tailscale endpoint is disabled`. Without this check the dial would go into the netstack without peers (gVisor on the 1.14 line, `tun.Go` on 1.15) and wait up to `C.TCPTimeout` (TCP) or be lost without an error (UDP). The check stands before domain resolution: a turned-off node does no DNS.
- The `tailscale` DNS transport: queries to the tailnet resolvers go as a dial through the endpoint and are rejected by the same check. MagicDNS answers from the last network map are given, a dial to the obtained address is rejected.
- Established streams are not cut: after `Stopped` they stand and either come alive after turning on (the same addresses, TCP retransmits) or die by their own timeouts. Incoming traffic (peers to us, exit node, Taildrop receiving) does not work at `Stopped`.
- `IdleState()`: `disabled` for a turned-off node, `up` for a running turned-on one, `down` for a not running one. The backend state (`NeedsLogin`, `Running`, `Stopped`) is in `GetTailscaleStatus` ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)).
- **Not persisted.** `EditPrefs` writes `WantRunning=false` into the state, but at every start tsnet passes `UpdatePrefs` with `WantRunning=true`, and the saved value is overridden; the refusal flag lives only in memory. A reload and a service restart bring the node up turned on, as in [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md).
- For groups a turned-off node = a dead node, as in [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) §5.

## 3. Login

`Login(ctx, authKey)` repeats the path of `tsnet.Server.start` without recreating `tsnet.Server`:

1. `localBackend.Start(ipn.Options{UpdatePrefs: prefs, AuthKey: authKey})` with the same prefs set that tsnet assembles at start and the upstream `Logout` (`Hostname`, `WantRunning=true`, `ControlURL`, `AdvertiseTags`), then the endpoint's `editPrefs` (routes, exit node, SSH, relay).
2. If after that the backend is in `NeedsLogin` — `StartLoginInteractive`. With a key control registers the node by the key; without a key an AuthURL appears, as at a start without `auth_key`.

| Condition | Result |
|---|---|
| the backend is `Running` or `Starting` | refusal `Tailscale is already logged in, log out first`; the key is not applied |
| the node is turned off (§2) | refusal `Tailscale endpoint is disabled` |
| the endpoint is not running | `os.ErrClosed` |
| otherwise (`NeedsLogin`, `NeedsMachineAuth`, `NoState`) | login per §3.1–2 |

- The refusal for a logged-in node is because tsnet applies the key only outside `Running` ("Ignoring authkey"): an implicit Logout inside would erase the node identity without an explicit action. Changing the key of a live node = `TailscaleLogout`, then `TailscaleLogin`.
- A registration error (a wrong or expired key) arrives asynchronously, as at start: in the backend state and the `health` of the status. The call returns an error only if the backend could not be started.
- After login the identity lives in `state_directory`; at the next start the `auth_key` from the config is ignored while the node is logged in. The client should write the new key into the config too — in case the state is lost.
- The key is not written to the log and is not returned in any response. `KeyAuth` of the status ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)) reflects only the config.
- The upstream `Logout` of a turned-off node is rejected with the same error: it restarts the backend with `WantRunning=true` and would turn the node on bypassing the flag.

## 4. Taildrop

### 4.1 `disable_taildrop`

```json
{ "type": "tailscale", "tag": "ts", "disable_taildrop": true }
```

The field is absent or `false` — as upstream. `true`:

| Path | Result |
|---|---|
| peer API `/v0/put/` (PUT of a file and the GET of resuming) | 403 `Taildrop is disabled on this node`; the sender gets an error with this text |
| `SendTaildropFiles` from this node | `FailedPrecondition` `Taildrop is disabled on this node`, before checking the node state |
| node status (`GetTailscaleStatus`, the status stream) | `canShareFiles = false`, for all peers `canReceiveFiles = false` |
| the Taildrop folder | from [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §5.4 (lx.53): not created at start and not walked for old partial files; a file or a link in its place does not fail the node |
| files already lying in `taildrop_directory` | stay on disk untouched; from [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §5.4 (lx.53) the inbox is empty and opening and deleting answer `Taildrop is disabled on this node`; the files show again once the flag is removed |

- The check stands before the upstream permission checks: with Taildrop turned off the node looks neither at the peer's permissions nor at the admin console capability.
- The other devices of the tailnet see the node as a recipient: this is decided by control (`CapabilityFileSharing`, `PeerCapabilityFileSharingTarget`), not by the node. The sender learns of the refusal from the 403 response.
- A config key: changed by reload, no switching on the fly.

### 4.2 `senderID` of a received file

`TaildropFile` (adapter, proto, libbox) gets `senderID` — the stable node ID of the sender, the same as `TaildropReceivingFile.senderID` during receiving.

```proto
message TaildropFile {
  ...
  string senderID = 5; // empty for files received before the core restarted
}
```

- Stored in memory next to `senderName` and cleared together with it (file deletion, the file vanished from disk). After the core restarts, for files lying on disk both fields are empty.
- libbox: `TaildropFile.SenderID` (`getSenderID()` in javap).

## 5. RPC

```proto
rpc TailscaleLogin(TailscaleLoginRequest) returns (google.protobuf.Empty) {}

message TailscaleLoginRequest {
  string endpointTag = 1;
  string authKey = 2; // empty: interactive login, AuthURL in the status
}
```

| Code | When |
|---|---|
| `FailedPrecondition` | the service is not in `STARTED`; the endpoint is not running; the node is turned off; the node is already logged in |
| `NotFound` | there is no endpoint with this tag |
| `InvalidArgument` | the endpoint is not Tailscale |
| `Unavailable` | the backend did not start or did not begin the login |
| `Unimplemented` | a build without `with_lx_command` |

`SetEndpointEnabled` with the tag of a Tailscale node works with no changes in the handler; in the response `state` is per §2. `GetOutbounds` gives the same `endpointState` for Tailscale nodes (before this task the field was empty).

libbox for LxBox: `CommandClient.TailscaleLogin(endpointTag, authKey string) error` → in javap `public native void tailscaleLogin(java.lang.String, java.lang.String) throws java.lang.Exception`. Turning off is the existing `setEndpointEnabled`.

## 6. Implementation map

| File | What |
|---|---|
| `adapter/tailscale_login_lx.go` | `TailscaleLoginProvider`, the errors `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn` |
| `protocol/tailscale/toggle_lx.go` | `SetEnabled`, `Enabled`, `IdleState`, `TailscaleLogin`, `checkEnabled` |
| `protocol/tailscale/endpoint.go` | `// lx:` fields `disabled`, `toggleAccess`; the check in `DialContext` and `ListenPacketWithDestination`; the check in `Logout` |
| `daemon/started_service.proto` + regeneration of `*.pb.go` | the RPC and message in the `lx_command` block |
| `daemon/started_service_tailscale_lx.go` / `_stub.go` | the `TailscaleLogin` handler and the `Unimplemented` twin |
| `experimental/libbox/command_client_tailscale_lx.go` | `CommandClient.TailscaleLogin` |
| `option/tailscale.go` | `// lx:` field `DisableTaildrop` |
| `protocol/tailscale/endpoint.go` | `// lx:` field `taildropDisabled` from the option |
| `protocol/tailscale/taildrop.go` | `// lx:` the 403 refusal in `handleTaildropRequest`; the `senderIDs` map next to `senderNames` |
| `protocol/tailscale/taildrop_send.go` | `// lx:` the refusal in `SendTaildropFile`, `false` in `taildropTargets` |
| `adapter/tailscale.go`, `adapter/tailscale_login_lx.go` | `// lx:` field `TaildropFile.SenderID`; the error `ErrTaildropDisabled` |
| `daemon/started_service.proto`, `started_service_taildrop.go` | `senderID = 5` in the `lx_command` block; `ErrTaildropDisabled` → `FailedPrecondition`, carrying `SenderID` over |
| `experimental/libbox/command_types_taildrop.go` | `// lx:` field `TaildropFile.SenderID` |

## 7. Boundaries

- There is no CLI command: management is from LxBox and through `lxd` (the same handler).
- The core does not watch the key and does not change it itself; when to call login is decided by the client from `GetTailscaleStatus`.
- The `system_interface` mode (the Tailscale system TUN): turning off brings the backend down in the same way; OS traffic into an interface without peers goes nowhere.

## 8. What to watch on merge

- `protocol/tailscale/endpoint.go`: the checks in `DialContext` (right after `started`) and at the start of `ListenPacketWithDestination`; `Logout` — the order `Start` → `editPrefs` → `StartLoginInteractive`, which `TailscaleLogin` repeats.
- `tsnet.Server.start` in `sagernet/tailscale`: the prefs set and `UpdatePrefs` with `WantRunning=true` at start — "not persisted" of §2 rests on it.
- `daemon/started_service.proto`: the `lx_command` block is carried over by hand, `*.pb.go` — only by regeneration.
- `TaildropFile` in the proto is an upstream message: if upstream takes number 5, our `senderID` moves to the next free one, the clients are rebuilt.
- `protocol/tailscale/taildrop.go`: every change of `senderNames` is accompanied by the same for `senderIDs`; a new upstream branch that clears `senderNames` without a pair will leave an extra entry in memory.

## 9. Tests

- `protocol/tailscale/toggle_lx_test.go`: a refusal of dial and listen for a turned-off node before domain resolution; `IdleState` by the three states; `SetEnabled` and `TailscaleLogin` on a not running node → `os.ErrClosed`; login on a turned-off node → `ErrTailscaleDisabled`; `Logout` of a turned-off node is rejected.
- `daemon/started_service_tailscale_lx_test.go`: the `TailscaleLogin` codes — `FailedPrecondition` (the service is not running, `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn`, `os.ErrClosed`), `NotFound`, `InvalidArgument`, `Unavailable`; the key reaches the endpoint; `_stub_lx_test.go`: `Unimplemented`.
- `experimental/libbox`: a request through a replaced `StartedServiceClient`, the gRPC code reaches the caller.
- `protocol/tailscale/taildrop_lx_test.go`: 403 on PUT and GET of the peer API with `disable_taildrop`; a refusal of `SendTaildropFile` and `canShareFiles = false` on a running and a not running node; `SenderID` in the inbox, cleared on deletion, empty after the manager restarts.
- `daemon/started_service_taildrop_lx_test.go`: `ErrTaildropDisabled` → `FailedPrecondition`; `SenderID` in the proto.
- Login by key and `WantRunning` against a live control are not covered by units: a tailnet or Headscale is needed. Taildrop between two nodes — also.
