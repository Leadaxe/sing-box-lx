# SPEC: 115 — TAILSCALE_PEER_PATH_STATUS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the status of a Tailscale endpoint on request via `GetTailscaleStatus`, with the path to each peer (direct / peer relay / DERP) and backend warnings |
| Status | D (done) — released in `v1.14.2-lx.12`; contract agreed with the launcher and approved by the owner 2026-10-07; units green; the live Tailscale run is on the launcher side after rc.2; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | the core (`protocol/tailscale`) — `with_tailscale`, like the endpoint itself (on the 1.14 line also `with_gvisor`); RPC and CLI — `with_lx_command` |
| Related | [114](../114-WG_PEER_STATUS/HISTORY.md#task-114) (the same pattern for WG/AWG), [112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) (the direct path did not work; such a failure is visible in the status without `trace`), [113](../113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md) |
| For consumers | [CONSUMERS.md](CONSUMERS.md) |

## 1. Purpose

Without this task a client does not see which path a Tailscale node uses to send packets to a peer. The path — direct UDP, a peer relay or DERP — is chosen by the transport of the node itself and may change on any packet. The library knew this choice but the core did not expose it: `TailscalePeer` had only `online` and `active`, and the path could be learned only with a one-by-one `StartTailscalePing`. The health of an exit node was visible only as "selected and connected to the control plane".

The task adds:

- `TailscalePeer` has the path verdict and its details: the direct address, relay, home DERP region, handshake time;
- `TailscaleEndpointStatus` has backend warnings (`health`);
- the unary `GetTailscaleStatus(endpointTag)` gives a fresh snapshot on request — for the node diagnostics tab. The `SubscribeTailscaleStatus` stream stays event-driven, with no tick (owner's decision: "do not clutter the subscribers").

## 2. Contract

### 2.1 Proto

```proto
rpc GetTailscaleStatus(TailscaleStatusRequest) returns (TailscaleEndpointStatus) {}

message TailscaleStatusRequest { string endpointTag = 1; }

message TailscaleEndpointStatus {
  ...
  repeated string health = 16;       // backend warnings; empty = healthy
}

message TailscalePeer {
  ...
  TailscalePeerPath path = 18;
  string endpoint = 19;              // ip:port of the direct path; otherwise empty
  string peerRelay = 20;             // ip:port:vni:N of the peer relay; otherwise empty
  string derpRegionCode = 21;        // the DERP region the packets go through, otherwise the peer's home region; present with DIRECT too; empty while the region is unknown
  int64 lastHandshake = 22;          // Unix seconds of the last WireGuard handshake; 0 = none
}

enum TailscalePeerPath {
  TAILSCALE_PEER_PATH_NONE = 0;        // the node never sent to the peer; no path chosen
  TAILSCALE_PEER_PATH_DIRECT = 1;
  TAILSCALE_PEER_PATH_PEER_RELAY = 2;
  TAILSCALE_PEER_PATH_DERP = 3;
}
```

Fields in upstream messages are in `lx:` blocks; the RPC, the request and the enum are in the `lx:` blocks of the service and the proto tail. The names `endpoint` / `peerRelay` / `derpRegionCode` match `TailscalePingResponse`, so that a peer and a ping read the same way.

### 2.2 The `path` verdict

Computed by the core, because the priority is a rule of the transport, not the consumer's. The source is `Client.PeerPath` of our `sing-tailscale` fork ([`lx.go`](https://github.com/Leadaxe/sing-tailscale-lx/blob/8e1468e972a41a78920aff435b8072204e8ecca2/lx.go)): it reads the current choice of the transport ("where it would send now") and sends nothing.

| Field of `PeerPath` | `path` |
|---|---|
| `Endpoint` is set | `DIRECT` |
| otherwise `PeerRelay` is non-empty | `PEER_RELAY` |
| otherwise `LastActive` is non-zero (the node sent to the peer at least once) | `DERP` |
| otherwise | `NONE` |

The transport trusts a direct address or a relay for 10 s after the last answer to its probe, and probes a peer for 45 s after the last packet sent to it (`pathLifetime` and `activeLifetime` in [`paths.go`](https://github.com/Leadaxe/sing-tailscale-lx/blob/8e1468e972a41a78920aff435b8072204e8ecca2/internal/transport/paths.go)). So about a minute after the traffic to a peer has stopped its path changes from `DIRECT` to `DERP`: the next packet would go through DERP while the direct path is looked for again. A switched-off or sleeping node ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)) has no transport, and all its peers are `NONE`.

`active` (field 8) is not part of the verdict: it is upstream's separate flag, on the 1.15 line "there is a WireGuard session with the peer younger than 180 s". `derpRegionCode` is known before any traffic (the home DERP of the peer), so it is returned with any path.

### 2.3 Freshness

| Channel | What is in the path fields |
|---|---|
| `GetTailscaleStatus` | The state at the moment of the request: `Client.Snapshot`, and for every peer `PeerPath` and the counters, read on every call |
| `SubscribeTailscaleStatus` | The same as of the last event: a new state of the node or a new network map, a change of the exit node, a Taildrop event. A path change produces no event, there is no tick — the fields may lag until the next event |

The library gives no signal for a path change: the transport writes it to the debug log only, and the client publishes a snapshot on a change of its state or of the network map. Hence polling on request, with the frequency set by the tab.

### 2.4 Errors

| Code | When |
|---|---|
| `NotFound` | The tag is not among the endpoints |
| `InvalidArgument` | The endpoint is not Tailscale |
| `FailedPrecondition` | The service is not running; the endpoint has not started yet. An endpoint that failed to start answers with a status, `Failed` ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md)) |
| `Unimplemented` | A build without `with_lx_command` or a core older than lx.12-rc.2 |

The response is a full `TailscaleEndpointStatus` with `self`, `exitNode`, `userGroups`, through the same converter as in the stream: diagnostics does not need to stitch two sources together.

### 2.5 CLI

`sing-box api tailscale peers [--endpoint tag]` (tag `with_lx_command`) — the table `PEER IP ONLINE PATH VIA HANDSHAKE RX TX`; `VIA` is the direct path address (with the home region in parentheses), the relay or the DERP region code. Below it is a `Health` line, if there are warnings. The endpoint is chosen as in the other `tailscale` subcommands.

### 2.6 libbox

`CommandClient.GetTailscaleStatus(endpointTag) (TailscaleEndpointStatus, error)`. `TailscalePeer` has `Path` as a string (`"direct"` / `"peer_relay"` / `"derp"` / `""`), `Endpoint`, `PeerRelay`, `DERPRegionCode`, `LastHandshake`; `TailscaleEndpointStatus` has `Health []string` (on the 1.14 line `Health() StringIterator`). The same fields are filled in the stream objects too.

## 3. Implementation

- `adapter/tailscale_status_lx.go`: the `TailscalePeerPath*` constants and the `TailscaleStatusProvider` interface; fields in `adapter/tailscale.go` are `lx:` blocks.
- `protocol/tailscale/status_lx.go`: `TailscaleStatus()` (an error before start) and `fillTailscalePeerPath` — the verdict. The stream and the request share upstream's collector `convertStatus` in `status.go`; the `lx:` lines there are `Health` and the `fillTailscalePeerPath` call.
- The `sing-tailscale` fork: `lx.go` (`Client.PeerPath`, `Snapshot.Warnings`), `internal/transport/path_lx.go` (the choice of the transport), `internal/engine/path_lx.go` (the time of the last handshake), `internal/controlclient/health_lx.go` (the messages of the control server).
- `health` is `Snapshot.Warnings`: the messages of the control server that come with the network map, an exit node that cannot be used (`exit node unavailable: …`), a failed Tailnet Lock check (`locked out by Tailnet Lock: …`), a lock that is on while the node has no authority to check signatures with (`Tailnet Lock signatures cannot be checked, unsigned nodes are not filtered out`). A rejected auth key is there too, `auth key rejected: <the answer of the server>`, until a login goes through or another key is given ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) §3).
- `daemon/started_service_tailscale_lx.go`: the handler (`resolveTailscaleEndpoint` gives `NotFound`/`InvalidArgument`); `_stub.go` — `Unimplemented`; `daemon/tailscale_path_lx.go` — the enum mapping without a tag (called by the upstream stream converter). In `started_service.go` — an `lx:` block in `tailscalePeerToProto` and the `Health` line.
- libbox: `command_client_tailscale_lx.go` (the call, enum → string mapping), `lx:` blocks in `command_types_tailscale.go`.
- CLI: `cmd/sing-box/cmd_api_tailscale_peers_lx.go`.

