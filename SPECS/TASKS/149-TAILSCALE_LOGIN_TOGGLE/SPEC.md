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
| running, on | the `disabled` flag, then the client is suspended (`Client.SetSuspended`) | no-op |
| running, off | no-op | the client is resumed, then the flag is cleared |
| not running / closing | `os.ErrClosed` | `os.ErrClosed` |

- Turning off suspends the client the way upstream's `on_demand` does: the connection to the control server and to DERP and the UDP sockets are closed, the state is `Stopped`, in the admin console the node is offline. The identity, the WireGuard keys in memory and the state in `state_directory` are not touched, the addresses stay on the interface, the routes leave it. Turning on resumes the registration the client keeps in memory, without re-authorization, as long as the node key has not expired.
- The flag is set before the suspend when turning off and cleared after the resume when turning on: during the whole transition dials get a refusal. Neither call waits: `SetEnabled(true)` returns before the node is connected, and a dial made at once waits in the network stack until the tunnel is up. The only error is `os.ErrClosed`.
- `on_demand` does not wake a turned-off node: the orders of upstream's reference manager (`SetKeepIdleConnections`) are skipped while the flag is set.
- A dial through a turned-off node (`DialContext`, `ListenPacket`) at once gets `Tailscale endpoint is disabled`, and so do the packets of the `tun` inbound (`WritePackets`). Without this check the dial would go into the network stack without peers and wait up to `C.TCPTimeout` (TCP) or be lost without an error (UDP). The check stands before domain resolution: a turned-off node does no DNS.
- The `tailscale` DNS transport: MagicDNS answers from the last network map are given, a dial to the obtained address is rejected. Queries to the resolvers of the tailnet go on the 1.15 line past `DialContext` of the endpoint, straight into its network stack (`Resolver.route` in `submodules/sing-tailscale/dns.go`), so they end by their own timeout, not by a refusal at once. On the 1.14 line they are rejected by the same check.
- Established streams are not cut: they stand and either come alive after turning on (the same addresses, TCP retransmits) or die by their own timeouts. Incoming traffic (peers to us, exit node, Taildrop receiving) does not work on a turned-off node.
- `IdleState()`: `disabled` for a turned-off node, `up` for a running turned-on one, `down` for a not running one, `failed` for one that failed to start ([SPEC 175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md)). The backend state (`NeedsLogin`, `Running`, `Stopped`) is in `GetTailscaleStatus` ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)).
- Turning off ends the wait for an interactive login: the state is `Stopped`, the AuthURL leaves the status. Turned on, the node starts the login anew and gets a new URL.
- **Not persisted.** The refusal flag lives only in memory and nothing about the switch is written into the state. A reload and a service restart bring the node up turned on, as in [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md).
- For groups a turned-off node = a dead node, as in [SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) §5.

## 3. Login

`TailscaleLogin` calls `Client.Login` of our `sing-tailscale` fork (`submodules/sing-tailscale/lx.go`); the client is not recreated:

1. The key replaces the one the client keeps (`Session.SetAuthKey`), and the client starts the registration anew, as at start. With a key the control server registers the node by the key; without a key an AuthURL appears, as at a start without `auth_key`. The routes, the exit node, SSH and the relay are the options of the client and do not change.
2. The control server rejected the key — the client goes on with the interactive login: the state is `NeedsLogin`, the AuthURL is in the status.

| Condition | Result |
|---|---|
| the node is logged in: the state is `Running`, `NeedsMachineAuth` or `NeedsTailnetLock`, or the client has a network map and does not wait for a login (`Stopped`, `Starting`) | refusal `Tailscale is already logged in, log out first`; the key is not applied |
| the node is turned off (§2) | refusal `Tailscale endpoint is disabled` |
| the endpoint is not running | `os.ErrClosed` |
| otherwise (`NeedsLogin`, `Starting` without a network map) | login per §3.1–2 |

- The refusal for a logged-in node is because the client keeps its registration and does not apply the key: an implicit Logout inside would erase the node identity without an explicit action. Changing the key of a live node = `TailscaleLogout`, then `TailscaleLogin`.
- The call does not wait for the registration and does not report its error. A wrong or expired key is seen by the state: `NeedsLogin` with an AuthURL instead of `Running`. The reason is in the log only, `WARN` `authenticate with auth key: register node: <text of the server>…`; the `health` of the status does not have it on the 1.15 line. The call returns an error if the client is closed or the context of the call has ended.
- After login the identity lives in `state_directory`; at the next start the `auth_key` from the config is ignored while the node is logged in. A profile of another control server is not used: with a new `control_url` the node registers anew, the old profile stays in the file. The client should write the new key into the config too — in case the state is lost.
- The key is not written to the log and is not returned in any response. `KeyAuth` of the status ([SPEC 115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)) reflects only the config.
- `Logout` tells the control server that the node key has expired, erases the profile of the node from the state and starts the interactive login at once. If the server does not answer, it returns an error and the node stays logged in.
- The upstream `Logout` and `TailscaleReauthenticate` of a turned-off node are rejected with the same error as a dial: the login it starts would bring the node up past the flag. `TailscaleReauthenticate` holds the switch until the login has started, as `TailscaleLogin` does.

