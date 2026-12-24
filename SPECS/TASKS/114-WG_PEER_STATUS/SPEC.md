# SPEC: 114 — WG_PEER_STATUS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the state of a WG/AWG endpoint and of each of its peers via the unary request `GetWireGuardStatus(tag)` |
| Status | D (done) — in releases since `v1.14.2-lx.12`, per-session status since `v1.14.4-lx.27`; units, a live unit on a pair of endpoints and a stand on two binaries are green; not checked on a device (LxBox, launcher) |
| Build tag | the core (`adapter`, `transport/wireguard`, `protocol/wireguard`) — no tag, does nothing without a call; RPC, libbox call and CLI — `with_lx_command`; the live unit — no tag on the 1.15 line |
| Related | [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md), [FEATURE 008](../../FEATURES/008-ENERGY/FEATURE.md) (sleep and the toggle), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) (`endpointState`), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) (toggle, `disabled`), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (idle suspend), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) (network pause), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) (the same pattern for Tailscale) |
| Consolidated from | [114](HISTORY.md#task-114) (2026-10), [145](HISTORY.md#task-145) (2026-11) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The figures come from the link ([`link_lx.go`](../../../transport/wireguard/link_lx.go)), not from a uapi dump; handshakes and keepalives are counted, as before. The keys survive a sleep, so a handshake from before it is reported while the session is valid, and is history after that; the traffic counters of the session start again with every wake (SPEC 145).

This consolidated task collects everything done on WG/AWG peer status: the `GetWireGuardStatus` call itself ([114](HISTORY.md#task-114)) and per-session status after disable, sleep and network pause ([145](HISTORY.md#task-145), changes the contract of 114 §2.1–2.3). New changes in this area go here too: new behavior is an edit of this SPEC.md plus a record in [HISTORY.md](HISTORY.md), not a new number (owner's decision 2026-12-08).

## Contents

- [1. What the core does](#1-what-the-core-does)
- [2. Peer session](#2-peer-session)
- [3. RPC contract](#3-rpc-contract)
- [4. How it works](#4-how-it-works)
- [5. For consumers](#5-for-consumers)
- [6. Limits](#6-limits)
- [7. How it was verified](#7-how-it-was-verified)
- [8. Conflict zone on sync](#8-conflict-zone-on-sync)
- [9. Open](#9-open)

## 1. What the core does

`GetWireGuardStatus(tag)` returns, for one WG/AWG endpoint, the device state, the idle time and the list of peers: public key, last known address, time of the last handshake of the current session, traffic counters total and per session. This shows whether the handshake with a peer went through, and a server with peers that have no `address` can learn whether a client connected and from where ([114 §1](HISTORY.md#task-114)).

The core returns raw facts and does not pass a verdict "online": the threshold depends on timings, which in AWG can be ranges, so the consumer derives it (§5).

The placement principle is the owner's decision of 2026-10-07: each endpoint type has its own unary status request, and `GetOutbounds` stays a list of nodes. A WG/AWG node in `GetOutbounds` has only `endpointState` and `idleSinceSeconds`, no peers. For Tailscale the same pattern is `GetTailscaleStatus` ([115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)). The earlier form with peers in `GroupItem` (rc.1) is in the [record 114](HISTORY.md#task-114-history).

## 2. Peer session

`device.Down()` in wireguard-go destroys the key pairs but does not touch the last handshake time and the rx/tx counters. So the core computes status per session ([145 §1–2](HISTORY.md#task-145)):

- a session starts when the device is built and again on every `Up` after `Down`: enabling with the toggle, waking after idle suspend (and the AWG guard), waking the network after a pause (on Android, after the screen turns off);
- `Up` of an already running device does not start a session;
- a handshake older than the session start is reported as `0`;
- while the device is down (`asleep`, `disabled` over a live device), the response does not change: the handshake and counters of the previous session stay visible. A new session starts at the moment of `Up`, not `Down`;
- a device rebuild (`torn_down` → build, lazy build [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)) starts with zero counters, and its `session*` values equal the device totals;
- if `Up` failed, the snapshot stays: the device is down, there is no handshake, `0` is correct. A repeated `Resume` does not start a session again.

## 3. RPC contract

### 3.1. Proto

The messages are in the trailing `lx:` block of `daemon/started_service.proto`, the RPC is in the `lx:` block of the service.

```proto
rpc GetWireGuardStatus(WireGuardStatusRequest) returns (WireGuardEndpointStatus) {}

message WireGuardStatusRequest {
  string tag = 1;                 // endpoint tag from the config
}

message WireGuardEndpointStatus {
  string endpointTag = 1;
  string endpointState = 2;       // same value as GroupItem.endpointState
  int64 idleSinceSeconds = 3;     // seconds since the last dial; 0 while active
  repeated PeerStatus peers = 4;  // in config order; empty without a device
}

message PeerStatus {
  string publicKey = 1;
  string endpoint = 2;
  int64 lastHandshakeUnix = 3;
  int64 rxBytes = 4;
  int64 txBytes = 5;
  int64 sessionRxBytes = 6;
  int64 sessionTxBytes = 7;
}
```

In `GroupItem` number 7 is reserved (`reserved 7`): it held the `peers` field from rc.1.

### 3.2. Fields

| Field | Meaning |
|---|---|
| `endpointState`, `idleSinceSeconds` | Device state and idle time, as in `GroupItem` ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)): `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled`. They travel in the response so that an empty `peers` is explained without a second call |
| `publicKey` | base64, the same string as the peer's `public_key` in the config; the peer identifier. Peers have no names |
| `endpoint` | `ip:port` the device sends packets to for the peer. If `address` is set, it is that; if not (a server), it is the address of the first packet that passed verification, updated on roaming. This is the last known address, not a sign of connectivity: it stays after the peer leaves. Behind NAT it is the NAT's external address, through a detour or relay it is the address of the intermediate node. Empty while the address is unknown |
| `lastHandshakeUnix` | Unix seconds of the last completed handshake of the current session (§2); `0` means no handshake in this session. The core reports a zero time as `0`, not as a negative Unix value |
| `rxBytes`, `txBytes` | Device counters since the build, service traffic (handshakes, keepalive) included. They reset only on a rebuild; sleep, disable and pause do not touch them |
| `sessionRxBytes`, `sessionTxBytes` | The same since the start of the current session. Without a snapshot (a session since the build) they equal the totals. If the total is less than the snapshot, counting starts from zero instead of overflowing. On a core older than `lx.27` they are `0` |

### 3.3. When the list is empty

There is no device: `never_built`, `torn_down`, `down`, and also `building` — the snapshot is skipped during the build. For `disabled` the list is present if the device under it is alive, and empty if it has been torn down. For `asleep` the list is present (§2). The reason for an empty list is explained by `endpointState` of the same response ([114 §2.3](HISTORY.md#task-114)).

### 3.4. Errors

| Code | When |
|---|---|
| `NotFound` | The tag is not among the endpoints; an outbound with that tag also gives `NotFound` |
| `InvalidArgument` | The endpoint is not WG/AWG (for example, Tailscale). The check uses the `adapter.PeerStatusReporter` interface, not the type string |
| `FailedPrecondition` | The service is not running |
| `Unimplemented` | A build without `with_lx_command`, or a core older than `lx.12-rc.2` |

### 3.5. Peer order

Config order, stable between polls. The UAPI dump goes through a map, and the core re-sorts it by the config; a peer that is not in the config (should not happen) goes last.

### 3.6. libbox

`CommandClient.GetWireGuardStatus(tag) (WireGuardEndpointStatus, error)`. The structure has `EndpointTag`, `EndpointState`, `IdleSinceSeconds` and `Peers []PeerStatus` (on the 1.14 line, built by gomobile, — an object with the iterator `Peers()`). `PeerStatus` carries the same seven fields: `PublicKey`, `Endpoint`, `LastHandshakeUnix`, `RxBytes`, `TxBytes`, `SessionRxBytes`, `SessionTxBytes`.

### 3.7. CLI

`sing-box api peers [tag]` (`--url` or `BOX_API_URL`, `--secret` or `BOX_API_SECRET`). Columns: `ENDPOINT STATE PEER ADDRESS HANDSHAKE RX (TOTAL) TX (TOTAL)` — session bytes, with the device total in parentheses. Without a tag the command walks the nodes `GetOutbounds` lists with the type `wireguard` (WG and AWG; a Tailscale endpoint has an `endpointState` too, but no WG peers) and calls `GetWireGuardStatus` for each. The key in `PEER` is shortened as in the wireguard-go logs (base64 characters 0–3 and 39–42, `fIrJ…Gmz4`). No handshake — `never`. An endpoint without a device — a row with `-` in the peer column. A gRPC error for any tag aborts the command.

## 4. How it works

- The source is `device.IpcGet()`; the wireguard-go submodule and the amnezia code are not changed, the change is in our `transport/wireguard` layer.
- `transport/wireguard/peer_status_lx.go`: `PeerStatuses()` reads the dump under `stateAccess` (the same mutex `Close` and `Teardown` use to release the device), parses the peer blocks, applies the session and re-sorts by the config. Device-level lines (`private_key`, AWG knobs) come before the first `public_key` and are not read, `preshared_key` is skipped: secrets do not leak out.
- `transport/wireguard/peer_session_lx.go`: the `down` flag and the snapshot (start moment, rx/tx per peer key). `markSessionDown` — after `Down` of a live device, `markSessionUp` — before `Up`, `resetSession` — in `Teardown`; `applySession` rewrites the parsed dump into the session view. The calls are marked `// lx: SPEC 145` in `endpoint_suspended_lx.go`, `endpoint_lazy_lx.go` and `endpoint.go`: `Suspend`, `Resume`, `Teardown` ([145 §3](HISTORY.md#task-145)); and the pause handler: both branches of upstream's `updateNetworkPause`.
- `protocol/wireguard/peer_status_lx.go`: returns nil during `building` (while building, the transport writes `device` without a mutex), otherwise delegates to the transport.
- `adapter/peer_status_lx.go`: the `PeerStatus` type and the `PeerStatusReporter` interface.
- `daemon/started_service_wireguard_lx.go` — the handler and conversion; `_stub.go` — `Unimplemented` without the tag.
- libbox: `command_types_wireguard_lx.go`, `command_client_wireguard_lx.go`; CLI: `cmd/sing-box/cmd_api_peers_lx.go`.

The call neither wakes nor builds the device and does not affect the hot path: `IpcGet` runs only on request. `TransferTotals()` of the idle tick [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) reads raw counters, and the session does not touch it.

## 5. For consumers

Who consumes it: LxBox (libbox), the launcher and any `lxd` client (gRPC), the server operator (CLI). The full guide with scenarios is the record [114 consumers](HISTORY.md#task-114-consumers); this is its digest.

- **How to get it.** Pull only: the `SubscribeOutbounds`/`SubscribeGroups` streams do not carry peer status. The node list is `GetOutbounds` filtered by a non-empty `endpointState`; the window of a single node polls `GetWireGuardStatus(tag)` once every 1–5 s while open, no background polling. On `Unimplemented` show the node by `endpointState` without peers.
- **The verdict "online"** is derived from `endpointState`, `lastHandshakeUnix` and the growth of rx between polls. It rests on WireGuard timings: a key lives up to 180 s (`reject_after_time`), and under traffic the handshake repeats every ~120 s. With `age = now − lastHandshakeUnix`:

  | Condition | Show |
  |---|---|
  | `peers` is empty | by `endpointState`: "not up" / "coming up" / "asleep" / "disabled" / "stopped" |
  | `lastHandshakeUnix == 0` | "not connected yet" (right after enabling or waking — "connecting") |
  | `age ≤ 180 s` | "online" |
  | `age > 180 s`, rx growing | "online" |
  | `age > 180 s`, rx flat | "no active session (last handshake N min ago)" |

  If an AWG endpoint sets `reject_after_time` (a number or a range `"min-max"`), its upper bound is used instead of 180 s. For a quiet peer not to look lost, one of the sides needs `persistent_keepalive_interval`.
- **The handshake does not pass:** `up`, `txBytes` grows, `rxBytes` is flat, `lastHandshakeUnix` is `0` or old — show "server does not respond".
- **The address** of a server is shown only together with the handshake age: it is not erased after the client leaves.
- **Speed** is the difference of two polls; a value lower than the previous one is a new base, not a negative speed.
- **Names** are filled in by the consumer from its own `publicKey → name` table from its config; identify a peer by the key, not by the index.
- **Do not wake a node with a probe** (`URLTestOutbound`, `GetURLViaOutbound`) for the sake of status: peer status wakes nothing.

## 6. Limits

- The WG/AWG wire format and the `wireguard-go` submodule are not changed.
- Peers have no names: a `name` field in `WireGuardPeer` would require a change to the upstream `option/wireguard.go`; deferred until clearly needed.
- The core does not compute "alive / not alive" and keeps no history.
- Tailscale has its own `GetTailscaleStatus` ([115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)).
- `GetOutbounds`, `GroupItem` and `SubscribeOutbounds` do not carry peers.

## 7. How it was verified

- Units in `transport/wireguard/peer_status_lx_test.go`: dump parsing (base64 key, config order, zeros for a peer without a handshake, neither `private_key` nor `preshared_key` in the result); `applySession` (no snapshot, after `Resume`, handshake before the session start → `0`, subtraction by key); `markSession*` (`Up` without `Down` does not start a session, `resetSession` forgets everything) ([114 §5](HISTORY.md#task-114), [145 §4](HISTORY.md#task-145)).
- The live unit `TestPeerStatuses_serverLearnsEndpoint` (on the 1.14 line under `with_gvisor`) on a pair of endpoints over loopback: a server peer without `address` learns the address `127.0.0.1:*`, the handshake time and rx; `Suspend` keeps the previous session, `Resume` gives handshake `0` and `sessionRxBytes == 0`, after traffic the new handshake is not earlier than `Resume`; a closed endpoint returns nil. On the 1.15 line also `TestPeerStatuses_networkWakeStartsSession` (`peer_status_pause_lx_test.go`): the same pair through the real pause manager — while the network is paused the previous session is reported, after the wake the handshake is `0` and `sessionRxBytes == 0`, after traffic the handshake is new; red without the calls in `updateNetworkPause`.
- `daemon/started_service_wireguard_lx_test.go`: state and peers, an empty list for an endpoint without a device, the codes `NotFound` / `InvalidArgument` / `FailedPrecondition`. libbox `command_types_wireguard_lx_test.go`: tag passing, the peer list, an error.
- The packages `transport/wireguard`, `protocol/wireguard`, `daemon`, `experimental/libbox` run in lx-ci.
- A live stand on two binaries (a server with a peer without `address`, a client; the owner's AWG config in rc.1, a WG pair in rc.2): `api peers` before the client, after traffic on both sides and after the client stops — the address stays, the handshake age grows ([114, report](HISTORY.md#task-114-implementation-report)).

## 8. Conflict zone on sync

- `daemon/started_service.proto` and `started_service.pb.go` — if upstream appends messages to the end of the proto or takes number 7 in `GroupItem`; on conflict, regenerate (roll back protogen noise in other `pb.go` files and in gvisor).
- `transport/wireguard/endpoint.go`, `endpoint_suspended_lx.go`, `endpoint_lazy_lx.go` — the `// lx: SPEC 145` calls in `Suspend`/`Resume`/`Teardown` and in the pause handler (`updateNetworkPause`); if upstream rearranges device bring-up and shutdown, check that every `Down` of a live device and every following `Up` still go through `markSessionDown`/`markSessionUp`.

## 9. Open

- A check on a device (LxBox, launcher): toggle off/on within a minute — right after enabling `lastHandshakeUnix == 0`, the session is near zero, after the handshake the time is new; the same for idle suspend and wake-up on dial ([145 §4](HISTORY.md#task-145) item 4).
- Stale comments in the code: the headers of `transport/wireguard/peer_status_lx.go` and `protocol/wireguard/peer_status_lx.go` say "for GetOutbounds", although since rc.2 peers are returned only through `GetWireGuardStatus`. It does not affect behavior; fix on the next change in this area.
- In the consumer guide ([114 consumers §1](HISTORY.md#task-114-consumers)) the CLI columns are named `RX TX`; in the code they are `RX (TOTAL)`/`TX (TOTAL)`, as in §3.7.