Cost of a request: one read of the ready snapshot and a short lock of each peer for its path and session. Unnoticeable for dozens of peers; runs only on request.

## 4. Limits

- A tick in the stream — no (owner's decision).
- `Connection.tailscalePeerID` (which peer a connection goes to) — the next spec, after the launcher resyncs daemonpb.
- Verdicts "fast/slow", a history of switches, per-path counters, a peer name in a connection — the consumer's level.
- Tailscale has no pinning of a specific endpoint to a peer, and it will not appear without changing the library.

## 5. Acceptance criteria

1. A verdict unit over `tailscale.PeerPath` (`TestFillTailscalePeerPath_LX`): direct (including a peer never sent to), peer relay, DERP, none, region unknown. The messages of the control server — `TestHealthPatches` in the fork.
2. daemon: a full status with the path/region/handshake for `exitNode` and peers; `NotFound` / `InvalidArgument` / `FailedPrecondition`.
3. libbox client: tag passing, path strings, `Health()`.
4. A live run on a tailnet (launcher after rc.2): a peer with a direct path shows `direct ip:port`, a peer behind DERP shows `derp <region>`. On the 1.14 line `TS_DEBUG_NEVER_DIRECT_UDP` turns all paths to `derp`; `sing-tailscale` reads no `TS_*` variables.