### Login notification

While a node waits for an interactive login, the core sends a platform notification, so that the person learns of it outside the application: a tap opens the login page. Upstream removed it in `1914b7044e` (v1.15.0-beta.7), we keep it.

| Field | Value |
|---|---|
| `Identifier` | `tailscale-authentication/<tag>` — nodes differ by it |
| `TypeID`, `TypeName` | `10` for every node, `Tailscale Authentication Notifications` |
| `Title`, `Body` | `Tailscale Authentication`, `Tailscale outbound[<tag>] is waiting for authentication.` |
| `OpenURL` | the AuthURL |

- One notification per URL: a status that repeats the URL sends nothing, a new URL is sent under the same `Identifier`.
- It is canceled, with the same `Identifier` and `TypeID`, when the node no longer waits: it has logged in, a login started anew, the node fell asleep or was turned off, the endpoint closes. A node that is asleep or turned off sends none.
- The URL comes from the client's snapshots, as the status does; the client has had no callback for it since `1914b7044e`. Other pages the control server asks to open (`PopBrowserURL`) are not announced: the client does not read them any more.
- Nothing is sent where the platform takes no notifications (`UsePlatformNotification() == false`).

## 4. Taildrop

### 4.1 `disable_taildrop`

```json
{ "type": "tailscale", "tag": "ts", "disable_taildrop": true }
```

The field is absent or `false` — as upstream. `true`:

| Path | Result |
|---|---|
| peer API `/v0/put/` (PUT of a file and the GET of resuming) | on the 1.15 line `404 page not found`: the client registers no receiver at all; on the 1.14 line 403 `Taildrop is disabled on this node`. The sender gets an error with this text |
| `SendTaildropFiles` from this node | `FailedPrecondition` `Taildrop is disabled on this node`, before checking the node state |
| node status (`GetTailscaleStatus`, the status stream) | `canShareFiles = false`, for all peers `canReceiveFiles = false` |
| the Taildrop folder | from [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §5.4 (lx.53): not created at start and not walked for old partial files; a file or a link in its place does not fail the node |
| files already lying in `taildrop_directory` | stay on disk untouched; from [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §5.4 (lx.53) the core does not show them: opening and deleting answer `Taildrop is disabled on this node`, `SubscribeTaildropInbox` on the 1.15 line ends with the same `FailedPrecondition`, on 1.14 gives an empty inbox; the files show again once the flag is removed |

- With Taildrop turned off the node looks neither at the peer's permissions nor at the admin console capability.
- The other devices of the tailnet see the node as a recipient: this is decided by the control server, not by the node. The sender learns of the refusal from the response.
- A config key: changed by reload, no switching on the fly.

### 4.2 `senderID` of a received file

`TaildropFile` (adapter, proto, libbox) gets `senderID` — the stable node ID of the sender, the same as `TaildropReceivingFile.senderID` during receiving.

```proto
message TaildropFile {
  ...
  string senderID = 5; // empty for files received before the core restarted
}
```

- The ID is kept by the inbox next to `senderName` (`taildrop/inbox.go` in our `sing-tailscale` fork), so the first list with the file has it. A file without `senderName` loses its ID too: a deleted one, or one of the same name put there by somebody else. After the core restarts, for files lying on disk both fields are empty.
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
| `Unavailable` | the client is closed, or the call was cancelled before the client took it |
| `Unimplemented` | a build without `with_lx_command` |

`SetEndpointEnabled` with the tag of a Tailscale node works with no changes in the handler; in the response `state` is per §2. `GetOutbounds` gives the same `endpointState` for Tailscale nodes (before this task the field was empty).

libbox for LxBox: `CommandClient.TailscaleLogin(endpointTag, authKey string) error` → in javap `public native void tailscaleLogin(java.lang.String, java.lang.String) throws java.lang.Exception`. Turning off is the existing `setEndpointEnabled`.

## 6. Implementation map

| File | What |
|---|---|
| `adapter/tailscale_login_lx.go` | `TailscaleLoginProvider`, the errors `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn` |
| `protocol/tailscale/toggle_lx.go` | `SetEnabled`, `Enabled`, `IdleState`, `TailscaleLogin`, `checkEnabled` |
| `protocol/tailscale/endpoint.go`, `port.go` | `// lx:` fields `disabled`, `toggleAccess`; the check in `DialContext`, `ListenPacketWithDestination` and `WritePackets`; the check in `Logout` and `SetKeepIdleConnections` |
| `protocol/tailscale/login_notification_lx.go` | the login notification (§3); the `// lx:` call in `start` of `endpoint.go` |
| `submodules/sing-tailscale` | `lx.go` `Client.Login`; `internal/controlclient/login_lx.go` `SetAuthKey` |
| `daemon/started_service.proto` + regeneration of `*.pb.go` | the RPC and message in the `lx_command` block |
| `daemon/started_service_tailscale_lx.go` / `_stub.go` | the `TailscaleLogin` handler and the `Unimplemented` twin |
| `experimental/libbox/command_client_tailscale_lx.go` | `CommandClient.TailscaleLogin` |
| `option/tailscale.go` | `// lx:` field `DisableTaildrop` |
| `protocol/tailscale/endpoint.go` | `// lx:` the option goes into `taildrop.disabled`; no folder is created |
| `protocol/tailscale/taildrop.go` | `// lx:` no inbox and no receiver with the flag; the refusals of `SubscribeTaildropInbox`, `OpenTaildropFile`, `DeleteTaildropFile` |
| `protocol/tailscale/taildrop_lx.go` | `taildropTargetsLx` (`canShareFiles`, `canReceiveFiles`) |
| `protocol/tailscale/taildrop_send.go` | `// lx:` the refusal in `SendTaildropFile` |
| `adapter/tailscale.go`, `adapter/tailscale_login_lx.go` | `// lx:` field `TaildropFile.SenderID`; the error `ErrTaildropDisabled` |
| `daemon/started_service.proto`, `started_service_taildrop.go` | `senderID = 5` in the `lx_command` block; `ErrTaildropDisabled` → `FailedPrecondition`, carrying `SenderID` over |
| `experimental/libbox/command_types_taildrop.go` | `// lx:` field `TaildropFile.SenderID` |

## 7. Boundaries

- There is no CLI command: management is from LxBox and through `lxd` (the same handler).
- The core does not watch the key and does not change it itself; when to call login is decided by the client from `GetTailscaleStatus`.
- The `system_interface` mode (the Tailscale system TUN): turning off suspends the client in the same way; the routes leave the interface, the addresses stay.

## 8. What to watch on merge

- `protocol/tailscale/endpoint.go`: the checks in `DialContext` (right after `started`) and at the start of `ListenPacketWithDestination`; `SetKeepIdleConnections` — an order must not wake a turned-off node. A new upstream call that starts a login or wakes the client needs the check too, under the switch's lock (`holdSwitchLx`), as `Reauthenticate` has it.
- `submodules/sing-tailscale`: `Client.change` and `node.login` — `Client.Login` stands on them; `Session.Login` — it must take the key from the session every time; `node.suspend` — §2 stands on it. `Snapshot.AuthURL` is set only while the node waits for a login, and a change of it closes `Changed`: the notification stands on this.
- `daemon/started_service.proto`: the `lx_command` block is carried over by hand, `*.pb.go` — only by regeneration.
- `TaildropFile` in the proto is an upstream message: if upstream takes number 5, our `senderID` moves to the next free one, the clients are rebuilt.
- `protocol/tailscale/taildrop.go`: `handleEvent` — the ID of the sender is taken from `EventReceiveFinished` with `SavedName`.

## 9. Tests

- `protocol/tailscale/toggle_lx_test.go`: a refusal of dial and listen for a turned-off node before domain resolution; `IdleState` by the three states; `SetEnabled` and `TailscaleLogin` on a not running node → `os.ErrClosed`; login on a turned-off node → `ErrTailscaleDisabled`; `Logout` and `Reauthenticate` of a turned-off node are rejected.
- `protocol/tailscale/login_notification_lx_test.go`: one notification per URL, a new URL, canceling on login, sleep, turning off and close; of two waiting nodes only the one that logged in loses its notification; nothing without platform notifications.
- `daemon/started_service_tailscale_lx_test.go`: the `TailscaleLogin` codes — `FailedPrecondition` (the service is not running, `ErrTailscaleDisabled`, `ErrTailscaleLoggedIn`, `os.ErrClosed`), `NotFound`, `InvalidArgument`, `Unavailable`; the key reaches the endpoint; `_stub_lx_test.go`: `Unimplemented`.
- `experimental/libbox`: a request through a replaced `StartedServiceClient`, the gRPC code reaches the caller.
- `protocol/tailscale/taildrop_lx_test.go`: with `disable_taildrop` a refusal of `SendTaildropFile` and of the inbox and `canShareFiles = false` on a running and a not running node, no receiver is registered and the folder is not created; the ID of the sender — only after the end of the receive, none for a failed one, gone with the file.
- `daemon/started_service_taildrop_lx_test.go`: `ErrTaildropDisabled` → `FailedPrecondition`; `SenderID` in the proto.
- Login by key and the switch against a live control server are not covered by units: a tailnet or Headscale is needed. Taildrop between two nodes — also. The live check in the header was made on the 1.14 line; on `sing-tailscale` there was none.
