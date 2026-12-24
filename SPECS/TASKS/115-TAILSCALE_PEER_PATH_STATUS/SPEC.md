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

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The path, the last handshake and the health warnings come from our `sing-tailscale` fork (`Client.PeerPath`, `Snapshot.Warnings`).

## 1. Purpose

Without this task a client does not see which path a Tailscale node uses to send packets to a peer. The path — direct UDP, a peer relay or DERP — is chosen by magicsock itself and may change on any packet. The core knew this choice (`ipnstate.PeerStatus.CurAddr` / `PeerRelay` / `Relay`) but did not expose it: `TailscalePeer` had only `online` and `active`, and the path could be learned only with a one-by-one `StartTailscalePing`. The health of an exit node was visible only as "selected and connected to the control plane".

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
  string peerRelay = 20;             // ip:port:vni of the peer relay; otherwise empty
  string derpRegionCode = 21;        // the peer's home DERP; present with DIRECT too; empty while the region is unknown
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

Computed by the core, because the priority is a magicsock rule, not the consumer's. The source is `ipnstate.PeerStatus`, which magicsock fills from `addrForSendLocked` ("where it would send now"):

| Condition | `path` |
|---|---|
| `CurAddr` is non-empty | `DIRECT` — even for an idle peer: the path is chosen, there may be no traffic |
| otherwise `PeerRelay` is non-empty | `PEER_RELAY` |
| otherwise `LastWrite` is non-zero (the node sent to the peer at least once) | `DERP` |
| otherwise | `NONE` |

`active` (field 8) is not part of the verdict: it is a separate flag "the peer was written to in the last seconds". `derpRegionCode` is taken from `Relay` — the peer's home DERP is known before any traffic, so it is returned with any path.

### 2.3 Freshness

| Channel | What is in the path fields |
|---|---|
| `GetTailscaleStatus` | A fresh `LocalBackend.Status()` on every call: the state at the moment of the request |
| `SubscribeTailscaleStatus` | A snapshot as of the last IPN bus event (a peer appeared/left, exit node, prefs). A path change produces no event, there is no tick — the fields may lag until the next event |

The tailscale fork has no cheap signal for a path change: magicsock publishes only `HomeDERPChanged` to the eventbus (about itself), a change of a peer's `bestAddr` is only a log line; `LocalBackend` has no "peers only" `Status()`. The fork is a go.mod dependency, not a submodule, so a hook cannot be added. Hence polling on request, with the frequency set by the tab.

### 2.4 Errors

| Code | When |
|---|---|
| `NotFound` | The tag is not among the endpoints |
| `InvalidArgument` | The endpoint is not Tailscale |
| `FailedPrecondition` | The service is not running; the endpoint has not started yet (`Status()` before `Start` is impossible) |
| `Unimplemented` | A build without `with_lx_command` or a core older than lx.12-rc.2 |

The response is a full `TailscaleEndpointStatus` with `self`, `exitNode`, `userGroups`, through the same converter as in the stream: diagnostics does not need to stitch two sources together.

### 2.5 CLI

`sing-box api tailscale peers [--endpoint tag]` (tag `with_lx_command`) — the table `PEER IP ONLINE PATH VIA HANDSHAKE RX TX`; `VIA` is the direct path address (with the home region in parentheses), the relay or the DERP region code. Below it is a `Health` line, if there are warnings. The endpoint is chosen as in the other `tailscale` subcommands.

### 2.6 libbox

`CommandClient.GetTailscaleStatus(endpointTag) (TailscaleEndpointStatus, error)`. `TailscalePeer` has `Path` as a string (`"direct"` / `"peer_relay"` / `"derp"` / `""`), `Endpoint`, `PeerRelay`, `DERPRegionCode`, `LastHandshake`; `TailscaleEndpointStatus` has `Health []string` (on the 1.14 line `Health() StringIterator`). The same fields are filled in the stream objects too.

## 3. Implementation

- `adapter/tailscale_status_lx.go`: the `TailscalePeerPath*` constants and the `TailscaleStatusProvider` interface; fields in `adapter/tailscale.go` are `lx:` blocks.
- `protocol/tailscale/status_lx.go`: `TailscaleStatus()` (an error before start), the common collector `collectTailscaleStatus` for the stream and the request, `fillTailscalePeerPath` — the verdict. In `status.go` — three `lx:` lines: the collector call, the `fillTailscalePeerPath` call, `Health`.
- `daemon/started_service_tailscale_lx.go`: the handler (`resolveTailscaleEndpoint` gives `NotFound`/`InvalidArgument`); `_stub.go` — `Unimplemented`; `daemon/tailscale_path_lx.go` — the enum mapping without a tag (called by the upstream stream converter). In `started_service.go` — an `lx:` block in `tailscalePeerToProto` and the `Health` line.
- libbox: `command_client_tailscale_lx.go` (the call, enum → string mapping), `lx:` blocks in `command_types_tailscale.go`.
- CLI: `cmd/sing-box/cmd_api_tailscale_peers_lx.go`.

Cost of a request: `LocalBackend.Status()` = a walk over the peerMap under the magicsock lock + a wireguard-go UAPI dump over all peers. Unnoticeable for dozens of peers; runs only on request.

## 4. Limits

- A tick and `NotifyPeerWireGuardState` in the stream — no (owner's decision).
- `Connection.tailscalePeerID` (which peer a connection goes to, via `PeerForIP`) — the next spec, after the launcher resyncs daemonpb.
- Verdicts "fast/slow", a history of switches, per-path counters, a peer name in a connection — the consumer's level.
- Tailscale has no pinning of a specific endpoint to a peer, and it will not appear without changing the fork.

## 5. Acceptance criteria

1. A verdict unit over `ipnstate.PeerStatus`: direct (including idle), peer relay, DERP, none, region unknown; `Health` passes through the converter.
2. daemon: a full status with the path/region/handshake for `exitNode` and peers; `NotFound` / `InvalidArgument` / `FailedPrecondition`.
3. libbox client: tag passing, path strings, `Health()`.
4. A live run on a tailnet (launcher after rc.2): a peer with a direct path shows `direct ip:port`, a peer behind DERP shows `derp <region>`; after `TS_DEBUG_NEVER_DIRECT_UDP` all show `derp`.
